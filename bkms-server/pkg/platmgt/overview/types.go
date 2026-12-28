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

// Package overview 提供平台管理视角的运营总览、集群资源使用情况与空间资源用量聚合能力。
package overview

import (
	"time"

	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
)

// ErrClusterNotFound 目标集群未被任何环境绑定
var ErrClusterNotFound = errors.New("bound cluster not found")

// ErrClusterTenantNotFound 无法从集群绑定的任何空间确定查询 BCS 所需的租户。
var ErrClusterTenantNotFound = errors.New("cluster tenant not found")

// ErrClusterProjectNotFound 集群绑定的空间未关联 BCS 项目，无法查询集群元数据。
var ErrClusterProjectNotFound = errors.New("cluster BCS project not found")

// ErrClusterAccountNotFound 目标租户未配置平台虚拟账号，且跨租户场景不允许回退为当前操作者身份。
var ErrClusterAccountNotFound = errors.New("cluster tenant platform account not found")

// errClusterMissingInBCS 集群已被环境绑定，但在关联的 BCS 项目下未查到对应集群元数据。
var errClusterMissingInBCS = errors.New("cluster metadata not found in BCS project")

// ClusterErrors 记录单个物理集群在各类查询中遇到的错误，由展示层按请求语言格式化。
type ClusterErrors struct {
	MetadataErr  error
	CapacityErr  error
	NamespaceErr error
}

// FailedCluster 统计数据不完整的集群及其查询错误。
type FailedCluster struct {
	ClusterID string
	Errors    ClusterErrors
}

// PlatStatistics 平台基础资源数量统计（仅查询数据库，不调用外部监控）。
type PlatStatistics struct {
	WorkspaceCount         int
	ReadyWorkspaceCount    int
	DisabledWorkspaceCount int
	AppCount               int
	EnvCount               int
	ClusterCount           int
}

// ClusterCapacityList 按物理集群去重的资源明细及汇总。
type ClusterCapacityList struct {
	Statistics ClusterCapacityStatistics
	Results    []ClusterCapacityItem
}

// ClusterCapacityStatistics 仅汇总成功获取容量的集群。
type ClusterCapacityStatistics struct {
	CPU        capacity.ResourceUsage
	Memory     capacity.ResourceUsage
	Incomplete bool
}

// WorkspaceResourceUsageList 空间明细及跨空间去重后的实例统计。
type WorkspaceResourceUsageList struct {
	Statistics InstanceStatistics
	Results    []WorkspaceResourceUsage
}

// InstanceStatistics 按物理集群和命名空间去重的实例数。
type InstanceStatistics struct {
	InstanceCount         int
	RunningInstanceCount  int
	AbnormalInstanceCount int
	PendingInstanceCount  int
	Incomplete            bool
}

// ClusterBoundEnv 绑定到集群的环境信息
type ClusterBoundEnv struct {
	TenantID       string
	WorkspaceID    string
	WorkspaceName  string
	EnvID          string
	EnvName        string
	EnvDisplayName string
	Type           string
}

// ClusterCapacityItem 平台视角单个集群的资源使用情况及绑定环境列表
type ClusterCapacityItem struct {
	TenantIDs   []string
	Errors      ClusterErrors
	ClusterID   string
	ClusterName string
	ProjectCode string
	CPU         capacity.ResourceUsage
	Memory      capacity.ResourceUsage
	ServiceIP   capacity.ServiceIPUsage
	Envs        []ClusterBoundEnv
	UpdatedAt   time.Time
}

// WorkspaceResourceUsage 单个空间的应用总数与资源申请量统计
type WorkspaceResourceUsage struct {
	FailedClusters        []FailedCluster
	TenantID              string
	ID                    string
	DisplayName           string
	State                 string
	AppCount              int
	EnvCount              int
	InstanceCount         int
	RunningInstanceCount  int
	AbnormalInstanceCount int
	PendingInstanceCount  int
	CPURequestCores       float64
	CPULimitCores         float64
	MemoryRequestGiB      float64
	MemoryLimitGiB        float64
}
