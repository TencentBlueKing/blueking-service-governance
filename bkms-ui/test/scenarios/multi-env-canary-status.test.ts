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

import type { AppDeployedEnvOutputObj, BatchReleaseSummaryObj } from '~/@types/v1/app';

const mocks = vi.hoisted(() => ({
  app: { appID: 'app-1' },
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

const progress = (currentBatchIndex: number, totalBatches = 5): BatchReleaseSummaryObj => ({
  currentBatchIndex,
  totalBatches,
  batchPhase: 'updating',
});

function renderTables(deployStatuses: AppDeployedEnvOutputObj[]) {
  return mount(MultiEnvInstanceTable, {
    props: { deployStatuses, requestableEnvNames: ['dev', 'test', 'prod'] },
    global: { mocks: { $t: (key: string) => key } },
  });
}

beforeEach(() => {
  mocks.progress.mockReset();
  mocks.app.appID = 'app-1';
  mocks.env.selectedEnvs = ['dev', 'test', 'prod'];
});

describe('多环境标题栏灰度发布状态', () => {
  it('从已选环境的默认泳道读取批次摘要，各环境独立且不额外查询进度', async () => {
    const wrapper = renderTables([
      { name: 'dev', deployStatus: 'deploying', trafficLaneName: 'lane-a', batchRelease: progress(4) },
      { name: 'dev', deployStatus: 'deploying', trafficLaneName: '', batchRelease: progress(1) },
      { name: 'test', deployStatus: 'deploying', trafficLaneName: '' },
      { name: 'prod', deployStatus: 'deploying', trafficLaneName: '', batchRelease: progress(0, 1) },
      { name: 'unselected', deployStatus: 'deploying', trafficLaneName: '', batchRelease: progress(3) },
    ]);
    await flushPromises();
    expect(mocks.progress).not.toHaveBeenCalled();
    const tables = wrapper.findAllComponents({ name: 'InstanceTableStub' });
    expect(tables).toHaveLength(3);
    expect(tables[0].props('canaryProgress')).toEqual({ currentBatch: 2, totalBatches: 5 });
    expect(tables[1].props('canaryProgress')).toBeNull();
    expect(tables[1].props('deployStatus')).toBe('deploying');
    expect(tables[2].props('canaryProgress')).toEqual({ currentBatch: 1, totalBatches: 1 });
    wrapper.unmount();
  });

  it('部署状态不变时随列表摘要更新批次，结束后清除进度并恢复最新状态', async () => {
    const wrapper = renderTables([
      { name: 'dev', deployStatus: 'deploying', trafficLaneName: '', batchRelease: progress(1) },
    ]);
    const table = wrapper.findAllComponents({ name: 'InstanceTableStub' })[0];
    expect(table.props('canaryProgress')).toEqual({ currentBatch: 2, totalBatches: 5 });
    await wrapper.setProps({
      deployStatuses: [{ name: 'dev', deployStatus: 'deploying', trafficLaneName: '', batchRelease: progress(2) }],
    });
    expect(table.props('canaryProgress')).toEqual({ currentBatch: 3, totalBatches: 5 });
    await wrapper.setProps({
      deployStatuses: JSON.parse('[{"name":"dev","deployStatus":"deployed","trafficLaneName":"","batchRelease":null}]'),
    });
    expect(table.props('canaryProgress')).toBeNull();
    expect(table.props('deployStatus')).toBe('deployed');
    expect(mocks.progress).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it('较新的构建状态不覆盖仍在进行的分批发布摘要', async () => {
    const wrapper = renderTables([
      { name: 'dev', deployStatus: 'running', trafficLaneName: '', batchRelease: progress(1) },
    ]);
    const table = wrapper.findAllComponents({ name: 'InstanceTableStub' })[0];
    expect(table.props('canaryProgress')).toEqual({ currentBatch: 2, totalBatches: 5 });
    await wrapper.setProps({ deployStatuses: [{ name: 'dev', deployStatus: 'running', trafficLaneName: '' }] });
    expect(table.props('canaryProgress')).toBeNull();
    expect(table.props('deployStatus')).toBe('running');
    wrapper.unmount();
  });

  it.each([null, -1])('批次索引为 %s 时保留灰度状态但不显示批次数', currentBatchIndex => {
    const wrapper = renderTables(
      JSON.parse(
        JSON.stringify([
          {
            name: 'dev',
            deployStatus: 'deploying',
            trafficLaneName: '',
            batchRelease: { ...progress(0), currentBatchIndex },
          },
        ]),
      ),
    );
    expect(wrapper.findAllComponents({ name: 'InstanceTableStub' })[0].props('canaryProgress')).toEqual({
      currentBatch: null,
      totalBatches: 5,
    });
    wrapper.unmount();
  });

  it.each([null, undefined])('分批摘要为 %s 时保持普通部署状态', batchRelease => {
    const wrapper = renderTables(
      JSON.parse(JSON.stringify([{ name: 'dev', deployStatus: 'deploying', trafficLaneName: '', batchRelease }])),
    );
    const table = wrapper.findAllComponents({ name: 'InstanceTableStub' })[0];
    expect(table.props('canaryProgress')).toBeNull();
    expect(table.props('deployStatus')).toBe('deploying');
    wrapper.unmount();
  });

  it.each([0, undefined])('总批次数为 %s 时保留灰度状态但不显示批次数', totalBatches => {
    const wrapper = renderTables([
      { name: 'dev', deployStatus: 'deploying', trafficLaneName: '', batchRelease: { ...progress(1), totalBatches } },
    ]);
    expect(wrapper.findAllComponents({ name: 'InstanceTableStub' })[0].props('canaryProgress')).toEqual({
      currentBatch: null,
      totalBatches: 0,
    });
    wrapper.unmount();
  });

  it('取消选择环境后不保留该环境进度', async () => {
    const wrapper = renderTables([
      { name: 'dev', deployStatus: 'deploying', trafficLaneName: '', batchRelease: progress(1) },
    ]);
    mocks.env.selectedEnvs = ['test'];
    await flushPromises();
    const tables = wrapper.findAllComponents({ name: 'InstanceTableStub' });
    expect(tables).toHaveLength(1);
    expect(tables[0].props('envName')).toBe('test');
    expect(tables[0].props('canaryProgress')).toBeNull();
    wrapper.unmount();
  });
});
