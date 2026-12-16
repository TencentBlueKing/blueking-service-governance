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

// Package perm provides reusable Gin permission and path-resource validation helpers.
package perm

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/perm"
	storereg "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/server/registry"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// Type defines the permission type required by a route.
type Type string

const (
	// TypeView checks view permission.
	TypeView Type = "view"
	// TypeEdit checks edit permission.
	TypeEdit Type = "edit"
	// TypeDelete checks delete permission.
	TypeDelete Type = "delete"
	// TypeDeploy checks the permission to deploy an app to an env, only used by app-env checks.
	TypeDeploy Type = "deploy"
)

// ValidateWorkspaceByID validates and returns a workspace by a `workspaceID`
// path parameter, then checks the requested permission. It's usually used in
// APIs with {workspaceID} in path, such as "/workspaces/{workspaceID}/...".
//
// Parameters:
// - registry: stores and services used by Gin handlers.
// - workspaceID: the workspace ID from path parameters.
// - permType: the type of permission to check.
//
// The error returned from this function is an instance of bkerrs and can be
// returned directly to the client without any wrapping.
func ValidateWorkspaceByID(
	ctx context.Context,
	registry *storereg.Registry,
	workspaceID string,
	permType Type,
) (*workspace.Workspace, error) {
	ws, err := getWorkspaceByID(ctx, registry, workspaceID)
	if err != nil {
		return nil, err
	}

	permMgr := perm.NewManager()
	switch permType {
	case TypeView:
		err = permMgr.HasViewWorkspacePerm(ctx, ws.ID)
	case TypeEdit:
		err = permMgr.HasEditWorkspacePerm(ctx, ws.ID)
	case TypeDelete:
		err = permMgr.HasDeleteWorkspacePerm(ctx, ws.ID)
	default:
		return nil, bkerrs.New(bkerrs.ErrCodeInternalServerError, "invalid permission type")
	}
	if err != nil {
		return nil, bkerrs.WrapIAMNoPermission(
			err, ws.ID, i18n.Msg("no permission to perform this operation on the workspace"),
		)
	}
	return ws, nil
}

// ValidateWorkspaceForAppCreate validates the workspace referenced by a
// `workspaceID` path parameter, then checks create-app permission within that
// workspace. It's used by APIs that create apps under
// "/workspaces/{workspaceID}/...".
//
// The error returned from this function is an instance of bkerrs and can be
// returned directly to the client without any wrapping.
func ValidateWorkspaceForAppCreate(
	ctx context.Context,
	registry *storereg.Registry,
	workspaceID string,
) (*workspace.Workspace, error) {
	ws, err := getWorkspaceByID(ctx, registry, workspaceID)
	if err != nil {
		return nil, err
	}

	err = perm.NewManager().HasCreateAppPerm(ctx, ws.ID)
	if err != nil {
		return nil, bkerrs.WrapIAMNoPermission(err, ws.ID, i18n.Msg("no permission to create apps in the workspace"))
	}
	return ws, nil
}

// ValidateWorkspaceForEnvCreate validates the workspace by `workspaceID` and checks create-env permission.
func ValidateWorkspaceForEnvCreate(
	ctx context.Context, registry *storereg.Registry, workspaceID string,
) (*workspace.Workspace, error) {
	ws, err := getWorkspaceByID(ctx, registry, workspaceID)
	if err != nil {
		return nil, err
	}
	if err = perm.NewManager().HasCreateEnvPerm(ctx, ws.ID); err != nil {
		return nil, bkerrs.WrapIAMNoPermission(
			err, ws.ID, i18n.Msg("no permission to perform this operation on the environment"),
		)
	}
	return ws, nil
}

func getWorkspaceByID(
	ctx context.Context,
	registry *storereg.Registry,
	workspaceID string,
) (*workspace.Workspace, error) {
	if workspaceID == "" {
		return nil, bkerrs.New(bkerrs.ErrCodeInvalidRequest, i18n.Msg("workspace ID is required"))
	}

	ws, err := store.Of(registry.DB, workspace.Meta).Get(ctx, workspace.ByWorkspaceID(workspaceID))
	if err != nil {
		if errors.Is(err, workspace.ErrWorkspaceNotFound) {
			return nil, bkerrs.Errorf(bkerrs.ErrCodeNotFound, i18n.Msg("workspace %s not found"), workspaceID)
		}
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "get workspace")
	}
	return ws, nil
}

// ValidateEnvByID validates and returns an environment by `envID`, then checks the requested permission.
func ValidateEnvByID(
	ctx context.Context, registry *storereg.Registry, envID string, permType Type,
) (*envmodel.Environment, error) {
	env, err := getEnvByID(ctx, registry, envID)
	if err != nil {
		return nil, err
	}
	if err = validateEnv(ctx, registry, env, permType); err != nil {
		return nil, err
	}
	return env, nil
}

// ValidateEnvByName validates the workspace (existence + view perm) and named env, then checks the requested perm.
func ValidateEnvByName(
	ctx context.Context, registry *storereg.Registry, workspaceID, envName string, permType Type,
) (*envmodel.Environment, error) {
	ws, err := ValidateWorkspaceByID(ctx, registry, workspaceID, TypeView)
	if err != nil {
		return nil, err
	}
	env, err := getEnv(ctx, registry, envmodel.ByName(ws.ID, envName), envName)
	if err != nil {
		return nil, err
	}
	if err = validateEnv(ctx, registry, env, permType); err != nil {
		return nil, err
	}
	return env, nil
}

// validateEnv checks permType on an already loaded env:
//   - Standard env: workspace env CRUD (view_env / edit_env / delete_env).
//   - Feature env: view/edit by OwnerAppID; delete by source env deploy_app_to_env
//     (orphan falls back to edit_workspace).
func validateEnv(ctx context.Context, registry *storereg.Registry, env *envmodel.Environment, permType Type) error {
	if env.IsFeatureEnv() {
		return validateFeatureEnv(ctx, registry, env, permType)
	}
	var err error
	permMgr, envID := perm.NewManager(), env.ID.Hex()
	switch permType {
	case TypeView:
		err = permMgr.HasViewEnvPerm(ctx, env.WorkspaceID, env.Type, envID)
	case TypeEdit:
		err = permMgr.HasEditEnvPerm(ctx, env.WorkspaceID, env.Type, envID)
	case TypeDelete:
		err = permMgr.HasDeleteEnvPerm(ctx, env.WorkspaceID, env.Type, envID)
	default:
		return bkerrs.Errorf(bkerrs.ErrCodeInternalServerError, "invalid permission type: %v", permType)
	}
	if err != nil {
		return bkerrs.WrapIAMNoPermission(
			err, env.WorkspaceID, i18n.Msg("no permission to perform this operation on the environment"),
		)
	}
	return nil
}

func validateFeatureEnv(
	ctx context.Context, registry *storereg.Registry, env *envmodel.Environment, permType Type,
) error {
	switch permType {
	case TypeView, TypeEdit:
		return checkAppPerm(ctx, env.WorkspaceID, env.OwnerAppID, permType)
	case TypeDelete:
		authEnv, err := envmodel.ResolveAuthEnv(ctx, registry.DB, env)
		if err != nil {
			return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "resolve auth env")
		}
		// 来源标准环境已删除的孤儿特性环境：删除时回退为校验空间编辑权限，避免管理员无法清理
		if authEnv == nil {
			if err = perm.NewManager().HasEditWorkspacePerm(ctx, env.WorkspaceID); err != nil {
				return bkerrs.WrapIAMNoPermission(
					err, env.WorkspaceID, i18n.Msg("no permission to perform this operation on the workspace"),
				)
			}
			return nil
		}
		return checkDeployAppToEnvPerm(ctx, env.WorkspaceID, env.OwnerAppID, authEnv)
	default:
		return bkerrs.Errorf(bkerrs.ErrCodeInternalServerError, "invalid permission type: %v", permType)
	}
}

// ValidateAppByID validates and returns an app by `appID`, then checks the requested permission.
func ValidateAppByID(
	ctx context.Context, registry *storereg.Registry, appID string, permType Type,
) (*bkmsapp.Application, error) {
	app, err := getAppByID(ctx, registry, appID)
	if err != nil {
		return nil, err
	}
	if err = checkAppPerm(ctx, app.WorkspaceID, app.ID, permType); err != nil {
		return nil, err
	}
	return app, nil
}

// ValidateAppEnvByName validates and returns an app and env by `appID` and `envName`.
// TypeView/TypeEdit check app-level permissions before loading env; TypeDeploy checks deploy_app_to_env.
func ValidateAppEnvByName(
	ctx context.Context, registry *storereg.Registry, appID, envName string, permType Type,
) (*bkmsapp.Application, *envmodel.Environment, error) {
	app, err := getAppByID(ctx, registry, appID)
	if err != nil {
		return nil, nil, err
	}
	if permType != TypeDeploy {
		if err = checkAppPerm(ctx, app.WorkspaceID, app.ID, permType); err != nil {
			return nil, nil, err
		}
	}
	if envName == "" {
		return nil, nil, bkerrs.New(bkerrs.ErrCodeInvalidRequest, i18n.Msg("environment name is required"))
	}
	env, err := getEnv(ctx, registry, envmodel.AppEnvByName(app.WorkspaceID, app.ID, envName), envName)
	if err != nil {
		return nil, nil, err
	}
	if permType == TypeDeploy {
		if err = ValidateAppDeployEnv(ctx, registry, app, env); err != nil {
			return nil, nil, err
		}
	}
	return app, env, nil
}

// ValidateAppDeployEnv checks deploy_app_to_env permission of an already loaded app in an already loaded env.
func ValidateAppDeployEnv(
	ctx context.Context, registry *storereg.Registry, app *bkmsapp.Application, env *envmodel.Environment,
) error {
	authEnv, err := envmodel.ResolveAuthEnv(ctx, registry.DB, env)
	if err != nil {
		return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "resolve auth env")
	}
	if authEnv == nil {
		return bkerrs.Errorf(
			bkerrs.ErrCodeInternalServerError,
			"invalid source env %s of feature env %s", env.SourceEnvID.Hex(), env.Name,
		)
	}
	return checkDeployAppToEnvPerm(ctx, app.WorkspaceID, app.ID, authEnv)
}

func checkAppPerm(ctx context.Context, workspaceID, appID string, permType Type) error {
	var err error
	permMgr := perm.NewManager()
	switch permType {
	case TypeView:
		err = permMgr.HasViewAppPerm(ctx, workspaceID, appID)
	case TypeEdit:
		err = permMgr.HasEditAppPerm(ctx, workspaceID, appID)
	case TypeDelete:
		err = permMgr.HasDeleteAppPerm(ctx, workspaceID, appID)
	default:
		return bkerrs.New(bkerrs.ErrCodeInternalServerError, "invalid permission type")
	}
	if err != nil {
		return bkerrs.WrapIAMNoPermission(
			err, workspaceID, i18n.Msg("no permission to perform this operation on the app"),
		)
	}
	return nil
}

func checkDeployAppToEnvPerm(ctx context.Context, workspaceID, appID string, authEnv *envmodel.Environment) error {
	if err := perm.NewManager().HasDeployAppToEnvPerm(
		ctx, workspaceID, appID, authEnv.Type, authEnv.ID.Hex(),
	); err != nil {
		return bkerrs.WrapIAMNoPermission(err, workspaceID, i18n.Msg("no permission to perform this operation"))
	}
	return nil
}

func getAppByID(ctx context.Context, registry *storereg.Registry, appID string) (*bkmsapp.Application, error) {
	if appID == "" {
		return nil, bkerrs.New(bkerrs.ErrCodeInvalidRequest, i18n.Msg("app ID is required"))
	}
	app, err := store.Of(registry.DB, bkmsapp.AppMeta).Get(ctx, bkmsapp.ByID(appID))
	if err != nil {
		if errors.Is(err, bkmsapp.ErrAppNotFound) {
			return nil, bkerrs.Errorf(bkerrs.ErrCodeNotFound, i18n.Msg("app %s not found"), appID)
		}
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "get app")
	}
	return app, nil
}

func getEnv(
	ctx context.Context, registry *storereg.Registry, opt store.Opt, ref string,
) (*envmodel.Environment, error) {
	env, err := store.Of(registry.DB, envmodel.EnvMeta).Get(ctx, opt)
	if err != nil {
		if errors.Is(err, envmodel.ErrEnvNotFound) {
			return nil, bkerrs.Errorf(bkerrs.ErrCodeNotFound, i18n.Msg("environment %s not found"), ref)
		}
		return nil, bkerrs.Wrapf(err, bkerrs.ErrCodeInternalServerError, "get environment %s", ref)
	}
	return env, nil
}

func getEnvByID(ctx context.Context, registry *storereg.Registry, envID string) (*envmodel.Environment, error) {
	if envID == "" {
		return nil, bkerrs.New(bkerrs.ErrCodeInvalidRequest, i18n.Msg("environment ID is required"))
	}
	envBsonID, err := bson.ObjectIDFromHex(envID)
	if err != nil {
		return nil, bkerrs.Wrapf(err, bkerrs.ErrCodeInvalidArgument, i18n.Msg("invalid environment ID %s"), envID)
	}
	return getEnv(ctx, registry, store.ByID(envBsonID), envID)
}
