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

package depservice_test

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

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/handler"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/fake"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
)

var _ = Describe("Redis instance and binding APIs", func() {
	var (
		ctx                              context.Context
		router                           *gin.Engine
		instancePath, bindingPath, appID string
		input                            gin.H
	)

	BeforeEach(func() {
		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.NewUserByID("tester"))
		db := testutil.NewDB(GinkgoT())
		// 不同构建的预置服务清单可能不含 Redis，显式准备接口需要的默认方案。
		services := testutil.NewStore(GinkgoT(), model.ServiceMeta)
		redis := &model.Service{
			Name:        provider.ServiceNameRedis,
			DisplayName: "Redis",
			Plans: []model.ServicePlan{{
				Name:         "default",
				ProviderType: model.ProviderTypeSystemAllocated,
				Config:       map[string]any{},
			}},
		}
		_, err := services.Upsert(ctx, redis, model.ByName(redis.Name))
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() {
			Expect(services.DeleteIfExists(ctx, model.ByName(redis.Name))).To(Succeed())
		})

		workspaces := testutil.NewStore(GinkgoT(), workspace.Meta)
		apps := testutil.NewStore(GinkgoT(), bkmsapp.AppMeta)
		ws := dbfactory.Workspace(ctx, workspaces)
		app := dbfactory.ApplicationWithOpts(ctx, apps, &dbfactory.ApplicationOpts{WorkspaceID: ws.ID})
		appID = app.ID
		DeferCleanup(func() {
			Expect(apps.DeleteIfExists(ctx, bkmsapp.ByID(app.ID))).To(Succeed())
			Expect(workspaces.DeleteIfExists(ctx, workspace.ByWorkspaceID(ws.ID))).To(Succeed())
			Expect(testutil.CleanupMetaColl(model.ServiceBindingMeta)).To(Succeed())
			Expect(testutil.CleanupMetaColl(model.ServiceInstanceMeta)).To(Succeed())
		})

		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		depservice.Register(router.Group(""), handler.New(&storereg.Registry{DB: db}))
		DeferCleanup(mockey.Mock(perm.NewManager).Return(&perm.StubAllowAnyManager{}).Build().UnPatch)
		DeferCleanup(mockey.Mock(provider.New).Return(&fake.Provider{CreateAsync: true}, nil).Build().UnPatch)

		instancePath = "/workspaces/" + ws.ID + "/deps/redis"
		bindingPath = "/apps/" + app.ID + "/deps/redis/bindings"
		input = gin.H{
			"name": "shared", "scopeType": "envType", "bkBizID": 1, "dbAppAbbr": "test",
			"clusterType": "RedisInstance", "clusterName": "shared", "dbVersion": "Redis-6",
			"port": 6379, "databases": 1,
		}
	})

	request := func(method, path string, body any, status int, output any) {
		GinkgoHelper()
		payload, err := json.Marshal(body)
		Expect(err).NotTo(HaveOccurred())
		req := httptest.NewRequestWithContext(ctx, method, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		Expect(rec.Code).To(Equal(status), rec.Body.String())
		if output != nil {
			Expect(json.Unmarshal(rec.Body.Bytes(), output)).To(Succeed())
		}
	}

	It("round trips multiple types and lists an application only once", func() {
		input["scopeValues"] = []string{"development", "test"}
		var created serializer.CreateRedisInstanceOutput
		request(http.MethodPost, instancePath, input, http.StatusCreated, &created)
		id := created.Data.ID
		byType := map[string]string{"development": id, "test": id}
		var binding serializer.BindingOutput
		request(http.MethodPost, bindingPath, gin.H{"name": "cache", "envTypeInstanceMap": byType},
			http.StatusCreated, &binding)
		Expect(binding.Data.EnvTypeInstanceMap).To(Equal(byType))

		var detail serializer.GetRedisInstanceOutput
		request(http.MethodGet, instancePath+"/"+id, nil, http.StatusOK, &detail)
		Expect(detail.Data.ScopeValues).To(Equal([]string{"development", "test"}))
		Expect(detail.Data.UsedAppIDs).To(Equal([]string{appID}))

		request(http.MethodPut, bindingPath+"/cache", gin.H{"envTypeInstanceMap": gin.H{"production": id}},
			http.StatusBadRequest, nil)
		var updated serializer.BindingOutput
		request(http.MethodPut, bindingPath+"/cache", gin.H{"envTypeInstanceMap": gin.H{"test": id}},
			http.StatusOK, &updated)
		Expect(updated.Data.EnvTypeInstanceMap).To(Equal(map[string]string{"test": id}))
	})

	It("requires a non-empty list of valid environment types", func() {
		request(http.MethodPost, instancePath, input, http.StatusBadRequest, nil)
		input["scopeValues"] = []string{"test", "unknown"}
		request(http.MethodPost, instancePath, input, http.StatusBadRequest, nil)
		input["scopeValues"] = []string{"test"}
		var created serializer.CreateRedisInstanceOutput
		request(http.MethodPost, instancePath, input, http.StatusCreated, &created)
		var list serializer.ListRedisInstancesOutput
		request(http.MethodGet, instancePath, nil, http.StatusOK, &list)
		Expect(list.Data).To(HaveLen(1))
		Expect(list.Data[0].ScopeValues).To(Equal([]string{"test"}))
	})

	It("returns an empty array for workspace scope", func() {
		input["scopeType"] = "workspace"
		var created serializer.CreateRedisInstanceOutput
		request(http.MethodPost, instancePath, input, http.StatusCreated, &created)
		var detail serializer.GetRedisInstanceOutput
		request(http.MethodGet, instancePath+"/"+created.Data.ID, nil, http.StatusOK, &detail)
		Expect(detail.Data.ScopeValues).To(Equal([]string{}))
	})
})
