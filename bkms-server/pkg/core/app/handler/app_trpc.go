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

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/runtimemod/mods"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	trpcapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/framework/trpc"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/lifecycle"
)

func (h *Handler) newTrpcService() *trpcapp.Service {
	return trpcapp.NewService(h.registry.DB)
}

// UpdateAppTrpcSpec 更新应用 Trpc 配置。
//
//	@ID			UpdateAppTrpcSpec
//	@Summary	更新应用 Trpc 配置
//	@Tags		app
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID	path		string								true	"应用 ID"
//	@Param		body	body		serializer.UpdateAppModelSpecInput	true	"更新 Trpc 配置请求"
//	@Success	200		{object}	serializer.EmptyOutput
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Failure	409		{object}	bkerrs.GinErrorOutput	"文件名和挂载目录已存在，details.code=APP_CONFIG_FILE_MOUNT_IDENTITY_CONFLICT"
//	@Router		/apps/{appID}/trpc-spec [put]
func (h *Handler) UpdateAppTrpcSpec(c *gin.Context) {
	obs := ginutils.BeginDeprecatedRoute(c, "PUT /apps/:appID/trpc-spec", "/apps/:appID/startup-config")
	defer obs.Finish()

	var uriInput serializer.AppURIInput
	var input serializer.UpdateAppModelSpecInput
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
	obs.SetApp(app.WorkspaceID, app.ID)

	// 按框架校验匹配，允许 bkmsApp（framework=trpc）软过渡
	if !appruntime.IsAppModelType(app.Type) || mods.Of(app).Stack.Framework != appruntime.FrameworkTRPC {
		bkerrs.AbortWithErr(c, bkerrs.New(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("only tRPC apps support tRPC configuration"),
		))
		return
	}

	if input.AppModelSpec == nil || input.AppModelSpec.TrpcSpec == nil {
		bkerrs.AbortWithErr(c, bkerrs.New(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("appModelSpec.trpcSpec is required"),
		))
		return
	}

	spec := input.AppModelSpec.TrpcSpec
	// 软过渡与新模型一致：禁止通过 spec 接口修改语言
	currentLang := mods.Of(app).Stack.Language
	if currentLang != "" && spec.Language != "" && spec.Language != currentLang {
		bkerrs.AbortWithErr(c, bkerrs.New(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("changing app language is not supported"),
		))
		return
	}

	if app.Type == bkmsapp.AppTypeBKMSApp {
		err = h.updateBKMSAppViaLegacySpec(
			ctx, app, appruntime.FrameworkTRPC, input.AppModelSpec, spec.FileName, spec.FilePath,
		)
	} else {
		// 兼容 M8 回填前尚未迁移的存量 type=trpc 应用
		err = h.updateTrpcApp(ctx, app, input.AppModelSpec)
	}
	if err != nil {
		bkerrs.AbortWithErr(
			c,
			bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "update tRPC app"),
			mountIdentityConflictRule(app.ID, spec.FileName, spec.FilePath),
			bkerrs.WhenIs(
				appcfg.ErrInvalidConfigSpec,
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("invalid tRPC configuration"),
			),
			bkerrs.WhenIs(
				lifecycle.ErrInvalidParams,
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("invalid tRPC configuration"),
			),
		)
		return
	}

	ginutils.OK(c, serializer.EmptyOutput{})
}

// updateBKMSAppViaLegacySpec 将旧 trpc-spec / taf-spec 修改请求软过渡到 bkmsApp 新模型：
// 启动字段转发给 lifecycle.UpdateStartupConfig（不回写旧 TrpcConfig / TafConfig），
// 携带的框架文件挂载变更按现行 app_config_file_defs 规则同步。
func (h *Handler) updateBKMSAppViaLegacySpec(
	ctx context.Context,
	app *bkmsapp.Application,
	framework string,
	input *serializer.AppModelSpecInput,
	fileName, filePath string,
) error {
	if err := lifecycle.ValidateStack(app); err != nil {
		return err
	}
	if fileName != "" || filePath != "" {
		cfgSvc := appcfg.NewAppConfigFileService(h.registry.DB)
		if err := cfgSvc.SyncFrameworkFileLocation(ctx, app.ID, framework, fileName, filePath); err != nil {
			return errors.Wrapf(err, "sync framework file location for app %s", app.ID)
		}
	}

	oldModel, newModel, err := lifecycle.NewService(h.registry.DB).UpdateStartupConfig(
		ctx,
		app,
		&lifecycle.UpdateStartupConfigParams{
			Command:   input.Command,
			Args:      input.Args,
			ShCommand: input.ShCommand,
		},
	)
	if err != nil {
		return errors.Wrapf(err, "update startup config for app %s", app.ID)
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
	return nil
}

// updateTrpcApp 更新存量旧 type=trpc 应用（handler 层，负责参数转换和审计）
func (h *Handler) updateTrpcApp(
	ctx context.Context,
	app *bkmsapp.Application,
	input *serializer.AppModelSpecInput,
) error {
	// 参数转换
	params := input.ToTrpcUpdateParams()

	// 调用 trpc 服务
	oldModel, newModel, err := h.newTrpcService().Update(ctx, app, params)
	if err != nil {
		return err
	}

	// 审计（在 handler 层处理）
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
	return nil
}

// mountIdentityConflictRule 把配置文件定义重复映射为带挂载信息详情的冲突错误，tRPC 与 TAF 应用共用
func mountIdentityConflictRule(appID, fileName, filePath string) bkerrs.Rule {
	return bkerrs.WhenIsFunc(appcfg.ErrAppConfigFileDefAlreadyExists, func(err error) *bkerrs.Error {
		return bkerrs.WrapAppConfigFileMountIdentityConflict(err, appID, fileName, filePath)
	})
}
