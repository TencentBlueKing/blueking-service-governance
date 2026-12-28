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

import { defineComponent, h } from 'vue';

/**
 * 场景级测试：构建管理（路径清单见 docs/vitest/guides/TEST_SCENARIOS_ROUTES.md S18）
 *
 * V = 11：tRPC 和 Helm 保留、清除、切换或回填空间凭证，制品页跳转后修正并保存镜像、禁用构建、打开执行配置。
 *
 * 说明：构建历史为列表（vxe），本场景聚焦「构建入口」的判定与弹层；
 * CodeRevisionField 为重型子件，使用与宿主 wiring 对齐的契约 stub；FlexRow 仅保留 left 插槽。
 */
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@testing-library/vue';
import { createPinia } from 'pinia';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';

import { i18nGlobalMocks } from '../helpers/mock-i18n';
import { installVxeShims } from '../helpers/mock-table';

/* eslint-disable vue/one-component-per-file -- 场景测试需多个 defineComponent 桩组件分别 stub 重型子件 */
// 页面含 vxe 构建历史表格，需先装垫片（同 S14/S9）
vi.mock('@blueking/table', async () => {
  const { tableMockFactory } = await import('../helpers/mock-table');
  return tableMockFactory();
});

beforeAll(() => {
  installVxeShims();
});

const harness = vi.hoisted(() => ({
  sourceType: 'imageRegistry' as string,
  pendingBuilderSource: null as null | string,
  consumePendingBuilderSource: vi.fn(),
  fetchAppDetail: vi.fn(),
  updateBuildConfig: vi.fn().mockResolvedValue({}),
}));

vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('vue-router', async () => {
  const { createRouterMock } = await import('../helpers/mock-router');
  return createRouterMock({
    route: { path: '/ws-1/app/app-a/detail/app-build', name: 'app-build', params: { space: 'ws-1' } },
  });
});
vi.mock('~/api/modules/v1', async () => {
  const { createAnyServiceMock } = await import('../helpers/mock-service');
  return {
    BuildsService: {
      listBuildRecords: vi.fn().mockResolvedValue({ results: [] }),
      updateBuildConfig: harness.updateBuildConfig,
    },
    BkintegrationsBkciService: createAnyServiceMock('BkintegrationsBkciService'),
  };
});
vi.mock('~/api/modules/bkmsserver', async () => {
  const { createAnyServiceMock } = await import('../helpers/mock-service');
  // 页面经 use-recommend-tag 拉取推荐镜像 tag，需 mock 否则发起真实请求
  return { ApiServerService: createAnyServiceMock('ApiServerService') };
});
vi.mock('~/stores/app-detail', () => ({
  useAppDetail: () => ({
    appID: 'app-a',
    appType: 'trpc',
    loading: false,
    pendingBuilderSource: harness.pendingBuilderSource,
    consumePendingBuilderSource: harness.consumePendingBuilderSource,
    fetchAppDetail: harness.fetchAppDetail,
    appDetail: { buildConfig: { sourceType: harness.sourceType } },
    updateAppName: vi.fn(),
    updateAppID: vi.fn(),
  }),
}));
beforeEach(() => {
  vi.clearAllMocks();
  harness.sourceType = 'imageRegistry';
  harness.pendingBuilderSource = null;
});

async function renderPage() {
  const { default: buildManagement } = await import('~/pages/application/detail/app-build/build-management.vue');
  const options = {
    global: {
      plugins: [createPinia()],
      mocks: i18nGlobalMocks,
      stubs: {
        CodeRevisionField: defineComponent({
          name: 'CodeRevisionFieldStub',
          setup(_, { expose }) {
            expose({
              containsTarget: () => false,
              dismissIfOutside: () => undefined,
              hidePopover: () => undefined,
              prepare: (preferred = '') => preferred,
              reset: () => undefined,
            });
            return () => h('div', { 'data-testid': 'code-revision-field' });
          },
        }),
        FlexRow: defineComponent({
          name: 'FlexRowStub',
          setup(_, { slots }) {
            return () => h('div', slots.left?.());
          },
        }),
      },
    },
  };
  return render(buildManagement as never, options as never);
}

describe('构建管理：构建入口按镜像来源分发', () => {
  it.each(
    ['tRPC', 'Helm'].flatMap(type => ['保留', '清除', '切换为空间', '回填空间'].map(action => ({ type, action }))),
  )('当用户在 $type 基本信息中$action镜像凭证时，应按选择保存并刷新详情', async ({ type, action }) => {
    const isHelm = type === 'Helm';
    const { default: info } = isHelm
      ? await import('~/pages/application/detail/base-info/helm/helm-info.vue')
      : await import('~/pages/application/detail/base-info/trpc/trpc-info.vue');
    const user = userEvent.setup();
    const savedWorkspace = action === '回填空间';
    const image = {
      name: 'registry.example.com/team/app',
      username: 'reader',
      ...(savedWorkspace ? { useWorkspaceCredential: true } : {}),
    };
    harness.fetchAppDetail.mockResolvedValue({
      ...(isHelm ? { type: 'helm' } : { type: 'bkmsApp', framework: 'trpc', language: 'python' }),
      buildConfig: { sourceType: 'imageRegistry', imageBuildConfig: image },
    });
    const infoOptions = {
      global: {
        plugins: [createPinia()],
        mocks: i18nGlobalMocks,
        stubs: {
          BkmsContent: {
            props: ['title'],
            template: '<div><button @click="$emit(\'edit\')">{{ title }}</button><slot /></div>',
          },
          FieldItem: { props: ['value'], template: '<span><slot name="value">{{ value }}</slot></span>' },
          HelmSourceConfigSideslider: true,
          DeleteAppDialog: true,
        },
      },
    };
    render(info as never, infoOptions as never);
    expect(await screen.findByText(image.name)).toBeVisible();
    if (!isHelm) expect(screen.getByText('tRPC · Python')).toBeVisible();

    expect(screen.getByText(savedWorkspace ? '空间仓库凭证' : '自定义凭证')).toBeVisible();
    expect(!!screen.queryByText(image.username)).toBe(!savedWorkspace);
    expect(screen.getByText('镜像仓库')).toBeVisible();
    await user.click(screen.getByRole('button', { name: '复制' }));
    expect(await navigator.clipboard.readText()).toBe(image.name);
    await user.click(screen.getByRole('button', { name: '构建配置' }));
    if (action === '清除') await user.clear(await screen.findByDisplayValue(image.username));

    if (action === '切换为空间') {
      expect(await screen.findByDisplayValue(image.username)).toBeVisible();
      await user.click(await screen.findByRole('radio', { name: '使用空间仓库凭证' }));
      expect(screen.queryByDisplayValue(image.username)).not.toBeInTheDocument();
    }

    await user.click(await screen.findByRole('button', { name: isHelm ? '确定' : '保存' }));
    await waitFor(() => expect(harness.fetchAppDetail).toHaveBeenCalledTimes(2));
    const expected = {
      name: image.name,
      useWorkspaceCredential: savedWorkspace || action === '切换为空间',
      ...(action === '保留' ? { username: image.username } : {}),
      ...(action === '清除' ? { username: '', password: '' } : {}),
    };
    const request = { appID: 'app-a', sourceType: 'imageRegistry', image: expected, tagConfig: null };
    expect(harness.updateBuildConfig.mock.calls[0]).toStrictEqual(
      isHelm ? [request] : [request, { validateCode: false }],
    );
  });

  it('当用户从制品页进入镜像配置并修正路径时，应只提交镜像仓库配置', async () => {
    harness.sourceType = 'pipeline';
    harness.pendingBuilderSource = 'imageRegistry';
    await renderPage();
    const input = await screen.findByPlaceholderText(/请输入镜像仓库/);
    await userEvent.type(input, 'registry.example.com:5000/team/app!');
    await userEvent.click(await screen.findByRole('button', { name: '保存' }));
    expect(await screen.findByText(/镜像路径只能包含字母/)).toBeInTheDocument();
    expect(harness.updateBuildConfig).not.toHaveBeenCalled();

    const name = 'registry.example.com:5000/team/App';
    await userEvent.clear(input);
    await userEvent.type(input, name);
    expect(harness.consumePendingBuilderSource).toHaveBeenCalledOnce();
    await userEvent.click(await screen.findByRole('button', { name: '保存' }));
    await waitFor(() =>
      expect(harness.updateBuildConfig).toHaveBeenCalledWith(
        { appID: 'app-a', sourceType: 'imageRegistry', image: { name, useWorkspaceCredential: true }, tagConfig: null },
        { validateCode: false },
      ),
    );
    expect(harness.fetchAppDetail).toHaveBeenCalledOnce();
  });

  it('当用户查看镜像仓库来源的应用时，应禁用执行构建', async () => {
    await renderPage();
    await waitFor(() => expect(screen.getByRole('button', { name: '执行构建' })).toBeInTheDocument());
    expect(screen.getByRole('button', { name: '执行构建' })).toBeDisabled();
  });

  it('当用户对代码仓库来源的应用点击执行构建时，应弹出执行配置', async () => {
    harness.sourceType = 'codeRepository';
    await renderPage();
    const button = await screen.findByRole('button', { name: '执行构建' });
    expect(button).toBeEnabled();
    await userEvent.click(button);
    // Popover 内容在点击后异步渲染，全量并行下可能超过 waitFor 默认 1s
    await waitFor(() => expect(screen.getByText('执行配置')).toBeInTheDocument(), { timeout: 5000 });
  });
});
