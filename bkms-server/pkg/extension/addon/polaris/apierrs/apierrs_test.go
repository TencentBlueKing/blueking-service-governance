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
	"encoding/json"
	stderrors "errors"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint"
	polarisapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/apierrs"
	polarisprovider "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/polaris"
)

var _ = Describe("ClientRules", func() {
	It("returns a helpful bad request when the Polaris service already exists", func() {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":400201,"info":"existed resource"}`))
		}))
		DeferCleanup(server.Close)
		provider, err := polarisprovider.NewProvider(map[string]any{"baseUrl": server.URL})
		Expect(err).NotTo(HaveOccurred())
		params := &polarisprovider.CreateParams{PolarisName: "orders", PolarisNamespace: "Test"}
		ctx := i18n.WithLang(GinkgoT().Context(), i18n.LangZH)
		_, err = provider.CreateInstance(ctx, "test-inst", nil, params)
		Expect(err).To(HaveOccurred())

		createErr := bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "create polaris config")
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequestWithContext(ctx, http.MethodPost, "/", nil)
		bkerrs.WriteError(c, bkerrs.Match(createErr, polarisapierrs.ClientRules))

		Expect(rec.Code).To(Equal(http.StatusBadRequest))
		var out bkerrs.GinErrorOutput
		Expect(json.Unmarshal(rec.Body.Bytes(), &out)).To(Succeed())
		Expect(out.Error.Code).To(Equal(bkerrs.ErrCodeInvalidRequest))
		Expect(out.Error.Message).To(Equal("北极星命名空间 Test 中已存在服务 orders，请更换服务名或选择“从现有引入”"))
		Expect(out.Error.Details).To(HaveLen(1))
		Expect(out.Error.Details[0]["message"]).To(ContainSubstring("existed resource"))
	})

	DescribeTable("should map client errors to invalid request",
		func(serviceErr error, wantMsg string) {
			apiErr := polarisapierrs.ClientRules(errors.Wrap(serviceErr, "update imported polaris"))

			Expect(apiErr).NotTo(BeNil())
			Expect(apiErr.Code()).To(Equal(bkerrs.ErrCodeInvalidRequest))
			Expect(apiErr.Error()).To(HavePrefix(wantMsg))
			Expect(stderrors.Is(apiErr, serviceErr)).To(BeTrue())
		},
		Entry("unauthorized", polarisprovider.ErrUnauthorized,
			"polaris token is invalid or has no write permission"),
		Entry("service not found", polarisprovider.ErrServiceNotFound, "polaris service not found"),
		Entry("operator empty", polaris.ErrOperatorEmpty, "polaris config operator cannot be empty"),
		Entry("not managed", polaris.ErrNotManaged,
			"this field can only be set for platform-created polaris services"),
		Entry("invalid resource name",
			&polaris.InvalidResourceNameError{Name: "svc", EnvName: "prod", Reason: stderrors.New("too long")},
			"polaris resource name svc generated for environment prod is invalid"),
		Entry("access point mismatch", polaris.ErrAccessPointMismatch,
			"scope environments must use the same polaris access point"),
		Entry("scope env required", polaris.ErrScopeEnvRequired,
			"scope environments are required to determine the polaris access point"),
		Entry("invalid namespace", polaris.ErrInvalidNamespace,
			"polaris namespace is not available for the access point"),
		Entry("service token required", polaris.ErrServiceTokenRequired,
			"polarisToken is required when importing an existing polaris service"),
		Entry("weight factor unsupported", polaris.ErrWeightFactorUnsupported,
			"the polaris access point does not support weight factor or dynamic weight"),
		Entry("cluster not bound", accesspoint.ErrClusterNotBound,
			"cluster is not bound to any polaris access point"),
		Entry("access point not found", accesspoint.ErrAccessPointNotFound, "polaris access point not found"),
	)

	DescribeTable("should leave other errors to the error handler",
		func(err error) {
			Expect(polarisapierrs.ClientRules(err)).To(BeNil())
		},
		Entry("timeout", errors.New("context deadline exceeded")),
		Entry("polaris server failure", errors.New("polaris api error: status 500")),
	)
})
