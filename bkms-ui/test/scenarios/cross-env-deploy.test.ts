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
 * 多环境部署：验证请求契约、异步预检、结果保留和仅失败目标重试。
 * 业务 composable 与侧栏真实运行；接口、环境/镜像选择器及离开确认打桩。
 */
import { defineComponent, h, nextTick, ref } from 'vue';
import type { Component } from 'vue';

import userEvent from '@testing-library/user-event';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/vue';
import { flushPromises } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import CrossEnvDeploy from '~/pages/application/detail/deploy/cross-env-deploy.vue';
import { useCrossEnvDeploy } from '~/pages/application/detail/deploy/use-cross-env-deploy';

import { i18nGlobalMocks } from '../helpers/mock-i18n';
import { installVxeShims } from '../helpers/mock-table';

import type { CheckCrossEnvDeployRequest, CreateCrossEnvDeployRequest } from '~/@types/v1/deploy';
import type { EnvOutput } from '~/@types/v1/env';

/* eslint-disable vue/one-component-per-file */

// 保留翻译插槽中的数字节点，便于验证预检数量文案及其颜色。
const I18nTSlotsStub = defineComponent({
  props: {
    keypath: { type: String, default: '' },
    tag: { type: String, default: 'span' },
  },
  setup(props, { slots }) {
    return () =>
      h(
        props.tag,
        props.keypath.split(/(\{\d+\})/).map(part => {
          const index = /^\{(\d+)\}$/.exec(part)?.[1];
          return index === undefined ? part : slots.default?.()[Number(index)];
        }),
      );
  },
});

const mocks = vi.hoisted(() => ({
  check: vi.fn(),
  create: vi.fn(),
  resources: vi.fn(),
  scaler: vi.fn(),
  config: vi.fn(),
  images: vi.fn(),
  copy: vi.fn(),
  message: vi.fn(),
  deployed: vi.fn(),
  close: vi.fn(),
  updateCurrentEnv: vi.fn(),
  app: { appID: 'app-a', appType: 'trpc', app: 'demo-app' },
  envs: [
    { name: 'dev', displayName: '开发环境', type: 'development', status: 'Ready' },
    { name: 'test', displayName: '测试环境', type: 'test', status: 'Ready' },
    { name: 'prod', displayName: '生产环境', type: 'production', status: 'Ready' },
    { name: 'fed', displayName: '联邦环境', type: 'test', status: 'Ready', cluster: { isFederation: true } },
  ] as EnvOutput[],
}));
vi.mock('bkui-vue', async importOriginal => ({
  ...(await importOriginal<Record<string, unknown>>()),
  Message: mocks.message,
}));
vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('~/common/util', async importOriginal => ({
  ...(await importOriginal<Record<string, unknown>>()),
  copyText: mocks.copy,
}));
vi.mock('vue-router', async () =>
  (await import('../helpers/mock-router')).createRouterMock({ route: { params: { space: 'ws-1' } } }),
);
vi.mock('~/modules/i18n', () => ({ i18n: { global: { t: (key: string) => key } } }));
vi.mock('~/stores/app-detail', async () => {
  const { reactive } = await import('vue');
  mocks.app = reactive(mocks.app);
  return { useAppDetail: () => mocks.app };
});
vi.mock('~/stores/trpc-deploy', async () => {
  const { reactive } = await import('vue');
  const store = reactive({ curEnvItem: { name: 'unrelated-page-env' }, imageList: [] });
  return { useTrpcDeployStore: () => store };
});
vi.mock('~/stores/space', () => ({ useSpaceStore: () => ({ currentSpace: 'ws-1' }) }));
vi.mock('~/stores/deploy-env', () => ({
  useDeployEnvStore: () => ({ currentEnv: 'unrelated-page-env', updateCurrentEnv: mocks.updateCurrentEnv }),
}));
vi.mock('~/api/modules/v1/env', () => ({ EnvService: { listAppEnvs: vi.fn(async () => mocks.envs) } }));
vi.mock('~/api/modules/v1/app', () => ({ AppService: { getAppDeployStatuses: vi.fn(async () => []) } }));
vi.mock('~/api/modules/v1', () => ({
  AppSpecService: { getEnvEffectiveAppSpecResources: mocks.resources },
  DeployService: { checkCrossEnvDeploy: mocks.check, createCrossEnvDeploy: mocks.create },
  EnvService: {},
  GpaService: { getAppEnvGPAConfig: mocks.scaler },
}));
vi.mock('~/api/modules/bkmsserver', () => ({ ApiServerService: { ListDeployableImageTags: mocks.images } }));
vi.mock('~/pages/application/detail/deploy/use-env-var-precheck', () => ({
  useEnvVarPrecheck: () => ({ check: mocks.config }),
}));
vi.mock('~/composables/use-leave-confirm', () => ({
  default: () => ({
    confirmBox: vi.fn().mockResolvedValue(true),
    forceCleanDirtyTag: vi.fn(),
    withPausedWatch: (callback: () => void) => callback(),
  }),
}));
vi.mock('~/pages/application/components/image-select.vue', () => ({
  default: {
    props: ['value', 'disabled', 'envName'],
    emits: ['update:value'],
    template:
      '<input aria-label="镜像 Tag" :value="value" :disabled="disabled" @input="$emit(\'update:value\', $event.target.value)" />',
  },
}));
vi.mock('~/components/env-select-panel/env-select-panel.vue', () => ({
  default: {
    props: ['modelValues', 'syncEnvStore'],
    emits: ['update:modelValues'],
    setup() {
      return { envs: mocks.envs };
    },
    template: `<div><slot name="trigger" /><label v-for="env in envs" :key="env.name">
      <input type="checkbox" :aria-label="'添加' + env.displayName" :checked="modelValues.includes(env.name)"
        @change="$emit('update:modelValues', modelValues.includes(env.name) ? modelValues.filter(name => name !== env.name) : [...modelValues, env.name])" />
    </label></div>`,
  },
}));

installVxeShims();

beforeEach(() => {
  vi.clearAllMocks();
  mocks.deployed.mockReset();
  mocks.app.appID = 'app-a';
  Object.assign(window, { i18n: { t: i18nGlobalMocks.$t } });
  mocks.check.mockImplementation(async ({ envNames, updateContent }: CheckCrossEnvDeployRequest) => ({
    results: envNames.map(envName => ({
      envName,
      deployable: true,
      imageTag: updateContent === 'config' ? 'old-' + envName : '',
    })),
  }));
  mocks.resources.mockImplementation(async ({ envName }: { envName: string }) => ({
    replicas: envName === 'dev' ? 2 : 4,
    cpuRequests: '1',
    cpuLimits: '1',
    memoryRequests: '1Gi',
    memoryLimits: '1Gi',
  }));
  mocks.scaler.mockResolvedValue({ enabled: false });
  mocks.config.mockResolvedValue({});
  mocks.images.mockResolvedValue({ count: 1, results: [{ tag: 'promoted' }] });
  mocks.create.mockImplementation(async ({ targets, imageTag }: CreateCrossEnvDeployRequest) => ({
    successCount: targets.length,
    failedCount: 0,
    results: targets.map(target => ({
      envName: target.envName,
      success: true,
      deployID: 'deploy-' + target.envName,
      imageTag,
    })),
  }));
});

async function mountFlow(names = ['dev', 'test']) {
  let flow!: ReturnType<typeof useCrossEnvDeploy>;
  const active = ref(true);
  render(
    defineComponent({
      setup() {
        flow = useCrossEnvDeploy({ active: () => active.value, getEnvs: () => mocks.envs });
        flow.reset(names);
        return {};
      },
      template: '<div />',
    }),
  );
  await settle(flow);
  return { flow, active };
}
function mountSidebar(names = ['dev', 'test'], envSelectPanel?: Component) {
  const view = render(CrossEnvDeploy, {
    props: {
      isShow: true,
      initialEnvNames: names,
      envList: mocks.envs,
      onDeployed: mocks.deployed,
      'onUpdate:isShow': (show: boolean) => {
        mocks.close(show);
        void view.rerender({ isShow: show });
      },
    },
    global: {
      mocks: i18nGlobalMocks,
      components: { 'i18n-t': I18nTSlotsStub },
      directives: { 'bk-tooltips': {} },
      stubs: envSelectPanel ? { EnvSelectPanel: envSelectPanel } : {},
    },
  });
  return view;
}
async function readySidebar(canDeploy = true) {
  await flushPromises();
  await waitFor(() => expect(screen.getByRole('button', { name: '部署' })).not.toHaveClass('is-loading'));
  if (canDeploy) await waitFor(() => expect(screen.getByRole('button', { name: '部署' })).toBeEnabled());
  await fireEvent.update(screen.getByRole('textbox', { name: '镜像 Tag' }), 'promoted');
}
async function settle(flow: ReturnType<typeof useCrossEnvDeploy>) {
  await nextTick();
  await flushPromises();
  await waitFor(() => expect(flow.checking.value).toBe(false));
}

describe('多环境部署契约', () => {
  it('全量部署保留目标顺序和各自副本数，自动扩缩容目标不传副本数', async () => {
    mocks.scaler.mockImplementation(async ({ envName }: { envName: string }) => ({
      enabled: envName === 'test',
      minReplicas: 1,
      maxReplicas: 8,
    }));
    const { flow } = await mountFlow();
    flow.form.imageTag = 'v2';
    flow.applyReplicas(6);
    await flow.submit();
    expect(mocks.create).toHaveBeenCalledWith({
      appID: 'app-a',
      updateContent: 'full',
      imageTag: 'v2',
      targets: [{ envName: 'dev', replicas: 6 }, { envName: 'test' }],
    });
  });

  it('切换仅配置及仅镜像保留填写内容，但忽略隐藏字段', async () => {
    const { flow } = await mountFlow();
    flow.form.imageTag = 'kept-tag';
    flow.form.replicas.dev = 7;
    flow.form.updateContent = 'config';
    await settle(flow);
    await flow.submit();
    expect(mocks.create).toHaveBeenLastCalledWith({
      appID: 'app-a',
      updateContent: 'config',
      targets: [
        { envName: 'dev', replicas: 7 },
        { envName: 'test', replicas: 4 },
      ],
    });
    flow.retryFailed();
    // 新一轮独立编辑，保持原输入验证切回镜像模式的请求契约。
    flow.form.envNames = ['dev', 'test'];
    flow.form.updateContent = 'image';
    await settle(flow);
    expect(flow.form.imageTag).toBe('kept-tag');
    expect(flow.form.replicas.dev).toBe(7);
    const before = mocks.config.mock.calls.length;
    await flow.submit();
    expect(mocks.config).toHaveBeenCalledTimes(before);
    expect(mocks.create).toHaveBeenLastCalledWith({
      appID: 'app-a',
      updateContent: 'image',
      imageTag: 'kept-tag',
      targets: [{ envName: 'dev' }, { envName: 'test' }],
    });
  });

  it('资格、联邦规格与配置阻断按环境汇总，变量只作为警告', async () => {
    mocks.check.mockResolvedValue({
      results: [
        { envName: 'prod', deployable: false, error: { message: '无环境部署权限' } },
        { envName: 'fed', deployable: true },
        { envName: 'test', deployable: true },
      ],
    });
    mocks.resources.mockResolvedValue({
      replicas: 3,
      cpuRequests: '500m',
      cpuLimits: '1',
      memoryRequests: '1Gi',
      memoryLimits: '1Gi',
    });
    mocks.config.mockImplementation(async (name: string) =>
      name === 'test'
        ? { undefinedVars: [{ key: 'TOKEN' }] }
        : { missingRequiredClusterAddons: [{ name: 'addon' }], unsupportedComponents: ['redis'] },
    );
    const { flow } = await mountFlow(['prod', 'fed', 'test']);
    expect(flow.blockedRows.value.map(row => row.env.name)).toEqual(['prod', 'fed']);
    expect(flow.warningRows.value.map(row => row.env.name)).toEqual(['test']);
    expect(flow.blockingReasons(flow.rows.value[1])).toEqual([
      '联邦集群资源规格不一致',
      '缺少必选集群组件',
      '沿用来源环境不支持组件',
    ]);
    await flow.submit();
    expect(mocks.create).not.toHaveBeenCalled();
    expect(mocks.config).not.toHaveBeenCalledWith('prod');
  });

  it('仅配置的未部署资格错误阻断，移除后清理该环境且不重检剩余目标', async () => {
    const { flow } = await mountFlow();
    mocks.check.mockImplementation(async ({ envNames }: CheckCrossEnvDeployRequest) => ({
      results: envNames.map(envName => ({
        envName,
        deployable: envName !== 'test',
        error: envName === 'test' ? { message: '仅已部署的环境支持该更新方式' } : null,
      })),
    }));
    flow.form.updateContent = 'config';
    await settle(flow);
    expect(flow.blockingReasons(flow.rows.value[1])).toContain('仅已部署的环境支持该更新方式');
    const before = mocks.check.mock.calls.length;
    flow.form.replicas.test = 9;
    flow.removeTargets(['test']);
    await settle(flow);
    expect(mocks.check).toHaveBeenCalledTimes(before);
    expect(flow.rows.value.map(row => row.env.name)).toEqual(['dev']);
    expect(flow.form.replicas.test).toBeUndefined();
    expect(flow.blockedRows.value).toHaveLength(0);
  });

  it.each([true, false])('新增目标时保留未完成的预检，全部完成后才允许部署（新增先完成=%s）', async addedFirst => {
    let resolveInitial!: (value: unknown) => void;
    let resolveAdded!: (value: unknown) => void;
    mocks.check.mockImplementation(
      ({ envNames }: CheckCrossEnvDeployRequest) =>
        new Promise(resolve => {
          if (envNames.includes('dev')) resolveInitial = resolve;
          else resolveAdded = resolve;
        }),
    );
    let flow!: ReturnType<typeof useCrossEnvDeploy>;
    const selectingEnvs = ref(false);
    render(
      defineComponent({
        setup() {
          flow = useCrossEnvDeploy({
            active: () => true,
            getEnvs: () => mocks.envs,
            selectingEnvs: () => selectingEnvs.value,
          });
          flow.reset(['dev', 'test']);
          return {};
        },
        template: '<div />',
      }),
    );
    await nextTick();
    selectingEnvs.value = true;
    await nextTick();
    flow.form.envNames.push('prod');
    await nextTick();
    expect(mocks.check).toHaveBeenCalledTimes(1);
    selectingEnvs.value = false;
    await nextTick();
    expect(mocks.check).toHaveBeenCalledTimes(2);
    expect(mocks.check).toHaveBeenLastCalledWith({ appID: 'app-a', updateContent: 'full', envNames: ['prod'] });

    const initialResult = { results: ['dev', 'test'].map(envName => ({ envName, deployable: true })) };
    const addedResult = { results: [{ envName: 'prod', deployable: true }] };
    if (addedFirst) resolveAdded(addedResult);
    else resolveInitial(initialResult);
    await flushPromises();
    expect(flow.checking.value).toBe(true);
    flow.form.imageTag = 'promoted';
    await flow.submit();
    expect(mocks.create).not.toHaveBeenCalled();

    if (addedFirst) resolveInitial(initialResult);
    else resolveAdded(addedResult);
    await settle(flow);
    expect(flow.rows.value.every(row => !row.loading && row.initialized)).toBe(true);
    expect(flow.rows.value.map(row => flow.getReplicas(row))).toEqual([2, 4, 4]);
    expect(mocks.check).toHaveBeenCalledTimes(2);
    await flow.submit();
    expect(mocks.create).toHaveBeenCalledWith({
      appID: 'app-a',
      updateContent: 'full',
      imageTag: 'promoted',
      targets: [
        { envName: 'dev', replicas: 2 },
        { envName: 'test', replicas: 4 },
        { envName: 'prod', replicas: 4 },
      ],
    });
  });

  it.each([true, false])('旧模式预检不覆盖当前模式及其进行中状态（旧模式先完成=%s）', async oldFirst => {
    let resolve!: (value: unknown) => void;
    let resolveCurrent!: (value: unknown) => void;
    mocks.check.mockImplementationOnce(
      () =>
        new Promise(done => {
          resolve = done;
        }),
    );
    mocks.check.mockImplementationOnce(
      () =>
        new Promise(done => {
          resolveCurrent = done;
        }),
    );
    let flow!: ReturnType<typeof useCrossEnvDeploy>;
    render(
      defineComponent({
        setup() {
          flow = useCrossEnvDeploy({ active: () => true, getEnvs: () => mocks.envs });
          flow.reset(['dev']);
          return {};
        },
        template: '<div />',
      }),
    );
    await nextTick();
    flow.form.updateContent = 'image';
    await nextTick();
    const oldResult = { results: [{ envName: 'dev', deployable: false, error: { message: '旧结果' } }] };
    const currentResult = { results: [{ envName: 'dev', deployable: true }] };
    if (oldFirst) {
      resolve(oldResult);
      await flushPromises();
      expect(flow.checking.value).toBe(true);
      resolveCurrent(currentResult);
      await settle(flow);
    } else {
      resolveCurrent(currentResult);
      await settle(flow);
      resolve(oldResult);
    }
    await flushPromises();
    expect(flow.checking.value).toBe(false);
    expect(flow.blockedRows.value).toHaveLength(0);
    expect(mocks.config).not.toHaveBeenCalled();
  });

  it.each(['promoted', 'unpromoted'])('添加生产目标只清空失效镜像：%s', async tag => {
    const { flow } = await mountFlow(['dev']);
    flow.form.imageTag = tag;
    flow.form.envNames.push('prod');
    await settle(flow);
    await waitFor(() => expect(flow.validatingImage.value).toBe(false));
    expect(flow.form.imageTag).toBe(tag === 'promoted' ? tag : '');
    expect(mocks.images).toHaveBeenCalledWith(expect.objectContaining({ envName: 'prod', keyword: tag }));
    expect(mocks.check).toHaveBeenLastCalledWith({ appID: 'app-a', updateContent: 'full', envNames: ['prod'] });
  });
});

describe('多环境部署侧栏', () => {
  it('未选择镜像时仅配置部署兼容 autoscaler 404，并提交各环境实例数', async () => {
    mocks.scaler.mockRejectedValue(Object.assign(new Error('Not Found'), { status: 404 }));
    mountSidebar();
    await flushPromises();
    expect(screen.getByRole('textbox', { name: '镜像 Tag' })).toHaveValue('');
    await userEvent.click(screen.getByRole('radio', { name: '仅配置' }));
    const deployButton = screen.getByRole('button', { name: '部署' });
    await waitFor(() => expect(deployButton).toBeEnabled());
    expect(screen.queryByRole('textbox', { name: '镜像 Tag' })).not.toBeInTheDocument();
    for (const envName of ['dev', 'test']) {
      expect(mocks.scaler).toHaveBeenCalledWith({ appID: 'app-a', envName }, { interceptorErr: false });
    }
    await userEvent.click(deployButton);
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledExactlyOnceWith({
        appID: 'app-a',
        updateContent: 'config',
        targets: [
          { envName: 'dev', replicas: 2 },
          { envName: 'test', replicas: 4 },
        ],
      }),
    );
    await waitFor(() => expect(mocks.close).toHaveBeenCalledExactlyOnceWith(false));
    expect(mocks.message).toHaveBeenCalledExactlyOnceWith({ theme: 'success', message: '操作成功' });
    expect(mocks.deployed).toHaveBeenCalledExactlyOnceWith(['dev', 'test']);
  });

  it.each(['镜像+配置', '仅镜像（原地重启）'])('仅配置切回%s后校验空镜像，并保留已填镜像', async mode => {
    mountSidebar();
    await flushPromises();
    await userEvent.click(screen.getByRole('radio', { name: '仅配置' }));
    const deployButton = screen.getByRole('button', { name: '部署' });
    await waitFor(() => expect(deployButton).toBeEnabled());
    await userEvent.click(screen.getByRole('radio', { name: mode }));
    await waitFor(() => expect(deployButton).toBeEnabled());
    const imageInput = screen.getByRole('textbox', { name: '镜像 Tag' });
    expect(imageInput).toHaveValue('');
    await userEvent.click(deployButton);
    await waitFor(() => expect(imageInput.closest('.bk-form-item')).toHaveClass('is-error'));
    expect(mocks.create).not.toHaveBeenCalled();

    await fireEvent.update(imageInput, 'promoted');
    await userEvent.click(screen.getByRole('radio', { name: '仅配置' }));
    await waitFor(() => expect(deployButton).toBeEnabled());
    await userEvent.click(screen.getByRole('radio', { name: mode }));
    await waitFor(() => expect(deployButton).toBeEnabled());
    expect(screen.getByRole('textbox', { name: '镜像 Tag' })).toHaveValue('promoted');
  });

  it('已选多个环境时打开添加环境面板，未改选中便关闭不重新预检', async () => {
    const { default: envSelectPanel } = await vi.importActual<{ default: Component }>(
      '~/components/env-select-panel/env-select-panel.vue',
    );
    mountSidebar(['dev', 'test'], envSelectPanel);
    await readySidebar();
    const before = [mocks.check, mocks.resources, mocks.scaler, mocks.config, mocks.images].map(
      mock => mock.mock.calls.length,
    );
    await userEvent.click(screen.getByRole('button', { name: '添加环境' }));
    expect(await screen.findByText('仅显示已部署环境')).toBeInTheDocument();
    expect(screen.getByText('已选 2 个环境')).toBeInTheDocument();
    await userEvent.click(screen.getByText('目标环境'));
    await flushPromises();
    expect(
      [mocks.check, mocks.resources, mocks.scaler, mocks.config, mocks.images].map(mock => mock.mock.calls.length),
    ).toEqual(before);
    expect(screen.getByRole('button', { name: '部署' })).toBeEnabled();
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect([mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length)).toEqual(
      before.slice(0, 4),
    );
    expect(mocks.create.mock.calls[0][0].targets).toEqual([
      { envName: 'dev', replicas: 2 },
      { envName: 'test', replicas: 4 },
    ]);
  });

  it('已选多个环境时从环境面板直接部署，未改选中不重新预检', async () => {
    const { default: envSelectPanel } = await vi.importActual<{ default: Component }>(
      '~/components/env-select-panel/env-select-panel.vue',
    );
    mountSidebar(['dev', 'test'], envSelectPanel);
    await readySidebar();
    const before = [mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length);
    await userEvent.click(screen.getByRole('button', { name: '添加环境' }));
    expect(await screen.findByText('仅显示已部署环境')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect([mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length)).toEqual(
      before,
    );
    expect(mocks.create.mock.calls[0][0].targets).toEqual([
      { envName: 'dev', replicas: 2 },
      { envName: 'test', replicas: 4 },
    ]);
  });

  it('已有环境新增目标时只预检新增环境，复用已有结果', async () => {
    mocks.config.mockImplementation(async (name: string) =>
      name === 'dev' || name === 'test' ? { undefinedVars: [{ key: 'TOKEN' }, { key: 'APP' }] } : {},
    );
    const { default: envSelectPanel } = await vi.importActual<{ default: Component }>(
      '~/components/env-select-panel/env-select-panel.vue',
    );
    mountSidebar(['dev', 'test'], envSelectPanel);
    await readySidebar();
    const warningAlert = screen.getByText('个环境存在未定义环境变量').closest('.bk-alert');
    expect(warningAlert).toHaveClass('bk-alert-warning');
    expect(warningAlert).toHaveTextContent('2 个环境存在未定义环境变量');
    const before = {
      check: mocks.check.mock.calls.length,
      resources: mocks.resources.mock.calls.map(call => call[0].envName),
      scaler: mocks.scaler.mock.calls.map(call => call[0].envName),
      config: mocks.config.mock.calls.map(call => call[0]),
    };
    await userEvent.click(screen.getByRole('button', { name: '添加环境' }));
    await userEvent.click(await screen.findByText('生产环境'));
    expect(screen.getByText('已选 3 个环境')).toBeInTheDocument();
    await userEvent.click(screen.getByText('目标环境'));
    await waitFor(() => expect(mocks.check).toHaveBeenCalledTimes(before.check + 1));
    expect(mocks.check).toHaveBeenLastCalledWith({ appID: 'app-a', updateContent: 'full', envNames: ['prod'] });
    expect(mocks.resources.mock.calls.map(call => call[0].envName)).toEqual([...before.resources, 'prod']);
    expect(mocks.scaler.mock.calls.map(call => call[0].envName)).toEqual([...before.scaler, 'prod']);
    expect(mocks.config.mock.calls.map(call => call[0])).toEqual([...before.config, 'prod']);
    expect(screen.getByText('个环境存在未定义环境变量')).toHaveTextContent('2 个环境存在未定义环境变量');
    expect(screen.getAllByRole('button', { name: '环境变量未定义 (2)' })).toHaveLength(2);
    await waitFor(() => expect(screen.getByRole('button', { name: '部署' })).toBeEnabled());
  });

  it('移除环境只清理对应数据，不重新请求剩余环境预检', async () => {
    mocks.config.mockImplementation(async (name: string) =>
      name === 'dev' ? { undefinedVars: [{ key: 'TOKEN' }, { key: 'APP' }] } : {},
    );
    mountSidebar(['dev', 'test']);
    await readySidebar();
    expect(screen.getByRole('button', { name: '环境变量未定义 (2)' })).toBeInTheDocument();
    const before = [mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length);
    const removeButtons = screen.getAllByRole('button', { name: '移除' });
    await userEvent.click(removeButtons[1]);
    await flushPromises();
    expect(screen.queryByRole('button', { name: '设置环境 测试环境 的实例数' })).not.toBeInTheDocument();
    expect(screen.getByText('已选 1 个环境')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '环境变量未定义 (2)' })).toBeInTheDocument();
    expect([mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length)).toEqual(
      before,
    );
    expect(screen.getByRole('button', { name: '部署' })).toBeEnabled();
  });

  it('逐项勾选、取消及分组全选不预检，关闭面板后只检查最终目标', async () => {
    const { default: envSelectPanel } = await vi.importActual<{ default: Component }>(
      '~/components/env-select-panel/env-select-panel.vue',
    );
    mountSidebar(['dev'], envSelectPanel);
    await readySidebar();
    const before = [mocks.check, mocks.resources, mocks.scaler, mocks.config, mocks.images].map(
      mock => mock.mock.calls.length,
    );
    await userEvent.click(screen.getByRole('button', { name: '添加环境' }));
    await userEvent.click(await screen.findByText('测试环境'));
    expect(screen.getByText('已选 2 个环境')).toBeInTheDocument();
    expect(screen.getByText('仅显示已部署环境')).toBeInTheDocument();

    const envPanel = within(screen.getByText('仅显示已部署环境').closest('.c-env-select-popover') as HTMLElement);
    const testGroup = envPanel.getByText('测试').closest('.justify-between') as HTMLElement;
    expect(within(testGroup).getByRole('checkbox').closest('label')).toHaveClass('is-indeterminated');
    await userEvent.click(within(testGroup).getByRole('checkbox'));
    expect(screen.getByText('已选 3 个环境')).toBeInTheDocument();
    expect(within(testGroup).getByRole('checkbox')).toBeChecked();
    await userEvent.click(within(testGroup).getByRole('checkbox'));
    expect(screen.getByText('已选 1 个环境')).toBeInTheDocument();
    expect(within(testGroup).getByRole('checkbox')).not.toBeChecked();

    await userEvent.click(envPanel.getByText('生产环境'));
    expect(screen.getByText('已选 2 个环境')).toBeInTheDocument();
    await userEvent.click(envPanel.getByText('开发环境'));
    expect(screen.getByText('已选 1 个环境')).toBeInTheDocument();
    expect(screen.getByText('仅显示已部署环境')).toBeInTheDocument();
    expect(mocks.updateCurrentEnv).not.toHaveBeenCalled();
    await flushPromises();
    expect(
      [mocks.check, mocks.resources, mocks.scaler, mocks.config, mocks.images].map(mock => mock.mock.calls.length),
    ).toEqual(before);

    let resolveConfig!: (value: unknown) => void;
    mocks.config.mockImplementationOnce(
      () =>
        new Promise(resolve => {
          resolveConfig = resolve;
        }),
    );
    await userEvent.click(screen.getByText('目标环境'));
    await waitFor(() => expect(mocks.config).toHaveBeenCalledTimes(before[3] + 1));
    expect(mocks.check).toHaveBeenCalledTimes(before[0] + 1);
    expect(mocks.check).toHaveBeenLastCalledWith({ appID: 'app-a', updateContent: 'full', envNames: ['prod'] });
    expect(mocks.resources).toHaveBeenCalledTimes(before[1] + 1);
    expect(mocks.scaler).toHaveBeenCalledTimes(before[2] + 1);
    const deployButton = screen.getByRole('button', { name: '部署' });
    expect(deployButton).toHaveClass('is-loading');
    expect(deployButton).toBeDisabled();
    await userEvent.click(deployButton);
    expect(mocks.create).not.toHaveBeenCalled();
    expect(mocks.check).toHaveBeenCalledTimes(before[0] + 1);
    resolveConfig({});
    await waitFor(() => expect(screen.getByRole('button', { name: '部署' })).toBeEnabled());
    expect(deployButton).not.toHaveClass('is-loading');
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect(mocks.create.mock.calls[0][0].targets).toEqual([{ envName: 'prod', replicas: 4 }]);
    expect([mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length)).toEqual(
      before.slice(0, 4).map(count => count + 1),
    );
  });

  it.each([false, true])('从环境面板点击部署复用关闭预检（预检期间关闭侧栏=%s）', async closeDuringCheck => {
    const { default: envSelectPanel } = await vi.importActual<{ default: Component }>(
      '~/components/env-select-panel/env-select-panel.vue',
    );
    const view = mountSidebar(['dev'], envSelectPanel);
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '添加环境' }));
    await userEvent.click(await screen.findByText('测试环境'));
    const before = mocks.check.mock.calls.length;
    let resolveCheck!: (value: unknown) => void;
    mocks.check.mockImplementation(
      () =>
        new Promise(resolve => {
          resolveCheck = resolve;
        }),
    );
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await waitFor(() => expect(mocks.check).toHaveBeenCalledTimes(before + 1));
    expect(mocks.check).toHaveBeenLastCalledWith({ appID: 'app-a', updateContent: 'full', envNames: ['test'] });
    if (closeDuringCheck) await view.rerender({ isShow: false });
    resolveCheck({
      results: [{ envName: 'test', deployable: true }],
    });
    if (closeDuringCheck) {
      await flushPromises();
      expect(mocks.create).not.toHaveBeenCalled();
      return;
    }
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect(mocks.check).toHaveBeenCalledTimes(before + 1);
    expect(mocks.create.mock.calls[0][0].targets).toEqual([
      { envName: 'dev', replicas: 2 },
      { envName: 'test', replicas: 4 },
    ]);
  });

  it('提交复用预检，全部成功自动关闭、提示操作成功并同步全部目标', async () => {
    mountSidebar();
    await readySidebar();
    const before = [mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length);
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await waitFor(() => expect(mocks.close).toHaveBeenCalledExactlyOnceWith(false));
    expect(mocks.message).toHaveBeenCalledExactlyOnceWith({ theme: 'success', message: '操作成功' });
    expect(screen.queryByRole('button', { name: '关闭' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '重试失败环境' })).not.toBeInTheDocument();
    expect([mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length)).toEqual(
      before,
    );
    expect(mocks.deployed).toHaveBeenCalledExactlyOnceWith(['dev', 'test']);
  });

  it.each(['success', 'partial', 'failed', 'cancel'] as const)(
    '外部 A/B/C 在抽屉改为 A/B/D 后，按 %s 结果处理关闭、提示与同步',
    async outcome => {
      // dev/test/prod 对应 A/B/C，fed 对应 D；联邦环境使用相等的 Requests/Limits 通过现有预检。
      let externalEnvNames = ['dev', 'test', 'prod'];
      mocks.deployed.mockImplementation((names: string[]) => {
        externalEnvNames = [...names];
      });
      mocks.create.mockImplementation(async ({ targets }: CreateCrossEnvDeployRequest) => {
        const results = targets.map(target => ({
          envName: target.envName,
          success: outcome === 'success' || (outcome === 'partial' && target.envName === 'dev'),
          error: { message: '下发失败' },
        }));
        return {
          results,
          successCount: results.filter(item => item.success).length,
          failedCount: results.filter(item => !item.success).length,
        };
      });
      mountSidebar(externalEnvNames);
      await readySidebar();
      await userEvent.click(screen.getByRole('checkbox', { name: '添加生产环境' }));
      await userEvent.click(screen.getByRole('checkbox', { name: '添加联邦环境' }));
      await readySidebar();
      expect(externalEnvNames).toEqual(['dev', 'test', 'prod']);

      if (outcome === 'cancel') {
        await userEvent.click(screen.getByRole('button', { name: '取消' }));
        expect(mocks.create).not.toHaveBeenCalled();
      } else {
        await userEvent.click(screen.getByRole('button', { name: '部署' }));
        expect(mocks.create.mock.calls[0][0].targets.map((target: { envName: string }) => target.envName)).toEqual([
          'dev',
          'test',
          'fed',
        ]);
        if (outcome !== 'success') {
          expect(await screen.findByRole('button', { name: '重试失败环境' })).toBeEnabled();
          expect(screen.getByRole('heading')).toBeInTheDocument();
          expect(mocks.close).not.toHaveBeenCalled();
          expect(mocks.message).not.toHaveBeenCalled();
          expect(externalEnvNames).toEqual(['dev', 'test', 'prod']);
          await userEvent.click(screen.getByRole('button', { name: '关闭' }));
        }
      }
      await waitFor(() => expect(mocks.close).toHaveBeenCalledExactlyOnceWith(false));
      expect(screen.queryByRole('button', { name: '部署' })).not.toBeInTheDocument();
      expect(screen.queryByRole('button', { name: '重试失败环境' })).not.toBeInTheDocument();
      if (outcome === 'success' || outcome === 'partial') {
        expect(mocks.deployed).toHaveBeenCalledExactlyOnceWith(['dev', 'test', 'fed']);
        expect(externalEnvNames).toEqual(['dev', 'test', 'fed']);
      } else {
        expect(mocks.deployed).not.toHaveBeenCalled();
        expect(externalEnvNames).toEqual(['dev', 'test', 'prod']);
      }
      if (outcome === 'success') {
        expect(mocks.message).toHaveBeenCalledExactlyOnceWith({ theme: 'success', message: '操作成功' });
      } else expect(mocks.message).not.toHaveBeenCalled();
    },
  );

  it('侧栏增删环境不修改外部选择，未部署便关闭不触发同步，再次打开重新继承', async () => {
    const initialEnvNames = ['dev', 'test'];
    const view = mountSidebar(initialEnvNames);
    await readySidebar();
    await userEvent.click(screen.getByRole('checkbox', { name: '添加开发环境' }));
    await userEvent.click(screen.getByRole('checkbox', { name: '添加生产环境' }));
    await readySidebar();
    expect(initialEnvNames).toEqual(['dev', 'test']);
    expect(mocks.deployed).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    await view.rerender({ isShow: false });
    expect(mocks.create).not.toHaveBeenCalled();
    expect(mocks.deployed).not.toHaveBeenCalled();

    await view.rerender({ isShow: true });
    await readySidebar();
    expect(screen.getByRole('checkbox', { name: '添加开发环境' })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: '添加测试环境' })).toBeChecked();
    expect(screen.getByRole('checkbox', { name: '添加生产环境' })).not.toBeChecked();
  });

  it('首次及重试全部发起失败时关闭侧栏，不同步目标', async () => {
    mocks.create.mockResolvedValue({
      successCount: 0,
      failedCount: 2,
      results: ['dev', 'test'].map(envName => ({ envName, success: false, error: { message: '下发失败' } })),
    });
    const view = mountSidebar();
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await screen.findByText('共 2 个环境发起失败，请检查原因后重试');
    await userEvent.click(screen.getByRole('button', { name: '重试失败环境' }));
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await screen.findByText('共 2 个环境发起失败，请检查原因后重试');
    await userEvent.click(screen.getByRole('button', { name: '关闭' }));
    await view.rerender({ isShow: false });
    expect(mocks.deployed).not.toHaveBeenCalled();
  });

  it.each([false, true])('整请求异常后关闭只在后续提交成功时同步，保留失败目标（后续成功=%s）', async succeeds => {
    mocks.create.mockRejectedValueOnce(new Error('整请求失败'));
    const view = mountSidebar();
    await readySidebar();
    const warning = vi.spyOn(console, 'warn').mockImplementation(() => {});
    try {
      await userEvent.click(screen.getByRole('button', { name: '部署' }));
      await waitFor(() => expect(warning).toHaveBeenCalled());
      expect(mocks.deployed).not.toHaveBeenCalled();
      if (succeeds) {
        await userEvent.click(screen.getByRole('checkbox', { name: '添加开发环境' }));
        await readySidebar();
        await userEvent.click(screen.getByRole('button', { name: '部署' }));
        await waitFor(() => expect(mocks.close).toHaveBeenCalledWith(false));
        expect(mocks.message).toHaveBeenCalledExactlyOnceWith({ theme: 'success', message: '操作成功' });
      } else {
        await userEvent.click(screen.getByRole('button', { name: '取消' }));
      }
      await view.rerender({ isShow: false });
      if (succeeds) expect(mocks.deployed).toHaveBeenCalledExactlyOnceWith(['dev', 'test']);
      else expect(mocks.deployed).not.toHaveBeenCalled();
    } finally {
      warning.mockRestore();
    }
  });

  it.each([false, true])('重试期间保留累计成功记录和全部已提交目标（重试成功=%s）', async retrySucceeds => {
    mocks.create
      .mockResolvedValueOnce({
        successCount: retrySucceeds ? 0 : 1,
        failedCount: retrySucceeds ? 2 : 1,
        results: [
          { envName: 'dev', success: !retrySucceeds, error: { message: '下发失败' } },
          { envName: 'test', success: false, error: { message: '下发失败' } },
        ],
      })
      .mockImplementationOnce(async ({ targets }: CreateCrossEnvDeployRequest) => ({
        successCount: retrySucceeds ? targets.length : 0,
        failedCount: retrySucceeds ? 0 : targets.length,
        results: targets.map(target => ({ envName: target.envName, success: retrySucceeds })),
      }));
    const view = mountSidebar();
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await userEvent.click(await screen.findByRole('button', { name: '重试失败环境' }));
    await readySidebar();
    await userEvent.click(screen.getByRole('checkbox', { name: '添加生产环境' }));
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    if (retrySucceeds) {
      await waitFor(() => expect(mocks.close).toHaveBeenCalledWith(false));
      expect(mocks.message).toHaveBeenCalledExactlyOnceWith({ theme: 'success', message: '操作成功' });
    } else {
      await screen.findByRole('button', { name: '关闭' });
      expect(mocks.deployed).not.toHaveBeenCalled();
      expect(mocks.close).not.toHaveBeenCalled();
      expect(mocks.message).not.toHaveBeenCalled();
      await userEvent.click(screen.getByRole('button', { name: '关闭' }));
    }
    expect(mocks.deployed).toHaveBeenCalledExactlyOnceWith(['dev', 'test', 'prod']);

    await view.rerender({ isShow: true });
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    await view.rerender({ isShow: false });
    expect(mocks.deployed).toHaveBeenCalledTimes(1);
  });

  it('部分成功后进入重试但未再提交，关闭仍同步原部署目标，排除未提交的编辑', async () => {
    mocks.create.mockResolvedValueOnce({
      successCount: 1,
      failedCount: 1,
      results: [
        { envName: 'dev', success: true },
        { envName: 'test', success: false, error: { message: '下发失败' } },
      ],
    });
    const view = mountSidebar();
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await userEvent.click(await screen.findByRole('button', { name: '重试失败环境' }));
    await readySidebar();
    await userEvent.click(screen.getByRole('checkbox', { name: '添加生产环境' }));
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '取消' }));
    await view.rerender({ isShow: false });
    expect(mocks.deployed).toHaveBeenCalledExactlyOnceWith(['dev', 'test']);
  });

  it.each([false, true])('部分/全部失败保留原因，重试仅保留失败目标（全部失败=%s）', async allFailed => {
    mocks.create.mockResolvedValueOnce({
      successCount: allFailed ? 0 : 1,
      failedCount: allFailed ? 2 : 1,
      results: [
        {
          envName: 'dev',
          success: !allFailed,
          error: allFailed ? { message: '资源下发失败' } : null,
          deployID: allFailed ? '' : 'deploy-dev',
        },
        { envName: 'test', success: false, error: { message: '集群不可用', details: [{ message: '节点资源不足' }] } },
      ],
    });
    mountSidebar();
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    expect(await screen.findByText('集群不可用')).toBeInTheDocument();
    expect(screen.getByText('节点资源不足')).toBeInTheDocument();
    await userEvent.click(within(screen.getByText('集群不可用').parentElement!).getByRole('button', { name: '复制' }));
    expect(mocks.copy).toHaveBeenLastCalledWith('集群不可用\n节点资源不足');
    if (allFailed) {
      await userEvent.click(
        within(screen.getByText('资源下发失败').parentElement!).getByRole('button', { name: '复制' }),
      );
      expect(mocks.copy).toHaveBeenLastCalledWith('资源下发失败');
    }
    expect(screen.getByRole('heading')).toHaveTextContent(
      allFailed ? '共 2 个环境发起失败，请检查原因后重试' : '1 个环境已发起部署，1 个环境发起失败',
    );
    expect(screen.queryByText('报错信息')).not.toBeInTheDocument();
    expect(screen.queryByText('实例列表中的部署状态会稍后更新，以下为本次发起结果')).not.toBeInTheDocument();
    const failedGroup = screen.getByRole('button', { name: allFailed ? '失败 2 个' : '失败 1 个' });
    await userEvent.click(failedGroup);
    expect(screen.getByText('集群不可用')).not.toBeVisible();
    expect(screen.getByRole('button', { name: '重试失败环境' })).toBeVisible();
    if (allFailed) {
      expect(screen.queryByRole('button', { name: /成功 .* 个/ })).not.toBeInTheDocument();
    } else {
      const successGroup = screen.getByRole('button', { name: '成功 1 个' });
      expect(successGroup).toHaveAttribute('aria-expanded', 'true');
      await userEvent.click(successGroup);
      expect(screen.getByText('开发环境')).not.toBeVisible();
      expect(failedGroup).toHaveAttribute('aria-expanded', 'false');
      await userEvent.click(successGroup);
      expect(screen.getByText('开发环境')).toBeVisible();
    }
    await userEvent.click(failedGroup);
    expect(screen.getByText('集群不可用')).toBeVisible();
    expect(mocks.close).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole('button', { name: '重试失败环境' }));
    await waitFor(() => expect(screen.getByRole('button', { name: '部署' })).toBeEnabled());
    expect(screen.getByRole('textbox', { name: '镜像 Tag' })).toHaveValue('promoted');
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(2));
    expect(mocks.create.mock.calls[1][0].targets.map((target: { envName: string }) => target.envName)).toEqual(
      allFailed ? ['dev', 'test'] : ['test'],
    );
    await waitFor(() => expect(mocks.close).toHaveBeenCalledExactlyOnceWith(false));
    expect(mocks.deployed).toHaveBeenCalledExactlyOnceWith(['dev', 'test']);
    expect(mocks.message).toHaveBeenCalledExactlyOnceWith({ theme: 'success', message: '操作成功' });
  });

  it('部署提交期间显示 loading 并禁用重复点击，不再发起前置预检', async () => {
    let resolveDeploy!: (value: unknown) => void;
    mountSidebar(['dev']);
    await readySidebar();
    const before = [mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length);
    mocks.create.mockImplementationOnce(
      () =>
        new Promise(done => {
          resolveDeploy = done;
        }),
    );
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    const deployButton = screen.getByRole('button', { name: '部署' });
    await waitFor(() => expect(deployButton).toHaveClass('is-loading'));
    expect(deployButton).toBeDisabled();
    await userEvent.click(deployButton);
    expect(mocks.create).toHaveBeenCalledTimes(1);
    expect([mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length)).toEqual(
      before,
    );
    resolveDeploy({ successCount: 1, failedCount: 0, results: [{ envName: 'dev', success: true }] });
    await waitFor(() => expect(mocks.close).toHaveBeenCalledExactlyOnceWith(false));
    expect(mocks.message).toHaveBeenCalledExactlyOnceWith({ theme: 'success', message: '操作成功' });
  });

  it('结果底栏随窗口可用高度切换，放大后恢复跟随内容', async () => {
    mocks.create.mockResolvedValueOnce({
      successCount: 0,
      failedCount: 1,
      results: [{ envName: 'dev', success: false, error: { message: '集群不可用' } }],
    });
    mountSidebar(['dev']);
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    const heading = await screen.findByRole('heading');
    const content = heading.parentElement!.parentElement!;
    const slider = content.closest('.bk-sideslider')!;
    const measure = vi.spyOn(content, 'getBoundingClientRect').mockReturnValue({
      ...content.getBoundingClientRect(),
      height: 500,
    });
    const originalHeight = window.innerHeight;
    try {
      Object.assign(window, { innerHeight: 700 });
      await fireEvent.resize(window);
      expect(slider).not.toHaveClass('result-scrollable');
      Object.assign(window, { innerHeight: 600 });
      await fireEvent.resize(window);
      expect(slider).toHaveClass('result-scrollable');
      Object.assign(window, { innerHeight: 700 });
      await fireEvent.resize(window);
      expect(slider).not.toHaveClass('result-scrollable');
    } finally {
      Object.assign(window, { innerHeight: originalHeight });
      measure.mockRestore();
    }
  });

  it('首次打开的配置预检完成前保持 loading 和禁用，结束后恢复', async () => {
    let resolveConfig!: (value: unknown) => void;
    mocks.config.mockImplementation(
      () =>
        new Promise(resolve => {
          resolveConfig = resolve;
        }),
    );
    mountSidebar(['dev']);
    await waitFor(() => expect(mocks.config).toHaveBeenCalled());
    const deployButton = screen.getByRole('button', { name: '部署' });
    expect(deployButton).toHaveClass('is-loading');
    expect(deployButton).toBeDisabled();
    resolveConfig({});
    await waitFor(() => expect(deployButton).toBeEnabled());
    expect(deployButton).not.toHaveClass('is-loading');
    expect(mocks.create).not.toHaveBeenCalled();
  });

  it('切换更新方式的预检完成前，关闭未改选的环境面板仍禁止提交并保留警告确认', async () => {
    const envSelectPanel = defineComponent({
      emits: ['visibility-change'],
      template: `<div>
        <div @click="$emit('visibility-change', true)"><slot name="trigger" /></div>
        <button @click="$emit('visibility-change', false)">关闭环境面板</button>
      </div>`,
    });
    mountSidebar(['dev'], envSelectPanel);
    await readySidebar();
    let resolveConfig!: (value: unknown) => void;
    mocks.config.mockImplementationOnce(
      () =>
        new Promise(resolve => {
          resolveConfig = resolve;
        }),
    );
    await userEvent.click(screen.getByRole('radio', { name: '仅配置' }));
    await waitFor(() => expect(mocks.config).toHaveBeenCalledTimes(2));
    const deployButton = screen.getByRole('button', { name: '部署' });
    expect(deployButton).toBeDisabled();
    await userEvent.click(screen.getByRole('button', { name: '添加环境' }));
    await userEvent.click(screen.getByRole('button', { name: '关闭环境面板' }));
    expect(deployButton).toBeDisabled();
    expect(deployButton).toHaveClass('is-loading');
    await userEvent.click(deployButton);
    expect(mocks.create).not.toHaveBeenCalled();

    resolveConfig({ undefinedVars: [{ key: 'TOKEN' }] });
    await waitFor(() => expect(deployButton).toBeEnabled());
    await userEvent.click(deployButton);
    const confirmButton = await screen.findByRole('button', { name: '仍然部署 (1)' });
    expect(mocks.create).not.toHaveBeenCalled();
    await userEvent.click(confirmButton);
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith({
        appID: 'app-a',
        updateContent: 'config',
        targets: [{ envName: 'dev', replicas: 2 }],
      }),
    );
  });

  it('仅警告提交需确认，查看详情不能直接部署', async () => {
    mocks.config.mockResolvedValue({
      undefinedVars: [{ key: 'TOKEN', sources: [{ type: 'component', name: 'redis' }] }],
    });
    mountSidebar(['dev']);
    await readySidebar();
    const before = [mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length);
    await userEvent.click(await screen.findByRole('button', { name: '查看详情' }));
    expect(await screen.findByText('TOKEN')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /仍然部署/ })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '关闭' }));
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await userEvent.click(await screen.findByRole('button', { name: '仍然部署 (1)' }));
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect([mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length)).toEqual(
      before,
    );
  });

  it('复用预检结果时仍校验镜像和手动实例数', async () => {
    mountSidebar(['dev']);
    await readySidebar();
    const before = [mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length);
    await fireEvent.update(screen.getByRole('textbox', { name: '镜像 Tag' }), '');
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await flushPromises();
    expect(screen.getByRole('textbox', { name: '镜像 Tag' })).toHaveValue('');
    expect(mocks.create).not.toHaveBeenCalled();
    await fireEvent.update(screen.getByRole('textbox', { name: '镜像 Tag' }), 'promoted');
    await userEvent.click(screen.getByRole('button', { name: '设置环境 开发环境 的实例数' }));
    await fireEvent.update(await screen.findByRole('spinbutton', { name: '实例数' }), '');
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    expect(await screen.findByText('请输入大于或等于 1 的整数')).toBeInTheDocument();
    expect(mocks.create).not.toHaveBeenCalled();
    expect([mocks.check, mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length)).toEqual(
      before,
    );
  });

  it('表头批量编辑只更新手动实例数，自动扩缩容范围保持只读', async () => {
    mocks.scaler.mockImplementation(async ({ envName }: { envName: string }) => ({
      enabled: envName === 'test',
      minReplicas: 1,
      maxReplicas: 8,
    }));
    mountSidebar();
    await readySidebar();
    expect(screen.getByText('1 ～ 8')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '批量设置实例数量' }));
    const input = await screen.findByRole('spinbutton');
    await waitFor(() => expect(input).toHaveFocus());
    await userEvent.keyboard('5');
    expect(input).toHaveValue(5);
    await userEvent.click(screen.getByRole('button', { name: '确定' }));
    await waitFor(() => expect(screen.queryByRole('spinbutton')).not.toBeInTheDocument());
    await userEvent.click(screen.getByRole('button', { name: '批量设置实例数量' }));
    const reopenedInput = await screen.findByRole('spinbutton');
    await waitFor(() => expect(reopenedInput).toHaveFocus());
    expect(reopenedInput).toHaveValue(5);
    await userEvent.click(within(reopenedInput.closest('form')!.parentElement!).getByRole('button', { name: '取消' }));
    await waitFor(() => expect(screen.queryByRole('spinbutton')).not.toBeInTheDocument());
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect(mocks.create.mock.calls[0][0].targets).toEqual([{ envName: 'dev', replicas: 5 }, { envName: 'test' }]);
  });

  it('实例数在表格内编辑，失焦后保留输入并用于提交', async () => {
    mountSidebar(['dev']);
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '设置环境 开发环境 的实例数' }));
    const input = await screen.findByRole('spinbutton', { name: '实例数' });
    expect(input.closest('td')).not.toBeNull();
    await fireEvent.update(input, '7');
    await fireEvent.blur(input);
    expect(screen.queryByRole('spinbutton', { name: '实例数' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '设置环境 开发环境 的实例数' })).toHaveTextContent('7');
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect(mocks.create.mock.calls[0][0].targets).toEqual([{ envName: 'dev', replicas: 7 }]);
  });

  it('点击实例数上下箭头保持编辑和焦点，点击外部后收起并保留数量', async () => {
    mountSidebar(['dev']);
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '设置环境 开发环境 的实例数' }));
    const input = await screen.findByRole('spinbutton', { name: '实例数' });
    await userEvent.click(input);
    const arrows = input.parentElement!.querySelectorAll('.bk-input--number-control > *');
    expect(arrows).toHaveLength(2);
    await userEvent.click(arrows[0]);
    expect(screen.getByRole('spinbutton', { name: '实例数' })).toBe(input);
    expect(input).toHaveValue(3);
    expect(input).toHaveFocus();
    await userEvent.click(arrows[1]);
    expect(input).toHaveValue(2);
    expect(input).toHaveFocus();
    await userEvent.click(arrows[1]);
    await userEvent.click(arrows[1]);
    expect(input).toHaveValue(1);
    expect(input).toHaveFocus();
    await userEvent.click(screen.getByText('目标环境'));
    expect(screen.queryByRole('spinbutton', { name: '实例数' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '设置环境 开发环境 的实例数' })).toHaveTextContent('1');
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect(mocks.create.mock.calls[0][0].targets).toEqual([{ envName: 'dev', replicas: 1 }]);
  });

  it('多目标预检展示统计、分组和问题数，切换目标后显示对应问题', async () => {
    mocks.config.mockImplementation(async (name: string) =>
      name === 'dev'
        ? { unsupportedComponents: ['redis', 'mysql', 'etcd'], undefinedVars: [{ key: 'DEV_TOKEN' }] }
        : name === 'test'
          ? { undefinedVars: [{ key: 'TOKEN' }, { key: 'REGION' }] }
          : {},
    );
    mountSidebar(['dev', 'test', 'prod']);
    await readySidebar(false);
    const blockedAlert = screen.getByText('个环境无法部署').closest('.bk-alert');
    expect(blockedAlert).toHaveClass('bk-alert-danger');
    expect(blockedAlert).toHaveTextContent('1 个环境无法部署，1 个环境存在未定义环境变量');
    const blockedRow = screen.getByRole('button', { name: '沿用来源环境不支持组件' }).closest('tr')!;
    expect(within(blockedRow).getByText('+1')).toBeInTheDocument();
    expect(within(blockedRow).queryByRole('button', { name: '环境变量未定义 (1)' })).not.toBeInTheDocument();
    await userEvent.click(within(blockedRow).getByRole('button', { name: '沿用来源环境不支持组件' }));
    expect(await screen.findByText('DEV_TOKEN')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: '关闭' }));
    await userEvent.click(screen.getByRole('button', { name: '查看详情' }));
    expect(await screen.findByText('部署预检发现 2 个环境存在问题')).toBeInTheDocument();
    const summary = screen.getByText(/共检查 3 个环境/);
    expect(summary).toHaveTextContent('共检查 3 个环境 · 阻断 1 个 · 警告 1 个 · 通过 1 个');
    expect(summary.querySelector('.text-bkms-danger-2')).toHaveTextContent('1');
    expect(summary.querySelector('.text-bkms-warning-2')).toHaveTextContent('1');
    expect(summary.querySelector('.text-bkms-success-2')).toHaveTextContent('1');
    expect(screen.getByText('阻断环境 (1)')).toBeInTheDocument();
    expect(screen.getByText('警告环境 (1)')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '开发环境 开发 3' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /仍然部署/ })).not.toBeInTheDocument();
    const target = screen.getByRole('button', { name: '测试环境 测试 2' });
    await userEvent.click(target);
    expect(await screen.findByText('TOKEN')).toBeInTheDocument();
    expect(screen.getByText('REGION')).toBeInTheDocument();
    const warningCard = screen.getByRole('button', { name: '环境变量未定义 2 个变量' });
    expect(warningCard).toHaveAttribute('aria-expanded', 'true');
    await userEvent.click(warningCard);
    expect(warningCard).toHaveAttribute('aria-expanded', 'false');
    expect(screen.getByText('TOKEN')).not.toBeVisible();
    await userEvent.click(warningCard);
    expect(screen.getByText('TOKEN')).toBeVisible();
    expect(screen.queryByText('redis')).not.toBeInTheDocument();
  });

  it('重试后新增环境等待预检时，不提前显示实例数校验错误', async () => {
    mocks.create.mockResolvedValueOnce({
      successCount: 0,
      failedCount: 1,
      results: [{ envName: 'dev', success: false, error: { message: '下发失败' } }],
    });
    mountSidebar(['dev']);
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await userEvent.click(await screen.findByRole('button', { name: '重试失败环境' }));
    await waitFor(() => expect(screen.getByRole('button', { name: '部署' })).not.toHaveClass('is-loading'));
    let resolveCheck!: (value: unknown) => void;
    mocks.check.mockImplementationOnce(
      () =>
        new Promise(resolve => {
          resolveCheck = resolve;
        }),
    );
    await userEvent.click(screen.getByRole('checkbox', { name: '添加测试环境' }));
    await waitFor(() =>
      expect(mocks.check).toHaveBeenLastCalledWith({
        appID: 'app-a',
        envNames: ['test'],
        updateContent: 'full',
      }),
    );
    const hasPrematureError = !!screen.queryByText('请输入大于或等于 1 的整数');
    resolveCheck({
      results: [{ envName: 'test', deployable: true }],
    });
    await waitFor(() => expect(screen.getByRole('button', { name: '部署' })).not.toHaveClass('is-loading'));
    expect(hasPrematureError).toBe(false);
    expect(screen.getByRole('button', { name: '设置环境 测试环境 的实例数' })).toHaveTextContent('4');
  });

  it('重新预检完成前不显示通过结果或通过环境统计', async () => {
    mocks.config.mockResolvedValue({ undefinedVars: [{ key: 'TOKEN' }] });
    mountSidebar();
    await readySidebar();
    await userEvent.click(screen.getByRole('button', { name: '查看详情' }));
    let resolveCheck!: (value: unknown) => void;
    mocks.check.mockImplementationOnce(
      () =>
        new Promise(resolve => {
          resolveCheck = resolve;
        }),
    );
    await userEvent.click(await screen.findByRole('button', { name: '重新预检' }));
    const prematurePass = !!screen.queryByText('预检通过');
    const prematureSummary = !!screen.queryByText(/通过 2 个/);
    const prematureTitle = !!screen.queryByText('部署预检发现 0 类问题');
    resolveCheck({
      results: [
        { envName: 'dev', deployable: true },
        { envName: 'test', deployable: true },
      ],
    });
    await screen.findByText('TOKEN');
    expect(prematurePass).toBe(false);
    expect(prematureSummary).toBe(false);
    expect(prematureTitle).toBe(false);
  });

  it('一键移除阻断环境后保留预检弹窗，隐藏移除按钮且不自动继续部署', async () => {
    mocks.config.mockImplementation(async (name: string) =>
      name === 'dev' ? { unsupportedComponents: ['redis'] } : { undefinedVars: [{ key: 'TOKEN' }] },
    );
    mountSidebar(['dev', 'test', 'prod']);
    await readySidebar(false);
    expect(screen.getByRole('button', { name: '部署' })).toBeDisabled();
    await userEvent.click(screen.getByRole('button', { name: '查看详情' }));
    expect(await screen.findByText('部署预检发现 3 个环境存在问题')).toBeInTheDocument();
    await userEvent.click(await screen.findByRole('button', { name: '一键移除阻断环境 (1)' }));
    expect(await screen.findByText('TOKEN')).toBeInTheDocument();
    expect(screen.getByText('部署预检发现 2 个环境存在问题')).toBeInTheDocument();
    expect(screen.getByText('警告环境 (2)')).toBeInTheDocument();
    expect(screen.queryByText('阻断环境 (1)')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /一键移除阻断环境/ })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '重新预检' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '关闭' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /仍然部署/ })).not.toBeInTheDocument();
    expect(screen.queryByText('沿用来源环境不支持组件')).not.toBeInTheDocument();
    expect(mocks.create).not.toHaveBeenCalled();
    expect(screen.getByText('个环境存在未定义环境变量')).toBeInTheDocument();
    expect(screen.queryByText('个环境无法部署')).not.toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: '镜像 Tag' })).toHaveValue('promoted');
  });

  it('整请求失败时保留表单，允许用户再次提交', async () => {
    mocks.create.mockRejectedValueOnce(new Error('整请求失败'));
    mountSidebar(['dev']);
    await readySidebar();
    const warning = vi.spyOn(console, 'warn').mockImplementation(() => {});
    try {
      await userEvent.click(screen.getByRole('button', { name: '部署' }));
      await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
      await flushPromises();
      expect(screen.getByRole('textbox', { name: '镜像 Tag' })).toHaveValue('promoted');
      expect(mocks.close).not.toHaveBeenCalled();
      expect(screen.queryByRole('button', { name: '关闭' })).not.toBeInTheDocument();
      await userEvent.click(screen.getByRole('button', { name: '部署' }));
      await waitFor(() => expect(mocks.close).toHaveBeenCalledExactlyOnceWith(false));
      expect(mocks.message).toHaveBeenCalledExactlyOnceWith({ theme: 'success', message: '操作成功' });
    } finally {
      warning.mockRestore();
    }
  });

  it.each(['仅已部署的环境支持该更新方式', 'only deployed environments support this update method'])(
    '仅镜像原样展示后端错误并可从行内查看对应资格错误（%s）',
    async undeployedMessage => {
      mountSidebar();
      await readySidebar();
      const configCalls = [mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length);
      mocks.check.mockResolvedValueOnce({
        results: [
          { envName: 'dev', deployable: false, error: { code: 'INVALID_REQUEST', message: undeployedMessage } },
          { envName: 'test', deployable: false, error: { code: 'IAM_NO_PERMISSION', message: '无目标环境部署权限' } },
        ],
      });
      await userEvent.click(screen.getByRole('radio', { name: '仅镜像（原地重启）' }));
      const unavailable = await screen.findByRole('button', { name: undeployedMessage });
      expect(screen.getByRole('button', { name: '查看详情' })).toBeInTheDocument();
      expect(screen.getByRole('button', { name: '部署' })).toBeDisabled();
      expect(screen.queryByRole('button', { name: '批量设置实例数量' })).not.toBeInTheDocument();
      await userEvent.click(screen.getByRole('button', { name: '无目标环境部署权限' }));
      const targetHeader = await screen.findByRole('button', { name: '从本次部署移除' });
      expect(targetHeader.parentElement).toHaveTextContent('测试环境');
      expect(screen.getByText('无目标环境部署权限', { selector: '.bk-alert *' })).toBeInTheDocument();
      expect(screen.queryByText('环境变量未定义')).not.toBeInTheDocument();
      expect(screen.queryByRole('button', { name: /仍然部署/ })).not.toBeInTheDocument();
      await userEvent.click(screen.getByRole('button', { name: '关闭' }));
      await userEvent.click(unavailable);
      expect((await screen.findByRole('button', { name: '从本次部署移除' })).parentElement).toHaveTextContent(
        '开发环境',
      );
      expect(screen.getByText(undeployedMessage, { selector: '.bk-alert *' })).toBeInTheDocument();
      expect([mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length)).toEqual(configCalls);
      expect(mocks.create).not.toHaveBeenCalled();
    },
  );

  it.each(['请求失败', '资格阻断'])('仅镜像预检%s后可从详情重新预检，保留镜像并继续部署', async failure => {
    mountSidebar(['dev']);
    await readySidebar();
    const configCalls = [mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length);
    const errorMessage = '目标环境预检暂时失败';
    if (failure === '请求失败') {
      mocks.check.mockRejectedValueOnce(new Error(errorMessage));
    } else {
      mocks.check.mockResolvedValueOnce({
        results: [{ envName: 'dev', deployable: false, error: { message: errorMessage } }],
      });
    }
    await userEvent.click(screen.getByRole('radio', { name: '仅镜像（原地重启）' }));
    await flushPromises();
    const deployButton = screen.getByRole('button', { name: '部署' });
    expect(deployButton).toBeDisabled();
    expect(screen.getByRole('textbox', { name: '镜像 Tag' })).toHaveValue('promoted');
    await userEvent.click(screen.getByRole('button', { name: '查看详情' }));
    const recheckButton = await screen.findByRole('button', { name: '重新预检' });
    expect(screen.queryByRole('button', { name: /仍然部署/ })).not.toBeInTheDocument();
    expect(screen.queryByText('环境变量未定义')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '批量设置实例数量' })).not.toBeInTheDocument();

    let resolveCheck!: (value: unknown) => void;
    mocks.check.mockImplementationOnce(
      () =>
        new Promise(resolve => {
          resolveCheck = resolve;
        }),
    );
    await userEvent.click(recheckButton);
    expect(mocks.check).toHaveBeenLastCalledWith({ appID: 'app-a', envNames: ['dev'], updateContent: 'image' });
    expect(deployButton).toBeDisabled();
    expect(mocks.create).not.toHaveBeenCalled();
    resolveCheck({ results: [{ envName: 'dev', deployable: true }] });
    await screen.findByText('预检通过');
    await waitFor(() => expect(deployButton).toBeEnabled());
    expect(screen.getByRole('textbox', { name: '镜像 Tag' })).toHaveValue('promoted');
    expect([mocks.resources, mocks.scaler, mocks.config].map(mock => mock.mock.calls.length)).toEqual(configCalls);
    expect(mocks.create).not.toHaveBeenCalled();

    await userEvent.click(screen.getByRole('button', { name: '关闭' }));
    await userEvent.click(deployButton);
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith({
        appID: 'app-a',
        updateContent: 'image',
        imageTag: 'promoted',
        targets: [{ envName: 'dev' }],
      }),
    );
  });

  it('仅镜像隐藏实例数及配置预检入口，只提交镜像和环境', async () => {
    mountSidebar(['dev']);
    await readySidebar();
    await userEvent.click(screen.getByRole('radio', { name: '仅镜像（原地重启）' }));
    await flushPromises();
    const checks = mocks.config.mock.calls.length;
    expect(screen.queryByRole('button', { name: '查看详情' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '批量设置实例数量' })).not.toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: '镜像 Tag' })).toHaveValue('promoted');
    await userEvent.click(screen.getByRole('button', { name: '部署' }));
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect(mocks.config).toHaveBeenCalledTimes(checks);
    expect(mocks.create).toHaveBeenCalledWith({
      appID: 'app-a',
      updateContent: 'image',
      imageTag: 'promoted',
      targets: [{ envName: 'dev' }],
    });
  });
});

describe('多环境镜像查询上下文', () => {
  it('没有目标环境时不借用页面当前环境查询镜像', async () => {
    const { default: imageSelect } = await vi.importActual<{ default: Component }>(
      '~/pages/application/components/image-select.vue',
    );
    render(imageSelect, { props: { envName: '', disabled: true }, global: { mocks: i18nGlobalMocks } });
    await flushPromises();
    expect(mocks.images).not.toHaveBeenCalled();
  });

  it('切到生产目标后，迟到的旧环境响应不能追加未晋级镜像', async () => {
    let resolve!: (value: unknown) => void;
    mocks.images.mockImplementationOnce(
      () =>
        new Promise(done => {
          resolve = done;
        }),
    );
    const { default: imageSelect } = await vi.importActual<{ default: Component }>(
      '~/pages/application/components/image-select.vue',
    );
    const view = render(imageSelect, {
      props: { envName: 'dev', envType: 'development' },
      global: { mocks: i18nGlobalMocks },
    });
    await flushPromises();
    await view.rerender({ envName: 'prod', envType: 'production' });
    await flushPromises();
    await userEvent.click(screen.getByPlaceholderText('请选择'));
    expect(await screen.findByText('promoted')).toBeInTheDocument();
    resolve({ count: 1, results: [{ tag: 'unpromoted' }] });
    await flushPromises();
    expect(screen.queryByText('unpromoted')).not.toBeInTheDocument();
    expect(screen.getByText('生产类型环境仅支持部署已晋级的 Tag')).toBeInTheDocument();
  });
});
