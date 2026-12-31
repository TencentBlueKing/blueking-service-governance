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
	"github.com/samber/lo"
	"github.com/spf13/cast"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/capability/apmservicename"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/customrole"
	appmodeldeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	bkmapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkmonitor"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	bkmmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appmodel"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appspec"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars"
	slz "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/networking/serializer"
)

// GetApmServiceName 获取 Apm 服务名称
//
//	@ID			GetApmServiceName
//	@Summary	获取应用环境的 APM 服务名称
//	@Tags		bkintegrations-bkmonitor
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID		path		string	true	"应用 ID"
//	@Param		envName		path		string	true	"环境名称"
//	@Success	200			{object}	serializer.GetApmServiceNameResp
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Failure	404			{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/envs/{envName}/bkmonitor/apm-service-name [get]
func (h *Handler) GetApmServiceName(c *gin.Context) {
	var uriInput serializer.AppEnvURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, env, err := ginperm.ValidateAppEnvByName(ctx, h.registry, uriInput.AppID, uriInput.EnvName, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	appModel, err := store.Of(h.registry.DB, appmodel.AppModelMeta).Get(ctx, appmodel.ByApp(app.ID))
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get app model"))
		return
	}
	appModel, _, err = appspec.ModelForEnv(
		ctx, h.registry.DB, app.ID, env.Name, appModel,
	)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "apply environment app spec"))
		return
	}

	cfgProvider := appcfg.NewMountableFileProvider(
		h.registry.DB,
	)
	frameworkFile, err := cfgProvider.GetFrameworkMountableFile(ctx, app.ID, env.Name)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get environment content"))
		return
	}

	appEnvVars, err := envvars.BuildAppEnvVars(
		ctx, app, appModel, env,
		envvars.NewUnifiedEnvVarsReader(
			h.registry.DB,
			h.registry.AppDepsVarReader,
			h.registry.PolarisVarReader,
		),
	)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "build app environment variables"))
		return
	}

	serviceName, svcErr := bkmmodel.GetApmServiceName(app, frameworkFile.Content, appEnvVars.ToMap())
	if svcErr != nil {
		log.Errorf(ctx, "get apm service name error for app %s env %s: %v", app.ID, env.Name, svcErr)
		if errors.Is(svcErr, apmservicename.ErrConfigMissing) {
			bkerrs.AbortWithErr(c, bkerrs.WrapAPMConfigMissing(svcErr, app.ID, env.Name))
			return
		}
		bkerrs.AbortInternal(c, errors.Wrapf(svcErr, "resolve apm service name for app %s env %s", app.ID, env.Name))
		return
	}

	ginutils.OK(
		c,
		&serializer.GetApmServiceNameResp{Data: &serializer.GetApmServiceNameOutput{ServiceName: serviceName}},
	)
}

// ListApms 从蓝鲸监控 API 获取该工作空间的所有 Apm 详情
//
//	@ID			ListApms
//	@Summary	获取工作空间下的 APM 列表
//	@Tags		bkintegrations-bkmonitor
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Success	200			{object}	serializer.ListApmsResp
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/bkmonitor/apms [get]
func (h *Handler) ListApms(c *gin.Context) {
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

	client, err := bkmapi.NewMonitorClient(auth.MustGetUser(ctx).ID)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "new bkmonitor client"))
		return
	}

	resp, err := client.ListApmApp(ctx, cast.ToInt64(ws.BkSystems.BkMonitorProjectID))
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "list apm apps"))
		return
	}

	envList, err := store.Of(h.registry.DB, envmodel.EnvMeta).
		List(ctx, envmodel.StdEnvsIn(ws.ID), envmodel.NewestFirst())
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	envMap := lo.SliceToMap(envList, func(item envmodel.Environment) (string, envmodel.Environment) {
		return item.Name, item
	})

	apmMap, err := bkmmodel.GetApmIDMap(ctx, h.registry.DB, ws.ID)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "list apm from store"))
		return
	}

	results := lo.Map(resp, func(item *bkmapi.ApmApp, _ int) *serializer.ApmOutput {
		data := &serializer.ApmOutput{
			ApmID:       item.ID,
			Type:        bkmmodel.ApmTypeCustom,
			BkBizID:     item.BkBizID,
			Token:       item.Token,
			Name:        item.AppName,
			Description: item.Description,
			Creator:     item.Creator,
		}
		createdAt := cast.ToTime(item.CreatedAt)
		if !createdAt.IsZero() {
			data.CreatedAt = &createdAt
		}
		if envData, ok := envMap[data.Name]; ok {
			data.Type = envData.Type
		}
		if storedApm, ok := apmMap[item.ID]; ok {
			data.AssociatedEnvs = lo.Map(
				storedApm.AssociatedEnvs,
				func(info bkmmodel.EnvInfo, _ int) *serializer.ApmEnvInfoOutput {
					return new(serializer.ApmEnvInfoOutput).FromModel(info)
				},
			)
		}
		data.MetricEnabled = item.IsEnabledMetric
		data.TraceEnabled = item.IsEnabledTrace
		data.LogEnabled = item.IsEnabledLog
		data.ProfilingEnabled = item.IsEnabledProfiling
		return data
	})

	ginutils.OK(c, &serializer.ListApmsResp{Data: &serializer.ListApmOutput{
		Count:   int64(len(results)),
		Results: results,
	}})
}

// CreateEnvApm 为环境创建 APM 并绑定
//
//	@ID				CreateEnvApm
//	@Summary		为环境创建 APM 并绑定
//	@Description	仅支持标准环境，特性环境只能绑定其来源环境的 APM
//	@Tags			bkintegrations-bkmonitor
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			envID	path		string	true	"环境 ID"
//	@Success		200		{object}	serializer.CreateEnvApmResp
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/envs/{envID}/bkmonitor/apms [post]
func (h *Handler) CreateEnvApm(c *gin.Context) {
	var uriInput serializer.EnvURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	env, err := ginperm.ValidateEnvByID(ctx, h.registry, uriInput.EnvID, ginperm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	if env.IsFeatureEnv() {
		bkerrs.AbortWithErr(c, bkerrs.Errorf(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("feature environment %s can only be bound to the APM of its source environment"),
			env.Name,
		))
		return
	}

	ws, err := h.workspaces().Get(ctx, workspace.ByWorkspaceID(env.WorkspaceID))
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get workspace"))
		return
	}
	if ws.BkSystems.BkMonitorProjectID == "" {
		bkerrs.AbortWithErr(
			c,
			bkerrs.Errorf(bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("bk monitor project is not ready for workspace %s"), ws.ID),
		)
		return
	}

	apmSvc := bkmmodel.NewApmService(storereg.G().DB)
	apm, err := apmSvc.CreateAndBindToEnv(
		ctx,
		env.ID,
		env.Name,
		ws.BkSystems.BkBCSProjectCode,
		bkmmodel.CreateApmInstParams{
			WorkspaceID:  ws.ID,
			Username:     auth.MustGetUser(ctx).ID,
			BkmProjectID: cast.ToInt64(ws.BkSystems.BkMonitorProjectID),
		},
	)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "create and bind apm to environment"))
		return
	}
	// APM 已经绑定成功，这里失败只记录日志，重新保存覆盖该环境的自定义角色即可补齐
	if rErr := customrole.ReapplyEnvApm(ctx, h.registry.DB, perm.NewManager(), env); rErr != nil {
		log.Errorf(ctx, "reapply custom roles covering env %s/%s failed: %v", env.WorkspaceID, env.Name, rErr)
	}

	// APM 创建成功后，异步将 workspace 下 admin/sre 人员同步到新告警组
	go bkmmodel.NewUserGroupService(storereg.G().DB).SyncMembersForEnvWithRetry(
		context.WithoutCancel(ctx), ws, env.Name, auth.MustGetUser(ctx).ID,
	)

	ginutils.OK(c, &serializer.CreateEnvApmResp{Data: &serializer.ApmOutput{
		ApmID: apm.ApmID,
		Token: apm.Token,
		Name:  apm.Name,
		AssociatedEnvs: lo.Map(apm.AssociatedEnvs, func(info bkmmodel.EnvInfo, _ int) *serializer.ApmEnvInfoOutput {
			return new(serializer.ApmEnvInfoOutput).FromModel(info)
		}),
	}})
}

// BindApmToEnv 将环境绑定到指定 APM 上
//
//	@ID				BindApmToEnv
//	@Summary		将环境绑定到指定 APM
//	@Description	特性环境只能绑定其来源环境的 APM
//	@Tags			bkintegrations-bkmonitor
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			envID	path		string	true	"环境 ID"
//	@Param			apmID	path		string	true	"APM ID"
//	@Success		200		{object}	serializer.EmptyOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/envs/{envID}/bkmonitor/apms/{apmID} [put]
func (h *Handler) BindApmToEnv(c *gin.Context) {
	var uriInput serializer.EnvApmURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	env, err := ginperm.ValidateEnvByID(ctx, h.registry, uriInput.EnvID, ginperm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	if env.IsFeatureEnv() {
		if err = h.checkFeatureEnvApm(ctx, env, cast.ToInt64(uriInput.ApmID)); err != nil {
			bkerrs.AbortWithErr(c, err)
			return
		}
	}

	ws, err := h.workspaces().Get(ctx, workspace.ByWorkspaceID(env.WorkspaceID))
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get workspace"))
		return
	}

	apmSvc := bkmmodel.NewApmService(storereg.G().DB)
	apm, err := apmSvc.Get(
		ctx,
		cast.ToInt64(uriInput.ApmID),
		bkmmodel.CreateApmInstParams{
			WorkspaceID:  env.WorkspaceID,
			Username:     auth.MustGetUser(ctx).ID,
			BkmProjectID: cast.ToInt64(ws.BkSystems.BkMonitorProjectID),
		},
	)
	if err != nil {
		bkerrs.AbortWithErr(
			c,
			bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "get or create apm"),
			bkerrs.WhenIs(
				bkmapi.ErrApmAppNotFound,
				bkerrs.ErrCodeInvalidArgument,
				i18n.Msg("APM app %d not found in BK-Monitor"),
				cast.ToInt64(uriInput.ApmID),
			),
		)
		return
	}

	if err = apmSvc.BindToEnv(ctx, apm, env.ID, env.Name); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "bind apm to environment"))
		return
	}
	// 环境改绑 APM 应用后，覆盖该环境的自定义角色需要按新的 APM 应用重新授权。
	// 绑定已经成功，这里失败只记录日志，重新保存这些角色即可补齐
	if rErr := customrole.ReapplyEnvApm(ctx, h.registry.DB, perm.NewManager(), env); rErr != nil {
		log.Errorf(ctx, "reapply custom roles covering env %s/%s failed: %v", env.WorkspaceID, env.Name, rErr)
	}

	ginutils.OK(c, slz.EmptyOutput{})
}

// checkFeatureEnvApm 校验 apmID 是否为特性环境的来源环境当前绑定的 APM
func (h *Handler) checkFeatureEnvApm(ctx context.Context, env *envmodel.Environment, apmID int64) error {
	sourceApm, err := store.Of(h.registry.DB, bkmmodel.ApmInstConfigMeta).
		Get(ctx, bkmmodel.ApmBoundToEnv(env.SourceEnvID))
	if errors.Is(err, bkmmodel.ErrApmInstConfigNotFound) {
		return bkerrs.Errorf(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("the source environment of feature environment %s is not bound to any APM"),
			env.Name,
		)
	}
	if err != nil {
		return errors.Wrapf(err, "get apm of source environment %s", env.SourceEnvID.Hex())
	}
	if sourceApm.ApmID != apmID {
		return bkerrs.Errorf(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("feature environment %s can only be bound to the APM of its source environment"),
			env.Name,
		)
	}
	return nil
}

// UnbindApmFromEnv 解除环境与 APM 的绑定
//
//	@ID				UnbindApmFromEnv
//	@Summary		解除环境与 APM 的绑定
//	@Description	同时移除 APM 相关的内置环境变量，重新部署后生效；仅影响当前环境，未绑定 APM 时视为成功
//	@Tags			bkintegrations-bkmonitor
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			envID	path		string	true	"环境 ID"
//	@Success		200		{object}	serializer.EmptyOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/envs/{envID}/bkmonitor/apms [delete]
func (h *Handler) UnbindApmFromEnv(c *gin.Context) {
	var uriInput serializer.EnvURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	env, err := ginperm.ValidateEnvByID(ctx, h.registry, uriInput.EnvID, ginperm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	if err = bkmmodel.NewApmService(h.registry.DB).UnbindApm(ctx, env); err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "unbind apm from environment"))
		return
	}
	// 覆盖该环境的自定义角色需要收回 APM 应用的授权。解绑已经成功，这里失败只记录日志，重新保存这些角色即可收回
	if rErr := customrole.ReapplyEnvApm(ctx, h.registry.DB, perm.NewManager(), env); rErr != nil {
		log.Errorf(ctx, "reapply custom roles covering env %s/%s failed: %v", env.WorkspaceID, env.Name, rErr)
	}

	ginutils.OK(c, slz.EmptyOutput{})
}

// GetEnvApm 查询环境绑定的 APM
//
//	@ID			GetEnvApm
//	@Summary	查询环境绑定的 APM
//	@Tags		bkintegrations-bkmonitor
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		envID	path		string	true	"环境 ID"
//	@Success	200		{object}	serializer.GetEnvApmResp
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Failure	404		{object}	bkerrs.GinErrorOutput
//	@Router		/envs/{envID}/bkmonitor/apms [get]
func (h *Handler) GetEnvApm(c *gin.Context) {
	var uriInput serializer.EnvURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	env, err := ginperm.ValidateEnvByID(ctx, h.registry, uriInput.EnvID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	apm, err := store.Of(h.registry.DB, bkmmodel.ApmInstConfigMeta).Get(ctx, bkmmodel.ApmBoundToEnv(env.ID))
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "get apm by environment ID"),
			bkerrs.WhenIs(bkmmodel.ErrApmInstConfigNotFound, bkerrs.ErrCodeNotFound,
				i18n.Msg("apm not found for environment %s"), uriInput.EnvID),
		)
		return
	}

	ginutils.OK(c, &serializer.GetEnvApmResp{Data: new(serializer.GetEnvApmOutput).FromModel(*apm)})
}

// GetEnvApmTelemetry 查询环境绑定 APM 的数据上报开关状态
//
//	@ID			GetEnvApmTelemetry
//	@Summary	查询环境绑定 APM 的数据上报开关状态
//	@Tags		bkintegrations-bkmonitor
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		envID	path		string	true	"环境 ID"
//	@Success	200		{object}	serializer.GetEnvApmTelemetryResp
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/envs/{envID}/bkmonitor/apm/telemetry [get]
func (h *Handler) GetEnvApmTelemetry(c *gin.Context) {
	var uriInput serializer.EnvURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	env, err := ginperm.ValidateEnvByID(ctx, h.registry, uriInput.EnvID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ws, err := h.workspaces().Get(ctx, workspace.ByWorkspaceID(env.WorkspaceID))
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get workspace"))
		return
	}
	bkMonitorProjectID, err := ws.ResolveBkMonitorProjectID()
	if err != nil {
		bkerrs.AbortWithErr(c, bkerrs.Wrapf(
			err,
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("bk monitor project is not ready for workspace %s"),
			ws.ID,
		))
		return
	}

	apmSvc := bkmmodel.NewApmService(h.registry.DB)
	telemetry, err := apmSvc.GetTelemetry(ctx, env.ID, bkmmodel.ApmTelemetryParams{
		Username:     auth.MustGetUser(ctx).ID,
		BkmProjectID: bkMonitorProjectID,
	})
	if err != nil {
		bkerrs.AbortWithErr(
			c,
			errors.Wrap(err, "get env apm telemetry"),
			bkerrs.WhenIs(
				bkmmodel.ErrApmInstConfigNotFound,
				bkerrs.ErrCodeNotFound,
				i18n.Msg("apm not found for environment %s"),
				uriInput.EnvID,
			),
			bkerrs.WhenIs(
				bkmapi.ErrApmAppNotFound,
				bkerrs.ErrCodeNotFound,
				i18n.Msg("apm not found for environment %s"),
				uriInput.EnvID,
			),
		)
		return
	}

	ginutils.OK(c, &serializer.GetEnvApmTelemetryResp{
		Data: new(serializer.ApmTelemetryOutput).FromModel(*telemetry),
	})
}

// UpdateEnvApmTelemetry 变更环境绑定 APM 的数据上报开关状态
//
//	@ID			UpdateEnvApmTelemetry
//	@Summary	变更环境绑定 APM 的数据上报开关状态
//	@Tags		bkintegrations-bkmonitor
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		envID	path		string								true	"环境 ID"
//	@Param		body	body		serializer.UpdateEnvApmTelemetryInput	true	"变更参数"
//	@Success	200		{object}	serializer.UpdateEnvApmTelemetryResp
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/envs/{envID}/bkmonitor/apm/telemetry [put]
func (h *Handler) UpdateEnvApmTelemetry(c *gin.Context) {
	var uriInput serializer.EnvURIInput
	var input serializer.UpdateEnvApmTelemetryInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	env, err := ginperm.ValidateEnvByID(ctx, h.registry, uriInput.EnvID, ginperm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ws, err := h.workspaces().Get(ctx, workspace.ByWorkspaceID(env.WorkspaceID))
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get workspace"))
		return
	}
	bkMonitorProjectID, err := ws.ResolveBkMonitorProjectID()
	if err != nil {
		bkerrs.AbortWithErr(c, bkerrs.Wrapf(
			err,
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("bk monitor project is not ready for workspace %s"),
			ws.ID,
		))
		return
	}

	apmSvc := bkmmodel.NewApmService(h.registry.DB)
	telemetry, changed, err := apmSvc.UpdateTelemetry(
		ctx,
		env.ID,
		bkmmodel.ApmTelemetryType(input.Type),
		*input.Enabled,
		bkmmodel.ApmTelemetryParams{
			Username:     auth.MustGetUser(ctx).ID,
			BkmProjectID: bkMonitorProjectID,
		},
	)
	if err != nil {
		bkerrs.AbortWithErr(
			c,
			errors.Wrap(err, "update env apm telemetry"),
			bkerrs.WhenIs(
				bkmmodel.ErrApmInstConfigNotFound,
				bkerrs.ErrCodeNotFound,
				i18n.Msg("apm not found for environment %s"),
				uriInput.EnvID,
			),
			bkerrs.WhenIs(
				bkmapi.ErrApmAppNotFound,
				bkerrs.ErrCodeNotFound,
				i18n.Msg("apm not found for environment %s"),
				uriInput.EnvID,
			),
			bkerrs.WhenAs(func(err error, rejected *bkmapi.ApmSwitchRejectedError) *bkerrs.Error {
				return bkerrs.Wrapf(
					err,
					bkerrs.ErrCodeInvalidRequest,
					i18n.Msg("BK-Monitor rejected the operation: %s"),
					rejected.Reason,
				)
			}),
		)
		return
	}

	ginutils.OK(c, &serializer.UpdateEnvApmTelemetryResp{
		Data: &serializer.UpdateEnvApmTelemetryOutput{
			Type:      input.Type,
			Enabled:   *input.Enabled,
			Changed:   changed,
			Telemetry: new(serializer.ApmTelemetryOutput).FromModel(*telemetry),
		},
	})
}

// GetInstanceTimeSeries 查询实例监控指标时序数据
//
//	@ID			GetInstanceTimeSeries
//	@Summary	查询实例监控指标时序数据
//	@Tags		bkintegrations-bkmonitor
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID	path		string										true	"应用 ID"
//	@Param		envName	path		string										true	"环境名称"
//	@Param		body	body		serializer.GetInstanceTimeSeriesQueryInput	true	"查询参数"
//	@Success	200		{object}	serializer.InstanceTimeSeriesResp
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Failure	404		{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/envs/{envName}/bkmonitor/instance-time-series [post]
func (h *Handler) GetInstanceTimeSeries(c *gin.Context) {
	ctx := c.Request.Context()
	var uriInput serializer.AppEnvURIInput
	var queryInput serializer.GetInstanceTimeSeriesQueryInput
	if err := ginutils.BindURIJSON(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	queryInput.Normalize()
	target, err := h.validateInstanceMonitorTarget(ctx, uriInput)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 按请求传入的实例直接查询，不校验实例是否属于该环境；集群、命名空间取自环境绑定信息
	result, err := bkmmodel.NewMetricTimeSeriesService().QueryTimeSeries(ctx, &bkmmodel.MetricsQuery{
		BkBizID:    target.bkBizID,
		ClusterID:  target.env.Cluster.ClusterID,
		Namespace:  target.env.Cluster.Namespace,
		Instances:  queryInput.Instances,
		MetricKeys: []string{queryInput.MetricKey},
		Method:     bkmmodel.AggMethod(queryInput.Method),
		StartTime:  queryInput.StartTime,
		EndTime:    queryInput.EndTime,
		Interval:   queryInput.Interval,
		Username:   auth.MustGetUser(ctx).ID,
	})
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "query instance metrics"))
		return
	}

	// 转换为响应结构
	respData := make(map[string]*serializer.MetricTimeSeries, len(result.Metrics))
	for key, metric := range result.Metrics {
		series := make([]*serializer.TimeSeriesItem, 0, len(metric.Series))
		for _, s := range metric.Series {
			item := &serializer.TimeSeriesItem{
				Instance:   s.Instance,
				DataPoints: s.DataPoints,
				Stat: &serializer.TimeSeriesItemStat{
					Count: s.Stat.Count,
					Sum:   s.Stat.Sum,
					Min:   s.Stat.Min,
					Max:   s.Stat.Max,
					Avg:   s.Stat.Avg,
					Last:  s.Stat.Last,
				},
			}
			series = append(series, item)
		}
		respData[key] = &serializer.MetricTimeSeries{
			DisplayName: metric.DisplayName,
			Unit:        metric.Unit,
			Series:      series,
		}
	}

	ginutils.OK(c, &serializer.InstanceTimeSeriesResp{Data: respData})
}

// RankInstances 按指定指标的平均值查询环境实例的 Top / Bottom N
//
//	@ID			RankInstances
//	@Summary	按指定指标的平均值查询环境实例的 Top / Bottom N
//	@Tags		bkintegrations-bkmonitor
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID	path		string							true	"应用 ID"
//	@Param		envName	path		string							true	"环境名称"
//	@Param		body	body		serializer.RankInstancesQueryInput	true	"查询参数"
//	@Success	200		{object}	serializer.RankInstancesResp
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/envs/{envName}/bkmonitor/instance-ranks [post]
func (h *Handler) RankInstances(c *gin.Context) {
	ctx := c.Request.Context()
	var uriInput serializer.AppEnvURIInput
	var queryInput serializer.RankInstancesQueryInput
	if err := ginutils.BindURIJSON(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	queryInput.Normalize()
	target, err := h.validateInstanceMonitorTarget(ctx, uriInput)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 传了实例时只在这批 Pod 中排名；否则取最新部署的工作负载，在它的全部 Pod 中排名
	var workloadKind, workloadName string
	if len(queryInput.Instances) == 0 {
		if workloadKind, workloadName, err = h.getRankWorkload(ctx, target); err != nil {
			bkerrs.AbortWithErr(c, err)
			return
		}
	}

	ranks, err := bkmmodel.NewMetricTimeSeriesService().RankInstances(ctx, &bkmmodel.InstanceRankQuery{
		BkBizID:      target.bkBizID,
		ClusterID:    target.env.Cluster.ClusterID,
		Namespace:    target.env.Cluster.Namespace,
		Instances:    queryInput.Instances,
		WorkloadKind: workloadKind,
		WorkloadName: workloadName,
		RankBy:       queryInput.RankBy,
		Method:       bkmmodel.AggMethod(queryInput.Method),
		Limit:        queryInput.Limit,
		RankType:     bkmmodel.RankType(queryInput.RankType),
		StartTime:    queryInput.StartTime,
		EndTime:      queryInput.EndTime,
		Interval:     queryInput.Interval,
		Username:     auth.MustGetUser(ctx).ID,
	})
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "rank instances"))
		return
	}

	ginutils.OK(c, &serializer.RankInstancesResp{
		Data: lo.Map(ranks, func(r *bkmmodel.InstanceRank, _ int) *serializer.InstanceRankOutput {
			return &serializer.InstanceRankOutput{Instance: r.Instance, Value: r.Value, Unit: r.Unit}
		}),
	})
}

// getRankWorkload 取默认泳道（空泳道名）最新部署记录的主工作负载，用于圈定排名的候选 Pod；只查部署记录、不访问集群。
// 仅 AppModel 类型应用存在部署记录
func (h *Handler) getRankWorkload(ctx context.Context, target *instanceMonitorTarget) (string, string, error) {
	if !appruntime.IsAppModelType(target.app.Type) {
		return "", "", bkerrs.Errorf(
			bkerrs.ErrCodeInvalidArgument,
			i18n.Msg(
				"ranking all instances is not supported for app type %s, specify instances instead",
			),
			target.app.Type,
		)
	}
	kind, name, err := appmodeldeploy.GetLatestWorkload(ctx, h.registry.DB, target.app.ID, target.env.Name, "")
	if err != nil {
		if errors.Is(err, appmodeldeploy.ErrDeployRecordNotFound) {
			return "", "", bkerrs.Wrap(err, bkerrs.ErrCodeNotFound, i18n.Msg("deploy record not found"))
		}
		return "", "", bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "get deployed workload")
	}
	return kind, name, nil
}

// instanceMonitorTarget 实例监控查询的目标：应用、环境与蓝鲸监控业务 ID
type instanceMonitorTarget struct {
	app     *bkmsapp.Application
	env     *envmodel.Environment
	bkBizID int64
}

// validateInstanceMonitorTarget 校验应用在该环境的部署查看权限，并确认工作空间已开通蓝鲸监控、环境已绑定集群与命名空间
func (h *Handler) validateInstanceMonitorTarget(
	ctx context.Context, uriInput serializer.AppEnvURIInput,
) (*instanceMonitorTarget, error) {
	app, env, err := ginperm.ValidateAppEnvByName(
		ctx, h.registry, uriInput.AppID, uriInput.EnvName, ginperm.TypeViewInEnv,
	)
	if err != nil {
		return nil, err
	}
	ws, err := h.workspaces().Get(ctx, workspace.ByWorkspaceID(app.WorkspaceID))
	if err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "get workspace")
	}
	if ws.BkSystems.BkMonitorProjectID == "" {
		return nil, bkerrs.Errorf(
			bkerrs.ErrCodeInvalidRequest, i18n.Msg("bk monitor project is not ready for workspace %s"), ws.ID,
		)
	}
	if env.Cluster.ClusterID == "" || env.Cluster.Namespace == "" {
		return nil, bkerrs.Errorf(
			bkerrs.ErrCodeInvalidRequest, i18n.Msg("cluster info is not configured for environment %s"), env.Name,
		)
	}
	return &instanceMonitorTarget{
		app:     app,
		env:     env,
		bkBizID: cast.ToInt64(ws.BkSystems.BkMonitorProjectID),
	}, nil
}

// ListDashboardDirectoryTree 获取蓝鲸监控仪表盘数据
//
//	@ID			ListDashboardDirectoryTree
//	@Summary	获取蓝鲸监控仪表盘数据
//	@Tags		bkintegrations-bkmonitor
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		workspaceID	path		string	true	"工作空间 ID"
//	@Success	200			{object}	serializer.ListDashboardsResp
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/workspaces/{workspaceID}/bkmonitor/dashboards [get]
func (h *Handler) ListDashboardDirectoryTree(c *gin.Context) {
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

	bkMonitorProjectID, err := ws.ResolveBkMonitorProjectID()
	if err != nil {
		bkerrs.AbortWithErr(
			c,
			bkerrs.Wrapf(
				err,
				bkerrs.ErrCodeInvalidRequest,
				i18n.Msg("bk monitor project is not ready for workspace %s"),
				ws.ID,
			),
		)
		return
	}

	client, err := bkmapi.NewMonitorClient(auth.MustGetUser(ctx).ID)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "new bkmonitor client"))
		return
	}

	tree, err := client.GetDashboardDirectoryTree(ctx, bkMonitorProjectID)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "list dashboard directory tree"))
		return
	}

	ginutils.OK(c, &serializer.ListDashboardsResp{
		Data: lo.Map(tree, func(node *bkmapi.DashboardDirectoryNode, _ int) *serializer.DashboardDirectoryOutput {
			return &serializer.DashboardDirectoryOutput{
				ID:    node.ID,
				UID:   node.UID,
				Title: node.Title,
				URI:   node.URI,
				URL:   node.URL,
				Dashboards: lo.Map(
					node.Dashboards,
					func(item bkmapi.DashboardItem, _ int) *serializer.DashboardOutput {
						return &serializer.DashboardOutput{
							ID:    item.ID,
							UID:   item.UID,
							Title: item.Title,
							URI:   item.URI,
							URL:   item.URL,
						}
					},
				),
			}
		}),
	})
}
