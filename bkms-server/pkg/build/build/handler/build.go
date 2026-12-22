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

// Package handler contains Gin handlers for build APIs.
package handler

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	pkgerrors "github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build"
	buildserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/revision"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/runtimemod/mods"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
	coderepoapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/apierrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/customruntime"
	workloadruntime "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/runtime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

var _ build.Handler = (*Handler)(nil)

// Handler handles Gin build API requests.
type Handler struct {
	registry   *storereg.Registry
	persistMgr *customruntime.PersistManager
}

// New creates a Handler.
func New(registry *storereg.Registry) *Handler {
	snapshotService := snapshot.NewService(registry.DB)
	return &Handler{
		registry:   registry,
		persistMgr: customruntime.NewPersistManager(registry.DB, snapshotService),
	}
}

// newBuildService 装配构建服务，并注入平台构建镜像引用校验器
func (h *Handler) newBuildService() (*build.Service, error) {
	imageReferenceValidator := workloadruntime.NewImageReferenceValidator(h.registry.DB)
	return build.NewService(
		h.registry.DB,
		imageReferenceValidator,
		h.persistMgr,
	)
}

// UpdateBuildConfig 整包更新来源与默认配置（含切换来源类型）。
// 流水线 / 镜像 / Helm / Agones 与 bkms-cli 用本接口；多配置编辑走带 configID 的接口。
//
//	@ID				UpdateBuildConfig
//	@Summary		更新应用构建配置
//	@Tags			builds
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string										true	"应用 ID"
//	@Param			body	body		buildserializer.UpdateBuildConfigInput	true	"更新构建配置请求"
//	@Success		200		{object}	buildserializer.UpdateBuildConfigOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Failure		404		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-configs [put]
func (h *Handler) UpdateBuildConfig(c *gin.Context) {
	var uriInput buildserializer.AppURIInput
	var input buildserializer.UpdateBuildConfigInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	dataBefore, err := imagebuild.GetAppBuildConfig(ctx, h.registry.DB, app.ID)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrapf(err, "get app %s build config", app.ID))
		return
	}

	cfg, err := buildConfigFromInput(uriInput.AppID, input, dataBefore)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 校验放在所有副作用之前，避免非法配置已登记代码库或落库
	if err = h.validatePlatformBuildImages(ctx, app, cfg); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 登记代码库放在落库之前，蓝盾侧失败时本次配置整体不生效
	if err = h.ensureCodeRepositoryRegistered(ctx, app.WorkspaceID, cfg); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	if err = imagebuild.UpdateAppBuildConfig(ctx, h.registry.DB, cfg, auth.MustGetUser(ctx).ID); err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrapf(err, "update app %s build config", app.ID))
		return
	}

	// 收尾读已生效的配置，必须在落库成功之后
	h.scheduleBuildConfigUpdateFollowUps(ctx, app, dataBefore, cfg)

	ginutils.OK(c, buildserializer.UpdateBuildConfigOutput{
		Data: new(buildserializer.BuildConfigOutputObj).FromModel(cfg),
	})
}

// validatePlatformBuildImages 校验平台构建的 builder / runner 镜像，镜像源故障报内部错误，其余报参数错误
//
// 是否必须配置构建镜像由应用技术栈的平台构建能力决定
func (h *Handler) validatePlatformBuildImages(
	ctx context.Context, app *bkmsapp.Application, cfg *imagebuild.AppBuildConfig,
) error {
	imageReferenceValidator := workloadruntime.NewImageReferenceValidator(h.registry.DB)
	err := build.ValidatePlatformBuildImages(
		ctx, imageReferenceValidator, h.persistMgr, mods.Of(app).PlatformBuild, cfg, app.WorkspaceID,
	)
	if err == nil {
		return nil
	}

	if build.IsImageRegistryFailure(err) {
		return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "validate platform build images")
	}
	return bkerrs.Wrap(
		err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid platform build image configuration"),
	)
}

// ensureCodeRepositoryRegistered 保存构建配置引用的代码库
func (h *Handler) ensureCodeRepositoryRegistered(
	ctx context.Context, workspaceID string, cfg *imagebuild.AppBuildConfig,
) error {
	if cfg == nil || cfg.SourceType != imagebuild.SourceTypeCodeRepository || cfg.CodeRepo == nil {
		return nil
	}
	if err := coderepo.SaveAll(ctx, h.registry.DB, []coderepo.SaveSpec{{
		WorkspaceID: workspaceID,
		Provider:    string(cfg.CodeRepo.Type),
		URL:         cfg.CodeRepo.RepoURL,
		Alias:       cfg.CodeRepo.RepoAlias,
		Username:    cfg.CodeRepo.Username,
		Password:    cfg.CodeRepo.Password,
	}}); err != nil {
		return bkerrs.Match(pkgerrors.Wrap(err, "save workspace repositories"), coderepoapierrs.Rules)
	}
	return nil
}

// scheduleBuildConfigUpdateFollowUps 异步收尾：快照刷新、自定义镜像落库、审计记录，失败只打日志不回滚
//
// WithoutCancel 重建 context，避免请求返回后协程被连带取消
func (h *Handler) scheduleBuildConfigUpdateFollowUps(
	ctx context.Context,
	app *bkmsapp.Application,
	dataBefore, cfg *imagebuild.AppBuildConfig,
) {
	go func() {
		rCtx := context.WithoutCancel(ctx)
		refreshErr := h.triggerSnapshotRefreshOnConfigChange(rCtx, app, dataBefore, cfg)
		if refreshErr != nil {
			log.Errorf(rCtx, "trigger snapshot refresh on config change for app %s failed: %v", app.ID, refreshErr)
		}
	}()

	h.schedulePersistCustomImages(ctx, app, cfg)
	h.recordBuildConfigOperation(ctx, app, audit.OperationTypeUpdate, audit.AttributeBuildConfig, dataBefore, cfg)
}

// schedulePersistCustomImages 异步落库构建配置引用的自定义镜像，
// 尚无成功快照的自定义镜像会在这里触发一次刷新；失败只打日志，不回滚已保存的构建配置
func (h *Handler) schedulePersistCustomImages(
	ctx context.Context, app *bkmsapp.Application, cfg *imagebuild.AppBuildConfig,
) {
	go func() {
		rCtx := context.WithoutCancel(ctx)
		if persistErr := h.persistMgr.PersistAfterSave(rCtx, app.WorkspaceID, cfg); persistErr != nil {
			log.Errorf(rCtx, "persist custom runtime images for workspace %s failed: %v", app.WorkspaceID, persistErr)
		}
	}()
}

// recordBuildConfigOperation 异步记录构建配置或构建来源的操作记录，dataBefore / dataAfter 为 nil 时不记录对应内容
func (h *Handler) recordBuildConfigOperation(
	ctx context.Context,
	app *bkmsapp.Application,
	opType audit.OperationType,
	attr audit.Attribute,
	dataBefore, dataAfter *imagebuild.AppBuildConfig,
) {
	opts := []audit.Option{
		audit.WithAttribute(attr),
		audit.WithWorkspaceID(app.WorkspaceID),
		audit.WithAppID(app.ID),
	}
	if dataBefore != nil {
		opts = append(opts, audit.WithDataBefore(dataBefore))
	}
	if dataAfter != nil {
		opts = append(opts, audit.WithDataAfter(dataAfter))
	}
	go audit.AddOperationRecordAsync(context.WithoutCancel(ctx), opType, audit.ResourceTypeApp, app.ID, opts...)
}

// ListBuildRecords 获取应用构建记录列表。
//
//	@ID				ListBuildRecords
//	@Summary		获取应用构建记录列表
//	@Tags			builds
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID			path		string	true	"应用 ID"
//	@Param			keyword			query		string	false	"搜索关键字"
//	@Param			buildConfigID	query		string	false	"按构建配置 ID 筛选"
//	@Param			page			query		int		true	"分页参数：页码，从 1 开始"
//	@Param			pageSize		query		int		true	"分页参数：每页数量，支持 5/10/20/50/100"
//	@Success		200				{object}	buildserializer.ListBuildRecordsOutput
//	@Failure		400				{object}	bkerrs.GinErrorOutput
//	@Failure		404				{object}	bkerrs.GinErrorOutput
//	@Failure		500				{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/builds [get]
func (h *Handler) ListBuildRecords(c *gin.Context) {
	var uriInput buildserializer.AppURIInput
	var queryInput buildserializer.ListBuildRecordsQueryInput
	if err := ginutils.BindURIQuery(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	configID, err := imagebuild.ParseOptionalBuildConfigID(queryInput.BuildConfigID)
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

	page, err := store.Of(h.registry.DB, imagebuild.RecordMeta).ListPage(
		ctx, queryInput.Page, queryInput.PageSize,
		imagebuild.ByApp(app.ID),
		imagebuild.ByBuildConfig(configID),
		imagebuild.RecordKeywordMatches(queryInput.Keyword),
		store.Desc("createdAt"),
	)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrapf(err, "list app %s build records", app.ID))
		return
	}

	configIDs := lo.Map(page.Items, func(record imagebuild.Record, _ int) *bson.ObjectID {
		return record.BuildConfigID
	})
	configNames, err := imagebuild.ListBuildConfigNames(ctx, h.registry.DB, app.ID, configIDs)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrapf(err, "list app %s build config names", app.ID))
		return
	}

	results := lo.Map(page.Items, func(record imagebuild.Record, _ int) *buildserializer.BuildRecordOutputObj {
		return new(buildserializer.BuildRecordOutputObj).FromModel(record, configNames.NameOf(record.BuildConfigID))
	})

	ginutils.OK(c, buildserializer.ListBuildRecordsOutput{
		Data: &buildserializer.PaginatedBuildRecordOutputObjs{
			Count:   page.Total,
			Results: results,
		},
	})
}

// CreateBuild 开始构建应用。
//
//	@ID				CreateBuild
//	@Summary		开始构建应用
//	@Tags			builds
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string							true	"应用 ID"
//	@Param			body	body		buildserializer.CreateBuildInput	true	"创建构建请求"
//	@Success		200		{object}	buildserializer.CreateBuildOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Failure		404		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/builds [post]
func (h *Handler) CreateBuild(c *gin.Context) {
	var uriInput buildserializer.AppURIInput
	var input buildserializer.CreateBuildInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	rev, err := revision.Resolve(input.RevisionType, input.Revision, input.Branch)
	if err != nil {
		bkerrs.AbortInvalidArg(c, err, i18n.Msg("invalid code revision"))
		return
	}

	ctx := c.Request.Context()
	app, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	buildService, err := h.newBuildService()
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrap(err, "init build service"))
		return
	}

	buildResult, err := build.StartAndScheduleBuild(
		ctx,
		buildService,
		app,
		rev,
		input.ImageTag,
		build.StartOptions{
			BuildConfigID: input.BuildConfigID,
		},
	)
	if err != nil {
		bkerrs.AbortWithErr(c,
			bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "start and schedule build"), createBuildRules)
		return
	}

	ginutils.OK(c, buildserializer.CreateBuildOutput{
		Data: new(buildserializer.BuildRecordOutputObj).FromModel(*buildResult.Record, buildResult.BuildConfigName),
	})
}

// createBuildRules 把构建启动失败中的参数问题映射成接口错误
// StartAndScheduleBuild 内部会跑构建前置校验，镜像引用填错或缺凭证属参数问题，
// 与保存构建配置时的错误码保持一致；其余失败仍按内部错误上报
var createBuildRules = bkerrs.Rules(
	func(err error) *bkerrs.Error {
		if !build.IsImageReferenceInvalid(err) {
			return nil
		}
		return bkerrs.Wrap(err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid build image configuration"))
	},
	bkerrs.WhenIs(imagebuild.ErrInvalidBuildConfigID, bkerrs.ErrCodeInvalidArgument,
		i18n.Msg("invalid build config ID")),
	bkerrs.WhenIs(imagebuild.ErrConfigNotFound, bkerrs.ErrCodeNotFound,
		i18n.Msg("build configuration not found")),
	bkerrs.WhenIs(build.ErrWorkspaceImageCredentialMissing, bkerrs.ErrCodeInvalidArgument,
		i18n.Msg("invalid build image configuration")),
	bkerrs.WhenIs(revision.ErrRequired, bkerrs.ErrCodeInvalidRequest, i18n.Msg("code revision is required")),
	coderepoapierrs.RepositoryCredentialRequired,
)

// GetRecommendedImageTag 获取应用推荐的镜像 Tag。
//
//	@ID				GetRecommendedImageTag
//	@Summary		获取应用推荐的镜像 Tag
//	@Tags			builds
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID			path		string	true	"应用 ID"
//	@Param			buildConfigID	query		string	false	"构建配置 ID（留空使用应用默认配置）"
//	@Param			revisionType	query		string	false	"代码来源类型 branch / tag / commit（仅 custom 类型使用）"
//	@Param			revision		query		string	false	"分支名 / Tag 名 / CommitID（仅 custom 类型使用）"
//	@Param			branch			query		string	false	"兼容字段：按分支检出，revision 为空时生效"
//	@Success		200				{object}	buildserializer.GetRecommendedImageTagOutput
//	@Failure		400				{object}	bkerrs.GinErrorOutput
//	@Failure		404				{object}	bkerrs.GinErrorOutput
//	@Failure		500				{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/recommended-image-tag [get]
func (h *Handler) GetRecommendedImageTag(c *gin.Context) {
	var uriInput buildserializer.AppURIInput
	var queryInput buildserializer.GetRecommendedImageTagQueryInput
	if err := ginutils.BindURIQuery(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	configID, err := imagebuild.ParseOptionalBuildConfigID(queryInput.BuildConfigID)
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

	cfg, err := imagebuild.GetAppBuildConfig(ctx, h.registry.DB, app.ID, imagebuild.WithConfigID(configID))
	if err != nil {
		bkerrs.AbortWithErr(c, pkgerrors.Wrapf(err, "get build config of app %s", app.ID), bkerrs.WhenIs(
			imagebuild.ErrConfigNotFound, bkerrs.ErrCodeNotFound, i18n.Msg("build configuration not found"),
		))
		return
	}

	var imageTag string
	switch cfg.TagConfig.Type {
	case imagebuild.VersionTypeSemver:
		repoInfo, repoErr := imagebuild.ResolveImageRepoInfo(ctx, h.registry.DB, cfg, app.WorkspaceID, app.Name)
		if repoErr != nil {
			bkerrs.AbortInternal(c, pkgerrors.Wrapf(repoErr, "resolve image repo info for app %s", app.ID))
			return
		}
		client := registry.New(repoInfo.Username, repoInfo.Password, true)
		tags, listErr := client.ListAllTags(ctx, repoInfo.RepoName)
		if listErr != nil {
			bkerrs.AbortInternal(c, pkgerrors.Wrapf(listErr, "list tags for %s", repoInfo.RepoName))
			return
		}
		imageTag = imagebuild.GenerateRecommendedSemverImageTag(tags)
	case imagebuild.VersionTypeCustom:
		// 推荐 Tag 是预览：CommitID 未填完时按空修订出版本号，格式校验留给真正提交构建
		rev := revision.ResolveForPreview(queryInput.RevisionType, queryInput.Revision, queryInput.Branch)
		imageTag = imagebuild.GenerateRecommendedCustomImageTag(
			rev.ImageTagSegment(),
			time.Now(),
			cfg.TagConfig.CustomOpts,
		)
	default:
		log.Warnf(ctx, "app %s has no recommended image tag config", app.ID)
	}

	ginutils.OK(c, buildserializer.GetRecommendedImageTagOutput{Data: imageTag})
}

// triggerSnapshotRefreshOnConfigChange refreshes image snapshots only when a
// build config change points the app to a different image repository.
func (h *Handler) triggerSnapshotRefreshOnConfigChange(
	ctx context.Context,
	app *bkmsapp.Application,
	oldCfg, newCfg *imagebuild.AppBuildConfig,
) error {
	snapshotService := snapshot.NewService(h.registry.DB)
	oldRepo, err := snapshotService.ResolveRepoKeyFromConfig(ctx, oldCfg, app)
	if err != nil {
		return pkgerrors.Wrapf(err, "compute old repoKey for app %s", app.ID)
	}

	newRepo, err := snapshotService.ResolveRepoKeyFromConfig(ctx, newCfg, app)
	if err != nil {
		return pkgerrors.Wrapf(err, "compute new repoKey for app %s", app.ID)
	}

	if oldRepo.RepoKey == newRepo.RepoKey {
		return nil
	}

	if _, err = snapshotService.RefreshAppSnapshots(ctx, app.ID); err != nil {
		return pkgerrors.Wrapf(err, "refresh snapshots on config change for app %s", app.ID)
	}

	return nil
}
