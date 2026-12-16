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
	"net/http"
	"net/http/httptest"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/mongo"

	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("Legacy bkms-cli (< 1.0.7) app.Type compat patch", func() {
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

	doRequest := func(method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
		var payload []byte
		if body != nil {
			var err error
			payload, err = json.Marshal(body)
			Expect(err).NotTo(HaveOccurred())
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(payload))
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		req = req.WithContext(auth.WithUser(ctx, auth.NewUserByID("tester")))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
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
		DescribeTable("projects response type for legacy bkms-cli while persisting bkmsApp",
			func(reqAppType string, headers map[string]string, expectedRespType string) {
				appID := "cli-compat-" + stringx.Random(6)
				body := map[string]any{
					"id":          appID,
					"name":        appID,
					"type":        reqAppType,
					"buildConfig": pipelineBuildConfig(),
				}
				if reqAppType == bkmsapp.AppTypeTRPC {
					body["appModelSpec"] = map[string]any{
						"command": []string{"./server"},
						"trpcSpec": map[string]any{
							"language":    appruntime.LanguageGo,
							"fileName":    "trpc_go.yaml",
							"filePath":    "/etc/trpc",
							"fileContent": "server:\n  port: 8080\n",
						},
					}
				} else {
					body["appModelSpec"] = map[string]any{
						"shCommand": "./start.sh",
						"tafSpec": map[string]any{
							"fileName":    "taf.conf",
							"filePath":    "/usr/local/taf/conf",
							"fileContent": "<taf/>\n",
						},
					}
				}

				rec := doRequest(http.MethodPost, "/workspaces/"+ws.ID+"/apps", body, headers)
				Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())

				var resp struct {
					Data struct {
						ID   string `json:"id"`
						Type string `json:"type"`
					} `json:"data"`
				}
				Expect(json.Unmarshal(rec.Body.Bytes(), &resp)).To(Succeed())
				Expect(resp.Data.ID).To(Equal(appID))
				Expect(resp.Data.Type).To(Equal(expectedRespType))

				// 无论响应是否做了兼容投影，落库始终是 bkmsApp
				saved, err := store.Of(db, bkmsapp.AppMeta).Get(ctx, bkmsapp.ByID(appID))
				Expect(err).NotTo(HaveOccurred())
				Expect(saved.Type).To(Equal(bkmsapp.AppTypeBKMSApp))
			},
			Entry("bkms-cli 1.0.6 creating trpc gets trpc",
				bkmsapp.AppTypeTRPC,
				map[string]string{"User-Agent": "bkms-cli/1.0.6 (linux/amd64)"},
				bkmsapp.AppTypeTRPC,
			),
			Entry("bkms-cli 1.0.6 creating taf gets taf",
				bkmsapp.AppTypeTAF,
				map[string]string{"User-Agent": "bkms-cli/1.0.6 (darwin/arm64)"},
				bkmsapp.AppTypeTAF,
			),
			Entry("legacy <1.0.3 CLI (go-resty + Bearer) creating trpc gets trpc",
				bkmsapp.AppTypeTRPC,
				map[string]string{
					"User-Agent":    "go-resty/2.17.0 (https://github.com/go-resty/resty)",
					"Authorization": "Bearer dummy-token",
				},
				bkmsapp.AppTypeTRPC,
			),
			Entry("bkms-cli 1.0.7 creating trpc gets canonical bkmsApp",
				bkmsapp.AppTypeTRPC,
				map[string]string{"User-Agent": "bkms-cli/1.0.7 (linux/amd64)"},
				bkmsapp.AppTypeBKMSApp,
			),
			Entry("bkms-cli dev creating trpc gets canonical bkmsApp",
				bkmsapp.AppTypeTRPC,
				map[string]string{"User-Agent": "bkms-cli/dev (linux/amd64)"},
				bkmsapp.AppTypeBKMSApp,
			),
			Entry("browser creating trpc gets canonical bkmsApp",
				bkmsapp.AppTypeTRPC,
				map[string]string{"User-Agent": "Mozilla/5.0 Chrome/140.0"},
				bkmsapp.AppTypeBKMSApp,
			),
		)
	})

	Describe("GET /apps/:appID and GET /workspaces/:workspaceID/apps", func() {
		var (
			trpcApp  *bkmsapp.Application
			tafApp   *bkmsapp.Application
			blankApp *bkmsapp.Application
			helmApp  *bkmsapp.Application
		)

		BeforeEach(func() {
			trpcApp, _ = dbfactory.TrpcApplication(ctx, &dbfactory.TrpcApplicationStores{
				AppStore: store.Of(db, bkmsapp.AppMeta),
			}, &dbfactory.TrpcApplicationOpts{WorkspaceID: ws.ID})

			tafApp, _ = dbfactory.TafApplication(ctx, &dbfactory.TafApplicationStores{
				AppStore: store.Of(db, bkmsapp.AppMeta),
			}, &dbfactory.TafApplicationOpts{WorkspaceID: ws.ID})

			blankID := "blank-app-" + stringx.Random(6)
			rec := doRequest(http.MethodPost, "/workspaces/"+ws.ID+"/bkmsapps", map[string]any{
				"id":          blankID,
				"name":        blankID,
				"framework":   appruntime.FrameworkBlank,
				"language":    appruntime.LanguageGo,
				"buildConfig": pipelineBuildConfig(),
				"appModelSpec": map[string]any{
					"command": []string{"./server"},
				},
			}, nil)
			Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
			var err error
			blankApp, err = store.Of(db, bkmsapp.AppMeta).Get(ctx, bkmsapp.ByID(blankID))
			Expect(err).NotTo(HaveOccurred())

			helmApp = dbfactory.HelmApplication(ctx, &dbfactory.HelmApplicationStores{
				AppStore: store.Of(db, bkmsapp.AppMeta),
			}, &dbfactory.HelmApplicationOpts{
				WorkspaceID: ws.ID,
			})
			Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
				AppID:      helmApp.ID,
				SourceType: imagebuild.SourceTypePipeline,
				Pipeline:   &imagebuild.PipelineConfig{PipelineID: "p-helm"},
			}, "tester")).To(Succeed())
		})

		getDetailType := func(appID string, headers map[string]string) string {
			rec := doRequest(http.MethodGet, "/apps/"+appID, nil, headers)
			Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
			var resp struct {
				Data struct {
					Type string `json:"type"`
				} `json:"data"`
			}
			Expect(json.Unmarshal(rec.Body.Bytes(), &resp)).To(Succeed())
			return resp.Data.Type
		}

		listTypes := func(headers map[string]string) map[string]string {
			rec := doRequest(http.MethodGet, "/workspaces/"+ws.ID+"/apps", nil, headers)
			Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
			var resp struct {
				Data []struct {
					ID   string `json:"id"`
					Type string `json:"type"`
				} `json:"data"`
			}
			Expect(json.Unmarshal(rec.Body.Bytes(), &resp)).To(Succeed())
			types := make(map[string]string, len(resp.Data))
			for _, item := range resp.Data {
				types[item.ID] = item.Type
			}
			return types
		}

		It("projects trpc/taf bkmsApp to legacy types for bkms-cli < 1.0.7 and keeps blank/helm intact", func() {
			legacyHeaders := map[string]string{"User-Agent": "bkms-cli/1.0.6 (linux/amd64)"}

			Expect(getDetailType(trpcApp.ID, legacyHeaders)).To(Equal(bkmsapp.AppTypeTRPC))
			Expect(getDetailType(tafApp.ID, legacyHeaders)).To(Equal(bkmsapp.AppTypeTAF))
			Expect(getDetailType(blankApp.ID, legacyHeaders)).To(Equal(bkmsapp.AppTypeBKMSApp))
			Expect(getDetailType(helmApp.ID, legacyHeaders)).To(Equal(bkmsapp.AppTypeHelm))

			Expect(listTypes(legacyHeaders)).To(Equal(map[string]string{
				trpcApp.ID:  bkmsapp.AppTypeTRPC,
				tafApp.ID:   bkmsapp.AppTypeTAF,
				blankApp.ID: bkmsapp.AppTypeBKMSApp,
				helmApp.ID:  bkmsapp.AppTypeHelm,
			}))
		})

		It("keeps canonical bkmsApp type for bkms-cli >= 1.0.7 and non-CLI clients", func() {
			for _, headers := range []map[string]string{
				{"User-Agent": "bkms-cli/1.0.7 (linux/amd64)"},
				{"User-Agent": "bkms-cli/1.0.7-rc.1 (linux/amd64)"},
				{"User-Agent": "bkms-cli/dev (linux/amd64)"},
				{"User-Agent": "Mozilla/5.0 Chrome/140.0"},
				{},
			} {
				Expect(getDetailType(trpcApp.ID, headers)).To(Equal(bkmsapp.AppTypeBKMSApp))
				Expect(getDetailType(tafApp.ID, headers)).To(Equal(bkmsapp.AppTypeBKMSApp))
				Expect(getDetailType(blankApp.ID, headers)).To(Equal(bkmsapp.AppTypeBKMSApp))
				Expect(getDetailType(helmApp.ID, headers)).To(Equal(bkmsapp.AppTypeHelm))

				Expect(listTypes(headers)).To(Equal(map[string]string{
					trpcApp.ID:  bkmsapp.AppTypeBKMSApp,
					tafApp.ID:   bkmsapp.AppTypeBKMSApp,
					blankApp.ID: bkmsapp.AppTypeBKMSApp,
					helmApp.ID:  bkmsapp.AppTypeHelm,
				}))
			}
		})
	})
})
