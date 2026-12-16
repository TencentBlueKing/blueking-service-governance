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
	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime/runtimemod/mods"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	cfgmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/bscpcfg/model"
	slz "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/bscpcfg/serializer"
	svc "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/bscpcfg/service"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/workload"
)

// CreateEnvBinding 创建环境绑定（前置条件：已调用 InitMetadata）。
//
//	@ID			CreateBscpCfgEnvBinding
//	@Summary	创建环境绑定
//	@Tags		bscpcfg
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID		path		string	true	"应用 ID"
//	@Param		envName		path		string	true	"环境名称"
//	@Success	200			{object}	slz.EnvBindingResponse
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Failure	404			{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/bscpcfg/envs/{envName}/binding [post]
func (h *Handler) CreateEnvBinding(c *gin.Context) {
	var uri slz.AppEnvURI
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, env, err := h.validateAppEnv(ctx, uri.AppID, uri.EnvName, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ws, err := store.Of(h.registry.DB, workspace.Meta).Get(ctx, workspace.ByWorkspaceID(app.WorkspaceID))
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get workspace"))
		return
	}
	if ws.BkSystems.BkCCBizID == "" {
		bkerrs.AbortWithErr(
			c, bkerrs.New(bkerrs.ErrCodeNotFound, i18n.Msg("workspace is not bound to a business")),
		)
		return
	}

	mgr, err := h.newManager(c)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	config, err := mgr.CreateEnvBinding(ctx, &svc.CreateEnvBindingParams{
		AppID:     app.ID,
		AppName:   app.Name,
		EnvName:   strings.TrimSpace(uri.EnvName),
		EnvType:   env.Type,
		Workspace: ws,
		Operator:  auth.MustGetUser(ctx).ID,
	})
	if err != nil {
		if errors.Is(err, cfgmodel.ErrEnvBindingAlreadyExists) {
			bkerrs.AbortWithErr(c, bkerrs.Errorf(
				bkerrs.ErrCodeAlreadyExists,
				i18n.Msg("bscp config binding already exists for app %s in environment %s"),
				app.ID,
				uri.EnvName,
			))
			return
		}
		bkerrs.AbortWithErr(
			c,
			bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "create bscpcfg env binding"),
			bscpSetupRules,
		)
		return
	}

	workloadKind := resolveEnvWorkloadKind(app, env)
	ginutils.OK(c, &slz.EnvBindingResponse{Data: toEnvBindingOutput(config, workloadKind)})
}

// DeleteEnvBinding 删除环境绑定。
//
//	@ID			DeleteBscpCfgEnvBinding
//	@Summary	删除环境绑定
//	@Tags		bscpcfg
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID		path		string	true	"应用 ID"
//	@Param		envName		path		string	true	"环境名称"
//	@Success	200
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Failure	404			{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/bscpcfg/envs/{envName}/binding [delete]
func (h *Handler) DeleteEnvBinding(c *gin.Context) {
	var uri slz.AppEnvURI
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, _, err := h.validateAppEnv(ctx, uri.AppID, uri.EnvName, perm.TypeEdit)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	mgr, err := h.newManager(c)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	if err = mgr.DeleteEnvBinding(ctx, app.ID, uri.EnvName); err != nil {
		if errors.Is(err, cfgmodel.ErrEnvBindingNotFound) {
			bkerrs.AbortWithErr(
				c,
				bkerrs.Errorf(
					bkerrs.ErrCodeNotFound,
					i18n.Msg("bscp config binding not found for environment %s"),
					uri.EnvName,
				),
			)
			return
		}
		bkerrs.AbortInternal(c, errors.Wrap(err, "delete bscpcfg env binding"))
		return
	}

	ginutils.OK(c, slz.EmptyOutput{})
}

// GetEnvBinding 获取指定环境的绑定详情。
//
//	@ID			GetBscpCfgEnvBinding
//	@Summary	获取指定环境的绑定详情
//	@Tags		bscpcfg
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID		path		string	true	"应用 ID"
//	@Param		envName		path		string	true	"环境名称"
//	@Success	200			{object}	slz.EnvBindingResponse
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Failure	404			{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/bscpcfg/envs/{envName}/binding [get]
func (h *Handler) GetEnvBinding(c *gin.Context) {
	var uri slz.AppEnvURI
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, env, err := h.validateAppEnv(ctx, uri.AppID, uri.EnvName, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	mgr, err := h.newManager(c)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	config, err := mgr.GetSnapshot(ctx, app.ID, uri.EnvName)
	if err != nil {
		switch {
		case errors.Is(err, cfgmodel.ErrMetadataNotFound):
			bkerrs.AbortWithErr(
				c,
				bkerrs.Errorf(
					bkerrs.ErrCodeNotFound, i18n.Msg("bscp config metadata not found for app %s"), uri.AppID,
				),
			)
		case errors.Is(err, cfgmodel.ErrEnvBindingNotFound):
			bkerrs.AbortWithErr(
				c,
				bkerrs.Errorf(
					bkerrs.ErrCodeNotFound,
					i18n.Msg("bscp config binding not found for environment %s"),
					uri.EnvName,
				),
			)
		default:
			bkerrs.AbortInternal(c, errors.Wrap(err, "get bscpcfg env binding"))
		}
		return
	}
	workloadKind := resolveEnvWorkloadKind(app, env)
	ginutils.OK(c, &slz.EnvBindingResponse{Data: toEnvBindingOutput(config, workloadKind)})
}

// ListEnvBindings 获取所有环境的绑定列表。
//
//	@ID			ListBscpCfgEnvBindings
//	@Summary	获取所有环境的绑定列表
//	@Tags		bscpcfg
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID	path		string	true	"应用 ID"
//	@Success	200		{object}	slz.EnvBindingListResponse
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/bscpcfg/envs [get]
func (h *Handler) ListEnvBindings(c *gin.Context) {
	var uri slz.AppIDURI
	if err := ginutils.BindURI(c, &uri); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := h.validateApp(ctx, uri.AppID, perm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	mgr, err := h.newManager(c)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	configs, err := mgr.ListSnapshots(ctx, app.ID)
	if err != nil {
		if errors.Is(err, cfgmodel.ErrEnvBindingNotFound) {
			ginutils.OK(c, &slz.EnvBindingListResponse{Data: []*slz.EnvBindingOutput{}})
			return
		}
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list env bindings"))
		return
	}

	workloadKinds, err := h.resolveEnvWorkloadKinds(ctx, app, configs)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "resolve env workload kinds"))
		return
	}

	ginutils.OK(
		c,
		&slz.EnvBindingListResponse{
			Data: lo.Map(configs, func(config *cfgmodel.Snapshot, _ int) *slz.EnvBindingOutput {
				return toEnvBindingOutput(config, workloadKinds[snapshotEnvName(config)])
			}),
		},
	)
}

// usesDynamicWorkloadKind 判断应用是否按环境动态决定 BSCP 目标工作负载类型。
// AppModel 应用不持久化应用级 WorkloadKind，因为实际渲染出的主工作负载类型随环境集群形态变化
// （联邦集群为 Deployment，普通集群为 GameDeployment）；Helm 应用由用户在 Metadata 中显式配置，
// 不需要动态计算。
func usesDynamicWorkloadKind(app *bkmsapp.Application) bool {
	return mods.Of(app).BSCPWorkloadMeta.Supported
}

// resolveEnvWorkloadKind 计算单个环境对应的 BSCP 目标工作负载类型。
// 返回空字符串表示无需覆盖，直接沿用 Metadata 中已保存的 WorkloadKind。
func resolveEnvWorkloadKind(app *bkmsapp.Application, env *envmodel.Environment) string {
	if !usesDynamicWorkloadKind(app) || env == nil {
		return ""
	}
	return workload.MainWorkloadKind(env)
}

// resolveEnvWorkloadKinds 批量计算应用下各环境对应的 BSCP 目标工作负载类型（envName -> workloadKind）。
// 仅在需要按环境动态计算且存在绑定记录时，一次性查询应用可见环境（标准环境与特性环境）并完成计算，
// 避免列表接口逐条查库；不需要动态计算时跳过查询并返回 nil，沿用 Metadata 原值。
func (h *Handler) resolveEnvWorkloadKinds(
	ctx context.Context,
	app *bkmsapp.Application,
	snapshots []*cfgmodel.Snapshot,
) (map[string]string, error) {
	if len(snapshots) == 0 || !usesDynamicWorkloadKind(app) {
		return nil, nil
	}
	envMap, err := envmodel.GetAppEnvMap(ctx, h.registry.DB, app.WorkspaceID, app.ID)
	if err != nil {
		return nil, errors.Wrap(err, "list app environments")
	}
	kinds := make(map[string]string, len(envMap))
	for envName, env := range envMap {
		kinds[envName] = workload.MainWorkloadKind(&env)
	}
	return kinds, nil
}

// toEnvBindingOutput 组装环境绑定响应对象；workloadKind 非空时覆盖 Metadata 中的原值。
func toEnvBindingOutput(snapshot *cfgmodel.Snapshot, workloadKind string) *slz.EnvBindingOutput {
	output := new(slz.EnvBindingOutput).FromModel(snapshot)
	if workloadKind != "" {
		output.WorkloadKind = workloadKind
	}
	return output
}

func snapshotEnvName(snapshot *cfgmodel.Snapshot) string {
	if snapshot == nil || snapshot.EnvBinding == nil {
		return ""
	}
	return snapshot.EnvBinding.EnvName
}
