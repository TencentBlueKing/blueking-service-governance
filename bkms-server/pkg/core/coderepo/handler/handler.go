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

// Package handler 代码库接口的 Gin 视图逻辑
package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/apierrs"
	slz "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/sourcectl"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
)

// Handler 代码库接口的 Gin handler
type Handler struct {
	registry *storereg.Registry
}

// New 创建代码库 Handler
func New(registry *storereg.Registry) *Handler {
	return &Handler{registry: registry}
}

// TestConnectivity 测试代码库连通性
//
//	@ID				TestCodeRepositoryConnectivity
//	@Summary		测试代码库连通性
//	@Description	校验能否访问仓库，不保存代码库；仅支持 bare_git 代码源
//	@Tags			code-repositories
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string						true	"工作空间 ID"
//	@Param			body		body		slz.ConnectivityTestInput	true	"代码库配置"
//	@Success		200			{object}	slz.EmptyOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/code-repositories/connectivity-test [post]
func (h *Handler) TestConnectivity(c *gin.Context) {
	var uriInput slz.WorkspaceURIInput
	var input slz.ConnectivityTestInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if _, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	controller, err := h.draftRepoController(c, input.RepositoryInput, uriInput.WorkspaceID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, apierrs.Rules)
		return
	}
	if err = controller.Touch(ctx); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "test repository connectivity"), apierrs.Rules)
		return
	}
	ginutils.OK(c, slz.EmptyOutput{})
}

// ListRefs 查询未保存代码库的分支或 Tag
//
//	@ID				ListCodeRepositoryRefs
//	@Summary		查询代码库分支或 Tag
//	@Description	查询未保存代码库的分支或 Tag，仅支持 bare_git 代码源；已保存的使用 bkci-repositories/branches、tags
//	@Tags			code-repositories
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string				true	"工作空间 ID"
//	@Param			body		body		slz.ListRefsInput	true	"代码库配置与查询条件"
//	@Success		200			{object}	slz.ListRefsOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/code-repositories/refs [post]
func (h *Handler) ListRefs(c *gin.Context) {
	var uriInput slz.WorkspaceURIInput
	var input slz.ListRefsInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if _, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	controller, err := h.draftRepoController(c, input.RepositoryInput, uriInput.WorkspaceID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, apierrs.Rules)
		return
	}
	refs, err := controller.ListRefs(ctx, input.ToQuery())
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list repository refs"), apierrs.Rules)
		return
	}
	ginutils.OK(c, slz.NewListRefsOutput(refs))
}

// List 列出工作空间已登记的代码库
//
//	@ID				ListCodeRepositories
//	@Summary		列出已登记的代码库
//	@Description	返回工作空间已登记的代码库及其蓝盾登记信息，不返回密码
//	@Tags			code-repositories
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string							true	"工作空间 ID"
//	@Param			keyword		query		string							false	"别名或地址关键字，忽略大小写"
//	@Param			page		query		int								true	"页码，最小为 1"
//	@Param			pageSize	query		int								true	"每页数量，可选值: 5, 10, 20, 50, 100"
//	@Success		200			{object}	slz.ListCodeRepositoriesOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/code-repositories [get]
func (h *Handler) List(c *gin.Context) {
	var uriInput slz.WorkspaceURIInput
	var queryInput slz.ListCodeRepositoriesInput
	if err := ginutils.BindURIQuery(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	if _, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	result, err := coderepo.List(ctx, h.registry.DB, queryInput.ToSpec(uriInput.WorkspaceID))
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list code repositories"))
		return
	}
	ginutils.OK(c, slz.NewListCodeRepositoriesOutput(result))
}

// ListSourceProviders 列出已启用的代码源
//
//	@ID				ListSourceProviders
//	@Summary		列出已启用的代码源
//	@Description	返回平台已启用的代码源，按配置中的顺序
//	@Tags			code-repositories
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Success		200	{object}	slz.ListSourceProvidersOutput
//	@Failure		400	{object}	bkerrs.GinErrorOutput
//	@Router			/code-repositories/source-providers [get]
func (h *Handler) ListSourceProviders(c *gin.Context) {
	ginutils.OK(c, slz.NewListSourceProvidersOutput(sourcectl.Providers()))
}

// draftRepoController 按请求中尚未保存的代码库配置创建 RepoController，调用方用 apierrs.Rules 转换返回的错误
func (h *Handler) draftRepoController(
	c *gin.Context, input slz.RepositoryInput, workspaceID string,
) (sourcectl.RepoController, error) {
	controller, err := coderepo.DraftRepoController(c.Request.Context(), h.registry.DB, input.ToSpec(workspaceID))
	if err != nil {
		return nil, errors.Wrap(err, "create repo controller")
	}
	return controller, nil
}
