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
 * 场景级测试：自动扩缩容下部署不提交副本数。
 * 镜像来源 V = 3：快速部署、实例页直接部署、仅配置更新沿用当前镜像。
 * 覆盖快速部署和实例页部署的开启 / 关闭 / 无配置 / 请求失败、镜像和源码请求、
 * 零副本、加载完成前不提交、切换环境、分批策略、生效副本数随后变化，以及仅配置和原地重启回归。
 * GPA 轮询、发布策略逻辑及 bkui Form/Input 真实运行；API 与镜像/代码选择器、构建日志打桩。
 */
import { defineComponent, onMounted, ref } from 'vue';

import userEvent from '@testing-library/user-event';
import { fireEvent, render, screen, waitFor } from '@testing-library/vue';
import { flushPromises } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import FullUpdate from '~/pages/application/detail/deploy/instance-list/full-update.vue';
import QuicklyDeployForm from '~/pages/application/detail/deploy/quickly-deploy-form.vue';
import { useTrpcDeployStore } from '~/stores/trpc-deploy';

import { i18nGlobalMocks, I18nTStub } from '../helpers/mock-i18n';
import { installVxeShims } from '../helpers/mock-table';

/* eslint-disable vue/one-component-per-file */

const mocks = vi.hoisted(() => ({
  sourceType: 'codeRepository',
  gpa: vi.fn(),
  create: vi.fn(),
  build: vi.fn(),
  updateInstances: vi.fn(),
  message: vi.fn(),
  precheck: vi.fn(),
  cancelDeploy: vi.fn(),
}));

vi.mock('vue-i18n', async () => (await import('../helpers/mock-i18n')).i18nMockFactory());
vi.mock('bkui-vue', async importOriginal => ({
  ...(await importOriginal<object>()),
  Message: mocks.message,
}));
vi.mock('~/api/modules/v1', () => ({
  GpaService: { getAppEnvGPAConfig: mocks.gpa },
  InstanceService: { updateAppInstances: mocks.updateInstances },
}));
vi.mock('~/api/modules/v1/release-strategies', () => ({
  ReleaseStrategiesService: {
    listReleaseStrategies: vi
      .fn()
      .mockResolvedValue([{ id: 'strategy-1', name: '灰度策略', batches: [{ target: '100%', pauseMode: 'none' }] }]),
  },
}));
vi.mock('~/pages/application/detail/deploy/use-deploy', () => ({
  useDeployAPIs: () => ({
    createDeployDirectly: mocks.create,
    buildAndCreateDeploy: mocks.build,
    listDeployRecords: vi
      .fn()
      .mockResolvedValue({ results: [{ imageTag: 'repo:old-tag', workloadKind: 'GameDeployment' }] }),
    listLatestDeployRecords: vi.fn().mockResolvedValue({ hasDeployRecord: true, status: 'deployed' }),
  }),
}));
vi.mock('~/pages/application/detail/deploy/use-deploy-precheck', () => ({
  useDeployPrecheck: () => ({
    precheck: mocks.precheck,
    cancelDeploy: mocks.cancelDeploy,
    federationMismatches: ref([]),
    isShowPrecheckDialog: ref(false),
    missingRequiredClusterAddons: ref([]),
    precheckEnvName: ref('stag'),
    undefinedVars: ref([]),
    unsupportedComponents: ref([]),
  }),
}));
vi.mock('~/composables/use-app-visible-envs', () => ({
  useAppVisibleEnvs: () => ({
    checkDeployEnv: () => true,
    getEnvDeployDisabledReason: () => '',
  }),
}));
// 本文件只验证副本数提交逻辑，不验证权限；mock 掉角色权限避免依赖 Pinia 与 fail-closed 置灰
vi.mock('~/composables/use-space-role-permission', () => ({
  useSpaceRolePermission: () => ({ getPermission: () => ({ allowed: true, message: '' }) }),
}));
vi.mock('~/composables/use-leave-confirm', () => ({
  default: () => ({
    confirmBox: vi.fn().mockResolvedValue(true),
    forceCleanDirtyTag: (callback?: () => void) => callback?.(),
    withPausedWatch: (callback: () => void) => callback(),
  }),
}));
vi.mock('~/composables/use-app-repo-ref-select', async () => {
  const { ref: createRef } = await import('vue');
  return {
    useAppRepoRefSelect: () => ({
      workspaceId: createRef('ws-1'),
      repoAlias: createRef('repo-1'),
      branchSelectRef: createRef(),
      prepareBranchAfterMount: vi.fn(),
    }),
  };
});
vi.mock('~/composables/use-recommend-tag', () => ({
  useRecommendTag: () => ({ getDefaultBranch: () => 'main', fetchRecommendTag: vi.fn() }),
}));
vi.mock('~/stores/app-detail', () => ({
  useAppDetail: () => ({
    appID: 'app-a',
    appType: 'trpc',
    appDetail: { buildConfig: { sourceType: mocks.sourceType } },
  }),
}));
vi.mock('~/stores/space', () => ({ useSpaceStore: () => ({ currentSpace: 'ws-1' }) }));
vi.mock('~/stores/trpc-deploy', async () => {
  const { reactive } = await import('vue');
  const store = reactive({ curEnvItem: { name: 'stag', type: 'staging' } });
  return { useTrpcDeployStore: () => store };
});
vi.mock('~/pages/application/components/image-select.vue', () => ({
  default: {
    props: { value: String },
    emits: ['update:value'],
    template: '<input aria-label="镜像 Tag" :value="value" @input="$emit(\'update:value\', $event.target.value)" />',
  },
}));
vi.mock('~/components/code-revision/code-revision-field.vue', () => ({
  default: { template: '<div />' },
}));
vi.mock('~/pages/application/detail/components/view-build-log/build-log-panel.vue', () => ({
  default: { template: '<div>构建日志</div>' },
}));

const QuickHarness = defineComponent({
  components: { QuicklyDeployForm },
  props: {
    active: { type: Boolean, default: true },
    envName: { type: String, default: 'stag' },
    effectiveReplicas: { type: Number, default: 4 },
    precheckBeforeSubmit: { type: Boolean, default: false },
  },
  setup(props) {
    const form = ref<InstanceType<typeof QuicklyDeployForm>>();
    const result = ref('');
    onMounted(() => form.value?.reset(props.effectiveReplicas));
    async function submit() {
      const response = await form.value?.submit({ name: props.envName });
      result.value = response?.ok ? '提交成功' : '未提交';
    }
    return { form, result, submit };
  },
  template: `
    <QuicklyDeployForm ref="form" :active="active" :env-name="envName" :effective-replicas="effectiveReplicas"
      :precheck-before-submit="precheckBeforeSubmit" use-provided-env />
    <button type="button" @click="submit">提交部署</button>
    <output>{{ result }}</output>
  `,
});

const FullHarness = defineComponent({
  components: { FullUpdate },
  props: { effectiveReplicas: { type: Number, default: 4 } },
  setup() {
    return { isShow: ref(false) };
  },
  template: `<div>
    <button type="button" @click="isShow = true">打开部署</button>
    <FullUpdate v-model:is-show="isShow" :effective-replicas="effectiveReplicas" />
  </div>`,
});

type Entry = '实例页部署' | '快速部署';
const GPA_ENABLED = { enabled: true, minReplicas: 2, maxReplicas: 8 };
const global = {
  mocks: i18nGlobalMocks,
  components: { 'i18n-t': I18nTStub },
  directives: { 'bk-tooltips': {} },
  stubs: { EnvVarPrecheckDialog: true },
};

async function clickSubmit(entry: Entry) {
  await userEvent.click(screen.getByRole('button', { name: entry === '快速部署' ? '提交部署' : '部署' }));
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>(done => {
    resolve = done;
  });
  return { promise, resolve };
}

async function fillImageTag(tag = 'new-tag') {
  await fireEvent.update(await screen.findByRole('textbox', { name: '镜像 Tag' }), tag);
}

async function mountForm(entry: Entry, replicas = 4) {
  if (entry === '快速部署') {
    return render(QuickHarness, { props: { effectiveReplicas: replicas }, global });
  }
  const view = render(FullHarness, { props: { effectiveReplicas: replicas }, global });
  await userEvent.click(screen.getByRole('button', { name: '打开部署' }));
  await screen.findByRole('radio', { name: '镜像+配置' });
  return view;
}

function replicasField() {
  return screen.getByText('实例数', { exact: true }).closest('.bk-form-item')!;
}

// 发布策略 Select 的弹层需要文档类型、元素尺寸与滚动垫片。
installVxeShims();
Element.prototype.scrollIntoView = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  mocks.sourceType = 'codeRepository';
  mocks.gpa.mockReset().mockResolvedValue({ enabled: false });
  mocks.create.mockResolvedValue({});
  mocks.build.mockResolvedValue({ buildID: 'build-1', status: 'running' });
  mocks.updateInstances.mockResolvedValue({});
  mocks.precheck.mockReset().mockResolvedValue(true);
  useTrpcDeployStore().curEnvItem = { name: 'stag', type: 'staging' };
});

describe.each<Entry>(['快速部署', '实例页部署'])('%s：自动扩缩容副本数', entry => {
  it('当用户部署开启自动扩缩容的镜像仓库应用时，应只允许直接部署且不提交副本数', async () => {
    mocks.sourceType = 'imageRegistry';
    mocks.gpa.mockResolvedValue(GPA_ENABLED);
    await mountForm(entry);
    expect(await screen.findByText('2 ～ 8')).toBeVisible();
    expect(screen.getByRole('button', { name: '从源码构建' })).toBeDisabled();
    expect(replicasField().querySelector('input')).toBeNull();
    expect(screen.getByText('自动扩缩容', { exact: true })).toBeVisible();
    expect(
      screen.getByText('当前环境已开启自动扩缩容，部署时不能修改实例数。如需调整，请在「扩缩容」中修改。'),
    ).toBeVisible();
    expect(replicasField()).not.toHaveClass('is-required');
    await fillImageTag();
    await clickSubmit(entry);
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith({ appID: 'app-a', envName: 'stag', imageTag: 'new-tag' }),
    );
    expect(mocks.build).not.toHaveBeenCalled();
    expect(mocks.create.mock.calls[0][0]).not.toHaveProperty('replicas');
  });

  it.each(['关闭', '404', '失败'])('%s时沿用数字输入和副本数传参', async state => {
    if (state === '404') mocks.gpa.mockRejectedValue({ status: 404 });
    if (state === '失败') mocks.gpa.mockRejectedValue({ status: 500 });
    await mountForm(entry);
    await waitFor(() => expect(mocks.gpa).toHaveBeenCalled());
    const input = await screen.findByRole('spinbutton');
    await waitFor(() => expect(input).toBeEnabled());
    await fireEvent.update(input, '6');
    await fillImageTag();
    await clickSubmit(entry);
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith({ appID: 'app-a', envName: 'stag', imageTag: 'new-tag', replicas: 6 }),
    );
    expect(screen.queryByText('自动扩缩容', { exact: true })).toBeNull();
  });

  it('开启时当前副本数为零或未填写，仍能提交', async () => {
    mocks.gpa.mockResolvedValue(GPA_ENABLED);
    await mountForm(entry, 0);
    await screen.findByText('2 ～ 8');
    expect(screen.queryByText('实例删除后副本数已变为 0，请填写期望实例数后重新部署')).toBeNull();
    await fillImageTag();
    await clickSubmit(entry);
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect(mocks.create.mock.calls[0][0]).not.toHaveProperty('replicas');
  });

  it('源码构建部署同样不提交 replicas', async () => {
    mocks.gpa.mockResolvedValue(GPA_ENABLED);
    await mountForm(entry);
    await screen.findByText('2 ～ 8');
    await userEvent.click(screen.getByRole('button', { name: '从源码构建' }));
    const tagInput = screen.getByText('镜像 Tag', { exact: true }).closest('.bk-form-item')!.querySelector('input')!;
    await fireEvent.update(tagInput, 'build-tag');
    await clickSubmit(entry);
    await waitFor(() => expect(mocks.build).toHaveBeenCalledTimes(1));
    expect(mocks.build.mock.calls[0][0]).toMatchObject({ appID: 'app-a', envName: 'stag', imageTag: 'build-tag' });
    expect(mocks.build.mock.calls[0][0]).not.toHaveProperty('replicas');
  });

  it('配置加载完成前不提交，完成后按开启结果省略 replicas', async () => {
    const pending = deferred<typeof GPA_ENABLED>();
    mocks.gpa.mockReturnValue(pending.promise);
    await mountForm(entry);
    await fillImageTag();
    await clickSubmit(entry);
    await flushPromises();
    expect(mocks.create).not.toHaveBeenCalled();
    expect(mocks.gpa).toHaveBeenCalledTimes(1);
    pending.resolve(GPA_ENABLED);
    await screen.findByText('2 ～ 8');
    if (entry === '实例页部署') {
      await waitFor(() => expect(screen.getByRole('button', { name: '部署' })).toBeEnabled());
    }
    await clickSubmit(entry);
    await waitFor(() => expect(mocks.create).toHaveBeenCalledTimes(1));
    expect(mocks.create.mock.calls[0][0]).not.toHaveProperty('replicas');
  });

  it('切换环境后旧环境的延迟响应不会改变新环境副本数和部署目标', async () => {
    const oldEnv = deferred<typeof GPA_ENABLED>();
    mocks.gpa.mockImplementation(({ envName }: { envName: string }) =>
      envName === 'stag' ? oldEnv.promise : Promise.resolve({ enabled: false }),
    );
    const view = await mountForm(entry);
    if (entry === '快速部署') await view.rerender({ envName: 'prod' });
    else useTrpcDeployStore().curEnvItem = { name: 'prod', type: 'production' };
    await waitFor(() =>
      expect(mocks.gpa).toHaveBeenCalledWith(expect.objectContaining({ envName: 'prod' }), expect.anything()),
    );
    oldEnv.resolve(GPA_ENABLED);
    const input = await screen.findByRole('spinbutton');
    await fireEvent.update(input, '5');
    await fillImageTag();
    await clickSubmit(entry);
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith({ appID: 'app-a', envName: 'prod', imageTag: 'new-tag', replicas: 5 }),
    );
    expect(screen.queryByText('自动扩缩容', { exact: true })).toBeNull();
  });

  it('自动扩缩容下仍可选择分批策略，提交策略但不提交 replicas', async () => {
    mocks.gpa.mockResolvedValue(GPA_ENABLED);
    await mountForm(entry);
    await screen.findByText('2 ～ 8');
    await fillImageTag();
    const canary = screen.getByRole('radio', { name: /^分批发布/ });
    await waitFor(() => expect(canary).toBeEnabled());
    await userEvent.click(canary);
    const strategy = screen
      .getByText('发布策略', { exact: true })
      .closest('.bk-form-item')!
      .querySelector('.bk-select')!;
    await userEvent.click(strategy);
    await userEvent.click(await screen.findByText(/^灰度策略/));
    await clickSubmit(entry);
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith({
        appID: 'app-a',
        envName: 'stag',
        imageTag: 'new-tag',
        releaseStrategyID: 'strategy-1',
      }),
    );
    expect(mocks.create.mock.calls[0][0]).not.toHaveProperty('replicas');
  });

  it('生效副本数在打开后变化时仍可选择分批策略，预览按新值换算且请求不含 replicas', async () => {
    mocks.gpa.mockResolvedValue(GPA_ENABLED);
    const view = await mountForm(entry, 4);
    await screen.findByText('2 ～ 8');
    await view.rerender({ effectiveReplicas: 5 });
    await fillImageTag();
    const canary = screen.getByRole('radio', { name: /^分批发布/ });
    await waitFor(() => expect(canary).toBeEnabled());
    await userEvent.click(canary);
    const strategy = screen
      .getByText('发布策略', { exact: true })
      .closest('.bk-form-item')!
      .querySelector('.bk-select')!;
    await userEvent.click(strategy);
    await userEvent.click(await screen.findByText(/^灰度策略/));
    expect(screen.getByText('按所选环境的 5 个实例换算')).toBeVisible();
    await clickSubmit(entry);
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith({
        appID: 'app-a',
        envName: 'stag',
        imageTag: 'new-tag',
        releaseStrategyID: 'strategy-1',
      }),
    );
    expect(mocks.create.mock.calls[0][0]).not.toHaveProperty('replicas');
  });
});

describe('实例页部署：自动扩缩容其他更新方式', () => {
  it('当用户仅更新配置时，应保留当前镜像并省略副本数', async () => {
    mocks.gpa.mockResolvedValue(GPA_ENABLED);
    await mountForm('实例页部署');
    await screen.findByText('2 ～ 8');
    await userEvent.click(screen.getByRole('radio', { name: '仅配置' }));
    await clickSubmit('实例页部署');
    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith({
        appID: 'app-a',
        envName: 'stag',
        imageTag: 'old-tag',
        configOnly: true,
      }),
    );
    expect(mocks.create.mock.calls[0][0]).not.toHaveProperty('replicas');
  });

  it('原地重启继续调用实例接口且不展示副本字段', async () => {
    mocks.gpa.mockResolvedValue(GPA_ENABLED);
    await mountForm('实例页部署');
    await screen.findByText('2 ～ 8');
    await userEvent.click(screen.getByRole('radio', { name: '仅镜像（原地重启）' }));
    expect(screen.queryByText('实例数', { exact: true })).toBeNull();
    await fillImageTag();
    await clickSubmit('实例页部署');
    await waitFor(() =>
      expect(mocks.updateInstances).toHaveBeenCalledWith({
        appID: 'app-a',
        envName: 'stag',
        imageTag: 'new-tag',
        updateStrategy: 'InplaceUpdate',
        instanceIDs: [],
      }),
    );
    expect(mocks.create).not.toHaveBeenCalled();
  });
});

it('隐藏的快速部署表单不加载 GPA，激活后才读取当前环境', async () => {
  const view = render(QuickHarness, { props: { active: false }, global });
  await screen.findByRole('button', { name: '提交部署' });
  expect(mocks.gpa).not.toHaveBeenCalled();
  await view.rerender({ active: true });
  await waitFor(() => expect(mocks.gpa).toHaveBeenCalledWith({ appID: 'app-a', envName: 'stag' }, expect.anything()));
});
