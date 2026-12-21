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

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
)

// Restorer 基于备份清单执行条件回滚。
//
// 安全边界：
//   - 只处理备份清单中 Action == backfill 的应用，永不降级新建 blank 或修改 Helm/Agones
//   - 按「先恢复 applications、再恢复 app_models」的逆序执行
//   - 仅当当前技术栈 / frameworkConfig 字段仍等于迁移目标值时才写回，不覆盖迁移后的用户编辑
//   - 仅通过 $set/$unset 修改迁移涉及的字段，不覆盖 displayName、command、envVars、components 等用户字段
//
// 涉及集合：applications、app_models。
type Restorer struct {
	loader     *Loader
	appStore   *bkmsapp.ApplicationStore
	modelStore *appmodel.AppModelStore
}

// NewRestorer 构造条件回滚执行器。
func NewRestorer(db *mongo.Database) *Restorer {
	return &Restorer{
		loader:     NewLoader(db),
		appStore:   store.Of(db, bkmsapp.AppMeta),
		modelStore: store.Of(db, appmodel.AppModelMeta),
	}
}

// Run 执行条件回滚或 dry-run 预览。
func (r *Restorer) Run(
	ctx context.Context,
	manifest *BackupManifest,
	opts RestoreOptions,
) (*RestoreReport, error) {
	if err := ValidateManifest(manifest); err != nil {
		return nil, err
	}
	entries, err := FilterManifestEntries(manifest.Entries, opts.Filter)
	if err != nil {
		return nil, errors.Wrap(err, "filter manifest entries for restore")
	}

	report := &RestoreReport{
		Execute:  opts.Execute,
		Items:    make([]RestoreItemResult, 0, len(entries)),
		ByStatus: map[ExecutionStatus]int{},
	}

	var firstErr error
	for _, entry := range entries {
		item, procErr := r.processEntry(ctx, entry, opts.Execute)
		report.record(item)
		if procErr != nil {
			if firstErr == nil {
				firstErr = errors.Wrapf(procErr, "restore app %s", entry.AppID)
			}
			if opts.StopOnError {
				return report, errors.Wrapf(procErr, "restore app %s", entry.AppID)
			}
		}
	}
	if report.Failed > 0 {
		if firstErr != nil {
			return report, errors.Wrapf(firstErr, "restore finished with %d failure(s)", report.Failed)
		}
		return report, errors.Errorf("restore finished with %d failure(s)", report.Failed)
	}
	return report, nil
}

func (r *Restorer) processEntry(
	ctx context.Context,
	entry BackupEntry,
	execute bool,
) (RestoreItemResult, error) {
	base := RestoreItemResult{
		AppID:       entry.AppID,
		TenantID:    entry.TenantID,
		WorkspaceID: entry.WorkspaceID,
	}

	if entry.Action != ActionBackfill || entry.Target == nil {
		base.Status = StatusNotApplicable
		base.Reason = fmt.Sprintf("backup action was %q", entry.Action)
		return base, nil
	}

	liveApp, liveModel, err := r.loader.LoadOne(ctx, entry.AppID, entry.TenantID)
	if err != nil {
		if errors.Is(err, bkmsapp.ErrAppNotFound) {
			base.Status = StatusSkippedModified
			base.Reason = "application no longer exists"
			return base, nil
		}
		base.Status = StatusFailed
		base.Reason = err.Error()
		return base, errors.Wrapf(err, "load current state of app %s for restore", entry.AppID)
	}
	if liveModel == nil {
		base.Status = StatusSkippedModified
		base.Reason = "app_model no longer exists"
		return base, nil
	}

	// 幂等判定：已经处于备份时的原始字段状态。
	if appMatchesOriginal(liveApp, entry.Original.App) && modelMatchesOriginal(liveModel, entry.Original.Workload) {
		base.Status = StatusAlreadyRestored
		return base, nil
	}

	// 允许两种可安全回滚状态：
	// 1. 两个集合都仍处于迁移后的 target 状态（常规回滚）
	// 2. Application 已恢复为 original，AppModel 仍为 target（上次中断后的续跑）
	appAtOrig := appMatchesOriginal(liveApp, entry.Original.App)
	appAtTarget := appMatchesTarget(liveApp, entry.Target)
	modelAtTarget := modelMatchesTarget(liveModel, entry.Target)
	if !modelAtTarget || (!appAtTarget && !appAtOrig) {
		base.Status = StatusSkippedModified
		base.Reason = "current fields diverged from migrated target; refusing to overwrite"
		return base, nil
	}

	if !execute {
		base.Status = StatusDryRun
		return base, nil
	}

	return r.applyRestore(ctx, entry, appAtOrig, base)
}

func (r *Restorer) applyRestore(
	ctx context.Context,
	entry BackupEntry,
	appAlreadyAtOrig bool,
	result RestoreItemResult,
) (RestoreItemResult, error) {
	appMutated := false
	if !appAlreadyAtOrig {
		err := r.appStore.Update(
			ctx,
			map[string]any{
				"type":      entry.Original.App.Type,
				"framework": entry.Original.App.Framework,
				"language":  entry.Original.App.Language,
			},
			appTargetConds(entry.AppID, entry.TenantID, entry.Target)...,
		)
		if errors.Is(err, bkmsapp.ErrAppNotFound) {
			result.Status = StatusSkippedModified
			result.Reason = "application modified concurrently before restore"
			return result, nil
		}
		if err != nil {
			result.Status = StatusFailed
			result.Reason = err.Error()
			return result, errors.Wrapf(err, "restore application %s", entry.AppID)
		}
		appMutated = true
	}

	origModel := entry.Original.Workload
	err := r.modelStore.Update(
		ctx,
		map[string]any{
			"workload.frameworkConfig":        origModel.FrameworkConfig,
			"workload.frameworkConfigVersion": origModel.FrameworkConfigVersion,
		},
		appModelTargetConds(entry.AppID, entry.TenantID, entry.Target)...,
	)
	if errors.Is(err, appmodel.ErrAppModelNotFound) {
		result.Status = StatusSkippedModified
		result.Reason = "app_model modified concurrently before restore"
		if appMutated {
			compErr := r.compensateApplication(ctx, entry)
			if compErr != nil {
				result.Status = StatusFailed
				result.Reason = fmt.Sprintf("app_model concurrent conflict and app compensation failed: %v", compErr)
				return result, errors.Wrapf(compErr, "compensate application %s", entry.AppID)
			}
			result.Compensated = true
		}
		return result, nil
	}
	if err != nil {
		result.Status = StatusFailed
		result.Reason = err.Error()
		if appMutated {
			if compErr := r.compensateApplication(ctx, entry); compErr != nil {
				result.Reason = fmt.Sprintf("%v; application compensation failed: %v", err, compErr)
				return result, errors.Wrapf(
					err,
					"restore app_model %s (compensation also failed: %v)",
					entry.AppID,
					compErr,
				)
			}
			result.Compensated = true
		}
		return result, errors.Wrapf(err, "restore app_model %s", entry.AppID)
	}

	result.Status = StatusApplied
	return result, nil
}

func (r *Restorer) compensateApplication(ctx context.Context, entry BackupEntry) error {
	err := r.appStore.Update(
		ctx,
		map[string]any{
			"type":      entry.Target.AppType,
			"framework": entry.Target.Framework,
			"language":  entry.Target.Language,
		},
		appOriginalConds(entry.AppID, entry.TenantID, entry.Original.App)...,
	)
	if err != nil {
		return errors.Wrapf(err, "re-apply target fields on application %s", entry.AppID)
	}
	return nil
}

func (r *RestoreReport) record(item RestoreItemResult) {
	r.TotalEntries++
	r.Items = append(r.Items, item)
	r.ByStatus[item.Status]++
	switch item.Status {
	case StatusApplied:
		r.Applied++
	case StatusDryRun:
		r.DryRun++
	case StatusAlreadyRestored:
		r.AlreadyRestored++
	case StatusSkippedModified:
		r.SkippedModified++
	case StatusNotApplicable:
		r.NotApplicable++
	case StatusFailed:
		r.Failed++
	}
}
