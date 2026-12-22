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

// Package handler contains Gin handlers for workload image APIs.
package handler

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	imgbuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	helmdeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/helm"
	deploytypes "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/types"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	reginfra "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/metrics"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/promotion"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot/tagdeletion"
)

var _ image.Handler = (*Handler)(nil)

// Handler handles Gin build and image API requests.
type Handler struct {
	registry *storereg.Registry
}

// New creates a Handler.
func New(registry *storereg.Registry) *Handler {
	return &Handler{registry: registry}
}

func (h *Handler) promotions() *promotion.Store {
	return store.Of(h.registry.DB, promotion.Meta)
}

// ListAppImages 获取应用镜像列表（从本地快照查询，含已部署环境信息和晋级状态）。
//
//	@ID				ListAppImages
//	@Summary		获取应用镜像列表
//	@Tags			images
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID			path		string	true	"应用 ID"
//	@Param			keyword			query		string	false	"搜索关键字"
//	@Param			buildConfigID	query		string	false	"按构建配置 ID 筛选"
//	@Param			page			query		int		true	"分页参数：页码，从 1 开始"
//	@Param			pageSize		query		int		true	"分页参数：每页数量，支持 5/10/20/50/100"
//	@Success		200				{object}	serializer.ListAppImagesOutput
//	@Failure		400				{object}	bkerrs.GinErrorOutput
//	@Failure		404				{object}	bkerrs.GinErrorOutput
//	@Failure		500				{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/images [get]
func (h *Handler) ListAppImages(c *gin.Context) {
	var uriInput serializer.AppURIInput
	var queryInput serializer.ListAppImagesQueryInput
	if err := ginutils.BindURIQuery(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	configID, err := imgbuild.ParseOptionalBuildConfigID(queryInput.BuildConfigID)
	if err != nil {
		bkerrs.AbortInvalidArg(c, err, i18n.Msg("invalid build config ID"))
		return
	}
	ctx := c.Request.Context()
	app, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	var conds []store.Opt
	if configID != nil {
		filterOpt, filterErr := h.buildConfigSnapshotFilter(ctx, app.ID, *configID)
		if filterErr != nil {
			bkerrs.AbortInternal(c, filterErr)
			return
		}
		conds = append(conds, filterOpt)
	}
	snapshotService := snapshot.NewService(h.registry.DB)
	snapshots, total, status, err := snapshotService.ListAppSnapshots(
		ctx,
		uriInput.AppID,
		queryInput.Keyword,
		int(queryInput.Page),
		int(queryInput.PageSize),
		conds...,
	)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrapf(err, "list app %s images", uriInput.AppID))
		return
	}
	promotionMap, err := h.buildPromotionMap(ctx, uriInput.AppID, status)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrapf(err, "build promotion map for app %s", uriInput.AppID))
		return
	}
	envMap, err := envmodel.GetAppEnvMap(ctx, h.registry.DB, app.WorkspaceID, app.ID)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "list environments"))
		return
	}
	productionEnvNames := serializer.ProductionEnvNames(envMap)
	deployedEnvsMap, err := h.buildDeployedEnvsMap(ctx, app, uriInput.AppID)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrapf(err, "build deployed envs map for app %s", uriInput.AppID))
		return
	}
	sourceRecords := h.buildSourceRecordMap(ctx, uriInput.AppID, snapshots)
	configNames := h.buildSourceConfigNames(ctx, uriInput.AppID, sourceRecords)
	repository := lo.FromPtr(status).RepoName
	results := make([]*serializer.AppImageOutputObj, 0, len(snapshots))
	for _, snap := range snapshots {
		results = append(results, new(serializer.AppImageOutputObj).FromModel(
			snap,
			repository,
			promotionMap[snap.Tag],
			deployedEnvsMap[snap.Tag],
			envMap,
			sourceRecords[snap.Tag],
			configNames,
		))
	}

	ginutils.OK(c, serializer.ListAppImagesOutput{
		Data: &serializer.PaginatedAppImagesOutputObjs{
			Count:              total,
			Results:            results,
			SnapshotStatus:     new(serializer.SnapshotStatusInfoOutputObj).FromModel(status),
			ProductionEnvNames: productionEnvNames,
		},
	})
}

// RefreshAppImages 手动刷新应用镜像快照。
//
//	@ID				RefreshAppImages
//	@Summary		手动刷新应用镜像快照
//	@Tags			images
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string	true	"应用 ID"
//	@Success		200		{object}	serializer.RefreshAppImagesOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Failure		404		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/images/refresh [post]
func (h *Handler) RefreshAppImages(c *gin.Context) {
	startedAt := time.Now()
	metricStatus := metrics.StatusOK
	var uriInput serializer.AppURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeEdit); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	defer func() {
		metrics.ImageSnapshotRefreshFinished(metricStatus, startedAt)
	}()

	snapshotService := snapshot.NewService(h.registry.DB)
	result, err := snapshotService.RefreshAppSnapshots(ctx, uriInput.AppID)
	if err != nil {
		metricStatus = metrics.StatusErr
		switch {
		case errors.Is(err, snapshot.ErrRepoAuthRequired):
			// 仓库凭证与用户登录态无关，重新登录平台无法解决
			err = bkerrs.Wrap(err, bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("cannot access the image registry, check the registry credentials and pull permissions"),
			).SetDetails(bkerrs.NewDetail(
				bkerrs.ErrDetailCodeImageRepositoryAuthRequired,
				"image repository authentication is required for listing tags",
				bkerrs.WithSystem(bkerrs.SystemName),
				bkerrs.WithModule(bkerrs.ModuleName),
			))
		case errors.Is(err, snapshot.ErrRepoNotFound):
			err = bkerrs.Wrap(
				err,
				bkerrs.ErrCodeNotFound,
				i18n.Msg("image repository is empty or not found"),
			).SetDetails(
				bkerrs.NewDetail(
					bkerrs.ErrDetailCodeImageRepositoryNotFound,
					"image repository is empty or not found",
					bkerrs.WithSystem(bkerrs.SystemName),
					bkerrs.WithModule(bkerrs.ModuleName),
				),
			)
		default:
			err = errors.Wrapf(err, "refresh images for app %s", uriInput.AppID)
		}
		bkerrs.AbortWithErr(c, err)
		return
	}

	ginutils.OK(c, serializer.RefreshAppImagesOutput{
		Data: new(serializer.RefreshResultInfoOutputObj).FromModel(result),
	})
}

// PromoteAppImage 制品晋级（标记镜像为已晋级 / 生产就绪）。
//
//	@ID				PromoteAppImage
//	@Summary		制品晋级
//	@Tags			images
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string	true	"应用 ID"
//	@Param			tag		path		string	true	"镜像标签"
//	@Success		200		{object}	serializer.ImageEmptyOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Failure		404		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/images/{tag}/promote [patch]
func (h *Handler) PromoteAppImage(c *gin.Context) {
	var uriInput serializer.AppImageTagURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	snapshotService := snapshot.NewService(h.registry.DB)
	info, err := snapshotService.ResolveRepoKeyForApp(ctx, app.ID)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrapf(err, "resolve repo key for app %s", app.ID))
		return
	}

	if err = promotion.Promote(
		ctx,
		h.promotions(),
		store.Of(h.registry.DB, snapshot.ImageMeta),
		app.ID,
		info.RepoKey,
		uriInput.Tag,
		auth.MustGetUser(ctx).ID,
	); err != nil {
		if errors.Is(err, promotion.ErrImageTagNotFound) {
			bkerrs.AbortWithErr(c, bkerrs.Wrapf(
				err,
				bkerrs.ErrCodeNotFound,
				i18n.Msg("image tag %q not found, refresh images first if it was just pushed"),
				uriInput.Tag,
			))
			return
		}
		bkerrs.AbortInternal(c, errors.Wrapf(err, "promote image %s:%s", app.ID, uriInput.Tag))
		return
	}

	ginutils.OK(c, serializer.ImageEmptyOutput{})
}

// ListAppImageUsages 返回指定镜像 Tag 当前仍可能命中的占用信息
// 该接口仅返回提示信息，不会影响删除接口是否允许执行。
//
//	@ID				ListAppImageUsages
//	@Summary		检查应用镜像使用情况
//	@Description	独立返回镜像 tag 在当前生效工作负载中的占用情况，供前端做删除前风险提示
//	@Tags			images
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string	true	"应用 ID"
//	@Param			tag		path		string	true	"镜像标签"
//	@Success		200		{object}	serializer.ListAppImageUsagesOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Failure		404		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/images/{tag}/usages [get]
func (h *Handler) ListAppImageUsages(c *gin.Context) {
	var uriInput serializer.AppImageTagURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	svc := tagdeletion.NewService(h.registry.DB)
	usages, err := svc.ListImageUsages(ctx, uriInput.AppID, uriInput.Tag)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrapf(
			err,
			"check image usage %s for app %s",
			uriInput.Tag,
			uriInput.AppID,
		))
		return
	}

	ginutils.OK(c, serializer.ListAppImageUsagesOutput{
		Data: new(serializer.ImageTagUsagesOutputObj).FromModels(usages),
	})
}

// DeleteAppImage 删除应用下的单个镜像 Tag。
// 该接口不做镜像占用校验；如需提示风险，请先调用 usages 接口。
//
//	@ID				DeleteAppImage
//	@Summary		删除应用镜像
//	@Description	直接删除远端镜像 tag，并清理本地快照与晋级记录；不依赖 usages 结果做拦截
//	@Tags			images
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string	true	"应用 ID"
//	@Param			tag		path		string	true	"镜像标签"
//	@Success		200		{object}	serializer.ImageEmptyOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Failure		404		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/images/{tag} [delete]
func (h *Handler) DeleteAppImage(c *gin.Context) {
	startedAt := time.Now()
	metricStatus := metrics.StatusOK
	var uriInput serializer.AppImageTagURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	defer func() {
		metrics.ImageTagDeleteFinished(metricStatus, startedAt)
	}()

	svc := tagdeletion.NewService(h.registry.DB)
	if err := svc.DeleteImageTag(ctx, uriInput.AppID, uriInput.Tag); err != nil {
		metricStatus = metrics.StatusErr
		if reginfra.IsTagNotFound(err) {
			bkerrs.AbortWithErr(c, bkerrs.Wrapf(
				err,
				bkerrs.ErrCodeNotFound,
				i18n.Msg("image tag %q not found"),
				uriInput.Tag,
			))
			return
		}
		wrappedErr := bkerrs.Wrapf(
			err,
			bkerrs.ErrCodeInternalServerError,
			"delete image %s for app %s",
			uriInput.Tag,
			app.ID,
		)
		if errors.Is(err, tagdeletion.ErrImageRepoAuthRequired) {
			wrappedErr = wrappedErr.SetDetails(
				bkerrs.NewDetail(
					bkerrs.ErrDetailCodeImageRepositoryAuthRequired,
					"image repository authentication is required for deleting remote image tag",
					bkerrs.WithSystem(bkerrs.SystemName),
					bkerrs.WithModule(bkerrs.ModuleName),
				),
			)
		}
		bkerrs.AbortWithErr(c, wrappedErr)
		return
	}

	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeDelete,
		audit.ResourceTypeApp,
		app.ID,
		audit.WithAttribute("image"),
		audit.WithAppID(app.ID),
		audit.WithWorkspaceID(app.WorkspaceID),
		audit.WithDataBefore(map[string]any{
			"tag": uriInput.Tag,
		}),
	)

	ginutils.OK(c, serializer.ImageEmptyOutput{})
}

// ListImageTagDeployRecords 获取指定镜像 Tag 的部署记录列表。
//
//	@ID				ListImageTagDeployRecords
//	@Summary		获取指定镜像 Tag 的部署记录列表
//	@Tags			images
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID		path		string	true	"应用 ID"
//	@Param			tag			path		string	true	"镜像标签"
//	@Param			page		query		int		true	"分页参数：页码，从 1 开始"
//	@Param			pageSize	query		int		true	"分页参数：每页数量，支持 5/10/20/50/100"
//	@Success		200			{object}	serializer.ListImageTagDeployRecordsOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Failure		404			{object}	bkerrs.GinErrorOutput
//	@Failure		500			{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/images/{tag}/deploy-records [get]
func (h *Handler) ListImageTagDeployRecords(c *gin.Context) {
	var uriInput serializer.AppImageTagURIInput
	var queryInput serializer.ListImageTagDeployRecordsQueryInput
	if err := ginutils.BindURIQuery(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	var (
		total   int64
		results []*serializer.ImageTagDeployRecordOutputObj
	)
	if appruntime.IsAppModelType(app.Type) {
		recordPage, listErr := store.Of(h.registry.DB, appmodeldeploy.RecordMeta).ListPage(
			ctx,
			queryInput.Page,
			queryInput.PageSize,
			appmodeldeploy.ByImageTag(uriInput.AppID, uriInput.Tag),
			deploytypes.NewestFirst(),
		)
		if listErr != nil {
			bkerrs.AbortInternal(c, errors.Wrapf(
				listErr,
				"list app model deploy records for app %s tag %s",
				uriInput.AppID,
				uriInput.Tag,
			))
			return
		}
		total = recordPage.Total
		results = make([]*serializer.ImageTagDeployRecordOutputObj, 0, len(recordPage.Items))
		for _, record := range recordPage.Items {
			results = append(results, new(serializer.ImageTagDeployRecordOutputObj).FromAppModelRecord(record))
		}
	} else {
		recordPage, listErr := store.Of(h.registry.DB, helmdeploy.RecordMeta).ListPage(
			ctx, queryInput.Page, queryInput.PageSize,
			helmdeploy.ByImageTag(uriInput.AppID, uriInput.Tag),
			deploytypes.NewestFirst(),
		)
		if listErr != nil {
			bkerrs.AbortInternal(c, errors.Wrapf(
				listErr,
				"list helm deploy records for app %s tag %s",
				uriInput.AppID,
				uriInput.Tag,
			))
			return
		}
		total = recordPage.Total
		results = make([]*serializer.ImageTagDeployRecordOutputObj, 0, len(recordPage.Items))
		for _, record := range recordPage.Items {
			results = append(results, new(serializer.ImageTagDeployRecordOutputObj).FromHelmRecord(record))
		}
	}

	ginutils.OK(c, serializer.ListImageTagDeployRecordsOutput{
		Data: &serializer.PaginatedImageTagDeployRecordOutputObjs{
			Count:   total,
			Results: results,
		},
	})
}

// ListDeployableImageTags 获取应用在指定环境下可部署的镜像 TAG 列表。
//
//	@ID				ListDeployableImageTags
//	@Summary		获取应用在指定环境下可部署的镜像 TAG 列表
//	@Tags			images
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID			path		string	true	"应用 ID"
//	@Param			envName			path		string	true	"环境名称"
//	@Param			keyword			query		string	false	"搜索关键字（按 TAG 名称模糊搜索）"
//	@Param			buildConfigID	query		string	false	"按构建配置 ID 筛选"
//	@Param			page			query		int		true	"分页参数：页码，从 1 开始"
//	@Param			pageSize		query		int		true	"分页参数：每页数量，支持 5/10/20/50/100"
//	@Success		200				{object}	serializer.ListDeployableImageTagsOutput
//	@Failure		400				{object}	bkerrs.GinErrorOutput
//	@Failure		404				{object}	bkerrs.GinErrorOutput
//	@Failure		500				{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/envs/{envName}/deployable-image-tags [get]
func (h *Handler) ListDeployableImageTags(c *gin.Context) {
	var uriInput serializer.AppEnvURIInput
	var queryInput serializer.ListDeployableImageTagsQueryInput
	if err := ginutils.BindURIQuery(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	configID, err := imgbuild.ParseOptionalBuildConfigID(queryInput.BuildConfigID)
	if err != nil {
		bkerrs.AbortInvalidArg(c, err, i18n.Msg("invalid build config ID"))
		return
	}

	ctx := c.Request.Context()
	app, env, err := perm.ValidateAppEnvByName(ctx, h.registry, uriInput.AppID, uriInput.EnvName, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	snapshotService := snapshot.NewService(h.registry.DB)
	repoInfo, err := snapshotService.ResolveRepoKeyForApp(ctx, app.ID)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrapf(err, "resolve repo key for app %s", app.ID))
		return
	}
	// 生产环境只能部署已晋级的 tag
	var conds []store.Opt
	if bkmsenv.IsProductionType(bkmsenv.Type(env.Type)) {
		promotedTags, listErr := promotion.ListPromotedTags(
			ctx, h.promotions(), app.ID, repoInfo.RepoKey,
		)
		if listErr != nil {
			bkerrs.AbortInternal(c, errors.Wrapf(listErr, "list promoted tags for app %s", app.ID))
			return
		}
		conds = append(conds, snapshot.TagIn(promotedTags))
	}
	if configID != nil {
		filterOpt, filterErr := h.buildConfigSnapshotFilter(ctx, app.ID, *configID)
		if filterErr != nil {
			bkerrs.AbortInternal(c, filterErr)
			return
		}
		conds = append(conds, filterOpt)
	}
	snapshotPage, err := snapshot.ListImagePage(
		ctx,
		h.registry.DB,
		repoInfo.RepoKey,
		queryInput.Keyword,
		int(queryInput.Page),
		int(queryInput.PageSize),
		conds...,
	)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrapf(
			err,
			"list deployable image tags for app %s env %s",
			app.ID,
			env.Name,
		))
		return
	}
	sourceRecords := h.buildSourceRecordMap(ctx, app.ID, snapshotPage.Items)
	configNames := h.buildSourceConfigNames(ctx, app.ID, sourceRecords)
	results := make([]*serializer.DeployableImageTagOutputObj, 0, len(snapshotPage.Items))
	for _, snap := range snapshotPage.Items {
		results = append(results, new(serializer.DeployableImageTagOutputObj).FromModel(
			snap,
			sourceRecords[snap.Tag],
			configNames,
		))
	}
	ginutils.OK(c, serializer.ListDeployableImageTagsOutput{
		Data: &serializer.PaginatedDeployableImageTagOutputObjs{
			Count:   snapshotPage.Total,
			Results: results,
		},
	})
}

// buildPromotionMap loads promotion records for the current snapshot repo and
// indexes them by tag so response assembly can enrich each image in O(1).
func (h *Handler) buildPromotionMap(
	ctx context.Context,
	appID string,
	status *snapshot.RepoSnapshotStatus,
) (map[string]*promotion.Image, error) {
	if status == nil {
		return nil, nil
	}

	promotions, err := h.promotions().List(
		ctx, promotion.ByAppAndRepoKey(appID, status.RepoKey),
	)
	if err != nil {
		return nil, errors.Wrapf(err, "list promotions of app %s", appID)
	}
	result := make(map[string]*promotion.Image, len(promotions))
	for i := range promotions {
		result[promotions[i].Tag] = &promotions[i]
	}
	return result, nil
}

// buildSourceRecordMap 按 tag + digest 找出产出各镜像的构建记录，供响应组装源材料。
// 源材料只是展示列，查询失败只打日志并按「无关联」返回，不影响镜像列表本身
func (h *Handler) buildSourceRecordMap(
	ctx context.Context,
	appID string,
	snapshots []snapshot.Image,
) map[string]*imgbuild.Record {
	result, err := imgbuild.LatestSucceededRecordsByImages(
		ctx,
		store.Of(h.registry.DB, imgbuild.RecordMeta),
		appID,
		lo.SliceToMap(snapshots, func(snap snapshot.Image) (string, string) { return snap.Tag, snap.Digest }),
	)
	if err != nil {
		log.Errorf(ctx, "match build records of app %s images failed, source material omitted: %v", appID, err)
		return nil
	}
	return result
}

// buildConfigSnapshotFilter 按构建配置 ID 构造镜像快照的 (tag, digest) 正向过滤条件。
func (h *Handler) buildConfigSnapshotFilter(
	ctx context.Context,
	appID string,
	configID bson.ObjectID,
) (store.Opt, error) {
	refs, err := imgbuild.ListImageRefsByBuildConfig(
		ctx, store.Of(h.registry.DB, imgbuild.RecordMeta), appID, configID,
	)
	if err != nil {
		return nil, errors.Wrapf(err, "list image refs for app %s build config %s", appID, configID.Hex())
	}
	return snapshot.TagDigestIn(refs), nil
}

// buildSourceConfigNames 批量解析源构建记录关联的配置名称；展示列查询失败只打日志，不影响主列表。
func (h *Handler) buildSourceConfigNames(
	ctx context.Context,
	appID string,
	sourceRecords map[string]*imgbuild.Record,
) imgbuild.BuildConfigNames {
	ids := make([]*bson.ObjectID, 0, len(sourceRecords))
	for _, rec := range sourceRecords {
		if rec != nil {
			ids = append(ids, rec.BuildConfigID)
		}
	}
	names, err := imgbuild.ListBuildConfigNames(ctx, h.registry.DB, appID, ids)
	if err != nil {
		log.Errorf(ctx, "list build config names of app %s images failed, names omitted: %v", appID, err)
		return nil
	}
	return names
}

// buildDeployedEnvsMap groups deploy records by image tag. Environment
// existence and env info enrichment are applied later when serializer output is
// assembled from the app env map.
func (h *Handler) buildDeployedEnvsMap(
	ctx context.Context,
	app *bkmsapp.Application,
	appID string,
) (map[string][]deploytypes.ImageTagEnvPair, error) {
	var (
		pairs []deploytypes.ImageTagEnvPair
		err   error
	)
	if appruntime.IsAppModelType(app.Type) {
		pairs, err = appmodeldeploy.ListImageTagDeployedEnvs(ctx, h.registry.DB, appID)
	} else {
		pairs, err = helmdeploy.ListImageTagDeployedEnvs(ctx, h.registry.DB, appID)
	}
	if err != nil {
		return nil, err
	}

	result := make(map[string][]deploytypes.ImageTagEnvPair, len(pairs))
	for _, pair := range pairs {
		result[pair.ImageTag] = append(result[pair.ImageTag], pair)
	}
	return result, nil
}
