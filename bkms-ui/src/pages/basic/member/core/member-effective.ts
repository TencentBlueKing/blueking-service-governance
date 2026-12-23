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

import { BUILTIN_ROLE, PERMISSION_META_MAP } from '~/common/permissions';

import { computeScopesForPermission, normalizeRole } from './member-effective-scopes';
import {
  APP_ENTITY_PERMISSION_KEYS,
  APP_ENV_PERMISSION_KEYS,
  ENV_MANAGE_PERMISSION_KEYS,
  getPermissionScopeKind,
  SPACE_MANAGE_PERMISSION_KEYS,
} from './scope-rules';

import type {
  EffectivePermissionScope,
  EffectiveRole,
  EffectiveRoleRef,
  EffectiveScopeKind,
  NormalizedRole,
} from './member-effective-scopes';
import type { EnvOutput } from '~/@types/v1/env';

export type {
  EffectivePermissionScope,
  EffectiveResource,
  EffectiveRole,
  EffectiveRoleRef,
  EffectiveScopeKind,
  MergedAppScope,
  MergedEnvScope,
} from './member-effective-scopes';

/** 聚合视角下的权限分组（应用权限 / 环境管理 / 空间管理） */
export interface EffectivePermissionGroup {
  id: 'app' | 'env-manage' | 'space-manage';
  items: EffectivePermissionItem[];
  title: string;
}

/** 聚合视角下的单个权限项，包含作用范围与来源角色 */
export interface EffectivePermissionItem {
  description: string;
  isAdminOnly: boolean;
  key: string;
  scopeKind: EffectiveScopeKind;
  scopes: EffectivePermissionScope[];
  title: string;
}

/** 成员多角色取并集后的完整聚合权限结果 */
export interface MemberEffectivePermissions {
  groups: EffectivePermissionGroup[];
  hasAdminRole: boolean;
  roles: EffectiveRoleRef[];
  totalPermissions: number;
}

const APP_GROUP_KEYS: readonly string[] = [...APP_ENTITY_PERMISSION_KEYS, ...APP_ENV_PERMISSION_KEYS];

/** 计算成员多个角色取并集后的真实生效权限（按与新建/编辑角色抽屉一致的分组输出） */
export function computeMemberEffectivePermissions(
  roles: EffectiveRole[],
  options: {
    availablePermissionKeys?: string[];
    envList?: EnvOutput[];
  } = {},
): MemberEffectivePermissions {
  const envList = options.envList || [];

  /** 按 roleCode 去重，保持原角色顺序 */
  const dedupedRoles: EffectiveRole[] = [];
  const seenRoleCodes = new Set<string>();
  for (const role of roles) {
    if (seenRoleCodes.has(role.roleCode)) continue;
    seenRoleCodes.add(role.roleCode);
    dedupedRoles.push(role);
  }

  const normalizedRoles = dedupedRoles.map(role => normalizeRole(role, envList));
  const hasAdminRole = normalizedRoles.some(role => role.builtin && role.ref.roleCode === BUILTIN_ROLE.ADMIN);

  const rolesByPerm = new Map<string, NormalizedRole[]>();
  for (const role of normalizedRoles) {
    for (const key of role.permissions) {
      const list = rolesByPerm.get(key) || [];
      list.push(role);
      rolesByPerm.set(key, list);
    }
  }

  /** 把权限 key 转换为聚合分组中的权限项（无有效角色时返回 null） */
  function buildItem(key: string): EffectivePermissionItem | null {
    const granting = rolesByPerm.get(key);
    if (!granting?.length) return null;
    const meta = PERMISSION_META_MAP[key];
    const scopeKind = getPermissionScopeKind(key);
    return {
      key,
      title: meta?.title || key,
      description: meta?.description || '',
      isAdminOnly: Boolean(meta?.isAdminOnly),
      scopeKind,
      scopes: computeScopesForPermission(key, granting, envList),
    };
  }

  /** 按分组权限 key 顺序构建权限项列表 */
  function buildGroupItems(keys: readonly string[]): EffectivePermissionItem[] {
    return keys.map(buildItem).filter((item): item is EffectivePermissionItem => Boolean(item));
  }

  /**
   * 仅按前端已知权限分组输出；未登记的权限 key 会被忽略（不做未知权限兜底）
   * 新增后端权限需同步补充前端权限分组与元数据
   */
  const groups: EffectivePermissionGroup[] = [
    {
      id: 'app',
      title: '应用权限',
      items: buildGroupItems(APP_GROUP_KEYS),
    },
    {
      id: 'env-manage',
      title: '环境管理',
      items: buildGroupItems(ENV_MANAGE_PERMISSION_KEYS),
    },
    {
      id: 'space-manage',
      title: '空间管理',
      items: buildGroupItems(SPACE_MANAGE_PERMISSION_KEYS),
    },
  ];

  const totalPermissions = groups.reduce((sum, group) => sum + group.items.length, 0);

  return {
    roles: normalizedRoles.map(role => role.ref),
    hasAdminRole,
    totalPermissions,
    groups,
  };
}
