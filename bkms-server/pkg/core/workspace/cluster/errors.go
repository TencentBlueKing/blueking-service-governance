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
	"fmt"

	"github.com/pkg/errors"
)

var (
	// ErrTokenNotFound Token 不存在，或不属于指定空间
	ErrTokenNotFound = errors.New("cluster token not found")
	// ErrTokenExists 空间内已存在相同的 Token
	ErrTokenExists = errors.New("cluster token already exists")
	// ErrTokenInvalid Token 格式不合法
	ErrTokenInvalid = errors.New("invalid cluster token")
	// ErrTokenRefInvalid 引用 Token 的参数不合法：tokenID 与 token 必须且只能填一个
	ErrTokenRefInvalid = errors.New("exactly one of tokenID and token is required")
	// ErrTokenInUse Token 仍被集群使用，不能删除
	ErrTokenInUse = errors.New("cluster token is still used by clusters")
	// ErrDefaultTokenConflict 并发设置默认 Token 冲突，重试即可
	ErrDefaultTokenConflict = errors.New("default cluster token was changed concurrently, please retry")

	// ErrWorkspaceClusterNotFound 集群未接入空间
	ErrWorkspaceClusterNotFound = errors.New("workspace cluster not found")
	// ErrWorkspaceClusterExists 集群已接入空间
	ErrWorkspaceClusterExists = errors.New("cluster is already registered in the workspace")
	// ErrClusterNotInProject 集群不属于空间关联的 BCS 项目
	ErrClusterNotInProject = errors.New("cluster does not belong to the workspace's bcs project")
	// ErrClusterInUse 集群仍被环境或北极星集群绑定使用，不能移除
	ErrClusterInUse = errors.New("cluster is still in use")
	// ErrClusterNotRegistered 开关打开时使用了未接入空间的集群
	ErrClusterNotRegistered = errors.New("cluster is not registered in the workspace")
)

// ClusterRef 错误详情中引用的集群
type ClusterRef struct {
	ClusterID   string `json:"clusterID"`
	ClusterName string `json:"clusterName"`
}

// TokenInUseError Token 仍被集群使用；errors.Is 可匹配 ErrTokenInUse
type TokenInUseError struct {
	// Clusters 使用该 Token 的集群
	Clusters []ClusterRef
}

func (e *TokenInUseError) Error() string {
	return fmt.Sprintf("%s: used by %d clusters", ErrTokenInUse, len(e.Clusters))
}

func (e *TokenInUseError) Unwrap() error { return ErrTokenInUse }

// EnvRef 错误详情中引用的环境
type EnvRef struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
}

// ClusterInUseError 集群仍被使用；errors.Is 可匹配 ErrClusterInUse
type ClusterInUseError struct {
	// Envs 使用该集群的环境（含特性环境）
	Envs []EnvRef
	// PolarisBound 集群是否绑定了北极星接入点
	PolarisBound bool
}

func (e *ClusterInUseError) Error() string {
	return fmt.Sprintf("%s: used by %d envs, polaris bound: %t", ErrClusterInUse, len(e.Envs), e.PolarisBound)
}

func (e *ClusterInUseError) Unwrap() error { return ErrClusterInUse }
