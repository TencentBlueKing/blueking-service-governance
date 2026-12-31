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

package client

const (
	// EnvKindStandard 标准环境类别
	EnvKindStandard = "standard"
	// EnvKindFeature 特性环境类别
	EnvKindFeature = "feature"
)

const (
	// FeatureEnvNsTypeIndependent 特性环境新建独立的命名空间
	FeatureEnvNsTypeIndependent = "independent"
	// FeatureEnvNsTypeShared 特性环境沿用来源环境的命名空间，资源名带平台生成的前缀
	FeatureEnvNsTypeShared = "shared"

	// FeatureEnvApmBindModeSource 特性环境关联来源环境的 APM
	FeatureEnvApmBindModeSource = "source"
	// FeatureEnvApmBindModeNone 特性环境不关联 APM
	FeatureEnvApmBindModeNone = "none"
)

// Env 环境。表格仅展示核心字段，JSON/YAML/JQ 保留完整信息。
type Env struct {
	ID          string          `json:"id" yaml:"id" table:"-"`
	Name        string          `json:"name" yaml:"name"`
	DisplayName string          `json:"displayName" yaml:"displayName"`
	Type        string          `json:"type" yaml:"type"`
	Description string          `json:"description,omitempty" yaml:"description,omitempty" table:"-"`
	CreatedAt   string          `json:"createdAt" yaml:"createdAt" table:"-"`
	UpdatedAt   string          `json:"updatedAt" yaml:"updatedAt" table:"-"`
	Cluster     *EnvClusterInfo `json:"cluster" yaml:"cluster" table:"-"`
	// Status 环境就绪状态：Ready / NotReady。
	Status string `json:"status" yaml:"status"`
	// Kind 环境类别：standard / feature，区别于部署阶段 Type。
	Kind string `json:"kind,omitempty" yaml:"kind,omitempty"`
	// OwnerAppID 特性环境所属应用 ID，仅特性环境返回。
	OwnerAppID string `json:"ownerAppID,omitempty" yaml:"ownerAppID,omitempty" table:"-"`
	// SourceEnvID 创建特性环境时的来源标准环境 ID，仅特性环境返回。
	SourceEnvID string `json:"sourceEnvID,omitempty" yaml:"sourceEnvID,omitempty" table:"-"`
	// NsSharing 命名空间共享信息，仅与其他环境共用命名空间时返回。
	NsSharing *EnvNsSharing `json:"nsSharing,omitempty" yaml:"nsSharing,omitempty" table:"-"`
}

// EnvNsSharing 环境的命名空间共享配置
type EnvNsSharing struct {
	// ResPrefix 资源名前缀，用于区分同一命名空间内不同环境的资源。
	ResPrefix string `json:"resPrefix" yaml:"resPrefix"`
}

// EnvClusterInfo 环境运行时配置（集群信息）
type EnvClusterInfo struct {
	ClusterID   string `json:"clusterID" yaml:"clusterID"`
	ClusterType string `json:"clusterType" yaml:"clusterType"`
	Namespace   string `json:"namespace" yaml:"namespace"`
	ProjectCode string `json:"projectCode" yaml:"projectCode"`
	// IsFederation 是否为 BCS 联邦 Host 集群。
	IsFederation bool `json:"isFederation" yaml:"isFederation"`
	// IsShared 是否为共享集群，仅集群由空间接入时服务端才会标记。
	IsShared bool `json:"isShared" yaml:"isShared"`
}

// ListEnvsRespData 获取环境列表返回数据
type ListEnvsRespData struct {
	Data []Env `json:"data"`
}

// GetEnvRespData 获取环境详情返回数据
type GetEnvRespData struct {
	Data Env `json:"data"`
}

// CreateEnvBody 创建环境请求体
type CreateEnvBody struct {
	Name        string      `json:"name" yaml:"name"`
	DisplayName string      `json:"displayName" yaml:"displayName"`
	Type        string      `json:"type" yaml:"type"`
	Description string      `json:"description,omitempty" yaml:"description,omitempty"`
	Cluster     *EnvCluster `json:"cluster" yaml:"cluster"`
}

// CreateFeatureEnvBody 创建特性环境的请求体，名称及命名空间由服务端生成。
type CreateFeatureEnvBody struct {
	// DisplayName 用户指定的展示名称。
	DisplayName string `json:"displayName"`
	// SourceEnvID 来源标准环境 ID。
	SourceEnvID string `json:"sourceEnvID"`
	// CopyEnvVars 是否复制来源环境的自定义环境变量，未设置时服务端默认不复制。
	CopyEnvVars bool `json:"copyEnvVars,omitempty"`
	// ApmBindMode APM 关联方式：source 关联来源环境的 APM；none 不关联。未设置时服务端默认 source。
	ApmBindMode string `json:"apmBindMode,omitempty"`
	// NsType 命名空间类型：independent 新建独立命名空间；shared 沿用来源环境的命名空间。
	NsType string `json:"nsType,omitempty"`
}

// EnvCluster 创建环境时的集群配置
type EnvCluster struct {
	ClusterID   string `json:"clusterID" yaml:"clusterID"`
	ClusterType string `json:"clusterType" yaml:"clusterType"`
	Namespace   string `json:"namespace" yaml:"namespace"`
}

// CreateEnvRespData 创建环境返回数据
// server 只返回 {"data": {"id": "..."}}
type CreateEnvRespData struct {
	Data struct {
		ID string `json:"id"`
	} `json:"data"`
}

// UpdateEnvBasicInfoBody 更新环境基本信息请求体
type UpdateEnvBasicInfoBody struct {
	DisplayName string `json:"displayName,omitempty" yaml:"displayName,omitempty"`
	// Type 环境类型，可选值：development | test | staging | production
	Type string `json:"type,omitempty" yaml:"type,omitempty"`
}

// WorkspaceApm 工作空间下的 APM 实例及环境绑定信息
type WorkspaceApm struct {
	// ApmID APM ID
	ApmID string `json:"apmID" yaml:"apmID"`
	// Type APM 类型：环境类型或 custom
	Type string `json:"type" yaml:"type"`
	// BkBizID 蓝鲸监控业务 ID
	BkBizID string `json:"bkBizID" yaml:"bkBizID" table:"-"`
	// Token APM 采集 token
	Token string `json:"token" yaml:"token" table:"-"`
	// Name APM 名称
	Name string `json:"name" yaml:"name"`
	// Description APM 描述
	Description string `json:"description" yaml:"description" table:"-"`
	// Creator 创建人
	Creator string `json:"creator" yaml:"creator" table:"-"`
	// CreatedAt 创建时间
	CreatedAt *string `json:"createdAt" yaml:"createdAt" table:"-"`
	// MetricEnabled 是否开启指标上报
	MetricEnabled bool `json:"metricEnabled" yaml:"metricEnabled" table:"-"`
	// TraceEnabled 是否开启调用链上报
	TraceEnabled bool `json:"traceEnabled" yaml:"traceEnabled" table:"-"`
	// LogEnabled 是否开启日志上报
	LogEnabled bool `json:"logEnabled" yaml:"logEnabled" table:"-"`
	// ProfilingEnabled 是否开启性能分析上报
	ProfilingEnabled bool `json:"profilingEnabled" yaml:"profilingEnabled" table:"-"`
	// AssociatedEnvs APM 关联的环境列表
	AssociatedEnvs []ApmEnvInfo `json:"associatedEnvs" yaml:"associatedEnvs"`
}

// ListWorkspaceApmsRespData 获取工作空间 APM 列表返回数据
type ListWorkspaceApmsRespData struct {
	Data struct {
		Count   string         `json:"count"`
		Results []WorkspaceApm `json:"results"`
	} `json:"data"`
}

// EnvApmTelemetry 环境绑定 APM 的数据上报开关状态
type EnvApmTelemetry struct {
	// ApmID APM ID
	ApmID string `json:"apmID" yaml:"apmID"`
	// ApmName APM 名称
	ApmName string `json:"apmName" yaml:"apmName"`
	// MetricEnabled 是否开启指标上报
	MetricEnabled bool `json:"metricEnabled" yaml:"metricEnabled"`
	// LogEnabled 是否开启日志上报
	LogEnabled bool `json:"logEnabled" yaml:"logEnabled"`
	// TraceEnabled 是否开启调用链上报
	TraceEnabled bool `json:"traceEnabled" yaml:"traceEnabled"`
	// ProfilingEnabled 是否开启性能分析上报
	ProfilingEnabled bool `json:"profilingEnabled" yaml:"profilingEnabled"`
	// AssociatedEnvs APM 关联的环境列表
	AssociatedEnvs []ApmEnvInfo `json:"associatedEnvs" yaml:"associatedEnvs"`
}

// ApmEnvInfo APM 关联环境信息
type ApmEnvInfo struct {
	EnvID   string `json:"envID" yaml:"envID"`
	EnvName string `json:"envName" yaml:"envName"`
}

// GetEnvApmTelemetryRespData 查询环境 APM 数据上报状态返回数据
type GetEnvApmTelemetryRespData struct {
	Data EnvApmTelemetry `json:"data"`
}

// UpdateEnvApmTelemetryBody 变更环境 APM 数据上报开关请求体
type UpdateEnvApmTelemetryBody struct {
	// Type 数据类型：metric | log | trace | profiling
	Type string `json:"type"`
	// Enabled 目标状态
	Enabled bool `json:"enabled"`
}

// UpdateEnvApmTelemetryResult 变更环境 APM 数据上报开关结果
type UpdateEnvApmTelemetryResult struct {
	// Type 变更的数据类型
	Type string `json:"type"`
	// Enabled 目标状态
	Enabled bool `json:"enabled"`
	// Changed 是否实际发生了状态变更
	Changed bool `json:"changed"`
	// Telemetry 最新数据上报开关状态
	Telemetry *EnvApmTelemetry `json:"telemetry"`
}

// UpdateEnvApmTelemetryRespData 变更环境 APM 数据上报开关返回数据
type UpdateEnvApmTelemetryRespData struct {
	Data UpdateEnvApmTelemetryResult `json:"data"`
}
