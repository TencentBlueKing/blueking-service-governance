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

package apm

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/apitracking"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

type trackingHandler struct{}

func (trackingHandler) GetApp(c *gin.Context) { c.Status(http.StatusOK) }

func (trackingHandler) ValidateToken(c *gin.Context) { c.Status(http.StatusOK) }

func (trackingHandler) LegacyRoute(c *gin.Context) {
	apitracking.MarkDeprecated(c, "")
	c.Status(http.StatusOK)
}

func (trackingHandler) LegacyBadRequestRoute(c *gin.Context) {
	apitracking.MarkDeprecated(c, "")
	c.AbortWithStatus(http.StatusBadRequest)
}

func (trackingHandler) LegacyVariantRoute(c *gin.Context) {
	apitracking.MarkDeprecated(c, "trpc")
	c.Status(http.StatusOK)
}

var _ = Describe("HTTPLogMiddleware api tracking", func() {
	const (
		basePath  = "/bkms/v1/bkms-server"
		cliUA     = "bkms-cli/1.0.7 (linux/amd64)"
		browserUA = "Mozilla/5.0"
	)
	deviceID := strings.Repeat("0f", 32)

	var (
		engine   *gin.Engine
		logBuf   *bytes.Buffer
		prevSlog *slog.Logger
		profiles *userprofile.Store
		username string
	)

	type request struct {
		path       string
		userAgent  string
		authorized string
		credential string
		authed     bool
	}

	BeforeEach(func() {
		db := testutil.NewDB(GinkgoT())
		profiles = testutil.NewStore(GinkgoT(), userprofile.Meta)
		username = "apm-user-" + stringx.Random(6)

		authenticator, err := auth.NewAuthenticator(
			context.Background(),
			auth.Config{AllowSetUserInHeader: true},
			db,
		)
		Expect(err).NotTo(HaveOccurred())

		prevSlog = slog.Default()
		logBuf = &bytes.Buffer{}
		slog.SetDefault(slog.New(slog.NewJSONHandler(logBuf, nil)))

		gin.SetMode(gin.TestMode)
		engine = gin.New()
		names := apitracking.NewHandlerNames()
		engine.Use(HTTPLogMiddleware(names))
		engine.GET("/user_token/validate", trackingHandler{}.ValidateToken)

		v1 := engine.Group(basePath)
		v1.Use(authenticator.Required())
		v1.GET("/apps/:appID", trackingHandler{}.GetApp)
		v1.GET("/apps/:appID/trpc-spec", trackingHandler{}.LegacyRoute)
		v1.GET("/apps/:appID/taf-spec", trackingHandler{}.LegacyBadRequestRoute)
		v1.GET("/workspaces/:workspaceID/apps", trackingHandler{}.LegacyVariantRoute)
		v1.GET("/closure", func(c *gin.Context) { c.Status(http.StatusNoContent) })
		names.Load(context.Background(), engine.Routes())
	})

	AfterEach(func() {
		_ = profiles.DeleteIfExists(context.Background(), userprofile.ByUsername(username), store.TenantAll())
		slog.SetDefault(prevSlog)
	})

	serve := func(r request) int {
		req := httptest.NewRequest(http.MethodGet, r.path, nil)
		req.RemoteAddr = "10.0.0.1:12345"
		req.Header.Set("User-Agent", r.userAgent)
		req.Header.Set(apitracking.HeaderDeviceID, deviceID)
		if r.authorized != "" {
			req.Header.Set("Authorization", r.authorized)
		}
		if r.authed {
			req.Header.Set(auth.BKAuthKey, `{"userId":"`+username+`"}`)
		}
		if r.credential != "" {
			req.Header.Set(auth.BKCredentialKey, r.credential)
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w.Code
	}

	records := func() []map[string]any {
		var result []map[string]any
		for _, line := range strings.Split(strings.TrimSpace(logBuf.String()), "\n") {
			if line == "" {
				continue
			}
			record := map[string]any{}
			Expect(json.Unmarshal([]byte(line), &record)).To(Succeed())
			result = append(result, record)
		}
		return result
	}

	It("logs an authenticated cli request in a single access log record", func() {
		code := serve(request{
			path: basePath + "/apps/foo?page=1&access_token=secret", userAgent: cliUA, authed: true,
		})
		Expect(code).To(Equal(http.StatusOK))

		Expect(records()).To(ConsistOf(SatisfyAll(
			HaveKeyWithValue("request", HaveKeyWithValue("method", http.MethodGet)),
			HaveKeyWithValue("event", apitracking.EventName),
			HaveKeyWithValue("schema", BeNumerically("==", 2)),
			HaveKeyWithValue("client", apitracking.ClientCLI),
			HaveKeyWithValue("cli_version", "1.0.7"),
			HaveKeyWithValue("os", "linux"),
			HaveKeyWithValue("arch", "amd64"),
			HaveKeyWithValue("device_id", deviceID),
			HaveKeyWithValue("user_agent", cliUA),
			HaveKeyWithValue("username", username),
			HaveKeyWithValue("tenant_id", "default"),
			HaveKeyWithValue("client_ip", "10.0.0.1"),
			HaveKeyWithValue("handler", "GetApp"),
			HaveKeyWithValue("method", http.MethodGet),
			HaveKeyWithValue("route", basePath+"/apps/:appID"),
			HaveKeyWithValue("path", basePath+"/apps/foo"),
			HaveKeyWithValue("query", "page=1&access_token=***"),
			HaveKeyWithValue("status", BeNumerically("==", http.StatusOK)),
			Not(HaveKey("deprecated")),
			Not(HaveKey("deprecated_variant")),
		)))
	})

	It("logs an unauthenticated cli request", func() {
		Expect(serve(request{path: basePath + "/apps/foo", userAgent: cliUA})).To(Equal(http.StatusUnauthorized))

		Expect(records()).To(ConsistOf(SatisfyAll(
			HaveKeyWithValue("client", apitracking.ClientCLI),
			HaveKeyWithValue("username", ""),
			HaveKeyWithValue("tenant_id", ""),
			HaveKeyWithValue("handler", "GetApp"),
			HaveKeyWithValue("status", BeNumerically("==", http.StatusUnauthorized)),
		)))
	})

	It("logs a cli request outside the v1 group", func() {
		Expect(serve(request{path: "/user_token/validate", userAgent: cliUA})).To(Equal(http.StatusOK))

		Expect(records()).To(ConsistOf(SatisfyAll(
			HaveKeyWithValue("client", apitracking.ClientCLI),
			HaveKeyWithValue("handler", "ValidateToken"),
			HaveKeyWithValue("username", ""),
		)))
	})

	It("logs a legacy cli request", func() {
		ua := "go-resty/2.17.0 (https://github.com/go-resty/resty)"
		Expect(serve(request{path: basePath + "/apps/foo", userAgent: ua, authorized: "Bearer t", authed: true})).
			To(Equal(http.StatusOK))

		Expect(records()).To(ConsistOf(SatisfyAll(
			HaveKeyWithValue("client", apitracking.ClientCLI),
			HaveKeyWithValue("cli_version", apitracking.VersionLegacy),
			HaveKeyWithValue("os", ""),
		)))
	})

	It("logs a web request without cli fields", func() {
		code := serve(request{
			path: basePath + "/apps/foo", userAgent: browserUA, authed: true, credential: `{"bkToken":"x"}`,
		})
		Expect(code).To(Equal(http.StatusOK))

		Expect(records()).To(ConsistOf(SatisfyAll(
			HaveKeyWithValue("client", apitracking.ClientWeb),
			HaveKeyWithValue("cli_version", ""),
			HaveKeyWithValue("device_id", ""),
			HaveKeyWithValue("user_agent", browserUA),
			HaveKeyWithValue("username", username),
		)))
	})

	It("logs a non-browser, non-cli request as other client", func() {
		code := serve(request{
			path: basePath + "/apps/foo", userAgent: "curl/8.0", authed: true, credential: `{"accessToken":"x"}`,
		})
		Expect(code).To(Equal(http.StatusOK))

		Expect(records()).To(ConsistOf(HaveKeyWithValue("client", apitracking.ClientOther)))
	})

	It("classifies an unauthenticated browser request as web by user agent", func() {
		Expect(serve(request{path: basePath + "/apps/foo", userAgent: browserUA})).To(Equal(http.StatusUnauthorized))

		Expect(records()).To(ConsistOf(SatisfyAll(
			HaveKeyWithValue("client", apitracking.ClientWeb),
			HaveKeyWithValue("username", ""),
		)))
	})

	It("falls back to method and route for closure handlers", func() {
		Expect(serve(request{path: basePath + "/closure", userAgent: cliUA, authed: true})).
			To(Equal(http.StatusNoContent))

		Expect(records()).To(ConsistOf(HaveKeyWithValue("handler", "GET "+basePath+"/closure")))
	})

	It("logs unmatched routes without tracking fields", func() {
		Expect(serve(request{path: basePath + "/not-found", userAgent: cliUA, authed: true})).
			To(Equal(http.StatusNotFound))

		Expect(records()).To(ConsistOf(Not(HaveKey("event"))))
	})

	It("logs deprecated=true and empty deprecated_variant for deprecated routes without variant", func() {
		Expect(serve(request{path: basePath + "/apps/foo/trpc-spec", userAgent: cliUA, authed: true})).
			To(Equal(http.StatusOK))

		Expect(records()).To(ConsistOf(SatisfyAll(
			HaveKeyWithValue("event", apitracking.EventName),
			HaveKeyWithValue("handler", "LegacyRoute"),
			HaveKeyWithValue("route", basePath+"/apps/:appID/trpc-spec"),
			HaveKeyWithValue("client", apitracking.ClientCLI),
			HaveKeyWithValue("cli_version", "1.0.7"),
			HaveKeyWithValue("deprecated", true),
			HaveKeyWithValue("deprecated_variant", ""),
		)))
	})

	It("logs deprecated fields even when a deprecated route aborts with 4xx", func() {
		Expect(serve(request{path: basePath + "/apps/foo/taf-spec", userAgent: cliUA, authed: true})).
			To(Equal(http.StatusBadRequest))

		Expect(records()).To(ConsistOf(SatisfyAll(
			HaveKeyWithValue("event", apitracking.EventName),
			HaveKeyWithValue("level", "WARN"),
			HaveKeyWithValue("handler", "LegacyBadRequestRoute"),
			HaveKeyWithValue("status", BeNumerically("==", http.StatusBadRequest)),
			HaveKeyWithValue("deprecated", true),
			HaveKeyWithValue("deprecated_variant", ""),
		)))
	})

	It("logs deprecated=true and deprecated_variant for deprecated route variants", func() {
		Expect(serve(request{path: basePath + "/workspaces/ws-1/apps", userAgent: cliUA, authed: true})).
			To(Equal(http.StatusOK))

		Expect(records()).To(ConsistOf(SatisfyAll(
			HaveKeyWithValue("event", apitracking.EventName),
			HaveKeyWithValue("handler", "LegacyVariantRoute"),
			HaveKeyWithValue("route", basePath+"/workspaces/:workspaceID/apps"),
			HaveKeyWithValue("deprecated", true),
			HaveKeyWithValue("deprecated_variant", "trpc"),
		)))
	})
})
