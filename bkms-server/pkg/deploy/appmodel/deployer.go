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
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"time"

	tkex "github.com/Tencent/bk-bcs/bcs-scenarios/kourse/pkg/apis/tkex/v1alpha1"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"github.com/spf13/cast"
	"go.mongodb.org/mongo-driver/v2/mongo"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/autodeploy"
	build "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/resname"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/ownership"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/releasestrategy"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/secret"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/hostport"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	k8sclient "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/discovery"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/gvr"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
	k8sworkload "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/workload"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/workload"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/workload/defaults"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

// AnnotationKeyDeployID 部署 ID 的 Annotation Key，用于在主工作负载及其 PodTemplate、分批发布的 Rollout 中标记当前部署 ID
const AnnotationKeyDeployID = "bkms.tencent.com/deploy-id"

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

// checkCurrentImage 仅更新配置时要求目标泳道已部署，且主容器镜像与本次目标一致
func (d *Deployer) checkCurrentImage(
	ctx context.Context, image DeployImage, env *bkmsenv.Environment, trafficLaneName string,
) error {
	if !image.keepCurrent {
		return nil
	}

	live, err := d.getLiveWorkload(ctx, env, trafficLaneName)
	if err != nil {
		return errors.Wrap(err, "get live workload")
	}

	if live == nil {
		return ErrEnvNotDeployed
	}

	if !image.matchesWorkload(live) {
		return ErrCurrentImageChanged
	}

	return nil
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

// applyResources 将本次部署的资源下发到集群：ImagePullSecret、额外资源（如 ConfigMap 等）、主工作负载
func (d *Deployer) applyResources(
	ctx context.Context,
	image DeployImage,
	env *bkmsenv.Environment,
	deployID string,
	buildResult *workload.BuildResult,
	rollout *workloadRollout,
) error {
	syncer := secret.NewImagePullSecretSyncer(d.db, env, d.app.ID, image.config)
	// 应用自定义镜像已携带本次的凭证，只有空间仓库需要核对再次查询的结果
	if image.config.Image == nil {
		syncer.ExpectWorkspaceImage(image.repo, image.pullKey)
	}

	if err := syncer.Sync(ctx); err != nil {
		return errors.Wrapf(err, "sync image pull secret for app %s", d.app.ID)
	}
	clusterID, namespace := env.Cluster.ClusterID, env.Cluster.Namespace
	// 额外资源须先于主工作负载下发
	if err := d.upsertExtraObjects(ctx, clusterID, namespace, buildResult.ExtraObjects); err != nil {
		return errors.Wrap(err, "upsert extra objects")
	}
	// 按发布方式处理 Rollout 并下发主工作负载
	return d.applyMainWorkload(ctx, clusterID, namespace, deployID, buildResult, rollout)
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

func (d *Deployer) syncBuildAutoDeployStatus(ctx context.Context, record *Record) error {
	if record == nil {
		return nil
	}
	operator, err := autodeploy.NewOperator(d.db)
	if err != nil {
		return errors.Wrap(err, "init build auto deploy operator")
	}
	patch := autodeploy.StatusPatch{
		Stage:   autodeploy.StageDeploy,
		Status:  string(record.Status),
		Message: record.Message,
	}
	if record.Status.IsStable() {
		endedAt := record.EndedAt
		patch.EndedAt = &endedAt
	}
	err = operator.UpdateStatus(ctx, autodeploy.Locator{
		AppID:    d.app.ID,
		DeployID: record.ID.Hex(),
	}, patch)
	if err != nil && !errors.Is(err, autodeploy.ErrRecordNotFound) {
		return errors.Wrap(err, "update build auto deploy record")
	}
	return nil
}

// UpdateInstances 更新应用实例镜像
//   - 灰度更新：指定部分 Pod 原地更新，不新建部署记录，返回空 deployID
//   - 全量更新：未指定 Pod 或指定了全部运行态 Pod，视为一次部署，新建部署记录并返回 deployID；
//     deploySource 写入新部署记录的 Extras，为空时不写入，按直接部署展示
//
// 最新部署记录不是已部署状态时返回 ErrEnvNotDeployed，主工作负载不支持原地更新时返回 ErrWorkloadNotSupportInplace
func (d *Deployer) UpdateInstances(
	ctx context.Context,
	envName, trafficLaneName, imageTag, updateStrategy, deploySource string,
	podNames []string,
) (deployID string, err error) {
	record, err := GetLatestRecord(ctx, d.db, d.app.ID, envName, trafficLaneName)
	if err != nil {
		return "", errors.Wrap(err, "get latest deploy record")
	}
	if err = d.checkInstancesUpdateEligible(record); err != nil {
		return "", err
	}

	gameDeploy, err := d.getLatestGameDeployment(ctx, record)
	if err != nil {
		return "", errors.Wrap(err, "get latest game deployment")
	}

	// 在清理 Rollout 或调整灰度分区前确认仓库和拉取凭证均未变更
	image, err := d.ResolveImage(ctx, imageTag, false, nil)
	if err != nil {
		return "", errors.Wrapf(err, "prepare instance update for app %s", d.app.ID)
	}
	if !image.canUpdateInstances(record) {
		return "", ErrImageRepoChanged
	}

	patchBuilder := NewGameDeploymentJSONPatchBuilder(gameDeploy)
	imagePatch, err := patchBuilder.BuildMainContainerImagePatch(image.repo, imageTag)
	if err != nil {
		return "", errors.Wrapf(err, "build image patch for game deployment %s", gameDeploy.Name)
	}

	clusterID, namespace := record.ClusterID, record.Namespace
	// 分批发布结束后 Rollout 与标签仍保留在集群中，修改 Pod 模板前不清理会按旧策略再分批一次
	clusterCfg, err := d.clusterConfig(ctx, clusterID)
	if err != nil {
		return "", err
	}
	rollouts := newRolloutManager(clusterCfg)
	if err = rollouts.Cleanup(ctx, namespace, gameDeploy.Name); err != nil {
		return "", errors.Wrap(err, "clean up rollout")
	}

	podNames, workloadPods, err := d.resolveInstancesUpdatePods(ctx, record, clusterID, namespace, podNames)
	if err != nil {
		return "", err
	}
	patches, wantPartition, updateStrategy, err := d.buildInstancesUpdatePatches(
		ctx, record, gameDeploy, imagePatch, clusterID, namespace, imageTag, updateStrategy, podNames, workloadPods,
	)
	if err != nil {
		return "", errors.Wrapf(err, "build instance update patches for game deployment %s", gameDeploy.Name)
	}

	live, err := d.patchWorkload(ctx, clusterID, namespace, gameDeploy.Name, gvr.GameDeploy, patches)
	if err != nil {
		log.Errorf(
			ctx, "patch record %s game deployment %s with patches %+v failed, err: %v",
			record.ID.Hex(), gameDeploy.Name, patches, err,
		)
		return "", errors.Wrap(err, "patch game deployment")
	}
	// patches 中的 partition 可能被尚未同步 Rollout 删除的 webhook 覆盖，需按返回的工作负载纠正。
	// 不以本次是否删除了 Rollout 为条件：删除后的步骤失败时，重试已看不到遗留的 Rollout
	if err = rollouts.RestorePartition(ctx, live, wantPartition); err != nil {
		return "", errors.Wrapf(err, "game deployment %s/%s already patched", namespace, gameDeploy.Name)
	}
	return d.finishInstancesUpdate(
		ctx, record, gameDeploy, imageTag, updateStrategy, deploySource, imagePatch, podNames,
	)
}

// checkInstancesUpdateEligible 校验最新部署记录允许更新实例
func (d *Deployer) checkInstancesUpdateEligible(record *Record) error {
	if record.IsBatchReleasing() {
		return errors.Wrapf(batchrelease.ErrBatchReleaseInProgress, "deploy record %s", record.ID.Hex())
	}
	if record.Status != StatusDeployed {
		return errors.Wrapf(ErrEnvNotDeployed, "deploy record %s status is %s", record.ID.Hex(), record.Status)
	}
	kind, _ := record.MainWorkload()
	driver, err := k8sworkload.GetMain(kind)
	if err != nil {
		return errors.Wrap(err, "get main workload driver")
	}
	if !driver.Capabilities().InplaceUpdate {
		return errors.Wrapf(ErrWorkloadNotSupportInplace, "deploy record %s workload %s", record.ID.Hex(), kind)
	}
	return nil
}

// resolveInstancesUpdatePods 解析待更新的 Pod：指定全部运行态 Pod 时按全量更新处理
func (d *Deployer) resolveInstancesUpdatePods(
	ctx context.Context,
	record *Record,
	clusterID, namespace string,
	podNames []string,
) ([]string, []unstructured.Unstructured, error) {
	if len(podNames) == 0 {
		return nil, nil, nil
	}
	workloadPods, err := d.podManager.ListPods(ctx, clusterID, namespace, record.LabelSelector)
	if err != nil {
		return nil, nil, errors.Wrap(err, "list pods for instances update")
	}
	if d.podManager.coversAllRunningPods(workloadPods, podNames) {
		return nil, workloadPods, nil
	}
	return podNames, workloadPods, nil
}

// buildInstancesUpdatePatches 在已校验的镜像 Patch 上追加更新策略，灰度更新时调低待更新 Pod 的 DeletionCost
func (d *Deployer) buildInstancesUpdatePatches(
	ctx context.Context,
	record *Record,
	gameDeploy *tkex.GameDeployment,
	imagePatch map[string]any,
	clusterID, namespace, imageTag, updateStrategy string,
	podNames []string,
	workloadPods []unstructured.Unstructured,
) (patches []map[string]any, wantPartition int64, strategy string, err error) {
	patchBuilder := NewGameDeploymentJSONPatchBuilder(gameDeploy)
	patches = []map[string]any{imagePatch}
	strategy = updateStrategy

	if len(podNames) > 0 {
		shouldGrayscalePodNames := d.podManager.FilterShouldGrayscalePodNames(workloadPods, podNames, imageTag)
		record.DeletionCost--
		if err = d.podManager.SetPodDeletionCost(
			ctx, clusterID, namespace, shouldGrayscalePodNames, record.DeletionCost,
		); err != nil {
			return nil, 0, "", errors.Wrap(err, "set pod deletion cost")
		}
		// 分区 = 旧版本 Pod 数 - 本次待灰度 Pod 数（灰度进行中时旧版本数需扣除已更新的 Pod）
		var partition int
		if gameDeploy.Status.Canary.Revision != gameDeploy.Status.CurrentRevision {
			partition = int(*gameDeploy.Spec.Replicas-gameDeploy.Status.UpdatedReplicas) - len(shouldGrayscalePodNames)
		} else {
			partition = int(*gameDeploy.Spec.Replicas) - len(shouldGrayscalePodNames)
		}
		partition = max(0, partition)
		wantPartition = int64(partition)
		patches = append(patches, patchBuilder.BuildInplaceUpdatePatch(partition)...)
		return patches, wantPartition, strategy, nil
	}
	if strategy == string(tkex.InPlaceGameDeploymentUpdateStrategyType) {
		patches = append(patches, patchBuilder.BuildInplaceUpdatePatch(0)...)
	} else {
		strategy = string(tkex.RollingGameDeploymentUpdateStrategyType)
		patches = append(patches, patchBuilder.BuildRollingUpdatePatch()...)
	}
	return patches, 0, strategy, nil
}

// finishInstancesUpdate 灰度更新回写 DeletionCost；全量更新创建部署记录并异步复制资源快照
func (d *Deployer) finishInstancesUpdate(
	ctx context.Context,
	record *Record,
	gameDeploy *tkex.GameDeployment,
	imageTag, updateStrategy, deploySource string,
	imagePatch map[string]any,
	podNames []string,
) (string, error) {
	if len(podNames) > 0 {
		record.Updater = auth.MustGetUser(ctx).ID
		record.UpdatedAt = time.Now()
		if err := UpdateRecord(ctx, d.db, record); err != nil {
			return "", errors.Wrap(err, "update deploy record")
		}
		return "", nil
	}

	// Patch 成功后再建记录，避免 Patch 失败留下失败记录阻塞后续更新
	replicas := lo.FromPtrOr(gameDeploy.Spec.Replicas, record.Replicas)
	deployID, err := d.createInstancesUpdateRecord(ctx, record, imageTag, updateStrategy, replicas, deploySource)
	if err != nil {
		// 工作负载已 Patch 但记录未创建，重试同一操作即可恢复
		return "", errors.Wrapf(
			err, "game deployment %s/%s already patched with image tag %s (strategy %s), "+
				"but create instances update deploy record failed",
			record.Namespace, gameDeploy.Name, imageTag, updateStrategy,
		)
	}
	go copyInstancesUpdateResourceSnapshots(
		context.WithoutCancel(ctx),
		d.db,
		d.app.ID,
		record.ID.Hex(),
		deployID,
		ResourceKey{Kind: k8skind.GameDeploy, Name: gameDeploy.Name},
		cast.ToString(imagePatch["value"]),
		updateStrategy,
	)
	return deployID, nil
}

// Scale 对应用实例进行扩缩容操作
func (d *Deployer) Scale(ctx context.Context, envName, trafficLaneName string, replicas int32) error {
	// 获取最新的部署记录
	record, err := GetLatestRecord(ctx, d.db, d.app.ID, envName, trafficLaneName)
	if err != nil {
		return errors.Wrap(err, "get latest deploy record")
	}
	// 分批发布中拒绝扩缩容
	if record.IsBatchReleasing() {
		return errors.Wrapf(batchrelease.ErrBatchReleaseInProgress, "deploy record %s", record.ID.Hex())
	}
	kind, name := record.MainWorkload()
	if name == "" {
		return errors.Errorf("main workload not found in deploy record %s", record.ID.Hex())
	}
	driver, err := k8sworkload.Get(kind)
	if err != nil {
		return errors.Wrap(err, "get workload driver")
	}

	patches := []map[string]any{replicasJSONPatch(replicas)}
	if _, err = d.patchWorkload(ctx, record.ClusterID, record.Namespace, name, driver.GVR(), patches); err != nil {
		log.Errorf(
			ctx, "patch record %s %s %s with patches %+v failed, err: %v",
			record.ID.Hex(), kind, name, patches, err,
		)
		return errors.Wrapf(err, "patch %s", kind)
	}

	// 更新部署记录
	record.Updater = auth.MustGetUser(ctx).ID
	record.UpdatedAt = time.Now()
	record.Replicas = replicas
	if err = UpdateRecord(ctx, d.db, record); err != nil {
		return errors.Wrap(err, "update deploy record replicas")
	}

	// 设置副本数量
	if err = appspec.SetReplicas(ctx, d.db, d.app.ID, envName, replicas); err != nil {
		return errors.Wrap(err, "setting replicas for the env")
	}
	return nil
}

// BatchDeleteInstances 批量删除应用实例（Pod）
// 删除需要分两种情况处理：
// 1. 处于终止状态的 Pod（不受 GameDeployment 管理），直接删除
// 2. 处于运行中的 Pod，添加到 GameDeployment 的 podsToDelete 中，并相应减少副本数量
func (d *Deployer) BatchDeleteInstances(
	ctx context.Context, envName, trafficLaneName string, podNames []string,
) error {
	if len(podNames) == 0 {
		return errors.Errorf("pod names to delete is empty")
	}

	// 获取最新的部署记录
	record, err := GetLatestRecord(ctx, d.db, d.app.ID, envName, trafficLaneName)
	if err != nil {
		return errors.Wrap(err, "get latest deploy record")
	}
	// 分批发布中拒绝删除实例
	if record.IsBatchReleasing() {
		return errors.Wrapf(batchrelease.ErrBatchReleaseInProgress, "deploy record %s", record.ID.Hex())
	}

	// 查询 Pod 状态并分类为终止态和运行态
	terminatedPods, runningPods, err := d.podManager.ClassifyPodsByStatus(
		ctx, record.ClusterID, record.Namespace, podNames, record.LabelSelector,
	)
	if err != nil {
		return errors.Wrap(err, "classify pods by status")
	}

	// 直接删除终止态的 Pod
	if len(terminatedPods) > 0 {
		log.Infof(ctx, "deleting %d terminated pods directly: %v", len(terminatedPods), terminatedPods)
		if err = d.podManager.BatchDeleteTerminatedPods(
			ctx, record.ClusterID, record.Namespace, terminatedPods,
		); err != nil {
			return errors.Wrap(err, "batch delete terminated pods")
		}
	}

	// 如果没有运行态的 Pod 需要删除，直接返回
	if len(runningPods) == 0 {
		log.Infof(ctx, "no running pods to delete, all pods selected are terminated")
		return nil
	}
	kind, _ := record.MainWorkload()
	driver, err := k8sworkload.GetMain(kind)
	if err != nil {
		return errors.Wrap(err, "get main workload driver")
	}
	if !driver.Capabilities().SelectedPodDeletion {
		return errors.Errorf("workload %s does not support deleting selected running pods", kind)
	}

	// 通过 GameDeployment 删除运行态的 Pod
	log.Infof(ctx, "deleting %d running pods via GameDeployment: %v", len(runningPods), runningPods)
	return d.deleteRunningPodsByGameDeployment(ctx, record, runningPods)
}

// deleteRunningPodsByGameDeployment 通过 GameDeployment 删除运行态的 Pod
// 注意：该函数参数中的 podNames 是运行态的 Pod 名称列表，不能包含终止态的 Pod
func (d *Deployer) deleteRunningPodsByGameDeployment(
	ctx context.Context, record *Record, podNames []string,
) error {
	// 获取最新的 GameDeployment
	gameDeploy, err := d.getLatestGameDeployment(ctx, record)
	if err != nil {
		return errors.Wrap(err, "get latest game deployment")
	}

	// 通过计算差值，得出目标的副本数量，该副本数量不得为负数
	newReplicas := max(0, *gameDeploy.Spec.Replicas-int32(len(podNames))) //nolint:gosec // G115: integer overflow
	patchBuilder := NewGameDeploymentJSONPatchBuilder(gameDeploy)
	patches := []map[string]any{
		patchBuilder.BuildReplicasPatch(newReplicas),
		patchBuilder.BuildPodsToDeletePatch(podNames),
	}
	if _, err = d.patchWorkload(
		ctx,
		record.ClusterID,
		record.Namespace,
		gameDeploy.Name,
		gvr.GameDeploy,
		patches,
	); err != nil {
		log.Errorf(
			ctx, "patch record %s game deployment %s with patches %+v failed, err: %v",
			record.ID.Hex(), gameDeploy.Name, patches, err,
		)
		return errors.Wrap(err, "patch game deployment")
	}

	// 更新部署记录
	record.Replicas = newReplicas
	record.Updater = auth.MustGetUser(ctx).ID
	record.UpdatedAt = time.Now()
	if err = UpdateRecord(ctx, d.db, record); err != nil {
		return errors.Wrap(err, "update deploy record replicas")
	}

	// 设置副本数量
	if err = appspec.SetReplicas(ctx, d.db, record.AppID, record.EnvName, newReplicas); err != nil {
		return errors.Wrap(err, "setting replicas for the env")
	}
	return nil
}

// injectDeployID 向主工作负载的资源级与 PodTemplate 级 Annotations 注入 deployID，触发滚动更新。
func (d *Deployer) injectDeployID(result *workload.BuildResult, deployID string) {
	injectDeployIDAnno(result.ObjectMeta(), deployID)
	injectDeployIDAnno(result.TemplateMeta(), deployID)
}

func injectDeployIDAnno(meta *metav1.ObjectMeta, deployID string) {
	if meta.Annotations == nil {
		meta.Annotations = make(map[string]string)
	}
	meta.Annotations[AnnotationKeyDeployID] = deployID
}

// DeployImage 同一次部署的晋级检查、主容器镜像和拉取凭证共用一份来源配置
type DeployImage struct {
	// RepoKey 仅用于镜像快照与晋级检查
	RepoKey     string
	config      *build.AppBuildConfig
	repo        string
	tag         string
	pullKey     string
	keepCurrent bool
}

// ResolveImage 按应用构建配置解析目标镜像，自动部署还需核对构建记录中的产物
func (d *Deployer) ResolveImage(
	ctx context.Context, tag string, keepCurrent bool, buildInfo *BuildAutoDeployInfo,
) (DeployImage, error) {
	cfg, err := build.GetAppBuildConfig(ctx, d.db, d.app.ID)
	if err != nil {
		return DeployImage{}, errors.Wrapf(err, "get build config for app %s", d.app.ID)
	}

	info, err := snapshot.NewService(d.db).ResolveRepoKeyFromConfig(ctx, cfg, d.app)
	if err != nil {
		return DeployImage{}, errors.Wrapf(err, "prepare image %s for app %s", tag, d.app.ID)
	}

	image := DeployImage{
		RepoKey:     info.RepoKey,
		config:      cfg,
		repo:        info.RepoName,
		tag:         tag,
		pullKey:     secret.GeneratePullKey(info.RepoName, info.Username, info.Password),
		keepCurrent: keepCurrent,
	}

	// 构建期间允许编辑来源，但自动部署只能使用该构建记录对应的产物
	if buildInfo != nil && buildInfo.Artifact != image.buildReference() {
		return DeployImage{}, errors.Errorf(
			"image repository changed during build for app %s; automatic deployment stopped", d.app.ID,
		)
	}

	return image, nil
}

func (i DeployImage) buildReference() string {
	return i.repo + ":" + i.tag
}

// matchesWorkload 仅配置更新必须比对目标环境的完整镜像，不能只比较同名 Tag
func (i DeployImage) matchesWorkload(live *k8sworkload.View) bool {
	for _, container := range live.Containers {
		if container.Name == defaults.WorkloadMainContainerName {
			return container.Image == i.buildReference()
		}
	}
	return false
}

func (i DeployImage) canUpdateInstances(record *Record) bool {
	if record.ImagePullKey != "" {
		return record.ImagePullKey == i.pullKey
	}

	// 旧记录没有凭证指纹，应用级私有仓库需先完整部署一次；其他来源仍由 Patch 校验实际仓库
	return i.config.Image == nil || i.config.Image.Username == ""
}

// setupAppModel 工作负载名称沿用应用名，镜像路径则由构建来源决定
func (d *Deployer) setupAppModel(
	image DeployImage,
	appModel *appmodel.AppModel,
	env *bkmsenv.Environment,
	trafficLaneName, updateStrategy string,
) {
	appModel.Workload.Name = resname.ForEnv(env).WithTrafficLane(trafficLaneName).Build(d.app.Name)
	appModel.Workload.Image = image.buildReference()
	appModel.UpdateStrategy.Type = updateStrategy
}

// validateAppModel 校验应用模型
func (d *Deployer) validateAppModel(appModel *appmodel.AppModel) error {
	// 目前 app model 应用必须设置资源配额
	if len(appModel.Workload.Resources) == 0 {
		return errors.New("workload resources unconfigured!")
	}
	return nil
}

// claimOwnership 为本次将下发的额外资源、主工作负载及 Rollout 打归属标签；命名空间与其他环境共用时，
// 先校验集群中同名对象的归属。主工作负载的标签只打在对象 metadata 上，不修改 Pod 模板，避免触发滚动更新。
func (d *Deployer) claimOwnership(
	ctx context.Context,
	env *bkmsenv.Environment,
	buildResult *workload.BuildResult,
	rollout *workloadRollout,
) error {
	owner, err := ownership.ForApp(ctx, d.db, env, d.app.ID)
	if err != nil {
		return err
	}
	if owner.NeedVerify() {
		if err = d.verifyOwnership(ctx, env, owner, buildResult, rollout); err != nil {
			return err
		}
	}

	for idx := range buildResult.ExtraObjects {
		owner.Stamp(&buildResult.ExtraObjects[idx])
	}
	owner.Stamp(buildResult.ObjectMeta())
	if rollout.manifest != nil {
		owner.StampManifest(rollout.manifest)
	}
	return nil
}

// verifyOwnership 逐个查询额外资源、主工作负载及 Rollout 在集群中的同名对象，校验其归属
func (d *Deployer) verifyOwnership(
	ctx context.Context,
	env *bkmsenv.Environment,
	owner ownership.Owner,
	buildResult *workload.BuildResult,
	rollout *workloadRollout,
) error {
	clusterCfg, err := d.clusterConfig(ctx, env.Cluster.ClusterID)
	if err != nil {
		return err
	}
	namespace := env.Cluster.Namespace

	for idx := range buildResult.ExtraObjects {
		obj := &buildResult.ExtraObjects[idx]
		client, err := newExtraObjectClient(clusterCfg, idx, obj)
		if err != nil {
			return err
		}
		if err = owner.Verify(ctx, client, namespace, obj.GetName()); err != nil {
			return errors.Wrapf(err, "verify %s %s", obj.GetKind(), obj.GetName())
		}
	}

	workloadClient := k8sclient.NewWithGVR(clusterCfg, buildResult.GVR())
	if err := owner.Verify(ctx, workloadClient, namespace, buildResult.Name()); err != nil {
		return errors.Wrapf(err, "verify main workload %s", buildResult.Name())
	}

	// Rollout 与主工作负载同名，一次更新全部时也可能删除遗留的 Rollout，因此只要涉及 Rollout 就要校验
	if rollout.manager != nil {
		rolloutClient := k8sclient.NewWithGVR(clusterCfg, batchrelease.GVR)
		if err := owner.Verify(ctx, rolloutClient, namespace, rollout.name); err != nil {
			return errors.Wrapf(err, "verify rollout %s", rollout.name)
		}
	}
	return nil
}

// newExtraObjectClient 按额外资源的 apiVersion、kind 创建 K8s 客户端，idx 用于错误信息
func newExtraObjectClient(
	clusterCfg *cluster.Config, idx int, obj *unstructured.Unstructured,
) (*k8sclient.Client, error) {
	// 资源合法性检查
	apiVersion, kind := obj.GetAPIVersion(), obj.GetKind()
	if apiVersion == "" || kind == "" {
		return nil, errors.Errorf("invalid extra object %d: %s", idx, obj.GetName())
	}
	// 动态获取资源 GVR（preferred version）
	resGVR, err := discovery.GetGroupVersionResource(clusterCfg, kind, apiVersion)
	if err != nil {
		return nil, errors.Wrapf(err, "get GVR for kind %s", kind)
	}
	return k8sclient.NewWithGVR(clusterCfg, *resGVR), nil
}

// upsertExtraObjects 批量更新或创建额外资源（如 ConfigMap、Secret 等）
func (d *Deployer) upsertExtraObjects(
	ctx context.Context,
	clusterID, namespace string,
	extraObjs []unstructured.Unstructured,
) error {
	clusterCfg, err := d.clusterConfig(ctx, clusterID)
	if err != nil {
		return err
	}
	for idx := range extraObjs {
		obj := &extraObjs[idx]
		client, err := newExtraObjectClient(clusterCfg, idx, obj)
		if err != nil {
			return err
		}
		// 创建或更新资源
		if _, err = client.Upsert(ctx, namespace, obj.Object, metav1.PatchOptions{}); err != nil {
			return errors.Wrapf(
				err, "upsert apiVersion %s kind %s resource %s", obj.GetAPIVersion(), obj.GetKind(), obj.GetName(),
			)
		}
	}
	return nil
}

// getGameDeployment 获取最新一次部署的 GameDeployment 资源
func (d *Deployer) getLatestGameDeployment(ctx context.Context, record *Record) (*tkex.GameDeployment, error) {
	// 获取 GameDeployment 资源名称
	var gameDeployName string
	for _, key := range record.ResourceKeys {
		if key.Kind == k8skind.GameDeploy {
			gameDeployName = key.Name
			break
		}
	}
	if gameDeployName == "" {
		return nil, errors.Errorf("game deployment not found in deploy record %s", record.ID.Hex())
	}

	// 获取 GameDeployment 资源
	clusterCfg, err := d.clusterConfig(ctx, record.ClusterID)
	if err != nil {
		return nil, err
	}
	client := k8sclient.NewWithGVR(clusterCfg, gvr.GameDeploy)
	result, err := client.Get(ctx, record.Namespace, gameDeployName, metav1.GetOptions{})
	if err != nil {
		return nil, errors.Wrap(err, "get game deployment")
	}

	// 转换 unstructured 为 tkex.GameDeployment
	var gameDeploy tkex.GameDeployment
	if err = runtime.DefaultUnstructuredConverter.FromUnstructured(result.Object, &gameDeploy); err != nil {
		return nil, errors.Wrap(err, "convert game deployment from unstructured")
	}
	return &gameDeploy, nil
}

// upsertWorkload 更新或创建主工作负载，返回集群中更新后的工作负载（含 admission webhook 的修改）
func (d *Deployer) upsertWorkload(
	ctx context.Context,
	clusterID, namespace string,
	resGVR schema.GroupVersionResource,
	obj any,
) (*unstructured.Unstructured, error) {
	manifest, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
	if err != nil {
		return nil, errors.Wrap(err, "convert workload to unstructured")
	}

	clusterCfg, err := d.clusterConfig(ctx, clusterID)
	if err != nil {
		return nil, err
	}
	client := k8sclient.NewWithGVR(clusterCfg, resGVR)
	live, err := client.Upsert(ctx, namespace, manifest, metav1.PatchOptions{})
	if err != nil {
		return nil, errors.Wrap(err, "upsert workload")
	}
	return live, nil
}

// patchWorkload 通过 patch 的方式更新主工作负载，返回集群中更新后的工作负载（含 admission webhook 的修改）
func (d *Deployer) patchWorkload(
	ctx context.Context,
	clusterID, namespace, name string,
	resGVR schema.GroupVersionResource,
	patches []map[string]any,
) (*unstructured.Unstructured, error) {
	patches = lo.Filter(patches, func(p map[string]any, _ int) bool {
		return len(p) > 0
	})
	patchesByte, err := json.Marshal(patches)
	if err != nil {
		return nil, errors.Wrap(err, "marshal workload patches")
	}
	clusterCfg, err := d.clusterConfig(ctx, clusterID)
	if err != nil {
		return nil, err
	}
	client := k8sclient.NewWithGVR(clusterCfg, resGVR)
	live, err := client.Patch(ctx, namespace, name, types.JSONPatchType, patchesByte, metav1.PatchOptions{})
	if err != nil {
		return nil, errors.Wrap(err, "patch workload")
	}
	return live, nil
}

// buildResourceKeys 构建资源引用信息（用于后续资源管理和追踪）。
// workloadKind / workloadName 是主工作负载的 Kind 与名称。
func (d *Deployer) buildResourceKeys(
	workloadKind, workloadName string,
	extraObjs []unstructured.Unstructured,
) ResourceKeys {
	resources := ResourceKeys{{Kind: workloadKind, Name: workloadName}}
	for _, obj := range extraObjs {
		resources = append(resources, ResourceKey{
			Kind: obj.GetKind(), Name: obj.GetName(),
		})
	}
	return resources
}

// getExpiredResources 计算本次部署完成后需要删除的资源，currentResourceKeys 为本次部署的资源列表：
//   - ConfigMap 以外的资源：最新部署记录中有、本次不再需要的资源
//   - ConfigMap：旧版本的 Pod 仍可能挂载，只删除 expiredConfigMaps 判定不再可能被挂载的 ConfigMap
func (d *Deployer) getExpiredResources(
	ctx context.Context,
	envName, trafficLaneName string,
	currentResourceKeys ResourceKeys,
) (ResourceKeys, error) {
	records, err := ListRecentRecord(ctx, d.db, d.app.ID, envName, trafficLaneName, recentRecordsLimit)
	if err != nil {
		return nil, errors.Wrap(err, "list recent deploy records")
	}
	// 如果是首次部署，是没有历史记录的，可以直接跳过
	if len(records) == 0 {
		log.Infof(
			ctx, "app %s env %s traffic lane %s no previous deploy record, not expired resources",
			d.app.ID, envName, trafficLaneName,
		)
		return nil, nil
	}

	expired := lo.Filter(records[0].ResourceKeys.Diff(currentResourceKeys), func(key ResourceKey, _ int) bool {
		return key.Kind != k8skind.CM
	})
	return append(expired, getExpiredConfigMaps(records, currentResourceKeys)...), nil
}

// createDeployRecord 创建部署记录
func (d *Deployer) createDeployRecord(
	ctx context.Context,
	env *bkmsenv.Environment,
	trafficLaneName string,
	image DeployImage,
	updateStrategy string,
	replicas int32,
	extras map[string]string,
	buildResult *workload.BuildResult,
	resourceKeys ResourceKeys,
	strategy *releasestrategy.ReleaseStrategy,
) (string, error) {
	timeNow := time.Now()
	operator := auth.MustGetUser(ctx).ID
	releaseMode := ReleaseModeAll
	var strategySnapshot *ReleaseStrategySnapshot
	var progress *BatchProgress
	if strategy != nil {
		releaseMode = ReleaseModeCanary
		strategySnapshot = &ReleaseStrategySnapshot{
			ID:      strategy.ID.Hex(),
			Name:    strategy.Name,
			Batches: strategy.Batches,
		}
		oldImageTag, err := d.getRunningImageTag(ctx, env.Name, trafficLaneName)
		if err != nil {
			return "", err
		}
		progress = &BatchProgress{
			BatchPhase:  batchrelease.BatchPhasePending,
			Replicas:    replicas,
			OldImageTag: oldImageTag,
			NewImageTag: image.tag,
		}
	}
	record := Record{
		WorkspaceID:     d.app.WorkspaceID,
		AppID:           d.app.ID,
		EnvName:         env.Name,
		TrafficLaneName: trafficLaneName,
		ClusterID:       env.Cluster.ClusterID,
		Namespace:       env.Cluster.Namespace,
		ImageTag:        image.tag,
		ImagePullKey:    image.pullKey,
		UpdateStrategy:  updateStrategy,
		Replicas:        replicas,
		DeletionCost:    defaults.PodDeletionCost,
		LabelSelector:   buildResult.Selector(),
		WorkloadKind:    buildResult.WorkloadKind,
		ResourceKeys:    resourceKeys,
		ReleaseMode:     releaseMode,
		ReleaseStrategy: strategySnapshot,
		BatchProgress:   progress,
		Message:         "",
		Status:          StatusDeploying,
		Extras:          extras,
		Creator:         operator,
		Updater:         operator,
		StartedAt:       timeNow,
		CreatedAt:       timeNow,
		UpdatedAt:       timeNow,
	}
	// 创建部署记录
	if err := store.Of(d.db, RecordMeta).Create(ctx, &record); err != nil {
		return "", errors.Wrapf(err, "create deploy record")
	}
	return record.ID.Hex(), nil
}

// getRunningImageTag 返回环境 / 泳道中旧版本实例正在使用的镜像标签
func (d *Deployer) getRunningImageTag(ctx context.Context, envName, trafficLaneName string) (string, error) {
	record, err := GetLatestRecord(ctx, d.db, d.app.ID, envName, trafficLaneName, StatusDeployed)
	if errors.Is(err, ErrDeployRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", errors.Wrap(err, "get latest deployed record")
	}
	return record.ImageTag, nil
}

// createInstancesUpdateRecord 为全量实例更新创建部署记录
// 全量更新无论采用何种更新策略（RollingUpdate / InplaceUpdate），都视为一次部署，需写入部署记录；
// 除镜像 Tag、更新策略、副本数外，其余部署信息均沿用当前部署记录；
// 不继承当前记录的 Extras，只按 deploySource 标记来源
func (d *Deployer) createInstancesUpdateRecord(
	ctx context.Context,
	base *Record,
	imageTag, updateStrategy string,
	replicas int32,
	deploySource string,
) (string, error) {
	timeNow := time.Now()
	operator := auth.MustGetUser(ctx).ID
	record := Record{
		WorkspaceID:     base.WorkspaceID,
		AppID:           base.AppID,
		EnvName:         base.EnvName,
		TrafficLaneName: base.TrafficLaneName,
		ClusterID:       base.ClusterID,
		Namespace:       base.Namespace,
		ImageTag:        imageTag,
		ImagePullKey:    base.ImagePullKey,
		UpdateStrategy:  updateStrategy,
		Replicas:        replicas,
		DeletionCost:    base.DeletionCost,
		LabelSelector:   base.LabelSelector,
		WorkloadKind:    base.WorkloadKind,
		ResourceKeys:    base.ResourceKeys,
		Extras:          NewDeployExtras(deploySource, nil),
		Message:         "",
		Status:          StatusDeploying,
		Creator:         operator,
		Updater:         operator,
		StartedAt:       timeNow,
		CreatedAt:       timeNow,
		UpdatedAt:       timeNow,
	}
	if err := store.Of(d.db, RecordMeta).Create(ctx, &record); err != nil {
		return "", errors.Wrapf(err, "create deploy record based on %s", base.ID.Hex())
	}
	return record.ID.Hex(), nil
}

// deleteDeployedResources 删除指定的某次部署所管理的资源
func (d *Deployer) deleteDeployedResources(
	ctx context.Context,
	clusterID, namespace string,
	resourceKeys ResourceKeys,
) error {
	clusterCfg, err := d.clusterConfig(ctx, clusterID)
	if err != nil {
		return err
	}
	for _, key := range resourceKeys {
		// 动态获取资源 GVR（preferred version）
		resGVR, err := discovery.GetGroupVersionResource(clusterCfg, key.Kind, "")
		if err != nil {
			return errors.Wrapf(err, "get GVR for kind %s", key.Kind)
		}

		// 删除 k8s 资源
		client := k8sclient.NewWithGVR(clusterCfg, *resGVR)
		if err = client.Delete(ctx, namespace, key.Name, metav1.DeleteOptions{}); err != nil {
			return errors.Wrapf(err, "delete kind %s resource %s", key.Kind, key.Name)
		}
	}
	return nil
}

// UpdateInstancePolaris 通过部署记录定位 Pod 并更新北极星注解（权重 / 隔离）
func (d *Deployer) UpdateInstancePolaris(
	ctx context.Context,
	envName, trafficLaneName string,
	instanceIDs []string,
	weight *int32,
	isolate *bool,
) error {
	record, err := GetLatestRecord(ctx, d.db, d.app.ID, envName, trafficLaneName)
	if err != nil {
		return errors.Wrap(err, "deploy record not found")
	}

	annotations := make(map[string]string)
	if weight != nil {
		annotations[polaris.AnnotationKeyWeight] = cast.ToString(*weight)
	}
	if isolate != nil {
		annotations[polaris.AnnotationKeyIsolate] = cast.ToString(*isolate)
	}

	if err = d.podManager.SetPodPolarisAnnotations(
		ctx,
		record.ClusterID,
		record.Namespace,
		instanceIDs,
		annotations,
	); err != nil {
		return errors.Wrapf(err, "set polaris annotations for app %s instances", d.app.ID)
	}
	return nil
}

// buildWorkload 按本次部署的参数生成待下发的主工作负载与额外 k8s 资源。
// 会先保存环境的副本数：构建时从环境的部署规格读取副本数
func (d *Deployer) buildWorkload(
	ctx context.Context,
	image DeployImage,
	appModel *appmodel.AppModel,
	env *bkmsenv.Environment,
	trafficLaneName, updateStrategy string,
	replicas int32,
) (*workload.BuildResult, error) {
	d.setupAppModel(image, appModel, env, trafficLaneName, updateStrategy)
	if err := appspec.SetReplicas(ctx, d.db, d.app.ID, env.Name, replicas); err != nil {
		return nil, errors.Wrap(err, "setting replicas for the env")
	}
	if err := d.validateAppModel(appModel); err != nil {
		return nil, errors.Wrap(err, "validate app model")
	}
	buildResult, err := workload.NewBuilder(d.builderService, d.app, appModel).BuildWithConfig(ctx, image.config, env)
	if err != nil {
		return nil, errors.Wrap(err, "build app model workload")
	}
	return buildResult, nil
}

// applyMainWorkload 下发主工作负载。Rollout 的存在与否决定了本次更新是否分批，
// 因此更新前按发布方式下发或清理 Rollout，更新后确认 partition 符合本次的发布方式
func (d *Deployer) applyMainWorkload(
	ctx context.Context,
	clusterID, namespace, deployID string,
	buildResult *workload.BuildResult,
	rollout *workloadRollout,
) error {
	// 在主工作负载中注入 deployID，确保每次部署都能触发 Pod 滚动更新
	d.injectDeployID(buildResult, deployID)
	if err := rollout.SetDeployID(deployID); err != nil {
		return err
	}
	if err := rollout.BeforeWorkloadUpdate(ctx, buildResult.MainWorkload); err != nil {
		return err
	}
	liveWorkload, err := d.upsertWorkload(ctx, clusterID, namespace, buildResult.GVR(), buildResult.MainWorkload)
	if err != nil {
		return errors.Wrap(err, "upsert main workload")
	}
	return rollout.AfterWorkloadUpdate(ctx, liveWorkload)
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

// markRecordFailed 将部署记录标记为失败，cause 作为失败信息；标记失败只打日志。
// 部署可能正是因 ctx 取消而失败，标记时不能随之取消，否则记录会一直停留在部署中
func (d *Deployer) markRecordFailed(ctx context.Context, deployID string, cause error) {
	ctx = context.WithoutCancel(ctx)
	record, err := GetRecord(ctx, d.db, d.app.ID, deployID)
	if err != nil {
		log.Errorf(ctx, "mark record failed: get deploy record %s: %v", deployID, err)
		return
	}
	record.Status = StatusFailed
	record.Message = cause.Error()
	record.EndedAt = time.Now()
	if err = UpdateRecord(ctx, d.db, record); err != nil {
		log.Errorf(ctx, "mark record failed: update deploy record %s: %v", deployID, err)
	}
}

func replicasJSONPatch(replicas int32) map[string]any {
	return map[string]any{
		"op":    "replace",
		"path":  "/spec/replicas",
		"value": replicas,
	}
}

// sortRecord 返回按创建时间由新到旧排序的 record
func sortRecord(records []Record) []Record {
	sorted := slices.Clone(records)
	slices.SortStableFunc(sorted, func(a, b Record) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return bytes.Compare(b.ID[:], a.ID[:])
	})
	return sorted
}
