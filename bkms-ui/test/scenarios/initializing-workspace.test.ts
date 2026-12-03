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

import { fireEvent, render, screen, waitFor } from '@testing-library/vue';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { i18n } from '~/modules/i18n';
import Home from '~/pages/home/home.vue';
import SpaceList from '~/pages/home/space-list.vue';
import { useProcessingWorkspacePoll } from '~/pages/home/use-processing-workspace-poll';

import { i18nGlobalMocks, I18nTStub } from '../helpers/mock-i18n';

import type { WorkspaceInfoOutputObj } from '~/@types/v1/workspace';

const holder = vi.hoisted(() => ({
  mocks: {
    listWorkspacesOverview: vi.fn(),
    getUserStatistics: vi.fn(),
    handleGetWorkspaceList: vi.fn(),
    refreshWorkspaceList: vi.fn(),
    updateCurrentSpace: vi.fn(),
    push: vi.fn(),
    message: vi.fn(),
    onReady: vi.fn(),
  },
  spaceStore: null as null | {
    handleChangeStatusTab: (type: string) => void;
    handleGetWorkspaceList: ReturnType<typeof vi.fn>;
    list: WorkspaceInfoOutputObj[];
    refreshWorkspaceList: ReturnType<typeof vi.fn>;
    spaceState: { Disabled: string; Processing: string; Ready: string };
    statusTab: string;
    updateCurrentSpace: ReturnType<typeof vi.fn>;
  },
}));

vi.mock('~/stores/space', async () => {
  const { reactive } = await import('vue');
  const spaceStore = reactive({
    list: [] as WorkspaceInfoOutputObj[],
    statusTab: '',
    spaceState: {
      Disabled: 'Disabled',
      Processing: 'Processing',
      Ready: 'Ready',
    },
    handleChangeStatusTab(type: string) {
      spaceStore.statusTab = type;
    },
    handleGetWorkspaceList: holder.mocks.handleGetWorkspaceList,
    refreshWorkspaceList: holder.mocks.refreshWorkspaceList,
    updateCurrentSpace: holder.mocks.updateCurrentSpace,
  });
  holder.spaceStore = spaceStore;
  return { useSpaceStore: () => spaceStore };
});
vi.mock('~/stores/user', () => ({ useUserStore: () => ({ userInfo: {} }) }));
vi.mock('~/stores/app-detail', () => ({ useAppDetail: () => ({ setNavigationApp: vi.fn() }) }));
vi.mock('~/stores/frontend-features', () => ({
  useFrontendFeaturesStore: () => ({ enableMultiTenantMode: false }),
}));
vi.mock('~/api/modules/v1', () => ({
  WorkspaceService: {
    listWorkspacesOverview: holder.mocks.listWorkspacesOverview,
    getUserStatistics: holder.mocks.getUserStatistics,
    setWorkspaceState: vi.fn(),
  },
}));
vi.mock('vue-router', () => ({
  useRouter: () => ({ push: holder.mocks.push }),
}));
vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('@blueking/table', async () => (await import('../helpers/mock-table')).tableMockFactory());
vi.mock('bkui-vue', async importOriginal => {
  const actual = await importOriginal<Record<string, unknown>>();
  return {
    ...actual,
    Message: holder.mocks.message,
    Switcher: { template: '<button role="switch" />' },
    PopConfirm: { template: '<div><slot /></div>' },
    SearchSelect: { template: '<div />' },
  };
});

const olderProcessing: WorkspaceInfoOutputObj = {
  id: 'ws-old',
  displayName: '较早初始化',
  state: 'Processing',
  createdAt: '2026-01-01T00:00:00.000Z',
  description: '较早',
};
const newerProcessing: WorkspaceInfoOutputObj = {
  id: 'ws-new',
  displayName: '较新初始化',
  state: 'Processing',
  createdAt: '2026-06-01T00:00:00.000Z',
  description: '较新',
};
const readySpace: WorkspaceInfoOutputObj = {
  id: 'ws-ready',
  displayName: '就绪空间',
  state: 'Ready',
  description: '就绪',
};
const disabledSpace: WorkspaceInfoOutputObj = {
  id: 'ws-off',
  displayName: '停用空间',
  state: 'Disabled',
  description: '停用',
};

function spaceStore() {
  if (!holder.spaceStore) throw new Error('space store mock is not ready');
  return holder.spaceStore;
}

function textIndex(text: string) {
  return document.body.textContent?.indexOf(text) ?? -1;
}

beforeEach(() => {
  spaceStore().list = [];
  spaceStore().statusTab = '';
  holder.mocks.listWorkspacesOverview.mockResolvedValue([]);
  holder.mocks.getUserStatistics.mockResolvedValue({
    appCount: '0',
    envCount: '0',
    workspaceCount: '0',
    workspaceStatistics: [],
  });
  holder.mocks.refreshWorkspaceList.mockImplementation(async () => spaceStore().list);
  holder.mocks.handleGetWorkspaceList.mockImplementation(() => holder.mocks.refreshWorkspaceList().catch(() => []));
  holder.mocks.onReady.mockResolvedValue(undefined);
});

afterEach(() => {
  vi.clearAllMocks();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe('初始化中的空间', () => {
  it('首页把初始化中的空间排在最前，且不能进入', async () => {
    spaceStore().list = [olderProcessing, newerProcessing];
    holder.mocks.listWorkspacesOverview.mockResolvedValue([
      { id: readySpace.id, displayName: readySpace.displayName, state: 'Ready', apps: [] },
    ]);

    render(Home, {
      global: {
        components: { 'i18n-t': I18nTStub },
        directives: { 'bk-tooltips': {} },
        mocks: i18nGlobalMocks,
        stubs: { EmptyHome: true, Skeleton: { template: '<div><slot /></div>' }, TeamSpace: true },
      },
    });

    expect(await screen.findByText('较新初始化')).toBeInTheDocument();
    expect(await screen.findByText('就绪空间')).toBeInTheDocument();
    expect(textIndex('较新初始化')).toBeLessThan(textIndex('较早初始化'));
    expect(textIndex('较早初始化')).toBeLessThan(textIndex('就绪空间'));
    expect(screen.getAllByText('初始化中')).toHaveLength(2);
    expect(screen.getAllByText('空间还在初始化')).toHaveLength(2);
    expect(screen.getAllByText('完成后即可进入')).toHaveLength(2);
    expect(screen.getByText('启用空间（2）')).toBeInTheDocument();

    const enterButtons = screen.getAllByRole('button', { name: /进入空间/ });
    expect(enterButtons).toHaveLength(3);
    expect(enterButtons[0]).toBeDisabled();
    expect(enterButtons[1]).toBeDisabled();
    expect(enterButtons[2]).toBeEnabled();

    await fireEvent.click(screen.getByText('较新初始化'));
    expect(holder.mocks.push).not.toHaveBeenCalled();
    expect(holder.mocks.updateCurrentSpace).not.toHaveBeenCalled();
  });

  it('同一个空间只展示一张卡片', async () => {
    spaceStore().list = [newerProcessing];
    holder.mocks.listWorkspacesOverview.mockResolvedValue([
      { id: newerProcessing.id, displayName: newerProcessing.displayName, state: 'Processing', apps: [] },
      { id: readySpace.id, displayName: readySpace.displayName, state: 'Ready', apps: [] },
    ]);

    render(Home, {
      global: {
        components: { 'i18n-t': I18nTStub },
        directives: { 'bk-tooltips': {} },
        mocks: i18nGlobalMocks,
        stubs: { EmptyHome: true, Skeleton: { template: '<div><slot /></div>' }, TeamSpace: true },
      },
    });

    expect(await screen.findByText('较新初始化')).toBeInTheDocument();
    expect(await screen.findByText('就绪空间')).toBeInTheDocument();
    expect(screen.getAllByText('较新初始化')).toHaveLength(1);
  });

  it('初始化完成且概览未返回时，卡片仍然保留', async () => {
    vi.useFakeTimers();
    spaceStore().list = [newerProcessing];
    let listCalls = 0;
    holder.mocks.refreshWorkspaceList.mockImplementation(async () => {
      listCalls += 1;
      if (listCalls > 1) spaceStore().list = [{ ...newerProcessing, state: 'Ready' }];
      return spaceStore().list;
    });
    let releaseOverview: (value: unknown) => void = () => {};
    let overviewCalls = 0;
    holder.mocks.listWorkspacesOverview.mockImplementation(
      () =>
        new Promise(resolve => {
          overviewCalls += 1;
          if (overviewCalls === 1) {
            resolve([]);
            return;
          }
          releaseOverview = resolve;
        }),
    );

    render(Home, {
      global: {
        components: { 'i18n-t': I18nTStub },
        directives: { 'bk-tooltips': {} },
        mocks: i18nGlobalMocks,
        stubs: { EmptyHome: true, Skeleton: { template: '<div><slot /></div>' }, TeamSpace: true },
      },
    });

    expect(await screen.findByText('较新初始化')).toBeInTheDocument();

    await vi.advanceTimersByTimeAsync(5000);

    expect(screen.getByText('较新初始化')).toBeInTheDocument();
    expect(screen.queryByText('初始化中')).not.toBeInTheDocument();

    releaseOverview([{ id: newerProcessing.id, displayName: newerProcessing.displayName, state: 'Ready', apps: [] }]);
    await vi.advanceTimersByTimeAsync(0);
    expect(screen.getAllByText('较新初始化')).toHaveLength(1);
  });

  it('概览始终未带回时，初始化完成的卡片仍然保留', async () => {
    vi.useFakeTimers();
    spaceStore().list = [newerProcessing];
    let listCalls = 0;
    holder.mocks.refreshWorkspaceList.mockImplementation(async () => {
      listCalls += 1;
      if (listCalls > 1) spaceStore().list = [{ ...newerProcessing, state: 'Ready' }];
      return spaceStore().list;
    });
    holder.mocks.listWorkspacesOverview.mockResolvedValue([]);

    render(Home, {
      global: {
        components: { 'i18n-t': I18nTStub },
        directives: { 'bk-tooltips': {} },
        mocks: i18nGlobalMocks,
        stubs: { EmptyHome: true, Skeleton: { template: '<div><slot /></div>' }, TeamSpace: true },
      },
    });

    expect(await screen.findByText('较新初始化')).toBeInTheDocument();
    await vi.advanceTimersByTimeAsync(5000);

    expect(screen.getByText('较新初始化')).toBeInTheDocument();
    expect(screen.queryByText('初始化中')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: /进入空间/ })).toBeEnabled();
  });

  it('启用中页签包含初始化中的空间，状态为初始化中且没有开关', async () => {
    spaceStore().list = [disabledSpace, readySpace, olderProcessing, newerProcessing];

    render(SpaceList, {
      global: {
        components: { 'i18n-t': I18nTStub },
        directives: { 'bk-tooltips': {} },
        mocks: i18nGlobalMocks,
        stubs: { TeamSpace: true, Skeleton: { template: '<div><slot /></div>' } },
      },
    });

    expect(await screen.findByText('较早初始化')).toBeInTheDocument();
    expect(screen.queryByText('停用空间')).not.toBeInTheDocument();

    const rows = screen.getAllByTestId('table-row');
    expect(rows.map(row => row.textContent)).toEqual([
      expect.stringContaining('较早初始化'),
      expect.stringContaining('较新初始化'),
      expect.stringContaining('就绪空间'),
    ]);
    expect(rows[0]).toHaveTextContent('初始化中');
    expect(rows[1]).toHaveTextContent('初始化中');
    expect(rows[0].querySelector('[role="switch"]')).toBeNull();
    expect(rows[1].querySelector('[role="switch"]')).toBeNull();
    expect(rows[2].querySelector('[role="switch"]')).not.toBeNull();
    expect(rows[2]).toHaveTextContent('启用中');
  });

  it('空间列表首次请求失败展示错误态，重试成功后展示空间', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {});
    holder.mocks.refreshWorkspaceList.mockRejectedValueOnce(new Error('network'));

    render(SpaceList, {
      global: {
        components: { 'i18n-t': I18nTStub },
        directives: { 'bk-tooltips': {} },
        mocks: i18nGlobalMocks,
        stubs: {
          TeamSpace: true,
          Skeleton: { template: '<div><slot /></div>' },
          TableException: {
            props: ['type'],
            emits: ['refresh'],
            template:
              '<div data-testid="workspace-list-error">{{ type }}<button @click="$emit(\'refresh\')">重试空间列表</button></div>',
          },
        },
      },
    });

    await waitFor(() => expect(screen.getByTestId('workspace-list-error')).toHaveTextContent('error'));
    expect(holder.mocks.handleGetWorkspaceList).not.toHaveBeenCalled();

    holder.mocks.refreshWorkspaceList.mockImplementation(async () => {
      spaceStore().list = [readySpace];
      return spaceStore().list;
    });
    await fireEvent.click(screen.getByRole('button', { name: '重试空间列表' }));

    expect(await screen.findByText('就绪空间')).toBeInTheDocument();
    expect(screen.queryByTestId('workspace-list-error')).not.toBeInTheDocument();
  });

  it('初始化完成后提示可以开始使用并停止刷新', async () => {
    vi.useFakeTimers();
    vi.spyOn(i18n.global, 't').mockImplementation((key, values) => {
      if (typeof key === 'string' && Array.isArray(values)) return key.replace('{0}', String(values[0]));
      return typeof key === 'string' ? key : '';
    });
    spaceStore().list = [newerProcessing];
    holder.mocks.refreshWorkspaceList.mockImplementation(async () => {
      spaceStore().list = [{ ...newerProcessing, state: 'Ready' }];
      return spaceStore().list;
    });

    render({
      setup() {
        useProcessingWorkspacePoll({
          reload: () => spaceStore().refreshWorkspaceList(),
          onReady: holder.mocks.onReady,
        });
        return () => null;
      },
    });

    await vi.advanceTimersByTimeAsync(5000);

    expect(holder.mocks.refreshWorkspaceList).toHaveBeenCalledTimes(1);
    expect(holder.mocks.message).toHaveBeenCalledWith(
      expect.objectContaining({
        theme: 'success',
        message: '较新初始化 已完成初始化，可以开始使用',
      }),
    );
    expect(holder.mocks.onReady).toHaveBeenCalledWith(['ws-new']);

    await vi.advanceTimersByTimeAsync(5000);
    expect(holder.mocks.refreshWorkspaceList).toHaveBeenCalledTimes(1);
  });

  it('轮询拉取失败时保留列表并继续下一轮', async () => {
    vi.useFakeTimers();
    vi.spyOn(i18n.global, 't').mockImplementation((key, values) => {
      if (typeof key === 'string' && Array.isArray(values)) return key.replace('{0}', String(values[0]));
      return typeof key === 'string' ? key : '';
    });
    spaceStore().list = [newerProcessing];
    holder.mocks.refreshWorkspaceList.mockRejectedValueOnce(new Error('network')).mockImplementation(async () => {
      spaceStore().list = [{ ...newerProcessing, state: 'Ready' }];
      return spaceStore().list;
    });

    render({
      setup() {
        useProcessingWorkspacePoll({
          reload: () => spaceStore().refreshWorkspaceList(),
          onReady: holder.mocks.onReady,
        });
        return () => null;
      },
    });

    await vi.advanceTimersByTimeAsync(5000);
    expect(holder.mocks.refreshWorkspaceList).toHaveBeenCalledTimes(1);
    expect(spaceStore().list[0]?.state).toBe('Processing');
    expect(holder.mocks.message).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(5000);
    expect(holder.mocks.refreshWorkspaceList).toHaveBeenCalledTimes(2);
    expect(holder.mocks.message).toHaveBeenCalledWith(
      expect.objectContaining({
        theme: 'success',
        message: '较新初始化 已完成初始化，可以开始使用',
      }),
    );
    expect(holder.mocks.onReady).toHaveBeenCalledWith(['ws-new']);
  });

  it('离开页面后，进行中的刷新不会再预约下一次轮询', async () => {
    vi.useFakeTimers();
    spaceStore().list = [newerProcessing];
    let releaseReload: (value: unknown) => void = () => {};
    holder.mocks.refreshWorkspaceList.mockImplementation(
      () =>
        new Promise(resolve => {
          releaseReload = resolve;
        }),
    );

    const view = render({
      setup() {
        useProcessingWorkspacePoll({
          reload: () => spaceStore().refreshWorkspaceList(),
        });
        return () => null;
      },
    });

    await vi.advanceTimersByTimeAsync(5000);
    expect(holder.mocks.refreshWorkspaceList).toHaveBeenCalledTimes(1);

    view.unmount();
    releaseReload(spaceStore().list);
    await vi.advanceTimersByTimeAsync(5000);
    expect(holder.mocks.refreshWorkspaceList).toHaveBeenCalledTimes(1);
  });
});
