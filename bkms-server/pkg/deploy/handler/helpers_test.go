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

package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	"github.com/hashicorp/go-multierror"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	helmdeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/helm"
	infrashelm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/helm"
)

var _ = Describe("wrapDeployErr", func() {
	It("maps a user-selected missing values file to not found", func() {
		err := wrapDeployErr(errors.Wrap(appcfg.ErrAppConfigFileNotFound, "get values file"), "execute deploy steps")

		var bkErr *bkerrs.Error
		Expect(errors.As(err, &bkErr)).To(BeTrue())
		Expect(bkErr.Code()).To(Equal(bkerrs.ErrCodeNotFound))
		Expect(bkErr.Error()).To(ContainSubstring("values file not found"))
		Expect(errors.Is(err, appcfg.ErrAppConfigFileNotFound)).To(BeTrue())
	})

	It("maps shared namespace unsupported errors to invalid request with a detail code", func() {
		cause := errors.Wrap(bkmsenv.ErrSharedNamespaceUnsupported, "components [redis] cannot be used in env feat-1")

		err := wrapDeployErr(cause, "pre-check deployment")

		var bkErr *bkerrs.Error
		Expect(errors.As(err, &bkErr)).To(BeTrue())
		Expect(bkErr.Code()).To(Equal(bkerrs.ErrCodeInvalidRequest))
		details := bkErr.Details()
		Expect(details).To(HaveLen(1))
		Expect(details.AsMaps()[0]["code"]).To(Equal(bkerrs.ErrDetailCodeSharedNamespaceUnsupported))
		Expect(err).To(MatchError(ContainSubstring("components [redis] cannot be used in env feat-1")))
	})

	// 页面读取顶层 message，不能用包含开发者上下文的 err.Error() 代替实际响应
	assertResponse := func(cause error, lang i18n.Lang, status int, code bkerrs.ErrCode, message string) {
		GinkgoHelper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequestWithContext(
			i18n.WithLang(context.Background(), lang),
			http.MethodPost,
			"/",
			nil,
		)
		bkerrs.WriteError(c, wrapDeployErr(cause, "execute deploy steps"))

		var output bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &output)).To(Succeed())
		Expect(rec.Code).To(Equal(status))
		Expect(output.Error.Code).To(Equal(code))
		Expect(output.Error.Message).To(Equal(message))
	}

	makeReleaseError := func(err error) error {
		return errors.Wrap(&helmdeploy.DeployError{Stage: helmdeploy.StageRelease, Err: err}, "upgrade release demo")
	}

	It("reports exhaustion from Helm and direct Kubernetes calls without dropping other errors", func() {
		full := k8serrors.NewInternalError(errors.New("failed to allocate a serviceIP: range is full"))
		invalid := k8serrors.NewBadRequest("invalid service")
		batch := multierror.Append(nil, invalid, full)
		assertResponse(makeReleaseError(batch), i18n.LangZH, http.StatusTooManyRequests,
			bkerrs.ErrCodeResourceExhausted, "目标集群资源已耗尽："+batch.Error())
		assertResponse(errors.Wrap(full, "sync app services"), i18n.LangEN, http.StatusTooManyRequests,
			bkerrs.ErrCodeResourceExhausted, "target cluster resource exhausted: "+full.Error())

		// Helm 更新已有资源时会把多个失败拼成纯文本
		const combined = "cannot patch service: failed to allocate a nodePort: range is full && invalid selector"
		assertResponse(makeReleaseError(errors.New(combined)), i18n.LangZH, http.StatusTooManyRequests,
			bkerrs.ErrCodeResourceExhausted, "目标集群资源已耗尽："+combined)
		const quota = `pods "demo" is forbidden: exceeded quota: memory`
		assertResponse(makeReleaseError(errors.New(quota)), i18n.LangZH, http.StatusTooManyRequests,
			bkerrs.ErrCodeResourceExhausted, "目标集群资源已耗尽："+quota)
	})

	It("renders the reason for the failing Helm stage", func() {
		assertResponse(&helmdeploy.DeployError{Stage: helmdeploy.StageChartLint, Err: errors.New("missing template")},
			i18n.LangZH, http.StatusBadRequest, bkerrs.ErrCodeInvalidRequest, "Chart 校验失败：missing template")
		assertResponse(&helmdeploy.DeployError{Stage: helmdeploy.StageValues, Err: errors.New("yaml: line 3")},
			i18n.LangZH, http.StatusBadRequest, bkerrs.ErrCodeInvalidRequest, "Values 配置不合法：yaml: line 3")
		assertResponse(makeReleaseError(errors.New("invalid service")), i18n.LangZH, http.StatusBadRequest,
			bkerrs.ErrCodeInvalidRequest, "Helm 部署失败：invalid service")
		assertResponse(infrashelm.ErrChartNotFound, i18n.LangZH, http.StatusNotFound,
			bkerrs.ErrCodeNotFound, "Helm 仓库中不存在指定的 Chart 或版本")
	})

	DescribeTable(
		"keeps infrastructure failures internal",
		func(cause error) {
			assertResponse(makeReleaseError(cause), i18n.LangZH, http.StatusInternalServerError,
				bkerrs.ErrCodeInternalServerError, "服务内部错误，请稍后重试或联系管理员")
		},
		Entry(
			"allocator not ready",
			k8serrors.NewInternalError(errors.New("failed to allocate a serviceIP: allocator not ready")),
		),
		Entry("unauthorized", k8serrors.NewUnauthorized("invalid token")),
		Entry("deadline exceeded", context.DeadlineExceeded),
		Entry("unavailable after validation failure", multierror.Append(nil,
			k8serrors.NewBadRequest("invalid service"), k8serrors.NewServiceUnavailable("unavailable"))),
	)

	It("keeps other errors as internal server errors", func() {
		err := wrapDeployErr(errors.New("cluster unavailable"), "execute deploy steps")

		var bkErr *bkerrs.Error
		Expect(errors.As(err, &bkErr)).To(BeTrue())
		Expect(bkErr.Code()).To(Equal(bkerrs.ErrCodeInternalServerError))
		Expect(bkErr.Details()).To(BeEmpty())
	})
})
