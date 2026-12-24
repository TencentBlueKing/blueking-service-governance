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

// Package capacity 提供集群资源使用情况的查询与缓存能力。
package capacity

import (
	"fmt"
	"time"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

// ResourceUsage 单项资源使用情况。
// CPU 单位为核，内存单位为 GiB，Service IP 单位为个。
type ResourceUsage struct {
	// Total 可分配总量
	Total float64 `json:"total"`
	// Used CPU/内存为 Requests 之和，Service IP 为已分配数
	Used float64 `json:"used"`
	// Actual 实际使用量，仅 CPU/内存有值
	Actual *float64 `json:"actual,omitempty"`
}

// ClusterMeta 查询集群资源指标所需的元数据
type ClusterMeta struct {
	ClusterID       string
	ProjectCode     string
	NetworkSettings bcs.ClusterNetworkSettings
}

// ClusterCapacity 单个集群的资源使用情况
type ClusterCapacity struct {
	ClusterID string        `json:"clusterID"`
	CPU       ResourceUsage `json:"cpu"`
	Memory    ResourceUsage `json:"memory"`
	ServiceIP ResourceUsage `json:"serviceIP"`
	UpdatedAt time.Time     `json:"updatedAt"`
}

type metricSamples map[string][]bcs.MonitorSample

// MetricError 将失败指标与原始错误分开，避免把上游响应直接展示给用户。
type MetricError struct {
	Name string
	Err  error
}

func (e *MetricError) Error() string { return fmt.Sprintf("query metric %s: %v", e.Name, e.Err) }
func (e *MetricError) Unwrap() error { return e.Err }
