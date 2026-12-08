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

var _ = Describe("Render", func() {
	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
	})

	writeError := func(ctx context.Context, err error) string {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/ping", nil).WithContext(ctx)
		WriteError(c, err)
		return rec.Body.String()
	}

	rendered := func(ctx context.Context, err error, rules ...Rule) string {
		body, marshalErr := json.Marshal(GinErrorOutput{Error: Render(ctx, err, rules...)})
		Expect(marshalErr).NotTo(HaveOccurred())
		return string(body)
	}

	errSentinel := errors.New("widget is locked")

	DescribeTable("renders the same error object as WriteError",
		func(lang i18n.Lang, err error) {
			ctx := i18n.WithLang(context.Background(), lang)
			Expect(rendered(ctx, err)).To(MatchJSON(writeError(ctx, err)))
		},
		Entry("generic error in zh", i18n.LangZH, errors.New("boom")),
		Entry("generic error in en", i18n.LangEN, errors.New("boom")),
		Entry("translated bk error in zh", i18n.LangZH, pkgerrors.Wrap(
			Errorf(ErrCodeInvalidRequest, "environment has %d deployed apps, cannot delete", 2), "delete env",
		)),
		Entry("untranslated bk error in zh", i18n.LangZH, New(ErrCodeInvalidRequest, "untranslated outer")),
		Entry("untranslated bk error in en", i18n.LangEN, New(ErrCodeInvalidRequest, "untranslated outer")),
		Entry("bk error with details in zh", i18n.LangZH,
			New(ErrCodeNoPermission, "resource not found").SetDetails(NewDetail("BIZ_CODE", "biz"))),
		Entry("store category in zh", i18n.LangZH, pkgerrors.Wrap(&testStoreError{notFound: true}, "get widget")),
		Entry("unauthenticated in zh", i18n.LangZH, testUnauthenticatedError{}),
	)

	It("applies rules before rendering", func() {
		ctx := i18n.WithLang(context.Background(), i18n.LangZH)
		rule := WhenIs(errSentinel, ErrCodeInvalidRequest, "resource already exists")
		err := pkgerrors.Wrap(errSentinel, "update widget")

		Expect(rendered(ctx, err, rule)).To(MatchJSON(writeError(ctx, Match(err, rule))))

		out := Render(ctx, err, rule)
		Expect(out.Code).To(Equal(ErrCodeInvalidRequest))
		Expect(out.Message).To(Equal("资源已存在"))
		Expect(out.System).To(Equal(SystemName))
		Expect(out.Module).To(Equal(ModuleName))
		Expect(out.Details).To(HaveLen(1))
		Expect(out.Details[0]["message"]).To(Equal("resource already exists: update widget: widget is locked"))
	})

	It("keeps the IAM user groups in the first detail", func() {
		mockey.Mock(perm.NewManager).Return(&perm.StubAllowAnyManager{}).Build()
		DeferCleanup(mockey.UnPatchAll)

		ctx := i18n.WithLang(context.Background(), i18n.LangZH)
		err := WrapIAMNoPermission(errors.New("no deploy perm"), "ws-1", "no permission to perform this operation")

		out := Render(ctx, err)
		Expect(out.Code).To(Equal(ErrCodeIAMNoPermission))
		Expect(out.Message).To(Equal("无权限执行该操作"))
		Expect(out.Details).To(HaveLen(2))
		Expect(out.Details[0]["code"]).To(Equal(ErrDetailCodeIAMNoPermission))
		Expect(out.Details[0]["extras"]).To(HaveKeyWithValue(perm.RoleCodeAdmin, Not(BeEmpty())))
		Expect(out.Details[1]["code"]).To(Equal(ErrDetailCode(ErrCodeIAMNoPermission)))
		Expect(rendered(ctx, err)).To(MatchJSON(writeError(ctx, err)))
	})

	It("returns the zero value for a nil error", func() {
		Expect(Render(context.Background(), nil)).To(BeZero())
	})
})
