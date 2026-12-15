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
	"path"

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
)

// Verifier 核对 M8 存量回填后的数据库状态是否满足全部退出门槛。
//
// 核对项：
//   - 无残留 legacy type（trpc / taf）
//   - 所有 bkmsApp 通过 ValidateStack（无目录外语言、无空语言、组合合法）且 Inspect 无阻塞冲突
//   - 所有 bkmsApp 均有 AppModel，且 frameworkConfigVersion == 1、严格解码通过
//   - 框架 def 检查：trpc/taf 恰好一条且挂载路径非空；blank 为 0 条
//   - Helm/Agones 保持原模型且无意外技术栈字段
//   - 若传入备份清单，交叉比对目标完成数、目标技术栈以及回填前后的框架 def 挂载路径一致
//
// 涉及集合：applications、app_models、app_config_file_defs、app_config_files。
type Verifier struct {
	loader *Loader
}

// NewVerifier 构造迁移后核对器。
func NewVerifier(db *mongo.Database) *Verifier {
	return &Verifier{loader: NewLoader(db)}
}

// Verify 执行全量或按范围核对，backup 非空时追加与回填前备份清单的交叉核对。
func (v *Verifier) Verify(
	ctx context.Context,
	filter ScopeFilter,
	backup *BackupManifest,
) (*VerifyReport, error) {
	if backup != nil {
		if err := ValidateManifest(backup); err != nil {
			return nil, err
		}
	}

	loaded, err := v.loader.Load(ctx, filter)
	if err != nil {
		return nil, errors.Wrap(err, "load records for verification")
	}

	report := &VerifyReport{
		TotalApps:   len(loaded.Records),
		ByFramework: map[string]int{},
		ByLanguage:  map[string]int{},
	}

	liveByApp := make(map[string]AppRecord, len(loaded.Records))
	for _, rec := range loaded.Records {
		liveByApp[rec.App.ID] = rec
		verifyLiveRecord(rec, report)
	}

	if backup != nil {
		entries, filterErr := FilterManifestEntries(backup.Entries, filter)
		if filterErr != nil {
			return nil, errors.Wrap(filterErr, "filter backup entries for verification")
		}
		verifyAgainstBackup(entries, liveByApp, report)
	}

	report.Passed = len(report.Failures) == 0
	return report, nil
}

func verifyLiveRecord(rec AppRecord, report *VerifyReport) {
	snap := buildSnapshot(rec)
	inspectReport := appruntime.Inspect(snap)
	orig := buildOriginalState(rec, snap)
	appFailed := false
	addFail := func(code, msg string, fields map[string]string) {
		appFailed = true
		report.Failures = append(report.Failures, VerifyFailure{
			AppID:   rec.App.ID,
			Code:    code,
			Message: msg,
			Fields:  fields,
		})
	}

	// Helm / Agones：保持非 AppModel 管理方式且无意外技术栈字段。
	if appruntime.IsHelmBasedType(rec.App.Type) {
		if inspectReport.Blocking() {
			for _, iss := range inspectReport.Issues {
				if iss.Blocking {
					addFail(iss.Code, iss.Message, iss.Fields)
				}
			}
			report.ConflictApps++
			return
		}
		report.HelmAgonesApps++
		return
	}

	// 残留旧持久化 type（trpc / taf）。
	if rec.App.Type == appruntime.AppTypeTRPC || rec.App.Type == appruntime.AppTypeTAF {
		report.RemainingLegacyApps++
		addFail(
			IssueLegacyTypeRemaining,
			fmt.Sprintf("application still has legacy type %q", rec.App.Type),
			map[string]string{"type": rec.App.Type},
		)
		return
	}

	// 未知类型。
	if rec.App.Type != appruntime.AppTypeBKMSApp {
		report.ConflictApps++
		addFail(
			appruntime.IssueUnknownAppType,
			fmt.Sprintf("unexpected application type %q", rec.App.Type),
			map[string]string{"type": rec.App.Type},
		)
		return
	}

	// 检查 bkmsApp 技术栈合法性（覆盖目录外语言、空语言、非法组合）。
	stack := appruntime.Stack{
		Type:      rec.App.Type,
		Framework: rec.App.Framework,
		Language:  rec.App.Language,
	}
	if err := appruntime.ValidateStack(stack); err != nil {
		if errors.Is(err, appruntime.ErrUnknownLanguage) {
			report.OutOfCatalogLanguageApps++
			addFail(IssueOutOfCatalogLanguage, err.Error(), map[string]string{
				"framework": stack.Framework,
				"language":  stack.Language,
			})
		} else {
			addFail(IssueInvalidStack, err.Error(), map[string]string{
				"framework": stack.Framework,
				"language":  stack.Language,
			})
		}
	}

	// 跨字段冲突检查（例如新旧字段不一致）。
	if inspectReport.Blocking() {
		for _, iss := range inspectReport.Issues {
			if iss.Blocking {
				addFail(iss.Code, iss.Message, iss.Fields)
			}
		}
	}

	// AppModel 与 frameworkConfigVersion / 严格解码检查。
	if rec.Model == nil {
		addFail(IssueMissingAppModelForVerify, "bkmsApp has no AppModel record", nil)
	} else {
		if rec.Model.Workload.FrameworkConfigVersion != appruntime.FrameworkConfigVersionV1 {
			addFail(
				IssueFrameworkConfigVersionMissing,
				fmt.Sprintf("expected frameworkConfigVersion %d, got %d",
					appruntime.FrameworkConfigVersionV1, rec.Model.Workload.FrameworkConfigVersion),
				map[string]string{"version": fmt.Sprint(rec.Model.Workload.FrameworkConfigVersion)},
			)
		} else if stack.Framework != "" {
			if err := DecodeFrameworkConfig(
				stack.Framework, rec.Model.Workload.FrameworkConfig, rec.Model.Workload.FrameworkConfigVersion,
			); err != nil {
				addFail(IssueInvalidFrameworkConfig, err.Error(), map[string]string{"framework": stack.Framework})
			}
		}
	}

	// 框架 def 唯一性与有效挂载路径检查。
	if stack.Framework != "" {
		defIssues := checkFrameworkDefs(stack.Framework, orig)
		hasDefViolation := false
		for _, iss := range defIssues {
			if iss.Blocking {
				hasDefViolation = true
				addFail(iss.Code, iss.Message, iss.Fields)
			}
		}
		if hasDefViolation {
			report.FrameworkDefViolations++
		}
	}

	if appFailed {
		report.ConflictApps++
		return
	}
	report.VerifiedBKMSApps++
	report.ByFramework[stack.Framework]++
	report.ByLanguage[stack.Language]++
}

func verifyAgainstBackup(
	entries []BackupEntry,
	liveByApp map[string]AppRecord,
	report *VerifyReport,
) {
	for _, entry := range entries {
		rec, exists := liveByApp[entry.AppID]
		if !exists {
			if entry.Action == ActionBackfill {
				report.BackupTargetCount++
			}
			report.Failures = append(report.Failures, VerifyFailure{
				AppID:   entry.AppID,
				Code:    IssueBackupAppMissing,
				Message: "application present in backup manifest is missing in database",
			})
			continue
		}

		if entry.Action == ActionSkip {
			if rec.App.Type != entry.Original.App.Type {
				report.Failures = append(report.Failures, VerifyFailure{
					AppID: entry.AppID,
					Code:  IssueBackupHelmTypeChanged,
					Message: fmt.Sprintf(
						"non-appmodel type changed from %q to %q",
						entry.Original.App.Type,
						rec.App.Type,
					),
				})
			}
			continue
		}

		if entry.Action != ActionBackfill || entry.Target == nil {
			continue
		}

		report.BackupTargetCount++
		matched := true
		if !appMatchesTarget(rec.App, entry.Target) || !modelMatchesTarget(rec.Model, entry.Target) {
			matched = false
			report.Failures = append(report.Failures, VerifyFailure{
				AppID:   entry.AppID,
				Code:    IssueBackupTargetMismatch,
				Message: "live application/app_model does not match expected backup target state",
				Fields: map[string]string{
					"expectedType":      entry.Target.AppType,
					"actualType":        rec.App.Type,
					"expectedFramework": entry.Target.Framework,
					"actualFramework":   rec.App.Framework,
					"expectedLanguage":  entry.Target.Language,
					"actualLanguage":    rec.App.Language,
				},
			})
		}

		// 核对每个 AppModel 应用的框架 def 挂载路径 Join(MountDir, Name) 与回填前一致。
		if len(entry.Original.FrameworkDefs) == 1 && entry.Original.FrameworkDefs[0].MountPath != "" {
			expectedMount := entry.Original.FrameworkDefs[0].MountPath
			actualMount := ""
			if len(rec.FrameworkDefs) == 1 && rec.FrameworkDefs[0].MountDir != "" && rec.FrameworkDefs[0].Name != "" {
				actualMount = path.Join(rec.FrameworkDefs[0].MountDir, rec.FrameworkDefs[0].Name)
			}
			if actualMount != expectedMount {
				matched = false
				report.MountPathMismatches++
				report.Failures = append(report.Failures, VerifyFailure{
					AppID:   entry.AppID,
					Code:    IssueBackupMountPathMismatch,
					Message: "framework def mount path drifted after backfill",
					Fields: map[string]string{
						"expectedMountPath": expectedMount,
						"actualMountPath":   actualMount,
					},
				})
			}
		}

		if matched {
			report.BackupVerifiedCount++
		}
	}
}
