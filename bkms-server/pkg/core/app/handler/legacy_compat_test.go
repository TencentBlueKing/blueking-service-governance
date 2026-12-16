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

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/runtimemigrate"
)

var _ = Describe("Legacy app API soft transition", func() {
	var (
		ctx    context.Context
		db     *mongo.Database
		router *gin.Engine
		ws     *workspace.Workspace
	)

	pipelineBuildConfig := func() map[string]any {
		return map[string]any{
			"sourceType": "pipeline",
			"pipelineBuildConfig": map[string]any{
				"pipelineID": "p-test-pipeline-123",
			},
		}
	}

	doJSON := func(method, path string, body any) *httptest.ResponseRecorder {
		payload, err := json.Marshal(body)
		Expect(err).NotTo(HaveOccurred())
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(auth.WithUser(ctx, auth.NewUserByID("tester")))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	type appDetailSummary struct {
		Type         string          `json:"type"`
		Framework    string          `json:"framework"`
		Language     string          `json:"language"`
		AppModelSpec json.RawMessage `json:"appModelSpec"`
	}

	getAppDetail := func(appID string) appDetailSummary {
		rec := doJSON(http.MethodGet, "/apps/"+appID, nil)
		Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
		var resp struct {
			Data appDetailSummary `json:"data"`
		}
		Expect(json.Unmarshal(rec.Body.Bytes(), &resp)).To(Succeed())
		return resp.Data
	}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())
		ws = dbfactory.Workspace(ctx, store.Of(db, workspace.Meta))

		gin.SetMode(gin.TestMode)
		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		bkmsapp.Register(router.Group(""), New(&storereg.Registry{DB: db}))

		mockey.Mock(perm.NewManager).Return(&perm.StubAllowAnyManager{}).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
	})

	Describe("POST /workspaces/:workspaceID/apps", func() {
		It("persists legacy trpc creation as a clean bkmsApp with deprecation headers", func() {
			appID := "legacy-trpc-app-" + stringx.Random(6)
			rec := doJSON(http.MethodPost, "/workspaces/"+ws.ID+"/apps", map[string]any{
				"id":          appID,
				"name":        appID,
				"type":        bkmsapp.AppTypeTRPC,
				"buildConfig": pipelineBuildConfig(),
				"appModelSpec": map[string]any{
					"command": []string{"./server"},
					"args":    []string{"-conf", "/etc/trpc/trpc_go.yaml"},
					"trpcSpec": map[string]any{
						"language":    appruntime.LanguageGo,
						"fileName":    "trpc_go.yaml",
						"filePath":    "/etc/trpc/",
						"fileContent": "server:\n  port: 8080\n",
					},
				},
			})

			Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
			Expect(rec.Header().Get("Deprecation")).To(Equal("true"))
			Expect(rec.Header().Get("Link")).To(Equal(`</workspaces/:workspaceID/bkmsapps>; rel="successor-version"`))
			Expect(rec.Body.String()).To(MatchJSON(fmt.Sprintf(`{
				"data": {
					"id": %q,
					"workspaceID": %q,
					"name": %q,
					"type": "bkmsApp",
					"displayName": %q
				}
			}`, appID, ws.ID, appID, appID)))

			savedApp, err := store.Of(db, bkmsapp.AppMeta).Get(ctx, bkmsapp.ByID(appID))
			Expect(err).NotTo(HaveOccurred())
			Expect(savedApp.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
			Expect(savedApp.Framework).To(Equal(appruntime.FrameworkTRPC))
			Expect(savedApp.Language).To(Equal(appruntime.LanguageGo))
			Expect(savedApp.TrpcSpec).To(BeNil())

			savedModel, err := store.Of(db, appmodel.AppModelMeta).Get(ctx, appmodel.ByApp(appID))
			Expect(err).NotTo(HaveOccurred())
			Expect(savedModel.Workload.Type).To(BeEmpty())
			Expect(savedModel.Workload.FrameworkConfigVersion).To(Equal(1))
			Expect(savedModel.Workload.Command).To(Equal([]string{"./server"}))
			Expect(savedModel.Workload.Args).To(Equal([]string{"-conf", "/etc/trpc/trpc_go.yaml"}))
			Expect(savedModel.Workload.TrpcConfig).To(Equal(appmodel.TrpcConfig{}))

			report, err := runtimemigrate.NewVerifier(db).Verify(
				ctx, runtimemigrate.ScopeFilter{AppIDs: []string{appID}}, nil,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(report.Passed).To(BeTrue())
			Expect(report.RemainingLegacyApps).To(Equal(0))
			Expect(report.VerifiedBKMSApps).To(Equal(1))

			// GET /apps/:appID 应兼容回填 appModelSpec.trpcSpec（语言 + 框架 def 文件名/路径/内容）
			detail := getAppDetail(appID)
			Expect(detail.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
			Expect(detail.Framework).To(Equal(appruntime.FrameworkTRPC))
			Expect(detail.Language).To(Equal(appruntime.LanguageGo))
			Expect(detail.AppModelSpec).To(MatchJSON(`{
				"command": ["./server"],
				"args": ["-conf", "/etc/trpc/trpc_go.yaml"],
				"shCommand": "",
				"envVars": [],
				"components": [],
				"frameworkConfig": {},
				"trpcSpec": {
					"language": "go",
					"fileName": "trpc_go.yaml",
					"filePath": "/etc/trpc",
					"fileContent": "server:\n  port: 8080\n"
				}
			}`))
		})

		It("emits deprecation headers even when legacy trpc creation fails checkAppCreatable", func() {
			appID := "dup-trpc-app-" + stringx.Random(6)
			payload := map[string]any{
				"id":          appID,
				"name":        appID,
				"type":        bkmsapp.AppTypeTRPC,
				"buildConfig": pipelineBuildConfig(),
				"appModelSpec": map[string]any{
					"command": []string{"./server"},
					"trpcSpec": map[string]any{
						"language":    appruntime.LanguageGo,
						"fileName":    "trpc_go.yaml",
						"filePath":    "/etc/trpc",
						"fileContent": "server:\n  port: 8080\n",
					},
				},
			}
			firstRec := doJSON(http.MethodPost, "/workspaces/"+ws.ID+"/apps", payload)
			Expect(firstRec.Code).To(Equal(http.StatusOK), firstRec.Body.String())

			// 重名创建触发 checkAppCreatable 失败时，依然应返回 Deprecation 响应头
			payload["id"] = appID + "-2"
			dupRec := doJSON(http.MethodPost, "/workspaces/"+ws.ID+"/apps", payload)
			Expect(dupRec.Code).To(Equal(http.StatusBadRequest), dupRec.Body.String())
			Expect(dupRec.Header().Get("Deprecation")).To(Equal("true"))
			Expect(dupRec.Header().Get("Link")).To(Equal(
				`</workspaces/:workspaceID/bkmsapps>; rel="successor-version"`,
			))
		})

		It("persists legacy taf creation as a clean bkmsApp with deprecation headers", func() {
			appID := "legacy-taf-app-" + stringx.Random(6)
			rec := doJSON(http.MethodPost, "/workspaces/"+ws.ID+"/apps", map[string]any{
				"id":          appID,
				"name":        appID,
				"type":        bkmsapp.AppTypeTAF,
				"buildConfig": pipelineBuildConfig(),
				"appModelSpec": map[string]any{
					"shCommand": "./start.sh",
					"tafSpec": map[string]any{
						"fileName":    "taf.conf",
						"filePath":    "/etc/taf/",
						"fileContent": "<taf></taf>\n",
					},
				},
			})

			Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
			Expect(rec.Header().Get("Deprecation")).To(Equal("true"))
			Expect(rec.Header().Get("Link")).To(Equal(`</workspaces/:workspaceID/bkmsapps>; rel="successor-version"`))

			savedApp, err := store.Of(db, bkmsapp.AppMeta).Get(ctx, bkmsapp.ByID(appID))
			Expect(err).NotTo(HaveOccurred())
			Expect(savedApp.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
			Expect(savedApp.Framework).To(Equal(appruntime.FrameworkTAF))
			Expect(savedApp.Language).To(Equal(appruntime.LanguageCpp))

			savedModel, err := store.Of(db, appmodel.AppModelMeta).Get(ctx, appmodel.ByApp(appID))
			Expect(err).NotTo(HaveOccurred())
			Expect(savedModel.Workload.Type).To(BeEmpty())
			Expect(savedModel.Workload.ShCommand).To(Equal("./start.sh"))
			Expect(savedModel.Workload.TafConfig).To(Equal(appmodel.TafConfig{}))

			report, err := runtimemigrate.NewVerifier(db).Verify(
				ctx, runtimemigrate.ScopeFilter{AppIDs: []string{appID}}, nil,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(report.Passed).To(BeTrue())
			Expect(report.RemainingLegacyApps).To(Equal(0))
			Expect(report.VerifiedBKMSApps).To(Equal(1))

			// GET /apps/:appID 应兼容回填 appModelSpec.tafSpec（框架 def 文件名/路径/内容）
			detail := getAppDetail(appID)
			Expect(detail.AppModelSpec).To(MatchJSON(`{
				"command": [],
				"args": [],
				"shCommand": "./start.sh",
				"envVars": [],
				"components": [],
				"frameworkConfig": {},
				"tafSpec": {
					"fileName": "taf.conf",
					"filePath": "/etc/taf",
					"fileContent": "<taf></taf>\n"
				}
			}`))
		})

		It("does not emit deprecation headers when creating a helm app", func() {
			appID := "active-helm-app-" + stringx.Random(6)
			rec := doJSON(http.MethodPost, "/workspaces/"+ws.ID+"/apps", map[string]any{
				"id":          appID,
				"name":        appID,
				"type":        bkmsapp.AppTypeHelm,
				"buildConfig": pipelineBuildConfig(),
				"helmSpec": map[string]any{
					"helmSource": map[string]any{
						"repoType": "HelmRepo",
						"helmRepoConfig": map[string]any{
							"repoURL":   "https://charts.example.com",
							"chartName": "demo",
						},
					},
				},
			})

			Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
			Expect(rec.Header().Get("Deprecation")).To(BeEmpty())
			Expect(rec.Header().Get("Link")).To(BeEmpty())
		})
	})

	Describe("PUT /apps/:appID/trpc-spec and /taf-spec on bkmsApp", func() {
		It(
			"updates startup config and framework file mountDir for bkmsApp+trpc without writing legacy fields",
			func() {
				app, _ := dbfactory.TrpcApplication(ctx, &dbfactory.TrpcApplicationStores{
					AppStore: store.Of(db, bkmsapp.AppMeta),
				}, &dbfactory.TrpcApplicationOpts{
					WorkspaceID: ws.ID,
					TrpcConfig: &appmodel.TrpcConfig{
						Language:    appruntime.LanguageGo,
						FileName:    "trpc_go.yaml",
						FilePath:    "/etc/trpc/",
						FileContent: "server:\n  port: 8080\n",
					},
				})

				rec := doJSON(http.MethodPut, "/apps/"+app.ID+"/trpc-spec", map[string]any{
					"appModelSpec": map[string]any{
						"command": []string{"./server-v2"},
						"args":    []string{"--port", "9090"},
						"trpcSpec": map[string]any{
							"language": appruntime.LanguageGo,
							"fileName": "trpc_go.yaml",
							"filePath": "/usr/local/trpc/conf",
						},
					},
				})

				Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
				Expect(rec.Header().Get("Deprecation")).To(Equal("true"))
				Expect(rec.Header().Get("Link")).To(Equal(`</apps/:appID/startup-config>; rel="successor-version"`))

				savedModel, err := store.Of(db, appmodel.AppModelMeta).Get(ctx, appmodel.ByApp(app.ID))
				Expect(err).NotTo(HaveOccurred())
				Expect(savedModel.Workload.Command).To(Equal([]string{"./server-v2"}))
				Expect(savedModel.Workload.Args).To(Equal([]string{"--port", "9090"}))
				Expect(savedModel.Workload.TrpcConfig).To(Equal(appmodel.TrpcConfig{}))

				defs, err := appcfg.ListDefsByApp(
					ctx, store.Of(db, appcfg.AppConfigFileDefMeta), app.ID,
					appcfg.DefFilterConfigKind(appcfg.ConfigKindFramework),
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(defs).To(HaveLen(1))
				Expect(defs[0].MountDir).To(Equal("/usr/local/trpc/conf"))
			})

		It("rejects changing language via trpc-spec on bkmsApp", func() {
			app, _ := dbfactory.TrpcApplication(ctx, &dbfactory.TrpcApplicationStores{
				AppStore: store.Of(db, bkmsapp.AppMeta),
			}, &dbfactory.TrpcApplicationOpts{
				WorkspaceID: ws.ID,
				TrpcConfig: &appmodel.TrpcConfig{
					Language:    appruntime.LanguageGo,
					FileName:    "trpc_go.yaml",
					FilePath:    "/etc/trpc/",
					FileContent: "server:\n  port: 8080\n",
				},
			})

			rec := doJSON(http.MethodPut, "/apps/"+app.ID+"/trpc-spec", map[string]any{
				"appModelSpec": map[string]any{
					"command": []string{"./server"},
					"trpcSpec": map[string]any{
						"language": appruntime.LanguageCpp,
					},
				},
			})

			Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())
			Expect(rec.Header().Get("Deprecation")).To(Equal("true"))
			Expect(rec.Body.String()).To(ContainSubstring("changing app language is not supported"))
		})

		It("rejects framework file rename and mount path conflicts via trpc-spec", func() {
			app, _ := dbfactory.TrpcApplication(ctx, &dbfactory.TrpcApplicationStores{
				AppStore: store.Of(db, bkmsapp.AppMeta),
			}, &dbfactory.TrpcApplicationOpts{
				WorkspaceID: ws.ID,
				TrpcConfig: &appmodel.TrpcConfig{
					Language:    appruntime.LanguageGo,
					FileName:    "trpc_go.yaml",
					FilePath:    "/etc/trpc/",
					FileContent: "server:\n  port: 8080\n",
				},
			})

			// 重命名框架配置文件 -> 400
			rec := doJSON(http.MethodPut, "/apps/"+app.ID+"/trpc-spec", map[string]any{
				"appModelSpec": map[string]any{
					"trpcSpec": map[string]any{
						"language": appruntime.LanguageGo,
						"fileName": "renamed.yaml",
						"filePath": "/etc/trpc/",
					},
				},
			})
			Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())

			// 创建同路径普通配置文件制造挂载路径冲突 -> 409
			acfSvc := appcfg.NewAppConfigFileService(db)
			_, err := acfSvc.Create(ctx, appcfg.CreateCfgFileParams{
				AppID:             app.ID,
				EnvName:           appcfg.EnvNameDefault,
				Name:              "trpc_go.yaml",
				MountDir:          "/etc/conflict",
				Type:              appcfg.AppConfigFileTypeNormal,
				ContentSourceType: appcfg.ContentSourceTypeLocal,
				Format:            appcfg.FileFormatYAML,
				Content:           lo.ToPtr("a: 1\n"),
				Creator:           "tester",
				Description:       "conflict",
				ConfigKind:        appcfg.ConfigKindPlain,
				AppType:           app.Type,
				Framework:         app.Framework,
			})
			Expect(err).NotTo(HaveOccurred())

			rec = doJSON(http.MethodPut, "/apps/"+app.ID+"/trpc-spec", map[string]any{
				"appModelSpec": map[string]any{
					"trpcSpec": map[string]any{
						"language": appruntime.LanguageGo,
						"fileName": "trpc_go.yaml",
						"filePath": "/etc/conflict",
					},
				},
			})
			Expect(rec.Code).To(Equal(http.StatusConflict), rec.Body.String())
		})

		It("updates startup config for bkmsApp+taf and rejects mismatched frameworks", func() {
			tafApp, _ := dbfactory.TafApplication(ctx, &dbfactory.TafApplicationStores{
				AppStore: store.Of(db, bkmsapp.AppMeta),
			}, &dbfactory.TafApplicationOpts{WorkspaceID: ws.ID})

			rec := doJSON(http.MethodPut, "/apps/"+tafApp.ID+"/taf-spec", map[string]any{
				"appModelSpec": map[string]any{
					"shCommand": "./run.sh",
					"tafSpec": map[string]any{
						"fileName": "taf_config.conf",
						"filePath": "/usr/local/taf/conf",
					},
				},
			})
			Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
			Expect(rec.Header().Get("Deprecation")).To(Equal("true"))
			Expect(rec.Header().Get("Link")).To(Equal(`</apps/:appID/startup-config>; rel="successor-version"`))

			savedModel, err := store.Of(db, appmodel.AppModelMeta).Get(ctx, appmodel.ByApp(tafApp.ID))
			Expect(err).NotTo(HaveOccurred())
			Expect(savedModel.Workload.ShCommand).To(Equal("./run.sh"))
			Expect(savedModel.Workload.TafConfig).To(Equal(appmodel.TafConfig{}))

			// taf 应用调用 trpc-spec 应返回 400 且带废弃响应头
			rec = doJSON(http.MethodPut, "/apps/"+tafApp.ID+"/trpc-spec", map[string]any{
				"appModelSpec": map[string]any{
					"command": []string{"./server"},
					"trpcSpec": map[string]any{
						"language": appruntime.LanguageGo,
					},
				},
			})
			Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())
			Expect(rec.Header().Get("Deprecation")).To(Equal("true"))

			// trpc 应用调用 taf-spec 应返回 400 且带废弃响应头
			trpcApp, _ := dbfactory.TrpcApplication(ctx, &dbfactory.TrpcApplicationStores{
				AppStore: store.Of(db, bkmsapp.AppMeta),
			}, &dbfactory.TrpcApplicationOpts{WorkspaceID: ws.ID})
			rec = doJSON(http.MethodPut, "/apps/"+trpcApp.ID+"/taf-spec", map[string]any{
				"appModelSpec": map[string]any{
					"shCommand": "./run.sh",
					"tafSpec":   map[string]any{},
				},
			})
			Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())
			Expect(rec.Header().Get("Deprecation")).To(Equal("true"))
		})

		It("returns app detail gracefully when framework def has no default file instance", func() {
			appID := "missing-default-file-" + stringx.Random(6)
			rec := doJSON(http.MethodPost, "/workspaces/"+ws.ID+"/apps", map[string]any{
				"id":          appID,
				"name":        appID,
				"type":        bkmsapp.AppTypeTRPC,
				"buildConfig": pipelineBuildConfig(),
				"appModelSpec": map[string]any{
					"command": []string{"./server"},
					"trpcSpec": map[string]any{
						"language":    appruntime.LanguageGo,
						"fileName":    "trpc_go.yaml",
						"filePath":    "/etc/trpc",
						"fileContent": "server:\n  port: 8080\n",
					},
				},
			})
			Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())

			// 模拟异常存量数据：删掉 __default__ 文件实例，仅保留 framework def
			_, err := store.Of(db, appcfg.AppConfigFileMeta).DeleteMany(ctx, appcfg.FilesByApp(appID))
			Expect(err).NotTo(HaveOccurred())

			detail := getAppDetail(appID)
			Expect(detail.AppModelSpec).To(MatchJSON(`{
				"command": ["./server"],
				"args": [],
				"shCommand": "",
				"envVars": [],
				"components": [],
				"frameworkConfig": {},
				"trpcSpec": {
					"language": "go",
					"fileName": "trpc_go.yaml",
					"filePath": "/etc/trpc",
					"fileContent": ""
				}
			}`))
		})
	})
})
