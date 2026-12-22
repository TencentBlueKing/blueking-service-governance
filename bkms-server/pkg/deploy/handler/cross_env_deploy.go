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
	"errors"

	"github.com/gin-gonic/gin"
	pkgerrors "github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/crossenv"
	crossenvapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/crossenv/apierrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
)

// CreateCrossEnvDeploy 跨环境部署
//
//	@ID				CreateCrossEnvDeploy
//	@Summary		跨环境部署
//	@Description	一次对 AppModel 应用的多个环境下发部署，按请求顺序逐环境返回结果。
//	@Description	参数不合法、应用不存在、无应用查看权限、非 AppModel 应用时整个请求失败；
//	@Description	单个环境校验或下发失败只记入该环境结果的 error，HTTP 状态码仍为 200。
//	@Tags			deploy
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string								true	"应用 ID"
//	@Param			body	body		serializer.CreateCrossEnvDeployInput	true	"跨环境部署请求"
//	@Success		200		{object}	serializer.CreateCrossEnvDeployOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/cross-env-deploys [post]
func (h *Handler) CreateCrossEnvDeploy(c *gin.Context) {
	var uriInput serializer.AppURIInput
	var input serializer.CreateCrossEnvDeployInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	if input.UpdateContent.RequiresImageTag() && input.ImageTag == "" {
		bkerrs.AbortWithErr(c, bkerrs.New(
			bkerrs.ErrCodeInvalidArgument, i18n.Msg("image tag is required when updating the image"),
		))
		return
	}
	envNames := lo.Map(input.Targets, func(t serializer.CrossEnvDeployTarget, _ int) string { return t.EnvName })
	if dups := lo.FindDuplicates(envNames); len(dups) > 0 {
		bkerrs.AbortWithErr(c, bkerrs.Errorf(
			bkerrs.ErrCodeInvalidArgument, i18n.Msg("duplicate target environment %s"), dups[0],
		))
		return
	}

	ctx := c.Request.Context()
	app, err := h.getCrossEnvDeployApp(ctx, uriInput.AppID)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	deployService, err := h.newAppModelDeployService()
	if err != nil {
		bkerrs.AbortInternal(c, pkgerrors.Wrap(err, "init appmodel deploy service"))
		return
	}
	targets := lo.Map(input.Targets, func(t serializer.CrossEnvDeployTarget, _ int) crossenv.Target {
		return crossenv.Target{EnvName: t.EnvName, Replicas: t.Replicas}
	})
	results := crossenv.NewService(h.registry.DB, deployService).
		Deploy(ctx, app, input.UpdateContent, input.ImageTag, targets)

	outputs := lo.Map(results, func(result crossenv.Result, _ int) *serializer.CrossEnvDeployEnvResult {
		return toCrossEnvDeployEnvResult(c, app, result)
	})
	ginutils.OK(c, serializer.CreateCrossEnvDeployOutput{
		Data: new(serializer.CrossEnvDeployOutputObj).FromResults(outputs),
	})
}

// CheckCrossEnvDeploy 跨环境部署预检查
//
//	@ID				CheckCrossEnvDeploy
//	@Summary		跨环境部署预检查
//	@Description	逐环境执行与跨环境部署下发前相同的校验，返回各环境能否按指定更新方式部署及原因；只读，不创建部署记录。
//	@Description	参数不合法、应用不存在、无应用查看权限、非 AppModel 应用时整个请求失败；
//	@Description	单个环境不可部署只记入该环境结果的 error，错误码与跨环境部署一致，HTTP 状态码仍为 200。
//	@Description	生产环境镜像晋级、集群组件、资源下发等只在下发时校验，预检查通过不代表一定下发成功。
//	@Tags			deploy
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string								true	"应用 ID"
//	@Param			body	body		serializer.CheckCrossEnvDeployInput	true	"跨环境部署预检查请求"
//	@Success		200		{object}	serializer.CheckCrossEnvDeployOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/cross-env-deploy-checks [post]
func (h *Handler) CheckCrossEnvDeploy(c *gin.Context) {
	var uriInput serializer.AppURIInput
	var input serializer.CheckCrossEnvDeployInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	if dups := lo.FindDuplicates(input.EnvNames); len(dups) > 0 {
		bkerrs.AbortWithErr(c, bkerrs.Errorf(
			bkerrs.ErrCodeInvalidArgument, i18n.Msg("duplicate target environment %s"), dups[0],
		))
		return
	}

	ctx := c.Request.Context()
	app, err := h.getCrossEnvDeployApp(ctx, uriInput.AppID)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 预检查不下发，不需要部署服务
	results := crossenv.NewService(h.registry.DB, nil).Check(ctx, app, input.UpdateContent, input.EnvNames)

	outputs := lo.Map(results, func(result crossenv.CheckResult, _ int) *serializer.CrossEnvDeployCheckEnvResult {
		return &serializer.CrossEnvDeployCheckEnvResult{
			EnvName:    result.EnvName,
			Deployable: result.Err == nil,
			ImageTag:   result.ImageTag,
			Error:      renderCrossEnvDeployEnvError(c, app, result.EnvName, result.Err),
		}
	})
	ginutils.OK(c, serializer.CheckCrossEnvDeployOutput{
		Data: serializer.CrossEnvDeployCheckOutputObj{Results: outputs},
	})
}

// getCrossEnvDeployApp 获取跨环境部署与预检查的应用：要求应用查看权限且为 AppModel 应用，
// 逐环境的部署权限在编排中校验
func (h *Handler) getCrossEnvDeployApp(ctx context.Context, appID string) (*bkmsapp.Application, error) {
	app, err := perm.ValidateAppByID(ctx, h.registry, appID, perm.TypeView)
	if err != nil {
		return nil, err
	}
	if !appruntime.IsAppModelType(app.Type) {
		return nil, bkerrs.New(bkerrs.ErrCodeInvalidRequest, i18n.Msg("this operation requires an AppModel app"))
	}
	return app, nil
}

// toCrossEnvDeployEnvResult 把单个环境的编排结果转换为输出
func toCrossEnvDeployEnvResult(
	c *gin.Context, app *bkmsapp.Application, result crossenv.Result,
) *serializer.CrossEnvDeployEnvResult {
	output := &serializer.CrossEnvDeployEnvResult{EnvName: result.EnvName, ImageTag: result.ImageTag}
	if result.Err == nil {
		output.Success = true
		output.DeployID = result.DeployID
		return output
	}
	output.Error = renderCrossEnvDeployEnvError(c, app, result.EnvName, result.Err)
	return output
}

// renderCrossEnvDeployEnvError 按全局错误的格式渲染单个环境的失败原因，跨环境部署与预检查共用，err 为 nil 时返回 nil。
// 逐环境失败不经过错误出口，内部错误在这里记录日志
func renderCrossEnvDeployEnvError(
	c *gin.Context, app *bkmsapp.Application, envName string, err error,
) *bkerrs.GinError {
	if err == nil {
		return nil
	}
	ginErr := bkerrs.RenderError(c, toCrossEnvDeployAPIError(err, app), crossenvapierrs.Rules)
	if ginErr.Code == bkerrs.ErrCodeInternalServerError {
		log.Errorf(c.Request.Context(), "cross env deploy app %s env %s failed: %v", app.ID, envName, err)
	}
	return ginErr
}

// toCrossEnvDeployAPIError 为需要 handler 定码的单环境错误包装 API 错误：无部署权限附带权限中心用户组，
// 下发失败与单环境部署接口的规则一致；其余错误交给 crossenvapierrs.Rules 与错误出口的规则定码
func toCrossEnvDeployAPIError(err error, app *bkmsapp.Application) error {
	if errors.Is(err, crossenv.ErrNoDeployEnvPerm) {
		return bkerrs.WrapIAMNoPermission(
			err, app.WorkspaceID, i18n.Msg("no permission to perform this operation on the environment"),
		)
	}
	var deployErr *crossenv.DeployError
	if errors.As(err, &deployErr) {
		return toAppModelDeployAPIError(deployErr.Err, app, deployErr.Env, "")
	}
	return err
}
