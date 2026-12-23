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

import { describe, expect, it } from 'vitest';

import { ADMIN_ONLY_MEMBER_ROLE_KEY, PERMISSION_LIST } from '../src/common/permissions';
import { type EffectiveRole, computeMemberEffectivePermissions } from '../src/pages/basic/member/core/member-effective';

import type { EnvOutput } from '../src/@types/v1/env';

const ALL_KEYS = PERMISSION_LIST.map(item => item.key);

function findItem(result: ReturnType<typeof computeMemberEffectivePermissions>, key: string) {
  for (const group of result.groups) {
    const found = group.items.find(item => item.key === key);
    if (found) return found;
  }
  return undefined;
}

function makeRole(partial: Partial<EffectiveRole> & { name: string; roleCode: string }): EffectiveRole {
  return {
    appScope: { apps: [], mode: 'all' },
    builtin: false,
    envScope: { envs: [], envTypes: [], mode: 'all' },
    id: partial.roleCode,
    memberCount: partial.members?.length ?? 1,
    members: ['alice'],
    permissions: ['space.view', 'app.view', 'env.view'],
    ...partial,
  };
}

describe('computeMemberEffectivePermissions', () => {
  it('returns empty groups when the member has no roles', () => {
    const result = computeMemberEffectivePermissions([], { availablePermissionKeys: ALL_KEYS });
    expect(result.hasAdminRole).toBe(false);
    expect(result.totalPermissions).toBe(0);
    expect(result.groups.map(group => group.id)).toEqual(['app', 'env-manage', 'space-manage']);
    expect(result.groups.every(group => group.items.length === 0)).toBe(true);
  });

  it('marks builtin admin, includes member/role management, and absorbs narrower custom roles', () => {
    const adminRole = makeRole({
      roleCode: 'admin',
      name: '管理员',
      builtin: true,
      permissions: ALL_KEYS,
    });
    const prodDeployer = makeRole({
      roleCode: 'custom-prd',
      name: '生产环境发布员',
      appScope: { mode: 'all', apps: [] },
      envScope: {
        mode: 'envs',
        envTypes: [],
        envs: [{ id: 'env-prod', name: 'prod', type: 'production' }],
      },
      permissions: ['space.view', 'app.view', 'app.observation.view', 'env.view', 'env.deploy'],
    });

    const result = computeMemberEffectivePermissions([adminRole, prodDeployer], {
      availablePermissionKeys: ALL_KEYS,
    });

    expect(result.hasAdminRole).toBe(true);
    expect(findItem(result, ADMIN_ONLY_MEMBER_ROLE_KEY)?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['管理员']);
    expect(result.groups.find(group => group.id === 'app')?.items.map(item => item.key)).toEqual([
      'app.view',
      'app.create',
      'app.edit',
      'app.delete',
      'env.deploy',
      'app.observation.view',
    ]);
    expect(result.groups.find(group => group.id === 'env-manage')?.items.map(item => item.key)).toEqual([
      'env.view',
      'env.create',
      'env.edit',
      'env.delete',
    ]);
    expect(result.groups.find(group => group.id === 'space-manage')?.items.map(item => item.key)).toEqual([
      'space.view',
      'space.edit',
      'space.delete',
      ADMIN_ONLY_MEMBER_ROLE_KEY,
    ]);

    const deploy = findItem(result, 'env.deploy');
    expect(deploy?.scopes).toHaveLength(1);
    expect(deploy?.scopes[0]?.appScope?.mode).toBe('all');
    expect(deploy?.scopes[0]?.envScope?.mode).toBe('all');
    expect(deploy?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['管理员']);
    expect(deploy?.scopes[0]?.absorbedRoles.map(r => r.name)).toEqual(['生产环境发布员']);
  });

  it('merges builtin developer with custom test env admin accurately', () => {
    const developer = makeRole({
      roleCode: 'developer',
      name: '开发者',
      builtin: true,
      permissions: [
        'space.view',
        'app.create',
        'app.view',
        'app.observation.view',
        'app.edit',
        'app.delete',
        'env.view',
        'env.deploy',
      ],
    });
    const testEnvAdmin = makeRole({
      roleCode: 'custom-env-tst',
      name: '测试环境管理员',
      appScope: { mode: 'all', apps: [] },
      envScope: { mode: 'types', envTypes: ['development', 'test'], envs: [] },
      permissions: [
        'space.view',
        'app.view',
        'app.observation.view',
        'env.view',
        'env.deploy',
        'env.edit',
        'env.delete',
      ],
    });

    const result = computeMemberEffectivePermissions([developer, testEnvAdmin], {
      availablePermissionKeys: ALL_KEYS,
    });

    expect(result.hasAdminRole).toBe(false);
    expect(findItem(result, ADMIN_ONLY_MEMBER_ROLE_KEY)).toBeUndefined();

    // env.deploy 被「开发者」的全部应用 × 全部环境吸收
    const deploy = findItem(result, 'env.deploy');
    expect(deploy?.scopes).toHaveLength(1);
    expect(deploy?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['开发者']);
    expect(deploy?.scopes[0]?.absorbedRoles.map(r => r.name)).toEqual(['测试环境管理员']);

    // env.edit / env.delete 仅来自「测试环境管理员」的开发/测试环境范围
    const envEdit = findItem(result, 'env.edit');
    expect(envEdit?.scopes).toHaveLength(1);
    expect(envEdit?.scopes[0]?.kind).toBe('env');
    expect(envEdit?.scopes[0]?.envScope).toEqual({
      mode: 'restricted',
      envTypes: ['development', 'test'],
      envs: [],
    });
    expect(envEdit?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['测试环境管理员']);
  });

  it('merges env scopes for the same app scope and keeps distinct scopes for non-overlapping app/env roles', () => {
    const prodDeployer = makeRole({
      roleCode: 'custom-prd',
      name: '生产环境发布员',
      appScope: { mode: 'all', apps: [] },
      envScope: {
        mode: 'envs',
        envTypes: [],
        envs: [
          { id: 'env-prod', name: 'prod', type: 'production' },
          { id: 'env-prod-gz', name: 'prod-gz', type: 'production' },
        ],
      },
      permissions: ['space.view', 'app.view', 'app.observation.view', 'env.view', 'env.deploy'],
    });
    const testEnvAdmin = makeRole({
      roleCode: 'custom-env-tst',
      name: '测试环境管理员',
      appScope: { mode: 'all', apps: [] },
      envScope: { mode: 'types', envTypes: ['development', 'test'], envs: [] },
      permissions: [
        'space.view',
        'app.view',
        'app.observation.view',
        'env.view',
        'env.deploy',
        'env.edit',
        'env.delete',
      ],
    });

    // 同应用范围（全部应用）合并不同环境范围
    const sameAppUnion = computeMemberEffectivePermissions([testEnvAdmin, prodDeployer], {
      availablePermissionKeys: ALL_KEYS,
    });
    const mergedDeploy = findItem(sameAppUnion, 'env.deploy');
    expect(mergedDeploy?.scopes).toHaveLength(1);
    expect(mergedDeploy?.scopes[0]?.appScope?.mode).toBe('all');
    expect(mergedDeploy?.scopes[0]?.envScope).toEqual({
      mode: 'restricted',
      envTypes: ['development', 'test'],
      envs: [
        { id: 'env-prod', name: 'prod', type: 'production' },
        { id: 'env-prod-gz', name: 'prod-gz', type: 'production' },
      ],
    });
    expect(mergedDeploy?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['测试环境管理员', '生产环境发布员']);

    // 不同应用范围 × 不同环境范围：deploy 保留两条作用域，观测数据按环境合并，应用管理（app.edit）仅按应用生效、不区分环境
    const appOps = makeRole({
      roleCode: 'custom-app',
      name: '支付应用研发运维',
      appScope: { mode: 'apps', apps: [{ id: 'app-pay', name: '支付服务' }] },
      envScope: { mode: 'types', envTypes: ['development', 'test'], envs: [] },
      permissions: ['space.view', 'app.view', 'app.edit', 'app.observation.view', 'env.view', 'env.deploy'],
    });

    const diffScopeUnion = computeMemberEffectivePermissions([prodDeployer, appOps], {
      availablePermissionKeys: ALL_KEYS,
    });

    const splitDeploy = findItem(diffScopeUnion, 'env.deploy');
    expect(splitDeploy?.scopes).toHaveLength(2);
    expect(splitDeploy?.scopes[0]?.appScope?.mode).toBe('all');
    expect(splitDeploy?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['生产环境发布员']);
    expect(splitDeploy?.scopes[1]?.appScope).toEqual({
      mode: 'apps',
      apps: [{ id: 'app-pay', name: '支付服务' }],
    });
    expect(splitDeploy?.scopes[1]?.sourceRoles.map(r => r.name)).toEqual(['支付应用研发运维']);

    // 应用管理（app.edit / app.view）不区分环境，仅按应用范围合并，绝不绑定 envScope
    const appEdit = findItem(diffScopeUnion, 'app.edit');
    expect(appEdit?.scopeKind).toBe('app');
    expect(appEdit?.scopes).toHaveLength(1);
    expect(appEdit?.scopes[0]?.kind).toBe('app');
    expect(appEdit?.scopes[0]?.appScope).toEqual({
      mode: 'apps',
      apps: [{ id: 'app-pay', name: '支付服务' }],
    });
    expect(appEdit?.scopes[0]?.envScope).toBeUndefined();
    expect(appEdit?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['支付应用研发运维']);

    // 观测数据按环境隔离，两条角色的环境合并为一条
    const obs = findItem(diffScopeUnion, 'app.observation.view');
    expect(obs?.scopes).toHaveLength(1);
    expect(obs?.scopes[0]?.kind).toBe('env');
    expect(obs?.scopes[0]?.envScope?.envTypes).toEqual(['development', 'test']);
    expect(obs?.scopes[0]?.envScope?.envs.map(e => e.name)).toEqual(['prod', 'prod-gz']);
    expect(obs?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['生产环境发布员', '支付应用研发运维']);
  });

  it('merges app management permissions solely by appScope regardless of envScope, and scopes env.create by envScope', () => {
    const devEditAppA = makeRole({
      roleCode: 'r-dev-a',
      name: '应用 A 开发编辑',
      appScope: { mode: 'apps', apps: [{ id: 'app-a', name: '应用 A' }] },
      envScope: { mode: 'types', envTypes: ['development'], envs: [] },
      permissions: ['app.edit', 'app.delete', 'env.create'],
    });
    const prodEditAppB = makeRole({
      roleCode: 'r-prod-b',
      name: '应用 B 生产编辑',
      appScope: { mode: 'apps', apps: [{ id: 'app-b', name: '应用 B' }] },
      envScope: { mode: 'envs', envTypes: [], envs: [{ id: 'env-prod', name: 'prod', type: 'production' }] },
      permissions: ['app.edit', 'env.create'],
    });

    const result = computeMemberEffectivePermissions([devEditAppA, prodEditAppB], {
      availablePermissionKeys: ALL_KEYS,
    });

    // 尽管两个角色 envScope 完全不同，app.edit 不区分环境，直接合并为一条仅含应用集合的作用域
    const appEdit = findItem(result, 'app.edit');
    expect(appEdit?.scopes).toHaveLength(1);
    expect(appEdit?.scopes[0]?.kind).toBe('app');
    expect(appEdit?.scopes[0]?.envScope).toBeUndefined();
    expect(appEdit?.scopes[0]?.appScope?.apps.map(a => a.id)).toEqual(['app-a', 'app-b']);
    expect(appEdit?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['应用 A 开发编辑', '应用 B 生产编辑']);

    // env.create 按所选生效环境（环境类型 + 指定环境）合并
    const envCreate = findItem(result, 'env.create');
    expect(envCreate?.scopes).toHaveLength(1);
    expect(envCreate?.scopes[0]?.kind).toBe('env');
    expect(envCreate?.scopes[0]?.envScope).toEqual({
      mode: 'restricted',
      envTypes: ['development'],
      envs: [{ id: 'env-prod', name: 'prod', type: 'production' }],
    });
  });

  it('absorbs named environments already covered by envTypes and merges specified apps with identical envs', () => {
    const envList = [{ id: 'env-prod', name: 'prod', type: 'production' }] as EnvOutput[];
    const prodTypeRole = makeRole({
      roleCode: 'r-prod-type',
      name: '生产类型发布',
      appScope: { mode: 'all', apps: [] },
      envScope: { mode: 'types', envTypes: ['production'], envs: [] },
      permissions: ['env.deploy'],
    });
    const prodNamedRole = makeRole({
      roleCode: 'r-prod-named',
      name: 'prod 环境发布',
      appScope: { mode: 'all', apps: [] },
      envScope: { mode: 'envs', envTypes: [], envs: [{ id: 'env-prod', name: 'prod', type: '' }] },
      permissions: ['env.deploy'],
    });

    const absorbed = computeMemberEffectivePermissions([prodTypeRole, prodNamedRole], {
      availablePermissionKeys: ALL_KEYS,
      envList,
    });
    const deploy = findItem(absorbed, 'env.deploy');
    expect(deploy?.scopes).toHaveLength(1);
    expect(deploy?.scopes[0]?.envScope).toEqual({
      mode: 'restricted',
      envTypes: ['production'],
      envs: [],
    });
    expect(deploy?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['生产类型发布']);
    expect(deploy?.scopes[0]?.absorbedRoles.map(r => r.name)).toEqual(['prod 环境发布']);

    // 不同指定应用 + 相同环境范围 -> 合并应用列表
    const appA = makeRole({
      roleCode: 'r-app-a',
      name: '应用 A 发布',
      appScope: { mode: 'apps', apps: [{ id: 'app-a', name: '应用 A' }] },
      envScope: { mode: 'types', envTypes: ['development'], envs: [] },
      permissions: ['env.deploy'],
    });
    const appB = makeRole({
      roleCode: 'r-app-b',
      name: '应用 B 发布',
      appScope: { mode: 'apps', apps: [{ id: 'app-b', name: '应用 B' }] },
      envScope: { mode: 'types', envTypes: ['development'], envs: [] },
      permissions: ['env.deploy'],
    });
    const mergedApps = computeMemberEffectivePermissions([appA, appB], { availablePermissionKeys: ALL_KEYS });
    const appDeploy = findItem(mergedApps, 'env.deploy');
    expect(appDeploy?.scopes).toHaveLength(1);
    expect(appDeploy?.scopes[0]?.appScope?.apps.map(a => a.id)).toEqual(['app-a', 'app-b']);
    expect(appDeploy?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['应用 A 发布', '应用 B 发布']);
  });

  it('does not absorb roles whose env has the same display name but a different id', () => {
    const allAppsRole = makeRole({
      roleCode: 'r-all-apps',
      name: '全部应用发布',
      appScope: { mode: 'all', apps: [] },
      envScope: {
        mode: 'envs',
        envTypes: [],
        envs: [{ id: 'env-a', name: 'prod', type: 'production' }],
      },
      permissions: ['env.deploy'],
    });
    const appRole = makeRole({
      roleCode: 'r-app-only',
      name: '指定应用发布',
      appScope: { mode: 'apps', apps: [{ id: 'app-x', name: '应用 X' }] },
      envScope: {
        mode: 'envs',
        envTypes: [],
        envs: [{ id: 'env-b', name: 'prod', type: 'production' }],
      },
      permissions: ['env.deploy'],
    });

    const result = computeMemberEffectivePermissions([allAppsRole, appRole], {
      availablePermissionKeys: ALL_KEYS,
    });

    const deploy = findItem(result, 'env.deploy');
    expect(deploy?.scopes).toHaveLength(2);
    expect(deploy?.scopes.every(scope => scope.absorbedRoles.length === 0)).toBe(true);
  });

  it('uses backend permissions for builtin roles without local matrix fallback, and ignores unknown keys', () => {
    const builtinAdmin = makeRole({
      roleCode: 'admin',
      name: '管理员',
      builtin: true,
      permissions: [],
    });
    const customExtra = makeRole({
      roleCode: 'custom-extra',
      name: '扩展角色',
      permissions: ['space.view', 'custom.audit'],
    });

    const result = computeMemberEffectivePermissions([builtinAdmin, customExtra], {
      availablePermissionKeys: ALL_KEYS,
    });

    expect(findItem(result, 'app.observation.view')).toBeUndefined();
    expect(findItem(result, ADMIN_ONLY_MEMBER_ROLE_KEY)).toBeDefined();
    expect(findItem(result, 'app.view')).toBeUndefined();
    expect(findItem(result, 'env.deploy')).toBeUndefined();
    expect(findItem(result, 'custom.audit')).toBeUndefined();
    expect(result.groups.map(group => group.id)).toEqual(['app', 'env-manage', 'space-manage']);
  });

  it('keeps backend scopes for builtin roles instead of forcing all scope', () => {
    const builtinScoped = makeRole({
      roleCode: 'operator',
      name: '运营者',
      builtin: true,
      permissions: ['env.deploy'],
      envScope: {
        mode: 'envs',
        envTypes: [],
        envs: [{ id: 'env-prod', name: 'prod', type: 'production' }],
      },
    });

    const result = computeMemberEffectivePermissions([builtinScoped], {
      availablePermissionKeys: ALL_KEYS,
    });

    const deploy = findItem(result, 'env.deploy');
    expect(deploy?.scopes).toHaveLength(1);
    expect(deploy?.scopes[0]?.envScope).toEqual({
      mode: 'restricted',
      envTypes: [],
      envs: [{ id: 'env-prod', name: 'prod', type: 'production' }],
    });
  });

  it('does not resolve a missing env id by another env with the same name', () => {
    const envList = [{ id: 'env-new', name: 'shared', type: 'production' }] as EnvOutput[];
    const typeRole = makeRole({
      roleCode: 'r-type',
      name: '生产类型',
      appScope: { mode: 'all', apps: [] },
      envScope: { mode: 'types', envTypes: ['production'], envs: [] },
      permissions: ['env.deploy'],
    });
    const oldEnvRole = makeRole({
      roleCode: 'r-old',
      name: '旧环境',
      appScope: { mode: 'all', apps: [] },
      envScope: { mode: 'envs', envTypes: [], envs: [{ id: 'env-old', name: 'shared', type: '' }] },
      permissions: ['env.deploy'],
    });

    const result = computeMemberEffectivePermissions([typeRole, oldEnvRole], {
      availablePermissionKeys: ALL_KEYS,
      envList,
    });

    const deploy = findItem(result, 'env.deploy');
    expect(deploy?.scopes).toHaveLength(1);
    expect(deploy?.scopes[0]?.envScope?.envs.map(env => env.id)).toContain('env-old');
    expect(deploy?.scopes[0]?.sourceRoles.map(role => role.name)).toEqual(['生产类型', '旧环境']);
    expect(deploy?.scopes[0]?.absorbedRoles).toEqual([]);
  });

  it('merges equal app/env scopes as co-sources instead of absorbing one another', () => {
    const scope = {
      appScope: { apps: [{ id: 'app-a', name: '应用 A' }], mode: 'apps' as const },
      envScope: { envs: [], envTypes: ['development'], mode: 'types' as const },
    };
    const first = makeRole({ roleCode: 'r1', name: '角色1', permissions: ['env.deploy'], ...scope });
    const second = makeRole({ roleCode: 'r2', name: '角色2', permissions: ['env.deploy'], ...scope });

    const result = computeMemberEffectivePermissions([first, second], {
      availablePermissionKeys: ALL_KEYS,
    });

    const deploy = findItem(result, 'env.deploy');
    expect(deploy?.scopes).toHaveLength(1);
    expect(deploy?.scopes[0]?.sourceRoles.map(r => r.name)).toEqual(['角色1', '角色2']);
    expect(deploy?.scopes[0]?.absorbedRoles).toEqual([]);
  });
});
