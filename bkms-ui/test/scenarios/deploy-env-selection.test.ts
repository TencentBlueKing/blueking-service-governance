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
import { render, screen, waitFor, within } from '@testing-library/vue';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { useRoute } from 'vue-router';
import DeployPage from '~/pages/application/detail/deploy/deploy.vue';
import { useAppDetail } from '~/stores/app-detail';
import { useDeployEnvStore } from '~/stores/deploy-env';

import { i18nGlobalMocks, I18nTStub } from '../helpers/mock-i18n';

const environments = ['dev', 'test', 'prod'].map(name => ({
  id: name,
  name,
  displayName: name.toUpperCase(),
  kind: 'standard',
  type: 'test',
  status: 'Ready',
}));
const mocks = vi.hoisted(() => ({ list: vi.fn(), refreshInstances: vi.fn() }));

vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('vue-router', async () => {
  const { reactive } = await import('vue');
  const route = reactive({ params: { space: 'ws-1', name: 'app-a' }, query: { activeTab: 'instance' } });
  return {
    useRoute: () => route,
    useRouter: () => ({
      replace: async ({ query }: { query: typeof route.query }) => {
        route.query = query;
      },
    }),
  };
});
vi.mock('~/stores/space', () => ({ useSpaceStore: () => ({ currentSpace: 'ws-1' }) }));
vi.mock('~/api/modules/v1', () => ({
  EnvService: { listFeatureEnvs: vi.fn().mockResolvedValue([]), listAppEnvs: mocks.list },
  AppSpecService: { getEnvEffectiveAppSpecResources: vi.fn().mockResolvedValue(null) },
}));
vi.mock('~/api/modules/v1/app', () => ({
  AppService: { getAppDeployStatuses: vi.fn().mockResolvedValue([]) },
}));
vi.mock('~/api/modules/v1/env', () => ({
  EnvService: { listAppEnvs: mocks.list },
}));
vi.mock('~/pages/application/detail/deploy/use-deploy', () => ({
  useDeployAPIs: () => ({ listLatestDeployRecords: vi.fn().mockResolvedValue(null) }),
}));
vi.mock('~/pages/application/detail/deploy/overview/deploy-overview.vue', () => ({
  default: { template: '<div />' },
}));
vi.mock('~/pages/application/detail/deploy/instance-list/instance-list.vue', () => ({
  default: { template: '<div />' },
}));
vi.mock('~/pages/application/detail/deploy/instance-list/multi-env-instance-table.vue', () => ({
  default: {
    setup: () => ({ handleRefreshAll: mocks.refreshInstances }),
    template: '<div data-testid="multi-env-instances" />',
  },
}));
vi.mock('~/pages/application/detail/deploy/deploy-event.vue', () => ({
  default: { template: '<div id="deploy-inline-env-select" />' },
}));
vi.mock('~/pages/application/detail/deploy/deploy-history.vue', () => ({
  default: { template: '<div id="deploy-inline-env-select" />' },
}));
vi.mock('~/pages/application/components/topo/index.vue', () => ({ default: { template: '<div />' } }));
vi.mock('~/pages/application/detail/deploy/instance-list/scale-instance.vue', () => ({
  default: { template: '<div />' },
}));
vi.mock('~/pages/application/detail/deploy/instance-list/full-update.vue', () => ({
  default: { template: '<div />' },
}));
vi.mock('~/pages/application/detail/deploy/quickly-deploy.vue', () => ({ default: { template: '<div />' } }));
vi.mock('~/pages/application/detail/deploy/cross-env-deploy.vue', () => ({
  default: {
    props: ['isShow', 'initialEnvNames'],
    emits: ['deployed', 'update:isShow'],
    template: `<div v-if="isShow" data-testid="cross-env-sidebar">
      <span>{{ initialEnvNames.join(',') }}</span>
      <button @click="$emit('update:isShow', false); $emit('deployed', ['test', 'prod'])">关闭成功部署侧栏</button>
    </div>`,
  },
}));
vi.mock('~/pages/application/detail/deploy/create-feature-env.vue', () => ({ default: { template: '<div />' } }));
vi.mock('~/pages/application/detail/deploy/feature-env-sideslider.vue', () => ({ default: { template: '<div />' } }));
vi.mock('~/pages/application/detail/deploy/remove-deploy.vue', () => ({ default: { template: '<div />' } }));
vi.mock('~/pages/application/detail/deploy/env-var-precheck-dialog.vue', () => ({
  default: { template: '<div />' },
}));
vi.mock('~/pages/application/detail/components/view-build-log/index.vue', () => ({
  default: { template: '<div />' },
}));

beforeEach(() => {
  vi.clearAllMocks();
  mocks.list.mockResolvedValue(environments);
  localStorage.clear();
  setActivePinia(createPinia());
  const appStore = useAppDetail();
  appStore.updateAppID('app-a');
  appStore.updateAppType('trpc');
  appStore.appDetail = { id: 'app-a' };
  useRoute().query = { activeTab: 'instance' };
});

async function renderPage() {
  return render(DeployPage, {
    global: {
      mocks: i18nGlobalMocks,
      components: { 'i18n-t': I18nTStub },
      stubs: {
        Select: true,
        Popover: {
          methods: { hide() {} },
          template: '<div><slot /><div data-testid="env-options"><slot name="content" /></div></div>',
        },
        OverflowTags: {
          props: ['tags'],
          template: '<div><slot v-for="(_, index) in tags" :index="index" /></div>',
        },
      },
      directives: { 'bk-tooltips': {} },
    },
  });
}

describe('部署环境选择：单环境与多环境独立记忆', () => {
  it('侧栏继承外部选择，有成功发起的部署并关闭后同步全部目标及刷新实例', async () => {
    const store = useDeployEnvStore();
    store.updateAppEnvSelection('ws-1:app-a', { mode: 'multi', currentEnv: 'dev', selectedEnvs: ['dev', 'test'] });
    await renderPage();
    await screen.findByText('PROD');
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    const sidebar = within(screen.getByTestId('cross-env-sidebar'));
    expect(sidebar.getByText('dev,test')).toBeInTheDocument();
    expect(store.selectedEnvs).toEqual(['dev', 'test']);
    expect(mocks.refreshInstances).not.toHaveBeenCalled();
    const listCallsBeforeClose = mocks.list.mock.calls.length;

    await userEvent.click(sidebar.getByRole('button', { name: '关闭成功部署侧栏' }));
    await waitFor(() => expect(store.selectedEnvs).toEqual(['test', 'prod']));
    expect(store.getAppEnvSelection('ws-1:app-a')).toMatchObject({
      mode: 'multi',
      currentEnv: 'dev',
      selectedEnvs: ['test', 'prod'],
    });
    await waitFor(() => expect(mocks.refreshInstances).toHaveBeenCalledTimes(1));
    expect(mocks.list.mock.calls.length).toBeGreaterThan(listCallsBeforeClose);
  });

  it.each(['topo', 'event', 'history'])('经过 %s 页签手动切换单环境后，返回实例列表恢复多选', async tab => {
    const store = useDeployEnvStore();
    store.updateAppEnvSelection('ws-1:app-a', { mode: 'multi', selectedEnvs: ['dev', 'test'] });
    await renderPage();
    await screen.findByText('PROD');
    expect(await screen.findByTestId('multi-env-instances')).toBeInTheDocument();
    expect(store.selectedEnvs).toEqual(['dev', 'test']);

    useRoute().query.activeTab = tab;
    await waitFor(() => expect(screen.queryByTestId('multi-env-instances')).not.toBeInTheDocument());
    await screen.findByText('PROD');
    const options = screen.getAllByTestId('env-options').find(node => within(node).queryByText('PROD'))!;
    await userEvent.click(within(options).getByText('PROD'));
    expect(store.currentEnv).toBe('prod');
    expect(store.getAppEnvSelection('ws-1:app-a')).toMatchObject({
      mode: 'multi',
      currentEnv: 'prod',
      selectedEnvs: ['dev', 'test'],
    });

    useRoute().query.activeTab = 'instance';
    await waitFor(() => expect(screen.getByTestId('multi-env-instances')).toBeInTheDocument());
    expect(store.selectedEnvs).toEqual(['dev', 'test']);
    expect(store.currentEnv).toBe('prod');

    useRoute().query.activeTab = tab;
    await waitFor(() => expect(screen.queryByTestId('multi-env-instances')).not.toBeInTheDocument());
    expect(store.currentEnv).toBe('prod');
  });
});
