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

package lifecycle_test

import (
	"context"

	"github.com/TencentBlueKing/gopkg/stringx"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	bkmsworkspace "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/lifecycle"
)

var _ = Describe("Lifecycle", func() {
	var ctx context.Context
	var db *mongo.Database
	var workspaceStore *bkmsworkspace.WorkspaceStore
	var workspace *bkmsworkspace.Workspace
	var svc *lifecycle.Service
	var createdAppIDs []string

	newApp := func(framework, language string) *bkmsapp.Application {
		name := "lc-" + framework + "-" + stringx.Random(6)
		app := &bkmsapp.Application{
			ID:          name,
			Name:        name,
			DisplayName: name,
			WorkspaceID: workspace.ID,
			Type:        bkmsapp.AppTypeBKMSApp,
			Framework:   framework,
			Language:    language,
		}
		createdAppIDs = append(createdAppIDs, app.ID)
		return app
	}

	frameworkDefs := func(appID string) []appcfg.AppConfigFileDef {
		defs, err := appcfg.ListDefsByApp(ctx, store.Of(db, appcfg.AppConfigFileDefMeta), appID,
			appcfg.DefFilterConfigKind(appcfg.ConfigKindFramework))
		Expect(err).NotTo(HaveOccurred())
		return defs
	}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())
		workspaceStore = testutil.NewStore(GinkgoT(), bkmsworkspace.Meta)
		workspace = dbfactory.Workspace(ctx, workspaceStore)
		svc = lifecycle.NewService(db)
		createdAppIDs = nil
	})

	AfterEach(func() {
		for _, appID := range createdAppIDs {
			_, _ = store.Of(db, appspec.AppSpecMeta).DeleteMany(ctx, appspec.ByApp(appID))
			_ = appmodel.DeleteAppModel(ctx, db, appID)
			_, _ = store.Of(db, appcfg.AppConfigFileMeta).DeleteMany(ctx, appcfg.FilesByApp(appID))
			_, _ = store.Of(db, appcfg.AppConfigFileDefMeta).DeleteMany(ctx, appcfg.DefsByApp(appID))
			_, _ = store.Of(db, appcfg.AppConfigFileVersionMeta).DeleteMany(ctx, appcfg.VersionsByApp(appID))
			_ = store.Of(db, bkmsapp.AppMeta).DeleteIfExists(ctx, bkmsapp.ByID(appID))
		}
		Expect(bkmsworkspace.Delete(ctx, workspaceStore, workspace.ID)).To(Succeed())
	})

	Describe("Create", func() {
		DescribeTable("writes only the new model fields",
			func(framework, language string, format appcfg.FileFormat) {
				app := newApp(framework, language)
				err := svc.Create(ctx, app, &lifecycle.CreateParams{
					Command: []string{"/app/server"},
					EnvVars: []appmodel.Variable{{Key: "FOO", Value: "bar"}},
					FrameworkFile: &lifecycle.FrameworkFileParams{
						Name: "server.conf", MountDir: "/etc/server/", Content: "",
					},
				})
				Expect(err).NotTo(HaveOccurred())

				persisted, err := store.Of(db, bkmsapp.AppMeta).Get(ctx, bkmsapp.ByID(app.ID))
				Expect(err).NotTo(HaveOccurred())
				Expect(persisted.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
				Expect(persisted.Framework).To(Equal(framework))
				Expect(persisted.Language).To(Equal(language))
				Expect(persisted.TrpcSpec).To(BeNil())

				model, err := store.Of(db, appmodel.AppModelMeta).Get(ctx, appmodel.ByApp(app.ID))
				Expect(err).NotTo(HaveOccurred())
				Expect(model.Workload.Command).To(Equal([]string{"/app/server"}))
				Expect(model.Workload.EnvVars).To(HaveLen(1))
				Expect(model.Workload.FrameworkConfig).To(BeEmpty())
				Expect(model.Workload.FrameworkConfigVersion).To(Equal(appruntime.FrameworkConfigVersionV1))
				Expect(model.Workload.Type).To(BeEmpty())
				Expect(model.Workload.TrpcConfig).To(Equal(appmodel.TrpcConfig{}))
				Expect(model.Workload.TafConfig).To(Equal(appmodel.TafConfig{}))

				defs := frameworkDefs(app.ID)
				Expect(defs).To(HaveLen(1))
				Expect(defs[0].Name).To(Equal("server.conf"))
				Expect(defs[0].MountDir).To(Equal("/etc/server"))
				file, err := store.Of(db, appcfg.AppConfigFileMeta).Get(ctx,
					appcfg.FileByDefEnv(defs[0].ID, appcfg.EnvNameDefault))
				Expect(err).NotTo(HaveOccurred())
				Expect(file.Format).To(Equal(format))

				_, err = store.Of(db, appspec.AppSpecMeta).Get(ctx, appspec.ByAppEnv(app.ID, ""))
				Expect(err).NotTo(HaveOccurred())
			},
			Entry("trpc + go", appruntime.FrameworkTRPC, appruntime.LanguageGo, appcfg.FileFormatYAML),
			Entry("trpc + cpp", appruntime.FrameworkTRPC, appruntime.LanguageCpp, appcfg.FileFormatYAML),
			Entry("trpc + python", appruntime.FrameworkTRPC, appruntime.LanguagePython, appcfg.FileFormatYAML),
			Entry("taf + cpp", appruntime.FrameworkTAF, appruntime.LanguageCpp, appcfg.FileFormatTAF),
		)

		It("keeps the trpc_python.yaml framework config file name for trpc + python", func() {
			app := newApp(appruntime.FrameworkTRPC, appruntime.LanguagePython)
			Expect(svc.Create(ctx, app, &lifecycle.CreateParams{
				Command: []string{"python", "main.py"},
				FrameworkFile: &lifecycle.FrameworkFileParams{
					Name: "trpc_python.yaml", MountDir: "/usr/local/trpc/bin/",
				},
			})).To(Succeed())

			defs := frameworkDefs(app.ID)
			Expect(defs).To(HaveLen(1))
			Expect(defs[0].Name).To(Equal("trpc_python.yaml"))
		})

		DescribeTable("creates a blank app without a framework config file",
			func(language string) {
				app := newApp(appruntime.FrameworkBlank, language)
				Expect(svc.Create(ctx, app, &lifecycle.CreateParams{Command: []string{"/app/server"}})).To(Succeed())

				Expect(frameworkDefs(app.ID)).To(BeEmpty())
				model, err := store.Of(db, appmodel.AppModelMeta).Get(ctx, appmodel.ByApp(app.ID))
				Expect(err).NotTo(HaveOccurred())
				Expect(model.Workload.FrameworkConfig).To(BeEmpty())
				Expect(model.Workload.FrameworkConfigVersion).To(Equal(appruntime.FrameworkConfigVersionV1))
			},
			Entry("go", appruntime.LanguageGo),
			Entry("cpp", appruntime.LanguageCpp),
			Entry("nodejs", appruntime.LanguageNodeJS),
			Entry("python", appruntime.LanguagePython),
		)

		DescribeTable("rejects invalid params without writing anything",
			func(mutate func(app *bkmsapp.Application, params *lifecycle.CreateParams)) {
				app := newApp(appruntime.FrameworkTRPC, appruntime.LanguageGo)
				params := &lifecycle.CreateParams{
					FrameworkFile: &lifecycle.FrameworkFileParams{Name: "trpc.yaml", MountDir: "/etc/trpc"},
				}
				mutate(app, params)

				err := svc.Create(ctx, app, params)
				Expect(err).To(MatchError(lifecycle.ErrInvalidParams))
				_, err = store.Of(db, bkmsapp.AppMeta).Get(ctx, bkmsapp.ByID(app.ID))
				Expect(err).To(MatchError(bkmsapp.ErrAppNotFound))
				_, err = store.Of(db, appmodel.AppModelMeta).Get(ctx, appmodel.ByApp(app.ID))
				Expect(err).To(HaveOccurred())
				Expect(frameworkDefs(app.ID)).To(BeEmpty())
			},
			Entry("legacy type", func(app *bkmsapp.Application, _ *lifecycle.CreateParams) {
				app.Type = bkmsapp.AppTypeTRPC
			}),
			Entry("unsupported combination", func(app *bkmsapp.Application, _ *lifecycle.CreateParams) {
				app.Framework = appruntime.FrameworkTAF
			}),
			Entry("language only open to blank", func(app *bkmsapp.Application, _ *lifecycle.CreateParams) {
				app.Language = appruntime.LanguageNodeJS
			}),
			Entry("unknown language", func(app *bkmsapp.Application, _ *lifecycle.CreateParams) {
				app.Language = "java"
			}),
			Entry("missing language", func(app *bkmsapp.Application, _ *lifecycle.CreateParams) {
				app.Language = ""
			}),
			Entry("unknown frameworkConfig key", func(_ *bkmsapp.Application, params *lifecycle.CreateParams) {
				params.FrameworkConfig = map[string]any{"fileName": "trpc.yaml"}
			}),
			Entry("missing framework config file", func(_ *bkmsapp.Application, params *lifecycle.CreateParams) {
				params.FrameworkFile = nil
			}),
			Entry("empty framework config file name", func(_ *bkmsapp.Application, params *lifecycle.CreateParams) {
				params.FrameworkFile.Name = ""
			}),
			Entry("framework config file for blank", func(app *bkmsapp.Application, _ *lifecycle.CreateParams) {
				app.Framework = appruntime.FrameworkBlank
			}),
		)
	})

	Describe("UpdateStartupConfig", func() {
		var app *bkmsapp.Application

		BeforeEach(func() {
			app = newApp(appruntime.FrameworkBlank, appruntime.LanguageGo)
			Expect(svc.Create(ctx, app, &lifecycle.CreateParams{
				Command: []string{"/app/server"},
				Args:    []string{"--port", "8080"},
			})).To(Succeed())
		})

		It("replaces the start config and keeps frameworkConfig when it is omitted", func() {
			oldModel, newModel, err := svc.UpdateStartupConfig(
				ctx,
				app,
				&lifecycle.UpdateStartupConfigParams{ShCommand: "./start.sh"},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(oldModel.Workload.Command).To(Equal([]string{"/app/server"}))
			Expect(newModel.Workload.Command).To(BeEmpty())
			Expect(newModel.Workload.Args).To(BeEmpty())
			Expect(newModel.Workload.ShCommand).To(Equal("./start.sh"))

			persisted, err := store.Of(db, appmodel.AppModelMeta).Get(ctx, appmodel.ByApp(app.ID))
			Expect(err).NotTo(HaveOccurred())
			Expect(persisted.Workload.ShCommand).To(Equal("./start.sh"))
			Expect(persisted.Workload.FrameworkConfigVersion).To(Equal(appruntime.FrameworkConfigVersionV1))
		})

		It("rejects an invalid frameworkConfig without changing the model", func() {
			_, _, err := svc.UpdateStartupConfig(ctx, app, &lifecycle.UpdateStartupConfigParams{
				ShCommand:       "./start.sh",
				FrameworkConfig: map[string]any{"image": "nginx"},
			})
			Expect(err).To(MatchError(lifecycle.ErrInvalidParams))

			persisted, err := store.Of(db, appmodel.AppModelMeta).Get(ctx, appmodel.ByApp(app.ID))
			Expect(err).NotTo(HaveOccurred())
			Expect(persisted.Workload.Command).To(Equal([]string{"/app/server"}))
		})

		It("rejects legacy apps", func() {
			legacy := *app
			legacy.Type = bkmsapp.AppTypeTRPC
			_, _, err := svc.UpdateStartupConfig(ctx, &legacy, &lifecycle.UpdateStartupConfigParams{})
			Expect(err).To(MatchError(lifecycle.ErrInvalidParams))
		})
	})

	Describe("UpdateSpecCompat", func() {
		It("updates startup fields and framework file location for bkmsApp without writing legacy config", func() {
			app := newApp(appruntime.FrameworkTRPC, appruntime.LanguageGo)
			Expect(svc.Create(ctx, app, &lifecycle.CreateParams{
				Command: []string{"./server"},
				Args:    []string{"-c", "/etc/trpc/trpc_go.yaml"},
				FrameworkFile: &lifecycle.FrameworkFileParams{
					Name:     "trpc_go.yaml",
					MountDir: "/etc/trpc",
					Content:  "server:\n  port: 8080\n",
				},
			})).To(Succeed())

			oldModel, newModel, err := svc.UpdateSpecCompat(ctx, app, &lifecycle.SpecCompatParams{
				Framework: appruntime.FrameworkTRPC,
				ShCommand: "./run.sh",
				Language:  appruntime.LanguageGo,
				FileName:  "trpc_go.yaml",
				FilePath:  "/opt/trpc/conf",
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(oldModel.Workload.Command).To(Equal([]string{"./server"}))
			Expect(newModel.Workload.Command).To(BeEmpty())
			Expect(newModel.Workload.Args).To(BeEmpty())
			Expect(newModel.Workload.ShCommand).To(Equal("./run.sh"))
			Expect(newModel.Workload.TrpcConfig).To(Equal(appmodel.TrpcConfig{}))

			defs, err := appcfg.ListDefsByApp(
				ctx, store.Of(db, appcfg.AppConfigFileDefMeta), app.ID,
				appcfg.DefFilterConfigKind(appcfg.ConfigKindFramework),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(defs).To(HaveLen(1))
			Expect(defs[0].MountDir).To(Equal("/opt/trpc/conf"))
		})

		It("updates unmigrated legacy type=trpc apps uniformly without overwriting TrpcConfig", func() {
			legacyApp := &bkmsapp.Application{
				ID:          "legacy-trpc-" + stringx.Random(6),
				WorkspaceID: workspace.ID,
				Name:        "legacy-trpc-" + stringx.Random(6),
				Type:        bkmsapp.AppTypeTRPC,
				TrpcSpec:    &bkmsapp.TrpcSpec{Language: appruntime.LanguageGo},
				Creator:     "tester",
			}
			Expect(store.Of(db, bkmsapp.AppMeta).Create(ctx, legacyApp)).To(Succeed())
			Expect(appmodel.CreateAppModel(ctx, db, &appmodel.AppModel{
				AppID: legacyApp.ID,
				Workload: appmodel.Workload{
					Type:    appmodel.WorkloadTypeTrpc,
					Command: []string{"./old"},
					TrpcConfig: appmodel.TrpcConfig{
						Language:    appruntime.LanguageGo,
						FileContent: "preserved-content",
					},
				},
			})).To(Succeed())

			_, updated, err := svc.UpdateSpecCompat(ctx, legacyApp, &lifecycle.SpecCompatParams{
				Framework: appruntime.FrameworkTRPC,
				Command:   []string{"./new"},
				Language:  appruntime.LanguageGo,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(updated.Workload.Command).To(Equal([]string{"./new"}))
			Expect(updated.Workload.TrpcConfig.FileContent).To(Equal("preserved-content"))
		})

		It("rejects language changes and framework mismatches", func() {
			app := newApp(appruntime.FrameworkTRPC, appruntime.LanguageGo)
			Expect(svc.Create(ctx, app, &lifecycle.CreateParams{
				FrameworkFile: &lifecycle.FrameworkFileParams{
					Name:     "trpc_go.yaml",
					MountDir: "/etc/trpc",
					Content:  "server:\n  port: 8080\n",
				},
			})).To(Succeed())

			_, _, err := svc.UpdateSpecCompat(ctx, app, &lifecycle.SpecCompatParams{
				Framework: appruntime.FrameworkTRPC,
				Language:  appruntime.LanguageCpp,
			})
			Expect(err).To(MatchError(lifecycle.ErrInvalidParams))

			_, _, err = svc.UpdateSpecCompat(ctx, app, &lifecycle.SpecCompatParams{
				Framework: appruntime.FrameworkTAF,
			})
			Expect(err).To(MatchError(lifecycle.ErrInvalidParams))
		})

		It("does not mutate framework def when appModel is missing", func() {
			app := newApp(appruntime.FrameworkTRPC, appruntime.LanguageGo)
			Expect(svc.Create(ctx, app, &lifecycle.CreateParams{
				FrameworkFile: &lifecycle.FrameworkFileParams{
					Name:     "trpc_go.yaml",
					MountDir: "/etc/trpc",
					Content:  "server:\n  port: 8080\n",
				},
			})).To(Succeed())

			// 模拟缺失 appModel：UpdateSpecCompat 应在修改 framework def 之前返回错误
			_, err := store.Of(db, appmodel.AppModelMeta).DeleteMany(ctx, appmodel.ByApp(app.ID))
			Expect(err).NotTo(HaveOccurred())

			_, _, err = svc.UpdateSpecCompat(ctx, app, &lifecycle.SpecCompatParams{
				Framework: appruntime.FrameworkTRPC,
				Command:   []string{"./server-v2"},
				Language:  appruntime.LanguageGo,
				FileName:  "trpc_go.yaml",
				FilePath:  "/opt/trpc/should-not-apply",
			})
			Expect(err).To(HaveOccurred())

			defs, listErr := appcfg.ListDefsByApp(
				ctx, store.Of(db, appcfg.AppConfigFileDefMeta), app.ID,
				appcfg.DefFilterConfigKind(appcfg.ConfigKindFramework),
			)
			Expect(listErr).NotTo(HaveOccurred())
			Expect(defs).To(HaveLen(1))
			Expect(defs[0].MountDir).To(Equal("/etc/trpc"))
		})
	})
})
