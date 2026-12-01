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
	"context"

	"github.com/TencentBlueKing/gopkg/stringx"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint/binding"
)

var _ = Describe("CheckClusterBindingHook", func() {
	var (
		ctx         context.Context
		hook        cluster.PreRemoveHook
		bindStore   *accesspoint.BindingStore
		workspaceID string
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		hook = binding.NewCheckClusterBindingHook(testutil.NewDB(GinkgoT()))
		bindStore = testutil.NewStore(GinkgoT(), accesspoint.BindingMeta)
		workspaceID = "ws-" + stringx.Random(8)
	})

	AfterEach(func() {
		Expect(testutil.CleanupMetaColl(accesspoint.BindingMeta)).To(Succeed())
	})

	It("should reject removing a cluster bound to an access point", func() {
		dbfactory.PolarisClusterBinding(ctx, bindStore, workspaceID, clusterA, "ap-1")

		err := hook(ctx, workspaceID, clusterA)

		var inUse *cluster.ClusterInUseError
		Expect(errors.As(err, &inUse)).To(BeTrue())
		Expect(inUse.PolarisBound).To(BeTrue())
	})

	It("should allow removing a cluster without binding", func() {
		dbfactory.PolarisClusterBinding(ctx, bindStore, workspaceID, clusterB, "ap-1")
		dbfactory.PolarisClusterBinding(ctx, bindStore, "ws-other", clusterA, "ap-1")

		Expect(hook(ctx, workspaceID, clusterA)).To(Succeed())
	})
})
