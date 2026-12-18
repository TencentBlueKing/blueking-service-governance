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
	"time"

	tkex "github.com/Tencent/bk-bcs/bcs-scenarios/kourse/pkg/apis/tkex/v1alpha1"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"github.com/spf13/cast"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/gvr"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
	k8sworkload "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/workload"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
)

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
	if err = CheckInplaceUpdatable(record); err != nil {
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

// CheckInplaceUpdatable 按最新部署记录校验能否原地更新实例，只读记录、不访问集群：
// 分批发布中返回 batchrelease.ErrBatchReleaseInProgress，不是已部署状态时返回 ErrEnvNotDeployed，
// 主工作负载不支持原地更新时返回 ErrWorkloadNotSupportInplace
func CheckInplaceUpdatable(record *Record) error {
	if record.IsBatchReleasing() {
		return errors.Wrapf(batchrelease.ErrBatchReleaseInProgress, "deploy record %s", record.ID.Hex())
	}
	if record.Status != StatusDeployed {
		return errors.Wrapf(ErrEnvNotDeployed, "deploy record %s status is %s", record.ID.Hex(), record.Status)
	}
	kind, _ := record.MainWorkload()
	driver, err := k8sworkload.GetMain(kind)
	if err != nil {
		return errors.Wrapf(err, "get main workload driver of deploy record %s", record.ID.Hex())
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

func replicasJSONPatch(replicas int32) map[string]any {
	return map[string]any{
		"op":    "replace",
		"path":  "/spec/replicas",
		"value": replicas,
	}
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
