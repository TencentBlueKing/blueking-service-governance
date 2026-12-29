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

import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import MultiEnvInstanceTable from '~/pages/application/detail/deploy/instance-list/multi-env-instance-table.vue';

import type { AppDeployedEnvOutputObj } from '~/@types/v1/app';
import type { BatchReleaseProgressOutputObj } from '~/@types/v1/deploy';

const mocks = vi.hoisted(() => ({
  app: { appID: 'app-1', appType: 'trpc' },
  env: { selectedEnvs: ['dev', 'test', 'prod'], envList: [] },
  progress: vi.fn(),
}));
vi.mock('~/stores/app-detail', async () => {
  const { reactive } = await import('vue');
  mocks.app = reactive(mocks.app);
  return { useAppDetail: () => mocks.app };
});
vi.mock('~/stores/deploy-env', async () => {
  const { reactive } = await import('vue');
  mocks.env = reactive(mocks.env);
  return { useDeployEnvStore: () => mocks.env };
});
vi.mock('~/composables/use-space-role-permission', () => ({
  useSpaceRolePermission: () => ({ getPermission: () => ({ allowed: true, loading: false, message: '' }) }),
}));
vi.mock('~/api/modules/v1', () => ({
  AppService: {},
  DeployService: { getBatchReleaseProgress: mocks.progress },
}));
vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('~/pages/application/detail/deploy/instance-list/composables/use-instance-list-controller', () => ({
  useInstanceListController: () => ({ instanceActions: {}, canAdjustWeight: false, canGrayDeploy: false }),
}));
vi.mock('~/pages/application/detail/deploy/instance-list/components/instance-table.vue', () => ({
  default: {
    name: 'InstanceTableStub',
    props: ['envName', 'deployStatus', 'canaryProgress'],
    template: '<div />',
  },
}));
vi.mock('~/pages/application/detail/deploy/instance-list/components/instance-actions-host.vue', () => ({
  default: { template: '<div />' },
}));
vi.mock('~/pages/application/detail/deploy/instance-list/components/instance-batch-toolbar.vue', () => ({
  default: { template: '<div />' },
}));
vi.mock('~/components/skeleton/skeleton.vue', () => ({ default: { template: '<div><slot /></div>' } }));

const progress = (currentBatchIndex: number, status = 'deploying'): BatchReleaseProgressOutputObj => ({
  status,
  currentBatchIndex,
  batches: Array.from({ length: 5 }, () => ({ target: '20%' })),
});

function renderTables(deployStatuses: AppDeployedEnvOutputObj[] = [{ name: 'dev', deployStatus: 'deploying' }]) {
  return mount(MultiEnvInstanceTable, {
    props: { deployStatuses, requestableEnvNames: ['dev', 'test', 'prod'] },
    global: { mocks: { $t: (key: string) => key } },
  });
}

beforeEach(() => {
  mocks.progress.mockReset().mockResolvedValue(null);
  mocks.app.appID = 'app-1';
  mocks.app.appType = 'trpc';
  mocks.env.selectedEnvs = ['dev', 'test', 'prod'];
});

describe('多环境标题栏灰度发布状态', () => {
  it('仅查询已选且默认泳道部署中的环境，各环境独立传递批次进度', async () => {
    mocks.progress.mockImplementation(async ({ envName }: { envName: string }) =>
      envName === 'dev' ? progress(1) : null,
    );
    const wrapper = renderTables([
      { name: 'dev', deployStatus: 'failed', trafficLaneName: 'lane-a' },
      { name: 'dev', deployStatus: 'deploying' },
      { name: 'test', deployStatus: 'deploying' },
      { name: 'prod', deployStatus: 'deployed' },
      { name: 'unselected', deployStatus: 'deploying' },
    ]);
    await flushPromises();
    expect(mocks.progress.mock.calls.map(([params]) => params.envName)).toEqual(['dev', 'test']);
    expect(mocks.progress).toHaveBeenCalledWith({ appID: 'app-1', envName: 'dev' }, { interceptorErr: false });
    const tables = wrapper.findAllComponents({ name: 'InstanceTableStub' });
    expect(tables[0].props('canaryProgress')).toEqual({ currentBatch: 2, totalBatches: 5 });
    expect(tables[1].props('canaryProgress')).toBeNull();
    expect(tables[1].props('deployStatus')).toBe('deploying');
    expect(tables[2].props('deployStatus')).toBe('deployed');
    wrapper.unmount();
  });

  it('随部署状态轮询更新批次，回查期间保留原进度，进入终态后清除', async () => {
    mocks.progress.mockResolvedValueOnce(progress(1));
    const wrapper = renderTables();
    await flushPromises();
    const table = wrapper.findAllComponents({ name: 'InstanceTableStub' })[0];
    let resolve!: (value: BatchReleaseProgressOutputObj) => void;
    mocks.progress.mockImplementationOnce(() => new Promise(done => (resolve = done)));
    await wrapper.setProps({ deployStatuses: [{ name: 'dev', deployStatus: 'deploying' }] });
    expect(table.props('canaryProgress')).toEqual({ currentBatch: 2, totalBatches: 5 });
    resolve(progress(2));
    await flushPromises();
    expect(table.props('canaryProgress')).toEqual({ currentBatch: 3, totalBatches: 5 });
    await wrapper.setProps({ deployStatuses: [{ name: 'dev', deployStatus: 'deployed' }] });
    expect(table.props('canaryProgress')).toBeNull();
    expect(mocks.progress).toHaveBeenCalledTimes(2);
    wrapper.unmount();
  });

  it('切换应用后丢弃迟到响应，不继承同名环境的旧进度', async () => {
    let resolve!: (value: BatchReleaseProgressOutputObj) => void;
    mocks.progress.mockImplementationOnce(() => new Promise(done => (resolve = done)));
    const wrapper = renderTables();
    mocks.app.appID = 'app-2';
    await flushPromises();
    resolve(progress(1));
    await flushPromises();
    expect(mocks.progress).toHaveBeenLastCalledWith({ appID: 'app-2', envName: 'dev' }, { interceptorErr: false });
    expect(wrapper.findAllComponents({ name: 'InstanceTableStub' })[0].props('canaryProgress')).toBeNull();
    wrapper.unmount();
  });

  it.each([null, progress(1, 'deployed'), progress(1, 'failed'), new Error('查询失败')])(
    '无进行中的分批发布或查询失败时，保持普通部署状态',
    async response => {
      if (response instanceof Error) mocks.progress.mockRejectedValue(response);
      else mocks.progress.mockResolvedValue(response);
      const wrapper = renderTables();
      await flushPromises();
      const table = wrapper.findAllComponents({ name: 'InstanceTableStub' })[0];
      expect(table.props('canaryProgress')).toBeNull();
      expect(table.props('deployStatus')).toBe('deploying');
      wrapper.unmount();
    },
  );
});
