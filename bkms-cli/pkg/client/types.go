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

// Package client provides API client interface and core domain models
package client

import (
	"context"
	"io"
)

// Client API 调用入口
type Client interface {
	// ---------- 鉴权 ----------

	// ValidateAccessToken 通过 AccessToken 获取用户名信息，校验 token 有效性
	ValidateAccessToken(accessToken string) (string, error)
	// ExchangeBkTicketForToken 使用 bk_ticket 兑换 access_token
	ExchangeBkTicketForToken(username, bkTicket string) (string, error)
	// DevModePublishPreflight 开发模式 Publish 预检，获取 publish 所需的全部上下文信息
	DevModePublishPreflight(
		ctx context.Context,
		appID, envName string,
		instanceIDs []string,
		publishAll bool,
	) (*DevModePreflightData, error)
	// ReportDevModePublish 上报开发模式发布结果
	ReportDevModePublish(
		ctx context.Context,
		appID, envName string,
		opts DevModePublishReportOptions,
	) error
	// ListDevModePublishRecords 获取开发模式发布记录列表（按环境名称、环境类型或记录 ID）
	ListDevModePublishRecords(
		ctx context.Context,
		appID string, query DevModePublishRecordsQuery,
	) ([]DevModePublishRecord, int64, error)
	// RestartDevModeProcesses 开发模式进程重启
	RestartDevModeProcesses(
		ctx context.Context,
		appID string,
		opts DevModeRestartOptions,
	) (*DevModeRestartData, error)

	// ---------- 工作空间 ----------

	// ListWorkspaces 获取工作空间列表
	ListWorkspaces(ctx context.Context, keyword string) ([]Workspace, error)
	// GetWorkspace 获取工作空间详情
	GetWorkspace(ctx context.Context, id string) (*Workspace, error)

	// ---------- 环境 ----------

	// ListEnvs 获取环境列表
	ListEnvs(ctx context.Context, workspaceID string) ([]Env, error)
	// ListAppEnvs 获取应用可用的标准环境及专属特性环境
	ListAppEnvs(ctx context.Context, appID string) ([]Env, error)
	// GetEnv 获取环境详情
	GetEnv(ctx context.Context, envID string) (*Env, error)
	// GetEnvByName 按工作空间和名称查询标准环境或特性环境
	GetEnvByName(ctx context.Context, workspaceID, envName string) (*Env, error)
	// CreateEnv 创建环境
	CreateEnv(ctx context.Context, workspaceID string, body CreateEnvBody) (string, error)
	// CreateFeatureEnv 从标准环境创建应用特性环境
	CreateFeatureEnv(ctx context.Context, appID string, body CreateFeatureEnvBody) (*Env, error)
	// UpdateEnvBasicInfo 更新环境基本信息（displayName / description）
	UpdateEnvBasicInfo(ctx context.Context, envID string, body UpdateEnvBasicInfoBody) error
	// DeleteEnv 删除环境
	DeleteEnv(ctx context.Context, envID string) error
	// ListWorkspaceApms 获取工作空间下的 APM 列表及环境绑定关系
	ListWorkspaceApms(ctx context.Context, workspaceID string) ([]WorkspaceApm, error)
	// GetEnvApmTelemetry 查询环境绑定 APM 的数据上报开关状态
	GetEnvApmTelemetry(ctx context.Context, envID string) (*EnvApmTelemetry, error)
	// UpdateEnvApmTelemetry 变更环境绑定 APM 的数据上报开关状态
	UpdateEnvApmTelemetry(
		ctx context.Context, envID string, body UpdateEnvApmTelemetryBody,
	) (*UpdateEnvApmTelemetryResult, error)

	// ---------- 应用 ----------

	// GetAppIDAutoSuffix 获取应用 ID 自动后缀
	GetAppIDAutoSuffix(ctx context.Context) (string, error)
	// ResolveApp 通过 ID 或 Name 解析应用，返回 appID
	ResolveApp(ctx context.Context, workspaceID, input string) (string, error)
	// ListApps 获取应用列表
	ListApps(ctx context.Context, workspaceID string) ([]AppMinimal, error)
	// GetAppMinimal 获取应用，过滤 ListApps 结果
	GetAppMinimal(ctx context.Context, workspaceID, appID string) (*AppMinimal, error)
	// GetApp 获取应用完整定义（含 BuildConfig / AppModelSpec）
	GetApp(ctx context.Context, appID string) (*AppFull, error)
	// CreateApp 创建 Helm / Agones 应用
	CreateApp(ctx context.Context, workspaceID string, body any) (*AppMinimal, error)
	// CreateBKMSApp 创建平台托管应用
	CreateBKMSApp(ctx context.Context, workspaceID string, body any) (*AppMinimal, error)
	// DeleteApp 删除应用
	DeleteApp(ctx context.Context, appID string) error
	// UpdateAppBuildConfig 更新应用构建配置
	UpdateAppBuildConfig(ctx context.Context, appID string, body AppBuildConfigUpdateBody) error
	// CreateAppBuild 执行应用构建
	CreateAppBuild(ctx context.Context, appID string, opts BuildOptions) error
	// ListBuildRecords 获取最近的应用构建记录（10 条）
	ListBuildRecords(ctx context.Context, appID, keyword string) ([]BuildRecord, error)
	// ListAppImages 获取应用镜像列表
	ListAppImages(ctx context.Context, appID, keyword string) ([]Image, error)
	// RefreshAppImages 手动刷新应用镜像快照
	RefreshAppImages(ctx context.Context, appID string) (*RefreshAppImagesResult, error)
	// PromoteAppImage 晋级应用镜像 tag
	PromoteAppImage(ctx context.Context, appID, tag string) error
	// GetRainbowTConf 获取应用的七彩石入口
	GetRainbowTConf(ctx context.Context, appID string) (*RainbowTConfOutput, error)
	// SetRainbowTConf 设置应用的七彩石入口（首次配置或修改）
	SetRainbowTConf(ctx context.Context, appID, rawURL string) (*RainbowTConfOutput, error)
	// UnsetRainbowTConf 删除应用的七彩石入口，应用回到未配置状态
	UnsetRainbowTConf(ctx context.Context, appID string) error

	// ---------- 应用配置文件 ----------

	// ListAppConfigFiles 获取应用配置文件列表
	ListAppConfigFiles(ctx context.Context, appID, envName string) ([]AppConfigFile, error)
	// GetAppConfigFileDetails 获取应用配置文件详情
	GetAppConfigFileDetails(ctx context.Context, appID, fileID string) (*AppConfigFileDetails, error)
	// CreateAppConfigFile 创建应用配置文件
	CreateAppConfigFile(ctx context.Context, appID string, opts CreateAppConfigFileOptions) (*AppConfigFile, error)
	// ListAppConfigFileVersions 获取应用配置文件历史版本列表
	ListAppConfigFileVersions(
		ctx context.Context, appID string, opts ListAppConfigFileVersionsOptions,
	) (*PaginatedAppConfigFileVersions, error)
	// GetAppConfigFileVersion 获取应用配置文件某个历史版本详情
	GetAppConfigFileVersion(ctx context.Context, appID, versionID string) (*AppConfigFileVersion, error)
	// DeleteAppConfigFileVersion 删除应用配置文件某个历史版本
	DeleteAppConfigFileVersion(ctx context.Context, appID, versionID string) error
	// RollbackAppConfigFileVersion 回滚到应用配置文件某个历史版本
	RollbackAppConfigFileVersion(
		ctx context.Context, appID, versionID string, opts RollbackAppConfigFileVersionOptions,
	) (*AppConfigFile, error)
	// UpdateAppConfigFileContent 更新应用配置文件 Content
	UpdateAppConfigFileContent(
		ctx context.Context, appID, fileID string, opts AppConfigFileContentOptions,
	) (*AppConfigFileContentUpdateResult, error)
	// UpdateAppConfigFileOverlayContent 更新应用配置文件 OverlayContent
	UpdateAppConfigFileOverlayContent(
		ctx context.Context, appID, fileID string, opts AppConfigFileContentOptions,
	) (*AppConfigFileContentUpdateResult, error)

	// ---------- 部署 ----------

	// CreateAppHelmDeploy 执行 Helm 应用部署
	CreateAppHelmDeploy(ctx context.Context, appID, envName string, opts HelmDeployOptions) error
	// ListHelmDeployRecords 获取最近的应用 Helm 部署记录（10 条）
	ListHelmDeployRecords(
		ctx context.Context, appID, envName, trafficLaneName, keyword string,
	) ([]HelmDeployRecord, error)
	// DeleteHelmDeploy 删除 Helm 部署
	DeleteHelmDeploy(ctx context.Context, appID, envName, deployID string) error

	// CreateBKMSAppDeploy 部署 bkmsApp 应用
	CreateBKMSAppDeploy(ctx context.Context, appID, envName string, opts BKMSAppDeployOptions) error
	// ListBKMSAppDeployRecords 获取 bkmsApp 应用部署记录列表
	ListBKMSAppDeployRecords(
		ctx context.Context, appID, envName, keyword, trafficLaneName string,
	) ([]BKMSAppDeployRecord, error)
	// DeleteBKMSAppDeploy 删除 bkmsApp 应用部署
	DeleteBKMSAppDeploy(ctx context.Context, appID, envName string) error
	// PreCheckBKMSAppDeploy bkmsApp 应用部署前检查
	PreCheckBKMSAppDeploy(ctx context.Context, appID, envName string) (*DeployPrecheckResult, error)
	// GetRolloutProgress 获取应用环境/泳道最新部署的 rollout 进度
	GetRolloutProgress(
		ctx context.Context, appID, envName, trafficLaneName string,
	) (*RolloutProgress, error)
	// OperateRollout 对进行中的 rollout 执行操作
	OperateRollout(ctx context.Context, appID, envName, trafficLaneName, action string) error

	// ---------- rollout 策略 ----------

	// ListRolloutStrategies 获取工作空间可用的 rollout 策略列表
	ListRolloutStrategies(ctx context.Context, workspaceID string) ([]RolloutStrategy, error)
	// GetRolloutStrategy 获取 rollout 策略详情
	GetRolloutStrategy(ctx context.Context, workspaceID, strategyID string) (*RolloutStrategy, error)

	// --- 通用 ---

	// GrayscaleUpdateInstance 灰度更新 AppModel 实例
	GrayscaleUpdateInstance(
		ctx context.Context, appID, envName, imageTag string, instanceIDs []string, updateStrategy string) error
	// BatchUpdateInstance 全量更新 AppModel 实例
	BatchUpdateInstance(ctx context.Context, appID, envName, imageTag, updateStrategy string) error
	// ListAppInstances 获取应用实例列表
	ListAppInstances(
		ctx context.Context,
		appID, envName string,
		opts ListAppInstancesOptions,
	) (*PaginatedInstances, error)
	// UpdateInstancePolaris 更新实例北极星权重/隔离状态
	UpdateInstancePolaris(ctx context.Context, appID, envName string, opts UpdateInstancePolarisOptions) error
	// BatchDeleteInstances 批量删除实例
	BatchDeleteInstances(ctx context.Context, appID, envName string, opts BatchDeleteInstancesOptions) error
	// ListAppInstanceLogs 获取应用实例（Pod）日志
	ListAppInstanceLogs(
		ctx context.Context,
		appID, envName, instanceID string,
		opts ListAppInstanceLogsOptions,
	) ([]LogEntry, error)
	// DownloadAppInstanceLogs 下载应用实例（Pod）日志
	DownloadAppInstanceLogs(
		ctx context.Context,
		appID, envName, instanceID string,
		opts DownloadAppInstanceLogsOptions,
	) (*DownloadAppInstanceLogsOutput, error)
	// ListEvents 获取应用环境事件列表
	ListEvents(
		ctx context.Context,
		appID, envName string,
		opts ListEventsOptions,
	) (*ListEventsOutput, error)

	// --- 管理命令 ---

	// ListTrpcAdminCmds 查询 Trpc 管理命令列表
	ListTrpcAdminCmds(ctx context.Context, appID, envName string, instanceIDs []string) ([]string, error)
	// ExecuteTrpcAdminCmd 执行 Trpc 管理命令
	ExecuteTrpcAdminCmd(
		ctx context.Context,
		appID, envName string,
		opts ExecuteTrpcAdminCmdOptions,
	) ([]AdminCmdResult, error)
	// ExecuteTafAdminCmd 执行 Taf 管理命令
	ExecuteTafAdminCmd(
		ctx context.Context,
		appID, envName string,
		opts ExecuteTafAdminCmdOptions,
	) ([]AdminCmdResult, error)

	// ---------- 北极星配置 ----------

	// ListAppPolarisConfigs 获取应用的北极星配置列表
	ListAppPolarisConfigs(ctx context.Context, appID string) ([]PolarisConfig, error)
	// CreateAppPolarisConfig 创建应用的北极星配置
	CreateAppPolarisConfig(ctx context.Context, appID string, body any) (string, error)
	// DeleteAppPolarisConfig 删除应用的北极星配置
	DeleteAppPolarisConfig(ctx context.Context, appID, configName string) error
	// PatchAppPolarisConfig 更新应用的北极星配置（部分更新）
	PatchAppPolarisConfig(ctx context.Context, appID, configName string, body any) error
	// UpdatePolarisConfigEnvWeight 更新北极星配置在指定环境下的全局默认权重（对该环境所有实例生效）
	UpdatePolarisConfigEnvWeight(ctx context.Context, appID, configName, envName string, weight int32) error

	// ---------- 自动扩缩容（GPA） ----------

	// GetAppEnvGPAConfig 获取应用在指定环境的 GPA 配置（含运行状态），未配置时返回 ErrGPAConfigNotFound
	GetAppEnvGPAConfig(ctx context.Context, appID, envName string) (*GPAConfig, error)

	// ---------- 应用 / 空间组件 ----------

	// ListWorkspaceComponents 获取工作空间组件列表
	ListWorkspaceComponents(ctx context.Context, workspaceID string) ([]WorkspaceComponent, error)
	// CreateAppComponent 添加应用组件，返回组件名称
	CreateAppComponent(ctx context.Context, appID string, body any) (string, error)
	// DeleteAppComponent 删除应用组件
	DeleteAppComponent(ctx context.Context, appID, compName string) error

	// ---------- 仪表盘 ----------

	// ListDashboardDirectoryTree 获取工作空间下的仪表盘目录树
	ListDashboardDirectoryTree(ctx context.Context, workspaceID string) ([]DashboardDirectoryItem, error)
	// ListAppDashboards 获取应用绑定的仪表盘列表
	ListAppDashboards(ctx context.Context, appID string) ([]AppDashboard, error)
	// CreateAppDashboard 创建应用仪表盘绑定
	CreateAppDashboard(ctx context.Context, appID, uid string) error
	// UpdateAppDashboard 更新应用仪表盘绑定
	UpdateAppDashboard(ctx context.Context, appID, uid string, opts UpdateAppDashboardOptions) error
	// DeleteAppDashboard 删除应用仪表盘绑定
	DeleteAppDashboard(ctx context.Context, appID, uid string) error

	// ---------- AppSpec ----------

	// GetAppDetail 获取应用详情（包含类型和启动命令）
	GetAppDetail(ctx context.Context, appID string) (*AppDetail, error)

	// GetAppSpecDefaultSection 获取应用默认 section 配置，result 传入具体类型指针接收结果
	GetAppSpecDefaultSection(ctx context.Context, appID string, section AppSpecSectionName, result any) error
	// GetAppSpecEnvEffectiveSection 获取应用环境生效 section 配置，result 传入具体类型指针接收结果
	GetAppSpecEnvEffectiveSection(
		ctx context.Context,
		appID, envName string,
		section AppSpecSectionName,
		result any,
	) error

	// SetAppSpecDefaultSection 设置应用默认 section 配置
	SetAppSpecDefaultSection(ctx context.Context, appID string, section AppSpecSectionName, body any) error
	// SetAppSpecEnvSection 设置应用环境 section 覆盖配置
	SetAppSpecEnvSection(ctx context.Context, appID, envName string, section AppSpecSectionName, body any) error
	// DeleteAppSpecEnvSection 删除应用环境 section 覆盖配置（恢复默认）
	DeleteAppSpecEnvSection(ctx context.Context, appID, envName string, section AppSpecSectionName) error
	// UpdateAppStartCommand 更新应用启动命令
	UpdateAppStartCommand(ctx context.Context, appID, appType string, body any) error

	// --- 实例端口转发 ---

	// CheckPortForwardPermission 预检 port-forward 权限（仅当 403 时返回错误）。
	CheckPortForwardPermission(
		ctx context.Context,
		appID, envName, instanceID string,
		remotePort, localPort int,
	) error
	// OpenPortForwardTunnel 打开应用实例端口转发隧道。
	OpenPortForwardTunnel(
		ctx context.Context,
		appID, envName string,
		opts PortForwardTunnelOptions,
	) (io.ReadWriteCloser, error)

	// ---------- 环境变量导入导出 ----------

	// ImportPublicEnvVars 导入公共环境变量
	ImportPublicEnvVars(ctx context.Context, workspaceID, filePath string) (*EnvVarImportResult, error)
	// ExportPublicEnvVars 导出公共环境变量
	ExportPublicEnvVars(ctx context.Context, workspaceID string) (string, error)
	// ImportEnvScopedEnvVars 导入单环境环境变量
	ImportEnvScopedEnvVars(ctx context.Context, envID, filePath string) (*EnvVarImportResult, error)
	// ExportEnvScopedEnvVars 导出单环境环境变量
	ExportEnvScopedEnvVars(ctx context.Context, envID string) (string, error)
	// ImportAppEnvVars 导入应用直接定义的环境变量
	ImportAppEnvVars(ctx context.Context, appID, filePath string) (*EnvVarImportResult, error)
	// ExportAppEnvVars 导出应用环境变量
	ExportAppEnvVars(ctx context.Context, appID string, opts ExportAppEnvVarsOptions) (string, error)

	// ---------- 环境变量导入预览 ----------

	// PreviewPublicEnvVars 预览公共环境变量导入
	PreviewPublicEnvVars(ctx context.Context, workspaceID, filePath string) (*EnvVarImportPreview, error)
	// PreviewEnvScopedEnvVars 预览单环境环境变量导入
	PreviewEnvScopedEnvVars(ctx context.Context, envID, filePath string) (*EnvVarImportPreview, error)
	// PreviewAppEnvVars 预览应用环境变量导入
	PreviewAppEnvVars(ctx context.Context, appID, filePath string) (*EnvVarImportPreview, error)

	// ---------- 环境变量 CRUD ----------

	// ListPublicEnvVars 获取公共环境变量列表
	ListPublicEnvVars(ctx context.Context, workspaceID string) ([]ScopedEnvVar, error)
	// ListEnvScopedEnvVars 获取指定环境下的环境变量详情列表（含冲突信息）
	ListEnvScopedEnvVars(ctx context.Context, envID string) ([]ScopedEnvVarDetailed, error)
	// CreateScopedEnvVar 创建公共作用域环境变量
	CreateScopedEnvVar(ctx context.Context, workspaceID string, opts CreateScopedEnvVarOptions) (*ScopedEnvVar, error)
	// UpdateScopedEnvVar 更新公共作用域环境变量
	UpdateScopedEnvVar(
		ctx context.Context,
		workspaceID, scopedEnvVarID string,
		opts UpdateScopedEnvVarOptions,
	) (*ScopedEnvVar, error)
	// DeleteScopedEnvVar 删除公共作用域环境变量
	DeleteScopedEnvVar(ctx context.Context, workspaceID, scopedEnvVarID string) error
	// ListAppDefinedEnvVars 获取应用直接定义的环境变量列表
	ListAppDefinedEnvVars(ctx context.Context, appID string) ([]AppDefinedEnvVar, error)
	// CreateAppDefinedEnvVar 创建应用直接定义的环境变量
	CreateAppDefinedEnvVar(
		ctx context.Context,
		appID string,
		opts CreateAppDefinedEnvVarOptions,
	) (*AppDefinedEnvVar, error)
	// UpdateAppDefinedEnvVar 更新应用直接定义的环境变量
	UpdateAppDefinedEnvVar(
		ctx context.Context,
		appID, key string,
		opts UpdateAppDefinedEnvVarOptions,
	) (*AppDefinedEnvVar, error)
	// DeleteAppDefinedEnvVar 删除应用直接定义的环境变量
	DeleteAppDefinedEnvVar(ctx context.Context, appID, key string) error
	// ListAppEnvVars 获取应用在某环境下最终生效的全部环境变量
	ListAppEnvVars(ctx context.Context, appID, envName string) ([]AppEnvVar, error)
}
