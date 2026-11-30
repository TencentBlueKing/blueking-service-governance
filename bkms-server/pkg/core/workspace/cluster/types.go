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

// WorkspaceClusterListResult 空间已接入的集群
type WorkspaceClusterListResult struct {
	// Clusters 按接入时间排序
	Clusters []WorkspaceCluster
	// Tokens Token ID 到 Token 的映射
	Tokens map[string]ClusterToken
	// EnvCounts 集群 ID 到使用它的环境数量（含特性环境）的映射
	EnvCounts map[string]int
}

// Candidate 可接入的集群
type Candidate struct {
	bcs.Cluster
	// Registered 是否已接入空间
	Registered bool
}

// RegisterResult 接入集群的结果
type RegisterResult struct {
	// Clusters 新增的接入记录
	Clusters []WorkspaceCluster
	// Token 接入使用的 Token
	Token *ClusterToken
}
