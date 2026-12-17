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

import { Message } from 'bkui-vue';
import { useI18n } from 'vue-i18n';
import {
  type SpaceRoleAppScopeInput,
  type SpaceRoleEnvScopeInput,
  type UpdateSpaceRoleInput,
  type UpdateSpaceRoleRequest,
  SpaceRoleService,
} from '~/api/modules-temp/space-roles';
import { stripAppScopeForbiddenPermissions } from '~/common/permissions';
import { useSpaceStore } from '~/stores/space';
import { useSpaceRolesStore } from '~/stores/space-roles';

import type { SpaceRoleOutputObj } from '~/api/modules-temp/v1/space-roles.d';

export interface RemoveMemberParams {
  role: SpaceRoleOutputObj;
  username: string;
}

export interface RenameRoleParams {
  name: string;
  role: SpaceRoleOutputObj;
}

export interface UpdateMembersParams {
  members: string[];
  role: SpaceRoleOutputObj;
}

export interface UpdatePermissionsParams {
  permissions: string[];
  role: SpaceRoleOutputObj;
}

export interface UpdateScopeParams {
  appScope: SpaceRoleAppScopeInput;
  envScope: SpaceRoleEnvScopeInput;
  role: SpaceRoleOutputObj;
}

/** 可覆盖的角色字段；接口要求整份入参，未列出的字段从原角色补齐 */
type RolePatch = Partial<Pick<UpdateSpaceRoleInput, 'appScope' | 'envScope' | 'name' | 'permissions'>>;

export function toAppScopeInput(mode: SpaceRoleAppScopeInput['mode'], appIDs: string[]): SpaceRoleAppScopeInput {
  return mode === 'apps' ? { appIDs, mode } : { mode };
}

export function toEnvScopeInput(
  mode: SpaceRoleEnvScopeInput['mode'],
  envIDs: string[],
  envTypes: string[],
): SpaceRoleEnvScopeInput {
  if (mode === 'envs') return { envIDs, mode };
  if (mode === 'types') return { envTypes, mode };
  return { mode };
}

/**
 * 角色更新接口只有 PUT 整份角色入参一种形态，但业务上每次只改一个语义字段。
 * 这里按语义暴露方法，统一补齐公共字段、刷新角色列表并给出对应成功反馈。
 */
export function useSpaceRoleUpdate() {
  const spaceStore = useSpaceStore();
  const spaceRolesStore = useSpaceRolesStore();
  const { t } = useI18n();

  /** 请求出口：后端响应结构转请求结构，再覆盖 patch */
  async function updateRole(role: SpaceRoleOutputObj, patch: RolePatch) {
    const params: UpdateSpaceRoleInput = { ...toRoleInput(role), ...patch };
    const request: UpdateSpaceRoleRequest = {
      ...params,
      roleCode: role.roleCode,
      workspaceID: spaceStore.currentSpace,
    };
    await SpaceRoleService.updateSpaceRole(request);
    await spaceRolesStore.fetchRolesList(spaceStore.currentSpace, true);
    spaceRolesStore.notifyRolesChanged();
  }

  async function reload() {
    await spaceRolesStore.fetchRolesList(spaceStore.currentSpace, true);
    spaceRolesStore.notifyRolesChanged();
  }

  /** 改生效范围；应用与环境要在同一次提交里更新，重名校验仍由调用方负责 */
  async function updateScope({ role, appScope, envScope }: UpdateScopeParams) {
    await updateRole(role, {
      appScope,
      envScope,
      permissions: appScope.mode === 'apps' ? stripAppScopeForbiddenPermissions(role.permissions) : role.permissions,
    });
    Message({ theme: 'success', message: t('修改成功') });
  }

  /** 重命名；空间内重名校验留在弹窗里，这里只负责提交 */
  async function renameRole({ role, name }: RenameRoleParams) {
    await updateRole(role, { name });
    Message({ theme: 'success', message: t('修改成功') });
  }

  /** 整体替换角色权限列表 */
  async function updatePermissions({ role, permissions }: UpdatePermissionsParams) {
    await updateRole(role, { permissions });
    Message({ theme: 'success', message: t('修改成功') });
  }

  /** 编辑成员弹层：按前后名单差异分别调用添加和移出接口 */
  async function updateMembers({ role, members }: UpdateMembersParams) {
    const before = new Set(role.members);
    const after = new Set(members);
    const added = members.filter(username => !before.has(username));
    const removed = role.members.filter(username => !after.has(username));

    if (added.length) {
      await SpaceRoleService.addWorkspaceRoleUser({
        roleCode: role.roleCode,
        userIDs: added,
        workspaceID: spaceStore.currentSpace,
      });
    }
    for (const username of removed) {
      await SpaceRoleService.removeRoleUser({
        roleCode: role.roleCode,
        userID: username,
        workspaceID: spaceStore.currentSpace,
      });
    }
    await reload();
    Message({ theme: 'success', message: t('修改成功') });
  }

  /** 移除角色成员：管理员移除与成员主动退出共用同一接口 */
  async function removeRoleMember({ role, username }: RemoveMemberParams) {
    await SpaceRoleService.removeRoleUser({
      roleCode: role.roleCode,
      userID: username,
      workspaceID: spaceStore.currentSpace,
    });
    await reload();
    Message({ theme: 'success', message: t('删除成功') });
  }

  return { updateScope, renameRole, updatePermissions, updateMembers, removeRoleMember };
}

function toRoleInput(role: SpaceRoleOutputObj): UpdateSpaceRoleInput {
  return {
    appScope: toAppScopeInput(
      role.appScope.mode,
      role.appScope.apps.map(app => app.id),
    ),
    envScope: toEnvScopeInput(
      role.envScope.mode,
      role.envScope.envs.map(env => env.id),
      role.envScope.envTypes,
    ),
    name: role.name,
    permissions: role.permissions,
  };
}
