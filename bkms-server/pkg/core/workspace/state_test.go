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

	// resourceState 查询指定平台资源在平台侧的状态
	resourceState := func(sys BkSystem) BkSystemResourceState {
		for _, r := range ListBkSystemResources(ctx, ws) {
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
		It("disables the workspace and then the requested BK system resources", func() {
			change, err := changer.Disable(ctx, []BkSystem{BkSystemBKCI})
			Expect(err).NotTo(HaveOccurred())

			Expect(change.Before.State).To(Equal(StateReady))
			Expect(change.After.State).To(Equal(StateDisabled))
			Expect(change.BkSystemResources).To(HaveLen(1))
			Expect(change.BkSystemResources[0].System).To(Equal(BkSystemBKCI))
			Expect(change.BkSystemResources[0].Success).To(BeTrue())
			Expect(stateInDB()).To(Equal(StateDisabled))
			Expect(resourceState(BkSystemBKCI)).To(Equal(BkSystemResourceDisabled))
			Expect(resourceState(BkSystemBKMonitor)).To(Equal(BkSystemResourceReady))
		})

		It("keeps the workspace unchanged when a requested resource is not operable", func() {
			ws.BkSystems.BkBCSProjectCode = "existing"
			Expect(Update(ctx, workspaces, ws)).To(Succeed())

			_, err := changer.Disable(ctx, []BkSystem{BkSystemBKMonitor})

			Expect(err).To(MatchError(ErrBkSystemResourceNotOperable))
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
			_, err := changer.Disable(ctx, []BkSystem{BkSystemBKCI, BkSystemBKMonitor})
			Expect(err).NotTo(HaveOccurred())
		})

		It("enables the disabled BK system resources and then the workspace", func() {
			change, err := changer.Enable(ctx)
			Expect(err).NotTo(HaveOccurred())

			Expect(change.Before.State).To(Equal(StateDisabled))
			Expect(change.After.State).To(Equal(StateReady))
			Expect(change.BkSystemResources).To(HaveEach(HaveField("Success", BeTrue())))
			Expect(stateInDB()).To(Equal(StateReady))
			Expect(resourceState(BkSystemBKCI)).To(Equal(BkSystemResourceReady))
			Expect(resourceState(BkSystemBKMonitor)).To(Equal(BkSystemResourceReady))
		})

		It("keeps the workspace disabled and returns all results when a resource fails to enable", func() {
			mockey.PatchConvey("bkci forbidden", GinkgoT(), func() {
				mockey.Mock((*bkci.StubApiClient).SetProjectEnabled).Return(&bkci.APIError{
					OpName: "v4_user_project_enable", HTTPStatus: http.StatusForbidden, Message: "no perm",
				}).Build()

				_, err := changer.Enable(ctx)

				var enableErr *BkSystemResourcesEnableError
				Expect(errors.As(err, &enableErr)).To(BeTrue())
				Expect(enableErr.Results).To(HaveLen(2))
				Expect(enableErr.Failed()).To(ConsistOf(HaveField("System", BkSystemBKCI)))
				Expect(enableErr.Failed()[0].Reason).To(Equal(BkSystemResourceFailurePermission))
				Expect(stateInDB()).To(Equal(StateDisabled))
			})
		})
	})

	Describe("DisableBkSystemResources", func() {
		It("disables BK system resources of a disabled workspace", func() {
			_, err := changer.Disable(ctx, nil)
			Expect(err).NotTo(HaveOccurred())

			results, err := changer.DisableBkSystemResources(ctx, []BkSystem{BkSystemBKMonitor})

			Expect(err).NotTo(HaveOccurred())
			Expect(results).To(ConsistOf(HaveField("System", BkSystemBKMonitor)))
			Expect(resourceState(BkSystemBKMonitor)).To(Equal(BkSystemResourceDisabled))
		})

		It("rejects the request when the workspace is not disabled", func() {
			_, err := changer.DisableBkSystemResources(ctx, []BkSystem{BkSystemBKCI})

			Expect(err).To(MatchError(ErrWorkspaceNotDisabled))
			Expect(resourceState(BkSystemBKCI)).To(Equal(BkSystemResourceReady))
		})
	})
})

var _ = Describe("SelectBkSystemResourcesToDisable", func() {
	resources := []BkSystemResource{
		{System: BkSystemBKCI, ID: "bkms-demo"},
		{System: BkSystemBKMonitor, ID: "-100", BlockedReason: BkSystemResourceUnsupported},
		{System: BkSystemBCS, ID: "bkms-demo", BlockedReason: BkSystemResourceUnsupported},
	}

	It("returns requested operable resources", func() {
		targets, err := SelectBkSystemResourcesToDisable(resources, []BkSystem{BkSystemBKCI})
		Expect(err).NotTo(HaveOccurred())
		Expect(targets).To(Equal(resources[:1]))
	})

	It("returns no targets when no system is requested", func() {
		targets, err := SelectBkSystemResourcesToDisable(resources, nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(targets).To(BeEmpty())
	})

	DescribeTable("rejects resources that can not be disabled",
		func(resources []BkSystemResource, sys BkSystem) {
			_, err := SelectBkSystemResourcesToDisable(resources, []BkSystem{sys})
			Expect(err).To(MatchError(ErrBkSystemResourceNotOperable))
		},
		Entry("unsupported resource", resources, BkSystemBKMonitor),
		Entry("resource without manage permission", []BkSystemResource{
			{System: BkSystemBKCI, BlockedReason: BkSystemResourceNoPermission},
		}, BkSystemBKCI),
		Entry("system not linked", resources[:1], BkSystemBKMonitor),
	)
})

var _ = Describe("SelectBkSystemResourcesToEnable", func() {
	It("selects operable or permission-blocked resources that are not confirmed ready", func() {
		resources := []BkSystemResource{
			{System: BkSystemBKCI, State: BkSystemResourceDisabled, BlockedReason: BkSystemResourceNoPermission},
			{System: BkSystemBKMonitor, State: BkSystemResourceUnknown},
			{System: BkSystemBCS, State: BkSystemResourceReady, BlockedReason: BkSystemResourceUnsupported},
		}
		Expect(SelectBkSystemResourcesToEnable(resources)).To(Equal(resources[:2]))

		resources[1].State = BkSystemResourceReady
		Expect(SelectBkSystemResourcesToEnable(resources)).To(Equal(resources[:1]))
	})
})
