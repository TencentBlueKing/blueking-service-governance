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

package bkmonitor_test

import (
	"context"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	bkmapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkmonitor"
	. "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars"
	envvartypes "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars/types"
)

var _ = Describe("ApmService", func() {
	var (
		ctx   context.Context
		diApp *fxtest.App
		db    *mongo.Database
		apms  *ApmInstConfigStore
		svc   *ApmService
		// oldAppAPMEndpoint/oldAppAPMHttpEndpoint 保存配置原值，AfterEach 恢复，避免污染其他用例
		oldAppAPMEndpoint     string
		oldAppAPMHttpEndpoint string
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()

		// 显式设置下发给业务应用的 APM 采集地址，避免用例结果依赖本地配置文件中是否配置了该地址
		oldAppAPMEndpoint = config.G.BkMonitor.AppAPMEndpoint
		oldAppAPMHttpEndpoint = config.G.BkMonitor.AppAPMHttpEndpoint
		config.G.BkMonitor.AppAPMEndpoint = "apm.example.com:4317"
		config.G.BkMonitor.AppAPMHttpEndpoint = "http://apm.example.com:4318"

		// 清理测试数据
		err := testutil.CleanupCollection("bkmonitor_apm_inst_config")
		Expect(err).NotTo(HaveOccurred())
		err = testutil.CleanupCollection("env_variables")
		Expect(err).NotTo(HaveOccurred())
		err = testutil.CleanupCollection("scoped_env_vars")
		Expect(err).NotTo(HaveOccurred())

		// 使用 FxModule 统一注入所有依赖
		diApp = fxtest.New(
			GinkgoT(),
			FxModule,
			fx.Populate(&svc),
		)
		diApp.RequireStart()

		db = testutil.NewDB(GinkgoT())
		apms = store.Of(db, ApmInstConfigMeta)
	})

	AfterEach(func() {
		config.G.BkMonitor.AppAPMEndpoint = oldAppAPMEndpoint
		config.G.BkMonitor.AppAPMHttpEndpoint = oldAppAPMHttpEndpoint
		diApp.RequireStop()
	})

	// ==================== Get ====================

	Describe("Get", func() {
		Context("when local APM record already exists", func() {
			var existingApm *ApmInstConfig

			BeforeEach(func() {
				existingApm = &ApmInstConfig{
					WorkspaceID: "test-workspace",
					ApmID:       2001,
					Name:        "existing-apm",
					Token:       "existing-token",
					Creator:     "test-user",
				}
				Expect(apms.Create(ctx, existingApm)).To(Succeed())
			})

			// 本地已有记录时，应直接返回本地数据，不调用远程 API
			It("should return from local without calling remote API", func() {
				result, err := svc.Get(ctx, 2001, CreateApmInstParams{
					WorkspaceID:  "test-workspace",
					Username:     "test-user",
					BkmProjectID: 100,
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(result).NotTo(BeNil())
				Expect(result.ApmID).To(Equal(int64(2001)))
				Expect(result.Name).To(Equal("existing-apm"))
				Expect(result.Token).To(Equal("existing-token"))
			})
		})

		Context("when not found locally and needs to fetch from remote", func() {
			// 本地不存在时，应从远程 API 获取并持久化到本地
			It("should fetch from remote API and persist locally", func() {
				mockey.PatchConvey("fetch APM from remote successfully", GinkgoT(), func() {
					mockClient := &bkmapi.MonitorGatewayClient{ApiClient: new(bkmapi.ApiClient)}
					mockey.Mock(bkmapi.NewMonitorClient).Return(mockClient, nil).Build()
					mockey.Mock((*bkmapi.MonitorGatewayClient).GetApmApp).Return(&bkmapi.ApmApp{
						ID: 3001, AppName: "remote-apm", Token: "remote-token", BkBizID: 100,
					}, nil).Build()

					result, err := svc.Get(ctx, 3001, CreateApmInstParams{
						WorkspaceID:  "test-workspace",
						Username:     "test-user",
						BkmProjectID: 100,
					})
					Expect(err).NotTo(HaveOccurred())
					Expect(result).NotTo(BeNil())
					Expect(result.ApmID).To(Equal(int64(3001)))
					Expect(result.Name).To(Equal("remote-apm"))
					Expect(result.Token).To(Equal("remote-token"))
					Expect(result.ID).NotTo(Equal(bson.NilObjectID))

					// 验证已持久化到本地
					var localApm *ApmInstConfig
					localApm, err = apms.Get(ctx, ApmByApmID(3001))
					Expect(err).NotTo(HaveOccurred())
					Expect(localApm.Name).To(Equal("remote-apm"))
				})
			})

			// 远程 API 返回 not found 时，应返回错误
			It("should return error when target APM not found in remote API", func() {
				mockey.PatchConvey("target APM not found in remote", GinkgoT(), func() {
					mockClient := &bkmapi.MonitorGatewayClient{ApiClient: new(bkmapi.ApiClient)}
					mockey.Mock(bkmapi.NewMonitorClient).Return(mockClient, nil).Build()
					mockey.Mock((*bkmapi.MonitorGatewayClient).GetApmApp).Return(
						nil, bkmapi.ErrApmAppNotFound,
					).Build()

					result, err := svc.Get(ctx, 3001, CreateApmInstParams{
						WorkspaceID:  "test-workspace",
						Username:     "test-user",
						BkmProjectID: 100,
					})
					Expect(err).To(HaveOccurred())
					Expect(err.Error()).To(ContainSubstring("APM app does not exist"))
					Expect(result).To(BeNil())
				})
			})
		})
	})

	// ==================== BindToEnv ====================

	Describe("BindToEnv", func() {
		var (
			apm   *ApmInstConfig
			envID bson.ObjectID
		)

		BeforeEach(func() {
			envID = bson.NewObjectID()
			apm = &ApmInstConfig{
				WorkspaceID: "test-workspace",
				ApmID:       4001,
				Name:        "bind-test-apm",
				Token:       "bind-test-token",
				Creator:     "test-user",
			}
			Expect(apms.Create(ctx, apm)).To(Succeed())
		})

		// 应成功将环境绑定到 APM
		It("should successfully bind env to APM", func() {
			err := svc.BindToEnv(ctx, apm, envID, "test-env")
			Expect(err).NotTo(HaveOccurred())

			// 验证绑定关系已建立
			result, err := apms.Get(ctx, ApmBoundToEnv(envID))
			Expect(err).NotTo(HaveOccurred())
			Expect(result).NotTo(BeNil())
			Expect(result.ApmID).To(Equal(int64(4001)))
			Expect(result.AssociatedEnvs).To(HaveLen(1))
			Expect(result.AssociatedEnvs[0].EnvName).To(Equal("test-env"))
			assertApmEnvVars(ctx, db, apm.WorkspaceID, "test-env", apm.Token)
		})

		// 重复绑定相同环境时，不应报错
		It("should not error on duplicate binding of the same env", func() {
			err := svc.BindToEnv(ctx, apm, envID, "test-env")
			Expect(err).NotTo(HaveOccurred())

			// 再次绑定
			err = svc.BindToEnv(ctx, apm, envID, "test-env")
			Expect(err).NotTo(HaveOccurred())
		})

		Context("when env is already bound to another APM", func() {
			var apm2 *ApmInstConfig

			BeforeEach(func() {
				// 先将 env 绑定到 apm
				Expect(BindEnv(ctx, db, apm.ID, envID, "test-env")).To(Succeed())

				// 创建另一个 APM
				apm2 = &ApmInstConfig{
					WorkspaceID: "test-workspace",
					ApmID:       4002,
					Name:        "bind-test-apm-2",
					Token:       "bind-test-token-2",
					Creator:     "test-user",
				}
				Expect(apms.Create(ctx, apm2)).To(Succeed())
			})

			// 应先解绑旧的关联，再绑定到新的 APM
			It("should unbind old association first then bind to new APM", func() {
				err := svc.BindToEnv(ctx, apm2, envID, "test-env")
				Expect(err).NotTo(HaveOccurred())

				// 验证旧 APM 已解绑
				oldApm, err := apms.Get(ctx, ApmByApmID(4001))
				Expect(err).NotTo(HaveOccurred())
				Expect(oldApm.AssociatedEnvs).To(HaveLen(0))

				// 验证新 APM 已绑定
				newApm, err := apms.Get(ctx, ApmByApmID(4002))
				Expect(err).NotTo(HaveOccurred())
				Expect(newApm.AssociatedEnvs).To(HaveLen(1))
				Expect(newApm.AssociatedEnvs[0].EnvID).To(Equal(envID))
			})
		})
	})

	// ==================== InheritApm / UnbindApm ====================

	Describe("InheritApm and UnbindApm", func() {
		var (
			apm            *ApmInstConfig
			source, target envmodel.Environment
		)

		boundEnvNames := func() []string {
			result, err := apms.Get(ctx, ApmByApmID(apm.ApmID))
			Expect(err).NotTo(HaveOccurred())
			names := make([]string, 0, len(result.AssociatedEnvs))
			for _, info := range result.AssociatedEnvs {
				names = append(names, info.EnvName)
			}
			return names
		}
		builtinVars := func(envName string) []envvars.ScopedEnvVar {
			vars, err := envvars.List(ctx, db, "test-workspace",
				envvars.WithScopes(envvartypes.ScopeEnv(envName)), envvars.WithOnlyBuiltin())
			Expect(err).NotTo(HaveOccurred())
			return vars
		}

		BeforeEach(func() {
			source = envmodel.Environment{ID: bson.NewObjectID(), Name: "source", WorkspaceID: "test-workspace"}
			target = envmodel.Environment{ID: bson.NewObjectID(), Name: "feat-1", WorkspaceID: "test-workspace"}
			apm = &ApmInstConfig{
				WorkspaceID: "test-workspace", ApmID: 7001, Name: "source", Token: "source-token", Creator: "test-user",
			}
			Expect(apms.Create(ctx, apm)).To(Succeed())
		})

		It("should bind the APM of the source env and keep the source binding", func() {
			Expect(svc.BindToEnv(ctx, apm, source.ID, source.Name)).To(Succeed())

			Expect(svc.InheritApm(ctx, source, target)).To(Succeed())
			Expect(boundEnvNames()).To(ConsistOf("source", "feat-1"))
			assertApmEnvVars(ctx, db, apm.WorkspaceID, "feat-1", apm.Token)
		})

		It("should do nothing when the source env has no APM", func() {
			Expect(svc.InheritApm(ctx, source, target)).To(Succeed())
			Expect(boundEnvNames()).To(BeEmpty())
			Expect(builtinVars("feat-1")).To(BeEmpty())
		})

		It("should unbind only the given env and be idempotent", func() {
			Expect(svc.BindToEnv(ctx, apm, source.ID, source.Name)).To(Succeed())
			Expect(svc.InheritApm(ctx, source, target)).To(Succeed())

			// 解绑来源环境不级联到特性环境
			for range 2 {
				Expect(svc.UnbindApm(ctx, &source)).To(Succeed())
				Expect(boundEnvNames()).To(ConsistOf("feat-1"))
				Expect(builtinVars("source")).To(BeEmpty())
				assertApmEnvVars(ctx, db, apm.WorkspaceID, "feat-1", apm.Token)
			}
		})
	})

	// ==================== CreateAndBindToEnv ====================

	Describe("CreateAndBindToEnv", func() {
		Context("when local APM with the same name already exists", func() {
			var existingApm *ApmInstConfig

			BeforeEach(func() {
				existingApm = &ApmInstConfig{
					WorkspaceID: "test-workspace",
					ApmID:       5001,
					Name:        "test-env",
					Token:       "existing-token",
					Creator:     "test-user",
				}
				Expect(apms.Create(ctx, existingApm)).To(Succeed())
			})

			// 应复用已存在的同名 APM 并绑定到环境
			It("should reuse existing APM and bind to env", func() {
				envID := bson.NewObjectID()
				result, err := svc.CreateAndBindToEnv(ctx, envID, "test-env", "bcs-project", CreateApmInstParams{
					WorkspaceID:  "test-workspace",
					Username:     "test-user",
					BkmProjectID: 100,
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(result).NotTo(BeNil())
				Expect(result.ApmID).To(Equal(int64(5001)))

				// 验证绑定关系
				bound, err := apms.Get(ctx, ApmBoundToEnv(envID))
				Expect(err).NotTo(HaveOccurred())
				Expect(bound.ApmID).To(Equal(int64(5001)))
				assertApmEnvVars(ctx, db, existingApm.WorkspaceID, "test-env", existingApm.Token)
			})
		})

		Context("when local APM with the same name does not exist and needs remote creation", func() {
			// 应调用远程 API 创建 APM，持久化并绑定到环境
			It("should call remote API to create, persist and bind", func() {
				mockey.PatchConvey("remote APM creation succeeded", GinkgoT(), func() {
					mockClient := &bkmapi.MonitorGatewayClient{ApiClient: new(bkmapi.ApiClient)}
					mockey.Mock(bkmapi.NewMonitorClient).Return(mockClient, nil).Build()
					mockey.Mock((*bkmapi.MonitorGatewayClient).GetOrCreate).Return(&bkmapi.ApmApp{
						ID:      6001,
						AppName: "new-env",
						Token:   "new-token",
						BkBizID: 100,
					}, nil).Build()
					mockey.Mock((*bkmapi.MonitorGatewayClient).GetApmApp).Return(&bkmapi.ApmApp{
						ID: 6001, AppName: "new-env", Token: "new-token", BkBizID: 100,
					}, nil).Build()

					envID := bson.NewObjectID()
					result, err := svc.CreateAndBindToEnv(ctx, envID, "new-env", "bcs-project", CreateApmInstParams{
						WorkspaceID:  "test-workspace",
						Username:     "test-user",
						BkmProjectID: 100,
					})
					Expect(err).NotTo(HaveOccurred())
					Expect(result).NotTo(BeNil())
					Expect(result.ApmID).To(Equal(int64(6001)))
					Expect(result.Name).To(Equal("new-env"))
					Expect(result.Token).To(Equal("new-token"))

					// 验证已持久化
					localApm, err := apms.Get(ctx, ApmByApmID(6001))
					Expect(err).NotTo(HaveOccurred())
					Expect(localApm.Name).To(Equal("new-env"))

					// 验证绑定关系
					bound, err := apms.Get(ctx, ApmBoundToEnv(envID))
					Expect(err).NotTo(HaveOccurred())
					Expect(bound.ApmID).To(Equal(int64(6001)))
					assertApmEnvVars(ctx, db, "test-workspace", "new-env", "new-token")
				})
			})
		})
	})
})

func assertApmEnvVars(
	ctx context.Context,
	db *mongo.Database,
	workspaceID string,
	envName string,
	expectedToken string,
) {
	envVars, err := envvars.List(
		ctx,
		db,
		workspaceID,
		envvars.WithScopes(envvartypes.ScopeEnv(envName)),
		envvars.WithOnlyBuiltin(),
	)
	Expect(err).NotTo(HaveOccurred())
	Expect(envVars).To(HaveLen(3))

	varsByKey := make(map[string]envvars.ScopedEnvVar, len(envVars))
	for _, item := range envVars {
		varsByKey[item.Key] = item
	}
	Expect(varsByKey[bkmsenv.EnvVarNameApmGRPCAPI].IsBuiltin).To(BeTrue())
	Expect(varsByKey[bkmsenv.EnvVarNameApmHTTPAPI].IsBuiltin).To(BeTrue())
	Expect(varsByKey[bkmsenv.EnvVarNameApmToken].Value).To(Equal(expectedToken))
	Expect(varsByKey[bkmsenv.EnvVarNameApmToken].IsBuiltin).To(BeTrue())
	Expect(varsByKey[bkmsenv.EnvVarNameApmToken].IsSensitive).To(BeTrue())
}

type fakeApmTelemetryMonitorClient struct {
	*bkmapi.StubClient
	app        *bkmapi.ApmApp
	getErr     error
	startErr   error
	stopErr    error
	startCalls []*bkmapi.SwitchApmApplicationReq
	stopCalls  []*bkmapi.SwitchApmApplicationReq
}

func (c *fakeApmTelemetryMonitorClient) GetApmApp(
	_ context.Context, _, _ int64, _ string,
) (*bkmapi.ApmApp, error) {
	if c.getErr != nil {
		return nil, c.getErr
	}
	if c.app == nil {
		return nil, bkmapi.ErrApmAppNotFound
	}
	app := *c.app
	return &app, nil
}

func (c *fakeApmTelemetryMonitorClient) StartApmApplication(
	_ context.Context, req *bkmapi.SwitchApmApplicationReq,
) error {
	c.startCalls = append(c.startCalls, req)
	if c.startErr != nil {
		return c.startErr
	}
	c.setEnabled(req.Type, true)
	return nil
}

func (c *fakeApmTelemetryMonitorClient) StopApmApplication(
	_ context.Context, req *bkmapi.SwitchApmApplicationReq,
) error {
	c.stopCalls = append(c.stopCalls, req)
	if c.stopErr != nil {
		return c.stopErr
	}
	c.setEnabled(req.Type, false)
	return nil
}

func (c *fakeApmTelemetryMonitorClient) setEnabled(typ string, enabled bool) {
	if c.app == nil {
		return
	}
	switch typ {
	case "metric":
		c.app.IsEnabledMetric = enabled
	case "log":
		c.app.IsEnabledLog = enabled
	case "trace":
		c.app.IsEnabledTrace = enabled
	case "profiling":
		c.app.IsEnabledProfiling = enabled
	}
}

var _ = Describe("ApmService Telemetry", func() {
	var (
		ctx    context.Context
		diApp  *fxtest.App
		db     *mongo.Database
		apms   *ApmInstConfigStore
		svc    *ApmService
		envID  bson.ObjectID
		params ApmTelemetryParams
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		Expect(testutil.CleanupMetaColl(ApmInstConfigMeta)).To(Succeed())

		diApp = fxtest.New(
			GinkgoT(),
			FxModule,
			fx.Populate(&svc),
		)
		diApp.RequireStart()

		db = testutil.NewDB(GinkgoT())
		apms = store.Of(db, ApmInstConfigMeta)
		envID = bson.NewObjectID()
		params = ApmTelemetryParams{Username: "tester", BkmProjectID: 2001}

		Expect(apms.Create(ctx, &ApmInstConfig{
			WorkspaceID: "ws-1",
			ApmID:       1001,
			Name:        "demo",
			Token:       "token",
			AssociatedEnvs: []EnvInfo{
				{EnvID: envID, EnvName: "staging"},
			},
		})).To(Succeed())
	})

	AfterEach(func() {
		diApp.RequireStop()
	})

	newRemoteApp := func() *bkmapi.ApmApp {
		return &bkmapi.ApmApp{
			ID:                 1001,
			AppName:            "demo",
			IsEnabledMetric:    true,
			IsEnabledLog:       true,
			IsEnabledTrace:     true,
			IsEnabledProfiling: false,
		}
	}

	Describe("GetTelemetry", func() {
		It("returns telemetry flags and associated environments", func() {
			client := &fakeApmTelemetryMonitorClient{StubClient: bkmapi.NewStub("tester"), app: newRemoteApp()}
			mockey.PatchConvey("get telemetry", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				telemetry, err := svc.GetTelemetry(ctx, envID, params)
				Expect(err).NotTo(HaveOccurred())
				Expect(telemetry.ApmID).To(Equal(int64(1001)))
				Expect(telemetry.ApmName).To(Equal("demo"))
				Expect(telemetry.MetricEnabled).To(BeTrue())
				Expect(telemetry.LogEnabled).To(BeTrue())
				Expect(telemetry.TraceEnabled).To(BeTrue())
				Expect(telemetry.ProfilingEnabled).To(BeFalse())
				Expect(telemetry.AssociatedEnvs).To(HaveLen(1))
				Expect(telemetry.AssociatedEnvs[0].EnvName).To(Equal("staging"))
			})
		})

		It("returns ErrApmInstConfigNotFound when environment is not bound to any APM", func() {
			_, err := svc.GetTelemetry(ctx, bson.NewObjectID(), params)
			Expect(errors.Is(err, ErrApmInstConfigNotFound)).To(BeTrue())
		})

		It("propagates monitor query failure", func() {
			client := &fakeApmTelemetryMonitorClient{
				StubClient: bkmapi.NewStub("tester"),
				getErr:     errors.New("monitor unavailable"),
			}
			mockey.PatchConvey("get telemetry failure", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				_, err := svc.GetTelemetry(ctx, envID, params)
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("monitor unavailable"))
			})
		})
	})

	Describe("UpdateTelemetry", func() {
		It("does not call monitor when telemetry is already in target state", func() {
			client := &fakeApmTelemetryMonitorClient{StubClient: bkmapi.NewStub("tester"), app: newRemoteApp()}
			mockey.PatchConvey("no-op update", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				telemetry, changed, err := svc.UpdateTelemetry(
					ctx, envID, ApmTelemetryTypeMetric, true, params,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(changed).To(BeFalse())
				Expect(telemetry.MetricEnabled).To(BeTrue())
				Expect(client.startCalls).To(BeEmpty())
				Expect(client.stopCalls).To(BeEmpty())
			})
		})

		It("starts metric reporting via monitor start API", func() {
			client := &fakeApmTelemetryMonitorClient{StubClient: bkmapi.NewStub("tester"), app: newRemoteApp()}
			client.app.IsEnabledMetric = false
			mockey.PatchConvey("start metric", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				telemetry, changed, err := svc.UpdateTelemetry(
					ctx, envID, ApmTelemetryTypeMetric, true, params,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(changed).To(BeTrue())
				Expect(telemetry.MetricEnabled).To(BeTrue())
				Expect(client.startCalls).To(HaveLen(1))
				Expect(client.stopCalls).To(BeEmpty())
				Expect(client.startCalls[0].BkBizID).To(Equal(int64(-2001)))
				Expect(client.startCalls[0].AppName).To(Equal("demo"))
				Expect(client.startCalls[0].Type).To(Equal("metric"))
			})
		})

		It("stops trace reporting via monitor stop API", func() {
			client := &fakeApmTelemetryMonitorClient{StubClient: bkmapi.NewStub("tester"), app: newRemoteApp()}
			mockey.PatchConvey("stop trace", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				telemetry, changed, err := svc.UpdateTelemetry(
					ctx, envID, ApmTelemetryTypeTrace, false, params,
				)
				Expect(err).NotTo(HaveOccurred())
				Expect(changed).To(BeTrue())
				Expect(telemetry.TraceEnabled).To(BeFalse())
				Expect(client.stopCalls).To(HaveLen(1))
				Expect(client.stopCalls[0].Type).To(Equal("trace"))
				Expect(client.startCalls).To(BeEmpty())
			})
		})

		It("keeps original state and returns rejection reason when monitor rejects", func() {
			client := &fakeApmTelemetryMonitorClient{
				StubClient: bkmapi.NewStub("tester"),
				app:        newRemoteApp(),
				startErr: &bkmapi.ApmSwitchRejectedError{
					Type:    "profiling",
					Enabled: true,
					Reason:  "profiling is not allowed",
				},
			}
			mockey.PatchConvey("rejected start", GinkgoT(), func() {
				mockey.Mock(bkmapi.NewMonitorClient).Return(client, nil).Build()

				_, changed, err := svc.UpdateTelemetry(
					ctx, envID, ApmTelemetryTypeProfiling, true, params,
				)
				Expect(err).To(HaveOccurred())
				Expect(changed).To(BeFalse())
				var rejected *bkmapi.ApmSwitchRejectedError
				Expect(errors.As(err, &rejected)).To(BeTrue())
				Expect(rejected.Reason).To(Equal("profiling is not allowed"))

				// 重新查询时仍为原状态
				telemetry, getErr := svc.GetTelemetry(ctx, envID, params)
				Expect(getErr).NotTo(HaveOccurred())
				Expect(telemetry.ProfilingEnabled).To(BeFalse())
			})
		})
	})
})
