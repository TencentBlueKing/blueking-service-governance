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

// Package apierrs 把空间集群与集群 Token 的领域错误映射为 API 错误的规则，供集群管理以及会访问空间集群的 handler 共用。
//
// store 返回的 Token / 空间集群不存在、已存在由错误出口按类别转换为 404 / 409；
// 管理器在写入前预检查、校验 ID 格式时直接返回的同名哨兵错误不带类别，由 TokenNotFound 等规则映射
package apierrs

import (
	"encoding/json"
	"strconv"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
	kubecluster "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
)

const moduleName = "cluster"

var (
	// InvalidToken Token 格式不合法
	InvalidToken = bkerrs.WhenIs(
		cluster.ErrTokenInvalid, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid cluster token"),
	)

	// InvalidTokenRef 引用 Token 时 tokenID 与 token 没有恰好填一个
	InvalidTokenRef = bkerrs.WhenIs(
		cluster.ErrTokenRefInvalid,
		bkerrs.ErrCodeInvalidArgument,
		i18n.Msg("exactly one of tokenID and token is required"),
	)

	// TokenNotFound Token 不存在，或 Token ID 格式不合法
	TokenNotFound = bkerrs.WhenIs(
		cluster.ErrTokenNotFound,
		bkerrs.ErrCodeNotFound,
		i18n.Msg("cluster token not found"),
	)

	// TokenExists 空间内已有相同的 Token
	TokenExists = bkerrs.WhenIs(
		cluster.ErrTokenExists, bkerrs.ErrCodeAlreadyExists, i18n.Msg("cluster token already exists"),
	)

	// WorkspaceClusterExists 集群已接入空间
	WorkspaceClusterExists = bkerrs.WhenIs(
		cluster.ErrWorkspaceClusterExists,
		bkerrs.ErrCodeAlreadyExists,
		i18n.Msg("cluster is already registered in the workspace"),
	)

	// ClusterNotInProject 集群不属于空间关联的 BCS 项目
	ClusterNotInProject = bkerrs.WhenIs(
		cluster.ErrClusterNotInProject,
		bkerrs.ErrCodeInvalidArgument,
		i18n.Msg("cluster does not belong to the BCS project of the workspace"),
	)

	// DefaultTokenConflict 并发设置默认 Token 冲突
	DefaultTokenConflict = bkerrs.WhenIs(
		cluster.ErrDefaultTokenConflict,
		bkerrs.ErrCodeAborted,
		i18n.Msg("default cluster token was changed concurrently, please retry"),
	)

	// TokenInUse Token 仍被集群使用时不允许删除，错误详情附带使用该 Token 的集群供前端展示
	TokenInUse = bkerrs.WhenAs(func(err error, e *cluster.TokenInUseError) *bkerrs.Error {
		return bkerrs.Wrapf(
			err,
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("cluster token is used by %d clusters, cannot delete"),
			len(e.Clusters),
		).SetDetails(newDetail(
			bkerrs.ErrDetailCodeClusterTokenInUse,
			"cluster token is still used by clusters",
			map[string]string{"clusters": jsonArray(e.Clusters)},
		))
	})

	// ClusterInUse 集群仍被环境或北极星集群绑定使用时不允许移除，错误详情附带占用方供前端展示
	ClusterInUse = bkerrs.WhenAs(func(err error, e *cluster.ClusterInUseError) *bkerrs.Error {
		return bkerrs.Wrap(
			err,
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("cluster is used by environments or bound to a polaris access point, cannot remove"),
		).SetDetails(newDetail(
			bkerrs.ErrDetailCodeWorkspaceClusterInUse,
			"cluster is still in use",
			map[string]string{
				"envs":         jsonArray(e.Envs),
				"polarisBound": strconv.FormatBool(e.PolarisBound),
			},
		))
	})

	// ClusterNotRegistered 集群 Token 来源为空间时，使用了未接入空间的集群
	ClusterNotRegistered = bkerrs.WhenIsFunc(cluster.ErrClusterNotRegistered, func(err error) *bkerrs.Error {
		return bkerrs.Wrap(
			err,
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("cluster is not registered in the workspace, register it in cluster management first"),
		).SetDetails(newDetail(
			bkerrs.ErrDetailCodeClusterNotRegistered, "cluster is not registered in the workspace", nil,
		))
	})

	// TokenUnauthorized BCS 网关拒绝了空间的集群 Token
	TokenUnauthorized = bkerrs.WhenIsFunc(kubecluster.ErrUnauthorized, func(err error) *bkerrs.Error {
		return bkerrs.Wrap(
			err,
			bkerrs.ErrCodeNoPermission,
			i18n.Msg("cluster token is rejected by BCS, it is invalid or its owner has no permission on the cluster"),
		).SetDetails(newDetail(
			bkerrs.ErrDetailCodeClusterTokenUnauthorized, "bcs rejected the cluster token of the workspace", nil,
		))
	})

	// ClusterAccessRules 按空间集群 Token 访问集群时可能返回的错误，已注册为全局规则（见 ginutils.GlobalErrorRules），
	// handler 无需传入
	ClusterAccessRules = bkerrs.Rules(ClusterNotRegistered, TokenUnauthorized)
)

func newDetail(code bkerrs.ErrDetailCode, msg string, extras map[string]string) bkerrs.Detail {
	opts := []bkerrs.Option{bkerrs.WithSystem(bkerrs.SystemName), bkerrs.WithModule(moduleName)}
	if extras != nil {
		opts = append(opts, bkerrs.WithExtras(extras))
	}
	return bkerrs.NewDetail(code, msg, opts...)
}

// jsonArray 把 items 编码为 JSON 数组，nil 编码为 []
func jsonArray[T any](items []T) string {
	if items == nil {
		items = []T{}
	}
	data, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(data)
}
