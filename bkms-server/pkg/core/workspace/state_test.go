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

package workspace_test

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/utils/lock"
	. "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	. "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/statechange"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/redis"
)

var _ = Describe("WorkspaceStateChanger", func() {
	var (
		originalCfg *config.Config
		ctx         context.Context
		db          *mongo.Database
		workspaces  *WorkspaceStore
		ws          *Workspace
		changer     *WorkspaceStateChanger
	)

	// stateInDB 读取数据库中空间的状态
	stateInDB := func() State {
		got, err := workspaces.Get(ctx, ByWorkspaceID(ws.ID))
		Expect(err).NotTo(HaveOccurred())
		return got.State
	}

	// resourceState 查询指定平台关联资源在平台侧的状态
	resourceState := func(sys LinkedSystem) LinkedResourceState {
		for _, r := range ListLinkedResources(ctx, ws) {
			if r.System == sys {
				return r.State
			}
		}
		Fail(fmt.Sprintf("workspace has no %s resource", sys))
		return ""
	}

	BeforeEach(func() {
		originalCfg = config.G
		config.G = &config.Config{}
		config.G.Development.UseStubBkCI = true
		config.G.Development.UseStubBCS = true
		config.G.Development.UseStubBkMonitor = true
		redis.InitClientForTest()

		ctx = auth.WithUser(testutil.NewDefaultTenantContext(), auth.User{ID: "admin"})
		db = testutil.NewDB(GinkgoT())
		workspaces = testutil.NewStore(GinkgoT(), Meta)

		ws = dbfactory.Workspace(ctx, workspaces)
		// stub 按项目 Code 全局记录启停状态，每个用例使用不同的 Code 避免相互影响
		code := fmt.Sprintf("bkms-st-%d", time.Now().UnixNano())
		ws.BkSystems = BkSystems{BkCIProjectID: code, BkBCSProjectCode: code, BkMonitorProjectID: "-100001"}
		Expect(Update(ctx, workspaces, ws)).To(Succeed())
		changer = NewWorkspaceStateChanger(db, ws.ID)
	})

	AfterEach(func() {
		Expect(Delete(ctx, workspaces, ws.ID)).To(Succeed())
		config.G = originalCfg
	})

	Describe("Disable", func() {
		It("disables the workspace and then the requested linked resources", func() {
			change, err := changer.Disable(ctx, []LinkedSystem{LinkedSystemBKCI})
			Expect(err).NotTo(HaveOccurred())

			Expect(change.Before.State).To(Equal(StateReady))
			Expect(change.After.State).To(Equal(StateDisabled))
			Expect(change.LinkedResources).To(HaveLen(1))
			Expect(change.LinkedResources[0].System).To(Equal(LinkedSystemBKCI))
			Expect(change.LinkedResources[0].Success).To(BeTrue())
			Expect(stateInDB()).To(Equal(StateDisabled))
			Expect(resourceState(LinkedSystemBKCI)).To(Equal(LinkedResourceDisabled))
			Expect(resourceState(LinkedSystemBKMonitor)).To(Equal(LinkedResourceReady))
		})

		It("keeps the workspace unchanged when a requested resource is not operable", func() {
			ws.BkSystems.BkBCSProjectCode = "existing"
			Expect(Update(ctx, workspaces, ws)).To(Succeed())

			_, err := changer.Disable(ctx, []LinkedSystem{LinkedSystemBKMonitor})

			Expect(err).To(MatchError(ErrLinkedResourceNotOperable))
			Expect(stateInDB()).To(Equal(StateReady))
		})

		It("rejects the request when another request holds the state lock", func() {
			stateLock, err := lock.NewTenantRedisLock(ctx, "lock:workspace-state:"+ws.ID, 60)
			Expect(err).NotTo(HaveOccurred())
			Expect(stateLock.Acquire(ctx)).To(BeTrue())
			DeferCleanup(stateLock.Release, ctx)

			_, err = changer.Disable(ctx, nil)

			Expect(err).To(MatchError(ErrStateChanging))
			Expect(stateInDB()).To(Equal(StateReady))
		})
	})

	Describe("Enable", func() {
		BeforeEach(func() {
			_, err := changer.Disable(ctx, []LinkedSystem{LinkedSystemBKCI, LinkedSystemBKMonitor})
			Expect(err).NotTo(HaveOccurred())
		})

		It("enables the disabled linked resources and then the workspace", func() {
			change, err := changer.Enable(ctx)
			Expect(err).NotTo(HaveOccurred())

			Expect(change.Before.State).To(Equal(StateDisabled))
			Expect(change.After.State).To(Equal(StateReady))
			Expect(change.LinkedResources).To(HaveEach(HaveField("Success", BeTrue())))
			Expect(stateInDB()).To(Equal(StateReady))
			Expect(resourceState(LinkedSystemBKCI)).To(Equal(LinkedResourceReady))
			Expect(resourceState(LinkedSystemBKMonitor)).To(Equal(LinkedResourceReady))
		})

		It("keeps the workspace disabled and returns all results when a resource fails to enable", func() {
			mockey.PatchConvey("bkci forbidden", GinkgoT(), func() {
				mockey.Mock((*bkci.StubApiClient).SetProjectEnabled).Return(&bkci.APIError{
					OpName: "v4_user_project_enable", HTTPStatus: http.StatusForbidden, Message: "no perm",
				}).Build()

				_, err := changer.Enable(ctx)

				var enableErr *LinkedResourcesEnableError
				Expect(errors.As(err, &enableErr)).To(BeTrue())
				Expect(enableErr.Results).To(HaveLen(2))
				Expect(enableErr.Failed()).To(ConsistOf(HaveField("System", LinkedSystemBKCI)))
				Expect(enableErr.Failed()[0].Reason).To(Equal(LinkedResourceFailurePermission))
				Expect(stateInDB()).To(Equal(StateDisabled))
			})
		})
	})

	Describe("DisableLinkedResources", func() {
		It("disables linked resources of a disabled workspace", func() {
			_, err := changer.Disable(ctx, nil)
			Expect(err).NotTo(HaveOccurred())

			results, err := changer.DisableLinkedResources(ctx, []LinkedSystem{LinkedSystemBKMonitor})

			Expect(err).NotTo(HaveOccurred())
			Expect(results).To(ConsistOf(HaveField("System", LinkedSystemBKMonitor)))
			Expect(resourceState(LinkedSystemBKMonitor)).To(Equal(LinkedResourceDisabled))
		})

		It("rejects the request when the workspace is not disabled", func() {
			_, err := changer.DisableLinkedResources(ctx, []LinkedSystem{LinkedSystemBKCI})

			Expect(err).To(MatchError(ErrWorkspaceNotDisabled))
			Expect(resourceState(LinkedSystemBKCI)).To(Equal(LinkedResourceReady))
		})
	})
})

var _ = Describe("SelectLinkedResourcesToDisable", func() {
	resources := []LinkedResource{
		{System: LinkedSystemBKCI, ID: "bkms-demo"},
		{System: LinkedSystemBKMonitor, ID: "-100", BlockedReason: LinkedResourceUnsupported},
		{System: LinkedSystemBCS, ID: "bkms-demo", BlockedReason: LinkedResourceUnsupported},
	}

	It("returns requested operable resources", func() {
		targets, err := SelectLinkedResourcesToDisable(resources, []LinkedSystem{LinkedSystemBKCI})
		Expect(err).NotTo(HaveOccurred())
		Expect(targets).To(Equal(resources[:1]))
	})

	It("returns no targets when no system is requested", func() {
		targets, err := SelectLinkedResourcesToDisable(resources, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(targets).To(BeEmpty())
	})

	DescribeTable("rejects resources that can not be disabled",
		func(resources []LinkedResource, sys LinkedSystem) {
			_, err := SelectLinkedResourcesToDisable(resources, []LinkedSystem{sys})
			Expect(err).To(MatchError(ErrLinkedResourceNotOperable))
		},
		Entry("unsupported resource", resources, LinkedSystemBKMonitor),
		Entry("resource without manage permission", []LinkedResource{
			{System: LinkedSystemBKCI, BlockedReason: LinkedResourceNoPermission},
		}, LinkedSystemBKCI),
		Entry("system not linked", resources[:1], LinkedSystemBKMonitor),
	)
})

var _ = Describe("SelectLinkedResourcesToEnable", func() {
	It("selects operable or permission-blocked resources that are not confirmed ready", func() {
		resources := []LinkedResource{
			{System: LinkedSystemBKCI, State: LinkedResourceDisabled, BlockedReason: LinkedResourceNoPermission},
			{System: LinkedSystemBKMonitor, State: LinkedResourceUnknown},
			{System: LinkedSystemBCS, State: LinkedResourceReady, BlockedReason: LinkedResourceUnsupported},
		}
		Expect(SelectLinkedResourcesToEnable(resources)).To(Equal(resources[:2]))

		resources[1].State = LinkedResourceReady
		Expect(SelectLinkedResourcesToEnable(resources)).To(Equal(resources[:1]))
	})
})
