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

import {
  ADMIN_ONLY_MEMBER_ROLE_KEY,
  BASE_PERMISSION_KEYS,
  DEPLOY_PERMISSION_KEY,
  OBSERVATION_PERMISSION_KEY,
} from '../src/common/permissions';
import { PERMISSION_META_MAP } from '../src/pages/basic/member/core/permission-meta';
import {
  APP_ENTITY_PERMISSION_KEYS,
  APP_ENV_PERMISSION_KEYS,
  ENV_MANAGE_PERMISSION_KEYS,
  filterAllowedPermissions,
  getPermissionDisabledReason,
  normalizeSubmittedPermissions,
  PERMISSION_PRESETS,
  SPACE_MANAGE_PERMISSION_KEYS,
} from '../src/pages/basic/member/core/scope-rules';

describe('permission meta', () => {
  it('covers every grouped permission key with a title', () => {
    const groupedKeys = [
      ...APP_ENTITY_PERMISSION_KEYS,
      ...APP_ENV_PERMISSION_KEYS,
      ...ENV_MANAGE_PERMISSION_KEYS,
      ...SPACE_MANAGE_PERMISSION_KEYS,
    ];
    for (const key of groupedKeys) {
      expect(PERMISSION_META_MAP[key]?.title).toBeTruthy();
    }
  });
});

describe('getPermissionDisabledReason', () => {
  it('keeps base and deploy/observation permissions always selectable', () => {
    for (const key of [...BASE_PERMISSION_KEYS, DEPLOY_PERMISSION_KEY, OBSERVATION_PERMISSION_KEY]) {
      expect(getPermissionDisabledReason(key, 'apps', 'envs')).toBe('');
    }
  });

  it('disables space-level and create-app permissions when app scope is apps', () => {
    expect(getPermissionDisabledReason('app.create', 'apps', 'all')).toBe('需选择「全部应用」');
    expect(getPermissionDisabledReason('space.edit', 'apps', 'all')).toBe('需选择「全部应用」');
    expect(getPermissionDisabledReason('space.delete', 'apps', 'all')).toBe('需选择「全部应用」');
    expect(getPermissionDisabledReason('app.create', 'all', 'all')).toBe('');
    expect(getPermissionDisabledReason('space.edit', 'all', 'all')).toBe('');
  });

  it('disables env.create only when env scope is specified environments', () => {
    expect(getPermissionDisabledReason('env.create', 'all', 'envs')).toBe(
      '指定环境不包含之后新建的环境，请改为「全部环境」或「按环境类型」',
    );
    expect(getPermissionDisabledReason('env.create', 'all', 'types')).toBe('');
    expect(getPermissionDisabledReason('env.create', 'all', 'all')).toBe('');
    expect(getPermissionDisabledReason('env.edit', 'all', 'envs')).toBe('');
    expect(getPermissionDisabledReason('env.delete', 'all', 'envs')).toBe('');
  });

  it('disables admin-only member role permission', () => {
    expect(getPermissionDisabledReason(ADMIN_ONLY_MEMBER_ROLE_KEY, 'all', 'all')).toContain('仅内置「管理员」角色可用');
  });
});

describe('normalizeSubmittedPermissions', () => {
  it('adds base permissions, removes admin-only and unknown keys and deduplicates', () => {
    expect(
      normalizeSubmittedPermissions([
        'app.edit',
        'app.edit',
        ADMIN_ONLY_MEMBER_ROLE_KEY,
        'unknown.permission',
        ...BASE_PERMISSION_KEYS,
      ]),
    ).toEqual([...BASE_PERMISSION_KEYS, 'app.edit']);
  });
});

describe('filterAllowedPermissions', () => {
  it('filters permissions disabled by scope and keeps base permissions', () => {
    expect(
      filterAllowedPermissions(
        ['space.view', 'app.view', 'env.view', 'app.edit', 'env.deploy', 'env.create', 'app.create'],
        'apps',
        'envs',
      ),
    ).toEqual(['space.view', 'app.view', 'env.view', 'app.edit', 'env.deploy']);
  });

  it('returns base permissions only when input contains only disabled permissions', () => {
    expect(filterAllowedPermissions(['app.create', 'env.create'], 'apps', 'envs')).toEqual(BASE_PERMISSION_KEYS);
  });
});

describe('PERMISSION_PRESETS', () => {
  it('defines view-only, deploy & observation and env-manage presets', () => {
    expect(PERMISSION_PRESETS.find(item => item.id === 'view-only')?.keys).toEqual([]);
    expect(PERMISSION_PRESETS.find(item => item.id === 'env-deploy-ops')?.keys).toEqual([
      DEPLOY_PERMISSION_KEY,
      OBSERVATION_PERMISSION_KEY,
    ]);
    expect(PERMISSION_PRESETS.find(item => item.id === 'env-admin')?.keys).toEqual([
      DEPLOY_PERMISSION_KEY,
      OBSERVATION_PERMISSION_KEY,
      'env.create',
      'env.edit',
      'env.delete',
    ]);
  });
});
