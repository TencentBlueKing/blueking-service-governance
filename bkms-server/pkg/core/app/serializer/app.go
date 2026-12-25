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

// Package serializer defines Gin input and output serializers for app APIs.
package serializer

import (
	"time"

	"github.com/samber/lo"

	build "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/overview"
	deploystatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/status"
	_ "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/validators" // register global validators
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	envvartypes "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars/types"
)

// -----------------------------------------------------------------------------
// Path inputs
//
// These serializers only bind Gin URI parameters. Resource existence and
// permission checks stay in handler / perm helpers because they need registry and
// request context.
// -----------------------------------------------------------------------------

// EmptyOutput is the JSON response for APIs that return no data.
type EmptyOutput struct{}

// WorkspaceURIInput is the path input for APIs scoped by workspace.
type WorkspaceURIInput struct {
	// 工作空间 ID
	WorkspaceID string `uri:"workspaceID" binding:"required,uri_slug"`
}

// AppURIInput is the path input for APIs scoped by application.
type AppURIInput struct {
	// 应用 ID
	AppID string `uri:"appID" binding:"required,uri_slug"`
}

// -----------------------------------------------------------------------------
// CreateApp
// -----------------------------------------------------------------------------

// CreateAppInput is the JSON body for creating an application.
type CreateAppInput struct {
	// 应用名称. 长度范围 1~63 个字符，以小写字母开头，可包含小写字母、数字、中划线，不能以中划线结尾
	Name string `json:"name" binding:"required,app_id"`
	// 应用 ID. 应用在全局范围内的唯一标识，默认情况下基于 name 自动生成，在 name 后追加后缀。
	// 长度范围 1~63 个字符，以小写字母开头，可包含小写字母、数字、中划线，不能以中划线结尾
	ID string `json:"id" binding:"required,app_id"`
	// 应用类型
	Type string `json:"type" binding:"required,oneof=trpc taf helm agones"`
	// 构建配置
	BuildConfig *BuildConfigInput `json:"buildConfig" binding:"required"`
	// Helm 应用描述规范（type 为 helm/agones 时需要）
	HelmSpec *HelmSpecInput `json:"helmSpec"`
	// 应用模型规范（type 为 trpc/taf 时需要）
	AppModelSpec *AppModelSpecInput `json:"appModelSpec"`
}

// CreateAppOutput is the response for creating an application.
type CreateAppOutput struct {
	Data *AppOutputObj `json:"data"`
}

// AppOutputObj is the basic app output after creation.
type AppOutputObj struct {
	// 应用 ID
	ID string `json:"id"`
	// 工作空间 ID
	WorkspaceID string `json:"workspaceID"`
	// 应用名称
	Name string `json:"name"`
	// 应用类型
	Type string `json:"type"`
	// 应用显示名称
	DisplayName string `json:"displayName"`
}

// FromModel fills output fields from an Application model.
func (o *AppOutputObj) FromModel(app *bkmsapp.Application) *AppOutputObj {
	*o = AppOutputObj{
		ID:          app.ID,
		WorkspaceID: app.WorkspaceID,
		Name:        app.Name,
		Type:        app.Type,
		DisplayName: app.DisplayName,
	}
	return o
}

// -----------------------------------------------------------------------------
// GetAppIDAutoSuffix
// -----------------------------------------------------------------------------

// GetAppIDAutoSuffixOutput is the response for getting app ID auto suffix.
type GetAppIDAutoSuffixOutput struct {
	// 后缀字符串
	Suffix string `json:"suffix"`
}

// -----------------------------------------------------------------------------
// GetApp
// -----------------------------------------------------------------------------

// GetAppOutput is the response for getting app detail.
type GetAppOutput struct {
	Data *AppDetailOutputObj `json:"data"`
}

// AppDetailOutputObj is the detailed app output.
type AppDetailOutputObj struct {
	// 应用 ID
	ID string `json:"id"`
	// 工作空间 ID
	WorkspaceID string `json:"workspaceID"`
	// 应用名称
	Name string `json:"name"`
	// 应用类型
	Type string `json:"type"`
	// 应用显示名称
	DisplayName string `json:"displayName"`
	// 编程语言（兼容投影：优先 Application.Language，否则 TrpcSpec）
	Language string `json:"language,omitempty"`
	// 框架（兼容投影：优先 Application.Framework，否则由旧 type 推导）
	Framework string `json:"framework,omitempty"`
	// 可见标准环境名称；未配置时为空数组
	VisibleEnvNames []string `json:"visibleEnvNames"`
	// 创建人
	Creator string `json:"creator"`
	// 构建配置
	BuildConfig *BuildConfigOutputObj `json:"buildConfig,omitempty"`
	// Helm 应用描述规范
	HelmSpec *HelmSpecOutputObj `json:"helmSpec,omitempty"`
	// 应用模型规范
	AppModelSpec *AppModelSpecOutputObj `json:"appModelSpec,omitempty"`
}

// FrameworkSpecView 为应用详情接口回填旧 trpcSpec / tafSpec 字段的视图。
// 字段来自应用栈和框架配置 def，不依赖旧 appModel.Workload.TrpcConfig / TafConfig。
//
// Deprecated: bkmsApp 迁移兼容，所有客户端改读 framework、language 与框架配置 def 后删除。
type FrameworkSpecView struct {
	Framework   string
	Language    string
	FileName    string
	FilePath    string
	FileContent string
}

// FromModel fills output fields from app detail models.
// frameworkSpec 为旧 trpcSpec / tafSpec 字段的兼容视图，详见 FrameworkSpecView。
func (o *AppDetailOutputObj) FromModel(
	app *bkmsapp.Application,
	buildConfig *build.AppBuildConfig,
	appModel *appmodel.AppModel,
	components []ComponentOutputObj,
	frameworkSpec FrameworkSpecView,
) *AppDetailOutputObj {
	*o = AppDetailOutputObj{
		ID:              app.ID,
		WorkspaceID:     app.WorkspaceID,
		Name:            app.Name,
		Type:            app.Type,
		DisplayName:     app.DisplayName,
		Language:        app.DisplayLanguage(),
		Framework:       app.DisplayFramework(),
		VisibleEnvNames: lo.Ternary(app.VisibleEnvNames == nil, []string{}, app.VisibleEnvNames),
		Creator:         app.Creator,
		BuildConfig:     new(BuildConfigOutputObj).FromModel(buildConfig),
		HelmSpec:        new(HelmSpecOutputObj).FromModel(app.HelmSpec),
	}
	if appModel != nil {
		o.AppModelSpec = new(AppModelSpecOutputObj).FromModel(appModel, components, frameworkSpec)
	}
	return o
}

// -----------------------------------------------------------------------------
// AppModelSpec (shared between trpc/taf)
// -----------------------------------------------------------------------------

// AppModelSpecInput is the app model spec input (for trpc/taf apps).
// TODO(bkmsApp-compat): 仅用于旧 POST /apps（type=trpc/taf）与 PUT /apps/:appID/{trpc,taf}-spec；
// bkmsApp 已改用 BKMSAppModelSpecInput，移除旧路由兼容层时一并删除。
type AppModelSpecInput struct {
	// 容器启动命令
	Command []string `json:"command"`
	// 容器启动参数
	Args []string `json:"args"`
	// 容器启动脚本，以 /bin/sh 执行，与 command、args 互斥，不能为纯空白；开发模式下 tRPC 应用需在脚本中以绝对路径启动二进制
	ShCommand string `json:"shCommand"`
	// 容器环境变量，仅创建应用时生效；更新 tRPC/TAF Spec 时为兼容旧客户端接收但忽略
	EnvVars []VariableInput `json:"envVars"`
	// tRPC 框架配置
	TrpcSpec *TrpcSpecInput `json:"trpcSpec"`
	// TAF 框架配置
	TafSpec *TafSpecInput `json:"tafSpec"`
}

// VariableInput is the env var input.
type VariableInput struct {
	// 变量名
	Key string `json:"key" binding:"required,envvar_key"`
	// 变量值
	Value string `json:"value"`
	// 变量描述
	Description string `json:"description"`
	// 是否敏感
	IsSensitive bool `json:"isSensitive"`
}

// AppModelSpecOutputObj is the app model spec output.
type AppModelSpecOutputObj struct {
	// 容器启动命令
	Command []string `json:"command"`
	// 容器启动参数
	Args []string `json:"args"`
	// 容器启动脚本，以 /bin/sh 执行
	ShCommand string `json:"shCommand"`
	// 容器环境变量
	EnvVars []VariableOutputObj `json:"envVars"`
	// 应用组件
	Components []ComponentOutputObj `json:"components"`
	// tRPC 框架配置
	TrpcSpec *TrpcSpecOutputObj `json:"trpcSpec,omitempty"`
	// TAF 框架配置
	TafSpec *TafSpecOutputObj `json:"tafSpec,omitempty"`
	// 框架扩展配置，仅 bkmsApp 应用返回
	FrameworkConfig *map[string]any `json:"frameworkConfig,omitempty"`
}

// VariableOutputObj is the env var output.
type VariableOutputObj struct {
	// 变量名
	Key string `json:"key"`
	// 变量值
	Value string `json:"value"`
	// 变量描述
	Description string `json:"description"`
	// 是否敏感
	IsSensitive bool `json:"isSensitive"`
}

// ComponentOutputObj is the component output.
type ComponentOutputObj struct {
	// 组件名称
	Name string `json:"name"`
	// 组件类型
	Type string `json:"type"`
	// 组件版本
	Version string `json:"version"`
	// 组件属性
	Properties map[string]any `json:"properties"`
	// 引用的空间组件名
	RefWorkspaceCompName string `json:"refWorkspaceCompName,omitempty"`
	// 组件生效范围类型
	ScopeType string `json:"scopeType"`
	// 组件生效的环境列表
	ScopeEnvNames []string `json:"scopeEnvNames"`
}

// FromModel fills output fields from appmodel data.
// frameworkSpec 为旧 trpcSpec / tafSpec 字段的兼容视图，按 framework 回填对应结构，详见 FrameworkSpecView。
func (o *AppModelSpecOutputObj) FromModel(
	am *appmodel.AppModel,
	components []ComponentOutputObj,
	frameworkSpec FrameworkSpecView,
) *AppModelSpecOutputObj {
	if am == nil {
		return nil
	}
	*o = AppModelSpecOutputObj{
		Command:   emptySliceIfNil(am.Workload.Command),
		Args:      emptySliceIfNil(am.Workload.Args),
		ShCommand: am.Workload.ShCommand,
	}
	o.Components = normalizeComponentOutputs(components)
	o.EnvVars = make([]VariableOutputObj, 0, len(am.Workload.EnvVars))
	for _, v := range am.Workload.EnvVars {
		value := v.Value
		if v.IsSensitive {
			value = envvartypes.SensitiveValueMask
		}
		o.EnvVars = append(o.EnvVars, VariableOutputObj{
			Key:         v.Key,
			Value:       value,
			Description: v.Description,
			IsSensitive: v.IsSensitive,
		})
	}
	switch frameworkSpec.Framework {
	case appruntime.FrameworkTRPC:
		o.TrpcSpec = &TrpcSpecOutputObj{
			Language:    frameworkSpec.Language,
			FileName:    frameworkSpec.FileName,
			FilePath:    frameworkSpec.FilePath,
			FileContent: frameworkSpec.FileContent,
		}
	case appruntime.FrameworkTAF:
		o.TafSpec = &TafSpecOutputObj{
			FileName:    frameworkSpec.FileName,
			FilePath:    frameworkSpec.FilePath,
			FileContent: frameworkSpec.FileContent,
		}
	}
	if cfg, ok := am.Workload.GetFrameworkConfig(); ok {
		o.FrameworkConfig = &cfg
	}
	return o
}

func normalizeComponentOutputs(components []ComponentOutputObj) []ComponentOutputObj {
	output := make([]ComponentOutputObj, 0, len(components))
	for _, comp := range components {
		// ScopeEnvNames 可能为 nil，导致 JSON 输出为 null，不符合预期，需转换为空数组。
		comp.ScopeEnvNames = emptySliceIfNil(comp.ScopeEnvNames)
		output = append(output, comp)
	}
	return output
}

// -----------------------------------------------------------------------------
// ResolveApp
// -----------------------------------------------------------------------------

// ResolveAppURIInput is the path input for resolving an app by ID or name.
type ResolveAppURIInput struct {
	WorkspaceID string `uri:"workspaceID" binding:"required,uri_slug"`
	App         string `uri:"app" binding:"required"`
}

// ResolveAppOutput is the response for resolving an app.
type ResolveAppOutput struct {
	Data *ResolveAppOutputObj `json:"data"`
}

// ResolveAppOutputObj is the resolved app info.
type ResolveAppOutputObj struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// -----------------------------------------------------------------------------
// ListApps
// -----------------------------------------------------------------------------

// ListAppsQueryInput is the query input for listing apps in a workspace.
// 单个 Workspace 下的应用列表较少, 且 AppInfo 不会返回太多内容，因此不设置分页。
// [bkms-cli 使用] 避免破坏性修改。
type ListAppsQueryInput struct {
	// 应用名, 选填, 传入时根据 appName 进行过滤
	AppName string `form:"appName"`
}

// ListAppsOutput is the response for listing apps.
type ListAppsOutput struct {
	Data []*AppInfoOutputObj `json:"data"`
}

// AppInfoOutputObj is the app info output for list APIs.
type AppInfoOutputObj struct {
	// 应用 ID
	ID string `json:"id"`
	// 工作空间 ID
	WorkspaceID string `json:"workspaceID"`
	// 应用名称
	Name string `json:"name"`
	// 应用类型
	Type string `json:"type"`
	// 应用显示名称
	DisplayName string `json:"displayName"`
	// 创建人
	Creator string `json:"creator"`
	// 创建时间
	CreatedAt time.Time `json:"createdAt"`
	// 应用使用的编程语言
	Language string `json:"language"`
	// 应用框架（trpc/taf/blank）；Helm/Agones 为空
	Framework string `json:"framework,omitempty"`
	// 应用部署的环境列表
	DeployedEnvs []*AppDeployedEnvOutputObj `json:"deployedEnvs"`
	// 应用最近一次成功写操作时间
	LastOperatedAt time.Time `json:"lastOperatedAt,omitempty,omitzero"`
	// 应用最近一次成功写操作的操作人
	LastOperator string `json:"lastOperator,omitempty"`
}

// FromModel fills output fields from an Application model.
func (o *AppInfoOutputObj) FromModel(
	app *bkmsapp.Application,
	deployedEnvs []deploystatus.AppDeployStatus,
	lastOperatedAt time.Time,
	lastOperator string,
) *AppInfoOutputObj {
	o.ID = app.ID
	o.WorkspaceID = app.WorkspaceID
	o.Name = app.Name
	o.Type = app.Type
	o.DisplayName = app.DisplayName
	o.Creator = app.Creator
	o.CreatedAt = app.CreatedAt
	o.Language = app.DisplayLanguage()
	o.Framework = app.DisplayFramework()
	o.DeployedEnvs = make([]*AppDeployedEnvOutputObj, 0, len(deployedEnvs))
	for i := range deployedEnvs {
		o.DeployedEnvs = append(o.DeployedEnvs, new(AppDeployedEnvOutputObj).FromModel(deployedEnvs[i]))
	}
	o.LastOperatedAt = lastOperatedAt
	o.LastOperator = lastOperator
	return o
}

// -----------------------------------------------------------------------------
// UpdateAppDisplayName
// -----------------------------------------------------------------------------

// UpdateAppDisplayNameInput is the JSON body for updating app display name.
type UpdateAppDisplayNameInput struct {
	// 待更新的应用显示名
	DisplayName string `json:"displayName" binding:"required"`
}

// -----------------------------------------------------------------------------
// UpdateAppVisibleEnvs
// -----------------------------------------------------------------------------

// UpdateAppVisibleEnvsInput is the JSON body for replacing visible standard env names.
type UpdateAppVisibleEnvsInput struct {
	// 可见标准环境名称，必填；显式传空数组表示清空配置
	VisibleEnvNames *[]string `json:"visibleEnvNames" binding:"required,unique,dive,uri_slug"`
}

// -----------------------------------------------------------------------------
// UpdateAppTrpcSpec / UpdateAppTafSpec
// -----------------------------------------------------------------------------

// UpdateAppModelSpecInput is the JSON body for updating app model spec (trpc/taf).
// TODO(bkmsApp-compat): 仅用于已废弃的 PUT /apps/:appID/{trpc,taf}-spec，移除旧路由兼容层时一并删除。
type UpdateAppModelSpecInput struct {
	// 应用模型规范
	AppModelSpec *AppModelSpecInput `json:"appModelSpec" binding:"required"`
}

// -----------------------------------------------------------------------------
// App deploy status API serializers
// -----------------------------------------------------------------------------

// BatchReleaseSummaryObj is the recorded progress of an ongoing batch release.
type BatchReleaseSummaryObj struct {
	// 当前批次序号，从 0 开始，-1 表示回滚，尚未进入批次或全部批次已走完时为 null
	CurrentBatchIndex *int64 `json:"currentBatchIndex"`
	// 发起部署时的策略快照中的批次总数
	TotalBatches int `json:"totalBatches"`
	// 当前批次状态：pending / updating / timed-paused / manual-paused / completed
	BatchPhase string `json:"batchPhase"`
}

// FromModel converts the batch release summary to its API representation.
func (o *BatchReleaseSummaryObj) FromModel(summary *deploystatus.BatchReleaseSummary) *BatchReleaseSummaryObj {
	if summary == nil {
		return nil
	}
	*o = BatchReleaseSummaryObj{
		CurrentBatchIndex: summary.CurrentBatchIndex,
		TotalBatches:      summary.TotalBatches,
		BatchPhase:        string(summary.BatchPhase),
	}
	return o
}

// AppDeployedEnvOutputObj is the JSON representation of an app's deployment status in one env or traffic lane.
// 结果可能来自标准环境，或来自当前应用拥有的特性环境。
type AppDeployedEnvOutputObj struct {
	// 环境 ID
	ID string `json:"id"`
	// 环境名称（英文标识）
	Name string `json:"name"`
	// 环境展示名称
	DisplayName string `json:"displayName"`
	// 环境类型（development / test / staging / production）
	Type string `json:"type"`
	// 环境类别（standard / feature）
	Kind string `json:"kind"`
	// 泳道名称，空字符串表示默认泳道
	TrafficLaneName string `json:"trafficLaneName"`
	// 部署状态
	DeployStatus string `json:"deployStatus"`
	// 分批发布摘要，随后台轮询更新，无进行中的分批发布时为 null
	BatchRelease *BatchReleaseSummaryObj `json:"batchRelease"`
	// 部署的镜像 Tag
	ImageTag string `json:"imageTag"`
}

// FromModel fills output fields from one deploy status row.
func (o *AppDeployedEnvOutputObj) FromModel(row deploystatus.AppDeployStatus) *AppDeployedEnvOutputObj {
	*o = AppDeployedEnvOutputObj{
		ID:              row.EnvID,
		Name:            row.EnvName,
		DisplayName:     row.EnvDisplayName,
		Type:            row.EnvType,
		Kind:            row.EnvKind,
		TrafficLaneName: row.TrafficLaneName,
		DeployStatus:    row.DeployStatus,
		BatchRelease:    new(BatchReleaseSummaryObj).FromModel(row.BatchRelease),
		ImageTag:        row.ImageTag,
	}
	return o
}

// GetAppDeployStatusesOutput is the JSON response for querying app deploy statuses.
type GetAppDeployStatusesOutput struct {
	// 应用部署的环境列表，包含标准环境和当前应用拥有的特性环境
	Data []*AppDeployedEnvOutputObj `json:"data"`
}

// -----------------------------------------------------------------------------
// App deploy overview API serializers
// -----------------------------------------------------------------------------

// DeployOverviewInstancesObj is running / expected / abnormal instance counts.
// Omitted (null) when the workload cannot be queried.
type DeployOverviewInstancesObj struct {
	// Ready Pod 数
	Running int32 `json:"running"`
	// 期望副本数（workload spec.replicas）
	Expected int32 `json:"expected"`
	// 存在但未 Ready 的 Pod 数，不含被驱逐的 Pod
	Abnormal int32 `json:"abnormal"`
}

// FromModel fills output fields from instance counts.
func (o *DeployOverviewInstancesObj) FromModel(counts *overview.InstanceCounts) *DeployOverviewInstancesObj {
	if counts == nil {
		return nil
	}
	*o = DeployOverviewInstancesObj{
		Running:  counts.Running,
		Expected: counts.Expected,
		Abnormal: counts.Abnormal,
	}
	return o
}

// DeployOverviewResourcesObj is cluster GameDeployment main-container resource quantities (passthrough).
type DeployOverviewResourcesObj struct {
	// CPU limits（Kubernetes quantity 字符串），可选：未配置时不返回该字段
	CPULimits string `json:"cpuLimits,omitempty"`
	// CPU requests，可选：未配置时不返回该字段
	CPURequests string `json:"cpuRequests,omitempty"`
	// Memory limits，可选：未配置时不返回该字段
	MemoryLimits string `json:"memoryLimits,omitempty"`
	// Memory requests，可选：未配置时不返回该字段
	MemoryRequests string `json:"memoryRequests,omitempty"`
}

// FromModel fills output fields from cluster resource quantities.
func (o *DeployOverviewResourcesObj) FromModel(resources overview.ResourceSpec) *DeployOverviewResourcesObj {
	*o = DeployOverviewResourcesObj{
		CPULimits:      resources.CPULimits,
		CPURequests:    resources.CPURequests,
		MemoryLimits:   resources.MemoryLimits,
		MemoryRequests: resources.MemoryRequests,
	}
	return o
}

// DeployOverviewAutoscalingMetricObj is one GPA metric shown in deploy overview.
type DeployOverviewAutoscalingMetricObj struct {
	// 指标资源类型：cpu / memory
	Resource string `json:"resource"`
	// 平均使用率阈值（百分比）
	AverageUtilization int32 `json:"averageUtilization"`
}

// DeployOverviewAutoscalingObj is GPA config summary for one env row.
// Null when the env has no GPA config.
type DeployOverviewAutoscalingObj struct {
	// 是否启用
	Enabled bool `json:"enabled"`
	// 最小副本数
	MinReplicas int32 `json:"minReplicas"`
	// 最大副本数
	MaxReplicas int32 `json:"maxReplicas"`
	// 指标模式扩缩容指标列表，仅配置定时扩缩容时为空数组
	Metrics []DeployOverviewAutoscalingMetricObj `json:"metrics"`
	// 利用率计算基准：true 以 limits 为基准，false 以 requests 为基准
	ComputeByLimits bool `json:"computeByLimits"`
	// 集群 GPA CR 运行状态，可选：未启用 / CR 缺失 / 查询失败时为 null
	Status *DeployOverviewAutoscalingStatusObj `json:"status"`
}

// DeployOverviewAutoscalingStatusObj is the GPA CR runtime status (aligned with GPA detail API).
type DeployOverviewAutoscalingStatusObj struct {
	// 当前副本数
	CurrentReplicas int32 `json:"currentReplicas"`
	// 期望副本数
	DesiredReplicas int32 `json:"desiredReplicas"`
	// 上次扩缩容时间（RFC3339 字符串），可选：尚未发生扩缩容时为空字符串
	LastScaleTime string `json:"lastScaleTime"`
	// Phase：Active / Paused / Limited / Failed / Initializing / Unknown
	Phase string `json:"phase"`
	// 非 True condition 的汇总消息，可选：一切正常时为空字符串
	StatusMessage string `json:"statusMessage"`
}

// FromModel fills output fields from a GPA runtime status.
func (o *DeployOverviewAutoscalingStatusObj) FromModel(
	status *overview.AutoscalingStatus,
) *DeployOverviewAutoscalingStatusObj {
	if status == nil {
		return nil
	}
	*o = DeployOverviewAutoscalingStatusObj{
		CurrentReplicas: status.CurrentReplicas,
		DesiredReplicas: status.DesiredReplicas,
		LastScaleTime:   status.LastScaleTime,
		Phase:           status.Phase,
		StatusMessage:   status.StatusMessage,
	}
	return o
}

// FromModel fills output fields from a GPA config summary.
func (o *DeployOverviewAutoscalingObj) FromModel(info *overview.AutoscalingInfo) *DeployOverviewAutoscalingObj {
	if info == nil {
		return nil
	}
	metrics := make([]DeployOverviewAutoscalingMetricObj, 0, len(info.Metrics))
	for _, metric := range info.Metrics {
		metrics = append(metrics, DeployOverviewAutoscalingMetricObj{
			Resource:           metric.Resource,
			AverageUtilization: metric.AverageUtilization,
		})
	}
	*o = DeployOverviewAutoscalingObj{
		Enabled:         info.Enabled,
		MinReplicas:     info.MinReplicas,
		MaxReplicas:     info.MaxReplicas,
		Metrics:         metrics,
		ComputeByLimits: info.ComputeByLimits,
		Status:          new(DeployOverviewAutoscalingStatusObj).FromModel(info.Status),
	}
	return o
}

// DeployOverviewClusterObj is the env-bound BCS cluster shown in deploy overview.
// Base fields match env EnvClusterOutput; ClusterName is filled from BCS ListClustersByProject.
type DeployOverviewClusterObj struct {
	// 集群 ID
	ClusterID string `json:"clusterID"`
	// 集群类型
	ClusterType string `json:"clusterType"`
	// 集群命名空间
	Namespace string `json:"namespace"`
	// 项目 code
	ProjectCode string `json:"projectCode"`
	// 集群展示名（来自 BCS）；拉取失败时为空字符串
	ClusterName string `json:"clusterName"`
}

// FromModel fills output fields from overview cluster info.
func (o *DeployOverviewClusterObj) FromModel(cluster overview.ClusterInfo) *DeployOverviewClusterObj {
	*o = DeployOverviewClusterObj{
		ClusterID:   cluster.ClusterID,
		ClusterType: cluster.ClusterType,
		Namespace:   cluster.Namespace,
		ProjectCode: cluster.ProjectCode,
		ClusterName: cluster.ClusterName,
	}
	return o
}

// AppDeployOverviewEnvObj is one environment row in the deploy overview table.
type AppDeployOverviewEnvObj struct {
	// 环境 ID
	EnvID string `json:"envID"`
	// 环境名称（英文标识）
	EnvName string `json:"envName"`
	// 环境展示名称
	EnvDisplayName string `json:"envDisplayName"`
	// 环境类型（development / test / staging / production）
	EnvType string `json:"envType"`
	// 环境类别（standard / feature）
	EnvKind string `json:"envKind"`
	// 部署状态（原始枚举）
	DeployStatus string `json:"deployStatus"`
	// 默认泳道进行中的分批发布摘要，随后台轮询更新，无进行中的分批发布时为 null
	BatchRelease *BatchReleaseSummaryObj `json:"batchRelease"`
	// 部署的镜像 Tag；无部署记录时为空字符串
	ImageTag string `json:"imageTag"`
	// 环境绑定的业务集群信息
	Cluster *DeployOverviewClusterObj `json:"cluster"`
	// 实例数，可选：集群查询失败或缺少 workload 时为 null
	Instances *DeployOverviewInstancesObj `json:"instances"`
	// 自动扩缩容配置摘要，可选：无 GPA 配置时为 null
	Autoscaling *DeployOverviewAutoscalingObj `json:"autoscaling"`
	// 资源规格（集群 GameDeployment 主容器实际值）
	Resources DeployOverviewResourcesObj `json:"resources"`
	// 最近一次部署开始时间，可选：无部署记录时不返回该字段
	LastDeployStartedAt *time.Time `json:"lastDeployStartedAt,omitempty"`
}

// FromModel fills output fields from one deploy overview row.
func (o *AppDeployOverviewEnvObj) FromModel(row overview.EnvRow) *AppDeployOverviewEnvObj {
	*o = AppDeployOverviewEnvObj{
		EnvID:               row.EnvID,
		EnvName:             row.EnvName,
		EnvDisplayName:      row.EnvDisplayName,
		EnvType:             row.EnvType,
		EnvKind:             row.EnvKind,
		DeployStatus:        row.DeployStatus,
		BatchRelease:        new(BatchReleaseSummaryObj).FromModel(row.BatchRelease),
		ImageTag:            row.ImageTag,
		Cluster:             new(DeployOverviewClusterObj).FromModel(row.Cluster),
		Instances:           new(DeployOverviewInstancesObj).FromModel(row.Instances),
		Autoscaling:         new(DeployOverviewAutoscalingObj).FromModel(row.Autoscaling),
		Resources:           *new(DeployOverviewResourcesObj).FromModel(row.Resources),
		LastDeployStartedAt: row.LastDeployStartedAt,
	}
	return o
}

// GetAppDeployOverviewOutput is the JSON response for querying app deploy overview.
type GetAppDeployOverviewOutput struct {
	// 已关联（AppIDs）环境行
	Data []*AppDeployOverviewEnvObj `json:"data"`
}

// FromModel fills output fields from a deploy overview result.
func (o *GetAppDeployOverviewOutput) FromModel(result *overview.Result) *GetAppDeployOverviewOutput {
	if result == nil {
		o.Data = []*AppDeployOverviewEnvObj{}
		return o
	}
	envs := make([]*AppDeployOverviewEnvObj, 0, len(result.Envs))
	for i := range result.Envs {
		envs = append(envs, new(AppDeployOverviewEnvObj).FromModel(result.Envs[i]))
	}
	o.Data = envs
	return o
}

func emptySliceIfNil[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
