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

// Package handler 包含集群 Token 与空间集群 API 的 Handler 实现
package handler

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
	clusterapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster/apierrs"
	slz "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
)

var (
	_ cluster.Handler         = (*Handler)(nil)
	_ cluster.CapacityHandler = (*Handler)(nil)
)

// Handler 处理集群 Token 与空间集群 API 请求
type Handler struct {
	registry *storereg.Registry
}

// New 创建空间集群 Handler。
func New(registry *storereg.Registry) *Handler {
	return &Handler{registry: registry}
}

// tokenRefRules 映射 Token 引用（tokenID 或新 Token）不合法的错误
var tokenRefRules = bkerrs.Rules(
	clusterapierrs.InvalidTokenRef, clusterapierrs.InvalidToken, clusterapierrs.TokenNotFound,
)

func (h *Handler) tokenMgr(workspaceID string) *cluster.WorkspaceTokenMgr {
	return cluster.NewWorkspaceTokenMgr(h.registry.DB, workspaceID)
}

func (h *Handler) clusterMgr(workspaceID string) *cluster.WorkspaceClusterMgr {
	return cluster.NewWorkspaceClusterMgr(h.registry.DB, workspaceID)
}

// ListTokens 获取空间的集群 Token。
//
//	@ID				ListClusterTokens
//	@Summary		获取空间的集群 Token 列表
//	@Description	按创建时间排序，只返回脱敏后的 Token 与使用它的集群数量
//	@Tags			cluster-tokens
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Success		200			{object}	slz.ClusterTokenListResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/cluster-tokens [get]
func (h *Handler) ListTokens(c *gin.Context) {
	var uri slz.WorkspaceURIInput
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if _, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	result, err := h.tokenMgr(uri.WorkspaceID).List(ctx)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list cluster tokens"))
		return
	}
	outputs := make([]*slz.ClusterTokenOutput, 0, len(result.Tokens))
	for i := range result.Tokens {
		t := &result.Tokens[i]
		outputs = append(outputs, slz.NewClusterTokenOutput(t, result.ClusterCounts[t.ID.Hex()]))
	}
	ginutils.OK(c, slz.ClusterTokenListResponse{Data: outputs})
}

// CreateToken 新建集群 Token。
//
//	@ID				CreateClusterToken
//	@Summary		新建集群 Token
//	@Description	Token 加密存储；空间内已有相同 Token 时返回 ALREADY_EXISTS；空间内没有默认 Token 时设为默认
//	@Tags			cluster-tokens
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string			true	"工作空间 ID"
//	@Param			body		body		slz.TokenInput	true	"Token"
//	@Success		200			{object}	slz.ClusterTokenResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/cluster-tokens [post]
func (h *Handler) CreateToken(c *gin.Context) {
	var uri slz.WorkspaceURIInput
	var input slz.TokenInput
	if err := ginutils.BindURIJSON(c, &uri, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if _, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	t, err := h.tokenMgr(uri.WorkspaceID).Create(ctx, input.Token)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "create cluster token"),
			clusterapierrs.InvalidToken, clusterapierrs.TokenExists)
		return
	}

	go auditTokenCreated(ctx, uri.WorkspaceID, t)
	ginutils.OK(c, slz.ClusterTokenResponse{Data: slz.NewClusterTokenOutput(t, 0)})
}

// ReplaceToken 更换集群 Token 的值。
//
//	@ID				ReplaceClusterToken
//	@Summary		更换集群 Token
//	@Description	使用该 Token 的集群一并生效；新值与空间内其他 Token 相同时返回 ALREADY_EXISTS
//	@Tags			cluster-tokens
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string			true	"工作空间 ID"
//	@Param			tokenID		path		string			true	"Token ID"
//	@Param			body		body		slz.TokenInput	true	"新的 Token"
//	@Success		200			{object}	slz.ClusterTokenResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/cluster-tokens/{tokenID} [put]
func (h *Handler) ReplaceToken(c *gin.Context) {
	var uri slz.TokenURIInput
	var input slz.TokenInput
	if err := ginutils.BindURIJSON(c, &uri, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if _, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	mgr := h.tokenMgr(uri.WorkspaceID)
	// 更换不改变使用 Token 的集群，先统计：写入后再统计失败，会把已生效的修改报成失败
	clusterCount, err := mgr.CountClusters(ctx, uri.TokenID)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "count clusters using cluster token"))
		return
	}
	before, after, err := mgr.Replace(ctx, uri.TokenID, input.Token)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "replace cluster token"),
			clusterapierrs.InvalidToken, clusterapierrs.TokenNotFound, clusterapierrs.TokenExists)
		return
	}

	go audit.AddOperationRecordAsync(
		ctx, audit.OperationTypeUpdate, audit.ResourceTypeWorkspace, uri.WorkspaceID,
		audit.WithAttribute(audit.AttributeClusterToken),
		audit.WithDataBefore(tokenAuditData(before)),
		audit.WithDataAfter(tokenAuditData(after)),
		audit.WithWorkspaceID(uri.WorkspaceID),
	)
	ginutils.OK(c, slz.ClusterTokenResponse{Data: slz.NewClusterTokenOutput(after, clusterCount)})
}

// SetDefaultToken 把集群 Token 设为空间的默认 Token。
//
//	@ID				SetDefaultClusterToken
//	@Summary		设为默认集群 Token
//	@Description	空间内至多一个默认 Token，原默认 Token 自动取消；并发设置冲突时返回 ABORTED，重试即可
//	@Tags			cluster-tokens
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Param			tokenID		path		string	true	"Token ID"
//	@Success		200			{object}	slz.ClusterTokenResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/cluster-tokens/{tokenID}/default [put]
func (h *Handler) SetDefaultToken(c *gin.Context) {
	var uri slz.TokenURIInput
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if _, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	mgr := h.tokenMgr(uri.WorkspaceID)
	// 设为默认不改变使用 Token 的集群，先统计：写入后再统计失败，会把已生效的修改报成失败
	clusterCount, err := mgr.CountClusters(ctx, uri.TokenID)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "count clusters using cluster token"))
		return
	}
	t, err := mgr.SetDefault(ctx, uri.TokenID)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "set default cluster token"),
			clusterapierrs.TokenNotFound, clusterapierrs.DefaultTokenConflict)
		return
	}

	go audit.AddOperationRecordAsync(
		ctx, audit.OperationTypeUpdate, audit.ResourceTypeWorkspace, uri.WorkspaceID,
		audit.WithAttribute(audit.AttributeClusterToken),
		audit.WithDataAfter(tokenAuditData(t)),
		audit.WithWorkspaceID(uri.WorkspaceID),
	)
	ginutils.OK(c, slz.ClusterTokenResponse{Data: slz.NewClusterTokenOutput(t, clusterCount)})
}

// DeleteToken 删除集群 Token。
//
//	@ID				DeleteClusterToken
//	@Summary		删除集群 Token
//	@Description	仍有集群使用该 Token 时拒绝删除（详情码 CLUSTER_TOKEN_IN_USE，extras.clusters 列出集群）
//	@Tags			cluster-tokens
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Param			tokenID		path		string	true	"Token ID"
//	@Success		200			{object}	slz.ClusterEmptyResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/cluster-tokens/{tokenID} [delete]
func (h *Handler) DeleteToken(c *gin.Context) {
	var uri slz.TokenURIInput
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if _, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	t, err := h.tokenMgr(uri.WorkspaceID).Delete(ctx, uri.TokenID)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "delete cluster token"),
			clusterapierrs.TokenNotFound, clusterapierrs.TokenInUse)
		return
	}

	go audit.AddOperationRecordAsync(
		ctx, audit.OperationTypeDelete, audit.ResourceTypeWorkspace, uri.WorkspaceID,
		audit.WithAttribute(audit.AttributeClusterToken),
		audit.WithDataBefore(tokenAuditData(t)),
		audit.WithWorkspaceID(uri.WorkspaceID),
	)
	ginutils.OK(c, slz.ClusterEmptyResponse{})
}

// ListCandidates 获取空间可接入的集群。
//
//	@ID				ListClusterCandidates
//	@Summary		获取可接入的集群
//	@Description	返回空间关联的 BCS 项目下的全部 k8s 集群（含共享集群），并标记是否已接入；
//	@Description	空间未关联 BCS 项目时返回空列表
//	@Tags			workspace-clusters
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Success		200			{object}	slz.ClusterCandidateListResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/cluster-candidates [get]
func (h *Handler) ListCandidates(c *gin.Context) {
	var uri slz.WorkspaceURIInput
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	ws, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	candidates, err := h.clusterMgr(uri.WorkspaceID).ListCandidates(ctx, ws.BkSystems.BkBCSProjectID)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list cluster candidates"))
		return
	}
	outputs := make([]*slz.ClusterCandidateOutput, 0, len(candidates))
	for i := range candidates {
		outputs = append(outputs, slz.NewClusterCandidateOutput(&candidates[i]))
	}
	ginutils.OK(c, slz.ClusterCandidateListResponse{Data: outputs})
}

// ListClusters 获取空间已接入的集群。
//
//	@ID				ListWorkspaceClusters
//	@Summary		获取已接入的集群
//	@Description	按接入时间排序，包含使用的 Token、使用该集群的环境（含特性环境，按创建时间排序）与权限检测状态。
//	@Description	tokenID 可选，只返回使用该 Token 的集群
//	@Tags			workspace-clusters
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Param			tokenID		query		string	false	"只返回使用该 Token 的集群"
//	@Success		200			{object}	slz.WorkspaceClusterListResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/clusters [get]
func (h *Handler) ListClusters(c *gin.Context) {
	var uri slz.WorkspaceURIInput
	var query slz.ListClustersQueryInput
	if err := ginutils.BindURIQuery(c, &uri, &query); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if _, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	result, err := h.clusterMgr(uri.WorkspaceID).List(ctx, query.TokenID)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list workspace clusters"))
		return
	}
	outputs := make([]*slz.WorkspaceClusterOutput, 0, len(result.Clusters))
	for i := range result.Clusters {
		a := &result.Clusters[i]
		var token *cluster.ClusterToken
		if t, ok := result.Tokens[a.TokenID]; ok {
			token = &t
		}
		outputs = append(outputs, slz.NewWorkspaceClusterOutput(a, token, result.Envs[a.ClusterID]))
	}
	ginutils.OK(c, slz.WorkspaceClusterListResponse{Data: outputs})
}

// RegisterClusters 把集群接入空间。
//
//	@ID				RegisterClusters
//	@Summary		接入集群
//	@Description	集群须属于空间关联的 BCS 项目，可以是共享集群；已接入的集群返回 ALREADY_EXISTS。
//	@Description	tokenID 与 token 必须且只能填一个：tokenID 为已有 Token，token 为新 Token（与已有 Token 相同时复用）
//	@Tags			workspace-clusters
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string							true	"工作空间 ID"
//	@Param			body		body		slz.WorkspaceClusterCreateInput	true	"待接入的集群与 Token"
//	@Success		200			{object}	slz.WorkspaceClusterListResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/clusters [post]
func (h *Handler) RegisterClusters(c *gin.Context) {
	var uri slz.WorkspaceURIInput
	var input slz.WorkspaceClusterCreateInput
	if err := ginutils.BindURIJSON(c, &uri, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	ws, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	result, err := h.clusterMgr(uri.WorkspaceID).Register(
		ctx, ws.BkSystems.BkBCSProjectID, input.ClusterIDs, input.ToRef(),
	)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "register clusters"), tokenRefRules,
			clusterapierrs.ClusterNotInProject, clusterapierrs.WorkspaceClusterExists)
		return
	}

	if result.TokenCreated {
		go auditTokenCreated(ctx, uri.WorkspaceID, result.Token)
	}
	outputs := make([]*slz.WorkspaceClusterOutput, 0, len(result.Clusters))
	for i := range result.Clusters {
		a := &result.Clusters[i]
		go audit.AddOperationRecordAsync(
			ctx, audit.OperationTypeCreate, audit.ResourceTypeWorkspace, uri.WorkspaceID,
			audit.WithAttribute(audit.AttributeWorkspaceCluster),
			audit.WithDataAfter(clusterAuditData(a, result.Token)),
			audit.WithWorkspaceID(uri.WorkspaceID),
		)
		outputs = append(outputs, slz.NewWorkspaceClusterOutput(a, result.Token, result.Envs[a.ClusterID]))
	}
	ginutils.OK(c, slz.WorkspaceClusterListResponse{Data: outputs})
}

// SwitchClusterToken 更换集群使用的 Token。
//
//	@ID				SwitchClusterToken
//	@Summary		更换集群使用的 Token
//	@Description	tokenID 与 token 必须且只能填一个：tokenID 为已有 Token，token 为新 Token（与已有 Token 相同时复用）
//	@Tags			workspace-clusters
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string				true	"工作空间 ID"
//	@Param			clusterID	path		string				true	"集群 ID"
//	@Param			body		body		slz.TokenRefInput	true	"新的 Token"
//	@Success		200			{object}	slz.WorkspaceClusterResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/clusters/{clusterID}/token [put]
func (h *Handler) SwitchClusterToken(c *gin.Context) {
	var uri slz.ClusterURIInput
	var input slz.TokenRefInput
	if err := ginutils.BindURIJSON(c, &uri, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if _, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	mgr := h.clusterMgr(uri.WorkspaceID)
	// 更换 Token 不改变使用集群的环境，先读取：写入后再读取失败，会把已生效的修改报成失败
	envs, err := mgr.ListEnvs(ctx, uri.ClusterID)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list envs on cluster"))
		return
	}
	result, err := mgr.SwitchToken(ctx, uri.ClusterID, input.ToRef())
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "switch cluster token"), tokenRefRules)
		return
	}

	if result.TokenCreated {
		go auditTokenCreated(ctx, uri.WorkspaceID, result.Token)
	}
	if result.Before.TokenID != result.After.TokenID {
		go audit.AddOperationRecordAsync(
			ctx, audit.OperationTypeUpdate, audit.ResourceTypeWorkspace, uri.WorkspaceID,
			audit.WithAttribute(audit.AttributeWorkspaceCluster),
			audit.WithDataBefore(clusterAuditData(result.Before, nil)),
			audit.WithDataAfter(clusterAuditData(result.After, result.Token)),
			audit.WithWorkspaceID(uri.WorkspaceID),
		)
	}
	ginutils.OK(c, slz.WorkspaceClusterResponse{
		Data: slz.NewWorkspaceClusterOutput(result.After, result.Token, envs),
	})
}

// RemoveCluster 移除空间接入的集群。
//
//	@ID				RemoveWorkspaceCluster
//	@Summary		移除集群
//	@Description	移除后新建环境时不能再选择这个集群。集群仍被环境（含特性环境）使用或绑定了北极星接入点时拒绝移除
//	@Description	（详情码 WORKSPACE_CLUSTER_IN_USE，extras.envs 列出环境，extras.polarisBound 表示是否绑定了北极星接入点）
//	@Tags			workspace-clusters
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Param			clusterID	path		string	true	"集群 ID"
//	@Success		200			{object}	slz.ClusterEmptyResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/clusters/{clusterID} [delete]
func (h *Handler) RemoveCluster(c *gin.Context) {
	var uri slz.ClusterURIInput
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if _, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	wc, err := h.clusterMgr(uri.WorkspaceID).Remove(ctx, uri.ClusterID)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "remove workspace cluster"), clusterapierrs.ClusterInUse)
		return
	}

	go audit.AddOperationRecordAsync(
		ctx, audit.OperationTypeDelete, audit.ResourceTypeWorkspace, uri.WorkspaceID,
		audit.WithAttribute(audit.AttributeWorkspaceCluster),
		audit.WithDataBefore(clusterAuditData(wc, nil)),
		audit.WithWorkspaceID(uri.WorkspaceID),
	)
	ginutils.OK(c, slz.ClusterEmptyResponse{})
}

// ListClusterCapacities 批量获取空间可用集群的资源使用情况。
//
//	@ID				ListWorkspaceClusterCapacities
//	@Summary		获取空间可用集群的资源水位和在用环境
//	@Description	平台 Token 模式返回项目下全部集群，空间 Token 模式只返回已接入的项目集群。单个集群查询失败时通过 errorMessage 提示。
//	@Tags			workspace-clusters
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Success		200			{object}	slz.WorkspaceClusterCapacityListResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/cluster-capacities [get]
func (h *Handler) ListClusterCapacities(c *gin.Context) {
	var uri slz.WorkspaceURIInput
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	ws, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	items, err := h.clusterMgr(ws.ID).ListCapacities(ctx, ws.BkSystems.BkBCSProjectID, ws.BkSystems.BkBCSProjectCode)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "list workspace cluster capacities"))
		return
	}
	ginutils.OK(c, slz.NewWorkspaceClusterCapacityListResponse(ctx, ws.ID, ws.DisplayName, items))
}

// GetClusterCapacity 获取空间下指定集群的资源使用情况。
//
//	@ID				GetWorkspaceClusterCapacity
//	@Summary		获取空间下指定集群的资源使用情况
//	@Description	返回集群的 CPU、内存（总量 / Requests 装箱量 / 实际使用量）与 Service IP 使用情况，及本空间绑定该集群的环境列表
//	@Tags			workspace-clusters
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Param			clusterID	path		string	true	"集群 ID"
//	@Success		200			{object}	slz.ClusterCapacityResponse
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/cluster-capacities/{clusterID} [get]
func (h *Handler) GetClusterCapacity(c *gin.Context) {
	var uri slz.ClusterURIInput
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	ws, err := perm.ValidateWorkspaceByID(ctx, h.registry, uri.WorkspaceID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	res, err := h.clusterMgr(uri.WorkspaceID).GetCapacity(
		ctx, ws.BkSystems.BkBCSProjectID, ws.BkSystems.BkBCSProjectCode, uri.ClusterID,
	)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "get workspace cluster capacity"),
			clusterapierrs.ClusterNotInProject)
		return
	}
	ginutils.OK(c, slz.ClusterCapacityResponse{
		Data: slz.NewClusterCapacityOutput(ws.ID, ws.DisplayName, res),
	})
}

// auditTokenCreated 记录新建 Token 的审计，包括接入集群或更换 Token 时随之新建的 Token
func auditTokenCreated(ctx context.Context, workspaceID string, t *cluster.ClusterToken) {
	audit.AddOperationRecordAsync(
		ctx, audit.OperationTypeCreate, audit.ResourceTypeWorkspace, workspaceID,
		audit.WithAttribute(audit.AttributeClusterToken),
		audit.WithDataAfter(tokenAuditData(t)),
		audit.WithWorkspaceID(workspaceID),
	)
}

// tokenAuditData 审计记录中的 Token，不包含明文
func tokenAuditData(t *cluster.ClusterToken) map[string]any {
	return map[string]any{
		"id":        t.ID.Hex(),
		"masked":    t.Masked(),
		"isDefault": t.IsDefault,
	}
}

// clusterAuditData 审计记录中的空间集群，token 为 nil 时只记录 Token ID
func clusterAuditData(a *cluster.WorkspaceCluster, token *cluster.ClusterToken) map[string]any {
	data := map[string]any{
		"clusterID":   a.ClusterID,
		"clusterName": a.ClusterName,
		"isShared":    a.IsShared,
		"tokenID":     a.TokenID,
	}
	if token != nil {
		data["tokenMasked"] = token.Masked()
	}
	return data
}
