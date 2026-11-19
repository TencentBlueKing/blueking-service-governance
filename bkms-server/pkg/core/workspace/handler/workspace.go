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

// Package handler contains Gin handlers for workspace APIs.
package handler

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"golang.org/x/sync/errgroup"

	bcsmanager "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bcs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkci"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/cmdb"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/apierrs"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/serializer"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	helmdeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/helm"
	deploystatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/status"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkcc"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/taskq"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor"
	platmgtadmin "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/platmgt/admin"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	workspacetask "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/taskqtask/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	bkmsreg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/registry"
)

// workspaceOverviewMaxConcurrency 限制空间总览并行拉应用与部署状态的 goroutine 数。
// 查询参数 limit 只有下限，调用方传入过大时不能按空间数无上限开协程。
const workspaceOverviewMaxConcurrency = 8

// Handler handles Gin workspace API requests.
type Handler struct {
	registry *storereg.Registry
}

// New creates a Handler.
func New(registry *storereg.Registry) *Handler {
	return &Handler{registry: registry}
}

func (h *Handler) workspaces() *workspace.WorkspaceStore {
	return store.Of(h.registry.DB, workspace.Meta)
}

func (h *Handler) components() *workspace.WorkspaceCompsStore {
	return store.Of(h.registry.DB, workspace.ComponentMeta)
}

// GetUserStatistics 获取用户统计信息。
//
//	@ID				GetUserStatistics
//	@Summary		获取用户统计信息
//	@Tags			workspace
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Success		200	{object}	serializer.GetUserStatisticsOutput
//	@Failure		400	{object}	bkerrs.GinErrorOutput
//	@Router			/user-statistics [get]
func (h *Handler) GetUserStatistics(c *gin.Context) {
	ctx := c.Request.Context()

	var totalAppCount, totalEnvCount int64

	// 获取所有工作空间列表
	workspaces, err := h.workspaces().List(ctx)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list workspaces"))
		return
	}
	// 如果没有工作空间，则返回空统计数据，避免请求权限管理器
	if len(workspaces) == 0 {
		ginutils.OK(c, serializer.GetUserStatisticsOutput{
			Data: &serializer.UserStatisticsOutputObj{},
		})
		return
	}

	// 转换成 ID 列表并做权限检查
	workspaceIDs := lo.Map(workspaces, func(w workspace.Workspace, _ int) string { return w.ID })
	hasPermWorkspaceIDs, err := perm.NewManager().FilterViewableWorkspaces(ctx, workspaceIDs)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "filter viewable workspaces"))
		return
	}

	allowedWorkspaceIDs := lo.FilterMap(workspaces, func(ws workspace.Workspace, _ int) (string, bool) {
		return ws.ID, hasPermWorkspaceIDs.Has(ws.ID)
	})
	if len(allowedWorkspaceIDs) == 0 {
		ginutils.OK(c, serializer.GetUserStatisticsOutput{
			Data: &serializer.UserStatisticsOutputObj{},
		})
		return
	}

	var (
		appCounts map[string]int
		envCounts map[string]int
	)
	g, gCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var countErr error
		appCounts, countErr = bkmsapp.CountByWorkspaceIDs(gCtx, h.registry.DB, allowedWorkspaceIDs)
		return countErr
	})
	g.Go(func() error {
		var countErr error
		envCounts, countErr = envmodel.CountByWorkspaceIDs(gCtx, h.registry.DB, allowedWorkspaceIDs)
		return countErr
	})
	if err = g.Wait(); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "count apps and environments by workspace"))
		return
	}

	statistics := make([]*serializer.UserWorkspaceStatisticsOutputObj, 0, len(allowedWorkspaceIDs))
	for _, workspaceID := range allowedWorkspaceIDs {
		appCount := int64(appCounts[workspaceID])
		envCount := int64(envCounts[workspaceID])
		totalAppCount += appCount
		totalEnvCount += envCount
		statistics = append(statistics, &serializer.UserWorkspaceStatisticsOutputObj{
			WorkspaceID: workspaceID,
			AppCount:    appCount,
			EnvCount:    envCount,
		})
	}
	ginutils.OK(c, serializer.GetUserStatisticsOutput{
		Data: &serializer.UserStatisticsOutputObj{
			WorkspaceCount:      int64(len(statistics)),
			AppCount:            totalAppCount,
			EnvCount:            totalEnvCount,
			WorkspaceStatistics: statistics,
		},
	})
}

// ListWorkspaceRoleMemberGroups 获取工作空间下角色成员组列表。
//
//	@ID				ListWorkspaceRoleMemberGroups
//	@Summary		获取工作空间下角色成员组列表
//	@Tags			workspace
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Success		200			{object}	serializer.ListWorkspaceRoleMemberGroupsOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/role-member-groups [get]
func (h *Handler) ListWorkspaceRoleMemberGroups(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	ws, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	client := perm.NewManager()
	var groups []*serializer.RoleMemberGroupOutputObj
	// 获取角色列表
	roles, err := client.ListRoles(ctx, ws.ID)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "list workspace roles"))
		return
	}
	for _, r := range roles {
		// 获取指定角色下的成员
		members, lErr := client.ListRoleMembers(ctx, r.ID)
		if lErr != nil {
			bkerrs.AbortInternal(c, errors.Wrap(lErr, "list workspace role members"))
			return
		}
		groups = append(groups, &serializer.RoleMemberGroupOutputObj{
			RoleID:      r.ID,
			RoleName:    r.Name,
			RoleCode:    r.RoleCode,
			UserGroupID: int64(r.UserGroupID),
			Members:     members,
		})
	}

	ginutils.OK(c, serializer.ListWorkspaceRoleMemberGroupsOutput{Data: groups})
}

// GetWorkspace 获取指定工作空间。
//
//	@ID				GetWorkspace
//	@Summary		获取指定工作空间的详细信息，包括基本信息、镜像仓库、蓝鲸关联系统信息等
//	@Description	[bkms-cli 使用] 避免破坏性修改
//	@Tags			workspace
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Success		200			{object}	serializer.GetWorkspaceOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID} [get]
func (h *Handler) GetWorkspace(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	ws, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	imageRegistry, err := store.Of(h.registry.DB, bkmsreg.ImageRegistryMeta).Get(
		ctx, bkmsreg.ByWorkspaceAndType(ws.ID, ws.ImageRegistryType),
	)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get workspace image registry"))
		return
	}

	ginutils.OK(c, serializer.GetWorkspaceOutput{
		Data: new(serializer.WorkspaceDetailOutputObj).FromModel(*ws, imageRegistry, h.canEditWorkspace(ctx, ws.ID)),
	})
}

// GetWorkspaceImageRegistryCredential 获取工作空间镜像仓库凭据。
//
//	@ID			GetWorkspaceImageRegistryCredential
//	@Summary	获取工作空间镜像仓库凭据（含密码），需要空间编辑权限
//	@Tags		workspace
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Success	200			{object}	serializer.GetWorkspaceImageRegistryCredentialOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/image-registry/credential [get]
func (h *Handler) GetWorkspaceImageRegistryCredential(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	ws, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	imageRegistry, err := store.Of(h.registry.DB, bkmsreg.ImageRegistryMeta).Get(
		ctx, bkmsreg.ByWorkspaceAndType(ws.ID, ws.ImageRegistryType),
	)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrapf(err, "get image registry of workspace %s", ws.ID))
		return
	}

	// 记录谁获取了凭据，记录内容不能包含密码
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeViewSecret,
		audit.ResourceTypeWorkspace,
		ws.ID,
		audit.WithAttribute(audit.AttributeImageRegistry),
		audit.WithWorkspaceID(ws.ID),
	)

	ginutils.OK(c, serializer.GetWorkspaceImageRegistryCredentialOutput{
		Data: &serializer.ImageRegistryCredentialOutputObj{
			Registry: imageRegistry.Registry,
			Username: imageRegistry.Username,
			Password: imageRegistry.Password,
		},
	})
}

// ListWorkspaces 获取工作空间列表。
//
//	@ID				ListWorkspaces
//	@Summary		获取工作空间列表
//	@Description	[bkms-cli 使用] 避免破坏性修改
//	@Tags			workspace
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			keyword	query		string	false	"搜索关键词"
//	@Success		200		{object}	serializer.ListWorkspacesOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces [get]
func (h *Handler) ListWorkspaces(c *gin.Context) {
	var queryInput serializer.ListWorkspacesQueryInput
	if err := ginutils.BindQuery(c, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()

	// 从数据库获取工作空间列表（支持关键字搜索）
	workspaces, err := h.workspaces().List(
		ctx, workspace.KeywordMatches(lo.FromPtr(queryInput.Keyword)),
	)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list workspaces"))
		return
	}

	// 没有 workspace 时避免请求权限管理器mgr
	if len(workspaces) == 0 {
		ginutils.OK(c, serializer.ListWorkspacesOutput{Data: []*serializer.WorkspaceInfoOutputObj{}})
		return
	}

	workspaceIDs := lo.Map(workspaces, func(ws workspace.Workspace, _ int) string {
		return ws.ID
	})

	allowedWorkspaceSet, err := perm.NewManager().FilterViewableWorkspaces(ctx, workspaceIDs)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "filter viewable workspaces"))
		return
	}

	// 转换为响应对象
	outputList := make([]*serializer.WorkspaceInfoOutputObj, 0, len(workspaces))
	for i := range workspaces {
		// 过滤掉用户没有权限的工作空间
		if !allowedWorkspaceSet.Has(workspaces[i].ID) {
			continue
		}
		outputList = append(outputList, new(serializer.WorkspaceInfoOutputObj).FromModel(workspaces[i]))
	}

	ginutils.OK(c, serializer.ListWorkspacesOutput{Data: outputList})
}

// ListWorkspacesOverview 获取工作空间概览列表（含应用信息，按最近操作时间排序）。
//
//	@ID				ListWorkspacesOverview
//	@Summary		获取工作空间概览列表
//	@Description	含应用信息，按最近操作时间排序
//	@Tags			workspace
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			limit	query		int		true	"返回的工作空间数量上限"
//	@Success		200		{object}	serializer.ListWorkspacesOverviewOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces-overview [get]
func (h *Handler) ListWorkspacesOverview(c *gin.Context) {
	var queryInput serializer.ListWorkspacesOverviewQueryInput
	if err := ginutils.BindQuery(c, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	username := auth.MustGetUser(ctx).ID

	// 查询所有 workspace 并按当前用户操作时间排序
	workspaces, err := workspace.ListSortByOpTime(ctx, h.registry.DB, username)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list workspaces sorted by user operation time"))
		return
	}
	if len(workspaces) == 0 {
		ginutils.OK(c, serializer.ListWorkspacesOverviewOutput{Data: []*serializer.WorkspaceWithAppsOutputObj{}})
		return
	}

	// 权限过滤
	workspaceIDs := lo.Map(workspaces, func(ws workspace.WorkspaceWithOpTime, _ int) string { return ws.ID })
	allowedWorkspaceSet, err := perm.NewManager().FilterViewableWorkspaces(ctx, workspaceIDs)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "filter viewable workspaces"))
		return
	}

	outputList := make([]*serializer.WorkspaceWithAppsOutputObj, 0, len(workspaces))
	for i := range workspaces {
		if !allowedWorkspaceSet.Has(workspaces[i].ID) {
			continue
		}
		ws := &workspaces[i]
		obj := &serializer.WorkspaceWithAppsOutputObj{
			ID:          ws.ID,
			DisplayName: ws.DisplayName,
			Description: ws.Description,
			State:       string(ws.State),
			Creator:     ws.Creator,
			CreatedAt:   ws.CreatedAt,
			Updater:     ws.Updater,
			UpdatedAt:   ws.UpdatedAt,
		}
		if !ws.LastOperatedAt.IsZero() {
			t := ws.LastOperatedAt
			obj.LastOperatedAt = &t
		}
		outputList = append(outputList, obj)
	}

	// 截取前 limit 个工作空间
	limit := int(queryInput.Limit)
	if limit > len(outputList) {
		limit = len(outputList)
	}
	outputList = outputList[:limit]

	// 构造部署状态查询服务
	deployStatusService := deploystatus.NewDeployStatusService(h.registry.DB)

	// 各空间互不依赖，并行拉应用与部署状态，但限制并发以免 limit 过大打满连接。
	permMgr := perm.NewManager()
	g, gCtx := errgroup.WithContext(ctx)
	g.SetLimit(workspaceOverviewMaxConcurrency)
	for idx := range outputList {
		wsObj := outputList[idx]
		g.Go(func() error {
			h.loadWorkspaceOverviewApps(gCtx, wsObj, username, deployStatusService, permMgr)
			return nil
		})
	}
	_ = g.Wait()

	ginutils.OK(c, serializer.ListWorkspacesOverviewOutput{Data: outputList})
}

// loadWorkspaceOverviewApps 填充单个工作空间的应用列表与部署状态。
// 查询失败时保持 Apps 为空，与原先串行循环中 continue 的行为一致，避免单个空间拖垮整页。
func (h *Handler) loadWorkspaceOverviewApps(
	ctx context.Context,
	wsObj *serializer.WorkspaceWithAppsOutputObj,
	username string,
	deployStatusService *deploystatus.DeployStatusService,
	permMgr perm.Manager,
) {
	appDetails, err := bkmsapp.ListSortByOpTime(ctx, h.registry.DB, wsObj.ID, username)
	if err != nil {
		log.WarnAttrs(ctx, "list workspace apps failed, keep apps empty",
			slog.String("workspace_id", wsObj.ID),
			slog.String("username", username),
			slog.String("err", err.Error()),
		)
		return
	}

	appIDs := lo.Map(appDetails, func(a bkmsapp.AppWithDetails, _ int) string { return a.ID })
	hasPermApps, err := permMgr.FilterViewableApps(ctx, wsObj.ID, appIDs)
	if err != nil {
		log.WarnAttrs(ctx, "filter viewable apps failed, keep apps empty",
			slog.String("workspace_id", wsObj.ID),
			slog.String("username", username),
			slog.String("err", err.Error()),
		)
		return
	}

	filteredAppDetails := lo.Filter(appDetails, func(a bkmsapp.AppWithDetails, _ int) bool {
		return hasPermApps.Has(a.ID)
	})

	deployStatusMap, err := deployStatusService.ListForAppsInWorkspace(
		ctx, wsObj.ID,
		lo.Map(
			filteredAppDetails,
			func(a bkmsapp.AppWithDetails, _ int) *bkmsapp.Application { return a.Application },
		),
	)
	if err != nil {
		log.WarnAttrs(ctx, "list app deploy status failed, keep apps empty",
			slog.String("workspace_id", wsObj.ID),
			slog.String("username", username),
			slog.String("err", err.Error()),
		)
		return
	}

	appList := make([]*serializer.AppInfoOutputObj, 0, len(filteredAppDetails))
	for _, ad := range filteredAppDetails {
		appInfo := &serializer.AppInfoOutputObj{
			ID:          ad.ID,
			WorkspaceID: ad.WorkspaceID,
			Name:        ad.Name,
			Type:        ad.Type,
			DisplayName: ad.DisplayName,
			Creator:     ad.Creator,
			Language:    ad.DisplayLanguage(),
			Framework:   ad.DisplayFramework(),
			DeployedEnvs: lo.Map(deployStatusMap[ad.ID], func(
				row deploystatus.AppDeployStatus, _ int,
			) *serializer.AppDeployedEnvOutputObj {
				return &serializer.AppDeployedEnvOutputObj{
					ID:              row.EnvID,
					Name:            row.EnvName,
					DisplayName:     row.EnvDisplayName,
					Type:            row.EnvType,
					Kind:            row.EnvKind,
					TrafficLaneName: row.TrafficLaneName,
					DeployStatus:    row.DeployStatus,
					ImageTag:        row.ImageTag,
				}
			}),
		}
		if !ad.LastOperatedAt.IsZero() {
			t := ad.LastOperatedAt
			appInfo.LastOperatedAt = &t
		}
		appList = append(appList, appInfo)
	}
	wsObj.Apps = appList
}

// CreateWorkspace 创建工作空间。
//
//	@ID				CreateWorkspace
//	@Summary		创建工作空间
//	@Description	1. 级联创建/绑定蓝盾、BCS、镜像仓库、监控、日志等\n2. 初始化用户权限\n3. 写入 DB workspace\n4. 创建默认环境
//	@Tags			workspace
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			body	body		serializer.CreateWorkspaceInput	true	"创建工作空间请求"
//	@Success		200		{object}	serializer.CreateWorkspaceOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces [post]
func (h *Handler) CreateWorkspace(c *gin.Context) {
	var input serializer.CreateWorkspaceInput
	if err := ginutils.BindJSON(c, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()

	if input.BkCCBizID <= 0 && input.BkCIProjectID == "" {
		// bkccID 与 bkCIProjectID 不能同时为空
		bkerrs.AbortWithErr(
			c,
			bkerrs.New(
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("bkCCBizID and bkCIProjectID cannot both be empty"),
			),
		)
		return
	}
	if input.BkCCBizID > 0 && input.BkCIProjectID != "" {
		// 新建容器项目时传 bkCCBizID，绑定已有容器项目时传 bkCIProjectID，两者不能同时传入
		bkerrs.AbortWithErr(
			c,
			bkerrs.New(
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("bkCCBizID and bkCIProjectID cannot both be provided"),
			),
		)
		return
	}

	// 必须在创建外部资源与授予空间管理员之前完成鉴权
	if err := h.validateWorkspaceCreatable(ctx); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 先确认 ID 可用：EnsureBkSystems 与 InitWorkspaceUser 会按 ID 创建/复用外部资源和权限，
	// 等到写库撞唯一索引时副作用已经落到已存在的工作空间上
	if err := workspace.EnsureIDAvailable(ctx, h.workspaces(), input.ID); err != nil {
		bkerrs.AbortWithErr(
			c,
			errors.Wrapf(err, "check workspace ID %s", input.ID),
			bkerrs.WhenIs(
				workspace.ErrWorkspaceAlreadyExists,
				bkerrs.ErrCodeAlreadyExists,
				i18n.Msg("workspace %s already exists"),
				input.ID,
			),
		)
		return
	}

	bkSystem, err := workspace.EnsureBkSystems(
		ctx,
		h.registry.DB,
		input.ID,
		input.DisplayName,
		input.BkCIProjectID,
		input.BkCCBizID,
	)
	if err != nil {
		code := ClassifyEnsureBkSystemsErr(err)
		switch code {
		case bkerrs.ErrCodeInvalidRequest:
			bkerrs.AbortWithErr(
				c,
				bkerrs.Wrap(err, code, i18n.Msg("invalid BlueKing system configuration")),
			)
		case bkerrs.ErrCodeAlreadyExists:
			bkerrs.AbortWithErr(
				c,
				bkerrs.Wrap(err, code, i18n.Msg("a required BlueKing system resource already exists")),
			)
		default:
			bkerrs.AbortInternal(c, errors.Wrap(err, "ensure BlueKing systems"))
		}
		return
	}

	// 如果用户未指定镜像仓库, 则类型就是使用内置镜像仓库
	imageRegistryType := bkmsreg.ImageRegistryTypeBuiltin
	if reg := input.ImageRegistry; reg != nil {
		if err = workspace.CreateExternalImageRegistry(
			ctx,
			input.ID,
			bkSystem.BkCIProjectID,
			h.registry.DB,
			reg.Registry,
			reg.Username,
			reg.Password,
		); err != nil {
			bkerrs.AbortInternal(c, errors.Wrap(err, "ensure workspace image registry"))
			return
		}
		imageRegistryType = bkmsreg.ImageRegistryTypeExternal
	}

	// 初始化工作空间管理员用户
	managers := lo.Uniq(append(input.Managers, auth.MustGetUser(ctx).ID))
	if err = workspace.InitWorkspaceUser(ctx, input.ID, input.DisplayName, managers, *bkSystem); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "initialize workspace users"))
		return
	}

	// 构建工作空间对象
	ws := &workspace.Workspace{
		ID:                input.ID,
		DisplayName:       input.DisplayName,
		Description:       input.Description,
		ImageRegistryType: imageRegistryType,
		// 默认不启用工作空间，需由异步任务检查到相关依赖初始化完成后再启用
		State:     workspace.StateProcessing,
		BkSystems: *bkSystem,
		Creator:   auth.MustGetUser(ctx).ID,
	}
	if err = workspace.Create(ctx, h.workspaces(), ws); err != nil {
		bkerrs.AbortWithErr(
			c,
			errors.Wrap(err, "create workspace in database"),
			bkerrs.WhenIs(
				workspace.ErrWorkspaceConflict,
				bkerrs.ErrCodeAlreadyExists,
				i18n.Msg("workspace ID or BCS project is already in use"),
			),
		)
		return
	}

	// 创建工作空间默认环境（production, development, test 等）
	imageRegistry, err := workspace.GetWorkspaceImageRegistry(ctx, h.registry.DB, ws.ID)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get workspace image registry"))
		return
	}
	envSvc := bkmsenv.NewEnvService(h.registry.DB)
	defaultEnvs := workspace.BuildDefaultEnvs(auth.MustGetUser(ctx).ID, ws.ID, bkSystem.BkBCSProjectCode)
	for _, env := range defaultEnvs {
		if envErr := envSvc.Create(ctx, &env); envErr != nil {
			// 默认环境由系统生成，重名属于内部错误，不能按 store 类别返回 409
			bkerrs.AbortWithErr(c,
				bkerrs.Wrapf(envErr, bkerrs.ErrCodeInternalServerError, "create default env %s", env.Name),
				envapierrs.NamespaceOccupied,
			)
			return
		}
	}

	// 异步轮询对应的监控项目状态
	if err = taskq.Enqueue(ctx, workspacetask.Initialization.NewTask(workspacetask.InitializationArgs{
		WorkspaceID: ws.ID,
	})); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "enqueue workspace initialization task"))
		return
	}

	// 添加操作审计
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeCreate,
		audit.ResourceTypeWorkspace,
		ws.ID,
		audit.WithDataAfter(ws),
		audit.WithWorkspaceID(ws.ID),
	)

	ginutils.JSON(c, http.StatusOK, serializer.CreateWorkspaceOutput{
		Data: new(serializer.WorkspaceDetailOutputObj).FromModel(*ws, imageRegistry, h.canEditWorkspace(ctx, ws.ID)),
	})
}

// UpdateWorkspaceInfo 更新工作空间信息。
//
//	@ID				UpdateWorkspaceInfo
//	@Summary		更新工作空间信息
//	@Tags			workspace
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string								true	"工作空间 ID"
//	@Param			body		body		serializer.UpdateWorkspaceInfoInput	true	"更新工作空间信息请求"
//	@Success		200			{object}	serializer.EmptyOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/info [put]
func (h *Handler) UpdateWorkspaceInfo(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	var input serializer.UpdateWorkspaceInfoInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	ws, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	oldWs := *ws
	// 更新字段
	ws.DisplayName = input.DisplayName
	ws.Description = input.Description
	ws.Updater = auth.MustGetUser(ctx).ID

	// 保存更新
	if err = workspace.Update(ctx, h.workspaces(), ws); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "update workspace in database"))
		return
	}

	// 添加操作审计
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeUpdate,
		audit.ResourceTypeWorkspace,
		ws.ID,
		audit.WithDataBefore(oldWs),
		audit.WithDataAfter(ws),
		audit.WithWorkspaceID(ws.ID),
	)

	ginutils.OK(c, serializer.EmptyOutput{})
}

// AddWorkspaceUser 授予用户工作空间下角色身份。
//
//	@ID				AddWorkspaceUser
//	@Summary		授予用户工作空间下角色身份
//	@Tags			workspace
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string							true	"工作空间 ID"
//	@Param			roleCode	path		string							true	"角色 Code"
//	@Param			body		body		serializer.AddWorkspaceUserInput	true	"添加用户请求"
//	@Success		200			{object}	serializer.EmptyOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/roles/{roleCode}/users [post]
func (h *Handler) AddWorkspaceUser(c *gin.Context) {
	var uriInput serializer.WorkspaceRoleURIInput
	var input serializer.AddWorkspaceUserInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	ws, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	permMgr := perm.NewManager()

	role, err := permMgr.GetRole(ctx, ws.ID, uriInput.RoleCode)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get workspace role"))
		return
	}

	if err = permMgr.AddRoleForUsers(ctx, role.ID, input.UserIDs); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "add workspace role for users"))
		return
	}

	// 对于 admin/sre 角色的新增，交由 UserGroupService 基于 workspace 统一处理
	if uriInput.RoleCode == perm.RoleCodeAdmin || uriInput.RoleCode == perm.RoleCodeSre {
		go bkmonitor.NewUserGroupService(h.registry.DB).SyncMembersForWorkspace(
			ctx, ws, auth.MustGetUser(ctx).ID,
		)
	}

	// 添加操作审计
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeCreate,
		audit.ResourceTypeWorkspace,
		ws.ID,
		audit.WithAttribute(audit.AttributeUserRole),
		audit.WithDataAfter(map[string]interface{}{
			"workspaceID": ws.ID,
			"roleCode":    uriInput.RoleCode,
			"userIDs":     input.UserIDs,
		}),
		audit.WithWorkspaceID(ws.ID),
	)

	ginutils.OK(c, serializer.EmptyOutput{})
}

// RemoveWorkspaceUser 移除用户工作空间下角色身份。
//
//	@ID				RemoveWorkspaceUser
//	@Summary		移除用户工作空间下角色身份
//	@Tags			workspace
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Param			userID		path		string	true	"用户 ID"
//	@Success		200			{object}	serializer.EmptyOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/users/{userID} [delete]
func (h *Handler) RemoveWorkspaceUser(c *gin.Context) {
	var uriInput serializer.WorkspaceUserURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	ws, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	userRoleCode := ""
	permMgr := perm.NewManager()

	// 遍历所有角色, 如果用户有对应角色身份, 则删除用户在该角色下的身份
	for _, roleCode := range perm.RoleCodes() {
		role, err := permMgr.GetRole(ctx, ws.ID, roleCode)
		if err != nil {
			bkerrs.AbortInternal(c, errors.Wrap(err, "get workspace role"))
			return
		}

		members, err := permMgr.ListRoleMembers(ctx, role.ID)
		if err != nil {
			bkerrs.AbortInternal(c, errors.Wrap(err, "list workspace role members"))
			return
		}
		if !lo.Contains(members, uriInput.UserID) {
			continue
		}

		if err := permMgr.DeleteRoleForUsers(ctx, role.ID, []string{uriInput.UserID}); err != nil {
			bkerrs.AbortInternal(c, errors.Wrap(err, "delete workspace role for users"))
			return
		}
		userRoleCode = roleCode
	}

	// 从各环境的蓝鲸监控告警组中移除该用户（仅处理 type=user）
	if userRoleCode == perm.RoleCodeAdmin || userRoleCode == perm.RoleCodeSre {
		go bkmonitor.NewUserGroupService(h.registry.DB).RemoveMemberForWorkspace(
			ctx, ws, uriInput.UserID, auth.MustGetUser(ctx).ID,
		)
	}

	// 添加操作审计
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeDelete,
		audit.ResourceTypeWorkspace,
		ws.ID,
		audit.WithAttribute(audit.AttributeUserRole),
		audit.WithDataBefore(map[string]interface{}{
			"workspaceID": ws.ID,
			"userID":      uriInput.UserID,
		}),
		audit.WithWorkspaceID(ws.ID),
	)

	ginutils.OK(c, serializer.EmptyOutput{})
}

// SetWorkspaceState 设置工作空间状态。
//
// 停用空间时可一并停用 linkedProjects 指定的关联项目：空间照常停用，单个项目停用失败不影响空间。
// 从停用恢复启用时，已停用的关联项目会全部一并启用，任一项目启用失败则空间保持停用并返回错误，
// 错误 details 中每条对应一个启用失败的项目。
//
//	@ID				SetWorkspaceState
//	@Summary		设置工作空间状态
//	@Tags			workspace
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string							true	"工作空间 ID"
//	@Param			body		body		serializer.SetWorkspaceStateInput	true	"设置工作空间状态请求"
//	@Success		200			{object}	serializer.SetWorkspaceStateOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/state [patch]
func (h *Handler) SetWorkspaceState(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	var input serializer.SetWorkspaceStateInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ws, release, err := h.lockWorkspaceState(ctx, uriInput.WorkspaceID)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	defer release()
	rawWs := *ws

	var results []workspace.LinkedProjectResult
	if workspace.State(input.State) == workspace.StateDisabled {
		results, err = h.disableWorkspace(ctx, ws, serializer.ToLinkedProjectSystems(input.LinkedProjects))
	} else {
		results, err = h.enableWorkspace(ctx, ws)
	}
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 添加操作审计
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeUpdate,
		audit.ResourceTypeWorkspace,
		ws.ID,
		audit.WithDataBefore(rawWs),
		audit.WithDataAfter(ws),
		audit.WithExtras(map[string]any{"linkedProjects": results}),
		audit.WithWorkspaceID(ws.ID),
	)

	ginutils.OK(c, serializer.SetWorkspaceStateOutput{Data: &serializer.SetWorkspaceStateOutputObj{
		State:          string(ws.State),
		LinkedProjects: serializer.NewLinkedProjectResultOutputObjs(results),
	}})
}

// disableWorkspace 停用工作空间，再停用指定的关联项目。返回的 error 为 bkerrs 错误。
//
// 关联项目在空间停用前校验，校验不通过时空间保持原状
func (h *Handler) disableWorkspace(
	ctx context.Context, ws *workspace.Workspace, systems []workspace.LinkedSystem,
) ([]workspace.LinkedProjectResult, error) {
	// 停用工作空间时，检查是否存在活跃的部署
	hasActive, err := h.hasActiveDeploymentsInWorkspace(ctx, ws.ID)
	if err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "check active deployments")
	}
	if hasActive {
		return nil, bkerrs.New(bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("workspace has active deployments, please remove them first"))
	}

	var targets []workspace.LinkedProject
	if len(systems) > 0 {
		projects := workspace.ListLinkedProjects(ctx, ws)
		if targets, err = workspace.SelectLinkedProjectsToDisable(projects, systems); err != nil {
			return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInvalidRequest, "select linked projects to disable")
		}
	}

	ws.State = workspace.StateDisabled
	ws.Updater = auth.MustGetUser(ctx).ID
	if err = workspace.Update(ctx, h.workspaces(), ws); err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "update workspace in DB")
	}
	return workspace.SetLinkedProjectsEnabled(ctx, targets, false), nil
}

// enableWorkspace 启用工作空间。返回的 error 为 bkerrs 错误。
//
// 空间依赖关联项目，从停用恢复时先启用全部已停用的关联项目，任一项目启用失败则空间保持停用
func (h *Handler) enableWorkspace(
	ctx context.Context, ws *workspace.Workspace,
) ([]workspace.LinkedProjectResult, error) {
	var results []workspace.LinkedProjectResult
	if ws.State == workspace.StateDisabled {
		targets := workspace.SelectLinkedProjectsToEnable(workspace.ListLinkedProjects(ctx, ws))
		results = workspace.SetLinkedProjectsEnabled(ctx, targets, true)
		failed := lo.Reject(results, func(r workspace.LinkedProjectResult, _ int) bool { return r.Success })
		if len(failed) > 0 {
			return nil, newLinkedProjectsEnableFailedErr(failed)
		}
	}

	ws.State = workspace.StateReady
	ws.Updater = auth.MustGetUser(ctx).ID
	if err := workspace.Update(ctx, h.workspaces(), ws); err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "update workspace in DB")
	}
	return results, nil
}

// lockWorkspaceState 获取工作空间启停锁，并在持锁后重新读取空间。返回的 error 为 bkerrs 错误。
//
// 加锁前读到的空间可能已被并发请求修改，持锁后的判断须基于重新读取的空间
func (h *Handler) lockWorkspaceState(
	ctx context.Context, workspaceID string,
) (ws *workspace.Workspace, release func(), err error) {
	stateLock, err := workspace.NewStateLock(ctx, workspaceID)
	if err != nil {
		return nil, nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "build workspace state lock")
	}
	if !stateLock.Acquire(ctx) {
		return nil, nil, bkerrs.New(bkerrs.ErrCodeAborted,
			"workspace state is being changed by another request, please retry later")
	}
	// 请求取消后仍须释放锁，否则锁会残留到超时
	release = func() { stateLock.Release(context.WithoutCancel(ctx)) }

	if ws, err = h.workspaces().Get(ctx, workspace.ByWorkspaceID(workspaceID)); err != nil {
		release()
		return nil, nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "get workspace")
	}
	return ws, release, nil
}

// ListWorkspaceLinkedProjects 获取工作空间的关联项目。
//
// 按蓝盾、监控、容器排序，未关联的平台不返回。查询平台失败时项目状态为 Unknown
//
//	@ID				ListWorkspaceLinkedProjects
//	@Summary		获取工作空间的关联项目
//	@Tags			workspace
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Success		200			{object}	serializer.ListWorkspaceLinkedProjectsOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/linked-projects [get]
func (h *Handler) ListWorkspaceLinkedProjects(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	ws, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ginutils.OK(c, serializer.ListWorkspaceLinkedProjectsOutput{
		Data: serializer.NewLinkedProjectOutputObjs(workspace.ListLinkedProjects(ctx, ws)),
	})
}

// DisableWorkspaceLinkedProjects 停用已停用工作空间的关联项目（补停）。
//
// 单个项目停用失败不影响其他项目，结果中返回每个项目的停用结果
//
//	@ID				DisableWorkspaceLinkedProjects
//	@Summary		停用已停用工作空间的关联项目
//	@Tags			workspace
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string										true	"工作空间 ID"
//	@Param			body		body		serializer.DisableWorkspaceLinkedProjectsInput	true	"停用关联项目请求"
//	@Success		200			{object}	serializer.DisableWorkspaceLinkedProjectsOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/linked-projects/disable [post]
func (h *Handler) DisableWorkspaceLinkedProjects(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	var input serializer.DisableWorkspaceLinkedProjectsInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ws, release, err := h.lockWorkspaceState(ctx, uriInput.WorkspaceID)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	defer release()
	if ws.State != workspace.StateDisabled {
		bkerrs.AbortWithErr(c, bkerrs.New(bkerrs.ErrCodeInvalidRequest,
			"linked projects can only be disabled separately after the workspace is disabled"))
		return
	}

	targets, err := workspace.SelectLinkedProjectsToDisable(
		workspace.ListLinkedProjects(ctx, ws), serializer.ToLinkedProjectSystems(input.LinkedProjects),
	)
	if err != nil {
		bkerrs.AbortWithErr(c, bkerrs.Wrap(err, bkerrs.ErrCodeInvalidRequest, "select linked projects to disable"))
		return
	}
	results := workspace.SetLinkedProjectsEnabled(ctx, targets, false)

	// 添加操作审计
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeUpdate,
		audit.ResourceTypeWorkspace,
		ws.ID,
		audit.WithExtras(map[string]any{"linkedProjects": results}),
		audit.WithWorkspaceID(ws.ID),
	)

	ginutils.OK(c, serializer.DisableWorkspaceLinkedProjectsOutput{
		Data: &serializer.DisableWorkspaceLinkedProjectsOutputObj{
			LinkedProjects: serializer.NewLinkedProjectResultOutputObjs(results),
		},
	})
}

// DeleteWorkspace 删除工作空间。
//
//	@ID				DeleteWorkspace
//	@Summary		删除工作空间
//	@Tags			workspace
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string	true	"工作空间 ID"
//	@Success		200			{object}	serializer.EmptyOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID} [delete]
func (h *Handler) DeleteWorkspace(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	ws, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeDelete)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	// FIXME 检查工作空间是否有关联的环境, 如果有, 则提示错误阻止用户删除

	// 保留创建的镜像仓库/蓝盾项目等, 不做删除

	// 删除工作空间下所有空间组件
	if err = workspace.DeleteComponentsOf(ctx, h.registry.DB, ws.ID); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "delete workspace components"))
		return
	}

	// 删除工作空间下所有角色
	if err = perm.NewManager().DeleteAllRolesByWorkspaceID(ctx, ws.ID); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "delete all workspace roles"))
		return
	}

	// 删除工作空间
	if err = workspace.Delete(ctx, h.workspaces(), ws.ID); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "delete workspace in database"))
		return
	}

	// 添加操作审计
	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeDelete,
		audit.ResourceTypeWorkspace,
		ws.ID,
		audit.WithDataBefore(ws),
		audit.WithWorkspaceID(ws.ID),
	)

	ginutils.OK(c, serializer.EmptyOutput{})
}

// canEditWorkspace 当前用户是否有空间编辑权限
// 只用于前端决定是否开放查看凭据等操作，鉴权失败按无权限处理
func (h *Handler) canEditWorkspace(ctx context.Context, workspaceID string) bool {
	return perm.NewManager().HasEditWorkspacePerm(ctx, workspaceID) == nil
}

// validateWorkspaceCreatable checks whether the current user can create workspaces:
// platform administrators always can, other users need the create permission granted in IAM.
func (h *Handler) validateWorkspaceCreatable(ctx context.Context) error {
	isPlatAdmin, err := platmgtadmin.NewService(h.registry.DB).IsAdmin(ctx, auth.MustGetUser(ctx).ID)
	if err != nil {
		return errors.Wrap(err, "check platform administrator permission")
	}
	if isPlatAdmin {
		return nil
	}
	if err = perm.NewManager().HasCreateWorkspacePerm(ctx); err != nil {
		return bkerrs.Wrap(err, bkerrs.ErrCodeNoPermission, i18n.Msg("no permission to create workspaces"))
	}
	return nil
}

// hasActiveDeploymentsInWorkspace checks whether any app in the workspace has
// an active (non-uninstalled) deployment. It reuses the per-app
// HasActiveDeployments method from each deploy record store, matching the same
// pattern used when deleting an app.
func (h *Handler) hasActiveDeploymentsInWorkspace(ctx context.Context, workspaceID string) (bool, error) {
	apps, err := store.Of(h.registry.DB, bkmsapp.AppMeta).List(ctx, bkmsapp.InWorkspace(workspaceID))
	if err != nil {
		return false, err
	}
	for _, app := range apps {
		if appruntime.IsAppModelType(app.Type) {
			hasActive, err := appmodeldeploy.HasActiveDeployments(ctx, h.registry.DB, app.ID)
			if err != nil {
				return false, err
			}
			if hasActive {
				return true, nil
			}
		} else if appruntime.IsHelmBasedType(app.Type) {
			hasActive, err := helmdeploy.HasActiveDeployments(ctx, h.registry.DB, app.ID)
			if err != nil {
				return false, err
			}
			if hasActive {
				return true, nil
			}
		}
	}
	return false, nil
}

// ClassifyEnsureBkSystemsErr 将确保蓝鲸系统依赖时的错误映射为 API 错误码
func ClassifyEnsureBkSystemsErr(err error) bkerrs.ErrCode {
	switch {
	case errors.Is(err, workspace.ErrIndependentWorkspaceBizRequired),
		errors.Is(err, workspace.ErrIndependentWorkspaceBizInvalid),
		errors.Is(err, workspace.ErrBoundBCSProjectInvalid),
		errors.Is(err, bkcc.ErrBusinessNotFound),
		errors.Is(err, cmdb.ErrBusinessLevel2Missing):
		return bkerrs.ErrCodeInvalidRequest
	case errors.Is(err, workspace.ErrBCSProjectAlreadyExists),
		errors.Is(err, workspace.ErrBCSProjectAlreadyBound),
		errors.Is(err, bcsmanager.ErrProjectBizMismatch),
		errors.Is(err, bkci.ErrProjectCodeAlreadyUsed),
		errors.Is(err, bkci.ErrWorkspaceAlreadyHasProject):
		return bkerrs.ErrCodeAlreadyExists
	default:
		return bkerrs.ErrCodeInternalServerError
	}
}
func abortIfEnvClusterNamespaceOccupied(c *gin.Context, err error) bool {
	info, ok := bkmsenv.GetEnvClusterNamespaceConflictInfo(err)
	if !ok {
		return false
	}
	bkerrs.AbortWithErr(c, bkerrs.WrapEnvClusterNamespaceOccupied(
		info.ClusterID, info.Namespace, info.OccupiedByEnvName, info.OccupiedByWorkspaceID,
	))
	return true
}

// newLinkedProjectsEnableFailedErr 生成关联项目启用失败的错误，每个失败的项目对应一条 detail
func newLinkedProjectsEnableFailedErr(failed []workspace.LinkedProjectResult) error {
	details := lo.Map(failed, func(r workspace.LinkedProjectResult, _ int) bkerrs.Detail {
		return bkerrs.NewDetail(
			bkerrs.ErrDetailCodeLinkedProjectEnableFailed,
			fmt.Sprintf("enable %s project %s failed: %s", r.System, r.ProjectID, cmp.Or(r.Detail, string(r.Reason))),
			bkerrs.WithSystem(bkerrs.SystemName),
			bkerrs.WithModule(string(r.System)),
			bkerrs.WithExtras(map[string]string{
				"projectID":   r.ProjectID,
				"projectName": r.ProjectName,
				"reason":      string(r.Reason),
				"requestID":   r.RequestID,
			}),
		)
	})
	return bkerrs.New(linkedProjectsEnableFailedCode(failed),
		"enable linked projects failed, workspace stays disabled").SetDetails(details...)
}

// linkedProjectsEnableFailedCode 按失败原因选择错误码。
//
// 平台不可用或无法识别的错误不是请求本身的问题，返回 500，避免被当成调用方错误告警。
// 项目不存在、无权限仍返回 400。混合失败时只要有平台侧故障就返回 500。
func linkedProjectsEnableFailedCode(failed []workspace.LinkedProjectResult) bkerrs.ErrCode {
	for _, r := range failed {
		switch r.Reason {
		case workspace.LinkedProjectFailureUnavailable, workspace.LinkedProjectFailureUnknown:
			return bkerrs.ErrCodeInternalServerError
		}
	}
	return bkerrs.ErrCodeInvalidRequest
}
