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
	"sync"
	"sync/atomic"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	"github.com/hibiken/asynq"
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
	appmodeldeploysvc "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel/service"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/crossenv"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// fakeDeployer 替代会访问集群的部署服务，记录调用参数与同时下发的环境数
type fakeDeployer struct {
	mu             sync.Mutex
	calls          []appmodeldeploysvc.DeployParams
	instancesCalls []appmodeldeploysvc.InstancesUpdateParams
	// errs 按环境名称返回的下发错误
	errs map[string]error
	// panicEnv 下发时 panic 的环境
	panicEnv string
	delay    time.Duration

	inflight    atomic.Int32
	maxInflight atomic.Int32
}

func (d *fakeDeployer) Deploy(
	_ context.Context, _ *bkmsapp.Application, params appmodeldeploysvc.DeployParams,
) (string, error) {
	n := d.inflight.Add(1)
	defer d.inflight.Add(-1)
	for {
		peak := d.maxInflight.Load()
		if n <= peak || d.maxInflight.CompareAndSwap(peak, n) {
			break
		}
	}
	time.Sleep(d.delay)

	d.mu.Lock()
	d.calls = append(d.calls, params)
	d.mu.Unlock()
	if params.EnvName == d.panicEnv {
		panic("boom")
	}
	if err := d.errs[params.EnvName]; err != nil {
		return "", err
	}
	return "deploy-" + params.EnvName, nil
}

func (d *fakeDeployer) UpdateAllInstances(
	_ context.Context, _ *bkmsapp.Application, params appmodeldeploysvc.InstancesUpdateParams,
) (string, error) {
	d.mu.Lock()
	d.instancesCalls = append(d.instancesCalls, params)
	d.mu.Unlock()
	if err := d.errs[params.EnvName]; err != nil {
		return "", err
	}
	return "update-" + params.EnvName, nil
}

func (d *fakeDeployer) callOf(envName string) (appmodeldeploysvc.DeployParams, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return lo.Find(d.calls, func(p appmodeldeploysvc.DeployParams) bool { return p.EnvName == envName })
}

func (d *fakeDeployer) instancesCallOf(envName string) (appmodeldeploysvc.InstancesUpdateParams, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return lo.Find(d.instancesCalls, func(p appmodeldeploysvc.InstancesUpdateParams) bool {
		return p.EnvName == envName
	})
}

var _ = Describe("Service Deploy", func() {
	var (
		ctx      context.Context
		db       *mongo.Database
		envSvc   *env.EnvService
		svc      *crossenv.Service
		deployer *fakeDeployer
		app      *bkmsapp.Application

		enqueueCount atomic.Int32
		enqueueErr   error
	)

	newEnv := func() *envmodel.Environment {
		return dbfactory.Env(ctx, envSvc, app.WorkspaceID)
	}
	newRecord := func(e *envmodel.Environment, opts *dbfactory.AppModelDeployRecordOpts) {
		dbfactory.AppModelDeployRecord(ctx, db, app, e, opts)
	}
	targetsOf := func(envs ...*envmodel.Environment) []crossenv.Target {
		return lo.Map(envs, func(e *envmodel.Environment, _ int) crossenv.Target {
			return crossenv.Target{EnvName: e.Name}
		})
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

		enqueueCount.Store(0)
		enqueueErr = nil
		mockey.Mock(perm.NewManager).Return(&perm.StubAllowAnyManager{}).Build()
		mockey.Mock(taskq.Enqueue).To(func(context.Context, *taskq.Task, ...asynq.Option) error {
			enqueueCount.Add(1)
			return enqueueErr
		}).Build()
		DeferCleanup(mockey.UnPatchAll)
	})

	Context("when updating both image and config", func() {
		It("deploys every env with the requested image tag and enqueues polling", func() {
			envs := []*envmodel.Environment{newEnv(), newEnv(), newEnv()}
			newRecord(envs[1], &dbfactory.AppModelDeployRecordOpts{Status: appmodeldeploy.StatusDeploying})
			targets := targetsOf(envs...)
			targets[0].Replicas = lo.ToPtr(int32(3))

			results := svc.Deploy(ctx, app, crossenv.UpdateModeFull, "v2", targets)

			Expect(results).To(Equal(lo.Map(envs, func(e *envmodel.Environment, _ int) crossenv.Result {
				return crossenv.Result{EnvName: e.Name, DeployID: "deploy-" + e.Name, ImageTag: "v2"}
			})))
			Expect(enqueueCount.Load()).To(Equal(int32(3)))
			params, ok := deployer.callOf(envs[0].Name)
			Expect(ok).To(BeTrue())
			Expect(params).To(Equal(appmodeldeploysvc.DeployParams{
				EnvName:      envs[0].Name,
				ImageTag:     "v2",
				Replicas:     lo.ToPtr(int32(3)),
				DeploySource: appmodeldeploy.DeploySourceCrossEnvDeploy,
			}))
			// 未传副本数时保持当前副本数
			params, _ = deployer.callOf(envs[2].Name)
			Expect(params.Replicas).To(BeNil())
		})

		It("deploys a feature env owned by the app like a normal env", func() {
			sourceEnv := newEnv()
			featEnv := dbfactory.FeatEnv(ctx, envSvc, app, sourceEnv)
			var checkedAppID, checkedEnvType, checkedEnvID string
			mockey.Mock((*perm.StubAllowAnyManager).HasDeployAppToEnvPerm).To(
				func(_ *perm.StubAllowAnyManager, _ context.Context, _, appID, envType, envID string) error {
					checkedAppID, checkedEnvType, checkedEnvID = appID, envType, envID
					return nil
				},
			).Build()

			results := svc.Deploy(ctx, app, crossenv.UpdateModeFull, "v2", targetsOf(featEnv))

			Expect(results).To(Equal([]crossenv.Result{
				{EnvName: featEnv.Name, DeployID: "deploy-" + featEnv.Name, ImageTag: "v2"},
			}))
			Expect(checkedAppID).To(Equal(app.ID))
			Expect(checkedEnvType).To(Equal(sourceEnv.Type))
			Expect(checkedEnvID).To(Equal(sourceEnv.ID.Hex()))
		})

		It("fails only the env whose batch release is in progress", func() {
			okEnv, batchEnv := newEnv(), newEnv()
			Expect(store.Of(db, appmodeldeploy.RecordMeta).Create(ctx, &appmodeldeploy.Record{
				WorkspaceID: app.WorkspaceID,
				AppID:       app.ID,
				EnvName:     batchEnv.Name,
				Status:      appmodeldeploy.StatusDeploying,
				ReleaseMode: appmodeldeploy.ReleaseModeCanary,
			})).To(Succeed())

			results := svc.Deploy(ctx, app, crossenv.UpdateModeFull, "v2", targetsOf(okEnv, batchEnv))

			Expect(results[0].Err).NotTo(HaveOccurred())
			Expect(results[1].Err).To(MatchError(batchrelease.ErrBatchReleaseInProgress))
			Expect(results[1].DeployID).To(BeEmpty())
			_, called := deployer.callOf(batchEnv.Name)
			Expect(called).To(BeFalse())
		})

		It("fails the env that is being uninstalled", func() {
			e := newEnv()
			newRecord(e, &dbfactory.AppModelDeployRecordOpts{Status: appmodeldeploy.StatusUninstalling})

			results := svc.Deploy(ctx, app, crossenv.UpdateModeFull, "v2", targetsOf(e))

			Expect(results[0].Err).To(MatchError(crossenv.ErrEnvUninstalling))
		})
	})

	Context("when updating config only", func() {
		It("redeploys each env with the image tag of its latest deploy record", func() {
			env1, env2, env3 := newEnv(), newEnv(), newEnv()
			newRecord(env1, &dbfactory.AppModelDeployRecordOpts{ImageTag: "v1"})
			newRecord(env2, &dbfactory.AppModelDeployRecordOpts{ImageTag: "mirrors.example.com:5000/app:v2"})
			// 失败的部署允许重新下发
			newRecord(env3, &dbfactory.AppModelDeployRecordOpts{ImageTag: "v3", Status: appmodeldeploy.StatusFailed})

			results := svc.Deploy(ctx, app, crossenv.UpdateModeConfig, "ignored", targetsOf(env1, env2, env3))

			Expect(lo.Map(results, func(r crossenv.Result, _ int) string { return r.ImageTag })).
				To(Equal([]string{"v1", "v2", "v3"}))
			Expect(lo.EveryBy(results, func(r crossenv.Result) bool { return r.Err == nil })).To(BeTrue())
			params, _ := deployer.callOf(env2.Name)
			Expect(params.ImageTag).To(Equal("v2"))
			Expect(params.ConfigOnly).To(BeTrue())
		})

		It("fails envs that have not been deployed", func() {
			neverDeployed, uninstalled := newEnv(), newEnv()
			newRecord(uninstalled, &dbfactory.AppModelDeployRecordOpts{Status: appmodeldeploy.StatusUninstalled})

			results := svc.Deploy(ctx, app, crossenv.UpdateModeConfig, "", targetsOf(neverDeployed, uninstalled))

			Expect(results[0].Err).To(MatchError(appmodeldeploy.ErrEnvNotDeployed))
			Expect(results[1].Err).To(MatchError(appmodeldeploy.ErrEnvNotDeployed))
			Expect(deployer.calls).To(BeEmpty())
		})

		It("fails envs whose batch release has been rolled back instead of redeploying the rolled back image", func() {
			e := newEnv()
			newRecord(e, &dbfactory.AppModelDeployRecordOpts{ImageTag: "v2", Status: appmodeldeploy.StatusRolledBack})

			results := svc.Deploy(ctx, app, crossenv.UpdateModeConfig, "", targetsOf(e))

			Expect(results[0].Err).To(MatchError(crossenv.ErrEnvRolledBack))
			Expect(deployer.calls).To(BeEmpty())
		})
	})

	Context("when an env fails validation", func() {
		It("fails an env that does not exist", func() {
			results := svc.Deploy(ctx, app, crossenv.UpdateModeFull, "v2", []crossenv.Target{{EnvName: "missing"}})

			Expect(results[0].EnvName).To(Equal("missing"))
			Expect(results[0].Err).To(MatchError(envmodel.ErrEnvNotFound))
		})

		It("fails an env the user has no permission to deploy", func() {
			allowed, denied := newEnv(), newEnv()
			mockey.Mock((*perm.StubAllowAnyManager).HasDeployAppToEnvPerm).To(
				func(_ *perm.StubAllowAnyManager, _ context.Context, _, _, _, envID string) error {
					return lo.Ternary(envID == denied.ID.Hex(), errors.New("iam denied"), nil)
				},
			).Build()

			results := svc.Deploy(ctx, app, crossenv.UpdateModeFull, "v2", targetsOf(allowed, denied))

			Expect(results[0].Err).NotTo(HaveOccurred())
			Expect(results[1].Err).To(MatchError(crossenv.ErrNoDeployEnvPerm))
			Expect(results[1].Err).To(MatchError(ContainSubstring("iam denied")))
			_, called := deployer.callOf(denied.Name)
			Expect(called).To(BeFalse())
		})

		It("fails an env outside the app's visible environments", func() {
			visible, invisible := newEnv(), newEnv()
			app.VisibleEnvNames = []string{visible.Name}

			results := svc.Deploy(ctx, app, crossenv.UpdateModeFull, "v2", targetsOf(visible, invisible))

			Expect(results[0].Err).NotTo(HaveOccurred())
			Expect(results[1].Err).To(MatchError(ContainSubstring("not in the app's visible environments")))
		})
	})

	Context("when dispatching fails", func() {
		It("wraps deploy service errors with the target env", func() {
			e := newEnv()
			deployer.errs[e.Name] = errors.New("cluster unavailable")

			results := svc.Deploy(ctx, app, crossenv.UpdateModeFull, "v2", targetsOf(e))

			var deployErr *crossenv.DeployError
			Expect(errors.As(results[0].Err, &deployErr)).To(BeTrue())
			Expect(deployErr.Env.Name).To(Equal(e.Name))
			Expect(deployErr.Err).To(MatchError("cluster unavailable"))
			Expect(enqueueCount.Load()).To(BeZero())
		})

		It("fails the env when enqueueing the polling task fails", func() {
			e := newEnv()
			enqueueErr = errors.New("redis down")

			results := svc.Deploy(ctx, app, crossenv.UpdateModeFull, "v2", targetsOf(e))

			Expect(results[0].Err).To(MatchError(ContainSubstring("redis down")))
			Expect(results[0].DeployID).To(BeEmpty())
		})

		It("recovers a panic in one env without affecting the others", func() {
			okEnv, panicEnv := newEnv(), newEnv()
			deployer.panicEnv = panicEnv.Name

			results := svc.Deploy(ctx, app, crossenv.UpdateModeFull, "v2", targetsOf(okEnv, panicEnv))

			Expect(results[0].Err).NotTo(HaveOccurred())
			Expect(results[1].Err).To(MatchError(ContainSubstring("panic: boom")))
		})
	})

	Context("when updating image only", func() {
		gameDeploy := &dbfactory.AppModelDeployRecordOpts{WorkloadKind: k8skind.GameDeploy}

		It("updates all instances in place and enqueues polling, ignoring replicas", func() {
			env1, env2 := newEnv(), newEnv()
			newRecord(env1, gameDeploy)
			newRecord(env2, gameDeploy)
			targets := targetsOf(env1, env2)
			targets[0].Replicas = lo.ToPtr(int32(3))

			results := svc.Deploy(ctx, app, crossenv.UpdateModeImage, "v2", targets)

			Expect(results).To(Equal([]crossenv.Result{
				{EnvName: env1.Name, DeployID: "update-" + env1.Name, ImageTag: "v2"},
				{EnvName: env2.Name, DeployID: "update-" + env2.Name, ImageTag: "v2"},
			}))
			Expect(enqueueCount.Load()).To(Equal(int32(2)))
			params, ok := deployer.instancesCallOf(env1.Name)
			Expect(ok).To(BeTrue())
			Expect(params).To(Equal(appmodeldeploysvc.InstancesUpdateParams{
				EnvName:        env1.Name,
				ImageTag:       "v2",
				UpdateStrategy: "InplaceUpdate",
				DeploySource:   appmodeldeploy.DeploySourceCrossEnvDeploy,
			}))
			// 不走重新部署
			Expect(deployer.calls).To(BeEmpty())
		})

		It("fails only the env on a federation cluster", func() {
			okEnv := newEnv()
			fedEnv := dbfactory.EnvWithOpts(ctx, envSvc, &dbfactory.EnvOpts{
				WorkspaceID: app.WorkspaceID,
				Cluster: &envmodel.BizCluster{
					ClusterID: "BCS-K8S-FED", Namespace: "ns-" + stringx.Random(6), IsFederation: true,
				},
			})
			newRecord(okEnv, gameDeploy)
			newRecord(fedEnv, gameDeploy)

			results := svc.Deploy(ctx, app, crossenv.UpdateModeImage, "v2", targetsOf(okEnv, fedEnv))

			Expect(results[0].Err).NotTo(HaveOccurred())
			Expect(results[1].Err).To(MatchError(crossenv.ErrInplaceNotSupportedOnFederation))
			Expect(results[1].DeployID).To(BeEmpty())
			_, called := deployer.instancesCallOf(fedEnv.Name)
			Expect(called).To(BeFalse())
		})

		It("fails the env that has never been deployed without calling the deploy service", func() {
			e := newEnv()

			results := svc.Deploy(ctx, app, crossenv.UpdateModeImage, "v2", targetsOf(e))

			Expect(results[0].Err).To(MatchError(appmodeldeploy.ErrEnvNotDeployed))
			Expect(deployer.instancesCalls).To(BeEmpty())
		})

		It("fails the env whose instances can not be updated in place without calling the deploy service", func() {
			notDeployed, deployment := newEnv(), newEnv()
			newRecord(notDeployed, &dbfactory.AppModelDeployRecordOpts{
				Status: appmodeldeploy.StatusFailed, WorkloadKind: k8skind.GameDeploy,
			})
			newRecord(deployment, &dbfactory.AppModelDeployRecordOpts{WorkloadKind: k8skind.Deploy})

			results := svc.Deploy(ctx, app, crossenv.UpdateModeImage, "v2", targetsOf(notDeployed, deployment))

			Expect(results[0].Err).To(MatchError(appmodeldeploy.ErrEnvNotDeployed))
			Expect(results[1].Err).To(MatchError(appmodeldeploy.ErrWorkloadNotSupportInplace))
			Expect(deployer.instancesCalls).To(BeEmpty())
			Expect(enqueueCount.Load()).To(BeZero())
		})

		It("returns errors of the deploy service without treating them as redeploy errors", func() {
			e := newEnv()
			newRecord(e, gameDeploy)
			// 校验与下发之间状态变化时，部署服务按下发时的最新记录再次拒绝
			deployer.errs[e.Name] = errors.Wrap(appmodeldeploy.ErrEnvNotDeployed, "status is deploying")

			results := svc.Deploy(ctx, app, crossenv.UpdateModeImage, "v2", targetsOf(e))

			Expect(results[0].Err).To(MatchError(appmodeldeploy.ErrEnvNotDeployed))
			var deployErr *crossenv.DeployError
			Expect(errors.As(results[0].Err, &deployErr)).To(BeFalse())
			Expect(enqueueCount.Load()).To(BeZero())
		})
	})

	It("deploys at most 5 envs at the same time", func() {
		envs := lo.Times(10, func(int) *envmodel.Environment { return newEnv() })
		deployer.delay = 100 * time.Millisecond

		results := svc.Deploy(ctx, app, crossenv.UpdateModeFull, "v2", targetsOf(envs...))

		Expect(lo.CountBy(results, func(r crossenv.Result) bool { return r.Err == nil })).To(Equal(10))
		Expect(deployer.maxInflight.Load()).To(Equal(int32(5)))
	})
})
