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

package polaris_test

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint"
	polarisapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/apierrs"
	polarisenvvars "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/envvars"
	depenvvars "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/envvars"
	polarisprovider "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/polaris"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars"
)

var _ = Describe("PolarisConfigService", func() {
	var (
		ctx              context.Context
		diApp            *fxtest.App
		appStore         *bkmsapp.ApplicationStore
		envService       *env.EnvService
		configStore      *polaris.ConfigStore
		db               *mongo.Database
		appDepsVarReader *depenvvars.Reader
		polarisVarReader *polarisenvvars.Reader
		envStateManager  *polaris.PolarisEnvStateManager
		service          *polaris.PolarisConfigService
		app              *bkmsapp.Application
		environment      *bkmsenv.Environment
		otherEnvironment *bkmsenv.Environment
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		appStore = testutil.NewStore(GinkgoT(), bkmsapp.AppMeta)
		diApp = fxtest.New(
			GinkgoT(),
			env.FxModule,
			envvars.FxModule,
			depenvvars.FxModule,
			polaris.FxModule,
			polarisenvvars.FxModule,
			fx.Populate(
				&envService,
				&appDepsVarReader,
				&polarisVarReader,
				&envStateManager,
			),
		)
		diApp.RequireStart()
		db = testutil.NewDB(GinkgoT())
		configStore = store.Of(db, polaris.ConfigMeta)

		service = polaris.NewPolarisConfigService(
			db,
			polaris.NewPolarisPlatformManager(db),
			envStateManager,
			envvars.NewUnifiedEnvVarsReader(db, appDepsVarReader, polarisVarReader),
			nil,
		)
		app = dbfactory.Application(ctx, appStore)
		environment = dbfactory.Env(ctx, envService, app.WorkspaceID)
		otherEnvironment = dbfactory.Env(ctx, envService, app.WorkspaceID)
	})

	AfterEach(func() {
		_, _ = configStore.DeleteMany(ctx, polaris.ByApp(app.ID))
		diApp.RequireStop()
	})

	Describe("Create", func() {
		It("should not create env states before deployment", func() {
			config := &polaris.PolarisConfig{
				AppID: app.ID,
				Name:  "cfg-create",
				Properties: polaris.Properties{
					InstanceKey: "k1", PolarisNamespace: "Test", PolarisToken: "t1", ServicePort: 8080,
				},
				ScopeEnvNames: []string{environment.Name, otherEnvironment.Name, environment.Name},
			}
			Expect(service.Create(ctx, app, config, false)).To(Succeed())

			stored, err := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
			Expect(err).NotTo(HaveOccurred())
			Expect(stored.EnvStates).To(BeEmpty())
			Expect(stored.GetEnvState(environment.Name).AppliedFields).To(BeNil())
			Expect(stored.GetEnvState(environment.Name).UpdatedAt).To(BeZero())
			Expect(stored.EnvWeights).To(Equal(map[string]int32{
				environment.Name:      polaris.DefaultEnvWeight,
				otherEnvironment.Name: polaris.DefaultEnvWeight,
			}))
		})

		It("should create no env states for an empty scope", func() {
			config := &polaris.PolarisConfig{
				AppID: app.ID,
				Name:  "cfg-empty-scope",
				Properties: polaris.Properties{
					InstanceKey: "k1", PolarisNamespace: "Test", PolarisToken: "t1", ServicePort: 8080,
				},
			}
			Expect(service.Create(ctx, app, config, false)).To(Succeed())

			stored, err := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
			Expect(err).NotTo(HaveOccurred())
			Expect(stored.EnvStates).To(BeEmpty())
			Expect(stored.EnvWeights).To(BeEmpty())
		})

		It("should ignore the weight factor when importing", func() {
			mockey.PatchConvey("import polaris with weight factor", GinkgoT(), func() {
				mockey.Mock((*polaris.PolarisPlatformManager).UpdateImportedService).To(func(
					*polaris.PolarisPlatformManager,
					context.Context,
					*accesspoint.AccessPoint,
					string, string, string,
					*polaris.UpdateServiceParams,
				) error {
					Fail("importing a config should not write polaris")
					return nil
				}).Build()

				config := &polaris.PolarisConfig{
					AppID: app.ID,
					Properties: polaris.Properties{
						InstanceKey: "imported", PolarisName: "imported-service",
						PolarisNamespace: "Test", PolarisToken: "imported-token",
						ServicePort: 8080, EnableWeightFactor: true,
					},
				}
				Expect(service.Create(ctx, app, config, false)).To(Succeed())

				stored, err := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(err).NotTo(HaveOccurred())
				Expect(stored.EnableWeightFactor).To(BeFalse())
				Expect(stored.DepSvcInstID.IsZero()).To(BeTrue())
			})
		})

		It("should create and link a managed Polaris service", func() {
			mockey.PatchConvey("create managed Polaris service", GinkgoT(), func() {
				serviceInstanceID := bson.NewObjectID()
				mockey.Mock((*polaris.PolarisPlatformManager).CreateService).To(func(
					_ *polaris.PolarisPlatformManager,
					_ context.Context,
					params *polaris.CreatePolarisServiceParams,
				) (*polaris.CreatePolarisServiceResult, error) {
					Expect(params.AppID).To(Equal(app.ID))
					Expect(params.WorkspaceID).To(Equal(app.WorkspaceID))
					Expect(params.EnableWeightFactor).To(BeFalse())
					return &polaris.CreatePolarisServiceResult{
						ServiceInstanceID: serviceInstanceID,
						Token:             "managed-token",
					}, nil
				}).Build()

				config := &polaris.PolarisConfig{
					AppID: app.ID,
					Properties: polaris.Properties{
						InstanceKey: "managed", PolarisName: "managed-service",
						PolarisNamespace: "Test", ServicePort: 8080, Operator: "owner",
					},
					ScopeEnvNames: []string{environment.Name},
				}
				Expect(service.Create(ctx, app, config, true)).To(Succeed())

				stored, err := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(err).NotTo(HaveOccurred())
				Expect(stored.DepSvcInstID).To(Equal(serviceInstanceID))
				Expect(stored.PolarisToken).To(Equal("managed-token"))
				Expect(stored.GetEnvState(environment.Name).AppliedFields).To(BeNil())
				Expect(stored.EnvWeights[environment.Name]).To(Equal(polaris.DefaultEnvWeight))
			})
		})
	})

	Describe("Service name length in scope envs", func() {
		var sharedEnv *bkmsenv.Environment

		BeforeEach(func() {
			// 30 + "-" + 13 位配置名 + "-polaris-service" = 60，带 "fab12-" 前缀后为 66
			app.Name = strings.Repeat("a", 30)
			sharedEnv = &bkmsenv.Environment{
				Name:        "feat-" + stringx.Random(6),
				WorkspaceID: app.WorkspaceID,
				Kind:        bkmsenv.EnvironmentKindFeature,
				OwnerAppID:  app.ID,
				SourceEnvID: environment.ID,
				NsSharing:   bkmsenv.NsSharing{ResPrefix: "fab12"},
				Cluster:     environment.Cluster,
			}
			Expect(envService.Create(ctx, sharedEnv)).To(Succeed())
		})

		newConfig := func(scopeEnvNames ...string) *polaris.PolarisConfig {
			return &polaris.PolarisConfig{
				AppID: app.ID,
				Properties: polaris.Properties{
					InstanceKey: "k1", PolarisName: "svc", PolarisNamespace: "Test",
					PolarisToken: "t1", ServicePort: 8080, Operator: "owner",
				},
				ScopeEnvNames: scopeEnvNames,
			}
		}

		It("accepts names that fit in the source env", func() {
			Expect(service.Create(ctx, app, newConfig(environment.Name), false)).To(Succeed())
		})

		It("rejects names too long even in a standard env", func() {
			app.Name = strings.Repeat("a", 34)
			err := service.Create(ctx, app, newConfig(environment.Name), false)
			Expect(errors.Is(err, polaris.ErrInvalidResourceName)).To(BeTrue())
			var nameErr *polaris.InvalidResourceNameError
			Expect(errors.As(err, &nameErr)).To(BeTrue())
			Expect(nameErr.EnvName).To(Equal(environment.Name))
			Expect(nameErr.Name).To(ContainSubstring(app.Name))
		})

		It("rejects creating a config before creating the polaris service", func() {
			mockey.PatchConvey("reject too long name", GinkgoT(), func() {
				createSvc := mockey.Mock((*polaris.PolarisPlatformManager).CreateService).Return(
					&polaris.CreatePolarisServiceResult{}, nil,
				).Build()

				err := service.Create(ctx, app, newConfig(environment.Name, sharedEnv.Name), true)
				Expect(errors.Is(err, polaris.ErrInvalidResourceName)).To(BeTrue())
				Expect(createSvc.Times()).To(BeZero())
				Expect(configStore.List(ctx, polaris.ByApp(app.ID))).To(BeEmpty())
			})
		})

		It("rejects adding the env to the scope of an existing config", func() {
			config := newConfig(environment.Name)
			Expect(service.Create(ctx, app, config, false)).To(Succeed())

			_, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
				ScopeEnvNames: []string{environment.Name, sharedEnv.Name},
			})
			Expect(errors.Is(err, polaris.ErrInvalidResourceName)).To(BeTrue())

			stored, getErr := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
			Expect(getErr).NotTo(HaveOccurred())
			Expect(stored.ScopeEnvNames).To(Equal([]string{environment.Name}))
		})
	})

	Describe("GetImportedService", func() {
		It("should return the online weight factor after token verification succeeds", func() {
			mockey.PatchConvey("describe imported polaris", GinkgoT(), func() {
				mockey.Mock((*polaris.PolarisPlatformManager).GetImportedService).To(func(
					_ *polaris.PolarisPlatformManager,
					_ context.Context,
					ap *accesspoint.AccessPoint,
					name, namespace, token string,
				) (*polaris.RemotePolarisService, error) {
					Expect(ap.ID).To(Equal(accesspoint.PlatformID))
					Expect(name).To(Equal("imported-service"))
					Expect(namespace).To(Equal("Test"))
					Expect(token).To(Equal("imported-token"))
					return &polaris.RemotePolarisService{
						Name:               "imported-service",
						Namespace:          "Test",
						Owners:             "alice",
						EnableWeightFactor: true,
						Metadata: map[string]string{
							"internal-enable-dynamic-weight": "true",
						},
					}, nil
				}).Build()

				info, err := service.GetImportedService(ctx, app, "", "imported-service", "Test", "imported-token")
				Expect(err).NotTo(HaveOccurred())
				Expect(info.EnableWeightFactor).To(BeTrue())
				Expect(info.Name).To(Equal("imported-service"))
				Expect(info.Owners).To(Equal("alice"))
			})
		})

		It("should return an error when the polaris token is rejected", func() {
			mockey.PatchConvey("imported polaris token rejected", GinkgoT(), func() {
				mockey.Mock((*polaris.PolarisPlatformManager).GetImportedService).Return(
					nil, errors.New("verify polaris token: polaris api error: invalid token"),
				).Build()

				_, err := service.GetImportedService(ctx, app, "", "imported-service", "Test", "bad-token")
				Expect(err).To(MatchError(ContainSubstring("invalid token")))
			})
		})

		It("should require the service token on the platform access point", func() {
			_, err := service.GetImportedService(ctx, app, "", "imported-service", "Test", "")
			Expect(err).To(MatchError(polaris.ErrServiceTokenRequired))
			Expect(polarisapierrs.ClientRules(err)).NotTo(BeNil())
		})

		It("should reject a namespace outside the fixed list on the platform access point", func() {
			_, err := service.GetImportedService(ctx, app, "", "imported-service", "Unknown", "token")
			Expect(errors.Is(err, polaris.ErrInvalidNamespace)).To(BeTrue())
		})
	})

	Describe("UpdateImportedPolaris", func() {
		It("should write the weight factor to polaris", func() {
			mockey.PatchConvey("switch imported weight factor on", GinkgoT(), func() {
				mockey.Mock((*polaris.PolarisPlatformManager).UpdateImportedService).To(func(
					_ *polaris.PolarisPlatformManager,
					_ context.Context,
					ap *accesspoint.AccessPoint,
					name, namespace, token string,
					params *polaris.UpdateServiceParams,
				) error {
					Expect(ap.ID).To(Equal(accesspoint.PlatformID))
					Expect(name).To(Equal("shared-service"))
					Expect(namespace).To(Equal("Test"))
					Expect(token).To(Equal("imported-token"))
					Expect(params.Owners).To(BeNil())
					Expect(*params.EnableWeightFactor).To(BeTrue())
					return nil
				}).Build()

				Expect(service.UpdateImportedPolaris(
					ctx, app, "", "shared-service", "Test", "imported-token", true,
				)).To(Succeed())
			})
		})

		It("should return the polaris error when the token is rejected", func() {
			mockey.PatchConvey("switch imported weight factor with bad token", GinkgoT(), func() {
				mockey.Mock((*polaris.PolarisPlatformManager).UpdateImportedService).
					Return(polarisprovider.ErrUnauthorized).Build()

				err := service.UpdateImportedPolaris(
					ctx, app, "", "imported-service", "Test", "bad-token", true,
				)
				Expect(err).To(MatchError(polarisprovider.ErrUnauthorized))
			})
		})
	})

	Describe("GetRemoteServices", func() {
		It("should read each polaris service once and leave a nil when the read fails", func() {
			mockey.PatchConvey("get remote polaris services", GinkgoT(), func() {
				calls := 0
				mockey.Mock((*polaris.PolarisPlatformManager).GetService).To(func(
					_ *polaris.PolarisPlatformManager,
					_ context.Context,
					_ *accesspoint.AccessPoint,
					name, namespace string,
				) (*polaris.RemotePolarisService, error) {
					calls++
					if name == "missing" {
						return nil, errors.New("polaris unavailable")
					}
					Expect(namespace).To(Equal("Test"))
					Expect(name).To(Equal("shared"))
					return &polaris.RemotePolarisService{EnableWeightFactor: true}, nil
				}).Build()

				shared := newTestConfig(app.ID, "cfg-shared-a", nil, nil)
				shared.PolarisName = "shared"
				other := newTestConfig(app.ID, "cfg-shared-b", nil, nil)
				other.PolarisName = "shared"
				missing := newTestConfig(app.ID, "cfg-missing", nil, nil)
				missing.PolarisName = "missing"

				services := service.GetRemoteServices(ctx, app, []*polaris.PolarisConfig{shared, other, missing})
				Expect(calls).To(Equal(2))
				Expect(services["cfg-shared-a"].EnableWeightFactor).To(BeTrue())
				Expect(services["cfg-shared-b"]).To(BeIdenticalTo(services["cfg-shared-a"]))
				Expect(services).To(HaveKey("cfg-missing"))
				Expect(services["cfg-missing"]).To(BeNil())
			})
		})
	})

	Describe("Update", func() {
		It("should wait for deploy before creating a state for a newly scoped environment", func() {
			config := newTestConfig(app.ID, "cfg-update", nil, nil)
			Expect(configStore.Create(ctx, config)).To(Succeed())

			updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
				ScopeEnvNames: []string{environment.Name},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(updated.EnvStates).NotTo(HaveKey(environment.Name))
			Expect(updated.EnvWeights[environment.Name]).To(Equal(polaris.DefaultEnvWeight))
		})

		It("should reject an empty operator", func() {
			config := newTestConfig(app.ID, "cfg-operator-empty", nil, nil)
			config.DepSvcInstID = bson.NewObjectID()
			config.Operator = "zhangsan"
			Expect(configStore.Create(ctx, config)).To(Succeed())

			empty := ""
			_, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{Operator: &empty})
			Expect(err).To(MatchError(polaris.ErrOperatorEmpty))

			stored, getErr := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
			Expect(getErr).NotTo(HaveOccurred())
			Expect(stored.Operator).To(Equal("zhangsan"))
		})

		It("should reject operator updates for imported polaris services", func() {
			config := newTestConfig(app.ID, "cfg-operator-imported", nil, nil)
			config.Operator = "zhangsan"
			Expect(configStore.Create(ctx, config)).To(Succeed())

			operator := "lisi"
			_, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{Operator: &operator})
			Expect(err).To(MatchError(polaris.ErrNotManaged))

			stored, getErr := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
			Expect(getErr).NotTo(HaveOccurred())
			Expect(stored.Operator).To(Equal("zhangsan"))
		})

		It("should write polaris when an imported config sets the weight factor", func() {
			mockey.PatchConvey("patch imported polaris weight factor", GinkgoT(), func() {
				config := newTestConfig(app.ID, "cfg-weight-factor-imported", nil, nil)
				config.EnableWeightFactor = true
				Expect(configStore.Create(ctx, config)).To(Succeed())

				enabled := true
				mockey.Mock((*polaris.PolarisPlatformManager).UpdateImportedService).To(func(
					_ *polaris.PolarisPlatformManager,
					_ context.Context,
					_ *accesspoint.AccessPoint,
					name, namespace, token string,
					params *polaris.UpdateServiceParams,
				) error {
					Expect(name).To(Equal(config.PolarisName))
					Expect(namespace).To(Equal(config.PolarisNamespace))
					Expect(token).To(Equal(config.PolarisToken))
					Expect(params.Owners).To(BeNil())
					Expect(*params.EnableWeightFactor).To(BeTrue())
					return nil
				}).Build()

				updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
					EnableWeightFactor: &enabled,
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(updated.EnableWeightFactor).To(BeFalse())
			})
		})

		It("should not touch polaris when patching unrelated fields of an imported config", func() {
			mockey.PatchConvey("patch imported polaris unrelated field", GinkgoT(), func() {
				config := newTestConfig(app.ID, "cfg-imported-unrelated", nil, nil)
				Expect(configStore.Create(ctx, config)).To(Succeed())

				mockey.Mock((*polaris.PolarisPlatformManager).UpdateImportedService).To(func(
					*polaris.PolarisPlatformManager,
					context.Context,
					*accesspoint.AccessPoint,
					string, string, string,
					*polaris.UpdateServiceParams,
				) error {
					Fail("patching unrelated fields should not write polaris")
					return nil
				}).Build()

				port := int32(9090)
				updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
					ServicePort: &port,
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(updated.ServicePort).To(Equal(port))
			})
		})

		It("should sync polaris owners then persist operator for managed configs", func() {
			mockey.PatchConvey("update managed polaris owners", GinkgoT(), func() {
				config := newTestConfig(app.ID, "cfg-operator-managed", nil, nil)
				config.DepSvcInstID = bson.NewObjectID()
				config.Operator = "zhangsan"
				Expect(configStore.Create(ctx, config)).To(Succeed())

				mockey.Mock((*polaris.PolarisPlatformManager).UpdateService).To(func(
					_ *polaris.PolarisPlatformManager,
					_ context.Context,
					got *polaris.PolarisConfig,
					params *polaris.UpdateServiceParams,
				) error {
					Expect(got.Name).To(Equal(config.Name))
					Expect(*params.Owners).To(Equal("lisi"))
					Expect(params.EnableWeightFactor).To(BeNil())
					return nil
				}).Build()

				operator := "lisi"
				updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{Operator: &operator})
				Expect(err).NotTo(HaveOccurred())
				Expect(updated.Operator).To(Equal("lisi"))
			})
		})

		It("should not enqueue dynamic apply when only operator is updated", func() {
			mockey.PatchConvey("operator-only update skips dynamic apply", GinkgoT(), func() {
				enqueued := 0
				service = polaris.NewPolarisConfigService(
					db,
					polaris.NewPolarisPlatformManager(db),
					envStateManager,
					envvars.NewUnifiedEnvVarsReader(db, appDepsVarReader, polarisVarReader),
					func(_ context.Context, _, _, _ string) error {
						enqueued++
						return nil
					},
				)

				applied := redeployFields("k1", "t1", 8080)
				config := newTestConfig(
					app.ID,
					"cfg-operator-no-apply",
					[]string{environment.Name},
					map[string]polaris.PolarisEnvState{
						environment.Name: envState(applied),
					},
				)
				config.DepSvcInstID = bson.NewObjectID()
				config.Operator = "zhangsan"
				Expect(configStore.Create(ctx, config)).To(Succeed())

				mockey.Mock((*polaris.PolarisPlatformManager).UpdateService).Return(nil).Build()

				operator := "lisi"
				_, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{Operator: &operator})
				Expect(err).NotTo(HaveOccurred())
				Expect(enqueued).To(Equal(0))
			})
		})

		It("should not persist operator when polaris owner sync fails", func() {
			mockey.PatchConvey("polaris owners update fails", GinkgoT(), func() {
				config := newTestConfig(app.ID, "cfg-operator-sync-fail", nil, nil)
				config.DepSvcInstID = bson.NewObjectID()
				config.Operator = "zhangsan"
				Expect(configStore.Create(ctx, config)).To(Succeed())

				mockey.Mock((*polaris.PolarisPlatformManager).UpdateService).Return(
					errors.New("invalid owners"),
				).Build()

				operator := "lisi"
				_, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{Operator: &operator})
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring("invalid owners"))

				stored, getErr := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(getErr).NotTo(HaveOccurred())
				Expect(stored.Operator).To(Equal("zhangsan"))
			})
		})
	})

	Describe("Weight factor", func() {
		It("should not store or write the weight factor when importing", func() {
			mockey.PatchConvey("import polaris with weight factor on", GinkgoT(), func() {
				config := newTestConfig(app.ID, "cfg-weight-factor-import", []string{environment.Name}, nil)
				config.EnableWeightFactor = true
				mockey.Mock((*polaris.PolarisPlatformManager).UpdateImportedService).To(func(
					*polaris.PolarisPlatformManager,
					context.Context,
					*accesspoint.AccessPoint,
					string, string, string,
					*polaris.UpdateServiceParams,
				) error {
					Fail("importing a config should not write polaris")
					return nil
				}).Build()
				Expect(service.Create(ctx, app, config, false)).To(Succeed())

				stored, err := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(err).NotTo(HaveOccurred())
				Expect(stored.EnableWeightFactor).To(BeFalse())
				Expect(stored.DepSvcInstID.IsZero()).To(BeTrue())
				Expect(stored.EnvDynamicWeights).To(BeEmpty())
			})
		})

		It("should write polaris metadata without storing the switch when creating a managed service", func() {
			mockey.PatchConvey("create managed polaris service with weight factor", GinkgoT(), func() {
				serviceInstanceID := bson.NewObjectID()
				mockey.Mock((*polaris.PolarisPlatformManager).CreateService).To(func(
					_ *polaris.PolarisPlatformManager,
					_ context.Context,
					params *polaris.CreatePolarisServiceParams,
				) (*polaris.CreatePolarisServiceResult, error) {
					Expect(params.EnableWeightFactor).To(BeTrue())
					return &polaris.CreatePolarisServiceResult{
						ServiceInstanceID: serviceInstanceID,
						Token:             "managed-token",
					}, nil
				}).Build()

				config := newTestConfig(app.ID, "cfg-weight-factor-create", []string{environment.Name}, nil)
				config.EnableWeightFactor = true
				config.Operator = "owner"
				Expect(service.Create(ctx, app, config, true)).To(Succeed())

				stored, err := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(err).NotTo(HaveOccurred())
				Expect(stored.EnableWeightFactor).To(BeFalse())
				Expect(stored.DepSvcInstID).To(Equal(serviceInstanceID))
				Expect(stored.EnvDynamicWeights).To(BeEmpty())
			})
		})

		It("should default the switch to off when create omits it", func() {
			config := newTestConfig(app.ID, "cfg-weight-factor-default", []string{environment.Name}, nil)
			Expect(service.Create(ctx, app, config, false)).To(Succeed())

			stored, err := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
			Expect(err).NotTo(HaveOccurred())
			Expect(stored.EnableWeightFactor).To(BeFalse())
		})

		It("should not enqueue dynamic apply when only the weight factor is updated", func() {
			mockey.PatchConvey("weight factor update skips dynamic apply", GinkgoT(), func() {
				enqueued := 0
				service = polaris.NewPolarisConfigService(
					db,
					polaris.NewPolarisPlatformManager(db),
					envStateManager,
					envvars.NewUnifiedEnvVarsReader(db, appDepsVarReader, polarisVarReader),
					func(_ context.Context, _, _, _ string) error {
						enqueued++
						return nil
					},
				)

				applied := redeployFields("k1", "t1", 8080)
				config := newTestConfig(
					app.ID,
					"cfg-weight-factor-no-apply",
					[]string{environment.Name},
					map[string]polaris.PolarisEnvState{environment.Name: envState(applied)},
				)
				config.DepSvcInstID = bson.NewObjectID()
				Expect(configStore.Create(ctx, config)).To(Succeed())
				mockey.Mock((*polaris.PolarisPlatformManager).UpdateService).Return(nil).Build()

				enabled := true
				updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
					EnableWeightFactor: &enabled,
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(updated.EnableWeightFactor).To(BeFalse())
				// 该字段不参与 CR 组装，单独更新不应空转下发
				Expect(enqueued).To(Equal(0))
				Expect(updated.GetEnvState(environment.Name).AppliedFields).To(Equal(applied))
			})
		})

		It("should keep the environment switches when turned off", func() {
			mockey.PatchConvey("keep env switches when weight factor off", GinkgoT(), func() {
				config := newTestConfig(
					app.ID,
					"cfg-weight-factor-off",
					[]string{environment.Name, otherEnvironment.Name},
					nil,
				)
				config.DepSvcInstID = bson.NewObjectID()
				config.EnableWeightFactor = true
				config.EnvDynamicWeights = map[string]bool{
					environment.Name:      true,
					otherEnvironment.Name: true,
				}
				Expect(configStore.Create(ctx, config)).To(Succeed())
				mockey.Mock((*polaris.PolarisPlatformManager).UpdateService).Return(nil).Build()

				disabled := false
				updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
					EnableWeightFactor: &disabled,
				})
				Expect(err).NotTo(HaveOccurred())
				// 环境级开关仍保留，配置级开关不落本地
				Expect(updated.EnvDynamicWeights).To(Equal(map[string]bool{
					environment.Name:      true,
					otherEnvironment.Name: true,
				}))
			})
		})

		It("should write polaris metadata without storing the switch for managed configs", func() {
			mockey.PatchConvey("sync weight factor on", GinkgoT(), func() {
				config := newTestConfig(app.ID, "cfg-weight-factor-managed-on", []string{environment.Name}, nil)
				config.DepSvcInstID = bson.NewObjectID()
				config.Operator = "zhangsan"
				Expect(configStore.Create(ctx, config)).To(Succeed())

				enabled := true
				mockey.Mock((*polaris.PolarisPlatformManager).UpdateService).To(func(
					_ *polaris.PolarisPlatformManager,
					_ context.Context,
					got *polaris.PolarisConfig,
					params *polaris.UpdateServiceParams,
				) error {
					Expect(got.Name).To(Equal(config.Name))
					Expect(params.Owners).To(BeNil())
					Expect(*params.EnableWeightFactor).To(BeTrue())
					return nil
				}).Build()

				updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
					EnableWeightFactor: &enabled,
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(updated.EnableWeightFactor).To(BeFalse())
			})
		})

		It("should delete polaris metadata when the managed switch is turned off", func() {
			mockey.PatchConvey("sync weight factor off", GinkgoT(), func() {
				config := newTestConfig(app.ID, "cfg-weight-factor-managed-off", []string{environment.Name}, nil)
				config.DepSvcInstID = bson.NewObjectID()
				config.Operator = "zhangsan"
				config.EnableWeightFactor = true
				Expect(configStore.Create(ctx, config)).To(Succeed())

				disabled := false
				operator := "lisi"
				mockey.Mock((*polaris.PolarisPlatformManager).UpdateService).To(func(
					_ *polaris.PolarisPlatformManager,
					_ context.Context,
					_ *polaris.PolarisConfig,
					params *polaris.UpdateServiceParams,
				) error {
					Expect(*params.Owners).To(Equal("lisi"))
					Expect(*params.EnableWeightFactor).To(BeFalse())
					return nil
				}).Build()

				updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
					EnableWeightFactor: &disabled,
					Operator:           &operator,
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(updated.EnableWeightFactor).To(BeFalse())
				Expect(updated.Operator).To(Equal("lisi"))
			})
		})
	})

	Describe("Environment weights", func() {
		It("should persist a pending environment weight without touching deployment state", func() {
			config := newTestConfig(
				app.ID,
				"cfg-weight-pending-deploy",
				[]string{environment.Name},
				nil,
			)
			Expect(service.Create(ctx, app, config, false)).To(Succeed())

			updated, err := service.UpdateEnvWeight(ctx, app, config, environment.Name, 0, nil)

			Expect(err).NotTo(HaveOccurred())
			Expect(updated.EnvWeights).To(Equal(map[string]int32{environment.Name: 0}))
			Expect(updated.GetEnvState(environment.Name).AppliedFields).To(BeNil())
			Consistently(func(g Gomega) {
				stored, getErr := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				g.Expect(getErr).NotTo(HaveOccurred())
				g.Expect(stored.EnvStates).NotTo(HaveKey(environment.Name))
			}).WithTimeout(200 * time.Millisecond).Should(Succeed())
		})

		It("should drop weight when an undeployed environment leaves scope", func() {
			config := newTestConfig(
				app.ID,
				"cfg-weight-drop-undeployed",
				[]string{environment.Name},
				nil,
			)
			config.EnvWeights = map[string]int32{environment.Name: 35}
			Expect(configStore.Create(ctx, config)).To(Succeed())

			updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
				ScopeEnvNames: []string{},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(updated.EnvWeights).NotTo(HaveKey(environment.Name))
		})

		It("should retain weight when a deployed environment leaves scope", func() {
			applied := redeployFields("k1", "t1", 8080)
			config := newTestConfig(
				app.ID,
				"cfg-weight-retain-deployed",
				[]string{environment.Name},
				map[string]polaris.PolarisEnvState{
					environment.Name: envState(applied),
				},
			)
			config.EnvWeights = map[string]int32{environment.Name: 35}
			Expect(configStore.Create(ctx, config)).To(Succeed())

			updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
				ScopeEnvNames: []string{},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(updated.EnvWeights[environment.Name]).To(Equal(int32(35)))
			Expect(updated.EnvStates).To(HaveKey(environment.Name))
		})

		It("should reuse retained weight when a deployed environment returns to scope", func() {
			applied := redeployFields("old-key", "t1", 8080)
			config := newTestConfig(
				app.ID,
				"cfg-weight-readd",
				[]string{environment.Name},
				map[string]polaris.PolarisEnvState{
					environment.Name: envState(applied),
				},
			)
			config.EnvWeights = map[string]int32{environment.Name: 35}
			Expect(configStore.Create(ctx, config)).To(Succeed())

			removed, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
				ScopeEnvNames: []string{},
			})
			Expect(err).NotTo(HaveOccurred())

			readded, err := service.Update(ctx, app, removed, &polaris.ConfigUpdateData{
				ScopeEnvNames: []string{environment.Name},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(readded.EnvWeights[environment.Name]).To(Equal(int32(35)))
		})

		It("should return a patch error without persisting weight when other fields are pending modify", func() {
			applied := redeployFields("k1", "t1", 8080)
			staleApplied := redeployFields("old-key", "t1", 8080)
			config := newTestConfig(
				app.ID,
				"cfg-weight-put",
				[]string{environment.Name, otherEnvironment.Name},
				map[string]polaris.PolarisEnvState{
					environment.Name:      envState(staleApplied),
					otherEnvironment.Name: envState(applied),
				},
			)
			config.EnvWeights = map[string]int32{otherEnvironment.Name: 20}
			Expect(configStore.Create(ctx, config)).To(Succeed())

			mockey.PatchConvey("cluster discovery fails", GinkgoT(), func() {
				mockPolarisDiscoveryFailure()

				updated, err := service.UpdateEnvWeight(ctx, app, config, environment.Name, 0, nil)
				Expect(err).To(MatchError(ContainSubstring("patch env weight")))
				Expect(updated).To(BeNil())
				stored, getErr := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(getErr).NotTo(HaveOccurred())
				Expect(stored.EnvWeights).NotTo(HaveKey(environment.Name))
				Expect(stored.EnvWeights[otherEnvironment.Name]).To(Equal(int32(20)))
				Expect(polaris.PolarisEnvStatus(
					stored, environment.Name, stored.GetEnvState(environment.Name),
				)).To(Equal(polaris.PolarisEnvStatusPendingModify))
				Expect(stored.GetEnvState(environment.Name).LastError).To(BeEmpty())
			})
		})

		It("should return a patch error without changing an out-of-scope deployed weight", func() {
			applied := redeployFields("k1", "t1", 8080)
			config := newTestConfig(
				app.ID,
				"cfg-weight-put-pending-delete",
				nil,
				map[string]polaris.PolarisEnvState{
					environment.Name: envState(applied),
				},
			)
			config.EnvWeights = map[string]int32{environment.Name: 20}
			Expect(configStore.Create(ctx, config)).To(Succeed())

			mockey.PatchConvey("cluster discovery fails", GinkgoT(), func() {
				mockPolarisDiscoveryFailure()

				updated, err := service.UpdateEnvWeight(ctx, app, config, environment.Name, 25, nil)
				Expect(err).To(MatchError(ContainSubstring("patch env weight")))
				Expect(updated).To(BeNil())
				stored, getErr := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(getErr).NotTo(HaveOccurred())
				Expect(stored.EnvWeights[environment.Name]).To(Equal(int32(20)))
				Expect(stored.GetEnvState(environment.Name).LastError).To(BeEmpty())
			})
		})
	})

	Describe("Environment dynamic weights", func() {
		It("should persist the switch of an undeployed environment without any cluster call", func() {
			config := newTestConfig(app.ID, "cfg-dynamic-weight-pending", []string{environment.Name}, nil)
			config.EnableWeightFactor = true
			Expect(configStore.Create(ctx, config)).To(Succeed())

			updated, err := service.UpdateEnvWeight(ctx, app, config, environment.Name, 80, lo.ToPtr(true))

			Expect(err).NotTo(HaveOccurred())
			Expect(updated.EnvWeights[environment.Name]).To(Equal(int32(80)))
			Expect(updated.EnvDynamicWeights).To(Equal(map[string]bool{environment.Name: true}))
			Expect(polaris.PolarisEnvStatus(
				updated, environment.Name, updated.GetEnvState(environment.Name),
			)).To(Equal(polaris.PolarisEnvStatusPendingCreate))
		})

		It("should keep the switch untouched when the request omits it", func() {
			config := newTestConfig(app.ID, "cfg-dynamic-weight-omitted", []string{environment.Name}, nil)
			config.EnableWeightFactor = true
			config.EnvDynamicWeights = map[string]bool{environment.Name: true}
			Expect(configStore.Create(ctx, config)).To(Succeed())

			updated, err := service.UpdateEnvWeight(ctx, app, config, environment.Name, 60, nil)

			Expect(err).NotTo(HaveOccurred())
			Expect(updated.EnvWeights[environment.Name]).To(Equal(int32(60)))
			Expect(updated.EnvDynamicWeights[environment.Name]).To(BeTrue())
		})

		It("should drop the switch when an undeployed environment leaves scope", func() {
			config := newTestConfig(app.ID, "cfg-dynamic-weight-drop", []string{environment.Name}, nil)
			config.EnableWeightFactor = true
			config.EnvDynamicWeights = map[string]bool{environment.Name: true}
			Expect(configStore.Create(ctx, config)).To(Succeed())

			updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
				ScopeEnvNames: []string{},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(updated.EnvDynamicWeights).NotTo(HaveKey(environment.Name))
		})

		It("should retain and reuse the switch when a deployed environment leaves and returns to scope", func() {
			// 快照与当前配置不一致，回到 scope 时不会触发动态下发
			applied := redeployFields("old-key", "t1", 8080)
			config := newTestConfig(
				app.ID,
				"cfg-dynamic-weight-retain",
				[]string{environment.Name},
				map[string]polaris.PolarisEnvState{environment.Name: envState(applied)},
			)
			config.EnableWeightFactor = true
			config.EnvDynamicWeights = map[string]bool{environment.Name: true}
			Expect(configStore.Create(ctx, config)).To(Succeed())

			removed, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
				ScopeEnvNames: []string{},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(removed.EnvDynamicWeights[environment.Name]).To(BeTrue())

			readded, err := service.Update(ctx, app, removed, &polaris.ConfigUpdateData{
				ScopeEnvNames: []string{environment.Name},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(readded.EnvDynamicWeights[environment.Name]).To(BeTrue())
		})

		// 已部署环境走即时 Patch。集群侧的断言在带 k8s 标签的用例里，本机无集群时会跳过，
		// 所以这里直接拦下 applier，校验 service 算出的下发值。
		patchedDynamicWeight := func(
			configName string, weightFactor bool, stored, requested *bool,
		) bool {
			applied := redeployFields("k1", "t1", 8080)
			config := newTestConfig(
				app.ID,
				configName,
				[]string{environment.Name},
				map[string]polaris.PolarisEnvState{environment.Name: envState(applied)},
			)
			config.EnableWeightFactor = weightFactor
			if stored != nil {
				config.EnvDynamicWeights = map[string]bool{environment.Name: *stored}
			}
			Expect(configStore.Create(ctx, config)).To(Succeed())

			var patched bool
			mockey.Mock((*polaris.CRApplier).PatchWeight).To(func(
				_ *polaris.CRApplier,
				_ context.Context,
				_ *bkmsapp.Application,
				_ *bkmsenv.Environment,
				_ *polaris.PolarisConfig,
				_ int32,
				dynamicWeight bool,
			) error {
				patched = dynamicWeight
				return nil
			}).Build()

			_, err := service.UpdateEnvWeight(ctx, app, config, environment.Name, 40, requested)
			Expect(err).NotTo(HaveOccurred())
			return patched
		}

		It("should patch the requested switch while the weight factor is on", func() {
			mockey.PatchConvey("capture the patched dynamic weight", GinkgoT(), func() {
				Expect(patchedDynamicWeight(
					"cfg-dynamic-weight-patch-on", true, nil, lo.ToPtr(true),
				)).To(BeTrue())
			})
		})

		It("should patch the requested switch even while the weight factor is off", func() {
			mockey.PatchConvey("capture the patched dynamic weight", GinkgoT(), func() {
				Expect(patchedDynamicWeight(
					"cfg-dynamic-weight-patch-gated", false, nil, lo.ToPtr(true),
				)).To(BeTrue())
			})
		})

		It("should patch the stored switch when the request omits it", func() {
			mockey.PatchConvey("capture the patched dynamic weight", GinkgoT(), func() {
				Expect(patchedDynamicWeight(
					"cfg-dynamic-weight-patch-omitted", true, lo.ToPtr(true), nil,
				)).To(BeTrue())
			})
		})

		It("should not pre-create a default switch for an environment joining scope", func() {
			config := newTestConfig(app.ID, "cfg-dynamic-weight-no-default", []string{environment.Name}, nil)
			config.EnableWeightFactor = true
			Expect(configStore.Create(ctx, config)).To(Succeed())

			updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
				ScopeEnvNames: []string{environment.Name, otherEnvironment.Name},
			})
			Expect(err).NotTo(HaveOccurred())
			// 权重补默认值，动态权重开关缺省即关闭，不预建条目
			Expect(updated.EnvWeights).To(HaveKey(otherEnvironment.Name))
			Expect(updated.EnvDynamicWeights).To(BeEmpty())
		})
	})

	Describe("Immediate register mode", func() {
		BeforeEach(func() {
			// 即时下发要读取应用模型来渲染环境变量
			Expect(appmodel.CreateAppModel(ctx, db, &appmodel.AppModel{AppID: app.ID})).To(Succeed())
			DeferCleanup(func() { _ = appmodel.DeleteAppModel(ctx, db, app.ID) })
		})

		newImmediateConfig := func(name string, scopeEnvNames []string) *polaris.PolarisConfig {
			config := newTestConfig(app.ID, name, scopeEnvNames, nil)
			config.RegisterMode = polaris.RegisterModeImmediate
			return config
		}

		It("should not write per-env lastError when reading the app model fails", func() {
			Expect(appmodel.DeleteAppModel(ctx, db, app.ID)).To(Succeed())
			config := newImmediateConfig("cfg-immediate-no-model", []string{environment.Name, otherEnvironment.Name})

			err := service.Create(ctx, app, config, false)
			Expect(err).To(MatchError(polaris.ErrClusterSyncFailed))
			Expect(err).To(MatchError(ContainSubstring("get app model")))

			stored, getErr := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
			Expect(getErr).NotTo(HaveOccurred())
			Expect(stored.EnvStates).To(BeEmpty())
		})

		It("should keep the config and record the failure on every scoped environment", func() {
			config := newImmediateConfig("cfg-immediate-create", []string{environment.Name, otherEnvironment.Name})

			mockey.PatchConvey("cluster discovery fails", GinkgoT(), func() {
				mockPolarisDiscoveryFailure()

				err := service.Create(ctx, app, config, false)
				Expect(err).To(MatchError(polaris.ErrClusterSyncFailed))
				Expect(err).To(MatchError(ContainSubstring(environment.Name)))
				Expect(err).To(MatchError(ContainSubstring(otherEnvironment.Name)))

				stored, getErr := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(getErr).NotTo(HaveOccurred())
				for _, envName := range []string{environment.Name, otherEnvironment.Name} {
					state := stored.GetEnvState(envName)
					Expect(state.LastError).To(ContainSubstring("test discovery error"))
					Expect(state.AppliedFields).To(BeNil())
					Expect(polaris.PolarisEnvStatus(stored, envName, state)).
						To(Equal(polaris.PolarisEnvStatusPendingCreate))
				}
			})
		})

		It("should not touch the cluster when the scope is empty", func() {
			config := newImmediateConfig("cfg-immediate-empty-scope", nil)

			mockey.PatchConvey("cluster discovery fails", GinkgoT(), func() {
				mockPolarisDiscoveryFailure()

				Expect(service.Create(ctx, app, config, false)).To(Succeed())
				stored, getErr := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(getErr).NotTo(HaveOccurred())
				Expect(stored.EnvStates).To(BeEmpty())
			})
		})

		It("should drop the weight of an environment leaving scope even when it was applied", func() {
			config := newImmediateConfig("cfg-immediate-release-weight", []string{environment.Name})
			config.EnvWeights = map[string]int32{environment.Name: 35}
			config.EnvStates = map[string]polaris.PolarisEnvState{
				environment.Name: envState(redeployFields("k1", "t1", 8080)),
			}
			Expect(configStore.Create(ctx, config)).To(Succeed())

			mockey.PatchConvey("cluster discovery fails", GinkgoT(), func() {
				mockPolarisDiscoveryFailure()

				updated, err := service.Update(ctx, app, config, &polaris.ConfigUpdateData{
					ScopeEnvNames: []string{},
				})
				// 删除集群资源失败，环境记录保留下来供下次保存时重试
				Expect(err).To(MatchError(polaris.ErrClusterSyncFailed))
				Expect(updated.EnvWeights).NotTo(HaveKey(environment.Name))
				Expect(updated.GetEnvState(environment.Name).LastError).
					To(ContainSubstring("test discovery error"))
			})
		})

		It("should refuse to delete the config while its cluster resources remain", func() {
			config := newImmediateConfig("cfg-immediate-delete-blocked", []string{environment.Name})
			Expect(configStore.Create(ctx, config)).To(Succeed())

			mockey.PatchConvey("cluster discovery fails", GinkgoT(), func() {
				mockPolarisDiscoveryFailure()

				Expect(service.Delete(ctx, app, config)).To(MatchError(polaris.ErrClusterSyncFailed))
				_, err := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(err).NotTo(HaveOccurred())
			})
		})

		It("should leave on_deploy configs on the asynchronous path", func() {
			config := newTestConfig(app.ID, "cfg-on-deploy-create", []string{environment.Name}, nil)

			mockey.PatchConvey("cluster discovery fails", GinkgoT(), func() {
				mockPolarisDiscoveryFailure()

				// on_deploy 配置在部署前无需下发，创建不会触碰集群，也就不会失败
				Expect(service.Create(ctx, app, config, false)).To(Succeed())
				Consistently(func(g Gomega) {
					stored, getErr := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
					g.Expect(getErr).NotTo(HaveOccurred())
					g.Expect(stored.EnvStates).NotTo(HaveKey(environment.Name))
				}).WithTimeout(200 * time.Millisecond).Should(Succeed())
			})
		})
	})

	Describe("Delete", func() {
		It("should delete the linked service before deleting the config", func() {
			mockey.PatchConvey("delete linked Polaris service", GinkgoT(), func() {
				serviceInstanceID := bson.NewObjectID()
				mockey.Mock((*polaris.PolarisPlatformManager).DeleteService).To(func(
					_ *polaris.PolarisPlatformManager,
					_ context.Context,
					params *polaris.DeleteServiceParams,
				) error {
					Expect(params.ServiceInstanceID).To(Equal(serviceInstanceID))
					Expect(params.AppID).To(Equal(app.ID))
					return nil
				}).Build()

				config := &polaris.PolarisConfig{
					AppID: app.ID, Name: "cfg-delete", DepSvcInstID: serviceInstanceID,
				}
				Expect(configStore.Create(ctx, config)).To(Succeed())
				Expect(service.Delete(ctx, app, config)).To(Succeed())
				_, err := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(err).To(MatchError(polaris.ErrConfigNotFound))
			})
		})

		It("should keep the config when deleting the linked service fails", func() {
			mockey.PatchConvey("linked Polaris service deletion fails", GinkgoT(), func() {
				serviceInstanceID := bson.NewObjectID()
				mockey.Mock((*polaris.PolarisPlatformManager).DeleteService).
					Return(errors.New("some instances existed in service")).Build()

				config := &polaris.PolarisConfig{
					AppID: app.ID, Name: "cfg-delete-blocked", DepSvcInstID: serviceInstanceID,
				}
				Expect(configStore.Create(ctx, config)).To(Succeed())
				Expect(service.Delete(ctx, app, config)).To(MatchError(ContainSubstring("some instances existed")))
				_, err := configStore.Get(ctx, polaris.ByName(app.ID, config.Name))
				Expect(err).NotTo(HaveOccurred())
			})
		})
	})
})
