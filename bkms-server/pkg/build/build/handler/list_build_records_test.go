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
	"reflect"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build"
	buildserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("ListBuildRecords", func() {
	var (
		ctx    context.Context
		db     *mongo.Database
		app    *bkmsapp.Application
		router *gin.Engine
		triton bson.ObjectID
	)

	insertRecord := func(buildID, name string, configID *bson.ObjectID, created time.Time) {
		Expect(store.Of(db, imagebuild.RecordMeta).Create(ctx, &imagebuild.Record{
			WorkspaceID:     app.WorkspaceID,
			AppID:           app.ID,
			BuildID:         buildID,
			BuildConfigID:   configID,
			BuildConfigName: name,
			Status:          imagebuild.StatusSuccess,
			CreatedAt:       created,
		})).To(Succeed())
	}

	listRecords := func(query url.Values) *httptest.ResponseRecorder {
		if query == nil {
			query = url.Values{}
		}
		query.Set("page", "1")
		query.Set("pageSize", "5")
		req := httptest.NewRequest(http.MethodGet, "/apps/"+app.ID+"/builds?"+query.Encode(), nil)
		req = req.WithContext(ctx)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	decode := func(rec *httptest.ResponseRecorder) buildserializer.ListBuildRecordsOutput {
		Expect(rec.Code).To(Equal(http.StatusOK))
		var resp buildserializer.ListBuildRecordsOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &resp)).To(Succeed())
		Expect(resp.Data).NotTo(BeNil())
		return resp
	}

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		db = testutil.NewDB(GinkgoT())
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.NewUserByID("tester"))
		app = &bkmsapp.Application{
			ID: "app-" + stringx.Random(8), Name: "demo", WorkspaceID: "ws-" + stringx.Random(6),
			Type: bkmsapp.AppTypeTRPC,
		}
		triton = bson.NewObjectID()
		now := time.Now()
		// 命中的记录更旧，未筛选时落在第一页之外，避免只在当前页内存过滤也能凑出 count。
		insertRecord("b-triton", "triton", &triton, now.Add(-time.Hour))
		for i := 0; i < 5; i++ {
			other := bson.NewObjectID()
			insertRecord(stringx.Random(8), "other", &other, now.Add(time.Duration(i)*time.Second))
		}
		insertRecord("b-empty", "", nil, now.Add(time.Minute))

		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		build.Register(router.Group(""), New(&storereg.Registry{DB: db}))
		mockey.Mock(ginperm.ValidateAppByID).To(func(
			_ context.Context, _ *storereg.Registry, appID string, permType ginperm.Type,
		) (*bkmsapp.Application, error) {
			Expect(permType).To(Equal(ginperm.TypeView))
			Expect(appID).To(Equal(app.ID))
			return app, nil
		}).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
	})

	It("does not define an unassociated field or a name filter", func() {
		typ := reflect.TypeOf(buildserializer.ListBuildRecordsQueryInput{})
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			Expect(field.Name).NotTo(Equal("Unassociated"))
			Expect(field.Tag.Get("form")).NotTo(Equal("unassociated"))
			Expect(field.Tag.Get("form")).NotTo(Equal("buildConfigName"))
		}
	})

	It("includes records with an empty config when buildConfigID is omitted", func() {
		resp := decode(listRecords(nil))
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
	})

	It("does not filter by config name or an unassociated flag", func() {
		query := url.Values{}
		query.Set("buildConfigName", "triton")
		query.Set("unassociated", "true")
		resp := decode(listRecords(query))
		Expect(resp.Data.Count).To(Equal(int64(7)))
	})

	It("returns count equal to the records of the requested buildConfigID", func() {
		query := url.Values{}
		query.Set("buildConfigID", triton.Hex())
		resp := decode(listRecords(query))
		Expect(resp.Data.Count).To(Equal(int64(1)))
		Expect(resp.Data.Results).To(HaveLen(1))
		Expect(resp.Data.Results[0].BuildConfigID).To(Equal(triton.Hex()))
		Expect(resp.Data.Results[0].BuildConfigName).To(Equal("triton"))
	})

	It("uses the name stored on the record after the config is renamed", func() {
		Expect(store.Of(db, imagebuild.BuildConfigMeta).Create(ctx, &imagebuild.BuildConfig{
			ID: triton, AppID: app.ID, Name: "triton-v2",
		})).To(Succeed())
		query := url.Values{}
		query.Set("buildConfigID", triton.Hex())
		resp := decode(listRecords(query))
		Expect(resp.Data.Count).To(Equal(int64(1)))
		Expect(resp.Data.Results[0].BuildConfigName).To(Equal("triton"))
		Expect(resp.Data.Results[0].BuildConfigName).NotTo(Equal("triton-v2"))
		Expect(resp.Data.Results[0].BuildConfigName).NotTo(Equal("--"))
	})

	It("returns an empty page for a legal hex id that matches nothing", func() {
		query := url.Values{}
		query.Set("buildConfigID", bson.NewObjectID().Hex())
		resp := decode(listRecords(query))
		Expect(resp.Data.Count).To(Equal(int64(0)))
		Expect(resp.Data.Results).To(BeEmpty())
	})

	It("treats a blank buildConfigID as no filter", func() {
		query := url.Values{}
		query.Set("buildConfigID", "   ")
		resp := decode(listRecords(query))
		Expect(resp.Data.Count).To(Equal(int64(7)))
	})

	It("returns 400 for an illegal hex buildConfigID", func() {
		query := url.Values{}
		query.Set("buildConfigID", "not-a-hex")
		rec := listRecords(query)
		Expect(rec.Code).To(Equal(http.StatusBadRequest))
		Expect(rec.Code).NotTo(Equal(http.StatusNotFound))
		var body bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &body)).To(Succeed())
		Expect(body.Error.Code).To(Equal(bkerrs.ErrCodeInvalidArgument))
	})
})
