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

// Package handler contains Gin handlers for app config file APIs.
package handler

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	pkgerrors "github.com/pkg/errors"
	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	appcfgapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg/apierrs"
	slz "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/runtimemod/mods"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/helmcore/arrangement"
)

var _ appcfg.Handler = (*Handler)(nil)

// Handler handles Gin app config file API requests.
type Handler struct {
	registry *storereg.Registry
}

// New creates a Handler.
func New(registry *storereg.Registry) *Handler {
	return &Handler{registry: registry}
}

func (h *Handler) configFiles() *appcfg.AppConfigFileStore {
	return store.Of(h.registry.DB, appcfg.AppConfigFileMeta)
}

func (h *Handler) configFileDefs() *appcfg.AppConfigFileDefStore {
	return store.Of(h.registry.DB, appcfg.AppConfigFileDefMeta)
}

// CreateAppConfigFile 创建一个应用配置文件。
// ⚠️ 存量接口：仅用于创建 framework 类型文件。创建 plain 文件或新的 framework 文件
// 请使用新接口 POST /app-config-file-defs。
//
//	@ID				CreateAppConfigFile
//	@Summary		创建一个应用配置文件
//	@Tags			app-config-files
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string								true	"应用 ID"
//	@Param			body	body		slz.CreateAppConfigFileInput	true	"创建应用配置文件请求"
//	@Success		200		{object}	slz.CreateAppConfigFileOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/app-config-files [post]
func (h *Handler) CreateAppConfigFile(c *gin.Context) {
	var uriInput slz.AppURIInput
	var input slz.CreateAppConfigFileInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ctx := c.Request.Context()
	app, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	baseID, err := h.validateBaseAppConfigFileID(ctx, app.ID, input.Type, input.BaseAppConfigFileID)
	if err != nil {
		bkerrs.AbortInvalidArg(
			c,
			err,
			i18n.Msg("the base file must be an existing normal config file of the current app"),
		)
		return
	}
	fileFormat := appcfg.FileFormat(input.FileFormat)
	sourceType := appcfg.ContentSourceType(input.ContentSourceType)
	bscpCfg, err := h.validateBSCPConfig(ctx, sourceType, input.BscpConfig, fileFormat)
	if err != nil {
		bkerrs.AbortWithErr(c, pkgerrors.Wrap(err, "validate BSCP config"), appcfgapierrs.BSCPConfigRules)
		return
	}
	envName := appcfg.EnvNameDefault
	if input.EnvName != nil {
		envName = *input.EnvName
	}
	creator := auth.MustGetUser(ctx).ID
	acfService := appcfg.NewAppConfigFileService(
		h.registry.DB,
	)
	params := appcfg.CreateCfgFileParams{
		AppID:               app.ID,
		EnvName:             envName,
		Name:                input.Name,
		Type:                appcfg.AppConfigFileType(input.Type),
		ContentSourceType:   sourceType,
		Format:              fileFormat,
		BaseAppConfigFileID: baseID,
		BSCPConfig:          bscpCfg,
		Creator:             creator,
		Description:         input.Description,
		ConfigKind:          appcfg.ConfigKindFramework,
		AppType:             app.Type,
		Framework:           mods.Of(app).Stack.Framework,
	}
	// 框架页按环境保存会带 overlay + envName。这里改挂到已有 def，避免 Create 再建一条孤儿 framework def。
	var obj *appcfg.AppConfigFile
	if appcfg.IsFrameworkEnvOverlayCreate(params) {
		attached, attachErr := acfService.AttachFrameworkEnvOverlay(ctx, params)
		if attachErr != nil {
			bkerrs.AbortWithErr(
				c,
				pkgerrors.Wrap(attachErr, "attaching framework env overlay"),
				appcfgapierrs.InvalidConfigSpec,
			)
			return
		}
		obj = &attached.AppConfigFile
	} else {
		obj, err = acfService.Create(ctx, params)
		if err != nil {
			bkerrs.AbortWithErr(
				c,
				pkgerrors.Wrap(err, "creating app config file"),
				appcfgapierrs.InvalidConfigSpec,
			)
			return
		}
	}
	h.addAppConfigFileAudit(ctx, app, obj.EnvName, audit.OperationTypeCreate, nil,
		buildAppConfigFileAuditData(obj, input.Name))
	ginutils.OK(c, slz.CreateAppConfigFileOutput{
		Item: new(slz.AppConfigFileOutputObj).FromModel(*obj, input.Name),
	})
}

// UpdateAppConfigFile 更新应用配置文件的 BSCP 绑定关系和 overlay base 引用。
//
// 职责说明：本接口只更新 file 级字段（baseAppConfigFileID、bscpConfig），不修改文件名。
// Helm 编辑表单改名称、基础 values 和 BSCP 时走 PUT /app-config-file-defs/:id/helm-file。
//
//   - def 级字段（名称 / mountDir / 环境策略等） → PUT /app-config-file-defs/:id
//
//   - 文件内容变更 → PUT /app-config-file-defs/:id/content
//
//   - BSCP 绑定 / overlay base 引用变更 → 本接口（PUT /app-config-files/:id）
//
//     @ID				UpdateAppConfigFile
//     @Summary		修改一个应用配置文件的基础属性
//     @Tags			app-config-files
//     @Accept			json
//     @Produce		json
//     @Security		BkUserInfo
//     @Security		BkUserCredential
//     @Param			appID	path		string								true	"应用 ID"
//     @Param			id		path		string								true	"应用配置文件 ID"
//     @Param			body	body		slz.UpdateAppConfigFileInput	true	"更新应用配置文件基础属性请求"
//     @Success		200		{object}	slz.UpdateAppConfigFileOutput
//     @Failure		400		{object}	bkerrs.GinErrorOutput
//     @Router			/apps/{appID}/app-config-files/{id} [put]
func (h *Handler) UpdateAppConfigFile(c *gin.Context) {
	var uriInput slz.AppConfigFileURIInput
	var input slz.UpdateAppConfigFileInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, acf, err := h.validateAndGetAppConfigFile(ctx, uriInput.AppID, uriInput.ID, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	oldAcf := *acf

	if input.BaseAppConfigFileID != "" {
		baseID, vErr := h.validateBaseAppConfigFileID(ctx, app.ID, string(acf.Type), input.BaseAppConfigFileID)
		if vErr != nil {
			bkerrs.AbortInvalidArg(
				c,
				vErr,
				i18n.Msg("the base file must be an existing normal config file of the current app"),
			)
			return
		}
		acf.BaseAppConfigFileID = baseID
	}

	if input.BscpConfig != nil {
		bscpCfg, vErr := h.validateBSCPConfig(ctx, acf.ContentSourceType, input.BscpConfig, acf.GetConfigFormat())
		if vErr != nil {
			bkerrs.AbortWithErr(c, pkgerrors.Wrap(vErr, "validate BSCP config"), appcfgapierrs.BSCPConfigRules)
			return
		}
		acf.BSCPConfig = bscpCfg
	}

	def, err := h.configFileDefs().GetByID(ctx, acf.DefID)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrap(err, "get config file def"))
		return
	}

	operator := auth.MustGetUser(ctx).ID
	acfService := appcfg.NewAppConfigFileService(
		h.registry.DB,
	)
	if err = acfService.UpdateFile(
		ctx, acf, def.Name, operator,
		appcfg.UpdateCfgFileOptions{
			OperationType:          appcfg.AppConfigFileVersionOperationTypeUpdate,
			Description:            input.Description,
			ExpectedCurrentVersion: input.CurrentVersion,
		},
	); err != nil {
		if errors.Is(err, appcfg.ErrAppConfigFileVersionConflict) {
			bkerrs.AbortWithErr(c, bkerrs.WrapAppConfigFileVersionConflict(err, app.ID, acf.ID.Hex()))
			return
		}
		bkerrs.AbortInternal(c, pkgerrors.Wrap(err, "create app config file version"))
		return
	}

	h.addAppConfigFileAudit(ctx, app, acf.EnvName, audit.OperationTypeUpdate,
		buildAppConfigFileAuditData(&oldAcf, def.Name),
		buildAppConfigFileAuditData(acf, def.Name),
	)
	ginutils.OK(c, slz.UpdateAppConfigFileOutput{
		Item: new(slz.AppConfigFileOutputObj).FromModel(*acf, def.Name),
	})
}

// ListAppConfigFiles 查看一个应用所有的应用配置文件列表。
// ⚠️ 存量接口：仅返回 framework 类型的配置文件，不包含 plain 文件。
// 查看所有类型的配置文件（含 plain）请使用新接口 GET /app-config-file-defs。
//
//	@ID				ListAppConfigFiles
//	@Summary		查看一个应用所有的应用配置文件列表
//	@Tags			app-config-files
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID		path		string	true	"应用 ID"
//	@Param			type		query		string	false	"按文件类型过滤，仅展示指定类型（normal/overlay）"
//	@Param			envName		query		string	false	"按环境名称过滤，可选。为空表示不过滤"
//	@Success		200			{object}	slz.ListAppConfigFilesOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/app-config-files [get]
func (h *Handler) ListAppConfigFiles(c *gin.Context) {
	var uriInput slz.AppURIInput
	var queryInput slz.ListAppConfigFilesQueryInput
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

	opts := []appcfg.AcfListOption{}
	if val := lo.FromPtr(queryInput.Type); val != "" {
		opts = append(opts, appcfg.AcfFilterType(val))
	}
	if val := lo.FromPtr(queryInput.EnvName); val != "" {
		opts = append(opts, appcfg.AcfFilterEnvName(val))
	}

	// 存量接口只返回 framework 类型，过滤掉 plain 文件。
	frameworkDefs, err := appcfg.ListDefsByApp(
		ctx,
		h.configFileDefs(),
		app.ID,
		appcfg.DefFilterConfigKind(appcfg.ConfigKindFramework),
	)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrap(err, "listing framework defs"))
		return
	}
	frameworkDefIDs := make([]bson.ObjectID, 0, len(frameworkDefs))
	for _, d := range frameworkDefs {
		frameworkDefIDs = append(frameworkDefIDs, d.ID)
	}
	if len(frameworkDefIDs) > 0 {
		opts = append(opts, appcfg.AcfFilterDefIDs(frameworkDefIDs))
	} else {
		// 没有 framework def，直接返回空列表
		ginutils.OK(c, slz.ListAppConfigFilesOutput{Items: []*slz.AppConfigFileOutputObj{}})
		return
	}

	appConfigFiles, err := appcfg.ListFiles(ctx, h.configFiles(), app.ID, opts...)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrap(err, "listing app config files"))
		return
	}

	// 批量查 def 获取 name 映射，并在上层按原 name 排序语义兼容老接口。
	defNameMap := make(map[bson.ObjectID]string)
	for _, acf := range appConfigFiles {
		if _, ok := defNameMap[acf.DefID]; !ok {
			if def, dErr := h.configFileDefs().GetByID(ctx, acf.DefID); dErr == nil {
				defNameMap[acf.DefID] = def.Name
			}
		}
	}
	sort.SliceStable(appConfigFiles, func(i, j int) bool {
		leftName := defNameMap[appConfigFiles[i].DefID]
		rightName := defNameMap[appConfigFiles[j].DefID]
		if leftName != rightName {
			return leftName < rightName
		}
		if !appConfigFiles[i].CreatedAt.Equal(appConfigFiles[j].CreatedAt) {
			return appConfigFiles[i].CreatedAt.Before(appConfigFiles[j].CreatedAt)
		}
		return appConfigFiles[i].ID.Hex() < appConfigFiles[j].ID.Hex()
	})
	items := make([]*slz.AppConfigFileOutputObj, 0, len(appConfigFiles))
	for _, acf := range appConfigFiles {
		items = append(items, new(slz.AppConfigFileOutputObj).FromModel(acf, defNameMap[acf.DefID]))
	}
	ginutils.OK(c, slz.ListAppConfigFilesOutput{Items: items})
}

// DeleteAppConfigFile 通过 ID 删除应用的一个应用配置文件。
// ⚠️ 存量接口：不允许删除 plain 环境实例。plain 文件的删除请使用
// DELETE /app-config-file-defs/:id（删除整个 def）或通过环境策略管理。
//
//	@ID				DeleteAppConfigFile
//	@Summary		通过 ID 删除应用的一个应用配置文件
//	@Tags			app-config-files
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string	true	"应用 ID"
//	@Param			id		path		string	true	"应用配置文件 ID"
//	@Success		200		{object}	slz.AppConfigFileEmptyOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/app-config-files/{id} [delete]
func (h *Handler) DeleteAppConfigFile(c *gin.Context) {
	var uriInput slz.AppConfigFileURIInput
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

	id, err := uriInput.AppConfigFileObjectID()
	if err != nil {
		bkerrs.AbortInvalidArg(c, err, i18n.Msg("invalid config file ID"))
		return
	}

	// 先查 def 获取 name
	defName := ""
	if acf, gErr := h.configFiles().GetByID(ctx, id); gErr == nil {
		if def, dErr := h.configFileDefs().GetByID(ctx, acf.DefID); dErr == nil {
			defName = def.Name
			// 禁止通过旧接口删除 plain 环境实例
			if def.ConfigKind == appcfg.ConfigKindPlain && acf.EnvName != appcfg.EnvNameDefault {
				bkerrs.AbortWithErr(c, bkerrs.Wrap(
					appcfg.ErrPlainEnvInstanceDeleteNotAllowed,
					bkerrs.ErrCodeInvalidArgument,
					i18n.Msg("plain environment instances cannot be deleted through this API"),
				))
				return
			}
		}
	}

	acfService := appcfg.NewAppConfigFileService(
		h.registry.DB,
	)
	oldAcf, err := acfService.DeleteFile(ctx, app.ID, id)
	if err != nil {
		bkerrs.AbortWithErr(c, pkgerrors.Wrapf(err, "deleting app config file %s", id.Hex()))
		return
	}

	h.addAppConfigFileAudit(
		ctx,
		app,
		oldAcf.EnvName,
		audit.OperationTypeDelete,
		buildAppConfigFileAuditData(oldAcf, defName),
		nil,
	)
	ginutils.OK(c, slz.AppConfigFileEmptyOutput{})
}

// GetAppConfigFileDetails 查看一个应用配置文件详情。
// ⚠️ 存量接口：返回 framework 文件的编辑视图。查看 def 视角的详情（含 plain）
// 请使用新接口 GET /app-config-file-defs/:id?envName=。
//
//	@ID				GetAppConfigFileDetails
//	@Summary		查看一个应用配置文件详情
//	@Tags			app-config-files
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string	true	"应用 ID"
//	@Param			id		path		string	true	"应用配置文件 ID"
//	@Success		200		{object}	slz.GetAppConfigFileDetailsOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/app-config-files/{id}/details [get]
func (h *Handler) GetAppConfigFileDetails(c *gin.Context) {
	var uriInput slz.AppConfigFileURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	_, acf, err := h.validateAndGetAppConfigFile(ctx, uriInput.AppID, uriInput.ID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	provider, err := appcfg.NewBaseContentProvider(
		h.registry.DB,
		acf,
	)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrap(err, "creating values file editor"))
		return
	}
	info, err := provider.GetInfo(ctx)
	if err != nil && !pkgerrors.Is(err, appcfg.ErrBaseContentEmpty) {
		bkerrs.AbortInternal(c, pkgerrors.Wrap(err, "getting base content info"))
		return
	}

	var baseContentInfo *slz.BaseContentInfoOutputObj
	if info != nil {
		baseContentInfo = &slz.BaseContentInfoOutputObj{
			HolderID:                info.HolderID.Hex(),
			HolderName:              info.HolderName,
			HolderContentSourceType: info.HolderContentSourceType,
			Content:                 info.Content,
			IsFromAnotherFile:       info.IsFromAnotherFile,
		}
	}

	editor, err := appcfg.NewAppConfigFileEditor(h.registry.DB, acf)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrap(err, "creating values file editor"))
		return
	}

	ginutils.OK(c, slz.GetAppConfigFileDetailsOutput{
		EditableContentField: string(editor.GetEditableContentField()),
		Content:              acf.Content,
		OverlayContent:       acf.OverlayContent,
		BaseContentInfo:      baseContentInfo,
		CurrentVersion:       acf.CurrentVersion,
		Updater:              acf.Updater,
		UpdatedAt:            acf.UpdatedAt.Format(time.RFC3339),
	})
}

// UpdateAppConfigFileContent 修改一个应用配置文件的 Content。
// ⚠️ 存量接口：仅供已有 framework normal 文件使用。新文件（含 plain）的内容变更
// 请使用新接口 PUT /app-config-file-defs/:id/content。
//
//	@ID				UpdateAppConfigFileContent
//	@Summary		修改一个应用配置文件的 Content
//	@Tags			app-config-files
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string										true	"应用 ID"
//	@Param			id		path		string										true	"应用配置文件 ID"
//	@Param			body	body		slz.UpdateAppConfigFileContentInput	true	"修改应用配置文件 Content 请求"
//	@Success		200		{object}	slz.UpdateAppConfigFileContentOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/app-config-files/{id}/content [put]
func (h *Handler) UpdateAppConfigFileContent(c *gin.Context) {
	var uriInput slz.AppConfigFileURIInput
	var input slz.UpdateAppConfigFileContentInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	output, err := h.updateContentOrOverlay(
		c.Request.Context(),
		uriInput.AppID,
		uriInput.ID,
		input.Content,
		appcfg.AppConfigFileTypeNormal,
		input.Description,
		input.CurrentVersion,
	)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ginutils.OK(c, *output)
}

// UpdateAppConfigFileOverlayContent 修改一个应用配置文件的 overlayContent。
// ⚠️ 存量接口：仅供已有 framework overlay 文件使用。新文件的内容变更
// 请使用新接口 PUT /app-config-file-defs/:id/content。
//
//	@ID				UpdateAppConfigFileOverlayContent
//	@Summary		修改一个应用配置文件的 overlayContent
//	@Tags			app-config-files
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string												true	"应用 ID"
//	@Param			id		path		string												true	"应用配置文件 ID"
//	@Param			body	body		slz.UpdateAppConfigFileOverlayContentInput	true	"overlayContent 请求"
//	@Success		200		{object}	slz.UpdateAppConfigFileContentOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/app-config-files/{id}/overlay-content [put]
func (h *Handler) UpdateAppConfigFileOverlayContent(c *gin.Context) {
	var uriInput slz.AppConfigFileURIInput
	var input slz.UpdateAppConfigFileOverlayContentInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	output, err := h.updateContentOrOverlay(
		c.Request.Context(),
		uriInput.AppID,
		uriInput.ID,
		input.OverlayContent,
		appcfg.AppConfigFileTypeOverlay,
		input.Description,
		input.CurrentVersion,
	)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ginutils.OK(c, *output)
}

// PreviewOverlayMerge 预览覆盖内容与基础配置文件合并的结果，不会保存任何变更。
// 适用于所有 overlay 场景（framework / Helm 等），base 文件的内容来源（local / BSCP）
// 由 BaseAppConfigFileID 对应记录自身的 ContentSourceType 决定，调用方无需感知。
//
//	@ID				PreviewOverlayMerge
//	@Summary		预览覆盖内容与基础配置文件合并的结果
//	@Tags			app-config-files
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string							true	"应用 ID"
//	@Param			id		path		string							true	"基础应用配置文件 ID"
//	@Param			body	body		slz.PreviewOverlayMergeInput	true	"预览 overlay 合并请求"
//	@Success		200		{object}	slz.PreviewOverlayMergeOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/app-config-files/{id}/preview-overlay-merge [post]
func (h *Handler) PreviewOverlayMerge(c *gin.Context) {
	var uriInput slz.AppConfigFileURIInput
	var input slz.PreviewOverlayMergeInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if _, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	baseID, err := uriInput.AppConfigFileObjectID()
	if err != nil {
		bkerrs.AbortInvalidArg(c, err, i18n.Msg("invalid config file ID"))
		return
	}
	baseFile, err := h.configFiles().GetByID(ctx, baseID)
	if err != nil {
		bkerrs.AbortWithErr(c, pkgerrors.Wrapf(err, "get base app config file %s", baseID.Hex()))
		return
	}

	virtualConfig := &appcfg.AppConfigFile{
		AppID: baseFile.AppID,
		Type:  appcfg.AppConfigFileTypeOverlay,
		VersionedContent: appcfg.VersionedContent{
			ContentSourceType:   appcfg.ContentSourceTypeLocal,
			BaseAppConfigFileID: &baseID,
			OverlayContent:      &input.OverlayContent,
			Format:              baseFile.GetConfigFormat(),
		},
	}
	if validateErr := validateFileContent(input.OverlayContent, baseFile.GetConfigFormat()); validateErr != nil {
		bkerrs.AbortInvalidArg(c, validateErr, i18n.Msg("overlay content is not valid YAML"))
		return
	}

	editor, err := appcfg.NewAppConfigFileEditor(
		h.registry.DB,
		virtualConfig,
	)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrap(err, "create editor"))
		return
	}
	compiledContent, err := editor.GetCompiledContent(ctx)
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrap(err, "compile content"))
		return
	}

	changes := make([]slz.OverlayChangeOutputObj, 0)
	if baseFile.GetConfigFormat() == appcfg.FileFormatYAML {
		provider, providerErr := appcfg.NewBaseContentProvider(h.registry.DB, virtualConfig)
		if providerErr != nil {
			bkerrs.AbortInternal(c, pkgerrors.Wrap(providerErr, "create base content provider"))
			return
		}
		info, infoErr := provider.GetInfo(ctx)
		baseContent := ""
		if infoErr != nil && !pkgerrors.Is(infoErr, appcfg.ErrBaseContentEmpty) {
			bkerrs.AbortInternal(c, pkgerrors.Wrap(infoErr, "get base content info"))
			return
		}
		if info != nil {
			baseContent = info.Content
		}
		diffs, diffErr := appcfg.DiffYAMLContent(baseContent, compiledContent)
		if diffErr != nil {
			bkerrs.AbortInternal(c, pkgerrors.Wrap(diffErr, "diff overlay merge result"))
			return
		}
		changes = toOverlayChangeOutputs(diffs)
	}

	ginutils.OK(c, slz.PreviewOverlayMergeOutput{
		Data:    compiledContent,
		Changes: changes,
	})
}

func toOverlayChangeOutputs(diffs []appcfg.OverlayChange) []slz.OverlayChangeOutputObj {
	out := make([]slz.OverlayChangeOutputObj, 0, len(diffs))
	for _, diff := range diffs {
		item := slz.OverlayChangeOutputObj{
			Path: diff.Path,
			Op:   string(diff.Op),
		}
		if diff.StartLine > 0 {
			start := diff.StartLine
			end := diff.EndLine
			if end < start {
				end = start
			}
			item.StartLine = &start
			item.EndLine = &end
		}
		out = append(out, item)
	}
	return out
}

// updateContentOrOverlay validates, compiles, and persists file content changes.
//
// - appID/id: identify the target app config file to load and permission-check.
// - fileType: selects whether the incoming payload should update `content` or `overlayContent`.
// - description/expectedCurrentVersion: participate in version creation when persisting changes.
func (h *Handler) updateContentOrOverlay(
	ctx context.Context,
	appID string,
	id string,
	content string,
	fileType appcfg.AppConfigFileType,
	description string,
	expectedCurrentVersion *int64,
) (*slz.UpdateAppConfigFileContentOutput, error) {
	if fileType != appcfg.AppConfigFileTypeNormal && fileType != appcfg.AppConfigFileTypeOverlay {
		return nil, bkerrs.Errorf(bkerrs.ErrCodeInternalServerError, "invalid values file type: %s", fileType)
	}
	app, acf, err := h.validateAndGetAppConfigFile(ctx, appID, id, perm.TypeEdit)
	if err != nil {
		return nil, err
	}
	oldAcf := *acf

	if validateErr := validateFileContent(content, acf.GetConfigFormat()); validateErr != nil {
		return nil, bkerrs.Wrap(
			validateErr,
			bkerrs.ErrCodeInvalidArgument,
			i18n.Msg("config file content is not valid YAML"),
		)
	}

	editor, err := appcfg.NewAppConfigFileEditor(h.registry.DB, acf)
	if err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "creating values file editor")
	}

	if fileType == appcfg.AppConfigFileTypeNormal {
		err = editor.SetContent(content)
	} else {
		err = editor.SetOverlayContent(content)
	}
	if err != nil {
		return nil, bkerrs.Wrap(
			err,
			bkerrs.ErrCodeInvalidArgument,
			i18n.Msg("this API cannot update the selected config file"),
		)
	}

	compiledContent, err := editor.GetCompiledContent(ctx)
	if err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "compiling new content")
	}

	arranger := arrangement.NewAppArranger()
	validatedRet, err := arranger.ValidateFileContent(ctx, app, []byte(compiledContent), acf.GetConfigFormat())
	if err != nil {
		return nil, bkerrs.Wrap(
			err,
			bkerrs.ErrCodeInvalidArgument,
			i18n.Msg("config file content is invalid"),
		)
	}

	operator := auth.MustGetUser(ctx).ID
	if err = h.persistContentUpdate(
		ctx,
		app,
		&oldAcf,
		acf,
		operator,
		description,
		expectedCurrentVersion,
	); err != nil {
		return nil, err
	}

	return &slz.UpdateAppConfigFileContentOutput{
		CompiledContent: compiledContent,
		ArrgData: &slz.ValidateArrgValuesYAMLOutputObj{
			WorkloadImage: &slz.ArrgResultItemOutputObj{
				Status:        string(validatedRet.WorkloadImage.Status),
				SkippedReason: validatedRet.WorkloadImage.SkippedReason,
			},
			IngressDomain: &slz.ArrgResultItemOutputObj{
				Status:        string(validatedRet.IngressDomain.Status),
				SkippedReason: validatedRet.IngressDomain.SkippedReason,
			},
		},
	}, nil
}

// persistContentUpdate 保存文件内容变更的版本记录并写入审计日志。
func (h *Handler) persistContentUpdate(
	ctx context.Context,
	app *bkmsapp.Application,
	oldAcf *appcfg.AppConfigFile,
	acf *appcfg.AppConfigFile,
	operator, description string,
	expectedCurrentVersion *int64,
) error {
	// TODO: 老接口 Name 从 def 获取，迁移后可简化
	defName := ""
	if def, dErr := h.configFileDefs().GetByID(ctx, acf.DefID); dErr == nil {
		defName = def.Name
	}
	acfService := appcfg.NewAppConfigFileService(
		h.registry.DB,
	)
	if err := acfService.UpdateFile(
		ctx, acf, defName, operator,
		appcfg.UpdateCfgFileOptions{
			OperationType:          appcfg.AppConfigFileVersionOperationTypeUpdate,
			Description:            description,
			ExpectedCurrentVersion: expectedCurrentVersion,
		},
	); err != nil {
		if errors.Is(err, appcfg.ErrAppConfigFileVersionConflict) {
			return bkerrs.WrapAppConfigFileVersionConflict(err, app.ID, acf.ID.Hex())
		}
		return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "create app config file version")
	}
	h.addAppConfigFileAudit(
		ctx, app, acf.EnvName, audit.OperationTypeUpdate,
		buildAppConfigFileAuditData(oldAcf, defName),
		buildAppConfigFileAuditData(acf, defName),
	)
	return nil
}
