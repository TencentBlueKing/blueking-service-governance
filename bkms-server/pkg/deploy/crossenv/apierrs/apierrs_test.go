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

package apierrs_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	pkgerrors "github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/crossenv"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/crossenv/apierrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
)

var _ = Describe("Rules", func() {
	BeforeEach(func() {
		gin.SetMode(gin.TestMode)
	})

	// render 在注册了全局规则的路由上按 Rules 渲染 err，请求语言为中文
	render := func(err error) *bkerrs.GinError {
		var rendered *bkerrs.GinError
		router := gin.New()
		router.Use(bkerrs.ErrorHandler(ginutils.GlobalErrorRules...))
		router.GET("/ping", func(c *gin.Context) { rendered = bkerrs.RenderError(c, err, apierrs.Rules) })

		ctx := i18n.WithLang(context.Background(), i18n.LangZH)
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ping", nil).WithContext(ctx))
		return rendered
	}

	DescribeTable("maps domain errors to invalid request with a translated message",
		func(cause error, message string) {
			err := pkgerrors.Wrap(cause, "deploy env prod")

			out := render(err)
			Expect(out.Code).To(Equal(bkerrs.ErrCodeInvalidRequest))
			Expect(out.Message).To(Equal(message))
			// 翻译后的文案不含错误链，完整错误信息追加为最后一条详情
			Expect(out.Details).To(HaveLen(1))
			Expect(out.Details[0]["message"]).To(HaveSuffix(err.Error()))
		},
		Entry("env uninstalling", crossenv.ErrEnvUninstalling, "该环境正在卸载中，暂不支持发起部署"),
		Entry("env not deployed", appmodeldeploy.ErrEnvNotDeployed, "仅已部署的环境支持该更新方式"),
		Entry("env rolled back", crossenv.ErrEnvRolledBack, "该环境处于回滚状态，请重新发布"),
		Entry("inplace on federation", crossenv.ErrInplaceNotSupportedOnFederation, "联邦集群不支持原地重启"),
		Entry("workload not support inplace", appmodeldeploy.ErrWorkloadNotSupportInplace,
			"当前工作负载类型不支持原地更新"),
	)

	It("reuses the batch release rules", func() {
		err := bkerrs.Match(pkgerrors.Wrap(batchrelease.ErrBatchReleaseInProgress, "check env prod"), apierrs.Rules)

		var apiErr *bkerrs.Error
		Expect(errors.As(err, &apiErr)).To(BeTrue())
		Expect(apiErr.Code()).To(Equal(bkerrs.ErrCodeInvalidRequest))
		Expect(errors.Is(err, batchrelease.ErrBatchReleaseInProgress)).To(BeTrue())
	})

	It("leaves other errors to the error exit", func() {
		cause := errors.New("cluster unavailable")
		Expect(bkerrs.Match(cause, apierrs.Rules)).To(BeIdenticalTo(cause))
		Expect(render(cause).Code).To(Equal(bkerrs.ErrCodeInternalError))
	})
})
