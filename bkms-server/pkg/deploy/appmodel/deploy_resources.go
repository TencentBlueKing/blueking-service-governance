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

	"github.com/pkg/errors"
	"github.com/samber/lo"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/batchrelease"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/ownership"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/secret"
	k8sclient "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/discovery"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/workload"
)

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

// applyResources 将本次部署的资源下发到集群：ImagePullSecret、额外资源（如 ConfigMap 等）、主工作负载
func (d *Deployer) applyResources(
	ctx context.Context,
	image DeployImage,
	env *bkmsenv.Environment,
	deployID string,
	buildResult *workload.BuildResult,
	rollout *workloadRollout,
) error {
	if err := secret.NewImagePullSecretSyncer(d.db, env, d.app.ID, image.config).Sync(ctx); err != nil {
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
