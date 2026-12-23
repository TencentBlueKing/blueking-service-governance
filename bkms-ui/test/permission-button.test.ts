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

import { defineComponent, h, withDirectives } from 'vue';

import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import PermissionButton from '~/components/permission-button.vue';

interface PermissionState {
  disabled?: boolean;
  ignorePermission?: boolean;
  loading?: boolean;
  tooltip?: string;
}

function createTooltipsDirective() {
  const calls: { content: string; disabled: boolean }[] = [];
  const directive = {
    mounted(el: HTMLElement, binding: { value: { content: string; disabled: boolean } }) {
      calls.push(binding.value);
      el.setAttribute('data-tooltip', binding.value.content);
      el.setAttribute('data-tooltip-disabled', String(binding.value.disabled));
    },
    updated(el: HTMLElement, binding: { value: { content: string; disabled: boolean } }) {
      calls.push(binding.value);
      el.setAttribute('data-tooltip', binding.value.content);
      el.setAttribute('data-tooltip-disabled', String(binding.value.disabled));
    },
  };
  return { calls, directive };
}

function makePermission(partial: Partial<PermissionState> = {}): PermissionState {
  return {
    disabled: false,
    loading: false,
    tooltip: '',
    ...partial,
  };
}

function renderButton(props: Record<string, unknown> = {}, slot = '部署') {
  const tooltip = createTooltipsDirective();
  const wrapper = mount(PermissionButton, {
    props,
    slots: { default: slot },
    global: {
      directives: { 'bk-tooltips': tooltip.directive },
    },
  });
  return { tooltip, wrapper };
}

function tooltipOf(wrapper: ReturnType<typeof renderButton>['wrapper']) {
  const button = wrapper.find('button');
  return {
    content: button.attributes('data-tooltip'),
    disabled: button.attributes('data-tooltip-disabled') === 'true',
  };
}

describe('PermissionButton', () => {
  it('enables the button and emits click when permission allowed and no page restriction', async () => {
    const { wrapper } = renderButton({ permission: makePermission() });
    const button = wrapper.find('button');

    expect(button.attributes('disabled')).toBeUndefined();
    expect(button.classes()).toContain('bk-button');
    expect(button.text()).toBe('部署');
    expect(tooltipOf(wrapper)).toEqual({ content: '', disabled: true });

    await button.trigger('click');
    expect(wrapper.emitted('click')).toHaveLength(1);
  });

  it('disables the button, shows permission tooltip and blocks click when permission disabled', async () => {
    const { wrapper } = renderButton({
      permission: makePermission({ disabled: true, tooltip: '暂无部署权限' }),
    });
    const button = wrapper.find('button');

    expect(button.attributes('disabled')).toBeDefined();
    expect(tooltipOf(wrapper)).toEqual({ content: '暂无部署权限', disabled: false });

    await button.trigger('click');
    expect(wrapper.emitted('click')).toBeUndefined();
  });

  it('updates fallback tooltip when permission changes', async () => {
    const { wrapper } = renderButton({
      permission: makePermission({ disabled: true, tooltip: '暂无部署权限' }),
    });
    expect(tooltipOf(wrapper)).toEqual({ content: '暂无部署权限', disabled: false });

    await wrapper.setProps({ permission: makePermission({ disabled: true, tooltip: '空间角色已变更' }) });
    expect(tooltipOf(wrapper)).toEqual({ content: '空间角色已变更', disabled: false });
  });

  it('does not show permission tooltip when disabled only by page condition and permission allowed', () => {
    const { wrapper } = renderButton({
      disabled: true,
      permission: makePermission({ disabled: false, tooltip: '暂无部署权限' }),
    });

    expect(wrapper.find('button').attributes('disabled')).toBeDefined();
    expect(tooltipOf(wrapper)).toEqual({ content: '', disabled: true });
  });

  it('shows loading and blocks click when page loading or permission loading is true', async () => {
    const pageLoading = renderButton({ loading: true, permission: makePermission() });
    expect(pageLoading.wrapper.find('.bk-button-loading').exists()).toBe(true);
    await pageLoading.wrapper.find('button').trigger('click');
    expect(pageLoading.wrapper.emitted('click')).toBeUndefined();

    const permissionLoading = renderButton({
      permission: makePermission({ disabled: false, loading: true }),
    });
    expect(permissionLoading.wrapper.find('.bk-button-loading').exists()).toBe(true);
    expect(permissionLoading.wrapper.find('button').attributes('disabled')).toBeUndefined();
    await permissionLoading.wrapper.find('button').trigger('click');
    expect(permissionLoading.wrapper.emitted('click')).toBeUndefined();
  });

  it('ignores permission disabled, loading and tooltip when permission is omitted', async () => {
    const { wrapper } = renderButton({});
    const button = wrapper.find('button');

    expect(button.attributes('disabled')).toBeUndefined();
    expect(wrapper.find('.bk-button-loading').exists()).toBe(false);
    expect(tooltipOf(wrapper)).toEqual({ content: '', disabled: true });
    await button.trigger('click');
    expect(wrapper.emitted('click')).toHaveLength(1);
  });

  it('ignores permission when permission.ignorePermission is true', async () => {
    const { wrapper } = renderButton({
      permission: makePermission({ disabled: true, ignorePermission: true, loading: true, tooltip: '暂无部署权限' }),
    });
    const button = wrapper.find('button');

    expect(button.attributes('disabled')).toBeUndefined();
    expect(wrapper.find('.bk-button-loading').exists()).toBe(false);
    expect(tooltipOf(wrapper)).toEqual({ content: '', disabled: true });
    await button.trigger('click');
    expect(wrapper.emitted('click')).toHaveLength(1);
  });

  it('passes through attrs to the inner Button', () => {
    const { wrapper } = renderButton({
      class: 'mr-[10px]',
      permission: makePermission(),
      text: true,
      theme: 'primary',
    });
    const button = wrapper.find('button');

    expect(button.classes()).toContain('mr-[10px]');
    expect(button.classes()).toContain('is-text');
  });

  it('keeps external v-bk-tooltips instead of stacking permission fallback tooltip', () => {
    const tooltip = createTooltipsDirective();
    const Host = defineComponent({
      setup() {
        return () =>
          withDirectives(
            h(
              PermissionButton,
              { permission: makePermission({ disabled: true, tooltip: '暂无部署权限' }) },
              () => '部署',
            ),
            [[tooltip.directive, { content: '当前正在部署中', disabled: false }]],
          );
      },
    });
    const wrapper = mount(Host, {
      global: {
        directives: { 'bk-tooltips': tooltip.directive },
      },
    });
    const button = wrapper.find('button');

    expect(button.attributes('disabled')).toBeDefined();
    expect(tooltip.calls).toEqual([{ content: '当前正在部署中', disabled: false }]);
    expect(button.attributes('data-tooltip')).toBe('当前正在部署中');
    expect(button.attributes('data-tooltip-disabled')).toBe('false');
  });
});
