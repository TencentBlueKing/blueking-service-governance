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

package handler

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
	"github.com/samber/lo"

	bkciproject "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci"
	slz "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/taskqtask/bkcibuildnodesync"
)

// ListBkCIBuildNodes 获取工作空间蓝盾项目下可关联的第三方构建机
//
//	@ID			ListBkCIBuildNodes
//	@Summary	获取工作空间蓝盾项目下可关联的第三方构建机
//	@Tags		bkintegrations-bkci
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Success	200			{object}	serializer.ListBuildNodeCandidatesOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/bkci-build-nodes [get]
func (h *Handler) ListBkCIBuildNodes(c *gin.Context) {
	var uriInput slz.BkCIWorkspaceURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	candidates, err := bkciproject.NewBuildNodeManager(h.registry.DB, uriInput.WorkspaceID).ListCandidates(ctx)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list bkci build nodes"), buildNodeRules)
		return
	}

	ginutils.OK(c, slz.ListBuildNodeCandidatesOutput{
		Data: lo.Map(candidates, func(cand bkciproject.BuildNodeCandidate, _ int) *slz.BuildNodeCandidateOutput {
			return slz.NewBuildNodeCandidateOutput(cand)
		}),
	})
}

// GetBuildNodeBinding 查询工作空间关联的构建机
//
//	@ID			GetBuildNodeBinding
//	@Summary	查询工作空间关联的构建机
//	@Tags		bkintegrations-bkci
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Success	200			{object}	serializer.GetBuildNodeBindingOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/build-node-binding [get]
func (h *Handler) GetBuildNodeBinding(c *gin.Context) {
	var uriInput slz.BkCIWorkspaceURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	state, err := bkciproject.NewBuildNodeManager(h.registry.DB, uriInput.WorkspaceID).Get(ctx)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get build node binding"))
		return
	}

	ginutils.OK(c, slz.GetBuildNodeBindingOutput{
		Data: slz.NewBuildNodeBindingStateOutput(state, h.canEditWorkspace(ctx, uriInput.WorkspaceID)),
	})
}

// BindBuildNode 关联或更换工作空间的构建机
//
//	@ID			BindBuildNode
//	@Summary	关联或更换工作空间的构建机
//	@Tags		bkintegrations-bkci
//	@Accept		json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string							true	"工作空间 ID"
//	@Param		body		body		serializer.BindBuildNodeInput	true	"要关联的构建机"
//	@Success	204			{object}	nil
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/build-node-binding [put]
func (h *Handler) BindBuildNode(c *gin.Context) {
	var uriInput slz.BkCIWorkspaceURIInput
	var input slz.BindBuildNodeInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	res, err := bkciproject.NewBuildNodeManager(h.registry.DB, uriInput.WorkspaceID).Bind(ctx, input.NodeHashID)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "bind build node"), buildNodeRules)
		return
	}

	// 重复提交同一台时没有变更，不写操作记录也不触发流水线同步
	if res.Changed {
		opts := []audit.Option{
			audit.WithDataAfter(slz.NewBuildNodeAuditSnapshot(res.After)),
			audit.WithWorkspaceID(uriInput.WorkspaceID),
		}
		if res.Before != nil {
			opts = append(opts, audit.WithDataBefore(slz.NewBuildNodeAuditSnapshot(res.Before)))
		}
		go audit.AddOperationRecordAsync(
			ctx, audit.OperationTypeUpdate, audit.ResourceTypeBuildNode, res.After.NodeHashID, opts...,
		)
		h.enqueueBuildNodePipelineSync(ctx, uriInput.WorkspaceID)
	}

	ginutils.NoContent(c)
}

// UnbindBuildNode 解除工作空间的构建机关联，之后内置流水线回到公共构建机
//
//	@ID			UnbindBuildNode
//	@Summary	解除工作空间的构建机关联
//	@Tags		bkintegrations-bkci
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Success	200			{object}	slz.EmptyOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/build-node-binding [delete]
func (h *Handler) UnbindBuildNode(c *gin.Context) {
	var uriInput slz.BkCIWorkspaceURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	removed, err := bkciproject.NewBuildNodeManager(h.registry.DB, uriInput.WorkspaceID).Unbind(ctx)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "unbind build node"))
		return
	}

	// 本来就没有关联时没有变更，不写操作记录也不触发流水线同步
	if removed != nil {
		go audit.AddOperationRecordAsync(
			ctx, audit.OperationTypeDelete, audit.ResourceTypeBuildNode, removed.NodeHashID,
			audit.WithDataBefore(slz.NewBuildNodeAuditSnapshot(removed)),
			audit.WithWorkspaceID(uriInput.WorkspaceID),
		)
		h.enqueueBuildNodePipelineSync(ctx, uriInput.WorkspaceID)
	}

	ginutils.OK(c, slz.EmptyOutput{})
}

// enqueueBuildNodePipelineSync 投递内置流水线构建机同步任务；投递失败仅记录错误日志，
// 共享内置流水线由后续构建下发兜底对齐，触发专用流水线在下次 Ensure 时对齐
func (h *Handler) enqueueBuildNodePipelineSync(ctx context.Context, workspaceID string) {
	if err := bkcibuildnodesync.Enqueue(ctx, bkcibuildnodesync.Args{WorkspaceID: workspaceID}); err != nil {
		log.Errorf(ctx, "enqueue build node pipeline sync task failed: %v", err)
	}
}

// canEditWorkspace 当前用户能否修改构建机关联（与写接口一样以 edit_workspace 为准，只授予空间管理员）。
// 只用于前端决定是否展示操作按钮，鉴权失败按无权限处理，写接口仍会再次校验
func (h *Handler) canEditWorkspace(ctx context.Context, workspaceID string) bool {
	return perm.NewManager().HasEditWorkspacePerm(ctx, workspaceID) == nil
}

// buildNodeRules 把构建机关联的业务错误映射为接口错误，其他错误由错误出口按内部错误处理。
var buildNodeRules = bkerrs.Rules(
	bkerrs.WhenIs(bkciproject.ErrProjectNotFound, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("bkci project of the workspace is not initialized")),
	bkerrs.WhenIs(bkciproject.ErrBuildNodeNotFound, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("build node not found in the bkci project")),
	bkerrs.WhenIs(bkciproject.ErrBuildNodeOffline, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("build node agent is offline")),
	bkerrs.WhenIs(bkciproject.ErrBuildNodeOSUnsupported, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("only Linux build nodes are supported")),
	bkerrs.WhenIs(bkciproject.ErrBuildNodeNoUsePerm, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("no permission to use the build node in bkci")),
)
