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

package deploy

// updateMode 更新模式
type updateMode string

// strategy 更新策略
type strategy string

// rolloutSpec 分批（灰度）发布配置；在 Full/Config 模式下指定即表示按策略分批发布。
type rolloutSpec struct {
	// Strategy rollout 策略 ID 或名称
	Strategy string `json:"strategy" yaml:"strategy"`
}

// bkmsAppUpdateSpec bkmsApp 更新配置
type bkmsAppUpdateSpec struct {
	// UpdateMode 更新模式
	UpdateMode updateMode `json:"updateMode" yaml:"updateMode" validate:"required"`

	// ImageTag 镜像
	ImageTag string `json:"imageTag" yaml:"imageTag"`

	// Strategy 更新策略
	// InplaceUpdate or RollingUpdate 二选一，不能为空；一般情况使用 InplaceUpdate。
	Strategy strategy `json:"strategy" yaml:"strategy"`

	// InstanceIDs 实例名称，从文件读取的字段，非最终提交给后端的字段
	// 分隔符仅支持分号(';')，这里会兼容 字符串 和 数组输入；因此，写作 any，后续需要做类型转换
	InstanceIDs any `json:"instanceIDs" yaml:"instanceIDs"`

	// Rollout 分批（灰度）发布配置；指定时按该策略分批发布（仅 updateMode Full/Config 支持）
	Rollout *rolloutSpec `json:"rollout" yaml:"rollout"`

	// Replicas 副本数（仅用于校验）；分批发布不允许修改实例数量，实例数量沿用当前部署
	Replicas *uint32 `json:"replicas" yaml:"replicas"`

	// workspaceID 运行时上下文（非配置文件字段），用于解析 rollout 策略
	workspaceID string

	// fixme 暂时不支持泳道

	// podNames 实例名称，最终提交给后端的字段
	podNames []string
}
