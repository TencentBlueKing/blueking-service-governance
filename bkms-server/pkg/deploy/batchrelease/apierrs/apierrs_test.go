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
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	pkgerrors "github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease/apierrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/releasestrategy"
)

var _ = Describe("Rules", func() {
	DescribeTable("maps domain errors to existing API error codes",
		func(cause error, code bkerrs.ErrCode, message string) {
			err := bkerrs.Match(pkgerrors.Wrap(cause, "context"), apierrs.Rules)

			var apiErr *bkerrs.Error
			Expect(errors.As(err, &apiErr)).To(BeTrue())
			Expect(apiErr.Code()).To(Equal(code))
			Expect(apiErr.Error()).To(ContainSubstring(message))
			Expect(apiErr.Details()).To(BeEmpty())
			Expect(errors.Is(err, cause)).To(BeTrue())
		},
		Entry("strategy name conflict", releasestrategy.ErrStrategyNameConflict,
			bkerrs.ErrCodeInvalidRequest, "release strategy name already exists"),
		Entry("builtin strategy read only", releasestrategy.ErrBuiltinStrategyReadOnly,
			bkerrs.ErrCodeInvalidRequest, "built-in release strategy cannot be modified or deleted"),
		Entry("invalid batch target", releasestrategy.ErrInvalidBatchTarget,
			bkerrs.ErrCodeInvalidArgument, "invalid release strategy batch target"),
		Entry("strategy not found", releasestrategy.ErrStrategyNotFound,
			bkerrs.ErrCodeNotFound, "release strategy not found"),
		Entry("rollout not found", batchrelease.ErrRolloutNotFound,
			bkerrs.ErrCodeNotFound, "batch release workload not found"),
		Entry("rollout not installed", batchrelease.ErrRolloutNotInstalled,
			bkerrs.ErrCodeNotFound, "rollout component is not installed in the cluster"),
		Entry("batch release in progress", batchrelease.ErrBatchReleaseInProgress,
			bkerrs.ErrCodeInvalidRequest, "batch release is in progress"),
		Entry("workload not supported", batchrelease.ErrWorkloadNotSupported,
			bkerrs.ErrCodeInvalidRequest, "workload does not support batch release"),
		Entry("action not allowed", batchrelease.ErrActionNotAllowed,
			bkerrs.ErrCodeInvalidRequest, "batch release action is not allowed in the current state"),
		Entry("no batch release in progress", batchrelease.ErrNoBatchReleaseInProgress,
			bkerrs.ErrCodeInvalidRequest, "no batch release is in progress"),
		Entry("strategy change not allowed", batchrelease.ErrStrategyChangeNotAllowed,
			bkerrs.ErrCodeInvalidRequest,
			"previous batch release is not finished, deploy with the same batches or update all instances at once"),
		Entry("release switching", batchrelease.ErrReleaseSwitching,
			bkerrs.ErrCodeAborted, "batch release is switching to the latest deployment"),
		Entry("rollout changed", batchrelease.ErrRolloutChanged,
			bkerrs.ErrCodeAborted, "batch release status has changed"),
	)

	It("leaves other errors to the error exit", func() {
		cause := errors.New("admission webhook denied the request")
		Expect(bkerrs.Match(cause, apierrs.Rules)).To(BeIdenticalTo(cause))
	})
})
