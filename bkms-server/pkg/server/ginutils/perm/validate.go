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

	"github.com/samber/lo"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkiam"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/bkerrs"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/i18n"
	bkmsapp "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/app"
	envmodel "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/env/model"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/core/workspace"
	deploystatus "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/deploy/status"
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
	// TypeViewInEnv checks the permission to view an app's deployments and runtime (instances, logs, events,
	// topology, deploy records) in an env, only used by app-env checks of the deploy management page.
	TypeViewInEnv Type = "view_in_env"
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
		return checkAppEnvPerm(ctx, env.WorkspaceID, env.OwnerAppID, authEnv, TypeDeploy)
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
// TypeView/TypeEdit check app-level permissions before loading env;
// TypeViewInEnv/TypeDeploy check view_app_in_env/deploy_app_to_env after loading env.
func ValidateAppEnvByName(
	ctx context.Context, registry *storereg.Registry, appID, envName string, permType Type,
) (*bkmsapp.Application, *envmodel.Environment, error) {
	app, err := getAppByID(ctx, registry, appID)
	if err != nil {
		return nil, nil, err
	}
	isAppEnvPerm := permType == TypeViewInEnv || permType == TypeDeploy
	if !isAppEnvPerm {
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
	if isAppEnvPerm {
		if err = ValidateAppEnvPerm(ctx, registry, app, env, permType); err != nil {
			return nil, nil, err
		}
	}
	return app, env, nil
}

// ValidateAppEnvPerm checks an app-env permission (TypeViewInEnv or TypeDeploy) of an already loaded app
// in an already loaded env. Feature envs are checked by their source standard env.
func ValidateAppEnvPerm(
	ctx context.Context, registry *storereg.Registry, app *bkmsapp.Application, env *envmodel.Environment,
	permType Type,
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
	return checkAppEnvPerm(ctx, app.WorkspaceID, app.ID, authEnv, permType)
}

// FilterAppEnvs returns the envs in which the user has permType (TypeViewInEnv or TypeDeploy) on the app,
// with a single IAM request.
func FilterAppEnvs(
	ctx context.Context, registry *storereg.Registry, app *bkmsapp.Application, envs []envmodel.Environment,
	permType Type,
) ([]envmodel.Environment, error) {
	allowed, err := allowedAppEnvs(ctx, registry, app.WorkspaceID, []string{app.ID}, envs, permType)
	if err != nil {
		return nil, err
	}
	return lo.Filter(envs, func(env envmodel.Environment, _ int) bool { return allowed(app.ID, env.ID.Hex()) }), nil
}

// FilterViewableEnvs returns the standard envs the user can view (view_env), with a single IAM request.
func FilterViewableEnvs(
	ctx context.Context, workspaceID string, envs []envmodel.Environment,
) ([]envmodel.Environment, error) {
	if len(envs) == 0 {
		return envs, nil
	}
	refs := lo.Map(envs, func(env envmodel.Environment, _ int) bkiam.EnvRef {
		return bkiam.EnvRef{EnvID: env.ID.Hex(), EnvType: env.Type}
	})
	viewable, err := perm.NewManager().FilterViewableEnvs(ctx, workspaceID, refs)
	if err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "filter envs by permission")
	}
	return lo.Filter(envs, func(env envmodel.Environment, _ int) bool { return viewable.Has(env.ID.Hex()) }), nil
}

// ValidateAppEnvNamesPerm checks that the user has permType (TypeViewInEnv or TypeDeploy) on the app in every
// named env with a single IAM request, and returns the no-permission error of the first denied env.
// Names of envs that do not exist or are not available to the app are skipped.
func ValidateAppEnvNamesPerm(
	ctx context.Context, registry *storereg.Registry, app *bkmsapp.Application, envNames []string,
	permType Type,
) error {
	envs, err := store.Of(registry.DB, envmodel.EnvMeta).List(ctx,
		envmodel.InWorkspace(app.WorkspaceID), envmodel.AvailableToApp(app.ID),
		store.Where("name", bson.M{"$in": envNames}),
	)
	if err != nil {
		return bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "list app envs by names")
	}
	allowed, err := allowedAppEnvs(ctx, registry, app.WorkspaceID, []string{app.ID}, envs, permType)
	if err != nil {
		return err
	}
	denied, found := lo.Find(envs, func(env envmodel.Environment) bool { return !allowed(app.ID, env.ID.Hex()) })
	if !found {
		return nil
	}
	// 用单环境校验生成与其他接口一致的无权限错误
	return ValidateAppEnvPerm(ctx, registry, app, &denied, permType)
}

// FilterAppDeployStatuses keeps the deploy statuses (keyed by app ID) in envs where the user can view
// the app on the deploy management page, with a single IAM request.
func FilterAppDeployStatuses(
	ctx context.Context, registry *storereg.Registry, workspaceID string,
	statuses map[string][]deploystatus.AppDeployStatus,
) (map[string][]deploystatus.AppDeployStatus, error) {
	appIDs := lo.Keys(statuses)
	envs, err := envmodel.ListBatchAppEnvs(ctx, registry.DB, workspaceID, appIDs)
	if err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "list app envs")
	}
	allowed, err := allowedAppEnvs(ctx, registry, workspaceID, appIDs, envs, TypeViewInEnv)
	if err != nil {
		return nil, err
	}
	return lo.MapValues(
		statuses,
		func(rows []deploystatus.AppDeployStatus, appID string) []deploystatus.AppDeployStatus {
			return lo.Filter(
				rows,
				func(row deploystatus.AppDeployStatus, _ int) bool { return allowed(appID, row.EnvID) },
			)
		},
	), nil
}

// allowedAppEnvs checks permType on every app × env pair (a feature env only pairs with its owner app)
// with a single IAM request, and returns a predicate by app ID and env ID.
// Feature envs are checked by their source standard env; a feature env whose source env no longer exists
// is treated as not permitted.
func allowedAppEnvs(
	ctx context.Context, registry *storereg.Registry, workspaceID string, appIDs []string,
	envs []envmodel.Environment, permType Type,
) (func(appID, envID string) bool, error) {
	authEnvs, err := resolveAuthEnvs(ctx, registry, workspaceID, envs)
	if err != nil {
		return nil, err
	}
	refOf := func(appID, envID string) (bkiam.AppEnvRef, bool) {
		authEnv, ok := authEnvs[envID]
		if !ok {
			return bkiam.AppEnvRef{}, false
		}
		return bkiam.AppEnvRef{AppID: appID, EnvID: authEnv.ID.Hex(), EnvType: authEnv.Type}, true
	}
	var refs []bkiam.AppEnvRef
	for i := range envs {
		pairApps := appIDs
		if envs[i].IsFeatureEnv() {
			pairApps = []string{envs[i].OwnerAppID}
		}
		for _, appID := range pairApps {
			if ref, ok := refOf(appID, envs[i].ID.Hex()); ok {
				refs = append(refs, ref)
			}
		}
	}
	if len(refs) == 0 {
		return func(string, string) bool { return false }, nil
	}

	action := lo.Ternary(permType == TypeDeploy, perm.AppEnvAction.Deploy, perm.AppEnvAction.View)
	allowed, err := perm.NewManager().AppEnvsActionAllowed(ctx, workspaceID, refs, action)
	if err != nil {
		return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "filter app envs by permission")
	}
	return func(appID, envID string) bool {
		ref, ok := refOf(appID, envID)
		return ok && allowed[ref]
	}, nil
}

// resolveAuthEnvs maps each env ID (hex) to the standard env used for authorization (itself or its source env).
// Source envs absent from envs are loaded with one query; feature envs whose source env is gone are omitted.
func resolveAuthEnvs(
	ctx context.Context, registry *storereg.Registry, workspaceID string, envs []envmodel.Environment,
) (map[string]*envmodel.Environment, error) {
	stdEnvByID := make(map[bson.ObjectID]*envmodel.Environment, len(envs))
	for i := range envs {
		if !envs[i].IsFeatureEnv() {
			stdEnvByID[envs[i].ID] = &envs[i]
		}
	}
	if lo.SomeBy(envs, func(env envmodel.Environment) bool {
		_, ok := stdEnvByID[env.SourceEnvID]
		return env.IsFeatureEnv() && !ok
	}) {
		stdEnvs, err := store.Of(registry.DB, envmodel.EnvMeta).List(ctx, envmodel.StdEnvsIn(workspaceID))
		if err != nil {
			return nil, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "list standard envs")
		}
		for i := range stdEnvs {
			stdEnvByID[stdEnvs[i].ID] = &stdEnvs[i]
		}
	}

	authEnvs := make(map[string]*envmodel.Environment, len(envs))
	for i := range envs {
		authID := envs[i].ID
		if envs[i].IsFeatureEnv() {
			authID = envs[i].SourceEnvID
		}
		if authEnv, ok := stdEnvByID[authID]; ok {
			authEnvs[envs[i].ID.Hex()] = authEnv
		}
	}
	return authEnvs, nil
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

func checkAppEnvPerm(
	ctx context.Context, workspaceID, appID string, authEnv *envmodel.Environment, permType Type,
) error {
	var err error
	permMgr, envID := perm.NewManager(), authEnv.ID.Hex()
	switch permType {
	case TypeViewInEnv:
		err = permMgr.HasViewAppInEnvPerm(ctx, workspaceID, appID, authEnv.Type, envID)
	case TypeDeploy:
		err = permMgr.HasDeployAppToEnvPerm(ctx, workspaceID, appID, authEnv.Type, envID)
	default:
		return bkerrs.Errorf(bkerrs.ErrCodeInternalServerError, "invalid app env permission type: %v", permType)
	}
	if err != nil {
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
