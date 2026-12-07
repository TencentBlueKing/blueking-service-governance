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

// Package admincmd_test 单元测试
package admincmd_test

import (
	"context"
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/capability/admincommand"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris"
	polarisenvvars "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/envvars"
	depenvvars "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/envvars"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/framework/trpc/admincmd"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars"
)

var _ = Describe("TrpcAdminService", func() {
	var ctx context.Context
	var diApp *fxtest.App
	var adminService *admincmd.TrpcAdminService

	// Store instances
	var appStore *bkmsapp.ApplicationStore
	var appConfigFileDefStore *appcfg.AppConfigFileDefStore
	var db *mongo.Database
	var appDepsVarReader *depenvvars.Reader
	var polarisVarReader *polarisenvvars.Reader
	var envService *bkmsenv.EnvService

	// Test data
	var testApp *bkmsapp.Application
	var testAppModel *appmodel.AppModel
	var testEnv *envmodel.Environment

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		appStore = testutil.NewStore(GinkgoT(), bkmsapp.AppMeta)
		diApp = fxtest.New(
			GinkgoT(),
			appcfg.FxModule,
			bkmsenv.FxModule,
			envvars.FxModule,
			depenvvars.FxModule,
			polaris.FxModule,
			polarisenvvars.FxModule,
			fx.Populate(
				&appDepsVarReader,
				&polarisVarReader,
				&envService,
			),
		)
		diApp.RequireStart()
		db = testutil.NewDB(GinkgoT())
		appConfigFileDefStore = testutil.NewStore(GinkgoT(), appcfg.AppConfigFileDefMeta)

		// 使用 dbfactory 创建测试用 tRPC 应用（包含 App、AppModel 和 AppConfigFile）
		testApp, testAppModel = dbfactory.TrpcApplication(ctx, &dbfactory.TrpcApplicationStores{
			AppStore: appStore,
		}, &dbfactory.TrpcApplicationOpts{
			EnvVars: []appmodel.Variable{
				{Key: "MODEL_ADMIN_PORT", Value: "7070"},
			},
		})
		// 设置 TrpcSpec（dbfactory 创建的应用默认没有 TrpcSpec）
		testApp.TrpcSpec = &bkmsapp.TrpcSpec{Language: appruntime.LanguageGo}

		// 使用 dbfactory 创建测试用 Environment
		testEnv = dbfactory.Env(ctx, envService, testApp.WorkspaceID)

		// 创建 TrpcAdminService（跳过验证逻辑）
		adminService = &admincmd.TrpcAdminService{
			MountableFileProvider: appcfg.NewMountableFileProvider(
				testutil.NewDB(GinkgoT()),
			),
			EnvVarsReader: envvars.NewUnifiedEnvVarsReader(
				db,
				appDepsVarReader,
				polarisVarReader,
			),
		}
		adminService.App = testApp
		adminService.Props = adminPropsFor(appruntime.LanguageGo)
		adminService.AppModel = testAppModel
		adminService.Env = testEnv
		adminService.EnvName = testEnv.Name
	})

	AfterEach(func() {
		diApp.RequireStop()
	})

	Describe("GetAdminConfig", func() {
		Context("when config file exists for specific environment", func() {
			BeforeEach(func() {
				// 更新已有框架配置文件的默认内容
				configContent := `server:
  admin:
    port: "11014"
    admin_port: "11015"
  port: "8080"
  admin_port: "8081"`

				svc := appcfg.NewAppConfigFileService(
					testutil.NewDB(GinkgoT()),
				)
				defs, err := appcfg.ListDefsByApp(
					ctx,
					appConfigFileDefStore,
					testApp.ID,
					appcfg.DefFilterConfigKind(appcfg.ConfigKindFramework),
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(defs).To(HaveLen(1))

				def := &defs[0]
				defaultFile, err := svc.GetDefaultFileWithDef(ctx, def.ID)
				Expect(err).NotTo(HaveOccurred())

				defaultFile.Content = &configContent
				err = svc.UpdateFile(
					ctx,
					&defaultFile.AppConfigFile,
					def.Name,
					appcfg.CfgSystemUser,
					appcfg.UpdateCfgFileOptions{
						OperationType: appcfg.AppConfigFileVersionOperationTypeUpdate,
						Description:   appcfg.CfgSystemVersionDescription,
					},
				)
				Expect(err).NotTo(HaveOccurred())
			})

			It("should return parsed admin config", func() {
				cfg, err := adminService.GetAdminConfig(ctx)
				Expect(err).NotTo(HaveOccurred())
				Expect(cfg).NotTo(BeNil())
				Expect(cfg.Server.Admin.Port).To(Equal("11014"))
				Expect(cfg.Server.Admin.AdminPort).To(Equal("11015"))
				Expect(cfg.Server.Port).To(Equal("8080"))
				Expect(cfg.Server.AdminPort).To(Equal("8081"))
			})
		})
	})

	Describe("ResolvePort", func() {
		BeforeEach(func() {
			// AppModel 已在全局 BeforeEach 中通过 dbfactory.TrpcApplication 创建
			// 并且已包含 MODEL_ADMIN_PORT 环境变量

			// 添加环境变量（使用 dbfactory 创建的环境）
			_, err := envvars.CreateSimpleEnvScopeVar(ctx, db, *testEnv, "ADMIN_PORT", "9090", "")
			Expect(err).NotTo(HaveOccurred())
		})
		Context("when port is a direct number", func() {
			It("should return the port number directly", func() {
				port, err := adminService.ResolvePort(ctx, "11014")
				Expect(err).NotTo(HaveOccurred())
				Expect(port).To(Equal(int32(11014)))
			})
		})

		Context("when port contains invalid value", func() {
			It("should return error for non-numeric port", func() {
				_, err := adminService.ResolvePort(ctx, "abc")
				Expect(err).To(HaveOccurred())
				Expect(errors.Is(err, admincommand.ErrInvalidConfig)).To(BeTrue())
				Expect(err.Error()).To(ContainSubstring("unknown port config value"))
			})

			It("should return error for empty port", func() {
				_, err := adminService.ResolvePort(ctx, "")
				Expect(err).To(HaveOccurred())
				Expect(errors.Is(err, admincommand.ErrInvalidConfig)).To(BeTrue())
			})
		})

		Context("when port contains environment variable", func() {
			It("should resolve ${VAR_NAME} format", func() {
				port, err := adminService.ResolvePort(ctx, "${ADMIN_PORT}")
				Expect(err).NotTo(HaveOccurred())
				Expect(port).To(Equal(int32(9090)))
			})

			It("should resolve ${VAR_NAME} prefix", func() {
				port, err := adminService.ResolvePort(ctx, "1${ADMIN_PORT}")
				Expect(err).NotTo(HaveOccurred())
				Expect(port).To(Equal(int32(19090)))
			})
		})

		Context("when port is from AppModel envVars", func() {
			It("should resolve from AppModel envVars first", func() {
				port, err := adminService.ResolvePort(ctx, "${MODEL_ADMIN_PORT}")
				Expect(err).NotTo(HaveOccurred())
				Expect(port).To(Equal(int32(7070)))
			})
		})
	})

	Describe("GetAdminPort", func() {
		// 定义配置设置函数类型
		type configSetupFunc func(cfg *admincmd.AdminConfig)

		DescribeTable(
			"should return correct admin port for different languages",
			func(language string, setupConfig configSetupFunc, expectedPort string, expectError bool, errorMsg string) {
				// 设置能力参数
				adminService.Props = adminPropsFor(language)

				// 创建并配置 AdminConfig
				adminConfig := new(admincmd.AdminConfig)
				if setupConfig != nil {
					setupConfig(adminConfig)
				}

				// 调用 GetAdminPort
				port, err := adminService.GetAdminPort(adminConfig)

				// 验证结果
				if expectError {
					Expect(err).To(HaveOccurred())
					Expect(errors.Is(err, admincommand.ErrInvalidConfig)).To(BeTrue())
					Expect(err.Error()).To(ContainSubstring(errorMsg))
				} else {
					Expect(err).NotTo(HaveOccurred())
					Expect(port).To(Equal(expectedPort))
				}
			},
			Entry("Go language - server.admin.port", appruntime.LanguageGo,
				func(cfg *admincmd.AdminConfig) { cfg.Server.Admin.Port = "11014" },
				"11014", false, ""),
			Entry("Python language - server.admin.port", appruntime.LanguagePython,
				func(cfg *admincmd.AdminConfig) { cfg.Server.Admin.Port = "11015" },
				"11015", false, ""),
			Entry("C++ language - server.admin_port", appruntime.LanguageCpp,
				func(cfg *admincmd.AdminConfig) { cfg.Server.AdminPort = "11016" },
				"11016", false, ""),
			Entry("Node language - server.admin_port", appruntime.LanguageNodeJS,
				func(cfg *admincmd.AdminConfig) { cfg.Server.AdminPort = "11017" },
				"11017", false, ""),
			Entry("Java language - server.admin.admin_port", appruntime.LanguageJava,
				func(cfg *admincmd.AdminConfig) { cfg.Server.Admin.AdminPort = "11018" },
				"11018", false, ""),
			Entry("unsupported language - should return error", unknownLanguage,
				nil,
				"", true, "unsupported admin config layout"),
		)
	})

	Describe("Precheck", func() {
		// 辅助函数：更新已有框架配置文件的内容
		createConfigFile := func(content string) {
			svc := appcfg.NewAppConfigFileService(
				testutil.NewDB(GinkgoT()),
			)
			defs, err := appcfg.ListDefsByApp(
				ctx,
				appConfigFileDefStore,
				testApp.ID,
				appcfg.DefFilterConfigKind(appcfg.ConfigKindFramework),
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(defs).To(HaveLen(1))

			def := &defs[0]
			defaultFile, err := svc.GetDefaultFileWithDef(ctx, def.ID)
			Expect(err).NotTo(HaveOccurred())

			defaultFile.Content = &content
			err = svc.UpdateFile(
				ctx,
				&defaultFile.AppConfigFile,
				def.Name,
				appcfg.CfgSystemUser,
				appcfg.UpdateCfgFileOptions{
					OperationType: appcfg.AppConfigFileVersionOperationTypeUpdate,
					Description:   appcfg.CfgSystemVersionDescription,
				},
			)
			Expect(err).NotTo(HaveOccurred())
		}

		DescribeTable("should validate admin IP correctly",
			func(language, configYAML string, expectError bool, errorSubstr string) {
				adminService.Props = adminPropsFor(language)
				createConfigFile(configYAML)

				err := adminService.Precheck(ctx)
				if expectError {
					Expect(err).To(HaveOccurred())
					Expect(err.Error()).To(ContainSubstring(errorSubstr))
				} else {
					Expect(err).NotTo(HaveOccurred())
				}
			},
			Entry("go - IP 0.0.0.0, pass", appruntime.LanguageGo,
				"server:\n  admin:\n    ip: \"0.0.0.0\"\n    port: \"11014\"",
				false, ""),
			Entry("go - IP 127.0.0.1, pass", appruntime.LanguageGo,
				"server:\n  admin:\n    ip: \"127.0.0.1\"\n    port: \"11014\"",
				false, ""),
			Entry("go - IP not configured, error", appruntime.LanguageGo,
				"server:\n  admin:\n    port: \"11014\"",
				true, "admin server IP is not configured"),
			Entry("go - invalid IP, error", appruntime.LanguageGo,
				"server:\n  admin:\n    ip: \"10.0.0.1\"\n    port: \"11014\"",
				true, "admin server binding IP can only be 0.0.0.0 or 127.0.0.1"),
			Entry("cpp - server.admin_ip 0.0.0.0, pass", appruntime.LanguageCpp,
				"server:\n  admin_ip: \"0.0.0.0\"\n  admin_port: \"11014\"",
				false, ""),
			Entry("java - invalid admin_ip, error", appruntime.LanguageJava,
				"server:\n  admin:\n    admin_ip: \"127.0.0.2\"\n    admin_port: \"11014\"",
				true, "admin server binding IP can only be 0.0.0.0 or 127.0.0.1"),
		)
	})
})

// unknownLanguage 能力声明中未登记的语言，用于验证不支持的布局。
const unknownLanguage = "unknown"

// adminPropsFor 按语言取 tRPC admin 命令的执行参数，与能力声明保持一致。
func adminPropsFor(language string) admincommand.Props {
	return admincommand.Spec.Resolve(appruntime.FrameworkTRPC, language).Props
}
