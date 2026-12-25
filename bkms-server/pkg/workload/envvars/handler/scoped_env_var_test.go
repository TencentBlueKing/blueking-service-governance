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

package handler

import (
	"context"
	"errors"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	pkgerrors "github.com/pkg/errors"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	bkmsworkspace "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	infrasperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	envvartypes "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars/types"
)

type stubScopedEnvVarPermManager struct {
	infrasperm.StubAllowAnyManager
	allowWorkspaceEdit bool
	allowEnvEdit       bool
}

func (m *stubScopedEnvVarPermManager) HasEditWorkspacePerm(_ context.Context, workspaceID string) error {
	if !m.allowWorkspaceEdit {
		return pkgerrors.Errorf("denied edit workspace %s", workspaceID)
	}
	return nil
}

func (m *stubScopedEnvVarPermManager) HasEditEnvPerm(_ context.Context, _, _, envID string) error {
	if !m.allowEnvEdit {
		return pkgerrors.Errorf("denied edit env %s", envID)
	}
	return nil
}

var _ = Describe("validateScopedEnvVarEditPerm", func() {
	var ctx context.Context
	var diApp *fxtest.App
	var envSvc *bkmsenv.EnvService
	var wsStore *bkmsworkspace.WorkspaceStore
	var envStore *envmodel.EnvironmentStore
	var handler *Handler
	var ws *bkmsworkspace.Workspace
	var standardEnv, featureEnv *envmodel.Environment

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		wsStore = testutil.NewStore(GinkgoT(), bkmsworkspace.Meta)
		envStore = testutil.NewStore(GinkgoT(), envmodel.EnvMeta)
		diApp = fxtest.New(GinkgoT(), bkmsenv.FxModule, fx.Populate(&envSvc))
		diApp.RequireStart()
		DeferCleanup(diApp.RequireStop)
		ws = dbfactory.Workspace(ctx, wsStore)
		DeferCleanup(func() { Expect(wsStore.DeleteIfExists(ctx, bkmsworkspace.ByWorkspaceID(ws.ID))).To(Succeed()) })
		standardEnv = dbfactory.Env(ctx, envSvc, ws.ID)
		DeferCleanup(func() { Expect(envStore.DeleteIfExists(ctx, store.ByID(standardEnv.ID))).To(Succeed()) })
		featureEnv = dbfactory.FeatEnv(ctx, envSvc, &bkmsapp.Application{
			ID: "owner-app", WorkspaceID: ws.ID,
		}, standardEnv)
		DeferCleanup(func() { Expect(envStore.DeleteIfExists(ctx, store.ByID(featureEnv.ID))).To(Succeed()) })
		handler = &Handler{registry: &storereg.Registry{DB: testutil.NewDB(GinkgoT())}}
	})

	It("returns the standard environment without an owner app", func() {
		environment, err := handler.validateScopedEnvVarEditPerm(ctx, ws.ID,
			envvartypes.ScopeEnv(standardEnv.Name))
		Expect(err).NotTo(HaveOccurred())
		Expect(environment.ID).To(Equal(standardEnv.ID))
		Expect(environment.Name).To(Equal(standardEnv.Name))
		Expect(environment.OwnerAppID).To(BeEmpty())
	})

	It("returns the feature environment with its owner app", func() {
		environment, err := handler.validateScopedEnvVarEditPerm(ctx, ws.ID,
			envvartypes.ScopeEnv(featureEnv.Name))
		Expect(err).NotTo(HaveOccurred())
		Expect(environment.ID).To(Equal(featureEnv.ID))
		Expect(environment.Name).To(Equal(featureEnv.Name))
		Expect(environment.OwnerAppID).To(Equal(featureEnv.OwnerAppID))
	})

	It("rejects environments from another workspace", func() {
		otherWS := dbfactory.Workspace(ctx, wsStore)
		DeferCleanup(func() {
			Expect(wsStore.DeleteIfExists(ctx, bkmsworkspace.ByWorkspaceID(otherWS.ID))).To(Succeed())
		})
		for _, environment := range []*envmodel.Environment{standardEnv, featureEnv} {
			_, err := handler.validateScopedEnvVarEditPerm(ctx, otherWS.ID,
				envvartypes.ScopeEnv(environment.Name))
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("not found"))
		}
	})

	It("rejects a missing environment", func() {
		_, err := handler.validateScopedEnvVarEditPerm(ctx, ws.ID, envvartypes.ScopeEnv("missing-env"))
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("not found"))
	})

	It("returns no environment for public scopes", func() {
		for _, scope := range []envvartypes.ScopedEnvVarScope{
			envvartypes.ScopeWorkspace,
			envvartypes.ScopeEnvType("test"),
		} {
			environment, err := handler.validateScopedEnvVarEditPerm(ctx, ws.ID, scope)
			Expect(err).NotTo(HaveOccurred())
			Expect(environment).To(BeNil())
		}
	})

	It("checks env edit permission for env scope and workspace edit permission for public scopes", func() {
		mgr := &stubScopedEnvVarPermManager{}
		patch := mockey.Mock(infrasperm.NewManager).Return(mgr).Build()
		DeferCleanup(patch.UnPatch)

		// Env edit only: single-env succeeds, public scopes denied.
		mgr.allowEnvEdit = true
		mgr.allowWorkspaceEdit = false
		env, err := handler.validateScopedEnvVarEditPerm(ctx, ws.ID, envvartypes.ScopeEnv(standardEnv.Name))
		Expect(err).NotTo(HaveOccurred())
		Expect(env.ID).To(Equal(standardEnv.ID))

		for _, scope := range []envvartypes.ScopedEnvVarScope{
			envvartypes.ScopeWorkspace,
			envvartypes.ScopeEnvType("test"),
		} {
			_, err = handler.validateScopedEnvVarEditPerm(ctx, ws.ID, scope)
			var bkErr *bkerrs.Error
			Expect(errors.As(err, &bkErr)).To(BeTrue())
			Expect(bkErr.Code()).To(Equal(bkerrs.ErrCodeIAMNoPermission))
		}

		// Workspace edit only: public scopes succeed, single-env denied.
		mgr.allowEnvEdit = false
		mgr.allowWorkspaceEdit = true
		for _, scope := range []envvartypes.ScopedEnvVarScope{
			envvartypes.ScopeWorkspace,
			envvartypes.ScopeEnvType("test"),
		} {
			env, err = handler.validateScopedEnvVarEditPerm(ctx, ws.ID, scope)
			Expect(err).NotTo(HaveOccurred())
			Expect(env).To(BeNil())
		}

		_, err = handler.validateScopedEnvVarEditPerm(ctx, ws.ID, envvartypes.ScopeEnv(standardEnv.Name))
		var bkErr *bkerrs.Error
		Expect(errors.As(err, &bkErr)).To(BeTrue())
		Expect(bkErr.Code()).To(Equal(bkerrs.ErrCodeIAMNoPermission))
	})
})

var _ = Describe("ensureAppSupportsDefinedEnvVars", func() {
	It("allows app model types", func() {
		err := ensureAppSupportsDefinedEnvVars(&bkmsapp.Application{Type: bkmsapp.AppTypeBKMSApp})
		Expect(err).NotTo(HaveOccurred())
	})

	It("rejects non app model types", func() {
		err := ensureAppSupportsDefinedEnvVars(&bkmsapp.Application{Type: bkmsapp.AppTypeHelm})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("does not support app-defined env vars"))
	})
})
