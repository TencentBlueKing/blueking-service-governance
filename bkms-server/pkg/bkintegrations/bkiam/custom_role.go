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

package bkiam

import (
	"context"
	"slices"
	"sync"

	"github.com/google/uuid"
	"github.com/pkg/errors"
	"github.com/samber/lo"

	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkiam/actions"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkiam/role"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/bkintegrations/bkiam/scope"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/config"
	log "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/common/logging"
	cloudapiiam "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/iam"
	cloudapiiamtypes "github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/infras/cloudapi/iam/types"
	"github.com/TencentBlueKing/blueking-service-governance/bkms-server/pkg/store"
)

// ErrNotCustomRole 角色不是自定义角色，不能修改权限、范围或删除
var ErrNotCustomRole = errors.New("role is not a custom role")

// ResourceRef 授权路径中的资源，名称仅用于权限中心展示
type ResourceRef struct {
	ID   string
	Name string
}

// EnvResourceRef 授权路径中的标准环境，Type 为环境当前类型
type EnvResourceRef struct {
	ID   string
	Name string
	Type string
}

// CustomRoleMonitorData 自定义角色在监控中的授权数据。
//
// BKMS 用 iframe 嵌入 APM 页面，需要用户本人有 APM 查看权限。自定义角色只授予范围内环境
// 绑定的 APM 应用的查看权限，以及它依赖的业务访问（范围是整个监控空间）。
type CustomRoleMonitorData struct {
	SpaceID   string
	SpaceName string
	// AllApms 环境范围为全部时授予空间下全部 APM 应用，包括之后新建的
	AllApms bool
	// Apms 范围内环境绑定的 APM 应用，ID 为监控的 APM 应用 ID
	Apms []ResourceRef
}

// CustomRoleData 生成自定义角色授权所需的数据
type CustomRoleData struct {
	WorkspaceID   string
	WorkspaceName string
	// Permissions 已经过 role.NormalizePermissions 校验与补齐的权限项
	Permissions []role.Permission
	AppScope    role.AppScope
	EnvScope    role.EnvScope
	// Apps 应用范围为指定应用时的应用
	Apps []ResourceRef
	// Envs 环境范围为指定环境时的环境
	Envs []EnvResourceRef
	// BKMonitor 空间的监控信息，监控项目尚未就绪时为空
	BKMonitor *CustomRoleMonitorData
}

// bkmsWorkspaceActions 空间内角色可能授予的全部 BKMS action，修改自定义角色时据此清空旧授权
var bkmsWorkspaceActions = []string{
	actions.WorkspaceAction.View, actions.WorkspaceAction.Edit, actions.WorkspaceAction.Delete,
	actions.AppAction.Create, actions.AppAction.View, actions.AppAction.Edit, actions.AppAction.Delete,
	actions.EnvAction.Create, actions.EnvAction.View, actions.EnvAction.Edit, actions.EnvAction.Delete,
	actions.EnvAction.Deploy,
	actions.AppEnvAction.View, actions.AppEnvAction.Edit, actions.AppEnvAction.Deploy,
}

// customRoleMonitorActions 自定义角色可能授予的全部监控 action，修改自定义角色时据此清空旧授权。
// APM 应用查看依赖业务访问，所以一起授予
var customRoleMonitorActions = []string{actions.SpaceAction.View, actions.APMAction.View}

// GenCustomRoleAuthScopes 将自定义角色的权限与范围转换为 IAM 授权。
//
// 空间、应用查看/编辑/删除与环境查看/编辑/删除按各自单一资源授权；
// 应用查看同时授予 view_app_in_env、应用部署使用 deploy_app_to_env，这两个联合 action 将 appScope 与 envScope
// 写在同一条策略里，避免跨角色拼接范围，分别控制部署管理中可查看、可部署的环境；
// 观测数据查看按 envScope 授予监控空间与对应 APM 应用的查看权限。
func GenCustomRoleAuthScopes(data CustomRoleData) []cloudapiiamtypes.AuthorizationScope {
	system := config.G.BkIAMSystemIDs.Bkms
	wsNode := cloudapiiamtypes.ResourcePath{
		System: system, Type: cloudapiiamtypes.WorkspaceResourceType, ID: data.WorkspaceID, Name: data.WorkspaceName,
	}
	wsRes := cloudapiiamtypes.Resource{
		System: system, Type: cloudapiiamtypes.WorkspaceResourceType,
		Paths: []cloudapiiamtypes.ResourcePaths{{wsNode}},
	}
	appRes := buildAppResource(system, wsNode, data.AppScope, data.Apps)
	envRes := buildEnvResource(system, wsNode, data.EnvScope, data.Envs)

	var wsActions, appActions, envActions, appEnvActions []string
	for _, p := range data.Permissions {
		switch p {
		case role.Perm.SpaceView:
			wsActions = append(wsActions, actions.WorkspaceAction.View)
		case role.Perm.SpaceEdit:
			wsActions = append(wsActions, actions.WorkspaceAction.Edit)
		case role.Perm.SpaceDelete:
			wsActions = append(wsActions, actions.WorkspaceAction.Delete)
		case role.Perm.AppCreate:
			wsActions = append(wsActions, actions.AppAction.Create)
		case role.Perm.EnvCreate:
			wsActions = append(wsActions, actions.EnvAction.Create)
		case role.Perm.AppView:
			appActions = append(appActions, actions.AppAction.View)
			appEnvActions = append(appEnvActions, actions.AppEnvAction.View)
		case role.Perm.AppEdit:
			appActions = append(appActions, actions.AppAction.Edit)
		case role.Perm.AppDelete:
			appActions = append(appActions, actions.AppAction.Delete)
		case role.Perm.EnvView:
			envActions = append(envActions, actions.EnvAction.View)
		case role.Perm.EnvEdit:
			envActions = append(envActions, actions.EnvAction.Edit)
		case role.Perm.EnvDelete:
			envActions = append(envActions, actions.EnvAction.Delete)
		case role.Perm.EnvDeploy:
			appEnvActions = append(appEnvActions, actions.AppEnvAction.Deploy)
		}
	}

	var scopes []cloudapiiamtypes.AuthorizationScope
	add := func(actionIDs []string, resources ...cloudapiiamtypes.Resource) {
		if len(actionIDs) == 0 {
			return
		}
		scopes = append(scopes, cloudapiiamtypes.AuthorizationScope{
			System: system,
			Actions: lo.Map(lo.Uniq(actionIDs), func(id string, _ int) cloudapiiamtypes.Action {
				return cloudapiiamtypes.Action{ID: id}
			}),
			Resources: resources,
		})
	}
	// 指定的应用或环境都已删除时范围为空，表示什么都不覆盖：不授予涉及该资源的 action，
	// 而不是授予一条没有路径的策略
	add(wsActions, wsRes)
	if len(appRes.Paths) > 0 {
		add(appActions, appRes)
	}
	if len(envRes.Paths) > 0 {
		add(envActions, envRes)
	}
	if len(appRes.Paths) > 0 && len(envRes.Paths) > 0 {
		add(appEnvActions, appRes, envRes)
	}
	if data.BKMonitor != nil && lo.Contains(data.Permissions, role.Perm.AppObservationView) {
		scopes = append(scopes, genMonitorAuthScopes(*data.BKMonitor)...)
	}
	return scopes
}

func buildAppResource(
	system string, wsNode cloudapiiamtypes.ResourcePath, appScope role.AppScope, apps []ResourceRef,
) cloudapiiamtypes.Resource {
	appRes := cloudapiiamtypes.Resource{System: system, Type: cloudapiiamtypes.AppResourceType}
	if appScope.IsAll() {
		appRes.Paths = []cloudapiiamtypes.ResourcePaths{{wsNode}}
		return appRes
	}
	for _, app := range apps {
		appRes.Paths = append(appRes.Paths, cloudapiiamtypes.ResourcePaths{wsNode, {
			System: system, Type: cloudapiiamtypes.AppResourceType, ID: app.ID, Name: app.Name,
		}})
	}
	return appRes
}

func buildEnvResource(
	system string, wsNode cloudapiiamtypes.ResourcePath, envScope role.EnvScope, envs []EnvResourceRef,
) cloudapiiamtypes.Resource {
	envRes := cloudapiiamtypes.Resource{System: system, Type: cloudapiiamtypes.EnvResourceType}
	switch envScope.Mode {
	case role.EnvScopeTypes:
		for _, t := range envScope.EnvTypes {
			envRes.Paths = append(envRes.Paths, cloudapiiamtypes.ResourcePaths{
				wsNode, {System: system, Type: cloudapiiamtypes.EnvTypeResourceType, ID: t, Name: t},
			})
		}
	case role.EnvScopeEnvs:
		for _, env := range envs {
			envRes.Paths = append(envRes.Paths, cloudapiiamtypes.ResourcePaths{
				wsNode,
				{System: system, Type: cloudapiiamtypes.EnvTypeResourceType, ID: env.Type, Name: env.Type},
				{System: system, Type: cloudapiiamtypes.EnvResourceType, ID: env.ID, Name: env.Name},
			})
		}
	default:
		envRes.Paths = []cloudapiiamtypes.ResourcePaths{{wsNode}}
	}
	return envRes
}

// genMonitorAuthScopes 生成自定义角色在监控中的授权：业务访问，以及范围内的 APM 应用查看
func genMonitorAuthScopes(data CustomRoleMonitorData) []cloudapiiamtypes.AuthorizationScope {
	system := config.G.BkIAMSystemIDs.BkMonitor
	spaceNode := cloudapiiamtypes.ResourcePath{
		System: system, Type: cloudapiiamtypes.SpaceResourceType, ID: data.SpaceID, Name: data.SpaceName,
	}
	scopes := []cloudapiiamtypes.AuthorizationScope{{
		System:  system,
		Actions: []cloudapiiamtypes.Action{{ID: actions.SpaceAction.View}},
		Resources: []cloudapiiamtypes.Resource{{
			System: system, Type: cloudapiiamtypes.SpaceResourceType,
			Paths: []cloudapiiamtypes.ResourcePaths{{spaceNode}},
		}},
	}}

	apmRes := cloudapiiamtypes.Resource{System: system, Type: cloudapiiamtypes.APMResourceType}
	if data.AllApms {
		apmRes.Paths = []cloudapiiamtypes.ResourcePaths{{spaceNode}}
	} else {
		for _, apm := range data.Apms {
			apmRes.Paths = append(apmRes.Paths, cloudapiiamtypes.ResourcePaths{spaceNode, {
				System: system, Type: cloudapiiamtypes.APMResourceType, ID: apm.ID, Name: apm.Name,
			}})
		}
	}
	// 范围内的环境都没有绑定 APM 应用时不授予，避免授出一条没有路径的策略
	if len(apmRes.Paths) > 0 {
		scopes = append(scopes, cloudapiiamtypes.AuthorizationScope{
			System:    system,
			Actions:   []cloudapiiamtypes.Action{{ID: actions.APMAction.View}},
			Resources: []cloudapiiamtypes.Resource{apmRes},
		})
	}
	return scopes
}

// actionPermissions 原有 BKMS action 对应的页面权限项，用于从内置角色模板反推其权限
var actionPermissions = map[string]role.Permission{
	actions.WorkspaceAction.View:   role.Perm.SpaceView,
	actions.WorkspaceAction.Create: role.Perm.SpaceCreate,
	actions.WorkspaceAction.Edit:   role.Perm.SpaceEdit,
	actions.WorkspaceAction.Delete: role.Perm.SpaceDelete,
	actions.AppAction.Create:       role.Perm.AppCreate,
	actions.AppAction.View:         role.Perm.AppView,
	actions.AppAction.Edit:         role.Perm.AppEdit,
	actions.AppAction.Delete:       role.Perm.AppDelete,
	actions.EnvAction.View:         role.Perm.EnvView,
	actions.AppEnvAction.Deploy:    role.Perm.EnvDeploy,
	actions.EnvAction.Create:       role.Perm.EnvCreate,
	actions.EnvAction.Edit:         role.Perm.EnvEdit,
	actions.EnvAction.Delete:       role.Perm.EnvDelete,
}

var builtinRolePermsCache = sync.OnceValue(func() map[string][]role.Permission {
	codes := []string{
		role.BuiltinRoleCode.Admin,
		role.BuiltinRoleCode.Developer,
		role.BuiltinRoleCode.SRE,
		role.BuiltinRoleCode.Operator,
	}
	cache := make(map[string][]role.Permission, len(codes))
	for _, code := range codes {
		cache[code] = parseBuiltinRolePermissions(code)
	}
	return cache
})

// BuiltinRolePermissions 从内置角色的 BKMS 授权模板反推其页面权限项，保证展示的就是实际授予的权限。
// 内置角色的范围固定为全部应用 × 全部环境。
func BuiltinRolePermissions(roleCode string) []role.Permission {
	if perms, ok := builtinRolePermsCache()[roleCode]; ok {
		return slices.Clone(perms)
	}
	return parseBuiltinRolePermissions(roleCode)
}

func parseBuiltinRolePermissions(roleCode string) []role.Permission {
	set := make(map[role.Permission]struct{})
	bkmsScopes := scope.BKMSRoleScopesGenerator{TplRoleCode: roleCode}.Generate()
	for _, s := range bkmsScopes {
		for _, a := range s.Actions {
			if p, ok := actionPermissions[a.ID]; ok {
				set[p] = struct{}{}
			}
		}
	}
	// 查看观测数据对应监控中的 APM 查看权限
	monitorScopes := scope.BKMonitorRoleScopesGenerator{TplRoleCode: roleCode}.Generate()
	for _, s := range monitorScopes {
		if lo.ContainsBy(s.Actions, func(a cloudapiiamtypes.Action) bool { return a.ID == actions.APMAction.View }) {
			set[role.Perm.AppObservationView] = struct{}{}
		}
	}
	return lo.Filter(role.AllPermissions, func(p role.Permission, _ int) bool {
		_, ok := set[p]
		return ok
	})
}

// GetRole returns the persisted role record of the given role ID.
func (s *IAMService) GetRole(ctx context.Context, roleID string) (*role.Role, error) {
	return s.getRoleFromStorageByID(ctx, roleID)
}

// CreateCustomRole creates a custom role under the workspace grade manager:
// an IAM user group with the policies generated from data and the initial
// members, and the local role record holding the role definition. Everything
// created is rolled back if any step fails.
func (s *IAMService) CreateCustomRole(
	ctx context.Context, displayName, description string, data CustomRoleData, members []string,
) (*role.Role, error) {
	gradeManagerID, err := s.getGradeManagerIDFromStorage(ctx, data.WorkspaceID)
	if err != nil {
		return nil, errors.Wrap(err, "create custom role: get grade manager id")
	}

	roleCode := role.GenCustomRoleCode()
	id := uuid.NewString()
	groupName := role.GenWorkspaceRoleName(data.WorkspaceID, roleCode)
	userGroups, err := s.iamClient.CreateUserGroups(
		ctx, gradeManagerID,
		cloudapiiamtypes.UserGroupParam{Name: groupName, Description: description, Readonly: true},
	)
	if err != nil {
		return nil, errors.Wrap(err, "create custom role: create user group")
	}
	if len(userGroups) == 0 {
		return nil, errors.New("create custom role: create user group returned empty result")
	}

	groupID := userGroups[0].ID
	r := &role.Role{
		ID:          id,
		Name:        groupName,
		RoleCode:    roleCode,
		Description: description,
		WorkspaceID: data.WorkspaceID,
		Scope:       role.PermissionScope{ResourceType: role.WorkspaceResourceType, ResourceID: data.WorkspaceID},
		UserGroupID: groupID,
		DisplayName: displayName,
		Permissions: data.Permissions,
		AppScope:    &data.AppScope,
		EnvScope:    &data.EnvScope,
	}
	if err = s.roles.Create(ctx, r); err != nil {
		s.rollbackCustomRole(ctx, r)
		return nil, errors.Wrap(err, "create custom role: persist role")
	}
	if err = s.grantRolePolicies(ctx, r, GenCustomRoleAuthScopes(data)); err != nil {
		s.rollbackCustomRole(ctx, r)
		return nil, errors.Wrapf(err, "create custom role: grant policies of role %s", r.ID)
	}
	if len(members) > 0 {
		if err = s.addRoleMembers(ctx, r, members, cloudapiiam.NeverExpireTimestamp); err != nil {
			s.rollbackCustomRole(ctx, r)
			return nil, errors.Wrap(err, "create custom role: add members")
		}
	}
	return r, nil
}

// rollbackCustomRole 清理创建失败的自定义角色，失败只记录日志，调用方返回创建时的原始错误
func (s *IAMService) rollbackCustomRole(ctx context.Context, r *role.Role) {
	if err := s.roles.DeleteIfExists(ctx, role.ByRoleID(r.ID)); err != nil {
		log.Errorf(ctx, "rollback custom role %s: delete role record failed: %v", r.ID, err)
	}
	if err := s.iamClient.DeleteUserGroup(ctx, r.UserGroupID); err != nil {
		log.Errorf(ctx, "rollback custom role %s: delete user group %d failed: %v", r.ID, r.UserGroupID, err)
	}
}

// UpdateCustomRole replaces the definition of a custom role and re-applies
// its IAM policies. The last update wins.
//
// Since IAM merges repeated grants, the old policies are revoked first, then
// the new definition is persisted, and finally the new policies are granted:
//   - If revoking or persisting fails, the persisted definition stays unchanged
//     so callers (including PruneApp/PruneEnv) still see the old scope on retry.
//   - If granting fails, the old policies have already been revoked so the user
//     group holds fewer permissions than persisted (never more), and retrying
//     the same update completes it.
func (s *IAMService) UpdateCustomRole(
	ctx context.Context, roleID, displayName, description string, data CustomRoleData,
) (*role.Role, error) {
	r, err := s.getRoleFromStorageByID(ctx, roleID)
	if err != nil {
		return nil, errors.Wrap(err, "update custom role: get role")
	}
	if !r.IsCustom() {
		return nil, errors.Wrapf(ErrNotCustomRole, "update role %s", roleID)
	}

	if err = s.revokeCustomRole(ctx, r, data); err != nil {
		return nil, errors.Wrap(err, "update custom role")
	}
	r.DisplayName = displayName
	r.Description = description
	r.Permissions = data.Permissions
	r.AppScope = &data.AppScope
	r.EnvScope = &data.EnvScope
	err = s.roles.Update(
		ctx,
		r,
		store.UpdateSelected("displayName", "description", "permissions", "appScope", "envScope"),
		role.ByRoleID(roleID),
	)
	if err != nil {
		return nil, errors.Wrap(err, "update custom role: persist role")
	}
	if err = s.grantRolePolicies(ctx, r, GenCustomRoleAuthScopes(data)); err != nil {
		return nil, errors.Wrapf(err, "update custom role: grant policies of role %s", r.ID)
	}
	return r, nil
}

// DeleteCustomRole deletes a custom role: its IAM user group (with the
// policies and members) and the local role record.
func (s *IAMService) DeleteCustomRole(ctx context.Context, roleID string) error {
	r, err := s.getRoleFromStorageByID(ctx, roleID)
	if err != nil {
		return errors.Wrap(err, "delete custom role: get role")
	}
	if !r.IsCustom() {
		return errors.Wrapf(ErrNotCustomRole, "delete role %s", roleID)
	}
	if err = s.iamClient.DeleteUserGroup(ctx, r.UserGroupID); err != nil {
		return errors.Wrap(err, "delete custom role: delete user group")
	}
	if err = s.roles.Delete(ctx, role.ByRoleID(roleID)); err != nil {
		return errors.Wrap(err, "delete custom role: delete role record")
	}
	return nil
}

// revokeCustomRole clears the existing BKMS and (when ready) BKMonitor policies of a custom role.
func (s *IAMService) revokeCustomRole(ctx context.Context, r *role.Role, data CustomRoleData) error {
	if err := s.iamClient.RevokeUserGroupActions(
		ctx, r.UserGroupID, config.G.BkIAMSystemIDs.Bkms, bkmsWorkspaceActions,
	); err != nil {
		return errors.Wrapf(err, "revoke policies of role %s", r.ID)
	}
	// 监控项目就绪前不会授予监控权限，也就不需要清空
	if data.BKMonitor != nil {
		if err := s.iamClient.RevokeUserGroupActions(
			ctx, r.UserGroupID, config.G.BkIAMSystemIDs.BkMonitor, customRoleMonitorActions,
		); err != nil {
			return errors.Wrapf(err, "revoke monitor policies of role %s", r.ID)
		}
	}
	return nil
}
