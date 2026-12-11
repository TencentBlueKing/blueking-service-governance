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

package bkerrs

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"

	"github.com/bytedance/mockey"
	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	pkgerrors "github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
)

var _ = Describe("RenderError", func() {
	errGlobal := errors.New("integration disabled")
	errLocked := errors.New("widget is locked")
	globalRule := WhenIs(errGlobal, ErrCodeNotImplemented, "integration is disabled")
	lockedRule := WhenIs(errLocked, ErrCodeInvalidRequest, "resource already exists")

	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
	})

	// serve 在注册了 globalRule 的路由上执行 handle
	serve := func(lang i18n.Lang, handle gin.HandlerFunc) string {
		router := gin.New()
		router.Use(ErrorHandler(globalRule))
		router.GET("/ping", handle)

		ctx := i18n.WithLang(context.Background(), lang)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil).WithContext(ctx))
		return rec.Body.String()
	}

	render := func(lang i18n.Lang, err error, rules ...Rule) *GinError {
		var rendered *GinError
		serve(lang, func(c *gin.Context) { rendered = RenderError(c, err, rules...) })
		return rendered
	}

	// responded 返回同一个错误经 AbortWithErr 与错误出口时的响应体
	responded := func(lang i18n.Lang, err error, rules ...Rule) string {
		return serve(lang, func(c *gin.Context) { AbortWithErr(c, err, rules...) })
	}

	marshal := func(ginErr *GinError) string {
		body, err := json.Marshal(GinErrorOutput{Error: *ginErr})
		Expect(err).NotTo(HaveOccurred())
		return string(body)
	}

	DescribeTable("renders the same error as the error exit",
		func(lang i18n.Lang, err error, rules []Rule, code ErrCode) {
			rendered := render(lang, err, rules...)
			Expect(rendered.Code).To(Equal(code))
			Expect(marshal(rendered)).To(MatchJSON(responded(lang, err, rules...)))
		},
		Entry("generic error in zh", i18n.LangZH, errors.New("boom"), nil, ErrCodeInternalError),
		Entry("generic error in en", i18n.LangEN, errors.New("boom"), nil, ErrCodeInternalError),
		Entry("translated bk error in zh", i18n.LangZH, pkgerrors.Wrap(
			Errorf(ErrCodeInvalidRequest, "environment has %d deployed apps, cannot delete", 2), "delete env",
		), nil, ErrCodeInvalidRequest),
		Entry("untranslated bk error in zh", i18n.LangZH,
			New(ErrCodeInvalidRequest, "untranslated outer"), nil, ErrCodeInvalidRequest),
		Entry("untranslated bk error in en", i18n.LangEN,
			New(ErrCodeInvalidRequest, "untranslated outer"), nil, ErrCodeInvalidRequest),
		Entry("bk error with details in zh", i18n.LangZH,
			New(ErrCodeNoPermission, "resource not found").SetDetails(NewDetail("BIZ_CODE", "biz")),
			nil, ErrCodeNoPermission),
		Entry("store category in zh", i18n.LangZH,
			pkgerrors.Wrap(&testStoreError{notFound: true}, "get widget"), nil, ErrCodeNotFound),
		Entry("unauthenticated in zh", i18n.LangZH, testUnauthenticatedError{}, nil, ErrCodeUnauthenticated),
		Entry("local rule", i18n.LangZH,
			pkgerrors.Wrap(errLocked, "update widget"), []Rule{lockedRule}, ErrCodeInvalidRequest),
		Entry("unmatched error with local rules", i18n.LangZH,
			errors.New("connection refused"), []Rule{lockedRule}, ErrCodeInternalError),
		Entry("global rule without handler rules", i18n.LangZH,
			pkgerrors.Wrap(errGlobal, "deploy env prod"), nil, ErrCodeNotImplemented),
		Entry("global rule overrides the handler error with a different code", i18n.LangZH,
			Wrap(errGlobal, ErrCodeInternalServerError, "deploy env prod"), nil, ErrCodeNotImplemented),
	)

	It("keeps the handler error with the same code as the global rule", func() {
		err := Wrap(errGlobal, ErrCodeNotImplemented, "env prod is not ready").
			SetDetails(NewDetail("CUSTOM_DETAIL", "custom"))

		out := render(i18n.LangZH, err)
		Expect(out.Details[0]["code"]).To(BeEquivalentTo("CUSTOM_DETAIL"))
		Expect(marshal(out)).To(MatchJSON(responded(i18n.LangZH, err)))
	})

	It("keeps the IAM user groups in the first detail", func() {
		mockey.Mock(perm.NewManager).Return(&perm.StubAllowAnyManager{}).Build()
		DeferCleanup(mockey.UnPatchAll)

		err := WrapIAMNoPermission(errors.New("no deploy perm"), "ws-1", "no permission to perform this operation")

		out := render(i18n.LangZH, err)
		Expect(out.Code).To(Equal(ErrCodeIAMNoPermission))
		Expect(out.Message).To(Equal("无权限执行该操作"))
		Expect(out.Details).To(HaveLen(2))
		Expect(out.Details[0]["code"]).To(Equal(ErrDetailCodeIAMNoPermission))
		Expect(out.Details[0]["extras"]).To(HaveKeyWithValue(perm.RoleCodeAdmin, Not(BeEmpty())))
		Expect(out.Details[1]["code"]).To(Equal(ErrDetailCode(ErrCodeIAMNoPermission)))
		Expect(marshal(out)).To(MatchJSON(responded(i18n.LangZH, err)))
	})

	It("returns nil for a nil error", func() {
		Expect(render(i18n.LangZH, nil, lockedRule)).To(BeNil())
	})

	It("panics when the route has no ErrorHandler", func() {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/ping", nil)

		Expect(func() { RenderError(c, errors.New("boom")) }).To(Panic())
	})
})
