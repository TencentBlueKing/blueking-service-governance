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

package clusteraddon_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	clusteraddon "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/clusteraddon"
)

var _ = Describe("TargetFromClusterID", func() {
	var origin []string

	BeforeEach(func() {
		origin = config.G.BCS.FederationClusterIDs
		config.G.BCS.FederationClusterIDs = []string{"BCS-K8S-FED01"}
	})

	AfterEach(func() {
		config.G.BCS.FederationClusterIDs = origin
	})

	DescribeTable("detects federation clusters from config",
		func(clusterID string, isFederation bool) {
			Expect(clusteraddon.TargetFromClusterID("ws", clusterID)).To(Equal(clusteraddon.ClusterTarget{
				WorkspaceID: "ws", ClusterID: clusterID, IsFederation: isFederation,
			}))
		},
		Entry("federation host", "BCS-K8S-FED01", true),
		Entry("regular cluster", "BCS-K8S-00001", false),
	)
})
