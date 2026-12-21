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
	"log/slog"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/apitracking"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
)

func attrsToMap(attrs []slog.Attr) map[string]any {
	m := make(map[string]any, len(attrs))
	for _, a := range attrs {
		m[a.Key] = a.Value.Any()
	}
	return m
}

var _ = Describe("MarkDeprecatedRoute", func() {
	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
	})

	It("sets Deprecation header and attaches deprecated=true to apitracking attrs", func() {
		var captured map[string]any
		names := apitracking.NewHandlerNames()

		r := gin.New()
		r.PUT("/apps/:appID/trpc-spec", func(c *gin.Context) {
			ginutils.MarkDeprecatedRoute(c)
			c.Status(http.StatusOK)
			captured = attrsToMap(apitracking.Attrs(c, names))
		})

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/apps/app-1/trpc-spec", nil)
		r.ServeHTTP(w, req)

		Expect(w.Header().Get(ginutils.HeaderDeprecation)).To(Equal(ginutils.DeprecationValueTrue))
		Expect(w.Header().Get("Link")).To(BeEmpty())
		Expect(captured).To(HaveKeyWithValue("deprecated", true))
		Expect(captured).To(HaveKeyWithValue("deprecated_variant", ""))
	})

	It("sets Deprecation header and attaches deprecated_variant for route variants", func() {
		var captured map[string]any
		names := apitracking.NewHandlerNames()

		r := gin.New()
		r.POST("/workspaces/:workspaceID/apps", func(c *gin.Context) {
			ginutils.MarkDeprecatedRouteVariant(c, "trpc")
			// 重复调用无 variant 的标记不应清空已有的 variant
			ginutils.MarkDeprecatedRoute(c)
			c.Status(http.StatusOK)
			captured = attrsToMap(apitracking.Attrs(c, names))
		})

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/workspaces/ws-1/apps", nil)
		r.ServeHTTP(w, req)

		Expect(w.Header().Get(ginutils.HeaderDeprecation)).To(Equal(ginutils.DeprecationValueTrue))
		Expect(captured).To(HaveKeyWithValue("deprecated", true))
		Expect(captured).To(HaveKeyWithValue("deprecated_variant", "trpc"))
	})

	It("is nil-safe", func() {
		Expect(func() {
			ginutils.MarkDeprecatedRoute(nil)
			ginutils.MarkDeprecatedRouteVariant(nil, "trpc")
			apitracking.MarkDeprecated(nil, "trpc")
		}).NotTo(Panic())
	})
})
