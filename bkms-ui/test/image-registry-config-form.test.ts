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

import { h, nextTick, reactive, ref } from 'vue';

import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils';
import { Form } from 'bkui-vue';
import { createPinia } from 'pinia';
import { afterEach, describe, expect, it, vi } from 'vitest';
import ImageRegistryConfigForm from '~/pages/application/components/image-registry-config-form.vue';
import { useSpaceStore } from '~/stores/space';

import { i18nGlobalMocks, i18nPlugin } from './helpers/mock-i18n';

import type { ImageBuildConfigInput } from '~/@types/v1/app';

const getWorkspace = vi.hoisted(() => vi.fn());
vi.mock('vue-i18n', async () => (await import('./helpers/mock-i18n')).i18nMockFactory());
vi.mock('~/api/modules/v1/workspace', () => ({ WorkspaceService: { getWorkspace } }));
enableAutoUnmount(afterEach);

const registry = { registry: 'registry.example.com:5000/team', username: 'reader' };
function mountFields(
  workspaceRegistry?: null | typeof registry,
  image: ImageBuildConfigInput = { name: '', useWorkspaceCredential: true },
) {
  const pinia = createPinia();
  const space = useSpaceStore(pinia);
  space.currentSpace = 'ws-a';
  const model = reactive({ image });
  const form = ref<InstanceType<typeof Form>>();
  const wrapper = mount(
    {
      render: () =>
        h(Form, { ref: form, model }, () =>
          h(ImageRegistryConfigForm, {
            prefix: 'image',
            modelValue: model.image,
            registryState:
              workspaceRegistry === undefined
                ? undefined
                : { data: workspaceRegistry, failed: false, loading: false, retry: vi.fn() },
            'onUpdate:modelValue': value => (model.image = value),
          }),
        ),
    },
    {
      global: {
        plugins: [pinia, i18nPlugin],
        mocks: i18nGlobalMocks,
        stubs: {
          RouterLink: RouterLinkStub,
          'i18n-t': { props: ['keypath'], template: '<span>{{ keypath }}<slot /></span>' },
        },
      },
    },
  );
  const clickButton = (label: string) =>
    wrapper
      .findAll('button')
      .find(button => button.text() === label)!
      .trigger('click');
  return { wrapper, model, space, clickButton, validate: () => form.value!.validate() };
}

describe('镜像凭证', () => {
  it('复用空间公开信息，按完整主机和路径段提示不匹配，允许继续提交或切为自定义', async () => {
    const { wrapper, model, clickButton, validate } = mountFields({
      ...registry,
      registry: `https://${registry.registry}/`,
    });
    expect(getWorkspace).not.toHaveBeenCalled();
    expect(wrapper.text()).toContain('账号：');
    expect(wrapper.text()).toContain('reader');
    await clickButton('填入空间仓库前缀');
    expect(model.image).toEqual({ name: `${registry.registry}/`, useWorkspaceCredential: true });
    expect(wrapper.text()).not.toContain('填入空间仓库前缀');

    const input = wrapper.get('input[placeholder^="请输入镜像仓库"]');
    await input.setValue(`${registry.registry}/sub/app`);
    expect(wrapper.text()).not.toContain('切换为自定义凭证');
    await input.setValue(`${registry.registry}/Team/App`);
    await expect(validate()).resolves.toEqual(model);
    await input.setValue('registry.example.com:5001/team/app');
    expect(wrapper.text()).toContain('切换为自定义凭证');
    await input.setValue(`${registry.registry}-other/app`);
    await expect(validate()).resolves.toEqual(model);
    await clickButton('切换为自定义凭证');
    expect(model.image.useWorkspaceCredential).toBe(false);
    expect(wrapper.get('input[placeholder="请输入账号"]').element).toHaveProperty('value', '');
  });

  it('缺省按自定义校验，切到无仓库的空间模式清空草稿，再切回可重新编辑', async () => {
    const { wrapper, model, validate } = mountFields(null, { name: 'nginx', username: 'user' });
    await expect(validate()).rejects.toBeDefined();
    await wrapper.get('input[type="password"]').setValue('secret');
    await flushPromises();
    await expect(validate()).resolves.toEqual(model);

    await wrapper.get('input[type="radio"][value="true"]').setValue();
    await flushPromises();
    expect(model.image).toEqual({ name: 'nginx', useWorkspaceCredential: true, username: '', password: '' });
    expect(wrapper.text()).toContain('公开镜像可直接提交');
    expect(wrapper.getComponent(RouterLinkStub).props('to')).toEqual({
      name: 'basicItem',
      params: { space: 'ws-a', menuName: 'info' },
    });
    expect(getWorkspace).not.toHaveBeenCalled();
    await expect(validate()).resolves.toEqual(model);
    await wrapper.get('input[type="radio"][value="false"]').setValue();
    await flushPromises();
    await wrapper.get('input[placeholder="请输入账号"]').setValue('other');
    expect(model.image).toMatchObject({ username: 'other', password: '', useWorkspaceCredential: false });
    await expect(validate()).rejects.toBeDefined();
  });

  it('未传仓库时按当前空间查询，切换后忽略旧响应，加载失败不误报未配置', async () => {
    let resolveFirst!: (value: unknown) => void;
    getWorkspace
      .mockReturnValueOnce(new Promise(resolve => (resolveFirst = resolve)))
      .mockRejectedValueOnce(new Error());
    const { wrapper, space, clickButton } = mountFields();
    expect(wrapper.text()).toContain('正在加载空间镜像仓库');
    space.currentSpace = 'ws-b';
    await nextTick();
    await flushPromises();
    expect(getWorkspace.mock.calls.map(([params]) => params.workspaceID)).toEqual(['ws-a', 'ws-b']);
    expect(wrapper.text()).toContain('镜像仓库加载失败');
    expect(wrapper.text()).not.toContain('未配置镜像仓库');
    getWorkspace.mockResolvedValueOnce({ imageRegistry: registry });
    await clickButton('重试');
    await flushPromises();
    resolveFirst({ imageRegistry: { registry: 'old.example.com' } });
    await flushPromises();
    expect(wrapper.text()).toContain(registry.registry);
    expect(wrapper.text()).not.toContain('old.example.com');
  });
});
