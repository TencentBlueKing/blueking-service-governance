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

import "fmt"

// serviceIPQuery 排除无 ClusterIP 的 ExternalName 和 ClusterIP 为 None 的 Headless Service。
func serviceIPQuery(clusterID string) string {
	return fmt.Sprintf(
		`count(kube_service_info{cluster_id=%q, provider="BK_MONITOR", cluster_ip!="", cluster_ip!="None"})`,
		clusterID,
	)
}

type namespaceMetricQuery struct {
	name         string
	promql       string
	requirePhase bool
}

// namespaceQueries 按命名空间统计 Pod 阶段、就绪数及活跃 Pod 的容器资源声明。
func namespaceQueries(clusterID string) []namespaceMetricQuery {
	selector := fmt.Sprintf(`cluster_id=%q, provider="BK_MONITOR"`, clusterID)
	// 已结束但尚未清理的 Job Pod 仍可能上报资源声明，只统计 Pending 和 Running。
	resourceSum := func(metric string) string {
		return fmt.Sprintf(
			`sum by (namespace) (%s{%s} and on(namespace, pod) `+
				`(kube_pod_status_phase{%s, phase=~"Pending|Running"} == 1))`,
			metric, selector, selector,
		)
	}
	return []namespaceMetricQuery{
		{
			name:         MetricPodStatusPhase,
			promql:       fmt.Sprintf(`count by (namespace, phase) (kube_pod_status_phase{%s} == 1)`, selector),
			requirePhase: true,
		},
		{
			name: MetricPodStatusReady,
			// Running 但未 Ready 的 Pod 不计入健康运行实例。
			promql: fmt.Sprintf(
				`count by (namespace) (kube_pod_status_phase{%s, phase="Running"} == 1 `+
					`and on(namespace, pod) kube_pod_status_ready{%s, condition="true"} == 1)`,
				selector, selector,
			),
		},
		{name: MetricCPURequests, promql: resourceSum("kube_pod_container_resource_requests_cpu_cores")},
		{name: MetricCPULimits, promql: resourceSum("kube_pod_container_resource_limits_cpu_cores")},
		{name: MetricMemoryRequests, promql: resourceSum("kube_pod_container_resource_requests_memory_bytes")},
		{name: MetricMemoryLimits, promql: resourceSum("kube_pod_container_resource_limits_memory_bytes")},
	}
}
