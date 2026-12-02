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
	"strings"

	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
)

var _ = Describe("CrossOriginProtection", func() {
	var router *gin.Engine

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		router = gin.New()
		router.Use(bkerrs.ErrorHandler(), ginutils.CrossOriginProtection())
		router.Any("/res", func(c *gin.Context) {
			ginutils.OK(c, map[string]string{"status": "ok"})
		})
	})

	serve := func(headers map[string]string) int {
		// 模拟跨站页面可构造的请求：text/plain 的 JSON 请求体，浏览器不会对其发起预检
		req := httptest.NewRequest(http.MethodPost, "http://bkms.example.com/res",
			strings.NewReader(`{"usernames":["attacker"]}`))
		req.Header.Set("Content-Type", "text/plain")
		req.AddCookie(&http.Cookie{Name: "bk_token", Value: "victim-token"})
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}

	DescribeTable("should reject a cross-site write request",
		func(headers map[string]string) {
			Expect(serve(headers)).To(Equal(http.StatusForbidden))
		},
		Entry("modern browser", map[string]string{"Sec-Fetch-Site": "cross-site"}),
		Entry("browser without Sec-Fetch-Site", map[string]string{"Origin": "https://evil.example.com"}),
	)

	DescribeTable("should pass a write request",
		func(headers map[string]string) {
			Expect(serve(headers)).To(Equal(http.StatusOK))
		},
		Entry("same-origin frontend", map[string]string{
			"Sec-Fetch-Site": "same-origin", "Origin": "http://bkms.example.com",
		}),
		Entry("non-browser client such as bkms-cli and api tests", map[string]string{}),
	)
})
