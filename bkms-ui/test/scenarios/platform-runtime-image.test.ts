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

import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { copyText } from '~/common/util';
import DeleteImageDialog from '~/pages/platform/runtime-image/components/delete-image-dialog.vue';
import TagListSideslider from '~/pages/platform/runtime-image/components/tag-list-sideslider.vue';
import RuntimeImagePage from '~/pages/platform/runtime-image/index.vue';

import { i18nGlobalMocks } from '../helpers/mock-i18n';

const apiMocks = vi.hoisted(() => ({
  listPlatRuntimeImages: vi.fn(),
  createPlatRuntimeImage: vi.fn(),
  updatePlatRuntimeImage: vi.fn(),
  syncPlatRuntimeImage: vi.fn(),
  listPlatRuntimeImageTags: vi.fn(),
  listPlatRuntimeImageUsages: vi.fn(),
  deletePlatRuntimeImage: vi.fn(),
}));

vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('bkui-vue', async importOriginal => ({
  ...(await importOriginal<object>()),
  Message: vi.fn(),
}));
vi.mock('~/api/modules/v1', () => ({ PlatmgtService: apiMocks }));
vi.mock('~/common/util', async importOriginal => ({ ...(await importOriginal<object>()), copyText: vi.fn() }));
vi.mock('~/composables/use-time', () => ({ default: () => ({ formatDateString: (v: string) => v }) }));
vi.mock('@blueking/table', () => ({
  // 透传表格行到列插槽，验证数字和操作按钮实际绑定的是对应的镜像
  Table: {
    props: ['data'],
    provide(this: { data: unknown[] }) {
      return { getRows: () => this.data };
    },
    template: '<div data-testid="table"><slot v-if="data.length" /><slot v-else name="empty" /></div>',
  },
  TableColumn: { inject: ['getRows'], template: '<div><slot v-for="row in getRows()" :row="row" /></div>' },
}));

const modalStub = {
  props: ['isShow'],
  template: '<div v-if="isShow"><slot name="header" /><slot /><slot name="footer" /></div>',
};
const mountOpts = {
  mocks: i18nGlobalMocks,
  components: { 'i18n-t': { template: '<div><slot /></div>' } },
  directives: { bkloading: {}, 'bk-tooltips': {} },
  stubs: {
    Search: true,
    SvgIcon: true,
    UserDisplay: { props: ['value'], template: '<span>{{ value }}</span>' },
    TableException: {
      props: ['type'],
      template: `<button data-testid="table-exception" @click="$emit(type === 'search' ? 'clear' : 'refresh')">{{ type }}</button>`,
    },
    Dialog: modalStub,
    Sideslider: modalStub,
  },
};

enableAutoUnmount(afterEach);
afterEach(() => vi.useRealTimers());

beforeEach(() => {
  vi.resetAllMocks();
  apiMocks.listPlatRuntimeImages.mockResolvedValue([]);
  apiMocks.createPlatRuntimeImage.mockResolvedValue({
    id: 'img-1',
    type: 'runner',
    name: 'mirrors.example.com/bkms/python',
    tagCount: 2,
  });
  apiMocks.listPlatRuntimeImageTags.mockResolvedValue({
    count: '3',
    results: [
      { tag: '1.26.1', size: '1024' },
      { tag: '1.25.10', size: '1024' },
      { tag: '1.25.9', size: '1024' },
    ],
  });
});

async function openTagDrawer() {
  const wrapper = mount(TagListSideslider, {
    props: {
      isShow: false,
      syncing: false,
      image: { id: 'img-py', type: 'runner', name: 'mirrors.example.com/bkms/python' },
    },
    global: mountOpts,
  });
  await wrapper.setProps({ isShow: true });
  await flushPromises();
  return wrapper;
}

describe('Platform RuntimeImagePage', () => {
  it('allows concurrent syncs on different rows and ignores an older list response', async () => {
    const rows = [
      { id: 'go', name: 'golang', tagCount: 3 },
      { id: 'node', name: 'node', tagCount: 2 },
    ];
    let finishFirst!: (value: typeof rows) => void;
    const firstRefresh = new Promise<typeof rows>(resolve => {
      finishFirst = resolve;
    });
    apiMocks.listPlatRuntimeImages
      .mockResolvedValueOnce(rows)
      .mockReturnValueOnce(firstRefresh)
      .mockResolvedValueOnce([rows[0], { ...rows[1], tagCount: 4 }]);
    apiMocks.syncPlatRuntimeImage.mockResolvedValue({ status: 'success' });
    const wrapper = mount(RuntimeImagePage, { global: mountOpts });
    await flushPromises();

    // 两行同时提交各自的同步，第一行的目录刷新最后才到
    const buttons = wrapper.findAll('[data-testid="sync-image-btn"]');
    await Promise.all(buttons.map(button => button.trigger('click')));
    await flushPromises();
    expect(apiMocks.syncPlatRuntimeImage).toHaveBeenCalledTimes(2);
    finishFirst(rows);
    await flushPromises();
    expect(wrapper.findAll('[data-testid="image-tag-count"]').map(button => button.text())).toEqual(['3', '4']);
    expect(wrapper.find('[data-testid="sync-image-btn"][disabled]').exists()).toBe(false);
  });

  it('locks only the syncing image, refreshes the open drawer on idle and stops polling', async () => {
    vi.useFakeTimers();
    const row = { id: 'go', name: 'golang', tagCount: 3 };
    const other = { id: 'node', name: 'node', tagCount: 2 };
    const syncing = { ...row, snapshotStatus: { refreshStatus: 'detail_syncing' } };
    const idle = { ...row, snapshotStatus: { refreshStatus: 'idle', lastRefreshedAt: '2026-01-01' } };
    apiMocks.listPlatRuntimeImages
      .mockResolvedValueOnce([row, other])
      .mockResolvedValueOnce([syncing, other])
      .mockResolvedValue([idle, other]);
    apiMocks.syncPlatRuntimeImage.mockResolvedValueOnce({ status: 'success' });
    const wrapper = mount(RuntimeImagePage, { global: mountOpts });
    await flushPromises();

    // 从抽屉同步后，列表与抽屉共享同一镜像的忙碌状态
    await wrapper.get('[data-testid="image-tag-count"]').trigger('click');
    await flushPromises();
    await wrapper.get('[data-testid="sync-tags-btn"]').trigger('click');
    await flushPromises();
    expect(apiMocks.syncPlatRuntimeImage).toHaveBeenCalledWith({ imageID: 'go' }, { validateCode: false });
    const buttons = wrapper.findAll('[data-testid="sync-image-btn"]');
    expect(buttons[0].attributes('disabled')).toBeDefined();
    expect(buttons[1].attributes('disabled')).toBeUndefined();
    expect(wrapper.text()).toContain('详情同步中');

    // 轮询只拉目录，状态结束时才重新取一次 Tag 详情
    expect(apiMocks.listPlatRuntimeImageTags).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(10_000);
    expect(apiMocks.listPlatRuntimeImageTags).toHaveBeenCalledTimes(2);
    expect(wrapper.text()).toContain('已同步');
    await vi.advanceTimersByTimeAsync(20_000);
    expect(apiMocks.listPlatRuntimeImages).toHaveBeenCalledTimes(3);
  });

  it('opens tags from the count and checks usage only when deleting', async () => {
    apiMocks.listPlatRuntimeImages.mockResolvedValueOnce([
      { id: 'go', name: 'golang', tagCount: 3 },
      { id: 'empty', name: 'empty', tagCount: 0 },
    ]);
    apiMocks.listPlatRuntimeImageUsages.mockResolvedValueOnce([]);
    const wrapper = mount(RuntimeImagePage, { global: mountOpts });
    await flushPromises();
    expect(wrapper.text()).not.toContain('查看 Tag');
    expect(wrapper.text()).not.toContain('查看引用');
    const counts = wrapper.findAll('[data-testid="image-tag-count"]');
    expect(counts.map(button => button.text())).toEqual(['3', '0']);

    // 删除前才检查引用，点击数量只读当前镜像的 Tag
    await counts[0].trigger('click');
    await flushPromises();
    expect(apiMocks.listPlatRuntimeImageTags).toHaveBeenCalledWith({ imageID: 'go' }, { validateCode: false });
    expect(wrapper.find('[data-testid="tag-search-input"]').exists()).toBe(true);
    expect(apiMocks.listPlatRuntimeImageUsages).not.toHaveBeenCalled();

    wrapper.getComponent(TagListSideslider).vm.$emit('update:isShow', false);
    await wrapper.findAll('[data-testid="delete-image-btn"]')[1].trigger('click');
    await flushPromises();
    expect(apiMocks.listPlatRuntimeImageUsages).toHaveBeenCalledWith({ imageID: 'empty' }, { interceptorErr: false });
    expect(wrapper.find('[data-testid="delete-image-name"]').exists()).toBe(true);
  });

  it('loads builder images by default and refetches when switching to runner', async () => {
    const wrapper = mount(RuntimeImagePage, { global: mountOpts });
    await flushPromises();
    expect(apiMocks.listPlatRuntimeImages).toHaveBeenCalledWith({ type: 'builder' }, { validateCode: false });

    await wrapper.get('input[value="runner"]').setValue(true);
    await flushPromises();
    expect(apiMocks.listPlatRuntimeImages).toHaveBeenLastCalledWith({ type: 'runner' }, { validateCode: false });
    expect(apiMocks.listPlatRuntimeImageUsages).not.toHaveBeenCalled();
  });

  it('rejects repository names containing :tag and submits valid repository names', async () => {
    const wrapper = mount(RuntimeImagePage, { global: mountOpts });
    await flushPromises();
    await wrapper.get('[data-testid="add-runtime-image-btn"]').trigger('click');
    await flushPromises();

    await wrapper.get('[data-testid="repo-name-input"]').setValue('mirrors.example.com/bkms/python:3.12');
    await wrapper.get('[data-testid="submit-image-btn"]').trigger('click');
    await flushPromises();
    expect(apiMocks.createPlatRuntimeImage).not.toHaveBeenCalled();

    await wrapper.get('[data-testid="repo-name-input"]').setValue('mirrors.example.com/bkms/python');
    await wrapper.get('[data-testid="submit-image-btn"]').trigger('click');
    await flushPromises();
    expect(apiMocks.createPlatRuntimeImage).toHaveBeenCalledWith(
      { type: 'builder', name: 'mirrors.example.com/bkms/python', description: '' },
      { validateCode: false },
    );
  });
});

describe('Platform DeleteImageDialog', () => {
  const image = { id: 'img-py', type: 'runner', name: 'mirrors.example.com/bkms/python' };
  const usage = {
    workspaceID: 'shop',
    workspaceName: 'Shop',
    appID: 'orders-id',
    appName: 'orders',
    appCreator: 'alice',
    configNames: ['default', 'release'],
  };
  const input = '[data-testid="delete-image-name"]';
  const submit = '[data-testid="confirm-delete-image"]';
  const retry = '[data-testid="refresh-image-usages"]';

  it('previews five apps in the delete dialog but counts and copies every reference', async () => {
    apiMocks.listPlatRuntimeImageUsages.mockResolvedValueOnce(
      Array.from({ length: 6 }, (_, i) => ({ ...usage, appID: `app-${i}`, appName: `orders-${i}` })),
    );
    const wrapper = mount(DeleteImageDialog, { props: { isShow: true, image }, global: mountOpts });
    await flushPromises();
    expect(wrapper.text()).toContain('被 6 个应用引用');
    expect(wrapper.text()).toContain('仅展示前 5 条');
    const preview = wrapper.get('[data-testid="table"]').text();
    expect(preview).toContain('Shop');
    expect(preview).toContain('orders-4');
    expect(preview).not.toContain('orders-5');
    expect(preview).toContain('alice');
    expect(preview).toContain('default, release');
    expect(wrapper.find(input).exists()).toBe(false);
    expect(wrapper.find(submit).exists()).toBe(false);

    // 超出预览范围的应用仍能从复制清单中获取
    await wrapper.get('[data-testid="copy-image-usages"]').trigger('click');
    expect(copyText).toHaveBeenCalledWith(expect.stringContaining('orders-5'));
  });

  it('blocks deletion on lookup failure or usage and requires the full repository name after refresh', async () => {
    apiMocks.listPlatRuntimeImageUsages
      .mockRejectedValueOnce({ error: { message: 'lookup failed' } })
      .mockResolvedValueOnce([usage])
      .mockResolvedValueOnce([]);
    const wrapper = mount(DeleteImageDialog, { props: { isShow: true, image }, global: mountOpts });
    await flushPromises();
    expect(wrapper.get('[role="alert"]').text()).toBe('lookup failed');
    expect(wrapper.find(submit).exists()).toBe(false);

    // 查询失败与查到引用都不能展示确认输入框
    await wrapper.get(retry).trigger('click');
    await flushPromises();
    expect(wrapper.text()).toContain('无法删除基础镜像');
    expect(wrapper.text()).not.toContain('仅展示前 5 条');
    expect(wrapper.find(input).exists()).toBe(false);

    // 引用解除后仍需精确输入仓库地址，不能只输入最后一段
    await wrapper.get(retry).trigger('click');
    await flushPromises();
    await wrapper.get('[data-testid="copy-image-name"]').trigger('click');
    expect(copyText).toHaveBeenCalledWith(image.name);
    expect(wrapper.get(submit).attributes('disabled')).toBeDefined();

    await wrapper.get(input).setValue('python');
    expect(wrapper.get(submit).attributes('disabled')).toBeDefined();
    await wrapper.get(input).setValue(image.name);
    await wrapper.get(submit).trigger('click');
    await flushPromises();
    expect(apiMocks.deletePlatRuntimeImage).toHaveBeenCalledWith(
      { imageID: image.id, name: image.name },
      { interceptorErr: false },
    );
    expect(wrapper.emitted('deleted')).toHaveLength(1);
  });

  it('reveals new references when the server rejects deletion after an empty check', async () => {
    apiMocks.listPlatRuntimeImageUsages.mockResolvedValueOnce([]).mockResolvedValueOnce([usage]);
    apiMocks.deletePlatRuntimeImage.mockRejectedValueOnce({ error: { code: 'INVALID_REQUEST' } });
    const wrapper = mount(DeleteImageDialog, { props: { isShow: true, image }, global: mountOpts });
    await flushPromises();
    await wrapper.get(input).setValue(image.name);
    await wrapper.get(submit).trigger('click');
    await flushPromises();
    expect(wrapper.get('[data-testid="table"]').text()).toContain('orders');
    expect(wrapper.find(submit).exists()).toBe(false);
    expect(wrapper.emitted('deleted')).toBeUndefined();
  });
});

describe('Platform TagListSideslider', () => {
  it('distinguishes a failed lookup, an empty repository and an empty filter', async () => {
    vi.useFakeTimers();
    apiMocks.listPlatRuntimeImageTags
      .mockRejectedValueOnce(new Error('unavailable'))
      .mockResolvedValueOnce({ results: [] });
    const wrapper = await openTagDrawer();
    const empty = '[data-testid="table-exception"]';
    expect(wrapper.get(empty).text()).toBe('error');
    expect(wrapper.text()).not.toContain('共 {0} 个 Tag');

    // 重试成功后清除错误，空仓库和搜索未命中提供不同操作
    await wrapper.get(empty).trigger('click');
    await flushPromises();
    expect(wrapper.get(empty).text()).toBe('empty');
    await wrapper.get('[data-testid="tag-search-input"]').setValue('missing');
    await vi.advanceTimersByTimeAsync(300);
    expect(wrapper.get(empty).text()).toBe('search');
    await wrapper.get(empty).trigger('click');
    await vi.advanceTimersByTimeAsync(300);
    expect(wrapper.get(empty).text()).toBe('empty');
  });

  it('preserves server order and the original default tag when filtering', async () => {
    const wrapper = await openTagDrawer();
    const getTags = () => wrapper.findAll('[data-testid^="tag-row-"] .font-mono').map(tag => tag.text());
    expect(getTags()).toEqual(['1.26.1', '1.25.10', '1.25.9']);
    expect(wrapper.get('[data-testid="tag-row-1.26.1"]').text()).toContain('默认选中');
    expect(wrapper.find('[data-testid="table"] [draggable], [data-testid="table"] button').exists()).toBe(false);

    // 过滤后的首项不是构建页默认值
    await wrapper.get('[data-testid="tag-search-input"]').setValue('1.25');
    await flushPromises();
    expect(getTags()).toEqual(['1.25.10', '1.25.9']);
    expect(wrapper.get('[data-testid="table"]').text()).not.toContain('默认选中');
  });

  it('refreshes the default tag when syncing finishes without losing the search', async () => {
    const wrapper = await openTagDrawer();
    apiMocks.listPlatRuntimeImageTags.mockResolvedValueOnce({
      results: [{ tag: '1.26.2' }, { tag: '1.26.1' }, { tag: '1.25.10' }],
    });

    await wrapper.get('[data-testid="tag-search-input"]').setValue('1.26');
    await wrapper.get('[data-testid="sync-tags-btn"]').trigger('click');
    expect(wrapper.emitted('sync')).toHaveLength(1);
    await wrapper.setProps({ syncing: true });
    await wrapper.setProps({ syncing: false });
    await flushPromises();

    expect(wrapper.get('[data-testid="tag-row-1.26.2"]').text()).toContain('默认选中');
    expect(wrapper.find('[data-testid="tag-row-1.25.10"]').exists()).toBe(false);
  });
});
