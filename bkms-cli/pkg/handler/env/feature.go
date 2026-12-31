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

package env

import (
	"context"

	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-cli/pkg/client"
)

// ListFeatureEnvs 从应用可用环境中筛选特性环境，保留完整环境信息用于输出。
func ListFeatureEnvs(ctx context.Context, cli client.Client, appID string) ([]client.Env, error) {
	envs, err := cli.ListAppEnvs(ctx, appID)
	if err != nil {
		return nil, errors.Wrap(err, "list app envs")
	}
	return lo.Filter(envs, func(env client.Env, _ int) bool {
		return env.Kind == client.EnvKindFeature
	}), nil
}

// ResolveFeatureEnv 在应用可用环境中按名称或 ID 定位目标，并校验特性环境归属。
// 删除操作必须拒绝标准环境以及不属于当前应用的特性环境。
// nameOrID 的规范化和必填校验由调用方完成。
func ResolveFeatureEnv(ctx context.Context, cli client.Client, appID, nameOrID string) (*client.Env, error) {
	envs, err := cli.ListAppEnvs(ctx, appID)
	if err != nil {
		return nil, errors.Wrap(err, "list app envs")
	}
	env, found := lo.Find(envs, func(item client.Env) bool {
		return item.Name == nameOrID || item.ID == nameOrID
	})
	if !found {
		return nil, errors.Errorf("feature environment %q not found for app %q", nameOrID, appID)
	}
	if env.Kind != client.EnvKindFeature || env.OwnerAppID != appID {
		return nil, errors.New("only feature environments owned by this app can be deleted")
	}
	return &env, nil
}

// CreateFeatureEnv 在应用可用环境中按名称或 ID 解析源标准环境，然后创建特性环境。
// 调用方负责参数规范化和必填校验，此处校验来源类型，完整业务规则由服务端校验。
// cloneEnvVars 为 true 时由服务端将来源环境的自定义环境变量克隆到新环境。
// inheritAPM 为 true 时由服务端将来源环境的 APM 关联到新环境，否则显式不关联；来源环境未关联 APM 时跳过。
// 命名空间类型按来源环境所在集群自动选择，见 featureEnvNsType。
func CreateFeatureEnv(
	ctx context.Context, cli client.Client, appID, source, displayName string, cloneEnvVars, inheritAPM bool,
) (*client.Env, error) {
	envs, err := cli.ListAppEnvs(ctx, appID)
	if err != nil {
		return nil, errors.Wrap(err, "list app envs")
	}
	sourceEnv, found := lo.Find(envs, func(item client.Env) bool {
		return item.Name == source || item.ID == source
	})
	if !found {
		return nil, errors.Errorf("source environment %q not found for app %q", source, appID)
	}
	if sourceEnv.Kind == client.EnvKindFeature || sourceEnv.OwnerAppID != "" {
		return nil, errors.New("source environment must be a standard environment")
	}

	body := client.CreateFeatureEnvBody{
		SourceEnvID: sourceEnv.ID,
		DisplayName: displayName,
		CopyEnvVars: cloneEnvVars,
		NsType:      featureEnvNsType(sourceEnv),
	}
	if inheritAPM {
		body.ApmBindMode = client.FeatureEnvApmBindModeSource
	} else {
		body.ApmBindMode = client.FeatureEnvApmBindModeNone
	}
	// 创建接口使用源环境 ID，后续部署命令使用返回的环境 Name。
	created, err := cli.CreateFeatureEnv(ctx, appID, body)
	if err != nil {
		return nil, errors.Wrap(err, "create feature env")
	}
	return created, nil
}

// featureEnvNsType 按来源环境所在集群选择特性环境的命名空间类型：
//   - 联邦集群：与控制台一致，不支持独立创建，沿用来源环境的命名空间；
//   - 共享集群（空间接入的集群 Token 无权新建命名空间）：服务端拒绝独立创建，沿用来源环境的命名空间；
//   - 其余情况新建独立命名空间，与服务端未传 nsType 时的默认值一致。
func featureEnvNsType(source client.Env) string {
	if source.Cluster != nil && (source.Cluster.IsFederation || source.Cluster.IsShared) {
		return client.FeatureEnvNsTypeShared
	}
	return client.FeatureEnvNsTypeIndependent
}
