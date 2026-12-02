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

import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useSpaceStore } from '~/stores/space';

const listWorkspaces = vi.hoisted(() => vi.fn());

vi.mock('~/api/modules/v1/workspace', () => ({
  WorkspaceService: { listWorkspaces },
}));
vi.mock('~/api/modules/v1/cfgswitch', () => ({
  CfgswitchService: { getCfgSwitches: vi.fn() },
}));

describe('空间列表刷新', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    listWorkspaces.mockReset();
  });

  it('既有入口拉取失败时返回空数组，并保留上一次的空间列表', async () => {
    const store = useSpaceStore();
    const existing = [{ id: 'ws', displayName: '初始化空间', state: 'Processing' }];
    listWorkspaces.mockResolvedValueOnce(existing);
    await store.handleGetWorkspaceList();

    listWorkspaces.mockRejectedValueOnce(new Error('network'));
    await expect(store.handleGetWorkspaceList()).resolves.toEqual([]);

    expect(store.list).toEqual(existing);
    expect(store.isLoading).toBe(false);
  });

  it('既有入口首次拉取失败时不抛错，并结束加载', async () => {
    const store = useSpaceStore();
    listWorkspaces.mockRejectedValueOnce(new Error('network'));

    await expect(store.handleGetWorkspaceList()).resolves.toEqual([]);

    expect(store.list).toEqual([]);
    expect(store.isLoading).toBe(false);
  });

  it('显式刷新失败时保留列表，并把错误抛给调用方', async () => {
    const store = useSpaceStore();
    const existing = [{ id: 'ws', displayName: '初始化空间', state: 'Processing' }];
    listWorkspaces.mockResolvedValueOnce(existing);
    await store.refreshWorkspaceList();

    listWorkspaces.mockRejectedValueOnce(new Error('network'));
    await expect(store.refreshWorkspaceList()).rejects.toThrow('network');

    expect(store.list).toEqual(existing);
    expect(store.isLoading).toBe(false);
  });
});
