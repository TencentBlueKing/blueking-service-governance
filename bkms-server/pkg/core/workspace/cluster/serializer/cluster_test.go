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

package serializer_test

import (
	"context"
	"encoding/json"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
	slz "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster/serializer"
)

var _ = Describe("NewWorkspaceClusterCapacityListResponse", func() {
	It("returns an empty array when there are no available clusters", func() {
		out := slz.NewWorkspaceClusterCapacityListResponse(context.Background(), "ws", "demo", nil)
		body, err := json.Marshal(out)
		Expect(err).NotTo(HaveOccurred())
		Expect(body).To(MatchJSON(`{"data":[]}`))
	})

	It("preserves environments and successful metrics without exposing upstream errors", func() {
		out := slz.NewWorkspaceClusterCapacityListResponse(context.Background(), "ws", "demo",
			[]cluster.ClusterCapacityResult{
				{Capacity: &capacity.ClusterCapacity{ClusterID: "a", ServiceIP: capacity.ServiceIPUsage{Total: 100}}},
				{
					Capacity: &capacity.ClusterCapacity{ClusterID: "b"},
					Envs:     []cluster.ClusterEnv{{ID: "env-b"}},
					Err:      errors.New("private upstream response"),
				},
				{Capacity: &capacity.ClusterCapacity{ClusterID: "c", CPU: capacity.ResourceUsage{Total: 8}}},
				{
					Capacity: &capacity.ClusterCapacity{ClusterID: "d", CPU: capacity.ResourceUsage{Total: 4}},
					Err: &capacity.MetricError{
						Name: capacity.MetricServiceIPUsed,
						Err:  errors.New("private upstream response"),
					},
				},
			})
		Expect(out.Data).To(HaveLen(4))
		Expect(out.Data[3].CPU.Total).To(Equal(4.0))
		Expect(out.Data[3].ErrorMessage).To(ContainSubstring("Service IP"))
		Expect(out.Data[0].ErrorMessage).To(BeEmpty())
		Expect(out.Data[1].ClusterID).To(Equal("b"))
		Expect(out.Data[1].Envs[0].WorkspaceID).To(Equal("ws"))
		Expect(out.Data[1].ErrorMessage).NotTo(BeEmpty())
		Expect(out.Data[2].CPU.Total).To(Equal(8.0))
		Expect(out.Data[2].ErrorMessage).NotTo(BeEmpty())
		body, err := json.Marshal(out)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(body)).NotTo(ContainSubstring("private upstream response"))
	})
})

var _ = Describe("NewClusterCapacityOutput", func() {
	It("distinguishes requests from usage and omits requests for Service IP", func() {
		metrics := &capacity.ClusterCapacity{
			CPU:    capacity.ResourceUsage{Total: 8, Requests: 4, Used: 2},
			Memory: capacity.ResourceUsage{Total: 16, Used: 1},
		}
		metrics.ServiceIP.Used = 5
		out := slz.NewClusterCapacityOutput("ws", "demo", &cluster.ClusterCapacityResult{Capacity: metrics})
		body, err := json.Marshal(out)
		Expect(err).NotTo(HaveOccurred())
		Expect(body).To(MatchJSON(`{
			"clusterID":"","clusterName":"","projectCode":"",
			"cpu":{"total":8,"requests":4,"used":2},
			"memory":{"total":16,"requests":0,"used":1},
			"serviceIP":{"total":0,"used":5}
		}`))
	})
})

var _ = Describe("NewWorkspaceClusterOutput", func() {
	wc := &cluster.WorkspaceCluster{ClusterID: "BCS-K8S-00001", ClusterName: "dedicated-1"}

	It("outputs the envs using the cluster", func() {
		out := slz.NewWorkspaceClusterOutput(wc, nil, []cluster.ClusterEnv{
			{ID: "env-1", Name: "prod", DisplayName: "Production"},
			{ID: "env-2", Name: "feat-x", DisplayName: "feat-x"},
		})

		Expect(out.Envs).To(Equal([]slz.WorkspaceClusterEnvOutput{
			{ID: "env-1", Name: "prod", DisplayName: "Production"},
			{ID: "env-2", Name: "feat-x", DisplayName: "feat-x"},
		}))
	})

	It("marshals no envs as an empty array rather than null", func() {
		payload, err := json.Marshal(slz.NewWorkspaceClusterOutput(wc, nil, nil))

		Expect(err).NotTo(HaveOccurred())
		Expect(string(payload)).To(ContainSubstring(`"envs":[]`))
	})
})
