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

package config_test

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
)

var _ = Describe("Configuration Load", func() {
	var tempDir string
	var configFile string
	var ctx context.Context

	BeforeEach(func() {
		var err error
		tempDir, err = os.MkdirTemp("", "config-test")
		Expect(err).NotTo(HaveOccurred())
		configFile = filepath.Join(tempDir, "test-config.yaml")

		ctx = context.Background()
	})

	AfterEach(func() {
		os.RemoveAll(tempDir)
		// Reset global config
		config.G = nil
	})

	Context("Load", func() {
		It("should successfully load a valid config file", func() {
			originalSecret := "my-secret-key-123"
			encodedSecret := base64.StdEncoding.EncodeToString([]byte(originalSecret))

			// Create a valid config file
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: http://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
  bkUserURL: http://bkuser.example.com
  authEnvName: test
  backendType: bk_token
bkApiStages:
  bcs: prod
encrypt:
  secret: ` + encodedSecret + `
mongo:
  username: testuser
  password: testpass
  host: localhost
  port: 27017
  database: testdb
asynq:
  redis:
    host: localhost
    port: 6380
    db: 1
    password: asynqpass
# 蓝鲸监控 apm 配置
bkMonitor:
  gatewayEndpoint: "https://bk-monitor.example.com"
  enableAPM: true
  # 蓝鲸监控 APM 上报地址
  apmEndpoint: "bk-example.com:4317"
  # 蓝鲸监控 APM http 上报地址
  apmHttpEndpoint: "http://bk-example.com:4318"
  appApmEndpoint: "app-apm.example.com:4317"
  appApmHttpEndpoint: "http://app-apm.example.com:4318"
taskPoller:
  deployStatus:
    timeout: 1200
    interval: 15
bkci:
  pipelineTmpl:
    baseDir: /app/assets/pipeline_templates
    builderImageCode: tlinux3_custom
    builderImageVersion: 3.*
# Prometheus Metrics Server 配置
metrics:
  # Metrics HTTP Server 监听端口
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
  readHeaderTimeout: 11
  readTimeout: 61
  writeTimeout: 62
  idleTimeout: 121
  shutdownTimeout: 31
logging:
  level: debug
  handlerName: json
  writers:
    - writerName: file
      writerConfig:
        filename: /tmp/bkms-server-test.log
        maxSize: 128
        maxBackups: 7
        maxAge: 14
        compress: true
# Enable development flags for testing
development:
  useStubPerm: true
  allowSetUserInHeader: true
featureIntegrations:
  disableIndependentBCSProject: true
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			// Load the config
			cfg, err := config.Load(ctx, configFile)

			// Verify no error
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg).NotTo(BeNil())

			// Verify config values
			Expect(cfg.BkApp.Code).To(Equal("test-app"))
			Expect(cfg.BkApp.Secret).To(Equal("test-secret"))
			Expect(cfg.BkPlatUrls.BkApiUrlTmpl).To(Equal("http://{api_name}.example.com"))
			Expect(cfg.BkApiStages.BCS).To(Equal("prod"))
			Expect(cfg.Account.AuthBaseURL).To(Equal("http://auth.example.com"))
			Expect(cfg.Account.LoginURL).To(Equal("http://login.example.com"))
			Expect(cfg.Account.BkUserURL).To(Equal("http://bkuser.example.com"))
			Expect(cfg.Account.AuthEnvName).To(Equal("test"))
			Expect(cfg.Account.BackendType).To(Equal("bk_token"))
			Expect(cfg.Tenant.EnableMultiTenantMode).To(BeFalse())
			Expect(cfg.FeatureIntegrations.DisableIndependentBCSProject).To(BeTrue())
			Expect(cfg.BkMonitor.GatewayEndpoint).To(Equal("https://bk-monitor.example.com"))
			Expect(cfg.BkMonitor.EnableAPM).To(BeTrue())
			Expect(cfg.BkMonitor.APMEndpoint).To(Equal("bk-example.com:4317"))
			Expect(cfg.BkMonitor.APMHttpEndpoint).To(Equal("http://bk-example.com:4318"))
			Expect(cfg.BkMonitor.AppAPMEndpoint).To(Equal("app-apm.example.com:4317"))
			Expect(cfg.BkMonitor.AppAPMHttpEndpoint).To(Equal("http://app-apm.example.com:4318"))
			Expect(config.G.Encrypt.Secret).To(Equal(originalSecret))
			Expect(cfg.Mongo.Username).To(Equal("testuser"))
			Expect(cfg.Mongo.Password).To(Equal("testpass"))
			Expect(cfg.Mongo.Host).To(Equal("localhost"))
			Expect(cfg.Mongo.Port).To(Equal("27017"))
			Expect(cfg.Mongo.Database).To(Equal("testdb"))
			Expect(cfg.Asynq.Redis.Host).To(Equal("localhost"))
			Expect(cfg.Asynq.Redis.Port).To(Equal("6380"))
			Expect(cfg.Asynq.Redis.DB).To(Equal(1))
			Expect(cfg.Asynq.Redis.Password).To(Equal("asynqpass"))
			Expect(cfg.TaskPoller.DeployStatus.Timeout).To(Equal(1200))
			Expect(cfg.TaskPoller.DeployStatus.Interval).To(Equal(15))
			Expect(cfg.BKCI.PipelineTmpl.BaseDir).To(Equal("/app/assets/pipeline_templates"))
			Expect(cfg.BKCI.PipelineTmpl.BuilderImageCode).To(Equal("tlinux3_custom"))
			Expect(cfg.BKCI.PipelineTmpl.BuilderImageVersion).To(Equal("3.*"))
			Expect(cfg.HTTPServer.Address).To(Equal("127.0.0.1"))
			Expect(cfg.HTTPServer.Port).To(Equal(uint(32303)))
			Expect(cfg.HTTPServer.ReadHeaderTimeout).To(Equal(11))
			Expect(cfg.HTTPServer.ReadTimeout).To(Equal(61))
			Expect(cfg.HTTPServer.WriteTimeout).To(Equal(62))
			Expect(cfg.HTTPServer.IdleTimeout).To(Equal(121))
			Expect(cfg.HTTPServer.ShutdownTimeout).To(Equal(31))
			Expect(cfg.Logging.Level).To(Equal("debug"))
			Expect(cfg.Logging.HandlerName).To(Equal("json"))
			Expect(cfg.Logging.Writers).To(HaveLen(1))
			Expect(cfg.Logging.Writers[0].WriterName).To(Equal("file"))
			Expect(cfg.Logging.Writers[0].WriterConfig.Filename).To(Equal("/tmp/bkms-server-test.log"))
			Expect(cfg.Logging.Writers[0].WriterConfig.MaxSize).To(Equal(128))
			Expect(cfg.Logging.Writers[0].WriterConfig.MaxBackups).To(Equal(7))
			Expect(cfg.Logging.Writers[0].WriterConfig.MaxAge).To(Equal(14))
			Expect(cfg.Logging.Writers[0].WriterConfig.Compress).To(BeTrue())

			Expect(cfg.Development.UseStubPerm).To(BeTrue())
			Expect(cfg.Development.AllowSetUserInHeader).To(BeTrue())

			// Verify global config is set
			Expect(config.G).NotTo(BeNil())
			Expect(config.G.BkApp.Code).To(Equal("test-app"))
		})
		It("should successfully load a minimal config file", func() {
			// Create a valid config file
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
# 蓝鲸监控 apm 配置
bkMonitor:
  gatewayEndpoint: "https://bk-monitor.example.com"
  enableAPM: true
  # 蓝鲸监控 APM 上报地址
  apmEndpoint: "bk-example.com:4317"
  # 蓝鲸监控 APM http 上报地址
  apmHttpEndpoint: "http://bk-example.com:4318"
  appApmEndpoint: "app-apm.example.com:4317"
  appApmHttpEndpoint: "http://app-apm.example.com:4318"
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			cfg, err := config.Load(ctx, configFile)

			// Verify no error
			Expect(err).NotTo(HaveOccurred())
			Expect(cfg).NotTo(BeNil())

			// Verify config values
			Expect(cfg.BkApp.Code).To(Equal("test-app"))
			Expect(cfg.BkApp.Secret).To(Equal("test-secret"))
			Expect(cfg.Development.UseStubPerm).To(BeFalse())
			Expect(cfg.Development.AllowSetUserInHeader).To(BeFalse())
			Expect(cfg.HTTPServer.Mode).To(Equal("release"))
			Expect(cfg.HTTPServer.EnableSwaggerPath).To(BeFalse())
			Expect(cfg.Metrics.Port).To(Equal(uint(8081)))
			Expect(cfg.HTTPServer.Address).To(Equal("127.0.0.1"))
			Expect(cfg.HTTPServer.Port).To(Equal(uint(32303)))
			Expect(cfg.HTTPServer.ReadHeaderTimeout).To(Equal(config.DefaultHTTPServerReadHeaderTimeout))
			Expect(cfg.HTTPServer.ReadTimeout).To(Equal(config.DefaultHTTPServerReadTimeout))
			Expect(cfg.HTTPServer.WriteTimeout).To(Equal(config.DefaultHTTPServerWriteTimeout))
			Expect(cfg.HTTPServer.IdleTimeout).To(Equal(config.DefaultHTTPServerIdleTimeout))
			Expect(cfg.HTTPServer.ShutdownTimeout).To(Equal(config.DefaultHTTPServerShutdownTimeout))
			Expect(cfg.Account.AuthEnvName).To(Equal("prod"))
			Expect(cfg.Account.BackendType).To(Equal("bk_token"))
			Expect(cfg.Account.BkUserURL).To(BeEmpty())
			Expect(cfg.Tenant.EnableMultiTenantMode).To(BeFalse())
			// 未配置的特性开关全部取零值
			Expect(cfg.FeatureIntegrations).To(Equal(config.FeatureIntegrationsConfig{}))
			Expect(cfg.BkMonitor.GatewayEndpoint).To(Equal("https://bk-monitor.example.com"))
			Expect(cfg.BkMonitor.EnableAPM).To(BeTrue())
			Expect(cfg.BkMonitor.AppAPMEndpoint).To(Equal("app-apm.example.com:4317"))
			Expect(cfg.BkMonitor.AppAPMHttpEndpoint).To(Equal("http://app-apm.example.com:4318"))
			Expect(cfg.BKCI.PipelineTmpl.BuilderImageCode).To(BeEmpty())
			Expect(cfg.BKCI.PipelineTmpl.BuilderImageVersion).To(BeEmpty())
			Expect(cfg.Polaris.AllowWorkspaceAccessPoints).To(BeFalse())
		})

		It("should successfully load explicit polaris access point config values", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
polaris:
  address: polaris.example.com:8091
  allowWorkspaceAccessPoints: true
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			cfg, err := config.Load(ctx, configFile)

			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Polaris).To(Equal(config.PolarisConfig{
				Address:                    "polaris.example.com:8091",
				AllowWorkspaceAccessPoints: true,
			}))
		})

		It("should successfully load explicit tenant config values", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  loginURL: http://login.example.com
  ssmBaseURL: http://bkssm.example.com
tenant:
  enableMultiTenantMode: true
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			cfg, err := config.Load(ctx, configFile)

			Expect(err).NotTo(HaveOccurred())
			Expect(cfg).NotTo(BeNil())
			Expect(cfg.Tenant.EnableMultiTenantMode).To(BeTrue())
			Expect(cfg.Account.UseSSMTokenService()).To(BeTrue())
		})

		It("should fail when multi-tenant mode is enabled without bkApiUrlTmpl", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
account:
  loginURL: http://login.example.com
  ssmBaseURL: http://bkssm.example.com
tenant:
  enableMultiTenantMode: true
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			_, err = config.Load(ctx, configFile)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring(
				"bkPlatUrls.bkApiUrlTmpl is required when tenant.enableMultiTenantMode is enabled",
			))
		})

		DescribeTable("should fail when multi-tenant mode is enabled without ssmBaseURL",
			func(accountExtra string) {
				configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.apigw.example.com
account:
  loginURL: http://login.example.com
` + accountExtra + `
tenant:
  enableMultiTenantMode: true
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
				Expect(os.WriteFile(configFile, []byte(configContent), 0o644)).To(Succeed())

				_, err := config.Load(ctx, configFile)

				Expect(err).To(MatchError(ContainSubstring(
					"account.ssmBaseURL is required when tenant.enableMultiTenantMode is enabled",
				)))
			},
			Entry(
				"authBaseURL set without ssmBaseURL",
				"  backendType: bk_token\n  authBaseURL: http://auth.example.com",
			),
			Entry("neither authBaseURL nor ssmBaseURL set", "  backendType: bk_token"),
		)

		It("should fail when multi-tenant mode is enabled with bk_ticket backend", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
  backendType: bk_ticket
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.apigw.example.com
tenant:
  enableMultiTenantMode: true
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
			Expect(os.WriteFile(configFile, []byte(configContent), 0o644)).To(Succeed())

			_, err := config.Load(ctx, configFile)

			Expect(err).To(MatchError(ContainSubstring(
				`account.backendType must be "bk_token" when tenant.enableMultiTenantMode is enabled, got "bk_ticket"`,
			)))
		})

		DescribeTable("requires authBaseURL only when the API gateway token service is used",
			func(account, errMsg string) {
				configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  loginURL: http://login.example.com
` + account + `
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
				Expect(os.WriteFile(configFile, []byte(configContent), 0o644)).To(Succeed())

				cfg, err := config.Load(ctx, configFile)

				if errMsg == "" {
					Expect(err).NotTo(HaveOccurred())
					Expect(cfg.Account.UseSSMTokenService()).To(BeTrue())
					return
				}
				Expect(err).To(MatchError(ContainSubstring(errMsg)))
			},
			Entry("bk_token with ssmBaseURL",
				"  backendType: bk_token\n  ssmBaseURL: http://bkssm.example.com", ""),
			Entry("bk_token without ssmBaseURL",
				"  backendType: bk_token", "account.authBaseURL is required"),
			Entry("bk_ticket ignores ssmBaseURL",
				"  backendType: bk_ticket\n  ssmBaseURL: http://bkssm.example.com", "account.authBaseURL is required"),
		)

		DescribeTable("validates the account cookie domain",
			func(cookieDomain string, valid bool) {
				configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
  cookieDomain: "` + cookieDomain + `"
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
				Expect(os.WriteFile(configFile, []byte(configContent), 0o644)).To(Succeed())

				cfg, err := config.Load(ctx, configFile)

				if !valid {
					Expect(err).To(MatchError(ContainSubstring("CookieDomain")))
					return
				}
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.Account.CookieDomain).To(Equal(cookieDomain))
			},
			Entry("empty", "", true),
			Entry("root domain", "bk.example.com", true),
			Entry("leading dot", ".bk.example.com", false),
			Entry("with scheme", "https://bk.example.com", false),
		)

		It("should successfully load config without bkMonitor section", func() {
			// bkMonitor 段完全缺省时，config 仍能成功加载，BkMonitor 字段应为零值
			// 该用例保护"apm 相关配置全为可选"这一契约，防止未来误加必填校验
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			cfg, err := config.Load(ctx, configFile)

			Expect(err).NotTo(HaveOccurred())
			Expect(cfg).NotTo(BeNil())
			Expect(cfg.BkMonitor).To(Equal(config.BkMonitorConfig{}))
			Expect(cfg.BkMonitor.EnableAPM).To(BeFalse())
			Expect(cfg.BkMonitor.APMEndpoint).To(BeEmpty())
			Expect(cfg.BkMonitor.APMHttpEndpoint).To(BeEmpty())
			Expect(cfg.BkMonitor.APMToken).To(BeEmpty())
			Expect(cfg.BkMonitor.APMServiceName).To(BeEmpty())
			Expect(cfg.BkMonitor.AppAPMEndpoint).To(BeEmpty())
			Expect(cfg.BkMonitor.AppAPMHttpEndpoint).To(BeEmpty())
		})

		It("should fail when http server port is invalid", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 70000
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			_, err = config.Load(ctx, configFile)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("'Port' failed on the 'lte' tag"))
		})

		It("should fail when metrics port is invalid", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
metrics:
  port: 70000
httpServer:
  address: 127.0.0.1
  port: 32303
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			_, err = config.Load(ctx, configFile)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("'Port' failed on the 'lte' tag"))
		})

		It("should fail when metrics port is missing", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
httpServer:
  address: 127.0.0.1
  port: 32303
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			_, err = config.Load(ctx, configFile)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("validate MetricsConfig"))
			Expect(err.Error()).To(ContainSubstring("'Port' failed on the 'required' tag"))
		})

		It("should fail when http server address is missing", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
metrics:
  port: 8081
httpServer:
  port: 32303
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			_, err = config.Load(ctx, configFile)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("validate HTTPServerConfig"))
			Expect(err.Error()).To(ContainSubstring("'Address' failed on the 'required' tag"))
		})

		It("should load feature integrations and bkapi stages", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
featureIntegrations:
  disableBkLoginUserinfoAuth: true
bkApiStages:
  bkLogin: prod
  bkUser: test
account:
  authBaseURL: http://auth.example.com
  loginURL: https://paas.example.com/login
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			cfg, err := config.Load(ctx, configFile)

			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.Account.LoginURL).To(Equal("https://paas.example.com/login"))
			Expect(cfg.FeatureIntegrations.DisableBkLoginUserinfoAuth).To(BeTrue())
			Expect(cfg.FeatureIntegrations.DisableIndependentBCSProject).To(BeFalse())
			Expect(cfg.BkApiStages.BkLogin).To(Equal("prod"))
			Expect(cfg.BkApiStages.BkUser).To(Equal("test"))
		})

		It("should not require bkApiUrlTmpl when bk-login userinfo auth is disabled", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
featureIntegrations:
  disableBkLoginUserinfoAuth: true
account:
  authBaseURL: http://auth.example.com
  loginURL: https://paas.example.com/login
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
			Expect(os.WriteFile(configFile, []byte(configContent), 0o644)).To(Succeed())

			cfg, err := config.Load(ctx, configFile)

			Expect(err).NotTo(HaveOccurred())
			Expect(cfg.FeatureIntegrations.DisableBkLoginUserinfoAuth).To(BeTrue())
		})

		It("should fail when bk-login userinfo auth is not disabled and bkApiUrlTmpl is missing", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
account:
  authBaseURL: http://auth.example.com
  loginURL: https://paas.example.com/login
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			_, err = config.Load(ctx, configFile)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring(
				"bkPlatUrls.bkApiUrlTmpl is required unless featureIntegrations.disableBkLoginUserinfoAuth is true",
			))
		})

		DescribeTable("should fail when bkApp credentials are missing",
			func(bkAppSection, tenantSection, missingField string) {
				configContent := bkAppSection + `
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: https://paas.example.com/login
  ssmBaseURL: http://bkssm.example.com
` + tenantSection + `
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`
				Expect(os.WriteFile(configFile, []byte(configContent), 0o644)).To(Succeed())

				_, err := config.Load(ctx, configFile)

				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("validate BkAppConfig"))
				Expect(err.Error()).To(ContainSubstring("'" + missingField + "' failed on the 'required' tag"))
			},
			Entry("single-tenant missing bkApp.code", "bkApp:\n  secret: test-secret", "", "Code"),
			Entry("single-tenant missing bkApp.secret", "bkApp:\n  code: test-app", "", "Secret"),
			Entry("multi-tenant missing bkApp section", "", "tenant:\n  enableMultiTenantMode: true", "Code"),
		)

		Context("with platform account", func() {
			loadWithPlatformAccount := func(tenantSection, accountSection, platformAccount string) (*config.Config, error) {
				configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
` + accountSection + `
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
asynq:
  redis:
    host: localhost
    port: 6380
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
` + tenantSection + `
platformAccount:
` + platformAccount
				Expect(os.WriteFile(configFile, []byte(configContent), 0o644)).To(Succeed())
				return config.Load(ctx, configFile)
			}

			It("should allow empty accounts when not enabled", func() {
				cfg, err := loadWithPlatformAccount("", "", "  enabled: false\n  accounts: []\n")
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.PlatformAccount.Enabled).To(BeFalse())
			})

			It("should load the default tenant account in single-tenant mode", func() {
				cfg, err := loadWithPlatformAccount("", "", `  enabled: true
  accounts:
    - tenantID: default
      username: bkms-platform
      accessToken: token
`)
				Expect(err).NotTo(HaveOccurred())
				acc, ok := cfg.PlatformAccount.AccountForTenant("default")
				Expect(ok).To(BeTrue())
				Expect(acc.Username).To(Equal("bkms-platform"))
				Expect(acc.AccessToken).To(Equal("token"))
			})

			It("should load per-tenant accounts with case-sensitive tenant IDs in multi-tenant mode", func() {
				cfg, err := loadWithPlatformAccount(
					"tenant:\n  enableMultiTenantMode: true\n",
					"  ssmBaseURL: http://ssm.example.com\n",
					`  enabled: true
  accounts:
    - tenantID: TenantA
      username: bkms-a
      accessToken: token-a
    - tenantID: tenant-b
      username: bkms-b
      accessToken: token-b
`,
				)
				Expect(err).NotTo(HaveOccurred())
				accA, ok := cfg.PlatformAccount.AccountForTenant("TenantA")
				Expect(ok).To(BeTrue())
				Expect(accA.Username).To(Equal("bkms-a"))
				_, ok = cfg.PlatformAccount.AccountForTenant("tenanta")
				Expect(ok).To(BeFalse())
				accB, ok := cfg.PlatformAccount.AccountForTenant("tenant-b")
				Expect(ok).To(BeTrue())
				Expect(accB.Username).To(Equal("bkms-b"))
			})

			DescribeTable("should fail when enabled with invalid platformAccount config",
				func(tenantSection, accountSection, platformAccount, wantErr string) {
					_, err := loadWithPlatformAccount(tenantSection, accountSection, platformAccount)
					Expect(err).To(HaveOccurred())
					Expect(err.Error()).To(ContainSubstring("validate PlatformAccountConfig"))
					Expect(err.Error()).To(ContainSubstring(wantErr))
				},
				Entry("empty accounts", "", "", "  enabled: true\n  accounts: []\n", "at least one platform account"),
				Entry("missing tenantID", "", "",
					"  enabled: true\n  accounts:\n    - username: u\n      accessToken: t\n", "TenantID"),
				Entry("missing username", "", "",
					"  enabled: true\n  accounts:\n    - tenantID: default\n      accessToken: t\n", "Username"),
				Entry("missing accessToken", "", "",
					"  enabled: true\n  accounts:\n    - tenantID: default\n      username: u\n", "AccessToken"),
				Entry("duplicated tenantID",
					"tenant:\n  enableMultiTenantMode: true\n",
					"  ssmBaseURL: http://ssm.example.com\n",
					`  enabled: true
  accounts:
    - tenantID: tenant-a
      username: u1
      accessToken: t1
    - tenantID: tenant-a
      username: u2
      accessToken: t2
`,
					"duplicated platform account tenantID tenant-a",
				),
				Entry("missing default tenant in single-tenant mode",
					"", "",
					`  enabled: true
  accounts:
    - tenantID: tenant-a
      username: u
      accessToken: t
`,
					`must include tenantID "default"`,
				),
			)
		})

		It("should fail when http server port is missing", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			_, err = config.Load(ctx, configFile)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("validate HTTPServerConfig"))
			Expect(err.Error()).To(ContainSubstring("'Port' failed on the 'required' tag"))
		})

		It("should validate http server mode fail", func() {
			// Create a valid config file
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
bkMonitor:
  apmEndpoint: "bk-example.com:4317"
  apmHttpEndpoint: "http://bk-example.com:4318"
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
  # 设置为错误的 Mode 来触发验证失败
  mode: invalid-mode
`
			err := os.WriteFile(configFile, []byte(configContent), 0o644)
			Expect(err).NotTo(HaveOccurred())

			_, err = config.Load(ctx, configFile)

			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("'Mode' failed on the 'oneof' tag"))
		})

		It("should require source providers", func() {
			configContent := `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
`
			Expect(os.WriteFile(configFile, []byte(configContent), 0o644)).To(Succeed())

			_, err := config.Load(ctx, configFile)

			Expect(err).To(MatchError(ContainSubstring("at least one source provider is required")))
		})

		const baseContent = `
bkApp:
  code: test-app
  secret: test-secret
bkPlatUrls:
  bkApiUrlTmpl: https://{api_name}.example.com
account:
  authBaseURL: http://auth.example.com
  loginURL: http://login.example.com
metrics:
  port: 8081
httpServer:
  address: 127.0.0.1
  port: 32303
sourceProviders:
  - {name: Git, spec: bare_git, label: Git, enabled: true}
`

		It("normalizes the base image registry host and keeps the password unchanged", func() {
			content := baseContent + `
imageBuild:
  baseImageRegistry: {host: " Registry.Example.com:5000 ", username: reader, password: " sample "}
`
			Expect(os.WriteFile(configFile, []byte(content), 0o600)).To(Succeed())
			cfg, err := config.Load(ctx, configFile)
			Expect(err).NotTo(HaveOccurred())
			reg := cfg.ImageBuild.BaseImageRegistry
			Expect(reg).To(Equal(config.BaseImageRegistryConfig{
				Host: "registry.example.com:5000", Username: "reader", Password: " sample ",
			}))
		})

		It("rejects incomplete base image registries without echoing inputs", func() {
			content := baseContent + `
imageBuild:
  baseImageRegistry: {host: "", username: reader, password: sample}
`
			Expect(os.WriteFile(configFile, []byte(content), 0o600)).To(Succeed())
			_, err := config.Load(ctx, configFile)
			Expect(err).To(MatchError(ContainSubstring("imageBuild.baseImageRegistry")))
			Expect(err.Error()).NotTo(MatchRegexp(`reader|sample`))
		})

		Context("bcs.clusterTokenSource", func() {
			It("should default to platform", func() {
				Expect(os.WriteFile(configFile, []byte(baseContent), 0o644)).To(Succeed())

				cfg, err := config.Load(ctx, configFile)

				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.BCS.ClusterTokenSource).To(Equal(config.ClusterTokenSourcePlatform))
				Expect(cfg.BCS.UseWorkspaceClusterTokens()).To(BeFalse())
			})

			It("should use workspace cluster tokens when set to workspace", func() {
				content := baseContent + "bcs:\n  clusterTokenSource: workspace\n"
				Expect(os.WriteFile(configFile, []byte(content), 0o644)).To(Succeed())

				cfg, err := config.Load(ctx, configFile)

				Expect(err).NotTo(HaveOccurred())
				Expect(cfg.BCS.UseWorkspaceClusterTokens()).To(BeTrue())
			})

			It("should reject unknown values", func() {
				content := baseContent + "bcs:\n  clusterTokenSource: both\n"
				Expect(os.WriteFile(configFile, []byte(content), 0o644)).To(Succeed())

				_, err := config.Load(ctx, configFile)

				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("validate BCSConfig"))
				Expect(err.Error()).To(ContainSubstring("'ClusterTokenSource' failed on the 'oneof' tag"))
			})
		})
	})
})

var _ = Describe("ValidateSourceProviders", func() {
	gitBasic := config.SourceProviderConfig{
		Name: "Git", Spec: config.SourceProviderSpecBareGit, Label: "Git", Enabled: true,
	}
	with := func(modify func(p *config.SourceProviderConfig)) config.SourceProviderConfig {
		p := gitBasic
		modify(&p)
		return p
	}

	It("accepts valid source providers", func() {
		bkciManaged := config.SourceProviderConfig{
			Name: config.LegacySourceProviderName, Spec: config.SourceProviderSpecBkCIGit, Label: "工蜂",
		}
		Expect(config.ValidateSourceProviders([]config.SourceProviderConfig{gitBasic, bkciManaged})).To(Succeed())
	})

	DescribeTable("rejects invalid source providers",
		func(providers []config.SourceProviderConfig, msg string) {
			Expect(config.ValidateSourceProviders(providers)).To(MatchError(ContainSubstring(msg)))
		},
		Entry("empty", nil, "at least one source provider is required"),
		Entry("unknown spec",
			[]config.SourceProviderConfig{with(func(p *config.SourceProviderConfig) { p.Spec = "bare_svn" })},
			"'Spec' failed on the 'oneof' tag"),
		Entry("name with slash",
			[]config.SourceProviderConfig{with(func(p *config.SourceProviderConfig) { p.Name = "a/b" })},
			"'Name' failed on the 'excludesall' tag"),
		Entry("missing label",
			[]config.SourceProviderConfig{with(func(p *config.SourceProviderConfig) { p.Label = "" })},
			"'Label' failed on the 'required' tag"),
		Entry("duplicated name",
			[]config.SourceProviderConfig{gitBasic, with(func(p *config.SourceProviderConfig) {
				p.Spec = config.SourceProviderSpecBkCIGit
			})},
			"duplicated source provider name Git"),
		Entry("none enabled",
			[]config.SourceProviderConfig{with(func(p *config.SourceProviderConfig) { p.Enabled = false })},
			"at least one enabled source provider is required"),
	)
})

var _ = Describe("WorkspaceClusterTokensEnabled", func() {
	It("should return false when global config is nil", func() {
		origin := config.G
		config.G = nil
		DeferCleanup(func() { config.G = origin })

		Expect(config.WorkspaceClusterTokensEnabled()).To(BeFalse())
	})

	It("should reflect whether global config uses workspace cluster tokens", func() {
		origin := config.G
		config.G = &config.Config{}
		DeferCleanup(func() { config.G = origin })

		Expect(config.WorkspaceClusterTokensEnabled()).To(BeFalse())

		config.G.BCS.ClusterTokenSource = config.ClusterTokenSourceWorkspace
		Expect(config.WorkspaceClusterTokensEnabled()).To(BeTrue())
	})
})
