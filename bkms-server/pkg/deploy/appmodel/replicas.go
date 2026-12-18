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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/gpa"
	k8sclient "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/client"
	k8sworkload "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/workload"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
)

// resolveReplicas 返回本次部署实际下发的副本数，requested 为请求传入的副本数，nil 表示未指定。
//   - 启用了 GPA：副本数由 GPA 管理，见 resolveGPAReplicas
//   - 未启用 GPA：指定了副本数时以指定值为准，否则保持当前副本数
func (d *Deployer) resolveReplicas(
	ctx context.Context, env *bkmsenv.Environment, trafficLaneName string, requested *int32,
) (int32, error) {
	gpaEnabled, err := d.isGPAEnabled(ctx, env.Name, trafficLaneName)
	if err != nil {
		return 0, err
	}
	// 启用了 GPA 时，以 GPA 的副本数为准
	if gpaEnabled {
		return d.resolveGPAReplicas(ctx, env, requested)
	}
	// 未启用 GPA 且指定了副本数时，以指定副本数为准
	if requested != nil {
		return *requested, nil
	}
	// 未启用 GPA 且未指定副本数时，以当前副本数为准
	return d.getCurrentReplicas(ctx, env, trafficLaneName)
}

// resolveGPAReplicas 返回启用 GPA 时下发的副本数, 无视用户传入的副本数。
func (d *Deployer) resolveGPAReplicas(
	ctx context.Context, env *bkmsenv.Environment, requested *int32,
) (int32, error) {
	live, err := d.getLiveReplicas(ctx, env, "")
	if err != nil {
		return 0, errors.Wrap(err, "get live replicas of main workload")
	}
	// 开启 GPA 时，以工作负载上的副本数为准
	if live != nil {
		if requested != nil && *requested != *live {
			log.Infof(
				ctx, "gpa is enabled for app %s env %s, deploy with live replicas %d instead of %d",
				d.app.ID, env.Name, *live, *requested,
			)
		}
		return *live, nil
	}
	// 如果还没有工作负载，以用户传入的副本数为准
	if requested != nil {
		return *requested, nil
	}
	return d.getSpecReplicas(ctx, env.Name)
}

// getCurrentReplicas 返回环境 / 泳道当前的副本数：主工作负载已存在时取集群中的值，否则取环境生效规格中的值
func (d *Deployer) getCurrentReplicas(
	ctx context.Context, env *bkmsenv.Environment, trafficLaneName string,
) (int32, error) {
	live, err := d.getLiveReplicas(ctx, env, trafficLaneName)
	if err != nil {
		return 0, errors.Wrap(err, "get live replicas of main workload")
	}
	if live != nil {
		return *live, nil
	}
	return d.getSpecReplicas(ctx, env.Name)
}

// isGPAEnabled 判断 GPA 是否作用于本次部署；GPA 只作用于环境的主工作负载，泳道部署时返回 false
func (d *Deployer) isGPAEnabled(ctx context.Context, envName, trafficLaneName string) (bool, error) {
	if trafficLaneName != "" {
		return false, nil
	}
	cfg, err := store.Of(d.db, gpa.ConfigMeta).Get(ctx, gpa.ByAppAndEnv(d.app.ID, envName))
	if errors.Is(err, gpa.ErrConfigNotFound) {
		return false, nil
	}
	if err != nil {
		return false, errors.Wrapf(err, "get gpa config of app %s env %s", d.app.ID, envName)
	}
	return cfg.Enabled, nil
}

// getLiveReplicas 返回环境 / 泳道的主工作负载在集群中的 spec.replicas，工作负载不存在时返回 nil。
// 主工作负载的类型与名称取自最新部署记录。
func (d *Deployer) getLiveReplicas(
	ctx context.Context, env *bkmsenv.Environment, trafficLaneName string,
) (*int32, error) {
	workload, err := d.getLiveWorkload(ctx, env, trafficLaneName)
	if err != nil {
		return nil, errors.Wrapf(err, "read workload replicas in env %s", env.Name)
	}
	if workload == nil {
		return nil, nil
	}
	return workload.Replicas, nil
}

// getLiveWorkload 根据目标环境和泳道的最新部署记录读取主工作负载，不沿用其他环境的应用模型
func (d *Deployer) getLiveWorkload(
	ctx context.Context, env *bkmsenv.Environment, trafficLaneName string,
) (*k8sworkload.View, error) {
	record, err := GetLatestRecord(ctx, d.db, d.app.ID, env.Name, trafficLaneName)
	if errors.Is(err, ErrDeployRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.Wrapf(err, "get latest deployment for app %s in env %s", d.app.ID, env.Name)
	}
	if record.Status == StatusUninstalled {
		return nil, nil
	}
	kind, name := record.MainWorkload()
	if name == "" {
		return nil, nil
	}
	driver, err := k8sworkload.Get(kind)
	if err != nil {
		return nil, errors.Wrap(err, "get workload driver")
	}

	// 读取工作负载和下发部署使用同一份工作空间集群配置
	clusterCfg, err := d.clusterConfig(ctx, env.Cluster.ClusterID)
	if err != nil {
		return nil, errors.Wrapf(err, "get config for cluster %s in env %s", env.Cluster.ClusterID, env.Name)
	}

	namespace := env.Cluster.Namespace
	client := k8sclient.NewWithGVR(clusterCfg, driver.GVR())
	obj, err := client.Get(ctx, namespace, name, metav1.GetOptions{})
	if errors.Is(err, k8sclient.ErrResourceNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.Wrapf(err, "get %s %s/%s", kind, namespace, name)
	}
	workload, err := driver.View(obj.Object)
	if err != nil {
		return nil, errors.Wrapf(err, "parse %s %s/%s", kind, namespace, name)
	}
	return workload, nil
}

// getSpecReplicas 返回环境生效规格中的副本数，未配置时为 1（与 K8s 的默认值一致）
func (d *Deployer) getSpecReplicas(ctx context.Context, envName string) (int32, error) {
	spec, err := appspec.GetEnvEffectiveSection(ctx, d.db, d.app.ID, envName, appspec.ResourcesSection)
	if err != nil {
		return 0, errors.Wrapf(err, "get effective resources spec of app %s env %s", d.app.ID, envName)
	}
	if spec == nil || spec.Replicas == nil {
		return 1, nil
	}
	return *spec.Replicas, nil
}
