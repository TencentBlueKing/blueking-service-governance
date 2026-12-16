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
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/runtimemod/mods"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/lifecycle"
)

// CreateBKMSApp 创建 bkmsApp 应用。
//
//	@ID			CreateBKMSApp
//	@Summary	创建 bkmsApp 应用
//	@Tags		app
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string							true	"工作空间 ID"
//	@Param		body		body		serializer.CreateBKMSAppInput	true	"创建 bkmsApp 应用请求"
//	@Success	200			{object}	serializer.CreateAppOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/bkmsapps [post]
func (h *Handler) CreateBKMSApp(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	var input serializer.CreateBKMSAppInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	if err := h.checkAppCreatable(ctx, uriInput.WorkspaceID, input.Name); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	app := &bkmsapp.Application{
		ID:          input.ID,
		WorkspaceID: uriInput.WorkspaceID,
		Name:        input.Name,
		Type:        bkmsapp.AppTypeBKMSApp,
		Framework:   input.Framework,
		Language:    input.Language,
		DisplayName: input.Name,
		Creator:     auth.MustGetUser(ctx).ID,
		CreatedAt:   time.Now(),
	}
	h.createBKMSApp(c, app, input.ToCreateParams(), input.BuildConfig)
}

// createBKMSApp 执行 bkmsApp 参数校验、构建配置创建、应用模型落库与后续异步收尾；
// 供 CreateBKMSApp 与旧 POST /apps（type=trpc/taf）兼容入口共用。
func (h *Handler) createBKMSApp(
	c *gin.Context,
	app *bkmsapp.Application,
	params *lifecycle.CreateParams,
	buildConfigInput *serializer.BuildConfigInput,
) {
	ctx := c.Request.Context()
	// 写入构建配置前先校验，参数不合法时不留下任何数据
	if err := lifecycle.ValidateCreate(app, params); err != nil {
		bkerrs.AbortInvalidRequest(c, err, i18n.Msg("invalid bkmsApp configuration"))
		return
	}

	buildConfig, err := h.createBuildConfig(ctx, app, buildConfigInput)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	if err = lifecycle.NewService(h.registry.DB).Create(ctx, app, params); err != nil {
		bkerrs.AbortWithErr(
			c,
			errors.Wrap(err, "create bkmsApp"),
			bkerrs.WhenIs(
				lifecycle.ErrInvalidParams,
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("invalid bkmsApp configuration"),
			),
			bkerrs.WhenIs(
				appcfg.ErrInvalidConfigSpec,
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("invalid bkmsApp configuration"),
			),
		)
		return
	}

	h.onAppCreated(ctx, app, buildConfig)

	output := new(serializer.AppOutputObj).FromModel(app)
	output.Type = compatAppTypeForRequest(c.Request, app)
	ginutils.OK(c, serializer.CreateAppOutput{
		Data: output,
	})
}

// UpdateAppStartupConfig 修改 bkmsApp 应用的启动配置：启动命令、参数、脚本与框架扩展配置。
//
//	@ID			UpdateAppStartupConfig
//	@Summary	修改 bkmsApp 应用的启动配置
//	@Tags		app
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID	path		string									true	"应用 ID"
//	@Param		body	body		serializer.UpdateAppStartupConfigInput	true	"修改请求"
//	@Success	200		{object}	serializer.EmptyOutput
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/startup-config [put]
func (h *Handler) UpdateAppStartupConfig(c *gin.Context) {
	var uriInput serializer.AppURIInput
	var input serializer.UpdateAppStartupConfigInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := ginperm.ValidateAppByID(ctx, h.registry, uriInput.AppID, ginperm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	if app.Type != bkmsapp.AppTypeBKMSApp {
		bkerrs.AbortWithErr(c, bkerrs.Errorf(bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("app type %s does not support startup configuration"), app.Type))
		return
	}
	params, err := input.ToUpdateStartupConfigParams()
	if err != nil {
		bkerrs.AbortInvalidRequest(c, err, i18n.Msg("invalid startup configuration"))
		return
	}

	oldModel, newModel, err := lifecycle.NewService(h.registry.DB).UpdateStartupConfig(ctx, app, params)
	if err != nil {
		bkerrs.AbortWithErr(
			c,
			bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "update startup config"),
			bkerrs.WhenIs(
				lifecycle.ErrInvalidParams,
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("invalid startup configuration"),
			),
		)
		return
	}

	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeUpdate,
		audit.ResourceTypeApp,
		app.ID,
		audit.WithAttribute(audit.AttributeAppModel),
		audit.WithDataBefore(oldModel),
		audit.WithDataAfter(newModel),
		audit.WithWorkspaceID(app.WorkspaceID),
		audit.WithAppID(app.ID),
	)
	ginutils.OK(c, serializer.EmptyOutput{})
}

// GetAppRuntimeDefinitions 查询框架目录与能力矩阵。
//
//	@ID			GetAppRuntimeDefinitions
//	@Summary	查询框架目录与能力矩阵
//	@Tags		app
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Success	200	{object}	serializer.GetAppRuntimeDefinitionsOutput
//	@Router		/app-runtime-definitions [get]
func (h *Handler) GetAppRuntimeDefinitions(c *gin.Context) {
	matrix, err := mods.Matrix()
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "build runtime mod matrix"))
		return
	}
	ginutils.OK(c, serializer.GetAppRuntimeDefinitionsOutput{
		Data: new(serializer.AppRuntimeDefinitionsOutputObj).FromModel(appruntime.Catalog(), matrix),
	})
}

// GetAppRuntimeMods 查询应用的能力集合。
//
//	@ID			GetAppRuntimeMods
//	@Summary	查询应用的能力集合
//	@Tags		app
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID	path		string	true	"应用 ID"
//	@Success	200		{object}	serializer.GetAppRuntimeModsOutput
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/runtime-mods [get]
func (h *Handler) GetAppRuntimeMods(c *gin.Context) {
	var uriInput serializer.AppURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	app, err := ginperm.ValidateAppByID(c.Request.Context(), h.registry, uriInput.AppID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	ginutils.OK(c, serializer.GetAppRuntimeModsOutput{Data: mods.Of(app).Public()})
}
