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

// Package serializer 定义平台运营概览与集群资源使用情况 API 的请求与响应结构。
package serializer

import (
	"context"
	"time"

	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/platmgt/overview"
)

// ClusterPath 平台视角单个集群路径参数
type ClusterPath struct {
	ClusterID string `uri:"clusterID" binding:"required"`
}

// ResourceUsageOutput CPU（核）或内存（GiB）的资源使用情况。
type ResourceUsageOutput struct {
	// 可分配总量
	Total float64 `json:"total"`
	// 资源申请量之和
	Requests float64 `json:"requests"`
	// 实际使用量
	Used float64 `json:"used"`
}

// ServiceIPUsageOutput Service IP 使用情况（单位：个）。
type ServiceIPUsageOutput struct {
	// BCS 网络配置容量，0 表示未知，不保证是实际生效的配额
	Total float64 `json:"total"`
	// 已分配 ClusterIP 的 Service 数量
	Used float64 `json:"used"`
}

// FailedClusterOutput 统计数据不完整的集群。
type FailedClusterOutput struct {
	ClusterID string `json:"clusterID"`
	Reason    string `json:"reason"`
}

func newFailedClusterOutputs(ctx context.Context, items []overview.FailedCluster) []FailedClusterOutput {
	outputs := make([]FailedClusterOutput, 0, len(items))
	for _, fc := range items {
		outputs = append(outputs, FailedClusterOutput{
			ClusterID: fc.ClusterID,
			Reason:    formatClusterErrors(ctx, fc.Errors),
		})
	}
	return outputs
}

// PlatStatisticsOutput 平台基础资源数量统计输出
type PlatStatisticsOutput struct {
	WorkspaceCount         int `json:"workspaceCount"`
	ReadyWorkspaceCount    int `json:"readyWorkspaceCount"`
	DisabledWorkspaceCount int `json:"disabledWorkspaceCount"`
	AppCount               int `json:"appCount"`
	EnvCount               int `json:"envCount"`
	ClusterCount           int `json:"clusterCount"`
}

// PlatStatisticsResponse 平台基础资源数量统计响应
type PlatStatisticsResponse struct {
	Data *PlatStatisticsOutput `json:"data"`
}

// NewPlatStatisticsOutput 由领域对象构造平台基础资源数量统计输出
func NewPlatStatisticsOutput(s *overview.PlatStatistics) *PlatStatisticsOutput {
	return &PlatStatisticsOutput{
		WorkspaceCount:         s.WorkspaceCount,
		ReadyWorkspaceCount:    s.ReadyWorkspaceCount,
		DisabledWorkspaceCount: s.DisabledWorkspaceCount,
		AppCount:               s.AppCount,
		EnvCount:               s.EnvCount,
		ClusterCount:           s.ClusterCount,
	}
}

// ClusterBoundEnvOutput 绑定到集群的环境信息
type ClusterBoundEnvOutput struct {
	TenantID       string `json:"tenantID"`
	WorkspaceID    string `json:"workspaceID"`
	WorkspaceName  string `json:"workspaceName"`
	EnvID          string `json:"envID"`
	EnvName        string `json:"envName"`
	EnvDisplayName string `json:"envDisplayName"`
	Type           string `json:"type,omitempty"`
}

// ClusterCapacityOutput 单个集群资源使用情况输出
type ClusterCapacityOutput struct {
	// TenantIDs 通过环境绑定使用该集群的租户 ID，已去重。
	TenantIDs []string `json:"tenantIDs"`
	// ErrorMessage 非空时集群数据不完整。
	ErrorMessage string                  `json:"errorMessage,omitempty"`
	ClusterID    string                  `json:"clusterID"`
	ClusterName  string                  `json:"clusterName"`
	ProjectCode  string                  `json:"projectCode"`
	CPU          ResourceUsageOutput     `json:"cpu"`
	Memory       ResourceUsageOutput     `json:"memory"`
	ServiceIP    ServiceIPUsageOutput    `json:"serviceIP"`
	Envs         []ClusterBoundEnvOutput `json:"envs,omitempty"`
	UpdatedAt    string                  `json:"updatedAt,omitempty"`
}

// ClusterCapacityListResponse 集群资源使用情况列表响应
type ClusterCapacityListResponse struct {
	Data ClusterCapacityListOutput `json:"data"`
}

// ClusterCapacityListOutput 集群资源明细及平台汇总。
type ClusterCapacityListOutput struct {
	Statistics ClusterCapacityStatisticsOutput `json:"statistics"`
	Results    []*ClusterCapacityOutput        `json:"results"`
}

// ClusterCapacityStatisticsOutput 按物理集群去重的 CPU 和内存统计。
type ClusterCapacityStatisticsOutput struct {
	CPU    ResourceUsageOutput `json:"cpu"`
	Memory ResourceUsageOutput `json:"memory"`
	// 部分集群容量缺失时为 true，汇总仅包含已取得的指标。
	Incomplete bool `json:"incomplete"`
}

// ClusterCapacityResponse 单个集群资源使用情况响应
type ClusterCapacityResponse struct {
	Data *ClusterCapacityOutput `json:"data"`
}

// NewClusterCapacityOutput 由领域对象构造集群资源使用情况输出
func NewClusterCapacityOutput(ctx context.Context, item overview.ClusterCapacityItem) *ClusterCapacityOutput {
	envs := make([]ClusterBoundEnvOutput, 0, len(item.Envs))
	for _, e := range item.Envs {
		envs = append(envs, ClusterBoundEnvOutput{
			TenantID:       e.TenantID,
			WorkspaceID:    e.WorkspaceID,
			WorkspaceName:  e.WorkspaceName,
			EnvID:          e.EnvID,
			EnvName:        e.EnvName,
			EnvDisplayName: e.EnvDisplayName,
			Type:           e.Type,
		})
	}
	var updatedAt string
	if !item.UpdatedAt.IsZero() {
		updatedAt = item.UpdatedAt.Format(time.RFC3339)
	}
	message := formatClusterErrors(ctx, item.Errors)
	if message == "" && item.ServiceIP.Total == 0 {
		message = i18n.T(ctx, "Service IP capacity is unavailable")
	}
	return &ClusterCapacityOutput{
		TenantIDs:    item.TenantIDs,
		ErrorMessage: message,
		ClusterID:    item.ClusterID,
		ClusterName:  item.ClusterName,
		ProjectCode:  item.ProjectCode,
		CPU:          ResourceUsageOutput(item.CPU),
		Memory:       ResourceUsageOutput(item.Memory),
		ServiceIP:    ServiceIPUsageOutput(item.ServiceIP),
		Envs:         envs,
		UpdatedAt:    updatedAt,
	}
}

// WorkspaceResourceUsageOutput 单个空间资源用量输出
type WorkspaceResourceUsageOutput struct {
	// FailedClusters 影响当前空间统计的集群。
	FailedClusters        []FailedClusterOutput `json:"failedClusters"`
	TenantID              string                `json:"tenantID"`
	ID                    string                `json:"id"`
	DisplayName           string                `json:"displayName"`
	State                 string                `json:"state"`
	AppCount              int                   `json:"appCount"`
	EnvCount              int                   `json:"envCount"`
	InstanceCount         int                   `json:"instanceCount"`
	RunningInstanceCount  int                   `json:"runningInstanceCount"`
	AbnormalInstanceCount int                   `json:"abnormalInstanceCount"`
	PendingInstanceCount  int                   `json:"pendingInstanceCount"` // 已计入实例总数和异常数。
	CPURequestCores       float64               `json:"cpuRequestCores"`
	CPULimitCores         float64               `json:"cpuLimitCores"`
	MemoryRequestGiB      float64               `json:"memoryRequestGiB"`
	MemoryLimitGiB        float64               `json:"memoryLimitGiB"`
}

// WorkspaceResourceUsageListResponse 空间资源用量列表响应
type WorkspaceResourceUsageListResponse struct {
	Data WorkspaceResourceUsageListOutput `json:"data"`
}

// WorkspaceResourceUsageListOutput 空间资源用量明细及平台实例统计。
type WorkspaceResourceUsageListOutput struct {
	Statistics InstanceStatisticsOutput        `json:"statistics"`
	Results    []*WorkspaceResourceUsageOutput `json:"results"`
}

// InstanceStatisticsOutput 按集群和命名空间全局去重，不含 Succeeded 实例。
type InstanceStatisticsOutput struct {
	InstanceCount        int `json:"instanceCount"`
	RunningInstanceCount int `json:"runningInstanceCount"`
	// 非就绪实例数（含 Pending、Failed、Unknown 及 Running 但未 Ready），与部署总览口径一致。
	AbnormalInstanceCount int `json:"abnormalInstanceCount"`
	PendingInstanceCount  int `json:"pendingInstanceCount"`
	// 部分实例数据缺失时为 true。
	Incomplete bool `json:"incomplete"`
}

// NewWorkspaceResourceUsageOutput 由领域对象构造空间资源用量输出
func NewWorkspaceResourceUsageOutput(
	ctx context.Context,
	u overview.WorkspaceResourceUsage,
) *WorkspaceResourceUsageOutput {
	return &WorkspaceResourceUsageOutput{
		FailedClusters:        newFailedClusterOutputs(ctx, u.FailedClusters),
		TenantID:              u.TenantID,
		ID:                    u.ID,
		DisplayName:           u.DisplayName,
		State:                 u.State,
		AppCount:              u.AppCount,
		EnvCount:              u.EnvCount,
		InstanceCount:         u.InstanceCount,
		RunningInstanceCount:  u.RunningInstanceCount,
		AbnormalInstanceCount: u.AbnormalInstanceCount,
		PendingInstanceCount:  u.PendingInstanceCount,
		CPURequestCores:       u.CPURequestCores,
		CPULimitCores:         u.CPULimitCores,
		MemoryRequestGiB:      u.MemoryRequestGiB,
		MemoryLimitGiB:        u.MemoryLimitGiB,
	}
}

// NewClusterCapacityListResponse 构造集群容量明细及汇总响应。
func NewClusterCapacityListResponse(
	ctx context.Context,
	list *overview.ClusterCapacityList,
) ClusterCapacityListResponse {
	results := lo.Map(list.Results, func(item overview.ClusterCapacityItem, _ int) *ClusterCapacityOutput {
		return NewClusterCapacityOutput(ctx, item)
	})
	return ClusterCapacityListResponse{Data: ClusterCapacityListOutput{
		Statistics: ClusterCapacityStatisticsOutput{
			CPU:        ResourceUsageOutput(list.Statistics.CPU),
			Memory:     ResourceUsageOutput(list.Statistics.Memory),
			Incomplete: list.Statistics.Incomplete,
		},
		Results: results,
	}}
}

// NewWorkspaceResourceUsageListResponse 构造空间资源用量明细及汇总响应。
func NewWorkspaceResourceUsageListResponse(
	ctx context.Context,
	list *overview.WorkspaceResourceUsageList,
) WorkspaceResourceUsageListResponse {
	results := lo.Map(
		list.Results,
		func(item overview.WorkspaceResourceUsage, _ int) *WorkspaceResourceUsageOutput {
			return NewWorkspaceResourceUsageOutput(ctx, item)
		},
	)
	return WorkspaceResourceUsageListResponse{Data: WorkspaceResourceUsageListOutput{
		Statistics: InstanceStatisticsOutput(list.Statistics),
		Results:    results,
	}}
}
