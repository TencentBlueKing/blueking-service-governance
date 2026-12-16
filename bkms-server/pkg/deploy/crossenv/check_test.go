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

package crossenv_test

import (
	"context"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/crossenv"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

var _ = Describe("Service Check", func() {
	var (
		ctx      context.Context
		db       *mongo.Database
		envSvc   *env.EnvService
		svc      *crossenv.Service
		deployer *fakeDeployer
		app      *bkmsapp.Application
	)

	newEnv := func() *envmodel.Environment {
		return dbfactory.Env(ctx, envSvc, app.WorkspaceID)
	}
	newRecord := func(e *envmodel.Environment, opts *dbfactory.AppModelDeployRecordOpts) {
		dbfactory.AppModelDeployRecord(ctx, db, app, e, opts)
	}
	namesOf := func(envs ...*envmodel.Environment) []string {
		return lo.Map(envs, func(e *envmodel.Environment, _ int) string { return e.Name })
	}
	countRecords := func() int64 {
		n, err := store.Of(db, appmodeldeploy.RecordMeta).Count(ctx, store.Where("appID", app.ID))
		Expect(err).NotTo(HaveOccurred())
		return n
	}

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		deployer = &fakeDeployer{errs: map[string]error{}}
		diApp := fxtest.New(
			GinkgoT(),
			env.FxModule,
			store.FxModule,
			fx.Supply(fx.Annotate(deployer, fx.As(new(crossenv.Deployer)))),
			fx.Provide(crossenv.NewService),
			fx.Populate(&db, &envSvc, &svc),
		)
		diApp.RequireStart()
		DeferCleanup(diApp.RequireStop)

		app = dbfactory.Application(ctx, testutil.NewStore(GinkgoT(), bkmsapp.AppMeta))

		mockey.Mock(perm.NewManager).Return(&perm.StubAllowAnyManager{}).Build()
		DeferCleanup(mockey.UnPatchAll)
	})

	It("reports every env deployable for a full update without dispatching or writing records", func() {
		envs := []*envmodel.Environment{newEnv(), newEnv(), newEnv()}
		newRecord(envs[1], nil)
		before := countRecords()

		results := svc.Check(ctx, app, crossenv.UpdateModeFull, namesOf(envs...))

		Expect(results).To(Equal(lo.Map(envs, func(e *envmodel.Environment, _ int) crossenv.CheckResult {
			return crossenv.CheckResult{EnvName: e.Name}
		})))
		Expect(countRecords()).To(Equal(before))
		Expect(deployer.calls).To(BeEmpty())
	})

	It("returns the image tag each env keeps for a config-only update", func() {
		env1, env2, neverDeployed, rolledBack := newEnv(), newEnv(), newEnv(), newEnv()
		newRecord(env1, &dbfactory.AppModelDeployRecordOpts{ImageTag: "v1"})
		newRecord(env2, &dbfactory.AppModelDeployRecordOpts{ImageTag: "mirrors.example.com:5000/app:v2"})
		newRecord(rolledBack, &dbfactory.AppModelDeployRecordOpts{Status: appmodeldeploy.StatusRolledBack})

		results := svc.Check(ctx, app, crossenv.UpdateModeConfig, namesOf(env1, env2, neverDeployed, rolledBack))

		Expect(results[0]).To(Equal(crossenv.CheckResult{EnvName: env1.Name, ImageTag: "v1"}))
		Expect(results[1]).To(Equal(crossenv.CheckResult{EnvName: env2.Name, ImageTag: "v2"}))
		Expect(results[2].ImageTag).To(BeEmpty())
		Expect(results[2].Err).To(MatchError(appmodeldeploy.ErrEnvNotDeployed))
		Expect(results[3].Err).To(MatchError(crossenv.ErrEnvRolledBack))
	})

	It("rejects envs that can not be restarted in place for an image-only update", func() {
		okEnv, deployment, neverDeployed := newEnv(), newEnv(), newEnv()
		fedEnv := dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{
			WorkspaceID: app.WorkspaceID,
			Cluster: &envmodel.BizCluster{
				ClusterID: "BCS-K8S-FED", Namespace: "ns-" + stringx.Random(6), IsFederation: true,
			},
		})
		newRecord(okEnv, &dbfactory.AppModelDeployRecordOpts{WorkloadKind: k8skind.GameDeploy})
		newRecord(fedEnv, &dbfactory.AppModelDeployRecordOpts{WorkloadKind: k8skind.GameDeploy})
		newRecord(deployment, &dbfactory.AppModelDeployRecordOpts{WorkloadKind: k8skind.Deploy})

		results := svc.Check(ctx, app, crossenv.UpdateModeImage, namesOf(okEnv, fedEnv, deployment, neverDeployed))

		Expect(results[0]).To(Equal(crossenv.CheckResult{EnvName: okEnv.Name}))
		Expect(results[1].Err).To(MatchError(crossenv.ErrInplaceNotSupportedOnFederation))
		Expect(results[2].Err).To(MatchError(appmodeldeploy.ErrWorkloadNotSupportInplace))
		Expect(results[3].Err).To(MatchError(appmodeldeploy.ErrEnvNotDeployed))
		Expect(deployer.instancesCalls).To(BeEmpty())
	})

	DescribeTable("rejects envs being uninstalled or in batch release for every update mode",
		func(mode crossenv.UpdateMode) {
			uninstalling, batchEnv := newEnv(), newEnv()
			newRecord(uninstalling, &dbfactory.AppModelDeployRecordOpts{Status: appmodeldeploy.StatusUninstalling})
			Expect(store.Of(db, appmodeldeploy.RecordMeta).Create(ctx, &appmodeldeploy.Record{
				WorkspaceID: app.WorkspaceID,
				AppID:       app.ID,
				EnvName:     batchEnv.Name,
				Status:      appmodeldeploy.StatusDeploying,
				ReleaseMode: appmodeldeploy.ReleaseModeCanary,
			})).To(Succeed())

			results := svc.Check(ctx, app, mode, namesOf(uninstalling, batchEnv))

			Expect(results[0].Err).To(MatchError(crossenv.ErrEnvUninstalling))
			Expect(results[1].Err).To(MatchError(batchrelease.ErrBatchReleaseInProgress))
		},
		Entry("full", crossenv.UpdateModeFull),
		Entry("config", crossenv.UpdateModeConfig),
		Entry("image", crossenv.UpdateModeImage),
	)

	It("rejects missing envs and envs the user has no permission to deploy", func() {
		allowed, denied := newEnv(), newEnv()
		mockey.Mock((*perm.StubAllowAnyManager).HasDeployAppToEnvPerm).To(
			func(_ *perm.StubAllowAnyManager, _ context.Context, _, _, _, envID string) error {
				return lo.Ternary(envID == denied.ID.Hex(), errors.New("iam denied"), nil)
			},
		).Build()

		results := svc.Check(ctx, app, crossenv.UpdateModeFull, []string{allowed.Name, denied.Name, "missing"})

		Expect(results[0].Err).NotTo(HaveOccurred())
		Expect(results[1].Err).To(MatchError(crossenv.ErrNoDeployEnvPerm))
		Expect(results[2].EnvName).To(Equal("missing"))
		Expect(results[2].Err).To(MatchError(envmodel.ErrEnvNotFound))
	})

	It("returns the same error as Deploy for an env that is not deployable", func() {
		e := newEnv()
		newRecord(e, &dbfactory.AppModelDeployRecordOpts{WorkloadKind: k8skind.Deploy})

		checked := svc.Check(ctx, app, crossenv.UpdateModeImage, namesOf(e))
		deployed := svc.Deploy(ctx, app, crossenv.UpdateModeImage, "v2", []crossenv.Target{{EnvName: e.Name}})

		Expect(checked[0].Err).To(MatchError(appmodeldeploy.ErrWorkloadNotSupportInplace))
		Expect(deployed[0].Err).To(MatchError(checked[0].Err.Error()))
	})

	It("recovers a panic in one env without affecting the others", func() {
		okEnv, panicEnv := newEnv(), newEnv()
		mockey.Mock((*perm.StubAllowAnyManager).HasDeployAppToEnvPerm).To(
			func(_ *perm.StubAllowAnyManager, _ context.Context, _, _, _, envID string) error {
				if envID == panicEnv.ID.Hex() {
					panic("boom")
				}
				return nil
			},
		).Build()

		results := svc.Check(ctx, app, crossenv.UpdateModeFull, namesOf(okEnv, panicEnv))

		Expect(results[0].Err).NotTo(HaveOccurred())
		Expect(results[1].EnvName).To(Equal(panicEnv.Name))
		Expect(results[1].Err).To(MatchError(ContainSubstring("panic: boom")))
	})
})
