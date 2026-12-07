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

import { mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import SecretToggle from '~/components/secret-toggle.vue';

vi.mock('bkui-vue/lib/icon', async () => {
  const { defineComponent, h } = await import('vue');
  const iconStub = (testId: string) =>
    defineComponent({
      name: testId,
      setup: () => () => h('svg', { 'data-testid': testId }),
    });
  return { Eye: iconStub('eye'), Unvisible: iconStub('unvisible') };
});

const mountToggle = (props: Record<string, unknown> = {}) =>
  mount(SecretToggle, {
    props: { value: 'registry-user：registry-secret', ...props },
    global: { directives: { 'bk-tooltips': {} } },
  });

describe('SecretToggle', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('reveals the value and emits toggle when the eye is clicked', async () => {
    const wrapper = mountToggle();

    expect(wrapper.text()).toContain('********');
    await wrapper.get('[data-testid="eye"]').trigger('click');

    expect(wrapper.text()).toContain('registry-user：registry-secret');
    expect(wrapper.emitted('toggle')).toEqual([[true]]);
  });

  it('does not reveal the value or emit toggle when disabled', async () => {
    const wrapper = mountToggle({ disabled: true });

    await wrapper.get('[data-testid="eye"]').trigger('click');

    expect(wrapper.text()).toContain('********');
    expect(wrapper.text()).not.toContain('registry-secret');
    expect(wrapper.emitted('toggle')).toBeUndefined();
  });

  it('re-hides a revealed value when disabled becomes true', async () => {
    const wrapper = mountToggle();
    await wrapper.get('[data-testid="eye"]').trigger('click');
    expect(wrapper.text()).toContain('registry-secret');

    await wrapper.setProps({ disabled: true });

    expect(wrapper.text()).toContain('********');
    expect(wrapper.text()).not.toContain('registry-secret');
    expect(wrapper.emitted('toggle')).toEqual([[true]]);
  });

  it('waits for beforeShow and stays masked when it refuses the reveal', async () => {
    const beforeShow = vi.fn().mockResolvedValue(false);
    const wrapper = mountToggle({ beforeShow });

    await wrapper.get('[data-testid="eye"]').trigger('click');

    expect(beforeShow).toHaveBeenCalledTimes(1);
    expect(wrapper.text()).toContain('********');
    expect(wrapper.text()).not.toContain('registry-secret');
    expect(wrapper.emitted('toggle')).toBeUndefined();
  });

  it('reveals the value after beforeShow succeeds', async () => {
    const beforeShow = vi.fn().mockResolvedValue(true);
    const wrapper = mountToggle({ beforeShow });

    await wrapper.get('[data-testid="eye"]').trigger('click');

    expect(beforeShow).toHaveBeenCalledTimes(1);
    expect(wrapper.text()).toContain('registry-secret');
    expect(wrapper.emitted('toggle')).toEqual([[true]]);
  });
});
