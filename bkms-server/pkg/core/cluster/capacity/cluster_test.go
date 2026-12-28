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
	"net/netip"
	"sync/atomic"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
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

func (f *fakeMonitorBCS) MonitorQuery(ctx context.Context, projectCode, promql string) ([]bcs.MonitorSample, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return f.onQuery(projectCode, promql)
}

var _ = Describe("Cluster Capacity", func() {
	ctx := context.Background()

	Describe("Partial capacity", func() {
		It("keeps CPU and memory when the Service IP query fails", func() {
			mockey.PatchConvey("overview query", GinkgoT(), func() {
				var overviewCalls, monitorCalls atomic.Int32
				fake := &fakeMonitorBCS{
					onOverview: func(_, _ string) (*bcs.ClusterOverview, error) {
						overviewCalls.Add(1)
						return &bcs.ClusterOverview{
							CPU:         bcs.OverviewUsage{Total: 8, Request: 4, Used: 2},
							MemoryBytes: bcs.OverviewUsage{Total: 16 << 30, Request: 8 << 30, Used: 4 << 30},
						}, nil
					},
					onQuery: func(_, _ string) ([]bcs.MonitorSample, error) {
						monitorCalls.Add(1)
						return nil, context.DeadlineExceeded
					},
				}
				mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
				mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()
				meta := capacity.ClusterMeta{ClusterID: "overview", ProjectCode: "demo"}
				resources, err := capacity.GetClusterCapacity(ctx, meta)
				Expect(err).To(MatchError(context.DeadlineExceeded))
				Expect(resources).NotTo(BeNil())
				Expect(resources.CPU).To(Equal(capacity.ResourceUsage{Total: 8, Requests: 4, Used: 2}))
				Expect(resources.Memory).To(Equal(capacity.ResourceUsage{Total: 16, Requests: 8, Used: 4}))
				Expect(overviewCalls.Load()).To(Equal(int32(1)))
				Expect(monitorCalls.Load()).To(Equal(int32(1)))
			})
		})
	})

	Describe("CalcMaxServiceIPs", func() {
		ipv4 := netip.IPv4Unspecified()
		host := ipv4.Next()
		mapped := netip.AddrFrom16(host.As16())

		It("prefers MaxServiceNum when set", func() {
			Expect(capacity.CalcMaxServiceIPs(bcs.ClusterNetworkSettings{
				MaxServiceNum:   4096,
				ServiceIPv4CIDR: netip.PrefixFrom(ipv4, 16).String(),
			})).To(Equal(4096.0))
		})

		It("falls back to ServiceIPv4CIDR subnet size", func() {
			Expect(capacity.CalcMaxServiceIPs(bcs.ClusterNetworkSettings{
				ServiceIPv4CIDR: netip.PrefixFrom(ipv4, 20).String(),
			})).To(Equal(4096.0))
		})

		DescribeTable("handles Service CIDR boundaries", func(cidr string, expected float64) {
			settings := bcs.ClusterNetworkSettings{ServiceIPv4CIDR: cidr}
			Expect(capacity.CalcMaxServiceIPs(settings)).To(Equal(expected))
		},
			Entry("missing CIDR", "", 0.0),
			Entry("malformed CIDR", "xx.xx.xx.xx/24", 0.0),
			Entry("IPv6", netip.PrefixFrom(netip.IPv6Unspecified(), 64).String(), 0.0),
			Entry("IPv4-mapped IPv6", netip.PrefixFrom(mapped, 128).String(), 0.0),
			Entry("unspecified IPv4 range", netip.PrefixFrom(ipv4, 0).String(), 0.0),
			Entry("single IPv4 address", netip.PrefixFrom(host, 32).String(), 1.0),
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
				_, err := capacity.GetClusterCapacity(ctx, meta)
				Expect(err).To(MatchError(context.DeadlineExceeded))
				_, err = capacity.GetClusterCapacity(ctx, meta)
				Expect(err).To(MatchError(ContainSubstring(capacity.MetricServiceIPUsed)))
				got, err := capacity.GetClusterCapacity(ctx, meta)
				Expect(err).NotTo(HaveOccurred())
				Expect(got.ServiceIP.Used).To(BeZero())
				Expect(calls.Load()).To(Equal(int32(3)))
			})
		})

		It("reports overview failures and uses the requested project on retry", func() {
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
				first, err := capacity.GetClusterCapacity(ctx, meta)
				Expect(err).To(MatchError(ContainSubstring(capacity.MetricClusterOverview)))
				Expect(first).To(BeNil())

				fail.Store(false)
				second, err := capacity.GetClusterCapacity(ctx, meta)
				Expect(err).NotTo(HaveOccurred())
				Expect(second.CPU.Used).To(Equal(20.0))
				meta.ProjectCode = "b"
				meta.NetworkSettings.MaxServiceNum = 256
				third, err := capacity.GetClusterCapacity(ctx, meta)
				Expect(err).NotTo(HaveOccurred())
				Expect(third.ServiceIP.Total).To(Equal(256.0))
				Expect(third.CPU.Used).To(Equal(30.0))
				Expect(calls.Load()).To(Equal(int32(3)))
			})
		})

		It("refreshes overview and Service IP usage on every request and converts memory to GiB", func() {
			mockey.PatchConvey("refresh capacity", GinkgoT(), func() {
				var overviewCalls, serviceCalls atomic.Int32
				fake := &fakeMonitorBCS{
					onOverview: func(project, cluster string) (*bcs.ClusterOverview, error) {
						defer GinkgoRecover()
						total := 799 + overviewCalls.Add(1)
						Expect(project).To(Equal("bkms-demo"))
						Expect(cluster).To(Equal("BCS-K8S-26929"))
						return &bcs.ClusterOverview{
							CPU: bcs.OverviewUsage{Total: float64(total), Request: 320.5, Used: 180.25},
							MemoryBytes: bcs.OverviewUsage{
								Total:   1024 << 30,
								Request: 512 << 30,
								Used:    256.5 * (1 << 30),
							},
						}, nil
					},
					onQuery: func(projectCode, promql string) ([]bcs.MonitorSample, error) {
						defer GinkgoRecover()
						count := 119 + serviceCalls.Add(1)
						Expect(projectCode).To(Equal("bkms-demo"))
						Expect(promql).To(ContainSubstring(`kube_service_info{cluster_id="BCS-K8S-26929"`))
						Expect(promql).To(ContainSubstring(`cluster_ip!="", cluster_ip!="None"`))
						return []bcs.MonitorSample{{Value: float64(count)}}, nil
					},
				}
				mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
				mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()

				meta := capacity.ClusterMeta{
					ClusterID:       "BCS-K8S-26929",
					ProjectCode:     "bkms-demo",
					NetworkSettings: bcs.ClusterNetworkSettings{MaxServiceNum: 4096},
				}

				got, err := capacity.GetClusterCapacity(ctx, meta)
				Expect(err).To(BeNil())
				Expect(got.ClusterID).To(Equal("BCS-K8S-26929"))
				Expect(got.CPU.Total).To(Equal(800.0))
				Expect(got.CPU.Requests).To(Equal(320.5))
				Expect(got.CPU.Used).To(Equal(180.25))
				Expect(got.Memory.Total).To(Equal(1024.0))
				Expect(got.Memory.Requests).To(Equal(512.0))
				Expect(got.Memory.Used).To(Equal(256.5))
				Expect(got.ServiceIP.Total).To(Equal(4096.0))
				Expect(got.ServiceIP.Used).To(Equal(120.0))

				// 同项目、同集群再次查询时，两项指标和网络配置都应反映最新值。
				meta.NetworkSettings.MaxServiceNum = 2048
				got2, err := capacity.GetClusterCapacity(ctx, meta)
				Expect(err).To(BeNil())
				Expect(got2.CPU.Total).To(Equal(801.0))
				Expect(got2.ServiceIP.Used).To(Equal(121.0))
				Expect(got2.ServiceIP.Total).To(Equal(2048.0))
				Expect(overviewCalls.Load()).To(Equal(int32(2)))
				Expect(serviceCalls.Load()).To(Equal(int32(2)))
			})
		})

		It("propagates caller cancellation to monitor queries", func() {
			mockey.PatchConvey("cancel capacity request", GinkgoT(), func() {
				fake := &fakeMonitorBCS{
					onOverview: func(_, _ string) (*bcs.ClusterOverview, error) {
						return &bcs.ClusterOverview{}, nil
					},
					onQuery: func(_, _ string) ([]bcs.MonitorSample, error) {
						return nil, nil
					},
				}
				mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
				mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				got, err := capacity.GetClusterCapacity(
					cancelled,
					capacity.ClusterMeta{ClusterID: "demo", ProjectCode: "a"},
				)
				Expect(err).To(MatchError(context.Canceled))
				Expect(got).To(BeNil())
			})
		})
	})
})
