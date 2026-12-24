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
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster/capacity"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
	infrasredis "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/redis"
)

type fakeMonitorBCS struct {
	bcs.Client
	onQuery func(projectCode, promql string) ([]bcs.MonitorSample, error)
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
		svc = capacity.NewService()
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

		It("returns 0 when network settings are empty or invalid", func() {
			Expect(capacity.CalcMaxServiceIPs(bcs.ClusterNetworkSettings{})).To(Equal(0.0))
			Expect(capacity.CalcMaxServiceIPs(bcs.ClusterNetworkSettings{ServiceIPv4CIDR: "invalid"})).To(Equal(0.0))
		})
	})

	Describe("GetClusterCapacity", func() {
		It("rejects incomplete metrics and retries without caching failures", func() {
			mockey.PatchConvey("partial metrics", GinkgoT(), func() {
				var calls atomic.Int32
				var fail atomic.Bool
				fail.Store(true)
				fake := &fakeMonitorBCS{onQuery: func(_, query string) ([]bcs.MonitorSample, error) {
					calls.Add(1)
					if fail.Load() && strings.Contains(query, "cpu:used") {
						return nil, context.DeadlineExceeded
					}
					return []bcs.MonitorSample{{Value: 20}}, nil
				}}
				mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
				mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()
				meta := capacity.ClusterMeta{ClusterID: "shared", ProjectCode: "a"}
				first, err := svc.GetClusterCapacity(ctx, meta)
				Expect(err).To(MatchError(ContainSubstring("cpu_used")))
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
				Expect(calls.Load()).To(Equal(int32(14)))
			})
		})

		It("queries bcs-monitor metrics, converts memory to GiB, and caches result in redis", func() {
			mockey.PatchConvey("query and cache", GinkgoT(), func() {
				var queryCalls atomic.Int32
				fake := &fakeMonitorBCS{
					onQuery: func(projectCode, promql string) ([]bcs.MonitorSample, error) {
						queryCalls.Add(1)
						Expect(projectCode).To(Equal("bkms-demo"))
						switch {
						case strings.Contains(promql, "bcs:cluster:cpu:total"):
							return []bcs.MonitorSample{{Value: 800}}, nil
						case strings.Contains(promql, "bcs:cluster:cpu:request"):
							return []bcs.MonitorSample{{Value: 320.5}}, nil
						case strings.Contains(promql, "bcs:cluster:cpu:used"):
							return []bcs.MonitorSample{{Value: 180.25}}, nil
						case strings.Contains(promql, "bcs:cluster:memory:total"):
							return []bcs.MonitorSample{{Value: 1024 * 1024 * 1024 * 1024}}, nil
						case strings.Contains(promql, "bcs:cluster:memory:request"):
							return []bcs.MonitorSample{{Value: 512 * 1024 * 1024 * 1024}}, nil
						case strings.Contains(promql, "bcs:cluster:memory:used"):
							return []bcs.MonitorSample{{Value: 256.5 * 1024 * 1024 * 1024}}, nil
						case strings.Contains(promql, "kube_service_info"):
							return []bcs.MonitorSample{{Value: 120}}, nil
						default:
							return nil, nil
						}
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
				Expect(queryCalls.Load()).To(Equal(int32(7)))

				// 第二次查询应命中 Redis 缓存，不再调用 MonitorQuery
				got2, err := svc.GetClusterCapacity(ctx, meta)
				Expect(err).To(BeNil())
				Expect(got2.CPU.Total).To(Equal(800.0))
				Expect(queryCalls.Load()).To(Equal(int32(7)))
			})
		})

		It("coalesces concurrent cache-miss queries via singleflight", func() {
			mockey.PatchConvey("singleflight", GinkgoT(), func() {
				var queryCalls atomic.Int32
				fake := &fakeMonitorBCS{
					onQuery: func(_, promql string) ([]bcs.MonitorSample, error) {
						queryCalls.Add(1)
						time.Sleep(20 * time.Millisecond)
						if strings.Contains(promql, "bcs:cluster:cpu:total") {
							return []bcs.MonitorSample{{Value: 100}}, nil
						}
						return []bcs.MonitorSample{{Value: 0}}, nil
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
						defer wg.Done()
						got, err := svc.GetClusterCapacity(ctx, meta)
						Expect(err).To(BeNil())
						Expect(got.CPU.Total).To(Equal(100.0))
					}()
				}
				wg.Wait()

				// 5 个并发请求应合并为 1 组（7 条 PromQL）
				Expect(queryCalls.Load()).To(Equal(int32(7)))
			})
		})
	})

})
