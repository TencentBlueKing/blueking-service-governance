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

package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth/backends"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/usertoken"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("User authentication middleware", func() {
	var (
		authBackend *MockAuthBackend
		request     *http.Request
		db          *mongo.Database
		profiles    *userprofile.Store
		username    string
	)

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
		authBackend = NewMockAuthBackend(GinkgoT())
		authBackend.EXPECT().GetLoginUrl().Return("http://login.example.com/plain/").Maybe()
		request = httptest.NewRequest(http.MethodGet, "/", nil)
		db = testutil.NewDB(GinkgoT())
		profiles = testutil.NewStore(GinkgoT(), userprofile.Meta)
		username = "auth-user-" + stringx.Random(6)
	})

	AfterEach(func() {
		_ = profiles.DeleteIfExists(context.Background(), userprofile.ByUsername(username), store.TenantAll())
	})

	newTestAuthenticator := func(
		tokenClient usertoken.TokenClient,
		allowSetUserInHeader bool,
		enableMultiTenantMode bool,
	) *Authenticator {
		return newAuthenticatorWithDeps(
			authBackend,
			config.AuthBackendBkTicket,
			tokenClient,
			db,
			allowSetUserInHeader,
			enableMultiTenantMode,
		)
	}

	Context("credential authentication", func() {
		It("preserves anonymous user when credential is empty", func() {
			authBackend.EXPECT().GetUserCredential(request).Return("")
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), false, false)

			result := authenticator.authenticate(context.Background(), request)
			anonymous, ok := result.RequestUser.(AnonymousUser)
			Expect(ok).To(BeTrue())

			Expect(result.RequestUser.IsAuthenticated()).To(BeFalse())
			Expect(result.LoginURL).To(Equal("http://login.example.com/plain/"))
			Expect(result.ErrorMsg).To(ContainSubstring("no token or access token"))
			Expect(anonymous.Credential().IsEmpty()).To(BeTrue())
		})

		It("preserves credential and error message when credential is invalid", func() {
			authBackend.EXPECT().GetUserCredential(request).Return("invalid-ticket")
			authBackend.EXPECT().GetUserInfo(mock.Anything, "invalid-ticket").
				Return(nil, errors.New("invalid ticket"))
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), false, false)

			result := authenticator.authenticate(context.Background(), request)
			anonymous, ok := result.RequestUser.(AnonymousUser)
			Expect(ok).To(BeTrue())

			Expect(result.RequestUser.IsAuthenticated()).To(BeFalse())
			Expect(result.ErrorMsg).To(ContainSubstring("invalid ticket"))
			Expect(anonymous.Credential().BkTicket).To(Equal("invalid-ticket"))
		})

		It("persists user profile and injects authenticated user into context when credential is valid", func() {
			authBackend.EXPECT().GetUserCredential(request).Return("valid-ticket")
			authBackend.EXPECT().GetUserInfo(mock.Anything, "valid-ticket").
				Return(&backends.UserInfo{ID: username, TenantID: "default", TimeZone: "Asia/Tokyo"}, nil)
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), false, false)

			result := authenticator.authenticate(context.Background(), request)
			ctx := injectResult(context.Background(), result)
			user, ok := result.RequestUser.(User)
			Expect(ok).To(BeTrue())

			By("Check the authenticated user and persisted Profile")
			Expect(result.RequestUser.IsAuthenticated()).To(BeTrue())
			Expect(user.Credential().BkTicket).To(Equal("valid-ticket"))
			gotUser, err := GetUser(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(gotUser.ID).To(Equal(username))
			Expect(gotUser.Profile.ID).NotTo(BeZero())
			Expect(gotUser.Profile.Username).To(Equal(username))
			Expect(gotUser.Profile.TenantID).To(Equal("default"))
			Expect(gotUser.Profile.TimeZone).To(Equal("Asia/Tokyo"))
			Expect(MustGetProfile(ctx).TenantID).To(Equal("default"))

			By("Get result back from the context")
			stored, ok := GetResult(ctx)
			Expect(ok).To(BeTrue())
			storedUser, ok := stored.RequestUser.(User)
			Expect(ok).To(BeTrue())
			Expect(storedUser.ID).To(Equal(username))
		})
	})

	It("authenticates and initializes profile with Bearer access token in single-tenant mode", func() {
		request.Header.Set("Authorization", "Bearer access-token")
		authBackend.EXPECT().GetUserCredential(request).Return("")
		tokenClient := usertoken.NewMockTokenClient(GinkgoT())
		tokenClient.EXPECT().GetUserInfo(mock.Anything, "access-token").Run(func(ctx context.Context, token string) {
			Expect(token).To(Equal("access-token"))
		}).Return(username, nil)
		authenticator := newTestAuthenticator(tokenClient, false, false)

		result := authenticator.authenticate(context.Background(), request)
		user, ok := result.RequestUser.(User)
		Expect(ok).To(BeTrue())

		Expect(result.RequestUser.IsAuthenticated()).To(BeTrue())
		Expect(user.Credential().AccessToken).To(Equal("access-token"))
		Expect(user.Profile.ID).NotTo(BeZero())
		Expect(user.Profile.TenantID).To(Equal(tenant.DefaultTenantID))
	})

	It("aborts or continues unauthenticated requests according to middleware mode", func() {
		authBackend.EXPECT().GetUserCredential(mock.Anything).Return("").Twice()
		authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), false, false)

		optionalRecorder := serveWithMiddleware(request, authenticator.Optional())
		requiredRecorder := serveWithMiddleware(request, authenticator.Required())

		Expect(optionalRecorder.Code).To(Equal(http.StatusNoContent))
		Expect(requiredRecorder.Code).To(Equal(http.StatusUnauthorized))
		Expect(requiredRecorder.Body.String()).To(MatchJSON(`{
			"error": {
				"code": "UNAUTHENTICATED",
				"message": "unauthorized",
				"system": "bkms",
				"module": "bkms-server",
				"details": []
			}
		}`))
	})

	Context("AuthenticateLogin", func() {
		It(
			"persists user profile from login credential and allows subsequent Bearer requests in multi-tenant mode",
			func() {
				tokenClient := usertoken.NewMockTokenClient(GinkgoT())
				authenticator := newTestAuthenticator(tokenClient, false, true)

				By("1. Authenticate short-lived login credential and persist user profile")
				loginReq := httptest.NewRequest(http.MethodGet, "/user_token/token", nil)
				authBackend.EXPECT().GetUserCredential(loginReq).Return("browser-ticket")
				authBackend.EXPECT().GetUserInfo(mock.Anything, "browser-ticket").
					Return(&backends.UserInfo{ID: username, TenantID: "tenant-a", TimeZone: "Asia/Tokyo"}, nil)

				user, matched, err := authenticator.AuthenticateLogin(context.Background(), loginReq)
				Expect(err).NotTo(HaveOccurred())
				Expect(matched).To(BeTrue())
				Expect(user.Profile.Username).To(Equal(username))
				Expect(user.Profile.TenantID).To(Equal("tenant-a"))
				Expect(user.Profile.TimeZone).To(Equal("Asia/Tokyo"))

				saved, err := userprofile.GetByUsername(context.Background(), db, username)
				Expect(err).NotTo(HaveOccurred())
				Expect(saved.TenantID).To(Equal("tenant-a"))
				Expect(saved.TimeZone).To(Equal("Asia/Tokyo"))

				By("2. Access business route with only Authorization: Bearer <access_token>")
				bizReq := httptest.NewRequest(http.MethodGet, "/", nil)
				bizReq.Header.Set("Authorization", "Bearer issued-access-token")
				authBackend.EXPECT().GetUserCredential(bizReq).Return("")
				tokenClient.EXPECT().GetUserInfo(mock.Anything, "issued-access-token").Return(username, nil)

				var gotTenant string
				var gotProfile userprofile.Profile
				recorder := serveWithHandler(bizReq, authenticator.Required(), func(c *gin.Context) {
					var ok bool
					gotTenant, ok = tenant.GetTenantID(c.Request.Context())
					Expect(ok).To(BeTrue())
					gotProfile = MustGetProfile(c.Request.Context())
					c.Status(http.StatusNoContent)
				})

				Expect(recorder.Code).To(Equal(http.StatusNoContent))
				Expect(gotTenant).To(Equal("tenant-a"))
				Expect(gotProfile.TenantID).To(Equal("tenant-a"))
				Expect(gotProfile.TimeZone).To(Equal("Asia/Tokyo"))
			},
		)

		It("ignores Bearer access tokens when no short-lived login credential is present", func() {
			request.Header.Set("Authorization", "Bearer access-token")
			authBackend.EXPECT().GetUserCredential(request).Return("")
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), false, true)

			_, matched, err := authenticator.AuthenticateLogin(context.Background(), request)

			Expect(err).NotTo(HaveOccurred())
			Expect(matched).To(BeFalse())
		})

		It("returns ErrTenantIDRequired when login credential has empty tenant in multi-tenant mode", func() {
			authBackend.EXPECT().GetUserCredential(request).Return("valid-ticket")
			authBackend.EXPECT().GetUserInfo(mock.Anything, "valid-ticket").
				Return(&backends.UserInfo{ID: username}, nil)
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), false, true)

			_, matched, err := authenticator.AuthenticateLogin(context.Background(), request)

			Expect(matched).To(BeTrue())
			Expect(errors.Is(err, tenant.ErrTenantIDRequired)).To(BeTrue())
		})
	})

	Context("Tenant context injection from user credentials", func() {
		It(
			"always normalizes profile TenantID to default and ignores request header in single-tenant mode",
			func() {
				request.Header.Set(BKAuthKey, `{"userId":"`+username+`","tenantId":"tenant-a"}`)
				request.Header.Set("X-Bk-Tenant-Id", "tenant-b")
				authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), true, false)

				var gotTenant string
				var gotProfile userprofile.Profile
				recorder := serveWithHandler(request, authenticator.Required(), func(c *gin.Context) {
					var ok bool
					gotTenant, ok = tenant.GetTenantID(c.Request.Context())
					Expect(ok).To(BeTrue())
					gotProfile = MustGetProfile(c.Request.Context())
					c.Status(http.StatusNoContent)
				})

				Expect(recorder.Code).To(Equal(http.StatusNoContent))
				Expect(gotTenant).To(Equal(tenant.DefaultTenantID))
				Expect(gotProfile.TenantID).To(Equal(tenant.DefaultTenantID))
			},
		)

		It("injects the user's tenant in multi-tenant mode and ignores forged X-Bk-Tenant-Id headers", func() {
			authBackend.EXPECT().GetUserCredential(mock.Anything).Return("valid-token")
			authBackend.EXPECT().GetUserInfo(mock.Anything, "valid-token").
				Return(&backends.UserInfo{ID: username, TenantID: "tenant-a", TimeZone: "Asia/Tokyo"}, nil)
			request.Header.Set("X-Bk-Tenant-Id", "tenant-forged")
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), false, true)

			var gotTenant string
			recorder := serveWithHandler(request, authenticator.Required(), func(c *gin.Context) {
				var ok bool
				gotTenant, ok = tenant.GetTenantID(c.Request.Context())
				Expect(ok).To(BeTrue())
				c.Status(http.StatusNoContent)
			})

			Expect(recorder.Code).To(Equal(http.StatusNoContent))
			Expect(gotTenant).To(Equal("tenant-a"))
		})

		It(
			"resolves tenant and time zone from persisted user profile for Bearer access token in multi-tenant mode",
			func() {
				_, err := userprofile.Upsert(context.Background(), db, "tenant-a", username, "Asia/Tokyo")
				Expect(err).NotTo(HaveOccurred())

				request.Header.Set("Authorization", "Bearer ssm-access-token")
				authBackend.EXPECT().GetUserCredential(mock.Anything).Return("")
				tokenClient := usertoken.NewMockTokenClient(GinkgoT())
				tokenClient.EXPECT().GetUserInfo(mock.Anything, "ssm-access-token").Return(username, nil)
				authenticator := newTestAuthenticator(tokenClient, false, true)

				var gotTenant string
				var gotProfile userprofile.Profile
				recorder := serveWithHandler(request, authenticator.Required(), func(c *gin.Context) {
					var ok bool
					gotTenant, ok = tenant.GetTenantID(c.Request.Context())
					Expect(ok).To(BeTrue())
					gotProfile = MustGetProfile(c.Request.Context())
					c.Status(http.StatusNoContent)
				})

				Expect(recorder.Code).To(Equal(http.StatusNoContent))
				Expect(gotTenant).To(Equal("tenant-a"))
				Expect(gotProfile.TenantID).To(Equal("tenant-a"))
				Expect(gotProfile.TimeZone).To(Equal("Asia/Tokyo"))
			},
		)

		It("rejects Bearer access token in multi-tenant mode when user profile has not been recorded", func() {
			request.Header.Set("Authorization", "Bearer unbound-access-token")
			authBackend.EXPECT().GetUserCredential(mock.Anything).Return("")
			tokenClient := usertoken.NewMockTokenClient(GinkgoT())
			tokenClient.EXPECT().GetUserInfo(mock.Anything, "unbound-access-token").Return("unbound-"+username, nil)
			authenticator := newTestAuthenticator(tokenClient, false, true)

			recorder := serveWithMiddleware(request, authenticator.Required())

			Expect(recorder.Code).To(Equal(http.StatusBadRequest))
			Expect(recorder.Body.String()).To(MatchJSON(`{
				"error": {
					"code": "INVALID_REQUEST",
					"message": "user tenant cannot be determined from credential, please re-login",
					"system": "bkms",
					"module": "bkms-server",
					"details": []
				}
			}`))
		})

		It("returns 500 standard error envelope when user profile conflicts across tenants", func() {
			_, err := userprofile.Upsert(context.Background(), db, "tenant-a", username, "")
			Expect(err).NotTo(HaveOccurred())

			request.Header.Set(BKAuthKey, `{"userId":"`+username+`","tenantId":"tenant-b"}`)
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), true, true)

			recorder := serveWithMiddleware(request, authenticator.Required())

			Expect(recorder.Code).To(Equal(http.StatusInternalServerError))
			Expect(recorder.Body.String()).To(MatchJSON(`{
				"error": {
					"code": "INTERNAL_SERVER_ERROR",
					"message": "internal server error",
					"system": "bkms",
					"module": "bkms-server",
					"details": []
				}
			}`))
		})

		It("rejects authenticated user without tenant in multi-tenant mode", func() {
			request.Header.Set(BKAuthKey, `{"userId":"`+username+`"}`)
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), true, true)

			recorder := serveWithMiddleware(request, authenticator.Required())

			Expect(recorder.Code).To(Equal(http.StatusBadRequest))
		})
	})

	Context("Set user through request headers", func() {
		BeforeEach(func() {
			request.Header.Set(BKAuthKey, `{"userId":"`+username+`"}`)
			request.Header.Set(BKCredentialKey, `{"bkTicket":"xxx"}`)
		})

		It("persists and uses the user from headers when the switch is enabled", func() {
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), true, false)
			result := authenticator.authenticate(context.Background(), request)

			user, ok := result.RequestUser.(User)
			Expect(ok).To(BeTrue())
			Expect(user.ID).To(Equal(username))
			Expect(user.Profile.ID).NotTo(BeZero())
			Expect(user.Profile.Username).To(Equal(username))
			Expect(user.Profile.TenantID).To(Equal(tenant.DefaultTenantID))
			Expect(user.Cred).To(Equal(UserCredential{BkTicket: "xxx"}))
		})

		It("persists the tenant of the user from headers in multi-tenant mode", func() {
			request.Header.Set(BKAuthKey, `{"userId":"`+username+`","tenantId":"tenant-a"}`)
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), true, true)
			result := authenticator.authenticate(context.Background(), request)

			user, ok := result.RequestUser.(User)
			Expect(ok).To(BeTrue())
			Expect(user.ID).To(Equal(username))
			Expect(user.Profile.ID).NotTo(BeZero())
			Expect(user.Profile.TenantID).To(Equal("tenant-a"))
			Expect(user.Cred).To(Equal(UserCredential{BkTicket: "xxx"}))
		})

		It("ignores the headers when the switch is disabled", func() {
			authBackend.EXPECT().GetUserCredential(request).Return("")
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), false, false)

			result := authenticator.authenticate(context.Background(), request)

			Expect(result.RequestUser.IsAuthenticated()).To(BeFalse())
		})

		It("uses normal authentication when the header identity is invalid", func() {
			request.Header.Set(BKAuthKey, `{"user-id":"`+username+`"}`)
			authBackend.EXPECT().GetUserCredential(request).Return("")
			authenticator := newTestAuthenticator(usertoken.NewMockTokenClient(GinkgoT()), true, false)

			result := authenticator.authenticate(context.Background(), request)

			Expect(result.RequestUser.IsAuthenticated()).To(BeFalse())
		})

		It("wraps the underlying JSON syntax error in parseHeaderUser", func() {
			request.Header.Set(BKAuthKey, "{")

			_, err := parseHeaderUser(request)

			var syntaxError *json.SyntaxError
			Expect(errors.As(err, &syntaxError)).To(BeTrue())
		})

		It("treats malformed debug auth header as unmatched in HeaderUserResolver", func() {
			request.Header.Set(BKAuthKey, "{")

			resolved, matched, err := NewHeaderUserResolver().Resolve(context.Background(), request)

			Expect(err).NotTo(HaveOccurred())
			Expect(matched).To(BeFalse())
			Expect(resolved).To(Equal(ResolvedUser{}))
		})
	})

	It("panics when constructing resolvers with nil dependencies", func() {
		Expect(func() { NewLoginTicketResolver(nil, config.AuthBackendBkToken) }).To(Panic())
		Expect(func() { NewAccessTokenResolver(nil) }).To(Panic())
	})

	DescribeTable(
		"selects the auth backend",
		func(cfg Config, expectedType string, expectApigw bool) {
			backend, backendType, err := getBackend(cfg)
			Expect(err).NotTo(HaveOccurred())
			Expect(backendType).To(Equal(expectedType))
			_, isApigw := backend.(*backends.BkTokenApigwAuthBackend)
			Expect(isApigw).To(Equal(expectApigw))
		},
		Entry("bk_ticket", Config{BackendType: config.AuthBackendBkTicket}, config.AuthBackendBkTicket, false),
		Entry("bk_token", Config{BackendType: config.AuthBackendBkToken}, config.AuthBackendBkToken, false),
		Entry("defaults to bk_token", Config{}, config.AuthBackendBkToken, false),
		Entry(
			"keeps bk_ticket when bk-login is enabled",
			Config{
				BackendType:               config.AuthBackendBkTicket,
				EnableBkLoginUserinfoAuth: true,
				BkApiUrlTmpl:              "https://{api_name}.example.com",
			},
			config.AuthBackendBkTicket,
			false,
		),
		Entry(
			"uses bk-login apigw when enableBkLoginUserinfoAuth is enabled",
			Config{
				BackendType:               config.AuthBackendBkToken,
				EnableBkLoginUserinfoAuth: true,
				BkApiUrlTmpl:              "https://{api_name}.example.com",
				BkAppCode:                 "bkms",
				BkAppSecret:               "secret",
			},
			config.AuthBackendBkToken,
			true,
		),
		Entry(
			"automatically uses bk-login apigw when multi-tenant mode is enabled",
			Config{
				BackendType:           config.AuthBackendBkToken,
				EnableMultiTenantMode: true,
				BkApiUrlTmpl:          "https://{api_name}.example.com",
				BkAppCode:             "bkms",
				BkAppSecret:           "secret",
			},
			config.AuthBackendBkToken,
			true,
		),
	)

	It("rejects bk_ticket backend when multi-tenant mode is enabled", func() {
		_, _, err := getBackend(Config{
			BackendType:           config.AuthBackendBkTicket,
			EnableMultiTenantMode: true,
		})

		Expect(err).To(MatchError(ContainSubstring(
			`auth backend "bk_ticket" does not return user tenant and cannot be used in multi-tenant mode`,
		)))
	})
})

func serveWithMiddleware(req *http.Request, middlewares ...gin.HandlerFunc) *httptest.ResponseRecorder {
	return serveWithHandler(req, combineHandlers(middlewares, func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})...)
}

func serveWithHandler(req *http.Request, handlers ...gin.HandlerFunc) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	router := gin.New()
	router.GET("/", handlers...)
	router.ServeHTTP(recorder, req)
	return recorder
}

func combineHandlers(middlewares []gin.HandlerFunc, handler gin.HandlerFunc) []gin.HandlerFunc {
	out := make([]gin.HandlerFunc, 0, len(middlewares)+1)
	out = append(out, middlewares...)
	out = append(out, handler)
	return out
}
