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

import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@testing-library/vue';
import { beforeEach, expect, it, vi } from 'vitest';
import CustomImagePushGuide from '~/pages/application/components/custom-image-push-guide.vue';

import { i18nGlobalMocks } from './helpers/mock-i18n';

/* eslint-disable vue/one-component-per-file -- 场景测试需多个 defineComponent 桩组件分别 stub 重型子件 */
const { getWorkspaceImageRegistryCredential } = vi.hoisted(() => ({
  getWorkspaceImageRegistryCredential: vi.fn(),
}));

vi.mock('~/api/modules/v1', () => ({ WorkspaceService: { getWorkspaceImageRegistryCredential } }));
vi.mock('~/stores/space', () => ({ useSpaceStore: () => ({ currentSpace: 'ws-1' }) }));
vi.mock('~/composables/use-copy', () => ({ useCopy: () => ({ copyText: vi.fn() }) }));
vi.mock('vue-i18n', async () => (await import('./helpers/mock-i18n')).i18nMockFactory());
vi.mock('bkui-vue', async () => {
  const { defineComponent, h } = await import('vue');
  return {
    Button: defineComponent({
      setup:
        (_props, { slots }) =>
        () =>
          h('button', {}, slots.default?.()),
    }),
    Popover: defineComponent({
      setup:
        (_props, { slots }) =>
        () =>
          h('div', [slots.default?.(), slots.content?.()]),
    }),
  };
});
vi.mock('bkui-vue/lib/icon', async () => {
  const { defineComponent, h } = await import('vue');
  return {
    Copy: defineComponent({ setup: () => () => h('svg', { 'data-testid': 'copy-icon' }) }),
  };
});
vi.mock('~/components/field-item.vue', async () => {
  const { defineComponent, h } = await import('vue');
  return {
    default: defineComponent({
      setup:
        (_props, { slots }) =>
        () =>
          h('div', {}, slots.value?.()),
    }),
  };
});
vi.mock('~/components/secret-toggle.vue', async () => {
  const { defineComponent, h } = await import('vue');
  return {
    default: defineComponent({
      // beforeShow 保持 undefined 默认值，与真实组件的 if (props.beforeShow) 语义一致
      props: { beforeShow: { type: Function, default: undefined }, value: { type: String, default: '' } },
      emits: ['toggle'],
      setup(props, { emit }) {
        return () =>
          h(
            'button',
            {
              'data-testid': 'reveal-credential',
              onClick: async () => {
                if (props.beforeShow) await props.beforeShow();
                emit('toggle', true);
              },
            },
            props.value || '********',
          );
      },
    }),
  };
});

function renderGuide() {
  return render(CustomImagePushGuide, {
    props: { password: '', repositoryAddress: 'repo.example.com', username: 'registry-user' },
    global: { directives: { 'bk-tooltips': {}, 'bk-xss-html': {} }, mocks: i18nGlobalMocks },
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  getWorkspaceImageRegistryCredential.mockResolvedValue({
    password: 'registry-secret',
    registry: 'repo.example.com',
    username: 'registry-user',
  });
});

it('does not request the credential when the push guide is only mounted', () => {
  renderGuide();

  expect(getWorkspaceImageRegistryCredential).not.toHaveBeenCalled();
  expect(screen.getByTestId('reveal-credential').textContent).toBe('********');
});

it('requests the credential only when the user reveals it in the push guide', async () => {
  renderGuide();

  await userEvent.click(screen.getByTestId('reveal-credential'));

  await waitFor(() => expect(screen.getByTestId('reveal-credential').textContent).toContain('registry-secret'));
  expect(getWorkspaceImageRegistryCredential).toHaveBeenCalledWith({ workspaceID: 'ws-1' });
  expect(getWorkspaceImageRegistryCredential).toHaveBeenCalledTimes(1);
});
