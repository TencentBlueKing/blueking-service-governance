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
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
	slz "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster/serializer"
)

var _ = Describe("NewWorkspaceClusterOutput", func() {
	wc := &cluster.WorkspaceCluster{ClusterID: "BCS-K8S-00001", ClusterName: "dedicated-1"}

	It("outputs the envs using the cluster and counts them", func() {
		out := slz.NewWorkspaceClusterOutput(wc, nil, []cluster.ClusterEnv{
			{ID: "env-1", Name: "prod", DisplayName: "Production"},
			{ID: "env-2", Name: "feat-x", DisplayName: "feat-x"},
		})

		Expect(out.EnvCount).To(Equal(2))
		Expect(out.Envs).To(Equal([]slz.WorkspaceClusterEnvOutput{
			{ID: "env-1", Name: "prod", DisplayName: "Production"},
			{ID: "env-2", Name: "feat-x", DisplayName: "feat-x"},
		}))
	})

	It("marshals no envs as an empty array rather than null", func() {
		payload, err := json.Marshal(slz.NewWorkspaceClusterOutput(wc, nil, nil))

		Expect(err).NotTo(HaveOccurred())
		Expect(string(payload)).To(ContainSubstring(`"envCount":0`))
		Expect(string(payload)).To(ContainSubstring(`"envs":[]`))
	})
})
