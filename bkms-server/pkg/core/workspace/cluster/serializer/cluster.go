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

// Package serializer 集群 Token 与空间集群相关 API 的请求与响应结构。
//
// 这里只用 binding 校验必填与长度上限；Token 格式、重复、集群归属等校验由领域逻辑完成
package serializer

import (
	"context"
	"errors"
	"time"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
)

// WorkspaceURIInput 空间路径参数
type WorkspaceURIInput struct {
	// 工作空间 ID
	WorkspaceID string `uri:"workspaceID" binding:"required,uri_slug"`
}

// TokenURIInput Token 路径参数
type TokenURIInput struct {
	// 工作空间 ID
	WorkspaceID string `uri:"workspaceID" binding:"required,uri_slug"`
	// 集群 Token ID
	TokenID string `uri:"tokenID" binding:"required"`
}

// ListClustersQueryInput 已接入集群列表的查询参数
type ListClustersQueryInput struct {
	// 只返回使用该 Token 的集群；为空时返回空间内全部已接入集群
	TokenID string `form:"tokenID"`
}

// ClusterURIInput 集群路径参数
type ClusterURIInput struct {
	// 工作空间 ID
	WorkspaceID string `uri:"workspaceID" binding:"required,uri_slug"`
	// BCS 集群 ID
	ClusterID string `uri:"clusterID" binding:"required"`
}

// TokenInput 新建或更换 Token 的请求
type TokenInput struct {
	// Token 明文，只能包含可见 ASCII 字符，最长 1024
	Token string `json:"token" binding:"required,max=1024"`
}

// TokenRefInput 引用 Token：tokenID 为已有 Token，token 为新 Token，必须且只能填一个；
// 新 Token 与空间内已有 Token 相同时复用已有 Token
type TokenRefInput struct {
	// 已有 Token 的 ID
	TokenID string `json:"tokenID"`
	// 新 Token 的明文，只能包含可见 ASCII 字符，最长 1024
	Token string `json:"token" binding:"omitempty,max=1024"`
}

// ToRef 转换为领域参数
func (in TokenRefInput) ToRef() cluster.TokenRef {
	return cluster.TokenRef{TokenID: in.TokenID, Token: in.Token}
}

// WorkspaceClusterCreateInput 接入集群的请求
type WorkspaceClusterCreateInput struct {
	TokenRefInput
	// 待接入的集群 ID，须属于空间关联的 BCS 项目
	ClusterIDs []string `json:"clusterIDs" binding:"required,min=1"`
}

// ClusterTokenOutput 集群 Token，不返回明文
type ClusterTokenOutput struct {
	// Token ID
	ID string `json:"id"`
	// 脱敏后的 Token
	Masked string `json:"masked"`
	// 是否为空间的默认 Token
	IsDefault bool `json:"isDefault"`
	// 使用该 Token 的集群数量
	ClusterCount int `json:"clusterCount"`
	// 创建人
	Creator string `json:"creator"`
	// 创建时间
	CreatedAt time.Time `json:"createdAt"`
	// 最近配置人（新建或更换 Token 值）
	Updater string `json:"updater"`
	// 最近配置时间
	UpdatedAt time.Time `json:"updatedAt"`
}

// NewClusterTokenOutput 由集群 Token 构造输出
func NewClusterTokenOutput(t *cluster.ClusterToken, clusterCount int) *ClusterTokenOutput {
	return &ClusterTokenOutput{
		ID:           t.ID.Hex(),
		Masked:       t.Masked(),
		IsDefault:    t.IsDefault,
		ClusterCount: clusterCount,
		Creator:      t.Creator,
		CreatedAt:    t.CreatedAt,
		Updater:      t.Updater,
		UpdatedAt:    t.UpdatedAt,
	}
}

// ClusterCandidateOutput 可接入的集群
type ClusterCandidateOutput struct {
	// 集群 ID
	ClusterID string `json:"clusterID"`
	// 集群名称
	ClusterName string `json:"clusterName"`
	// 集群类型，如 virtual（虚拟）、single（独立）
	Type string `json:"type"`
	// 集群环境，如 prod
	Environment string `json:"environment"`
	// 集群状态，如 RUNNING
	Status string `json:"status"`
	// 是否为共享集群
	IsShared bool `json:"isShared"`
	// 是否为联邦 Host 集群，按配置 bcs.federationClusterIDs 判断
	IsFederation bool `json:"isFederation"`
	// 是否已接入空间
	Registered bool `json:"registered"`
}

// NewClusterCandidateOutput 由候选集群构造输出
func NewClusterCandidateOutput(c *cluster.Candidate) *ClusterCandidateOutput {
	return &ClusterCandidateOutput{
		ClusterID:    c.ID,
		ClusterName:  c.Name,
		Type:         c.Type,
		Environment:  c.Environment,
		Status:       c.Status,
		IsShared:     c.IsShared,
		IsFederation: bkmsenv.IsFederationCluster(c.ID),
		Registered:   c.Registered,
	}
}

// WorkspaceClusterTokenOutput 接入集群使用的 Token
type WorkspaceClusterTokenOutput struct {
	// Token ID
	ID string `json:"id"`
	// 脱敏后的 Token
	Masked string `json:"masked"`
	// 是否为空间的默认 Token
	IsDefault bool `json:"isDefault"`
}

// ClusterCheckOutput 集群权限检测结果
type ClusterCheckOutput struct {
	// 检测状态；权限检测方式确定前固定为 unchecked（未检测）
	Status cluster.CheckStatus `json:"status" enums:"unchecked"`
}

// WorkspaceClusterOutput 空间已接入的集群
type WorkspaceClusterOutput struct {
	// 集群 ID
	ClusterID string `json:"clusterID"`
	// 接入时的集群名称
	ClusterName string `json:"clusterName"`
	// 是否为共享集群
	IsShared bool `json:"isShared"`
	// 是否为联邦 Host 集群，按配置 bcs.federationClusterIDs 判断
	IsFederation bool `json:"isFederation"`
	// 使用的 Token；Token 记录缺失时为 null
	Token *WorkspaceClusterTokenOutput `json:"token"`
	// 使用该集群的环境（含特性环境），按创建时间排序；没有环境时为空数组
	Envs []WorkspaceClusterEnvOutput `json:"envs"`
	// 权限检测结果
	Check ClusterCheckOutput `json:"check"`
	// 接入人
	Creator string `json:"creator"`
	// 接入时间
	CreatedAt time.Time `json:"createdAt"`
	// 最近修改人
	Updater string `json:"updater"`
	// 最近修改时间
	UpdatedAt time.Time `json:"updatedAt"`
}

// WorkspaceClusterEnvOutput 使用该集群的环境
type WorkspaceClusterEnvOutput struct {
	// 环境 ID
	ID string `json:"id"`
	// 环境名称
	Name string `json:"name"`
	// 环境展示名称
	DisplayName string `json:"displayName"`
	// 环境分类：development / test / staging / production
	Type string `json:"type"`
}

// NewWorkspaceClusterOutput 由空间集群构造输出，token 为 nil 表示 Token 记录缺失。
// envs 为使用该集群的环境，nil 按空列表输出
func NewWorkspaceClusterOutput(
	a *cluster.WorkspaceCluster, token *cluster.ClusterToken, envs []cluster.ClusterEnv,
) *WorkspaceClusterOutput {
	envOutputs := make([]WorkspaceClusterEnvOutput, 0, len(envs))
	for _, env := range envs {
		envOutputs = append(envOutputs, WorkspaceClusterEnvOutput{
			ID:          env.ID,
			Name:        env.Name,
			DisplayName: env.DisplayName,
			Type:        env.Type,
		})
	}
	out := &WorkspaceClusterOutput{
		ClusterID:    a.ClusterID,
		ClusterName:  a.ClusterName,
		IsShared:     a.IsShared,
		IsFederation: bkmsenv.IsFederationCluster(a.ClusterID),
		Envs:         envOutputs,
		Check:        ClusterCheckOutput{Status: cluster.CheckStatusUnchecked},
		Creator:      a.Creator,
		CreatedAt:    a.CreatedAt,
		Updater:      a.Updater,
		UpdatedAt:    a.UpdatedAt,
	}
	if token != nil {
		out.Token = &WorkspaceClusterTokenOutput{
			ID:        token.ID.Hex(),
			Masked:    token.Masked(),
			IsDefault: token.IsDefault,
		}
	}
	return out
}

// ClusterTokenListResponse Token 列表的响应
type ClusterTokenListResponse struct {
	Data []*ClusterTokenOutput `json:"data"`
}

// ClusterTokenResponse 单个 Token 的响应
type ClusterTokenResponse struct {
	Data *ClusterTokenOutput `json:"data"`
}

// ClusterCandidateListResponse 候选集群的响应
type ClusterCandidateListResponse struct {
	Data []*ClusterCandidateOutput `json:"data"`
}

// WorkspaceClusterListResponse 已接入集群列表的响应
type WorkspaceClusterListResponse struct {
	Data []*WorkspaceClusterOutput `json:"data"`
}

// WorkspaceClusterResponse 单个已接入集群的响应
type WorkspaceClusterResponse struct {
	Data *WorkspaceClusterOutput `json:"data"`
}

// ClusterEmptyResponse 无数据的响应，集群 Token 与空间集群的接口共用
type ClusterEmptyResponse struct{}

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

// ClusterBoundEnvOutput 绑定到该集群的环境信息
type ClusterBoundEnvOutput struct {
	WorkspaceID    string `json:"workspaceID"`
	WorkspaceName  string `json:"workspaceName"`
	EnvID          string `json:"envID"`
	EnvName        string `json:"envName"`
	EnvDisplayName string `json:"envDisplayName"`
	// 环境分类：development / test / staging / production
	Type string `json:"type,omitempty"`
}

// ClusterCapacityOutput 单个集群的资源使用情况输出
type ClusterCapacityOutput struct {
	ClusterID   string                  `json:"clusterID"`
	ClusterName string                  `json:"clusterName"`
	ProjectCode string                  `json:"projectCode"`
	CPU         ResourceUsageOutput     `json:"cpu"`
	Memory      ResourceUsageOutput     `json:"memory"`
	ServiceIP   ServiceIPUsageOutput    `json:"serviceIP"`
	Envs        []ClusterBoundEnvOutput `json:"envs,omitempty"`
	UpdatedAt   string                  `json:"updatedAt,omitempty"`
}

// NewClusterCapacityOutput 由空间集群资源使用情况结果构造输出
func NewClusterCapacityOutput(
	workspaceID, workspaceName string, res *cluster.ClusterCapacityResult,
) *ClusterCapacityOutput {
	envs := make([]ClusterBoundEnvOutput, 0, len(res.Envs))
	for _, env := range res.Envs {
		envs = append(envs, ClusterBoundEnvOutput{
			WorkspaceID:    workspaceID,
			WorkspaceName:  workspaceName,
			EnvID:          env.ID,
			EnvName:        env.Name,
			EnvDisplayName: env.DisplayName,
			Type:           env.Type,
		})
	}
	c := res.Capacity
	var updatedAt string
	if !c.UpdatedAt.IsZero() {
		updatedAt = c.UpdatedAt.Format(time.RFC3339)
	}
	return &ClusterCapacityOutput{
		ClusterID:   c.ClusterID,
		ClusterName: res.ClusterName,
		ProjectCode: res.ProjectCode,
		CPU:         ResourceUsageOutput(c.CPU),
		Memory:      ResourceUsageOutput(c.Memory),
		ServiceIP:   ServiceIPUsageOutput(c.ServiceIP),
		Envs:        envs,
		UpdatedAt:   updatedAt,
	}
}

// ClusterCapacityResponse 单个集群资源使用情况的响应
type ClusterCapacityResponse struct {
	Data *ClusterCapacityOutput `json:"data"`
}

// WorkspaceClusterCapacityItem 空间集群列表项，单集群失败时仍保留基本信息和环境。
type WorkspaceClusterCapacityItem struct {
	*ClusterCapacityOutput
	// 仅 Service IP 查询失败或上限未知时，CPU 和内存仍可用。
	ErrorMessage string `json:"errorMessage,omitempty"`
}

// WorkspaceClusterCapacityListResponse 空间可用集群的资源水位。
type WorkspaceClusterCapacityListResponse struct {
	Data []WorkspaceClusterCapacityItem `json:"data"`
}

// NewWorkspaceClusterCapacityListResponse 仅返回本地化提示，不暴露上游响应或查询语句。
func NewWorkspaceClusterCapacityListResponse(
	ctx context.Context, workspaceID, workspaceName string, items []cluster.ClusterCapacityResult,
) WorkspaceClusterCapacityListResponse {
	data := make([]WorkspaceClusterCapacityItem, len(items))
	for i := range items {
		item := &items[i]
		data[i].ClusterCapacityOutput = NewClusterCapacityOutput(workspaceID, workspaceName, item)
		var metric *capacity.MetricError
		switch {
		case errors.As(item.Err, &metric) && metric.Name == capacity.MetricServiceIPUsed:
			data[i].ErrorMessage = i18n.T(ctx, "failed to query %s", i18n.T(ctx, "Service IP usage"))
		case item.Err != nil:
			data[i].ErrorMessage = i18n.T(ctx, "failed to query %s", i18n.T(ctx, "cluster resource metrics"))
		case item.Capacity.ServiceIP.Total == 0:
			data[i].ErrorMessage = i18n.T(ctx, "Service IP capacity is unavailable")
		}
	}
	return WorkspaceClusterCapacityListResponse{Data: data}
}
