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
	"errors"
	"fmt"

	"github.com/gin-gonic/gin"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app/appcfg"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/appruntime"
	bkmsenv "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	helmdeploy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/helm"
	helmapierrs "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/helm/apierrs"
	k8sclient "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/kubernetes/client"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/workload/image/snapshot"
)

// validateAppModelDeployAppEnv 是 AppModel 部署相关 handler 的统一前置校验。
// expectedFramework 为旧 trpc / taf 专属接口要求的应用框架；bkmsapp-deploys 传空字符串，不校验框架。
func (h *Handler) validateAppModelDeployAppEnv(
	ctx context.Context,
	appID string,
	envName string,
	permType ginperm.Type,
	expectedFramework string,
) (*bkmsapp.Application, *bkmsenv.Environment, error) {
	app, env, err := ginperm.ValidateAppEnvByName(ctx, h.registry, appID, envName, permType)
	if err != nil {
		return nil, nil, err
	}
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

// wrapDeployErr 只对命中部署规则的错误返回业务提示，其余错误由统一出口按 500 处理
func wrapDeployErr(err error, msg string) error {
	return bkerrs.Match(bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, msg), deployErrRules)
}

var deployErrRules = bkerrs.Rules(
	bkerrs.WhenIs(appcfg.ErrAppConfigFileNotFound, bkerrs.ErrCodeNotFound, i18n.Msg("values file not found")),
	helmapierrs.ChartNotFound,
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
	matchDeployFailure,
)

// matchDeployFailure 区分 Helm 配置错误和资源下发失败，直接调用 Kubernetes 的路径只映射资源耗尽
func matchDeployFailure(err error) *bkerrs.Error {
	var helmErr *helmdeploy.DeployError
	var statusErr *k8serrors.StatusError
	var reason string
	switch {
	case errors.As(err, &helmErr):
		switch helmErr.Stage {
		case helmdeploy.StageChartLint:
			return bkerrs.Wrapf(
				err, bkerrs.ErrCodeInvalidRequest, i18n.Msg("chart validation failed: %s"), helmErr.Error(),
			)
		case helmdeploy.StageValues:
			return bkerrs.Wrapf(
				err, bkerrs.ErrCodeInvalidRequest, i18n.Msg("invalid values configuration: %s"), helmErr.Error(),
			)
		case helmdeploy.StageRelease:
			// 一次安装可能有多个资源失败，不能用第一条 StatusError 替换 Helm 汇总的原因
			reason = helmErr.Error()
		default:
			return nil
		}
	case errors.As(err, &statusErr):
		reason = statusErr.Error()
	default:
		return nil
	}

	// 地址池耗尽也是 Kubernetes InternalError，必须先于集群故障判断
	if k8sclient.IsResourceExhausted(reason) {
		return bkerrs.Wrapf(
			err, bkerrs.ErrCodeResourceExhausted, i18n.Msg("target cluster resource exhausted: %s"), reason,
		)
	}

	if helmErr == nil || helmErr.IsInfraFailure() {
		return nil
	}

	return bkerrs.Wrapf(err, bkerrs.ErrCodeInvalidRequest, i18n.Msg("helm deployment failed: %s"), reason)
}
