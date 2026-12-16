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

// Package config 管理配置项，支持从配置文件中读取配置
package config

import (
	"cmp"
	"context"
	"encoding/base64"
	"log/slog"
	"os"

	"github.com/go-playground/validator/v10"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"github.com/spf13/viper"
)

var validate *validator.Validate

const (
	// HTTPServerReleaseMode 等同于 gin.ReleaseMode，为了避免依赖 gin 包而定义的常量
	HTTPServerReleaseMode = "release"
	// DefaultHTTPServerReadHeaderTimeout 是 HTTP Server 读取请求头超时时间，单位：秒
	DefaultHTTPServerReadHeaderTimeout = 10
	// DefaultHTTPServerReadTimeout 是 HTTP Server 读取完整请求超时时间，单位：秒
	DefaultHTTPServerReadTimeout = 65
	// DefaultHTTPServerWriteTimeout 是 HTTP Server 写响应超时时间，单位：秒
	DefaultHTTPServerWriteTimeout = 65
	// DefaultHTTPServerIdleTimeout 是 HTTP Server keep-alive 空闲连接超时时间，单位：秒
	DefaultHTTPServerIdleTimeout = 120
	// DefaultHTTPServerShutdownTimeout 是进程退出时等待 HTTP Server 优雅关闭的最长时间，单位：秒
	DefaultHTTPServerShutdownTimeout = 30
	// defaultTenantID 单租户模式下的默认租户 ID，与 infras/tenant.DefaultTenantID 保持一致（避免循环依赖）
	defaultTenantID = "default"
)

// use a single instance of Validate, it caches struct info
func init() {
	validate = validator.New(validator.WithRequiredStructEnabled())
}

var G *Config

// WorkspaceClusterTokensEnabled 返回当前全局配置是否使用空间登记的集群 Token。
func WorkspaceClusterTokensEnabled() bool {
	return G != nil && G.BCS.UseWorkspaceClusterTokens()
}

// Load 加载项目配置，返回配置对象和错误信息（如果有的话），同时也会设置模块级全部变量
// `G` 以方便其他模块读取。
func Load(ctx context.Context, cfgFile string) (*Config, error) {
	cfg, err := readConfigFile(cfgFile)
	if err != nil {
		return nil, err
	}

	if cfg.Encrypt.Secret != "" {
		// base64 解码
		bytes, err := base64.StdEncoding.DecodeString(cfg.Encrypt.Secret)
		if err != nil {
			return nil, errors.Wrapf(err, "decode encrypt secret")
		}
		cfg.Encrypt.Secret = string(bytes)
	}

	if err := validate.Struct(cfg.BkApp); err != nil {
		return nil, errors.Wrap(err, "validate BkAppConfig")
	}

	if err := validate.Struct(cfg.Metrics); err != nil {
		return nil, errors.Wrap(err, "validate MetricsConfig")
	}

	if err := validate.Struct(cfg.HTTPServer); err != nil {
		return nil, errors.Wrap(err, "validate HTTPServerConfig")
	}

	if err := validate.Struct(cfg.Helm); err != nil {
		return nil, errors.Wrap(err, "validate HelmConfig")
	}

	if err := cfg.ImageBuild.BaseImageRegistry.normalizeAndValidate(); err != nil {
		return nil, errors.Wrap(err, "validate imageBuild.baseImageRegistry")
	}

	// Set default values
	cfg.Account.AuthEnvName = cmp.Or(cfg.Account.AuthEnvName, "prod")
	cfg.Account.BackendType = cmp.Or(cfg.Account.BackendType, AuthBackendBkToken)

	if err := validate.Struct(cfg.Account); err != nil {
		return nil, errors.Wrap(err, "validate AccountConfig")
	}

	if err := validate.Struct(cfg.FeatureIntegrations); err != nil {
		return nil, errors.Wrap(err, "validate FeatureIntegrationsConfig")
	}

	cfg.BCS.ClusterTokenSource = cmp.Or(cfg.BCS.ClusterTokenSource, ClusterTokenSourcePlatform)
	if err := validate.Struct(cfg.BCS); err != nil {
		return nil, errors.Wrap(err, "validate BCSConfig")
	}

	// 先校验多租户强约束（backendType / ssmBaseURL），避免多租户缺 ssmBaseURL 时被下方的 authBaseURL 兜底校验误导
	if err := validateTenantDependencies(&cfg); err != nil {
		return nil, err
	}
	if !cfg.Account.UseSSMTokenService() && cfg.Account.AuthBaseURL == "" {
		return nil, errors.New("account.authBaseURL is required unless backendType is bk_token and ssmBaseURL is set")
	}
	if err := validateBkLoginDependencies(&cfg); err != nil {
		return nil, err
	}
	if err := validatePlatformAccount(&cfg); err != nil {
		return nil, errors.Wrap(err, "validate PlatformAccountConfig")
	}
	if err := ValidateSourceProviders(cfg.SourceProviders); err != nil {
		return nil, errors.Wrap(err, "validate sourceProviders")
	}

	// 设置全局环境变量
	G = &cfg
	return &cfg, nil
}

// readConfigFile 从 cfgFile 读取配置，未配置的项使用默认值
func readConfigFile(cfgFile string) (Config, error) {
	var cfg Config

	// 检查配置文件是否存在
	if _, err := os.Stat(cfgFile); err != nil {
		if os.IsNotExist(err) {
			return cfg, errors.Errorf("config file %s not found", cfgFile)
		}
		return cfg, errors.Wrapf(err, "config file %s unavailable", cfgFile)
	}

	// 使用 viper 从 cfgFile 加载配置
	vp := viper.New()
	vp.SetConfigFile(cfgFile)
	setDefaultConfigValues(vp)

	// logger 尚未初始化，使用 slog 默认 handler（Go 1.21+ 默认输出到 stderr），
	// 确保配置错误场景下仍能看到启动日志。
	logger := slog.Default()
	logger.Info("loading config from file", "filename", cfgFile)

	if err := vp.ReadInConfig(); err != nil {
		return cfg, errors.Wrapf(err, "read config file %s", cfgFile)
	}
	if err := vp.Unmarshal(&cfg); err != nil {
		return cfg, errors.Wrapf(err, "unmarshal config file %s", cfgFile)
	}
	return cfg, nil
}

// ValidateSourceProviders 校验代码源：至少一个、名称唯一、至少启用一个
func ValidateSourceProviders(providers []SourceProviderConfig) error {
	if len(providers) == 0 {
		return errors.New("at least one source provider is required")
	}
	for _, p := range providers {
		if err := validate.Struct(p); err != nil {
			return errors.Wrapf(err, "source provider %s", p.Name)
		}
	}
	if dup := lo.FindDuplicatesBy(providers, func(p SourceProviderConfig) string { return p.Name }); len(dup) > 0 {
		return errors.Errorf("duplicated source provider name %s", dup[0].Name)
	}
	if !lo.SomeBy(providers, func(p SourceProviderConfig) bool { return p.Enabled }) {
		return errors.New("at least one enabled source provider is required")
	}
	return nil
}

// setDefaultConfigValues 设置可选配置的默认值，必填配置仍需由配置文件显式提供
func setDefaultConfigValues(vp *viper.Viper) {
	vp.SetDefault("httpServer.mode", HTTPServerReleaseMode)
	vp.SetDefault("httpServer.readHeaderTimeout", DefaultHTTPServerReadHeaderTimeout)
	vp.SetDefault("httpServer.readTimeout", DefaultHTTPServerReadTimeout)
	vp.SetDefault("httpServer.writeTimeout", DefaultHTTPServerWriteTimeout)
	vp.SetDefault("httpServer.idleTimeout", DefaultHTTPServerIdleTimeout)
	vp.SetDefault("httpServer.shutdownTimeout", DefaultHTTPServerShutdownTimeout)
}

// validatePlatformAccount 校验平台级虚拟账号配置：启用时至少配置一个租户账号，
// 每项必填 tenantID / username / accessToken，tenantID 不可重复；单租户模式下必须包含 default 租户。
func validatePlatformAccount(cfg *Config) error {
	if !cfg.PlatformAccount.Enabled {
		return nil
	}
	accounts := cfg.PlatformAccount.Accounts
	if len(accounts) == 0 {
		return errors.New("at least one platform account is required when platformAccount.enabled is true")
	}
	for i, acc := range accounts {
		if err := validate.Struct(acc); err != nil {
			return errors.Wrapf(err, "platformAccount.accounts[%d]", i)
		}
	}
	if dup := lo.FindDuplicatesBy(accounts, func(a PlatformAccountItem) string { return a.TenantID }); len(dup) > 0 {
		return errors.Errorf("duplicated platform account tenantID %s", dup[0].TenantID)
	}
	if !cfg.Tenant.EnableMultiTenantMode {
		if _, ok := cfg.PlatformAccount.AccountForTenant(defaultTenantID); !ok {
			return errors.Errorf(
				"platformAccount.accounts must include tenantID %q when tenant.enableMultiTenantMode is false",
				defaultTenantID,
			)
		}
	}
	return nil
}

func validateBkLoginDependencies(cfg *Config) error {
	if cfg.FeatureIntegrations.DisableBkLoginUserinfoAuth || cfg.Account.BackendType != AuthBackendBkToken {
		return nil
	}
	if cfg.BkPlatUrls.BkApiUrlTmpl == "" {
		return errors.New(
			"bkPlatUrls.bkApiUrlTmpl is required unless featureIntegrations.disableBkLoginUserinfoAuth is true",
		)
	}
	return nil
}

func validateTenantDependencies(cfg *Config) error {
	if !cfg.Tenant.EnableMultiTenantMode {
		return nil
	}
	if cfg.Account.BackendType != AuthBackendBkToken {
		return errors.Errorf(
			"account.backendType must be %q when tenant.enableMultiTenantMode is enabled, got %q",
			AuthBackendBkToken,
			cfg.Account.BackendType,
		)
	}
	if cfg.Account.SSMBaseURL == "" {
		return errors.New("account.ssmBaseURL is required when tenant.enableMultiTenantMode is enabled")
	}
	if cfg.BkPlatUrls.BkApiUrlTmpl == "" {
		return errors.New("bkPlatUrls.bkApiUrlTmpl is required when tenant.enableMultiTenantMode is enabled")
	}
	return nil
}
