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

// Package handler 包含部署相关 Gin API 的 handler
package handler

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/pkg/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

// validateHelmDeployAppEnv 校验 appID、envName 和应用权限，并返回部署环境信息
func (h *Handler) validateHelmDeployAppEnv(
	ctx context.Context,
	appID string,
	envName string,
	permType ginperm.Type,
) (*bkmsapp.Application, *bkmsenv.Environment, error) {
	app, err := ginperm.ValidateAppByID(ctx, h.registry, appID, permType)
	if err != nil {
		return nil, nil, err
	}
	env, err := store.Of(h.registry.DB, bkmsenv.EnvMeta).
		Get(ctx, bkmsenv.AppEnvByName(app.WorkspaceID, app.ID, envName))
	if err != nil {
		return nil, nil, errors.Wrapf(err, "get workspace %s env %s", app.WorkspaceID, envName)
	}
	return app, env, nil
}

// validateAppModelDeployAppEnv 是 AppModel 部署相关 handler 的统一前置校验。
// expectedFramework 为旧 trpc / taf 专属接口要求的应用框架；bkmsapp-deploys 传空字符串，不校验框架。
func (h *Handler) validateAppModelDeployAppEnv(
	ctx context.Context,
	appID string,
	envName string,
	permType ginperm.Type,
	requireDeployEnvPerm bool,
	expectedFramework string,
	obs *ginutils.DeprecatedRouteObserver,
) (*bkmsapp.Application, *bkmsenv.Environment, error) {
	app, env, err := ginperm.ValidateAppEnvByName(ctx, h.registry, appID, envName, permType)
	if err != nil {
		return nil, nil, err
	}
	obs.SetApp(app.WorkspaceID, app.ID)
	if !appruntime.IsAppModelType(app.Type) {
		return nil, nil, bkerrs.New(
			bkerrs.ErrCodeInvalidRequest, i18n.Msg("this operation requires an AppModel app"),
		)
	}
	if !appMatchesFramework(app, expectedFramework) {
		return nil, nil, bkerrs.Errorf(
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("app type %s does not match expected framework %s"),
			app.Type,
			expectedFramework,
		)
	}
	if requireDeployEnvPerm {
		if err = perm.NewManager().HasDeployEnvPerm(ctx, app.WorkspaceID, envName); err != nil {
			return nil, nil, bkerrs.WrapIAMNoPermission(
				err, app.WorkspaceID, i18n.Msg("no permission to perform this operation on the environment"),
			)
		}
	}
	return app, env, nil
}

// bindOptionalJSON 兼容旧 PUT 接口可只依赖路径参数的调用方式；请求体存在时仍按 Gin JSON binding 校验
func (h *Handler) bindOptionalJSON(c *gin.Context, obj any) error {
	if c.Request.Body == nil || c.Request.ContentLength == 0 {
		return nil
	}
	return ginutils.BindJSON(c, obj)
}

// newSnapshotService 创建镜像快照服务，用于 Helm 部署前检查镜像晋级状态
func (h *Handler) newSnapshotService() *snapshot.Service {
	return snapshot.NewService(h.registry.DB)
}

// genDeployInfo 生成部署信息（用于日志输出标识部署详情）
func genDeployInfo(workspaceID, appID, envName, trafficLaneName string) string {
	info := fmt.Sprintf("<deploy workspace: %s, app: %s, env: %s", workspaceID, appID, envName)
	if trafficLaneName != "" {
		info += fmt.Sprintf(", lane: %s", trafficLaneName)
	}
	return info + ">"
}

// wrapDeployErr 将部署相关步骤的错误包装为 API 错误：共用命名空间的环境不支持当前部署（Helm 应用、使用组件）时
// 返回带 SHARED_NAMESPACE_UNSUPPORTED 详情码的 400，供前端展示对应提示；其余错误按服务端错误处理。
func wrapDeployErr(err error, msg string) error {
	return bkerrs.Match(bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, msg), deployErrRules)
}

var deployErrRules = bkerrs.Rules(
	bkerrs.WhenIs(appcfg.ErrAppConfigFileNotFound, bkerrs.ErrCodeNotFound, i18n.Msg("values file not found")),
	bkerrs.WhenIsFunc(bkmsenv.ErrSharedNamespaceUnsupported, func(err error) *bkerrs.Error {
		return bkerrs.Wrap(
			err,
			bkerrs.ErrCodeInvalidRequest,
			i18n.Msg("the environment shares a namespace and does not support this deployment"),
		).SetDetails(bkerrs.NewDetail(
			bkerrs.ErrDetailCodeSharedNamespaceUnsupported,
			"environment shares namespace with other environments, helm apps and components are not supported",
			bkerrs.WithSystem(bkerrs.SystemName),
		))
	}),
)
