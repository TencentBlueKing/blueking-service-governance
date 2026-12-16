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

package ginutils_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
)

var _ = Describe("RequireBSCP", func() {
	var (
		originalCfg *config.Config
		router      *gin.Engine
	)

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		originalCfg = config.G
		config.G = &config.Config{}
		config.G.FeatureIntegrations.EnableBSCP = true

		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		router.GET("/bscp", ginutils.RequireBSCP(), func(c *gin.Context) {
			ginutils.OK(c, map[string]string{"status": "ok"})
		})
	})

	AfterEach(func() {
		config.G = originalCfg
	})

	It("should pass through when bscp is enabled", func() {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/bscp", nil))

		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(MatchJSON(`{"status": "ok"}`))
	})

	It("should reject with BSCP_DISABLED when bscp is disabled", func() {
		config.G.FeatureIntegrations.EnableBSCP = false

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/bscp", nil))

		Expect(rec.Code).To(Equal(http.StatusNotImplemented))
		var out bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &out)).To(Succeed())
		Expect(out.Error.Code).To(Equal(bkerrs.ErrCodeNotImplemented))
		Expect(out.Error.Message).To(Equal("bscp is disabled in current environment"))
		// 业务明细保持在首位，翻译后追加的排查明细排在其后
		Expect(out.Error.Details).To(HaveLen(2))
		Expect(out.Error.Details[0]["code"]).To(Equal(string(bkerrs.ErrDetailCodeBSCPDisabled)))
	})
})

var _ = Describe("RequireKubeInsight", func() {
	var (
		originalCfg *config.Config
		router      *gin.Engine
	)

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		originalCfg = config.G
		config.G = &config.Config{}
		config.G.FeatureIntegrations.EnableKubeInsight = true

		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		router.GET("/kube-insight", ginutils.RequireKubeInsight(), func(c *gin.Context) {
			ginutils.OK(c, map[string]string{"status": "ok"})
		})
	})

	AfterEach(func() {
		config.G = originalCfg
	})

	It("should pass through when kube-insight is enabled", func() {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/kube-insight", nil))

		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(MatchJSON(`{"status": "ok"}`))
	})

	It("should reject with KUBE_INSIGHT_DISABLED when kube-insight is disabled", func() {
		config.G.FeatureIntegrations.EnableKubeInsight = false

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/kube-insight", nil))

		Expect(rec.Code).To(Equal(http.StatusNotImplemented))
		var out bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &out)).To(Succeed())
		Expect(out.Error.Code).To(Equal(bkerrs.ErrCodeNotImplemented))
		Expect(out.Error.Message).To(Equal("kube-insight is disabled in current environment"))
		Expect(out.Error.Details).To(HaveLen(2))
		Expect(out.Error.Details[0]["code"]).To(Equal(string(bkerrs.ErrDetailCodeKubeInsightDisabled)))
	})
})

var _ = Describe("RequireLinkedSystemResStateChange", func() {
	var (
		originalCfg *config.Config
		router      *gin.Engine
	)

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		originalCfg = config.G
		config.G = &config.Config{}
		config.G.FeatureIntegrations.EnableLinkedSystemResStateChange = true

		router = gin.New()
		router.Use(bkerrs.ErrorHandler())
		router.GET("/linked-system-resources", ginutils.RequireLinkedSystemResStateChange(), func(c *gin.Context) {
			ginutils.OK(c, map[string]string{"status": "ok"})
		})
	})

	AfterEach(func() {
		config.G = originalCfg
	})

	It("should pass through when linked system resource state change is enabled", func() {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/linked-system-resources", nil))

		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(MatchJSON(`{"status": "ok"}`))
	})

	It("should reject with LINKED_SYSTEM_RESOURCE_STATE_CHANGE_DISABLED when disabled", func() {
		config.G.FeatureIntegrations.EnableLinkedSystemResStateChange = false

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/linked-system-resources", nil))

		Expect(rec.Code).To(Equal(http.StatusNotImplemented))
		var out bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &out)).To(Succeed())
		Expect(out.Error.Code).To(Equal(bkerrs.ErrCodeNotImplemented))
		Expect(out.Error.Message).To(Equal(
			"linked system resource state change is disabled in current environment",
		))
		Expect(out.Error.Details).To(HaveLen(2))
		Expect(out.Error.Details[0]["code"]).To(Equal(
			string(bkerrs.ErrDetailCodeLinkedSystemResStateChangeDisabled),
		))
	})
})
