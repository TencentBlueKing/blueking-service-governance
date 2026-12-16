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
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/autodeploy"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("Legacy build-deploy routes deprecation headers and framework checks", func() {
	var (
		ctx     context.Context
		db      *mongo.Database
		router  *gin.Engine
		trpcApp *bkmsapp.Application
		tafApp  *bkmsapp.Application
		helmApp *bkmsapp.Application
	)

	post := func(path string, body any) *httptest.ResponseRecorder {
		payload, err := json.Marshal(body)
		Expect(err).NotTo(HaveOccurred())
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(auth.WithUser(ctx, auth.NewUserByID("tester")))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())
		ws := dbfactory.Workspace(ctx, store.Of(db, workspace.Meta))

		trpcApp, _ = dbfactory.TrpcApplication(ctx, &dbfactory.TrpcApplicationStores{
			AppStore: store.Of(db, bkmsapp.AppMeta),
		}, &dbfactory.TrpcApplicationOpts{WorkspaceID: ws.ID})
		tafApp, _ = dbfactory.TafApplication(ctx, &dbfactory.TafApplicationStores{
			AppStore: store.Of(db, bkmsapp.AppMeta),
		}, &dbfactory.TafApplicationOpts{WorkspaceID: ws.ID})
		helmApp = dbfactory.ApplicationWithOpts(ctx, store.Of(db, bkmsapp.AppMeta), &dbfactory.ApplicationOpts{
			WorkspaceID: ws.ID,
			Type:        bkmsapp.AppTypeHelm,
		})

		gin.SetMode(gin.TestMode)
		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		autodeploy.Register(router.Group(""), New(&storereg.Registry{DB: db}))

		mockey.Mock(perm.NewManager).Return(&perm.StubAllowAnyManager{}).Build()
	})

	AfterEach(func() {
		mockey.UnPatchAll()
	})

	It("emits deprecation headers and rejects framework mismatch on trpc-build-deploys", func() {
		rec := post("/apps/"+tafApp.ID+"/envs/dev/trpc-build-deploys", map[string]any{"branch": "main"})
		Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())
		Expect(rec.Header().Get("Deprecation")).To(Equal("true"))
		Expect(rec.Header().Get("Link")).To(
			Equal(`</apps/:appID/envs/:envName/build-deploys>; rel="successor-version"`),
		)
	})

	It("emits deprecation headers and rejects framework mismatch on taf-build-deploys", func() {
		rec := post("/apps/"+trpcApp.ID+"/envs/dev/taf-build-deploys", map[string]any{"branch": "main"})
		Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())
		Expect(rec.Header().Get("Deprecation")).To(Equal("true"))
		Expect(rec.Header().Get("Link")).To(
			Equal(`</apps/:appID/envs/:envName/build-deploys>; rel="successor-version"`),
		)
	})

	It("does not emit deprecation headers on build-deploys", func() {
		rec := post("/apps/"+helmApp.ID+"/envs/dev/build-deploys", map[string]any{"branch": "main"})
		Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())
		Expect(rec.Header().Get("Deprecation")).To(BeEmpty())
		Expect(rec.Header().Get("Link")).To(BeEmpty())
	})
})
