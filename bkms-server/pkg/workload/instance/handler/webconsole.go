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
	k8serrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	bkmsworkspace "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/account/auth"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/bcs"
	k8sclient "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/cluster"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/misc/audit"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/appmodelcore/workload/defaults"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/instance/serializer"
)

// consoleTarget 登录容器终端（WebConsole / WeTerm）的目标信息
type consoleTarget struct {
	app           *bkmsapp.Application
	workspace     *bkmsworkspace.Workspace
	env           *envmodel.Environment
	containerName string
}

// resolveConsoleTarget 校验应用编辑权限，并解析登录实例终端所需的空间、环境与容器名称。
//
// 涉及模型：App、Workspace、Environment。
func (h *Handler) resolveConsoleTarget(
	ctx context.Context, uriInput serializer.AppInstanceURIInput,
) (*consoleTarget, error) {
	// 校验 App 编辑权限
	app, err := perm.ValidateAppByID(ctx, h.registry, uriInput.AppID, perm.TypeEdit)
	if err != nil {
		return nil, err
	}
	workspace, err := store.Of(h.registry.DB, bkmsworkspace.Meta).
		Get(ctx, bkmsworkspace.ByWorkspaceID(app.WorkspaceID))
	if err != nil {
		return nil, errors.Wrapf(err, "get workspace %s of app %s", app.WorkspaceID, app.ID)
	}
	// 获取当前部署对应的集群环境
	env, err := h.envs().Get(ctx, envmodel.AppEnvByName(app.WorkspaceID, app.ID, uriInput.EnvName))
	if err != nil {
		return nil, errors.Wrapf(err, "get environment %s", uriInput.EnvName)
	}

	containerName := defaults.WorkloadMainContainerName
	// 非 AppModel 类应用主容器名称不一定是 main
	if !appruntime.IsAppModelType(app.Type) {
		clusterCfg, err := cluster.NewConfigForWorkspace(ctx, env.WorkspaceID, env.Cluster.ClusterID)
		if err != nil {
			return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "build cluster config")
		}
		podClient := k8sclient.NewPodClient(clusterCfg)
		containerName, err = podClient.GetFirstContainerName(ctx, env.Cluster.Namespace, uriInput.InstanceID)
		if err != nil {
			if k8serrors.IsNotFound(err) {
				return nil, bkerrs.Wrapf(
					err,
					bkerrs.ErrCodeNotFound,
					i18n.Msg("instance %s not found"),
					uriInput.InstanceID,
				)
			}
			return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "get first container name")
		}
	}
	return &consoleTarget{app: app, workspace: workspace, env: env, containerName: containerName}, nil
}

// CreateAppInstanceWebConsole 创建应用运行实例（Pod）WebConsole。
//
//	@ID			CreateAppInstanceWebConsole
//	@Summary	创建应用运行实例（Pod）WebConsole
//	@Tags		instance
//	@Accept		json
//	@Produce	json
//	@Security	BkUserInfo
//	@Security	BkUserCredential
//	@Param		appID		path		string										true	"应用 ID"
//	@Param		envName		path		string										true	"部署环境名称"
//	@Param		instanceID	path		string										true	"实例 ID"
//	@Param		body		body		serializer.CreateAppInstanceWebConsoleInput	false	"创建 WebConsole 请求"
//	@Success	200			{object}	serializer.CreateAppInstanceWebConsoleOutput
//	@Failure	400			{object}	bkerrs.GinErrorOutput
//	@Router		/apps/{appID}/envs/{envName}/instances/{instanceID}/web-console [post]
func (h *Handler) CreateAppInstanceWebConsole(c *gin.Context) {
	var uriInput serializer.AppInstanceURIInput
	var input serializer.CreateAppInstanceWebConsoleInput
	if err := ginutils.BindURI(c, &uriInput); err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	if c.Request.ContentLength > 0 {
		if err := ginutils.BindJSON(c, &input); err != nil {
			bkerrs.AbortWithErr(c, err)
			return
		}
	}
	// 兼容 v1 请求体里的 trafficLaneName 字段；创建 WebConsole 当前不需要泳道信息。
	_ = input.TrafficLaneName

	ctx := c.Request.Context()
	target, err := h.resolveConsoleTarget(ctx, uriInput)
	if err != nil {
		bkerrs.AbortWithErr(c, err)
		return
	}
	client, err := bcs.New(auth.MustGetUser(ctx))
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "initialize bcs client"))
		return
	}
	webConsoleURL, err := client.CreateWebConsole(
		ctx,
		target.workspace.BkSystems.BkBCSProjectCode,
		target.env.Cluster.ClusterID,
		target.env.Cluster.Namespace,
		uriInput.InstanceID,
		target.containerName,
		// 目前固定使用 sh 作为 web console 命令
		"/bin/sh",
	)
	if err != nil {
		bkerrs.AbortInternal(c, errors.Wrap(err, "get web console url"))
		return
	}

	// 创建 WebConsole 操作记录
	go audit.AddOperationRecordAsync(
		context.WithoutCancel(ctx),
		audit.OperationTypeCreate,
		audit.ResourceTypeInstance,
		uriInput.InstanceID,
		audit.WithAttribute(audit.AttributeWebConsole),
		audit.WithWorkspaceID(target.app.WorkspaceID),
		audit.WithAppID(target.app.ID),
		audit.WithEnvName(uriInput.EnvName),
	)
	ginutils.OK(c, serializer.CreateAppInstanceWebConsoleOutput{
		Data: &serializer.WebConsoleInfoOutputObj{URL: webConsoleURL},
	})
}
