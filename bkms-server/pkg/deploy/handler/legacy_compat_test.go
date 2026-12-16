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

	"github.com/bytedance/mockey"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("Legacy deploy routes framework validation and deprecation headers", func() {
	var (
		ctx     context.Context
		db      *mongo.Database
		router  *gin.Engine
		trpcApp *bkmsapp.Application
		tafApp  *bkmsapp.Application
		env     *envmodel.Environment
	)

	doReq := func(method, path string, body any) *httptest.ResponseRecorder {
		var reader *bytes.Reader
		if body != nil {
			payload, err := json.Marshal(body)
			Expect(err).NotTo(HaveOccurred())
			reader = bytes.NewReader(payload)
		} else {
			reader = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, reader)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req = req.WithContext(auth.WithUser(ctx, auth.NewUserByID("tester")))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())

		var envSvc *bkmsenv.EnvService
		fxApp := fxtest.New(
			GinkgoT(),
			bkmsenv.FxModule,
			store.FxModule,
			fx.Populate(&envSvc),
		)
		fxApp.RequireStart()
		DeferCleanup(fxApp.RequireStop)

		ws := dbfactory.Workspace(ctx, store.Of(db, workspace.Meta))
		env = dbfactory.Env(ctx, envSvc, ws.ID)
		trpcApp, _ = dbfactory.TrpcApplication(ctx, &dbfactory.TrpcApplicationStores{
			AppStore: store.Of(db, bkmsapp.AppMeta),
		}, &dbfactory.TrpcApplicationOpts{WorkspaceID: ws.ID})
		tafApp, _ = dbfactory.TafApplication(ctx, &dbfactory.TafApplicationStores{
			AppStore: store.Of(db, bkmsapp.AppMeta),
		}, &dbfactory.TafApplicationOpts{WorkspaceID: ws.ID})

		gin.SetMode(gin.TestMode)
		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		deploy.Register(router.Group(""), New(&storereg.Registry{DB: db}))

		mockey.Mock(perm.NewManager).Return(&perm.StubAllowAnyManager{}).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
	})

	It("serves matching bkmsApp on trpc-deploys and taf-deploys with deprecation headers", func() {
		rec := doReq(http.MethodGet, "/apps/"+trpcApp.ID+"/envs/"+env.Name+"/trpc-deploys?page=1&pageSize=10", nil)
		Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
		Expect(rec.Header().Get("Deprecation")).To(Equal("true"))
		Expect(rec.Header().Get("Link")).To(
			Equal(`</apps/:appID/envs/:envName/bkmsapp-deploys>; rel="successor-version"`),
		)

		rec = doReq(http.MethodGet, "/apps/"+tafApp.ID+"/envs/"+env.Name+"/taf-deploys?page=1&pageSize=10", nil)
		Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
		Expect(rec.Header().Get("Deprecation")).To(Equal("true"))
		Expect(rec.Header().Get("Link")).To(
			Equal(`</apps/:appID/envs/:envName/bkmsapp-deploys>; rel="successor-version"`),
		)
	})

	It("does not emit deprecation headers on bkmsapp-deploys", func() {
		rec := doReq(http.MethodGet, "/apps/"+trpcApp.ID+"/envs/"+env.Name+"/bkmsapp-deploys?page=1&pageSize=10", nil)
		Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
		Expect(rec.Header().Get("Deprecation")).To(BeEmpty())
		Expect(rec.Header().Get("Link")).To(BeEmpty())
	})

	It("rejects mismatched frameworks across all 7 trpc-deploys endpoints with deprecation headers", func() {
		deployID := bson.NewObjectID().Hex()
		snapshotID := bson.NewObjectID().Hex()
		cases := []struct {
			method string
			path   string
			body   any
		}{
			{http.MethodGet, "/apps/" + tafApp.ID + "/envs/" + env.Name + "/trpc-deploys?page=1&pageSize=10", nil},
			{http.MethodGet, "/apps/" + tafApp.ID + "/envs/" + env.Name + "/trpc-deploys/precheck", nil},
			{
				http.MethodPost,
				"/apps/" + tafApp.ID + "/envs/" + env.Name + "/trpc-deploys",
				map[string]any{"imageTag": "v1"},
			},
			{http.MethodDelete, "/apps/" + tafApp.ID + "/envs/" + env.Name + "/trpc-deploys", nil},
			{
				http.MethodGet,
				"/apps/" + tafApp.ID + "/envs/" + env.Name + "/trpc-deploys/" + deployID + "/resource-snapshots?page=1&pageSize=10",
				nil,
			},
			{
				http.MethodGet,
				"/apps/" + tafApp.ID + "/envs/" + env.Name + "/trpc-deploys/" + deployID + "/resource-snapshots/" + snapshotID,
				nil,
			},
			{http.MethodGet, "/apps/" + tafApp.ID + "/envs/" + env.Name + "/trpc-deploys/latest-status", nil},
		}

		for _, tc := range cases {
			rec := doReq(tc.method, tc.path, tc.body)
			Expect(rec.Code).To(Equal(http.StatusBadRequest), "%s %s: %s", tc.method, tc.path, rec.Body.String())
			Expect(rec.Header().Get("Deprecation")).To(Equal("true"), "%s %s", tc.method, tc.path)
			Expect(rec.Header().Get("Link")).To(ContainSubstring("/bkmsapp-deploys"), "%s %s", tc.method, tc.path)
		}
	})

	It("rejects mismatched frameworks across all 7 taf-deploys endpoints with deprecation headers", func() {
		deployID := bson.NewObjectID().Hex()
		snapshotID := bson.NewObjectID().Hex()
		cases := []struct {
			method string
			path   string
			body   any
		}{
			{http.MethodGet, "/apps/" + trpcApp.ID + "/envs/" + env.Name + "/taf-deploys?page=1&pageSize=10", nil},
			{http.MethodGet, "/apps/" + trpcApp.ID + "/envs/" + env.Name + "/taf-deploys/precheck", nil},
			{
				http.MethodPost,
				"/apps/" + trpcApp.ID + "/envs/" + env.Name + "/taf-deploys",
				map[string]any{"imageTag": "v1"},
			},
			{http.MethodDelete, "/apps/" + trpcApp.ID + "/envs/" + env.Name + "/taf-deploys", nil},
			{
				http.MethodGet,
				"/apps/" + trpcApp.ID + "/envs/" + env.Name + "/taf-deploys/" + deployID + "/resource-snapshots?page=1&pageSize=10",
				nil,
			},
			{
				http.MethodGet,
				"/apps/" + trpcApp.ID + "/envs/" + env.Name + "/taf-deploys/" + deployID + "/resource-snapshots/" + snapshotID,
				nil,
			},
			{http.MethodGet, "/apps/" + trpcApp.ID + "/envs/" + env.Name + "/taf-deploys/latest-status", nil},
		}

		for _, tc := range cases {
			rec := doReq(tc.method, tc.path, tc.body)
			Expect(rec.Code).To(Equal(http.StatusBadRequest), "%s %s: %s", tc.method, tc.path, rec.Body.String())
			Expect(rec.Header().Get("Deprecation")).To(Equal("true"), "%s %s", tc.method, tc.path)
			Expect(rec.Header().Get("Link")).To(ContainSubstring("/bkmsapp-deploys"), "%s %s", tc.method, tc.path)
		}
	})
})
