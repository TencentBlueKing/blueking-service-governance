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
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	buildimage "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	deployserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("ListAppModelDeployRecords build config filter", func() {
	var (
		ctx    context.Context
		db     *mongo.Database
		app    *bkmsapp.Application
		env    *envmodel.Environment
		router *gin.Engine
		triton bson.ObjectID
	)

	routes := []string{
		"/apps/%s/envs/%s/bkmsapp-deploys",
		"/apps/%s/envs/%s/trpc-deploys",
		"/apps/%s/envs/%s/taf-deploys",
	}

	insertRecord := func(imageTag string, configID *bson.ObjectID, created time.Time) {
		Expect(store.Of(db, appmodeldeploy.RecordMeta).Create(ctx, &appmodeldeploy.Record{
			WorkspaceID:   app.WorkspaceID,
			AppID:         app.ID,
			EnvName:       env.Name,
			ImageTag:      imageTag,
			Status:        appmodeldeploy.StatusDeployed,
			BuildConfigID: configID,
			CreatedAt:     created,
			UpdatedAt:     created,
		})).To(Succeed())
	}

	listRecords := func(pathFmt string, query url.Values) *httptest.ResponseRecorder {
		if query == nil {
			query = url.Values{}
		}
		query.Set("page", "1")
		query.Set("pageSize", "5")
		req := httptest.NewRequest(
			http.MethodGet,
			stringf(pathFmt, app.ID, env.Name)+"?"+query.Encode(),
			nil,
		)
		req = req.WithContext(ctx)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	decode := func(rec *httptest.ResponseRecorder) deployserializer.ListAppModelDeployRecordsOutput {
		Expect(rec.Code).To(Equal(http.StatusOK))
		var resp deployserializer.ListAppModelDeployRecordsOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &resp)).To(Succeed())
		return resp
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
		}
		env = &envmodel.Environment{Name: "staging"}
		triton = bson.NewObjectID()
		Expect(store.Of(db, buildimage.BuildConfigMeta).Create(ctx, &buildimage.BuildConfig{
			ID:    triton,
			AppID: app.ID,
			Name:  "triton",
		})).To(Succeed())
		now := time.Now()
		insertRecord("v-triton", &triton, now.Add(-time.Hour))
		for i := 0; i < 5; i++ {
			other := bson.NewObjectID()
			insertRecord("v-other-"+stringx.Random(4), &other, now.Add(time.Duration(i)*time.Second))
		}
		insertRecord("v-empty", nil, now.Add(time.Minute))

		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		deploy.Register(router.Group(""), New(&storereg.Registry{DB: db}))
		mockey.Mock(ginperm.ValidateAppEnvByName).To(func(
			_ context.Context, _ *storereg.Registry, appID, envName string, permType ginperm.Type,
		) (*bkmsapp.Application, *envmodel.Environment, error) {
			Expect(permType).To(Equal(ginperm.TypeView))
			Expect(appID).To(Equal(app.ID))
			Expect(envName).To(Equal(env.Name))
			return app, env, nil
		}).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
	})

	It("does not define unassociated or buildConfigName query fields", func() {
		typ := reflect.TypeOf(deployserializer.ListAppModelDeployRecordsInput{})
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			Expect(field.Name).NotTo(Equal("Unassociated"))
			Expect(field.Tag.Get("form")).NotTo(Equal("unassociated"))
			Expect(field.Tag.Get("form")).NotTo(Equal("buildConfigName"))
		}
	})

	It("includes records with an empty config when buildConfigID is omitted", func() {
		for _, route := range routes {
			resp := decode(listRecords(route, nil))
			Expect(resp.Data.Count).To(BeNumerically(">=", int64(1)))
			var sawEmpty bool
			for _, item := range resp.Data.Results {
				Expect(item.BuildConfigID).NotTo(Equal("--"))
				Expect(item.BuildConfigName).NotTo(Equal("--"))
				if item.BuildConfigID == "" && item.BuildConfigName == "" {
					sawEmpty = true
				}
			}
			Expect(sawEmpty).To(BeTrue())
		}
	})

	It("does not filter by buildConfigName or an unassociated flag", func() {
		query := url.Values{}
		query.Set("buildConfigName", "triton")
		query.Set("unassociated", "true")
		for _, route := range routes {
			resp := decode(listRecords(route, query))
			Expect(resp.Data.Count).To(Equal(int64(7)))
		}
	})

	It("returns count equal to the records of the requested buildConfigID", func() {
		query := url.Values{}
		query.Set("buildConfigID", triton.Hex())
		for _, route := range routes {
			resp := decode(listRecords(route, query))
			Expect(resp.Data.Count).To(Equal(int64(1)))
			Expect(resp.Data.Results).To(HaveLen(1))
			Expect(resp.Data.Results[0].BuildConfigID).To(Equal(triton.Hex()))
			Expect(resp.Data.Results[0].BuildConfigName).To(Equal("triton"))
		}
	})

	It("uses the current config name even after the config is renamed and soft deleted", func() {
		Expect(store.Of(db, buildimage.BuildConfigMeta).Update(
			ctx,
			&buildimage.BuildConfig{Name: "triton-v2", Deleted: true},
			store.UpdateSelected("name", "deleted"),
			buildimage.ByApp(app.ID),
			store.ByID(triton),
		)).To(Succeed())
		query := url.Values{}
		query.Set("buildConfigID", triton.Hex())
		for _, route := range routes {
			resp := decode(listRecords(route, query))
			Expect(resp.Data.Count).To(Equal(int64(1)))
			Expect(resp.Data.Results[0].BuildConfigName).To(Equal("triton-v2"))
		}
	})

	It("returns an empty page for a legal hex buildConfigID that matches nothing", func() {
		query := url.Values{}
		query.Set("buildConfigID", bson.NewObjectID().Hex())
		for _, route := range routes {
			resp := decode(listRecords(route, query))
			Expect(resp.Data.Count).To(Equal(int64(0)))
			Expect(resp.Data.Results).To(BeEmpty())
		}
	})

	It("treats a blank buildConfigID as no filter", func() {
		query := url.Values{}
		query.Set("buildConfigID", "   ")
		for _, route := range routes {
			resp := decode(listRecords(route, query))
			Expect(resp.Data.Count).To(Equal(int64(7)))
		}
	})

	It("returns 400 for an illegal hex buildConfigID", func() {
		query := url.Values{}
		query.Set("buildConfigID", "not-a-hex")
		for _, route := range routes {
			rec := listRecords(route, query)
			Expect(rec.Code).To(Equal(http.StatusBadRequest))
			var body bkerrs.GinErrorOutput
			Expect(json.Unmarshal(rec.Body.Bytes(), &body)).To(Succeed())
			Expect(body.Error.Code).To(Equal(bkerrs.ErrCodeInvalidArgument))
		}
	})
})

func stringf(format string, args ...any) string {
	return fmt.Sprintf(format, args...)
}
