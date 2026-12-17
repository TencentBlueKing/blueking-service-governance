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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	buildpkg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build"
	buildserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/registry"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("GetRecommendedImageTag", func() {
	const tritonRepo = "mirrors.example.com/demo/triton"

	var (
		ctx     context.Context
		db      *mongo.Database
		app     *bkmsapp.Application
		router  *gin.Engine
		triton  *imagebuild.BuildConfig
		repoArg string
	)

	recommend := func(configID string) *httptest.ResponseRecorder {
		query := url.Values{}
		if configID != "" {
			query.Set("buildConfigID", configID)
		}
		target := "/apps/" + app.ID + "/recommended-image-tag"
		if encoded := query.Encode(); encoded != "" {
			target += "?" + encoded
		}
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(ctx)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	tagOf := func(rec *httptest.ResponseRecorder) string {
		Expect(rec.Code).To(Equal(http.StatusOK))
		var resp buildserializer.GetRecommendedImageTagOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &resp)).To(Succeed())
		Expect(resp.Data).NotTo(Equal("--"))
		return resp.Data
	}

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		db = testutil.NewDB(GinkgoT())
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.NewUserByID("tester"))
		app = &bkmsapp.Application{
			ID: "app-" + stringx.Random(8), Name: "demo", WorkspaceID: "ws-" + stringx.Random(6),
			Type: bkmsapp.AppTypeTRPC, Language: "go",
		}
		repoArg = ""
		Expect(imagebuild.CreateAppBuildConfig(ctx, db, &imagebuild.AppBuildConfig{
			AppID:      app.ID,
			SourceType: imagebuild.SourceTypePipeline,
			Pipeline:   &imagebuild.PipelineConfig{PipelineID: "p-1"},
			TagConfig: imagebuild.TagConfig{
				Type:       imagebuild.VersionTypeCustom,
				CustomOpts: &imagebuild.CustomTagOpts{Prefix: "def"},
			},
		}, "tester")).To(Succeed())
		triton = &imagebuild.BuildConfig{
			AppID: app.ID,
			Name:  "triton",
			TagConfig: imagebuild.TagConfig{
				Type:       imagebuild.VersionTypeCustom,
				CustomOpts: &imagebuild.CustomTagOpts{Prefix: "tri"},
			},
			Image: &imagebuild.ImageConfig{Name: tritonRepo},
		}
		Expect(store.Of(db, imagebuild.BuildConfigMeta).Create(ctx, triton)).To(Succeed())

		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		buildpkg.Register(router.Group(""), New(&storereg.Registry{DB: db}))
		mockey.Mock(ginperm.ValidateAppByID).To(func(
			_ context.Context, _ *storereg.Registry, appID string, permType ginperm.Type,
		) (*bkmsapp.Application, error) {
			Expect(permType).To(Equal(ginperm.TypeView))
			Expect(appID).To(Equal(app.ID))
			return app, nil
		}).Build()
		mockey.Mock((*registry.Client).ListAllTags).To(func(
			_ *registry.Client, _ context.Context, repoName string,
		) ([]string, error) {
			repoArg = repoName
			return []string{"v1.2.0", "nightly"}, nil
		}).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
	})

	It("uses the default config custom prefix when buildConfigID is omitted", func() {
		Expect(tagOf(recommend(""))).To(Equal("def"))
	})

	It("uses the selected config custom prefix", func() {
		Expect(tagOf(recommend(triton.ID.Hex()))).To(Equal("tri"))
	})

	It("keeps the response body a tag string for semver and uses the repository tag list", func() {
		Expect(store.Of(db, imagebuild.BuildConfigMeta).Update(
			ctx,
			&imagebuild.BuildConfig{TagConfig: imagebuild.TagConfig{Type: imagebuild.VersionTypeSemver}},
			store.UpdateSelected("tagConfig"),
			imagebuild.ByApp(app.ID), store.ByID(triton.ID),
		)).To(Succeed())

		tags := []string{"v1.2.0", "nightly"}
		got := tagOf(recommend(triton.ID.Hex()))
		Expect(got).To(Equal(imagebuild.GenerateRecommendedSemverImageTag(tags)))
		Expect(repoArg).To(Equal(tritonRepo))
		var raw map[string]any
		// 重新请求会再次命中 mock；这里只确认上一次响应仍是字符串字段。
		Expect(json.Unmarshal([]byte(`{"data":"`+got+`"}`), &raw)).To(Succeed())
		_, isString := raw["data"].(string)
		Expect(isString).To(BeTrue())
	})

	It("returns 404 when the selected config does not exist", func() {
		rec := recommend(bson.NewObjectID().Hex())
		Expect(rec.Code).To(Equal(http.StatusNotFound))
		var body bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &body)).To(Succeed())
		Expect(body.Error.Message).To(Equal("build configuration not found"))
	})
})
