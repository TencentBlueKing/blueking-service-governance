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
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/usertoken"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("SetLanguage", func() {
	var handlerCfg Config

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		handlerCfg = Config{}
	})

	request := func(language string) *httptest.ResponseRecorder {
		router := gin.New()
		Register(router.Group(""), NewHandler(handlerCfg, nil, nil), nil)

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

var _ = Describe("APIHandler", func() {
	var (
		handlerCfg   Config
		tokenClient  *usertoken.MockTokenClient
		loginAuth    *MockLoginAuthenticator
		optionalAuth gin.HandlerFunc
	)

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		handlerCfg = Config{AuthEnvName: "prod"}
		tokenClient = usertoken.NewMockTokenClient(GinkgoT())
		loginAuth = NewMockLoginAuthenticator(GinkgoT())
		optionalAuth = func(c *gin.Context) { c.Next() }
	})

	serve := func(req *http.Request) *httptest.ResponseRecorder {
		router := gin.New()
		Register(router.Group(""), NewHandler(handlerCfg, tokenClient, loginAuth), optionalAuth)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	Describe("GetCurrentUser", func() {
		var (
			db       *mongo.Database
			profiles *userprofile.Store
			username string
		)

		BeforeEach(func() {
			db = testutil.NewDB(GinkgoT())
			profiles = testutil.NewStore(GinkgoT(), userprofile.Meta)
			username = "acct-user-" + stringx.Random(6)
		})

		AfterEach(func() {
			_ = profiles.DeleteIfExists(context.Background(), userprofile.ByUsername(username), store.TenantAll())
		})

		requestCurrentUser := func(userInfo string, multiTenant bool) (int, map[string]any) {
			authenticator, err := auth.NewAuthenticator(context.Background(), auth.Config{
				BackendType:           config.AuthBackendBkToken,
				LoginURL:              "http://login.example.com",
				BkApiUrlTmpl:          "http://apigw.example.com/{api_name}",
				BkAppCode:             "bkms",
				BkAppSecret:           "secret",
				EnableMultiTenantMode: multiTenant,
				AllowSetUserInHeader:  true,
			}, db)
			Expect(err).NotTo(HaveOccurred())
			optionalAuth = authenticator.Optional()

			req := httptest.NewRequest(http.MethodGet, "/simple_account/info", nil)
			if userInfo != "" {
				req.Header.Set(auth.BKAuthKey, userInfo)
			}
			rec := serve(req)

			body := map[string]any{}
			Expect(json.Unmarshal(rec.Body.Bytes(), &body)).To(Succeed())
			return rec.Code, body
		}

		It("returns the tenant and time zone of the authenticated user in multi-tenant mode", func() {
			code, body := requestCurrentUser(
				`{"userId":"`+username+`","tenantId":"tenant-a","timeZone":"Asia/Tokyo"}`,
				true,
			)

			Expect(code).To(Equal(http.StatusOK))
			Expect(body).To(Equal(map[string]any{
				"userID":            username,
				"tenantID":          "tenant-a",
				"timeZone":          "Asia/Tokyo",
				"personalCenterURL": "",
			}))
		})

		It("normalizes tenant to default and falls back to default time zone in single-tenant mode", func() {
			code, body := requestCurrentUser(`{"userId":"`+username+`"}`, false)

			Expect(code).To(Equal(http.StatusOK))
			Expect(body).To(Equal(map[string]any{
				"userID":            username,
				"tenantID":          tenant.DefaultTenantID,
				"timeZone":          "Asia/Shanghai",
				"personalCenterURL": "",
			}))
		})

		It("returns the personal center url when the bk-user url is configured", func() {
			handlerCfg.BkUserURL = "https://bkuser.example.com/"

			code, body := requestCurrentUser(`{"userId":"`+username+`"}`, false)

			Expect(code).To(Equal(http.StatusOK))
			Expect(body).To(HaveKeyWithValue("personalCenterURL", "https://bkuser.example.com/personal-center"))
		})

		It("returns the login url when the user is not authenticated", func() {
			code, body := requestCurrentUser("", false)

			Expect(code).To(Equal(http.StatusUnauthorized))
			Expect(body).To(Equal(map[string]any{"loginURL": "http://login.example.com/plain/", "code": "1000"}))
		})

		It("returns legacy error when auth middleware result is missing from context", func() {
			rec := serve(httptest.NewRequest(http.MethodGet, "/simple_account/info", nil))

			Expect(rec.Code).To(Equal(http.StatusBadRequest))
			Expect(rec.Body.String()).To(ContainSubstring("check the middleware config"))
		})
	})

	Describe("CreateToken", func() {
		expectCredentialConfig := func(credentialName string) {
			tokenClient.EXPECT().CredentialName().Return(credentialName)
			tokenClient.EXPECT().
				RequiresUsername().
				Return(credentialName == usertoken.CredentialBkTicket).
				Maybe()
		}

		newTokenRequest := func(rawURL string, cookies ...*http.Cookie) *http.Request {
			req := httptest.NewRequest(http.MethodGet, rawURL, nil)
			for _, cookie := range cookies {
				req.AddCookie(cookie)
			}
			return req
		}

		It("issues token with bk_token cookie and no username", func() {
			expectCredentialConfig(usertoken.CredentialBkToken)
			tokenClient.EXPECT().
				GetToken(mock.Anything, "", map[string]string{"bk_token": "token"}, "prod", false).
				Return(&usertoken.AccessToken{AccessToken: "access", RefreshToken: "refresh", ExpiresIn: 100}, nil)

			rec := serve(newTokenRequest("/user_token/token", &http.Cookie{Name: "bk_token", Value: "token"}))

			Expect(rec.Code).To(Equal(http.StatusOK))
			Expect(rec.Body.String()).To(MatchJSON(
				`{"access_token":"access","refresh_token":"refresh","expires_in":100}`,
			))
		})

		It("issues token with X-User-Bk-Token header and need_new_token query", func() {
			expectCredentialConfig(usertoken.CredentialBkToken)
			tokenClient.EXPECT().
				GetToken(mock.Anything, "", map[string]string{"bk_token": "header-token"}, "prod", true).
				Return(&usertoken.AccessToken{AccessToken: "new-access"}, nil)

			req := newTokenRequest("/user_token/token?need_new_token=true")
			req.Header.Set("X-User-Bk-Token", "header-token")
			rec := serve(req)

			Expect(rec.Code).To(Equal(http.StatusOK))
			Expect(rec.Body.String()).To(MatchJSON(`{"access_token":"new-access","refresh_token":"","expires_in":0}`))
		})

		It("prefers X-User-Bk-Token header over bk_token cookie", func() {
			expectCredentialConfig(usertoken.CredentialBkToken)
			tokenClient.EXPECT().
				GetToken(mock.Anything, "", map[string]string{"bk_token": "header-token"}, "prod", false).
				Return(&usertoken.AccessToken{AccessToken: "header-access"}, nil)

			req := newTokenRequest("/user_token/token", &http.Cookie{Name: "bk_token", Value: "cookie-token"})
			req.Header.Set(usertoken.HeaderUserBkToken, "header-token")
			rec := serve(req)

			Expect(rec.Code).To(Equal(http.StatusOK))
			Expect(
				rec.Body.String(),
			).To(MatchJSON(`{"access_token":"header-access","refresh_token":"","expires_in":0}`))
		})

		It("prefers X-User-Bk-Ticket header over bk_ticket cookie", func() {
			expectCredentialConfig(usertoken.CredentialBkTicket)
			tokenClient.EXPECT().
				GetToken(mock.Anything, "admin", map[string]string{"bk_ticket": "header-ticket"}, "prod", false).
				Return(&usertoken.AccessToken{AccessToken: "ticket-access"}, nil)

			req := newTokenRequest(
				"/user_token/token",
				&http.Cookie{Name: "bk_uid", Value: "admin"},
				&http.Cookie{Name: "bk_ticket", Value: "cookie-ticket"},
			)
			req.Header.Set(usertoken.HeaderUserBkTicket, "header-ticket")
			rec := serve(req)

			Expect(rec.Code).To(Equal(http.StatusOK))
		})

		It("issues token with bk_ticket cookie and username", func() {
			expectCredentialConfig(usertoken.CredentialBkTicket)
			tokenClient.EXPECT().
				GetToken(mock.Anything, "admin", map[string]string{"bk_ticket": "ticket"}, "prod", false).
				Return(&usertoken.AccessToken{AccessToken: "access"}, nil)

			rec := serve(newTokenRequest(
				"/user_token/token",
				&http.Cookie{Name: "bk_uid", Value: "admin"},
				&http.Cookie{Name: "bk_ticket", Value: "ticket"},
			))

			Expect(rec.Code).To(Equal(http.StatusOK))
		})

		It("rejects bk_ticket credential without username", func() {
			expectCredentialConfig(usertoken.CredentialBkTicket)

			rec := serve(newTokenRequest("/user_token/token", &http.Cookie{Name: "bk_ticket", Value: "ticket"}))

			Expect(rec.Code).To(Equal(http.StatusBadRequest))
			Expect(rec.Body.String()).To(MatchJSON(
				`{"code":"1000","message":"no user credentials found in cookie, please login first."}`,
			))
		})

		It("rejects request without the configured credential", func() {
			expectCredentialConfig(usertoken.CredentialBkToken)

			rec := serve(newTokenRequest("/user_token/token", &http.Cookie{Name: "bk_ticket", Value: "ticket"}))

			Expect(rec.Code).To(Equal(http.StatusBadRequest))
		})

		It("redirects to login page when credential is missing and redirect_login is true", func() {
			handlerCfg.LoginURL = "http://login.example.com"
			handlerCfg.PublicBaseURL = "https://bkms.example.com"
			expectCredentialConfig(usertoken.CredentialBkToken)

			rec := serve(newTokenRequest("/user_token/token?redirect_login=true"))

			Expect(rec.Code).To(Equal(http.StatusFound))
			Expect(rec.Header().Get("Location")).To(ContainSubstring("http://login.example.com/plain/?c_url="))
		})

		Context("in multi-tenant mode", func() {
			BeforeEach(func() {
				handlerCfg.EnableMultiTenantMode = true
			})

			It("authenticates login user before issuing access token", func() {
				expectCredentialConfig(usertoken.CredentialBkToken)
				authedUser := auth.NewUser(
					userprofile.Profile{Username: "alice", TenantID: "tenant-a", TimeZone: "Asia/Tokyo"},
					auth.UserCredential{BkToken: "browser-bk-token"},
				)
				loginAuth.EXPECT().
					AuthenticateLogin(mock.Anything, mock.Anything).
					Return(authedUser, true, nil)
				tokenClient.EXPECT().
					GetToken(mock.Anything, "alice", map[string]string{"bk_token": "browser-bk-token"}, "prod", false).
					Return(
						&usertoken.AccessToken{
							AccessToken:  "issued-access-token",
							RefreshToken: "ref",
							ExpiresIn:    3600,
						},
						nil,
					)

				rec := serve(newTokenRequest(
					"/user_token/token",
					&http.Cookie{Name: "bk_uid", Value: "spoofed-bob"},
					&http.Cookie{Name: "bk_token", Value: "browser-bk-token"},
				))

				Expect(rec.Code).To(Equal(http.StatusOK))
				Expect(rec.Body.String()).To(MatchJSON(
					`{"access_token":"issued-access-token","refresh_token":"ref","expires_in":3600}`,
				))
			})

			It(
				"uses the same authenticated header user and credential when header and cookie carry different users",
				func() {
					db := testutil.NewDB(GinkgoT())
					profiles := testutil.NewStore(GinkgoT(), userprofile.Meta)
					alice := "mt-alice-" + stringx.Random(6)
					bob := "mt-bob-" + stringx.Random(6)
					DeferCleanup(func() {
						_ = profiles.DeleteIfExists(
							context.Background(), userprofile.ByUsername(alice), store.TenantAll(),
						)
						_ = profiles.DeleteIfExists(
							context.Background(), userprofile.ByUsername(bob), store.TenantAll(),
						)
					})

					bkLoginServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						switch r.URL.Query().Get("bk_token") {
						case "token-alice":
							_, _ = w.Write([]byte(
								`{"data":{"bk_username":"` + alice + `","tenant_id":"tenant-a","time_zone":"Asia/Tokyo"}}`,
							))
						case "token-bob":
							_, _ = w.Write([]byte(
								`{"data":{"bk_username":"` + bob + `","tenant_id":"tenant-b","time_zone":"UTC"}}`,
							))
						default:
							w.WriteHeader(http.StatusBadRequest)
						}
					}))
					DeferCleanup(bkLoginServer.Close)

					realAuth, err := auth.NewAuthenticator(context.Background(), auth.Config{
						BackendType:           config.AuthBackendBkToken,
						LoginURL:              "http://login.example.com",
						BkApiUrlTmpl:          bkLoginServer.URL,
						BkAppCode:             "bkms",
						BkAppSecret:           "secret",
						EnableMultiTenantMode: true,
					}, db)
					Expect(err).NotTo(HaveOccurred())

					expectCredentialConfig(usertoken.CredentialBkToken)
					tokenClient.EXPECT().
						GetToken(mock.Anything, alice, map[string]string{"bk_token": "token-alice"}, "prod", false).
						Return(&usertoken.AccessToken{AccessToken: "alice-access-token"}, nil)

					router := gin.New()
					Register(router.Group(""), NewHandler(handlerCfg, tokenClient, realAuth), optionalAuth)
					req := newTokenRequest(
						"/user_token/token",
						&http.Cookie{Name: "bk_uid", Value: bob},
						&http.Cookie{Name: "bk_token", Value: "token-bob"},
					)
					req.Header.Set(usertoken.HeaderUserBkToken, "token-alice")
					rec := httptest.NewRecorder()
					router.ServeHTTP(rec, req)

					Expect(rec.Code).To(Equal(http.StatusOK))
					savedAlice, err := userprofile.GetByUsername(context.Background(), db, alice)
					Expect(err).NotTo(HaveOccurred())
					Expect(savedAlice.TenantID).To(Equal("tenant-a"))
					_, err = userprofile.GetByUsername(context.Background(), db, bob)
					Expect(errors.Is(err, store.ErrNotFound)).To(BeTrue())
				},
			)

			It(
				"supplies authenticated username without requiring bk_uid cookie when token service needs username",
				func() {
					expectCredentialConfig(usertoken.CredentialBkTicket)
					authedUser := auth.NewUser(
						userprofile.Profile{Username: "alice", TenantID: "tenant-a"},
						auth.UserCredential{BkTicket: "verified-ticket"},
					)
					loginAuth.EXPECT().
						AuthenticateLogin(mock.Anything, mock.Anything).
						Return(authedUser, true, nil)
					tokenClient.EXPECT().
						GetToken(mock.Anything, "alice", map[string]string{"bk_ticket": "verified-ticket"}, "prod", false).
						Return(&usertoken.AccessToken{AccessToken: "issued-access-token"}, nil)

					rec := serve(
						newTokenRequest(
							"/user_token/token",
							&http.Cookie{Name: "bk_ticket", Value: "verified-ticket"},
						),
					)

					Expect(rec.Code).To(Equal(http.StatusOK))
				},
			)

			It("rejects token exchange when authenticated credential type mismatches token service", func() {
				expectCredentialConfig(usertoken.CredentialBkTicket)
				authedUser := auth.NewUser(
					userprofile.Profile{Username: "alice", TenantID: "tenant-a"},
					auth.UserCredential{BkToken: "browser-bk-token"},
				)
				loginAuth.EXPECT().
					AuthenticateLogin(mock.Anything, mock.Anything).
					Return(authedUser, true, nil)

				rec := serve(newTokenRequest(
					"/user_token/token",
					&http.Cookie{Name: "bk_token", Value: "browser-bk-token"},
					&http.Cookie{Name: "bk_ticket", Value: "unverified-ticket"},
				))

				Expect(rec.Code).To(Equal(http.StatusBadRequest))
				Expect(rec.Body.String()).To(ContainSubstring("does not match token service requirement"))
			})

			It("rejects token exchange when login authentication fails without calling token service", func() {
				expectCredentialConfig(usertoken.CredentialBkToken)
				loginAuth.EXPECT().
					AuthenticateLogin(mock.Anything, mock.Anything).
					Return(auth.User{}, true, errors.New("expired bk_token"))

				rec := serve(newTokenRequest("/user_token/token", &http.Cookie{Name: "bk_token", Value: "expired"}))

				Expect(rec.Code).To(Equal(http.StatusBadRequest))
				Expect(rec.Body.String()).To(ContainSubstring("authenticate user error: expired bk_token"))
			})

			It("rejects token exchange when login user has empty tenant id", func() {
				expectCredentialConfig(usertoken.CredentialBkToken)
				loginAuth.EXPECT().
					AuthenticateLogin(mock.Anything, mock.Anything).
					Return(auth.User{}, true, errors.Wrap(auth.ErrUserTenantMissing, "missing tenant"))

				rec := serve(newTokenRequest("/user_token/token", &http.Cookie{Name: "bk_token", Value: "token"}))

				Expect(rec.Code).To(Equal(http.StatusBadRequest))
				Expect(rec.Body.String()).To(ContainSubstring("get user tenant error:"))
			})

			It("rejects token exchange when login authenticator matches no credential", func() {
				expectCredentialConfig(usertoken.CredentialBkToken)
				loginAuth.EXPECT().
					AuthenticateLogin(mock.Anything, mock.Anything).
					Return(auth.User{}, false, nil)

				rec := serve(newTokenRequest("/user_token/token"))

				Expect(rec.Code).To(Equal(http.StatusBadRequest))
				Expect(
					rec.Body.String(),
				).To(ContainSubstring("no user credentials found in cookie, please login first."))
			})

			It(
				"redirects to login page when login authenticator matches no credential and redirect_login is true",
				func() {
					handlerCfg.LoginURL = "http://login.example.com"
					handlerCfg.PublicBaseURL = "https://bkms.example.com"
					expectCredentialConfig(usertoken.CredentialBkToken)
					loginAuth.EXPECT().
						AuthenticateLogin(mock.Anything, mock.Anything).
						Return(auth.User{}, false, nil)

					rec := serve(newTokenRequest("/user_token/token?redirect_login=true"))

					Expect(rec.Code).To(Equal(http.StatusFound))
					Expect(rec.Header().Get("Location")).To(ContainSubstring("http://login.example.com/plain/?c_url="))
				},
			)
		})
	})

	Describe("RefreshToken", func() {
		It("refreshes access token with refresh_token query", func() {
			tokenClient.EXPECT().
				RefreshToken(mock.Anything, "ref-1", "prod", true).
				Return(
					&usertoken.AccessToken{AccessToken: "new-access", RefreshToken: "ref-2", ExpiresIn: 3600},
					nil,
				)

			rec := serve(httptest.NewRequest(
				http.MethodGet,
				"/user_token/refresh?refresh_token=ref-1&need_new_token=true",
				nil,
			))

			Expect(rec.Code).To(Equal(http.StatusOK))
			Expect(rec.Body.String()).To(MatchJSON(
				`{"access_token":"new-access","refresh_token":"ref-2","expires_in":3600}`,
			))
		})

		It("rejects request when refresh_token is missing", func() {
			rec := serve(httptest.NewRequest(http.MethodGet, "/user_token/refresh", nil))

			Expect(rec.Code).To(Equal(http.StatusBadRequest))
			Expect(rec.Body.String()).To(MatchJSON(`{"code":"1000","message":"refresh_token is required."}`))
		})

		It("returns legacy error when token service fails to refresh", func() {
			tokenClient.EXPECT().
				RefreshToken(mock.Anything, "bad-ref", "prod", false).
				Return(nil, errors.New("upstream failed"))

			rec := serve(httptest.NewRequest(http.MethodGet, "/user_token/refresh?refresh_token=bad-ref", nil))

			Expect(rec.Code).To(Equal(http.StatusBadRequest))
			Expect(rec.Body.String()).To(ContainSubstring("refresh token error: upstream failed"))
		})
	})

	Describe("ValidateToken", func() {
		It("returns username when access_token is valid", func() {
			tokenClient.EXPECT().GetUserInfo(mock.Anything, "acc-1").Return("alice", nil)

			rec := serve(httptest.NewRequest(http.MethodGet, "/user_token/validate?access_token=acc-1", nil))

			Expect(rec.Code).To(Equal(http.StatusOK))
			Expect(rec.Body.String()).To(MatchJSON(`{"username":"alice"}`))
		})

		It("rejects request when access_token is missing", func() {
			rec := serve(httptest.NewRequest(http.MethodGet, "/user_token/validate", nil))

			Expect(rec.Code).To(Equal(http.StatusBadRequest))
			Expect(rec.Body.String()).To(MatchJSON(`{"code":"1000","message":"access_token is required."}`))
		})

		It("returns legacy error when token validation fails", func() {
			tokenClient.EXPECT().GetUserInfo(mock.Anything, "expired").Return("", errors.New("token expired"))

			rec := serve(httptest.NewRequest(http.MethodGet, "/user_token/validate?access_token=expired", nil))

			Expect(rec.Code).To(Equal(http.StatusBadRequest))
			Expect(rec.Body.String()).To(ContainSubstring("validate token error: token expired"))
		})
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
			h := NewHandler(handlerCfg, tokenClient, loginAuth)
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
			r.GET("/user_token/token", NewHandler(handlerCfg, tokenClient, loginAuth).CreateToken)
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
		r.GET("/user_token/validate", NewHandler(Config{}, tokenClient, nil).ValidateToken)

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
