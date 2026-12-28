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

package capacity

import (
	"context"
	"fmt"
	"math"
	"sync"

	"github.com/pkg/errors"
	"github.com/samber/lo"
	"golang.org/x/sync/errgroup"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/platformaccount"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

type namespaceMetricQuery struct {
	name         string
	promql       string
	requirePhase bool
}

// GetClusterNamespaceUsages 查询单个集群内按命名空间聚合的 Pod 实例数与 CPU/内存 Requests & Limits。
func GetClusterNamespaceUsages(
	ctx context.Context, meta ClusterMeta,
) (map[string]NamespaceUsage, error) {
	ctx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()

	samples, err := queryNamespaceMetrics(ctx, meta, namespaceQueries(meta.ClusterID))
	if err != nil {
		return nil, errors.Wrapf(err, "load namespace usages for cluster %s", meta.ClusterID)
	}
	return aggregateNamespaceUsages(samples), nil
}

// namespaceQueries 构造按命名空间聚合的 6 项监控查询：Pod 阶段与就绪数，以及容器 CPU/内存的 Requests & Limits。
func namespaceQueries(clusterID string) []namespaceMetricQuery {
	return []namespaceMetricQuery{
		{
			name: MetricPodStatusPhase,
			promql: fmt.Sprintf(
				`count by (namespace, phase) (kube_pod_status_phase{cluster_id=%q, provider="BK_MONITOR"} == 1)`,
				clusterID,
			),
			requirePhase: true,
		},
		{
			name: MetricPodStatusReady,
			// 与部署总览 IsReady 口径一致：通过 phase=Running 与 Ready condition=true 的 pod 级交集统计健康运行实例，
			// 排除处于 Running 阶段但容器未就绪（如探针失败、CrashLoopBackOff）的异常 Pod。
			promql: fmt.Sprintf(
				`count by (namespace) (kube_pod_status_phase{cluster_id=%q, provider="BK_MONITOR", phase="Running"} == 1 and on(namespace, pod) kube_pod_status_ready{cluster_id=%q, provider="BK_MONITOR", condition="true"} == 1)`,
				clusterID,
				clusterID,
			),
		},
		{
			name: MetricCPURequests,
			promql: fmt.Sprintf(
				`sum by (namespace) (kube_pod_container_resource_requests_cpu_cores{cluster_id=%q, provider="BK_MONITOR"})`,
				clusterID,
			),
		},
		{
			name: MetricCPULimits,
			promql: fmt.Sprintf(
				`sum by (namespace) (kube_pod_container_resource_limits_cpu_cores{cluster_id=%q, provider="BK_MONITOR"})`,
				clusterID,
			),
		},
		{
			name: MetricMemoryRequests,
			promql: fmt.Sprintf(
				`sum by (namespace) (kube_pod_container_resource_requests_memory_bytes{cluster_id=%q, provider="BK_MONITOR"})`,
				clusterID,
			),
		},
		{
			name: MetricMemoryLimits,
			promql: fmt.Sprintf(
				`sum by (namespace) (kube_pod_container_resource_limits_memory_bytes{cluster_id=%q, provider="BK_MONITOR"})`,
				clusterID,
			),
		},
	}
}

// aggregateNamespaceUsages 将单集群的监控采样按命名空间聚合为实例数与资源用量。
func aggregateNamespaceUsages(results metricSamples) map[string]NamespaceUsage {
	byNS := make(map[string]NamespaceUsage)
	aggregatePodCounts(byNS, results[MetricPodStatusPhase], results[MetricPodStatusReady])
	aggregateContainerResources(byNS, results)
	return byNS
}

// aggregatePodCounts 按部署总览口径聚合各命名空间的 Pod 实例数：
//   - Succeeded（如已完成的一次性 Job Pod）不计入实例总数；
//   - 仅 phase=Running 且 Ready=true 计入 RunningInstanceCount；
//   - 其余非 Succeeded 的 Pod（含 Pending、Failed、Unknown、Running 但未 Ready）均计入 AbnormalInstanceCount；
//   - PendingInstanceCount 单独统计 phase=Pending（为 AbnormalInstanceCount 的子集）；
//   - 注意：当前监控侧未采集 kube_pod_status_reason，暂无法排除已驱逐（Evicted）但未清理的 Failed Pod。
func aggregatePodCounts(
	byNS map[string]NamespaceUsage,
	phaseSamples, readySamples []bcs.MonitorSample,
) {
	// 两条查询的采样时间可能不同，先记录各命名空间的就绪数。
	readyByNS := make(map[string]int, len(readySamples))
	for _, sample := range readySamples {
		readyByNS[sample.Metric["namespace"]] += int(math.Round(sample.Value))
	}
	for _, sample := range phaseSamples {
		ns := sample.Metric["namespace"]
		phase := sample.Metric["phase"]
		if phase == "Succeeded" {
			continue
		}
		cnt := int(math.Round(sample.Value))
		u := byNS[ns]
		u.InstanceCount += cnt
		switch phase {
		case "Running":
			// 以 phase 快照中的 Running 数为上限，避免把 Pending、Failed 等计为就绪。
			u.RunningInstanceCount = min(cnt, readyByNS[ns])
		case "Pending":
			u.PendingInstanceCount += cnt
		}
		u.AbnormalInstanceCount = u.InstanceCount - u.RunningInstanceCount
		byNS[ns] = u
	}
}

// aggregateContainerResources 累加各命名空间的容器 CPU（核）与内存（字节换算为 GiB）Requests & Limits。
func aggregateContainerResources(byNS map[string]NamespaceUsage, results metricSamples) {
	accumulateNS := func(samples []bcs.MonitorSample, apply func(u *NamespaceUsage, val float64)) {
		for _, sample := range samples {
			ns := sample.Metric["namespace"]
			u := byNS[ns]
			apply(&u, sample.Value)
			byNS[ns] = u
		}
	}
	accumulateNS(results[MetricCPURequests], func(u *NamespaceUsage, v float64) { u.CPURequestCores += v })
	accumulateNS(results[MetricCPULimits], func(u *NamespaceUsage, v float64) { u.CPULimitCores += v })
	accumulateNS(
		results[MetricMemoryRequests],
		func(u *NamespaceUsage, v float64) { u.MemoryRequestGiB += v / bytesPerGiB },
	)
	accumulateNS(
		results[MetricMemoryLimits],
		func(u *NamespaceUsage, v float64) { u.MemoryLimitGiB += v / bytesPerGiB },
	)
}

// queryNamespaceMetrics 并发查询单个集群的命名空间指标，集群间并发由调用方控制。
func queryNamespaceMetrics(
	ctx context.Context, meta ClusterMeta, queries []namespaceMetricQuery,
) (metricSamples, error) {
	client, err := bcs.New(platformaccount.MustGetCaller(ctx))
	if err != nil {
		return nil, errors.Wrap(err, "init bcs client")
	}
	results := make(metricSamples, len(queries))
	// 任一指标失败时取消本组其余请求，不影响独立查询的集群容量。
	group, ctx := errgroup.WithContext(ctx)
	var mu sync.Mutex
	for _, q := range queries {
		group.Go(func() error {
			samples, queryErr := client.MonitorQuery(ctx, meta.ProjectCode, q.promql)
			if queryErr != nil {
				return &MetricError{Name: q.name, Err: queryErr}
			}
			// 所有指标依赖 namespace 归组，部分指标还要求 phase 标签非空。
			valid := lo.Filter(samples, func(sample bcs.MonitorSample, _ int) bool {
				return sample.Metric["namespace"] != "" &&
					(!q.requirePhase || sample.Metric["phase"] != "")
			})
			skipped := len(samples) - len(valid)
			if skipped > 0 {
				logging.Warnf(ctx, "missing namespace metric labels (cluster=%s, metric=%s, skipped=%d, total=%d)",
					meta.ClusterID, q.name, skipped, len(samples))
			}
			mu.Lock()
			results[q.name] = valid
			mu.Unlock()
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, errors.Wrap(err, "query monitor batch")
	}
	return results, nil
}
