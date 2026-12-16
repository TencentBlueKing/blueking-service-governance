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

	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/stretchr/testify/mock"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth/backends"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/userprofile"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
)

var _ = Describe("User authentication middleware", func() {
	var (
		f       *authFixture
		request *http.Request
	)

	BeforeEach(func() {
		f = newAuthFixture("auth-user", config.AuthBackendBkTicket)
		request = httptest.NewRequest(http.MethodGet, "/", nil)
	})

	Context("credential authentication", func() {
		It("preserves anonymous user when credential is empty", func() {
			f.authBackend.EXPECT().GetUserCredential(request).Return("")
			authenticator := f.authenticator(testAuthConfig{})

			result := authenticator.authenticate(context.Background(), request)
			anonymous, ok := result.RequestUser.(AnonymousUser)
			Expect(ok).To(BeTrue())

			Expect(result.RequestUser.IsAuthenticated()).To(BeFalse())
			Expect(result.LoginURL).To(Equal("http://login.example.com/plain/"))
			Expect(result.ErrorMsg).To(ContainSubstring("no token or access token"))
			Expect(anonymous.Credential().IsEmpty()).To(BeTrue())
		})

		It("preserves credential and error message when credential is invalid", func() {
			f.authBackend.EXPECT().GetUserCredential(request).Return("invalid-ticket")
			f.authBackend.EXPECT().GetUserInfo(mock.Anything, "invalid-ticket").
				Return(nil, errors.New("invalid ticket"))
			authenticator := f.authenticator(testAuthConfig{})

			result := authenticator.authenticate(context.Background(), request)
			anonymous, ok := result.RequestUser.(AnonymousUser)
			Expect(ok).To(BeTrue())

			Expect(result.RequestUser.IsAuthenticated()).To(BeFalse())
			Expect(result.ErrorMsg).To(ContainSubstring("invalid ticket"))
			Expect(anonymous.Credential().BkTicket).To(Equal("invalid-ticket"))
		})

		It("persists user profile and injects authenticated user into context when credential is valid", func() {
			f.authBackend.EXPECT().GetUserCredential(request).Return("valid-ticket")
			f.authBackend.EXPECT().GetUserInfo(mock.Anything, "valid-ticket").
				Return(&backends.UserInfo{ID: f.username, TenantID: "default", TimeZone: "Asia/Tokyo"}, nil)
			authenticator := f.authenticator(testAuthConfig{})

			result := authenticator.authenticate(context.Background(), request)
			ctx := injectResult(context.Background(), result)
			user, ok := result.RequestUser.(User)
			Expect(ok).To(BeTrue())

			By("Check the authenticated user and persisted Profile")
			Expect(result.RequestUser.IsAuthenticated()).To(BeTrue())
			Expect(user.Credential().BkTicket).To(Equal("valid-ticket"))
			gotUser, err := GetUser(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(gotUser.ID).To(Equal(f.username))
			Expect(gotUser.Profile.ID).NotTo(BeZero())
			Expect(gotUser.Profile.Username).To(Equal(f.username))
			Expect(gotUser.Profile.TenantID).To(Equal("default"))
			Expect(gotUser.Profile.TimeZone).To(Equal("Asia/Tokyo"))
			Expect(MustGetProfile(ctx).TenantID).To(Equal("default"))

			By("Get result back from the context")
			stored, ok := GetResult(ctx)
			Expect(ok).To(BeTrue())
			storedUser, ok := stored.RequestUser.(User)
			Expect(ok).To(BeTrue())
			Expect(storedUser.ID).To(Equal(f.username))
		})
	})

	It("authenticates and initializes profile with Bearer access token in single-tenant mode", func() {
		bearerReq := newBearerRequest("access-token")
		f.authBackend.EXPECT().GetUserCredential(bearerReq).Return("")
		f.tokenClient.EXPECT().GetUserInfo(mock.Anything, "access-token").Run(func(ctx context.Context, token string) {
			Expect(token).To(Equal("access-token"))
		}).Return(f.username, nil)
		authenticator := f.authenticator(testAuthConfig{})

		result := authenticator.authenticate(context.Background(), bearerReq)
		user, ok := result.RequestUser.(User)
		Expect(ok).To(BeTrue())

		Expect(result.RequestUser.IsAuthenticated()).To(BeTrue())
		Expect(user.Credential().AccessToken).To(Equal("access-token"))
		Expect(user.Profile.ID).NotTo(BeZero())
		Expect(user.Profile.TenantID).To(Equal(tenant.DefaultTenantID))
	})

	It("aborts or continues unauthenticated requests according to middleware mode", func() {
		f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return("").Twice()
		authenticator := f.authenticator(testAuthConfig{})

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
				authenticator := f.authenticator(testAuthConfig{multiTenant: true})

				By("1. Authenticate short-lived login credential and persist user profile")
				loginReq := httptest.NewRequest(http.MethodGet, "/user_token/token", nil)
				f.authBackend.EXPECT().GetUserCredential(loginReq).Return("browser-ticket")
				f.authBackend.EXPECT().GetUserInfo(mock.Anything, "browser-ticket").
					Return(&backends.UserInfo{ID: f.username, TenantID: "tenant-a", TimeZone: "Asia/Tokyo"}, nil)

				user, matched, err := authenticator.AuthenticateLogin(context.Background(), loginReq)
				Expect(err).NotTo(HaveOccurred())
				Expect(matched).To(BeTrue())
				Expect(user.Profile.Username).To(Equal(f.username))
				Expect(user.Profile.TenantID).To(Equal("tenant-a"))
				Expect(user.Profile.TimeZone).To(Equal("Asia/Tokyo"))

				saved, err := userprofile.GetByUsername(context.Background(), f.db, f.username)
				Expect(err).NotTo(HaveOccurred())
				Expect(saved.TenantID).To(Equal("tenant-a"))
				Expect(saved.TimeZone).To(Equal("Asia/Tokyo"))

				By("2. Access business route with only Authorization: Bearer <access_token>")
				bizReq := newBearerRequest("issued-access-token")
				f.authBackend.EXPECT().GetUserCredential(bizReq).Return("")
				f.tokenClient.EXPECT().GetUserInfo(mock.Anything, "issued-access-token").Return(f.username, nil)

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
			bearerReq := newBearerRequest("access-token")
			f.authBackend.EXPECT().GetUserCredential(bearerReq).Return("")
			authenticator := f.authenticator(testAuthConfig{multiTenant: true})

			_, matched, err := authenticator.AuthenticateLogin(context.Background(), bearerReq)

			Expect(err).NotTo(HaveOccurred())
			Expect(matched).To(BeFalse())
		})

		It("returns ErrUserTenantMissing when login credential has empty tenant in multi-tenant mode", func() {
			f.authBackend.EXPECT().GetUserCredential(request).Return("valid-ticket")
			f.authBackend.EXPECT().GetUserInfo(mock.Anything, "valid-ticket").
				Return(&backends.UserInfo{ID: f.username}, nil)
			authenticator := f.authenticator(testAuthConfig{multiTenant: true})

			_, matched, err := authenticator.AuthenticateLogin(context.Background(), request)

			Expect(matched).To(BeTrue())
			Expect(errors.Is(err, ErrUserTenantMissing)).To(BeTrue())
		})
	})

	Context("Tenant context injection from user credentials", func() {
		It(
			"always normalizes profile TenantID to default and ignores request header in single-tenant mode",
			func() {
				request.Header.Set(BKAuthKey, `{"userId":"`+f.username+`","tenantId":"tenant-a"}`)
				request.Header.Set("X-Bk-Tenant-Id", "tenant-b")
				authenticator := f.authenticator(testAuthConfig{allowSetUserInHeader: true})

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
			f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return("valid-token")
			f.authBackend.EXPECT().GetUserInfo(mock.Anything, "valid-token").
				Return(&backends.UserInfo{ID: f.username, TenantID: "tenant-a", TimeZone: "Asia/Tokyo"}, nil)
			request.Header.Set("X-Bk-Tenant-Id", "tenant-forged")
			authenticator := f.authenticator(testAuthConfig{multiTenant: true})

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
				_, err := userprofile.Upsert(context.Background(), f.db, "tenant-a", f.username, "Asia/Tokyo")
				Expect(err).NotTo(HaveOccurred())

				bearerReq := newBearerRequest("ssm-access-token")
				f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return("")
				f.tokenClient.EXPECT().GetUserInfo(mock.Anything, "ssm-access-token").Return(f.username, nil)
				authenticator := f.authenticator(testAuthConfig{multiTenant: true})

				var gotTenant string
				var gotProfile userprofile.Profile
				recorder := serveWithHandler(bearerReq, authenticator.Required(), func(c *gin.Context) {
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
			bearerReq := newBearerRequest("unbound-access-token")
			f.authBackend.EXPECT().GetUserCredential(mock.Anything).Return("")
			f.tokenClient.EXPECT().
				GetUserInfo(mock.Anything, "unbound-access-token").
				Return("unbound-"+f.username, nil)
			authenticator := f.authenticator(testAuthConfig{multiTenant: true})

			recorder := serveWithMiddleware(bearerReq, authenticator.Required())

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
			_, err := userprofile.Upsert(context.Background(), f.db, "tenant-a", f.username, "")
			Expect(err).NotTo(HaveOccurred())

			request.Header.Set(BKAuthKey, `{"userId":"`+f.username+`","tenantId":"tenant-b"}`)
			authenticator := f.authenticator(testAuthConfig{allowSetUserInHeader: true, multiTenant: true})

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
			request.Header.Set(BKAuthKey, `{"userId":"`+f.username+`"}`)
			authenticator := f.authenticator(testAuthConfig{allowSetUserInHeader: true, multiTenant: true})

			recorder := serveWithMiddleware(request, authenticator.Required())

			Expect(recorder.Code).To(Equal(http.StatusBadRequest))
		})
	})

	Context("Set user through request headers", func() {
		BeforeEach(func() {
			request.Header.Set(BKAuthKey, `{"userId":"`+f.username+`"}`)
			request.Header.Set(BKCredentialKey, `{"bkTicket":"xxx"}`)
		})

		It("persists and uses the user from headers when the switch is enabled", func() {
			authenticator := f.authenticator(testAuthConfig{allowSetUserInHeader: true})
			result := authenticator.authenticate(context.Background(), request)

			user, ok := result.RequestUser.(User)
			Expect(ok).To(BeTrue())
			Expect(user.ID).To(Equal(f.username))
			Expect(user.Profile.ID).NotTo(BeZero())
			Expect(user.Profile.Username).To(Equal(f.username))
			Expect(user.Profile.TenantID).To(Equal(tenant.DefaultTenantID))
			Expect(user.Cred).To(Equal(UserCredential{BkTicket: "xxx"}))
		})

		It("persists the tenant of the user from headers in multi-tenant mode", func() {
			request.Header.Set(BKAuthKey, `{"userId":"`+f.username+`","tenantId":"tenant-a"}`)
			authenticator := f.authenticator(testAuthConfig{allowSetUserInHeader: true, multiTenant: true})
			result := authenticator.authenticate(context.Background(), request)

			user, ok := result.RequestUser.(User)
			Expect(ok).To(BeTrue())
			Expect(user.ID).To(Equal(f.username))
			Expect(user.Profile.ID).NotTo(BeZero())
			Expect(user.Profile.TenantID).To(Equal("tenant-a"))
			Expect(user.Cred).To(Equal(UserCredential{BkTicket: "xxx"}))
		})

		It("ignores the headers when the switch is disabled", func() {
			f.authBackend.EXPECT().GetUserCredential(request).Return("")
			authenticator := f.authenticator(testAuthConfig{})

			result := authenticator.authenticate(context.Background(), request)

			Expect(result.RequestUser.IsAuthenticated()).To(BeFalse())
		})

		It("uses normal authentication when the header identity is invalid", func() {
			request.Header.Set(BKAuthKey, `{"user-id":"`+f.username+`"}`)
			f.authBackend.EXPECT().GetUserCredential(request).Return("")
			authenticator := f.authenticator(testAuthConfig{allowSetUserInHeader: true})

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

			cred, matched := NewHeaderUserResolver().Extract(request)

			Expect(matched).To(BeFalse())
			Expect(cred.IsEmpty()).To(BeTrue())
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
