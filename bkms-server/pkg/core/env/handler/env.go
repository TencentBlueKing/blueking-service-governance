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

// Package handler contains Gin handlers for env APIs.
package handler

import (
	"cmp"
	"context"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"
	"github.com/samber/lo"
	"github.com/spf13/cast"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env"
	envapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/apierrs"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/serializer"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace/customrole"
	deploystatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/status"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint"
	accesspointapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint/apierrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/extension/addon/polaris/accesspoint/binding"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	bkmapi "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bkmonitor"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/trafficmanager"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/metrics"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/appdefaults"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/envvars"
)

// Handler handles Gin env API requests.
type Handler struct {
	registry *storereg.Registry
}

// New creates a Handler.
func New(registry *storereg.Registry) *Handler {
	return &Handler{registry: registry}
}

func (h *Handler) envs() *envmodel.EnvironmentStore {
	return store.Of(h.registry.DB, envmodel.EnvMeta)
}

func (h *Handler) newDeployStatusService() *deploystatus.DeployStatusService {
	return deploystatus.NewDeployStatusService(h.registry.DB)
}

// checkClusterRegistered 集群 Token 由空间登记时（bcs.clusterTokenSource 为 workspace），环境只能使用已接入空间的集群，
// 未接入时返回 cluster.ErrClusterNotRegistered
func (h *Handler) checkClusterRegistered(ctx context.Context, workspaceID, clusterID string) error {
	if clusterID == "" {
		return nil
	}
	return cluster.NewWorkspaceClusterMgr(h.registry.DB, workspaceID).CheckRegisteredIfRequired(ctx, clusterID)
}

// newEnvOutputs 构造环境列表输出，polarisAccessPointIDs 为集群 ID 到北极星接入点 ID 的映射；
// 集群 Token 由空间登记时，按空间集群标记环境所在集群是否为共享集群
func (h *Handler) newEnvOutputs(
	ctx context.Context, workspaceID string, envs []envmodel.Environment, polarisAccessPointIDs map[string]string,
) ([]*serializer.EnvOutput, error) {
	outputs := lo.Map(envs, func(env envmodel.Environment, _ int) *serializer.EnvOutput {
		return new(serializer.EnvOutput).FromModel(env, polarisAccessPointIDs[env.Cluster.ClusterID])
	})
	if !config.WorkspaceClusterTokensEnabled() || len(outputs) == 0 {
		return outputs, nil
	}
	clusters, err := cluster.NewWorkspaceClusterMgr(h.registry.DB, workspaceID).MapByClusterID(ctx)
	if err != nil {
		return nil, errors.Wrapf(err, "list workspace clusters of workspace %s", workspaceID)
	}
	for _, output := range outputs {
		output.Cluster.IsShared = clusters[output.Cluster.ClusterID].IsShared
	}
	return outputs, nil
}

// CreateEnv 创建部署环境。
//
//	@ID				CreateEnv
//	@Summary		创建部署环境
//	@Description	由空间接入集群时只能使用已接入空间的集群，否则返回详情码 CLUSTER_NOT_REGISTERED。
//	@Tags			env
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string							true	"工作空间 ID"
//	@Param			body		body		serializer.CreateEnvInput		true	"创建环境请求"
//	@Success		200			{object}	serializer.CreateEnvOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/envs [post]
func (h *Handler) CreateEnv(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	var input serializer.CreateEnvInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()

	// 参数 & 权限校验
	ws, err := ginperm.ValidateWorkspaceForEnvCreate(ctx, h.registry, uriInput.WorkspaceID)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	if err = h.checkClusterRegistered(ctx, ws.ID, input.Cluster.ClusterID); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "check cluster of env"))
		return
	}

	// 创建环境(包括内置环境变量)
	creator := auth.MustGetUser(ctx).ID
	svc := bkmsenv.NewEnvService(h.registry.DB)
	envData := &envmodel.Environment{
		Name:        input.Name,
		WorkspaceID: ws.ID,
		Type:        input.Type,
		DisplayName: input.DisplayName,
		Description: input.Description,
		Cluster: envmodel.BizCluster{
			ProjectCode:  ws.BkSystems.BkBCSProjectCode,
			ClusterID:    input.Cluster.ClusterID,
			ClusterType:  input.Cluster.ClusterType,
			Namespace:    input.Cluster.Namespace,
			IsFederation: bkmsenv.IsFederationCluster(input.Cluster.ClusterID),
		},
		Creator: creator,
	}

	if err = svc.Create(ctx, envData); err != nil {
		metrics.CreateEnvFailed(ws.ID, input.Name)
		bkerrs.AbortWithErr(c, errors.Wrapf(err, "create env %s", input.Name), envapierrs.NamespaceOccupied)
		return
	}

	// 目前存在两条路径往环境中写入 apm 相关环境变量:
	// - 在环境创建时，如果对应监控项目已经就绪, 则同步创建 ApmApp 并添加 apm 相关环境变量
	// - 在工作空间创建时的异步任务中，会定时检查监控项目状态。待其就绪时，会为空间下的所有环境创建 ApmApp 并添加 apm 相关环境变量
	if ws.BkSystems.BkMonitorProjectID != "" {
		if bErr := h.bindNewEnvApm(ctx, ws, envData, input.ApmID, creator); bErr != nil {
			bkerrs.AbortWithErr(c, bErr)
			return
		}
	}

	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeCreate,
		audit.ResourceTypeEnv,
		envData.ID.Hex(),
		audit.WithDataAfter(input),
		audit.WithWorkspaceID(ws.ID),
		audit.WithEnvName(input.Name),
	)

	ginutils.OK(c, serializer.CreateEnvOutput{
		Data: &serializer.EnvIDOutput{ID: envData.ID.Hex()},
	})
}

func (h *Handler) bindNewEnvApm(
	ctx context.Context,
	ws *workspace.Workspace,
	envData *envmodel.Environment,
	apmID *int64,
	creator string,
) error {
	apmSvc := bkmonitor.NewApmService(h.registry.DB)
	bkMonitorProjectID := cast.ToInt64(ws.BkSystems.BkMonitorProjectID)

	if apmID == nil || *apmID == 0 {
		// apmID 为空，按默认逻辑创建同名 APM 并绑定
		if _, err := apmSvc.CreateAndBindToEnv(
			ctx, envData.ID, envData.Name, ws.BkSystems.BkBCSProjectCode,
			bkmonitor.CreateApmInstParams{
				WorkspaceID:  ws.ID,
				Username:     creator,
				BkmProjectID: bkMonitorProjectID,
			},
		); err != nil {
			return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "create and bind apm to env")
		}
		// APM 创建成功后，异步将 workspace 下 admin/sre 人员同步到新告警组（内部自带重试与延迟）
		go bkmonitor.NewUserGroupService(h.registry.DB).SyncMembersForEnvWithRetry(
			ctx, ws, envData.Name, creator,
		)
	} else {
		// apmID 不为空，获取指定 APM 并绑定
		apm, err := apmSvc.Get(ctx, *apmID, bkmonitor.CreateApmInstParams{
			WorkspaceID:  ws.ID,
			Username:     creator,
			BkmProjectID: bkMonitorProjectID,
		})
		if err != nil {
			if errors.Is(err, bkmapi.ErrApmAppNotFound) {
				return bkerrs.Wrapf(
					err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("APM app %d not found in BK-Monitor"), *apmID,
				)
			}
			return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "get apm")
		}
		if err = apmSvc.BindToEnv(ctx, apm, envData.ID, envData.Name); err != nil {
			return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "bind apm to env")
		}
	}
	// 按环境类型覆盖新环境的自定义角色，需要补上新环境 APM 应用的查看权限。环境已经创建成功，
	// 这里失败只记录日志，重新保存这些角色即可补齐
	if rErr := customrole.ReapplyEnvApm(ctx, h.registry.DB, perm.NewManager(), envData); rErr != nil {
		log.Errorf(ctx, "reapply custom roles covering new env %s/%s failed: %v", ws.ID, envData.Name, rErr)
	}
	return nil
}

// CreateFeatureEnv 创建应用特性环境。
//
//	@ID				CreateFeatureEnv
//	@Summary		创建应用特性环境
//	@Tags			env
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string								true	"应用 ID"
//	@Param			body	body		serializer.CreateFeatureEnvInput		true	"创建特性环境请求"
//	@Success		200		{object}	serializer.CreateFeatureEnvOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/feat-envs [post]
func (h *Handler) CreateFeatureEnv(c *gin.Context) {
	var uriInput serializer.AppURIInput
	var input serializer.CreateFeatureEnvInput
	if err := ginutils.BindURIJSON(c, &uriInput, &input); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := ginperm.ValidateAppByID(ctx, h.registry, uriInput.AppID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// 特性环境会部署该应用，需要来源标准环境的部署权限
	sourceEnv, err := ginperm.ValidateEnvByID(ctx, h.registry, input.SourceEnvID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	if sourceEnv.WorkspaceID != app.WorkspaceID || sourceEnv.IsFeatureEnv() {
		bkerrs.AbortWithErr(
			c, bkerrs.Errorf(bkerrs.ErrCodeNotFound, i18n.Msg("environment %s not found"), input.SourceEnvID),
		)
		return
	}
	if err = ginperm.ValidateAppEnvPerm(ctx, h.registry, app, sourceEnv, ginperm.TypeDeploy); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	svc := bkmsenv.NewFeatureEnvService(
		h.registry.DB,
		envvars.NewFeatureEnvVarCopier(h.registry.DB),
		appdefaults.NewFeatureEnvAppSpecInitializer(h.registry.DB),
		bkmonitor.NewApmService(h.registry.DB),
		bkmsenv.NewFeatureEnvNamespaceInitializer(),
	)
	featureEnv, err := svc.Create(ctx, bkmsenv.CreateFeatureEnvInput{
		App:         app,
		SourceEnv:   sourceEnv,
		DisplayName: input.DisplayName,
		Creator:     auth.MustGetUser(ctx).ID,
		CopyEnvVars: input.CopyEnvVars,
		ApmBindMode: input.ApmBindMode,
		// 兼容未传 nsType 的存量前端请求
		NsType: cmp.Or(input.NsType, bkmsenv.NsTypeIndependent),
	})
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "create feature environment"),
			envapierrs.NamespaceOccupied,
			envapierrs.InvalidFeatureEnvInput,
			envapierrs.FeatureEnvNameConflict,
		)
		return
	}

	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeCreate,
		audit.ResourceTypeEnv,
		featureEnv.ID.Hex(),
		audit.WithDataAfter(featureEnv),
		audit.WithWorkspaceID(app.WorkspaceID),
		audit.WithEnvName(featureEnv.Name),
		audit.WithAppID(app.ID),
	)

	// 接入点按集群绑定，新建的环境也可能有北极星接入点
	polarisAccessPointIDs, err := h.polarisAccessPointIDs(ctx, app.WorkspaceID, *featureEnv)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "resolve polaris access point"))
		return
	}
	ginutils.OK(c, serializer.CreateFeatureEnvOutput{
		Data: new(serializer.EnvOutput).FromModel(
			*featureEnv, polarisAccessPointIDs[featureEnv.Cluster.ClusterID],
		),
	})
}

// ListEnvs 获取空间下的环境列表。
//
//	@ID				ListEnvs
//	@Summary		获取空间下的环境列表
//	@Description	[bkms-cli 使用] 避免破坏性修改
//	@Tags			env
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string					true	"工作空间 ID"
//	@Param			perm		query		string					false	"按权限过滤：可查看的环境"	Enums(view)
//	@Success		200			{object}	serializer.ListEnvsOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/envs [get]
func (h *Handler) ListEnvs(c *gin.Context) {
	var uriInput serializer.WorkspaceURIInput
	var queryInput serializer.ListEnvsQueryInput
	if err := ginutils.BindURIQuery(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()

	if _, err := ginperm.ValidateWorkspaceByID(ctx, h.registry, uriInput.WorkspaceID, ginperm.TypeView); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	envs, err := h.envs().List(
		ctx, envmodel.StdEnvsIn(uriInput.WorkspaceID), envmodel.NewestFirst(),
	)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list envs"))
		return
	}
	if queryInput.Perm != "" {
		if envs, err = ginperm.FilterViewableEnvs(ctx, uriInput.WorkspaceID, envs); err != nil {
			bkerrs.AbortWithErr(c, err)
			return
		}
	}
	polarisAccessPointIDs, err := h.polarisAccessPointIDs(ctx, uriInput.WorkspaceID, envs...)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "resolve polaris access points"))
		return
	}

	outputs, err := h.newEnvOutputs(ctx, uriInput.WorkspaceID, envs, polarisAccessPointIDs)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "build env outputs"))
		return
	}
	ginutils.OK(c, serializer.ListEnvsOutput{Data: outputs})
}

// ListAppEnvs 获取应用可用的环境列表。
//
//	@ID				ListAppEnvs
//	@Summary		获取应用可用环境列表，包含工作空间下的标准环境以及应用专用的特性环境。
//	@Tags			env
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string					true	"应用 ID"
//	@Param			perm	query		string					false	"按权限过滤：部署管理可查看或可部署"	Enums(view,deploy)
//	@Success		200		{object}	serializer.ListEnvsOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/envs [get]
func (h *Handler) ListAppEnvs(c *gin.Context) {
	var uriInput serializer.AppURIInput
	var queryInput serializer.ListAppEnvsQueryInput
	if err := ginutils.BindURIQuery(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := ginperm.ValidateAppByID(ctx, h.registry, uriInput.AppID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	envs, err := h.envs().
		List(ctx, envmodel.InWorkspace(app.WorkspaceID), envmodel.AvailableToApp(app.ID), envmodel.NewestFirst())
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list app envs"))
		return
	}
	if queryInput.Perm != "" {
		permType := lo.Ternary(queryInput.Perm == "deploy", ginperm.TypeDeploy, ginperm.TypeViewInEnv)
		if envs, err = ginperm.FilterAppEnvs(ctx, h.registry, app, envs, permType); err != nil {
			bkerrs.AbortWithErr(c, err)
			return
		}
	}
	polarisAccessPointIDs, err := h.polarisAccessPointIDs(ctx, app.WorkspaceID, envs...)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "resolve polaris access points"))
		return
	}

	outputs, err := h.newEnvOutputs(ctx, app.WorkspaceID, envs, polarisAccessPointIDs)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "build app env outputs"))
		return
	}
	ginutils.OK(c, serializer.ListEnvsOutput{Data: outputs})
}

// ListFeatureEnvs 获取应用的特性环境管理列表。
//
//	@ID			ListFeatureEnvs
//	@Summary		获取应用的所有特性环境
//	@Description	返回管理页展示所需的特性环境、来源环境、部署位置及创建信息；只返回当前用户可在部署管理中查看的特性环境。
//	@Tags			env
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			appID	path		string	true	"应用 ID"
//	@Param			with_deploy_status	query		bool	false	"是否返回当前应用在每个特性环境下的部署状态"
//	@Success		200		{object}	serializer.ListFeatureEnvsOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Failure		500		{object}	bkerrs.GinErrorOutput
//	@Router			/apps/{appID}/feat-envs [get]
func (h *Handler) ListFeatureEnvs(c *gin.Context) {
	var uriInput serializer.AppURIInput
	var queryInput serializer.ListFeatureEnvsQueryInput
	if err := ginutils.BindURIQuery(c, &uriInput, &queryInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	app, err := ginperm.ValidateAppByID(ctx, h.registry, uriInput.AppID, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	featureEnvs, sourceEnvByFeatEnvName, err := bkmsenv.ListAppFeatEnvs(ctx, h.registry.DB, app)
	if err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "list feature envs"))
		return
	}
	// 只在部署管理中使用，只返回来源环境在角色环境范围内的特性环境
	featureEnvs, err = ginperm.FilterAppEnvs(ctx, h.registry, app, featureEnvs, ginperm.TypeViewInEnv)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	// nil 表示调用方未请求部署状态；非 nil map 表示已请求，序列化时会将无部署记录转换为 []。
	var deployStatusByFeatEnvName map[string][]deploystatus.AppDeployStatus
	if queryInput.WithDeployStatus && len(featureEnvs) > 0 {
		deployStatusByFeatEnvName, err = h.newDeployStatusService().ListFeatureEnvsForApp(ctx, app, featureEnvs)
		if err != nil {
			bkerrs.AbortInternal(c, errors.Wrap(err, "list feature env deploy statuses"))
			return
		}
	}

	ginutils.OK(c, serializer.NewListFeatureEnvsOutput(
		featureEnvs,
		sourceEnvByFeatEnvName,
		deployStatusByFeatEnvName,
	))
}

// GetEnv 获取环境详情。
//
//	@ID				GetEnv
//	@Summary		获取单个环境详情
//	@Tags			env
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			envID	path		string				true	"环境 ID"
//	@Success		200		{object}	serializer.GetEnvOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/envs/{envID} [get]
func (h *Handler) GetEnv(c *gin.Context) {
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

	deployStatuses, err := h.newDeployStatusService().ListForEnvironment(ctx, env)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "list deploy statuses for environment"))
		return
	}
	polarisAccessPointIDs, err := h.polarisAccessPointIDs(ctx, env.WorkspaceID, *env)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "resolve polaris access point"))
		return
	}

	ginutils.OK(c, serializer.GetEnvOutput{
		Data: new(serializer.EnvDetailOutput).FromModel(
			*env, deployStatuses, polarisAccessPointIDs[env.Cluster.ClusterID],
		),
	})
}

// GetEnvByName 按工作空间和名称获取标准环境或特性环境信息。
//
// @ID GetEnvByName
// @Summary 按工作空间和名称获取环境信息
// @Tags env
// @Produce json
// @Security BkUserInfo
// @Security BkUserCredential
// @Param workspaceID path string true "工作空间 ID"
// @Param envName path string true "环境名称，支持标准环境和特性环境"
// @Success 200 {object} serializer.GetEnvByNameOutput
// @Failure 400 {object} bkerrs.GinErrorOutput
// @Router /workspaces/{workspaceID}/envs/{envName} [get]
func (h *Handler) GetEnvByName(c *gin.Context) {
	var uriInput serializer.WorkspaceEnvNameURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	env, err := ginperm.ValidateEnvByName(ctx, h.registry, uriInput.WorkspaceID, uriInput.EnvName, ginperm.TypeView)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	polarisAccessPointIDs, err := h.polarisAccessPointIDs(ctx, env.WorkspaceID, *env)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "resolve polaris access point"))
		return
	}

	ginutils.OK(c, serializer.GetEnvByNameOutput{
		Data: new(serializer.EnvOutput).FromModel(*env, polarisAccessPointIDs[env.Cluster.ClusterID]),
	})
}

// UpdateEnvBasicInfo 更新部署环境基本信息。
//
//	@ID				UpdateEnvBasicInfo
//	@Summary		更新部署环境基本信息
//	@Tags			env
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			envID	path		string								true	"环境 ID"
//	@Param			body	body		serializer.UpdateEnvBasicInfoInput	true	"更新环境基本信息请求"
//	@Success		200		{object}	serializer.EmptyOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/envs/{envID}/basic-info [put]
func (h *Handler) UpdateEnvBasicInfo(c *gin.Context) {
	var uriInput serializer.EnvURIInput
	var input serializer.UpdateEnvBasicInfoInput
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

	typeChanged := input.Type != nil && *input.Type != env.Type
	if typeChanged {
		if env.IsFeatureEnv() {
			bkerrs.AbortInvalidRequest(c, nil, i18n.Msg("cannot update type of feature environment"))
			return
		}
		// 修改环境类型还会改变该环境在 IAM 中的 env_type 归属，要求调用方对目标环境类型同样具备编辑权限，
		// 防止仅拥有部分环境类型的角色借修改类型越权或将自己锁死。
		if err = perm.NewManager().HasEditEnvPerm(ctx, env.WorkspaceID, *input.Type, env.ID.Hex()); err != nil {
			bkerrs.AbortWithErr(c, bkerrs.WrapIAMNoPermission(
				err, env.WorkspaceID, i18n.Msg("no permission to perform this operation on the environment"),
			))
			return
		}
	}

	updateData := &envmodel.EnvironmentUpdateData{}
	if input.DisplayName != nil {
		updateData.DisplayName = input.DisplayName
	}
	if input.Type != nil {
		updateData.Type = input.Type
	}

	svc := bkmsenv.NewEnvService(h.registry.DB)
	if err = svc.Update(ctx, env.ID, updateData); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "update env basic info"))
		return
	}
	if typeChanged {
		after := *env
		after.Type = *input.Type
		if rErr := customrole.ReapplyEnv(ctx, h.registry.DB, perm.NewManager(), env, &after); rErr != nil {
			log.Errorf(ctx, "reapply custom roles after env %s/%s type changed from %s to %s failed: %v",
				env.WorkspaceID, env.Name, env.Type, *input.Type, rErr)
		}
	}

	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeUpdate,
		audit.ResourceTypeEnv,
		env.ID.Hex(),
		audit.WithDataBefore(env),
		audit.WithDataAfter(updateData),
		audit.WithWorkspaceID(env.WorkspaceID),
		audit.WithEnvName(env.Name),
		audit.WithAppID(env.OwnerAppID),
	)

	ginutils.OK(c, serializer.EmptyOutput{})
}

// UpdateEnvCluster 更新部署环境集群配置。
//
//	@ID				UpdateEnvCluster
//	@Summary		更新部署环境集群配置
//	@Description	环境被北极星配置使用时，新集群须绑定与配置相同的北极星接入点，否则拒绝修改。
//	@Description	由空间接入集群时只能使用已接入空间的集群，否则返回详情码 CLUSTER_NOT_REGISTERED。
//	@Tags			env
//	@Accept			json
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			envID	path		string							true	"环境 ID"
//	@Param			body	body		serializer.UpdateEnvClusterInput	true	"更新环境集群配置请求"
//	@Success		200		{object}	serializer.EmptyOutput
//	@Failure		400		{object}	bkerrs.GinErrorOutput
//	@Router			/envs/{envID}/cluster [put]
func (h *Handler) UpdateEnvCluster(c *gin.Context) {
	var uriInput serializer.EnvURIInput
	var input serializer.UpdateEnvClusterInput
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

	updateData := &envmodel.EnvironmentUpdateData{}
	if input.ClusterID != "" {
		if err = h.checkClusterRegistered(ctx, env.WorkspaceID, input.ClusterID); err != nil {
			bkerrs.AbortWithErr(c, errors.Wrap(err, "check new cluster of env"))
			return
		}
		isFederation := bkmsenv.IsFederationCluster(input.ClusterID)
		updateData.ClusterID = &input.ClusterID
		updateData.ClusterType = &input.ClusterType
		updateData.IsFederation = &isFederation
	}
	if input.Namespace != "" {
		updateData.Namespace = &input.Namespace
	}
	err = binding.NewService(h.registry.DB).ValidateEnvClusterChange(ctx, *env, input.ClusterID)
	if err != nil {
		bkerrs.AbortWithErr(
			c,
			errors.Wrap(err, "validate polaris access point of the new cluster"),
			accesspointapierrs.Rules,
		)
		return
	}

	svc := bkmsenv.NewEnvService(h.registry.DB)
	if err = svc.Update(ctx, env.ID, updateData); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "update env cluster"),
			envapierrs.HasAppsCannotUpdateCluster,
			envapierrs.SharedNamespaceCannotUpdateCluster,
			envapierrs.HasNamespaceSharersCannotUpdateCluster,
			envapierrs.NamespaceOccupied,
		)
		return
	}

	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeUpdate,
		audit.ResourceTypeEnv,
		env.ID.Hex(),
		audit.WithDataBefore(env.Cluster),
		audit.WithDataAfter(updateData),
		audit.WithWorkspaceID(env.WorkspaceID),
		audit.WithEnvName(env.Name),
		audit.WithAppID(env.OwnerAppID),
	)

	ginutils.OK(c, serializer.EmptyOutput{})
}

// DeleteEnv 删除环境。
//
//	@ID			DeleteEnv
//	@Summary	删除环境
//	@Tags		env
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		envID	path		string	true	"环境 ID"
//	@Success	200		{object}	serializer.EmptyOutput
//	@Failure	400		{object}	bkerrs.GinErrorOutput
//	@Router		/envs/{envID} [delete]
func (h *Handler) DeleteEnv(c *gin.Context) {
	var uriInput serializer.EnvURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()
	env, err := ginperm.ValidateEnvByID(ctx, h.registry, uriInput.EnvID, ginperm.TypeDelete)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	envID := env.ID

	svc := bkmsenv.NewEnvService(h.registry.DB)
	if err = svc.Delete(ctx, envID); err != nil {
		bkerrs.AbortWithErr(c, errors.Wrap(err, "delete environment"),
			envapierrs.HasAppsCannotDelete,
			envapierrs.HasFeatureEnvsCannotDelete,
		)
		return
	}

	if err = bkmonitor.UnbindEnvFromAll(ctx, h.registry.DB, envID); err != nil {
		log.Warnf(ctx, "remove env %s from all APMs failed: %v", envID.Hex(), err)
	}

	go audit.AddOperationRecordAsync(
		ctx,
		audit.OperationTypeDelete,
		audit.ResourceTypeEnv,
		envID.Hex(),
		audit.WithDataBefore(env),
		audit.WithWorkspaceID(env.WorkspaceID),
		audit.WithEnvName(env.Name),
		audit.WithAppID(env.OwnerAppID),
	)

	ginutils.OK(c, serializer.EmptyOutput{})
}

// ListEnvTrafficLanes 获取指定环境下的泳道列表。
//
//	@ID				ListEnvTrafficLanes
//	@Summary		获取指定环境下的泳道列表
//	@Tags			env
//	@Produce		json
//	@Security		BkUserInfo
//	@Security		BkUserCredential
//	@Param			workspaceID	path		string							true	"工作空间 ID"
//	@Param			envName		path		string							true	"环境名称"
//	@Success		200			{object}	serializer.ListEnvTrafficLanesOutput
//	@Failure		400			{object}	bkerrs.GinErrorOutput
//	@Router			/workspaces/{workspaceID}/envs/{envName}/traffic-lanes [get]
func (h *Handler) ListEnvTrafficLanes(c *gin.Context) {
	var uriInput serializer.WorkspaceEnvNameURIInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}

	ctx := c.Request.Context()

	if err := perm.NewManager().HasViewWorkspacePerm(ctx, uriInput.WorkspaceID); err != nil {
		bkerrs.AbortWithErr(c, bkerrs.WrapIAMNoPermission(
			err, uriInput.WorkspaceID, i18n.Msg("no permission to perform this operation on the workspace"),
		))
		return
	}

	lanes, err := trafficmanager.New().ListTrafficLanes(ctx, uriInput.WorkspaceID, uriInput.EnvName)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrapf(
			err, "list workspace %s env %s traffic lanes", uriInput.WorkspaceID, uriInput.EnvName,
		))
		return
	}

	ginutils.OK(c, serializer.ListEnvTrafficLanesOutput{
		Data: lo.Map(lanes, func(lane *trafficmanager.TrafficLane, _ int) *serializer.TrafficLaneOutput {
			return new(serializer.TrafficLaneOutput).FromModel(lane)
		}),
	},
	)
}

// polarisAccessPointIDs 返回各环境所在集群对应的北极星接入点 ID（clusterID -> accessPointID），
// 见 accesspoint.Resolver.ResolveIDsByClusters
func (h *Handler) polarisAccessPointIDs(
	ctx context.Context, workspaceID string, envs ...envmodel.Environment,
) (map[string]string, error) {
	clusterIDs := lo.Map(envs, func(env envmodel.Environment, _ int) string { return env.Cluster.ClusterID })
	return accesspoint.NewResolver(h.registry.DB).ResolveIDsByClusters(ctx, workspaceID, clusterIDs)
}
