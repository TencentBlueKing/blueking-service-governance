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

	"github.com/pkg/errors"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	alertstrategy "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/observability/bkmonitor/alert/strategy"
	ginperm "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/ginutils/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

func (h *Handler) alertStrategyService() *alertstrategy.Service {
	return alertstrategy.NewService(h.registry.DB)
}

func (h *Handler) loadStrategyContext(
	ctx context.Context,
	workspaceID, appID, strategyID string,
	permType ginperm.Type,
) (*bkmsapp.Application, *workspace.Workspace, bson.ObjectID, error) {
	app, err := validateAppInWorkspace(ctx, h.registry, workspaceID, appID, permType)
	if err != nil {
		return nil, nil, bson.NilObjectID, err
	}
	ws, err := h.workspaces().Get(ctx, workspace.ByWorkspaceID(app.WorkspaceID))
	if err != nil {
		return nil, nil, bson.NilObjectID, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "get workspace")
	}
	strategyObjID, err := bson.ObjectIDFromHex(strategyID)
	if err != nil {
		return nil, nil, bson.NilObjectID, bkerrs.Errorf(
			bkerrs.ErrCodeInvalidRequest, i18n.Msg("invalid alert strategy ID"),
		)
	}
	if _, err = getAlertStrategyInApp(ctx, h.registry, strategyObjID, workspaceID, appID); err != nil {
		return nil, nil, bson.NilObjectID, wrapAlertStrategyLookupErr(err)
	}
	return app, ws, strategyObjID, nil
}

func wrapAlertStrategyLookupErr(err error) error {
	if errors.Is(err, alertstrategy.ErrNotFound) {
		return bkerrs.Wrap(err, bkerrs.ErrCodeNotFound, i18n.Msg("alert strategy not found"))
	}
	return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "get alert strategy")
}

func getAlertStrategyInApp(
	ctx context.Context,
	registry *storereg.Registry,
	strategyID bson.ObjectID,
	workspaceID, appID string,
) (*alertstrategy.AlertStrategy, error) {
	return store.Of(registry.DB, alertstrategy.Meta).Get(
		ctx, store.ByID(strategyID), alertstrategy.ByApp(workspaceID, appID),
	)
}

func validateAppInWorkspace(
	ctx context.Context,
	registry *storereg.Registry,
	workspaceID, appID string,
	permType ginperm.Type,
) (*bkmsapp.Application, error) {
	app, err := ginperm.ValidateAppInAllEnvs(ctx, registry, appID, permType)
	if err != nil {
		return nil, err
	}
	if app.WorkspaceID != workspaceID {
		return nil, bkerrs.Errorf(
			bkerrs.ErrCodeNotFound, i18n.Msg("app %s not found in workspace %s"), appID, workspaceID,
		)
	}
	return app, nil
}

// validateAppEnvInWorkspace 校验应用归属于指定空间及查看权限：指定 envName 时仅检查该环境，
// 为空时查询全部环境告警，需要全部环境的查看权限。
func validateAppEnvInWorkspace(
	ctx context.Context,
	registry *storereg.Registry,
	workspaceID, appID, envName string,
) (*bkmsapp.Application, *envmodel.Environment, error) {
	if envName == "" {
		app, err := validateAppInWorkspace(ctx, registry, workspaceID, appID, ginperm.TypeView)
		return app, nil, err
	}
	app, env, err := ginperm.ValidateAppEnvByName(ctx, registry, appID, envName, ginperm.TypeView)
	if err != nil {
		return nil, nil, err
	}
	if app.WorkspaceID != workspaceID {
		return nil, nil, bkerrs.Errorf(
			bkerrs.ErrCodeNotFound, i18n.Msg("app %s not found in workspace %s"), appID, workspaceID,
		)
	}
	return app, env, nil
}
