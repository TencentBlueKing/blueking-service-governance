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

/**
 * 场景级测试：新建标准环境的集群资源（S9 补充）
 * 空间 Token 有已接入集群 / 空间 Token 无已接入集群 / 平台 Token 沿用项目集群 → V = 3。
 * 模拟接口、路由及空间配置；选择器按 list 与 extension 契约渲染。
 */
import userEvent from '@testing-library/user-event';
import { render, screen } from '@testing-library/vue';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import CreateEnv from '~/pages/env/create-env.vue';

import { i18nGlobalMocks, I18nTStub } from '../helpers/mock-i18n';

const mocks = vi.hoisted(() => ({
  features: { enableWorkspaceClusterToken: true },
  listBcsClusters: vi.fn(),
  listCandidates: vi.fn(),
  push: vi.fn(),
}));

vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('vue-router', async () => {
  const { createRouterMock } = await import('../helpers/mock-router');
  return createRouterMock({ push: mocks.push });
});
vi.mock('~/stores/space', () => ({ useSpaceStore: () => ({ currentSpace: 'ws-1' }) }));
vi.mock('~/stores/frontend-features', () => ({ useFrontendFeaturesStore: () => mocks.features }));
vi.mock('~/api/modules/bkmsserver', () => ({
  ApiServerService: { ListClustersByProject: mocks.listBcsClusters },
}));
vi.mock('~/api/modules/v1', () => ({
  BkintegrationsBkmonitorService: { listApms: vi.fn().mockResolvedValue({ results: [] }) },
  EnvService: {},
  WorkspaceClustersService: { listClusterCandidates: mocks.listCandidates },
  WorkspaceService: {
    getWorkspace: vi.fn().mockResolvedValue({ bkSystems: { bkBCSProjectCode: 'demo', bkBCSProjectID: 'project-1' } }),
  },
}));
vi.mock('~/pages/env/components/project-selector/project-selector.vue', () => ({
  default: { template: '<div />' },
}));

const candidates = [
  { clusterID: 'BCS-K8S-1', clusterName: '已登记集群', registered: true, type: 'single' },
  { clusterID: 'BCS-K8S-2', clusterName: '尚未登记集群', registered: false, type: 'single' },
];

beforeAll(() => {
  // bkui popover 用 HTMLDocument 判断节点，jsdom 没有这个全局
  (globalThis as Record<string, unknown>).HTMLDocument = Document;
});

beforeEach(() => {
  vi.clearAllMocks();
  mocks.features.enableWorkspaceClusterToken = true;
  mocks.listCandidates.mockResolvedValue(candidates);
  mocks.listBcsClusters.mockResolvedValue([{ id: 'BCS-K8S-3', name: '容器项目集群', type: 'single' }]);
});

async function openDrawer() {
  const drawer = render(CreateEnv, {
    props: { isShow: false },
    global: {
      mocks: i18nGlobalMocks,
      components: { 'i18n-t': I18nTStub },
      stubs: {
        EnvCategoryDescription: true,
        ClusterSelector: {
          props: ['list'],
          template: `<div>
            <ul v-for="group in list" :key="group.type">
              <li v-for="cluster in group.list" :key="cluster.id">{{ cluster.name }}</li>
            </ul>
            <slot name="extension" />
          </div>`,
        },
        NamespaceSelector: true,
      },
    },
  });
  await drawer.rerender({ isShow: true });
}

describe('新建环境：按空间 Token 开关选择集群', () => {
  it('当空间登记集群 Token 时，应只提供已接入集群和接入入口', async () => {
    await openDrawer();

    expect(await screen.findByText('已登记集群')).toBeInTheDocument();
    expect(screen.queryByText('尚未登记集群')).not.toBeInTheDocument();
    expect(mocks.listCandidates).toHaveBeenCalledWith({ workspaceID: 'ws-1' });
    expect(mocks.listBcsClusters).not.toHaveBeenCalled();

    await userEvent.click(screen.getByText('接入集群', { exact: true }));
    expect(mocks.push).toHaveBeenCalledWith({ name: 'basicItem', params: { space: 'ws-1', menuName: 'clusters' } });
  });

  it('当空间登记集群 Token 且没有已接入集群时，应引导用户到集群管理', async () => {
    mocks.listCandidates.mockResolvedValue(candidates.slice(1));
    await openDrawer();

    await userEvent.click(await screen.findByText('去接入'));
    expect(mocks.push).toHaveBeenCalledWith({ name: 'basicItem', params: { space: 'ws-1', menuName: 'clusters' } });
  });

  it('当集群 Token 由平台提供时，应继续提供容器项目集群', async () => {
    mocks.features.enableWorkspaceClusterToken = false;
    await openDrawer();

    expect(await screen.findByText('容器项目集群')).toBeInTheDocument();
    expect(mocks.listCandidates).not.toHaveBeenCalled();
    expect(screen.queryByText('接入集群', { exact: true })).not.toBeInTheDocument();
  });
});
