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
	"fmt"
	"path"
	"slices"

	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/datatype"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/capability/frameworkfile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/framework/blank"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/framework/taf"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/framework/trpc"
)

// ValidatePlanOptions 校验计划选项合法性，防止传入不在目录中的 TAF 语言。
func ValidatePlanOptions(opts PlanOptions) error {
	if opts.TAFLanguage == "" {
		return nil
	}
	err := appruntime.ValidateStack(appruntime.Stack{
		Type:      appruntime.AppTypeBKMSApp,
		Framework: appruntime.FrameworkTAF,
		Language:  opts.TAFLanguage,
	})
	if err != nil {
		return errors.Wrapf(err, "invalid tafLanguage %q", opts.TAFLanguage)
	}
	return nil
}

// BuildPlan 基于已加载记录生成完整迁移计划与汇总报告，纯函数、不访问数据库。
func BuildPlan(
	loaded *LoadResult,
	filter ScopeFilter,
	opts PlanOptions,
	sampleLimit int,
) (*MigrationPlan, error) {
	if err := ValidatePlanOptions(opts); err != nil {
		return nil, err
	}
	if sampleLimit <= 0 {
		sampleLimit = 20
	}

	plans := make([]AppPlan, 0, len(loaded.Records))
	for _, rec := range loaded.Records {
		plans = append(plans, PlanApp(rec, opts))
	}
	summary := summarizePlans(plans, loaded.OrphanAppModelIDs, sampleLimit)
	return &MigrationPlan{
		Filter:  filter,
		Options: opts,
		Summary: summary,
		Plans:   plans,
	}, nil
}

// PlanApp 为单个应用计算迁移计划（纯函数）。
func PlanApp(rec AppRecord, opts PlanOptions) AppPlan {
	snap := buildSnapshot(rec)
	report := appruntime.Inspect(snap)

	original := buildOriginalState(rec, snap)
	plan := AppPlan{
		AppID:       rec.App.ID,
		TenantID:    rec.App.TenantID,
		WorkspaceID: rec.App.WorkspaceID,
		AppName:     rec.App.Name,
		Sources:     report.Sources,
		Original:    original,
	}

	// Helm / Agones 不改模型，只核对是否存在意外技术栈字段。
	if appruntime.IsHelmBasedType(rec.App.Type) {
		plan.Issues = convertInspectIssues(report.Issues)
		if plan.Blocking() {
			plan.Action = ActionConflict
		} else {
			plan.Action = ActionSkip
		}
		return plan
	}

	// 未知或空类型：直接沿用 Inspect 的阻塞问题。
	if !appruntime.IsAppModelType(rec.App.Type) {
		plan.Issues = convertInspectIssues(report.Issues)
		plan.Action = ActionConflict
		return plan
	}

	// AppModel 类应用：先合并 Inspect 的问题，再处理显式 TAF 语言、frameworkConfig 校验、框架 def 与残留 fileContent。
	targetFramework := report.Stack.Framework
	targetLanguage := report.Stack.Language

	issues := make([]Issue, 0, len(report.Issues)+4)
	for _, iss := range report.Issues {
		// 存量 TAF 缺少 language 时，由 opts.TAFLanguage 显式决断，不静默猜测。
		if iss.Code == appruntime.IssueIncompleteLanguage && targetFramework == appruntime.FrameworkTAF &&
			!iss.Blocking {
			if opts.TAFLanguage != "" {
				targetLanguage = opts.TAFLanguage
				plan.Sources.LanguageFrom = "option.taf_language"
				continue
			}
			issues = append(issues, Issue{
				Code:     IssueTAFLanguageRequired,
				Blocking: true,
				Message:  "legacy TAF app has no language; pass --taf-language=cpp after confirming inventory",
				Fields:   map[string]string{"framework": targetFramework, "type": rec.App.Type},
			})
			continue
		}
		issues = append(issues, Issue{
			Code:     iss.Code,
			Blocking: iss.Blocking,
			Message:  iss.Message,
			Fields:   datatype.CloneMap(iss.Fields),
		})
	}

	// 若补齐了 TAF language，再次通过目录校验确认组合合法。
	if targetFramework != "" && targetLanguage != "" && plan.Sources.LanguageFrom == "option.taf_language" {
		if err := appruntime.ValidateStack(appruntime.Stack{
			Type:      appruntime.AppTypeBKMSApp,
			Framework: targetFramework,
			Language:  targetLanguage,
		}); err != nil {
			issues = append(issues, Issue{
				Code:     appruntime.IssueInvalidCombination,
				Blocking: true,
				Message:  err.Error(),
				Fields:   map[string]string{"framework": targetFramework, "language": targetLanguage},
			})
		}
	}

	// 严格校验持久化在 Workload 上的 frameworkConfig（文件名与目录已收敛到 def，当前 v1 为空对象）。
	targetCfg := map[string]any{}
	if rec.Model != nil && targetFramework != "" {
		persistedCfg := rec.Model.Workload.FrameworkConfig
		if len(persistedCfg) > 0 {
			if err := DecodeFrameworkConfig(targetFramework, persistedCfg, appruntime.FrameworkConfigVersionV1); err != nil {
				issues = append(issues, Issue{
					Code:     IssueInvalidFrameworkConfig,
					Blocking: true,
					Message:  fmt.Sprintf("persisted frameworkConfig failed strict decode: %v", err),
					Fields:   map[string]string{"framework": targetFramework},
				})
			} else {
				targetCfg = datatype.CloneMap(persistedCfg)
			}
		}
	}

	// 核对框架配置文件 def 与残留挂载元信息、残留 fileContent。
	if targetFramework != "" {
		defIssues := checkFrameworkDefs(targetFramework, original)
		issues = append(issues, defIssues...)

		fcStatus, fcIssue := checkLegacyFileContent(rec, targetFramework)
		plan.Original.FileContentStatus = fcStatus
		if fcIssue != nil {
			issues = append(issues, *fcIssue)
		}
	}

	plan.Issues = issues
	if plan.Blocking() {
		plan.Action = ActionConflict
		return plan
	}

	plan.Target = &TargetState{
		AppType:                appruntime.AppTypeBKMSApp,
		Framework:              targetFramework,
		Language:               targetLanguage,
		FrameworkConfig:        targetCfg,
		FrameworkConfigVersion: appruntime.FrameworkConfigVersionV1,
	}

	if isAlreadyMigrated(rec, plan.Target) {
		plan.Action = ActionAlreadyMigrated
	} else {
		plan.Action = ActionBackfill
	}
	return plan
}

// DecodeFrameworkConfig 按框架调用对应适配器的严格解码器，与 lifecycle 保持一致。
func DecodeFrameworkConfig(framework string, cfg map[string]any, version int) error {
	if cfg == nil {
		cfg = map[string]any{}
	}
	switch framework {
	case appruntime.FrameworkTRPC:
		_, err := trpc.DecodeConfig(cfg, version)
		return err
	case appruntime.FrameworkTAF:
		_, err := taf.DecodeConfig(cfg, version)
		return err
	case appruntime.FrameworkBlank:
		_, err := blank.DecodeConfig(cfg, version)
		return err
	default:
		return errors.Wrapf(appruntime.ErrUnknownFramework, "decode frameworkConfig for %q", framework)
	}
}

func buildSnapshot(rec AppRecord) appruntime.Snapshot {
	snap := rec.App.RuntimeSnapshot()
	if rec.Model != nil {
		rec.Model.Workload.FillSnapshot(&snap)
	} else if appruntime.IsAppModelType(rec.App.Type) {
		snap.AppModelMissing = true
	}
	return snap
}

func buildOriginalState(rec AppRecord, snap appruntime.Snapshot) OriginalState {
	defs := make([]FrameworkDefMount, 0, len(rec.FrameworkDefs))
	for _, def := range rec.FrameworkDefs {
		mountPath := ""
		if def.MountDir != "" && def.Name != "" {
			mountPath = path.Join(def.MountDir, def.Name)
		}
		defs = append(defs, FrameworkDefMount{
			DefID:     def.ID.Hex(),
			Name:      def.Name,
			MountDir:  def.MountDir,
			MountPath: mountPath,
		})
	}

	state := OriginalState{
		App: AppOriginalState{
			Type:             snap.AppType,
			Framework:        snap.Framework,
			Language:         snap.Language,
			TrpcSpecLanguage: snap.TrpcSpecLanguage,
		},
		FrameworkDefs: defs,
	}
	if rec.Model != nil {
		state.Workload = WorkloadOriginalState{
			Present:                true,
			Type:                   snap.WorkloadType,
			FrameworkConfig:        datatype.CloneMap(snap.FrameworkConfig),
			FrameworkConfigVersion: snap.FrameworkConfigVersion,
			TrpcConfigLanguage:     snap.TrpcConfigLanguage,
			TrpcFileName:           snap.TrpcFileName,
			TrpcFilePath:           snap.TrpcFilePath,
			TafFileName:            snap.TafFileName,
			TafFilePath:            snap.TafFilePath,
			HasTrpcFileContent:     snap.HasTrpcFileContent,
			HasTafFileContent:      snap.HasTafFileContent,
		}
	}
	return state
}

func convertInspectIssues(in []appruntime.Issue) []Issue {
	if len(in) == 0 {
		return nil
	}
	out := make([]Issue, 0, len(in))
	for _, iss := range in {
		out = append(out, Issue{
			Code:     iss.Code,
			Blocking: iss.Blocking,
			Message:  iss.Message,
			Fields:   datatype.CloneMap(iss.Fields),
		})
	}
	return out
}

func checkFrameworkDefs(framework string, orig OriginalState) []Issue {
	supportsFrameworkFile := frameworkfile.Spec.ResolveStack(appruntime.Stack{
		Type:      appruntime.AppTypeBKMSApp,
		Framework: framework,
	}).Supported

	defs := orig.FrameworkDefs
	if !supportsFrameworkFile {
		if len(defs) > 0 {
			return []Issue{{
				Code:     IssueUnexpectedFrameworkDef,
				Blocking: true,
				Message: fmt.Sprintf(
					"framework %q does not support framework config defs, found %d",
					framework,
					len(defs),
				),
				Fields: map[string]string{"framework": framework, "defCount": fmt.Sprint(len(defs))},
			}}
		}
		return nil
	}

	var issues []Issue
	switch {
	case len(defs) == 0:
		issues = append(issues, Issue{
			Code:     IssueMissingFrameworkDef,
			Blocking: true,
			Message:  "appmodel application has no framework config def",
			Fields:   map[string]string{"framework": framework},
		})
	case len(defs) > 1:
		issues = append(issues, Issue{
			Code:     IssueMultipleFrameworkDefs,
			Blocking: true,
			Message: fmt.Sprintf(
				"found %d framework config defs; run repair_trpc_taf_framework_defs first",
				len(defs),
			),
			Fields: map[string]string{"framework": framework, "defCount": fmt.Sprint(len(defs))},
		})
	default:
		if defs[0].Name == "" || defs[0].MountDir == "" {
			issues = append(issues, Issue{
				Code:     IssueEmptyFrameworkDefMount,
				Blocking: true,
				Message:  "framework config def has empty name or mountDir",
				Fields: map[string]string{
					"defID":    defs[0].DefID,
					"name":     defs[0].Name,
					"mountDir": defs[0].MountDir,
				},
			})
		}
	}

	// 检查 000021 是否留有未清理的旧 fileName/filePath 字段。
	legacyName, legacyPath := legacyFileMetaOf(framework, orig.Workload)
	if legacyName != "" || legacyPath != "" {
		if len(defs) == 1 && defs[0].MountPath != "" && legacyName != "" && legacyPath != "" {
			legacyMount := path.Join(appcfg.NormalizeMountDir(legacyPath), legacyName)
			if legacyMount != defs[0].MountPath {
				issues = append(issues, Issue{
					Code:     IssueLegacyFileMetaMismatch,
					Blocking: true,
					Message:  "legacy app_models fileName/filePath differs from framework def mount path",
					Fields:   map[string]string{"legacyMountPath": legacyMount, "defMountPath": defs[0].MountPath},
				})
				return issues
			}
		}
		// 单 def 且路径一致（或 000021 未清旧字段）时记为提示项，若多 def 已在上方阻塞。
		issues = append(issues, Issue{
			Code:     IssueLegacyFileMetaRemaining,
			Blocking: len(defs) != 1 || legacyName == "" || legacyPath == "",
			Message:  "legacy workload fileName/filePath still present on app_models (check migration 000021)",
			Fields:   map[string]string{"legacyFileName": legacyName, "legacyFilePath": legacyPath},
		})
	}
	return issues
}

func legacyFileMetaOf(framework string, w WorkloadOriginalState) (fileName, filePath string) {
	switch framework {
	case appruntime.FrameworkTRPC:
		return w.TrpcFileName, w.TrpcFilePath
	case appruntime.FrameworkTAF:
		return w.TafFileName, w.TafFilePath
	default:
		return "", ""
	}
}

func checkLegacyFileContent(rec AppRecord, framework string) (FileContentStatus, *Issue) {
	if rec.Model == nil {
		return FileContentNone, nil
	}
	var legacyContent string
	switch framework {
	case appruntime.FrameworkTRPC:
		legacyContent = rec.Model.Workload.TrpcConfig.FileContent
	case appruntime.FrameworkTAF:
		legacyContent = rec.Model.Workload.TafConfig.FileContent
	}
	if legacyContent == "" {
		return FileContentNone, nil
	}

	defIDSet := lo.SliceToMap(rec.FrameworkDefs, func(d appcfg.AppConfigFileDef) (string, struct{}) {
		return d.ID.Hex(), struct{}{}
	})
	var canonicalContent *string
	for _, f := range rec.DefaultFrameworkFiles {
		if f.EnvName != appcfg.EnvNameDefault {
			continue
		}
		if _, ok := defIDSet[f.DefID.Hex()]; !ok {
			continue
		}
		if f.Content != nil && *f.Content != "" {
			canonicalContent = f.Content
			break
		}
	}

	if canonicalContent == nil {
		return FileContentCanonicalMissing, &Issue{
			Code:     IssueLegacyFileContentNoCanonical,
			Blocking: true,
			Message:  "legacy workload fileContent is non-empty but canonical default app_config_files has no content",
			Fields:   map[string]string{"framework": framework},
		}
	}
	if *canonicalContent == legacyContent {
		return FileContentCanonicalMatches, nil
	}
	// 运行时渲染已长期以 app_config_files 为准，此处提示但不阻断回填，保留旧字段待 M9 清理前复核。
	return FileContentCanonicalDiffers, &Issue{
		Code:     IssueLegacyFileContentDiffers,
		Blocking: false,
		Message:  "legacy workload fileContent differs from canonical default app_config_files (canonical wins)",
		Fields:   map[string]string{"framework": framework},
	}
}

func isAlreadyMigrated(rec AppRecord, target *TargetState) bool {
	if rec.App == nil || rec.Model == nil || target == nil {
		return false
	}
	return rec.App.Type == target.AppType &&
		rec.App.Framework == target.Framework &&
		rec.App.Language == target.Language &&
		rec.Model.Workload.FrameworkConfigVersion == target.FrameworkConfigVersion
}

func summarizePlans(plans []AppPlan, orphanModelIDs []string, sampleLimit int) ScanSummary {
	summary := ScanSummary{
		Total:             len(plans),
		ByPersistedType:   map[string]int{},
		ByAction:          map[Action]int{},
		ByTargetFramework: map[string]int{},
		ByTargetLanguage:  map[string]int{},
		ByIssue:           map[string]int{},
		OrphanAppModelIDs: slices.Clone(orphanModelIDs),
	}

	for _, p := range plans {
		summary.ByPersistedType[p.Original.App.Type]++
		summary.ByAction[p.Action]++
		if p.Target != nil {
			summary.ByTargetFramework[p.Target.Framework]++
			summary.ByTargetLanguage[p.Target.Language]++
		}
		if p.Blocking() {
			summary.Blocking++
		}
		if appruntime.IsAppModelType(p.Original.App.Type) && p.Original.Workload.Present &&
			p.Original.Workload.Type == "" {
			summary.EmptyWorkloadTypeApps++
		}
		if p.Original.Workload.HasTrpcFileContent || p.Original.Workload.HasTafFileContent {
			summary.LegacyFileContentApps++
		}
		if p.Original.Workload.TrpcFileName != "" || p.Original.Workload.TrpcFilePath != "" ||
			p.Original.Workload.TafFileName != "" || p.Original.Workload.TafFilePath != "" {
			summary.LegacyFileMetaApps++
		}

		codes := make([]string, 0, len(p.Issues))
		hasDefAnomaly := false
		for _, iss := range p.Issues {
			summary.ByIssue[iss.Code]++
			codes = append(codes, iss.Code)
			if isFrameworkDefIssue(iss.Code) {
				hasDefAnomaly = true
			}
		}
		if hasDefAnomaly {
			summary.FrameworkDefAnomalies++
		}
		if len(codes) == 0 || len(summary.Samples) >= sampleLimit {
			continue
		}
		sample := ScanSample{
			AppID:              p.AppID,
			WorkspaceID:        p.WorkspaceID,
			PersistedType:      p.Original.App.Type,
			Action:             p.Action,
			IssueCodes:         codes,
			FrameworkDefCount:  len(p.Original.FrameworkDefs),
			HasTrpcFileContent: p.Original.Workload.HasTrpcFileContent,
			HasTafFileContent:  p.Original.Workload.HasTafFileContent,
			FileContentStatus:  p.Original.FileContentStatus,
		}
		if p.Target != nil {
			sample.TargetFramework = p.Target.Framework
			sample.TargetLanguage = p.Target.Language
		}
		summary.Samples = append(summary.Samples, sample)
	}
	return summary
}

func isFrameworkDefIssue(code string) bool {
	switch code {
	case IssueMissingFrameworkDef,
		IssueMultipleFrameworkDefs,
		IssueEmptyFrameworkDefMount,
		IssueUnexpectedFrameworkDef:
		return true
	default:
		return false
	}
}
