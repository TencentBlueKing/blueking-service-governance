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

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appdefaults"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appdefaults/handler"
)

func TestHandler(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Application Defaults Handler Suite")
}

var _ = BeforeSuite(func() {
	if err := testutil.SetUpGlobalDatabase(); err != nil {
		panic("failed to set up global database: " + err.Error())
	}
})

var _ = AfterSuite(func() {
	if err := testutil.TeardownGlobalDatabase(); err != nil {
		panic("failed to teardown global database: " + err.Error())
	}
})

var _ = Describe("TkeRouteEni rules handler", func() {
	var (
		ctx       context.Context
		router    *gin.Engine
		ruleStore *appdefaults.RuleStore
		permType  ginperm.Type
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
		req = req.WithContext(auth.WithUser(testutil.NewDefaultTenantContext(), auth.NewUserByID("tester")))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db := testutil.NewDB(GinkgoT())
		ruleStore = store.Of(db, appdefaults.RuleMeta)
		Expect(testutil.CleanupMetaColl(appdefaults.RuleMeta)).To(Succeed())

		gin.SetMode(gin.TestMode)
		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		appdefaults.Register(router.Group(""), handler.New(&storereg.Registry{DB: db}))

		mockey.Mock(ginperm.ValidateWorkspaceByID).To(
			func(_ context.Context, _ *storereg.Registry, workspaceID string, t ginperm.Type) (*workspace.Workspace, error) {
				permType = t
				return &workspace.Workspace{ID: workspaceID}, nil
			},
		).
			Build()
		DeferCleanup(func() {
			mockey.UnPatchAll()
			Expect(testutil.CleanupMetaColl(appdefaults.RuleMeta)).To(Succeed())
		})
	})

	It("supports full CRUD lifecycle and checks workspace permissions", func() {
		const basePath = "/workspaces/ws-vpc/app-spec/tke-route-eni"

		// Initially empty.
		rec := doReq(http.MethodGet, basePath, nil)
		Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
		Expect(permType).To(Equal(ginperm.TypeView))
		var listResp struct {
			Data []struct {
				ID       string   `json:"id"`
				EnvTypes []string `json:"envTypes"`
				Spec     struct {
					Enabled bool `json:"enabled"`
				} `json:"spec"`
			} `json:"data"`
		}
		Expect(json.Unmarshal(rec.Body.Bytes(), &listResp)).To(Succeed())
		Expect(listResp.Data).To(BeEmpty())

		// Create with production and staging enabled.
		rec = doReq(http.MethodPost, basePath, map[string]any{
			"envTypes": []string{"production", "staging"},
			"spec":     map[string]any{"enabled": true},
		})
		Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
		Expect(permType).To(Equal(ginperm.TypeEdit))
		var ruleResp struct {
			Data struct {
				ID       string   `json:"id"`
				EnvTypes []string `json:"envTypes"`
				Spec     struct {
					Enabled bool `json:"enabled"`
				} `json:"spec"`
			} `json:"data"`
		}
		Expect(json.Unmarshal(rec.Body.Bytes(), &ruleResp)).To(Succeed())
		Expect(ruleResp.Data.ID).NotTo(BeEmpty())
		Expect(ruleResp.Data.EnvTypes).To(Equal([]string{"production", "staging"}))
		Expect(ruleResp.Data.Spec.Enabled).To(BeTrue())
		ruleID := ruleResp.Data.ID

		// Update to explicit false covering all four environment types.
		rec = doReq(http.MethodPut, basePath+"/"+ruleID, map[string]any{
			"envTypes": []string{"development", "test", "staging", "production"},
			"spec":     map[string]any{"enabled": false},
		})
		Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
		Expect(json.Unmarshal(rec.Body.Bytes(), &ruleResp)).To(Succeed())
		Expect(ruleResp.Data.ID).To(Equal(ruleID))
		Expect(ruleResp.Data.EnvTypes).To(Equal([]string{"development", "test", "staging", "production"}))
		Expect(ruleResp.Data.Spec.Enabled).To(BeFalse())

		// List reflects updated rule.
		rec = doReq(http.MethodGet, basePath, nil)
		Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
		Expect(json.Unmarshal(rec.Body.Bytes(), &listResp)).To(Succeed())
		Expect(listResp.Data).To(HaveLen(1))
		Expect(listResp.Data[0].ID).To(Equal(ruleID))
		Expect(listResp.Data[0].Spec.Enabled).To(BeFalse())

		// Delete removes the rule.
		rec = doReq(http.MethodDelete, basePath+"/"+ruleID, nil)
		Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
		Expect(permType).To(Equal(ginperm.TypeEdit))

		rec = doReq(http.MethodGet, basePath, nil)
		Expect(rec.Code).To(Equal(http.StatusOK), rec.Body.String())
		Expect(json.Unmarshal(rec.Body.Bytes(), &listResp)).To(Succeed())
		Expect(listResp.Data).To(BeEmpty())
	})

	It("rejects overlapping environment types without altering existing rules", func() {
		const basePath = "/workspaces/ws-vpc-conflict/app-spec/tke-route-eni"

		first := dbfactory.TkeRouteEniRule(ctx, ruleStore, "ws-vpc-conflict", true, "production", "staging")
		second := dbfactory.TkeRouteEniRule(ctx, ruleStore, "ws-vpc-conflict", false, "development")

		// Create overlapping an occupied envType fails.
		rec := doReq(http.MethodPost, basePath, map[string]any{
			"envTypes": []string{"production", "test"},
			"spec":     map[string]any{"enabled": false},
		})
		Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())

		// Update overlapping another rule's envType fails.
		rec = doReq(http.MethodPut, basePath+"/"+second.ID.Hex(), map[string]any{
			"envTypes": []string{"staging"},
			"spec":     map[string]any{"enabled": true},
		})
		Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())

		// Existing rules remain untouched.
		storedFirst, err := ruleStore.Get(ctx, appdefaults.ByID("ws-vpc-conflict", first.ConfigType, first.ID))
		Expect(err).NotTo(HaveOccurred())
		Expect(storedFirst.EnvTypes).To(Equal([]string{"production", "staging"}))
		Expect(*storedFirst.Spec.TkeRouteEni.Enabled).To(BeTrue())

		storedSecond, err := ruleStore.Get(ctx, appdefaults.ByID("ws-vpc-conflict", second.ConfigType, second.ID))
		Expect(err).NotTo(HaveOccurred())
		Expect(storedSecond.EnvTypes).To(Equal([]string{"development"}))
		Expect(*storedSecond.Spec.TkeRouteEni.Enabled).To(BeFalse())
	})

	It("rejects invalid inputs and isolates rule IDs across sections", func() {
		const basePath = "/workspaces/ws-vpc-validate/app-spec/tke-route-eni"

		// Missing enabled field is rejected.
		rec := doReq(http.MethodPost, basePath, map[string]any{
			"envTypes": []string{"production"},
			"spec":     map[string]any{},
		})
		Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())

		// Invalid envType is rejected.
		rec = doReq(http.MethodPost, basePath, map[string]any{
			"envTypes": []string{"prod"},
			"spec":     map[string]any{"enabled": true},
		})
		Expect(rec.Code).To(Equal(http.StatusBadRequest), rec.Body.String())

		// Rule ID belonging to resources section returns 404 on tke-route-eni endpoints.
		resRule := dbfactory.ResourcesRule(ctx, ruleStore, "ws-vpc-validate", "production")
		rec = doReq(http.MethodPut, basePath+"/"+resRule.ID.Hex(), map[string]any{
			"envTypes": []string{"production"},
			"spec":     map[string]any{"enabled": true},
		})
		Expect(rec.Code).To(Equal(http.StatusNotFound), rec.Body.String())

		rec = doReq(http.MethodDelete, basePath+"/"+resRule.ID.Hex(), nil)
		Expect(rec.Code).To(Equal(http.StatusNotFound), rec.Body.String())
	})
})
