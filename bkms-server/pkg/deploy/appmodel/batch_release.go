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
	"time"

	tkex "github.com/Tencent/bk-bcs/bcs-scenarios/kourse/pkg/apis/tkex/v1alpha1"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/mongo"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/releasestrategy"
	k8sclient "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/gvr"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
)

// 等待 Rollout 被控制器调谐、等待 Rollout 删除完成的超时时间与轮询间隔
var (
	rolloutWaitTimeout  = 30 * time.Second
	rolloutWaitInterval = time.Second
)

// workloadRollout 负责处理部署中的 Rollout CR
type workloadRollout struct {
	// manager 为 nil 时，主工作负载不涉及 Rollout
	manager   *rolloutManager
	namespace string
	name      string
	// manifest 为 nil 时，一次更新全部实例
	manifest map[string]any

	// verifyPartition 需要校验 webhook 已注入 partition，从而确保 workload 已处于 Rollout 控制中
	verifyPartition bool
}

// newWorkloadRollout ...
func newWorkloadRollout(
	cfg *cluster.Config,
	namespace, workloadKind, workloadName string,
	strategy *releasestrategy.ReleaseStrategy,
) (*workloadRollout, error) {
	r := &workloadRollout{namespace: namespace, name: workloadName}
	if strategy != nil {
		manifest, err := batchrelease.BuildManifest(workloadKind, workloadName, strategy.Batches)
		if err != nil {
			return nil, errors.Wrap(err, "build rollout manifest")
		}
		r.manifest = manifest
	}
	if workloadKind == k8skind.GameDeploy {
		r.manager = newRolloutManager(cfg)
	}
	return r, nil
}

// SetDeployID 在待下发的 Rollout 上标记本次部署 ID，手动操作据此确认集群中的 Rollout 属于最新部署记录。
// 部署 ID 在创建部署记录后才有，所以不在 newWorkloadRollout 中生成；一次更新全部时不下发 Rollout，不做处理。
func (r *workloadRollout) SetDeployID(deployID string) error {
	if r.manifest == nil {
		return nil
	}
	return errors.Wrap(
		unstructured.SetNestedField(r.manifest, deployID, "metadata", "annotations", AnnotationKeyDeployID),
		"set deploy ID annotation of rollout",
	)
}

// CheckStrategy 校验本次能否按该发布策略分批部署，在创建部署记录之前调用：遗留的 Rollout 还有未结束的发布
// （发布中、回滚后）时只能沿用它的批次，否则返回 ErrStrategyChangeNotAllowed，原因见 checkLeftoverSpec。
// 一次更新全部、工作负载不存在时不限制。
func (r *workloadRollout) CheckStrategy(ctx context.Context) error {
	if r.manager == nil || r.manifest == nil {
		return nil
	}
	exists, err := r.manager.workloadExists(ctx, r.namespace, r.name)
	if err != nil {
		return errors.Wrap(err, "check workload exists")
	}
	if !exists {
		return nil
	}
	// 获取遗留的 rollout cr
	prev, err := r.manager.rollouts.Get(ctx, r.namespace, r.name)
	if errors.Is(err, batchrelease.ErrRolloutNotFound) || errors.Is(err, batchrelease.ErrRolloutNotInstalled) {
		return nil
	}
	if err != nil {
		return err
	}
	status, err := batchrelease.ParseStatus(prev.Object)
	if err != nil {
		return errors.Wrapf(err, "rollout %s/%s", r.namespace, r.name)
	}
	return checkLeftoverSpec(prev, status, r.manifest)
}

// BeforeWorkloadUpdate 在更新主工作负载之前调用，依据不同的发布方式确认如何下发 Rollout，并修改待下发的
// 主工作负载 main。
//
//   - 按策略分批：下发 Rollout；工作负载已存在时，等待控制器调谐完成。为 main 加上 rollout 标签。
//     遗留的 Rollout 还有未结束的发布时只能沿用它的批次，见 checkLeftoverSpec。
//   - 一次更新全部（不涉及分批发布）：删除遗留的 Rollout 并等待删除完成，移除工作负载上的 rollout 标签。
func (r *workloadRollout) BeforeWorkloadUpdate(ctx context.Context, main runtime.Object) error {
	if r.manager == nil {
		return nil
	}
	if r.manifest == nil {
		return errors.Wrap(r.manager.Cleanup(ctx, r.namespace, r.name), "clean up rollout")
	}
	gd, ok := main.(*tkex.GameDeployment)
	if !ok {
		return errors.Errorf("main workload %T is not a GameDeployment", main)
	}

	var err error
	if r.verifyPartition, err = r.manager.Apply(ctx, r.namespace, r.manifest); err != nil {
		return errors.Wrap(err, "apply rollout")
	}
	if gd.Labels == nil {
		gd.Labels = map[string]string{}
	}
	gd.Labels[batchrelease.WorkloadLabelKey] = batchrelease.WorkloadLabelValue
	return nil
}

// checkLeftoverSpec 校验遗留的 Rollout prev（status 为它的状态）能否改为 manifest 中的 spec：prev 还有
// 未结束的发布（发布中、回滚后）时 spec 不能变，否则返回 ErrStrategyChangeNotAllowed。
//
// 发布还没结束时，工作负载的目标版本仍是上一次发布的版本，而 Rollout spec 和工作负载的 Pod 模板不能同时修改：
//   - 先改 spec：控制器抢在平台更新工作负载之前，按新批次从第 0 批重新发布上一次的版本；回滚后会重新发布
//     被回滚的版本。
//   - 先改工作负载：控制器按旧批次开始发布本次的版本，看到新 spec 后再从第 0 批重来，已更新的实例被白白更新。
//
// spec 不变时 Rollout 原样保留，控制器看到工作负载版本变化后从第 0 批发布本次的版本，webhook 照常注入 partition。
// 没有进行中的发布（Healthy）时，控制器看到 spec 变化只更新 rolloutRevision，不受限制。
func checkLeftoverSpec(prev *unstructured.Unstructured, status batchrelease.Status, manifest map[string]any) error {
	if status.Phase == "" || status.Phase == batchrelease.RolloutPhaseHealthy {
		return nil
	}
	// 控制器以整个 spec 的哈希判断 spec 是否变化；序列化后再比较，忽略整数类型等解码差异
	prevSpec, err := json.Marshal(prev.Object["spec"])
	if err != nil {
		return errors.Wrap(err, "marshal spec of leftover rollout")
	}
	spec, err := json.Marshal(manifest["spec"])
	if err != nil {
		return errors.Wrap(err, "marshal spec of rollout")
	}
	if bytes.Equal(prevSpec, spec) {
		return nil
	}
	return errors.Wrapf(
		batchrelease.ErrStrategyChangeNotAllowed, "rollout %s/%s is %s with different steps",
		prev.GetNamespace(), prev.GetName(), status.Phase,
	)
}

// AfterWorkloadUpdate 在更新主工作负载之后调用，确保它的 partition 符合本次的发布方式。
// live 是更新请求返回的工作负载，已包含 mutating webhook 的修改。
//
// Pod 模板变化时，Kourse webhook 会查找指向该工作负载的 Rollout：找到就注入 partition = replicas，
// 再由控制器逐批调低；找不到就直接放行，工作负载整批更新。webhook 读的是缓存，Rollout 刚创建或刚删除时
// 缓存可能还没同步，所以不能假定 partition 就是预期的值。
func (r *workloadRollout) AfterWorkloadUpdate(ctx context.Context, live *unstructured.Unstructured) error {
	switch {
	case r.manager == nil:
		// 主工作负载不是 GameDeployment，webhook 不会介入
		return nil
	case r.manifest == nil:
		// 一次更新全部：webhook 可能仍按旧缓存注入了 partition，而 Rollout 删除后控制器不会再修改 partition，
		// 实例会一直停在旧版本，所以要恢复为 0（主工作负载 manifest 中的值）。不管本次有没有删除 Rollout 都要恢复：
		// 如果删除之后的步骤失败了，重试时已经看不到遗留的 Rollout
		return r.manager.RestorePartition(ctx, live, 0)
	case r.verifyPartition:
		// 按策略分批且工作负载已存在：确认 Rollout webhook 注入了 partition = replicas，否则返回错误，部署记录置为失败。
		// 避免刚下发的 Rollout 还没控制 workload 就已经触发了更新。
		return errors.Wrap(verifyPartitionInjected(live), "verify batch release")
	default:
		// 按策略分批，但工作负载是首次创建，没有旧版本实例
		return nil
	}
}

// SnapshotObjects 返回需要保存资源快照的额外资源。分批发布时在 extraObjs 之后追加 Rollout CR，
// 不修改 extraObjs 本身。
func (r *workloadRollout) SnapshotObjects(extraObjs []unstructured.Unstructured) []unstructured.Unstructured {
	if r.manifest == nil {
		return extraObjs
	}
	// 把容量截到长度，避免 append 写进 extraObjs 的底层数组
	clipped := extraObjs[:len(extraObjs):len(extraObjs)]
	return append(clipped, unstructured.Unstructured{Object: r.manifest})
}

// OperateBatchRelease 对环境 / 泳道进行中的分批发布执行手动操作，返回被操作的部署记录。
// 集群中的 Rollout 不属于最新部署记录时返回 ErrReleaseSwitching，读取之后 Rollout 又被修改时返回 ErrRolloutChanged。
func OperateBatchRelease(
	ctx context.Context, db *mongo.Database, appID, envName, trafficLaneName string, action batchrelease.Action,
) (*Record, error) {
	record, err := GetLatestRecord(ctx, db, appID, envName, trafficLaneName)
	if err != nil && !errors.Is(err, ErrDeployRecordNotFound) {
		return nil, err
	}
	if !record.IsBatchReleasing() {
		return nil, errors.WithStack(batchrelease.ErrNoBatchReleaseInProgress)
	}
	kind, name := record.MainWorkload()
	if kind != k8skind.GameDeploy || name == "" {
		return nil, errors.Errorf(
			"main workload %s %q of deploy record %s does not support batch release", kind, name, record.ID.Hex(),
		)
	}

	clusterCfg, err := cluster.NewConfigForWorkspace(ctx, record.WorkspaceID, record.ClusterID)
	if err != nil {
		return nil, errors.Wrap(err, "build cluster config")
	}
	rollouts := batchrelease.NewRolloutClient(clusterCfg)
	// 不能操作上一次发布的 Rollout：批次数等都与最新记录对不上
	rollout, status, err := getOwnedRollout(ctx, rollouts, record.Namespace, name, record.ID.Hex())
	if err != nil {
		return nil, err
	}
	patch, err := status.ActionPatch(action, record.BatchCount())
	if err != nil {
		return nil, err
	}
	// patch 基于这次读到的状态生成，Rollout 此后有任何修改都应让用户刷新后重新决定，而不是重试这个 patch
	if err = rollouts.UpdateStatus(ctx, record.Namespace, name, rollout.GetResourceVersion(), patch); err != nil {
		return nil, errors.Wrapf(err, "%s batch release of deploy record %s", action, record.ID.Hex())
	}
	return record, nil
}

// getOwnedRollout 读取与主工作负载同名的 Rollout 并解析状态，Rollout 不属于部署 deployID 时返回 ErrReleaseSwitching：
// 再次部署时部署记录先于 Rollout 切换，旧 Rollout 删除前集群中仍是上一次发布的 Rollout
func getOwnedRollout(
	ctx context.Context, rollouts *batchrelease.RolloutClient, namespace, name, deployID string,
) (*unstructured.Unstructured, batchrelease.Status, error) {
	rollout, err := rollouts.Get(ctx, namespace, name)
	if err != nil {
		return nil, batchrelease.Status{}, errors.Wrap(err, "get rollout")
	}
	if err = verifyDeployOwner(rollout, deployID); err != nil {
		return nil, batchrelease.Status{}, err
	}
	status, err := batchrelease.ParseStatus(rollout.Object)
	if err != nil {
		return nil, batchrelease.Status{}, errors.Wrapf(err, "rollout %s/%s", namespace, name)
	}
	return rollout, status, nil
}

// verifyDeployOwner 确认集群资源的部署 ID 注解等于 deployID，否则返回 ErrReleaseSwitching
func verifyDeployOwner(obj *unstructured.Unstructured, deployID string) error {
	if owner := obj.GetAnnotations()[AnnotationKeyDeployID]; owner != deployID {
		return errors.Wrapf(
			batchrelease.ErrReleaseSwitching, "%s %s/%s belongs to deploy %q rather than deploy record %s",
			obj.GetKind(), obj.GetNamespace(), obj.GetName(), owner, deployID,
		)
	}
	return nil
}

// deleteRollout 删除与部署记录中主工作负载同名的 Rollout CR。主工作负载不是 GameDeployment 时不会有 Rollout，
// 直接返回。
func deleteRollout(ctx context.Context, cfg *cluster.Config, record *Record) error {
	kind, name := record.MainWorkload()
	if kind != k8skind.GameDeploy || name == "" {
		return nil
	}
	return batchrelease.NewRolloutClient(cfg).Delete(ctx, record.Namespace, name)
}

// rolloutManager 在更新主工作负载前后，处理与它同名的 Rollout CR。主工作负载只能是 GameDeployment（仅非联邦集群）。
type rolloutManager struct {
	clusterID string
	rollouts  *batchrelease.RolloutClient
	workloads *k8sclient.Client
}

func newRolloutManager(cfg *cluster.Config) *rolloutManager {
	return &rolloutManager{
		clusterID: cfg.ClusterID,
		rollouts:  batchrelease.NewRolloutClient(cfg),
		workloads: k8sclient.NewWithGVR(cfg, gvr.GameDeploy),
	}
}

// Apply 下发 Rollout CR，返回下发之前主工作负载是否已存在。
//
// 工作负载已存在时，要等控制器调谐过该 Rollout 的当前 spec 才返回，判断条件有两个：
//   - status.workloadRevision 已写入。webhook 与控制器共用缓存，缓存里还没有 Rollout 时更新工作负载，
//     不会注入 partition，工作负载会直接整批更新。
//   - 如果本次修改了已有 Rollout 的 spec，还要等 status.rolloutRevision 离开修改前的值。遗留的 Rollout
//     早就写入了 workloadRevision，单看它判断不了。控制器如果先看到工作负载版本变化，会按旧批次开始一轮，
//     随后发现 spec 变了再从第 0 批重来，按旧批次已更新的实例会被白白更新一次再退回。
//
// 遗留的 Rollout 还有未结束的发布时不能修改 spec，下发前再校验一次（CheckStrategy 之后可能有其他部署修改了
// Rollout），不满足时返回 ErrStrategyChangeNotAllowed。
//
// 工作负载首次创建时没有旧版本实例，不需要分批，也不等待（Rollout 指向不存在的工作负载时，控制器不会写入版本）。
func (m *rolloutManager) Apply(ctx context.Context, namespace string, manifest map[string]any) (bool, error) {
	name, _, _ := unstructured.NestedString(manifest, "metadata", "name")
	workloadExists, err := m.workloadExists(ctx, namespace, name)
	if err != nil {
		return false, err
	}
	if !workloadExists {
		if _, err = m.rollouts.Apply(ctx, namespace, manifest); err != nil {
			return false, err
		}
		return false, nil
	}

	prev, err := m.rollouts.Get(ctx, namespace, name)
	if err != nil && !errors.Is(err, batchrelease.ErrRolloutNotFound) {
		return false, err
	}
	var prevStatus batchrelease.Status
	if prev != nil {
		if prevStatus, err = batchrelease.ParseStatus(prev.Object); err != nil {
			return false, errors.Wrapf(err, "rollout %s/%s in cluster %s", namespace, name, m.clusterID)
		}
		if err = checkLeftoverSpec(prev, prevStatus, manifest); err != nil {
			return false, err
		}
	}

	applied, err := m.rollouts.Apply(ctx, namespace, manifest)
	if err != nil {
		return false, err
	}
	specChanged := prev != nil && applied.GetGeneration() != prev.GetGeneration()

	err = wait.PollUntilContextTimeout(
		ctx, rolloutWaitInterval, rolloutWaitTimeout, true,
		func(ctx context.Context) (bool, error) {
			status, getErr := m.rollouts.GetStatus(ctx, namespace, name)
			if getErr != nil {
				return false, getErr
			}
			if status.WorkloadRevision == "" {
				return false, nil
			}
			return !specChanged || status.RolloutRevision != prevStatus.RolloutRevision, nil
		},
	)
	if err != nil {
		return false, errors.Wrapf(
			err, "wait rollout %s/%s to be reconciled in cluster %s", namespace, name, m.clusterID,
		)
	}
	return true, nil
}

// Cleanup 删除与主工作负载同名的遗留 Rollout CR，并移除工作负载上的 rollout 标签。
// 集群未安装 Rollout CRD 时，视为没有遗留。
func (m *rolloutManager) Cleanup(ctx context.Context, namespace, name string) error {
	_, err := m.rollouts.Get(ctx, namespace, name)
	switch {
	case err == nil:
		if err = m.delete(ctx, namespace, name); err != nil {
			return err
		}
	case errors.Is(err, batchrelease.ErrRolloutNotFound), errors.Is(err, batchrelease.ErrRolloutNotInstalled):
	default:
		return err
	}

	workload, err := m.workloads.Get(ctx, namespace, name, metav1.GetOptions{})
	if errors.Is(err, k8sclient.ErrResourceNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if workload.GetLabels()[batchrelease.WorkloadLabelKey] != batchrelease.WorkloadLabelValue {
		return nil
	}
	patch := []map[string]any{{"op": "remove", "path": "/metadata/labels/" + batchrelease.WorkloadLabelKey}}
	return errors.Wrap(m.patchWorkload(ctx, namespace, name, patch), "remove rollout label")
}

// RestorePartition 把工作负载的 partition 恢复为本次更新期望的值 want。workload 是更新请求返回的工作负载，
// partition 已经是期望值时不访问集群。
//
// 用于清理 Rollout 之后修改 Pod 模板的场景：webhook 在更新请求中、patch 应用之后执行，它的缓存可能还没同步
// Rollout 的删除，仍会注入 partition = replicas，覆盖请求中写入的值；而 Rollout 删除后控制器不会再修改
// partition（Rollout 没有 finalizer），实例会一直停在旧版本。
func (m *rolloutManager) RestorePartition(
	ctx context.Context, workload *unstructured.Unstructured, want int64,
) error {
	_, partition, err := replicasAndPartition(workload.Object)
	if err != nil {
		return err
	}
	if partition == want {
		return nil
	}
	log.Warnf(
		ctx, "workload %s/%s in cluster %s has partition %d after update, restore to %d",
		workload.GetNamespace(), workload.GetName(), m.clusterID, partition, want,
	)
	patch := []map[string]any{{"op": "replace", "path": "/spec/updateStrategy/partition", "value": want}}
	if err = m.patchWorkload(ctx, workload.GetNamespace(), workload.GetName(), patch); err != nil {
		return errors.Wrap(err, "restore partition")
	}
	return nil
}

// delete 删除同名 Rollout，并等待删除完成
func (m *rolloutManager) delete(ctx context.Context, namespace, name string) error {
	if err := m.rollouts.Delete(ctx, namespace, name); err != nil {
		return err
	}
	return m.waitRolloutDeleted(ctx, namespace, name)
}

func (m *rolloutManager) workloadExists(ctx context.Context, namespace, name string) (bool, error) {
	_, err := m.workloads.Get(ctx, namespace, name, metav1.GetOptions{})
	if errors.Is(err, k8sclient.ErrResourceNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (m *rolloutManager) waitRolloutDeleted(ctx context.Context, namespace, name string) error {
	err := wait.PollUntilContextTimeout(
		ctx, rolloutWaitInterval, rolloutWaitTimeout, true,
		func(ctx context.Context) (bool, error) {
			_, getErr := m.rollouts.Get(ctx, namespace, name)
			if errors.Is(getErr, batchrelease.ErrRolloutNotFound) ||
				errors.Is(getErr, batchrelease.ErrRolloutNotInstalled) {
				return true, nil
			}
			return false, getErr
		},
	)
	if err != nil {
		return errors.Wrapf(err, "wait rollout %s/%s to be deleted in cluster %s", namespace, name, m.clusterID)
	}
	return nil
}

func (m *rolloutManager) patchWorkload(
	ctx context.Context, namespace, name string, patch []map[string]any,
) error {
	data, err := json.Marshal(patch)
	if err != nil {
		return errors.Wrap(err, "marshal workload patch")
	}
	_, err = m.workloads.Patch(ctx, namespace, name, types.JSONPatchType, data, metav1.PatchOptions{})
	return err
}

// verifyPartitionInjected 校验分批部署更新后，webhook 已在工作负载中注入 partition = replicas。
// 没有注入说明 webhook 没找到 Rollout，工作负载会整批更新，不能当作分批发布继续。
func verifyPartitionInjected(workload *unstructured.Unstructured) error {
	replicas, partition, err := replicasAndPartition(workload.Object)
	if err != nil {
		return err
	}
	if partition != replicas {
		return errors.Errorf(
			"partition of workload %s/%s is %d rather than replicas %d, rollout webhook did not take effect",
			workload.GetNamespace(), workload.GetName(), partition, replicas,
		)
	}
	return nil
}

// replicasAndPartition 读取工作负载的 spec.replicas 和 spec.updateStrategy.partition，字段缺失时返回 0
func replicasAndPartition(workload map[string]any) (replicas, partition int64, err error) {
	if replicas, _, err = unstructured.NestedInt64(workload, "spec", "replicas"); err != nil {
		return 0, 0, errors.Wrap(err, "parse workload replicas")
	}
	if partition, _, err = unstructured.NestedInt64(workload, "spec", "updateStrategy", "partition"); err != nil {
		return 0, 0, errors.Wrap(err, "parse workload partition")
	}
	return replicas, partition, nil
}
