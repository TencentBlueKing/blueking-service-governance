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

import { type IRole, OBSERVATION_PERMISSION_KEY, PERMISSION_LIST } from './catalog';

import type { RoleOutputObj, RoleResourceOutputObj } from '~/@types/v1/workspace';

/** 权限规则依赖的角色字段：由消费方保证响应结构完整 */
export type PermissionRole = Required<
  Pick<RoleOutputObj, 'appScope' | 'envScope' | 'members' | 'name' | 'permissions'>
> &
  RoleOutputObj & {
    appScope: { apps: RoleResourceOutputObj[] };
    envScope: { envs: RoleResourceOutputObj[]; envTypes: string[] };
  };

/** 权限判定目标：应用 id、环境名或环境类型（按环境范围规则匹配） */
export type RoleTarget = { appID?: string; envName?: string; envType?: string };

/** 按后端返回的 key 和顺序展示权限项；本地表只提供展示元数据 */
export function availablePermissions(keys: string[]) {
  const metadata = new Map(PERMISSION_LIST.map(item => [item.key, item]));
  return keys
    .map(key => {
      const item = metadata.get(key);
      /** 后端新增权限项时降级为原始 key，避免整块权限面板因契约不一致渲染失败 */
      if (!item) {
        console.error(`未登记的权限项：${key}`);
        return { key, operation: key, resource: key };
      }
      if (item.displayOnly) return null;
      return { key, operation: item.operation, resource: item.resource };
    })
    .filter((item): item is { key: string; operation: string; resource: string } => Boolean(item));
}

/** 内置角色的权限项，和上面的权限模型保持一致 */
export function builtinRolePermissions(role: IRole, keys: string[]) {
  const metadata = new Map(PERMISSION_LIST.map(item => [item.key, item]));
  return keys.filter(key => {
    const item = metadata.get(key);
    return Boolean(item && !item.displayOnly && item[role]);
  });
}

/** 判断成员在指定目标上是否拥有某权限（取多角色并集） */
export function canUseRolePermission(
  roles: PermissionRole[],
  username: string,
  permission: string,
  target: RoleTarget,
) {
  return rolesGranting(roles, username, permission, target).length > 0;
}

/** APM 只看环境范围；内置角色保留原模板权限，自定义角色需要显式勾选 */
export function canViewApm(roles: PermissionRole[], username: string, target: RoleTarget) {
  return roles.some(
    role =>
      role.members.includes(username) &&
      (role.builtin || role.permissions.includes(OBSERVATION_PERMISSION_KEY)) &&
      roleCoversEnv(role, target),
  );
}

/** 某个环境上谁有这个权限，以及权限来自哪些角色 */
export function permissionHolders(roles: PermissionRole[], permission: string, target: RoleTarget) {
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
export function roleCoversApp(role: PermissionRole, appID?: string) {
  if (role.appScope.mode === 'all') return true;
  if (!appID) return false;
  return role.appScope.apps.some(app => app.id === appID);
}

/** 环境范围：指定环境按 envs[].name，按类型走 envTypes；缺环境信息时按「不覆盖」处理（fail-closed） */
export function roleCoversEnv(role: PermissionRole, target: RoleTarget) {
  if (role.envScope.mode === 'all') return true;
  if (role.envScope.mode === 'types') {
    if (!target.envType) return false;
    return role.envScope.envTypes.includes(target.envType);
  }
  if (!target.envName) return false;
  return role.envScope.envs.some(env => env.name === target.envName);
}

/** 成员权限取所有角色的并集；这里返回实际授予该权限的角色 */
export function rolesGranting(roles: PermissionRole[], username: string, permission: string, target: RoleTarget) {
  return roles.filter(
    role =>
      role.members.includes(username) &&
      role.permissions.includes(permission) &&
      roleCoversApp(role, target.appID) &&
      roleCoversEnv(role, target),
  );
}
