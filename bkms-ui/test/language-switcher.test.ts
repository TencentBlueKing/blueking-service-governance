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
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { readBluekingLanguage } from '~/common/language';
import LanguageSwitcher from '~/components/language-switcher.vue';
import { i18n } from '~/modules/i18n';
import { useFrontendFeaturesStore } from '~/stores/frontend-features';
import { useUserStore } from '~/stores/user';

const { message, setSiteLanguage } = vi.hoisted(() => ({
  message: vi.fn(),
  setSiteLanguage: vi.fn(),
}));

vi.mock('bkui-vue', async () => {
  const stub = await import('./stubs/bkui-vue');
  return { Message: message, Popover: stub.Popover };
});

vi.mock('~/api/modules/user', async importOriginal => {
  const actual = await importOriginal<Record<string, unknown>>();
  return { ...actual, setSiteLanguage };
});

const fetchUser = vi.fn<typeof fetch>();
const reload = vi.fn();

function mountSwitcher(multiTenant: boolean) {
  setActivePinia(createPinia());
  useFrontendFeaturesStore().enableMultiTenantMode = multiTenant;
  useUserStore().setUserInfo({ user_id: 'u', tenant_id: multiTenant ? 'tenant-a' : '' });
  i18n.global.setLocaleMessage('zh-CN', { 中文: '中文', 英文: 'English', 切换语言失败: '切换语言失败' });
  i18n.global.locale.value = 'zh-CN';
  return mount(LanguageSwitcher, { global: { plugins: [i18n] } });
}

enableAutoUnmount(afterEach);

beforeEach(() => {
  vi.stubEnv('DEV', false);
  vi.stubEnv('BK_API_URL_TMPL', 'https://{api_name}.example.test');
  vi.stubGlobal('fetch', fetchUser);
  fetchUser.mockReset();
  setSiteLanguage.mockReset();
  setSiteLanguage.mockResolvedValue(undefined);
  message.mockReset();
  document.cookie = 'blueking_language=zh-cn; path=/';
  reload.mockReset();
  vi.stubGlobal('location', { reload });
});

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('LanguageSwitcher', () => {
  it('requests setlang and reloads', async () => {
    const wrapper = mountSwitcher(false);

    await wrapper.findAll('.language-switcher-item')[1].trigger('click');
    await flushPromises();

    expect(fetchUser).not.toHaveBeenCalled();
    expect(setSiteLanguage).toHaveBeenCalledExactlyOnceWith('en');
    expect(readBluekingLanguage()).toBe('zh-cn');
    expect(reload).toHaveBeenCalledOnce();
  });

  it('requests only setlang in multi-tenant mode', async () => {
    const wrapper = mountSwitcher(true);

    await wrapper.findAll('.language-switcher-item')[1].trigger('click');
    await flushPromises();

    expect(fetchUser).not.toHaveBeenCalled();
    expect(setSiteLanguage).toHaveBeenCalledExactlyOnceWith('en');
    expect(reload).toHaveBeenCalledOnce();
  });

  it('does nothing when the current language is selected again', async () => {
    const wrapper = mountSwitcher(true);

    await wrapper.findAll('.language-switcher-item')[0].trigger('click');
    await flushPromises();

    expect(fetchUser).not.toHaveBeenCalled();
    expect(setSiteLanguage).not.toHaveBeenCalled();
    expect(readBluekingLanguage()).toBe('zh-cn');
    expect(reload).not.toHaveBeenCalled();
  });

  it('keeps the current language when setlang fails', async () => {
    setSiteLanguage.mockRejectedValueOnce(new Error('unsupported language'));
    const wrapper = mountSwitcher(false);

    await wrapper.findAll('.language-switcher-item')[1].trigger('click');
    await flushPromises();

    expect(readBluekingLanguage()).toBe('zh-cn');
    expect(reload).not.toHaveBeenCalled();
    expect(message).toHaveBeenCalledWith({ theme: 'error', message: 'unsupported language' });
  });

  it('shows a fallback message when setlang fails without a backend message', async () => {
    setSiteLanguage.mockRejectedValueOnce(new Error(''));
    const wrapper = mountSwitcher(false);

    await wrapper.findAll('.language-switcher-item')[1].trigger('click');
    await flushPromises();

    expect(readBluekingLanguage()).toBe('zh-cn');
    expect(reload).not.toHaveBeenCalled();
    expect(message).toHaveBeenCalledWith({ theme: 'error', message: '切换语言失败' });
  });
});
