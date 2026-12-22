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

import { useRoleScopeDisplay } from '../src/pages/basic/member/composables/use-role-scope-display';

import type { AppInfoOutputObj } from '../src/@types/v1/app';
import type { EnvOutput } from '../src/@types/v1/env';
import type { RoleOutputObj } from '../src/@types/v1/workspace';

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string, params?: Record<string, string>) =>
      params ? key.replace(/\{(\w+)\}/g, (match, name) => params[name] ?? match) : key,
  }),
}));

vi.mock('~/composables/use-env-manager', () => ({
  envTypeMap: {
    development: { name: '开发' },
    production: { name: '生产' },
    staging: { name: '预发布' },
    test: { name: '测试' },
  },
}));

const appList: AppInfoOutputObj[] = [
  { id: 'app-a', displayName: '应用 A' },
  { id: 'app-b', displayName: '应用 B' },
];

const envList: EnvOutput[] = [
  { id: 'env-dev', name: 'dev', displayName: '开发环境', type: 'development' },
  { id: 'env-prod', name: 'prod', displayName: '生产环境', type: 'production' },
];

function role(partial: Partial<RoleOutputObj> & { roleCode: string }): RoleOutputObj {
  return {
    appScope: { apps: [], mode: 'all' },
    builtin: false,
    envScope: { envs: [], envTypes: [], mode: 'all' },
    id: partial.roleCode,
    memberCount: 0,
    members: [],
    name: partial.roleCode,
    permissions: [],
    ...partial,
  };
}

describe('useRoleScopeDisplay', () => {
  const { mergedAppScopeNames, mergedEnvNames, mergedEnvTypeNames, memberScopeText, roleScopeText, scopeText } =
    useRoleScopeDisplay(
      () => appList,
      () => envList,
    );

  it('formats all scope', () => {
    expect(roleScopeText(role({ roleCode: 'all' }))).toEqual({
      apps: '全部应用',
      envs: '全部环境',
    });
  });

  it('formats app and environment type scope', () => {
    expect(
      roleScopeText(
        role({
          appScope: {
            apps: [
              { id: 'app-a', name: '应用 A' },
              { id: 'app-b', name: '应用 B' },
            ],
            mode: 'apps',
          },
          envScope: { envs: [], envTypes: ['development', 'production'], mode: 'types' },
          roleCode: 'typed',
        }),
      ),
    ).toEqual({
      apps: '应用 A、应用 B',
      envs: '按环境类型：开发、生产',
    });
  });

  it('prefers matching env id when formatting named environments', () => {
    expect(
      roleScopeText(
        role({
          envScope: {
            envs: [{ id: 'env-prod', name: 'mismatched-name' }],
            envTypes: [],
            mode: 'envs',
          },
          roleCode: 'named',
        }),
      ).envs,
    ).toBe('指定环境：生产环境');
  });

  it('merges member roles and deduplicates apps and envs', () => {
    const roles = [
      role({
        appScope: { apps: [{ id: 'app-a', name: '应用 A' }], mode: 'apps' },
        envScope: {
          envs: [{ id: 'env-prod', name: 'prod' }],
          envTypes: ['development'],
          mode: 'types',
        },
        roleCode: 'role-a',
      }),
      role({
        appScope: {
          apps: [
            { id: 'app-a', name: '应用 A' },
            { id: 'app-b', name: '应用 B' },
          ],
          mode: 'apps',
        },
        envScope: {
          envs: [{ id: 'env-prod', name: 'prod' }],
          envTypes: [],
          mode: 'envs',
        },
        roleCode: 'role-b',
      }),
    ];

    expect(memberScopeText(roles)).toEqual({
      apps: '应用 A、应用 B',
      envs: '按环境类型：开发；指定环境：生产环境',
    });
  });

  it('shows placeholders when member has no roles', () => {
    expect(memberScopeText([])).toEqual({ apps: '--', envs: '--' });
  });

  it('formats merged member scope and named lists', () => {
    const appScope = { apps: [{ id: 'app-a', name: '应用 A' }], mode: 'apps' as const };
    const envScope = {
      envs: [{ id: 'env-prod', name: 'prod' }],
      envTypes: ['development'],
      mode: 'envs' as const,
    };
    const mergedEnvScope = { ...envScope, mode: 'restricted' as const };

    expect(scopeText(appScope, envScope)).toEqual({
      apps: '应用 A',
      envs: '按环境类型：开发；指定环境：生产环境',
    });
    expect(mergedAppScopeNames(appScope)).toEqual(['应用 A']);
    expect(mergedEnvTypeNames(mergedEnvScope)).toEqual(['开发']);
    expect(mergedEnvNames(mergedEnvScope)).toEqual(['生产环境']);
  });
});
