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
import { useUserStore } from '~/stores/user';

import { i18nGlobalMocks, I18nTStub } from './helpers/mock-i18n';
import { installVxeShims } from './helpers/mock-table';

const {
  getWorkspace,
  getWorkspaceImageRegistryCredential,
  listWorkspaceRoleMemberGroups,
  secretToggleProps,
  copyText,
} = vi.hoisted(() => {
  // 用类型标注替代对 {} 的断言，符合 consistent-type-assertions
  const secretToggleProps: { current: Record<string, unknown> } = { current: {} };
  return {
    getWorkspace: vi.fn(),
    getWorkspaceImageRegistryCredential: vi.fn(),
    listWorkspaceRoleMemberGroups: vi.fn(),
    secretToggleProps,
    copyText: vi.fn(),
  };
});

vi.mock('@blueking/table', async () => (await import('./helpers/mock-table')).tableMockFactory());
vi.mock('vue-i18n', async () => (await import('./helpers/mock-i18n')).i18nMockFactory());
vi.mock('vue-router', async () => (await import('./helpers/mock-router')).createRouterMock());
vi.mock('~/api/modules/v1', () => ({
  WorkspaceService: {
    getWorkspace,
    getWorkspaceImageRegistryCredential,
    listWorkspaceRoleMemberGroups,
  },
}));
// 捕获 SecretToggle 的 props，验证凭据只在用户点击后才进入组件
vi.mock('~/components/secret-toggle.vue', async () => {
  const { defineComponent: dc, h: hFn } = await import('vue');
  return {
    default: dc({
      name: 'SecretToggleStub',
      props: { value: String, disabled: Boolean, disabledTip: String, beforeShow: Function },
      setup(props, { emit }) {
        return () => {
          secretToggleProps.current = { ...props };
          return hFn('button', {
            'data-testid': 'secret-toggle',
            disabled: props.disabled,
            onClick: async () => {
              if (props.beforeShow) await props.beforeShow();
              emit('toggle', true);
            },
          });
        };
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
  getWorkspaceImageRegistryCredential.mockReset().mockResolvedValue({
    password: 'registry-secret',
    registry: 'repo.example.com',
    username: 'registry-user',
  });
  listWorkspaceRoleMemberGroups.mockReset().mockResolvedValue([]);
  copyText.mockReset();
  secretToggleProps.current = {};
});

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it('成员管理已从基本信息页迁到独立页面', () => {
  const pinia = createPinia();
  setActivePinia(pinia);
  render(WorkspaceBasic, {
    global: {
      plugins: [pinia],
      mocks: i18nGlobalMocks,
      components: { 'i18n-t': I18nTStub },
      directives: { 'bk-tooltips': {} },
    },
  });

  expect(screen.queryByPlaceholderText('搜索用户名')).not.toBeInTheDocument();
  expect(screen.queryByText('成员管理')).not.toBeInTheDocument();
});

it('disables viewing and copying when credentialViewable is false', async () => {
  getWorkspace.mockResolvedValue({
    id: 'ws-1',
    state: 'Ready',
    imageRegistry: {
      credentialViewable: false,
      registry: 'repo.example.com',
      username: 'registry-user',
    },
  });
  listWorkspaceRoleMemberGroups.mockResolvedValue([{ roleCode: 'admin', members: ['viewer'] }]);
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
  expect(getWorkspaceImageRegistryCredential).not.toHaveBeenCalled();
  expect(copyText).not.toHaveBeenCalled();
});

const registryCredentials = {
  credentialViewable: true,
  registry: 'repo.example.com',
  username: 'registry-user',
};

function renderBasicPage({
  userId,
  platRoleCode,
  members = [],
  imageRegistry = registryCredentials,
}: {
  imageRegistry?: Record<string, unknown>;
  members?: { members: string[]; roleCode: string }[];
  platRoleCode?: 'admin';
  userId: string;
}) {
  getWorkspace.mockResolvedValue({ id: 'ws-1', state: 'Ready', imageRegistry });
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

it('does not fetch the credential until a space admin reveals it', async () => {
  renderBasicPage({ userId: 'admin-user', members: [{ roleCode: 'admin', members: ['admin-user'] }] });

  await screen.findByTestId('secret-toggle');
  expect(getWorkspaceImageRegistryCredential).not.toHaveBeenCalled();
  expect(secretToggleProps.current.value).toBe('');

  await userEvent.click(screen.getByTestId('secret-toggle'));

  await waitFor(() => expect(secretToggleProps.current.value).toBe('registry-user：registry-secret'));
  expect(getWorkspaceImageRegistryCredential).toHaveBeenCalledWith({ workspaceID: 'ws-1' });
});

it('fetches the credential on copy for a space admin', async () => {
  renderBasicPage({ userId: 'admin-user', members: [{ roleCode: 'admin', members: ['admin-user'] }] });

  await screen.findByTestId('secret-toggle');
  expect(getWorkspaceImageRegistryCredential).not.toHaveBeenCalled();

  await userEvent.click(screen.getByTestId('copy-icon'));

  await waitFor(() => expect(copyText).toHaveBeenCalledWith('registry-user registry-secret'));
  expect(getWorkspaceImageRegistryCredential).toHaveBeenCalledTimes(1);
});

it('allows platform admins who are not space members to reveal credentials', async () => {
  renderBasicPage({
    imageRegistry: { registry: 'repo.example.com', username: 'registry-user' },
    userId: 'platform-admin',
    platRoleCode: 'admin',
    members: [{ roleCode: 'developer', members: ['platform-admin'] }],
  });

  await screen.findByTestId('secret-toggle');
  expect(secretToggleProps.current.disabled).toBe(false);

  await userEvent.click(screen.getByTestId('secret-toggle'));

  await waitFor(() => expect(secretToggleProps.current.value).toBe('registry-user：registry-secret'));
  expect(getWorkspaceImageRegistryCredential).toHaveBeenCalledWith({ workspaceID: 'ws-1' });
});
