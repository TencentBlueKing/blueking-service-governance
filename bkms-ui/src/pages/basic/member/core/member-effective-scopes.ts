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

import { ADMIN_ONLY_MEMBER_ROLE_KEY, BUILTIN_ROLE } from '~/common/permissions';

import { getPermissionScopeKind } from './scope-rules';

import type { PermissionScopeKind } from './scope-rules';
import type { EnvOutput } from '~/@types/v1/env';
import type { RoleOutputObj, RoleResourceOutputObj } from '~/@types/v1/workspace';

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
export type EffectiveScopeKind = PermissionScopeKind;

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
export interface NormalizedRole {
  appScope: MergedAppScope;
  builtin: boolean;
  envScope: MergedEnvScope;
  permissions: Set<string>;
  ref: EffectiveRoleRef;
}

const ENV_TYPE_ORDER = ['development', 'test', 'staging', 'production'];

/** 计算单个权限在多个授予角色下的有效范围及来源角色 */
export function computeScopesForPermission(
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

/** 规范化单个角色：统一应用/环境范围结构；权限取后端返回，管理员额外补前端展示用的成员管理权限 */
export function normalizeRole(role: EffectiveRole, envList: EnvOutput[]): NormalizedRole {
  const permissions = new Set(role.permissions);

  if (role.builtin && role.roleCode === BUILTIN_ROLE.ADMIN) {
    permissions.add(ADMIN_ONLY_MEMBER_ROLE_KEY);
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

/** 基于语义覆盖关系去掉被支配的条目，并把被吸收角色归并到支配条目 */
function absorbDominatedScopes(entries: EffectivePermissionScope[], envList: EnvOutput[]): EffectivePermissionScope[] {
  const mergedEntries = entries.map(entry => ({
    ...entry,
    sourceRoles: [...entry.sourceRoles],
    absorbedRoles: [...entry.absorbedRoles],
  }));
  const absorbedFlags = new Array<boolean>(mergedEntries.length).fill(false);

  for (let i = 0; i < mergedEntries.length; i += 1) {
    const candidate = mergedEntries[i];
    const dominatorIndex = mergedEntries.findIndex(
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
      const dominator = mergedEntries[dominatorIndex];
      dominator.absorbedRoles = uniqueRoleRefs([
        ...dominator.absorbedRoles,
        ...candidate.sourceRoles,
        ...candidate.absorbedRoles,
      ]);
    }
  }

  return mergedEntries.filter((_, index) => !absorbedFlags[index]);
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

/** 生成环境唯一 key：优先使用环境 id，缺失时回退 name */
function envKeyOf(env: EffectiveResource): string {
  return env.id || env.name;
}

/**
 * 判断 outer 环境范围是否覆盖 inner 环境范围（语义覆盖）：
 * 1. 按环境类型覆盖时不关心具体环境 id（类型范围天然包含该类型下的环境）；
 * 2. 按指定环境覆盖时必须逐项命中同一个环境 id。
 */
function envScopeCovers(outer: MergedEnvScope, inner: MergedEnvScope, envList: EnvOutput[]): boolean {
  if (outer.mode === 'all') return true;
  if (inner.mode === 'all') return false;

  const outerTypes = new Set(outer.envTypes);
  const typesCovered = inner.envTypes.every(type => outerTypes.has(type));
  if (!typesCovered) return false;

  return inner.envs.every(env => {
    const type = resolveEnvType(env, envList);
    if (type && outerTypes.has(type)) return true;
    return outer.envs.some(outerEnv => isSameEnv(outerEnv, env));
  });
}

/** 判断两个环境范围是否互相覆盖（语义等价） */
function envScopeEquals(a: MergedEnvScope, b: MergedEnvScope, envList: EnvOutput[]): boolean {
  return envScopeCovers(a, b, envList) && envScopeCovers(b, a, envList);
}

/**
 * 生成环境范围的结构签名，用于把结构完全相同的范围分到同一组。
 * 它不等价于 envScopeCovers：如「按环境类型」与列出该类型下所有环境可能语义等价但签名不同，
 * 这类差异留给后续支配吸收步骤按语义覆盖处理。
 */
function envScopeSignature(scope: MergedEnvScope): string {
  if (scope.mode === 'all') return 'ALL';
  const types = sortEnvTypes(scope.envTypes).join(',');
  const envs = [...new Set(scope.envs.map(envKeyOf))].sort().join(',');
  return `T:${types}|E:${envs}`;
}

/** 环境身份只认唯一 id；同名不同环境不能视为同一资源，id 为空时不匹配任何指定环境 */
function isSameEnv(outer: EffectiveResource, inner: EffectiveResource) {
  return Boolean(outer.id) && outer.id === inner.id;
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
  results.push(...absorbDominatedScopes(envMergedEntries, envList));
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

/** 规范化角色的应用范围为合并结构 */
function normalizeRoleAppScope(role: EffectiveRole): MergedAppScope {
  if (role.appScope.mode === 'all') {
    return { mode: 'all', apps: [] };
  }
  return {
    mode: 'apps',
    apps: uniqueApps(role.appScope.apps),
  };
}

/** 规范化角色的环境范围为合并结构（全部 / 环境类型 / 指定环境） */
function normalizeRoleEnvScope(role: EffectiveRole, envList: EnvOutput[]): MergedEnvScope {
  if (role.envScope.mode === 'all') {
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
  if (env.id) {
    const matched = envList.find(item => item.id === env.id);
    return matched?.type || '';
  }
  const matchedByName = envList.filter(item => item.name === env.name);
  return matchedByName.length === 1 ? matchedByName[0].type || '' : '';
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
