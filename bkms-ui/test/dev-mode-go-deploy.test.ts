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
import { createMemoryHistory, createRouter } from 'vue-router';
import { APP_TYPES } from '~/composables/app-type';
import { i18n } from '~/modules/i18n';
import DevModeDialog from '~/pages/application/detail/app-config/components/dev-mode-dialog.vue';
import DevModeSteps from '~/pages/application/detail/app-config/components/dev-mode-steps.vue';
import { useAppDetail } from '~/stores/app-detail';
import { useDeployEnvStore } from '~/stores/deploy-env';
import { useSpaceStore } from '~/stores/space';

vi.mock('bkui-vue', async () => {
  const stub = await import('./stubs/bkui-vue');
  return { Alert: stub.Checkbox, Button: stub.Button, Dialog: stub.Dialog };
});

const APP_NAME = 'porter-taf-helloworld';
const APP_ID = 'porter-taf-helloworld-upwpdse';
const ENV_NAME = 'jinhua-test-11-16';
const SPACE = 'ws-1';

function createDetailRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/:space/app/:name/:type/:menuName',
        name: 'detail',
        component: { template: '<div />' },
      },
    ],
  });
}

async function mountAtConfig() {
  const pinia = createPinia();
  setActivePinia(pinia);
  localStorage.clear();
  useAppDetail().updateAppName(APP_NAME);
  useAppDetail().updateAppID(APP_ID);
  useAppDetail().updateAppType(APP_TYPES.TAF);
  useSpaceStore().updateCurrentSpace(SPACE);
  const router = createDetailRouter();
  await router.push({
    name: 'detail',
    params: { space: SPACE, name: APP_NAME, type: APP_TYPES.TAF, menuName: 'appConfig' },
  });
  await router.isReady();
  return { pinia, router };
}

enableAutoUnmount(afterEach);

beforeEach(() => {
  localStorage.clear();
});

describe('dev mode deploy navigation', () => {
  it('keeps the app name and selected env when going to deploy', async () => {
    const { pinia, router } = await mountAtConfig();
    useDeployEnvStore().updateAppEnvSelection(`${SPACE}:${APP_NAME}`, {
      mode: 'multi',
      selectedEnvs: ['dev', 'test'],
    });
    const wrapper = mount(DevModeSteps, {
      props: { envName: ENV_NAME },
      global: {
        plugins: [pinia, router, i18n],
        directives: { 'bk-xss-html': () => undefined },
      },
    });

    await wrapper
      .findAll('button')
      .find(button => button.text().includes('去部署'))!
      .trigger('click');
    await flushPromises();

    expect(router.currentRoute.value.params).toMatchObject({
      space: SPACE,
      name: APP_NAME,
      menuName: 'deployment',
      type: APP_TYPES.TAF,
    });
    expect(router.currentRoute.value.query).toEqual({ activeTab: 'instance', envName: ENV_NAME });
    expect(useDeployEnvStore().currentEnv).toBe(ENV_NAME);
    expect(useDeployEnvStore().getAppEnvSelection(`${SPACE}:${APP_NAME}`)).toMatchObject({
      mode: 'single',
      currentEnv: ENV_NAME,
      selectedEnvs: ['dev', 'test'],
    });
  });

  it('does not write an env selection when the dev mode env is empty', async () => {
    const { pinia, router } = await mountAtConfig();
    const wrapper = mount(DevModeSteps, {
      global: {
        plugins: [pinia, router, i18n],
        directives: { 'bk-xss-html': () => undefined },
      },
    });

    await wrapper
      .findAll('button')
      .find(button => button.text().includes('去部署'))!
      .trigger('click');
    await flushPromises();

    expect(router.currentRoute.value.params.name).toBe(APP_NAME);
    expect(router.currentRoute.value.query).toEqual({ activeTab: 'instance' });
    expect(useDeployEnvStore().currentEnv).toBe('');
    expect(useDeployEnvStore().getAppEnvSelection(`${SPACE}:${APP_NAME}`)).toBeUndefined();
  });

  it('keeps the app name and env when the close dialog opens deployment', async () => {
    const { pinia, router } = await mountAtConfig();
    const wrapper = mount(DevModeDialog, {
      props: { modelValue: true, isEnabling: false, envName: ENV_NAME },
      global: {
        plugins: [pinia, router, i18n],
        mocks: { $t: (text: string) => text },
      },
    });

    await wrapper
      .findAll('button')
      .find(button => button.text().includes('执行部署'))!
      .trigger('click');
    await flushPromises();

    expect(router.currentRoute.value.params).toMatchObject({
      space: SPACE,
      name: APP_NAME,
      menuName: 'deployment',
      type: APP_TYPES.TAF,
    });
    expect(router.currentRoute.value.query).toEqual({ activeTab: 'instance', envName: ENV_NAME });
    expect(useDeployEnvStore().currentEnv).toBe(ENV_NAME);
    expect(useDeployEnvStore().getAppEnvSelection(`${SPACE}:${APP_NAME}`)).toMatchObject({
      mode: 'single',
      currentEnv: ENV_NAME,
    });
  });
});
