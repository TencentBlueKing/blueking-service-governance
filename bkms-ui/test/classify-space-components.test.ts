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
  canManageSpaceComponent,
  getSpaceComponentCategory,
} from '../src/pages/plugin/component-config/classify-space-components';

const SPACE = 'bkmsstage';

describe('getSpaceComponentCategory', () => {
  it('puts components managed by the current space into personal', () => {
    expect(
      getSpaceComponentCategory(
        { managedByWorkspaceIDs: [SPACE], isBuiltin: false, scopeType: 'workspace', scopeWorkspaceIDs: [SPACE] },
        SPACE,
      ),
    ).toBe('personal');
  });

  it('puts builtin components with empty managers into builtin', () => {
    expect(
      getSpaceComponentCategory(
        { managedByWorkspaceIDs: [], isBuiltin: true, scopeType: 'global', scopeWorkspaceIDs: [] },
        SPACE,
      ),
    ).toBe('builtin');
  });

  it('puts components managed by other spaces into share', () => {
    expect(
      getSpaceComponentCategory(
        { managedByWorkspaceIDs: ['prod'], isBuiltin: false, scopeType: 'global', scopeWorkspaceIDs: [] },
        SPACE,
      ),
    ).toBe('share');
  });

  it('keeps unmanaged workspace-scoped components of the current space visible as personal', () => {
    expect(
      getSpaceComponentCategory(
        { managedByWorkspaceIDs: [], isBuiltin: false, scopeType: 'workspace', scopeWorkspaceIDs: [SPACE] },
        SPACE,
      ),
    ).toBe('personal');
  });

  it('keeps unmanaged global components visible as share', () => {
    expect(
      getSpaceComponentCategory(
        { managedByWorkspaceIDs: [], isBuiltin: false, scopeType: 'global', scopeWorkspaceIDs: [] },
        SPACE,
      ),
    ).toBe('share');
  });

  it('classifies every item so category totals match the full list', () => {
    const list = [
      { managedByWorkspaceIDs: [SPACE], isBuiltin: false, scopeType: 'workspace', scopeWorkspaceIDs: [SPACE] },
      { managedByWorkspaceIDs: [], isBuiltin: true, scopeType: 'global', scopeWorkspaceIDs: [] },
      { managedByWorkspaceIDs: ['prod'], isBuiltin: false, scopeType: 'global', scopeWorkspaceIDs: [] },
      { managedByWorkspaceIDs: [], isBuiltin: false, scopeType: 'workspace', scopeWorkspaceIDs: [SPACE] },
      { managedByWorkspaceIDs: [], isBuiltin: false, scopeType: 'global', scopeWorkspaceIDs: [] },
    ];
    const counts = { personal: 0, builtin: 0, share: 0 };
    for (const item of list) {
      counts[getSpaceComponentCategory(item, SPACE)] += 1;
    }
    expect(counts.personal + counts.builtin + counts.share).toBe(list.length);
  });
});

describe('canManageSpaceComponent', () => {
  it('allows edit only when the current space is a manager', () => {
    expect(canManageSpaceComponent({ managedByWorkspaceIDs: [SPACE] }, SPACE)).toBe(true);
    expect(canManageSpaceComponent({ managedByWorkspaceIDs: [] }, SPACE)).toBe(false);
    expect(canManageSpaceComponent({ managedByWorkspaceIDs: ['prod'] }, SPACE)).toBe(false);
  });
});
