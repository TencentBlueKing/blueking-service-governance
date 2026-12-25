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

package capacity_test

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster/capacity"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
	infrasredis "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/redis"
)

type fakeMonitorBCS struct {
	bcs.Client
	onOverview func(projectCode, clusterID string) (*bcs.ClusterOverview, error)
	onQuery    func(projectCode, promql string) ([]bcs.MonitorSample, error)
}

func (f *fakeMonitorBCS) GetClusterOverview(
	_ context.Context,
	projectCode, clusterID string,
) (*bcs.ClusterOverview, error) {
	return f.onOverview(projectCode, clusterID)
}

func (f *fakeMonitorBCS) MonitorQuery(_ context.Context, projectCode, promql string) ([]bcs.MonitorSample, error) {
	return f.onQuery(projectCode, promql)
}

var _ = Describe("Cluster Capacity", func() {
	var (
		ctx context.Context
		svc *capacity.Service
	)

	BeforeEach(func() {
		ctx = context.Background()
		Expect(infrasredis.Client().FlushDB(ctx).Err()).To(Succeed())
		app := fxtest.New(GinkgoT(), fx.Provide(capacity.NewService), fx.Populate(&svc))
		app.RequireStart()
		DeferCleanup(app.RequireStop)
	})

	Describe("CalcMaxServiceIPs", func() {
		It("prefers MaxServiceNum when set", func() {
			Expect(capacity.CalcMaxServiceIPs(bcs.ClusterNetworkSettings{
				MaxServiceNum:   4096,
				ServiceIPv4CIDR: "172.16.0.0/16",
			})).To(Equal(4096.0))
		})

		It("falls back to ServiceIPv4CIDR subnet size", func() {
			Expect(capacity.CalcMaxServiceIPs(bcs.ClusterNetworkSettings{
				ServiceIPv4CIDR: "172.16.0.0/20",
			})).To(Equal(4096.0))
		})

		DescribeTable("handles Service CIDR boundaries", func(cidr string, expected float64) {
			settings := bcs.ClusterNetworkSettings{ServiceIPv4CIDR: cidr}
			Expect(capacity.CalcMaxServiceIPs(settings)).To(Equal(expected))
		},
			Entry("missing CIDR", "", 0.0),
			Entry("malformed CIDR", "invalid", 0.0),
			Entry("IPv6", "2001:db8::/64", 0.0),
			Entry("IPv4-mapped IPv6", "::ffff:192.0.2.1/128", 0.0),
			Entry("unspecified IPv4 range", "0.0.0.0/0", 0.0),
			Entry("single IPv4 address", "192.0.2.1/32", 1.0),
		)
	})

	Describe("GetClusterCapacity", func() {
		It("retries failed or ambiguous Service IP counts and accepts an empty vector as zero", func() {
			mockey.PatchConvey("Service IP count", GinkgoT(), func() {
				var calls atomic.Int32
				fake := &fakeMonitorBCS{
					onOverview: func(_, _ string) (*bcs.ClusterOverview, error) {
						return &bcs.ClusterOverview{}, nil
					},
					onQuery: func(_, _ string) ([]bcs.MonitorSample, error) {
						switch calls.Add(1) {
						case 1:
							return nil, context.DeadlineExceeded
						case 2:
							return []bcs.MonitorSample{{Value: 1}, {Value: 2}}, nil
						default:
							return nil, nil
						}
					},
				}
				mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
				mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()
				meta := capacity.ClusterMeta{ClusterID: "svc-count", ProjectCode: "demo"}
				_, err := svc.GetClusterCapacity(ctx, meta)
				Expect(err).To(MatchError(context.DeadlineExceeded))
				_, err = svc.GetClusterCapacity(ctx, meta)
				Expect(err).To(MatchError(ContainSubstring("service_ip_used")))
				got, err := svc.GetClusterCapacity(ctx, meta)
				Expect(err).NotTo(HaveOccurred())
				Expect(got.ServiceIP.Used).To(BeZero())
				Expect(calls.Load()).To(Equal(int32(3)))
			})
		})

		It("rejects incomplete metrics and retries without caching failures", func() {
			mockey.PatchConvey("partial metrics", GinkgoT(), func() {
				var calls atomic.Int32
				var fail atomic.Bool
				fail.Store(true)
				fake := &fakeMonitorBCS{onOverview: func(project, _ string) (*bcs.ClusterOverview, error) {
					calls.Add(1)
					if fail.Load() {
						return nil, context.DeadlineExceeded
					}
					if project == "b" {
						return &bcs.ClusterOverview{CPU: bcs.OverviewUsage{Used: 30}}, nil
					}
					return &bcs.ClusterOverview{CPU: bcs.OverviewUsage{Used: 20}}, nil
				}, onQuery: func(_, _ string) ([]bcs.MonitorSample, error) {
					return []bcs.MonitorSample{{Value: 20}}, nil
				}}
				mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
				mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()
				meta := capacity.ClusterMeta{ClusterID: "shared", ProjectCode: "a"}
				first, err := svc.GetClusterCapacity(ctx, meta)
				Expect(err).To(MatchError(ContainSubstring("cluster_overview")))
				Expect(first).To(BeNil())

				fail.Store(false)
				second, err := svc.GetClusterCapacity(ctx, meta)
				Expect(err).NotTo(HaveOccurred())
				Expect(second.CPU.Actual).To(HaveValue(Equal(20.0)))
				meta.ProjectCode = "b"
				meta.NetworkSettings.MaxServiceNum = 256
				third, err := svc.GetClusterCapacity(ctx, meta)
				Expect(err).NotTo(HaveOccurred())
				Expect(third.ServiceIP.Total).To(Equal(256.0))
				Expect(third.CPU.Actual).To(HaveValue(Equal(30.0)))
				Expect(calls.Load()).To(Equal(int32(3)))
			})
		})

		It("combines overview and Service IP usage, converts memory to GiB and caches both", func() {
			mockey.PatchConvey("query and cache", GinkgoT(), func() {
				var queryCalls atomic.Int32
				fake := &fakeMonitorBCS{
					onOverview: func(project, cluster string) (*bcs.ClusterOverview, error) {
						defer GinkgoRecover()
						queryCalls.Add(1)
						Expect(project).To(Equal("bkms-demo"))
						Expect(cluster).To(Equal("BCS-K8S-26929"))
						return &bcs.ClusterOverview{
							CPU: bcs.OverviewUsage{Total: 800, Request: 320.5, Used: 180.25},
							MemoryBytes: bcs.OverviewUsage{
								Total:   1024 << 30,
								Request: 512 << 30,
								Used:    256.5 * (1 << 30),
							},
						}, nil
					},
					onQuery: func(projectCode, promql string) ([]bcs.MonitorSample, error) {
						defer GinkgoRecover()
						queryCalls.Add(1)
						Expect(projectCode).To(Equal("bkms-demo"))
						Expect(promql).To(ContainSubstring(`kube_service_info{cluster_id="BCS-K8S-26929"`))
						Expect(promql).To(ContainSubstring(`cluster_ip!="", cluster_ip!="None"`))
						return []bcs.MonitorSample{{Value: 120}}, nil
					},
				}
				mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
				mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()

				meta := capacity.ClusterMeta{
					ClusterID:       "BCS-K8S-26929",
					ProjectCode:     "bkms-demo",
					NetworkSettings: bcs.ClusterNetworkSettings{MaxServiceNum: 4096},
				}

				got, err := svc.GetClusterCapacity(ctx, meta)
				Expect(err).To(BeNil())
				Expect(got.ClusterID).To(Equal("BCS-K8S-26929"))
				Expect(got.CPU.Total).To(Equal(800.0))
				Expect(got.CPU.Used).To(Equal(320.5))
				Expect(*got.CPU.Actual).To(Equal(180.25))
				Expect(got.Memory.Total).To(Equal(1024.0))
				Expect(got.Memory.Used).To(Equal(512.0))
				Expect(*got.Memory.Actual).To(Equal(256.5))
				Expect(got.ServiceIP.Total).To(Equal(4096.0))
				Expect(got.ServiceIP.Used).To(Equal(120.0))
				Expect(queryCalls.Load()).To(Equal(int32(2)))

				// 第二次查询应命中 Redis 缓存，不再调用 MonitorQuery
				meta.NetworkSettings.MaxServiceNum = 2048
				got2, err := svc.GetClusterCapacity(ctx, meta)
				Expect(err).To(BeNil())
				Expect(got2.CPU.Total).To(Equal(800.0))
				Expect(got2.ServiceIP.Total).To(Equal(2048.0))
				Expect(queryCalls.Load()).To(Equal(int32(2)))
			})
		})

		It("coalesces concurrent cache-miss queries via singleflight", func() {
			mockey.PatchConvey("singleflight", GinkgoT(), func() {
				var queryCalls atomic.Int32
				fake := &fakeMonitorBCS{
					onOverview: func(_, _ string) (*bcs.ClusterOverview, error) {
						queryCalls.Add(1)
						return &bcs.ClusterOverview{CPU: bcs.OverviewUsage{Total: 100}}, nil
					},
					onQuery: func(_, promql string) ([]bcs.MonitorSample, error) {
						queryCalls.Add(1)
						time.Sleep(20 * time.Millisecond)
						return nil, nil
					},
				}
				mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
				mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()

				meta := capacity.ClusterMeta{
					ClusterID:   "BCS-K8S-SF",
					ProjectCode: "bkms-demo",
				}

				const callers = 5
				var wg sync.WaitGroup
				wg.Add(callers)
				for range callers {
					go func() {
						defer GinkgoRecover()
						defer wg.Done()
						got, err := svc.GetClusterCapacity(ctx, meta)
						Expect(err).To(BeNil())
						Expect(got.CPU.Total).To(Equal(100.0))
					}()
				}
				wg.Wait()

				// 5 个并发请求应合并为一次概览和一次 Service IP 查询。
				Expect(queryCalls.Load()).To(Equal(int32(2)))
			})
		})
	})
})
