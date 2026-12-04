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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/statechange"
)

var _ = Describe("StateChangeRules", func() {
	// matchCode 返回领域错误经规则映射后的错误码，未命中规则时返回空
	matchCode := func(err error) bkerrs.ErrCode {
		var apiErr *bkerrs.Error
		if errors.As(bkerrs.Match(errors.Wrap(err, "set state"), stateChangeRules), &apiErr) {
			return apiErr.Code()
		}
		return ""
	}

	DescribeTable("maps domain errors to API error codes",
		func(err error, expected bkerrs.ErrCode) {
			Expect(matchCode(err)).To(Equal(expected))
		},
		Entry("state lock held by another request", statechange.ErrStateChanging, bkerrs.ErrCodeAborted),
		Entry("workspace not disabled", statechange.ErrWorkspaceNotDisabled, bkerrs.ErrCodeInvalidRequest),
		Entry("resource not operable", statechange.ErrBkSystemResourceNotOperable, bkerrs.ErrCodeInvalidRequest),
		Entry("other error", errors.New("boom"), bkerrs.ErrCode("")),
	)

	Describe("BK system resources enable error", func() {
		enableErr := func(reasons ...statechange.BkSystemResourceFailureReason) error {
			results := []statechange.BkSystemResourceResult{{System: statechange.BkSystemBCS, Success: true}}
			for _, reason := range reasons {
				results = append(results, statechange.BkSystemResourceResult{
					System: statechange.BkSystemBKCI, Reason: reason,
				})
			}
			return &statechange.BkSystemResourcesEnableError{Results: results}
		}

		DescribeTable("keeps caller-fixable failures as invalid request",
			func(reason statechange.BkSystemResourceFailureReason) {
				Expect(matchCode(enableErr(reason))).To(Equal(bkerrs.ErrCodeInvalidRequest))
			},
			Entry("resource not found", statechange.BkSystemResourceFailureNotFound),
			Entry("no permission", statechange.BkSystemResourceFailurePermission),
		)

		DescribeTable("maps platform failures to internal server error",
			func(reason statechange.BkSystemResourceFailureReason) {
				Expect(matchCode(enableErr(reason))).To(Equal(bkerrs.ErrCodeInternalServerError))
			},
			Entry("platform unavailable", statechange.BkSystemResourceFailureUnavailable),
			Entry("unrecognized platform error", statechange.BkSystemResourceFailureUnknown),
		)

		It("returns internal server error when any failure is a platform fault", func() {
			err := enableErr(
				statechange.BkSystemResourceFailurePermission,
				statechange.BkSystemResourceFailureUnavailable,
			)
			Expect(matchCode(err)).To(Equal(bkerrs.ErrCodeInternalServerError))
		})

		It("adds one detail for each failed resource", func() {
			var apiErr *bkerrs.Error
			Expect(errors.As(bkerrs.Match(enableErr(statechange.BkSystemResourceFailureNotFound),
				stateChangeRules), &apiErr)).To(BeTrue())

			details := apiErr.Details()
			Expect(details.AsMaps()).To(ConsistOf(SatisfyAll(
				HaveKeyWithValue("code", bkerrs.ErrDetailCodeBkSystemResourceEnableFailed),
				HaveKeyWithValue("module", string(statechange.BkSystemBKCI)),
			)))
		})
	})
})
