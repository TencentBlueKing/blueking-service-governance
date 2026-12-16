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
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
)

func gatherDeprecatedRouteCount(route, method, client, cliVersion string) float64 {
	mfs, err := prometheus.DefaultGatherer.Gather()
	Expect(err).NotTo(HaveOccurred())
	for _, mf := range mfs {
		if mf.GetName() != "bkms_server_deprecated_route_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			labels := map[string]string{}
			for _, lp := range m.GetLabel() {
				labels[lp.GetName()] = lp.GetValue()
			}
			if labels["route"] == route &&
				labels["method"] == method &&
				labels["client"] == client &&
				labels["cli_version"] == cliVersion {
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}

var _ = Describe("DeprecatedRouteObserver", func() {
	It("sets Deprecation and Link headers and increments Prometheus counter once", func() {
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPut, "/apps/app-1/trpc-spec", nil)
		req.Header.Set("User-Agent", "bkms-cli/1.0.6 (linux/amd64)")
		c.Request = req
		c.Params = gin.Params{{Key: "appID", Value: "app-1"}}

		const route = "PUT /apps/:appID/trpc-spec-test"
		before := gatherDeprecatedRouteCount(route, http.MethodPut, "cli", "1.0.6")

		obs := ginutils.BeginDeprecatedRoute(c, route, "/apps/:appID/startup-config")
		obs.SetApp("ws-1", "app-1")
		obs.Finish()
		// 重复调用 Finish 应为幂等，不再递增指标
		obs.Finish()

		Expect(w.Header().Get(ginutils.HeaderDeprecation)).To(Equal(ginutils.DeprecationValueTrue))
		Expect(w.Header().Get("Link")).To(Equal(`</apps/:appID/startup-config>; rel="successor-version"`))
		Expect(gatherDeprecatedRouteCount(route, http.MethodPut, "cli", "1.0.6")).To(Equal(before + 1))
	})

	It("handles legacy CLI resty UA and non-CLI clients cleanly", func() {
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPost, "/workspaces/ws-1/apps", nil)
		req.Header.Set("User-Agent", "go-resty/2.16.5")
		req.Header.Set("Authorization", "Bearer dummy-token")
		c.Request = req

		const route = "POST /workspaces/:workspaceID/apps#trpc-test"
		before := gatherDeprecatedRouteCount(route, http.MethodPost, "cli", "<1.0.3")

		obs := ginutils.BeginDeprecatedRoute(c, route, "/workspaces/:workspaceID/bkmsapps")
		obs.Finish()

		Expect(w.Header().Get(ginutils.HeaderDeprecation)).To(Equal(ginutils.DeprecationValueTrue))
		Expect(gatherDeprecatedRouteCount(route, http.MethodPost, "cli", "<1.0.3")).To(Equal(before + 1))
	})

	It("normalizes prerelease CLI versions to major.minor.patch in Prometheus labels", func() {
		gin.SetMode(gin.TestMode)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPut, "/apps/app-1/trpc-spec", nil)
		req.Header.Set("User-Agent", "bkms-cli/1.0.7-alpha.custom+build123 (linux/amd64)")
		c.Request = req

		const route = "PUT /apps/:appID/trpc-spec-prerelease-test"
		before := gatherDeprecatedRouteCount(route, http.MethodPut, "cli", "1.0.7")

		obs := ginutils.BeginDeprecatedRoute(c, route, "/apps/:appID/startup-config")
		obs.Finish()

		Expect(gatherDeprecatedRouteCount(route, http.MethodPut, "cli", "1.0.7")).To(Equal(before + 1))
		Expect(gatherDeprecatedRouteCount(route, http.MethodPut, "cli", "1.0.7-alpha.custom+build123")).To(BeZero())
	})

	It("is nil-safe on SetApp and Finish", func() {
		var obs *ginutils.DeprecatedRouteObserver
		Expect(func() {
			obs.SetApp("ws-1", "app-1")
			obs.Finish()
		}).NotTo(Panic())
	})
})
