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

// Package client provides deploy related types
package client

// HelmDeployOptions 部署选项参数
type HelmDeployOptions struct {
	// ImageTag 镜像 Tag
	ImageTag string `yaml:"imageTag" json:"imageTag" validate:"required"`

	// ChartVersion Chart 版本
	ChartVersion string `yaml:"chartVersion" json:"chartVersion"`

	// ValuesFileID Values 文件 ID
	ValuesFileID string `yaml:"valuesFile" json:"valuesFile"`

	// TrafficLaneName 泳道名称（为空表示不区分泳道）
	TrafficLaneName string `yaml:"trafficLane" json:"trafficLane"`
}

// HelmDeployRecord Helm 部署记录
type HelmDeployRecord struct {
	// ID 部署记录 ID
	ID string `json:"id" yaml:"id"`
	// EnvName 环境名称
	EnvName string `json:"envName" yaml:"envName"`
	// ProjectCode 项目 ID
	ProjectCode string `json:"projectCode" yaml:"projectCode"`
	// ClusterID 集群 ID
	ClusterID string `json:"clusterID" yaml:"clusterID"`
	// Namespace 命名空间
	Namespace string `json:"namespace" yaml:"namespace"`
	// ReleaseName Helm Release 名称
	ReleaseName string `json:"releaseName" yaml:"releaseName"`
	// ChartName Chart 名称
	ChartName string `json:"chartName" yaml:"chartName"`
	// ChartVersion Chart 版本
	ChartVersion string `json:"chartVersion" yaml:"chartVersion"`
	// ValuesFileID Values 文件 ID
	ValuesFileID string `json:"valuesFileID" yaml:"valuesFileID"`
	// ImageTag 镜像 Tag
	ImageTag string `json:"imageTag" yaml:"imageTag"`
	// Revision 代码版本
	Revision string `json:"revision" yaml:"revision"`
	// Status 部署状态
	Status string `json:"status" yaml:"status"`
	// Message 部署消息
	Message string `json:"message" yaml:"message"`
	// Operator 触发人
	Operator string `json:"operator" yaml:"operator"`
	// Values 部署参数
	Values string `json:"values" yaml:"values"`
	// CreatedAt 创建时间
	CreatedAt string `json:"createdAt" yaml:"createdAt"`
}

// ListHelmDeployRecordsRespData 获取 helm 部署记录列表返回数据
type ListHelmDeployRecordsRespData struct {
	Data PaginatedHelmDeployRecords `json:"data"`
}

// PaginatedHelmDeployRecords 分页构建记录
type PaginatedHelmDeployRecords struct {
	Count   string             `json:"count"`
	Results []HelmDeployRecord `json:"results"`
}

// BKMSAppDeployOptions bkmsApp 部署参数
type BKMSAppDeployOptions struct {
	// ImageTag 部署的镜像版本
	ImageTag string `json:"imageTag" yaml:"imageTag" validate:"required"`

	// Replicas 副本数/实例数量，发布实例数量必须大于或等于 1（必填）
	Replicas uint64 `json:"replicas" yaml:"replicas" validate:"required,gte=1"`

	// RolloutStrategyID rollout 策略 ID，指定时按该策略分批更新实例（仅 rollout 使用）；请求字段沿用服务端的 releaseStrategyID
	RolloutStrategyID string `json:"releaseStrategyID" yaml:"releaseStrategyID"`

	// ConfigOnly 仅更新配置。为 true 时服务端要求镜像仓库和 Tag 与当前工作负载一致
	ConfigOnly bool `json:"configOnly" yaml:"configOnly"`

	// fixme 暂时不支持泳道
	// TrafficLaneName 部署的泳道名称（空字符串表示不使用泳道）
	TrafficLaneName string `json:"trafficLaneName" yaml:"trafficLaneName"`
}

// BKMSAppDeployRecord bkmsApp 部署记录
type BKMSAppDeployRecord struct {
	// ID 部署记录 ID
	ID string `json:"id" yaml:"id"`

	// ClusterID 集群 ID
	ClusterID string `json:"clusterID" yaml:"clusterID"`

	// Namespace 命名空间名称
	Namespace string `json:"namespace" yaml:"namespace"`

	// ImageTag 当前 Release 使用的镜像
	ImageTag string `json:"imageTag" yaml:"imageTag"`

	// Replicas pod 数量
	Replicas int32 `json:"replicas" yaml:"replicas"`

	// Message 部署消息
	Message string `json:"message" yaml:"message"`

	// Status 部署状态
	Status string `json:"status" yaml:"status"`

	// Operator 触发人
	Operator string `json:"operator" yaml:"operator"`

	// CreatedAt 创建时间
	CreatedAt string `json:"createdAt" yaml:"createdAt"`

	// UpdatedAt 更新时间
	UpdatedAt string `json:"updatedAt" yaml:"updatedAt"`
}

// BKMSAppDeployRecordsRespData 部署记录返回数据
type BKMSAppDeployRecordsRespData struct {
	// Count 总数
	Count string `json:"count"`

	// Results 部署记录
	Results []BKMSAppDeployRecord `json:"results"`
}

// BKMSAppDeployRecordsResp 部署记录返回
type BKMSAppDeployRecordsResp struct {
	// Data 返回数据
	Data BKMSAppDeployRecordsRespData `json:"data"`
}

// --- Precheck types ---

// DeployPrecheckResult 部署前检查结果
type DeployPrecheckResult struct {
	// Passed 是否通过，由各阻断项列表是否均为空推导（服务端不返回该字段）
	Passed bool `json:"passed" yaml:"passed"`
	// UndefinedVars 未定义的环境变量列表
	UndefinedVars []UndefinedEnvVar `json:"undefinedVars" yaml:"undefinedVars"`
	// MissingRequiredClusterAddons 缺失的必选集群组件标识及展示名
	MissingRequiredClusterAddons []ClusterAddonReference `json:"missingRequiredClusterAddons" yaml:"missingRequiredClusterAddons"`
	// UnsupportedComponents 环境与其他环境共用命名空间时不支持使用的组件名，非空时不能部署
	UnsupportedComponents []string `json:"unsupportedComponents" yaml:"unsupportedComponents"`
}

// ClusterAddonReference 包含用于关联组件的稳定标识和展示名。
type ClusterAddonReference struct {
	Name        string `json:"name" yaml:"name"`
	DisplayName string `json:"displayName" yaml:"displayName"`
}

// Normalize 统一空列表的输出格式，并根据检查结果更新 Passed。
func (r *DeployPrecheckResult) Normalize() {
	if r.UndefinedVars == nil {
		r.UndefinedVars = []UndefinedEnvVar{}
	}
	if r.MissingRequiredClusterAddons == nil {
		r.MissingRequiredClusterAddons = []ClusterAddonReference{}
	}
	if r.UnsupportedComponents == nil {
		r.UnsupportedComponents = []string{}
	}
	r.Passed = len(r.UndefinedVars) == 0 &&
		len(r.MissingRequiredClusterAddons) == 0 &&
		len(r.UnsupportedComponents) == 0
}

// UndefinedEnvVar 未定义的环境变量
type UndefinedEnvVar struct {
	// Key 变量名
	Key string `json:"key" yaml:"key"`
	// Sources 引用来源列表
	Sources []EnvVarSource `json:"sources" yaml:"sources"`
}

// EnvVarSource 环境变量引用来源
type EnvVarSource struct {
	// Type 来源类型（configFile / startCommand 等）
	Type string `json:"type" yaml:"type"`
	// Name 来源名称（配置文件名等）
	Name string `json:"name" yaml:"name"`
}
