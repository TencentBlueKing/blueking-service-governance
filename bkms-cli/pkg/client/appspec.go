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

// --- AppSpec types ---

// AppSpecSectionName defines the section name type for AppSpec.
type AppSpecSectionName string

const (
	// AppSpecSectionResources 资源规格配置（副本数、CPU/内存 requests/limits）
	AppSpecSectionResources AppSpecSectionName = "resources"
	// AppSpecSectionUpdateStrategy 滚动更新策略（maxSurge / maxUnavailable）
	AppSpecSectionUpdateStrategy AppSpecSectionName = "update-strategy"
	// AppSpecSectionLifecycle 容器生命周期钩子（postStart / preStop）
	AppSpecSectionLifecycle AppSpecSectionName = "lifecycle"
	// AppSpecSectionProbe 健康探针配置（liveness / readiness / startup）
	AppSpecSectionProbe AppSpecSectionName = "probe"
	// AppSpecSectionLabels 工作负载自定义标签
	AppSpecSectionLabels AppSpecSectionName = "labels"
	// AppSpecSectionAnnotations 工作负载自定义注解
	AppSpecSectionAnnotations AppSpecSectionName = "annotations"
	// AppSpecSectionTkeRouteEni VPC 网络模式（underlay IP），启用后 Pod 获得 VPC IP，可以跨 VPC 互相访问。
	AppSpecSectionTkeRouteEni AppSpecSectionName = "tke-route-eni"
	// AppSpecSectionDevMode 开发模式，允许运行时热更新二进制；仅支持环境级配置，无 default 接口
	AppSpecSectionDevMode AppSpecSectionName = "dev-mode"
)

// AppDetail represents the app detail response from GET /apps/:appID.
type AppDetail struct {
	Type         string        `json:"type"`
	Framework    string        `json:"framework"`
	Language     string        `json:"language"`
	AppModelSpec *AppModelSpec `json:"appModelSpec"`
}

// AppModelSpec represents the appModelSpec field in app detail.
type AppModelSpec struct {
	Command    []string         `json:"command"`
	Args       []string         `json:"args"`
	ShCommand  string           `json:"shCommand"`
	Components []AppComponent   `json:"components"`
	TrpcSpec   *TrpcSpec        `json:"trpcSpec,omitempty"`
	TafSpec    *TafSpec         `json:"tafSpec,omitempty"`
	EnvVars    []AppModelEnvVar `json:"envVars"`
	// FrameworkConfig 框架扩展配置，仅 bkmsApp 应用返回
	FrameworkConfig map[string]any `json:"frameworkConfig,omitempty"`
}

// AppModelEnvVar 内联在应用模型 Spec 中的环境变量（对应 server 的 VariableOutputObj）
type AppModelEnvVar struct {
	Key         string `json:"key" yaml:"key"`
	Value       string `json:"value" yaml:"value"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	IsSensitive bool   `json:"isSensitive" yaml:"isSensitive"`
}

// TrpcSpec tRPC 框架配置
type TrpcSpec struct {
	Language    string `json:"language"`
	FileName    string `json:"fileName"`
	FilePath    string `json:"filePath"`
	FileContent string `json:"fileContent,omitempty"`
}

// TafSpec TAF 框架配置
type TafSpec struct {
	FileName    string `json:"fileName"`
	FilePath    string `json:"filePath"`
	FileContent string `json:"fileContent,omitempty"`
}

// GetAppDetailRespData is the response wrapper for GetAppDetail.
type GetAppDetailRespData struct {
	Data *AppDetail `json:"data"`
}

// --- Section output types (确定类型，不再使用 json.RawMessage) ---

// ResourcesConfig 资源规格配置
type ResourcesConfig struct {
	Replicas       *int32  `json:"replicas"`
	CPURequests    *string `json:"cpuRequests"`
	CPULimits      *string `json:"cpuLimits"`
	MemoryRequests *string `json:"memoryRequests"`
	MemoryLimits   *string `json:"memoryLimits"`
}

// UpdateStrategyConfig 更新策略配置
type UpdateStrategyConfig struct {
	MaxSurge       *string `json:"maxSurge"`
	MaxUnavailable *string `json:"maxUnavailable"`
}

// LifecycleConfig 生命周期配置
type LifecycleConfig struct {
	PostStart                     *LifecycleHandlerConfig `json:"postStart,omitempty"`
	PreStop                       *LifecycleHandlerConfig `json:"preStop,omitempty"`
	TerminationGracePeriodSeconds *string                 `json:"terminationGracePeriodSeconds,omitempty"`
}

// LifecycleHandlerConfig 生命周期 handler 配置，与服务端 LifecycleHandlerOutput 的嵌套结构保持一致
type LifecycleHandlerConfig struct {
	// Type 处理器类型：EXEC 或 HTTP
	Type string                        `json:"type"`
	Exec *LifecycleExecActionConfig    `json:"exec,omitempty"`
	HTTP *LifecycleHTTPGetActionConfig `json:"http,omitempty"`
}

// LifecycleExecActionConfig 生命周期 Exec 动作配置
type LifecycleExecActionConfig struct {
	Command   []string `json:"command,omitempty"`
	ShCommand string   `json:"shCommand,omitempty"`
	// SleepSeconds 服务端为兼容 proto JSON，int64 以字符串形式返回
	SleepSeconds *string `json:"sleepSeconds,omitempty"`
}

// LifecycleHTTPGetActionConfig 生命周期 HTTP 动作配置
type LifecycleHTTPGetActionConfig struct {
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// ProbeConfig 探针配置
type ProbeConfig struct {
	Liveness  *ProbeItemConfig `json:"liveness,omitempty"`
	Readiness *ProbeItemConfig `json:"readiness,omitempty"`
	Startup   *ProbeItemConfig `json:"startup,omitempty"`
}

// ProbeItemConfig 单个探针配置
type ProbeItemConfig struct {
	Handler             *ProbeHandlerConfig `json:"probeHandler"`
	InitialDelaySeconds *int32              `json:"initialDelaySeconds"`
	TimeoutSeconds      *int32              `json:"timeoutSeconds"`
	PeriodSeconds       *int32              `json:"periodSeconds"`
	SuccessThreshold    *int32              `json:"successThreshold"`
	FailureThreshold    *int32              `json:"failureThreshold"`
}

// ProbeHandlerConfig 探针 handler 配置
type ProbeHandlerConfig struct {
	// Type 处理器类型：EXEC、HTTP 或 TCP
	Type      string            `json:"type"`
	Command   []string          `json:"command,omitempty"`
	ShCommand string            `json:"shCommand,omitempty"`
	URL       string            `json:"url,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Port      int32             `json:"port,omitempty"`
}

// LabelsConfig 标签配置
type LabelsConfig struct {
	Labels map[string]string `json:"labels,omitempty"`
}

// IsEmpty 判断是否为空配置。
func (c *LabelsConfig) IsEmpty() bool {
	return len(c.Labels) == 0
}

// AnnotationsConfig 注解配置
type AnnotationsConfig struct {
	Annotations map[string]string `json:"annotations,omitempty"`
}

// IsEmpty 判断是否为空配置。
func (c *AnnotationsConfig) IsEmpty() bool {
	return len(c.Annotations) == 0
}

// TkeRouteEniConfig underlay IP（TKE Route ENI / VPC-CNI）网络模式配置
type TkeRouteEniConfig struct {
	// Enabled 为 nil 表示未配置
	Enabled *bool `json:"enabled" yaml:"enabled"`
}
