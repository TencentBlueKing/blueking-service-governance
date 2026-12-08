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

package binding_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
)

func TestBinding(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Polaris Cluster Binding Suite")
}

var _ = BeforeSuite(func() {
	if err := testutil.SetUpGlobalDatabase(); err != nil {
		panic("failed to set up global database: " + err.Error())
	}
})

var _ = AfterSuite(func() {
	if err := testutil.TeardownGlobalDatabase(); err != nil {
		panic("failed to teardown global database: " + err.Error())
	}
})

// setPolarisConfig 在当前用例内替换 config.G.Polaris，用例结束后恢复
func setPolarisConfig(cfg config.PolarisConfig) {
	origin := config.G.Polaris
	config.G.Polaris = cfg
	DeferCleanup(func() { config.G.Polaris = origin })
}

// useWorkspaceClusterTokens 在当前用例内让集群 API 使用空间登记的集群 Token，用例结束后恢复
func useWorkspaceClusterTokens() {
	origin := config.G.BCS.ClusterTokenSource
	config.G.BCS.ClusterTokenSource = config.ClusterTokenSourceWorkspace
	DeferCleanup(func() { config.G.BCS.ClusterTokenSource = origin })
}
