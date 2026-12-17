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
 *       ⑧ 内置角色编辑禁用与悬停提示 ⑨ 自定义角色两行说明 ⑩ 范围选项说明常驻
 *       ⑪ 按环境类型分类 Tag 与查看态 ⑫ 有成员改范围合并提示 ⑬ 移除成员按角色/按空间文案差异
 *       ⑭ 多角色并集放行与范围外拦截 ⑮ 特性环境按来源环境判定 ⑯ 无观测权限不加载 iframe
 *       ⑰ 环境列表可部署的人有/无人 ⑱ 新增成员先选角色只读预览 ⑲ 只有内置角色时不预选角色
 * stub/mock：API 全量 vi.mock；bkui 仅 Message/InfoBox 命令式 API 替换，其余真实渲染；
 *            Table/TableColumn 用共享 stub（vxe 在 jsdom 不渲染行）；UserSelector/EnvGroupSelector/
 *            PermissionMatrix/MonitorIframe 为非验证对象契约 stub；
 *            bk-tooltips 指令桩把 binding.content 写成 data-tooltip（binding.disabled 为 true 时不写），
 *            因为 jsdom 下 bkui popper 不挂载；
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

import { DEPLOY_PERMISSION_KEY, OBSERVATION_PERMISSION_KEY, PERMISSION_LIST } from '../../src/common/permissions';
import { useSpaceRolePermission } from '../../src/composables/use-space-role-permission';
import Observation from '../../src/pages/application/detail/observation.vue';
import { useSpaceRoleUpdate } from '../../src/pages/basic/member/composables/use-space-role-update';
import MemberIndex from '../../src/pages/basic/member/index.vue';
import RoleCreateDrawer from '../../src/pages/basic/member/role/role-create-drawer.vue';
import PermissionPicker from '../../src/pages/basic/member/role/role-permission-picker.vue';
import RoleScopeDrawer from '../../src/pages/basic/member/role/role-scope-drawer.vue';
import RoleScopeForm from '../../src/pages/basic/member/role/role-scope-form.vue';
import SpaceRoles from '../../src/pages/basic/member/role/space-roles.vue';
import MemberAddSlider from '../../src/pages/basic/member/user/member-add-slider.vue';
import MemberPerspective from '../../src/pages/basic/member/user/member-perspective.vue';
import EnvList from '../../src/pages/env/env.vue';
import { useSpaceRolesStore } from '../../src/stores/space-roles';
import { useUserNameStore } from '../../src/stores/user-name';
import { i18nGlobalMocks } from '../helpers/mock-i18n';
import { installVxeShims } from '../helpers/mock-table';

import type { EnvOutput } from '../../src/@types/v1/env';
import type { SpaceRoleOutputObj } from '../../src/api/modules-temp/v1/space-roles.d';

const mocks = vi.hoisted(() => ({
  message: vi.fn(),
  infoBox: vi.fn(),
  infoBoxOption: null as null | Record<string, unknown>,
  listSpaceRoles: vi.fn(),
  listSpaceRoleCatalog: vi.fn(),
  createSpaceRoleOutputObj: vi.fn(),
  updateSpaceRole: vi.fn(),
  updateSpaceRoleOutputObj: vi.fn(),
  deleteSpaceRoleOutputObj: vi.fn(),
  getWorkspace: vi.fn(),
  listApps: vi.fn(),
  listEnvs: vi.fn(),
  listAppEnvs: vi.fn(),
  removeWorkspaceUser: vi.fn(),
  addWorkspaceRoleUser: vi.fn(),
  removeRoleUser: vi.fn(),
  listEnvDeployers: vi.fn(),
  listRoleUsers: vi.fn(),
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
  return {
    ...((await importOriginal<object>()) as object),
    Message: mocks.message,
    InfoBox: mocks.infoBox,
    Sideslider: layer,
    Dialog: layer,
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

vi.mock('~/api/modules-temp/space-roles', () => ({
  SpaceRoleService: {
    addWorkspaceRoleUser: mocks.addWorkspaceRoleUser,
    createSpaceRole: mocks.createSpaceRoleOutputObj,
    createSpaceRoleOutputObj: mocks.createSpaceRoleOutputObj,
    deleteSpaceRoleOutputObj: mocks.deleteSpaceRoleOutputObj,
    listEnvDeployers: mocks.listEnvDeployers,
    listRoleUsers: mocks.listRoleUsers,
    listSpaceRoles: mocks.listSpaceRoles,
    listWorkspaceUsers: mocks.listWorkspaceUsers,
    removeRoleUser: mocks.removeRoleUser,
    removeWorkspaceUser: mocks.removeWorkspaceUser,
    updateSpaceRole: mocks.updateSpaceRole,
    updateSpaceRoleOutputObj: mocks.updateSpaceRoleOutputObj,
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
vi.mock('~/stores/trpc-deploy', () => ({ useTrpcDeployStore: () => mocks.trpcEnv }));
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

function setTooltip(el: HTMLElement, binding: { value: unknown }) {
  const raw = binding.value;
  const content = typeof raw === 'string' ? raw : (raw as { content?: string })?.content;
  const disabled = typeof raw === 'object' && raw !== null && Boolean((raw as { disabled?: boolean }).disabled);
  if (content && !disabled) el.setAttribute('data-tooltip', String(content));
  else el.removeAttribute('data-tooltip');
}

const tooltipDirective = {
  mounted(el: HTMLElement, binding: { value: unknown }) {
    setTooltip(el, binding);
  },
  updated(el: HTMLElement, binding: { value: unknown }) {
    setTooltip(el, binding);
  },
};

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

function role(partial: Partial<SpaceRoleOutputObj> & { roleCode: string }): SpaceRoleOutputObj {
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

function mountScopeForm(envMode: 'all' | 'envs' | 'types' = 'all') {
  const baseProps = {
    appList: [],
    envList: [],
    modelValue: {
      appIDs: [],
      appMode: 'all' as const,
      envMode,
      envNames: [],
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

/** bkui 复选框走 beforeChange Promise + change 事件，jsdom 下 userEvent.click 不派发 change，这里直接派发原生事件 */
async function setPermission(wrapper: ReturnType<typeof mount>, label: string, checked: boolean) {
  const target = Array.from(rootOf(wrapper).querySelectorAll('label')).find(item => item.textContent?.includes(label));
  const input = target?.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
  if (!input) throw new Error(`找不到权限复选框：${label}`);
  input.checked = checked;
  input.dispatchEvent(new Event('change', { bubbles: true }));
  await flushPromises();
}

function setRoles(roles: SpaceRoleOutputObj[], loaded = true) {
  const permissions = PERMISSION_LIST.map(item => item.key);
  // 先配 mock 再取 store：store 的 watch(immediate) 会立刻 fetch，需拿到这份数据而不是空 mock
  mocks.listSpaceRoles.mockResolvedValue({ data: roles, permissions });
  const spaceRolesStore = useSpaceRolesStore();
  spaceRolesStore.loaded = loaded;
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
  mocks.listEnvDeployers.mockResolvedValue([]);
  mocks.updateSpaceRole.mockResolvedValue({});
  mocks.updateSpaceRoleOutputObj.mockResolvedValue({});
  mocks.createSpaceRoleOutputObj.mockResolvedValue({});
  mocks.deleteSpaceRoleOutputObj.mockResolvedValue({});
  mocks.removeWorkspaceUser.mockResolvedValue({});
  mocks.addWorkspaceRoleUser.mockResolvedValue({});
  mocks.removeRoleUser.mockResolvedValue({});
  mocks.listRoleUsers.mockResolvedValue([]);
  mocks.listWorkspaceUsers.mockResolvedValue([]);
  mocks.listSpaceRoles.mockResolvedValue({ data: [], permissions: PERMISSION_LIST.map(item => item.key) });
  mocks.listEnvDeployers.mockResolvedValue([]);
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

    expect(draft.name).toBe('开发者 副本');
    expect(draft.members).toEqual([]);
    expect(draft.permissions).toEqual(expect.arrayContaining(builtinDeveloper.permissions));
    expect(draft.envMode).toBe('types');
    expect(draft.envTypes).toEqual(['development', 'test']);
  });

  it('当克隆指定环境的角色时，应按环境 id 还原成空间里的环境名', async () => {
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
      envMode: string;
      envNames: string[];
    };

    expect(draft.envMode).toBe('envs');
    expect(draft.envNames).toEqual(['huiwen1', 'huiwen']);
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

    const payload = mocks.createSpaceRoleOutputObj.mock.calls[0]?.[0] as Record<string, unknown>;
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
      props: { appList: [], envList: [], isShow: false },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();
    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    const duplicateRule = (state.nameRules as { message: string; validator: (value: string) => boolean }[]).find(
      rule => rule.message === '角色名称已存在',
    );

    expect(duplicateRule).toBeDefined();
    expect(duplicateRule?.validator(customRole.name)).toBe(false);
    expect(duplicateRule?.validator(`  ${customRole.name}  `)).toBe(false);
    expect(duplicateRule.validator('新角色')).toBe(true);
    expect(mocks.createSpaceRoleOutputObj).not.toHaveBeenCalled();
  });

  it('当用户勾选部署到环境时，应只追加这一项而不自动勾选编辑应用', async () => {
    const wrapper = mount(PermissionPicker, {
      props: { appLimited: false, modelValue: [] },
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

  it('当用户取消权限表某一行的勾选时，应保留其他行已勾选的权限', async () => {
    const initial = ['space.view', 'app.view', 'app.edit', 'env.view', 'env.deploy'];
    const wrapper = mount(PermissionPicker, {
      props: { appLimited: false, modelValue: initial },
      global: globalConfig(),
    });
    await flushPromises();
    await setPermission(wrapper, '编辑应用', false);
    await flushPromises();

    const next = wrapper.emitted('update:modelValue')?.[0]?.[0] as string[];
    expect(next).not.toContain('app.edit');
    expect(next).toEqual(expect.arrayContaining(['space.view', 'app.view', 'env.view', 'env.deploy']));
  });

  it('当指定应用的角色拥有查看观测数据权限时，应显示观测数据只能按环境隔离的告警', async () => {
    const wrapper = mount(PermissionPicker, {
      props: { appLimited: true, modelValue: ['app.observation.view'] },
      global: globalConfig(),
    });
    await flushPromises();

    expect(textOf(wrapper)).toContain(
      '这个角色指定了应用，但观测数据只能按环境隔离，成员仍能看到这些环境里其他应用的观测数据。',
    );
  });

  it('当角色指定应用时，应禁用并提示编辑空间、删除空间、创建应用，同时清掉已选中的这三项', async () => {
    const wrapper = mount(PermissionPicker, {
      props: {
        appLimited: true,
        modelValue: ['space.edit', 'space.delete', 'app.create', 'app.observation.view'],
      },
      global: globalConfig(),
    });
    await flushPromises();

    const forbiddenLabels = ['编辑空间', '删除空间', '创建应用'];
    for (const label of forbiddenLabels) {
      const item = Array.from(rootOf(wrapper).querySelectorAll('label')).find(node =>
        node.textContent?.includes(label),
      );
      const input = item?.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
      expect(item?.classList.contains('is-disabled') || Boolean(input?.disabled)).toBe(true);
      expect(item?.getAttribute('data-tooltip')).toBe('指定应用时，不能选择编辑空间、删除空间、创建应用');
    }

    const firstEmit = wrapper.emitted('update:modelValue')?.[0]?.[0] as string[];
    expect(firstEmit).not.toContain('space.edit');
    expect(firstEmit).not.toContain('space.delete');
    expect(firstEmit).not.toContain('app.create');
    expect(firstEmit).toContain('app.observation.view');

    expect(textOf(wrapper)).toContain('指定应用时，不能选择编辑空间、删除空间、创建应用');
    expect(textOf(wrapper)).toContain(
      '这个角色指定了应用，但观测数据只能按环境隔离，成员仍能看到这些环境里其他应用的观测数据。',
    );
  });

  it('当角色不限定应用时，编辑空间、删除空间、创建应用应保持可选', async () => {
    const wrapper = mount(PermissionPicker, {
      props: { appLimited: false, modelValue: ['space.view', 'app.view', 'env.view'] },
      global: globalConfig(),
    });
    await flushPromises();

    for (const label of ['编辑空间', '删除空间', '创建应用']) {
      const item = Array.from(rootOf(wrapper).querySelectorAll('label')).find(node =>
        node.textContent?.includes(label),
      );
      const input = item?.querySelector('input[type="checkbox"]') as HTMLInputElement | null;
      expect(item?.classList.contains('is-disabled') || Boolean(input?.disabled)).toBe(false);
    }

    await setPermission(wrapper, '创建应用', true);
    expect(wrapper.emitted('update:modelValue')?.[0]?.[0]).toEqual(
      expect.arrayContaining(['space.view', 'app.view', 'env.view', 'app.create']),
    );
    const spaceEdit = Array.from(rootOf(wrapper).querySelectorAll('label')).find(node =>
      node.textContent?.includes('编辑空间'),
    );
    expect(spaceEdit?.getAttribute('data-tooltip')).toBeNull();
  });

  it('当应用范围从全部切换为指定应用时，应清掉已勾选的空间级权限', async () => {
    const wrapper = mount(PermissionPicker, {
      props: { appLimited: false, modelValue: ['space.view', 'space.edit'] },
      global: globalConfig(),
    });
    await flushPromises();
    expect(wrapper.emitted('update:modelValue')).toBeUndefined();

    await wrapper.setProps({ appLimited: true });
    await flushPromises();

    const emitted = wrapper.emitted('update:modelValue')?.[0]?.[0] as string[];
    expect(emitted).toEqual(['space.view']);
  });

  it('当指定应用时父组件重新设置 modelValue，应再次清掉受限权限', async () => {
    const wrapper = mount(PermissionPicker, {
      props: { appLimited: true, modelValue: ['space.view'] },
      global: globalConfig(),
    });
    await flushPromises();
    expect(wrapper.emitted('update:modelValue')).toBeUndefined();

    await wrapper.setProps({ modelValue: ['space.view', 'space.edit', 'app.create'] });
    await flushPromises();

    const emitted = wrapper.emitted('update:modelValue')?.[0]?.[0] as string[];
    expect(emitted).toEqual(['space.view']);
  });

  it('当角色改为指定应用时，updateScope 提交应移除编辑空间、删除空间、创建应用', async () => {
    const source = role({
      permissions: ['space.view', 'space.edit', 'space.delete', 'app.create', 'env.deploy'],
      roleCode: 'custom-space',
    });
    const Harness = defineComponent({
      setup(_props, { expose }) {
        expose(useSpaceRoleUpdate());
        return () => h('div');
      },
    });
    const wrapper = mount(Harness, { global: globalConfig() });
    const api = wrapper.vm as unknown as {
      updateScope: (params: {
        appScope: { appIDs: string[]; mode: 'apps' };
        envScope: { mode: 'all' };
        role: SpaceRoleOutputObj;
      }) => Promise<void>;
    };

    await api.updateScope({
      appScope: { appIDs: ['app-a'], mode: 'apps' },
      envScope: { mode: 'all' },
      role: source,
    });

    const request = mocks.updateSpaceRole.mock.calls[0]?.[0] as { permissions: string[] };
    expect(request.permissions).not.toContain('space.edit');
    expect(request.permissions).not.toContain('space.delete');
    expect(request.permissions).not.toContain('app.create');
    expect(request.permissions).toContain('space.view');
    expect(request.permissions).toContain('env.deploy');
  });

  it('当用户查看内置角色详情时，应禁用范围与权限编辑并提示先克隆', async () => {
    const wrapper = mount(SpaceRoles, {
      props: { activeId: builtinDeveloper.roleCode, appList: [], canManage: true, envList: [] },
      global: globalConfig(),
    });
    await flushPromises();

    const edits = buttonsWithText(wrapper, '编辑');
    expect(edits).toHaveLength(2);
    for (const button of edits) expect(button.hasAttribute('disabled')).toBe(true);
    expect(edits[0].getAttribute('data-tooltip')).toBe('内置角色的生效范围不可修改，可以克隆成自定义角色再改');
    expect(edits[1].getAttribute('data-tooltip')).toBe('内置角色的权限不可修改，可以克隆成自定义角色再改');
  });

  it('当用户查看自定义角色详情时，应分两行说明权限与环境限制', async () => {
    const wrapper = mount(SpaceRoles, {
      props: { activeId: customRole.roleCode, appList: [], canManage: true, envList: [] },
      global: globalConfig(),
    });
    await flushPromises();

    expect(textOf(wrapper)).toContain('成员只能在下面设置的应用和环境里使用这个角色的权限。');
    expect(textOf(wrapper)).toContain(
      '自定义角色不能修改多个环境共用的配置（如北极星配置、组件等），也不能查看公共环境变量等跨环境的敏感信息。',
    );
  });
});

describe('成员管理：生效范围', () => {
  it('当用户打开生效范围表单时，应在所解释选项后常驻说明文字', async () => {
    const wrapper = mountScopeForm();

    expect(textOf(wrapper)).toContain('所有应用都生效，包括新增的应用也会生效');
    expect(textOf(wrapper)).toContain('所有环境都生效，包括新增的环境也会生效');
    expect(textOf(wrapper)).toContain('针对所选环境类型生效，该类型下新增环境也会生效');
    const typed = mountScopeForm('types');
    expect(textOf(typed)).toContain('针对所选环境类型生效，该类型下新增环境也会生效');
  });

  it('当用户切换到按环境类型时，应展示四个带颜色分类的复选框', async () => {
    const wrapper = mountScopeForm('types');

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
    expect(textOf(wrapper)).not.toContain('指定环境：');
  });

  it('当有成员的角色切换到指定应用时，应在一条提示里说明成员影响与观测数据范围', async () => {
    const wrapper = mount(RoleScopeDrawer, {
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

    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    const notices = state.notices as string[];
    expect(notices).toContain('修改后会同时影响这个角色下的 2 位成员。');
    expect(notices).toContain('观测数据只能按环境隔离，指定应用后，成员仍能看到所选环境里其他应用的观测数据。');
  });
});

describe('成员管理：按成员', () => {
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

    expect(mocks.removeRoleUser).toHaveBeenCalledWith({
      roleCode: onlyRole.roleCode,
      userID: 'alice',
      workspaceID: 'ws-1',
    });
    expect(mocks.removeWorkspaceUser).not.toHaveBeenCalled();
    expect(mocks.message).toHaveBeenCalledWith({ message: '删除成功', theme: 'success' });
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

    await userEvent.click(rootOf(wrapper).querySelector('button') as HTMLButtonElement);

    const options = mocks.infoBoxOption as { content: unknown; onConfirm: () => Promise<void> };
    expect(vnodeText(options.content)).toContain('退出后该成员将失去此角色的所有权限，其他角色不受影响');
    await options.onConfirm();
    await flushPromises();

    expect(mocks.removeRoleUser).toHaveBeenCalledWith({
      roleCode: first.roleCode,
      userID: 'alice',
      workspaceID: 'ws-1',
    });
    expect(mocks.message).toHaveBeenCalledWith({ message: '删除成功', theme: 'success' });
  });

  it('当用户新增成员选择角色时，应只读展示该角色的生效范围与权限', async () => {
    setRoles([customRole]);
    const wrapper = mount(MemberAddSlider, {
      props: { appList: [], envList: [], isShow: false },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    const formModel = state.formModel as { roleID: string; username: string[] };
    const selectedRole = state.selectedRole as SpaceRoleOutputObj | undefined;
    const memberScopeText = state.memberScopeText as (roles: SpaceRoleOutputObj[]) => { apps: string; envs: string };

    expect(formModel.roleID).toBe('');
    expect(formModel.username).toEqual([]);
    expect(selectedRole).toBeUndefined();
    expect((rootOf(wrapper).querySelector('[data-testid="user-selector"]') as HTMLElement).dataset.disabled).toBe(
      'true',
    );

    formModel.roleID = customRole.roleCode;
    await flushPromises();
    const selected = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState
      .selectedRole as SpaceRoleOutputObj | undefined;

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
      props: { appList: [], envList: [], isShow: false },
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
      props: { appList: [], envList, isShow: false },
      global: globalConfig(),
    });
    await wrapper.setProps({ isShow: true });
    await flushPromises();

    const state = (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState;
    const memberScopeText = state.memberScopeText as (roles: SpaceRoleOutputObj[]) => { apps: string; envs: string };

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

    expect(api.getPermission(DEPLOY_PERMISSION_KEY, prod).allowed).toBe(false);
    expect(api.getPermission(DEPLOY_PERMISSION_KEY, prod).message).toBe(
      '你没有部署权限：prod。你的角色都没有覆盖这个环境，请联系空间管理员。',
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
    const wrapper = mountPermissionHarness('app-union');
    await flushPromises();
    const api = wrapper.vm as unknown as {
      getPermission: (permission: string, env: unknown) => { allowed: boolean; message: string };
    };

    expect(api.getPermission(DEPLOY_PERMISSION_KEY, { name: 'dev', type: 'development' }).allowed).toBe(true);
    expect(api.getPermission(DEPLOY_PERMISSION_KEY, { name: 'prod', type: 'production' }).allowed).toBe(true);
    expect(api.getPermission(DEPLOY_PERMISSION_KEY, { name: 'staging', type: 'staging' }).allowed).toBe(false);
  });

  it('当特性环境来源环境不同时，应按来源环境而不是特性环境名判断部署权限', async () => {
    mocks.listAppEnvs.mockResolvedValue([
      { id: 'env-prod', name: 'prod', displayName: '生产', type: 'production', kind: 'standard' },
      { id: 'env-feature', name: 'feature-1', displayName: '特性环境', kind: 'feature', sourceEnvID: 'env-prod' },
    ]);
    const prodOnly = role({
      envScope: { envs: [envRef('prod', 'production')], envTypes: [], mode: 'envs' },
      roleCode: 'prod',
      members: ['alice'],
    });
    setRoles([prodOnly]);
    const wrapper = mountPermissionHarness('app-feature');
    await flushPromises();
    const api = wrapper.vm as unknown as {
      getPermission: (permission: string, env: unknown) => { allowed: boolean; message: string };
    };

    expect(api.getPermission(DEPLOY_PERMISSION_KEY, 'feature-1').allowed).toBe(true);
    prodOnly.envScope.envs = [envRef('dev', 'development')];
    expect(api.getPermission(DEPLOY_PERMISSION_KEY, 'feature-1').allowed).toBe(false);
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

    expect(api.getPermission(OBSERVATION_PERMISSION_KEY, 'feature-1').allowed).toBe(true);
    prodObs.envScope.envs = [envRef('dev', 'development')];
    expect(api.getPermission(OBSERVATION_PERMISSION_KEY, 'feature-1').allowed).toBe(false);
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
    mocks.listSpaceRoles.mockRejectedValue(new Error('listSpaceRoles failed'));
    const wrapper = mount(Observation, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).not.toContain('你没有查看观测数据的权限');
    expect(rootOf(wrapper).querySelector('[data-testid="monitor-iframe"]')).toBeNull();
  });

  it('当权限仍在加载时，不应先闪一屏无权限，也不应加载嵌入页', async () => {
    mocks.listSpaceRoles.mockReturnValue(new Promise(() => {}));
    const wrapper = mount(Observation, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).not.toContain('你没有查看观测数据的权限');
    expect(rootOf(wrapper).querySelector('[data-testid="monitor-iframe"]')).toBeNull();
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
    mocks.listEnvDeployers.mockResolvedValue([{ deployers: [], envID: 'env-prod', envName: 'prod' }]);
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
    mocks.listEnvDeployers.mockResolvedValue([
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
    mocks.listEnvDeployers.mockResolvedValue([]);
    const wrapper = mount(EnvList, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).toContain('无人可部署');
  });

  it('当 env-deployers 接口失败时，环境列表仍应正常渲染且不残留旧映射', async () => {
    mocks.listEnvs.mockResolvedValue([{ id: 'env-prod', name: 'prod', displayName: '生产', type: 'production' }]);
    mocks.listEnvDeployers.mockRejectedValue(new Error('listEnvDeployers failed'));
    const wrapper = mount(EnvList, { global: globalConfig() });
    await flushPromises();

    expect(textOf(wrapper)).toContain('无人可部署');
  });
});
