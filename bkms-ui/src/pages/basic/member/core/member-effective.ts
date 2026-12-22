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

import {
  type IRole,
  ADMIN_ONLY_MEMBER_ROLE_KEY,
  availablePermissions,
  BUILTIN_ROLE_CODES,
  builtinRolePermissions,
  EDIT_APP_PERMISSION_KEY,
  OBSERVATION_PERMISSION_KEY,
  PERMISSION_LIST,
} from '~/common/permissions';

import { PERMISSION_META_MAP } from './permission-meta';
import {
  APP_ENTITY_PERMISSION_KEYS,
  APP_ENV_PERMISSION_KEYS,
  ENV_MANAGE_PERMISSION_KEYS,
  SPACE_MANAGE_PERMISSION_KEYS,
} from './scope-rules';

import type { EnvOutput } from '~/@types/v1/env';
import type { RoleOutputObj, RoleResourceOutputObj } from '~/@types/v1/workspace';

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

/** 某权限的一种生效范围及其来源角色/被吸收角色 */
export interface EffectivePermissionScope {
  absorbedRoles: EffectiveRoleRef[];
  appScope?: MergedAppScope;
  envScope?: MergedEnvScope;
  kind: EffectiveScopeKind;
  sourceRoles: EffectiveRoleRef[];
}

/** 聚合使用的应用/环境资源：id、name 必填 */
export type EffectiveResource = Required<Pick<RoleResourceOutputObj, 'id' | 'name'>> & RoleResourceOutputObj;

/** 成员生效权限计算依赖的完整角色结构：由消费方保证 */
export type EffectiveRole = Required<
  Pick<RoleOutputObj, 'appScope' | 'envScope' | 'name' | 'permissions' | 'roleCode'>
> &
  RoleOutputObj & {
    appScope: { apps: EffectiveResource[]; mode: 'all' | 'apps' };
    envScope: { envs: EffectiveResource[]; envTypes: string[]; mode: 'all' | 'envs' | 'types' };
  };

/** 来源角色引用（名称、编码、是否内置） */
export interface EffectiveRoleRef {
  builtin: boolean;
  name: string;
  roleCode: string;
}

/** 权限生效范围类型：空间级 / 应用级 / 环境级 / 应用+环境级 */
export type EffectiveScopeKind = 'app' | 'app-env' | 'env' | 'space';

/** 成员多角色取并集后的完整聚合权限结果 */
export interface MemberEffectivePermissions {
  groups: EffectivePermissionGroup[];
  hasAdminRole: boolean;
  roles: EffectiveRoleRef[];
  totalPermissions: number;
}

/** 合并后的应用范围 */
export interface MergedAppScope {
  apps: EffectiveResource[];
  mode: 'all' | 'apps';
}

/** 合并后的环境范围（全部或受限的环境类型/指定环境） */
export interface MergedEnvScope {
  envs: EffectiveResource[];
  envTypes: string[];
  mode: 'all' | 'restricted';
}

/** 规范化后的角色数据，统一范围结构与内置角色权限 */
interface NormalizedRole {
  appScope: MergedAppScope;
  builtin: boolean;
  envScope: MergedEnvScope;
  permissions: Set<string>;
  ref: EffectiveRoleRef;
}

const ENV_TYPE_ORDER = ['development', 'test', 'staging', 'production'];

/** 全部空间生效（不区分环境） */
const SPACE_LEVEL_PERMISSION_KEYS = new Set<string>([
  'space.view',
  'space.edit',
  'space.delete',
  'app.create',
  ADMIN_ONLY_MEMBER_ROLE_KEY,
]);

/** 仅按应用范围生效（不区分环境） */
const APP_ONLY_PERMISSION_KEYS = new Set<string>(['app.view', EDIT_APP_PERMISSION_KEY, 'app.delete']);

/** 仅按生效环境生效（环境管理 + 查看环境 + 按环境隔离的观测数据） */
const ENV_ONLY_PERMISSION_KEYS = new Set<string>([
  'env.view',
  OBSERVATION_PERMISSION_KEY,
  ...ENV_MANAGE_PERMISSION_KEYS,
]);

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
  const allKnownKeys = options.availablePermissionKeys?.length
    ? options.availablePermissionKeys
    : PERMISSION_LIST.map(item => item.key);
  const fallbackMetaMap = new Map(availablePermissions(allKnownKeys).map(item => [item.key, item]));

  /** 按 roleCode 去重，保持原角色顺序 */
  const dedupedRoles: EffectiveRole[] = [];
  const seenRoleCodes = new Set<string>();
  for (const role of roles) {
    if (seenRoleCodes.has(role.roleCode)) continue;
    seenRoleCodes.add(role.roleCode);
    dedupedRoles.push(role);
  }

  const normalizedRoles = dedupedRoles.map(role => normalizeRole(role, allKnownKeys, envList));
  const hasAdminRole = normalizedRoles.some(role => role.builtin && role.ref.roleCode === 'admin');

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
    const fallback = fallbackMetaMap.get(key);
    const scopeKind = getPermissionScopeKind(key);
    return {
      key,
      title: meta?.title || fallback?.operation || key,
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

/** 判断 outer 应用范围是否覆盖 inner 应用范围 */
function appScopeCovers(outer: MergedAppScope, inner: MergedAppScope): boolean {
  if (outer.mode === 'all') return true;
  if (inner.mode === 'all') return false;
  const outerIds = new Set(outer.apps.map(app => app.id));
  return inner.apps.every(app => outerIds.has(app.id));
}

/** 判断两个应用范围是否等价 */
function appScopeEquals(a: MergedAppScope, b: MergedAppScope): boolean {
  if (a.mode !== b.mode) return false;
  if (a.mode === 'all') return true;
  return appSetKey(a.apps) === appSetKey(b.apps);
}

/** 生成应用集合的稳定签名，用于按应用集合分组 */
function appSetKey(apps: EffectiveResource[]): string {
  return [...new Set(apps.map(app => app.id))].sort().join('\0');
}

/** 计算单个权限在多个授予角色下的有效范围及来源角色 */
function computeScopesForPermission(
  key: string,
  grantingRoles: NormalizedRole[],
  envList: EnvOutput[],
): EffectivePermissionScope[] {
  const kind = getPermissionScopeKind(key);
  if (kind === 'space') {
    return [
      {
        kind: 'space',
        sourceRoles: uniqueRoleRefs(grantingRoles.map(role => role.ref)),
        absorbedRoles: [],
      },
    ];
  }
  if (kind === 'app') {
    const merged = mergeAppScopes(grantingRoles);
    return [
      {
        kind: 'app',
        appScope: merged.appScope,
        sourceRoles: merged.sourceRoles,
        absorbedRoles: merged.absorbedRoles,
      },
    ];
  }
  if (kind === 'env') {
    const merged = mergeEnvScopes(grantingRoles, envList);
    return [
      {
        kind: 'env',
        envScope: merged.envScope,
        sourceRoles: merged.sourceRoles,
        absorbedRoles: merged.absorbedRoles,
      },
    ];
  }
  return mergeAppEnvScopes(grantingRoles, envList);
}

/** 生成环境唯一 key：优先使用环境 id，缺失时回退 name */
function envKeyOf(env: EffectiveResource): string {
  return env.id || env.name;
}

/** 判断 outer 环境范围是否覆盖 inner 环境范围 */
function envScopeCovers(outer: MergedEnvScope, inner: MergedEnvScope, envList: EnvOutput[]): boolean {
  if (outer.mode === 'all') return true;
  if (inner.mode === 'all') return false;

  const outerTypes = new Set(outer.envTypes);
  const outerEnvIds = new Set(outer.envs.map(env => env.id));
  const outerEnvNames = new Set(outer.envs.map(env => env.name));

  const typesCovered = inner.envTypes.every(type => outerTypes.has(type));
  if (!typesCovered) return false;

  return inner.envs.every(env => {
    const type = resolveEnvType(env, envList);
    if (type && outerTypes.has(type)) return true;
    if (outerEnvIds.has(env.id)) return true;
    if (outerEnvNames.has(env.name)) return true;
    return false;
  });
}

/** 判断两个环境范围是否互相覆盖（等价） */
function envScopeEquals(a: MergedEnvScope, b: MergedEnvScope, envList: EnvOutput[]): boolean {
  return envScopeCovers(a, b, envList) && envScopeCovers(b, a, envList);
}

/** 生成环境范围的稳定签名，用于按环境范围分组 */
function envScopeSignature(scope: MergedEnvScope): string {
  if (scope.mode === 'all') return 'ALL';
  const types = sortEnvTypes(scope.envTypes).join(',');
  const envs = [...new Set(scope.envs.map(envKeyOf))].sort().join(',');
  return `T:${types}|E:${envs}`;
}

/** 根据权限 key 判定其生效范围类型 */
function getPermissionScopeKind(key: string): EffectiveScopeKind {
  if (SPACE_LEVEL_PERMISSION_KEYS.has(key)) return 'space';
  if (APP_ONLY_PERMISSION_KEYS.has(key)) return 'app';
  if (ENV_ONLY_PERMISSION_KEYS.has(key)) return 'env';
  return 'app-env';
}

/** 合并「应用 + 环境」权限的多个角色范围，并计算来源与被吸收角色 */
function mergeAppEnvScopes(roles: NormalizedRole[], envList: EnvOutput[]): EffectivePermissionScope[] {
  /** 1. 任一角色覆盖「全部应用 × 全部环境」时，直接吸收全部较窄范围 */
  const fullGlobalRoles = roles.filter(role => role.appScope.mode === 'all' && role.envScope.mode === 'all');
  if (fullGlobalRoles.length > 0) {
    const absorbed = roles.filter(role => !(role.appScope.mode === 'all' && role.envScope.mode === 'all'));
    return [
      {
        kind: 'app-env',
        appScope: { mode: 'all', apps: [] },
        envScope: { mode: 'all', envTypes: [], envs: [] },
        sourceRoles: uniqueRoleRefs(fullGlobalRoles.map(role => role.ref)),
        absorbedRoles: uniqueRoleRefs(absorbed.map(role => role.ref)),
      },
    ];
  }

  const results: EffectivePermissionScope[] = [];

  /** 2. 合并所有「全部应用」角色的环境范围 */
  const allAppRoles = roles.filter(role => role.appScope.mode === 'all');
  let allAppEntry: EffectivePermissionScope | null = null;
  if (allAppRoles.length > 0) {
    const merged = mergeEnvScopes(allAppRoles, envList);
    allAppEntry = {
      kind: 'app-env',
      appScope: { mode: 'all', apps: [] },
      envScope: merged.envScope,
      sourceRoles: merged.sourceRoles,
      absorbedRoles: [...merged.absorbedRoles],
    };
    results.push(allAppEntry);
  }

  /** 3. 处理「指定应用」角色：先剔除已被「全部应用」条目完整覆盖的较窄角色 */
  const remainingAppRoles: NormalizedRole[] = [];
  for (const role of roles) {
    if (role.appScope.mode !== 'apps') continue;
    if (allAppEntry?.envScope && envScopeCovers(allAppEntry.envScope, role.envScope, envList)) {
      allAppEntry.absorbedRoles = uniqueRoleRefs([...allAppEntry.absorbedRoles, role.ref]);
      continue;
    }
    remainingAppRoles.push(role);
  }

  /** 4. 同一应用集合合并环境范围 */
  const byAppSet = new Map<string, NormalizedRole[]>();
  for (const role of remainingAppRoles) {
    const key = appSetKey(role.appScope.apps);
    const list = byAppSet.get(key) || [];
    list.push(role);
    byAppSet.set(key, list);
  }

  const appEntries: EffectivePermissionScope[] = [];
  for (const group of byAppSet.values()) {
    const merged = mergeEnvScopes(group, envList);
    appEntries.push({
      kind: 'app-env',
      appScope: {
        mode: 'apps',
        apps: uniqueApps(group.flatMap(role => role.appScope.apps)),
      },
      envScope: merged.envScope,
      sourceRoles: merged.sourceRoles,
      absorbedRoles: merged.absorbedRoles,
    });
  }

  /** 5. 同一环境范围合并应用集合（被更宽应用集合严格覆盖的记入 absorbedRoles） */
  const byEnvSig = new Map<string, EffectivePermissionScope[]>();
  for (const entry of appEntries) {
    const sig = envScopeSignature(entry.envScope!);
    const list = byEnvSig.get(sig) || [];
    list.push(entry);
    byEnvSig.set(sig, list);
  }

  const envMergedEntries: EffectivePermissionScope[] = [];
  for (const group of byEnvSig.values()) {
    if (group.length === 1) {
      envMergedEntries.push(group[0]);
      continue;
    }
    const mergedApps = uniqueApps(group.flatMap(entry => entry.appScope!.apps));
    const sourceRoles: EffectiveRoleRef[] = [];
    const absorbedRoles: EffectiveRoleRef[] = [];
    for (const entry of group) {
      absorbedRoles.push(...entry.absorbedRoles);
      const strictlySubsumed = group.some(
        other =>
          other !== entry &&
          appScopeCovers(other.appScope!, entry.appScope!) &&
          !appScopeEquals(other.appScope!, entry.appScope!),
      );
      if (strictlySubsumed) absorbedRoles.push(...entry.sourceRoles);
      else sourceRoles.push(...entry.sourceRoles);
    }
    envMergedEntries.push({
      kind: 'app-env',
      appScope: { mode: 'apps', apps: mergedApps },
      envScope: group[0].envScope,
      sourceRoles: uniqueRoleRefs(sourceRoles),
      absorbedRoles: uniqueRoleRefs(absorbedRoles),
    });
  }

  /** 6. 跨条目支配吸收：若 A 的应用集合包含 B 且环境范围也覆盖 B，则 A 吸收 B */
  const finalAppEntries: EffectivePermissionScope[] = [];
  const absorbedFlags = new Array<boolean>(envMergedEntries.length).fill(false);

  for (let i = 0; i < envMergedEntries.length; i += 1) {
    const candidate = envMergedEntries[i];
    const dominatorIndex = envMergedEntries.findIndex(
      (other, j) =>
        j !== i &&
        !absorbedFlags[j] &&
        appScopeCovers(other.appScope!, candidate.appScope!) &&
        envScopeCovers(other.envScope!, candidate.envScope!, envList) &&
        !(
          appScopeEquals(other.appScope!, candidate.appScope!) &&
          envScopeEquals(other.envScope!, candidate.envScope!, envList)
        ),
    );
    if (dominatorIndex !== -1) {
      absorbedFlags[i] = true;
      const dominator = envMergedEntries[dominatorIndex];
      dominator.absorbedRoles = uniqueRoleRefs([
        ...dominator.absorbedRoles,
        ...candidate.sourceRoles,
        ...candidate.absorbedRoles,
      ]);
    }
  }

  for (let i = 0; i < envMergedEntries.length; i += 1) {
    if (!absorbedFlags[i]) finalAppEntries.push(envMergedEntries[i]);
  }

  results.push(...finalAppEntries);
  return results;
}

/** 仅按应用范围取并集（不区分环境：用于查看/编辑/删除应用） */
function mergeAppScopes(roles: NormalizedRole[]): {
  absorbedRoles: EffectiveRoleRef[];
  appScope: MergedAppScope;
  sourceRoles: EffectiveRoleRef[];
} {
  const allAppRoles = roles.filter(role => role.appScope.mode === 'all');
  if (allAppRoles.length > 0) {
    const others = roles.filter(role => role.appScope.mode !== 'all');
    return {
      appScope: { mode: 'all', apps: [] },
      sourceRoles: uniqueRoleRefs(allAppRoles.map(role => role.ref)),
      absorbedRoles: uniqueRoleRefs(others.map(role => role.ref)),
    };
  }

  const mergedApps = uniqueApps(roles.flatMap(role => role.appScope.apps));
  const sourceRoles: EffectiveRoleRef[] = [];
  const absorbedRoles: EffectiveRoleRef[] = [];
  for (const role of roles) {
    const strictlySubsumed = roles.some(
      other =>
        other !== role &&
        appScopeCovers(other.appScope, role.appScope) &&
        !appScopeEquals(other.appScope, role.appScope),
    );
    if (strictlySubsumed) absorbedRoles.push(role.ref);
    else sourceRoles.push(role.ref);
  }

  return {
    appScope: { mode: 'apps', apps: mergedApps },
    sourceRoles: uniqueRoleRefs(sourceRoles),
    absorbedRoles: uniqueRoleRefs(absorbedRoles),
  };
}

/** 合并多个角色的环境范围并计算来源与被吸收角色 */
function mergeEnvScopes(
  roles: NormalizedRole[],
  envList: EnvOutput[],
): { absorbedRoles: EffectiveRoleRef[]; envScope: MergedEnvScope; sourceRoles: EffectiveRoleRef[] } {
  const allEnvRoles = roles.filter(role => role.envScope.mode === 'all');
  if (allEnvRoles.length > 0) {
    const others = roles.filter(role => role.envScope.mode !== 'all');
    return {
      envScope: { mode: 'all', envTypes: [], envs: [] },
      sourceRoles: uniqueRoleRefs(allEnvRoles.map(role => role.ref)),
      absorbedRoles: uniqueRoleRefs(others.map(role => role.ref)),
    };
  }

  const envTypes = sortEnvTypes(roles.flatMap(role => role.envScope.envTypes));
  const envTypeSet = new Set(envTypes);
  const envMap = new Map<string, EffectiveResource>();
  for (const role of roles) {
    for (const env of role.envScope.envs) {
      const type = resolveEnvType(env, envList);
      if (type && envTypeSet.has(type)) continue;
      const key = envKeyOf(env);
      if (!envMap.has(key)) envMap.set(key, env);
    }
  }

  /** 被同一组内另一角色严格覆盖的较窄环境范围记入 absorbedRoles，其余作为 sourceRoles */
  const sourceRoles: EffectiveRoleRef[] = [];
  const absorbedRoles: EffectiveRoleRef[] = [];
  for (const role of roles) {
    const strictlySubsumed = roles.some(
      other =>
        other !== role &&
        envScopeCovers(other.envScope, role.envScope, envList) &&
        !envScopeEquals(other.envScope, role.envScope, envList),
    );
    if (strictlySubsumed) absorbedRoles.push(role.ref);
    else sourceRoles.push(role.ref);
  }

  return {
    envScope: {
      mode: 'restricted',
      envTypes,
      envs: [...envMap.values()],
    },
    sourceRoles: uniqueRoleRefs(sourceRoles),
    absorbedRoles: uniqueRoleRefs(absorbedRoles),
  };
}

/** 规范化单个角色：补齐内置角色权限、统一应用/环境范围结构 */
function normalizeRole(role: EffectiveRole, allKnownKeys: string[], envList: EnvOutput[]): NormalizedRole {
  const isBuiltinCode = role.builtin && BUILTIN_ROLE_CODES.includes(role.roleCode as IRole);
  const rawKeys =
    role.permissions.length > 0
      ? role.permissions
      : isBuiltinCode
        ? builtinRolePermissions(role.roleCode as IRole, allKnownKeys)
        : [];
  const permissions = new Set(rawKeys);

  /** 内置角色按 rules.ts 逻辑默认具备观测查看；内置管理员具备独占的「成员与角色管理」 */
  if (role.builtin) {
    permissions.add(OBSERVATION_PERMISSION_KEY);
    if (role.roleCode === 'admin') {
      permissions.add(ADMIN_ONLY_MEMBER_ROLE_KEY);
    }
  }

  return {
    builtin: Boolean(role.builtin),
    ref: {
      builtin: Boolean(role.builtin),
      name: role.name,
      roleCode: role.roleCode,
    },
    appScope: normalizeRoleAppScope(role),
    envScope: normalizeRoleEnvScope(role, envList),
    permissions,
  };
}

/** 规范化角色的应用范围为合并结构 */
function normalizeRoleAppScope(role: EffectiveRole): MergedAppScope {
  if (role.builtin || role.appScope.mode === 'all') {
    return { mode: 'all', apps: [] };
  }
  return {
    mode: 'apps',
    apps: uniqueApps(role.appScope.apps),
  };
}

/** 规范化角色的环境范围为合并结构（全部 / 环境类型 / 指定环境） */
function normalizeRoleEnvScope(role: EffectiveRole, envList: EnvOutput[]): MergedEnvScope {
  if (role.builtin || role.envScope.mode === 'all') {
    return { mode: 'all', envTypes: [], envs: [] };
  }
  if (role.envScope.mode === 'types') {
    return {
      mode: 'restricted',
      envTypes: sortEnvTypes(role.envScope.envTypes),
      envs: [],
    };
  }
  const seen = new Map<string, EffectiveResource>();
  for (const env of role.envScope.envs) {
    const key = envKeyOf(env);
    if (!seen.has(key)) {
      const resolvedType = resolveEnvType(env, envList);
      seen.set(key, resolvedType && !env.type ? { ...env, type: resolvedType } : env);
    }
  }
  return {
    mode: 'restricted',
    envTypes: [],
    envs: [...seen.values()],
  };
}

/** 根据环境信息解析环境类型，必要时从环境列表反查 */
function resolveEnvType(env: EffectiveResource, envList: EnvOutput[]): string {
  if (env.type) return env.type;
  const matched = envList.find(item => item.id === env.id) || envList.find(item => item.name === env.name);
  return matched?.type || '';
}

/** 按固定环境类型顺序排序并去重，未知类型按字典序排在后面 */
function sortEnvTypes(types: Iterable<string>): string[] {
  const unique = [...new Set(types)];
  return unique.sort((a, b) => {
    const idxA = ENV_TYPE_ORDER.indexOf(a);
    const idxB = ENV_TYPE_ORDER.indexOf(b);
    if (idxA !== -1 && idxB !== -1) return idxA - idxB;
    if (idxA !== -1) return -1;
    if (idxB !== -1) return 1;
    return a.localeCompare(b);
  });
}

/** 按应用 id 去重并保持首次出现顺序 */
function uniqueApps(apps: EffectiveResource[]): EffectiveResource[] {
  const map = new Map<string, EffectiveResource>();
  for (const app of apps) {
    if (!map.has(app.id)) map.set(app.id, app);
  }
  return [...map.values()];
}

/** 按 roleCode 去重并保持首次出现顺序 */
function uniqueRoleRefs(refs: EffectiveRoleRef[]): EffectiveRoleRef[] {
  const map = new Map<string, EffectiveRoleRef>();
  for (const ref of refs) {
    if (!map.has(ref.roleCode)) map.set(ref.roleCode, ref);
  }
  return [...map.values()];
}
