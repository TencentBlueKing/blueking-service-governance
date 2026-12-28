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

package cluster

import (
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/cluster/capacity"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
)

// TokenRef 引用一个 Token：TokenID 为已有 Token，Token 为新 Token 的明文，必须且只能填一个。
// 新 Token 与空间内已有 Token 相同时复用已有 Token
type TokenRef struct {
	TokenID string
	Token   string
}

// TokenListResult 空间的集群 Token 列表
type TokenListResult struct {
	// Tokens 按创建时间排序
	Tokens []ClusterToken
	// ClusterCounts Token ID 到使用它的集群数量的映射
	ClusterCounts map[string]int
}

// ClusterEnv 使用某个集群的环境
type ClusterEnv struct {
	// ID 环境 ID
	ID string
	// Name 环境名称
	Name string
	// DisplayName 环境展示名称
	DisplayName string
	// Type 环境分类：development / test / staging / production
	Type string
}

// ClusterCapacityResult 空间侧单个集群的资源使用情况及该空间内绑定到该集群的环境
type ClusterCapacityResult struct {
	ClusterName string
	ProjectCode string
	Capacity    *capacity.ClusterCapacity
	Envs        []ClusterEnv
	// Err 仅批量查询时保留。概览失败时仅返回集群 ID，Service IP 失败时保留 CPU 和内存。
	Err error
}

// WorkspaceClusterListResult 空间已接入的集群
type WorkspaceClusterListResult struct {
	// Clusters 按接入时间排序
	Clusters []WorkspaceCluster
	// Tokens Token ID 到 Token 的映射
	Tokens map[string]ClusterToken
	// Envs 集群 ID 到使用它的环境（含特性环境）的映射，按环境创建时间排序；没有环境的集群不在其中
	Envs map[string][]ClusterEnv
}

// Candidate 可接入的集群
type Candidate struct {
	bcs.Cluster
	// Registered 是否已接入空间
	Registered bool
}

// RegisterResult 接入集群的结果
type RegisterResult struct {
	// Clusters 新增的空间集群
	Clusters []WorkspaceCluster
	// Token 接入使用的 Token
	Token *ClusterToken
	// TokenCreated Token 是否为本次接入新建的
	TokenCreated bool
	// Envs 集群 ID 到使用它的环境（含特性环境）的映射，按环境创建时间排序；没有环境的集群不在其中。
	// 开关打开前环境可以建在未接入的集群上，所以新接入的集群也可能已有环境
	Envs map[string][]ClusterEnv
}

// SwitchTokenResult 更换集群 Token 的结果
type SwitchTokenResult struct {
	// Before 更换前的空间集群
	Before *WorkspaceCluster
	// After 更换后的空间集群；新旧 Token 相同时与 Before 一致
	After *WorkspaceCluster
	// Token 更换后使用的 Token
	Token *ClusterToken
	// TokenCreated Token 是否为本次更换新建的
	TokenCreated bool
}
