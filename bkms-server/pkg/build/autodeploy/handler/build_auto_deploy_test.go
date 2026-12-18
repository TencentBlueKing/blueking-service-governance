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
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci/pipelineparam"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/autodeploy"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/revision"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	appmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	bkciapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	infraperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("createAppModelBuildDeploy", func() {
	var (
		ctx    context.Context
		db     *mongo.Database
		app    *bkmsapp.Application
		router *gin.Engine
	)

	counts := func() (buildN, deployN int64) {
		var err error
		buildN, err = store.Of(db, imagebuild.RecordMeta).Count(ctx, imagebuild.ByApp(app.ID))
		Expect(err).NotTo(HaveOccurred())
		deployN, err = store.Of(db, appmodel.RecordMeta).Count(ctx, store.Where("appID", app.ID))
		Expect(err).NotTo(HaveOccurred())
		return buildN, deployN
	}

	prepareApp := func(appType, language, framework string) {
		app = &bkmsapp.Application{
			ID:          "app-" + stringx.Random(8),
			Name:        "demo",
			WorkspaceID: "ws-" + stringx.Random(6),
			Type:        appType,
			Language:    language,
			Framework:   framework,
		}
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      app.ID,
			SourceType: imagebuild.SourceTypePipeline,
			Pipeline:   &imagebuild.PipelineConfig{PipelineID: "p-1"},
		}, "tester")).To(Succeed())
		Expect(store.Of(db, imagebuild.BuildConfigMeta).Update(
			ctx, &imagebuild.BuildConfig{Name: "build"}, store.UpdateSelected("name"), imagebuild.ByApp(app.ID),
		)).To(Succeed())
		Expect(store.Of(db, envmodel.EnvMeta).Create(ctx, &envmodel.Environment{
			Name:        "dev",
			DisplayName: "dev",
			Type:        "test",
			WorkspaceID: app.WorkspaceID,
		})).To(Succeed())
	}

	createTriton := func() *imagebuild.BuildConfig {
		cfg := &imagebuild.BuildConfig{AppID: app.ID, Name: "triton"}
		Expect(store.Of(db, imagebuild.BuildConfigMeta).Create(ctx, cfg)).To(Succeed())
		Expect(cfg.ID.IsZero()).To(BeFalse())
		return cfg
	}

	post := func(path string, body map[string]any) *httptest.ResponseRecorder {
		payload, err := json.Marshal(body)
		Expect(err).NotTo(HaveOccurred())
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(ctx)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		db = testutil.NewDB(GinkgoT())
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.NewUserByID("tester"))
		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		autodeploy.Register(router.Group(""), New(&storereg.Registry{DB: db}))

		mockey.Mock(ginperm.ValidateAppByID).To(func(
			_ context.Context, _ *storereg.Registry, appID string, permType ginperm.Type,
		) (*bkmsapp.Application, error) {
			Expect(permType).To(Equal(ginperm.TypeEdit))
			Expect(appID).To(Equal(app.ID))
			return app, nil
		}).Build()
		mockey.Mock(infraperm.NewManager).Return(&infraperm.StubAllowAnyManager{}).Build()
		buildSeq := 0
		mockey.Mock(imagebuild.ExecuteBKCIPipelineBuild).To(func(
			context.Context, *mongo.Database, *bkmsapp.Application, *imagebuild.AppBuildConfig,
			revision.CodeRevision, string,
		) (*bkciapi.PipelineBuildState, map[string]string, error) {
			buildSeq++
			return &bkciapi.PipelineBuildState{
					PipelineID: "p-1",
					BuildID:    fmt.Sprintf("b-%d", buildSeq),
					Status:     "RUNNING",
				}, map[string]string{
					pipelineparam.ImageRegistry: "registry.example.com",
					pipelineparam.ImageName:     "demo/app",
					pipelineparam.ImageTag:      "v1",
				}, nil
		}).Build()
		mockey.Mock(taskq.Enqueue).Return(nil).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
	})

	DescribeTable("rejects an illegal build config id before writing records",
		func(path, appType, language, framework string) {
			prepareApp(appType, language, framework)
			beforeBuild, beforeDeploy := counts()
			rec := post(fmt.Sprintf(path, app.ID), map[string]any{
				"revisionType":  "branch",
				"revision":      "main",
				"imageTag":      "v1",
				"buildConfigID": "not-a-hex",
			})
			Expect(rec.Code).To(Equal(http.StatusBadRequest))
			var body bkerrs.GinErrorOutput
			Expect(json.Unmarshal(rec.Body.Bytes(), &body)).To(Succeed())
			Expect(body.Error.Code).To(Equal(bkerrs.ErrCodeInvalidArgument))
			Expect(body.Error.Message).NotTo(ContainSubstring("does not support build auto deploy"))
			afterBuild, afterDeploy := counts()
			Expect(afterBuild).To(Equal(beforeBuild))
			Expect(afterDeploy).To(Equal(beforeDeploy))
		},
		Entry("trpc", "/apps/%s/envs/dev/trpc-build-deploys", bkmsapp.AppTypeTRPC, "go", ""),
		Entry("taf", "/apps/%s/envs/dev/taf-build-deploys", bkmsapp.AppTypeTAF, "cpp", ""),
		Entry("bkmsApp", "/apps/%s/envs/dev/build-deploys", bkmsapp.AppTypeBKMSApp, "go", "trpc"),
	)

	It("writes no build or deploy record when the config is soft deleted", func() {
		prepareApp(bkmsapp.AppTypeTRPC, "go", "")
		triton := createTriton()
		Expect(store.Of(db, imagebuild.BuildConfigMeta).Update(
			ctx, &imagebuild.BuildConfig{Deleted: true}, store.UpdateSelected("deleted"),
			imagebuild.ByApp(app.ID), store.ByID(triton.ID),
		)).To(Succeed())
		beforeBuild, beforeDeploy := counts()
		rec := post(fmt.Sprintf("/apps/%s/envs/dev/trpc-build-deploys", app.ID), map[string]any{
			"revisionType": "branch", "revision": "main", "imageTag": "v1",
			"buildConfigID": triton.ID.Hex(),
		})
		Expect(rec.Code).To(Equal(http.StatusNotFound))
		var body bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &body)).To(Succeed())
		Expect(body.Error.Message).To(Equal("build configuration not found"))
		afterBuild, afterDeploy := counts()
		Expect(afterBuild).To(Equal(beforeBuild))
		Expect(afterDeploy).To(Equal(beforeDeploy))
	})

	It("writes no build or deploy record when the config belongs to another app", func() {
		prepareApp(bkmsapp.AppTypeTRPC, "go", "")
		otherID := app.ID + "-other"
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID: otherID, SourceType: imagebuild.SourceTypePipeline,
			Pipeline: &imagebuild.PipelineConfig{PipelineID: "p-other"},
		}, "tester")).To(Succeed())
		other, err := imagebuild.GetAppBuildConfig(ctx, db, otherID)
		Expect(err).NotTo(HaveOccurred())
		beforeBuild, beforeDeploy := counts()
		rec := post(fmt.Sprintf("/apps/%s/envs/dev/trpc-build-deploys", app.ID), map[string]any{
			"revisionType": "branch", "revision": "main", "imageTag": "v1",
			"buildConfigID": other.ConfigID.Hex(),
		})
		Expect(rec.Code).To(Equal(http.StatusNotFound))
		afterBuild, afterDeploy := counts()
		Expect(afterBuild).To(Equal(beforeBuild))
		Expect(afterDeploy).To(Equal(beforeDeploy))
	})

	It("writes no build or deploy record when the app has no default config", func() {
		prepareApp(bkmsapp.AppTypeTRPC, "go", "")
		_, err := store.Of(db, imagebuild.BuildSourceMeta).Collection().UpdateOne(
			ctx, bson.M{"appID": app.ID}, bson.M{"$unset": bson.M{"defaultConfigID": ""}},
		)
		Expect(err).NotTo(HaveOccurred())
		beforeBuild, beforeDeploy := counts()
		rec := post(fmt.Sprintf("/apps/%s/envs/dev/trpc-build-deploys", app.ID), map[string]any{
			"revisionType": "branch", "revision": "main", "imageTag": "v1",
		})
		Expect(rec.Code).To(Equal(http.StatusNotFound))
		var body bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &body)).To(Succeed())
		Expect(body.Error.Message).To(Equal("build configuration not found"))
		afterBuild, afterDeploy := counts()
		Expect(afterBuild).To(Equal(beforeBuild))
		Expect(afterDeploy).To(Equal(beforeDeploy))
	})

	It("stores the selected config id and name when build and deploy succeeds", func() {
		prepareApp(bkmsapp.AppTypeTRPC, "go", "")
		triton := createTriton()
		rec := post(fmt.Sprintf("/apps/%s/envs/dev/trpc-build-deploys", app.ID), map[string]any{
			"revisionType": "branch", "revision": "main", "imageTag": "v1",
			"buildConfigID": triton.ID.Hex(),
		})
		Expect(rec.Code).To(Equal(http.StatusOK))
		var resp struct {
			Data struct {
				BuildConfigID   string `json:"buildConfigID"`
				BuildConfigName string `json:"buildConfigName"`
			} `json:"data"`
		}
		Expect(json.Unmarshal(rec.Body.Bytes(), &resp)).To(Succeed())
		Expect(resp.Data.BuildConfigID).To(Equal(triton.ID.Hex()))
		Expect(resp.Data.BuildConfigName).To(Equal("triton"))
		Expect(resp.Data.BuildConfigID).NotTo(Equal("--"))
		Expect(resp.Data.BuildConfigName).NotTo(Equal("--"))

		stored, err := store.Of(db, imagebuild.RecordMeta).List(ctx, imagebuild.ByApp(app.ID))
		Expect(err).NotTo(HaveOccurred())
		Expect(stored).To(HaveLen(1))
		Expect(stored[0].BuildConfigID).NotTo(BeNil())
		Expect(*stored[0].BuildConfigID).To(Equal(triton.ID))
		Expect(stored[0].BuildConfigName).To(Equal("triton"))
	})
})
