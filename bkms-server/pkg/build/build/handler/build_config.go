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

	buildserializer "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/build/serializer"
	imagebuild "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/build/image"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
)

// buildConfigRules 把构建配置管理的业务错误映射成接口错误；名称重复由 store 报为 409，无需映射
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
//	@Failure		404		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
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

// UpdateBuildSource 修改应用构建来源。
//
// 只修改代码仓库来源的代码库，对应用的全部构建配置生效。切换来源类型、修改流水线来源，
// 以及 Helm / Agones 应用，使用 PUT /apps/{appID}/build-configs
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
//	@Failure		404		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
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
	src, err := buildSourceFromInput(app.ID, input)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 先在蓝盾登记代码库，失败时本次修改整体不生效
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
	// 只改了来源上的代码库，配置内容不变；用已读的 srcAfter 叠到 dataBefore 上构造审计 after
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
//	@Failure		404		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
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
//	@Failure		404			{object}	bkerrs.GinErrorOutput
//	@Failure		500			{object}	bkerrs.GinErrorOutput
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

	cfg, err := imagebuild.GetAppBuildConfigByID(ctx, h.registry.DB, app.ID, uriInput.ObjectID())
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	ginutils.OK(
		c,
		buildserializer.BuildConfigOutput{Data: new(buildserializer.BuildConfigDetailOutputObj).FromModel(cfg)},
	)
}

// CreateBuildConfig 新增应用构建配置。
//
// 只有代码仓库来源支持多份配置。不支持 Helm / Agones 应用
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
//	@Failure		404		{object}	bkerrs.GinErrorOutput
//	@Failure		409		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-configs [post]
func (h *Handler) CreateBuildConfig(c *gin.Context) {
	var uriInput buildserializer.AppURIInput
	var input buildserializer.SaveBuildConfigInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		bkerrs.AbortWithErr(c, errBuildConfigNameRequired())
		return
	}

	ctx := c.Request.Context()
	app, src, err := h.validateAppForConfigWrite(ctx, uriInput.AppID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	cfg, err := appBuildConfigFromContent(src, input.BuildConfigContentInput)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	cfg.ConfigName = name
	if err = h.validatePlatformBuildImages(ctx, app, cfg); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	if err = imagebuild.CreateBuildConfig(ctx, h.registry.DB, cfg, auth.MustGetUser(ctx).ID); err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}

	h.schedulePersistCustomImages(ctx, app, cfg)
	h.recordBuildConfigOperation(ctx, app, audit.OperationTypeCreate, audit.AttributeBuildConfig, nil, cfg)
	ginutils.OK(
		c,
		buildserializer.BuildConfigOutput{Data: new(buildserializer.BuildConfigDetailOutputObj).FromModel(cfg)},
	)
}

// UpdateBuildConfigByID 编辑应用构建配置。
//
// 只修改这份配置自己的名称与内容，不修改构建来源。不支持 Helm / Agones 应用
//
//	@ID				UpdateBuildConfigByID
//	@Summary		编辑应用构建配置
//	@Tags			builds
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID		path		string							true	"应用 ID"
//	@Param			configID	path		string							true	"构建配置 ID"
//	@Param			body		body		buildserializer.SaveBuildConfigInput	true	"编辑构建配置请求"
//	@Success		200			{object}	buildserializer.BuildConfigOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Failure		404			{object}	bkerrs.GinErrorOutput
//	@Failure		409			{object}	bkerrs.GinErrorOutput
//	@Failure		500			{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-configs/{configID} [put]
func (h *Handler) UpdateBuildConfigByID(c *gin.Context) {
	var uriInput buildserializer.BuildConfigURIInput
	var input buildserializer.SaveBuildConfigInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, src, err := h.validateAppForConfigWrite(ctx, uriInput.AppID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	dataBefore, err := imagebuild.GetAppBuildConfigByID(ctx, h.registry.DB, app.ID, uriInput.ObjectID())
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		bkerrs.AbortWithErr(c, errBuildConfigNameRequired())
		return
	}
	cfg, err := appBuildConfigFromContent(src, input.BuildConfigContentInput)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	cfg.ConfigID, cfg.ConfigName = dataBefore.ConfigID, name
	if err = h.validatePlatformBuildImages(ctx, app, cfg); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	if err = imagebuild.UpdateBuildConfig(ctx, h.registry.DB, cfg, auth.MustGetUser(ctx).ID); err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	cfg.Creator, cfg.CreatedAt = dataBefore.Creator, dataBefore.CreatedAt

	h.schedulePersistCustomImages(ctx, app, cfg)
	h.recordBuildConfigOperation(ctx, app, audit.OperationTypeUpdate, audit.AttributeBuildConfig, dataBefore, cfg)
	ginutils.OK(
		c,
		buildserializer.BuildConfigOutput{Data: new(buildserializer.BuildConfigDetailOutputObj).FromModel(cfg)},
	)
}

// CloneBuildConfig 克隆应用构建配置。
//
// 复制名称与默认标记以外的全部内容，新配置不是默认配置。不支持 Helm / Agones 应用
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
//	@Failure		404			{object}	bkerrs.GinErrorOutput
//	@Failure		409			{object}	bkerrs.GinErrorOutput
//	@Failure		500			{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/build-configs/{configID}/clone [post]
func (h *Handler) CloneBuildConfig(c *gin.Context) {
	var uriInput buildserializer.BuildConfigURIInput
	var input buildserializer.CloneBuildConfigInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		bkerrs.AbortWithErr(c, errBuildConfigNameRequired())
		return
	}

	ctx := c.Request.Context()
	app, _, err := h.validateAppForConfigWrite(ctx, uriInput.AppID)
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}
	origin, err := imagebuild.GetAppBuildConfigByID(ctx, h.registry.DB, app.ID, uriInput.ObjectID())
	if err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}

	cfg := *origin
	cfg.ConfigName = name
	if err = imagebuild.CreateBuildConfig(ctx, h.registry.DB, &cfg, auth.MustGetUser(ctx).ID); err != nil {
		bkerrs.AbortWithErr(c, err, buildConfigRules)
		return
	}

	h.recordBuildConfigOperation(ctx, app, audit.OperationTypeCreate, audit.AttributeBuildConfig, nil, &cfg)
	ginutils.OK(
		c,
		buildserializer.BuildConfigOutput{Data: new(buildserializer.BuildConfigDetailOutputObj).FromModel(&cfg)},
	)
}

// DeleteBuildConfig 删除应用构建配置。
//
// 默认配置不能删除。不支持 Helm / Agones 应用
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
//	@Failure		404	{object}	bkerrs.GinErrorOutput
//	@Failure		500	{object}	bkerrs.GinErrorOutput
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
	dataBefore, err := imagebuild.GetAppBuildConfigByID(ctx, h.registry.DB, app.ID, uriInput.ObjectID())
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

// SetDefaultBuildConfig 设置应用默认构建配置。
//
// 已经是默认配置时报错。不支持 Helm / Agones 应用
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
//	@Failure		404			{object}	bkerrs.GinErrorOutput
//	@Failure		500			{object}	bkerrs.GinErrorOutput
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

	dataAfter, err := imagebuild.GetAppBuildConfigByID(ctx, h.registry.DB, app.ID, uriInput.ObjectID())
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

// validateAppForConfigWrite 校验应用编辑权限，并返回应用的构建来源。配置管理接口只支持代码仓库来源；
// Helm / Agones 应用与流水线来源只有一份配置，继续使用整包更新接口修改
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
		return nil, nil, errSourceUnsupported()
	}
	return app, src, nil
}

// getDefaultBuildConfig 读取应用当前的默认配置，供操作记录使用；应用没有默认配置时返回 nil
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

// ensureSourceRepositoryRegistered 在蓝盾登记构建来源的代码库，流水线来源不需要登记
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

func errBuildConfigNameRequired() error {
	return bkerrs.New(bkerrs.ErrCodeInvalidArgument, i18n.Msg("build configuration name is required"))
}
