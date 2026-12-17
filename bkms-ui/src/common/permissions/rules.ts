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

import { OBSERVATION_PERMISSION_KEY } from './index';

import type { SpaceRoleOutputObj } from '~/api/modules-temp/v1/space-roles.d';

export type RoleTarget = { appID?: string; envName?: string; envType?: string };

export function canUseRolePermission(
  roles: SpaceRoleOutputObj[],
  username: string,
  permission: string,
  target: RoleTarget,
) {
  return rolesGranting(roles, username, permission, target).length > 0;
}

/** APM 只看环境范围；内置角色保留原模板权限，自定义角色需要显式勾选 */
export function canViewApm(roles: SpaceRoleOutputObj[], username: string, target: RoleTarget) {
  return roles.some(
    role =>
      role.members.includes(username) &&
      (role.builtin || role.permissions.includes(OBSERVATION_PERMISSION_KEY)) &&
      roleCoversEnv(role, target),
  );
}

/** 某个环境上谁有这个权限，以及权限来自哪些角色 */
export function permissionHolders(roles: SpaceRoleOutputObj[], permission: string, target: RoleTarget) {
  const holders = new Map<string, string[]>();
  for (const role of roles) {
    if (!role.permissions.includes(permission)) continue;
    if (!roleCoversApp(role, target.appID) || !roleCoversEnv(role, target)) continue;
    for (const username of role.members) {
      const names = holders.get(username) || [];
      names.push(role.name);
      holders.set(username, names);
    }
  }
  return [...holders].map(([username, roleNames]) => ({ roleNames, username }));
}

/** 应用范围：指定应用时按 apps[].id 判断 */
export function roleCoversApp(role: SpaceRoleOutputObj, appID?: string) {
  if (role.appScope.mode === 'all') return true;
  if (!appID) return false;
  return role.appScope.apps.some(app => app.id === appID);
}

/** 环境范围：指定环境按 envs[].name，按类型走 envTypes；缺环境信息时按「不覆盖」处理（fail-closed） */
export function roleCoversEnv(role: SpaceRoleOutputObj, target: RoleTarget) {
  if (role.envScope.mode === 'all') return true;
  if (role.envScope.mode === 'types') {
    if (!target.envType) return false;
    return role.envScope.envTypes.includes(target.envType);
  }
  if (!target.envName) return false;
  return role.envScope.envs.some(env => env.name === target.envName);
}

/** 成员权限取所有角色的并集；这里返回实际授予该权限的角色 */
export function rolesGranting(roles: SpaceRoleOutputObj[], username: string, permission: string, target: RoleTarget) {
  return roles.filter(
    role =>
      role.members.includes(username) &&
      role.permissions.includes(permission) &&
      roleCoversApp(role, target.appID) &&
      roleCoversEnv(role, target),
  );
}
