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
import { render, screen, waitFor } from '@testing-library/vue';
import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeAll, beforeEach, expect, it, vi } from 'vitest';
import WorkspaceBasic from '~/pages/basic/base-info/basic.vue';
import { useFrontendFeaturesStore } from '~/stores/frontend-features';
import { useUserStore } from '~/stores/user';

import { i18nGlobalMocks, I18nTStub } from './helpers/mock-i18n';
import { installVxeShims } from './helpers/mock-table';

const { getWorkspace, listWorkspaceRoleMemberGroups, secretToggleProps, copyText } = vi.hoisted(() => ({
  getWorkspace: vi.fn(),
  listWorkspaceRoleMemberGroups: vi.fn(),
  secretToggleProps: { current: {} as Record<string, unknown> },
  copyText: vi.fn(),
}));

vi.mock('@blueking/table', async () => (await import('./helpers/mock-table')).tableMockFactory());
vi.mock('vue-i18n', async () => (await import('./helpers/mock-i18n')).i18nMockFactory());
vi.mock('vue-router', async () => (await import('./helpers/mock-router')).createRouterMock());
vi.mock('~/api/modules/v1', () => ({
  WorkspaceService: {
    getWorkspace,
    listWorkspaceRoleMemberGroups,
  },
}));
// 捕获 SecretToggle 的 props，验证无权限用户不会拿到明文凭证
vi.mock('~/components/secret-toggle.vue', async () => {
  const { defineComponent: dc, h: hFn } = await import('vue');
  return {
    default: dc({
      name: 'SecretToggleStub',
      props: { value: String, disabled: Boolean, disabledTip: String },
      setup(props) {
        secretToggleProps.current = { ...props };
        return () => hFn('div', { 'data-testid': 'secret-toggle' });
      },
    }),
  };
});
vi.mock('~/composables/use-copy', () => ({ useCopy: () => ({ copyText }) }));
vi.mock('bkui-vue/lib/icon', async importOriginal => {
  const actual = await importOriginal<Record<string, unknown>>();
  const { defineComponent, h } = await import('vue');
  const iconStub = (testId: string) =>
    defineComponent({
      name: testId,
      setup: () => () => h('svg', { 'data-testid': testId }),
    });
  return {
    ...actual,
    Copy: iconStub('copy-icon'),
    Plus: iconStub('plus-icon'),
    Share: iconStub('share-icon'),
  };
});
vi.mock('~/stores/space', () => ({
  useSpaceStore: () => ({
    currentSpace: 'ws-1',
    spaceState: { Ready: 'Ready' },
    getRepositoryTypeName: () => '',
  }),
}));

beforeAll(() => {
  installVxeShims();
});

beforeEach(() => {
  getWorkspace.mockReset().mockResolvedValue({ id: 'ws-1', state: 'Ready' });
  listWorkspaceRoleMemberGroups.mockReset().mockResolvedValue([]);
  copyText.mockReset();
  secretToggleProps.current = {};
});

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it('matches the user ID before names resolve and the display name after the lookup completes', async () => {
  const userId = 'opaque-user-id';
  const searchName = '张三';
  listWorkspaceRoleMemberGroups.mockResolvedValue([{ roleCode: 'admin', members: [userId] }]);
  vi.stubEnv('DEV', true);
  vi.stubEnv('BK_API_URL_TMPL', 'https://{api_name}.example.test');
  vi.spyOn(console, 'error').mockImplementation(() => {});

  let completeLookup!: (response: Response) => void;
  const pendingLookup = new Promise<Response>(resolve => {
    completeLookup = resolve;
  });
  const fetchNames = vi.fn<typeof fetch>().mockReturnValueOnce(pendingLookup);
  vi.stubGlobal('fetch', fetchNames);

  const pinia = createPinia();
  setActivePinia(pinia);
  useUserStore(pinia).setUserInfo({ user_id: 'viewer', tenant_id: 'tenant-a' });
  useFrontendFeaturesStore(pinia).enableMultiTenantMode = true;
  render(WorkspaceBasic, {
    global: {
      plugins: [pinia],
      mocks: i18nGlobalMocks,
      components: { 'i18n-t': I18nTStub },
      directives: { 'bk-tooltips': {} },
    },
  });

  // 表格立即渲染 userid，后台发起一次批量姓名查询
  expect(await screen.findByText(userId)).toBeInTheDocument();
  expect(fetchNames).toHaveBeenCalledTimes(1);
  const user = userEvent.setup();
  const search = screen.getByPlaceholderText('搜索用户名');

  // 姓名未就绪：按姓名搜索无结果
  await user.type(search, searchName);
  expect(await screen.findByText('搜索结果为空')).toBeInTheDocument();

  // 按 userid 始终可命中
  await user.clear(search);
  await user.type(search, userId);
  await waitFor(() => expect(screen.queryByText('搜索结果为空')).not.toBeInTheDocument());
  expect(screen.getByText(userId)).toBeInTheDocument();

  // 姓名查询完成后，按姓名即可命中（无需刷新或重试）
  completeLookup(Response.json({ code: 0, data: [{ bk_username: userId, display_name: searchName }] }));
  await user.clear(search);
  await user.type(search, searchName);
  await waitFor(() => expect(screen.queryByText('搜索结果为空')).not.toBeInTheDocument());
  expect(screen.getByText(userId)).toBeInTheDocument();
  expect(fetchNames).toHaveBeenCalledTimes(1);
  expect(listWorkspaceRoleMemberGroups).toHaveBeenCalledTimes(1);
});

it('does not pass plaintext credentials to the secret toggle for members without edit-space permission', async () => {
  getWorkspace.mockResolvedValue({
    id: 'ws-1',
    state: 'Ready',
    imageRegistry: {
      registry: 'repo.example.com',
      username: 'registry-user',
      password: 'registry-secret',
    },
  });
  listWorkspaceRoleMemberGroups.mockResolvedValue([{ roleCode: 'developer', members: ['viewer'] }]);
  vi.spyOn(console, 'error').mockImplementation(() => {});

  const pinia = createPinia();
  setActivePinia(pinia);
  useUserStore(pinia).setUserInfo({ user_id: 'viewer' });
  render(WorkspaceBasic, {
    global: {
      plugins: [pinia],
      mocks: i18nGlobalMocks,
      components: { 'i18n-t': I18nTStub },
      directives: { 'bk-tooltips': {} },
    },
  });

  await screen.findByTestId('secret-toggle');
  expect(secretToggleProps.current.value).toBe('');
  expect(secretToggleProps.current.disabled).toBe(true);
  expect(secretToggleProps.current.disabledTip).toBe('没有查看权限，请联系空间管理员');

  await userEvent.click(screen.getByTestId('copy-icon'));
  expect(copyText).not.toHaveBeenCalled();
});

const registryCredentials = {
  registry: 'repo.example.com',
  username: 'registry-user',
  password: 'registry-secret',
};

function renderBasicPage({
  userId,
  platRoleCode,
  members = [],
}: {
  userId: string;
  platRoleCode?: 'admin';
  members?: { roleCode: string; members: string[] }[];
}) {
  getWorkspace.mockResolvedValue({ id: 'ws-1', state: 'Ready', imageRegistry: registryCredentials });
  listWorkspaceRoleMemberGroups.mockResolvedValue(members);
  vi.spyOn(console, 'error').mockImplementation(() => {});

  const pinia = createPinia();
  setActivePinia(pinia);
  const store = useUserStore(pinia);
  store.setUserInfo({ user_id: userId });
  if (platRoleCode) store.roleInfo = { username: userId, platRoleCode };

  render(WorkspaceBasic, {
    global: {
      plugins: [pinia],
      mocks: i18nGlobalMocks,
      components: { 'i18n-t': I18nTStub },
      directives: { 'bk-tooltips': {} },
    },
  });
}

it('passes plaintext credentials to the secret toggle for space admins', async () => {
  renderBasicPage({ userId: 'admin-user', members: [{ roleCode: 'admin', members: ['admin-user'] }] });

  await screen.findByTestId('secret-toggle');
  expect(secretToggleProps.current.value).toBe('registry-user：registry-secret');
  expect(secretToggleProps.current.disabled).toBe(false);
});

it('allows platform admins who are not space members to view credentials', async () => {
  renderBasicPage({
    userId: 'platform-admin',
    platRoleCode: 'admin',
    members: [{ roleCode: 'developer', members: ['platform-admin'] }],
  });

  await screen.findByTestId('secret-toggle');
  expect(secretToggleProps.current.value).toBe('registry-user：registry-secret');
  expect(secretToggleProps.current.disabled).toBe(false);
});
