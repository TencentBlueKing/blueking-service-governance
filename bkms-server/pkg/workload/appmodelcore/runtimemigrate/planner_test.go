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

package runtimemigrate_test

import (
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/runtimemigrate"
)

func makeDef(appID, name, mountDir string) appcfg.AppConfigFileDef {
	return appcfg.AppConfigFileDef{
		ID:         bson.NewObjectID(),
		AppID:      appID,
		Name:       name,
		MountDir:   mountDir,
		ConfigKind: appcfg.ConfigKindFramework,
	}
}

var _ = Describe("Planner", func() {
	Describe("ValidatePlanOptions", func() {
		It("accepts empty and cpp TAF language, and rejects invalid combinations", func() {
			Expect(runtimemigrate.ValidatePlanOptions(runtimemigrate.PlanOptions{})).To(Succeed())
			Expect(runtimemigrate.ValidatePlanOptions(runtimemigrate.PlanOptions{TAFLanguage: "cpp"})).To(Succeed())
			Expect(
				runtimemigrate.ValidatePlanOptions(runtimemigrate.PlanOptions{TAFLanguage: "go"}),
			).To(HaveOccurred())
			Expect(
				runtimemigrate.ValidatePlanOptions(runtimemigrate.PlanOptions{TAFLanguage: "java"}),
			).To(HaveOccurred())
		})
	})

	Describe("PlanApp", func() {
		Context("legacy tRPC applications", func() {
			It("plans backfill when both language sources agree", func() {
				rec := runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:          "trpc-go-1",
						TenantID:    "default",
						WorkspaceID: "ws-1",
						Name:        "trpc-go-1",
						Type:        bkmsapp.AppTypeTRPC,
						TrpcSpec:    &bkmsapp.TrpcSpec{Language: "go"},
					},
					Model: &appmodel.AppModel{
						AppID: "trpc-go-1",
						Workload: appmodel.Workload{
							Type:       appmodel.WorkloadTypeTrpc,
							TrpcConfig: appmodel.TrpcConfig{Language: "go"},
						},
					},
					FrameworkDefs: []appcfg.AppConfigFileDef{
						makeDef("trpc-go-1", "trpc_go.yaml", "/usr/local/trpc/bin"),
					},
				}

				plan := runtimemigrate.PlanApp(rec, runtimemigrate.PlanOptions{})
				Expect(plan.Action).To(Equal(runtimemigrate.ActionBackfill))
				Expect(plan.Blocking()).To(BeFalse())
				Expect(plan.Target).NotTo(BeNil())
				Expect(plan.Target.AppType).To(Equal(appruntime.AppTypeBKMSApp))
				Expect(plan.Target.Framework).To(Equal(appruntime.FrameworkTRPC))
				Expect(plan.Target.Language).To(Equal(appruntime.LanguageGo))
				Expect(plan.Target.FrameworkConfigVersion).To(Equal(appruntime.FrameworkConfigVersionV1))
				Expect(plan.Original.FrameworkDefs).To(HaveLen(1))
				Expect(plan.Original.FrameworkDefs[0].MountPath).To(Equal("/usr/local/trpc/bin/trpc_go.yaml"))
			})

			It("plans backfill when only workload.trpcConfig.language is populated", func() {
				rec := runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:       "trpc-cpp-1",
						TenantID: "default",
						Type:     bkmsapp.AppTypeTRPC,
					},
					Model: &appmodel.AppModel{
						AppID: "trpc-cpp-1",
						Workload: appmodel.Workload{
							Type:       appmodel.WorkloadTypeTrpc,
							TrpcConfig: appmodel.TrpcConfig{Language: "cpp"},
						},
					},
					FrameworkDefs: []appcfg.AppConfigFileDef{
						makeDef("trpc-cpp-1", "trpc_cpp.yaml", "/usr/local/trpc/bin"),
					},
				}

				plan := runtimemigrate.PlanApp(rec, runtimemigrate.PlanOptions{})
				Expect(plan.Action).To(Equal(runtimemigrate.ActionBackfill))
				Expect(plan.Target.Language).To(Equal(appruntime.LanguageCpp))
				Expect(plan.Sources.LanguageFrom).To(Equal("workload.trpcConfig.language"))
			})

			It("marks dual language conflict as blocking conflict", func() {
				rec := runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:       "trpc-conflict",
						TenantID: "default",
						Type:     bkmsapp.AppTypeTRPC,
						TrpcSpec: &bkmsapp.TrpcSpec{Language: "go"},
					},
					Model: &appmodel.AppModel{
						AppID: "trpc-conflict",
						Workload: appmodel.Workload{
							Type:       appmodel.WorkloadTypeTrpc,
							TrpcConfig: appmodel.TrpcConfig{Language: "cpp"},
						},
					},
					FrameworkDefs: []appcfg.AppConfigFileDef{
						makeDef("trpc-conflict", "trpc_go.yaml", "/usr/local/trpc/bin"),
					},
				}

				plan := runtimemigrate.PlanApp(rec, runtimemigrate.PlanOptions{})
				Expect(plan.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(plan.Target).To(BeNil())
				Expect(lo.Map(plan.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(appruntime.IssueLanguageConflict))
			})

			It("marks out-of-catalog language as blocking conflict", func() {
				rec := runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:       "trpc-java",
						TenantID: "default",
						Type:     bkmsapp.AppTypeTRPC,
						TrpcSpec: &bkmsapp.TrpcSpec{Language: "java"},
					},
					Model: &appmodel.AppModel{
						AppID: "trpc-java",
						Workload: appmodel.Workload{
							Type:       appmodel.WorkloadTypeTrpc,
							TrpcConfig: appmodel.TrpcConfig{Language: "java"},
						},
					},
					FrameworkDefs: []appcfg.AppConfigFileDef{makeDef("trpc-java", "trpc.yaml", "/usr/local/trpc/bin")},
				}

				plan := runtimemigrate.PlanApp(rec, runtimemigrate.PlanOptions{})
				Expect(plan.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(lo.Map(plan.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(appruntime.IssueUnknownLanguage))
			})
		})

		Context("legacy TAF applications", func() {
			It("blocks backfill when TAF language is empty and option is not provided", func() {
				rec := runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:       "taf-1",
						TenantID: "default",
						Type:     bkmsapp.AppTypeTAF,
					},
					Model: &appmodel.AppModel{
						AppID:    "taf-1",
						Workload: appmodel.Workload{Type: appmodel.WorkloadTypeTaf},
					},
					FrameworkDefs: []appcfg.AppConfigFileDef{makeDef("taf-1", "config.conf", "/usr/local/taf/conf")},
				}

				plan := runtimemigrate.PlanApp(rec, runtimemigrate.PlanOptions{})
				Expect(plan.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(lo.Map(plan.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(runtimemigrate.IssueTAFLanguageRequired))
			})

			It("plans backfill with explicit --taf-language=cpp", func() {
				rec := runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:       "taf-1",
						TenantID: "default",
						Type:     bkmsapp.AppTypeTAF,
					},
					Model: &appmodel.AppModel{
						AppID:    "taf-1",
						Workload: appmodel.Workload{Type: appmodel.WorkloadTypeTaf},
					},
					FrameworkDefs: []appcfg.AppConfigFileDef{makeDef("taf-1", "config.conf", "/usr/local/taf/conf")},
				}

				plan := runtimemigrate.PlanApp(rec, runtimemigrate.PlanOptions{TAFLanguage: "cpp"})
				Expect(plan.Action).To(Equal(runtimemigrate.ActionBackfill))
				Expect(plan.Target.Framework).To(Equal(appruntime.FrameworkTAF))
				Expect(plan.Target.Language).To(Equal(appruntime.LanguageCpp))
				Expect(plan.Sources.LanguageFrom).To(Equal("option.taf_language"))
			})
		})

		Context("already migrated, blank, and non-appmodel applications", func() {
			It("marks native blank bkmsApp with 0 framework defs as already_migrated", func() {
				rec := runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:        "blank-py",
						TenantID:  "default",
						Type:      bkmsapp.AppTypeBKMSApp,
						Framework: appruntime.FrameworkBlank,
						Language:  appruntime.LanguagePython,
					},
					Model: &appmodel.AppModel{
						AppID: "blank-py",
						Workload: appmodel.Workload{
							FrameworkConfig:        map[string]any{},
							FrameworkConfigVersion: appruntime.FrameworkConfigVersionV1,
						},
					},
				}

				plan := runtimemigrate.PlanApp(rec, runtimemigrate.PlanOptions{})
				Expect(plan.Action).To(Equal(runtimemigrate.ActionAlreadyMigrated))
			})

			It("blocks blank bkmsApp that unexpectedly has a framework def", func() {
				rec := runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:        "blank-bad",
						TenantID:  "default",
						Type:      bkmsapp.AppTypeBKMSApp,
						Framework: appruntime.FrameworkBlank,
						Language:  appruntime.LanguageGo,
					},
					Model: &appmodel.AppModel{
						AppID:    "blank-bad",
						Workload: appmodel.Workload{FrameworkConfigVersion: 1},
					},
					FrameworkDefs: []appcfg.AppConfigFileDef{makeDef("blank-bad", "bad.yaml", "/etc")},
				}

				plan := runtimemigrate.PlanApp(rec, runtimemigrate.PlanOptions{})
				Expect(plan.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(lo.Map(plan.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(runtimemigrate.IssueUnexpectedFrameworkDef))
			})

			It("skips clean helm and agones apps, and conflicts when stack fields exist", func() {
				cleanHelm := runtimemigrate.PlanApp(runtimemigrate.AppRecord{
					App: &bkmsapp.Application{ID: "h1", TenantID: "default", Type: bkmsapp.AppTypeHelm},
				}, runtimemigrate.PlanOptions{})
				Expect(cleanHelm.Action).To(Equal(runtimemigrate.ActionSkip))

				dirtyAgones := runtimemigrate.PlanApp(runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:       "a1",
						TenantID: "default",
						Type:     bkmsapp.AppTypeAgones,
						Language: "go",
					},
				}, runtimemigrate.PlanOptions{})
				Expect(dirtyAgones.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(lo.Map(dirtyAgones.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(appruntime.IssueUnexpectedStackFields))
			})
		})

		Context("framework def, legacy metadata, and fileContent checks", func() {
			It("blocks when framework def is missing, duplicated, or has empty mountDir", func() {
				baseApp := &bkmsapp.Application{
					ID:       "trpc-defs",
					TenantID: "default",
					Type:     bkmsapp.AppTypeTRPC,
					TrpcSpec: &bkmsapp.TrpcSpec{Language: "go"},
				}
				baseModel := &appmodel.AppModel{
					AppID: "trpc-defs",
					Workload: appmodel.Workload{
						Type:       appmodel.WorkloadTypeTrpc,
						TrpcConfig: appmodel.TrpcConfig{Language: "go"},
					},
				}

				noDef := runtimemigrate.PlanApp(
					runtimemigrate.AppRecord{App: baseApp, Model: baseModel},
					runtimemigrate.PlanOptions{},
				)
				Expect(noDef.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(lo.Map(noDef.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(runtimemigrate.IssueMissingFrameworkDef))

				multiDef := runtimemigrate.PlanApp(runtimemigrate.AppRecord{
					App:   baseApp,
					Model: baseModel,
					FrameworkDefs: []appcfg.AppConfigFileDef{
						makeDef("trpc-defs", "trpc_go.yaml", "/usr/local/trpc/bin"),
						makeDef("trpc-defs", "prod", "/usr/local/trpc/bin"),
					},
				}, runtimemigrate.PlanOptions{})
				Expect(multiDef.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(lo.Map(multiDef.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(runtimemigrate.IssueMultipleFrameworkDefs))

				emptyMount := runtimemigrate.PlanApp(runtimemigrate.AppRecord{
					App:           baseApp,
					Model:         baseModel,
					FrameworkDefs: []appcfg.AppConfigFileDef{makeDef("trpc-defs", "trpc_go.yaml", "")},
				}, runtimemigrate.PlanOptions{})
				Expect(emptyMount.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(lo.Map(emptyMount.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(runtimemigrate.IssueEmptyFrameworkDefMount))
			})

			It("blocks when legacy fileName/filePath differs from def mount path", func() {
				rec := runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:       "trpc-meta",
						TenantID: "default",
						Type:     bkmsapp.AppTypeTRPC,
						TrpcSpec: &bkmsapp.TrpcSpec{Language: "go"},
					},
					Model: &appmodel.AppModel{
						AppID: "trpc-meta",
						Workload: appmodel.Workload{
							Type: appmodel.WorkloadTypeTrpc,
							TrpcConfig: appmodel.TrpcConfig{
								Language: "go",
								FileName: "other.yaml",
								FilePath: "/opt/conf",
							},
						},
					},
					FrameworkDefs: []appcfg.AppConfigFileDef{
						makeDef("trpc-meta", "trpc_go.yaml", "/usr/local/trpc/bin"),
					},
				}

				plan := runtimemigrate.PlanApp(rec, runtimemigrate.PlanOptions{})
				Expect(plan.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(lo.Map(plan.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(runtimemigrate.IssueLegacyFileMetaMismatch))
			})

			It("checks residual fileContent against canonical storage without leaking secrets", func() {
				const secretBody = "secret_token: SUPER-SECRET-VALUE-DO-NOT-PRINT"
				def := makeDef("trpc-fc", "trpc_go.yaml", "/usr/local/trpc/bin")
				baseApp := &bkmsapp.Application{
					ID:       "trpc-fc",
					TenantID: "default",
					Type:     bkmsapp.AppTypeTRPC,
					TrpcSpec: &bkmsapp.TrpcSpec{Language: "go"},
				}
				baseModel := &appmodel.AppModel{
					AppID: "trpc-fc",
					Workload: appmodel.Workload{
						Type: appmodel.WorkloadTypeTrpc,
						TrpcConfig: appmodel.TrpcConfig{
							Language:    "go",
							FileContent: secretBody,
						},
					},
				}

				// 规范存储缺失 -> 阻塞
				missingCanonical := runtimemigrate.PlanApp(runtimemigrate.AppRecord{
					App:           baseApp,
					Model:         baseModel,
					FrameworkDefs: []appcfg.AppConfigFileDef{def},
				}, runtimemigrate.PlanOptions{})
				Expect(missingCanonical.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(
					missingCanonical.Original.FileContentStatus,
				).To(Equal(runtimemigrate.FileContentCanonicalMissing))

				// 规范存储内容一致 -> 允许回填
				matchingCanonical := runtimemigrate.PlanApp(runtimemigrate.AppRecord{
					App:           baseApp,
					Model:         baseModel,
					FrameworkDefs: []appcfg.AppConfigFileDef{def},
					DefaultFrameworkFiles: []appcfg.AppConfigFile{{
						DefID:            def.ID,
						AppID:            "trpc-fc",
						EnvName:          appcfg.EnvNameDefault,
						VersionedContent: appcfg.VersionedContent{Content: lo.ToPtr(secretBody)},
					}},
				}, runtimemigrate.PlanOptions{})
				Expect(matchingCanonical.Action).To(Equal(runtimemigrate.ActionBackfill))
				Expect(
					matchingCanonical.Original.FileContentStatus,
				).To(Equal(runtimemigrate.FileContentCanonicalMatches))

				// 规范存储不同 -> 提示但不阻断（运行时以规范存储为准）
				diffCanonical := runtimemigrate.PlanApp(runtimemigrate.AppRecord{
					App:           baseApp,
					Model:         baseModel,
					FrameworkDefs: []appcfg.AppConfigFileDef{def},
					DefaultFrameworkFiles: []appcfg.AppConfigFile{{
						DefID:            def.ID,
						AppID:            "trpc-fc",
						EnvName:          appcfg.EnvNameDefault,
						VersionedContent: appcfg.VersionedContent{Content: lo.ToPtr("updated: true")},
					}},
				}, runtimemigrate.PlanOptions{})
				Expect(diffCanonical.Action).To(Equal(runtimemigrate.ActionBackfill))
				Expect(diffCanonical.Original.FileContentStatus).To(Equal(runtimemigrate.FileContentCanonicalDiffers))
				Expect(lo.Map(diffCanonical.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(runtimemigrate.IssueLegacyFileContentDiffers))

				// 脱敏不变量：序列化 JSON 中绝不能出现配置正文。
				raw, err := json.Marshal([]runtimemigrate.AppPlan{missingCanonical, matchingCanonical, diffCanonical})
				Expect(err).NotTo(HaveOccurred())
				Expect(string(raw)).NotTo(ContainSubstring("SUPER-SECRET-VALUE-DO-NOT-PRINT"))
			})

			It("blocks unknown keys in persisted frameworkConfig and orphan apps", func() {
				badCfg := runtimemigrate.PlanApp(runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:       "trpc-badcfg",
						TenantID: "default",
						Type:     bkmsapp.AppTypeTRPC,
						TrpcSpec: &bkmsapp.TrpcSpec{Language: "go"},
					},
					Model: &appmodel.AppModel{
						AppID: "trpc-badcfg",
						Workload: appmodel.Workload{
							Type:                   appmodel.WorkloadTypeTrpc,
							TrpcConfig:             appmodel.TrpcConfig{Language: "go"},
							FrameworkConfig:        map[string]any{"unexpectedKey": "v"},
							FrameworkConfigVersion: 1,
						},
					},
					FrameworkDefs: []appcfg.AppConfigFileDef{
						makeDef("trpc-badcfg", "trpc_go.yaml", "/usr/local/trpc/bin"),
					},
				}, runtimemigrate.PlanOptions{})
				Expect(badCfg.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(lo.Map(badCfg.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(runtimemigrate.IssueInvalidFrameworkConfig))

				orphan := runtimemigrate.PlanApp(runtimemigrate.AppRecord{
					App: &bkmsapp.Application{
						ID:       "trpc-orphan",
						TenantID: "default",
						Type:     bkmsapp.AppTypeTRPC,
						TrpcSpec: &bkmsapp.TrpcSpec{Language: "go"},
					},
					FrameworkDefs: []appcfg.AppConfigFileDef{
						makeDef("trpc-orphan", "trpc_go.yaml", "/usr/local/trpc/bin"),
					},
				}, runtimemigrate.PlanOptions{})
				Expect(orphan.Action).To(Equal(runtimemigrate.ActionConflict))
				Expect(lo.Map(orphan.Issues, func(i runtimemigrate.Issue, _ int) string { return i.Code })).
					To(ContainElement(appruntime.IssueOrphanApplication))
			})
		})

		Context("BuildPlan", func() {
			It("aggregates counts and orphan models", func() {
				loaded := &runtimemigrate.LoadResult{
					Records: []runtimemigrate.AppRecord{
						{
							App: &bkmsapp.Application{
								ID: "app-1", TenantID: "default", WorkspaceID: "ws-1",
								Type: bkmsapp.AppTypeTRPC, TrpcSpec: &bkmsapp.TrpcSpec{Language: "go"},
							},
							Model: &appmodel.AppModel{
								AppID:    "app-1",
								Workload: appmodel.Workload{TrpcConfig: appmodel.TrpcConfig{Language: "go"}},
							},
							FrameworkDefs: []appcfg.AppConfigFileDef{
								makeDef("app-1", "trpc_go.yaml", "/usr/local/trpc/bin"),
							},
						},
						{
							App: &bkmsapp.Application{
								ID: "app-2", TenantID: "default", WorkspaceID: "ws-1",
								Type: bkmsapp.AppTypeHelm,
							},
						},
					},
					OrphanAppModelIDs: []string{"orphan-model-1"},
				}

				plan, err := runtimemigrate.BuildPlan(
					loaded,
					runtimemigrate.ScopeFilter{},
					runtimemigrate.PlanOptions{},
					10,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(plan.Summary.Total).To(Equal(2))
				Expect(plan.Summary.ByAction[runtimemigrate.ActionBackfill]).To(Equal(1))
				Expect(plan.Summary.ByAction[runtimemigrate.ActionSkip]).To(Equal(1))
				Expect(plan.Summary.EmptyWorkloadTypeApps).To(Equal(1))
				Expect(plan.Summary.OrphanAppModelIDs).To(Equal([]string{"orphan-model-1"}))
			})
		})
	})
})
