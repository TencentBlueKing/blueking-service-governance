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

// serveRoute 注册单条 Gin 路由并发起测试请求，确保请求走完 Gin 路由匹配流程（从而填充 c.FullPath()）。
func serveRoute(
	method, pattern, reqTarget string,
	headers map[string]string,
	handler gin.HandlerFunc,
) *httptest.ResponseRecorder {
	r := gin.New()
	r.Handle(method, pattern, handler)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, reqTarget, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	r.ServeHTTP(w, req)
	return w
}

var _ = Describe("DeprecatedRouteObserver", func() {
	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
	})

	It("sets Deprecation header, derives route from FullPath without query string, and counts once", func() {
		const routePath = "/apps/:appID/trpc-spec-test"
		before := gatherDeprecatedRouteCount(routePath, http.MethodPut, "cli", "1.0.6")

		w := serveRoute(
			http.MethodPut,
			routePath,
			// 刻意携带路径参数值与 GET 查询参数，验证 c.FullPath() 只产出纯路由模板
			"/apps/app-1/trpc-spec-test?page=1&token=secret",
			map[string]string{"User-Agent": "bkms-cli/1.0.6 (linux/amd64)"},
			func(c *gin.Context) {
				obs := ginutils.BeginDeprecatedRoute(c, "/apps/:appID/startup-config")
				obs.SetApp("ws-1", "app-1")
				obs.Finish()
				// 重复调用 Finish 应为幂等，不再递增指标
				obs.Finish()
				c.Status(http.StatusOK)
			},
		)

		Expect(w.Header().Get(ginutils.HeaderDeprecation)).To(Equal(ginutils.DeprecationValueTrue))
		Expect(w.Header().Get("Link")).To(BeEmpty())
		Expect(gatherDeprecatedRouteCount(routePath, http.MethodPut, "cli", "1.0.6")).To(Equal(before + 1))
	})

	It("supports route variants and handles legacy CLI resty UA cleanly", func() {
		const routePath = "/workspaces/:workspaceID/apps-variant-test"
		const labeledRoute = routePath + "#trpc"
		before := gatherDeprecatedRouteCount(labeledRoute, http.MethodPost, "cli", "<1.0.3")

		w := serveRoute(
			http.MethodPost,
			routePath,
			"/workspaces/ws-1/apps-variant-test",
			map[string]string{
				"User-Agent":    "go-resty/2.16.5",
				"Authorization": "Bearer dummy-token",
			},
			func(c *gin.Context) {
				obs := ginutils.BeginDeprecatedRouteVariant(c, "trpc", "/workspaces/:workspaceID/bkmsapps")
				obs.Finish()
				c.Status(http.StatusOK)
			},
		)

		Expect(w.Header().Get(ginutils.HeaderDeprecation)).To(Equal(ginutils.DeprecationValueTrue))
		Expect(gatherDeprecatedRouteCount(labeledRoute, http.MethodPost, "cli", "<1.0.3")).To(Equal(before + 1))
	})

	It("falls back to unknown route label when Gin FullPath is empty", func() {
		// 未设置 User-Agent 时 apitracking.ResolveClient 会将 client 归类为 "other"、cli_version 为 ""。
		before := gatherDeprecatedRouteCount("unknown", http.MethodPut, "other", "")

		// gin.CreateTestContext 绕过了 Gin 路由树匹配，因此 c.FullPath() 为空字符串；
		// 即使 Request.URL.Path 含具体业务 ID，指标的 route 标签也必须兜底为 "unknown"，
		// 不能退回原始 URL 路径，防止 Prometheus 标签基数膨胀。
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPut, "/apps/secret-app-id-123/trpc-spec", nil)

		obs := ginutils.BeginDeprecatedRoute(c, "/apps/:appID/startup-config")
		obs.Finish()

		Expect(gatherDeprecatedRouteCount("unknown", http.MethodPut, "other", "")).To(Equal(before + 1))
		Expect(
			gatherDeprecatedRouteCount("/apps/secret-app-id-123/trpc-spec", http.MethodPut, "other", ""),
		).To(BeZero())
	})

	It("normalizes prerelease CLI versions to major.minor.patch in Prometheus labels", func() {
		const routePath = "/apps/:appID/trpc-spec-prerelease-test"
		before := gatherDeprecatedRouteCount(routePath, http.MethodPut, "cli", "1.0.7")

		serveRoute(
			http.MethodPut,
			routePath,
			"/apps/app-1/trpc-spec-prerelease-test",
			map[string]string{"User-Agent": "bkms-cli/1.0.7-alpha.custom+build123 (linux/amd64)"},
			func(c *gin.Context) {
				obs := ginutils.BeginDeprecatedRoute(c, "/apps/:appID/startup-config")
				obs.Finish()
				c.Status(http.StatusOK)
			},
		)

		Expect(gatherDeprecatedRouteCount(routePath, http.MethodPut, "cli", "1.0.7")).To(Equal(before + 1))
		Expect(
			gatherDeprecatedRouteCount(routePath, http.MethodPut, "cli", "1.0.7-alpha.custom+build123"),
		).To(BeZero())
	})

	It("is nil-safe on SetApp and Finish", func() {
		var obs *ginutils.DeprecatedRouteObserver
		Expect(func() {
			obs.SetApp("ws-1", "app-1")
			obs.Finish()
		}).NotTo(Panic())
	})
})
