/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License; you may not use this file except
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

/**
 * 场景级测试：实例列表（热更新列 / WeTerm 入口 / 监控选择快照）。
 *
 * 路径清单（V = 9，判定节点 8 + 1）：
 *   1 热更新成功记录：状态文案「已更新」+ 详情四字段 + 结果「成功」
 *   2 热更新失败记录：状态文案「更新失败」+ 结果「失败」+ 失败原因
 *   3 无热更新记录：单元格占位符 --
 *   4 热更新详情字段缺省：四项均回落 --
 *   5 未知热更新状态：原样展示且不渲染状态点
 *   6 运行中实例点击 WeTERM：向上抛出 weterm 行操作
 *   7 非运行中实例点击 WeTERM：不抛出行操作
 *   8 实例总数不变但集合替换：重新通知父组件 data-loaded
 *
 * 数据由父组件通过 data 传入（外部数据模式），不连接 API / SSE；仅隔离表格与 UI 组件契约，
 * 不渲染真实 Popover / Dropdown 内部实现。
 */
import { defineComponent, h } from 'vue';
import type { MaybeRefOrGetter, Ref, VNodeChild } from 'vue';

import { fireEvent, render, screen, within } from '@testing-library/vue';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nTStub } from '../helpers/mock-i18n';

import type { AppInstanceOutputObj } from '~/@types/v1/instance';

/* 场景测试需要多个内联组件桩，非单文件单组件约束范围。 */
/* eslint-disable vue/one-component-per-file */

const devModeState = vi.hoisted(() => ({ isDevModeEnabled: undefined as Ref<boolean> | undefined }));
const tableSettingsCalls = vi.hoisted(() => ({
  options: [] as { defaultChecked: string[]; disabled: string[] }[],
}));

type TableColumnVNode = {
  children?: null | {
    default?: (slot: { row: Record<string, unknown>; rowIndex: number }) => VNodeChild;
  };
  props?: {
    'class-name'?: string;
    className?: string;
    field?: string;
  };
};

/** mock 工厂在组件模块首次导入时才执行，beforeAll 里已提前导入组件，这里必然就绪。 */
function devModeRef(): Ref<boolean> {
  if (!devModeState.isDevModeEnabled) throw new Error('开发模式 mock 尚未初始化');
  return devModeState.isDevModeEnabled;
}

vi.mock('@blueking/table', async () => {
  const { defineComponent, h } = await import('vue');
  const tableColumn = defineComponent({
    name: 'TableColumnStub',
    props: {
      className: { type: String, default: '' },
      field: { type: String, default: '' },
    },
    setup() {
      return () => h('span');
    },
  });
  const table = defineComponent({
    name: 'TableStub',
    props: { data: { type: Array, default: () => [] } },
    setup(props, { expose, slots }) {
      expose({ getVxeTableInstance: () => ({ scrollTo: () => Promise.resolve() }) });
      return () => {
        const columns = (slots.default?.() ?? []).filter(Boolean);
        const rows = props.data as Record<string, unknown>[];
        return h(
          'div',
          { 'data-testid': 'table-stub' },
          rows.map((row, rowIndex) =>
            h(
              'div',
              { key: rowIndex, 'data-testid': 'table-row' },
              columns.map((rawColumn, columnIndex: number) => {
                const column = rawColumn as unknown as TableColumnVNode;
                const className = column.props?.className ?? column.props?.['class-name'];
                const cell =
                  column.children?.default?.({ row, rowIndex }) ?? String(row[column.props?.field ?? ''] ?? '--');
                return h('span', { key: columnIndex, class: className }, [cell]);
              }),
            ),
          ),
        );
      };
    },
  });
  // mock 导出键名保持 Table/TableColumn 不变（被测组件按此名 import）
  return { Table: table, TableColumn: tableColumn };
});

vi.mock('bkui-vue', async () => {
  const { defineComponent, h } = await import('vue');
  const passthrough = (name: string, tag = 'span') =>
    defineComponent({
      name,
      setup(_, { slots }) {
        return () => h(tag, slots.default?.());
      },
    });
  const dropdownMenu = passthrough('DropdownMenu', 'div');
  const dropdownItem = passthrough('DropdownItem', 'div');
  // 下拉菜单项在 content 插槽内，stub 需一并渲染才能断言行操作入口。
  const dropdown = Object.assign(
    defineComponent({
      name: 'DropdownStub',
      setup(_, { slots }) {
        return () => h('div', [slots.default?.(), slots.content?.()]);
      },
    }),
    {
      DropdownMenu: dropdownMenu,
      DropdownItem: dropdownItem,
    },
  );
  const popover = defineComponent({
    name: 'PopoverStub',
    setup(_, { slots }) {
      return () => h('div', { 'data-testid': 'popover' }, [slots.default?.(), slots.content?.()]);
    },
  });
  return {
    Button: passthrough('Button', 'button'),
    Checkbox: passthrough('Checkbox', 'input'),
    Dropdown: dropdown,
    Popover: popover,
    Tag: passthrough('Tag'),
  };
});

vi.mock('bkui-vue/lib/icon', async () => {
  const { defineComponent, h } = await import('vue');
  const Icon = (name: string) => defineComponent({ name, setup: () => () => h('i') });
  return { AngleDownLine: Icon('AngleDownLine'), Copy: Icon('Copy'), RightShape: Icon('RightShape') };
});

vi.mock('~/common/util', () => ({
  copyText: vi.fn(),
  formatTimeByTimezone: (value: string) => `formatted:${value}`,
}));
vi.mock('~/composables/use-gpa-config-polling', async () => {
  const { ref } = await import('vue');
  return { useGPAConfigPolling: () => ({ enabled: ref(false), status: ref(''), updatePolling: vi.fn() }) };
});
vi.mock('~/composables/use-language', () => ({ useLanguage: () => ({ isEnglish: false }) }));
vi.mock('~/composables/use-resource-spec-display', () => ({
  useResourceSpecDisplay: () => ({ getResourceText: () => '--', getResourceTips: () => '' }),
}));
vi.mock('~/composables/use-table-settings', async () => {
  const { ref, toValue } = await import('vue');
  return {
    useTableSettings: (
      _tableId: string,
      options: { defaultChecked: string[]; disabled: MaybeRefOrGetter<string[]> },
    ) => {
      // 记录调用时刻的基线与不可操作列，避免 getter 被断言时的状态覆盖。
      tableSettingsCalls.options.push({
        defaultChecked: options.defaultChecked,
        disabled: toValue(options.disabled),
      });
      return { settings: ref({ checked: [] }), handleSettingChange: vi.fn() };
    },
  };
});
vi.mock('~/composables/use-env-dev-mode', async () => {
  const { ref } = await import('vue');
  devModeState.isDevModeEnabled = ref(true);
  return {
    useEnvDevMode: () => ({ isDevModeEnabled: devModeState.isDevModeEnabled }),
  };
});
vi.mock('~/pages/application/detail/deploy/instance-list/composables/use-instance-list-watch', async () => {
  const { ref } = await import('vue');
  return {
    useInstanceListWatch: () => ({
      clear: vi.fn(),
      instances: ref([]),
      lastError: ref(null),
      refresh: vi.fn(),
    }),
  };
});
vi.mock('~/stores/app-detail', () => ({ useAppDetail: () => ({ appID: 'app-1' }) }));
vi.mock('~/stores/frontend-features', () => ({ useFrontendFeaturesStore: () => ({ enableWeTerm: true }) }));

const passthroughComponent = (name: string) => ({
  name,
  template: '<span><slot /></span>',
});
vi.mock('~/components/hover-copy.vue', () => ({ default: passthroughComponent('HoverCopy') }));
vi.mock('~/components/middle-ellipsis.vue', () => ({ default: passthroughComponent('MiddleEllipsis') }));
vi.mock('~/components/status-dot-icon.vue', () => ({
  default: {
    name: 'StatusDotIcon',
    props: ['icon'],
    template: '<i data-testid="publish-status-dot" :data-icon="icon" />',
  },
}));
vi.mock('~/components/status-icon.vue', () => ({ default: passthroughComponent('StatusIcon') }));
vi.mock('~/components/table-exception.vue', () => ({ default: passthroughComponent('TableException') }));
vi.mock('~/pages/application/detail/components/auto-scale-tag.vue', () => ({
  default: passthroughComponent('AutoScaleTag'),
}));
vi.mock('~/pages/application/detail/deploy/instance-list/components/instance-group-filter.vue', () => ({
  default: passthroughComponent('InstanceGroupFilter'),
}));
vi.mock('vue-i18n', async () => {
  const { i18nGlobalMocks, i18nMockFactory } = await import('../helpers/mock-i18n');
  const original = await i18nMockFactory();
  return { ...original, useI18n: () => ({ ...original.useI18n(), t: i18nGlobalMocks.$t }) };
});

beforeAll(async () => {
  (window as Window & { i18n?: { t: (value: string) => string } }).i18n = { t: (value: string) => value };
  // 先导入组件，让 vi.mock 工厂在首个用例前执行，后续 beforeEach 可直接操作 ref。
  await import('~/pages/application/detail/deploy/instance-list/components/instance-table.vue');
});

beforeEach(() => {
  devModeRef().value = true;
  tableSettingsCalls.options = [];
});

async function renderTable(data: AppInstanceOutputObj[]) {
  const { default: instanceTable } =
    await import('~/pages/application/detail/deploy/instance-list/components/instance-table.vue');
  return render(instanceTable, {
    props: {
      data,
      envName: 'prod',
      mode: 'single',
      showEnvHeader: false,
    },
    global: {
      mocks: { $t: (value: string) => value },
      components: {
        DetailItem: defineComponent({
          props: { label: { type: String, default: '' } },
          setup(props, { slots }) {
            return () => h('div', [h('span', props.label), slots.default?.()]);
          },
        }),
        'i18n-t': I18nTStub,
      },
      directives: { 'bk-tooltips': () => undefined },
    },
  });
}

describe('多环境实例列表：环境部署状态', () => {
  it.each([
    ['', '未部署'],
    ['uninstalled', '已卸载'],
  ])('后台状态为 %s 时展示 %s 和灰色状态点', async (deployStatus, text) => {
    const { container, rerender } = await renderTable([]);
    await rerender({ deployStatus, mode: 'multiEnv', showEnvHeader: true });
    const header = within(container.querySelector<HTMLElement>('.env-header')!);
    expect(header.getByText(text)).toBeInTheDocument();
    expect(header.queryByText('--')).not.toBeInTheDocument();
    expect(header.getByTestId('publish-status-dot')).toHaveAttribute('data-icon', 'status-unknown');
  });

  it('分批部署展示灰度状态及批次，批次未知时只展示灰度发布中，结束后恢复普通状态', async () => {
    const { container, rerender } = await renderTable([]);
    await rerender({
      deployStatus: 'deploying',
      canaryProgress: { currentBatch: 2, totalBatches: 5 },
      mode: 'multiEnv',
      showEnvHeader: true,
    });
    const header = container.querySelector<HTMLElement>('.env-header')!;
    expect(header).toHaveTextContent('灰度发布中 · 第 2/5 批');
    expect(header).not.toHaveTextContent('部署中');
    await fireEvent.click(header);
    await rerender({ canaryProgress: { currentBatch: 3, totalBatches: 5 } });
    expect(header).toHaveTextContent('灰度发布中 · 第 3/5 批');
    await rerender({ canaryProgress: { currentBatch: null, totalBatches: 5 } });
    expect(header).toHaveTextContent('灰度发布中');
    expect(header).not.toHaveTextContent('批');
    await rerender({ canaryProgress: null, deployStatus: 'deployed' });
    expect(header).toHaveTextContent('已部署');
    expect(header).not.toHaveTextContent('灰度发布中');
  });

  it('空实例列表也展示环境部署状态，状态更新及折叠后仍保留展示', async () => {
    const { container, rerender } = await renderTable([]);
    await rerender({
      deployStatus: 'deploying',
      envDisplayName: '生产环境',
      envType: 'production',
      mode: 'multiEnv',
      showEnvHeader: true,
    });
    const header = container.querySelector<HTMLElement>('.env-header')!;
    expect(header).toHaveTextContent('生产环境');
    expect(header).toHaveTextContent('生产');
    expect(header).toHaveTextContent('部署中');

    await fireEvent.click(header);
    expect(screen.queryByTestId('table-stub')).not.toBeInTheDocument();
    await rerender({ deployStatus: 'deployed' });
    expect(header).toHaveTextContent('已部署');
    expect(header).not.toHaveTextContent('部署中');
    await rerender({ deployStatus: 'failed' });
    expect(header).toHaveTextContent('部署失败');
    await rerender({ deployStatus: 'uninstalled' });
    expect(header).toHaveTextContent('已卸载');
  });

  it('单环境仍不展示环境标题栏及其部署状态', async () => {
    const { container, rerender } = await renderTable([]);
    await rerender({ deployStatus: 'deployed' });
    expect(container.querySelector('.env-header')).toBeNull();
    expect(screen.queryByText('已部署')).not.toBeInTheDocument();
  });
});

describe('实例列表：热更新列', () => {
  it('成功记录展示已更新状态和完整详情字段', async () => {
    await renderTable([
      {
        id: 'pod-success',
        latestPublish: {
          binaryName: 'demo',
          md5: '0123456789abcdef',
          operator: 'admin',
          status: 'success',
          updatedAt: '2026-10-14T10:00:00Z',
        },
      },
    ]);

    expect(screen.getByText('已更新')).toBeInTheDocument();
    expect(screen.getByText('demo')).toBeInTheDocument();
    expect(screen.getByText('01234567')).toBeInTheDocument();
    expect(screen.getByText('admin')).toBeInTheDocument();
    expect(screen.getByText('formatted:2026-10-14T10:00:00Z')).toBeInTheDocument();
    expect(screen.getByText('成功')).toBeInTheDocument();
  });

  it('失败记录展示更新失败状态和失败原因', async () => {
    await renderTable([
      {
        id: 'pod-failed',
        latestPublish: { status: 'failed', message: 'binary mismatch' },
      },
    ]);

    expect(screen.getByText('更新失败')).toBeInTheDocument();
    expect(screen.getByText('失败')).toBeInTheDocument();
    expect(screen.getAllByText('binary mismatch')).toHaveLength(2);
  });

  it('没有热更新记录时展示占位符', async () => {
    await renderTable([{ id: 'pod-empty' }]);

    const publishCell = screen.getByTestId('table-row').querySelector<HTMLElement>('.instance-publish-col');
    expect(publishCell).not.toBeNull();
    expect(publishCell).toHaveTextContent('--');
    expect(screen.queryByText('已更新')).not.toBeInTheDocument();
    expect(screen.queryByText('更新失败')).not.toBeInTheDocument();
  });

  it('详情字段缺省时分别展示占位符', async () => {
    await renderTable([{ id: 'pod-incomplete', latestPublish: { status: 'success' } }]);

    const publishCell = screen.getByTestId('table-row').querySelector<HTMLElement>('.instance-publish-col');
    if (!publishCell) throw new Error('热更新单元格未渲染');
    const details = within(publishCell).getByTestId('popover');
    expect(within(details).getAllByText('--')).toHaveLength(4);
  });

  it('未知热更新状态原样展示且不渲染成功失败状态点', async () => {
    await renderTable([{ id: 'pod-publishing', latestPublish: { status: 'publishing' } }]);

    expect(screen.getAllByText('publishing')).toHaveLength(2);
    expect(screen.queryByTestId('publish-status-dot')).not.toBeInTheDocument();
  });
});

describe('实例列表：WeTerm 入口', () => {
  it('运行中实例点击 WeTerm 向上抛出 weterm 行操作', async () => {
    const { emitted } = await renderTable([{ id: 'pod-running', status: 'Running' }]);

    await fireEvent.click(screen.getByText('WeTERM'));

    expect(emitted()['row-action']).toEqual([
      [{ action: 'weterm', envName: 'prod', instance: { id: 'pod-running', status: 'Running' } }],
    ]);
  });

  it('非运行中实例的 WeTerm 入口点击无效', async () => {
    const { emitted } = await renderTable([{ id: 'pod-pending', status: 'Pending' }]);

    await fireEvent.click(screen.getByText('WeTERM'));

    expect(emitted()['row-action']).toBeUndefined();
  });
});

describe('实例列表：热更新列与列设置基线', () => {
  it('开发模式未开启时不渲染热更新列', async () => {
    devModeRef().value = false;
    await renderTable([{ id: 'pod-a' }]);

    expect(screen.queryByText('热更新')).not.toBeInTheDocument();
  });

  it('基线固定含热更新列，非开发模式改为按不可操作列处理', async () => {
    await renderTable([{ id: 'pod-a' }]);
    devModeRef().value = false;
    await renderTable([{ id: 'pod-b' }]);

    expect(tableSettingsCalls.options).toHaveLength(2);
    const [enabledOptions, disabledOptions] = tableSettingsCalls.options;
    for (const { defaultChecked } of tableSettingsCalls.options) {
      expect(defaultChecked).toContain('latestPublish');
    }
    expect(enabledOptions.disabled).toEqual(['id']);
    expect(disabledOptions.disabled).toEqual(['id', 'latestPublish']);
  });
});

describe('实例列表：监控选择快照', () => {
  it('实例总数不变但名称替换时重新通知父组件', async () => {
    const { emitted, rerender } = await renderTable([{ id: 'pod-a' }, { id: 'pod-b' }]);
    await rerender({ data: [{ id: 'pod-c' }, { id: 'pod-d' }] });
    expect(emitted()['data-loaded']).toEqual([
      [{ envName: 'prod', total: 2, instances: [{ id: 'pod-a' }, { id: 'pod-b' }] }],
      [{ envName: 'prod', total: 2, instances: [{ id: 'pod-c' }, { id: 'pod-d' }] }],
    ]);
  });
});
