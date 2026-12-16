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
	"github.com/gin-gonic/gin"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/runtimemod/mods"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/lifecycle"
)

// UpdateAppTafSpec 更新应用 Taf 配置。
//
//	@ID				UpdateAppTafSpec
//	@Summary		更新应用 Taf 配置
//	@Description	已废弃，请改用 PUT /apps/{appID}/startup-config 和框架配置文件定义接口
//	@Deprecated
//	@Tags			app
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string								true	"应用 ID"
//	@Param			body	body		serializer.UpdateAppModelSpecInput	true	"更新 Taf 配置请求"
//	@Success		200		{object}	serializer.EmptyOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Failure		409		{object}	bkerrs.GinErrorOutput	"文件名和挂载目录已存在，details.code=APP_CONFIG_FILE_MOUNT_IDENTITY_CONFLICT"
//	@Router			/apps/{appID}/taf-spec [put]
func (h *Handler) UpdateAppTafSpec(c *gin.Context) {
	obs := ginutils.BeginDeprecatedRoute(c, "PUT /apps/:appID/taf-spec", "/apps/:appID/startup-config")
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

	// 按框架校验匹配，同时兼容 bkmsApp（framework=taf）与尚未迁移的存量 type=taf 应用
	if !appruntime.IsAppModelType(app.Type) || mods.Of(app).Stack.Framework != appruntime.FrameworkTAF {
		bkerrs.AbortWithErr(c, bkerrs.New(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("only TAF apps support TAF configuration"),
		))
		return
	}

	if input.AppModelSpec == nil || input.AppModelSpec.TafSpec == nil {
		bkerrs.AbortWithErr(c, bkerrs.New(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("appModelSpec.tafSpec is required"),
		))
		return
	}

	spec := input.AppModelSpec.TafSpec
	//nolint:staticcheck // 旧 taf-spec 接口兼容路径
	if err = h.updateSpecCompat(ctx, app, input.AppModelSpec.ToTafSpecCompatParams()); err != nil {
		bkerrs.AbortWithErr(
			c,
			bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "update TAF app"),
			mountIdentityConflictRule(app.ID, spec.FileName, spec.FilePath),
			bkerrs.WhenIs(
				appcfg.ErrInvalidConfigSpec,
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("invalid TAF configuration"),
			),
			bkerrs.WhenIs(
				lifecycle.ErrInvalidParams,
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("invalid TAF configuration"),
			),
		)
		return
	}

	ginutils.OK(c, serializer.EmptyOutput{})
}
