/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *  http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

package runtimemigrate

import (
	"context"
	"fmt"
	"reflect"

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
)

// Backfiller 按原值条件更新将存量应用切换为主读写新模型。
//
// 写入顺序：先更新 app_models（补齐 frameworkConfigVersion=1），再更新 applications（写入 type=bkmsApp /
// framework / language）。任一步若遇并发修改则跳过，第二步未命中时自动补偿回滚第一步，避免留下半迁移状态。
// 旧字段（trpcSpec / workload.type / trpcConfig / tafConfig）在 M8 保留，待 M9 收缩删除。
//
// 涉及集合：app_models、applications。
type Backfiller struct {
	loader     *Loader
	appStore   *bkmsapp.ApplicationStore
	modelStore *appmodel.AppModelStore
}

// NewBackfiller 构造回填执行器。
func NewBackfiller(db *mongo.Database) *Backfiller {
	return &Backfiller{
		loader:     NewLoader(db),
		appStore:   store.Of(db, bkmsapp.AppMeta),
		modelStore: store.Of(db, appmodel.AppModelMeta),
	}
}

// Run 执行回填或 dry-run 预览。
func (b *Backfiller) Run(
	ctx context.Context,
	entries []BackupEntry,
	opts BackfillOptions,
) (*BackfillReport, error) {
	report := &BackfillReport{
		Execute:  opts.Execute,
		Items:    make([]BackfillItemResult, 0, len(entries)),
		ByStatus: map[ExecutionStatus]int{},
	}

	var firstErr error
	for _, entry := range entries {
		item, err := b.processEntry(ctx, entry, opts.Execute)
		report.record(item, entry.Action == ActionBackfill)
		if err != nil {
			if firstErr == nil {
				firstErr = errors.Wrapf(err, "backfill app %s", entry.AppID)
			}
			if opts.StopOnError {
				return report, errors.Wrapf(err, "backfill app %s", entry.AppID)
			}
		}
	}

	if opts.FailOnConflict && (report.Conflicts > 0 || report.ConcurrentConflict > 0) {
		return report, errors.Errorf(
			"backfill finished with %d conflict(s), %d concurrent conflict(s), %d failure(s)",
			report.Conflicts, report.ConcurrentConflict, report.Failed,
		)
	}
	if report.Failed > 0 {
		if firstErr != nil {
			return report, errors.Wrapf(firstErr, "backfill finished with %d failure(s)", report.Failed)
		}
		return report, errors.Errorf("backfill finished with %d failure(s)", report.Failed)
	}
	return report, nil
}

func (b *Backfiller) processEntry(
	ctx context.Context,
	entry BackupEntry,
	execute bool,
) (BackfillItemResult, error) {
	base := BackfillItemResult{
		AppID:       entry.AppID,
		TenantID:    entry.TenantID,
		WorkspaceID: entry.WorkspaceID,
	}
	if entry.Target != nil {
		base.TargetFramework = entry.Target.Framework
		base.TargetLanguage = entry.Target.Language
	}

	switch entry.Action {
	case ActionAlreadyMigrated:
		base.Status = StatusAlreadyMigrated
		return base, nil
	case ActionSkip:
		base.Status = StatusSkipped
		base.Reason = "non-appmodel application"
		return base, nil
	case ActionConflict:
		base.Status = StatusConflict
		base.Reason = joinIssueCodes(entry.Issues)
		return base, nil
	case ActionBackfill:
		if entry.Target == nil {
			base.Status = StatusFailed
			base.Reason = "missing target state in plan"
			return base, errors.Errorf("missing target state for app %s", entry.AppID)
		}
		if !execute {
			base.Status = StatusDryRun
			return base, nil
		}
		return b.applyOne(ctx, entry, base)
	default:
		base.Status = StatusFailed
		base.Reason = fmt.Sprintf("unknown action %q", entry.Action)
		return base, errors.Errorf("unknown action %q for app %s", entry.Action, entry.AppID)
	}
}

func (b *Backfiller) applyOne(
	ctx context.Context,
	entry BackupEntry,
	result BackfillItemResult,
) (BackfillItemResult, error) {
	liveApp, liveModel, err := b.loader.LoadOne(ctx, entry.AppID, entry.TenantID)
	if err != nil {
		if errors.Is(err, bkmsapp.ErrAppNotFound) {
			result.Status = StatusConcurrentConflict
			result.Reason = "application disappeared before backfill"
			return result, nil
		}
		result.Status = StatusFailed
		result.Reason = err.Error()
		return result, errors.Wrapf(err, "load current state of app %s", entry.AppID)
	}
	if liveModel == nil {
		result.Status = StatusConcurrentConflict
		result.Reason = "app_model disappeared before backfill"
		return result, nil
	}

	// 幂等判定：DB 中两个集合都已达到目标状态，直接视为 already_migrated，不做重复写入。
	if appMatchesTarget(liveApp, entry.Target) && modelMatchesTarget(liveModel, entry.Target) {
		result.Status = StatusAlreadyMigrated
		result.Reason = "already at target state"
		return result, nil
	}

	// 第一步：更新 app_models（若上次中途中断时 app_models 已写好，则跳过第一步直接续跑第二步）。
	modelAlreadyAtTarget := modelMatchesTarget(liveModel, entry.Target)
	modelMutated := false
	if !modelAlreadyAtTarget {
		err = b.modelStore.Update(
			ctx,
			map[string]any{
				"workload.frameworkConfig":        entry.Target.FrameworkConfig,
				"workload.frameworkConfigVersion": entry.Target.FrameworkConfigVersion,
			},
			appModelOriginalConds(entry.AppID, entry.TenantID, entry.Original.Workload)...,
		)
		if errors.Is(err, appmodel.ErrAppModelNotFound) {
			result.Status = StatusConcurrentConflict
			result.Reason = "app_model changed concurrently; skipped"
			return result, nil
		}
		if err != nil {
			result.Status = StatusFailed
			result.Reason = err.Error()
			return result, errors.Wrapf(err, "update app_model for app %s", entry.AppID)
		}
		modelMutated = true
	}

	// 第二步：按原值条件更新 applications。
	err = b.appStore.Update(
		ctx,
		map[string]any{
			"type":      entry.Target.AppType,
			"framework": entry.Target.Framework,
			"language":  entry.Target.Language,
		},
		appOriginalConds(entry.AppID, entry.TenantID, entry.Original.App)...,
	)
	if errors.Is(err, bkmsapp.ErrAppNotFound) {
		result.Status = StatusConcurrentConflict
		result.Reason = "application changed concurrently; skipped"
		if modelMutated {
			compErr := b.compensateAppModel(ctx, entry)
			if compErr != nil {
				result.Status = StatusFailed
				result.Reason = fmt.Sprintf(
					"application concurrent conflict and model compensation failed: %v",
					compErr,
				)
				return result, errors.Wrapf(compErr, "compensate app_model for app %s", entry.AppID)
			}
			result.Compensated = true
		}
		return result, nil
	}
	if err != nil {
		result.Status = StatusFailed
		result.Reason = err.Error()
		if modelMutated {
			if compErr := b.compensateAppModel(ctx, entry); compErr != nil {
				result.Reason = fmt.Sprintf("%v; app_model compensation failed: %v", err, compErr)
				return result, errors.Wrapf(
					err,
					"update application %s (compensation also failed: %v)",
					entry.AppID,
					compErr,
				)
			}
			result.Compensated = true
		}
		return result, errors.Wrapf(err, "update application %s", entry.AppID)
	}

	result.Status = StatusApplied
	return result, nil
}

func (b *Backfiller) compensateAppModel(ctx context.Context, entry BackupEntry) error {
	orig := entry.Original.Workload
	err := b.modelStore.Update(
		ctx,
		map[string]any{
			"workload.frameworkConfig":        orig.FrameworkConfig,
			"workload.frameworkConfigVersion": orig.FrameworkConfigVersion,
		},
		appModelTargetConds(entry.AppID, entry.TenantID, entry.Target)...,
	)
	if err != nil {
		return errors.Wrapf(err, "rollback app_model %s to original version", entry.AppID)
	}
	return nil
}

func (r *BackfillReport) record(item BackfillItemResult, planned bool) {
	r.TotalConsidered++
	if planned {
		r.PlannedBackfill++
	}
	r.Items = append(r.Items, item)
	r.ByStatus[item.Status]++
	switch item.Status {
	case StatusApplied:
		r.Applied++
	case StatusDryRun:
		r.DryRun++
	case StatusAlreadyMigrated:
		r.AlreadyMigrated++
	case StatusSkipped:
		r.Skipped++
	case StatusConflict:
		r.Conflicts++
	case StatusConcurrentConflict:
		r.ConcurrentConflict++
	case StatusFailed:
		r.Failed++
	}
}

func appOriginalConds(appID, tenantID string, orig AppOriginalState) []store.Opt {
	return []store.Opt{
		bkmsapp.ByID(appID),
		store.TenantOf(tenantID),
		store.Where("type", orig.Type),
		store.Where("framework", emptyOrExactString(orig.Framework)),
		store.Where("language", emptyOrExactString(orig.Language)),
		store.Where("trpcSpec.language", emptyOrExactString(orig.TrpcSpecLanguage)),
	}
}

func appTargetConds(appID, tenantID string, target *TargetState) []store.Opt {
	return []store.Opt{
		bkmsapp.ByID(appID),
		store.TenantOf(tenantID),
		store.Where("type", target.AppType),
		store.Where("framework", target.Framework),
		store.Where("language", target.Language),
	}
}

func appModelOriginalConds(appID, tenantID string, orig WorkloadOriginalState) []store.Opt {
	return []store.Opt{
		appmodel.ByApp(appID),
		store.TenantOf(tenantID),
		store.Where("workload.type", emptyOrExactString(orig.Type)),
		store.Where("workload.frameworkConfig", emptyOrExactMap(orig.FrameworkConfig)),
		store.Where("workload.frameworkConfigVersion", zeroOrExactInt(orig.FrameworkConfigVersion)),
		store.Where("workload.trpcConfig.language", emptyOrExactString(orig.TrpcConfigLanguage)),
	}
}

func appModelTargetConds(appID, tenantID string, target *TargetState) []store.Opt {
	return []store.Opt{
		appmodel.ByApp(appID),
		store.TenantOf(tenantID),
		store.Where("workload.frameworkConfigVersion", target.FrameworkConfigVersion),
		store.Where("workload.frameworkConfig", emptyOrExactMap(target.FrameworkConfig)),
	}
}

// emptyOrExactMap 构造 frameworkConfig 条件：空对象在 BSON 中因 omitempty 可能未落库或为 {}，用 $in 兜底；
// 非空时按原值匹配，避免覆盖并发写入的配置。
func emptyOrExactMap(m map[string]any) any {
	if len(m) == 0 {
		return bson.M{"$in": []any{nil, bson.M{}}}
	}
	return m
}

func emptyOrExactString(v string) any {
	if v == "" {
		return bson.M{"$in": []any{nil, ""}}
	}
	return v
}

func zeroOrExactInt(v int) any {
	if v == 0 {
		return bson.M{"$in": []any{nil, 0}}
	}
	return v
}

func appMatchesTarget(app *bkmsapp.Application, target *TargetState) bool {
	return app != nil && target != nil &&
		app.Type == target.AppType &&
		app.Framework == target.Framework &&
		app.Language == target.Language
}

func modelMatchesTarget(m *appmodel.AppModel, target *TargetState) bool {
	if m == nil || target == nil {
		return false
	}
	if m.Workload.FrameworkConfigVersion != target.FrameworkConfigVersion {
		return false
	}
	return frameworkConfigEqual(m.Workload.FrameworkConfig, target.FrameworkConfig)
}

func appMatchesOriginal(app *bkmsapp.Application, orig AppOriginalState) bool {
	if app == nil {
		return false
	}
	return app.Type == orig.Type &&
		app.Framework == orig.Framework &&
		app.Language == orig.Language
}

func modelMatchesOriginal(m *appmodel.AppModel, orig WorkloadOriginalState) bool {
	if m == nil {
		return !orig.Present
	}
	if m.Workload.FrameworkConfigVersion != orig.FrameworkConfigVersion {
		return false
	}
	return frameworkConfigEqual(m.Workload.FrameworkConfig, orig.FrameworkConfig)
}

// frameworkConfigEqual 比较两份 frameworkConfig 是否等价。
// 当前 v1 下各框架配置均为空对象（nil 与 {} 视为等价）；使用 reflect.DeepEqual 避免脏数据中出现嵌套 map/slice 时 panic。
func frameworkConfigEqual(a, b map[string]any) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b)
}

func joinIssueCodes(issues []Issue) string {
	if len(issues) == 0 {
		return ""
	}
	out := issues[0].Code
	for i := 1; i < len(issues); i++ {
		out += "," + issues[i].Code
	}
	return out
}
