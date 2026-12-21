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

package config

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/pkg/errors"
)

// --------------------------- 蓝鲸平台接入 ---------------------------

// BkAppConfig 蓝鲸应用配置（可从开发者中心获取）
// 该配置将用于在调用蓝鲸 API 时进行身份认证
type BkAppConfig struct {
	Code   string `validate:"required"`
	Secret string `validate:"required"`
}

// AccountConfig.BackendType 的可选值
const (
	// AuthBackendBkTicket 使用 bk_ticket 完成用户认证
	AuthBackendBkTicket = "bk_ticket"
	// AuthBackendBkToken 使用 bk_token 完成用户认证
	AuthBackendBkToken = "bk_token"
)

// AccountConfig 是和用户账号鉴权、用户 Token 获取相关的配置项集合
type AccountConfig struct {
	// AuthBaseURL 是 auth 服务的基础 URL，通常由蓝鲸网关服务提供，usertoken 令牌相关功能使用。
	// 使用 SSM（见 SSMBaseURL）时不再需要，其余情况必填；多租户模式下强制使用 SSM，不走该地址
	AuthBaseURL string `validate:"omitempty,url"`
	// LoginURL 是登录页根地址（可带路径，协议按配置使用），用于拼接 /plain/ 跳转
	LoginURL string `validate:"required,url"`
	// BkUserURL 是用户管理（bk-user）页面根地址，不含路径，用于拼接个人中心地址；为空时不提供个人中心地址
	BkUserURL string `validate:"omitempty,url"`
	// AuthEnvName 是用户 token 使用的环境，不同环境的 token 互相隔离，默认值为 "prod"
	AuthEnvName string
	// BackendType 是用户认证使用的后端类型，比如 bk_ticket 或 bk_token，默认值为 "bk_token"
	BackendType string `validate:"omitempty,oneof=bk_ticket bk_token"`
	// SSMBaseURL 是蓝鲸 SSM 服务的基础 URL，只能直连、不能经过网关。BackendType 为 bk_token 时，
	// 配置后 usertoken 令牌相关功能改用 SSM 签发和校验；单租户模式下未配置时回退到 AuthBaseURL 指向的网关 token 服务，
	// 多租户模式下必填。
	// 两种服务签发的 token 互不认可，切换后之前签发的 access token / refresh token 全部失效，需重新获取
	SSMBaseURL string `validate:"omitempty,url"`
	// CookieDomain 是蓝鲸根域名（不带前导点），语言偏好 cookie 写在该域下，与其他蓝鲸平台共享；
	// 必须是 bkms 访问域名本身或其父域，否则浏览器会丢弃 cookie。为空时只写在当前访问域名下
	CookieDomain string `validate:"omitempty,hostname_rfc1123"`
}

// UseSSMTokenService 返回 usertoken 令牌相关功能是否使用 SSM，否则使用 AuthBaseURL 指向的网关 token 服务
func (c AccountConfig) UseSSMTokenService() bool {
	return c.BackendType == AuthBackendBkToken && c.SSMBaseURL != ""
}

// BkPlatUrlsConfig 蓝鲸平台地址配置
type BkPlatUrlsConfig struct {
	// 蓝鲸网关 API 地址模板，主要用于生成第三方网关的 Base URL
	// 格式如：https://{api_name}.apigw.example.com
	// 其中的 {api_name} 会由 apigw sdk 替换为实际的 API 网关名称
	BkApiUrlTmpl string
	// 组件 API 基础地址，用于调用蓝鲸组件 API（如：cmsi、tof 等）
	CompApiBaseUrl string
}

// BkApiStagesConfig 蓝鲸 API 版本信息，不指定时均默认为 "prod"
type BkApiStagesConfig struct {
	BSCP        string
	BkCI        string
	BCS         string
	KubeInsight string
	BkCC        string
	BkHCM       string
	BkIAM       string
	BkDBM       string
	BkLogin     string
	BkUser      string
}

// BkIAMSystemIDsConfig 接入蓝鲸权限中心（IAM）时使用的各业务系统 ID 配置
type BkIAMSystemIDsConfig struct {
	// Bkms 是 bkms-server 自身在权限中心注册的系统 ID
	Bkms string
	// BkCI 是蓝盾在权限中心注册的系统 ID
	BkCI string
	// BCS 是蓝鲸容器服务在权限中心注册的系统 ID
	BCS string
	// BkMonitor 是蓝鲸监控在权限中心注册的系统 ID
	BkMonitor string
	// BkLog 是蓝鲸日志在权限中心注册的系统 ID
	BkLog string
	// BkRepo 是蓝鲸制品库在权限中心注册的系统 ID
	BkRepo string
	// BSCP 是蓝鲸服务配置平台在权限中心注册的系统 ID
	BSCP string
	// BkCC 是蓝鲸配置平台在权限中心注册的系统 ID
	BkCC string
}

// PlatformAccountItem 单个租户的平台级账号配置。
type PlatformAccountItem struct {
	// TenantID 所属租户 ID；单租户模式下为 default
	TenantID string `validate:"required"`
	// Username 平台账号的用户名
	Username string `validate:"required"`
	// AccessToken 平台账号的 access_token，属于敏感信息
	AccessToken string `validate:"required"`
}

// PlatformAccountConfig 平台级账号配置，启用时按当前请求的租户选取对应账号调用外部系统，
// 未启用或当前租户未配置时则直接使用请求用户身份（可配置为虚拟账号）；
// 启用前须先用开启了该账号的配置执行 grant_platform_account 命令为存量空间补发权限
type PlatformAccountConfig struct {
	// Enabled 是否启用平台账号
	Enabled bool
	// Accounts 按租户配置的平台账号列表；开启时至少配置一项且 tenantID 不能重复
	Accounts []PlatformAccountItem
}

// AccountForTenant 返回指定租户的平台账号配置；未启用、tenantID 为空或该租户未配置时返回 false。
func (c PlatformAccountConfig) AccountForTenant(tenantID string) (PlatformAccountItem, bool) {
	if !c.Enabled || tenantID == "" {
		return PlatformAccountItem{}, false
	}
	for _, acc := range c.Accounts {
		if acc.TenantID == tenantID {
			return acc, true
		}
	}
	return PlatformAccountItem{}, false
}

// --------------------------- 外部依赖服务（蓝鲸 SaaS & 公司系统） ---------------------------

// BCSConfig BCS 配置
type BCSConfig struct {
	BaseUrl string
	Token   string
	// FederationClusterIDs 联邦 Host 集群 ID 列表。
	// 创建/更新环境时，用户提交的 clusterID 命中此列表则视为联邦集群。
	FederationClusterIDs []string
	// WeTermEnvID BCS 侧为当前部署环境分配的 WeTerm 环境 ID（bkBcsEnvID），用于生成 WeTerm 登录容器链接。
	// 为空表示不启用 WeTerm。
	WeTermEnvID string
	// ClusterTokenSource 集群 API 使用的 Token 来源，二选一，默认为 "platform"：
	// - platform：所有集群使用平台 Token（Token 字段）
	// - workspace：使用空间登记的集群 Token，未接入空间的集群不可用，不回退到平台 Token
	ClusterTokenSource string `validate:"omitempty,oneof=platform workspace"`
}

// BCSConfig.ClusterTokenSource 的可选值
const (
	// ClusterTokenSourcePlatform 所有集群使用平台 Token
	ClusterTokenSourcePlatform = "platform"
	// ClusterTokenSourceWorkspace 使用空间登记的集群 Token
	ClusterTokenSourceWorkspace = "workspace"
)

// UseWorkspaceClusterTokens 集群 API 是否使用空间登记的集群 Token
func (c BCSConfig) UseWorkspaceClusterTokens() bool {
	return c.ClusterTokenSource == ClusterTokenSourceWorkspace
}

// BKCIProjInitConfig 蓝盾项目初始化默认配置
type BKCIProjInitConfig struct {
	Type        int
	Description string
}

// BKCIPipelineTmplConfig 蓝盾流水线模板
type BKCIPipelineTmplConfig struct {
	BaseDir string
	// BuilderImageCode 蓝盾流水线模板使用的构建机镜像标识，为空时由模板加载逻辑决定默认值
	BuilderImageCode string
	// BuilderImageVersion 蓝盾流水线模板使用的构建机镜像版本，为空时由模板加载逻辑决定默认值
	BuilderImageVersion string
}

// BKCIConfig 蓝盾配置
type BKCIConfig struct {
	PipelineTmpl BKCIPipelineTmplConfig
}

// InitBKRepoConfig 蓝盾制品库仓库初始化配置
// 注意：Type 不应该有重复的（目前 DOCKER + HELM）
type InitBKRepoConfig struct {
	Name         string
	Type         string
	IsPublic     bool
	Description  string
	EndpointTmpl string
}

// BKRepoConfig 蓝盾制品库配置
type BKRepoConfig struct {
	BaseUrl string
	// 管理账号配置，需由制品库管理员提供
	Username string
	Password string
	// 仓库初始化配置
	InitRepos []InitBKRepoConfig
}

// GenRepoEndpoint 获取制品库仓库访问地址（镜像源 / Helm 仓库）
func (c *BKRepoConfig) GenRepoEndpoint(projectID, repoType string) (string, error) {
	for _, cfg := range c.InitRepos {
		if cfg.Type == repoType {
			return fmt.Sprintf(cfg.EndpointTmpl, projectID, cfg.Name), nil
		}
	}
	return "", errors.Errorf("%s repository not found", repoType)
}

// BkMonitorConfig 蓝鲸监控配置
//
// 配置分为三组，互不复用：
//   - GatewayEndpoint：仅供 bk-monitor API client 使用；
//   - APM*：仅供 bkms-server 自身 APM 上报使用；
//   - AppAPM*：绑定 APM 时下发给业务应用的采集地址，需为业务应用所在集群可达的地址。
type BkMonitorConfig struct {
	// GatewayEndpoint bk-monitor 统一网关地址，仅供 bk-monitor API client 使用，与 APM 采集地址无关
	GatewayEndpoint string

	// EnableAPM 启用 bkms-server 自身的 APM 上报（Trace/Log），默认为 false（关闭上报）。
	// 仅影响 bkms-server 自身的可观测数据上报，不影响向业务应用下发 APM 采集地址
	EnableAPM bool

	// APMEndpoint bkms-server 自身 APM gRPC 上报地址，APMHttpEndpoint 为空时作为兼容配置使用
	// 带 http/https scheme 时仍会兼容走 OTLP HTTP exporter，否则走 OTLP gRPC exporter
	APMEndpoint string

	// APMHttpEndpoint bkms-server 自身 APM HTTP 上报地址，优先于 APMEndpoint 使用
	APMHttpEndpoint string

	// APMToken bkms-server 自身 APM 上报 Token
	APMToken string

	// APMServiceName bkms-server 自身 APM 服务名称，为空时默认使用 bkms.${cobra 子命令名}（如 bkms.webserver、bkms.worker）
	APMServiceName string

	// AppAPMEndpoint 绑定 APM 时下发给业务应用的 APM gRPC 采集地址（环境变量 BKMS_BKAPM_API），
	// 需为业务应用所在集群可访问的地址；为空时不下发该环境变量
	AppAPMEndpoint string

	// AppAPMHttpEndpoint 绑定 APM 时下发给业务应用的 APM HTTP 采集地址（环境变量 BKMS_BKAPM_HTTP_API），
	// 需为业务应用所在集群可访问的地址；为空时不下发该环境变量
	AppAPMHttpEndpoint string
}

// BSCPConfig BSCP 服务配置
type BSCPConfig struct {
	// FeedAddr BSCP 服务订阅地址（Feed Server 地址）
	FeedAddr string
	// InitImage bscp-init 容器镜像
	InitImage string
	// SidecarImage bscp-sidecar 容器镜像
	SidecarImage string
}

// TxCMDBConfig Tx CMDB 配置
type TxCMDBConfig struct {
	// BaseUrl 服务地址
	BaseUrl string

	// AppID 应用 ID
	AppID string

	// AppKey 应用密钥（用于签名）
	AppKey string
}

// PolarisConfig 北极星 SDK 配置
type PolarisConfig struct {
	// 当两者都配置时优先使用 JoinPoint, 两者都空置时使用 SDK 的内置接入点

	// Address 北极星后台服务 IP:Port 地址（逗号分隔），与 JoinPoint 二选一
	Address string
	// JoinPoint 北极星接入点(如 default)，与 Address 二选一
	JoinPoint string

	// AllowWorkspaceAccessPoints 是否允许空间登记自建北极星接入点并按集群绑定，缺省为 false。
	// 为 false 时只有平台托管接入点，所有集群隐式绑定到它（内部版）；社区版需显式配置为 true
	AllowWorkspaceAccessPoints bool
}

// 代码源的托管平台类型（spec），决定协议与认证方式。
// 以后支持 bare_svn、github、gitlab 等时，平台地址与 OAuth 应用配置在代码源的独立子项中
const (
	// SourceProviderSpecBareGit 任意 Git 仓库，账号密码可选，凭证由 bkms 持有
	SourceProviderSpecBareGit = "bare_git"
	// SourceProviderSpecBkCIGit 通过蓝盾 OAuth 授权访问的 Git 仓库，凭证由蓝盾持有
	SourceProviderSpecBkCIGit = "bkci_git"
)

// LegacySourceProviderName 代码库配置 type 的历史取值，用作bkci_git 方式的名称以兼容旧客户端
const LegacySourceProviderName = "TGit"

// SourceProviderConfig 代码源：接入的一个代码托管服务
type SourceProviderConfig struct {
	// Name 名称，唯一，即代码库配置的 type
	Name string `validate:"required,max=32,excludesall= /"`
	// Spec 托管平台类型
	Spec string `validate:"required,oneof=bare_git bkci_git"`
	// Label 展示名
	Label string `validate:"required,max=64"`
	// Enabled 是否启用
	Enabled bool
}

// --------------------------- 基础设施依赖 ---------------------------

// MongoConfig 数据库配置
type MongoConfig struct {
	Username string
	Password string
	Host     string
	Port     string
	Database string
}

// GetURI 返回 MongoDB 的连接 URI，以供 driver 使用
func (c MongoConfig) GetURI() string {
	return fmt.Sprintf("mongodb://%s:%s@%s:%s", c.Username, url.QueryEscape(c.Password), c.Host, c.Port)
}

// RedisConfig Redis 配置
type RedisConfig struct {
	Host            string
	Port            string
	DB              int
	Password        string
	DialTimeout     int
	ReadTimeout     int
	WriteTimeout    int
	PoolSize        int
	MinIdleConns    int
	ConnMaxIdleTime int
}

// AsynqConfig 通用异步任务框架(taskq)的完整配置
// 各任务可在代码中用 asynq 原生 Option(asynq.MaxRetry/asynq.Timeout 等)覆盖部分默认值。
// 注意: 当前 server 仅消费 Queue 字段指定的单一队列, 不支持任务级队列覆盖。
type AsynqConfig struct {
	// Redis taskq 专用的独立 Redis 连接配置
	Redis RedisConfig
	// Concurrency asynq server 的并发 worker 数, <=0 时由 asynq 取默认值。
	Concurrency int
	// Queue 默认队列名, 任务未在代码中指定 asynq.Queue 时的兜底。
	Queue string
	// MaxRetry 默认最大重试次数, 任务未在代码中指定 asynq.MaxRetry 时的兜底。
	MaxRetry int
	// RetryInterval "进行中"类错误(ErrFixedRetry)的固定重试间隔(秒), 全局生效。
	RetryInterval int
}

// --------------------------- 服务运行时 ---------------------------

// HTTPServerConfig 业务 HTTP Server 配置
type HTTPServerConfig struct {
	// Address HTTP Server 监听地址
	Address string `validate:"required"`
	// Port HTTP Server 监听端口
	// 端口上限 65535 对应包内常量 MaxPortNumber，struct tag 受语法限制无法引用常量，此处需与该常量保持一致
	Port uint `validate:"required,gt=0,lte=65535"`
	// PublicBaseURL 服务对外可访问的 HTTP 基址（不含路径后缀），供蓝盾等外部系统回调、登录回跳拼装完整 URL
	// 例如 https://bkms.example.com；未配置时不影响现有构建链路，但触发专用流水线下发、未登录获取 token 跳转登录会失败
	PublicBaseURL string `validate:"omitempty,url"`
	// PublicPathPrefix 对外访问的路径前缀（如 /api），目前仅用于与 PublicBaseURL 一起拼接登录回跳地址；
	// 网关剥离了前缀时由后端补上，未剥离时不会重复拼接
	PublicPathPrefix string `validate:"omitempty,startswith=/"`
	// Mode Gin 运行模式，支持 release / debug / test，默认为 "release"
	Mode string `validate:"omitempty,oneof=release debug test"`
	// ReadHeaderTimeout HTTP Server 读取请求头超时时间，单位：秒
	ReadHeaderTimeout int
	// ReadTimeout HTTP Server 读取完整请求超时时间，单位：秒
	ReadTimeout int
	// WriteTimeout HTTP Server 写响应超时时间，单位：秒
	WriteTimeout int
	// IdleTimeout HTTP Server keep-alive 空闲连接超时时间，单位：秒
	IdleTimeout int
	// ShutdownTimeout 进程退出时等待 HTTP Server 优雅关闭的最长时间，单位：秒
	ShutdownTimeout int
	// EnableSwaggerPath 是否启用 Swagger 文档访问路径（/swagger/*），默认为 false，
	// 仅推荐在开发或测试环境启用
	EnableSwaggerPath bool
}

// MetricsConfig Prometheus Metrics Server 配置
type MetricsConfig struct {
	// Port Metrics HTTP Server 监听端口
	// 端口上限 65535 对应包内常量 MaxPortNumber，struct tag 受语法限制无法引用常量，此处需与该常量保持一致
	Port uint `validate:"required,gt=0,lte=65535"`
}

// LoggingConfig 日志配置。
type LoggingConfig struct {
	// Level 日志级别，支持 debug、info、warn、warning、error。
	Level string
	// HandlerName 日志格式，支持 text 和 json。
	HandlerName string
	// Writers 日志输出目标列表，支持 stdout、stderr、file。
	Writers []LoggingWriterConfig
}

// LoggingWriterConfig 单个日志输出目标配置。
type LoggingWriterConfig struct {
	// WriterName 日志输出目标，支持 stdout、stderr、file。
	WriterName string
	// WriterConfig 日志输出目标配置。
	WriterConfig LoggingWriterFileConfig
}

// LoggingWriterFileConfig file writer 配置。
type LoggingWriterFileConfig struct {
	// Filename 日志文件路径，仅 file writer 生效。
	Filename string
	// MaxSize 单个日志文件容量上限，单位 MB。
	MaxSize int
	// MaxBackups 最大日志文件数，单位：个。
	MaxBackups int
	// MaxAge 最长日志保留天数，单位：天。
	MaxAge int
	// Compress 是否压缩轮转日志。
	Compress bool
}

// EncryptConfig 加密配置
type EncryptConfig struct {
	// 加密密钥
	Secret string
}

// --------------------------- 业务功能配置 ---------------------------

// ClusterAddonConfig 集群插件（Addon）相关配置
type ClusterAddonConfig struct {
	// 内置集群 Addon 定义文件目录路径，为空则跳过加载
	BuiltinAddonDir string
	// Helm 仓库 URL（所有 addon 使用统一仓库）
	HelmRepoURL string
	// Helm 仓库用户名（可选）
	HelmRepoUsername string
	// Helm 仓库密码（可选）
	HelmRepoPassword string
}

// HelmConfig Helm Chart 构建工具链与仓库拉取配置
type HelmConfig struct {
	// ToolchainBaseURL Helm, Helmify, Kustomize 等二进制下载基础 URL（流水线中使用，需拼接具体二进制名称）
	ToolchainBaseURL string
	// BuiltinRepoURLTmpl 内置蓝盾制品库 Helm 仓库地址模板，用于拉取 HelmChart（需拼接具体项目 ID）
	BuiltinRepoURLTmpl string
	// RepoFetch Helm 仓库拉取安全策略
	RepoFetch HelmRepoFetchConfig
}

// HelmRepoFetchConfig Helm 仓库拉取安全策略
//
// 按仓库主机名解析出的 IP 判断，优先级从高到低：
//  1. 链路本地（如云元数据地址）、组播、未指定地址等非全局单播地址：总是拒绝，白名单也不放行
//  2. 环回、私网地址以及 DeniedCIDRs 中的地址：主机在 AllowedInternalHosts 中时放行，否则拒绝
//  3. 其余公网地址：放行
type HelmRepoFetchConfig struct {
	// AllowedInternalHosts 允许访问内网/私网地址的仓库主机名或 IP（精确匹配），优先于 DeniedCIDRs
	AllowedInternalHosts []string
	// DeniedCIDRs 额外视为内网、默认拒绝的网段，用于环回与私网以外的内部网段（如 CGNAT 或集群网段）
	DeniedCIDRs []string `validate:"dive,cidr"`
	// InsecureSkipTLSVerifyHosts 跳过 TLS 证书校验的仓库主机名或 IP（精确匹配）
	InsecureSkipTLSVerifyHosts []string
}

// GenBuiltinRepoURL 获取内置蓝盾制品库 Helm 仓库访问地址，用于拉取 Helm Chart
func (c *HelmConfig) GenBuiltinRepoURL(projectID string) (string, error) {
	return fmt.Sprintf(c.BuiltinRepoURLTmpl, projectID), nil
}

// ImageBuildConfig 镜像构建配置
type ImageBuildConfig struct {
	// ToolchainBaseURL 镜像构建工具链下载基础 URL（流水线中使用，需拼接具体工具名称）
	ToolchainBaseURL string
	// BaseImageRegistry 官方构建镜像和运行镜像所在仓库的只读账号；三项都空表示仓库公开可读
	BaseImageRegistry BaseImageRegistryConfig
}

// BaseImageRegistryConfig 官方基础镜像仓库账号。Host 固定，具体镜像用命名空间/镜像名区分
type BaseImageRegistryConfig struct {
	// Host 仓库地址，仅含 host[:port]
	Host string `validate:"required_with=Username Password"`
	// Username 拉取官方基础镜像的只读账号
	Username string `validate:"required_with=Host Password"`
	// Password 拉取官方基础镜像的只读密码，保留原文
	Password string `validate:"required_with=Host Username"`
}

// normalizeAndValidate 规范化 host 和 username，三项需同时配置或同时留空
func (c *BaseImageRegistryConfig) normalizeAndValidate() error {
	c.Host = strings.ToLower(strings.TrimSpace(c.Host))
	c.Username = strings.TrimSpace(c.Username)
	if err := validate.Struct(c); err != nil {
		return errors.Wrap(err, "invalid base image registry config")
	}

	return nil
}

// PollConfig 轮询配置
type PollConfig struct {
	// 轮询超时时间（单位：秒）
	Timeout int
	// 轮询间隔（单位：秒）
	Interval int
}

// TaskPollerConfig 轮询器配置
type TaskPollerConfig struct {
	// 部署状态轮询配置
	DeployStatus PollConfig
}

// TenantConfig 多租户相关配置。
type TenantConfig struct {
	// EnableMultiTenantMode 控制是否启用多租户模式。
	EnableMultiTenantMode bool
}

// FeatureIntegrationsConfig 控制可选平台集成与功能特性开关，零值即默认行为。
type FeatureIntegrationsConfig struct {
	// DisableBkLoginUserinfoAuth 关闭单租户模式下的 bk-login 网关 userinfo 链路，bk_token 认证改为直连 account.loginURL 校验；
	// 多租户模式下会自动使用网关 userinfo 链路。
	DisableBkLoginUserinfoAuth bool
	// DisableIndependentBkRepo 制品库接入权限中心：接口使用平台账号认证，角色授予制品库权限。
	// 为 false（默认）时制品库视为独立部署：不接入权限中心，接口使用制品库账号的 Basic 认证，
	// 制品库成员需在制品库侧自行管理。
	DisableIndependentBkRepo bool
	// DisableIndependentBCSProject 控制 BCS 项目是否复用蓝盾项目。
	// 为 false（默认）：蓝盾始终新建；新建容器则创建 BCS 项目，绑定已有容器则绑定已有 BCS 项目。
	// 为 true：新建/绑定都按蓝盾项目处理，BCS ID/Code 复用蓝盾项目。
	DisableIndependentBCSProject bool
	// EnableGoProxyBuildArgsTips 启用 Go 模块代理（GOPROXY）构建参数提示，缺省为 false，显式开启后前端才展示相关提示与快捷添加入口
	EnableGoProxyBuildArgsTips bool
	// EnableBSCP 启用 BSCP（服务配置中心）对接，缺省为 false，仅部署了 BSCP 的环境开启。
	// 未启用时创建工作空间不绑定 BSCP 项目，BSCP 相关接口直接返回未启用错误。
	// 未启用期间创建的工作空间没有 BSCP 绑定，启用 BSCP 后需逐个执行 bind-bscp-project 命令补绑。
	EnableBSCP bool
	// EnableKubeInsight 启用 KubeInsight（集群诊断）对接，缺省为 false，未启用时集群诊断相关接口直接返回未启用错误。
	EnableKubeInsight bool
	// EnableLinkedSystemResStateChange 启用工作空间启停时联动启停关联平台资源（蓝盾、监控），缺省为 false。
	// 未启用时停用/启用空间只改 BKMS 空间状态；请求联动停用或调用关联资源接口直接返回未启用错误。
	// 多租户或社区版等监控/蓝盾启停接口尚未完善的环境保持关闭。
	EnableLinkedSystemResStateChange bool
}

// --------------------------- 开发环境专用 ---------------------------

// DevConfig 包含开发相关的配置项
type DevConfig struct {
	// 用于本地开发测试， 远程服务调用时返回默认 Mock 数据
	UseStubBkCI        bool
	UseStubBkRepo      bool
	UseStubBkCMDB      bool
	UseStubTxCMDB      bool
	UseStubTof         bool
	UseStubBCS         bool
	UseStubBkHCM       bool
	UseStubBkMonitor   bool
	UseStubKubeInsight bool
	UseStubBSCP        bool
	UseStubDBM         bool
	// 启用后，允许通过请求头直接设置已认证用户。该配置会绕过真实用户认证，
	// 仅可用于本地开发和测试，禁止在生产环境中打开。
	AllowSetUserInHeader bool
	// 启用后，权限管理器（pkg/infras/perm）返回 stub 实现，总是通过所有鉴权请求；
	// 这是唯一的权限管理器桩开关，仅本地开发使用，禁止在生产环境中打开。
	UseStubPerm bool
	// 启用后，不会使用 bcs 集群，而是直接使用本地 kubeconfig 指向的集群
	// 适合在本地开发，不便访问真实集群时使用；不要在生产环境中打开。
	UseKubeConfigCluster bool
	// StubKubeConfigPath 本地 kubeconfig 文件的路径
	// 仅当 UseKubeConfigCluster 的值为 true 时生效
	// 如该项为空值时，会默认使用 ~/.kube/config
	StubKubeConfigPath string
	// AllowSkipNewerDBMigration 启用后，当数据库记录的 migration 版本高于本二进制内嵌的最大版本时，
	// migrate up 会静默跳过而不报错。用于测试环境：开发分支可能已执行更高 seq 的 migration，
	// 而 main 尚未合入对应文件，导致 main 发布时 golang-migrate 找不到该版本而失败。
	// 禁止在生产环境开启：跳过只保证本次发布不失败，不会补执行本二进制内未执行的 migration
	AllowSkipNewerDBMigration bool
}

// Config SaaS 配置
type Config struct {
	// --------------------------- 蓝鲸平台接入 ---------------------------
	// 蓝鲸应用配置
	BkApp BkAppConfig
	// Account 用户账号认证与用户 Token 获取相关集合
	Account AccountConfig
	// 蓝鲸平台地址配置
	BkPlatUrls BkPlatUrlsConfig
	// 蓝鲸 API 版本信息
	BkApiStages BkApiStagesConfig
	// BkIAMSystemIDs 接入蓝鲸权限中心（IAM）时使用的各业务系统 ID
	BkIAMSystemIDs BkIAMSystemIDsConfig
	// PlatformAccount 平台级虚拟账号配置
	PlatformAccount PlatformAccountConfig

	// --------------------------- 外部依赖服务（蓝鲸 SaaS & 公司系统） ---------------------------
	// 蓝鲸容器平台（BCS）配置
	BCS BCSConfig
	// BSCP 服务配置
	BSCP BSCPConfig
	// 蓝盾（CI）配置
	BKCI BKCIConfig
	// 蓝盾制品库（Repo）配置
	BKRepo BKRepoConfig
	// BkMonitor 蓝鲸监控配置
	BkMonitor BkMonitorConfig
	// Tx CMDB 配置
	CMDB TxCMDBConfig
	// 北极星 SDK 配置
	Polaris PolarisConfig
	// SourceProviders 代码源，至少启用一个
	SourceProviders []SourceProviderConfig

	// --------------------------- 基础设施依赖 ---------------------------
	// 数据库配置
	Mongo MongoConfig
	// Redis 配置
	Redis RedisConfig
	// Asynq 通用异步任务框架（taskq）配置
	Asynq AsynqConfig

	// --------------------------- 服务运行时 ---------------------------
	// HTTPServer 业务 HTTP Server 配置
	HTTPServer HTTPServerConfig
	// Metrics Prometheus Metrics Server 配置
	Metrics MetricsConfig
	// Logging 日志配置
	Logging LoggingConfig
	// 加密配置
	Encrypt EncryptConfig

	// --------------------------- 业务功能配置 ---------------------------
	// ClusterAddons 集群插件（Addons）配置
	ClusterAddons ClusterAddonConfig
	// Helm Helm 相关配置
	Helm HelmConfig
	// ImageBuild 镜像构建相关配置
	ImageBuild ImageBuildConfig
	// 任务轮询器
	TaskPoller TaskPollerConfig
	// Tenant 多租户配置
	Tenant TenantConfig
	// FeatureIntegrations 可选平台集成与功能特性开关
	FeatureIntegrations FeatureIntegrationsConfig

	// --------------------------- 开发环境专用 ---------------------------
	// Development 包含与项目开发相关的各种配置项，仅供开发时使用
	Development DevConfig
}
