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
	"encoding/json"

	tkex "github.com/Tencent/bk-bcs/bcs-scenarios/kourse/pkg/apis/tkex/v1alpha1"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"

	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/resname"
	k8sclient "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/gvr"
	k8skind "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/kind"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/workload"
)

// AnnotationKeyDeployID 部署 ID 的 Annotation Key，用于在主工作负载及其 PodTemplate、分批发布的 Rollout 中标记当前部署 ID
const AnnotationKeyDeployID = "bkms.tencent.com/deploy-id"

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
