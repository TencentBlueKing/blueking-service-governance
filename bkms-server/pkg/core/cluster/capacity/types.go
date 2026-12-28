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

// Package capacity 提供集群资源使用情况与命名空间级资源用量查询。
package capacity

import (
	"fmt"
	"time"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

// ResourceUsage CPU（核）或内存（GiB）的容量、申请量和实际使用量。
type ResourceUsage struct {
	Total    float64
	Requests float64
	Used     float64
}

// ServiceIPUsage Service IP 没有资源申请量，只统计配置容量和已分配数量。
type ServiceIPUsage struct {
	// Total 来自 BCS 网络配置，0 表示未知，不保证是实际生效的配额。
	Total float64
	// Used 已分配 ClusterIP 的 Service 数量。
	Used float64
}

// ClusterMeta 查询集群资源指标所需的元数据
type ClusterMeta struct {
	ClusterID       string
	ProjectCode     string
	NetworkSettings bcs.ClusterNetworkSettings
}

// ClusterCapacity 单个集群的资源使用情况
type ClusterCapacity struct {
	ClusterID string
	CPU       ResourceUsage
	Memory    ResourceUsage
	ServiceIP ServiceIPUsage
	UpdatedAt time.Time
}

// NamespaceUsage 单个集群内某一命名空间的实例数与资源申请量。
type NamespaceUsage struct {
	// InstanceCount 非 Succeeded 阶段的 Pod 总数（因监控未采集 kube_pod_status_reason，暂包含未清理的 Evicted Pod）。
	InstanceCount int
	// RunningInstanceCount 健康运行中的 Pod 数（phase=Running 且 Ready=true，与部署总览 IsReady 口径一致）。
	RunningInstanceCount int
	// AbnormalInstanceCount 异常 Pod 数，等于 InstanceCount - RunningInstanceCount（含
	// Pending、Failed、Unknown 及 Running 但未 Ready）。
	AbnormalInstanceCount int
	// PendingInstanceCount phase=Pending 的 Pod 数（属于 AbnormalInstanceCount 的子集，单独保留供细粒度展示）。
	PendingInstanceCount int
	CPURequestCores      float64
	CPULimitCores        float64
	MemoryRequestGiB     float64
	MemoryLimitGiB       float64
}

type metricSamples map[string][]bcs.MonitorSample

// 监控指标名称常量，供 MetricError 与上层错误提示映射共用。
const (
	MetricClusterOverview = "cluster_overview"
	MetricServiceIPUsed   = "service_ip_used"
	MetricPodStatusPhase  = "pod_status_phase"
	MetricPodStatusReady  = "pod_status_ready"
	MetricCPURequests     = "cpu_requests"
	MetricCPULimits       = "cpu_limits"
	MetricMemoryRequests  = "memory_requests"
	MetricMemoryLimits    = "memory_limits"
)

// MetricError 将失败指标与原始错误分开，避免把上游响应直接展示给用户。
type MetricError struct {
	Name string
	Err  error
}

func (e *MetricError) Error() string { return fmt.Sprintf("query metric %s: %v", e.Name, e.Err) }
func (e *MetricError) Unwrap() error { return e.Err }
