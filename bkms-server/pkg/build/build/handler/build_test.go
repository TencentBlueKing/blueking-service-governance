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
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build"
	buildserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/revision"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	bkciapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("CreateBuild", func() {
	var (
		ctx       context.Context
		db        *mongo.Database
		app       *bkmsapp.Application
		router    *gin.Engine
		defaultID bson.ObjectID
	)

	countRecords := func() int64 {
		n, err := store.Of(db, imagebuild.RecordMeta).Count(ctx, imagebuild.ByApp(app.ID))
		Expect(err).NotTo(HaveOccurred())
		return n
	}

	postBuild := func(body map[string]any) *httptest.ResponseRecorder {
		payload, err := json.Marshal(body)
		Expect(err).NotTo(HaveOccurred())
		req := httptest.NewRequest(http.MethodPost, "/apps/"+app.ID+"/builds", bytes.NewReader(payload))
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
		app = &bkmsapp.Application{
			ID:          "app-" + stringx.Random(8),
			Name:        "demo",
			WorkspaceID: "ws-" + stringx.Random(6),
			Type:        bkmsapp.AppTypeTRPC,
			Language:    "go",
		}
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      app.ID,
			SourceType: imagebuild.SourceTypePipeline,
			Pipeline:   &imagebuild.PipelineConfig{PipelineID: "p-1"},
		}, "tester")).To(Succeed())
		Expect(store.Of(db, imagebuild.BuildConfigMeta).Update(
			ctx, &imagebuild.BuildConfig{Name: "build"}, store.UpdateSelected("name"), imagebuild.ByApp(app.ID),
		)).To(Succeed())
		current, err := imagebuild.GetAppBuildConfig(ctx, db, app.ID)
		Expect(err).NotTo(HaveOccurred())
		defaultID = current.ConfigID

		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		build.Register(router.Group(""), New(&storereg.Registry{DB: db}))

		mockey.Mock(ginperm.ValidateAppByID).To(func(
			_ context.Context, _ *storereg.Registry, appID string, permType ginperm.Type,
		) (*bkmsapp.Application, error) {
			Expect(permType).To(Equal(ginperm.TypeEdit))
			Expect(appID).To(Equal(app.ID))
			return app, nil
		}).Build()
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

	assertDefault := func(rec *httptest.ResponseRecorder) {
		Expect(rec.Code).To(Equal(http.StatusOK))
		var resp buildserializer.CreateBuildOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &resp)).To(Succeed())
		Expect(resp.Data).NotTo(BeNil())
		Expect(resp.Data.BuildConfigID).To(Equal(defaultID.Hex()))
		Expect(resp.Data.BuildConfigName).To(Equal("build"))
		Expect(resp.Data.BuildConfigID).NotTo(Equal("--"))
		Expect(resp.Data.BuildConfigName).NotTo(Equal("--"))
	}

	It("uses the default config when buildConfigID is omitted", func() {
		assertDefault(postBuild(map[string]any{
			"revisionType": "branch",
			"revision":     "main",
			"imageTag":     "v1",
		}))
	})

	It("uses the default config when buildConfigID is an empty string", func() {
		assertDefault(postBuild(map[string]any{
			"revisionType":  "branch",
			"revision":      "main",
			"imageTag":      "v1",
			"buildConfigID": "",
		}))
	})

	It("uses the default config when buildConfigID is blank", func() {
		assertDefault(postBuild(map[string]any{
			"revisionType":  "branch",
			"revision":      "main",
			"imageTag":      "v1",
			"buildConfigID": "  \t",
		}))
	})

	It("returns 400 INVALID_ARGUMENT and writes no record for an illegal hex id", func() {
		before := countRecords()
		rec := postBuild(map[string]any{
			"revisionType":  "branch",
			"revision":      "main",
			"imageTag":      "v1",
			"buildConfigID": "not-a-hex",
		})
		Expect(rec.Code).To(Equal(http.StatusBadRequest))
		var body bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &body)).To(Succeed())
		Expect(body.Error.Code).To(Equal(bkerrs.ErrCodeInvalidArgument))
		Expect(countRecords()).To(Equal(before))
	})

	It("returns 404 build configuration not found and writes no record when the config is missing", func() {
		before := countRecords()
		rec := postBuild(map[string]any{
			"revisionType":  "branch",
			"revision":      "main",
			"imageTag":      "v1",
			"buildConfigID": bson.NewObjectID().Hex(),
		})
		Expect(rec.Code).To(Equal(http.StatusNotFound))
		var body bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &body)).To(Succeed())
		Expect(body.Error.Code).To(Equal(bkerrs.ErrCodeNotFound))
		Expect(body.Error.Message).To(Equal("build configuration not found"))
		Expect(countRecords()).To(Equal(before))
	})

	It("returns 404 and writes no record when the app has no default config", func() {
		_, err := store.Of(db, imagebuild.BuildSourceMeta).Collection().UpdateOne(
			ctx, bson.M{"appID": app.ID}, bson.M{"$unset": bson.M{"defaultConfigID": ""}},
		)
		Expect(err).NotTo(HaveOccurred())
		before := countRecords()
		rec := postBuild(map[string]any{
			"revisionType": "branch",
			"revision":     "main",
			"imageTag":     "v1",
		})
		Expect(rec.Code).To(Equal(http.StatusNotFound))
		var body bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &body)).To(Succeed())
		Expect(body.Error.Message).To(Equal("build configuration not found"))
		Expect(countRecords()).To(Equal(before))
	})
})
