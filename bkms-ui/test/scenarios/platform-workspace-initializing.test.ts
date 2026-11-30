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

import { render, screen } from '@testing-library/vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import PlatformWorkspace from '~/pages/platform/workspace/index.vue';

import { i18nGlobalMocks } from '../helpers/mock-i18n';

const listPlatWorkspaces = vi.hoisted(() => vi.fn());

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() }),
}));
vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('@blueking/table', async () => (await import('../helpers/mock-table')).tableMockFactory());
vi.mock('~/stores/frontend-features', () => ({
  useFrontendFeaturesStore: () => ({ enableMultiTenantMode: false }),
}));
vi.mock('~/api/modules/v1', () => ({
  PlatmgtService: { listPlatWorkspaces },
}));
vi.mock('bkui-vue', async importOriginal => {
  const actual = await importOriginal<Record<string, unknown>>();
  return {
    ...actual,
    SearchSelect: { template: '<div />' },
    Radio: {
      Group: {
        props: ['modelValue'],
        emits: ['change'],
        template: '<div><slot /></div>',
      },
      Button: {
        props: ['label'],
        template: '<button type="button"><slot /></button>',
      },
    },
  };
});

const statistics = {
  totalCount: '3',
  readyCount: '1',
  processingCount: '1',
  disabledCount: '1',
};

beforeEach(() => {
  listPlatWorkspaces.mockReset();
  listPlatWorkspaces.mockImplementation(async (params: { state?: string }) => {
    if (params.state === 'Processing') {
      return {
        count: '1',
        results: [
          {
            id: 'ws-processing',
            displayName: '初始化空间',
            state: 'Processing',
            appCount: '0',
            envCount: '0',
          },
        ],
        statistics,
      };
    }
    return {
      count: '1',
      results: [
        {
          id: 'ws-ready',
          displayName: '就绪空间',
          state: 'Ready',
          appCount: '1',
          envCount: '1',
        },
      ],
      statistics,
    };
  });
});

describe('平台管理空间列表初始化中', () => {
  it('启用中合并 Ready 与 Processing，并展示初始化中与合计数量', async () => {
    render(PlatformWorkspace, {
      global: {
        directives: { bkloading: {}, 'bk-tooltips': {} },
        mocks: i18nGlobalMocks,
      },
    });

    expect(await screen.findByText('初始化空间')).toBeInTheDocument();
    expect(screen.getByText('就绪空间')).toBeInTheDocument();
    expect(screen.getByText('初始化中')).toBeInTheDocument();
    expect(listPlatWorkspaces).toHaveBeenCalledTimes(2);
    expect(listPlatWorkspaces).toHaveBeenCalledWith(expect.objectContaining({ state: 'Ready' }));
    expect(listPlatWorkspaces).toHaveBeenCalledWith(expect.objectContaining({ state: 'Processing', page: 1 }));

    const rows = screen.getAllByTestId('table-row');
    expect(rows[0]).toHaveTextContent('初始化空间');
    expect(rows[0]).toHaveTextContent('初始化中');
    expect(rows[1]).toHaveTextContent('就绪空间');

    const enabledTab = screen.getByRole('button', { name: /启用中/ });
    expect(enabledTab).toHaveTextContent('2');
  });
});
