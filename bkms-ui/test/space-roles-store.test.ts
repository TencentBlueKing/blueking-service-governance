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
import { nextTick } from 'vue';

import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useAppDetail } from '~/stores/app-detail';
import { useSpaceStore } from '~/stores/space';
import { useSpaceRolesStore } from '~/stores/space-roles';

const mocks = vi.hoisted(() => ({ listWorkspaceRoles: vi.fn() }));

vi.mock('~/api/modules/v1/workspace', () => ({
  WorkspaceService: { listWorkspaceRoles: mocks.listWorkspaceRoles },
}));

describe('space roles store', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    mocks.listWorkspaceRoles.mockReset();
    mocks.listWorkspaceRoles.mockResolvedValue({ data: [], permissions: [] });
  });

  it('switching space refetches roles even when appDetail still belongs to the previous space', async () => {
    const spaceStore = useSpaceStore();
    const appDetailStore = useAppDetail();
    spaceStore.currentSpace = 'ws-a';
    appDetailStore.$patch({ appDetail: { workspaceID: 'ws-a' } });

    useSpaceRolesStore();
    await nextTick();
    expect(mocks.listWorkspaceRoles).toHaveBeenCalledWith({ workspaceID: 'ws-a' }, { needRes: true });

    spaceStore.currentSpace = 'ws-b';
    await nextTick();
    expect(mocks.listWorkspaceRoles.mock.lastCall?.[0]).toEqual({ workspaceID: 'ws-b' });
  });

  it('keeps loaded roles when a same-space refresh fails', async () => {
    const spaceStore = useSpaceStore();
    spaceStore.currentSpace = 'ws-a';
    mocks.listWorkspaceRoles.mockResolvedValue({
      data: [{ builtin: false, id: 'role-1', name: '角色 1', roleCode: 'role-1' }],
      permissions: ['env.deploy'],
    });
    const store = useSpaceRolesStore();
    await store.fetchRolesList('ws-a');
    expect(store.roles).toHaveLength(1);
    expect(store.hasLoaded).toBe(true);

    mocks.listWorkspaceRoles.mockRejectedValueOnce(new Error('refresh failed'));
    await store.fetchRolesList('ws-a');
    expect(store.roles).toHaveLength(1);
    expect(store.permissions).toEqual(['env.deploy']);
    expect(store.hasLoaded).toBe(true);
    expect(store.error).toBe(false);
  });
});
