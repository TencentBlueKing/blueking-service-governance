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

	listLinkedSystemRes := func() []LinkedSystemRes {
		resources, err := ListLinkedSystemRes(ctx, db, ws)
		Expect(err).NotTo(HaveOccurred())
		return resources
	}

	// resourceState 查询指定关联资源在平台侧的状态
	resourceState := func(sys BkSystem) LinkedSystemResState {
		for _, r := range listLinkedSystemRes() {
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
		config.G.FeatureIntegrations.EnableLinkedSystemResStateChange = true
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
			change, err := changer.Disable(ctx, []BkSystem{BkSystemBKCI})
			Expect(err).NotTo(HaveOccurred())

			Expect(change.Before.State).To(Equal(StateReady))
			Expect(change.After.State).To(Equal(StateDisabled))
			Expect(change.LinkedSystemRes).To(HaveLen(1))
			Expect(change.LinkedSystemRes[0].System).To(Equal(BkSystemBKCI))
			Expect(change.LinkedSystemRes[0].Success).To(BeTrue())
			Expect(stateInDB()).To(Equal(StateDisabled))
			Expect(resourceState(BkSystemBKCI)).To(Equal(LinkedSystemResDisabled))
			Expect(resourceState(BkSystemBKMonitor)).To(Equal(LinkedSystemResReady))
		})

		It("keeps the workspace unchanged when a requested resource is not operable", func() {
			ws.BkSystems.BkBCSProjectCode = "existing"
			Expect(Update(ctx, workspaces, ws)).To(Succeed())

			_, err := changer.Disable(ctx, []BkSystem{BkSystemBKMonitor})

			Expect(err).To(MatchError(ErrLinkedSystemResNotOperable))
			Expect(stateInDB()).To(Equal(StateReady))
		})

		It("keeps the workspace unchanged when a requested system is not linked", func() {
			ws.BkSystems.BkMonitorProjectID = ""
			Expect(Update(ctx, workspaces, ws)).To(Succeed())

			_, err := changer.Disable(ctx, []BkSystem{BkSystemBKMonitor})

			Expect(err).To(MatchError(ErrLinkedSystemResNotOperable))
			Expect(stateInDB()).To(Equal(StateReady))
		})

		It("disables only the workspace when no linked resource is requested", func() {
			change, err := changer.Disable(ctx, nil)
			Expect(err).NotTo(HaveOccurred())

			Expect(change.LinkedSystemRes).To(BeEmpty())
			Expect(stateInDB()).To(Equal(StateDisabled))
			Expect(resourceState(BkSystemBKCI)).To(Equal(LinkedSystemResReady))
		})

		It("rejects linked resource disable when the feature is disabled", func() {
			config.G.FeatureIntegrations.EnableLinkedSystemResStateChange = false

			_, err := changer.Disable(ctx, []BkSystem{BkSystemBKCI})

			Expect(err).To(MatchError(ErrDisabled))
			Expect(stateInDB()).To(Equal(StateReady))
			Expect(resourceState(BkSystemBKCI)).To(Equal(LinkedSystemResReady))
		})

		It("still disables only the workspace when the feature is disabled", func() {
			config.G.FeatureIntegrations.EnableLinkedSystemResStateChange = false

			change, err := changer.Disable(ctx, nil)
			Expect(err).NotTo(HaveOccurred())

			Expect(change.LinkedSystemRes).To(BeEmpty())
			Expect(stateInDB()).To(Equal(StateDisabled))
			Expect(resourceState(BkSystemBKCI)).To(Equal(LinkedSystemResReady))
		})

		It("keeps the workspace unchanged when the bkci project is used by another workspace", func() {
			other := dbfactory.Workspace(ctx, workspaces)
			other.BkSystems = BkSystems{
				BkCIProjectID: ws.BkSystems.BkCIProjectID, BkBCSProjectCode: ws.BkSystems.BkBCSProjectCode + "-other",
			}
			Expect(Update(ctx, workspaces, other)).To(Succeed())
			DeferCleanup(Delete, ctx, workspaces, other.ID)

			_, err := changer.Disable(ctx, []BkSystem{BkSystemBKCI})

			Expect(err).To(MatchError(ErrLinkedSystemResInUse))
			Expect(stateInDB()).To(Equal(StateReady))
			Expect(resourceState(BkSystemBKCI)).To(Equal(LinkedSystemResReady))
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

	Describe("MarkReady", func() {
		It("marks a processing workspace ready and leaves a disabled workspace disabled", func() {
			ws.State = StateProcessing
			Expect(Update(ctx, workspaces, ws)).To(Succeed())

			Expect(changer.MarkReady(ctx, "log-1", "mon-1")).To(Succeed())
			Expect(stateInDB()).To(Equal(StateReady))
			got, err := workspaces.Get(ctx, ByWorkspaceID(ws.ID))
			Expect(err).NotTo(HaveOccurred())
			Expect(got.BkSystems.BkLogProjectID).To(Equal("log-1"))
			Expect(got.BkSystems.BkMonitorProjectID).To(Equal("mon-1"))

			// 初始化完成前用户已停用时，后续激活只能补项目 ID
			_, err = changer.Disable(ctx, nil)
			Expect(err).NotTo(HaveOccurred())
			Expect(changer.MarkReady(ctx, "log-2", "mon-2")).To(Succeed())
			Expect(stateInDB()).To(Equal(StateDisabled))
			got, err = workspaces.Get(ctx, ByWorkspaceID(ws.ID))
			Expect(err).NotTo(HaveOccurred())
			Expect(got.BkSystems.BkLogProjectID).To(Equal("log-2"))
			Expect(got.BkSystems.BkMonitorProjectID).To(Equal("mon-2"))
		})
	})

	Describe("Enable", func() {
		BeforeEach(func() {
			_, err := changer.Disable(ctx, []BkSystem{BkSystemBKCI, BkSystemBKMonitor})
			Expect(err).NotTo(HaveOccurred())
		})

		It("enables the disabled linked resources and then the workspace", func() {
			change, err := changer.Enable(ctx)
			Expect(err).NotTo(HaveOccurred())

			Expect(change.Before.State).To(Equal(StateDisabled))
			Expect(change.After.State).To(Equal(StateReady))
			Expect(change.LinkedSystemRes).To(HaveEach(HaveField("Success", BeTrue())))
			Expect(stateInDB()).To(Equal(StateReady))
			Expect(resourceState(BkSystemBKCI)).To(Equal(LinkedSystemResReady))
			Expect(resourceState(BkSystemBKMonitor)).To(Equal(LinkedSystemResReady))
		})

		It("still enables the bkci project used by another workspace", func() {
			other := dbfactory.Workspace(ctx, workspaces)
			other.BkSystems = BkSystems{
				BkCIProjectID: ws.BkSystems.BkCIProjectID, BkBCSProjectCode: ws.BkSystems.BkBCSProjectCode + "-other",
			}
			Expect(Update(ctx, workspaces, other)).To(Succeed())
			DeferCleanup(Delete, ctx, workspaces, other.ID)

			change, err := changer.Enable(ctx)
			Expect(err).NotTo(HaveOccurred())

			Expect(change.LinkedSystemRes).To(ContainElement(HaveField("System", BkSystemBKCI)))
			Expect(resourceState(BkSystemBKCI)).To(Equal(LinkedSystemResReady))
		})

		It("keeps the workspace disabled and returns all results when a resource fails to enable", func() {
			mockey.PatchConvey("bkci forbidden", GinkgoT(), func() {
				mockey.Mock((*bkci.StubApiClient).SetProjectEnabled).Return(&bkci.APIError{
					OpName: "v4_user_project_enable", HTTPStatus: http.StatusForbidden, Message: "no perm",
				}).Build()

				_, err := changer.Enable(ctx)

				var enableErr *LinkedSystemResEnableError
				Expect(errors.As(err, &enableErr)).To(BeTrue())
				Expect(enableErr.Results).To(HaveLen(2))
				Expect(enableErr.Failed()).To(ConsistOf(HaveField("System", BkSystemBKCI)))
				Expect(enableErr.Failed()[0].Reason).To(Equal(LinkedSystemResFailurePermission))
				Expect(stateInDB()).To(Equal(StateDisabled))
			})
		})

		It("enables only the workspace when the feature is disabled", func() {
			config.G.FeatureIntegrations.EnableLinkedSystemResStateChange = false

			change, err := changer.Enable(ctx)
			Expect(err).NotTo(HaveOccurred())

			Expect(change.LinkedSystemRes).To(BeEmpty())
			Expect(stateInDB()).To(Equal(StateReady))
			Expect(resourceState(BkSystemBKCI)).To(Equal(LinkedSystemResDisabled))
			Expect(resourceState(BkSystemBKMonitor)).To(Equal(LinkedSystemResDisabled))
		})
	})

	Describe("DisableLinkedSystemRes", func() {
		It("disables linked resources of a disabled workspace", func() {
			_, err := changer.Disable(ctx, nil)
			Expect(err).NotTo(HaveOccurred())

			results, err := changer.DisableLinkedSystemRes(ctx, []BkSystem{BkSystemBKMonitor})

			Expect(err).NotTo(HaveOccurred())
			Expect(results).To(ConsistOf(HaveField("System", BkSystemBKMonitor)))
			Expect(resourceState(BkSystemBKMonitor)).To(Equal(LinkedSystemResDisabled))
		})

		It("rejects the request when the workspace is not disabled", func() {
			_, err := changer.DisableLinkedSystemRes(ctx, []BkSystem{BkSystemBKCI})

			Expect(err).To(MatchError(ErrWorkspaceNotDisabled))
			Expect(resourceState(BkSystemBKCI)).To(Equal(LinkedSystemResReady))
		})

		It("rejects the request when the feature is disabled", func() {
			config.G.FeatureIntegrations.EnableLinkedSystemResStateChange = false

			_, err := changer.DisableLinkedSystemRes(ctx, []BkSystem{BkSystemBKCI})

			Expect(err).To(MatchError(ErrDisabled))
		})
	})
})
