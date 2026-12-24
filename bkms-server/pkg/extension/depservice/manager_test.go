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

package depservice_test

import (
	"context"

	"github.com/TencentBlueKing/gopkg/stringx"
	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/fake"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/depservice/provider/types"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// fakeProvisionParams 满足 types.ProvisionParams，供 CreateServiceInstance 入参使用。
type fakeProvisionParams struct{}

func (fakeProvisionParams) Validate() error { return nil }

var _ = Describe("ServiceManager", func() {
	var (
		ctx      context.Context
		svcStore *model.ServiceStore
		insts    *model.ServiceInstanceStore
		mgr      *depservice.ServiceManager

		planName string
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		fake.Reset()

		svcStore = testutil.NewStore(GinkgoT(), model.ServiceMeta)
		insts = testutil.NewStore(GinkgoT(), model.ServiceInstanceMeta)
		mgr = depservice.New(testutil.NewDB(GinkgoT()))
		Expect(testutil.CleanupCollection("depservice_bindings")).To(Succeed())
		Expect(testutil.CleanupCollection("depservice_instances")).To(Succeed())
		Expect(testutil.CleanupCollection("depservice_services")).To(Succeed())

		// serviceName 使用 "fake"，provider.New 会走注册表返回 fake.Provider，无需 Mock
		planName = "default"
		Expect(svcStore.Create(ctx, &model.Service{
			Name:        "fake",
			DisplayName: "fake",
			Plans: []model.ServicePlan{{
				Name:         planName,
				ProviderType: model.ProviderTypeSystemAllocated,
				Config:       map[string]any{},
			}},
		})).To(Succeed())
	})

	AfterEach(func() {
		fake.Reset()
		Expect(testutil.CleanupMetaColl(model.ServiceInstanceMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(model.ServiceBindingMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(model.ServiceMeta)).To(Succeed())
		Expect(testutil.CleanupMetaColl(envmodel.EnvMeta)).To(Succeed())
	})

	insertInstance := func(inst *model.ServiceInstance) (bson.ObjectID, error) {
		err := insts.Create(ctx, inst)
		return inst.ID, err
	}

	createInstance := func(status model.InstanceStatus) bson.ObjectID {
		id, err := insertInstance(&model.ServiceInstance{
			Name:         "inst-" + stringx.Random(6),
			ServiceName:  "fake",
			PlanName:     planName,
			ProviderType: model.ProviderTypeSystemAllocated,
			ScopeType:    model.ScopeTypeWorkspace,
			WorkspaceID:  "ws-" + stringx.Random(6),
			Status:       status,
			Operator:     "tester",
		})
		Expect(err).NotTo(HaveOccurred())
		return id
	}

	Context("GetServiceInstance", func() {
		It("returns the instance from mongodb", func() {
			instID := createInstance(model.AvailableStatus)

			inst, err := mgr.GetServiceInstance(ctx, instID)
			Expect(err).NotTo(HaveOccurred())
			Expect(inst.ID).To(Equal(instID))
			Expect(inst.ServiceName).To(Equal("fake"))
		})

		It("returns not found for a missing instance", func() {
			_, err := mgr.GetServiceInstance(ctx, bson.NewObjectID())
			Expect(model.AsNotFoundError(err)).To(BeTrue())
		})
	})

	Context("DeleteServiceInstance", func() {
		It("deletes an available instance through a sync provider", func() {
			instID := createInstance(model.AvailableStatus)

			Expect(mgr.DeleteServiceInstance(ctx, instID)).To(Succeed())
			_, err := insts.Get(ctx, store.ByID(instID))
			Expect(model.AsNotFoundError(err)).To(BeTrue())
		})

		It("rejects delete while provisioning", func() {
			instID := createInstance(model.ProvisioningStatus)

			err := mgr.DeleteServiceInstance(ctx, instID)
			Expect(err).To(HaveOccurred())
			Expect(errors.Is(err, depservice.ErrInvalidArgument)).To(BeTrue())
			Expect(err.Error()).To(ContainSubstring("service instance is provisioning, cannot delete"))

			inst, getErr := insts.Get(ctx, store.ByID(instID))
			Expect(getErr).NotTo(HaveOccurred())
			Expect(inst.Status).To(Equal(model.ProvisioningStatus))
		})

		It("keeps deleting status for an async provider", func() {
			fake.Use(&fake.Provider{DeleteAsync: true})
			instID := createInstance(model.AvailableStatus)

			Expect(mgr.DeleteServiceInstance(ctx, instID)).To(Succeed())

			inst, err := insts.Get(ctx, store.ByID(instID))
			Expect(err).NotTo(HaveOccurred())
			Expect(inst.Status).To(Equal(model.DeletingStatus))
		})

		It("directly deletes a createFailed instance", func() {
			instID := createInstance(model.CreateFailedStatus)

			Expect(mgr.DeleteServiceInstance(ctx, instID)).To(Succeed())
			_, err := insts.Get(ctx, store.ByID(instID))
			Expect(model.AsNotFoundError(err)).To(BeTrue())
		})

		It("marks deleteFailed when the provider fails", func() {
			fake.Use(&fake.Provider{DeleteErr: errors.New("delete failed")})
			instID := createInstance(model.AvailableStatus)

			err := mgr.DeleteServiceInstance(ctx, instID)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("delete failed"))

			inst, getErr := insts.Get(ctx, store.ByID(instID))
			Expect(getErr).NotTo(HaveOccurred())
			Expect(inst.Status).To(Equal(model.DeleteFailedStatus))
			Expect(inst.Message).To(ContainSubstring("delete failed"))
		})
	})

	Context("CreateServiceInstance", func() {
		It("creates an available instance with a sync provider", func() {
			fake.Use(&fake.Provider{
				CreateResult: &types.CreateInstanceResult{
					InstConfig:  map[string]any{"key": "val"},
					Credentials: map[string]any{"token": "secret"},
				},
			})

			id, err := mgr.CreateServiceInstance(ctx, &depservice.CreateServiceInstanceParams{
				Name:        "inst-" + stringx.Random(6),
				ServiceName: "fake",
				PlanName:    planName,
				ScopeType:   model.ScopeTypeWorkspace,
				WorkspaceID: "ws-" + stringx.Random(6),
				Operator:    "tester",
				Params:      fakeProvisionParams{},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(id).NotTo(Equal(bson.NilObjectID))

			inst, getErr := insts.Get(ctx, store.ByID(id))
			Expect(getErr).NotTo(HaveOccurred())
			Expect(inst.Status).To(Equal(model.AvailableStatus))
			Expect(inst.Config["key"]).To(Equal("val"))
			Expect(inst.Credentials["token"]).To(Equal("secret"))
		})

		It("overrides the plan config for one call without changing the stored plan", func() {
			Expect(svcStore.Create(ctx, &model.Service{
				Name:        "fake-override",
				DisplayName: "fake-override",
				Plans: []model.ServicePlan{{
					Name:         planName,
					ProviderType: model.ProviderTypeSystemAllocated,
					Config:       map[string]any{"baseUrl": "http://platform", "keep": "yes"},
				}},
			})).To(Succeed())

			var gotConfig map[string]any
			mocker := mockey.Mock(provider.New).To(func(
				_ string, plan *model.ServicePlan,
			) (provider.ServiceProvider, error) {
				gotConfig = plan.Config
				return fake.NewProvider(), nil
			}).Build()
			defer mocker.UnPatch()

			_, err := mgr.CreateServiceInstance(ctx, &depservice.CreateServiceInstanceParams{
				Name:        "inst-" + stringx.Random(6),
				ServiceName: "fake-override",
				PlanName:    planName,
				ScopeType:   model.ScopeTypeWorkspace,
				WorkspaceID: "ws-" + stringx.Random(6),
				Operator:    "tester",
				Params:      fakeProvisionParams{},
			}, depservice.WithPlanConfig(map[string]any{"baseUrl": "http://ap", "token": "ap-token"}))
			Expect(err).NotTo(HaveOccurred())
			Expect(gotConfig).To(Equal(map[string]any{"baseUrl": "http://ap", "keep": "yes", "token": "ap-token"}))

			svc, getErr := svcStore.Get(ctx, model.ByName("fake-override"))
			Expect(getErr).NotTo(HaveOccurred())
			Expect(svc.Plans[0].Config).To(Equal(map[string]any{"baseUrl": "http://platform", "keep": "yes"}))
		})

		It("keeps provisioning status for an async provider", func() {
			fake.Use(&fake.Provider{CreateAsync: true})

			id, err := mgr.CreateServiceInstance(ctx, &depservice.CreateServiceInstanceParams{
				Name:        "inst-" + stringx.Random(6),
				ServiceName: "fake",
				PlanName:    planName,
				ScopeType:   model.ScopeTypeWorkspace,
				WorkspaceID: "ws-" + stringx.Random(6),
				Operator:    "tester",
				Params:      fakeProvisionParams{},
			})
			Expect(err).NotTo(HaveOccurred())

			inst, getErr := insts.Get(ctx, store.ByID(id))
			Expect(getErr).NotTo(HaveOccurred())
			Expect(inst.Status).To(Equal(model.ProvisioningStatus))
		})

		It("fails before writing an instance when provider is unknown", func() {
			unknownName := "unknown-" + stringx.Random(6)
			Expect(svcStore.Create(ctx, &model.Service{
				Name:        unknownName,
				DisplayName: unknownName,
				Plans: []model.ServicePlan{{
					Name:         planName,
					ProviderType: model.ProviderTypeSystemAllocated,
					Config:       map[string]any{},
				}},
			})).To(Succeed())

			id, err := mgr.CreateServiceInstance(ctx, &depservice.CreateServiceInstanceParams{
				Name:        "inst-" + stringx.Random(6),
				ServiceName: unknownName,
				PlanName:    planName,
				ScopeType:   model.ScopeTypeWorkspace,
				WorkspaceID: "ws-" + stringx.Random(6),
				Operator:    "tester",
				Params:      fakeProvisionParams{},
			})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("provider not found"))
			Expect(id).To(Equal(bson.NilObjectID))

			list, listErr := insts.List(ctx)
			Expect(listErr).NotTo(HaveOccurred())
			Expect(list).To(BeEmpty())
		})

		It("marks createFailed when the provider create fails", func() {
			fake.Use(&fake.Provider{CreateErr: errors.New("provider create failed")})

			id, err := mgr.CreateServiceInstance(ctx, &depservice.CreateServiceInstanceParams{
				Name:        "inst-" + stringx.Random(6),
				ServiceName: "fake",
				PlanName:    planName,
				ScopeType:   model.ScopeTypeWorkspace,
				WorkspaceID: "ws-" + stringx.Random(6),
				Operator:    "tester",
				Params:      fakeProvisionParams{},
			})
			Expect(err).To(HaveOccurred())
			Expect(id).NotTo(Equal(bson.NilObjectID))

			inst, getErr := insts.Get(ctx, store.ByID(id))
			Expect(getErr).NotTo(HaveOccurred())
			Expect(inst.Status).To(Equal(model.CreateFailedStatus))
			Expect(inst.Message).To(ContainSubstring("provider create failed"))
		})
	})

	Context("UpdateServiceInstance", func() {
		It("updates an instance through the provider", func() {
			instID := createInstance(model.AvailableStatus)

			Expect(mgr.UpdateServiceInstance(ctx, instID, fakeProvisionParams{})).To(Succeed())
		})

		It("returns the provider error", func() {
			fake.Use(&fake.Provider{UpdateErr: errors.New("update failed")})
			instID := createInstance(model.AvailableStatus)

			err := mgr.UpdateServiceInstance(ctx, instID, fakeProvisionParams{})
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("update failed"))
		})

		It("returns not found for a missing instance", func() {
			err := mgr.UpdateServiceInstance(ctx, bson.NewObjectID(), fakeProvisionParams{})
			Expect(model.AsNotFoundError(err)).To(BeTrue())
		})

		It("returns not supported when the provider has no updater", func() {
			Expect(svcStore.Create(ctx, &model.Service{
				Name:        "redis",
				DisplayName: "redis",
				Plans: []model.ServicePlan{{
					Name:         planName,
					ProviderType: model.ProviderTypeSystemAllocated,
					Config:       map[string]any{},
				}},
			})).To(Succeed())

			instID, err := insertInstance(&model.ServiceInstance{
				Name:         "redis-" + stringx.Random(6),
				ServiceName:  "redis",
				PlanName:     planName,
				ProviderType: model.ProviderTypeSystemAllocated,
				ScopeType:    model.ScopeTypeWorkspace,
				WorkspaceID:  "ws-" + stringx.Random(6),
				Status:       model.AvailableStatus,
				Operator:     "tester",
			})
			Expect(err).NotTo(HaveOccurred())

			err = mgr.UpdateServiceInstance(ctx, instID, fakeProvisionParams{})
			Expect(errors.Is(err, depservice.ErrUpdateNotSupported)).To(BeTrue())
		})
	})

	Context("ListServiceInstances", func() {
		It("filters by workspace", func() {
			wsID := "ws-" + stringx.Random(6)
			for i := 0; i < 3; i++ {
				_, err := insertInstance(&model.ServiceInstance{
					Name:         "inst-" + stringx.Random(6),
					ServiceName:  "fake",
					PlanName:     planName,
					ProviderType: model.ProviderTypeSystemAllocated,
					ScopeType:    model.ScopeTypeWorkspace,
					WorkspaceID:  wsID,
					Status:       model.AvailableStatus,
					Operator:     "tester",
				})
				Expect(err).NotTo(HaveOccurred())
			}
			// other workspace
			_ = createInstance(model.AvailableStatus)

			list, err := mgr.ListServiceInstances(ctx, &depservice.ListServiceInstancesParams{
				WorkspaceID: wsID,
				ServiceName: "fake",
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(list).To(HaveLen(3))
		})
	})

	Context("ServiceBinding", func() {
		createScopedInstance := func(wsID string, scope model.ScopeType, values ...string) bson.ObjectID {
			id, err := mgr.CreateServiceInstance(ctx, &depservice.CreateServiceInstanceParams{
				Name:        "inst-" + stringx.Random(6),
				ServiceName: "fake",
				PlanName:    planName,
				ScopeType:   scope,
				ScopeValues: values,
				WorkspaceID: wsID,
				Operator:    "tester",
				Params:      fakeProvisionParams{},
			})
			Expect(err).NotTo(HaveOccurred())
			return id
		}

		It("shares an instance across selected environments and rejects an out-of-scope update", func() {
			var svc *env.EnvService
			diApp := fxtest.New(GinkgoT(), env.FxModule, fx.Populate(&svc))
			diApp.RequireStart()
			DeferCleanup(diApp.RequireStop)
			wsID := "ws-" + stringx.Random(6)
			first := dbfactory.Env(ctx, svc, wsID)
			second := dbfactory.Env(ctx, svc, wsID)
			other := dbfactory.Env(ctx, svc, wsID)
			id := createScopedInstance(wsID, model.ScopeTypeEnv, first.Name, second.Name)
			byName := map[string]bson.ObjectID{first.Name: id, second.Name: id}
			binding, err := mgr.CreateServiceBinding(ctx, &depservice.CreateServiceBindingParams{
				Name: "cache", AppID: "app-1", WorkspaceID: wsID, ServiceName: "fake", EnvInstanceMap: byName,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(binding.InstanceIDs).To(Equal([]bson.ObjectID{id}))

			_, err = mgr.UpdateServiceBinding(ctx, "app-1", "fake", "cache", &depservice.UpdateServiceBindingParams{
				EnvInstanceMap: map[string]bson.ObjectID{first.Name: id, other.Name: id},
			})
			Expect(err).To(MatchError(depservice.ErrInvalidArgument))
			stored, err := mgr.GetServiceBinding(ctx, "app-1", "fake", "cache")
			Expect(err).NotTo(HaveOccurred())
			Expect(stored.EnvInstanceMap).To(Equal(byName))
		})

		It("binds types before environments exist and maintains references on replacement", func() {
			wsID := "ws-" + stringx.Random(6)
			id := createScopedInstance(wsID, model.ScopeTypeEnvType, "development", "test")
			byType := map[string]bson.ObjectID{"development": id, "test": id}
			binding, err := mgr.CreateServiceBinding(ctx, &depservice.CreateServiceBindingParams{
				Name: "cache", AppID: "app-1", WorkspaceID: wsID, ServiceName: "fake", EnvTypeInstanceMap: byType,
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(binding.InstanceIDs).To(Equal([]bson.ObjectID{id}))
			Expect(mgr.DeleteServiceInstance(ctx, id)).To(MatchError(depservice.ErrInvalidArgument))

			other := createScopedInstance(wsID, model.ScopeTypeWorkspace)
			updated, err := mgr.UpdateServiceBinding(
				ctx,
				"app-1",
				"fake",
				"cache",
				&depservice.UpdateServiceBindingParams{
					EnvTypeInstanceMap: map[string]bson.ObjectID{"test": other, "staging": other},
				},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(updated.EnvTypeInstanceMap).To(Equal(map[string]bson.ObjectID{"test": other, "staging": other}))
			Expect(updated.InstanceIDs).To(Equal([]bson.ObjectID{other}))
			Expect(mgr.DeleteServiceInstance(ctx, id)).To(Succeed())

			cleared, err := mgr.UpdateServiceBinding(
				ctx,
				"app-1",
				"fake",
				"cache",
				&depservice.UpdateServiceBindingParams{},
			)
			Expect(err).NotTo(HaveOccurred())
			Expect(cleared.EnvTypeInstanceMap).To(BeEmpty())
			Expect(cleared.InstanceIDs).To(BeEmpty())
		})

		It("rejects invalid types and instances that cannot serve the whole type", func() {
			wsID := "ws-" + stringx.Random(6)
			typed := createScopedInstance(wsID, model.ScopeTypeEnvType, "development", "test")
			named := createScopedInstance(wsID, model.ScopeTypeEnv, "test")
			workspace := createScopedInstance(wsID, model.ScopeTypeWorkspace)
			foreign := createScopedInstance(wsID+"-other", model.ScopeTypeWorkspace)
			for _, byType := range []map[string]bson.ObjectID{
				{"invalid": workspace},
				{"production": typed},
				{"test": named},
				{"test": foreign},
				{"test": bson.NilObjectID},
				{"test": bson.NewObjectID()},
			} {
				_, err := mgr.CreateServiceBinding(ctx, &depservice.CreateServiceBindingParams{
					Name: "cache", AppID: "app-1", WorkspaceID: wsID, ServiceName: "fake", EnvTypeInstanceMap: byType,
				})
				Expect(err).To(MatchError(depservice.ErrInvalidArgument), "mapping: %v", byType)
			}
		})

		It("creates an empty binding and lists it", func() {
			binding, err := mgr.CreateServiceBinding(ctx, &depservice.CreateServiceBindingParams{
				Name:        "session",
				AppID:       "app-1",
				WorkspaceID: "ws-" + stringx.Random(6),
				ServiceName: "redis",
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(binding.EnvInstanceMap).To(BeEmpty())
			Expect(binding.EnvVars).To(BeEmpty())

			list, err := mgr.ListServiceBindings(ctx, "app-1", "redis")
			Expect(err).NotTo(HaveOccurred())
			Expect(list).To(HaveLen(1))
		})

		It("rejects mapping an instance to an env that does not exist", func() {
			wsID := "ws-" + stringx.Random(6)
			_, err := mgr.CreateServiceBinding(ctx, &depservice.CreateServiceBindingParams{
				Name:           "cache",
				AppID:          "app-1",
				WorkspaceID:    wsID,
				ServiceName:    "redis",
				EnvInstanceMap: map[string]bson.ObjectID{"prod": bson.NewObjectID()},
			})
			Expect(err).To(MatchError(depservice.ErrInvalidArgument))
			Expect(err.Error()).To(ContainSubstring(`environment "prod" not found`))
		})

		It("maps an instance per env and rejects delete while referenced", func() {
			wsID := "ws-" + stringx.Random(6)
			Expect(testutil.NewStore(GinkgoT(), envmodel.EnvMeta).Create(ctx, &envmodel.Environment{
				WorkspaceID: wsID,
				Name:        "prod",
				Type:        "production",
			})).To(Succeed())
			instID, err := insertInstance(&model.ServiceInstance{
				Name:         "redis-" + stringx.Random(6),
				ServiceName:  "redis",
				PlanName:     planName,
				ProviderType: model.ProviderTypeSystemAllocated,
				ScopeType:    model.ScopeTypeWorkspace,
				WorkspaceID:  wsID,
				Status:       model.AvailableStatus,
				Operator:     "tester",
			})
			Expect(err).NotTo(HaveOccurred())

			_, err = mgr.CreateServiceBinding(ctx, &depservice.CreateServiceBindingParams{
				Name:           "cache",
				AppID:          "app-1",
				WorkspaceID:    wsID,
				ServiceName:    "redis",
				EnvInstanceMap: map[string]bson.ObjectID{"prod": instID},
				EnvVars:        map[string]string{"REDIS_HOST": "${{env.REDIS_HOST}}"},
			})
			Expect(err).NotTo(HaveOccurred())

			err = mgr.DeleteServiceInstance(ctx, instID)
			Expect(err).To(HaveOccurred())
			Expect(errors.Is(err, depservice.ErrInvalidArgument)).To(BeTrue())
			Expect(err.Error()).To(ContainSubstring("bindings"))
		})
	})
})
