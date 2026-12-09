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

package account

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/usertoken"
)

var _ = Describe("SetLanguage", func() {
	var handlerCfg Config

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		handlerCfg = Config{}
	})

	request := func(language string) *httptest.ResponseRecorder {
		router := gin.New()
		Register(router.Group(""), NewHandler(handlerCfg, nil), nil)

		body := strings.NewReader(url.Values{"language": {language}}.Encode())
		req := httptest.NewRequest(http.MethodPost, "/i18n/setlang/", body)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	It("sets the blueking language cookie with the normalized language", func() {
		rec := request("zh-CN")

		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(MatchJSON(`{"language":"zh-cn"}`))
		cookies := rec.Result().Cookies()
		Expect(cookies).To(HaveLen(1))
		Expect(cookies[0].Name).To(Equal(i18n.LangCookieName))
		Expect(cookies[0].Value).To(Equal("zh-cn"))
		Expect(cookies[0].Path).To(Equal("/"))
		Expect(cookies[0].Domain).To(BeEmpty())
		Expect(cookies[0].HttpOnly).To(BeFalse())
	})

	It("writes the cookie on the configured domain", func() {
		handlerCfg.CookieDomain = "bk.example.com"

		rec := request("en")

		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Header().Get("Set-Cookie")).To(ContainSubstring("Domain=bk.example.com"))
	})

	It("accepts english locale aliases", func() {
		rec := request("en-US")

		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(MatchJSON(`{"language":"en"}`))
		Expect(rec.Result().Cookies()).To(ContainElement(HaveField("Value", "en")))
	})

	It("accepts chinese without a region", func() {
		rec := request("zh")

		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(MatchJSON(`{"language":"zh-cn"}`))
		Expect(rec.Result().Cookies()).To(ContainElement(HaveField("Value", "zh-cn")))
	})

	DescribeTable("rejects missing or unsupported languages",
		func(language string) {
			rec := request(language)

			Expect(rec.Code).To(Equal(http.StatusBadRequest))
			Expect(rec.Body.String()).To(MatchJSON(`{"code":"1000","message":"unsupported language"}`))
			Expect(rec.Result().Cookies()).To(BeEmpty())
		},
		Entry("unsupported", "fr"),
		Entry("empty", ""),
	)
})

var _ = Describe("GetCurrentUser", func() {
	var handlerCfg Config

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		handlerCfg = Config{}
	})

	request := func(userInfo string) (int, map[string]any) {
		optionalAuth, err := auth.Optional(auth.Config{
			BackendType:          config.AuthBackendBkToken,
			LoginURL:             "http://login.example.com",
			AllowSetUserInHeader: true,
		}, nil)
		Expect(err).NotTo(HaveOccurred())
		router := gin.New()
		Register(router.Group(""), NewHandler(handlerCfg, nil), optionalAuth)

		req := httptest.NewRequest(http.MethodGet, "/simple_account/info", nil)
		if userInfo != "" {
			req.Header.Set(auth.BKAuthKey, userInfo)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		body := map[string]any{}
		Expect(json.Unmarshal(rec.Body.Bytes(), &body)).To(Succeed())
		return rec.Code, body
	}

	It("returns the tenant and time zone of the authenticated user", func() {
		code, body := request(`{"userId":"alice","tenantId":"tenant-a","timeZone":"Asia/Tokyo"}`)

		Expect(code).To(Equal(http.StatusOK))
		Expect(body).To(Equal(map[string]any{
			"userID":            "alice",
			"tenantID":          "tenant-a",
			"timeZone":          "Asia/Tokyo",
			"personalCenterURL": "",
		}))
	})

	It("returns an empty tenant and the default time zone when the auth upstream does not provide them", func() {
		code, body := request(`{"userId":"alice"}`)

		Expect(code).To(Equal(http.StatusOK))
		Expect(body).To(Equal(map[string]any{
			"userID":            "alice",
			"tenantID":          "",
			"timeZone":          "Asia/Shanghai",
			"personalCenterURL": "",
		}))
	})

	It("returns the personal center url when the bk-user url is configured", func() {
		handlerCfg.BkUserURL = "https://bkuser.example.com/"

		code, body := request(`{"userId":"alice"}`)

		Expect(code).To(Equal(http.StatusOK))
		Expect(body).To(HaveKeyWithValue("personalCenterURL", "https://bkuser.example.com/personal-center"))
	})

	It("returns the login url when the user is not authenticated", func() {
		code, body := request("")

		Expect(code).To(Equal(http.StatusUnauthorized))
		Expect(body).To(Equal(map[string]any{"loginURL": "http://login.example.com/plain/", "code": "1000"}))
	})
})

var _ = Describe("APIHandler.CreateToken", func() {
	var tokenClient *usertoken.MockTokenClient

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		tokenClient = usertoken.NewMockTokenClient(GinkgoT())
	})

	doRequest := func(credentialName string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		tokenClient.EXPECT().CredentialName().Return(credentialName)
		tokenClient.EXPECT().RequiresUsername().Return(credentialName == usertoken.CredentialBkTicket).Maybe()
		h := NewHandler(Config{AuthEnvName: "prod"}, tokenClient)
		r := gin.New()
		r.GET("/user_token/token", h.CreateToken)

		req := httptest.NewRequest(http.MethodGet, "/user_token/token", nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	It("issues token with bk_token cookie and no username", func() {
		tokenClient.EXPECT().
			GetToken(mock.Anything, "", map[string]string{"bk_token": "token"}, "prod", false).
			Return(&usertoken.AccessToken{AccessToken: "access", RefreshToken: "refresh", ExpiresIn: 100}, nil)

		w := doRequest(usertoken.CredentialBkToken, &http.Cookie{Name: "bk_token", Value: "token"})

		Expect(w.Code).To(Equal(http.StatusOK))
		Expect(w.Body.String()).To(MatchJSON(`{"access_token":"access","refresh_token":"refresh","expires_in":100}`))
	})

	It("issues token with bk_ticket cookie and username", func() {
		tokenClient.EXPECT().
			GetToken(mock.Anything, "admin", map[string]string{"bk_ticket": "ticket"}, "prod", false).
			Return(&usertoken.AccessToken{AccessToken: "access"}, nil)

		w := doRequest(
			usertoken.CredentialBkTicket,
			&http.Cookie{Name: "bk_uid", Value: "admin"},
			&http.Cookie{Name: "bk_ticket", Value: "ticket"},
		)

		Expect(w.Code).To(Equal(http.StatusOK))
	})

	It("rejects bk_ticket credential without username", func() {
		w := doRequest(usertoken.CredentialBkTicket, &http.Cookie{Name: "bk_ticket", Value: "ticket"})

		Expect(w.Code).To(Equal(http.StatusBadRequest))
		Expect(w.Body.String()).To(MatchJSON(
			`{"code":"1000","message":"no user credentials found in cookie, please login first."}`,
		))
	})

	It("rejects request without the configured credential", func() {
		w := doRequest(usertoken.CredentialBkToken, &http.Cookie{Name: "bk_ticket", Value: "ticket"})

		Expect(w.Code).To(Equal(http.StatusBadRequest))
	})

	Context("when redirect_login is true and the user is not logged in", func() {
		var handlerCfg Config

		BeforeEach(func() {
			handlerCfg = Config{
				AuthEnvName:   "prod",
				LoginURL:      "http://login.example.com",
				PublicBaseURL: "https://bkms.example.com",
			}
		})

		doRedirect := func(target string) *httptest.ResponseRecorder {
			tokenClient.EXPECT().CredentialName().Return(usertoken.CredentialBkToken)
			tokenClient.EXPECT().RequiresUsername().Return(false).Maybe()
			r := gin.New()
			h := NewHandler(handlerCfg, tokenClient)
			r.GET("/user_token/token", h.CreateToken)
			// 模拟网关未剥离前缀的部署
			r.GET("/api/user_token/token", h.CreateToken)

			req := httptest.NewRequest(http.MethodGet, target, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			return w
		}

		// parseLocation 返回登录页地址（不含查询串）与解码后的 c_url
		parseLocation := func(w *httptest.ResponseRecorder) (string, string) {
			loc, err := url.Parse(w.Header().Get("Location"))
			Expect(err).NotTo(HaveOccurred())
			cURL := loc.Query().Get("c_url")
			loc.RawQuery = ""
			return loc.String(), cURL
		}

		DescribeTable("redirects to the login page with the configured scheme and an absolute callback url",
			func(loginURL, expectedLoginPage string) {
				handlerCfg.LoginURL = loginURL

				w := doRedirect("/user_token/token?redirect_login=true")

				Expect(w.Code).To(Equal(http.StatusFound))
				loginPage, cURL := parseLocation(w)
				Expect(loginPage).To(Equal(expectedLoginPage))
				Expect(cURL).To(Equal("https://bkms.example.com/user_token/token?redirect_login=true"))
			},
			Entry("http login url", "http://login.example.com", "http://login.example.com/plain/"),
			Entry("https login url", "https://login.example.com", "https://login.example.com/plain/"),
		)

		It("accepts a public base url with a trailing slash", func() {
			handlerCfg.PublicBaseURL = "https://bkms.example.com/"
			handlerCfg.PublicPathPrefix = "/api"

			w := doRedirect("/user_token/token?redirect_login=true")

			_, cURL := parseLocation(w)
			Expect(cURL).To(Equal("https://bkms.example.com/api/user_token/token?redirect_login=true"))
		})

		It("keeps the login url path and other query parameters", func() {
			handlerCfg.LoginURL = "https://paas.example.com/login/"

			w := doRedirect("/user_token/token?redirect_login=true&need_new_token=true")

			Expect(w.Code).To(Equal(http.StatusFound))
			loginPage, cURL := parseLocation(w)
			Expect(loginPage).To(Equal("https://paas.example.com/login/plain/"))
			Expect(cURL).To(Equal("https://bkms.example.com/user_token/token?redirect_login=true&need_new_token=true"))
		})

		DescribeTable(
			"joins the configured public path prefix exactly once",
			func(prefix, target string) {
				handlerCfg.PublicPathPrefix = prefix

				w := doRedirect(target)

				_, cURL := parseLocation(w)
				Expect(cURL).To(Equal("https://bkms.example.com/api/user_token/token?redirect_login=true"))
			},
			Entry("gateway strips the prefix", "/api", "/user_token/token?redirect_login=true"),
			Entry(
				"gateway strips the prefix, prefix with trailing slash",
				"/api/",
				"/user_token/token?redirect_login=true",
			),
			Entry("gateway keeps the prefix", "/api", "/api/user_token/token?redirect_login=true"),
			Entry("gateway keeps the prefix, prefix not configured", "", "/api/user_token/token?redirect_login=true"),
		)

		It("ignores forwarded headers from the request", func() {
			r := gin.New()
			tokenClient.EXPECT().CredentialName().Return(usertoken.CredentialBkToken)
			r.GET("/user_token/token", NewHandler(handlerCfg, tokenClient).CreateToken)
			req := httptest.NewRequest(http.MethodGet, "/user_token/token?redirect_login=true", nil)
			req.Header.Set("X-Forwarded-Host", "evil.example.com")
			req.Header.Set("X-Forwarded-Prefix", "/evil")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			_, cURL := parseLocation(w)
			Expect(cURL).To(Equal("https://bkms.example.com/user_token/token?redirect_login=true"))
		})

		It("does not redirect when redirect_login is not true", func() {
			w := doRedirect("/user_token/token")

			Expect(w.Code).To(Equal(http.StatusBadRequest))
			Expect(w.Body.String()).To(MatchJSON(
				`{"code":"1000","message":"no user credentials found in cookie, please login first."}`,
			))
		})

		It("does not redirect when the login url is not configured", func() {
			handlerCfg.LoginURL = ""

			w := doRedirect("/user_token/token?redirect_login=true")

			Expect(w.Code).To(Equal(http.StatusBadRequest))
			Expect(w.Body.String()).To(ContainSubstring("bk_login_url"))
		})

		It("does not redirect when the public base url is not configured", func() {
			handlerCfg.PublicBaseURL = ""

			w := doRedirect("/user_token/token?redirect_login=true")

			Expect(w.Code).To(Equal(http.StatusBadRequest))
			Expect(w.Header().Get("Location")).To(BeEmpty())
			Expect(w.Body.String()).To(ContainSubstring("httpServer.publicBaseURL"))
		})
	})
})

var _ = Describe("APIHandler.ValidateToken", func() {
	var tokenClient *usertoken.MockTokenClient

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		tokenClient = usertoken.NewMockTokenClient(GinkgoT())
	})

	doRequest := func(target, authorization string) *httptest.ResponseRecorder {
		r := gin.New()
		r.GET("/user_token/validate", NewHandler(Config{}, tokenClient).ValidateToken)

		req := httptest.NewRequest(http.MethodGet, target, nil)
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	It("reads the token from the bearer authorization header", func() {
		tokenClient.EXPECT().GetUserInfo(mock.Anything, "header-token").Return("alice", nil)

		w := doRequest("/user_token/validate", "Bearer header-token")

		Expect(w.Code).To(Equal(http.StatusOK))
		Expect(w.Body.String()).To(MatchJSON(`{"username":"alice"}`))
	})

	It("falls back to the access_token query parameter for released clients", func() {
		tokenClient.EXPECT().GetUserInfo(mock.Anything, "query-token").Return("alice", nil)

		w := doRequest("/user_token/validate?access_token=query-token", "")

		Expect(w.Code).To(Equal(http.StatusOK))
		Expect(w.Body.String()).To(MatchJSON(`{"username":"alice"}`))
	})

	It("prefers the header when both the header and the query parameter are present", func() {
		tokenClient.EXPECT().GetUserInfo(mock.Anything, "header-token").Return("alice", nil)

		w := doRequest("/user_token/validate?access_token=query-token", "Bearer header-token")

		Expect(w.Code).To(Equal(http.StatusOK))
	})

	It("rejects the request when no token is provided", func() {
		w := doRequest("/user_token/validate", "Basic dXNlcjpwYXNz")

		Expect(w.Code).To(Equal(http.StatusBadRequest))
		Expect(w.Body.String()).To(ContainSubstring("access_token is required."))
	})
})
