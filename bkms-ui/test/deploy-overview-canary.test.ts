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
/** 单环境完整进度适配，以及部署总览和多环境列表的摘要展示与刷新。 */
import { effectScope, nextTick, ref } from 'vue';

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { APP_DEPLOY_STATUS } from '~/common/enums/deploy';
import {
  summaryToCanaryProgress,
  toCanaryProgress,
  useDeployOverview,
} from '~/pages/application/detail/deploy/overview/use-deploy-overview';

import type { AppDeployOverviewEnvObj } from '~/@types/v1/app';
import type { BatchReleaseProgressOutputObj } from '~/@types/v1/deploy';
import type { EnvOutput } from '~/@types/v1/env';

const mocks = vi.hoisted(() => ({ overview: vi.fn(), progress: vi.fn() }));
vi.mock('~/api/modules/v1', () => ({
  AppService: { getAppDeployOverview: mocks.overview },
  DeployService: { getBatchReleaseProgress: mocks.progress },
}));
vi.mock('~/stores/app-detail', () => ({
  useAppDetail: () => ({ appID: 'app-1', appType: 'trpc' }),
}));
vi.mock('vue-i18n', async () => ({
  ...(await vi.importActual<object>('vue-i18n')),
  useI18n: () => ({
    t: (key: string, values: (number | string)[] = []) =>
      key.replace(/\{(\d+)\}/g, (placeholder, index: string) => String(values[Number(index)] ?? placeholder)),
  }),
}));

function buildProgress(overrides: Partial<BatchReleaseProgressOutputObj> = {}): BatchReleaseProgressOutputObj {
  return {
    batchPhase: 'updating',
    batches: [
      { target: '1', pauseMode: 'permanent' },
      { target: '100%', pauseMode: 'none' },
    ],
    currentBatchIndex: 0,
    deployID: 'deploy-1',
    status: 'deploying',
    ...overrides,
  };
}

describe('toCanaryProgress', () => {
  it('分批发布进行中且已进入批次时，返回 1 起的当前批次与批次总数', () => {
    // currentBatchIndex=1（第 2 批）共 4 批 → 展示「第 2/4 批」
    expect(toCanaryProgress(buildProgress({ currentBatchIndex: 1, batches: Array.from({ length: 4 }) }))).toEqual({
      currentBatch: 2,
      totalBatches: 4,
    });
  });

  it('尚未进入批次（currentBatchIndex=null）时，仅标记进行中不带批次后缀', () => {
    // API 生成类型声明为 number|undefined，但后端实际会返回 null（领域类型 CanaryStateProgressInput 含 null）
    const nullBatchIndex = null as unknown as number;
    expect(toCanaryProgress(buildProgress({ currentBatchIndex: nullBatchIndex, batchPhase: 'pending' }))).toEqual({
      currentBatch: null,
      totalBatches: 2,
    });
  });

  it('回滚中（currentBatchIndex=-1 且 status=deploying）时，仅标记进行中', () => {
    expect(toCanaryProgress(buildProgress({ currentBatchIndex: -1 }))).toEqual({
      currentBatch: null,
      totalBatches: 2,
    });
  });

  it('进度已到终态时返回 null，即使总览行仍是部署中（如构建记录较新）', () => {
    expect(toCanaryProgress(buildProgress({ status: 'deployed' }))).toBeNull();
    expect(toCanaryProgress(buildProgress({ status: 'rolled-back' }))).toBeNull();
    expect(toCanaryProgress(buildProgress({ status: 'failed' }))).toBeNull();
  });

  it('无进度或批次缺失时返回 null', () => {
    expect(toCanaryProgress(null)).toBeNull();
    expect(toCanaryProgress(buildProgress({ batches: [] }))).toBeNull();
    expect(toCanaryProgress(buildProgress({ batches: undefined }))).toBeNull();
  });
});

describe('summaryToCanaryProgress', () => {
  it('将摘要批次转换为展示序号，单批仍显示 1/1', () => {
    expect(summaryToCanaryProgress({ currentBatchIndex: 1, totalBatches: 5 })).toEqual({
      currentBatch: 2,
      totalBatches: 5,
    });
    expect(summaryToCanaryProgress({ currentBatchIndex: 0, totalBatches: 1 })).toEqual({
      currentBatch: 1,
      totalBatches: 1,
    });
  });

  it.each([0, undefined])('总批次数为 %s 时仅标记灰度发布中', totalBatches => {
    expect(summaryToCanaryProgress({ currentBatchIndex: 1, totalBatches })).toEqual({
      currentBatch: null,
      totalBatches: 0,
    });
  });

  it.each([null, -1, undefined])('当前批次为 %s 时不显示批次数', currentBatchIndex => {
    expect(summaryToCanaryProgress(JSON.parse(JSON.stringify({ currentBatchIndex, totalBatches: 5 })))).toEqual({
      currentBatch: null,
      totalBatches: 5,
    });
  });

  it('无摘要时不标记分批发布', () => {
    expect(summaryToCanaryProgress(null)).toBeNull();
    expect(summaryToCanaryProgress(undefined)).toBeNull();
  });
});

function buildOverviewRow(overrides: Partial<AppDeployOverviewEnvObj> = {}): AppDeployOverviewEnvObj {
  return {
    envID: 'env-1',
    envName: 'stag',
    envDisplayName: '预发布',
    envType: 'staging',
    deployStatus: APP_DEPLOY_STATUS.DEPLOYING,
    batchRelease: { currentBatchIndex: 1, totalBatches: 5, batchPhase: 'updating' },
    ...overrides,
  };
}

describe('部署总览直接使用接口批次摘要', () => {
  let scope: ReturnType<typeof effectScope>;

  beforeEach(() => {
    mocks.overview.mockReset();
    mocks.progress.mockReset();
    scope = effectScope();
  });
  afterEach(() => scope.stop());

  function createOverview() {
    return scope.run(() => useDeployOverview(ref<EnvOutput[]>([])))!;
  }

  it('同次总览响应独立展示各环境进度，不额外查询逐环境进度', async () => {
    mocks.overview.mockResolvedValue([
      buildOverviewRow(),
      buildOverviewRow({ envID: 'env-2', envName: 'prod', batchRelease: undefined }),
    ]);
    const overview = createOverview();
    await overview.load('initial');
    const [canary, normal] = overview.rows.value;
    expect(overview.getRowStatusDisplay(canary)).toEqual({ icon: 'loading', text: '灰度发布中 · 第 2/5 批' });
    expect(overview.getRowStatusDisplay(normal).text).toBe('部署中');
    expect(mocks.overview).toHaveBeenCalledTimes(1);
    expect(mocks.progress).not.toHaveBeenCalled();
  });

  it('随总览刷新更新批次；摘要清空时清除旧进度并更新筛选项', async () => {
    mocks.overview.mockResolvedValueOnce([buildOverviewRow()]);
    const overview = createOverview();
    await overview.load('initial');
    await nextTick();
    expect(overview.filterOptions.value.deployStatus.some(option => option.value === '灰度发布中')).toBe(true);

    mocks.overview.mockResolvedValueOnce([
      buildOverviewRow({ batchRelease: { currentBatchIndex: 2, totalBatches: 5 } }),
    ]);
    await overview.load('automatic');
    expect(overview.getRowStatusDisplay(overview.rows.value[0]).text).toBe('灰度发布中 · 第 3/5 批');

    mocks.overview.mockResolvedValueOnce(JSON.parse(JSON.stringify([{ ...buildOverviewRow(), batchRelease: null }])));
    await overview.load('automatic');
    await nextTick();
    expect(overview.rows.value[0].canaryProgress).toBeNull();
    expect(overview.getRowStatusDisplay(overview.rows.value[0]).text).toBe('部署中');
    expect(overview.filterOptions.value.deployStatus.some(option => option.value === '灰度发布中')).toBe(false);
    expect(mocks.progress).not.toHaveBeenCalled();
  });

  it('较新的构建状态与分批摘要并存时展示灰度进度并保持快速刷新', async () => {
    mocks.overview.mockResolvedValueOnce([buildOverviewRow({ deployStatus: 'running' })]);
    const overview = createOverview();
    await overview.load('initial');
    expect(overview.getRowStatusDisplay(overview.rows.value[0]).text).toBe('灰度发布中 · 第 2/5 批');
    expect(overview.pollingIntervalMs.value).toBe(5000);

    mocks.overview.mockResolvedValueOnce([buildOverviewRow({ deployStatus: 'running', batchRelease: undefined })]);
    await overview.load('automatic');
    expect(overview.getRowStatusDisplay(overview.rows.value[0])).toEqual(overview.getStatusInfo('running'));
    expect(overview.pollingIntervalMs.value).toBe(60000);
  });

  it('部署中卡片包含灰度与普通部署，摘要清空后移出灰度环境', async () => {
    const normalDeploy = buildOverviewRow({ envID: 'env-2', envName: 'prod', batchRelease: undefined });
    const buildOnly = buildOverviewRow({
      envID: 'env-3',
      envName: 'dev',
      deployStatus: 'running',
      batchRelease: undefined,
    });
    mocks.overview.mockResolvedValueOnce([buildOverviewRow({ deployStatus: 'running' }), normalDeploy, buildOnly]);
    const overview = createOverview();
    await overview.load('initial');
    expect(overview.stats.value.find(stat => stat.key === 'deploying')?.value).toBe(2);

    overview.handleStatClick('deploying');
    expect(overview.visibleRows.value.map(row => row.name).sort()).toEqual(['prod', 'stag']);

    mocks.overview.mockResolvedValueOnce([
      { ...buildOverviewRow({ deployStatus: 'running' }), batchRelease: null },
      normalDeploy,
      buildOnly,
    ]);
    await overview.load('automatic');
    expect(overview.stats.value.find(stat => stat.key === 'deploying')?.value).toBe(1);
    expect(overview.visibleRows.value.map(row => row.name)).toEqual(['prod']);
  });

  it.each([0, undefined])('总批次数为 %s 时不渲染 N/0 文案', async totalBatches => {
    mocks.overview.mockResolvedValue([buildOverviewRow({ batchRelease: { currentBatchIndex: 1, totalBatches } })]);
    const overview = createOverview();
    await overview.load('initial');
    expect(overview.getRowStatusDisplay(overview.rows.value[0])).toEqual({ icon: 'loading', text: '灰度发布中' });
  });
});
