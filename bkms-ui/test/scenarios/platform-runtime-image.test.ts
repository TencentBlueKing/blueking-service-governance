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
import TagSortSideslider from '~/pages/platform/runtime-image/components/tag-sort-sideslider.vue';
import RuntimeImagePage from '~/pages/platform/runtime-image/index.vue';

import { i18nGlobalMocks } from '../helpers/mock-i18n';

const apiMocks = vi.hoisted(() => ({
  listPlatRuntimeImages: vi.fn(),
  createPlatRuntimeImage: vi.fn(),
  updatePlatRuntimeImage: vi.fn(),
  syncPlatRuntimeImage: vi.fn(),
  listPlatRuntimeImageTags: vi.fn(),
  savePlatRuntimeImageTagOrder: vi.fn(),
}));

vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('bkui-vue', async importOriginal => ({
  ...(await importOriginal<object>()),
  InfoBox: ({ onConfirm }: { onConfirm: () => void }) => onConfirm(),
  Message: vi.fn(),
}));
vi.mock('~/api/modules/v1', () => ({ PlatmgtService: apiMocks }));
vi.mock('~/composables/use-time', () => ({ default: () => ({ formatDateString: (v: string) => v }) }));
vi.mock('@blueking/table', () => ({
  Table: { template: '<div><slot /></div>' },
  TableColumn: { template: '<div />' },
}));

const modalStub = {
  props: ['isShow'],
  template: '<div v-if="isShow"><slot name="header" /><slot /><slot name="footer" /></div>',
};
const mountOpts = {
  mocks: i18nGlobalMocks,
  directives: { bkloading: {}, 'bk-tooltips': {} },
  stubs: { Search: true, TableException: true, Dialog: modalStub, Sideslider: modalStub },
};

enableAutoUnmount(afterEach);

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
      { tag: '3.15.2-slim', size: '1024' },
      { tag: '3.12.16-slim', size: '1024' },
      { tag: '3.10.22-slim', size: '1024' },
    ],
  });
  apiMocks.savePlatRuntimeImageTagOrder.mockImplementation(async ({ tags }: { tags?: string[] }) => ({
    count: String(tags?.length ?? 0),
    results: (tags ?? []).map(tag => ({ tag })),
  }));
});

async function openTagDrawer() {
  const wrapper = mount(TagSortSideslider, {
    props: { isShow: false, image: { id: 'img-py', type: 'runner', name: 'mirrors.example.com/bkms/python' } },
    global: mountOpts,
  });
  await wrapper.setProps({ isShow: true });
  await flushPromises();
  return wrapper;
}

describe('Platform RuntimeImagePage', () => {
  it('loads builder images by default and refetches when switching to runner', async () => {
    const wrapper = mount(RuntimeImagePage, { global: mountOpts });
    await flushPromises();
    expect(apiMocks.listPlatRuntimeImages).toHaveBeenCalledWith({ type: 'builder' }, { validateCode: false });

    await wrapper.get('input[value="runner"]').setValue(true);
    await flushPromises();
    expect(apiMocks.listPlatRuntimeImages).toHaveBeenLastCalledWith({ type: 'runner' }, { validateCode: false });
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

describe('Platform TagSortSideslider', () => {
  it.each([
    ['sync-tags-btn', apiMocks.syncPlatRuntimeImage],
    ['reset-tag-order-btn', apiMocks.savePlatRuntimeImageTagOrder],
  ] as const)('locks dragging and moving to top while %s is pending', async (button, request) => {
    const wrapper = await openTagDrawer();

    // 暂停请求，确保断言发生在服务端新排序返回之前
    let finish!: () => void;
    request.mockReturnValueOnce(
      new Promise(resolve => {
        finish = () => resolve({ results: [{ tag: '3.15.2-slim' }, { tag: '3.10.22-slim' }] });
      }),
    );
    await wrapper.get(`[data-testid="${button}"]`).trigger('click');
    await flushPromises();
    expect(request).toHaveBeenCalledOnce();

    const row = '[data-testid="tag-row-3.10.22-slim"]';
    const move = '[data-testid="move-top-3.10.22-slim"]';
    expect(wrapper.get(row).attributes('draggable')).toBe('false');
    expect(wrapper.get(move).attributes('disabled')).toBeDefined();

    // 请求结束后恢复编辑，仍以服务端返回的顺序为基线
    finish();
    await flushPromises();
    expect(wrapper.get(row).attributes('draggable')).toBe('true');
    expect(wrapper.get(move).attributes('disabled')).toBeUndefined();
    expect(wrapper.get('[data-testid="save-tag-order-btn"]').attributes('disabled')).toBeDefined();
  });

  it('allows dragging when unfiltered and disables dragging while searching', async () => {
    const wrapper = await openTagDrawer();
    expect(wrapper.get('[data-testid="tag-row-3.15.2-slim"]').attributes('draggable')).toBe('true');

    await wrapper.get('[data-testid="tag-search-input"]').setValue('3.10');
    await flushPromises();
    expect(wrapper.get('[data-testid="tag-row-3.10.22-slim"]').attributes('draggable')).toBe('false');
  });

  it('moves a filtered tag to the top of the full list and saves the complete order', async () => {
    const wrapper = await openTagDrawer();
    expect(wrapper.get('[data-testid="save-tag-order-btn"]').attributes('disabled')).toBeDefined();

    await wrapper.get('[data-testid="tag-search-input"]').setValue('3.10');
    await flushPromises();
    await wrapper.get('[data-testid="move-top-3.10.22-slim"]').trigger('click');
    await wrapper.get('[data-testid="save-tag-order-btn"]').trigger('click');
    await flushPromises();

    expect(apiMocks.savePlatRuntimeImageTagOrder).toHaveBeenCalledWith(
      { imageID: 'img-py', tags: ['3.10.22-slim', '3.15.2-slim', '3.12.16-slim'] },
      { validateCode: false },
    );
    expect(wrapper.emitted('updated')).toHaveLength(1);
  });
});
