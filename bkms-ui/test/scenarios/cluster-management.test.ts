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
 * 场景级测试：空间设置 / 集群管理（ROUTES 未收录）
 * V = 6（空间 Token 开关下菜单和直达路由、移除交由后端校验、批量接入、已接入项不接受键盘选择、内联 Token 提交）。
 * 模拟空间、开关、路由上下文、集群管理 API 和命令式确认弹窗；真实菜单解析与表单交互。
 */
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@testing-library/vue';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import CustomRouterComponent from '~/components/custom-router-component.vue';
import { getBasicMenuList } from '~/composables/use-router-menu';

import { i18nGlobalMocks } from '../helpers/mock-i18n';
import { installVxeShims } from '../helpers/mock-table';
import { MockedApiError } from '../helpers/mocked-api-error';

const mocks = vi.hoisted(() => ({
  features: { enableWorkspaceClusterToken: true },
  infoBox: vi.fn<(options: { beforeClose: (action: string) => boolean | Promise<boolean> }) => void>(),
  listCandidates: vi.fn(),
  listTokens: vi.fn(),
  listClusters: vi.fn(),
  registerClusters: vi.fn(),
  removeCluster: vi.fn(),
  switchToken: vi.fn(),
}));

vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('~/modules/i18n', () => ({ i18n: { global: { t: (key: string) => key } } }));
vi.mock('vue-router', async () => {
  const { createRouterMock } = await import('../helpers/mock-router');
  return createRouterMock({
    route: {
      name: 'basicItem',
      path: '/ws-1/basic/clusters',
      params: { space: 'ws-1', menuName: 'clusters' },
      meta: { menuId: 'BASIC' },
    },
  });
});
vi.mock('~/stores/space', () => ({
  useSpaceStore: () => ({ currentSpace: 'ws-1', workspaceDetail: { bkSystems: {} } }),
}));
vi.mock('~/stores/frontend-features', () => ({ useFrontendFeaturesStore: () => mocks.features }));
// 集群页通过 useUserSearch 读取 user store（多租户判断），mock 掉以避免依赖 Pinia
vi.mock('~/stores/user', () => ({ useUserStore: () => ({ tenantId: '' }) }));
vi.mock('~/api/modules/v1/cluster-tokens', () => ({
  ClusterTokensService: { listClusterTokens: mocks.listTokens },
}));
vi.mock('~/api/modules/v1/workspace-clusters', () => ({
  WorkspaceClustersService: {
    listClusterCandidates: mocks.listCandidates,
    listWorkspaceClusters: mocks.listClusters,
    registerClusters: mocks.registerClusters,
    removeWorkspaceCluster: mocks.removeCluster,
    switchClusterToken: mocks.switchToken,
  },
}));
vi.mock('@blueking/table', async () => (await import('../helpers/mock-table')).tableMockFactory());
vi.mock('bkui-vue', async importOriginal => ({
  ...(await importOriginal<object>()),
  InfoBox: mocks.infoBox,
  Message: vi.fn(),
}));

const currentToken = { id: 'token-1', isDefault: true, masked: 'bkt-****abcd', clusterCount: 1 };
const cluster = {
  clusterID: 'BCS-K8S-1',
  clusterName: '在用集群',
  envs: [
    { id: 'env-1', name: 'test', displayName: '测试环境' },
    { id: 'env-2', name: 'prod', displayName: '生产环境' },
  ],
  check: { status: 'unchecked' },
  creator: 'tester',
  createdAt: '2026-01-01T00:00:00Z',
  token: null,
};

beforeAll(() => {
  installVxeShims();
  Element.prototype.scrollIntoView = vi.fn();
  // Token 卡片布局使用 useElementSize，需要 ResizeObserverEntry 的 contentRect。
  vi.stubGlobal(
    'ResizeObserver',
    class {
      constructor(private readonly callback: ResizeObserverCallback) {}

      disconnect() {}

      observe(target: Element) {
        const contentRect = target.getBoundingClientRect();
        this.callback(
          [{ target, contentRect, borderBoxSize: [], contentBoxSize: [], devicePixelContentBoxSize: [] }],
          this,
        );
      }

      unobserve() {}
    },
  );
});

beforeEach(() => {
  vi.clearAllMocks();
  mocks.features.enableWorkspaceClusterToken = true;
  mocks.listTokens.mockResolvedValue([]);
  mocks.listClusters.mockResolvedValue([]);
  mocks.switchToken.mockResolvedValue({});
});

describe('集群管理：批量接入', () => {
  it('当用户选择两个待接入集群时，应使用预选的默认 Token ID 批量提交', async () => {
    mocks.listTokens.mockResolvedValue([{ id: 'token-2', masked: 'bkt-****7890', isDefault: false }, currentToken]);
    mocks.listCandidates.mockResolvedValue([
      { clusterID: 'BCS-K8S-2', clusterName: '待接入集群甲', registered: false, type: 'single' },
      { clusterID: 'BCS-K8S-3', clusterName: '待接入集群乙', registered: false, type: 'single' },
    ]);
    mocks.registerClusters.mockResolvedValue([]);
    renderDirectRoute();

    const attach = await screen.findByRole('button', { name: '接入集群' });
    expect(mocks.listCandidates).not.toHaveBeenCalled();
    await userEvent.click(attach);
    expect(mocks.listCandidates).toHaveBeenCalledExactlyOnceWith({ workspaceID: 'ws-1' });
    expect(await screen.findByRole('button', { name: '集群 Token' })).toHaveTextContent(currentToken.masked);

    await userEvent.click(await screen.findByPlaceholderText('请选择'));
    await userEvent.click(await screen.findByText('待接入集群甲 (BCS-K8S-2)'));
    await userEvent.click(await screen.findByText('待接入集群乙 (BCS-K8S-3)'));
    await userEvent.click(screen.getByText('集群 Token', { exact: true }));
    await userEvent.click(screen.getByRole('button', { name: '接入' }));

    await waitFor(() =>
      expect(mocks.registerClusters).toHaveBeenCalledExactlyOnceWith({
        workspaceID: 'ws-1',
        clusterIDs: ['BCS-K8S-2', 'BCS-K8S-3'],
        tokenID: currentToken.id,
      }),
    );
  });

  it('当鼠标悬停已接入集群时，回车不应将其加入待接入选择', async () => {
    mocks.listTokens.mockResolvedValue([currentToken]);
    mocks.listCandidates.mockResolvedValue([
      { clusterID: 'BCS-K8S-1', clusterName: '已接入集群甲', registered: true, type: 'single' },
    ]);
    renderDirectRoute();

    await userEvent.click(await screen.findByRole('button', { name: '接入集群' }));
    await userEvent.click(await screen.findByPlaceholderText('请选择'));
    const search = await screen.findByPlaceholderText('请输入关键字');
    await waitFor(() => expect(search).toHaveFocus());
    await userEvent.hover(await screen.findByText('已接入集群甲 (BCS-K8S-1)'));
    await userEvent.keyboard('{Enter}');

    expect(screen.getByRole('button', { name: '接入' })).toBeDisabled();
    expect(screen.getByPlaceholderText('请选择')).toBeInTheDocument();
  });
});

describe('集群管理：移除集群', () => {
  it('当用户确认移除在用集群时，应提交请求由后端判定', async () => {
    mocks.listClusters.mockResolvedValue([cluster]);
    mocks.removeCluster.mockRejectedValue(new MockedApiError('集群仍被环境使用'));
    renderDirectRoute();

    await userEvent.click(await screen.findByRole('button', { name: '移除' }));
    expect(mocks.infoBox).toHaveBeenCalledOnce();
    expect(mocks.removeCluster).not.toHaveBeenCalled();
    expect(await mocks.infoBox.mock.calls[0][0].beforeClose('confirm')).toBe(false);

    expect(mocks.removeCluster).toHaveBeenCalledWith({ workspaceID: 'ws-1', clusterID: 'BCS-K8S-1' });
    expect(screen.getByText('在用集群')).toBeInTheDocument();
  });
});

describe('集群管理：更换集群 Token', () => {
  it('当用户在下拉框确认新 Token 时，应等保存后才提交且只发送明文参数', async () => {
    mocks.listTokens.mockResolvedValue([currentToken]);
    mocks.listClusters.mockResolvedValue([{ ...cluster, token: currentToken }]);
    renderDirectRoute();

    async function enterNewToken() {
      await userEvent.click(await screen.findByRole('button', { name: '更换 Token' }));
      await userEvent.click(await screen.findByRole('button', { name: '集群 Token' }));
      await userEvent.click(await screen.findByRole('button', { name: '新建 Token' }));
      await userEvent.type(await screen.findByPlaceholderText('请输入'), 'bkt-example-token');
      await userEvent.click(screen.getByRole('button', { name: '确定' }));
      expect(screen.getByRole('button', { name: '保存' })).toBeEnabled();
    }

    await enterNewToken();
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    await waitFor(() => expect(screen.queryByRole('button', { name: '保存' })).not.toBeInTheDocument());
    expect(mocks.switchToken).not.toHaveBeenCalled();

    await enterNewToken();
    await userEvent.click(screen.getByRole('button', { name: '保存' }));
    await waitFor(() => expect(mocks.switchToken).toHaveBeenCalledOnce());
    expect(mocks.switchToken).toHaveBeenCalledWith({
      workspaceID: 'ws-1',
      clusterID: 'BCS-K8S-1',
      token: 'bkt-example-token',
    });
    await waitFor(() => expect(mocks.listClusters).toHaveBeenCalledTimes(2));
  });

  it('当新 Token 为空时点击确定，应标出必填且不启用保存', async () => {
    mocks.listTokens.mockResolvedValue([currentToken]);
    mocks.listClusters.mockResolvedValue([{ ...cluster, token: currentToken }]);
    renderDirectRoute();

    await userEvent.click(await screen.findByRole('button', { name: '更换 Token' }));
    await userEvent.click(await screen.findByRole('button', { name: '集群 Token' }));
    await userEvent.click(await screen.findByRole('button', { name: '新建 Token' }));
    await userEvent.click(screen.getByRole('button', { name: '确定' }));

    await waitFor(() => expect(document.querySelector('.bk-form-item.is-error')).toBeTruthy());
    expect(document.querySelector('.bk-form-error-tips')).toBeTruthy();
    expect(screen.getByPlaceholderText('请输入')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '保存' })).toBeDisabled();
    expect(mocks.switchToken).not.toHaveBeenCalled();
  });
});

function menuKeys() {
  return getBasicMenuList().flatMap(item => ('children' in item ? item.children.map(child => child.key) : [item.key]));
}

function renderDirectRoute() {
  render(CustomRouterComponent, {
    global: { mocks: i18nGlobalMocks, directives: { 'bk-authority': {}, 'bk-tooltips': {} } },
  });
}

describe('集群管理：按空间 Token 开关开放入口', () => {
  it('当空间登记集群 Token 时，应在发布策略上方提供集群管理并支持直达', async () => {
    const keys = menuKeys();
    expect(keys[keys.indexOf('releaseStrategies') - 1]).toBe('clusters');

    renderDirectRoute();

    expect(await screen.findByText('空间还没有接入集群')).toBeInTheDocument();
    expect(mocks.listTokens).toHaveBeenCalledWith({ workspaceID: 'ws-1' });
    expect(mocks.listClusters).toHaveBeenCalledWith({ workspaceID: 'ws-1' });
  });

  it('当集群 Token 由平台提供时，应隐藏集群管理且直达时不调用接口', () => {
    const enabledKeys = menuKeys();
    mocks.features.enableWorkspaceClusterToken = false;
    expect(menuKeys()).toEqual(enabledKeys.filter(key => key !== 'clusters'));

    renderDirectRoute();

    expect(screen.queryByRole('button', { name: '接入集群' })).not.toBeInTheDocument();
    expect(mocks.listTokens).not.toHaveBeenCalled();
    expect(mocks.listClusters).not.toHaveBeenCalled();
  });
});
