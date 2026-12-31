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
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/bytedance/mockey"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	bkmmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars"
	envvartypes "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars/types"
)

var _ = Describe("Env APM binding", func() {
	const sourceApmID, otherApmID = int64(1001), int64(1002)

	var (
		ctx                context.Context
		db                 *mongo.Database
		router             *gin.Engine
		sourceEnv, featEnv *envmodel.Environment
		sourceApm          *bkmmodel.ApmInstConfig
	)

	request := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req = req.WithContext(auth.WithUser(ctx, auth.NewUserByID("tester")))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	apmsPath := func(env *envmodel.Environment) string {
		return fmt.Sprintf("/envs/%s/bkmonitor/apms", env.ID.Hex())
	}
	bind := func(env *envmodel.Environment, apmID int64) *httptest.ResponseRecorder {
		return request(http.MethodPut, fmt.Sprintf("%s/%d", apmsPath(env), apmID))
	}
	bindSource := func() {
		Expect(bkmmodel.NewApmService(db).BindToEnv(ctx, sourceApm, sourceEnv.ID, sourceEnv.Name)).To(Succeed())
	}
	builtinKeys := func(env *envmodel.Environment) []string {
		vars, err := envvars.List(ctx, db, env.WorkspaceID,
			envvars.WithScopes(envvartypes.ScopeEnv(env.Name)), envvars.WithOnlyBuiltin())
		Expect(err).NotTo(HaveOccurred())
		return lo.Map(vars, func(v envvars.ScopedEnvVar, _ int) string { return v.Key })
	}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())
		DeferCleanup(func() {
			Expect(testutil.CleanupMetaColl(bkmmodel.ApmInstConfigMeta)).To(Succeed())
			Expect(testutil.CleanupMetaColl(envvars.ScopedEnvVarMeta)).To(Succeed())
			Expect(testutil.CleanupMetaColl(envmodel.EnvMeta)).To(Succeed())
			Expect(testutil.CleanupMetaColl(bkmsapp.AppMeta)).To(Succeed())
			Expect(testutil.CleanupMetaColl(workspace.Meta)).To(Succeed())
		})

		ws := dbfactory.Workspace(ctx, store.Of(db, workspace.Meta))
		app := dbfactory.ApplicationWithOpts(
			ctx, store.Of(db, bkmsapp.AppMeta), &dbfactory.ApplicationOpts{WorkspaceID: ws.ID},
		)
		envSvc := bkmsenv.NewEnvService(db)
		sourceEnv = dbfactory.Env(ctx, envSvc, ws.ID)
		featEnv = dbfactory.FeatEnv(ctx, envSvc, app, sourceEnv)

		apms := store.Of(db, bkmmodel.ApmInstConfigMeta)
		sourceApm = &bkmmodel.ApmInstConfig{
			WorkspaceID: ws.ID, ApmID: sourceApmID, Name: "source-apm", Token: "source-token", Creator: "tester",
		}
		Expect(apms.Create(ctx, sourceApm)).To(Succeed())
		Expect(apms.Create(ctx, &bkmmodel.ApmInstConfig{
			WorkspaceID: ws.ID, ApmID: otherApmID, Name: "other-apm", Token: "other-token", Creator: "tester",
		})).To(Succeed())

		gin.SetMode(gin.TestMode)
		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		registry := &storereg.Registry{DB: db}
		bkintegrations.Register(router.Group(""), New(registry))

		mockey.Mock(perm.NewManager).Return(&perm.StubAllowAnyManager{}).Build()
		mockey.Mock(storereg.G).Return(registry).Build()
		DeferCleanup(mockey.UnPatchAll)
	})

	It("binds, unbinds and rebinds the source APM for a feature environment", func() {
		bindSource()

		for range 2 {
			rec := bind(featEnv, sourceApmID)
			Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
			Expect(builtinKeys(featEnv)).To(ContainElement(bkmsenv.EnvVarNameApmToken))
			Expect(request(http.MethodGet, apmsPath(featEnv)).Body.String()).To(ContainSubstring(`"apmID":"1001"`))

			rec = request(http.MethodDelete, apmsPath(featEnv))
			Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
			Expect(builtinKeys(featEnv)).To(BeEmpty())
			Expect(request(http.MethodGet, apmsPath(featEnv)).Code).To(Equal(http.StatusNotFound))
		}
		// 来源环境不受影响
		Expect(request(http.MethodGet, apmsPath(sourceEnv)).Code).To(Equal(http.StatusOK))
		Expect(builtinKeys(sourceEnv)).To(ContainElement(bkmsenv.EnvVarNameApmToken))
	})

	It("does not cascade to feature environments when unbinding the source environment", func() {
		bindSource()
		Expect(bind(featEnv, sourceApmID).Code).To(Equal(http.StatusOK))

		Expect(request(http.MethodDelete, apmsPath(sourceEnv)).Code).To(Equal(http.StatusOK))
		Expect(request(http.MethodGet, apmsPath(sourceEnv)).Code).To(Equal(http.StatusNotFound))
		Expect(request(http.MethodGet, apmsPath(featEnv)).Code).To(Equal(http.StatusOK))
	})

	It("rejects binding a feature environment to an APM other than that of its source environment", func() {
		rec := bind(featEnv, sourceApmID)
		Expect(rec.Code).To(Equal(http.StatusBadRequest))
		Expect(rec.Body.String()).To(ContainSubstring("is not bound to any APM"))

		bindSource()
		for _, rec := range []*httptest.ResponseRecorder{
			bind(featEnv, otherApmID),
			request(http.MethodPost, apmsPath(featEnv)),
		} {
			Expect(rec.Code).To(Equal(http.StatusBadRequest))
			Expect(rec.Body.String()).To(ContainSubstring("can only be bound to the APM of its source environment"))
		}
		Expect(request(http.MethodGet, apmsPath(featEnv)).Code).To(Equal(http.StatusNotFound))
	})

	It("still allows a standard environment to bind any APM", func() {
		Expect(bind(sourceEnv, otherApmID).Code).To(Equal(http.StatusOK))
	})
})
