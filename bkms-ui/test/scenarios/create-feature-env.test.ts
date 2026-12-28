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
 * 场景级测试：创建特性环境的命名空间选择（本头即新增交互的路径清单）。
 * 覆盖：默认独立创建 / 沿用来源及折叠保留 / 联邦来源切换后恢复 / 重开重置与离开确认 /
 * 创建失败重试 / 请求期间防重 / 联邦默认来源 / 来源选择器与侧栏数据不一致 /
 * 组件风险确认、配置跳转及刷新 / 折叠后清单变化重新展开 / 组件信息失败时独立创建仍可提交 / 过期响应 / 成功态提交快照 /
 * 创建中关闭及重开 / 来源列表迟到保留填写 / 局部刷新不改全局详情。
 * 复制变量路径（V=10）：默认不复制 / 折叠保留与成功复制状态 / 空来源禁用提示及偏好恢复 /
 * 加载或失败允许创建 / 失败重试 / 无敏感变量省略括号说明 / 只读搜索与敏感脱敏 / 来源切换竞态 /
 * 侧栏重开请求失效 / 冲突保留重试 / 清理失败沿用已有错误提示。
 * stub/mock：API、应用上下文；来源选择器模拟列表加载与选择事件，侧栏仅省略过渡动画，
 * tooltip 指令以 title 暴露契约。Form、Input、Radio 和未保存修改检测使用真实实现。
 */
import { defineComponent, h, ref } from 'vue';
import type { SetupContext } from 'vue';

import userEvent from '@testing-library/user-event';
import { render, screen, waitFor, within } from '@testing-library/vue';
import { flushPromises } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import CreateFeatureEnv from '~/pages/application/detail/deploy/create-feature-env.vue';

import { i18nGlobalMocks } from '../helpers/mock-i18n';
import { MockedApiError } from '../helpers/mocked-api-error';

import type { AppDetailOutputObj } from '~/@types/v1/app';
import type { EnvOutput } from '~/@types/v1/env';
import type { ScopedEnvVarDetailedOutputObj } from '~/@types/v1/envvars';

/* eslint-disable vue/one-component-per-file -- 场景测试需多个 defineComponent 桩组件分别 stub 重型子件 */
const mocks = vi.hoisted(() => ({
  listAppEnvs: vi.fn(),
  createFeatureEnv: vi.fn(),
  listSourceEnvVars: vi.fn(),
  showApiErrorMessage: vi.fn(),
  getApp: vi.fn(),
  fetchAppDetail: vi.fn(),
  infoBox: vi.fn(),
  created: vi.fn(),
  deploy: vi.fn(),
  resolve: vi.fn(),
  appContext: { appID: 'app-id-1', app: 'app-a', appDetail: null as AppDetailOutputObj | null },
  currentEnv: { name: 'prod' },
  sourceEnvs: [] as EnvOutput[],
  sourceListWait: undefined as Promise<void> | undefined,
}));

vi.mock('vue-i18n', async () => {
  const { ref } = await import('vue');
  const { i18nMockFactory, i18nGlobalMocks } = await import('../helpers/mock-i18n');
  return { ...(await i18nMockFactory()), useI18n: () => ({ locale: ref('zh-CN'), t: i18nGlobalMocks.$t }) };
});
vi.mock('vue-router', async () => {
  const { createRouterMock } = await import('../helpers/mock-router');
  const routerMock = await createRouterMock({
    route: {
      params: { space: 'ws-1', name: 'app-a', type: 'trpc' },
      query: { activeTab: 'overview', view: 'feature-envs', envVars: 'old-env', envName: 'prod' },
    },
  });
  return {
    ...routerMock,
    useRouter: () => ({ ...routerMock.useRouter(), resolve: mocks.resolve }),
  };
});
vi.mock('bkui-vue', async importOriginal => ({
  ...(await importOriginal<object>()),
  InfoBox: mocks.infoBox,
}));
vi.mock('~/api/modules/v1', () => ({
  AppService: { getApp: mocks.getApp },
  EnvService: { listAppEnvs: mocks.listAppEnvs, createFeatureEnv: mocks.createFeatureEnv },
  EnvvarsService: { listDetailedEnvScopedEnvVars: mocks.listSourceEnvVars },
}));
vi.mock('~/common/util', async importOriginal => ({
  ...(await importOriginal<object>()),
  showApiErrorMessage: mocks.showApiErrorMessage,
}));
vi.mock('@blueking/table', async () => (await import('../helpers/mock-table')).tableMockFactory());
vi.mock('~/stores/app-detail', async () => {
  const { reactive } = await import('vue');
  mocks.appContext = reactive(mocks.appContext);
  return { useAppDetail: () => Object.assign(mocks.appContext, { fetchAppDetail: mocks.fetchAppDetail }) };
});
vi.mock('~/stores/trpc-deploy', () => ({ useTrpcDeployStore: () => ({ curEnvItem: mocks.currentEnv }) }));
vi.mock('~/components/env-select-panel/env-select-panel.vue', async () => {
  const { defineComponent, onMounted } = await import('vue');
  return {
    default: defineComponent({
      props: { modelValue: { type: String, default: '' } },
      emits: ['update:modelValue', 'update:item', 'update:envList'],
      setup(_, { emit }) {
        onMounted(async () => {
          await mocks.sourceListWait;
          emit('update:envList', mocks.sourceEnvs);
        });
        return {
          envs: mocks.sourceEnvs,
          selectEnv(name: string) {
            emit('update:modelValue', name);
            emit(
              'update:item',
              mocks.sourceEnvs.find(env => env.name === name),
            );
          },
        };
      },
      template: `<select aria-label="来源环境" :value="modelValue" @change="selectEnv($event.target.value)">
        <option v-for="env in envs" :key="env.id" :value="env.name">{{ env.displayName }}</option>
      </select>`,
    }),
  };
});

const standardEnv: EnvOutput = {
  id: 'prod-id',
  name: 'prod',
  displayName: '生产环境',
  kind: 'standard',
  status: 'Ready',
  cluster: { clusterID: 'cluster-1', namespace: 'source-ns', isFederation: false },
};
const federationEnv: EnvOutput = {
  ...standardEnv,
  id: 'federation-id',
  name: 'prod-gz',
  displayName: '生产环境 - 广州',
  cluster: { clusterID: 'federation-cluster', namespace: 'federation-ns', isFederation: true },
};
const createdEnv: EnvOutput = {
  id: 'feature-id',
  name: 'feat-app-a-1',
  displayName: '订单联调',
  cluster: { namespace: 'source-ns' },
};

const appWithComponents: AppDetailOutputObj = {
  id: 'app-id-1',
  appModelSpec: {
    components: [
      { name: 'redis', type: 'redis' },
      { refWorkspaceCompName: 'mysql', scopeType: 'selected', scopeEnvNames: ['other-env'] },
    ],
  },
};

const sourceVariables: ScopedEnvVarDetailedOutputObj[] = [
  { scopedEnvVar: { key: 'LOG_LEVEL', value: 'debug', description: '日志级别', isSensitive: false } },
  { scopedEnvVar: { key: 'DB_PASSWORD', value: 'masked-value', description: '数据库密码', isSensitive: true } },
];

// 保留富文本中的真实交互节点，便于验证组件配置和独立创建链接。
const I18nTWithSlots = {
  props: {
    keypath: { type: String, default: '' },
    tag: { type: String, default: 'span' },
  },
  setup(props: { keypath: string; tag: string }, { slots }: SetupContext) {
    return () => {
      const children = slots.default?.() ?? [];
      return h(
        props.tag,
        props.keypath.split(/(\{\d+\})/).map(part => {
          const match = part.match(/^\{(\d+)\}$/);
          return match ? children[Number(match[1])] : part;
        }),
      );
    };
  },
};

const SidesliderStub = defineComponent({
  props: { isShow: Boolean, beforeClose: { type: Function, required: true } },
  emits: ['closed', 'update:isShow'],
  watch: {
    isShow(value: boolean) {
      if (!value) this.$emit('closed');
    },
  },
  methods: {
    async closeFromHeader() {
      if (await this.beforeClose()) this.$emit('update:isShow', false);
    },
  },
  template: `<div v-if="isShow"><button @click="closeFromHeader">头部关闭</button>
    <slot name="header" /><slot /></div>`,
});

beforeEach(() => {
  vi.clearAllMocks();
  mocks.appContext.appID = 'app-id-1';
  mocks.appContext.app = 'app-a';
  mocks.appContext.appDetail = { id: 'app-id-1', visibleEnvNames: ['prod'] };
  mocks.currentEnv.name = 'prod';
  mocks.sourceEnvs = [standardEnv, federationEnv];
  mocks.sourceListWait = undefined;
  mocks.listAppEnvs.mockResolvedValue(mocks.sourceEnvs);
  mocks.createFeatureEnv.mockResolvedValue(createdEnv);
  mocks.listSourceEnvVars.mockReset();
  mocks.listSourceEnvVars.mockResolvedValue(sourceVariables);
  mocks.getApp.mockReset();
  mocks.getApp.mockResolvedValue({ id: 'app-id-1', appModelSpec: { components: [] } });
  mocks.fetchAppDetail.mockReset();
  // 真实 store 刷新失败会清空全局详情；局部组件查询不得调用此方法。
  mocks.fetchAppDetail.mockImplementation(async () => {
    mocks.appContext.appDetail = null;
    return null;
  });
  mocks.resolve.mockReturnValue({ href: '/component-config' });
  mocks.infoBox.mockImplementation((options: { onConfirm: () => void }) => options.onConfirm());
  vi.spyOn(window, 'open').mockReturnValue(null);
});

afterEach(() => {
  vi.restoreAllMocks();
});

async function chooseSharedNamespace() {
  const advanced = screen.getByRole('button', { name: '高级设置' });
  if (advanced.getAttribute('aria-expanded') !== 'true') {
    await userEvent.click(advanced);
  }
  await userEvent.click(screen.getByRole('radio', { name: /沿用来源环境/ }));
}

async function fillDisplayName() {
  await userEvent.type(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名'), '订单联调', { delay: null });
}

async function openCreateForm({ waitForSource = true } = {}) {
  const harness = defineComponent({
    components: { CreateFeatureEnv },
    setup() {
      return { isShow: ref(false), created: mocks.created, deploy: mocks.deploy };
    },
    template: `<button @click="isShow = true">打开创建侧栏</button>
      <CreateFeatureEnv v-model:is-show="isShow" @created="created" @deploy="deploy" />`,
  });
  const view = render(harness, {
    global: {
      mocks: i18nGlobalMocks,
      components: { 'i18n-t': I18nTWithSlots },
      stubs: {
        Sideslider: SidesliderStub,
        Popover: { template: '<div><slot /></div>' },
        Dialog: {
          props: ['isShow'],
          emits: ['update:isShow'],
          template: `<div v-if="isShow" role="dialog" aria-label="来源环境变量">
            <slot name="header" /><slot /><button @click="$emit('update:isShow', false)">关闭预览</button></div>`,
        },
      },
      directives: {
        bkloading: {},
        'bk-tooltips': {
          mounted(el: HTMLElement, { value }: { value: { content: string; disabled: boolean } }) {
            el.title = value.disabled ? '' : value.content;
          },
          updated(el: HTMLElement, { value }: { value: { content: string; disabled: boolean } }) {
            el.title = value.disabled ? '' : value.content;
          },
        },
      },
    },
  });
  await userEvent.click(screen.getByRole('button', { name: '打开创建侧栏' }));
  if (waitForSource) {
    await waitFor(() => expect(screen.getByRole('combobox', { name: '来源环境' })).toHaveValue(mocks.currentEnv.name));
  }
  await flushPromises();
  return view;
}

describe('特性环境：创建时选择命名空间', () => {
  it('当用户使用默认设置创建时，应显式提交独立命名空间并展示实际命名空间', async () => {
    await openCreateForm();
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByRole('radio')).not.toBeInTheDocument();
    expect(screen.getByText('命名空间：独立创建')).toBeInTheDocument();
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() =>
      expect(mocks.createFeatureEnv).toHaveBeenCalledWith(
        {
          copyEnvVars: false,
          appID: 'app-id-1',
          displayName: '订单联调',
          sourceEnvID: 'prod-id',
          nsType: 'independent',
        },
        { interceptorErr: false, needStatus: true },
      ),
    );
    expect(await screen.findByText('环境创建成功')).toBeInTheDocument();
    expect(screen.getByText('source-ns')).toBeInTheDocument();
    expect(mocks.created).toHaveBeenCalledWith(createdEnv);
    expect(mocks.deploy).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: '立即部署' }));
    expect(mocks.deploy).toHaveBeenCalledWith(createdEnv);
  });

  it('当用户改选沿用来源环境再折叠高级设置时，应保留选择并提交共享命名空间', async () => {
    await openCreateForm();
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    const namespaceRadios = screen.getAllByRole('radio');
    expect(namespaceRadios[0]).toHaveAccessibleName(/独立创建/);
    expect(namespaceRadios[1]).toHaveAccessibleName(/沿用来源环境/);
    expect(namespaceRadios[1]).not.toHaveAccessibleName(/默认/);
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeChecked();
    expect(screen.queryByTitle('共享命名空间仅支持 AppModel 应用，使用组件的应用无法部署。')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('radio', { name: /沿用来源环境/ }));
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    expect(screen.getByText('命名空间：沿用来源环境')).toBeInTheDocument();
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() =>
      expect(mocks.createFeatureEnv).toHaveBeenCalledWith(expect.objectContaining({ nsType: 'shared' }), {
        interceptorErr: false,
        needStatus: true,
      }),
    );
  });

  it('当用户从独立创建切换到联邦来源时，应改为共享并禁用独立创建，切回非联邦后恢复独立创建', async () => {
    await openCreateForm();
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeChecked();
    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod-gz');
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeDisabled();
    expect(screen.getByRole('radio', { name: /沿用来源环境/ })).toBeChecked();
    expect(
      screen.getByTitle('来源环境（生产环境 - 广州）绑定了联邦集群，暂不支持创建独立的特性环境。'),
    ).toBeInTheDocument();
    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod');
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeEnabled();
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeChecked();
  });

  it('当用户已改选沿用来源环境时，进出联邦来源后应保留沿用', async () => {
    await openCreateForm();
    await chooseSharedNamespace();
    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod-gz');
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeDisabled();
    expect(screen.getByRole('radio', { name: /沿用来源环境/ })).toBeChecked();
    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod');
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeEnabled();
    expect(screen.getByRole('radio', { name: /沿用来源环境/ })).toBeChecked();
  });

  it('当选择器返回联邦来源而侧栏仍缓存普通集群时，应按实际选择禁用独立创建并提交共享', async () => {
    mocks.listAppEnvs.mockResolvedValue([
      standardEnv,
      {
        ...federationEnv,
        displayName: '旧生产环境 - 广州',
        cluster: { ...federationEnv.cluster, isFederation: false },
      },
    ]);
    await openCreateForm();
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    await userEvent.click(screen.getByRole('radio', { name: /独立创建/ }));
    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod-gz');

    const independentRadio = screen.getByRole('radio', { name: /独立创建/ });
    expect(independentRadio).toBeDisabled();
    expect(screen.getByRole('radio', { name: /沿用来源环境/ })).toBeChecked();
    expect(
      screen.getByTitle('来源环境（生产环境 - 广州）绑定了联邦集群，暂不支持创建独立的特性环境。'),
    ).toBeInTheDocument();
    await userEvent.click(independentRadio);
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() =>
      expect(mocks.createFeatureEnv).toHaveBeenCalledWith(
        expect.objectContaining({ sourceEnvID: 'federation-id', nsType: 'shared' }),
        { interceptorErr: false, needStatus: true },
      ),
    );
  });

  it('当选择器返回普通来源而侧栏仍缓存联邦集群时，应允许按实际选择独立创建', async () => {
    mocks.sourceEnvs = [standardEnv, { ...federationEnv, cluster: { ...federationEnv.cluster, isFederation: false } }];
    mocks.listAppEnvs.mockResolvedValue([standardEnv, federationEnv]);
    await openCreateForm();
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod-gz');

    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeEnabled();
    await userEvent.click(screen.getByRole('radio', { name: /独立创建/ }));
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() =>
      expect(mocks.createFeatureEnv).toHaveBeenCalledWith(
        expect.objectContaining({ sourceEnvID: 'federation-id', nsType: 'independent' }),
        { interceptorErr: false, needStatus: true },
      ),
    );
  });

  it('当默认来源为联邦环境且选择器仅同步列表时，应禁用独立创建并使用当前展示名提示', async () => {
    mocks.currentEnv.name = 'prod-gz';
    mocks.listAppEnvs.mockResolvedValue([
      standardEnv,
      {
        ...federationEnv,
        displayName: '旧生产环境 - 广州',
        cluster: { ...federationEnv.cluster, isFederation: false },
      },
    ]);
    await openCreateForm();
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));

    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeDisabled();
    expect(
      screen.getByTitle('来源环境（生产环境 - 广州）绑定了联邦集群，暂不支持创建独立的特性环境。'),
    ).toBeInTheDocument();
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() =>
      expect(mocks.createFeatureEnv).toHaveBeenCalledWith(
        expect.objectContaining({ sourceEnvID: 'federation-id', nsType: 'shared' }),
        { interceptorErr: false, needStatus: true },
      ),
    );
  });

  it('当用户只修改命名空间后取消并重新打开时，应提示未保存修改且恢复独立创建和折叠状态', async () => {
    await openCreateForm();
    await chooseSharedNamespace();
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    await waitFor(() => expect(mocks.infoBox).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.queryByRole('button', { name: '创建' })).not.toBeInTheDocument());
    await userEvent.click(screen.getByRole('button', { name: '打开创建侧栏' }));
    expect(await screen.findByText('命名空间：独立创建')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    expect(mocks.infoBox).toHaveBeenCalledTimes(1);
  });

  it('当用户创建失败后重试时，应保留表单与命名空间选择并且只在成功后通知刷新', async () => {
    mocks.createFeatureEnv.mockRejectedValueOnce(new MockedApiError());
    await openCreateForm();
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    await userEvent.click(screen.getByRole('radio', { name: /独立创建/ }));
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() => expect(mocks.createFeatureEnv).toHaveBeenCalledTimes(1));
    expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('订单联调');
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeChecked();
    expect(mocks.created).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    expect(await screen.findByText('环境创建成功')).toBeInTheDocument();
    expect(mocks.createFeatureEnv).toHaveBeenNthCalledWith(2, expect.objectContaining({ nsType: 'independent' }), {
      interceptorErr: false,
      needStatus: true,
    });
    expect(mocks.created).toHaveBeenCalledTimes(1);
  });

  it('当用户在创建请求尚未完成时重复点击创建，应只发起一次请求', async () => {
    let resolveCreate!: (value: EnvOutput) => void;
    mocks.createFeatureEnv.mockImplementation(
      () =>
        new Promise(resolve => {
          resolveCreate = resolve;
        }),
    );
    await openCreateForm();
    await fillDisplayName();
    const createButton = screen.getByRole('button', { name: '创建' });
    await userEvent.click(createButton);
    await waitFor(() => expect(mocks.createFeatureEnv).toHaveBeenCalledTimes(1));
    await userEvent.click(createButton);
    expect(mocks.createFeatureEnv).toHaveBeenCalledTimes(1);
    resolveCreate(createdEnv);
    expect(await screen.findByText('环境创建成功')).toBeInTheDocument();
  });

  it('当创建期间经头部关闭侧栏后后台成功时，应通知刷新且不重新展示成功页', async () => {
    let resolveCreate!: (value: EnvOutput) => void;
    mocks.createFeatureEnv.mockImplementation(
      () =>
        new Promise(resolve => {
          resolveCreate = resolve;
        }),
    );
    await openCreateForm();
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() => expect(mocks.createFeatureEnv).toHaveBeenCalledTimes(1));
    await userEvent.click(screen.getByRole('button', { name: '头部关闭' }));
    await waitFor(() => expect(screen.queryByRole('button', { name: '创建' })).not.toBeInTheDocument());

    resolveCreate(createdEnv);
    await flushPromises();
    expect(mocks.created).toHaveBeenCalledExactlyOnceWith(createdEnv);
    expect(screen.queryByText('环境创建成功')).not.toBeInTheDocument();
    expect(mocks.deploy).not.toHaveBeenCalled();
  });

  it('当关闭重开后上次创建成功时，应刷新列表但保留新表单内容和未保存标记', async () => {
    let resolveCreate!: (value: EnvOutput) => void;
    mocks.createFeatureEnv.mockImplementation(
      () =>
        new Promise(resolve => {
          resolveCreate = resolve;
        }),
    );
    await openCreateForm();
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() => expect(mocks.createFeatureEnv).toHaveBeenCalledTimes(1));
    await userEvent.click(screen.getByRole('button', { name: '头部关闭' }));
    await userEvent.click(screen.getByRole('button', { name: '打开创建侧栏' }));
    await userEvent.type(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名'), '新一轮联调');

    resolveCreate(createdEnv);
    await flushPromises();
    expect(mocks.created).toHaveBeenCalledExactlyOnceWith(createdEnv);
    expect(screen.queryByText('环境创建成功')).not.toBeInTheDocument();
    expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('新一轮联调');
    await userEvent.click(screen.getByRole('button', { name: '头部关闭' }));
    expect(mocks.infoBox).toHaveBeenCalledTimes(2);
  });

  it('当切换应用后旧应用的创建请求成功时，不应通知当前应用刷新或展示旧成功页', async () => {
    let resolveCreate!: (value: EnvOutput) => void;
    mocks.createFeatureEnv.mockImplementation(
      () =>
        new Promise(resolve => {
          resolveCreate = resolve;
        }),
    );
    await openCreateForm();
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() => expect(mocks.createFeatureEnv).toHaveBeenCalledTimes(1));
    mocks.getApp.mockResolvedValue({ id: 'app-id-2', appModelSpec: { components: [] } });
    mocks.appContext.appID = 'app-id-2';
    await waitFor(() => expect(mocks.getApp).toHaveBeenLastCalledWith({ appID: 'app-id-2' }));

    resolveCreate(createdEnv);
    await flushPromises();
    expect(mocks.created).not.toHaveBeenCalled();
    expect(screen.queryByText('环境创建成功')).not.toBeInTheDocument();
  });

  it('当用户当前环境绑定联邦集群时，应保留该来源并支持默认共享创建', async () => {
    mocks.currentEnv.name = 'prod-gz';
    await openCreateForm();
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');
    expect(screen.getByText('命名空间：沿用来源环境')).toBeInTheDocument();
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() =>
      expect(mocks.createFeatureEnv).toHaveBeenCalledWith(
        expect.objectContaining({
          sourceEnvID: 'federation-id',
          nsType: 'shared',
        }),
        { interceptorErr: false, needStatus: true },
      ),
    );
  });

  it('当默认来源是联邦且应用有组件时，应选中沿用来源环境并展开高级设置', async () => {
    mocks.currentEnv.name = 'prod-gz';
    mocks.getApp.mockResolvedValue(appWithComponents);
    await openCreateForm();

    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('radio', { name: /沿用来源环境/ })).toBeChecked();
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeDisabled();
    expect(screen.getByText(/来源环境是联邦集群，暂不能「独立创建」。/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '创建' })).toBeDisabled();
  });

  it('当联邦来源已确定后组件风险才返回时，应补展开高级设置', async () => {
    let resolveDetail!: (value: AppDetailOutputObj) => void;
    mocks.currentEnv.name = 'prod-gz';
    mocks.getApp.mockImplementation(
      () =>
        new Promise(resolve => {
          resolveDetail = resolve;
        }),
    );
    await openCreateForm();
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');
    expect(screen.getByText('命名空间：沿用来源环境')).toBeInTheDocument();

    resolveDetail(appWithComponents);
    await waitFor(() =>
      expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'true'),
    );
    expect(screen.getByRole('radio', { name: /沿用来源环境/ })).toBeChecked();
    expect(screen.getByText(/来源环境是联邦集群，暂不能「独立创建」。/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '创建' })).toBeDisabled();
  });

  it('当组件风险早于联邦来源返回时，应在来源确定后选中沿用并展开高级设置', async () => {
    let resolveList!: () => void;
    mocks.sourceListWait = new Promise(resolve => {
      resolveList = resolve;
    });
    mocks.currentEnv.name = 'prod-gz';
    mocks.getApp.mockResolvedValue(appWithComponents);
    await openCreateForm({ waitForSource: false });
    await flushPromises();
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');
    expect(screen.getByText('命名空间：独立创建')).toBeInTheDocument();

    resolveList();
    await waitFor(() => expect(screen.getByRole('combobox', { name: '来源环境' })).toHaveValue('prod-gz'));
    await waitFor(() =>
      expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'true'),
    );
    expect(screen.getByRole('radio', { name: /沿用来源环境/ })).toBeChecked();
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeDisabled();
    expect(screen.getByText(/来源环境是联邦集群，暂不能「独立创建」。/)).toBeInTheDocument();
  });

  it('当高级设置处于折叠时改选联邦来源且应用有组件，应展开并选中沿用来源环境', async () => {
    mocks.getApp.mockResolvedValue(appWithComponents);
    await openCreateForm();
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');

    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod-gz');
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('radio', { name: /沿用来源环境/ })).toBeChecked();
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeDisabled();
    expect(screen.getByText(/来源环境是联邦集群，暂不能「独立创建」。/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '创建' })).toBeDisabled();
  });

  it('当应用配置了任意组件时，应在改选沿用来源后展开风险提示，并在确认前阻止共享创建，失败后可保留确认重试', async () => {
    mocks.getApp.mockResolvedValue(appWithComponents);
    mocks.createFeatureEnv.mockRejectedValueOnce(new MockedApiError());
    await openCreateForm();

    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '创建' })).toBeEnabled();
    await chooseSharedNamespace();
    expect(
      screen.getByText(/应用使用了组件（.*redis.*mysql.*），沿用来源环境创建的特性环境将无法部署。/),
    ).toBeInTheDocument();
    const acknowledgement = screen.getByRole('checkbox', { name: '我已知晓风险，仍要沿用来源环境创建' });
    const createButton = screen.getByRole('button', { name: '创建' });
    expect(acknowledgement).not.toBeChecked();
    expect(createButton).toBeDisabled();
    await fillDisplayName();
    await userEvent.click(createButton);
    expect(mocks.createFeatureEnv).not.toHaveBeenCalled();

    await userEvent.click(acknowledgement);
    expect(screen.getByRole('radio', { name: /沿用来源环境/ })).toBeChecked();
    expect(createButton).toBeEnabled();
    await userEvent.click(createButton);
    await waitFor(() => expect(mocks.createFeatureEnv).toHaveBeenCalledTimes(1));
    expect(acknowledgement).toBeChecked();
    expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('订单联调');
    expect(mocks.created).not.toHaveBeenCalled();

    await userEvent.click(createButton);
    expect(await screen.findByText('环境创建成功')).toBeInTheDocument();
    expect(mocks.createFeatureEnv).toHaveBeenNthCalledWith(
      2,
      {
        copyEnvVars: false,
        appID: 'app-id-1',
        displayName: '订单联调',
        sourceEnvID: 'prod-id',
        nsType: 'shared',
      },
      { interceptorErr: false, needStatus: true },
    );
    expect(screen.queryByRole('button', { name: '立即部署' })).not.toBeInTheDocument();
    expect(screen.queryByText('特性环境使用独立的配置文件、环境变量，不继承来源环境的配置。')).not.toBeInTheDocument();
    expect(screen.getByText(/应用使用了组件，沿用来源环境的特性环境将无法部署。/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '调整配置' })).toBeInTheDocument();
    expect(mocks.created).toHaveBeenCalledTimes(1);
    expect(mocks.deploy).not.toHaveBeenCalled();
  });

  it('当应用使用组件且保持默认独立创建时，应隐藏风险确认并保留立即部署', async () => {
    mocks.getApp.mockResolvedValue(appWithComponents);
    await openCreateForm();
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '创建' })).toBeEnabled();
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    expect(await screen.findByText('环境创建成功')).toBeInTheDocument();
    expect(mocks.createFeatureEnv).toHaveBeenCalledWith(expect.objectContaining({ nsType: 'independent' }), {
      interceptorErr: false,
      needStatus: true,
    });
    await userEvent.click(screen.getByRole('button', { name: '立即部署' }));
    expect(mocks.deploy).toHaveBeenCalledWith(createdEnv);
  });

  it('当使用组件的应用选择联邦来源时，应禁止独立创建并要求确认，保留来源切换和折叠前的填写内容', async () => {
    mocks.getApp.mockResolvedValue(appWithComponents);
    await openCreateForm();
    await fillDisplayName();
    await chooseSharedNamespace();
    await userEvent.click(screen.getByRole('checkbox', { name: '我已知晓风险，仍要沿用来源环境创建' }));
    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod-gz');
    expect(screen.getByRole('radio', { name: /独立创建/ })).toBeDisabled();
    expect(screen.getByText(/来源环境是联邦集群，暂不能「独立创建」。/)).toBeInTheDocument();
    expect(screen.getByRole('checkbox')).toBeChecked();
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    expect(screen.getByText('命名空间：沿用来源环境')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    expect(screen.getByRole('checkbox')).toBeChecked();
    expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('订单联调');
    await userEvent.click(screen.getByRole('checkbox'));
    expect(screen.getByRole('button', { name: '创建' })).toBeDisabled();
    await userEvent.click(screen.getByRole('checkbox'));
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    expect(await screen.findByText('环境创建成功')).toBeInTheDocument();
    expect(mocks.createFeatureEnv).toHaveBeenCalledWith(
      expect.objectContaining({ nsType: 'shared', sourceEnvID: 'federation-id' }),
      { interceptorErr: false, needStatus: true },
    );
    expect(screen.queryByRole('button', { name: '立即部署' })).not.toBeInTheDocument();
    expect(screen.getByText(/来源环境是联邦集群，暂不能「独立创建」。/)).toBeInTheDocument();
  });

  it('当只勾选风险确认后关闭并重开时，应提示未保存修改并恢复默认独立创建', async () => {
    mocks.getApp.mockResolvedValue(appWithComponents);
    await openCreateForm();
    await chooseSharedNamespace();
    await userEvent.click(screen.getByRole('checkbox'));
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    await waitFor(() => expect(mocks.infoBox).toHaveBeenCalledTimes(1));
    await userEvent.click(screen.getByRole('button', { name: '打开创建侧栏' }));
    expect(await screen.findByText('命名空间：独立创建')).toBeInTheDocument();
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');
    expect(screen.getByRole('button', { name: '创建' })).toBeEnabled();
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    expect(mocks.infoBox).toHaveBeenCalledTimes(1);
  });

  it('当组件信息仍在加载时，独立创建可以提交；改选沿用来源后应阻止创建，加载完成后显示风险且不覆盖用户输入', async () => {
    let resolveDetail!: (value: AppDetailOutputObj) => void;
    mocks.getApp.mockImplementation(
      () =>
        new Promise(resolve => {
          resolveDetail = resolve;
        }),
    );
    await openCreateForm();
    await fillDisplayName();
    expect(screen.getByRole('button', { name: '创建' })).toBeEnabled();
    await chooseSharedNamespace();
    expect(screen.getByRole('button', { name: '创建' })).toBeDisabled();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    expect(mocks.createFeatureEnv).not.toHaveBeenCalled();
    resolveDetail(appWithComponents);
    expect(await screen.findByRole('checkbox')).not.toBeChecked();
    expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('订单联调');
    expect(screen.getByRole('button', { name: '创建' })).toBeDisabled();
  });

  it('当来源列表迟到时，应保留已输入名称、风险确认、折叠状态及未保存标记', async () => {
    let resolveList!: () => void;
    mocks.sourceListWait = new Promise(resolve => {
      resolveList = resolve;
    });
    mocks.getApp.mockResolvedValue(appWithComponents);
    await openCreateForm({ waitForSource: false });
    await fillDisplayName();
    await chooseSharedNamespace();
    await userEvent.click(screen.getByRole('checkbox'));
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));

    resolveList();
    await flushPromises();
    expect(screen.getByRole('combobox', { name: '来源环境' })).toHaveValue('prod');
    expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('订单联调');
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    expect(screen.getByRole('checkbox')).toBeChecked();
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    expect(mocks.infoBox).toHaveBeenCalledTimes(1);
  });

  it.each([
    { source: 'prod', selectedLabel: /独立创建/, isFederation: false },
    { source: 'prod-gz', selectedLabel: /沿用来源环境/, isFederation: true },
  ])(
    '当来源列表迟到且默认来源为$source时，应保留填写并按来源约束处理独立选择',
    async ({ source, selectedLabel, isFederation }) => {
      let resolveList!: () => void;
      mocks.sourceListWait = new Promise(resolve => {
        resolveList = resolve;
      });
      mocks.currentEnv.name = source;
      mocks.getApp.mockResolvedValue(appWithComponents);
      await openCreateForm({ waitForSource: false });
      await fillDisplayName();
      await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
      await userEvent.click(screen.getByRole('radio', { name: /独立创建/ }));

      resolveList();
      await flushPromises();
      expect(screen.getByRole('combobox', { name: '来源环境' })).toHaveValue(source);
      expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('订单联调');
      expect(screen.getByRole('radio', { name: selectedLabel })).toBeChecked();
      expect(screen.getByRole('radio', { name: /独立创建/ })).toHaveProperty('disabled', isFederation);
    },
  );

  it('当局部组件查询失败时，应保留全局应用详情及环境名单，并仅阻止沿用来源环境创建', async () => {
    const existingDetail = mocks.appContext.appDetail;
    mocks.getApp.mockRejectedValueOnce(new MockedApiError());
    await openCreateForm();

    expect(await screen.findByText('获取应用组件信息失败，请重试。')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '创建' })).toBeEnabled();
    await chooseSharedNamespace();
    expect(screen.getByRole('button', { name: '创建' })).toBeDisabled();
    expect(mocks.fetchAppDetail).not.toHaveBeenCalled();
    expect(mocks.appContext.appDetail).toBe(existingDetail);
    expect(mocks.appContext.appDetail?.visibleEnvNames).toEqual(['prod']);
  });

  it.each(['请求失败', '空响应', '错误应用'])(
    '当组件信息%s时，应允许独立创建，并在改选沿用来源后阻止创建直至重试成功',
    async failure => {
      if (failure === '请求失败') mocks.getApp.mockRejectedValueOnce(new MockedApiError());
      if (failure === '空响应') mocks.getApp.mockResolvedValueOnce(null);
      if (failure === '错误应用') mocks.getApp.mockResolvedValueOnce({ id: 'another-app' });
      await openCreateForm();
      expect(await screen.findByText('获取应用组件信息失败，请重试。')).toBeInTheDocument();
      await fillDisplayName();
      expect(screen.getByRole('button', { name: '创建' })).toBeEnabled();
      await chooseSharedNamespace();
      expect(screen.getByRole('button', { name: '创建' })).toBeDisabled();
      await userEvent.click(screen.getByRole('button', { name: '创建' }));
      expect(mocks.createFeatureEnv).not.toHaveBeenCalled();
      await userEvent.click(screen.getByRole('button', { name: '重试' }));
      await waitFor(() => expect(screen.getByRole('button', { name: '创建' })).toBeEnabled());
      expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('订单联调');
      expect(mocks.getApp).toHaveBeenCalledTimes(2);
    },
  );

  it('当组件信息查询失败时，默认独立创建仍可提交', async () => {
    mocks.getApp.mockRejectedValueOnce(new MockedApiError());
    await openCreateForm();
    expect(await screen.findByText('获取应用组件信息失败，请重试。')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '创建' })).toBeEnabled();
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    expect(await screen.findByText('环境创建成功')).toBeInTheDocument();
    expect(mocks.createFeatureEnv).toHaveBeenCalledWith(expect.objectContaining({ nsType: 'independent' }), {
      interceptorErr: false,
      needStatus: true,
    });
  });

  it('当打开组件配置并返回后组件清单变化时，应刷新清单和确认状态，保留表单及当前应用路由', async () => {
    mocks.getApp.mockResolvedValue(appWithComponents);
    await openCreateForm();
    await fillDisplayName();
    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod-gz');
    await userEvent.click(screen.getByRole('checkbox'));
    await userEvent.click(screen.getByRole('button', { name: '组件配置' }));
    expect(mocks.resolve).toHaveBeenCalledWith({
      name: 'detail',
      params: { space: 'ws-1', name: 'app-a', type: 'trpc', menuName: 'module' },
    });
    expect(window.open).toHaveBeenCalledWith('/component-config', '_blank');
    expect(screen.getByRole('radio', { name: /沿用来源环境/ })).toBeChecked();
    mocks.getApp.mockResolvedValue({
      id: 'app-id-1',
      appModelSpec: { components: [{ name: 'kafka', type: 'kafka' }] },
    });
    window.dispatchEvent(new Event('focus'));
    await waitFor(() => expect(mocks.getApp).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.getByRole('checkbox')).not.toBeChecked());
    expect(screen.getByText(/应用使用了组件（kafka）/)).toBeInTheDocument();
    expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('订单联调');
    expect(screen.getByRole('combobox', { name: '来源环境' })).toHaveValue('prod-gz');
    expect(screen.getByRole('button', { name: '创建' })).toBeDisabled();
  });

  it('当沿用来源环境且高级设置已折叠时，组件清单变化应重新展开并要求重新确认', async () => {
    mocks.getApp.mockResolvedValue(appWithComponents);
    await openCreateForm();
    await fillDisplayName();
    await chooseSharedNamespace();
    await userEvent.click(screen.getByRole('checkbox'));
    await userEvent.click(screen.getByRole('button', { name: '组件配置' }));
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');

    mocks.getApp.mockResolvedValue({
      id: 'app-id-1',
      appModelSpec: { components: [{ name: 'kafka', type: 'kafka' }] },
    });
    window.dispatchEvent(new Event('focus'));
    await waitFor(() =>
      expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'true'),
    );
    expect(screen.getByRole('checkbox')).not.toBeChecked();
    expect(screen.getByText(/应用使用了组件（kafka）/)).toBeInTheDocument();
    expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('订单联调');
    expect(screen.getByRole('button', { name: '创建' })).toBeDisabled();
  });

  it('当已选择独立创建并折叠后组件清单变化时，应保持折叠并允许创建', async () => {
    mocks.getApp.mockResolvedValue(appWithComponents);
    await openCreateForm();
    await fillDisplayName();
    await chooseSharedNamespace();
    await userEvent.click(screen.getByRole('button', { name: '组件配置' }));
    await userEvent.click(screen.getByRole('radio', { name: /独立创建/ }));
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    mocks.getApp.mockResolvedValue({
      id: 'app-id-1',
      appModelSpec: { components: [{ name: 'kafka', type: 'kafka' }] },
    });
    window.dispatchEvent(new Event('focus'));
    await waitFor(() => expect(mocks.getApp).toHaveBeenCalledTimes(2));
    await flushPromises();
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');
    expect(screen.getByText('命名空间：独立创建')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '创建' })).toBeEnabled();
  });

  it('当多次从同一组件配置标签页返回时，应持续刷新组件并在全部移除后恢复普通创建', async () => {
    mocks.getApp.mockResolvedValue(appWithComponents);
    await openCreateForm();
    await fillDisplayName();
    await chooseSharedNamespace();
    await userEvent.click(screen.getByRole('checkbox'));
    await userEvent.click(screen.getByRole('button', { name: '组件配置' }));
    window.dispatchEvent(new Event('focus'));
    await waitFor(() => expect(mocks.getApp).toHaveBeenCalledTimes(2));
    await flushPromises();
    expect(screen.getByRole('checkbox')).toBeChecked();

    // 用户再次切回同一个配置标签页编辑，不会重新点击创建侧栏里的配置链接。
    mocks.getApp.mockResolvedValue({ id: 'app-id-1', appModelSpec: { components: [] } });
    window.dispatchEvent(new Event('focus'));
    await waitFor(() => expect(mocks.getApp).toHaveBeenCalledTimes(3));
    await waitFor(() => expect(screen.queryByRole('checkbox')).not.toBeInTheDocument());
    expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('订单联调');
    expect(screen.getByRole('button', { name: '创建' })).toBeEnabled();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    expect(await screen.findByText('环境创建成功')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '立即部署' })).toBeInTheDocument();
  });

  it('当关闭重开后上次组件请求才返回时，不应覆盖本次组件结果', async () => {
    let resolveOldDetail!: (value: AppDetailOutputObj) => void;
    mocks.getApp.mockImplementationOnce(
      () =>
        new Promise(resolve => {
          resolveOldDetail = resolve;
        }),
    );
    await openCreateForm();
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    await userEvent.click(screen.getByRole('button', { name: '打开创建侧栏' }));
    await waitFor(() => expect(mocks.getApp).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.getByRole('button', { name: '创建' })).toBeEnabled());
    resolveOldDetail(appWithComponents);
    await flushPromises();
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');
    expect(screen.getByRole('button', { name: '创建' })).toBeEnabled();
  });

  it('当切换应用后旧应用的组件请求才返回时，不应把旧组件风险带到当前应用', async () => {
    let resolveOldDetail!: (value: AppDetailOutputObj) => void;
    mocks.getApp.mockImplementationOnce(
      () =>
        new Promise(resolve => {
          resolveOldDetail = resolve;
        }),
    );
    await openCreateForm();
    mocks.getApp.mockResolvedValue({ id: 'app-id-2', appModelSpec: { components: [] } });
    mocks.appContext.appID = 'app-id-2';
    await waitFor(() => expect(mocks.getApp).toHaveBeenLastCalledWith({ appID: 'app-id-2' }));
    await flushPromises();
    resolveOldDetail(appWithComponents);
    await flushPromises();
    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '高级设置' })).toHaveAttribute('aria-expanded', 'false');
    expect(mocks.createFeatureEnv).not.toHaveBeenCalled();
  });

  it('当创建请求期间用户切换模式时，成功页应依据实际提交的共享风险隐藏立即部署', async () => {
    let resolveCreate!: (value: EnvOutput) => void;
    mocks.getApp.mockResolvedValue(appWithComponents);
    mocks.createFeatureEnv.mockImplementation(
      () =>
        new Promise(resolve => {
          resolveCreate = resolve;
        }),
    );
    await openCreateForm();
    await fillDisplayName();
    await chooseSharedNamespace();
    await userEvent.click(screen.getByRole('checkbox'));
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() => expect(mocks.createFeatureEnv).toHaveBeenCalledTimes(1));
    await userEvent.click(screen.getByRole('radio', { name: /独立创建/ }));
    resolveCreate(createdEnv);
    expect(await screen.findByText('环境创建成功')).toBeInTheDocument();
    expect(mocks.createFeatureEnv).toHaveBeenCalledWith(expect.objectContaining({ nsType: 'shared' }), {
      interceptorErr: false,
      needStatus: true,
    });
    expect(screen.queryByRole('button', { name: '立即部署' })).not.toBeInTheDocument();
    expect(mocks.deploy).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: '组件配置' }));
    expect(window.open).toHaveBeenCalledWith('/component-config', '_blank');
  });
});

async function openCopySettings() {
  await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
  return screen.getByRole('switch', { name: '复制环境变量' });
}

describe('特性环境：复制来源自定义环境变量', () => {
  it('当用户开启复制并折叠设置后创建时，应提交选择并只展示复制状态，不再查询目标数量', async () => {
    let resolveCreate!: (value: EnvOutput) => void;
    mocks.createFeatureEnv.mockImplementation(
      () =>
        new Promise(resolve => {
          resolveCreate = resolve;
        }),
    );
    await openCreateForm();
    await userEvent.click(await openCopySettings());
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    expect(screen.getByText(/环境变量：复制来源环境（共 2 个）/)).toBeInTheDocument();
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() => expect(mocks.createFeatureEnv).toHaveBeenCalledTimes(1));
    await userEvent.click(await openCopySettings());
    resolveCreate(createdEnv);
    expect(await screen.findByText('已复制来源环境')).toBeInTheDocument();
    expect(screen.queryByText(/共 \d+ 个（含 \d+ 个敏感变量）/)).not.toBeInTheDocument();
    expect(mocks.createFeatureEnv).toHaveBeenCalledWith(expect.objectContaining({ copyEnvVars: true }), {
      interceptorErr: false,
      needStatus: true,
    });
    expect(mocks.listSourceEnvVars).toHaveBeenCalledTimes(1);
    expect(mocks.listSourceEnvVars).toHaveBeenCalledWith({ envID: 'prod-id' }, { interceptorErr: false });
    expect(mocks.created).toHaveBeenCalledTimes(1);
  });

  it('当用户切到空来源再切回时，应禁用关闭复制并恢复本次选择，重开时默认关闭', async () => {
    mocks.listSourceEnvVars.mockImplementation(({ envID }: { envID: string }) =>
      Promise.resolve(envID === federationEnv.id ? [] : sourceVariables),
    );
    await openCreateForm();
    await userEvent.click(await openCopySettings());
    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod-gz');
    await waitFor(() => expect(screen.getByRole('switch')).toHaveAttribute('aria-disabled', 'true'));
    expect(screen.getByRole('switch')).not.toBeChecked();
    expect(screen.getByTitle('来源环境暂无自定义变量')).toBeInTheDocument();
    expect(screen.getByText('来源环境暂无自定义变量，内置与公共变量默认生效。')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '查看变量' })).not.toBeInTheDocument();
    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod');
    await waitFor(() => expect(screen.getByRole('switch')).toBeChecked());
    expect(screen.getByRole('switch')).toHaveAttribute('aria-disabled', 'false');
    expect(screen.queryByTitle('来源环境暂无自定义变量')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '查看变量' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    expect(mocks.infoBox).toHaveBeenCalledTimes(1);
    await userEvent.click(screen.getByRole('button', { name: '打开创建侧栏' }));
    expect(await openCopySettings()).not.toBeChecked();
  });

  it.each(['loading', 'error'] as const)('当来源变量查询为 %s 时，应保留操作并允许开启复制后创建', async state => {
    mocks.listSourceEnvVars.mockImplementation(() => {
      return state === 'error' ? Promise.reject(new Error('preview failed')) : new Promise(() => {});
    });
    await openCreateForm();
    const toggle = await openCopySettings();
    expect(toggle).toHaveAttribute('aria-disabled', 'false');
    expect(screen.getByText('仅复制来源环境的自定义变量，内置与公共变量默认生效。')).toBeInTheDocument();
    await userEvent.click(toggle);
    await userEvent.click(screen.getByRole('button', { name: '高级设置' }));
    expect(screen.getByText(/环境变量：复制来源环境$/)).toBeInTheDocument();
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    expect(await screen.findByText('环境创建成功')).toBeInTheDocument();
    expect(await screen.findByText('已复制来源环境')).toBeInTheDocument();
    expect(mocks.listSourceEnvVars).toHaveBeenCalledTimes(1);
    expect(mocks.createFeatureEnv).toHaveBeenCalledWith(expect.objectContaining({ copyEnvVars: true }), {
      interceptorErr: false,
      needStatus: true,
    });
  });

  it('当查询失败后用户重新获取时，应更新数量且查询本身不触发未保存确认', async () => {
    mocks.listSourceEnvVars.mockRejectedValueOnce(new Error('preview failed'));
    await openCreateForm();
    await openCopySettings();
    expect(screen.getByText('仅复制来源环境的自定义变量，内置与公共变量默认生效。')).toBeInTheDocument();
    expect(screen.queryByText('获取来源环境变量失败，可继续创建。')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '查看变量' }));
    expect(within(screen.getByRole('dialog')).getByText('数据获取异常')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '关闭预览' }));
    await userEvent.click(screen.getByRole('button', { name: '重新获取' }));
    expect(
      await screen.findByText('仅复制来源环境的 2 个自定义变量（含 1 个敏感），内置与公共变量默认生效。'),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    expect(mocks.infoBox).not.toHaveBeenCalled();
  });

  it('当来源没有敏感变量时，侧栏与弹窗标题应省略敏感数量说明', async () => {
    mocks.listSourceEnvVars.mockResolvedValue([
      { scopedEnvVar: { key: 'LOG_LEVEL', value: 'debug', description: '日志级别', isSensitive: false } },
      { scopedEnvVar: { key: 'APP_NAME', value: 'demo', description: '应用名', isSensitive: false } },
    ]);
    await openCreateForm();
    await openCopySettings();
    expect(await screen.findByText('仅复制来源环境的 2 个自定义变量，内置与公共变量默认生效。')).toBeInTheDocument();
    expect(screen.queryByText(/含 \d+ 个敏感/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '查看变量' }));
    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByText('（共 2 个）')).toBeInTheDocument();
    expect(within(dialog).queryByText(/含 \d+ 个敏感变量/)).not.toBeInTheDocument();
  });

  it('当用户在未开启复制时查看并搜索变量时，应只读脱敏展示且不改变开关', async () => {
    await openCreateForm();
    const toggle = await openCopySettings();
    await userEvent.click(screen.getByRole('button', { name: '查看变量' }));
    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByText('（共 2 个，含 1 个敏感变量）')).toBeInTheDocument();
    expect(within(dialog).getByText('LOG_LEVEL')).toBeInTheDocument();
    expect(within(dialog).getByLabelText('敏感变量值已隐藏')).toBeInTheDocument();
    expect(within(dialog).queryByText('masked-value')).not.toBeInTheDocument();
    const search = within(dialog).getByPlaceholderText('搜索变量名、变量值、描述');
    await userEvent.type(search, 'debug', { delay: null });
    expect(within(dialog).getByText('LOG_LEVEL')).toBeInTheDocument();
    expect(within(dialog).queryByText('DB_PASSWORD')).not.toBeInTheDocument();
    await userEvent.clear(search);
    await userEvent.type(search, '数据库', { delay: null });
    expect(within(dialog).getByText('DB_PASSWORD')).toBeInTheDocument();
    await userEvent.clear(search);
    await userEvent.type(search, 'masked-value', { delay: null });
    expect(within(dialog).getByText('搜索结果为空')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '关闭预览' }));
    expect(toggle).not.toBeChecked();
  });

  it.each(['success', 'error'] as const)('当旧来源的 %s 响应迟到时，不应覆盖新来源的空列表状态', async response => {
    let resolveOld!: (value: ScopedEnvVarDetailedOutputObj[]) => void;
    let rejectOld!: (reason: Error) => void;
    mocks.listSourceEnvVars
      .mockImplementationOnce(
        () =>
          new Promise((resolve, reject) => {
            resolveOld = resolve;
            rejectOld = reject;
          }),
      )
      .mockResolvedValue([]);
    await openCreateForm();
    await userEvent.click(await openCopySettings());
    await userEvent.selectOptions(screen.getByRole('combobox', { name: '来源环境' }), 'prod-gz');
    await waitFor(() => expect(screen.getByRole('switch')).toHaveAttribute('aria-disabled', 'true'));
    if (response === 'success') resolveOld(sourceVariables);
    else rejectOld(new Error('old source failed'));
    await flushPromises();
    expect(screen.getByRole('switch')).toHaveAttribute('aria-disabled', 'true');
    expect(screen.getByRole('switch')).not.toBeChecked();
    expect(screen.queryByRole('button', { name: '重新获取' })).not.toBeInTheDocument();
  });

  it('当关闭重开后旧来源变量才返回时，不应覆盖新会话的来源状态', async () => {
    let resolveOld!: (value: ScopedEnvVarDetailedOutputObj[]) => void;
    mocks.listSourceEnvVars
      .mockImplementationOnce(
        () =>
          new Promise(resolve => {
            resolveOld = resolve;
          }),
      )
      .mockResolvedValue([]);
    await openCreateForm();
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    await userEvent.click(screen.getByRole('button', { name: '打开创建侧栏' }));
    await openCopySettings();
    await waitFor(() => expect(screen.getByRole('switch')).toHaveAttribute('aria-disabled', 'true'));
    resolveOld(sourceVariables);
    await flushPromises();
    expect(screen.getByRole('switch')).toHaveAttribute('aria-disabled', 'true');
    expect(screen.getByRole('switch')).not.toBeChecked();
    expect(mocks.createFeatureEnv).not.toHaveBeenCalled();
  });

  it('当创建返回冲突时，应内联提示并保留输入和复制选择供重试', async () => {
    mocks.createFeatureEnv.mockRejectedValueOnce({
      status: 409,
      error: { message: '变量复制冲突' },
      traceId: 'trace-copy',
    });
    await openCreateForm();
    await userEvent.click(await openCopySettings());
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    expect(await screen.findByText('变量复制冲突（Trace ID: trace-copy）')).toBeInTheDocument();
    expect(screen.getByPlaceholderText('请输入 1-32 字符的环境展示名')).toHaveValue('订单联调');
    expect(screen.getByRole('switch')).toBeChecked();
    expect(mocks.showApiErrorMessage).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    expect(await screen.findByText('已复制来源环境')).toBeInTheDocument();
    expect(mocks.created).toHaveBeenCalledTimes(1);
    expect(mocks.createFeatureEnv).toHaveBeenCalledTimes(2);
    expect(screen.queryByText('变量复制冲突（Trace ID: trace-copy）')).not.toBeInTheDocument();
  });

  it('当创建返回清理失败时，应沿用已有错误提示且不自动重试', async () => {
    const cleanupError = { status: 500, error: { message: 'delete this environment before retrying' } };
    mocks.createFeatureEnv.mockRejectedValueOnce(cleanupError);
    await openCreateForm();
    await userEvent.click(await openCopySettings());
    await fillDisplayName();
    await userEvent.click(screen.getByRole('button', { name: '创建' }));
    await waitFor(() => expect(mocks.showApiErrorMessage).toHaveBeenCalledWith(cleanupError));
    expect(screen.getByRole('switch')).toBeChecked();
    expect(mocks.createFeatureEnv).toHaveBeenCalledTimes(1);
    expect(mocks.created).not.toHaveBeenCalled();
  });
});
