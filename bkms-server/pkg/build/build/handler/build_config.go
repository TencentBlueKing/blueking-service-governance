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
	"strings"

	"github.com/gin-gonic/gin"
	pkgerrors "github.com/pkg/errors"
	"github.com/samber/lo"

	buildserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo"
	coderepoapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/coderepo/apierrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
)

// buildConfigRules 构建配置管理错误映射（名称重复由 store 报 409）
var buildConfigRules = bkerrs.Rules(
	bkerrs.WhenIs(imagebuild.ErrConfigNotFound, bkerrs.ErrCodeNotFound, i18n.Msg("build configuration not found")),
	bkerrs.WhenIs(imagebuild.ErrMultipleConfigsUnsupported, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("only code repository sources support multiple build configurations")),
	bkerrs.WhenIs(imagebuild.ErrDefaultConfigUndeletable, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("the default build configuration cannot be deleted")),
	bkerrs.WhenIs(imagebuild.ErrConfigAlreadyDefault, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("the build configuration is already the default")),
	bkerrs.WhenIs(imagebuild.ErrSourceTypeMismatch, bkerrs.ErrCodeInvalidRequest,
		i18n.Msg("the build source type has changed, please refresh and try again")),
)

// GetBuildSource 获取应用构建来源。
//
//	@ID				GetBuildSource
//	@Summary		获取应用构建来源
//	@Tags			builds
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string	true	"应用 ID"
//	@Success		200		{object}	buildserializer.BuildSourceOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-source [get]
func (h *Handler) GetBuildSource(c *gin.Context) {
	var uriInput buildserializer.AppURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	src, err := imagebuild.GetBuildSource(ctx, h.registry.DB, app.ID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	ginutils.OK(c, buildserializer.BuildSourceOutput{Data: new(buildserializer.BuildSourceOutputObj).FromModel(src)})
}

// CheckBuildSource 检查原默认分支在目标代码库中是否存在。
//
//	@ID				CheckBuildSource
//	@Summary		检查切换代码库对构建配置的影响
//	@Description	需应用编辑权限。不修改应用来源和配置。首次检查 OAuth 仓库会用当前用户身份登记，取消编辑后蓝盾和 BKMS 仍保留登记。
//	@Description	非代码库来源返回空配置列表。分支查询失败时返回错误，不视为分支缺失。
//	@Tags			builds
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string								true	"应用 ID"
//	@Param			body	body		buildserializer.CheckBuildSourceInput	true	"目标代码库"
//	@Success		200		{object}	buildserializer.CheckBuildSourceOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-source/check [post]
func (h *Handler) CheckBuildSource(c *gin.Context) {
	var uri buildserializer.AppURIInput
	var input buildserializer.CheckBuildSourceInput
	if err := ginutils.BindURIJSON(c, &uri, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	app, err := perm.ValidateAppByID(ctx, h.registry, uri.AppID, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	if appruntime.IsHelmBasedType(app.Type) {
		bkerrs.AbortWithErr(c, bkerrs.New(bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("this application type does not support managing build configurations")))
		return
	}
	repo, err := input.CodeRepo.ToModel()
	if err != nil {
		bkerrs.AbortInvalidArg(c, err, i18n.Msg("invalid code repository configuration"))
		return
	}
	configs, err := imagebuild.ListAppBuildConfigs(ctx, h.registry.DB, app.ID)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrapf(err, "list app %s build configs", app.ID))
		return
	}
	// 从流水线等其他来源切换时没有旧分支，但仍需为后续分支选择准备目标仓库。
	results := make([]buildserializer.BranchCheckResult, 0, len(configs))
	branches := make([]string, 0, len(configs))
	for _, cfg := range configs {
		if cfg.SourceType != imagebuild.SourceTypeCodeRepository || cfg.CodeRepo == nil {
			continue
		}
		branches = append(branches, cfg.CodeRepo.DefaultBranch)
		results = append(results, buildserializer.BranchCheckResult{
			ConfigID: cfg.ConfigID.Hex(), ConfigName: cfg.ConfigName, DefaultBranch: cfg.CodeRepo.DefaultBranch,
		})
	}
	found, err := coderepo.CheckBranches(ctx, h.registry.DB, coderepo.SaveSpec{
		WorkspaceID: app.WorkspaceID, Provider: string(repo.Type), URL: repo.RepoURL, Alias: repo.RepoAlias,
		Username: repo.Username, Password: repo.Password,
	}, branches)
	if err != nil {
		bkerrs.AbortWithErr(c, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "check target repository branches"),
			coderepoapierrs.Rules)
		return
	}
	for i := range results {
		results[i].BranchExists = found[results[i].DefaultBranch]
	}
	ginutils.OK(
		c,
		buildserializer.CheckBuildSourceOutput{Data: buildserializer.BuildSourceCheckResult{Configs: results}},
	)
}

// UpdateBuildSource 修改代码库（对全部配置生效）。切换类型 / 流水线 / Helm / Agones 用整包 PUT。
//
//	@ID				UpdateBuildSource
//	@Summary		修改应用构建来源
//	@Tags			builds
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string									true	"应用 ID"
//	@Param			body	body		buildserializer.UpdateBuildSourceInput	true	"修改构建来源请求"
//	@Success		200		{object}	buildserializer.BuildSourceOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-source [put]
func (h *Handler) UpdateBuildSource(c *gin.Context) {
	var uriInput buildserializer.AppURIInput
	var input buildserializer.UpdateBuildSourceInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, _, err := h.validateAppForConfigWrite(ctx, uriInput.AppID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	dataBefore, err := h.getDefaultBuildConfig(ctx, app.ID)
	if err != nil {
		bkerrs.AbortInternal(c, err)
		return
	}
	repo, err := input.CodeRepo.ToModel()
	if err != nil {
		bkerrs.AbortWithErr(c, bkerrs.Wrap(
			err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid code repository configuration"),
		))
		return
	}
	src := &imagebuild.BuildSource{
		AppID: app.ID, SourceType: imagebuild.SourceTypeCodeRepository, CodeRepo: repo,
	}

	if err = h.ensureSourceRepositoryRegistered(ctx, app.WorkspaceID, src); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	if err = imagebuild.UpdateBuildSource(ctx, h.registry.DB, src); err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}

	srcAfter, err := imagebuild.GetBuildSource(ctx, h.registry.DB, app.ID)
	if err != nil {
		bkerrs.AbortInternal(c, err)
		return
	}
	// 审计 after：在 dataBefore 上叠更新后的来源
	var dataAfter *imagebuild.AppBuildConfig
	if dataBefore != nil {
		after := *dataBefore
		after.SourceType = srcAfter.SourceType
		if srcAfter.CodeRepo != nil {
			repo := &imagebuild.CodeRepoConfig{CodeRepo: *srcAfter.CodeRepo}
			if dataBefore.CodeRepo != nil {
				repo.CodeRepoBuildConfig = dataBefore.CodeRepo.CodeRepoBuildConfig
			}
			after.CodeRepo = repo
		} else {
			after.CodeRepo = nil
		}
		dataAfter = &after
	}
	h.recordBuildConfigOperation(
		ctx,
		app,
		audit.OperationTypeUpdate,
		audit.AttributeBuildSource,
		dataBefore,
		dataAfter,
	)
	ginutils.OK(
		c,
		buildserializer.BuildSourceOutput{Data: new(buildserializer.BuildSourceOutputObj).FromModel(srcAfter)},
	)
}

// ListBuildConfigs 获取应用构建配置列表。
//
//	@ID				ListBuildConfigs
//	@Summary		获取应用构建配置列表
//	@Tags			builds
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string	true	"应用 ID"
//	@Success		200		{object}	buildserializer.ListBuildConfigsOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-configs [get]
func (h *Handler) ListBuildConfigs(c *gin.Context) {
	var uriInput buildserializer.AppURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	cfgs, err := imagebuild.ListAppBuildConfigs(ctx, h.registry.DB, app.ID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	results := make([]*buildserializer.BuildConfigDetailOutputObj, 0, len(cfgs))
	for _, cfg := range cfgs {
		results = append(results, new(buildserializer.BuildConfigDetailOutputObj).FromModel(cfg))
	}
	ginutils.OK(c, buildserializer.ListBuildConfigsOutput{Data: results})
}

// GetBuildConfig 获取应用构建配置详情。
//
//	@ID				GetBuildConfig
//	@Summary		获取应用构建配置详情
//	@Tags			builds
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID		path		string	true	"应用 ID"
//	@Param			configID	path		string	true	"构建配置 ID"
//	@Success		200			{object}	buildserializer.BuildConfigOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-configs/{configID} [get]
func (h *Handler) GetBuildConfig(c *gin.Context) {
	var uriInput buildserializer.BuildConfigURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	cfg, err := imagebuild.GetAppBuildConfig(
		ctx,
		h.registry.DB,
		app.ID,
		imagebuild.WithConfigID(lo.ToPtr(uriInput.ObjectID())),
	)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	ginutils.OK(
		c,
		buildserializer.BuildConfigOutput{Data: new(buildserializer.BuildConfigDetailOutputObj).FromModel(cfg)},
	)
}

// CreateBuildConfig 新增构建配置（仅代码仓库来源）。
//
//	@ID				CreateBuildConfig
//	@Summary		新增应用构建配置
//	@Tags			builds
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string							true	"应用 ID"
//	@Param			body	body		buildserializer.SaveBuildConfigInput	true	"新增构建配置请求"
//	@Success		200		{object}	buildserializer.BuildConfigOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-configs [post]
func (h *Handler) CreateBuildConfig(c *gin.Context) {
	var uriInput buildserializer.AppURIInput
	var input buildserializer.SaveBuildConfigInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	name, err := normalizeBuildConfigName(input.Name)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, src, err := h.validateAppForConfigWrite(ctx, uriInput.AppID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	cfg, err := input.ToAppBuildConfig(src)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	cfg.ConfigName = name
	if err = h.validatePlatformBuildImages(ctx, app, cfg); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	created, err := imagebuild.CreateBuildConfig(
		ctx, h.registry.DB, cfg.ToBuildConfigWrite(), auth.MustGetUser(ctx).ID,
	)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}

	h.schedulePersistCustomImages(ctx, app, created)
	h.recordBuildConfigOperation(ctx, app, audit.OperationTypeCreate, audit.AttributeBuildConfig, nil, created)
	ginutils.OK(
		c,
		buildserializer.BuildConfigOutput{Data: new(buildserializer.BuildConfigDetailOutputObj).FromModel(created)},
	)
}

// UpdateBuildConfigContent 更新指定配置的名称与内容（不改来源；仅代码仓库来源）。
//
//	@ID				UpdateBuildConfigContent
//	@Summary		更新应用构建配置内容
//	@Tags			builds
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID		path		string							true	"应用 ID"
//	@Param			configID	path		string							true	"构建配置 ID"
//	@Param			body		body		buildserializer.SaveBuildConfigInput	true	"更新构建配置请求"
//	@Success		200			{object}	buildserializer.BuildConfigOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-configs/{configID} [put]
func (h *Handler) UpdateBuildConfigContent(c *gin.Context) {
	var uriInput buildserializer.BuildConfigURIInput
	var input buildserializer.SaveBuildConfigInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	name, err := normalizeBuildConfigName(input.Name)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, src, err := h.validateAppForConfigWrite(ctx, uriInput.AppID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	dataBefore, err := imagebuild.GetAppBuildConfig(
		ctx,
		h.registry.DB,
		app.ID,
		imagebuild.WithConfigID(lo.ToPtr(uriInput.ObjectID())),
	)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	cfg, err := input.ToAppBuildConfig(src)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	cfg.ConfigID, cfg.ConfigName = dataBefore.ConfigID, name
	if err = h.validatePlatformBuildImages(ctx, app, cfg); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	updated, err := imagebuild.UpdateBuildConfig(
		ctx, h.registry.DB, cfg.ToBuildConfigWrite(), auth.MustGetUser(ctx).ID,
	)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}

	h.schedulePersistCustomImages(ctx, app, updated)
	h.recordBuildConfigOperation(ctx, app, audit.OperationTypeUpdate, audit.AttributeBuildConfig, dataBefore, updated)
	ginutils.OK(
		c,
		buildserializer.BuildConfigOutput{Data: new(buildserializer.BuildConfigDetailOutputObj).FromModel(updated)},
	)
}

// CloneBuildConfig 克隆配置（新名称；非默认；仅代码仓库来源）。
//
//	@ID				CloneBuildConfig
//	@Summary		克隆应用构建配置
//	@Tags			builds
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID		path		string								true	"应用 ID"
//	@Param			configID	path		string								true	"被克隆的构建配置 ID"
//	@Param			body		body		buildserializer.CloneBuildConfigInput	true	"克隆构建配置请求"
//	@Success		200			{object}	buildserializer.BuildConfigOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-configs/{configID}/clone [post]
func (h *Handler) CloneBuildConfig(c *gin.Context) {
	var uriInput buildserializer.BuildConfigURIInput
	var input buildserializer.CloneBuildConfigInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	name, err := normalizeBuildConfigName(input.Name)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, _, err := h.validateAppForConfigWrite(ctx, uriInput.AppID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	origin, err := imagebuild.GetAppBuildConfig(
		ctx,
		h.registry.DB,
		app.ID,
		imagebuild.WithConfigID(lo.ToPtr(uriInput.ObjectID())),
	)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}

	cfg := *origin
	cfg.ConfigName = name
	created, err := imagebuild.CreateBuildConfig(
		ctx, h.registry.DB, cfg.ToBuildConfigWrite(), auth.MustGetUser(ctx).ID,
	)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}

	h.recordBuildConfigOperation(ctx, app, audit.OperationTypeCreate, audit.AttributeBuildConfig, nil, created)
	ginutils.OK(
		c,
		buildserializer.BuildConfigOutput{Data: new(buildserializer.BuildConfigDetailOutputObj).FromModel(created)},
	)
}

// DeleteBuildConfig 软删除配置（默认不可删；仅代码仓库来源）。
//
//	@ID				DeleteBuildConfig
//	@Summary		删除应用构建配置
//	@Tags			builds
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID		path	string	true	"应用 ID"
//	@Param			configID	path	string	true	"构建配置 ID"
//	@Success		204
//	@Failure		400	{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-configs/{configID} [delete]
func (h *Handler) DeleteBuildConfig(c *gin.Context) {
	var uriInput buildserializer.BuildConfigURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, _, err := h.validateAppForConfigWrite(ctx, uriInput.AppID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	dataBefore, err := imagebuild.GetAppBuildConfig(
		ctx,
		h.registry.DB,
		app.ID,
		imagebuild.WithConfigID(lo.ToPtr(uriInput.ObjectID())),
	)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}

	if err = imagebuild.DeleteBuildConfig(
		ctx, h.registry.DB, app.ID, dataBefore.ConfigID, auth.MustGetUser(ctx).ID,
	); err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}

	h.recordBuildConfigOperation(ctx, app, audit.OperationTypeDelete, audit.AttributeBuildConfig, dataBefore, nil)
	ginutils.NoContent(c)
}

// SetDefaultBuildConfig 设为默认（已是默认则报错；仅代码仓库来源）。
//
//	@ID				SetDefaultBuildConfig
//	@Summary		设置应用默认构建配置
//	@Tags			builds
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID		path		string	true	"应用 ID"
//	@Param			configID	path		string	true	"构建配置 ID"
//	@Success		200			{object}	buildserializer.BuildConfigOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-configs/{configID}/set-default [post]
func (h *Handler) SetDefaultBuildConfig(c *gin.Context) {
	var uriInput buildserializer.BuildConfigURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, _, err := h.validateAppForConfigWrite(ctx, uriInput.AppID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	dataBefore, err := h.getDefaultBuildConfig(ctx, app.ID)
	if err != nil {
		bkerrs.AbortInternal(c, err)
		return
	}

	if err = imagebuild.SetDefaultBuildConfig(ctx, h.registry.DB, app.ID, uriInput.ObjectID()); err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}

	dataAfter, err := imagebuild.GetAppBuildConfig(
		ctx,
		h.registry.DB,
		app.ID,
		imagebuild.WithConfigID(lo.ToPtr(uriInput.ObjectID())),
	)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrapf(err, "get app %s build config after setting default", app.ID))
		return
	}
	h.recordBuildConfigOperation(
		ctx,
		app,
		audit.OperationTypeUpdate,
		audit.AttributeBuildConfig,
		dataBefore,
		dataAfter,
	)
	ginutils.OK(c, buildserializer.BuildConfigOutput{
		Data: new(buildserializer.BuildConfigDetailOutputObj).FromModel(dataAfter),
	})
}

// validateAppForConfigWrite 校验编辑权限并返回来源；非代码仓库来源请走整包更新
func (h *Handler) validateAppForConfigWrite(
	ctx context.Context, appID string,
) (*bkmsapp.Application, *imagebuild.BuildSource, error) {
	app, err := perm.ValidateAppByID(ctx, h.registry, appID, perm.TypeEdit)
	if err != nil {
		return nil, nil, err
	}
	if appruntime.IsHelmBasedType(app.Type) {
		return nil, nil, bkerrs.New(bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("this application type does not support managing build configurations"))
	}
	src, err := imagebuild.GetBuildSource(ctx, h.registry.DB, app.ID)
	if err != nil {
		return nil, nil, err
	}
	if src.SourceType != imagebuild.SourceTypeCodeRepository {
		return nil, nil, imagebuild.ErrMultipleConfigsUnsupported
	}
	return app, src, nil
}

// getDefaultBuildConfig 读默认配置供审计；无默认返回 nil
func (h *Handler) getDefaultBuildConfig(ctx context.Context, appID string) (*imagebuild.AppBuildConfig, error) {
	cfg, err := imagebuild.GetAppBuildConfig(ctx, h.registry.DB, appID)
	if pkgerrors.Is(err, imagebuild.ErrConfigNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, pkgerrors.Wrapf(err, "get app %s default build config", appID)
	}
	return cfg, nil
}

// ensureSourceRepositoryRegistered 登记代码库（无 CodeRepo 则跳过）
func (h *Handler) ensureSourceRepositoryRegistered(
	ctx context.Context, workspaceID string, src *imagebuild.BuildSource,
) error {
	if src.CodeRepo == nil {
		return nil
	}
	return h.ensureCodeRepositoryRegistered(ctx, workspaceID, &imagebuild.AppBuildConfig{
		SourceType: src.SourceType,
		CodeRepo:   &imagebuild.CodeRepoConfig{CodeRepo: *src.CodeRepo},
	})
}

func normalizeBuildConfigName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", bkerrs.New(bkerrs.ErrCodeInvalidArgument, i18n.Msg("build configuration name is required"))
	}
	return name, nil
}
