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
	"sync/atomic"

	"github.com/bytedance/mockey"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

var _ = Describe("Namespace Capacity", func() {
	ctx := context.Background()

	Describe("GetClusterNamespaceUsages", func() {
		It("rejects incomplete namespace metrics and recovers on retry", func() {
			mockey.PatchConvey("recover after failures", GinkgoT(), func() {
				var fail atomic.Bool
				fail.Store(true)
				fake := &fakeMonitorBCS{onQuery: func(_, query string) ([]bcs.MonitorSample, error) {
					if fail.Load() && strings.Contains(query, "requests_cpu_cores") {
						return nil, context.DeadlineExceeded
					}
					labels := map[string]string{"namespace": "demo"}
					if strings.Contains(query, "count by (namespace, phase)") {
						labels["phase"] = "Running"
					}
					return []bcs.MonitorSample{{Metric: labels, Value: 2}}, nil
				}}
				mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
				mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()
				meta := capacity.ClusterMeta{ClusterID: "retry", ProjectCode: "demo"}
				usages, err := capacity.GetClusterNamespaceUsages(ctx, meta)
				Expect(err).To(MatchError(context.DeadlineExceeded))
				Expect(usages).To(BeNil())
				fail.Store(false)
				usages, err = capacity.GetClusterNamespaceUsages(ctx, meta)
				Expect(err).NotTo(HaveOccurred())
				Expect(usages["demo"].CPURequestCores).To(Equal(2.0))
				Expect(usages["demo"].InstanceCount).To(Equal(2))
				Expect(usages["demo"].RunningInstanceCount).To(Equal(2))
				Expect(usages["demo"].AbnormalInstanceCount).To(BeZero())
			})
		})

		It("aggregates pod phases, readiness, and resource requests/limits by namespace", func() {
			mockey.PatchConvey("namespace usage", GinkgoT(), func() {
				var queryCalls atomic.Int32
				fake := &fakeMonitorBCS{
					onQuery: func(_, promql string) ([]bcs.MonitorSample, error) {
						queryCalls.Add(1)
						switch {
						case strings.Contains(promql, "kube_pod_status_ready"):
							// ns-a 有 5 个 Running，其中仅 3 个 Ready；其余 2 个 Running 未 Ready 应计入异常。
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-a"}, Value: 3},
								// 两次采样间 Pod 状态变化，Ready 数超过 phase 查询中的 Running 数。
								{Metric: map[string]string{"namespace": "ns-c"}, Value: 4},
							}, nil
						case strings.Contains(promql, "count by (namespace, phase)"):
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-a", "phase": "Running"}, Value: 5},
								{Metric: map[string]string{"namespace": "ns-a", "phase": "Failed"}, Value: 2},
								{Metric: map[string]string{"namespace": "ns-a", "phase": "Succeeded"}, Value: 10},
								{Metric: map[string]string{"namespace": "ns-b", "phase": "Pending"}, Value: 1},
								{Metric: map[string]string{"namespace": "ns-c", "phase": "Running"}, Value: 2},
								{Metric: map[string]string{"namespace": "ns-c", "phase": "Pending"}, Value: 1},
								{Metric: map[string]string{"namespace": "ns-c", "phase": "Failed"}, Value: 1},
								{Metric: map[string]string{"namespace": "ns-a"}, Value: 3},
								{Metric: map[string]string{"phase": "Running"}, Value: 2},
							}, nil
						case strings.Contains(promql, "requests_cpu_cores"):
							defer GinkgoRecover()
							Expect(promql).To(ContainSubstring(`phase=~"Pending|Running"`))
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-a"}, Value: 4.5},
								{Metric: map[string]string{}, Value: 9},
							}, nil
						case strings.Contains(promql, "limits_cpu_cores"):
							defer GinkgoRecover()
							Expect(promql).To(ContainSubstring(`phase=~"Pending|Running"`))
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-a"}, Value: 8.0},
							}, nil
						case strings.Contains(promql, "requests_memory_bytes"):
							defer GinkgoRecover()
							Expect(promql).To(ContainSubstring(`phase=~"Pending|Running"`))
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-a"}, Value: 16 * 1024 * 1024 * 1024},
							}, nil
						case strings.Contains(promql, "limits_memory_bytes"):
							defer GinkgoRecover()
							Expect(promql).To(ContainSubstring(`phase=~"Pending|Running"`))
							return []bcs.MonitorSample{
								{Metric: map[string]string{"namespace": "ns-a"}, Value: 32 * 1024 * 1024 * 1024},
							}, nil
						default:
							return nil, nil
						}
					},
				}
				mockey.Mock(platformaccount.MustGetCaller).Return(auth.NewUserByID("admin")).Build()
				mockey.Mock(bcs.New).Return(bcs.Client(fake), nil).Build()

				meta := capacity.ClusterMeta{
					ClusterID:   "BCS-K8S-26929",
					ProjectCode: "bkms-demo",
				}
				usages, err := capacity.GetClusterNamespaceUsages(ctx, meta)
				Expect(err).To(BeNil())

				Expect(usages).To(HaveLen(3))
				Expect(usages["ns-c"]).To(Equal(capacity.NamespaceUsage{
					InstanceCount: 4, RunningInstanceCount: 2, AbnormalInstanceCount: 2, PendingInstanceCount: 1,
				}))
				Expect(usages["ns-a"]).To(Equal(capacity.NamespaceUsage{
					InstanceCount:         7,
					RunningInstanceCount:  3,
					AbnormalInstanceCount: 4,
					CPURequestCores:       4.5,
					CPULimitCores:         8.0,
					MemoryRequestGiB:      16.0,
					MemoryLimitGiB:        32.0,
				}))
				Expect(usages["ns-b"]).To(Equal(capacity.NamespaceUsage{
					InstanceCount:         1,
					RunningInstanceCount:  0,
					AbnormalInstanceCount: 1,
					PendingInstanceCount:  1,
				}))

				Expect(queryCalls.Load()).To(Equal(int32(6)))
				refreshed, err := capacity.GetClusterNamespaceUsages(ctx, meta)
				Expect(err).NotTo(HaveOccurred())
				Expect(refreshed).To(Equal(usages))
				Expect(queryCalls.Load()).To(Equal(int32(12)))
			})
		})
	})
})
