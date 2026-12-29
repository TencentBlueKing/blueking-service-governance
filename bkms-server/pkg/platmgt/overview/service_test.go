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

package overview

import (
	"context"
	"strings"
	"sync/atomic"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/testutil/dbfactory"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	bkmsworkspace "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/tenant"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

type fakeBCSClient struct {
	bcs.Client
	listCalls         atomic.Int32
	overviewCalls     atomic.Int32
	monitorCalls      atomic.Int32
	wrongTenant       atomic.Bool
	failOverviewA     bool
	clustersByProject map[string][]bcs.Cluster
	onQuery           func(projectCode, promql string) ([]bcs.MonitorSample, error)
}

func (f *fakeBCSClient) ListClustersByProject(ctx context.Context, projectID string) ([]bcs.Cluster, error) {
	f.listCalls.Add(1)
	if id, _ := tenant.GetTenantID(ctx); projectID == "proj-b-id" && id != "tenant-other" {
		f.wrongTenant.Store(true)
	}
	return f.clustersByProject[projectID], nil
}

func (f *fakeBCSClient) GetClusterOverview(
	ctx context.Context,
	projectCode, clusterID string,
) (*bcs.ClusterOverview, error) {
	f.overviewCalls.Add(1)
	if id, _ := tenant.GetTenantID(ctx); clusterID == "BCS-K8S-002" &&
		(id != "tenant-other" || projectCode != "proj-b") {
		f.wrongTenant.Store(true)
	}
	if f.failOverviewA && projectCode == "proj-a" {
		return nil, context.DeadlineExceeded
	}
	return &bcs.ClusterOverview{
		CPU:         bcs.OverviewUsage{Total: 100, Request: 40, Used: 20},
		MemoryBytes: bcs.OverviewUsage{Total: 200 << 30, Request: 80 << 30, Used: 50 << 30},
	}, nil
}

func (f *fakeBCSClient) MonitorQuery(ctx context.Context, projectCode, promql string) ([]bcs.MonitorSample, error) {
	f.monitorCalls.Add(1)
	if id, _ := tenant.GetTenantID(ctx); strings.Contains(promql, "BCS-K8S-002") &&
		(id != "tenant-other" || projectCode != "proj-b") {
		f.wrongTenant.Store(true)
	}
	return f.onQuery(projectCode, promql)
}

func cleanupOverviewCollections() {
	Expect(testutil.CleanupCollection("workspaces")).To(Succeed())
	Expect(testutil.CleanupCollection("environments")).To(Succeed())
	Expect(testutil.CleanupCollection("applications")).To(Succeed())
}

var _ = Describe("PlatOverviewService", Ordered, ContinueOnFailure, func() {
	BeforeAll(func() {
		Expect(testutil.SetUpGlobalDatabase()).To(Succeed())
		DeferCleanup(testutil.TeardownGlobalDatabase)
	})

	var (
		ctx            context.Context
		platCtx        context.Context
		diApp          *fxtest.App
		service        *Service
		workspaceStore *bkmsworkspace.WorkspaceStore
		appStore       *bkmsapp.ApplicationStore
		envStore       *store.GenericStore[envmodel.Environment]
	)

	BeforeEach(func() {
		ctx = testutil.NewDefaultTenantContext()
		platCtx = store.RequireExplicitTenantScope(ctx)

		workspaceStore = testutil.NewStore(GinkgoT(), bkmsworkspace.Meta)
		appStore = testutil.NewStore(GinkgoT(), bkmsapp.AppMeta)
		envStore = testutil.NewStore(GinkgoT(), envmodel.EnvMeta)

		// 平台总览按全库计数，必须清掉其他套件留下的空间、环境和应用。
		cleanupOverviewCollections()

		diApp = fxtest.New(
			GinkgoT(),
			FxModule,
			fx.Populate(&service),
		)
		diApp.RequireStart()
	})

	AfterEach(func() {
		cleanupOverviewCollections()
		if diApp != nil {
			diApp.RequireStop()
		}
	})

	It("returns empty statistics without bound clusters", func() {
		result, err := service.GetStatistics(platCtx)
		Expect(err).NotTo(HaveOccurred())
		Expect(result.ClusterCount).To(BeZero())
		Expect(result.WorkspaceCount).To(BeZero())
		items, err := service.ListWorkspaceResourceUsages(platCtx)
		Expect(err).NotTo(HaveOccurred())
		Expect(items.Results).To(BeEmpty())
		Expect(items.Statistics).To(BeZero())
		clusters, err := service.ListClusterCapacities(platCtx)
		Expect(err).NotTo(HaveOccurred())
		Expect(clusters.Results).To(BeEmpty())
		Expect(clusters.Statistics).To(BeZero())
	})

	It("aggregates overview, cluster capacities, and workspace resource usages across tenants", func() {
		mockey.PatchConvey("cross-tenant overview", GinkgoT(), func() {
			otherCtx := tenant.WithTenantID(context.Background(), "tenant-other")

			wsA := dbfactory.Workspace(ctx, workspaceStore)
			wsA.BkSystems.BkBCSProjectID = "proj-a-id"
			wsA.BkSystems.BkBCSProjectCode = "proj-a"
			Expect(bkmsworkspace.Update(ctx, workspaceStore, wsA)).To(Succeed())

			wsB := dbfactory.Workspace(otherCtx, workspaceStore)
			wsB.State = bkmsworkspace.StateDisabled
			wsB.BkSystems.BkBCSProjectID = "proj-b-id"
			wsB.BkSystems.BkBCSProjectCode = "proj-b"
			Expect(bkmsworkspace.Update(otherCtx, workspaceStore, wsB)).To(Succeed())

			defer func() {
				_ = bkmsworkspace.Delete(ctx, workspaceStore, wsA.ID)
				_ = bkmsworkspace.Delete(otherCtx, workspaceStore, wsB.ID)
			}()

			helmStores := &dbfactory.HelmApplicationStores{AppStore: appStore}
			appA := dbfactory.HelmApplication(ctx, helmStores, &dbfactory.HelmApplicationOpts{WorkspaceID: wsA.ID})
			appB := dbfactory.HelmApplication(
				otherCtx,
				helmStores,
				&dbfactory.HelmApplicationOpts{WorkspaceID: wsB.ID},
			)
			defer func() {
				_ = appStore.DeleteIfExists(ctx, bkmsapp.ByName(wsA.ID, appA.Name))
				_ = appStore.DeleteIfExists(otherCtx, bkmsapp.ByName(wsB.ID, appB.Name))
			}()

			// 空间 A 的两个环境共享同一个 (cluster-1, ns-shared)，验证共享命名空间去重
			envA1 := &envmodel.Environment{
				Name:        "dev",
				DisplayName: "开发环境",
				Type:        "development",
				WorkspaceID: wsA.ID,
				Cluster: envmodel.BizCluster{
					ProjectCode: "proj-a",
					ClusterID:   "BCS-K8S-001",
					Namespace:   "ns-shared",
				},
			}
			envA2 := &envmodel.Environment{
				NsSharing:   envmodel.NsSharing{ResPrefix: "fab12"},
				Name:        "test",
				DisplayName: "测试环境",
				Type:        "test",
				WorkspaceID: wsA.ID,
				Cluster: envmodel.BizCluster{
					ProjectCode: "proj-a",
					ClusterID:   "BCS-K8S-001",
					Namespace:   "ns-shared",
				},
			}
			envB1 := &envmodel.Environment{
				Name:        "prod",
				DisplayName: "生产环境",
				Type:        "production",
				WorkspaceID: wsB.ID,
				Cluster: envmodel.BizCluster{
					ProjectCode: "proj-b",
					ClusterID:   "BCS-K8S-002",
					Namespace:   "ns-b",
				},
			}
			defer func() {
				_ = envStore.Delete(ctx, store.ByID(envA1.ID))
				_ = envStore.Delete(ctx, store.ByID(envA2.ID))
				_ = envStore.Delete(otherCtx, store.ByID(envB1.ID))
			}()
			Expect(envStore.Create(ctx, envA1)).To(Succeed())
			Expect(envStore.Create(ctx, envA2)).To(Succeed())
			Expect(envStore.Create(otherCtx, envB1)).To(Succeed())

			fake := &fakeBCSClient{
				clustersByProject: map[string][]bcs.Cluster{
					"proj-a-id": {{
						ID:              "BCS-K8S-001",
						Name:            "Cluster A",
						NetworkSettings: bcs.ClusterNetworkSettings{MaxServiceNum: 4096},
					}},
					"proj-b-id": {{
						ID:              "BCS-K8S-002",
						Name:            "Cluster B",
						NetworkSettings: bcs.ClusterNetworkSettings{ServiceIPv4CIDR: "172.16.0.0/20"},
					}},
				},
				onQuery: func(_, promql string) ([]bcs.MonitorSample, error) {
					switch {
					case strings.Contains(promql, "kube_service_info"):
						return []bcs.MonitorSample{{Value: 30}}, nil
					case strings.Contains(promql, "kube_pod_status_ready"):
						if strings.Contains(promql, "BCS-K8S-001") {
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-shared"}, Value: 3},
								{Metric: map[string]string{"namespace": "kube-system"}, Value: 99},
							}, nil
						}
						return []bcs.MonitorSample{
							{Metric: map[string]string{"namespace": "ns-b"}, Value: 3},
						}, nil
					case strings.Contains(promql, "count by (namespace, phase)"):
						if strings.Contains(promql, "BCS-K8S-001") {
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-shared", "phase": "Running"}, Value: 4},
								{Metric: map[string]string{"namespace": "ns-shared", "phase": "Pending"}, Value: 2},
								{Metric: map[string]string{"namespace": "kube-system", "phase": "Running"}, Value: 99},
								{Metric: map[string]string{"namespace": "kube-system", "phase": "Pending"}, Value: 9},
							}, nil
						}
						return []bcs.MonitorSample{
							{Metric: map[string]string{"namespace": "ns-b", "phase": "Running"}, Value: 3},
							{Metric: map[string]string{"namespace": "ns-b", "phase": "Failed"}, Value: 1},
						}, nil
					case strings.Contains(promql, "requests_cpu_cores"):
						if strings.Contains(promql, "BCS-K8S-001") {
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-shared"}, Value: 8},
							}, nil
						}
						return []bcs.MonitorSample{{Metric: map[string]string{"namespace": "ns-b"}, Value: 4}}, nil
					case strings.Contains(promql, "limits_cpu_cores"):
						if strings.Contains(promql, "BCS-K8S-001") {
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-shared"}, Value: 16},
							}, nil
						}
						return []bcs.MonitorSample{{Metric: map[string]string{"namespace": "ns-b"}, Value: 8}}, nil
					case strings.Contains(promql, "requests_memory_bytes"):
						if strings.Contains(promql, "BCS-K8S-001") {
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-shared"}, Value: 16 * 1024 * 1024 * 1024},
							}, nil
						}
						return []bcs.MonitorSample{
							{Metric: map[string]string{"namespace": "ns-b"}, Value: 8 * 1024 * 1024 * 1024},
						}, nil
					case strings.Contains(promql, "limits_memory_bytes"):
						if strings.Contains(promql, "BCS-K8S-001") {
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-shared"}, Value: 32 * 1024 * 1024 * 1024},
							}, nil
						}
						return []bcs.MonitorSample{
							{Metric: map[string]string{"namespace": "ns-b"}, Value: 16 * 1024 * 1024 * 1024},
						}, nil
					default:
						return nil, nil
					}
				},
			}
			mockey.Mock(platformaccount.Get).To(func(ctx context.Context) (auth.User, bool) {
				if id, ok := tenant.GetTenantID(ctx); ok && id != "" {
					return auth.NewUserByID("pa-" + id), true
				}
				return auth.User{}, false
			}).Build()
			mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()

			stats, err := service.GetStatistics(platCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(stats.WorkspaceCount).To(Equal(2))
			Expect(stats.DisabledWorkspaceCount).To(Equal(1))
			Expect(stats.AppCount).To(Equal(2))
			Expect(stats.EnvCount).To(Equal(3))
			Expect(stats.ClusterCount).To(Equal(2))
			// 基础统计仅查数据库，不触发任何 BCS 外部调用。
			Expect(fake.listCalls.Load()).To(BeZero())
			Expect(fake.overviewCalls.Load()).To(BeZero())
			Expect(fake.monitorCalls.Load()).To(BeZero())

			list, err := service.ListClusterCapacities(platCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(list.Statistics.CPU.Total).To(Equal(200.0))
			Expect(list.Statistics.CPU.Requests).To(Equal(80.0))
			Expect(list.Statistics.Memory.Total).To(Equal(400.0))
			Expect(list.Statistics.Incomplete).To(BeFalse())
			Expect(fake.overviewCalls.Load()).To(Equal(int32(2)))
			caps := list.Results
			Expect(caps).To(HaveLen(2))
			Expect(caps[0].ClusterID).To(Equal("BCS-K8S-001"))
			Expect(caps[0].ClusterName).To(Equal("Cluster A"))
			Expect(caps[0].Envs).To(HaveLen(2))
			Expect(caps[0].TenantIDs).To(Equal([]string{caps[0].Envs[0].TenantID}))
			Expect(caps[1].TenantIDs).To(Equal([]string{"tenant-other"}))
			Expect(caps[0].ServiceIP.Total).To(Equal(4096.0))
			Expect(caps[1].ClusterID).To(Equal("BCS-K8S-002"))
			Expect(caps[1].ServiceIP.Total).To(Equal(4096.0))

			single, err := service.GetClusterCapacity(platCtx, "BCS-K8S-001")
			Expect(err).NotTo(HaveOccurred())
			Expect(single.ClusterName).To(Equal("Cluster A"))
			Expect(single.TenantIDs).To(Equal(caps[0].TenantIDs))

			_, err = service.GetClusterCapacity(platCtx, "BCS-K8S-NOT-BOUND")
			Expect(errors.Is(err, ErrClusterNotFound)).To(BeTrue())

			Expect(fake.wrongTenant.Load()).To(BeFalse())
			before := fake.listCalls.Load()
			usages, err := service.ListWorkspaceResourceUsages(platCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(fake.listCalls.Load()).To(Equal(before))
			Expect(usages.Results).To(HaveLen(2))
			Expect(usages.Statistics).To(Equal(InstanceStatistics{
				InstanceCount: 10, RunningInstanceCount: 6, PendingInstanceCount: 2, AbnormalInstanceCount: 4,
			}))
			byWS := make(map[string]WorkspaceResourceUsage)
			for _, u := range usages.Results {
				byWS[u.ID] = u
			}
			Expect(byWS[wsB.ID].TenantID).To(Equal("tenant-other"))
			Expect(byWS[wsA.ID].EnvCount).To(Equal(2))
			Expect(byWS[wsA.ID].InstanceCount).To(Equal(6))
			Expect(byWS[wsA.ID].RunningInstanceCount).To(Equal(3))
			Expect(byWS[wsA.ID].AbnormalInstanceCount).To(Equal(3))
			Expect(byWS[wsA.ID].PendingInstanceCount).To(Equal(2))
			Expect(byWS[wsA.ID].CPURequestCores).To(Equal(8.0))
			Expect(byWS[wsA.ID].MemoryRequestGiB).To(Equal(16.0))
			Expect(byWS[wsA.ID].AppCount).To(Equal(1))

			Expect(byWS[wsB.ID].EnvCount).To(Equal(1))
			Expect(byWS[wsB.ID].InstanceCount).To(Equal(4))
			Expect(byWS[wsB.ID].RunningInstanceCount).To(Equal(3))
			Expect(byWS[wsB.ID].AbnormalInstanceCount).To(Equal(1))
			Expect(byWS[wsB.ID].PendingInstanceCount).To(BeZero())
			Expect(byWS[wsB.ID].CPURequestCores).To(Equal(4.0))
			Expect(byWS[wsB.ID].AppCount).To(Equal(1))

			query := fake.onQuery
			fake.onQuery = func(project, promql string) ([]bcs.MonitorSample, error) {
				if project == "proj-a" && strings.Contains(promql, "kube_service_info") {
					return nil, context.DeadlineExceeded
				}
				return query(project, promql)
			}
			list, err = service.ListClusterCapacities(platCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(list.Statistics.Incomplete).To(BeFalse())
			Expect(list.Statistics.CPU.Total).To(Equal(200.0))
			Expect(list.Results[0].Errors.CapacityErr).To(MatchError(context.DeadlineExceeded))
			fake.onQuery = query

			// 集群 A 的资源查询失败不影响集群 B 的数据。
			fake.failOverviewA = true
			list, err = service.ListClusterCapacities(platCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(list.Statistics.Incomplete).To(BeTrue())
			Expect(list.Statistics.CPU.Total).To(Equal(100.0))
			caps = list.Results
			Expect(errors.Is(caps[0].Errors.CapacityErr, context.DeadlineExceeded)).To(BeTrue())
			Expect(hasClusterError(caps[1].Errors)).To(BeFalse())
			_, err = service.GetClusterCapacity(platCtx, "BCS-K8S-001")
			Expect(errors.Is(err, context.DeadlineExceeded)).To(BeTrue())

			// 空间只记录本空间用到的指标错误，不受未绑定该集群的空间影响。
			normal := fake.onQuery
			fake.onQuery = func(projectCode, query string) ([]bcs.MonitorSample, error) {
				if projectCode == "proj-a" && strings.Contains(query, "count by (namespace, phase)") {
					return nil, &bcs.MonitorError{StatusCode: 403, Detail: "private upstream detail"}
				}
				return normal(projectCode, query)
			}
			usages, err = service.ListWorkspaceResourceUsages(platCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(usages.Statistics.Incomplete).To(BeTrue())
			Expect(usages.Statistics.InstanceCount).To(Equal(4))
			for _, usage := range usages.Results {
				if usage.ID == wsA.ID {
					Expect(usage.FailedClusters).To(HaveLen(1))
					Expect(usage.FailedClusters[0].ClusterID).To(Equal("BCS-K8S-001"))
					Expect(usage.FailedClusters[0].Errors.CapacityErr).To(BeNil())
					var wsMonitorErr *bcs.MonitorError
					Expect(errors.As(usage.FailedClusters[0].Errors.NamespaceErr, &wsMonitorErr)).To(BeTrue())
					Expect(wsMonitorErr.StatusCode).To(Equal(403))
				} else {
					Expect(usage.FailedClusters).To(Equal([]FailedCluster{}))
				}
			}
		})
	})
})
