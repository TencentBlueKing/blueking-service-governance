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

package appmodel

import (
	"context"
	"slices"
	"time"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/mongo"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/releasestrategy"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/hostport"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/workload"
)

var (
	// ErrEnvNotDeployed 环境没有可沿用的部署（无部署记录、已卸载或最新记录状态不满足），
	// 不支持仅更新配置、原地更新实例等基于当前部署的操作
	ErrEnvNotDeployed = errors.New("app is not deployed in the environment")
	// ErrWorkloadNotSupportInplace 主工作负载类型不支持原地更新实例
	ErrWorkloadNotSupportInplace = errors.New("workload does not support inplace update")
	// ErrImageRepoChanged 实例更新只替换 Tag，仓库或凭证变化须先通过完整部署同步拉取配置
	ErrImageRepoChanged = errors.New("image repository or credentials changed")
	// ErrCurrentImageChanged 仅更新配置时不能替换实际运行的镜像
	ErrCurrentImageChanged = errors.New("current workload image differs from deployment target")
)

// Deployer appmodel 应用部署器
type Deployer struct {
	builderService          *workload.BuilderService
	db                      *mongo.Database
	polarisEnvStateManager  *polaris.PolarisEnvStateManager
	hostPortEnvStateManager *hostport.EnvStateManager

	app *bkmsapp.Application

	podManager *podManager
	// clusterConfigs 本次操作内的集群配置缓存，与 podManager 共用
	clusterConfigs *cluster.ConfigCache
}

// NewDeployer 创建 appmodel 应用部署器
func NewDeployer(
	builderService *workload.BuilderService,
	db *mongo.Database,
	polarisEnvStateManager *polaris.PolarisEnvStateManager,
	hostPortEnvStateManager *hostport.EnvStateManager,
	app *bkmsapp.Application,
) *Deployer {
	configs := &cluster.ConfigCache{}
	return &Deployer{
		builderService:          builderService,
		db:                      db,
		polarisEnvStateManager:  polarisEnvStateManager,
		hostPortEnvStateManager: hostPortEnvStateManager,
		app:                     app,
		podManager:              &podManager{workspaceID: app.WorkspaceID, clusterConfigs: configs},
		clusterConfigs:          configs,
	}
}

// clusterConfig 按应用所属工作空间获取集群连接配置
func (d *Deployer) clusterConfig(ctx context.Context, clusterID string) (*cluster.Config, error) {
	cfg, err := d.clusterConfigs.Get(ctx, d.app.WorkspaceID, clusterID)
	if err != nil {
		return nil, errors.Wrap(err, "build cluster config")
	}
	return cfg, nil
}

// Deploy 执行部署操作，返回部署 ID，执行错误。
// strategy 不为 nil 时按发布策略分批更新（下发 Rollout CR），为 nil 时一次更新全部实例（先清理遗留的 Rollout）。
// 上一次分批发布未结束（发布中、回滚后）时，分批更新只能沿用它的批次，否则返回 ErrStrategyChangeNotAllowed。
// requestedReplicas 为 nil 时保持当前副本数；实际下发的副本数见 resolveReplicas，不一定等于 requestedReplicas。
// recordExtras 原样写入部署记录的 Extras
func (d *Deployer) Deploy(
	ctx context.Context,
	image DeployImage,
	appModel *appmodel.AppModel,
	env *bkmsenv.Environment,
	trafficLaneName, updateStrategy string,
	requestedReplicas *int32,
	recordExtras map[string]string,
	strategy *releasestrategy.ReleaseStrategy,
) (deployID string, retErr error) {
	if err := d.checkCurrentImage(ctx, image, env, trafficLaneName); err != nil {
		return "", errors.Wrapf(err, "check current image for app %s in env %s", d.app.ID, env.Name)
	}

	replicas, err := d.resolveReplicas(ctx, env, trafficLaneName, requestedReplicas)
	if err != nil {
		return "", errors.Wrap(err, "resolve replicas")
	}

	buildResult, err := d.buildWorkload(ctx, image, appModel, env, trafficLaneName, updateStrategy, replicas)
	if err != nil {
		return "", errors.Wrapf(err, "build workload for app %s", d.app.ID)
	}

	rollout, err := d.prepareRollout(ctx, env, buildResult, strategy)
	if err != nil {
		return "", errors.Wrapf(err, "prepare rollout for app %s in env %s", d.app.ID, env.Name)
	}

	// 找出之前部署中下发、本次不再需要的资源；以已有的部署记录为准，必须在创建本次部署记录之前计算
	extraObjs := buildResult.ExtraObjects
	resourceKeys := d.buildResourceKeys(buildResult.WorkloadKind, buildResult.Name(), extraObjs)
	expiredResources, err := d.getExpiredResources(ctx, env.Name, trafficLaneName, resourceKeys)
	if err != nil {
		return "", errors.Wrap(err, "get expired resources")
	}
	deployID, err = d.createDeployRecord(
		ctx, env, trafficLaneName, image, updateStrategy,
		replicas, recordExtras, buildResult, resourceKeys, strategy,
	)
	if err != nil {
		return "", errors.Wrap(err, "create deploy record")
	}
	// 部署记录已创建，后续步骤失败时将记录标记为 failed
	createdDeployID := deployID
	defer func() {
		if retErr != nil {
			d.markRecordFailed(ctx, createdDeployID, retErr)
		}
	}()
	// 登记须晚于创建部署记录（环境中登记的应用都有部署记录），早于下发资源（集群中有应用资源时环境不能被删除）
	if err = bkmsenv.AddApp(ctx, d.db, env.ID, d.app.ID); err != nil {
		return "", errors.Wrap(err, "track app in env")
	}
	if err = d.applyResources(ctx, image, env, deployID, buildResult, rollout); err != nil {
		return "", errors.Wrapf(err, "apply resources for deployment %s", deployID)
	}
	// 持久化已下发资源清单；异步执行，不能随请求结束而取消
	go saveResourceSnapshots(
		context.WithoutCancel(ctx), d.db, appModel.AppID, deployID,
		buildResult.MainWorkload, rollout.SnapshotObjects(extraObjs), buildResult.SensitiveEnvVarValues,
	)
	// 删除之前部署中下发的，现在已经不再需要的资源
	clusterID, namespace := env.Cluster.ClusterID, env.Cluster.Namespace
	if err = d.deleteDeployedResources(ctx, clusterID, namespace, expiredResources); err != nil {
		return "", errors.Wrap(err, "delete expired resources")
	}
	// 更新应用模型部署组件
	if err = appmodel.UpdateAppModel(ctx, d.db, appModel); err != nil {
		return "", errors.Wrap(err, "update app model")
	}
	d.reconcileEnvStates(ctx, env, buildResult)
	return deployID, nil
}

// prepareRollout 在创建部署记录前校验工作负载是否支持本次发布方式、资源归属和发布策略
func (d *Deployer) prepareRollout(
	ctx context.Context,
	env *bkmsenv.Environment,
	buildResult *workload.BuildResult,
	strategy *releasestrategy.ReleaseStrategy,
) (*workloadRollout, error) {
	cfg, err := d.clusterConfig(ctx, env.Cluster.ClusterID)
	if err != nil {
		return nil, errors.Wrapf(err, "get config for cluster %s", env.Cluster.ClusterID)
	}

	rollout, err := newWorkloadRollout(
		cfg, env.Cluster.Namespace, buildResult.WorkloadKind, buildResult.Name(), strategy,
	)
	if err != nil {
		return nil, errors.Wrapf(err, "create rollout for workload %s", buildResult.Name())
	}

	// 先核对资源归属，再用同名 Rollout 判断上次未结束的发布是否允许本次策略
	if err = d.claimOwnership(ctx, env, buildResult, rollout); err != nil {
		return nil, errors.Wrap(err, "claim ownership of objects")
	}

	if err = rollout.CheckStrategy(ctx); err != nil {
		return nil, errors.Wrap(err, "check release strategy")
	}

	return rollout, nil
}

// reconcileEnvStates 部署完成后调谐北极星、HostPort 的环境状态：部署已带上最新 PolarisConfig，
// 记录集群中的关键字段并清理已离开 scope 的环境信息。失败只打日志，不影响部署结果
func (d *Deployer) reconcileEnvStates(
	ctx context.Context, env *bkmsenv.Environment, buildResult *workload.BuildResult,
) {
	if err := d.polarisEnvStateManager.ReconcileAfterDeploy(ctx, d.app, env); err != nil {
		log.Errorf(ctx, "reconcile polaris config after deploy failed, app=%s env=%s: %v", d.app.ID, env.Name, err)
	}
	if err := d.hostPortEnvStateManager.ReconcileAfterDeploy(
		ctx, d.app, env, buildResult.HostPortAppliedPorts,
	); err != nil {
		log.Errorf(ctx, "reconcile hostport after deploy failed, app=%s env=%s: %v", d.app.ID, env.Name, err)
	}
}

// Uninstall 执行卸载操作，将最新部署的相关资源从集群中删除
func (d *Deployer) Uninstall(ctx context.Context, env *bkmsenv.Environment, trafficLaneName string) error {
	envName := env.Name
	// 获取最新部署记录
	record, err := GetLatestRecord(ctx, d.db, d.app.ID, envName, trafficLaneName)
	if err != nil {
		return errors.Wrap(err, "get latest deploy record")
	}
	// 检查是否为可卸载的状态（部署中/卸载中也可以卸载，适用于出错的情况）。
	if record.Status == StatusUninstalled {
		return errors.Errorf("deploy record status is %s, cannot uninstall", record.Status)
	}

	// 将部署记录状态更新为卸载中
	record.Status = StatusUninstalling
	record.Updater = auth.MustGetUser(ctx).ID
	record.UpdatedAt = time.Now()
	if err = UpdateRecord(ctx, d.db, record); err != nil {
		return errors.Wrap(err, "update deploy record status as uninstalling")
	}
	if err = d.syncBuildAutoDeployStatus(ctx, record); err != nil {
		return errors.Wrap(err, "sync build auto deploy status as uninstalling")
	}

	// 分批发布下发的 Rollout 不在 ResourceKeys 中；最新记录可能是之后的实例更新记录，不能以发布方式判断是否存在
	clusterCfg, err := d.clusterConfig(ctx, record.ClusterID)
	if err != nil {
		return err
	}
	if err = deleteRollout(ctx, clusterCfg, record); err != nil {
		return errors.Wrap(err, "delete rollout")
	}

	// 删除最新部署记录管理的资源，以及最近的部署记录引用过的全部 ConfigMap：
	// 旧版本 Pod 挂载的 ConfigMap 不在最新记录的 ResourceKeys 中，已删除的 ConfigMap 再次删除会被忽略
	records, err := ListRecentRecord(ctx, d.db, d.app.ID, envName, trafficLaneName, recentRecordsLimit)
	if err != nil {
		return errors.Wrap(err, "list recent deploy records")
	}
	if err = d.deleteDeployedResources(
		ctx, record.ClusterID, record.Namespace,
		lo.Uniq(append(slices.Clone(record.ResourceKeys), listRefConfigMaps(records)...)),
	); err != nil {
		return errors.Wrap(err, "delete deploy resource")
	}

	// 将部署记录状态更新为卸载完成
	record.UpdatedAt = time.Now()
	record.Status = StatusUninstalled
	record.EndedAt = time.Now()
	if err = UpdateRecord(ctx, d.db, record); err != nil {
		return errors.Wrap(err, "update deploy record status as uninstalled")
	}
	if err = d.syncBuildAutoDeployStatus(ctx, record); err != nil {
		return errors.Wrap(err, "sync build auto deploy status as uninstalled")
	}
	if err = d.polarisEnvStateManager.ReconcileAfterUninstall(ctx, d.app, envName); err != nil {
		log.Errorf(
			ctx,
			"reconcile polaris env states after uninstall failed, app=%s env=%s: %v",
			d.app.ID,
			envName,
			err,
		)
	}
	if err = d.hostPortEnvStateManager.ReconcileAfterUninstall(ctx, d.app, env); err != nil {
		log.Errorf(
			ctx,
			"reconcile hostport env states after uninstall failed, app=%s env=%s: %v",
			d.app.ID,
			envName,
			err,
		)
	}
	return nil
}
