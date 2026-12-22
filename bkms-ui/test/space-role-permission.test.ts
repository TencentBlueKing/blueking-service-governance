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

import { describe, expect, it, vi } from 'vitest';

import {
  availablePermissions,
  builtinRolePermissions,
  PERMISSION_KEY,
  PERMISSION_LIST,
} from '../src/common/permissions';
import { canUseRolePermission, canViewApm, permissionHolders, rolesGranting } from '../src/common/permissions/rules';

import type { PermissionRole } from '../src/common/permissions/rules';

const ALL_PERMISSION_KEYS = PERMISSION_LIST.map(item => item.key);
const DEPLOY = 'env.deploy';

function role(partial: Partial<PermissionRole> & { roleCode: string }): PermissionRole {
  const roleData: PermissionRole = {
    appScope: { apps: [], mode: 'all' },
    builtin: false,
    envScope: { envs: [], envTypes: [], mode: 'all' },
    id: partial.roleCode,
    memberCount: partial.members?.length ?? 0,
    members: [],
    name: partial.roleCode,
    permissions: [DEPLOY],
    ...partial,
  };
  return roleData;
}

const prod = { appID: 'app-a', envName: 'prod', envType: 'production' };
const dev = { appID: 'app-a', envName: 'dev', envType: 'development' };

describe('space role permission', () => {
  it('grants nothing to a user without roles', () => {
    expect(canUseRolePermission([], 'carol', DEPLOY, prod)).toBe(false);
  });

  it('grants a permission when the role covers everything', () => {
    const roles = [role({ roleCode: 'developer', members: ['carol'] })];
    expect(canUseRolePermission(roles, 'carol', DEPLOY, prod)).toBe(true);
    expect(canUseRolePermission(roles, 'dave', DEPLOY, prod)).toBe(false);
  });

  it('denies a role that does not have the permission item', () => {
    const roles = [role({ roleCode: 'operator', members: ['carol'], permissions: ['env.view'] })];
    expect(canUseRolePermission(roles, 'carol', DEPLOY, prod)).toBe(false);
  });

  it('limits a role to its environment types', () => {
    const roles = [
      role({
        roleCode: 'developer',
        members: ['carol'],
        envScope: { envs: [], envTypes: ['development', 'test'], mode: 'types' },
      }),
    ];
    expect(canUseRolePermission(roles, 'carol', DEPLOY, dev)).toBe(true);
    expect(canUseRolePermission(roles, 'carol', DEPLOY, prod)).toBe(false);
  });

  it('limits a role to the named environments only', () => {
    const roles = [
      role({
        roleCode: 'prod-release',
        members: ['carol'],
        envScope: {
          envs: [{ id: 'env-prod', name: 'prod', type: 'production' }],
          envTypes: [],
          mode: 'envs',
        },
      }),
    ];
    expect(canUseRolePermission(roles, 'carol', DEPLOY, prod)).toBe(true);
    expect(canUseRolePermission(roles, 'carol', DEPLOY, { ...prod, envName: 'prod-gz' })).toBe(false);
  });

  it('limits a role to the named apps', () => {
    const roles = [
      role({
        roleCode: 'app-only',
        members: ['carol'],
        appScope: { apps: [{ id: 'app-b', name: '应用 B' }], mode: 'apps' },
      }),
    ];
    expect(canUseRolePermission(roles, 'carol', DEPLOY, prod)).toBe(false);
    expect(canUseRolePermission(roles, 'carol', DEPLOY, { ...prod, appID: 'app-b' })).toBe(true);
  });

  it('unions the roles a user holds', () => {
    const roles = [
      role({
        roleCode: 'developer',
        members: ['carol'],
        envScope: { envs: [], envTypes: ['development'], mode: 'types' },
      }),
      role({
        roleCode: 'prod-release',
        members: ['carol'],
        envScope: { envs: [], envTypes: ['production'], mode: 'types' },
      }),
    ];
    expect(canUseRolePermission(roles, 'carol', DEPLOY, dev)).toBe(true);
    expect(canUseRolePermission(roles, 'carol', DEPLOY, prod)).toBe(true);
    expect(rolesGranting(roles, 'carol', DEPLOY, prod).map(item => item.roleCode)).toEqual(['prod-release']);
  });

  it('treats an unknown environment as not covered', () => {
    const roles = [
      role({
        roleCode: 'developer',
        members: ['carol'],
        envScope: { envs: [], envTypes: ['development'], mode: 'types' },
      }),
    ];
    // fail-closed：环境类型未知时视为不覆盖，不再兜底放行
    expect(canUseRolePermission(roles, 'carol', DEPLOY, { appID: 'app-a', envName: '', envType: '' })).toBe(false);
  });

  it('lists who can deploy an environment and which role grants it', () => {
    const roles = [
      role({
        roleCode: 'developer',
        name: '开发者',
        members: ['carol', 'dave'],
        envScope: { envs: [], envTypes: ['development'], mode: 'types' },
      }),
      role({
        roleCode: 'prod-release',
        name: '生产发布',
        members: ['dave'],
        envScope: { envs: [], envTypes: ['production'], mode: 'types' },
      }),
    ];
    expect(permissionHolders(roles, DEPLOY, prod)).toEqual([{ roleNames: ['生产发布'], username: 'dave' }]);
    expect(permissionHolders(roles, DEPLOY, dev)).toEqual([
      { roleNames: ['开发者'], username: 'carol' },
      { roleNames: ['开发者'], username: 'dave' },
    ]);
  });

  it('keeps the builtin permission matrix in sync', () => {
    expect(builtinRolePermissions('developer', ALL_PERMISSION_KEYS)).toContain(DEPLOY);
    expect(builtinRolePermissions('operator', ALL_PERMISSION_KEYS)).not.toContain(DEPLOY);
    expect(builtinRolePermissions('admin', ALL_PERMISSION_KEYS)).toContain('space.delete');
  });

  it('lets observation data follow environments only, ignoring the app scope', () => {
    const appOnly = role({
      roleCode: 'app-only',
      appScope: { apps: [{ id: 'app-b', name: '应用 B' }], mode: 'apps' },
      envScope: { envs: [], envTypes: ['development'], mode: 'types' },
      members: ['carol'],
      permissions: [PERMISSION_KEY.APP_OBSERVATION_VIEW],
    });
    expect(canViewApm([appOnly], 'carol', { envName: 'dev', envType: 'development' })).toBe(true);
    expect(canViewApm([appOnly], 'carol', prod)).toBe(false);
  });

  it('denies observation data to custom roles without the permission item', () => {
    const noItem = role({ roleCode: 'no-item', members: ['carol'], permissions: ['app.view'] });
    const builtin = role({ roleCode: 'operator', builtin: true, members: ['dave'], permissions: [] });
    expect(canViewApm([noItem], 'carol', prod)).toBe(false);
    expect(canViewApm([builtin], 'dave', prod)).toBe(true);
  });

  it('grants observation data to every builtin role', () => {
    for (const code of ['admin', 'developer', 'sre', 'operator'] as const) {
      expect(builtinRolePermissions(code, ALL_PERMISSION_KEYS)).toContain(PERMISSION_KEY.APP_OBSERVATION_VIEW);
    }
  });
});

describe('permission display list', () => {
  it('degrades unregistered keys to the raw key instead of throwing', () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});
    const items = availablePermissions(['env.deploy', 'app.archive']);

    expect(items).toEqual([
      { key: 'env.deploy', operation: '部署到环境', resource: '环境' },
      { key: 'app.archive', operation: 'app.archive', resource: 'app.archive' },
    ]);
    expect(errorSpy).toHaveBeenCalledWith('未登记的权限项：app.archive');
    errorSpy.mockRestore();
  });
});
