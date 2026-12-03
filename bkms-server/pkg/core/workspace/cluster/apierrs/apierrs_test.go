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
	stderrors "errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
	clusterapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster/apierrs"
	kubecluster "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
)

func detail(code bkerrs.ErrDetailCode, msg string, extras map[string]string) bkerrs.Detail {
	opts := []bkerrs.Option{bkerrs.WithSystem(bkerrs.SystemName), bkerrs.WithModule("cluster")}
	if extras != nil {
		opts = append(opts, bkerrs.WithExtras(extras))
	}
	return bkerrs.NewDetail(code, msg, opts...)
}

var _ = Describe("Token rules", func() {
	DescribeTable("should map token input errors to invalid argument",
		func(rule bkerrs.Rule, cause error, wantMsg string) {
			apiErr := rule(errors.Wrap(cause, "create cluster token"))

			Expect(apiErr).NotTo(BeNil())
			Expect(apiErr.Code()).To(Equal(bkerrs.ErrCodeInvalidArgument))
			Expect(apiErr.Error()).To(HavePrefix(wantMsg))
			Expect(stderrors.Is(apiErr, cause)).To(BeTrue())
		},
		Entry("invalid token", clusterapierrs.InvalidToken, cluster.ErrTokenInvalid, "invalid cluster token"),
		Entry("invalid token ref", clusterapierrs.InvalidTokenRef, cluster.ErrTokenRefInvalid,
			"exactly one of tokenID and token is required"),
		Entry("cluster not in project", clusterapierrs.ClusterNotInProject, cluster.ErrClusterNotInProject,
			"cluster does not belong to the BCS project of the workspace"),
	)

	DescribeTable("should map sentinel errors returned without a store category",
		func(rule bkerrs.Rule, cause error, code bkerrs.ErrCode, wantMsg string) {
			apiErr := rule(errors.Wrap(cause, "workspace bkmsstage"))

			Expect(apiErr).NotTo(BeNil())
			Expect(apiErr.Code()).To(Equal(code))
			Expect(apiErr.Error()).To(HavePrefix(wantMsg))
			Expect(stderrors.Is(apiErr, cause)).To(BeTrue())
		},
		Entry("token not found", clusterapierrs.TokenNotFound, cluster.ErrTokenNotFound,
			bkerrs.ErrCodeNotFound, "cluster token not found"),
		Entry("token exists", clusterapierrs.TokenExists, cluster.ErrTokenExists,
			bkerrs.ErrCodeAlreadyExists, "cluster token already exists"),
		Entry("cluster registered", clusterapierrs.WorkspaceClusterExists, cluster.ErrWorkspaceClusterExists,
			bkerrs.ErrCodeAlreadyExists, "cluster is already registered in the workspace"),
	)

	It("should map concurrent default token changes to aborted", func() {
		apiErr := clusterapierrs.DefaultTokenConflict(errors.Wrap(cluster.ErrDefaultTokenConflict, "set default"))

		Expect(apiErr).NotTo(BeNil())
		Expect(apiErr.Code()).To(Equal(bkerrs.ErrCodeAborted))
	})

	It("should list the clusters using the token in the error detail", func() {
		cause := &cluster.TokenInUseError{Clusters: []cluster.ClusterRef{
			{ClusterID: "BCS-K8S-00001", ClusterName: "dedicated-1"},
		}}

		apiErr := clusterapierrs.TokenInUse(errors.Wrap(cause, "delete cluster token"))

		Expect(apiErr).NotTo(BeNil())
		Expect(apiErr.Code()).To(Equal(bkerrs.ErrCodeInvalidRequest))
		Expect(apiErr.Error()).To(HavePrefix("cluster token is used by 1 clusters, cannot delete"))
		Expect(apiErr.Details()).To(Equal(bkerrs.Details{detail(
			bkerrs.ErrDetailCodeClusterTokenInUse,
			"cluster token is still used by clusters",
			map[string]string{"clusters": `[{"clusterID":"BCS-K8S-00001","clusterName":"dedicated-1"}]`},
		)}))
	})
})

var _ = Describe("Cluster rules", func() {
	It("should list the occupants of the cluster in the error detail", func() {
		apiErr := clusterapierrs.ClusterInUse(
			errors.Wrap(&cluster.ClusterInUseError{PolarisBound: true}, "remove workspace cluster"),
		)

		Expect(apiErr).NotTo(BeNil())
		Expect(apiErr.Code()).To(Equal(bkerrs.ErrCodeInvalidRequest))
		Expect(apiErr.Details()).To(Equal(bkerrs.Details{detail(
			bkerrs.ErrDetailCodeWorkspaceClusterInUse,
			"cluster is still in use",
			map[string]string{"envs": "[]", "polarisBound": "true"},
		)}))
	})

	DescribeTable("should map cluster access errors to the declared detail code",
		func(cause error, code bkerrs.ErrCode, detailCode bkerrs.ErrDetailCode, detailMsg string) {
			err := errors.Wrap(cause, "resolve token of cluster BCS-K8S-00001")

			apiErr := clusterapierrs.ClusterAccessRules(err)

			Expect(apiErr).NotTo(BeNil())
			Expect(apiErr.Code()).To(Equal(code))
			Expect(apiErr.Details()).To(Equal(bkerrs.Details{detail(detailCode, detailMsg, nil)}))
			Expect(stderrors.Is(apiErr, cause)).To(BeTrue())
		},
		Entry("cluster not registered", cluster.ErrClusterNotRegistered,
			bkerrs.ErrCodeInvalidRequest, bkerrs.ErrDetailCodeClusterNotRegistered,
			"cluster is not registered in the workspace"),
		Entry("cluster token unauthorized", kubecluster.ErrUnauthorized,
			bkerrs.ErrCodeNoPermission, bkerrs.ErrDetailCodeClusterTokenUnauthorized,
			"bcs rejected the cluster token of the workspace"),
	)

	It("should leave unrelated errors to the error handler", func() {
		Expect(clusterapierrs.ClusterAccessRules(errors.New("connection refused"))).To(BeNil())
	})
})
