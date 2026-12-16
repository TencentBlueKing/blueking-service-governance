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

package perm_test

import (
	"context"
	"errors"
	"fmt"

	"github.com/TencentBlueKing/gopkg/collection/set"
	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	pkgerrors "github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkiam"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	bkmsworkspace "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	deploystatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/status"
	infrasperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

type fakePermManager struct {
	infrasperm.StubAllowAnyManager

	denyWorkspaceView  bool
	allowWorkspaceEdit bool
	allowAppView       *set.StringSet
	allowAppEdit       *set.StringSet

	allowedEnvChecks       *set.StringSet
	allowedDeployChecks    *set.StringSet
	allowedViewInEnvChecks *set.StringSet

	envCheckCalls    []string
	deployCheckCalls []string
	filterCalls      [][]bkiam.AppEnvRef
}

func newFakePermManager() *fakePermManager {
	return &fakePermManager{
		allowAppView:           set.NewStringSet(),
		allowAppEdit:           set.NewStringSet(),
		allowedEnvChecks:       set.NewStringSet(),
		allowedDeployChecks:    set.NewStringSet(),
		allowedViewInEnvChecks: set.NewStringSet(),
	}
}

func envCheckKey(action, envType, envID string) string {
	return fmt.Sprintf("%s:%s:%s", action, envType, envID)
}

func deployCheckKey(appID, envType, envID string) string {
	return fmt.Sprintf("%s:%s:%s", appID, envType, envID)
}

func (f *fakePermManager) HasViewWorkspacePerm(_ context.Context, workspaceID string) error {
	if f.denyWorkspaceView {
		return pkgerrors.Errorf("denied view workspace %s", workspaceID)
	}
	return nil
}

func (f *fakePermManager) HasEditWorkspacePerm(_ context.Context, workspaceID string) error {
	if !f.allowWorkspaceEdit {
		return pkgerrors.Errorf("denied edit workspace %s", workspaceID)
	}
	return nil
}

func (f *fakePermManager) HasViewAppPerm(_ context.Context, _, appID string) error {
	if !f.allowAppView.Has(appID) {
		return pkgerrors.Errorf("denied view app %s", appID)
	}
	return nil
}

func (f *fakePermManager) HasEditAppPerm(_ context.Context, _, appID string) error {
	if !f.allowAppEdit.Has(appID) {
		return pkgerrors.Errorf("denied edit app %s", appID)
	}
	return nil
}

func (f *fakePermManager) HasViewEnvPerm(_ context.Context, _, envType, envID string) error {
	key := envCheckKey("view", envType, envID)
	f.envCheckCalls = append(f.envCheckCalls, key)
	if !f.allowedEnvChecks.Has(key) {
		return pkgerrors.Errorf("denied %s", key)
	}
	return nil
}

func (f *fakePermManager) HasEditEnvPerm(_ context.Context, _, envType, envID string) error {
	key := envCheckKey("edit", envType, envID)
	f.envCheckCalls = append(f.envCheckCalls, key)
	if !f.allowedEnvChecks.Has(key) {
		return pkgerrors.Errorf("denied %s", key)
	}
	return nil
}

func (f *fakePermManager) HasDeleteEnvPerm(_ context.Context, _, envType, envID string) error {
	key := envCheckKey("delete", envType, envID)
	f.envCheckCalls = append(f.envCheckCalls, key)
	if !f.allowedEnvChecks.Has(key) {
		return pkgerrors.Errorf("denied %s", key)
	}
	return nil
}

func (f *fakePermManager) HasDeployAppToEnvPerm(_ context.Context, _, appID, envType, envID string) error {
	key := deployCheckKey(appID, envType, envID)
	f.deployCheckCalls = append(f.deployCheckCalls, key)
	if !f.allowedDeployChecks.Has(key) {
		return pkgerrors.Errorf("denied deploy %s", key)
	}
	return nil
}

func (f *fakePermManager) HasViewAppInEnvPerm(_ context.Context, _, appID, envType, envID string) error {
	if key := deployCheckKey(appID, envType, envID); !f.allowedViewInEnvChecks.Has(key) {
		return pkgerrors.Errorf("denied view in env %s", key)
	}
	return nil
}

func (f *fakePermManager) AppEnvsActionAllowed(
	_ context.Context, _ string, refs []bkiam.AppEnvRef, action string,
) (map[bkiam.AppEnvRef]bool, error) {
	f.filterCalls = append(f.filterCalls, refs)
	allowedChecks := lo.Ternary(
		action == infrasperm.AppEnvAction.View,
		f.allowedViewInEnvChecks,
		f.allowedDeployChecks,
	)
	allowed := make(map[bkiam.AppEnvRef]bool, len(refs))
	for _, ref := range refs {
		allowed[ref] = allowedChecks.Has(deployCheckKey(ref.AppID, ref.EnvType, ref.EnvID))
	}
	return allowed, nil
}

func expectBKErrCode(err error, code bkerrs.ErrCode) {
	ExpectWithOffset(1, err).To(HaveOccurred())
	var bkErr *bkerrs.Error
	ExpectWithOffset(1, errors.As(err, &bkErr)).To(BeTrue(), "expected bkerrs.Error, got %T: %v", err, err)
	ExpectWithOffset(1, bkErr.Code()).To(Equal(code))
}

var _ = Describe("Ginutils Perm", func() {
	var (
		ctx      context.Context
		db       *mongo.Database
		envSvc   *bkmsenv.EnvService
		wsStore  *bkmsworkspace.WorkspaceStore
		appStore *bkmsapp.ApplicationStore
		envStore *envmodel.EnvironmentStore
		registry *storereg.Registry

		fakeMgr *fakePermManager

		ws       *bkmsworkspace.Workspace
		appA     *bkmsapp.Application
		appB     *bkmsapp.Application
		devEnv   *envmodel.Environment
		featDevA *envmodel.Environment
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		db = testutil.NewDB(GinkgoT())
		wsStore = testutil.NewStore(GinkgoT(), bkmsworkspace.Meta)
		appStore = testutil.NewStore(GinkgoT(), bkmsapp.AppMeta)
		envStore = testutil.NewStore(GinkgoT(), envmodel.EnvMeta)

		diApp := fxtest.New(GinkgoT(), bkmsenv.FxModule, fx.Populate(&envSvc))
		diApp.RequireStart()
		DeferCleanup(diApp.RequireStop)

		registry = &storereg.Registry{DB: db}

		fakeMgr = newFakePermManager()
		permPatch := mockey.Mock(infrasperm.NewManager).Return(fakeMgr).Build()
		DeferCleanup(permPatch.UnPatch)

		ws = dbfactory.Workspace(ctx, wsStore)
		appA = dbfactory.ApplicationWithOpts(ctx, appStore, &dbfactory.ApplicationOpts{WorkspaceID: ws.ID})
		appB = dbfactory.ApplicationWithOpts(ctx, appStore, &dbfactory.ApplicationOpts{WorkspaceID: ws.ID})
		devEnv = dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{
			WorkspaceID: ws.ID,
			Type:        "development",
		})
		featDevA = dbfactory.FeatEnv(ctx, envSvc, appA, devEnv)
		DeferCleanup(func() {
			Expect(testutil.CleanupMetaColl(bkmsworkspace.Meta)).To(Succeed())
			Expect(testutil.CleanupMetaColl(bkmsapp.AppMeta)).To(Succeed())
			Expect(testutil.CleanupMetaColl(envmodel.EnvMeta)).To(Succeed())
		})
	})

	Describe("Standard and feature environment validation", func() {
		It("checks workspace env permissions on standard envs", func() {
			fakeMgr.allowedEnvChecks.Add(envCheckKey("edit", "development", devEnv.ID.Hex()))
			got, err := ginperm.ValidateEnvByID(ctx, registry, devEnv.ID.Hex(), ginperm.TypeEdit)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.ID).To(Equal(devEnv.ID))
			Expect(fakeMgr.envCheckCalls).To(Equal([]string{envCheckKey("edit", "development", devEnv.ID.Hex())}))
		})

		It("checks workspace existence and view perm before env lookup in ValidateEnvByName", func() {
			_, err := ginperm.ValidateEnvByName(ctx, registry, "missing-ws", devEnv.Name, ginperm.TypeView)
			expectBKErrCode(err, bkerrs.ErrCodeNotFound)

			// 无空间查看权限时直接返回 403，不暴露环境是否存在
			fakeMgr.denyWorkspaceView = true
			_, err = ginperm.ValidateEnvByName(ctx, registry, ws.ID, "missing-env", ginperm.TypeView)
			expectBKErrCode(err, bkerrs.ErrCodeIAMNoPermission)

			fakeMgr.denyWorkspaceView = false
			fakeMgr.allowedEnvChecks.Add(envCheckKey("view", "development", devEnv.ID.Hex()))
			got, err := ginperm.ValidateEnvByName(ctx, registry, ws.ID, devEnv.Name, ginperm.TypeView)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.ID).To(Equal(devEnv.ID))
		})

		It("authorizes feature env view/edit by owner app and delete by source env deploy", func() {
			// 修改来源环境类型后，特性环境部署与删除鉴权应使用来源环境的当前类型
			newType := "staging"
			Expect(envSvc.Update(ctx, devEnv.ID, &envmodel.EnvironmentUpdateData{Type: &newType})).To(Succeed())

			_, err := ginperm.ValidateEnvByID(ctx, registry, featDevA.ID.Hex(), ginperm.TypeView)
			expectBKErrCode(err, bkerrs.ErrCodeIAMNoPermission)
			fakeMgr.allowAppView.Add(appA.ID)
			got, err := ginperm.ValidateEnvByID(ctx, registry, featDevA.ID.Hex(), ginperm.TypeView)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.ID).To(Equal(featDevA.ID))

			_, err = ginperm.ValidateEnvByID(ctx, registry, featDevA.ID.Hex(), ginperm.TypeEdit)
			expectBKErrCode(err, bkerrs.ErrCodeIAMNoPermission)
			fakeMgr.allowAppEdit.Add(appA.ID)
			_, err = ginperm.ValidateEnvByID(ctx, registry, featDevA.ID.Hex(), ginperm.TypeEdit)
			Expect(err).NotTo(HaveOccurred())
			Expect(fakeMgr.envCheckCalls).To(BeEmpty())

			_, err = ginperm.ValidateEnvByID(ctx, registry, featDevA.ID.Hex(), ginperm.TypeDelete)
			expectBKErrCode(err, bkerrs.ErrCodeIAMNoPermission)
			fakeMgr.deployCheckCalls = nil
			fakeMgr.allowedDeployChecks.Add(deployCheckKey(appA.ID, "staging", devEnv.ID.Hex()))
			_, err = ginperm.ValidateEnvByID(ctx, registry, featDevA.ID.Hex(), ginperm.TypeDelete)
			Expect(err).NotTo(HaveOccurred())
			Expect(fakeMgr.deployCheckCalls).To(Equal([]string{deployCheckKey(appA.ID, "staging", devEnv.ID.Hex())}))
		})

		It(
			"allows viewing/editing an orphan feature env by owner app and requires workspace edit to delete it",
			func() {
				Expect(envStore.DeleteIfExists(ctx, store.ByID(devEnv.ID))).To(Succeed())

				fakeMgr.allowAppView.Add(appA.ID)
				_, err := ginperm.ValidateEnvByID(ctx, registry, featDevA.ID.Hex(), ginperm.TypeView)
				Expect(err).NotTo(HaveOccurred())

				// 部署到孤儿特性环境失败关闭
				err = ginperm.ValidateAppEnvPerm(ctx, registry, appA, featDevA, ginperm.TypeDeploy)
				expectBKErrCode(err, bkerrs.ErrCodeInternalServerError)

				// 删除孤儿特性环境回退为空间编辑权限
				_, err = ginperm.ValidateEnvByID(ctx, registry, featDevA.ID.Hex(), ginperm.TypeDelete)
				expectBKErrCode(err, bkerrs.ErrCodeIAMNoPermission)

				fakeMgr.allowWorkspaceEdit = true
				got, err := ginperm.ValidateEnvByID(ctx, registry, featDevA.ID.Hex(), ginperm.TypeDelete)
				Expect(err).NotTo(HaveOccurred())
				Expect(got.ID).To(Equal(featDevA.ID))
			},
		)
	})

	Describe("App-env validation", func() {
		It(
			"checks app perm before env lookup for view/edit and deploy_app_to_env for deploy",
			func() {
				// 无 app.edit 权限时直接返回 403，不暴露环境是否存在
				_, _, err := ginperm.ValidateAppEnvByName(ctx, registry, appA.ID, "missing-env", ginperm.TypeEdit)
				expectBKErrCode(err, bkerrs.ErrCodeIAMNoPermission)

				// TypeEdit 仅校验应用级的 edit_app，不走环境鉴权
				fakeMgr.allowAppEdit.Add(appA.ID)
				gotApp, gotEnv, err := ginperm.ValidateAppEnvByName(
					ctx, registry, appA.ID, featDevA.Name, ginperm.TypeEdit,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(gotApp.ID).To(Equal(appA.ID))
				Expect(gotEnv.ID).To(Equal(featDevA.ID))
				Expect(fakeMgr.deployCheckCalls).To(BeEmpty())

				// TypeDeploy 按来源标准环境校验 deploy_app_to_env
				_, _, err = ginperm.ValidateAppEnvByName(ctx, registry, appA.ID, featDevA.Name, ginperm.TypeDeploy)
				expectBKErrCode(err, bkerrs.ErrCodeIAMNoPermission)
				fakeMgr.allowedDeployChecks.Add(deployCheckKey(appA.ID, devEnv.Type, devEnv.ID.Hex()))
				_, _, err = ginperm.ValidateAppEnvByName(ctx, registry, appA.ID, featDevA.Name, ginperm.TypeDeploy)
				Expect(err).NotTo(HaveOccurred())

				// appB 不能访问 appA 拥有的特性环境
				fakeMgr.allowAppView.Add(appB.ID)
				_, _, err = ginperm.ValidateAppEnvByName(ctx, registry, appB.ID, featDevA.Name, ginperm.TypeView)
				expectBKErrCode(err, bkerrs.ErrCodeNotFound)
			},
		)

		It("checks view_app_in_env by the source env for TypeViewInEnv", func() {
			// 只有 app.view 不够，需要在来源标准环境上有 view_app_in_env
			fakeMgr.allowAppView.Add(appA.ID)
			_, _, err := ginperm.ValidateAppEnvByName(ctx, registry, appA.ID, featDevA.Name, ginperm.TypeViewInEnv)
			expectBKErrCode(err, bkerrs.ErrCodeIAMNoPermission)

			fakeMgr.allowedViewInEnvChecks.Add(deployCheckKey(appA.ID, devEnv.Type, devEnv.ID.Hex()))
			_, gotEnv, err := ginperm.ValidateAppEnvByName(
				ctx, registry, appA.ID, featDevA.Name, ginperm.TypeViewInEnv,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(gotEnv.ID).To(Equal(featDevA.ID))
		})
	})

	Describe("FilterAppEnvs", func() {
		It("filters envs in one batch, checking feature envs by their source env", func() {
			testEnv := dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{WorkspaceID: ws.ID, Type: "test"})
			featTestA := dbfactory.FeatEnv(ctx, envSvc, appA, testEnv)
			fakeMgr.allowedViewInEnvChecks.Add(deployCheckKey(appA.ID, devEnv.Type, devEnv.ID.Hex()))

			got, err := ginperm.FilterAppEnvs(
				ctx, registry, appA,
				[]envmodel.Environment{*devEnv, *testEnv, *featDevA, *featTestA}, ginperm.TypeViewInEnv,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(lo.Map(got, func(env envmodel.Environment, _ int) string { return env.Name })).
				To(ConsistOf(devEnv.Name, featDevA.Name))
			Expect(fakeMgr.filterCalls).To(HaveLen(1))
		})

		It("filters deploy statuses per app × env pair", func() {
			// 角色只覆盖 appA × 开发环境：appA 的开发环境及其特性环境保留，appB 的开发环境不保留
			fakeMgr.allowedViewInEnvChecks.Add(deployCheckKey(appA.ID, devEnv.Type, devEnv.ID.Hex()))
			statuses := map[string][]deploystatus.AppDeployStatus{
				appA.ID: {{AppID: appA.ID, EnvID: devEnv.ID.Hex()}, {AppID: appA.ID, EnvID: featDevA.ID.Hex()}},
				appB.ID: {{AppID: appB.ID, EnvID: devEnv.ID.Hex()}},
			}

			got, err := ginperm.FilterAppDeployStatuses(ctx, registry, ws.ID, statuses)
			Expect(err).NotTo(HaveOccurred())
			Expect(got[appA.ID]).To(HaveLen(2))
			Expect(got[appB.ID]).To(BeEmpty())
			Expect(fakeMgr.filterCalls).To(HaveLen(1))
		})

		It("requires the permission in every named env, skipping names that do not exist", func() {
			testEnv := dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{WorkspaceID: ws.ID, Type: "test"})
			fakeMgr.allowedDeployChecks.Add(deployCheckKey(appA.ID, devEnv.Type, devEnv.ID.Hex()))

			// 特性环境按来源标准环境判断，不存在的环境名跳过
			Expect(ginperm.ValidateAppEnvNamesPerm(
				ctx, registry, appA, []string{devEnv.Name, featDevA.Name, "missing"}, ginperm.TypeDeploy,
			)).To(Succeed())
			Expect(fakeMgr.filterCalls).To(HaveLen(1))

			// 只要有一个环境没有权限就拒绝
			err := ginperm.ValidateAppEnvNamesPerm(
				ctx, registry, appA, []string{devEnv.Name, testEnv.Name}, ginperm.TypeDeploy,
			)
			expectBKErrCode(err, bkerrs.ErrCodeIAMNoPermission)
		})

		It("loads source envs not in the input and drops orphan feature envs", func() {
			testEnv := dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{WorkspaceID: ws.ID, Type: "test"})
			orphan := dbfactory.FeatEnv(ctx, envSvc, appA, testEnv)
			Expect(envStore.DeleteIfExists(ctx, store.ByID(testEnv.ID))).To(Succeed())
			fakeMgr.allowedDeployChecks.Add(deployCheckKey(appA.ID, devEnv.Type, devEnv.ID.Hex()))

			got, err := ginperm.FilterAppEnvs(
				ctx, registry, appA, []envmodel.Environment{*featDevA, *orphan}, ginperm.TypeDeploy,
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(lo.Map(got, func(env envmodel.Environment, _ int) string { return env.Name })).
				To(ConsistOf(featDevA.Name))
		})
	})
})
