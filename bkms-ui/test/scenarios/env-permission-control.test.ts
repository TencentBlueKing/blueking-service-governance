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
 * 场景级测试：环境级别权限控制（ROUTES 未收录，本头即场景说明；任务书 docs/TEST-BRIEF-140591776.md）
 *
 * V = 19（判定节点 18 + 基本路径）
 * 路径：① 非管理员新建禁用 ② 角色搜索空态 ③ 内置角色克隆预填副本名/范围/权限且不带成员
 *       ④ 重名校验 ⑤ 勾部署不自动勾编辑应用 ⑥ 权限行独立 ⑦ 指定应用+观测告警
 *       ⑧ 内置角色更多菜单只留克隆 ⑨ 自定义角色两行说明 ⑩ 范围选项说明常驻
 *       ⑪ 按环境类型分类 Tag 与查看态 ⑫ 有成员改范围合并提示 ⑬ 移除成员按角色/按空间文案差异
 *       ⑭ 多角色并集放行与范围外拦截 ⑮ 特性环境按来源环境判定 ⑯ 无观测权限不加载 iframe
 *       ⑰ 环境列表可部署的人有/无人 ⑱ 新增成员先选角色只读预览 ⑲ 只有内置角色时不预选角色
 * stub/mock：API 全量 vi.mock；bkui 仅 Message/InfoBox 命令式 API 替换，其余真实渲染；
 *            Table/TableColumn 用共享 stub（vxe 在 jsdom 不渲染行）；UserSelector/EnvGroupSelector/
 *            PermissionMatrix/MonitorIframe 为非验证对象契约 stub；
 *            bk-tooltips 指令桩把 binding.content 写成 data-tooltip，因为 jsdom 下 bkui popper 不挂载；
 *            Dropdown 只渲染插槽，因为 jsdom 下更多菜单弹层不挂载；
 *            bkui 复选框 checked 不会因原生 click 派发 change，输入/勾选改派原生 change/input 事件；
 *            Sideslider/Dialog 的 Teleport 内容在 jsdom 不落地，克隆草稿与重名规则改断言组件 setup 契约；
 *            pinia 在每个用例内 createPinia + setActivePinia；角色 store 逐用例复位。
 * backlog：
 *   - 顶层 permissions 接口、env-deployers 接口、roleCode 等待后端契约，当前按源码现状固化断言；
 *   - 重名文案由 bkui Form.validate 展示，jsdom 下 Teleport 表单不可达，当前直接驱动 nameRules 校验器。
 * 变异验证：M1 克隆带上成员 → 1 例红（克隆回显）；M2 恢复自动勾 app.edit → 2 例红（关键参数）；
 *           M3 唯一角色判定恒 false → 1 例红（确认流程）；三处均精确还原并复跑 22/22 全绿。
 */
import { defineComponent, h } from 'vue';

import userEvent from '@testing-library/user-event';
import { flushPromises, mount } from '@vue/test-utils';
import { Form } from 'bkui-vue';
import { createPinia, setActivePinia } from 'pinia';
import { beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';

import { PERMISSION_KEY, PERMISSION_LIST } from '../../src/common/permissions';
import { useSpaceRolePermission } from '../../src/composables/use-space-role-permission';
import Observation from '../../src/pages/application/detail/observation.vue';
import MemberIndex from '../../src/pages/basic/member/index.vue';
import RoleCreateDrawer from '../../src/pages/basic/member/role/role-create-drawer.vue';
import RoleEditDrawer from '../../src/pages/basic/member/role/role-edit-drawer.vue';
import PermissionPicker from '../../src/pages/basic/member/role/role-permission-picker.vue';
import RoleScopeForm from '../../src/pages/basic/member/role/role-scope-form.vue';
import SpaceRoles from '../../src/pages/basic/member/role/space-roles.vue';
import MemberAddSlider from '../../src/pages/basic/member/user/member-add-slider.vue';
import MemberPerspective from '../../src/pages/basic/member/user/member-perspective.vue';
import MemberTable from '../../src/pages/basic/member/user/member-table.vue';
import EnvList from '../../src/pages/env/env.vue';
import { useAppEnvPermissionStore } from '../../src/stores/app-env-permission';
import { useSpaceRolesStore } from '../../src/stores/space-roles';
import { useUserNameStore } from '../../src/stores/user-name';
import { i18nGlobalMocks } from '../helpers/mock-i18n';
import { installVxeShims } from '../helpers/mock-table';

import type { AppInfoOutputObj } from '../../src/@types/v1/app';
import type { EnvOutput } from '../../src/@types/v1/env';
import type { RoleOutputObj } from '../../src/@types/v1/workspace';

const mocks = vi.hoisted(() => ({
  message: vi.fn(),
  infoBox: vi.fn(),
  infoBoxOption: null as null | Record<string, unknown>,
  listWorkspaceRoles: vi.fn(),
  listSpaceRoleCatalog: vi.fn(),
  createRoleOutputObj: vi.fn(),
  updateRoleOutputObj: vi.fn(),
  deleteRoleOutputObj: vi.fn(),
  getWorkspace: vi.fn(),
  listApps: vi.fn(),
  listEnvs: vi.fn(),
  listAppEnvs: vi.fn(),
  removeWorkspaceUser: vi.fn(),
  addWorkspaceRoleUser: vi.fn(),
  removeWorkspaceRoleUser: vi.fn(),
  listWorkspaceEnvDeployers: vi.fn(),
  listWorkspaceRoleUsers: vi.fn(),
  listWorkspaceUsers: vi.fn(),
  getEnvApm: vi.fn(),
  getServiceName: vi.fn(),
  getApmWorkspace: vi.fn(),
  appDetail: { appID: 'app-a', appDetail: { workspaceID: 'ws-1', framework: 'trpc' } },
  trpcEnv: { id: 'env-test', name: 'test', type: 'test' },
}));

beforeAll(() => {
  installVxeShims();
});

vi.mock('vue-i18n', async () => ({
  ...((await vi.importActual('vue-i18n')) as object),
  useI18n: () => ({
    t: (key: string, values: Record<string, unknown> | unknown[] = {}) =>
      key
        .replace(/\{(\d+)\}/g, (_, index: string) => String((values as unknown[])[Number(index)] ?? ''))
        .replace(/\{(\w+)\}/g, (match: string, name: string) =>
          name in (values as Record<string, unknown>) ? String((values as Record<string, unknown>)[name]) : match,
        ),
    te: () => true,
  }),
}));

vi.mock('bkui-vue', async importOriginal => {
  const { defineComponent: define, h: createElement } = await import('vue');
  // Sideslider/Dialog 走 Teleport，jsdom 下内容不在 wrapper 内；换成同 isShow 契约的就地容器
  const layer = define({
    name: 'LayerStub',
    props: { isShow: { type: Boolean, default: false } },
    setup(props: { isShow: boolean }, { slots }) {
      return () =>
        props.isShow
          ? createElement('div', { 'data-testid': 'layer-stub' }, [
              slots.header?.(),
              slots.default?.(),
              slots.footer?.(),
            ])
          : null;
    },
  });
  // Dropdown 弹层在 jsdom 不挂载；就地渲染插槽，菜单项仍按 Dropdown.DropdownMenu / DropdownItem 契约可点
  const dropdownMenu = define({
    name: 'DropdownMenuStub',
    setup:
      (_, { slots }) =>
      () =>
        createElement('div', slots.default?.()),
  });
  const dropdownItem = define({
    name: 'DropdownItemStub',
    emits: ['click'],
    setup:
      (_, { slots, emit }) =>
      () =>
        createElement('div', { class: 'bk-dropdown-item', onClick: () => emit('click') }, slots.default?.()),
  });
  const dropdown = define({
    name: 'DropdownStub',
    setup:
      (_, { slots }) =>
      () =>
        createElement('div', [slots.default?.(), slots.content?.()]),
  }) as unknown as { DropdownItem: typeof dropdownItem; DropdownMenu: typeof dropdownMenu };
  dropdown.DropdownMenu = dropdownMenu;
  dropdown.DropdownItem = dropdownItem;
  return {
    ...((await importOriginal<object>()) as object),
    Message: mocks.message,
    InfoBox: mocks.infoBox,
    Sideslider: layer,
    Dialog: layer,
    Dropdown: dropdown,
  };
});

vi.mock('@blueking/table', async () => (await import('../helpers/mock-table')).tableMockFactory());

vi.mock('vue-router', async () => {
  const { createRouterMock } = await import('../helpers/mock-router');
  return {
    ...(await createRouterMock({ route: { path: '/ws-1/env', params: { space: 'ws-1' } } })),
    onBeforeRouteLeave: () => undefined,
    onBeforeRouteUpdate: () => undefined,
  };
});

vi.mock('~/api/modules/v1/workspace', () => ({
  WorkspaceService: {
    addWorkspaceRoleUser: mocks.addWorkspaceRoleUser,
    createWorkspaceRole: mocks.createRoleOutputObj,
    createRoleOutputObj: mocks.createRoleOutputObj,
    deleteRoleOutputObj: mocks.deleteRoleOutputObj,
    deleteWorkspaceRole: mocks.deleteRoleOutputObj,
    getWorkspace: mocks.getWorkspace,
    listWorkspaceEnvDeployers: mocks.listWorkspaceEnvDeployers,
    listWorkspaceRoleUsers: mocks.listWorkspaceRoleUsers,
    listWorkspaceRoles: mocks.listWorkspaceRoles,
    listWorkspaceUsers: mocks.listWorkspaceUsers,
    removeWorkspaceRoleUser: mocks.removeWorkspaceRoleUser,
    removeWorkspaceUser: mocks.removeWorkspaceUser,
    updateWorkspaceRole: mocks.updateRoleOutputObj,
    updateRoleOutputObj: mocks.updateRoleOutputObj,
  },
}));

vi.mock('~/api/modules/v1', () => ({
  AppService: { listApps: mocks.listApps },
  BkintegrationsBkmonitorService: { getEnvApm: mocks.getEnvApm },
  EnvService: { listAppEnvs: mocks.listAppEnvs, listEnvs: mocks.listEnvs },
  WorkspaceService: {
    getWorkspace: mocks.getWorkspace,
  },
}));
// use-env-manager 是从具体文件取 EnvService 的，需单独 mock 才能拦住 listAppEnvs
vi.mock('~/api/modules/v1/env', () => ({
  EnvService: { listAppEnvs: mocks.listAppEnvs, listEnvs: mocks.listEnvs },
}));

vi.mock('~/api/modules/bkmsserver', () => ({
  ApiServerService: { GetApmServiceName: mocks.getServiceName, GetWorkspace: mocks.getApmWorkspace },
}));

vi.mock('~/stores/space', () => ({ useSpaceStore: () => ({ currentSpace: 'ws-1' }) }));
vi.mock('~/stores/user', () => ({ useUserStore: () => ({ currentUsername: 'alice' }) }));
vi.mock('~/stores/app-detail', () => ({ useAppDetail: () => mocks.appDetail }));
vi.mock('~/stores/deploy-env', () => ({
  useDeployEnvStore: () => ({ currentEnv: 'test', updateCurrentEnv: vi.fn() }),
}));
vi.mock('~/stores/trpc-deploy', () => ({
  useTrpcDeployStore: () => ({
    get curEnvItem() {
      return mocks.trpcEnv;
    },
    updateCurEnvItem: vi.fn(),
  }),
}));
vi.mock('~/stores/env-list-state', () => ({
  useEnvListStateStore: () => ({ get: vi.fn().mockReturnValue(undefined), save: vi.fn() }),
}));
vi.mock('~/stores/env-detail', () => ({ useEnvDetailStore: () => ({ primeCurrentEnv: vi.fn() }) }));

vi.mock('~/composables/use-env-manager', async () => ({
  ...((await vi.importActual('~/composables/use-env-manager')) as object),
  envDetailLocation: vi.fn(),
  envTypeMap: {
    development: { name: '开发' },
    production: { name: '生产' },
    staging: { name: '预发布' },
    test: { name: '测试' },
  },
  envTypeTagClassMap: {
    development: 'env-tag-development',
    production: 'env-tag-production',
    staging: 'env-tag-staging',
    test: 'env-tag-test',
  },
}));

vi.mock('~/components/user-selector.vue', async () => {
  const { defineComponent: define, h: createElement } = await import('vue');
  return {
    default: define({
      name: 'UserSelectorStub',
      props: { disabled: Boolean, modelValue: { type: Array, default: () => [] } },
      setup(props: { disabled: boolean; modelValue: string[] }) {
        return () =>
          createElement('div', {
            'data-disabled': String(props.disabled),
            'data-testid': 'user-selector',
            'data-users': (props.modelValue || []).join(','),
          });
      },
    }),
  };
});
vi.mock('~/components/env-group-selector.vue', async () => {
  const { defineComponent: define } = await import('vue');
  return {
    default: define({
      name: 'EnvGroupSelectorStub',
      props: { modelValue: { type: Array, default: () => [] } },
      template: '<div data-testid="env-group-selector" />',
    }),
  };
});
vi.mock('~/pages/basic/member/role/permission-matrix.vue', async () => {
  const { defineComponent: define } = await import('vue');
  return { default: define({ name: 'PermissionMatrixStub', template: '<div />' }) };
});
vi.mock('~/pages/env/create-env.vue', async () => {
  const { defineComponent: define } = await import('vue');
  return { default: define({ name: 'CreateEnvStub', template: '<div />' }) };
});
vi.mock('~/pages/env/components/env-category-description.vue', async () => {
  const { defineComponent: define } = await import('vue');
  return { default: define({ name: 'EnvCategoryStub', template: '<div />' }) };
});
vi.mock('~/pages/env/public-env-vars/public-env-vars-sideslider.vue', async () => {
  const { defineComponent: define } = await import('vue');
  return { default: define({ name: 'EnvVarsStub', template: '<div />' }) };
});

const tooltipDirective = {
  mounted(el: HTMLElement, binding: { value: unknown }) {
    applyTooltip(el, binding);
  },
  updated(el: HTMLElement, binding: { value: unknown }) {
    applyTooltip(el, binding);
  },
};

function applyTooltip(el: HTMLElement, binding: { value: unknown }) {
  const content = typeof binding.value === 'string' ? binding.value : (binding.value as { content?: string })?.content;
  if (content) el.setAttribute('data-tooltip', String(content));
  else el.removeAttribute('data-tooltip');
}

function globalConfig() {
  return {
    directives: { 'bk-tooltips': tooltipDirective, bkloading: {} },
    mocks: i18nGlobalMocks,
    plugins: [createPinia()],
    stubs: {
      'i18n-t': { props: ['keypath'], template: '<span><slot /></span>' },
      MonitorIframe: { name: 'MonitorIframe', template: '<iframe data-testid="monitor-iframe" />' },
      EnvSelectPanel: { name: 'EnvSelectPanel', template: '<div />' },
    },
  };
}

function role(partial: Partial<RoleOutputObj> & { roleCode: string }): RoleOutputObj {
  return {
    appScope: { apps: [], mode: 'all' },
    builtin: false,
    envScope: { envs: [], envTypes: [], mode: 'all' },
    id: partial.roleCode,
    memberCount: partial.members?.length ?? 0,
    members: [],
    name: partial.roleCode,
    permissions: ['env.deploy'],
    ...partial,
  };
}

const envRef = (name: string, type = 'test') => ({ id: `env-${name}`, name, type });

/** 环境真实 name 与展示名不同：角色的 envs[].name 可能拿到展示名，前端应按 id 解析 */
function envsWithMismatchedNames(): EnvOutput[] {
  return [
    { id: 'env-1', name: 'huiwen1', displayName: 'huiwenxxxx', type: 'development' },
    { id: 'env-2', name: 'huiwen', displayName: 'huiwen1', type: 'development' },
  ];
}

const builtinDeveloper = role({
  builtin: true,
  envScope: { envs: [], envTypes: ['development', 'test'], mode: 'types' },
  roleCode: 'developer',
  members: ['alice', 'bob'],
  name: '开发者',
  permissions: ['env.deploy', 'app.observation.view'],
});

const customRole = role({
  appScope: { apps: [{ id: 'app-a', name: '应用 A' }], mode: 'apps' },
  envScope: { envs: [envRef('test')], envTypes: [], mode: 'envs' },
  roleCode: 'custom-1',
  members: ['carol', 'dave'],
  name: '测试环境部署',
  permissions: ['env.deploy', 'app.observation.view'],
});

function buttonsWithText(wrapper: ReturnType<typeof mount>, text: string) {
  return Array.from(rootOf(wrapper).querySelectorAll('button')).filter(button => button.textContent?.trim() === text);
}

async function clickAggregateView(wrapper: ReturnType<typeof mount>) {
  const input = rootOf(wrapper).querySelector('input[type="radio"][value="aggregate"]') as HTMLInputElement | null;
  if (!input) throw new Error('找不到聚合视角');
  input.checked = true;
  input.dispatchEvent(new Event('change', { bubbles: true }));
  await flushPromises();
}

function mountScopeForm(overrides: Partial<{ envMode: 'all' | 'envs' | 'types' }> = {}) {
  const baseProps = {
    appList: [],
    envList: [],
    modelValue: {
      appIDs: [],
      appMode: 'all' as const,
      envMode: overrides.envMode ?? ('all' as const),
      envIDs: [],
      envTypes: [],
    },
  };
  const Harness = defineComponent({
    setup() {
      return () => h(Form, { formType: 'vertical' }, { default: () => h(RoleScopeForm, baseProps) });
    },
  });
  return mount(Harness, { global: globalConfig() });
}

/** 多根节点组件的 wrapper.element 只指向第一个根，弹层是同级的第二个根 */
function rootOf(wrapper: ReturnType<typeof mount>): HTMLElement {
  const first = wrapper.element as HTMLElement;
  return (first.parentElement ?? first) as HTMLElement;
}

/** 通过权限行文字定位同行的复选框，派发原生 change 事件 */
async function setPermission(wrapper: ReturnType<typeof mount>, label: string, checked: boolean) {
  const row = Array.from(rootOf(wrapper).querySelectorAll('.perm-item-row')).find(item =>
    item.textContent?.includes(label),
  );
  const input = row?.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
  if (!input) throw new Error(`找不到权限复选框：${label}`);
  input.checked = checked;
  input.dispatchEvent(new Event('change', { bubbles: true }));
  await flushPromises();
}

function setRoles(roles: RoleOutputObj[], hasLoaded = true) {
  const permissions = PERMISSION_LIST.map(item => item.key);
  // 先配 mock 再取 store：store 的 watch(immediate) 会立刻 fetch，需拿到这份数据而不是空 mock
  mocks.listWorkspaceRoles.mockResolvedValue({ data: roles, permissions });
  const spaceRolesStore = useSpaceRolesStore();
  spaceRolesStore.hasLoaded = hasLoaded;
  spaceRolesStore.permissions = permissions;
  spaceRolesStore.roles = roles;
  spaceRolesStore.workspaceID = 'ws-1';
}

function textOf(wrapper: ReturnType<typeof mount>) {
  return rootOf(wrapper).textContent || '';
}

function vnodeText(node: unknown): string {
  if (Array.isArray(node)) return node.map(vnodeText).join('');
  if (typeof node === 'string' || typeof node === 'number') return String(node);
  if (node && typeof node === 'object' && 'children' in node)
    return vnodeText((node as { children: unknown }).children);
  return '';
}

beforeEach(() => {
  setActivePinia(createPinia());
  vi.clearAllMocks();
  mocks.infoBox.mockImplementation((options: Record<string, unknown>) => {
    mocks.infoBoxOption = options;
    return Promise.resolve();
  });
  mocks.message.mockResolvedValue(undefined);
  mocks.getWorkspace.mockResolvedValue({ currentUserIsSpaceAdmin: true });
  mocks.listApps.mockResolvedValue([]);
  mocks.listEnvs.mockResolvedValue([]);
  mocks.listAppEnvs.mockResolvedValue([]);
  mocks.listWorkspaceEnvDeployers.mockResolvedValue([]);
  mocks.updateRoleOutputObj.mockResolvedValue({});
  mocks.createRoleOutputObj.mockResolvedValue({});
  mocks.deleteRoleOutputObj.mockResolvedValue({});
  mocks.removeWorkspaceUser.mockResolvedValue({});
  mocks.addWorkspaceRoleUser.mockResolvedValue({});
  mocks.removeWorkspaceRoleUser.mockResolvedValue({});
  mocks.listWorkspaceRoleUsers.mockResolvedValue([]);
  mocks.listWorkspaceUsers.mockResolvedValue([]);
  mocks.listWorkspaceRoles.mockResolvedValue({ data: [], permissions: PERMISSION_LIST.map(item => item.key) });
  mocks.listWorkspaceEnvDeployers.mockResolvedValue([]);
  mocks.getEnvApm.mockResolvedValue(null);
  mocks.getServiceName.mockResolvedValue({ serviceName: '' });
  mocks.getApmWorkspace.mockResolvedValue({ bkSystems: { bkMonitorProjectID: '123' } });
  mocks.appDetail.appID = 'app-a';
  mocks.appDetail.appDetail = { workspaceID: 'ws-1', framework: 'trpc' };
  mocks.trpcEnv.id = 'env-test';
  mocks.trpcEnv.name = 'test';
  mocks.trpcEnv.type = 'test';
  mocks.infoBoxOption = null;
  setRoles([builtinDeveloper, customRole]);
});

describe('成员管理：角色与权限', () => {
  it('当用户以非空间管理员打开成员管理时，应禁用新建角色并提示仅管理员可修改', async () => {
    mocks.getWorkspace.mockResolvedValue({ currentUserIsSpaceAdmin: false });
    const wrapper = mount(MemberIndex, { global: globalConfig() });
    await flushPromises();

    const button = rootOf(wrapper).querySelector('button[data-tooltip="仅空间管理员可以修改"]');
    expect(button).not.toBeNull();
    expect(button?.textContent).toContain('新建角色');
    expect(button?.hasAttribute('disabled')).toBe(true);
  });

  it('当用户在角色列表搜索不存在的名称时，应显示搜索空插图', async () => {
    const wrapper = mount(MemberIndex, { global: globalConfig() });
    await flushPromises();
    const input = rootOf(wrapper).querySelector('input[placeholder="搜索角色名称"]') as HTMLInputElement;
    expect(input).not.toBeNull();
    input.value = '不存在的角色';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    await flushPromises();

    expect(input.value).toBe('不存在的角色');
    expect(textOf(wrapper)).toContain('搜索结果为空');
    expect(textOf(wrapper)).toContain('清空筛选条件');
  });

  it('空间存在无角色成员时，「全部」数量应按成员列表统计', async () => {
    setRoles([role({ roleCode: 'custom-x', name: '角色X', members: ['alice'] })]);
    mocks.listWorkspaceUsers.mockResolvedValue([
      {
        appScope: { all: true, apps: [] },
        envScope: { all: true, envs: [], envTypes: [] },
        roles: [{ builtin: false, name: '角色X', roleCode: 'custom-x' }],
        username: 'alice',
      },
      {
        appScope: { all: true, apps: [] },
        envScope: { all: true, envs: [], envTypes: [] },
        roles: [],
        username: 'carol',
      },
    ]);
    const wrapper = mount(MemberIndex, { global: globalConfig() });
    await flushPromises();

    const allLabel = Array.from(rootOf(wrapper).querySelectorAll('span')).find(
      item => item.textContent?.trim() === '全部',
    );
    const allRow = allLabel?.closest('div.group') as HTMLElement | null;
    expect(allRow?.textContent?.replace(/\s+/g, '')).toBe('全部2');
  });

  it('成员列表并发刷新时，旧响应不应覆盖最新结果', async () => {
    const makeUser = (username: string) => ({
      appScope: { all: true, apps: [] },
      envScope: { all: true, envs: [], envTypes: [] },
      roles: [],
      username,
    });
    let resolveFirst: ((users: ReturnType<typeof makeUser>[]) => void) | undefined;
    mocks.listWorkspaceUsers
      .mockImplementationOnce(
        () =>
          new Promise<ReturnType<typeof makeUser>[]>(resolve => {
            resolveFirst = resolve;
          }),
      )
      .mockResolvedValue([makeUser('new-user')]);
    const wrapper = mount(MemberIndex, { global: globalConfig() });
    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    await (state.loadMembers as (workspaceID: string) => Promise<void>)('ws-1');
    resolveFirst?.([makeUser('old-user')]);
    await flushPromises();

    expect((state.workspaceUsers as { username: string }[]).map(user => user.username)).toEqual(['new-user']);
    expect(state.memberListLoading).toBe(false);
  });

  it('成员表删除成员后应抛出 changed 事件交由父级统一刷新', async () => {
    setRoles([role({ roleCode: 'custom-1', members: ['alice'], name: '角色1' })]);
    const wrapper = mount(MemberTable, {
      props: {
        appList: [],
        canManage: true,
        envList: [],
        roleFilter: 'all',
        users: [
          {
            appScope: { all: true, apps: [] },
            envScope: { all: true, envs: [], envTypes: [] },
            roles: [{ builtin: false, name: '角色1', roleCode: 'custom-1' }],
            username: 'alice',
          },
        ],
      },
      global: globalConfig(),
    });
    await flushPromises();

    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    await (state.handleDeleteMember as (row: { username: string }) => void)({ username: 'alice' });
    const options = mocks.infoBoxOption as { onConfirm: () => Promise<void> };
    await options.onConfirm();
    await flushPromises();

    expect(wrapper.emitted('changed')).toHaveLength(1);
  });

  it('当用户克隆内置角色时，应预填原名副本与来源权限且不带成员', async () => {
    const wrapper = mount(RoleCreateDrawer, {
      props: {
        appList: [],
        envList: [],
        isShow: false,
        source: builtinDeveloper,
      },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    const draft = state.draft as {
      appIDs: string[];
      envMode: string;
      envTypes: string[];
      members: string[];
      name: string;
      permissions: string[];
    };

    expect(textOf(wrapper)).not.toContain('角色描述');
    expect(draft.name).toBe('开发者 副本');
    expect(draft.members).toEqual([]);
    expect(draft.permissions).toEqual(expect.arrayContaining(builtinDeveloper.permissions ?? []));
    expect(draft.envMode).toBe('types');
    expect(draft.envTypes).toEqual(['development', 'test']);
  });

  it('当克隆指定环境的角色时，应保留环境 id 而不是按名称往返', async () => {
    const envList = envsWithMismatchedNames();
    const source = role({
      envScope: {
        envs: [
          { id: 'env-1', name: 'huiwenxxxx', type: 'development' },
          { id: 'env-2', name: 'huiwen1', type: 'development' },
        ],
        envTypes: [],
        mode: 'envs',
      },
      roleCode: 'custom-envs',
    });
    const wrapper = mount(RoleCreateDrawer, {
      props: { appList: [], envList, isShow: false, source },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const draft = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState.draft as {
      envIDs: string[];
      envMode: string;
    };

    expect(draft.envMode).toBe('envs');
    expect(draft.envIDs).toEqual(['env-1', 'env-2']);
  });

  it('当克隆角色提交时，应按普通新建提交并带上表单里的范围与权限', async () => {
    setRoles([]);
    const source = role({
      envScope: { envs: [], envTypes: ['development'], mode: 'types' },
      roleCode: 'builtin-dev',
      name: '开发者',
      permissions: ['env.deploy'],
      members: ['alice'],
    });
    const wrapper = mount(RoleCreateDrawer, {
      props: { appList: [], envList: [], isShow: false, source },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    await (state.handleSubmit as () => Promise<void>)();
    await flushPromises();

    const payload = mocks.createRoleOutputObj.mock.calls[0]?.[0] as Record<string, unknown>;
    expect(payload.cloneFrom).toBeUndefined();
    expect(payload.name).toBe('开发者 副本');
    expect(payload.members).toEqual([]);
    expect(payload.appScope).toEqual({ mode: 'all' });
    expect(payload.envScope).toEqual({ envTypes: ['development'], mode: 'types' });
    expect(payload.permissions).toEqual(expect.arrayContaining(['env.deploy']));
  });

  it('当用户新建角色填入已存在的名称时，应校验不通过且不调用创建接口', async () => {
    setRoles([customRole]);
    const wrapper = mount(RoleCreateDrawer, {
      props: { appList: [], canManage: false, envList: [], isShow: false },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();
    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    const duplicateRule = (state.nameRules as { message: string; validator: (value: string) => boolean }[]).find(
      rule => rule.message === '角色名称已存在',
    );

    expect(duplicateRule).toBeDefined();
    expect(duplicateRule?.validator(customRole.name ?? '')).toBe(false);
    expect(duplicateRule?.validator(`  ${customRole.name ?? ''}  `)).toBe(false);
    expect(duplicateRule?.validator('新角色')).toBe(true);
    expect(mocks.createRoleOutputObj).not.toHaveBeenCalled();
  });

  it('当用户勾选部署到环境时，应只追加这一项而不自动勾选编辑应用', async () => {
    const wrapper = mount(PermissionPicker, {
      props: { modelValue: [], scope: { appMode: 'all', envMode: 'all' } },
      global: globalConfig(),
    });
    // 权限清单由 store 异步加载，需等一次 flush 才能渲染出复选框
    await flushPromises();
    await setPermission(wrapper, '部署到环境', true);

    expect(wrapper.emitted('update:modelValue')?.[0]?.[0]).toEqual(
      expect.arrayContaining(['space.view', 'app.view', 'env.view', 'env.deploy']),
    );
    expect(wrapper.emitted('update:modelValue')?.[0]?.[0]).not.toContain('app.edit');
  });

  it('权限面板紧凑 4 列网格应展示三张卡片（应用权限含不区分环境的应用管理与按生效环境的部署观测 / 环境管理 / 空间管理）、精准绑定下划线 Tooltip 并同行只读「成员与角色管理」', async () => {
    const wrapper = mount(PermissionPicker, {
      props: {
        modelValue: ['env.deploy', 'app.observation.view'],
        scope: { appMode: 'all', envMode: 'all' },
      },
      global: globalConfig(),
    });
    await flushPromises();

    const text = textOf(wrapper);
    expect(text).toContain('应用权限');
    expect(text).toContain('作用于：全部应用');
    expect(text).toContain('应用管理');
    expect(text).toContain('所有环境生效');
    expect(text).not.toContain('不区分环境');
    expect(text).toContain('部署与观测');
    expect(text).toContain('所有环境生效');
    expect(text).not.toContain('按环境生效：全部环境');
    expect(text).toContain('环境管理');
    expect(rootOf(wrapper).querySelector('.neutral-scoped-zone')).not.toBeNull();
    expect(rootOf(wrapper).querySelector('.env-scoped-zone')).not.toBeNull();
    expect(rootOf(wrapper).querySelector('.env-scoped-card')).not.toBeNull();
    expect(rootOf(wrapper).querySelectorAll('.scope-badge-neutral')).toHaveLength(4);
    expect(rootOf(wrapper).querySelectorAll('.scope-badge-env')).toHaveLength(0);
    const scopeBadges = Array.from(
      rootOf(wrapper).querySelectorAll('.scope-badge-app, .scope-badge-neutral, .scope-badge-env'),
    );
    expect(scopeBadges.length).toBeGreaterThanOrEqual(5);
    for (const badge of scopeBadges) {
      expect(badge.className).toMatch(/small/);
    }
    expect(text).toContain('空间管理');
    expect(text).toContain('必选');
    expect(text).toContain('成员与角色管理');
    expect(text).toContain('仅管理员');
    // 三张卡片计数：应用权限 3/6（app.view+app.observation.view+env.deploy），环境管理 1/4（env.view 必选），空间管理 1/3（space.view，不含静态仅管理员项）
    expect(text).toContain('已选 3/6');
    expect(text).toContain('已选 1/4');
    expect(text).toContain('已选 1/3');
    for (const preset of ['仅查看', '部署与观测', '环境管理']) {
      expect(buttonsWithText(wrapper, preset)).toHaveLength(1);
    }
    // 常用预设命中「部署与观测」时应呈现明确的激活高亮态，其余预设不激活
    expect(buttonsWithText(wrapper, '部署与观测')[0].classList.contains('is-preset-active')).toBe(true);
    expect(buttonsWithText(wrapper, '部署与观测')[0].getAttribute('data-active')).toBe('true');
    expect(buttonsWithText(wrapper, '仅查看')[0].classList.contains('is-preset-active')).toBe(false);
    // 三张卡片内的复选框分组统一使用 4 列网格 + px-[16px]，保证跨卡片列对齐
    const compactGrids = Array.from(rootOf(wrapper).querySelectorAll('.grid-cols-4'));
    expect(compactGrids.length).toBeGreaterThanOrEqual(4);
    for (const grid of compactGrids) {
      expect(grid.className).toContain('px-[16px]');
    }
    expect(rootOf(wrapper).querySelectorAll('.grid-cols-3')).toHaveLength(0);

    // 不再渲染 ? 问号图标；所有权限项统一使用权限名称虚线下划线挂载唯一 Tooltip
    expect(rootOf(wrapper).querySelectorAll('.perm-item-help')).toHaveLength(0);

    // 「成员与角色管理」固定未勾选且置灰不可选，不会写入 modelValue；跟在删除空间后面占第 4 列，不换到第二行；Tooltip 绑在下划线文字上
    const adminRow = Array.from(rootOf(wrapper).querySelectorAll('.perm-item-row')).find(item =>
      item.textContent?.includes('成员与角色管理'),
    );
    const adminInput = adminRow?.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
    const adminLabel = adminRow?.querySelector('.perm-item-label') as HTMLElement | null;
    expect(adminRow?.classList.contains('col-start-1')).toBe(false);
    expect(adminRow?.classList.contains('col-span-2')).toBe(false);
    expect(adminInput?.checked).toBe(false);
    expect(adminInput?.disabled).toBe(true);
    expect(adminRow?.getAttribute('data-tooltip')).toBeNull();
    expect(adminLabel?.className).toContain('border-b');
    expect(adminLabel?.className).toContain('border-dashed');
    expect(adminLabel?.getAttribute('data-tooltip')).toBe(
      '管理空间成员与自定义角色，仅内置「管理员」角色可用，自定义角色不支持授予',
    );
    expect(adminRow?.querySelector('.perm-item-check-wrap')?.getAttribute('data-tooltip')).toBe(
      '仅内置「管理员」角色可用，自定义角色不支持授予',
    );

    // 基础查看权限（查看环境 / 查看应用 / 查看空间）名称 Tooltip 不再重复拼接「基础查看权限，默认必选且不可取消」；原因改挂在 checkbox 上
    for (const label of ['查看环境', '查看应用', '查看空间']) {
      const viewRow = Array.from(rootOf(wrapper).querySelectorAll('.perm-item-row')).find(item =>
        item.textContent?.includes(label),
      );
      const viewLabel = viewRow?.querySelector('.perm-item-label');
      const viewCheck = viewRow?.querySelector('.perm-item-check-wrap');
      expect(viewLabel?.textContent?.trim()).toBe(label);
      expect(viewLabel?.className).toContain('border-dashed');
      expect(viewLabel?.className).toContain('bkms-text-body');
      expect(viewLabel?.className).not.toContain('bkms-text-title');
      expect(viewLabel?.getAttribute('data-tooltip')).not.toContain('基础查看权限，默认必选且不可取消');
      expect(viewCheck?.getAttribute('data-tooltip')).toBe('基础查看权限，默认必选且不可取消');
    }

    for (const label of ['创建应用', '编辑应用', '删除应用', '创建环境', '编辑空间']) {
      const itemLabel = Array.from(rootOf(wrapper).querySelectorAll('.perm-item-row'))
        .find(item => item.textContent?.includes(label))
        ?.querySelector('.perm-item-label');
      expect(itemLabel?.className).toContain('bkms-text-body');
      expect(itemLabel?.className).not.toContain('bkms-text-title');
    }

    // 「删除空间」「删除环境」「删除应用」在可用态无多余解释 tooltip 且无虚线下划线
    for (const label of ['删除应用', '删除环境', '删除空间']) {
      const delRow = Array.from(rootOf(wrapper).querySelectorAll('.perm-item-row')).find(item =>
        item.textContent?.includes(label),
      );
      const delLabel = delRow?.querySelector('.perm-item-label');
      expect(delLabel?.getAttribute('data-tooltip')).toBeNull();
      expect(delLabel?.className).not.toContain('border-dashed');
      expect(delRow?.querySelector('.perm-item-check-wrap')?.getAttribute('data-tooltip')).toBeNull();
    }

    // 「编辑空间」在全部应用下可自由勾选（含点击下划线文字勾选），说明简明不提不含成员与角色管理
    const spaceEditRow = Array.from(rootOf(wrapper).querySelectorAll('.perm-item-row')).find(item =>
      item.textContent?.includes('编辑空间'),
    );
    const spaceEditInput = spaceEditRow?.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
    const spaceEditLabel = spaceEditRow?.querySelector('.perm-item-label') as HTMLElement | null;
    expect(spaceEditInput?.disabled).toBe(false);
    expect(spaceEditRow?.getAttribute('data-tooltip')).toBeNull();
    expect(spaceEditLabel?.className).toContain('border-dashed');
    expect(spaceEditLabel?.getAttribute('data-tooltip')).toBe(
      '修改空间基本信息、集群管理、发布策略、应用默认配置、私有构建机、框架配置模板、北极星接入点及公共环境变量等空间设置',
    );
    expect(spaceEditLabel?.getAttribute('data-tooltip')).not.toContain('不含成员');
    spaceEditLabel?.click();
    await flushPromises();
    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toContain('space.edit');

    // 权限面板按统一顺序展示（应用管理 → 部署与观测 → 环境管理 → 空间管理；部署与观测组内为「部署到环境 / 查看观测数据」）
    const renderedTitles = Array.from(rootOf(wrapper).querySelectorAll('.perm-item-row')).map(row =>
      row.textContent?.replace(/必选|仅管理员/g, '').trim(),
    );
    expect(renderedTitles.slice(0, 14)).toEqual([
      '查看应用',
      '创建应用',
      '编辑应用',
      '删除应用',
      '部署到环境',
      '查看观测数据',
      '查看环境',
      '创建环境',
      '编辑环境',
      '删除环境',
      '查看空间',
      '编辑空间',
      '删除空间',
      '成员与角色管理',
    ]);

    // 点「环境管理」预设应勾选部署、观测及环境管理全部三项（创建/编辑/删除环境）
    const envManageBtn = buttonsWithText(wrapper, '环境管理')[0];
    await userEvent.click(envManageBtn);
    await flushPromises();
    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toEqual([
      'space.view',
      'app.view',
      'env.view',
      'env.deploy',
      'app.observation.view',
      'env.create',
      'env.edit',
      'env.delete',
    ]);

    // 已命中的预设再点一次应清掉，回到仅查看的基础必选权限
    await wrapper.setProps({
      modelValue: wrapper.emitted('update:modelValue')?.at(-1)?.[0] as string[],
    });
    await flushPromises();
    expect(buttonsWithText(wrapper, '环境管理')[0].classList.contains('is-preset-active')).toBe(true);
    await userEvent.click(envManageBtn);
    await flushPromises();
    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toEqual(['space.view', 'app.view', 'env.view']);
  });

  it('当用户取消权限表某一行的勾选时，应保留其他行已勾选的权限', async () => {
    const initial = ['space.view', 'app.view', 'app.edit', 'env.view', 'env.deploy'];
    const wrapper = mount(PermissionPicker, {
      props: { modelValue: initial, scope: { appMode: 'all', envMode: 'all' } },
      global: globalConfig(),
    });
    await flushPromises();
    await setPermission(wrapper, '编辑应用', false);
    await flushPromises();

    const next = wrapper.emitted('update:modelValue')?.[0]?.[0] as string[];
    expect(next).not.toContain('app.edit');
    expect(next).toEqual(expect.arrayContaining(['space.view', 'app.view', 'env.view', 'env.deploy']));
  });

  it('应用管理不区分环境、环境管理与部署观测按生效环境生效：按环境类型不置灰，指定环境禁用创建环境，指定应用仅禁用创建应用与空间管理', async () => {
    const fullPerms = [
      'space.view',
      'app.view',
      'env.view',
      'env.deploy',
      'app.observation.view',
      'app.create',
      'app.edit',
      'app.delete',
      'env.create',
      'env.edit',
      'env.delete',
      'space.edit',
      'space.delete',
    ];
    const wrapper = mount(PermissionPicker, {
      props: {
        modelValue: [...fullPerms],
        scope: {
          appIds: ['app-a', 'app-b'],
          appMode: 'all',
          envMode: 'all',
          envTypes: ['development', 'test'],
        },
      },
      global: globalConfig(),
    });
    await flushPromises();

    const rowOf = (title: string) =>
      Array.from(rootOf(wrapper).querySelectorAll('.perm-item-row')).find(item => item.textContent?.includes(title));
    const inputOf = (title: string) => rowOf(title)?.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
    const helpTooltipOf = (title: string) =>
      rowOf(title)?.querySelector('.perm-item-label')?.getAttribute('data-tooltip') ?? '';
    const tooltipNodesOf = (title: string) => Array.from(rowOf(title)?.querySelectorAll('[data-tooltip]') ?? []);

    // 1. 全部应用 + 按环境类型：不置灰、不清空已勾选权限。指定环境时仅禁用创建环境。
    await wrapper.setProps({
      scope: { appIds: ['app-a', 'app-b'], appMode: 'all', envMode: 'types', envTypes: ['development', 'test'] },
    });
    await flushPromises();
    expect(wrapper.emitted('update:modelValue')).toBeUndefined();
    for (const title of [
      '创建应用',
      '编辑应用',
      '删除应用',
      '部署到环境',
      '查看观测数据',
      '创建环境',
      '编辑环境',
      '删除环境',
      '编辑空间',
      '删除空间',
    ]) {
      expect(inputOf(title)?.disabled).toBe(false);
    }
    expect(textOf(wrapper)).toContain('按环境生效：开发、测试');
    expect(textOf(wrapper)).toContain('所有环境生效');
    expect(textOf(wrapper)).not.toContain('不区分环境');

    await wrapper.setProps({
      scope: {
        appIds: ['app-a', 'app-b'],
        appMode: 'all',
        envMode: 'envs',
        envIDs: ['prod'],
        envTypes: ['development', 'test'],
      },
    });
    await flushPromises();
    const afterSpecifiedEnvs = wrapper.emitted('update:modelValue')?.at(-1)?.[0] as string[] | undefined;
    expect(afterSpecifiedEnvs).toBeDefined();
    expect(afterSpecifiedEnvs).not.toContain('env.create');
    await wrapper.setProps({ modelValue: afterSpecifiedEnvs as string[] });
    await flushPromises();
    expect(inputOf('编辑应用')?.disabled).toBe(false);
    expect(inputOf('删除应用')?.disabled).toBe(false);
    expect(inputOf('创建环境')?.disabled).toBe(true);
    expect(rowOf('创建环境')?.querySelector('.perm-item-check-wrap')?.getAttribute('data-tooltip')).toBe(
      '指定环境不包含之后新建的环境，请改为「全部环境」或「按环境类型」',
    );
    expect(inputOf('编辑环境')?.disabled).toBe(false);
    expect(inputOf('删除环境')?.disabled).toBe(false);

    // 2. 指定应用 + 按环境类型：编辑/删除应用与环境管理（创建/编辑/删除环境）均保持可用，仅创建应用与空间管理置灰并提示需选择「全部应用」
    await wrapper.setProps({
      modelValue: [...fullPerms],
      scope: {
        appIds: ['app-a', 'app-b'],
        appMode: 'apps',
        envMode: 'types',
        envTypes: ['development', 'test'],
      },
    });
    await flushPromises();
    const afterApps = wrapper.emitted('update:modelValue')?.at(-1)?.[0] as string[];
    expect(afterApps).toEqual(
      expect.arrayContaining([
        'app.edit',
        'app.delete',
        'env.deploy',
        'app.observation.view',
        'env.create',
        'env.edit',
        'env.delete',
      ]),
    );
    expect(afterApps).not.toContain('app.create');
    expect(afterApps).not.toContain('space.edit');
    expect(afterApps).not.toContain('space.delete');
    await wrapper.setProps({ modelValue: afterApps });
    await flushPromises();

    expect(rootOf(wrapper).querySelectorAll('.perm-item-help')).toHaveLength(0);
    expect(inputOf('创建环境')?.disabled).toBe(false);
    expect(rowOf('创建环境')?.querySelector('.perm-item-check-wrap')?.getAttribute('data-tooltip')).toBeNull();
    for (const title of ['编辑应用', '创建环境']) {
      const nodes = tooltipNodesOf(title);
      expect(nodes).toHaveLength(1);
      expect(nodes[0].classList.contains('perm-item-label')).toBe(true);
      expect(nodes[0].className).toContain('border-dashed');
    }
    // 禁用项：名称仍挂权限说明，checkbox 单独说明不能勾选的原因
    expect(rowOf('编辑空间')?.querySelector('.perm-item-label')?.getAttribute('data-tooltip')).toContain(
      '需选择「全部应用」',
    );
    expect(rowOf('编辑空间')?.querySelector('.perm-item-check-wrap')?.getAttribute('data-tooltip')).toBe(
      '需选择「全部应用」',
    );
    expect(rowOf('删除空间')?.querySelector('.perm-item-check-wrap')?.getAttribute('data-tooltip')).toBe(
      '需选择「全部应用」',
    );
    expect(rowOf('创建应用')?.querySelector('.perm-item-check-wrap')?.getAttribute('data-tooltip')).toBe(
      '需选择「全部应用」',
    );
    expect(rowOf('删除应用')?.querySelector('.perm-item-check-wrap')?.getAttribute('data-tooltip')).toBeNull();
    expect(rowOf('成员与角色管理')?.querySelector('.perm-item-check-wrap')?.getAttribute('data-tooltip')).toBe(
      '仅内置「管理员」角色可用，自定义角色不支持授予',
    );

    expect(inputOf('编辑应用')?.disabled).toBe(false);
    expect(inputOf('删除应用')?.disabled).toBe(false);
    expect(inputOf('创建环境')?.disabled).toBe(false);
    expect(inputOf('编辑环境')?.disabled).toBe(false);
    expect(inputOf('删除环境')?.disabled).toBe(false);
    expect(inputOf('创建应用')?.disabled).toBe(true);
    expect(inputOf('编辑空间')?.disabled).toBe(true);
    expect(inputOf('删除空间')?.disabled).toBe(true);

    expect(helpTooltipOf('查看应用')).toBe('查看所选范围内的应用列表、实例运行状态、日志、配置、北极星及操作记录');
    expect(helpTooltipOf('查看环境')).toBe('查看所选范围内的环境列表、基本信息及部署状态');
    expect(helpTooltipOf('查看观测数据')).toBe('查看应用与环境「观测数据」页中的监控指标、调用链、日志等可观测数据');
    expect(helpTooltipOf('编辑环境')).toBe('修改所选环境的基本信息、环境配置（环境变量）及集群组件配置');
    expect(helpTooltipOf('创建应用')).toBe('在当前空间下新建应用。需选择「全部应用」。');
    expect(helpTooltipOf('编辑应用')).toBe(
      '修改应用配置（部署配置、配置文件、环境变量）、构建配置、网络访问、组件配置及仪表盘等应用设置',
    );
    expect(helpTooltipOf('部署到环境')).toBe(
      '在所选环境执行部署、回滚、移除部署、扩缩容、灰度、调整权重、编辑北极星、删除实例及创建特性环境等操作',
    );
    expect(helpTooltipOf('创建环境')).toBe(
      '在所选生效环境范围内新建标准环境（特性环境只需对应环境的「部署到环境」权限即可创建）',
    );
    expect(helpTooltipOf('编辑空间')).toBe(
      '修改空间基本信息、集群管理、发布策略、应用默认配置、私有构建机、框架配置模板、北极星接入点及公共环境变量等空间设置。需选择「全部应用」。',
    );
    // 「删除空间」在指定应用被禁用时仅展示禁用原因 tooltip，不附加多余字面解释
    expect(helpTooltipOf('删除空间')).toBe('需选择「全部应用」');
    expect(helpTooltipOf('删除应用')).toBe('');
    expect(helpTooltipOf('删除环境')).toBe('');
    expect(textOf(wrapper)).toContain('作用于：已选 2 个应用');
    expect(textOf(wrapper)).toContain('所有环境生效');
    expect(textOf(wrapper)).not.toContain('需选择「全部应用」');
    expect(textOf(wrapper)).toContain('观测数据按环境隔离。指定应用后，仍能看到这些环境里其他应用的观测数据。');
    // 三个预设在指定应用 + 按环境类型下也全部可用（环境管理不再受限于全部应用）
    expect(buttonsWithText(wrapper, '环境管理')[0].hasAttribute('disabled')).toBe(false);
  });

  it('未传 scope 时权限选择器按默认全部应用、全部环境渲染，且可通过仅查看预设清回基础权限', async () => {
    const wrapper = mount(PermissionPicker, {
      props: { modelValue: ['app.edit'] },
      global: globalConfig(),
    });
    await flushPromises();

    expect(textOf(wrapper)).toContain('作用于：全部应用');
    expect(textOf(wrapper)).toContain('所有环境生效');
    const viewOnlyBtn = buttonsWithText(wrapper, '仅查看')[0];
    expect(viewOnlyBtn.classList.contains('is-preset-active')).toBe(false);

    await userEvent.click(viewOnlyBtn);
    await flushPromises();

    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toEqual(['space.view', 'app.view', 'env.view']);
  });

  it('预设按后端可用权限与当前范围过滤，全部可选权限都被禁用时置灰并展示禁用原因', async () => {
    mocks.listWorkspaceRoles.mockResolvedValue({
      data: [],
      permissions: ['space.view', 'app.view', 'env.view', 'env.create'],
    });
    const wrapper = mount(PermissionPicker, {
      props: {
        modelValue: [],
        scope: { envMode: 'envs', envIDs: ['prod'] },
      },
      global: globalConfig(),
    });
    await flushPromises();

    // 环境管理预设中仅 env.create 后端可用，但指定环境范围下创建环境被禁用
    const envManageBtn = buttonsWithText(wrapper, '环境管理')[0];
    expect(envManageBtn.hasAttribute('disabled')).toBe(true);
    expect(envManageBtn.classList.contains('is-preset-disabled')).toBe(true);
    expect(envManageBtn.getAttribute('data-tooltip')).toBe(
      '指定环境不包含之后新建的环境，请改为「全部环境」或「按环境类型」',
    );
    expect(buttonsWithText(wrapper, '仅查看')[0].hasAttribute('disabled')).toBe(false);
  });

  it('点击预设时只写入后端可用且当前范围允许的权限', async () => {
    mocks.listWorkspaceRoles.mockResolvedValue({
      data: [],
      permissions: ['space.view', 'app.view', 'env.view', 'env.deploy'],
    });
    const wrapper = mount(PermissionPicker, {
      props: {
        modelValue: [],
        scope: { appMode: 'all', envMode: 'all' },
      },
      global: globalConfig(),
    });
    await flushPromises();

    // 环境管理预设包含 5 项，但后端只下发 env.deploy，因此只应勾选这一项
    await userEvent.click(buttonsWithText(wrapper, '环境管理')[0]);
    await flushPromises();

    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toEqual([
      'space.view',
      'app.view',
      'env.view',
      'env.deploy',
    ]);
  });

  it('当编辑指定环境角色时，即使环境列表未加载也不应清空原环境范围', async () => {
    mocks.updateRoleOutputObj.mockResolvedValue({});
    const candidate = role({
      envScope: {
        envs: [
          { id: 'env-1', name: 'huiwen1', type: 'development' },
          { id: 'env-2', name: 'huiwen', type: 'development' },
        ],
        envTypes: [],
        mode: 'envs',
      },
      roleCode: 'custom-envs-edit',
      name: '指定环境角色',
      permissions: ['space.view', 'app.view', 'env.view', 'env.deploy'],
    });
    const wrapper = mount(RoleEditDrawer, {
      props: { appList: [], envList: [], isShow: false, role: candidate },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();
    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    await (state.handleSubmit as () => Promise<void>)();
    await flushPromises();

    const payload = mocks.updateRoleOutputObj.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.envScope).toEqual({ envIDs: ['env-1', 'env-2'], mode: 'envs' });
  });

  it('编辑历史角色未改范围时不应静默剔除已被禁用规则命中的历史权限，克隆同样保留', async () => {
    mocks.updateRoleOutputObj.mockResolvedValue({});
    setRoles([]);
    const candidate = role({
      envScope: { envs: [{ id: 'env-1', name: 'test-1', type: 'test' }], envTypes: [], mode: 'envs' },
      roleCode: 'legacy-env-manage',
      name: '历史环境管理',
      permissions: ['space.view', 'app.view', 'env.view', 'env.deploy', 'env.create'],
    });
    const editWrapper = mount(RoleEditDrawer, {
      props: {
        appList: [],
        envList: [{ id: 'env-1', name: 'test-1', type: 'test' }],
        isShow: false,
        role: candidate,
      },
      global: globalConfig(),
    });
    await editWrapper.setProps({ isShow: true });
    await flushPromises();
    const editState = (editWrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    expect((editState.draft as { permissions: string[] }).permissions).toContain('env.create');
    await (editState.handleSubmit as () => Promise<void>)();
    await flushPromises();
    const editPayload = mocks.updateRoleOutputObj.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(editPayload.permissions).toContain('env.create');

    const createWrapper = mount(RoleCreateDrawer, {
      props: { appList: [], envList: [], isShow: false, source: candidate },
      global: globalConfig(),
    });
    await createWrapper.setProps({ isShow: true });
    await flushPromises();
    const createState = (createWrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    await (createState.handleSubmit as () => Promise<void>)();
    await flushPromises();
    const createPayload = mocks.createRoleOutputObj.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(createPayload.permissions).toContain('env.create');
  });

  it('手动收起空间管理后切换到指定应用，应自动展开空间管理卡片并保留查看空间必选', async () => {
    const wrapper = mount(PermissionPicker, {
      props: {
        modelValue: [],
        scope: { appMode: 'all', envMode: 'all' },
      },
      global: globalConfig(),
    });
    await flushPromises();
    const spaceTitle = Array.from(rootOf(wrapper).querySelectorAll('.bk-card-head span, .font-bold')).find(
      node => node.textContent?.trim() === '空间管理',
    ) as HTMLElement | undefined;
    expect(spaceTitle).toBeTruthy();
    await userEvent.click(spaceTitle as HTMLElement);
    await flushPromises();

    const viewSpaceRowVisible = () =>
      Array.from(rootOf(wrapper).querySelectorAll('.perm-item-row')).some(row => row.textContent?.includes('查看空间'));
    // jsdom 不做布局，直接检查空间管理内容容器 display
    const spaceCard = Array.from(rootOf(wrapper).querySelectorAll('div')).find(
      node => node.textContent?.includes('空间管理') && node.className.includes('bkms-bg-card'),
    ) as HTMLElement | undefined;
    const contentHidden = () =>
      Array.from(rootOf(wrapper).querySelectorAll('div')).some(
        node => (node as HTMLElement).style.display === 'none' && node.textContent?.includes('查看空间'),
      );
    expect(spaceCard).toBeTruthy();
    expect(contentHidden()).toBe(true);

    await wrapper.setProps({
      scope: { appMode: 'apps', appIds: ['app-a'], envMode: 'all' },
    });
    await flushPromises();
    expect(contentHidden()).toBe(false);
    expect(textOf(wrapper)).toContain('查看空间');
    expect(viewSpaceRowVisible()).toBe(true);
  });

  it('历史已授予但当前范围禁用的权限应显示已勾选并允许显式取消', async () => {
    mocks.updateRoleOutputObj.mockResolvedValue({});
    const candidate = role({
      envScope: { envs: [{ id: 'env-1', name: 'test-1', type: 'test' }], envTypes: [], mode: 'envs' },
      roleCode: 'legacy-visible',
      name: '历史环境管理',
      permissions: ['space.view', 'app.view', 'env.view', 'env.deploy', 'env.create'],
    });
    const wrapper = mount(RoleEditDrawer, {
      props: {
        appList: [],
        envList: [{ id: 'env-1', name: 'test-1', type: 'test' }],
        isShow: false,
        role: candidate,
      },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const row = Array.from(rootOf(wrapper).querySelectorAll('.perm-item-row')).find(item =>
      item.textContent?.includes('创建环境'),
    );
    const input = row?.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
    expect(input?.checked).toBe(true);
    expect(input?.disabled).toBe(false);
    expect(row?.querySelector('.perm-item-check-wrap')?.getAttribute('data-tooltip')).toContain('取消勾选后将移除');

    await setPermission(wrapper, '创建环境', false);
    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    expect((state.draft as { permissions: string[] }).permissions).not.toContain('env.create');

    await (state.handleSubmit as () => Promise<void>)();
    await flushPromises();
    const payload = mocks.updateRoleOutputObj.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.permissions).not.toContain('env.create');
  });

  it('历史指定环境部分无法识别时应提示并阻止提交', async () => {
    mocks.updateRoleOutputObj.mockResolvedValue({});
    const candidate = role({
      envScope: {
        envs: [
          { id: 'env-1', name: 'test-1', type: 'test' },
          { id: '', name: 'ghost-env', type: 'test' },
        ],
        envTypes: [],
        mode: 'envs',
      },
      roleCode: 'legacy-missing-env',
      name: '含失效环境角色',
      permissions: ['space.view', 'app.view', 'env.view', 'env.deploy'],
    });
    const wrapper = mount(RoleEditDrawer, {
      props: {
        appList: [],
        envList: [{ id: 'env-1', name: 'test-1', type: 'test' }],
        isShow: false,
        role: candidate,
      },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();
    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    await (state.handleSubmit as () => Promise<void>)();
    await flushPromises();

    expect(textOf(wrapper)).toContain('以下环境已不存在或无法识别：ghost-env，请重新选择');
    expect(mocks.updateRoleOutputObj).not.toHaveBeenCalled();
  });

  it('预设部分权限被当前范围禁用时仍可执行其余权限，并展示被跳过项的原因', async () => {
    const wrapper = mount(PermissionPicker, {
      props: {
        modelValue: [],
        scope: { appMode: 'all', envMode: 'envs', envIDs: ['e1'] },
      },
      global: globalConfig(),
    });
    await flushPromises();
    const envManageBtn = buttonsWithText(wrapper, '环境管理')[0];
    expect(envManageBtn.hasAttribute('disabled')).toBe(false);
    expect(envManageBtn.getAttribute('data-tooltip')).toBe(
      '指定环境不包含之后新建的环境，请改为「全部环境」或「按环境类型」',
    );
    await userEvent.click(envManageBtn);
    await flushPromises();
    const next = wrapper.emitted('update:modelValue')?.at(-1)?.[0] as string[];
    expect(next).toEqual(expect.arrayContaining(['env.deploy', 'app.observation.view', 'env.edit', 'env.delete']));
    expect(next).not.toContain('env.create');
  });

  it('当编辑角色按指定应用或按环境类型提交时，payload 应保留用户范围并按新规则过滤权限', async () => {
    mocks.updateRoleOutputObj.mockResolvedValue({});
    const candidate = role({
      appScope: { apps: [], mode: 'all' },
      envScope: { envs: [], envTypes: ['development', 'test'], mode: 'types' },
      roleCode: 'custom-env-scoped',
      name: '开发测试环境管理',
      permissions: ['space.view', 'app.view', 'env.view', 'env.deploy', 'env.create', 'env.edit', 'env.delete'],
    });
    const wrapper = mount(RoleEditDrawer, {
      props: {
        appList: [{ id: 'app-a', name: 'app-a' }],
        envList: [],
        isShow: false,
        role: candidate,
      },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    const draft = state.draft as { appIDs: string[]; appMode: string; envMode: string; permissions: string[] };

    // 全部应用 + 按环境类型：env.create / env.edit / app.edit / space.edit 全部保留（环境类型不再禁用它们）
    draft.permissions = [
      'space.view',
      'app.view',
      'env.view',
      'env.deploy',
      'app.edit',
      'env.create',
      'env.edit',
      'space.edit',
    ];
    await (state.handleSubmit as () => Promise<void>)();
    await flushPromises();
    expect(textOf(wrapper)).not.toContain('角色描述');
    const envScopedPayload = mocks.updateRoleOutputObj.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(envScopedPayload).not.toHaveProperty('description');
    expect(envScopedPayload.appScope).toEqual({ mode: 'all' });
    expect(envScopedPayload.envScope).toEqual({ envTypes: ['development', 'test'], mode: 'types' });
    expect(envScopedPayload.permissions).toEqual(
      expect.arrayContaining(['env.deploy', 'app.edit', 'env.create', 'env.edit', 'space.edit']),
    );

    // 切到指定应用 + 按环境类型：保留 app.edit 与 env.create / env.edit，仅过滤掉 app.create 与 space.edit
    draft.appMode = 'apps';
    draft.appIDs = ['app-a'];
    draft.envMode = 'types';
    draft.permissions = [
      'space.view',
      'app.view',
      'env.view',
      'env.deploy',
      'app.create',
      'app.edit',
      'env.create',
      'env.edit',
      'space.edit',
    ];
    await (state.handleSubmit as () => Promise<void>)();
    await flushPromises();
    const appScopedPayload = mocks.updateRoleOutputObj.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(appScopedPayload.appScope).toEqual({ appIDs: ['app-a'], mode: 'apps' });
    expect(appScopedPayload.envScope).toEqual({ envTypes: ['development', 'test'], mode: 'types' });
    expect(appScopedPayload.permissions).toEqual(
      expect.arrayContaining(['env.deploy', 'app.edit', 'env.create', 'env.edit']),
    );
    expect(appScopedPayload.permissions).not.toContain('app.create');
    expect(appScopedPayload.permissions).not.toContain('space.edit');
  });

  it('当用户查看角色详情时，成员信息标题应带上当前成员数量', async () => {
    const custom = role({ roleCode: 'custom-prod-release', name: '生产环境发布员' });
    setRoles([custom]);
    mocks.listWorkspaceRoleUsers.mockResolvedValue(['sre_tom', 'zhaoliu', 'wangwu', 'lisi']);
    const wrapper = mount(SpaceRoles, {
      props: { activeId: custom.roleCode, appList: [], canManage: true, envList: [] },
      global: globalConfig(),
    });
    await flushPromises();

    const memberHeading = Array.from(rootOf(wrapper).querySelectorAll('h3')).find(item =>
      item.textContent?.includes('成员信息'),
    );
    expect(memberHeading?.textContent?.replace(/\s+/g, ' ').trim()).toBe('成员信息 ( 4 )');
  });

  it('快速切换角色时，先发后到的成员响应不应覆盖当前角色', async () => {
    const first = role({ roleCode: 'role-a', name: '角色A' });
    const second = role({ roleCode: 'role-b', name: '角色B' });
    setRoles([first, second]);
    let resolveFirst: ((names: string[]) => void) | undefined;
    mocks.listWorkspaceRoleUsers.mockImplementation((params: { roleCode?: string }) => {
      if (params.roleCode === 'role-a') {
        return new Promise<string[]>(resolve => {
          resolveFirst = resolve;
        });
      }
      return Promise.resolve(['bob']);
    });
    const wrapper = mount(SpaceRoles, {
      props: { activeId: 'role-a', appList: [], canManage: true, envList: [] },
      global: globalConfig(),
    });
    await flushPromises();
    await wrapper.setProps({ activeId: 'role-b' });
    await flushPromises();
    resolveFirst?.(['alice', 'alice2']);
    await flushPromises();

    const memberHeading = Array.from(rootOf(wrapper).querySelectorAll('h3')).find(item =>
      item.textContent?.includes('成员信息'),
    );
    expect(memberHeading?.textContent?.replace(/\s+/g, ' ').trim()).toBe('成员信息 ( 1 )');
  });

  it('重命名弹层打开后切换角色应关闭弹层并清空草稿', async () => {
    const first = role({ roleCode: 'role-a', name: '角色A' });
    const second = role({ roleCode: 'role-b', name: '角色B' });
    setRoles([first, second]);
    const wrapper = mount(SpaceRoles, {
      props: { activeId: 'role-a', appList: [], canManage: true, envList: [] },
      global: globalConfig(),
      attachTo: document.body,
    });
    await flushPromises();

    const renameItem = Array.from(rootOf(wrapper).querySelectorAll('.bk-dropdown-item')).find(
      item => item.textContent?.trim() === '重命名',
    ) as HTMLElement;
    renameItem.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await flushPromises();
    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    expect(state.renameVisible).toBe(true);
    expect((state.renameDraft as { name: string }).name).toBe('角色A');

    await wrapper.setProps({ activeId: 'role-b' });
    await flushPromises();
    expect(state.renameVisible).toBe(false);
    expect((state.renameDraft as { name: string }).name).toBe('');
    wrapper.unmount();
  });

  it('重命名角色时应保留原有角色描述', async () => {
    const described = role({
      description: '生产环境发布角色',
      roleCode: 'custom-described',
      name: '旧名称',
    });
    setRoles([described]);
    const wrapper = mount(SpaceRoles, {
      props: { activeId: described.roleCode, appList: [], canManage: true, envList: [] },
      global: globalConfig(),
    });
    await flushPromises();
    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    (state.renameDraft as { name: string }).name = '新名称';
    await (state.submitRename as () => Promise<void>)();

    const payload = mocks.updateRoleOutputObj.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload).toMatchObject({ name: '新名称', description: '生产环境发布角色' });
  });

  it('角色成员刷新标识变化时应重新拉取当前角色成员', async () => {
    setRoles([customRole]);
    mocks.listWorkspaceRoleUsers.mockResolvedValue(['alice']);
    const wrapper = mount(SpaceRoles, {
      props: { activeId: customRole.roleCode, appList: [], canManage: true, envList: [], refreshKey: 0 },
      global: globalConfig(),
    });
    await flushPromises();
    const callCount = mocks.listWorkspaceRoleUsers.mock.calls.length;
    mocks.listWorkspaceRoleUsers.mockResolvedValue(['alice', 'bob']);
    await wrapper.setProps({ refreshKey: 1 });
    await flushPromises();

    expect(mocks.listWorkspaceRoleUsers.mock.calls.length).toBe(callCount + 1);
    const memberHeading = Array.from(rootOf(wrapper).querySelectorAll('h3')).find(item =>
      item.textContent?.includes('成员信息'),
    );
    expect(memberHeading?.textContent?.replace(/\s+/g, ' ').trim()).toBe('成员信息 ( 2 )');
  });

  it('当用户查看内置角色详情时，应仅提供克隆操作', async () => {
    const wrapper = mount(SpaceRoles, {
      props: { activeId: builtinDeveloper.roleCode, appList: [], canManage: true, envList: [] },
      global: globalConfig(),
      attachTo: document.body,
    });
    await flushPromises();

    expect(buttonsWithText(wrapper, '编辑')).toHaveLength(0);
    expect(rootOf(wrapper).querySelector('.role-more-btn')).toBeNull();
    const cloneButton = buttonsWithText(wrapper, '克隆')[0];
    expect(cloneButton).toBeTruthy();
    await userEvent.click(cloneButton);
    await flushPromises();
    expect(wrapper.emitted('cloneRole')?.[0]?.[0]).toMatchObject({ roleCode: builtinDeveloper.roleCode });
    expect(wrapper.emitted('editRole')).toBeUndefined();
    expect(wrapper.emitted('deleteRole')).toBeUndefined();
    wrapper.unmount();
  });

  it('当用户打开自定义角色详情时，应提供重命名、删除菜单以及编辑、克隆入口', async () => {
    const wrapper = mount(SpaceRoles, {
      props: { activeId: customRole.roleCode, appList: [], canManage: true, envList: [] },
      global: globalConfig(),
      attachTo: document.body,
    });
    await flushPromises();

    expect(buttonsWithText(wrapper, '编辑')).toHaveLength(1);
    expect(buttonsWithText(wrapper, '克隆')).toHaveLength(1);
    const items = Array.from(rootOf(wrapper).querySelectorAll('.bk-dropdown-item'));
    expect(items.map(item => item.textContent?.trim())).toEqual(['重命名', '删除']);
    await userEvent.click(buttonsWithText(wrapper, '编辑')[0]);
    await flushPromises();
    expect(wrapper.emitted('editRole')?.[0]?.[0]).toMatchObject({ roleCode: customRole.roleCode });
    wrapper.unmount();
  });

  it('当用户点击克隆按钮与更多菜单的删除时，应分别抛出 cloneRole 与 deleteRole', async () => {
    const wrapper = mount(SpaceRoles, {
      props: { activeId: customRole.roleCode, appList: [], canManage: true, envList: [] },
      global: globalConfig(),
      attachTo: document.body,
    });
    await flushPromises();

    await userEvent.click(buttonsWithText(wrapper, '克隆')[0]);
    await flushPromises();
    expect(wrapper.emitted('cloneRole')?.[0]?.[0]).toMatchObject({ roleCode: customRole.roleCode });

    const items = Array.from(rootOf(wrapper).querySelectorAll('.bk-dropdown-item'));
    const deleteItem = items.find(item => item.textContent?.trim() === '删除') as HTMLElement | undefined;
    deleteItem?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await flushPromises();
    expect(wrapper.emitted('deleteRole')?.[0]?.[0]).toMatchObject({ roleCode: customRole.roleCode });
    wrapper.unmount();
  });

  it('当非空间管理员点击角色操作时，应禁用按钮与菜单项且不抛出写操作事件', async () => {
    const wrapper = mount(SpaceRoles, {
      props: { activeId: customRole.roleCode, appList: [], canManage: false, envList: [] },
      global: globalConfig(),
      attachTo: document.body,
    });
    await flushPromises();

    const editButton = buttonsWithText(wrapper, '编辑')[0];
    const cloneButton = buttonsWithText(wrapper, '克隆')[0];
    expect(editButton.hasAttribute('disabled')).toBe(true);
    expect(cloneButton.hasAttribute('disabled')).toBe(true);
    const items = Array.from(rootOf(wrapper).querySelectorAll('.bk-dropdown-item'));
    expect(items).toHaveLength(2);
    expect(items.every(item => item.classList.contains('is-disabled'))).toBe(true);
    editButton.click();
    cloneButton.click();
    for (const item of items) item.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await flushPromises();
    for (const event of ['cloneRole', 'editRole', 'deleteRole']) expect(wrapper.emitted(event)).toBeUndefined();
    wrapper.unmount();
  });

  it('当用户查看角色详情时，应移除自定义角色顶部多余范围说明 Alert、按与编辑抽屉一致的分组展示权限与灰/蓝徽标，并为权限项绑定虚线下划线 Tooltip', async () => {
    const builtinAdmin = role({
      appScope: { apps: [], mode: 'all' },
      builtin: true,
      envScope: { envs: [], envTypes: [], mode: 'all' },
      roleCode: 'admin',
      name: '管理员',
      permissions: [
        'space.view',
        'space.edit',
        'space.delete',
        'app.view',
        'app.create',
        'app.edit',
        'app.delete',
        'env.view',
        'app.observation.view',
        'env.deploy',
        'env.create',
        'env.edit',
        'env.delete',
      ],
    });
    const envManageRole = role({
      appScope: { apps: [], mode: 'all' },
      envScope: { envs: [], envTypes: ['development', 'test'], mode: 'types' },
      roleCode: 'custom-env-manage',
      name: '测试环境管理员',
      permissions: [
        'space.view',
        'app.view',
        'app.edit',
        'app.delete',
        'env.view',
        'env.deploy',
        'env.create',
        'env.edit',
        'env.delete',
      ],
    });
    const spaceLevelRole = role({
      appScope: { apps: [], mode: 'all' },
      envScope: { envs: [], envTypes: [], mode: 'all' },
      roleCode: 'custom-space-admin',
      name: '空间维护者',
      permissions: ['space.view', 'space.edit', 'space.delete', 'app.view', 'app.create', 'env.view', 'env.deploy'],
    });
    setRoles([builtinAdmin, builtinDeveloper, customRole, envManageRole, spaceLevelRole]);

    const adminWrapper = mount(SpaceRoles, {
      props: { activeId: builtinAdmin.roleCode, appList: [], canManage: true, envList: [] },
      global: globalConfig(),
    });
    await flushPromises();
    const adminText = textOf(adminWrapper);
    expect(adminText).toContain('内置角色的权限和生效范围不可修改，可克隆为自定义角色后再调整。');
    expect(adminText).toContain('应用权限');
    expect(adminText).toContain('应用管理');
    expect(adminText).toContain('部署与观测');
    expect(adminText).toContain('环境管理');
    expect(adminText).toContain('空间管理');
    expect(adminText).toContain('成员与角色管理');

    for (const { expectedEnv, expectedNeutral, hasEnvManageCard, target } of [
      { expectedEnv: ['按环境生效：test'], expectedNeutral: [], hasEnvManageCard: false, target: customRole },
      {
        expectedEnv: ['按环境生效：开发、测试', '按环境生效：开发、测试'],
        expectedNeutral: ['所有环境生效', '所有环境生效'],
        hasEnvManageCard: true,
        target: envManageRole,
      },
      {
        expectedEnv: [],
        expectedNeutral: ['所有环境生效', '所有环境生效', '所有环境生效', '所有环境生效'],
        hasEnvManageCard: true,
        target: spaceLevelRole,
      },
    ]) {
      const wrapper = mount(SpaceRoles, {
        props: { activeId: target.roleCode, appList: [], canManage: true, envList: [] },
        global: globalConfig(),
      });
      await flushPromises();
      const text = textOf(wrapper);
      expect(text).toContain('应用范围');
      expect(text).toContain('生效环境');
      expect(text).not.toContain('应用管理权限不区分环境，仅按应用范围生效；部署与观测权限按下方所选生效环境生效。');
      expect(text).not.toContain(
        '环境管理与部署、观测权限按下方所选生效环境生效；应用管理权限不区分环境，按应用范围生效。',
      );
      expect(text).not.toContain(
        '空间管理与应用管理权限不区分环境，作用于全部应用；部署与观测、环境管理按下方所选生效环境生效。',
      );
      expect(text).not.toContain('当前角色仅包含下方勾选范围内的操作权限。');

      const neutralBadgeEls = Array.from(rootOf(wrapper).querySelectorAll('.scope-badge-neutral'));
      const envBadgeEls = Array.from(rootOf(wrapper).querySelectorAll('.scope-badge-env'));
      const neutralBadges = neutralBadgeEls.map(el => el.textContent?.trim());
      const envBadges = envBadgeEls.map(el => el.textContent?.trim());
      for (const badge of [...neutralBadgeEls, ...envBadgeEls]) {
        expect(badge.className).toMatch(/small/);
      }
      expect(neutralBadges).toEqual(expectedNeutral);
      expect(envBadges).toEqual(expectedEnv);
      expect(Boolean(rootOf(wrapper).querySelector('.env-scoped-card'))).toBe(hasEnvManageCard);
    }

    // 校验查看态权限项的虚线下划线 Tooltip 与编辑抽屉完全一致（含最新北极星口径，删除类无虚线无 tips）
    const envManageWrapper = mount(SpaceRoles, {
      props: { activeId: envManageRole.roleCode, appList: [], canManage: true, envList: [] },
      global: globalConfig(),
    });
    await flushPromises();
    const labelOf = (name: string) =>
      Array.from(rootOf(envManageWrapper).querySelectorAll('.perm-view-label')).find(
        el => el.textContent?.trim() === name,
      );

    expect(labelOf('查看应用')?.getAttribute('data-tooltip')).toBe(
      '查看所选范围内的应用列表、实例运行状态、日志、配置、北极星及操作记录',
    );
    expect(labelOf('查看应用')?.className).toContain('border-dashed');
    expect(labelOf('编辑应用')?.getAttribute('data-tooltip')).toBe(
      '修改应用配置（部署配置、配置文件、环境变量）、构建配置、网络访问、组件配置及仪表盘等应用设置',
    );
    expect(labelOf('部署到环境')?.getAttribute('data-tooltip')).toBe(
      '在所选环境执行部署、回滚、移除部署、扩缩容、灰度、调整权重、编辑北极星、删除实例及创建特性环境等操作',
    );
    expect(labelOf('查看环境')?.getAttribute('data-tooltip')).toBe('查看所选范围内的环境列表、基本信息及部署状态');
    expect(labelOf('编辑环境')?.getAttribute('data-tooltip')).toBe(
      '修改所选环境的基本信息、环境配置（环境变量）及集群组件配置',
    );
    expect(labelOf('删除应用')?.getAttribute('data-tooltip')).toBeNull();
    expect(labelOf('删除应用')?.className).not.toContain('border-dashed');
    expect(labelOf('删除环境')?.getAttribute('data-tooltip')).toBeNull();
    expect(labelOf('删除环境')?.className).not.toContain('border-dashed');
  });
});

describe('成员管理：生效范围', () => {
  it('当用户打开顶部应用范围与纵向 3 行生效环境表单时，应常驻各选项说明并按模式在对应选项下展开选择器', async () => {
    const allWrapper = mountScopeForm({ envMode: 'all' });
    expect(textOf(allWrapper)).toContain('所有应用都生效，包括新增的应用也会生效');
    expect(textOf(allWrapper)).toContain('生效环境');
    expect(textOf(allWrapper)).not.toContain('作用于下方蓝色标注区域');
    expect(textOf(allWrapper)).toContain('所有环境都生效，包括新增的环境也会生效');
    expect(textOf(allWrapper)).toContain('针对所选环境类型生效，该类型下新增环境也会生效');
    expect(textOf(allWrapper)).toContain('指定环境');
    expect(rootOf(allWrapper).querySelector('[data-testid="env-group-selector"]')).toBeNull();

    const envsWrapper = mountScopeForm({ envMode: 'envs' });
    expect(rootOf(envsWrapper).querySelector('[data-testid="env-group-selector"]')).not.toBeNull();
  });

  it('部署与观测及环境管理蓝色微徽标应明确区分全部环境、按环境类型与指定环境（含未选与超过 3 个简写）', async () => {
    const envList = [
      { id: 'e1', name: 'dev-1', displayName: '开发环境', kind: 'standard' },
      { id: 'e2', name: 'test-1', displayName: '测试环境', kind: 'standard' },
      { id: 'e3', name: 'stage-1', displayName: '预发布环境', kind: 'standard' },
      { id: 'e4', name: 'prod-1', displayName: '生产环境', kind: 'standard' },
    ];
    const wrapper = mount(PermissionPicker, {
      props: {
        modelValue: [],
        scope: { appMode: 'all', envList, envMode: 'all', envIDs: [], envTypes: [] },
      },
      global: globalConfig(),
    });
    await flushPromises();
    expect(textOf(wrapper)).toContain('所有环境生效');

    await wrapper.setProps({ scope: { appMode: 'all', envList, envMode: 'types', envTypes: [] } });
    await flushPromises();
    expect(textOf(wrapper)).toContain('按环境生效：请先选择环境类型');
    expect(rootOf(wrapper).querySelector('.scope-badge-env-suffix.is-empty')).not.toBeNull();

    await wrapper.setProps({
      scope: { appMode: 'all', envList, envMode: 'types', envTypes: ['development', 'test'] },
    });
    await flushPromises();
    expect(textOf(wrapper)).toContain('按环境生效：开发、测试');

    await wrapper.setProps({ scope: { appMode: 'all', envList, envMode: 'envs', envIDs: [] } });
    await flushPromises();
    expect(textOf(wrapper)).toContain('按环境生效：请先选择环境');

    await wrapper.setProps({
      scope: { appMode: 'all', envList, envMode: 'envs', envIDs: ['e1', 'e2'] },
    });
    await flushPromises();
    expect(textOf(wrapper)).toContain('按环境生效：开发环境、测试环境');

    await wrapper.setProps({
      scope: { appMode: 'all', envList, envMode: 'envs', envIDs: ['e1', 'e2', 'e3', 'e4'] },
    });
    await flushPromises();
    expect(textOf(wrapper)).toContain('按环境生效：开发环境、测试环境、预发布环境等 4 个环境');
  });

  it('当用户将顶部生效环境切换到按环境类型时，应展示四个带颜色分类的复选框', async () => {
    const wrapper = mountScopeForm({ envMode: 'types' });
    await flushPromises();

    for (const label of ['开发', '测试', '预发布', '生产']) expect(textOf(wrapper)).toContain(label);
    expect(
      rootOf(wrapper).querySelectorAll('.env-tag-development, .env-tag-test, .env-tag-staging, .env-tag-production'),
    ).toHaveLength(4);
  });

  it('当查看按环境类型生效的自定义角色时，应显示类型名而不是环境名', async () => {
    const scoped = role({
      envScope: { envs: [], envTypes: ['development', 'test'], mode: 'types' },
      roleCode: 'custom-types',
      name: '开发测试角色',
    });
    setRoles([scoped]);
    const wrapper = mount(SpaceRoles, {
      props: { activeId: scoped.id, appList: [], canManage: true, envList: [] },
      global: globalConfig(),
    });
    await flushPromises();

    expect(textOf(wrapper)).toContain('按环境类型：开发、测试');
    expect(textOf(wrapper)).toContain('按环境生效：开发、测试');
    expect(textOf(wrapper)).not.toContain('按生效环境');
    expect(textOf(wrapper)).not.toContain('指定环境：');
  });

  it('当在合并编辑角色抽屉打开有成员且指定应用的角色时，应同时展示成员影响与观测数据告警', async () => {
    const wrapper = mount(RoleEditDrawer, {
      props: {
        appList: [{ id: 'app-a', name: 'app-a' }],
        envList: [],
        isShow: false,
        role: customRole,
      },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    expect(textOf(wrapper)).toContain('修改后会同时影响这个角色下的 2 位成员。');
    expect(textOf(wrapper)).toContain('观测数据按环境隔离。指定应用后，仍能看到这些环境里其他应用的观测数据。');
  });
});

describe('成员管理：按成员', () => {
  it('当多租户下成员有显示名称时，成员视角搜索应按显示名称匹配', async () => {
    mocks.listWorkspaceUsers.mockResolvedValue([
      {
        appScope: { all: true, apps: [] },
        envScope: { all: true, envs: [], envTypes: [] },
        roles: [{ builtin: true, roleCode: 'developer' }],
        username: 'alice',
      },
      {
        appScope: { all: true, apps: [] },
        envScope: { all: true, envs: [], envTypes: [] },
        roles: [{ builtin: true, roleCode: 'developer' }],
        username: 'bob',
      },
    ]);
    const wrapper = mount(MemberIndex, { global: globalConfig() });
    await flushPromises();
    useUserNameStore().$patch({ nameMap: { alice: 'Alice Zhang' } });

    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    state.perspective = 'member';
    await flushPromises();
    state.keyword = 'zhang';
    await flushPromises();

    expect(textOf(wrapper)).toContain('alice');
    expect(textOf(wrapper)).not.toContain('bob');
  });

  it('当退出成员唯一的角色时，应提示将失去空间全部权限且只移出该角色', async () => {
    const onlyRole = role({ roleCode: 'custom-1', members: ['alice'], name: '测试环境部署' });
    setRoles([onlyRole]);
    const wrapper = mount(MemberPerspective, {
      props: {
        appList: [],
        canManage: true,
        envList: [],
        member: { roles: [onlyRole], username: 'alice' },
      },
      global: globalConfig(),
    });

    await userEvent.click(rootOf(wrapper).querySelector('button') as HTMLButtonElement);

    const options = mocks.infoBoxOption as { confirmText: string; content: unknown; onConfirm: () => Promise<void> };
    expect(options.confirmText).toBe('退出');
    expect(vnodeText(options.content)).toContain('这是该成员唯一的角色，退出后他在此空间将没有权限');
    await options.onConfirm();
    await flushPromises();

    expect(mocks.removeWorkspaceRoleUser).toHaveBeenCalledWith({
      roleCode: onlyRole.roleCode,
      userID: 'alice',
      workspaceID: 'ws-1',
    });
    expect(mocks.removeWorkspaceUser).not.toHaveBeenCalled();
    expect(mocks.message).toHaveBeenCalledWith({ message: '删除成功', theme: 'success' });
    expect(wrapper.emitted('changed')).toHaveLength(1);
  });

  it('当退出成员多个角色中的一个时，应提示其他角色不受影响且保留其余角色', async () => {
    const first = role({ roleCode: 'custom-1', members: ['alice', 'bob'], name: '测试环境部署' });
    const second = role({ roleCode: 'developer', members: ['alice'], name: '开发者' });
    setRoles([first, second]);
    const wrapper = mount(MemberPerspective, {
      props: {
        appList: [],
        canManage: true,
        envList: [],
        member: { roles: [first, second], username: 'alice' },
      },
      global: globalConfig(),
    });

    const quitButton = buttonsWithText(wrapper, '退出该角色')[0];
    await userEvent.click(quitButton);

    const options = mocks.infoBoxOption as { content: unknown; onConfirm: () => Promise<void> };
    expect(vnodeText(options.content)).toContain('退出后该成员将失去此角色的所有权限，其他角色不受影响');
    await options.onConfirm();
    await flushPromises();

    expect(mocks.removeWorkspaceRoleUser).toHaveBeenCalledWith({
      roleCode: first.roleCode,
      userID: 'alice',
      workspaceID: 'ws-1',
    });
    expect(mocks.message).toHaveBeenCalledWith({ message: '删除成功', theme: 'success' });
  });

  it('当操作对象是其他成员时，角色操作按钮显示移出该角色', () => {
    const onlyRole = role({ roleCode: 'custom-1', members: ['alice', 'bob'], name: '测试环境部署' });
    setRoles([onlyRole]);
    const wrapper = mount(MemberPerspective, {
      props: {
        appList: [],
        canManage: true,
        envList: [],
        member: { roles: [onlyRole], username: 'bob' },
      },
      global: globalConfig(),
    });

    expect(buttonsWithText(wrapper, '移出该角色')).toHaveLength(1);
    expect(buttonsWithText(wrapper, '退出该角色')).toHaveLength(0);
  });

  it('当成员仅有 1 个角色或 0 个角色时，不应展示并集提示与视角切换', () => {
    const onlyRole = role({ roleCode: 'custom-1', members: ['alice'], name: '测试环境部署' });
    setRoles([onlyRole]);

    const singleWrapper = mount(MemberPerspective, {
      props: {
        appList: [],
        canManage: true,
        envList: [],
        member: { roles: [onlyRole], username: 'alice' },
      },
      global: globalConfig(),
    });
    expect(textOf(singleWrapper)).not.toContain('成员权限取所有角色的并集');
    expect(textOf(singleWrapper)).not.toContain('聚合视角');

    const emptyWrapper = mount(MemberPerspective, {
      props: {
        appList: [],
        canManage: true,
        envList: [],
        member: { roles: [], username: 'alice' },
      },
      global: globalConfig(),
    });
    expect(textOf(emptyWrapper)).not.toContain('成员权限取所有角色的并集');
    expect(textOf(emptyWrapper)).not.toContain('聚合视角');
  });

  it('当成员拥有多个自定义角色时，应展示并集提示并可通过「聚合视角」查看合并后的范围与来源角色', async () => {
    const prodDeployer = role({
      roleCode: 'custom-prd',
      name: '生产环境发布员',
      members: ['zhaoliu'],
      appScope: { mode: 'all', apps: [] },
      envScope: {
        mode: 'envs',
        envTypes: [],
        envs: [{ id: 'env-prod', name: 'prod', type: 'production' }],
      },
      permissions: ['space.view', 'app.view', 'app.observation.view', 'env.view', 'env.deploy'],
    });
    const appOps = role({
      roleCode: 'custom-app',
      name: '支付应用研发运维',
      members: ['zhaoliu'],
      appScope: { mode: 'apps', apps: [{ id: 'app-pay', name: '支付服务' }] },
      envScope: { mode: 'types', envTypes: ['development', 'test'], envs: [] },
      permissions: ['space.view', 'app.view', 'app.edit', 'app.observation.view', 'env.view', 'env.deploy'],
    });
    setRoles([prodDeployer, appOps]);

    const appList = [{ id: 'app-pay', displayName: '支付服务', name: 'app-pay' }] as unknown as AppInfoOutputObj[];
    const envList = [
      { id: 'env-prod', displayName: '生产环境', name: 'prod', type: 'production' },
    ] as unknown as EnvOutput[];
    const wrapper = mount(MemberPerspective, {
      props: {
        appList,
        canManage: true,
        envList,
        member: { roles: [prodDeployer, appOps], username: 'zhaoliu' },
      },
      global: globalConfig(),
    });

    expect(textOf(wrapper)).toContain('成员权限取所有角色的并集');
    expect(textOf(wrapper)).toContain('角色视角');
    expect(textOf(wrapper)).toContain('聚合视角');
    expect(textOf(wrapper)).toContain('角色：生产环境发布员');
    expect(textOf(wrapper)).not.toContain('已合并角色');

    await clickAggregateView(wrapper);

    const aggregateText = textOf(wrapper);
    expect(aggregateText).toContain('已合并角色');
    expect(aggregateText).toContain('应用权限');
    expect(aggregateText).toContain('环境管理');
    expect(aggregateText).toContain('空间管理');
    expect(aggregateText).toContain('操作权限');
    expect(aggregateText).toContain('来源角色');
    expect(aggregateText).toContain('编辑应用');
    expect(aggregateText).not.toContain('角色：生产环境发布员');
    const headerRows = Array.from(rootOf(wrapper).querySelectorAll('div')).filter(el => {
      const text = el.textContent?.replace(/\s+/g, '') ?? '';
      return text === '操作权限生效范围来源角色';
    });
    expect(headerRows.length).toBeGreaterThanOrEqual(2);
    const permissionLabel = Array.from(rootOf(wrapper).querySelectorAll('span')).find(
      el => el.textContent?.trim() === '编辑应用',
    );
    expect(permissionLabel?.className).toContain('font-bold');
    expect(permissionLabel?.className).toContain('bkms-text-body');
    expect(permissionLabel?.className).not.toContain('bkms-text-title');
    expect(permissionLabel?.className).not.toContain('font-normal');
    const allAppsLabel = Array.from(rootOf(wrapper).querySelectorAll('span')).find(
      el => el.textContent?.trim() === '全部应用',
    );
    expect(allAppsLabel?.className).toContain('bkms-text-body');
    expect(allAppsLabel?.className).toContain('font-bold');
    expect(allAppsLabel?.className).not.toContain('bkms-text-title');
    expect(allAppsLabel?.className).not.toContain('font-medium');
    const specifiedAppsLabel = Array.from(rootOf(wrapper).querySelectorAll('.text-list-overflow')).find(el =>
      el.textContent?.includes('指定应用：'),
    );
    expect(specifiedAppsLabel?.className).toContain('font-bold');
    const envScopeLists = Array.from(rootOf(wrapper).querySelectorAll('.text-list-overflow')).filter(el => {
      const text = el.textContent ?? '';
      return text.includes('指定环境：') || text.includes('按环境类型：');
    });
    expect(envScopeLists.length).toBeGreaterThan(0);
    expect(envScopeLists.every(el => !el.className.includes('font-bold'))).toBe(true);
    expect(aggregateText).toContain('所有环境生效');
    expect(aggregateText).not.toContain('不区分环境');
    expect(aggregateText).toContain('指定环境：生产环境');
    expect(aggregateText).toContain('指定应用：支付服务');
    expect(aggregateText).toContain('按环境类型：开发、测试');
    expect(aggregateText).toContain('生产环境发布员');
    expect(aggregateText).toContain('支付应用研发运维');
    expect(aggregateText).not.toContain('来源：');
    expect(rootOf(wrapper).querySelector('.perm-scope-cols')).toBeTruthy();
  });

  it('当成员详情内容滚动时，成员名、并集提示和视角切换应留在固定区域', async () => {
    const prodDeployer = role({
      roleCode: 'custom-prd',
      name: '生产环境发布员',
      members: ['zhaoliu'],
      permissions: ['space.view', 'app.view'],
    });
    const appOps = role({
      roleCode: 'custom-app',
      name: '支付应用研发运维',
      members: ['zhaoliu'],
      permissions: ['space.view', 'app.view', 'app.edit'],
    });
    setRoles([prodDeployer, appOps]);
    const wrapper = mount(MemberPerspective, {
      props: {
        appList: [],
        canManage: true,
        envList: [],
        member: { roles: [prodDeployer, appOps], username: 'zhaoliu' },
      },
      global: globalConfig(),
    });

    const header = rootOf(wrapper).querySelector('.member-perspective-header');
    const body = rootOf(wrapper).querySelector('.member-perspective-body');
    expect(header?.textContent).toContain('zhaoliu');
    expect(header?.textContent).toContain('成员权限取所有角色的并集');
    expect(header?.textContent).toContain('角色视角');
    expect(header?.textContent).toContain('聚合视角');
    expect(body?.textContent).toContain('角色：生产环境发布员');
    expect(body?.textContent).not.toContain('成员权限取所有角色的并集');
    expect(body?.className).toContain('overflow-auto');

    await clickAggregateView(wrapper);

    expect(header?.textContent).toContain('聚合视角');
    expect(body?.textContent).toContain('已合并角色');
    expect(body?.textContent).not.toContain('角色视角');
  });

  it('当聚合视角指定应用较多时，应完整列出应用名而不是预先截成省略', async () => {
    const apps = ['支付服务', '订单服务', '库存服务', '会员服务', '结算服务', '消息服务'];
    const appOps = role({
      roleCode: 'custom-apps',
      name: '多应用研发',
      members: ['zhaoliu'],
      appScope: { mode: 'apps', apps: apps.map((name, index) => ({ id: `app-${index}`, name })) },
      envScope: { mode: 'all', envTypes: [], envs: [] },
      permissions: ['space.view', 'app.view', 'app.edit'],
    });
    const viewer = role({
      roleCode: 'custom-view',
      name: '只读角色',
      members: ['zhaoliu'],
      appScope: { mode: 'all', apps: [] },
      envScope: { mode: 'all', envTypes: [], envs: [] },
      permissions: ['space.view', 'app.view'],
    });
    setRoles([appOps, viewer]);
    const wrapper = mount(MemberPerspective, {
      props: {
        appList: apps.map((displayName, index) => ({
          id: `app-${index}`,
          displayName,
          name: `app-${index}`,
        })) as unknown as AppInfoOutputObj[],
        canManage: true,
        envList: [],
        member: { roles: [appOps, viewer], username: 'zhaoliu' },
      },
      global: globalConfig(),
    });
    await clickAggregateView(wrapper);
    const aggregateText = textOf(wrapper);
    for (const name of apps) expect(aggregateText).toContain(name);
    expect(aggregateText).toContain('指定应用：');
    expect(aggregateText).not.toContain('等 6 个');
  });

  it('当多角色成员包含内置「管理员」时，聚合视角应提示覆盖全部权限并展示成员与角色管理', async () => {
    const adminRole = role({
      roleCode: 'admin',
      name: '管理员',
      builtin: true,
      members: ['sre_tom'],
      permissions: [
        'space.view',
        'space.edit',
        'space.delete',
        'app.create',
        'app.view',
        'app.observation.view',
        'app.edit',
        'app.delete',
        'env.view',
        'env.deploy',
        'env.create',
        'env.edit',
        'env.delete',
      ],
    });
    const prodDeployer = role({
      roleCode: 'custom-prd',
      name: '生产环境发布员',
      members: ['sre_tom'],
      envScope: {
        mode: 'envs',
        envTypes: [],
        envs: [{ id: 'env-prod', name: 'prod', type: 'production' }],
      },
      permissions: ['space.view', 'app.view', 'app.observation.view', 'env.view', 'env.deploy'],
    });
    setRoles([adminRole, prodDeployer]);

    const wrapper = mount(MemberPerspective, {
      props: {
        appList: [],
        canManage: true,
        envList: [],
        member: { roles: [adminRole, prodDeployer], username: 'sre_tom' },
      },
      global: globalConfig(),
    });

    await clickAggregateView(wrapper);

    const aggregateText = textOf(wrapper);
    expect(aggregateText).toContain('该成员拥有内置「管理员」角色，因此拥有当前空间的全部权限，包括成员与角色管理。');
    expect(aggregateText).toContain('成员与角色管理');
    expect(aggregateText).toContain('生产环境发布员');
    expect(aggregateText).not.toContain('+1 已合并');
    const customRoleTags = Array.from(rootOf(wrapper).querySelectorAll('span')).filter(
      node => node.textContent?.trim() === '生产环境发布员' && node.className.includes('text-bkms-purple-2'),
    );
    expect(customRoleTags.length).toBeGreaterThan(0);
    expect(rootOf(wrapper).querySelector('.perm-scope-absorbed')).toBeNull();
    for (const tag of customRoleTags) {
      expect(tag.className).toContain('bg-bkms-purple-7');
      expect(tag.className).toContain('text-bkms-purple-2');
      expect(tag.className).not.toContain('bg-transparent');
    }
  });

  it('当用户新增成员选择角色时，应只读展示该角色的生效范围与权限', async () => {
    setRoles([customRole]);
    const wrapper = mount(MemberAddSlider, {
      props: { appList: [], canManage: false, envList: [], isShow: false },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    const formModel = state.formModel as { roleID: string; username: string[] };
    const selectedRole = state.selectedRole as RoleOutputObj | undefined;
    const memberScopeText = state.memberScopeText as (roles: RoleOutputObj[]) => { apps: string; envs: string };

    expect(formModel.roleID).toBe('');
    expect(formModel.username).toEqual([]);
    expect(selectedRole).toBeUndefined();
    expect((rootOf(wrapper).querySelector('[data-testid="user-selector"]') as HTMLElement).dataset.disabled).toBe(
      'true',
    );

    formModel.roleID = customRole.roleCode ?? '';
    await flushPromises();
    const selected = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState
      .selectedRole as RoleOutputObj | undefined;

    expect(selected?.roleCode).toBe(customRole.roleCode);
    expect(selected && memberScopeText([selected]).envs).toBe('指定环境：test');
    expect(selected?.permissions).toContain('app.observation.view');
    expect((rootOf(wrapper).querySelector('[data-testid="user-selector"]') as HTMLElement).dataset.disabled).toBe(
      'false',
    );
  });

  it('当空间只有内置角色时，打开新增成员也不应预选角色', async () => {
    setRoles([builtinDeveloper]);
    const wrapper = mount(MemberAddSlider, {
      props: { appList: [], canManage: false, envList: [], isShow: false },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    const formModel = state.formModel as { roleID: string; username: string[] };

    expect(formModel.roleID).toBe('');
    expect(state.selectedRole).toBeUndefined();
    expect((rootOf(wrapper).querySelector('[data-testid="user-selector"]') as HTMLElement).dataset.disabled).toBe(
      'true',
    );
  });

  it('当角色的环境名与环境真实名不一致时，应按环境 id 显示且不出现重复', async () => {
    const envList = envsWithMismatchedNames();
    const envOnly = role({
      envScope: {
        envs: [
          { id: 'env-1', name: 'huiwenxxxx', type: 'development' },
          { id: 'env-2', name: 'huiwen1', type: 'development' },
        ],
        envTypes: [],
        mode: 'envs',
      },
      roleCode: 'custom-envs',
      name: '按环境角色',
    });
    setRoles([envOnly]);
    const wrapper = mount(MemberAddSlider, {
      props: { appList: [], canManage: false, envList, isShow: false },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    const memberScopeText = state.memberScopeText as (roles: RoleOutputObj[]) => { apps: string; envs: string };

    expect(memberScopeText([envOnly]).envs).toBe('指定环境：huiwenxxxx、huiwen1');
  });
});

describe('发布入口：部署与观测权限', () => {
  function mountPermissionHarness(appID: string) {
    mocks.appDetail.appID = appID;
    const Harness = defineComponent({
      setup(_props, { expose }) {
        const api = useSpaceRolePermission();
        expose(api);
        return () => h('div');
      },
    });
    return mount(Harness, { global: globalConfig() });
  }

  it('当用户角色都不覆盖当前环境时，应禁用部署并提示联系空间管理员', async () => {
    const devOnly = role({
      envScope: { envs: [], envTypes: ['development'], mode: 'types' },
      roleCode: 'developer',
      members: ['alice'],
    });
    setRoles([devOnly]);
    const wrapper = mountPermissionHarness('app-denied');
    await flushPromises();
    const api = wrapper.vm as unknown as {
      getPermission: (permission: string, env: unknown) => { allowed: boolean; message: string };
    };
    const prod = { name: 'prod', type: 'production' };

    expect(api.getPermission(PERMISSION_KEY.ENV_DEPLOY, prod).allowed).toBe(false);
    expect(api.getPermission(PERMISSION_KEY.ENV_DEPLOY, prod).message).toBe(
      '暂无 prod 环境的部署权限，请联系空间管理员申请。',
    );
  });

  it('当用户多个角色的范围叠加覆盖环境时，应放行部署且按角色独立判定', async () => {
    const dev = role({
      envScope: { envs: [], envTypes: ['development'], mode: 'types' },
      roleCode: 'dev',
      members: ['alice'],
    });
    const prod = role({
      envScope: { envs: [envRef('prod', 'production')], envTypes: [], mode: 'envs' },
      roleCode: 'prod',
      members: ['alice'],
    });
    setRoles([dev, prod]);
    mocks.listAppEnvs.mockImplementation((params?: { perm?: string }) =>
      Promise.resolve(
        params?.perm === 'deploy'
          ? [
              { id: 'env-dev', name: 'dev', displayName: 'dev', type: 'development', kind: 'standard' },
              { id: 'env-prod', name: 'prod', displayName: 'prod', type: 'production', kind: 'standard' },
            ]
          : [
              { id: 'env-dev', name: 'dev', displayName: 'dev', type: 'development', kind: 'standard' },
              { id: 'env-prod', name: 'prod', displayName: 'prod', type: 'production', kind: 'standard' },
              { id: 'env-staging', name: 'staging', displayName: 'staging', type: 'staging', kind: 'standard' },
            ],
      ),
    );
    const wrapper = mountPermissionHarness('app-union');
    await flushPromises();
    const api = wrapper.vm as unknown as {
      getPermission: (permission: string, env: unknown) => { allowed: boolean; message: string };
    };

    expect(api.getPermission(PERMISSION_KEY.ENV_DEPLOY, { name: 'dev', type: 'development' }).allowed).toBe(true);
    expect(api.getPermission(PERMISSION_KEY.ENV_DEPLOY, { name: 'prod', type: 'production' }).allowed).toBe(true);
    expect(api.getPermission(PERMISSION_KEY.ENV_DEPLOY, { name: 'staging', type: 'staging' }).allowed).toBe(false);
    expect(mocks.listAppEnvs).toHaveBeenCalledWith(expect.objectContaining({ appID: 'app-union', perm: 'deploy' }));
  });

  it('当特性环境来源环境不同时，应按来源环境而不是特性环境名判断部署权限', async () => {
    const prodEnv = { id: 'env-prod', name: 'prod', displayName: '生产', type: 'production', kind: 'standard' };
    const featureEnv = {
      id: 'env-feature',
      name: 'feature-1',
      displayName: '特性环境',
      kind: 'feature',
      sourceEnvID: 'env-prod',
    };
    const prodOnly = role({
      envScope: { envs: [envRef('prod', 'production')], envTypes: [], mode: 'envs' },
      roleCode: 'prod',
      members: ['alice'],
    });
    setRoles([prodOnly]);
    mocks.listAppEnvs.mockImplementation((params?: { perm?: string }) =>
      Promise.resolve(params?.perm === 'deploy' ? [prodEnv] : [prodEnv, featureEnv]),
    );
    const wrapper = mountPermissionHarness('app-feature');
    await flushPromises();
    const api = wrapper.vm as unknown as {
      getPermission: (permission: string, env: unknown) => { allowed: boolean; message: string };
    };

    expect(api.getPermission(PERMISSION_KEY.ENV_DEPLOY, 'feature-1').allowed).toBe(true);
    wrapper.unmount();

    mocks.listAppEnvs.mockImplementation((params?: { perm?: string }) =>
      Promise.resolve(params?.perm === 'deploy' ? [] : [prodEnv, featureEnv]),
    );
    const deniedWrapper = mountPermissionHarness('app-feature-denied');
    await flushPromises();
    const deniedApi = deniedWrapper.vm as unknown as {
      getPermission: (permission: string, env: unknown) => { allowed: boolean; message: string };
    };
    expect(deniedApi.getPermission(PERMISSION_KEY.ENV_DEPLOY, 'feature-1').allowed).toBe(false);
  });

  it('当特性环境判定观测权限时，应同样按来源环境而不是特性环境名判断', async () => {
    mocks.listAppEnvs.mockResolvedValue([
      { id: 'env-prod', name: 'prod', displayName: '生产', type: 'production', kind: 'standard' },
      { id: 'env-feature', name: 'feature-1', displayName: '特性环境', kind: 'feature', sourceEnvID: 'env-prod' },
    ]);
    const prodObs = role({
      envScope: { envs: [envRef('prod', 'production')], envTypes: [], mode: 'envs' },
      roleCode: 'obs',
      members: ['alice'],
      permissions: ['app.observation.view'],
    });
    setRoles([prodObs]);
    const wrapper = mountPermissionHarness('app-feature');
    await flushPromises();
    const api = wrapper.vm as unknown as {
      getPermission: (permission: string, env: unknown) => { allowed: boolean; message: string };
    };

    expect(api.getPermission(PERMISSION_KEY.APP_OBSERVATION_VIEW, 'feature-1').allowed).toBe(true);
    if (prodObs.envScope) prodObs.envScope.envs = [envRef('dev', 'development')];
    expect(api.getPermission(PERMISSION_KEY.APP_OBSERVATION_VIEW, 'feature-1').allowed).toBe(false);
  });

  it('同一应用多个消费组件应共享环境与可部署环境请求，避免重复拉取', async () => {
    setRoles([]);
    mocks.listAppEnvs.mockResolvedValue([]);
    mocks.appDetail.appID = 'app-dedupe';
    const Child = defineComponent({
      setup() {
        useSpaceRolePermission();
        return () => h('div');
      },
    });
    mount(
      defineComponent({
        setup: () => () => h('div', [h(Child), h(Child)]),
      }),
      { global: globalConfig() },
    );
    await flushPromises();

    const calls = mocks.listAppEnvs.mock.calls.filter(call => call[0]?.appID === 'app-dedupe');
    expect(calls).toHaveLength(2);
    expect(calls.filter(call => call[0]?.perm === 'deploy')).toHaveLength(1);
  });

  it('可部署环境结果不应跨加载复用，envList 保持缓存', async () => {
    setActivePinia(createPinia());
    mocks.listAppEnvs.mockResolvedValue([]);
    const store = useAppEnvPermissionStore();
    await store.loadAppEnvPermission('app-cache-check');
    await store.loadAppEnvPermission('app-cache-check');

    const calls = mocks.listAppEnvs.mock.calls.filter(call => call[0]?.appID === 'app-cache-check');
    expect(calls.filter(call => !call[0]?.perm)).toHaveLength(1);
    expect(calls.filter(call => call[0]?.perm === 'deploy')).toHaveLength(2);
  });

  it('refreshEnvList 应刷新当前应用的环境列表缓存', async () => {
    setActivePinia(createPinia());
    let envCalls = 0;
    mocks.listAppEnvs.mockImplementation((params?: { perm?: string }) => {
      if (params?.perm === 'deploy') return Promise.resolve([]);
      envCalls += 1;
      return Promise.resolve(
        envCalls === 1
          ? [{ id: 'env-old', name: 'old', displayName: '旧环境', type: 'test' }]
          : [
              {
                id: 'env-new',
                name: 'new',
                displayName: '新环境',
                kind: 'feature',
                ownerAppID: 'app-refresh',
                status: 'Ready',
                type: 'test',
              },
            ],
      );
    });
    const store = useAppEnvPermissionStore();
    await store.loadAppEnvPermission('app-refresh');
    expect(store.envList.map(env => env.name)).toEqual(['old']);

    await store.refreshEnvList();
    expect(envCalls).toBe(2);
    expect(store.envList.map(env => env.name)).toEqual(['new']);
  });

  it('同应用重新加载可部署环境时应保留旧集合用于展示并进入 loading，不沿用旧结果放行', async () => {
    setActivePinia(createPinia());
    mocks.listAppEnvs.mockResolvedValue([{ id: 'env-prod', name: 'prod', type: 'production' }]);
    const store = useAppEnvPermissionStore();
    await store.loadAppEnvPermission('app-keep');
    expect(store.deployableEnvsLoaded).toBe(true);
    expect(store.deployableEnvNames.has('prod')).toBe(true);

    let resolveDeploy: ((value: EnvOutput[]) => void) | undefined;
    mocks.listAppEnvs.mockImplementation((params?: { perm?: string }) =>
      params?.perm === 'deploy'
        ? new Promise<EnvOutput[]>(resolve => {
            resolveDeploy = resolve;
          })
        : Promise.resolve([]),
    );
    const promise = store.loadAppEnvPermission('app-keep');
    expect(store.deployableEnvsLoaded).toBe(false);
    expect(store.deployableEnvsLoading).toBe(true);
    expect(store.deployableEnvNames.has('prod')).toBe(true);
    resolveDeploy?.([{ id: 'env-test', name: 'test', type: 'test' }]);
    await promise;
    expect(store.deployableEnvsLoaded).toBe(true);
    expect(store.deployableEnvsLoading).toBe(false);
    expect(store.deployableEnvNames.has('prod')).toBe(false);
    expect(store.deployableEnvNames.has('test')).toBe(true);
  });

  it('环境列表加载失败不应标记已加载，下一次加载应重试', async () => {
    setActivePinia(createPinia());
    let envAttempts = 0;
    mocks.listAppEnvs.mockImplementation((params?: { perm?: string }) => {
      if (params?.perm === 'deploy') return Promise.resolve([]);
      envAttempts += 1;
      if (envAttempts === 1) return Promise.reject(new Error('env list failed'));
      return Promise.resolve([{ id: 'env-prod', name: 'prod', type: 'production' }]);
    });
    const store = useAppEnvPermissionStore();
    await store.loadAppEnvPermission('app-env-retry');
    expect(store.envList).toEqual([]);
    expect(envAttempts).toBe(1);
    await store.loadAppEnvPermission('app-env-retry');
    expect(envAttempts).toBe(2);
    expect(store.envList).toHaveLength(1);
  });

  it('角色列表加载失败时非部署权限也应提示权限加载失败', async () => {
    setRoles([]);
    mocks.listWorkspaceRoles.mockRejectedValueOnce(new Error('roles failed'));
    const wrapper = mountPermissionHarness('app-roles-error-msg');
    await flushPromises();
    const api = wrapper.vm as unknown as {
      getPermission: (permission: string, env: unknown) => { allowed: boolean; message: string };
    };

    expect(api.getPermission(PERMISSION_KEY.APP_OBSERVATION_VIEW, { name: 'test', type: 'test' })).toEqual({
      allowed: false,
      loading: false,
      message: '权限加载失败，请重试',
    });
  });

  it('可部署环境接口失败时，应提示权限加载失败而不是无权限', async () => {
    setRoles([]);
    mocks.appDetail.appID = 'app-deploy-failed';
    mocks.listAppEnvs.mockImplementation((params?: { appID?: string; perm?: string }) =>
      params?.perm === 'deploy' ? Promise.reject(new Error('network')) : Promise.resolve([]),
    );
    const wrapper = mountPermissionHarness('app-deploy-failed');
    await flushPromises();
    const api = wrapper.vm as unknown as {
      getPermission: (permission: string, env: unknown) => { allowed: boolean; message: string };
    };

    expect(api.getPermission(PERMISSION_KEY.ENV_DEPLOY, { name: 'prod', type: 'production' })).toEqual({
      allowed: false,
      loading: false,
      message: '权限加载失败，请重试',
    });
  });

  it('当用户角色没有当前环境的观测权限时，应不加载嵌入页并引导联系管理员', async () => {
    const deployOnly = role({
      envScope: { envs: [], envTypes: ['production'], mode: 'types' },
      roleCode: 'deploy-only',
      members: ['alice'],
      name: '生产发布',
      permissions: ['env.deploy'],
    });
    setRoles([deployOnly]);
    const wrapper = mount(Observation, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).toContain('你没有查看观测数据的权限');
    expect(textOf(wrapper)).toContain('请联系空间管理员，在角色权限中勾选「查看观测数据」');
    expect(rootOf(wrapper).querySelector('[data-testid="monitor-iframe"]')).toBeNull();
  });

  it('当权限数据加载失败时，不应误报无权限，也不应加载嵌入页', async () => {
    mocks.listWorkspaceRoles.mockRejectedValue(new Error('listWorkspaceRoles failed'));
    const wrapper = mount(Observation, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).not.toContain('你没有查看观测数据的权限');
    expect(rootOf(wrapper).querySelector('[data-testid="monitor-iframe"]')).toBeNull();
  });

  it('当角色权限加载失败时，观测页应展示重试入口且重试后可恢复', async () => {
    mocks.listWorkspaceRoles.mockRejectedValueOnce(new Error('listWorkspaceRoles failed'));
    const wrapper = mount(Observation, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).toContain('角色权限加载失败');
    const retryButton = buttonsWithText(wrapper, '重试')[0];
    expect(retryButton).toBeTruthy();
    mocks.listWorkspaceRoles.mockResolvedValue({
      data: [builtinDeveloper],
      permissions: PERMISSION_LIST.map(item => item.key),
    });
    await userEvent.click(retryButton);
    await flushPromises();
    expect(textOf(wrapper)).not.toContain('角色权限加载失败');
  });

  it('当权限仍在加载时，不应先闪一屏无权限，也不应加载嵌入页', async () => {
    mocks.listWorkspaceRoles.mockReturnValue(new Promise(() => {}));
    const wrapper = mount(Observation, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).not.toContain('你没有查看观测数据的权限');
    expect(rootOf(wrapper).querySelector('[data-testid="monitor-iframe"]')).toBeNull();
  });

  it('当环境尚未选定时，角色权限已加载也不应闪出无权限页', async () => {
    const deployOnly = role({
      envScope: { envs: [], envTypes: ['production'], mode: 'types' },
      roleCode: 'deploy-only',
      members: ['alice'],
      name: '生产发布',
      permissions: ['env.deploy'],
    });
    setRoles([deployOnly]);
    mocks.trpcEnv.id = '';
    mocks.trpcEnv.name = '';
    mocks.trpcEnv.type = '';
    const wrapper = mount(Observation, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).not.toContain('你没有查看观测数据的权限');
  });
});

describe('环境列表：可部署的人', () => {
  it('当环境没有任何角色覆盖时，应在可部署的人列显示无人可部署', async () => {
    const devOnly = role({
      envScope: { envs: [], envTypes: ['development'], mode: 'types' },
      roleCode: 'developer',
      members: ['alice'],
    });
    setRoles([devOnly]);
    mocks.listEnvs.mockResolvedValue([{ id: 'env-prod', name: 'prod', displayName: '生产', type: 'production' }]);
    mocks.listWorkspaceEnvDeployers.mockResolvedValue([{ deployers: [], envID: 'env-prod', envName: 'prod' }]);
    const wrapper = mount(EnvList, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).toContain('无人可部署');
  });

  it('当环境有多个角色覆盖时，应列出部署人并聚合角色来源提示', async () => {
    const dev = role({
      envScope: { envs: [], envTypes: ['test'], mode: 'types' },
      roleCode: 'developer',
      members: ['alice'],
      name: '开发者',
    });
    const test = role({
      envScope: { envs: [], envTypes: ['test'], mode: 'types' },
      roleCode: 'test-role',
      members: ['alice'],
      name: '测试发布',
    });
    setRoles([dev, test]);
    mocks.listEnvs.mockResolvedValue([{ id: 'env-test', name: 'test', displayName: '测试', type: 'test' }]);
    mocks.listWorkspaceEnvDeployers.mockResolvedValue([
      {
        deployers: [
          {
            allApps: true,
            apps: [],
            roles: [
              { builtin: true, id: 'developer', name: '开发者', roleCode: 'developer' },
              { builtin: false, id: 'test-role', name: '测试发布', roleCode: 'test-role' },
            ],
            username: 'alice',
          },
        ],
        envID: 'env-test',
        envName: 'test',
      },
    ]);
    const wrapper = mount(EnvList, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).toContain('alice');
    expect(textOf(wrapper)).not.toContain('无人可部署');
    const deployer = rootOf(wrapper).querySelector('[data-tooltip="alice（开发者、测试发布）"]');
    expect(deployer?.textContent).toBe('alice');
  });

  it('当 env-deployers 未返回某个环境时，应降级为无人可部署而不是渲染报错', async () => {
    const dev = role({
      envScope: { envs: [], envTypes: ['test'], mode: 'types' },
      roleCode: 'developer',
      members: ['alice'],
    });
    setRoles([dev]);
    mocks.listEnvs.mockResolvedValue([{ id: 'env-new', name: 'new-env', displayName: '新环境', type: 'test' }]);
    mocks.listWorkspaceEnvDeployers.mockResolvedValue([]);
    const wrapper = mount(EnvList, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).toContain('无人可部署');
  });

  it('当 env-deployers 接口失败时，环境列表仍应正常渲染且不残留旧映射', async () => {
    mocks.listEnvs.mockResolvedValue([{ id: 'env-prod', name: 'prod', displayName: '生产', type: 'production' }]);
    mocks.listWorkspaceEnvDeployers.mockRejectedValue(new Error('listWorkspaceEnvDeployers failed'));
    const wrapper = mount(EnvList, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).toContain('--');
    expect(textOf(wrapper)).not.toContain('无人可部署');
  });

  it('环境列表与可部署的人接口应并行请求', async () => {
    let resolveEnvs: ((value: EnvOutput[]) => void) | undefined;
    mocks.listEnvs.mockReturnValue(
      new Promise<EnvOutput[]>(resolve => {
        resolveEnvs = resolve;
      }),
    );
    mocks.listWorkspaceEnvDeployers.mockResolvedValue([]);
    const wrapper = mount(EnvList, { global: globalConfig() });
    await flushPromises();

    expect(mocks.listWorkspaceEnvDeployers).toHaveBeenCalledTimes(1);
    resolveEnvs?.([{ id: 'env-prod', name: 'prod', displayName: '生产', type: 'production' }]);
    await flushPromises();
    expect(textOf(wrapper)).toContain('无人可部署');
  });
});
