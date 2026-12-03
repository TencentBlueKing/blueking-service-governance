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

import type { PropType } from 'vue';

import { fireEvent, render, screen, waitFor, within } from '@testing-library/vue';
import { flushPromises } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import PlatformWorkspace from '~/pages/platform/workspace/index.vue';

import { i18nGlobalMocks, I18nTStub } from '../helpers/mock-i18n';

import type { ListPlatWorkspacesRequest } from '~/@types/v1/platmgt';

const listPlatWorkspaces = vi.hoisted(() => vi.fn());

/* eslint-disable vue/one-component-per-file */

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() }),
}));
vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('@blueking/table', async () => {
  const { defineComponent, h } = await import('vue');
  const { TableStub: tableStub, TableColumnStub: tableColumnStub } = await import('../helpers/mock-table');
  return {
    TableColumn: tableColumnStub,
    Table: defineComponent({
      props: {
        data: { type: Array as PropType<TestWorkspace[]>, default: () => [] },
        pagination: { type: Object, required: true },
      },
      emits: ['page-value-change', 'page-limit-change', 'sort-change'],
      setup(props, { emit, slots }) {
        return () =>
          h(
            'section',
            {
              'data-testid': 'workspace-table',
              'data-count': props.pagination.count,
              'data-current': props.pagination.current,
              'data-limit': props.pagination.limit,
              'data-ids': props.data.map(item => item.id).join(','),
            },
            [
              h(tableStub, { data: props.data }, slots),
              h(
                'button',
                {
                  disabled: props.pagination.current * props.pagination.limit >= props.pagination.count,
                  onClick: () => emit('page-value-change', props.pagination.current + 1),
                },
                '下一页',
              ),
              h('button', { onClick: () => emit('page-value-change', 11) }, '第11页'),
              h('button', { onClick: () => emit('page-value-change', 1000) }, '第1000页'),
              h('button', { onClick: () => emit('page-limit-change', 20) }, '每页20条'),
              h('button', { onClick: () => emit('sort-change', { field: 'updatedAt', order: 'asc' }) }, '更新时间升序'),
            ],
          );
      },
    }),
  };
});
vi.mock('~/stores/frontend-features', () => ({
  useFrontendFeaturesStore: () => ({ enableMultiTenantMode: false }),
}));
vi.mock('~/api/modules/v1', () => ({
  PlatmgtService: { listPlatWorkspaces },
}));
vi.mock('bkui-vue', async importOriginal => {
  const actual = await importOriginal<Record<string, unknown>>();
  const { defineComponent, h, inject, provide } = await import('vue');
  return {
    ...actual,
    SearchSelect: {
      emits: ['update:modelValue'],
      template: `<input aria-label="搜索空间" @input="$emit('update:modelValue',
        [{ id: 'id', values: [{ id: $event.target.value }] }])" />`,
    },
    Radio: {
      Group: defineComponent({
        props: { modelValue: { type: String, default: '' } },
        emits: ['change'],
        setup(_props, { emit, slots }) {
          provide('workspace-state-change', (value: string) => emit('change', value));
          return () => h('div', slots.default?.());
        },
      }),
      Button: defineComponent({
        props: { label: { type: String, default: '' } },
        setup(props, { slots }) {
          const change = inject<(value: string) => void>('workspace-state-change');
          return () => h('button', { onClick: () => change?.(props.label) }, slots.default?.());
        },
      }),
    },
  };
});

interface TestWorkspace {
  appCount: string;
  displayName: string;
  envCount: string;
  id: string;
  state: WorkspaceState;
  updatedAt: string;
}
type WorkspaceState = 'Disabled' | 'Processing' | 'Ready';

function expectPagination(count: number, current = 1, limit = 10) {
  const table = screen.getByTestId('workspace-table');
  expect(table).toHaveAttribute('data-count', String(count));
  expect(table).toHaveAttribute('data-current', String(current));
  expect(table).toHaveAttribute('data-limit', String(limit));
  expect(within(table).queryAllByTestId('table-row').length).toBeLessThanOrEqual(limit);
}

function mockWorkspaceLists(ready: TestWorkspace[], processing: TestWorkspace[], disabled: TestWorkspace[] = []) {
  const all = [...ready, ...processing, ...disabled];
  const respond = async (params: ListPlatWorkspacesRequest) => {
    expect([5, 10, 20, 50, 100]).toContain(params.pageSize);
    expect(params.state === undefined || ['Ready', 'Processing', 'Disabled'].includes(params.state)).toBe(true);
    const filtered = all.filter(item => !params.keyword || `${item.id} ${item.displayName}`.includes(params.keyword));
    const results = filtered
      .filter(item => !params.state || item.state === params.state)
      .sort((a, b) => {
        const difference = Date.parse(a.updatedAt) - Date.parse(b.updatedAt);
        return (params.sortOrder === 'asc' ? difference : -difference) || a.id.localeCompare(b.id);
      });
    const pageSize = params.pageSize || 10;
    const offset = ((params.page || 1) - 1) * pageSize;
    return {
      count: String(results.length),
      results: results.slice(offset, offset + pageSize),
      statistics: {
        totalCount: String(filtered.length),
        readyCount: String(filtered.filter(item => item.state === 'Ready').length),
        processingCount: String(filtered.filter(item => item.state === 'Processing').length),
        disabledCount: String(filtered.filter(item => item.state === 'Disabled').length),
      },
    };
  };
  listPlatWorkspaces.mockImplementation(respond);
  return respond;
}

function renderWorkspace() {
  return render(PlatformWorkspace, {
    global: {
      directives: { bkloading: {}, 'bk-tooltips': {} },
      mocks: i18nGlobalMocks,
      components: { 'i18n-t': I18nTStub },
    },
  });
}

function workspaces(state: WorkspaceState, count: number): TestWorkspace[] {
  const labels = { Ready: '就绪空间', Processing: '初始化空间', Disabled: '停用空间' };
  return Array.from({ length: count }, (_, index) => ({
    id: `ws-${state.toLowerCase()}-${index}`,
    displayName: `${labels[state]}${index}`,
    state,
    updatedAt: new Date(Date.UTC(2026, 0, 1) - index * 1000).toISOString(),
    appCount: '0',
    envCount: '0',
  }));
}

beforeEach(() => {
  listPlatWorkspaces.mockReset();
});

describe('平台管理空间列表初始化中', () => {
  it('没有初始化空间时，10000 Ready 的首屏与第1000页都只请求当前10条', async () => {
    mockWorkspaceLists(workspaces('Ready', 10000), []);
    renderWorkspace();

    await screen.findByText('就绪空间0');
    expectPagination(10000);
    expect(listPlatWorkspaces).toHaveBeenCalledTimes(1);
    expect(listPlatWorkspaces).toHaveBeenLastCalledWith(
      expect.objectContaining({ state: 'Ready', page: 1, pageSize: 10 }),
    );

    listPlatWorkspaces.mockClear();
    await fireEvent.click(screen.getByRole('button', { name: '第1000页' }));
    await screen.findByText('就绪空间9999');
    expectPagination(10000, 1000);
    expect(screen.getAllByTestId('table-row')).toHaveLength(10);
    expect(listPlatWorkspaces).toHaveBeenCalledTimes(1);
    expect(listPlatWorkspaces).toHaveBeenLastCalledWith(
      expect.objectContaining({ state: 'Ready', page: 1000, pageSize: 10 }),
    );
  });

  it('更新导致重复补页时，继续取足唯一空间，当前页保持10个不同ID', async () => {
    const ready = workspaces('Ready', 250);
    const processing = workspaces('Processing', 1);
    processing[0].updatedAt = '2020-01-01T00:00:00Z';
    const respond = mockWorkspaceLists(ready, processing);
    listPlatWorkspaces.mockImplementation(async (params: ListPlatWorkspacesRequest) => {
      const res = await respond(params);
      if (params.state === 'Ready' && params.pageSize === 100) {
        // 更新时间变动导致 offset 漂移：第二批与首批重叠，第三批才补足所需唯一项。
        if (params.page === 2) return { ...res, results: ready.slice(0, 100) };
        if (params.page === 3) return { ...res, results: ready.slice(100, 200) };
      }
      return res;
    });
    renderWorkspace();
    await screen.findByText('就绪空间0');

    await fireEvent.click(screen.getByRole('button', { name: '第11页' }));
    await waitFor(() => expectPagination(251, 11));
    await flushPromises();
    const ids = screen.getByTestId('workspace-table').getAttribute('data-ids')?.split(',') || [];
    expect(ids).toEqual(ready.slice(100, 110).map(item => item.id));
    expect(new Set(ids).size).toBe(10);
    expect(screen.getAllByTestId('table-row')).toHaveLength(10);
    expect(listPlatWorkspaces).toHaveBeenCalledWith(
      expect.objectContaining({ state: 'Ready', page: 3, pageSize: 100 }),
    );
  });

  it('同一空间从初始化转Ready时只显示Ready记录，分页与首响应统计一致', async () => {
    const ready = workspaces('Ready', 3);
    const processing = workspaces('Processing', 2);
    processing[0] = { ...processing[0], id: ready[0].id, displayName: '过期初始化记录' };
    const respond = mockWorkspaceLists(ready, processing);
    listPlatWorkspaces.mockImplementation(async (params: ListPlatWorkspacesRequest) => ({
      ...(await respond(params)),
      statistics: { totalCount: '4', readyCount: '3', processingCount: '1', disabledCount: '0' },
    }));
    renderWorkspace();

    await screen.findByText('就绪空间0');
    expect(screen.queryByText('过期初始化记录')).not.toBeInTheDocument();
    expect(screen.getAllByTestId('table-row')).toHaveLength(4);
    expectPagination(4);
    expect(screen.getByRole('button', { name: /启用中/ })).toHaveTextContent('4');
    const ids = screen.getByTestId('workspace-table').getAttribute('data-ids')?.split(',') || [];
    expect(new Set(ids).size).toBe(4);
  });

  it('11 个初始化空间统一分页，第二页展示最后一个且总数为 11', async () => {
    mockWorkspaceLists([], workspaces('Processing', 11));
    renderWorkspace();

    expect(await screen.findByText('初始化空间0')).toBeInTheDocument();
    expect(screen.getAllByTestId('table-row')).toHaveLength(10);
    expect(screen.queryByText('初始化空间10')).not.toBeInTheDocument();
    expectPagination(11);
    expect(listPlatWorkspaces).toHaveBeenCalledWith(
      expect.objectContaining({ state: 'Processing', page: 1, pageSize: 100 }),
    );

    await fireEvent.click(screen.getByRole('button', { name: '下一页' }));
    expect(await screen.findByText('初始化空间10')).toBeInTheDocument();
    expect(screen.getAllByTestId('table-row')).toHaveLength(1);
    expectPagination(11, 2);
    expect(screen.getByRole('button', { name: '下一页' })).toBeDisabled();
  });

  it('10 Ready 与 1 Processing 合并成 11 条，翻页没有空页或超长页', async () => {
    mockWorkspaceLists(workspaces('Ready', 10), workspaces('Processing', 1));
    renderWorkspace();

    expect(await screen.findByText('初始化空间0')).toBeInTheDocument();
    expect(screen.getAllByTestId('table-row')).toHaveLength(10);
    expectPagination(11);
    expect(screen.getByRole('button', { name: /启用中/ })).toHaveTextContent('11');

    await fireEvent.click(screen.getByRole('button', { name: '下一页' }));
    expect(await screen.findByText('就绪空间9')).toBeInTheDocument();
    expect(screen.getAllByTestId('table-row')).toHaveLength(1);
    expectPagination(11, 2);
  });

  it('两种状态按更新时间全局排序，同一时间按空间 ID 升序', async () => {
    const ready = workspaces('Ready', 2);
    const processing = workspaces('Processing', 2);
    ready[0].updatedAt = '2026-01-04T00:00:00Z';
    ready[1].updatedAt = '2026-01-02T00:00:00Z';
    processing[0].updatedAt = '2026-01-03T00:00:00Z';
    processing[1].updatedAt = ready[0].updatedAt;
    mockWorkspaceLists(ready, processing);
    renderWorkspace();

    await screen.findByText('初始化空间1');
    expect(screen.getAllByTestId('table-row').map(row => row.textContent)).toEqual([
      expect.stringContaining('初始化空间1'),
      expect.stringContaining('就绪空间0'),
      expect.stringContaining('初始化空间0'),
      expect.stringContaining('就绪空间1'),
    ]);
    expectPagination(4);

    await fireEvent.click(screen.getByRole('button', { name: '更新时间升序' }));
    await waitFor(() => expect(screen.getAllByTestId('table-row')[0]).toHaveTextContent('就绪空间1'));
    expect(screen.getAllByTestId('table-row').map(row => row.textContent)).toEqual([
      expect.stringContaining('就绪空间1'),
      expect.stringContaining('初始化空间0'),
      expect.stringContaining('初始化空间1'),
      expect.stringContaining('就绪空间0'),
    ]);
    expect(listPlatWorkspaces).toHaveBeenCalledWith(
      expect.objectContaining({ state: 'Ready', sortBy: 'updatedAt', sortOrder: 'asc', page: 1 }),
    );
  });

  it('101 个初始化空间跳到第 11 页时补取第二个合法请求页', async () => {
    mockWorkspaceLists([], workspaces('Processing', 101));
    renderWorkspace();
    expect(await screen.findByText('初始化空间0')).toBeInTheDocument();
    expectPagination(101);
    expect(listPlatWorkspaces).not.toHaveBeenCalledWith(expect.objectContaining({ state: 'Processing', page: 2 }));

    await fireEvent.click(screen.getByRole('button', { name: '第11页' }));
    expect(await screen.findByText('初始化空间100')).toBeInTheDocument();
    expect(screen.getAllByTestId('table-row')).toHaveLength(1);
    expectPagination(101, 11);
    expect(listPlatWorkspaces).toHaveBeenCalledWith(
      expect.objectContaining({ state: 'Processing', page: 2, pageSize: 100 }),
    );
  });

  it('搜索、切 Tab 和每页条数变更重置当前页并保留服务端单状态请求', async () => {
    mockWorkspaceLists(workspaces('Ready', 21), workspaces('Processing', 1), workspaces('Disabled', 11));
    renderWorkspace();
    await screen.findByText('初始化空间0');

    await fireEvent.click(screen.getByRole('button', { name: '下一页' }));
    await waitFor(() => expectPagination(22, 2));
    await fireEvent.click(screen.getByRole('button', { name: '更新时间升序' }));
    await waitFor(() => expectPagination(22));
    await waitFor(() => expect(screen.getAllByTestId('table-row')[0]).toHaveTextContent('就绪空间20'));

    await fireEvent.click(screen.getByRole('button', { name: '每页20条' }));
    await waitFor(() => expectPagination(22, 1, 20));
    await waitFor(() => expect(screen.getAllByTestId('table-row')).toHaveLength(20));
    await fireEvent.click(screen.getByRole('button', { name: '下一页' }));
    await waitFor(() => expectPagination(22, 2, 20));
    listPlatWorkspaces.mockClear();
    await fireEvent.update(screen.getByRole('textbox', { name: '搜索空间' }), 'ws-ready-20');
    await waitFor(() => expectPagination(1, 1, 20));
    expect(screen.getAllByTestId('table-row')).toHaveLength(1);
    expect(listPlatWorkspaces).toHaveBeenCalledTimes(1);
    expect(listPlatWorkspaces).toHaveBeenLastCalledWith(
      expect.objectContaining({ state: 'Ready', keyword: 'ws-ready-20', page: 1, pageSize: 20 }),
    );

    await fireEvent.update(screen.getByRole('textbox', { name: '搜索空间' }), '');
    await waitFor(() => expectPagination(22, 1, 20));
    await fireEvent.click(screen.getByRole('button', { name: '下一页' }));
    await waitFor(() => expectPagination(22, 2, 20));
    listPlatWorkspaces.mockClear();
    await fireEvent.click(screen.getByRole('button', { name: /已停用/ }));
    await waitFor(() => expectPagination(11, 1, 20));
    expect(listPlatWorkspaces).toHaveBeenCalledTimes(1);
    expect(listPlatWorkspaces).toHaveBeenLastCalledWith(
      expect.objectContaining({ state: 'Disabled', page: 1, pageSize: 20 }),
    );

    listPlatWorkspaces.mockClear();
    await fireEvent.click(screen.getByRole('button', { name: /全部/ }));
    await waitFor(() => expectPagination(33, 1, 20));
    expect(listPlatWorkspaces).toHaveBeenCalledTimes(1);
    expect(listPlatWorkspaces).toHaveBeenLastCalledWith(expect.not.objectContaining({ state: expect.anything() }));
  });

  it('初始化空间请求失败显示错误态，刷新后恢复合并列表和正确分页', async () => {
    const respond = mockWorkspaceLists(workspaces('Ready', 1), workspaces('Processing', 1));
    let failProcessing = true;
    listPlatWorkspaces.mockImplementation((params: ListPlatWorkspacesRequest) => {
      if (params.state === 'Processing' && failProcessing) {
        failProcessing = false;
        return Promise.reject(new Error('processing request failed'));
      }
      return respond(params);
    });
    renderWorkspace();

    expect(await screen.findByText('数据获取异常')).toBeInTheDocument();
    expect(screen.queryAllByTestId('table-row')).toHaveLength(0);
    expectPagination(0);
    await fireEvent.click(screen.getByRole('button', { name: '刷新' }));
    expect(await screen.findByText('初始化空间0')).toBeInTheDocument();
    expect(screen.getByText('就绪空间0')).toBeInTheDocument();
    expect(screen.queryByText('数据获取异常')).not.toBeInTheDocument();
    expectPagination(2);
  });

  it('切到已停用后，迟到的启用中请求不会覆盖新 Tab 的列表或分页', async () => {
    const respond = mockWorkspaceLists(workspaces('Ready', 1), workspaces('Processing', 2), workspaces('Disabled', 1));
    let resolveProcessing: (value: Awaited<ReturnType<typeof respond>>) => void = () => undefined;
    const processingResponse = new Promise<Awaited<ReturnType<typeof respond>>>(resolve => {
      resolveProcessing = resolve;
    });
    listPlatWorkspaces.mockImplementation((params: ListPlatWorkspacesRequest) =>
      params.state === 'Processing' ? processingResponse : respond(params),
    );
    renderWorkspace();
    await waitFor(() =>
      expect(listPlatWorkspaces).toHaveBeenCalledWith(expect.objectContaining({ state: 'Processing' })),
    );

    await fireEvent.click(screen.getByRole('button', { name: /已停用/ }));
    expect(await screen.findByText('停用空间0')).toBeInTheDocument();
    expectPagination(1);
    resolveProcessing(await respond({ state: 'Processing', page: 1, pageSize: 100 }));
    await flushPromises();

    expect(screen.getByText('停用空间0')).toBeInTheDocument();
    expect(screen.queryByText('初始化空间0')).not.toBeInTheDocument();
    expect(screen.queryByText('就绪空间0')).not.toBeInTheDocument();
    expectPagination(1);
  });

  it('Ready 首请求迟到时不覆盖已停用 Tab，也不继续发起旧筛选的补充请求', async () => {
    const respond = mockWorkspaceLists(workspaces('Ready', 1), workspaces('Processing', 2), workspaces('Disabled', 1));
    let resolveReady: (value: Awaited<ReturnType<typeof respond>>) => void = () => undefined;
    const readyResponse = new Promise<Awaited<ReturnType<typeof respond>>>(resolve => {
      resolveReady = resolve;
    });
    listPlatWorkspaces.mockImplementation((params: ListPlatWorkspacesRequest) =>
      params.state === 'Ready' ? readyResponse : respond(params),
    );
    renderWorkspace();
    await waitFor(() => expect(listPlatWorkspaces).toHaveBeenCalledWith(expect.objectContaining({ state: 'Ready' })));

    await fireEvent.click(screen.getByRole('button', { name: /已停用/ }));
    await screen.findByText('停用空间0');
    listPlatWorkspaces.mockClear();
    resolveReady(await respond({ state: 'Ready', page: 1, pageSize: 10 }));
    await flushPromises();

    expect(screen.getByText('停用空间0')).toBeInTheDocument();
    expect(screen.queryByText('就绪空间0')).not.toBeInTheDocument();
    expectPagination(1);
    expect(listPlatWorkspaces).not.toHaveBeenCalled();
  });

  it('Ready 追加批次迟到时不覆盖已停用 Tab 的列表和分页', async () => {
    const respond = mockWorkspaceLists(
      workspaces('Ready', 250),
      workspaces('Processing', 1),
      workspaces('Disabled', 1),
    );
    let resolveNextPage: (value: Awaited<ReturnType<typeof respond>>) => void = () => undefined;
    const nextPageResponse = new Promise<Awaited<ReturnType<typeof respond>>>(resolve => {
      resolveNextPage = resolve;
    });
    listPlatWorkspaces.mockImplementation((params: ListPlatWorkspacesRequest) =>
      params.state === 'Ready' && params.page === 2 && params.pageSize === 100 ? nextPageResponse : respond(params),
    );
    renderWorkspace();
    await screen.findByText('就绪空间0');
    await fireEvent.click(screen.getByRole('button', { name: '第11页' }));
    await waitFor(() =>
      expect(listPlatWorkspaces).toHaveBeenCalledWith(
        expect.objectContaining({ state: 'Ready', page: 2, pageSize: 100 }),
      ),
    );

    await fireEvent.click(screen.getByRole('button', { name: /已停用/ }));
    await screen.findByText('停用空间0');
    resolveNextPage(await respond({ state: 'Ready', page: 2, pageSize: 100 }));
    await flushPromises();

    expect(screen.getByText('停用空间0')).toBeInTheDocument();
    expect(screen.queryByText('就绪空间0')).not.toBeInTheDocument();
    expect(screen.queryByText('初始化空间0')).not.toBeInTheDocument();
    expectPagination(1);
  });
});
