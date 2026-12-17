/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *  http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under the License is
 * distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) that applies to the current version
 * of the project delivered to anyone in the future.
 */

import { describe, expect, it } from 'vitest';
import {
  resolveInstanceListHasDeployRecord,
  shouldContinueDeployStatusPolling,
  shouldResetDeployStatusOnEnvChange,
} from '~/pages/application/detail/deploy/deploy-status-rules';

import type { LatestDeployStatus } from '~/@types/v1/deploy';
import type { EnvOutput } from '~/@types/v1/env';

describe('resolveInstanceListHasDeployRecord', () => {
  it.each(['running', 'failed'])('首次构建（%s）且无部署记录时不查询实例', status => {
    const buildWithoutRecord: LatestDeployStatus = { stage: 'build', status, hasDeployRecord: false };
    expect(resolveInstanceListHasDeployRecord(buildWithoutRecord)).toBe(false);
  });

  it('build 阶段缺少 hasDeployRecord 字段时保留实例查询', () => {
    const buildRecordMissingField: LatestDeployStatus = { stage: 'build', status: 'running' };
    expect(resolveInstanceListHasDeployRecord(buildRecordMissingField)).toBe(true);
  });

  it('重新构建时有部署记录，继续查询已有实例', () => {
    const buildWithRecord: LatestDeployStatus = { stage: 'build', status: 'running', hasDeployRecord: true };
    expect(resolveInstanceListHasDeployRecord(buildWithRecord)).toBe(true);
  });

  it('deploy 阶段透传 hasDeployRecord=false（移除部署后仍展示未部署空态，不回归）', () => {
    const uninstalled: LatestDeployStatus = {
      stage: 'deploy',
      status: 'uninstalled',
      hasDeployRecord: false,
    };
    expect(resolveInstanceListHasDeployRecord(uninstalled)).toBe(false);
  });

  it('deploy 阶段透传 hasDeployRecord=true（正常部署后实例列表正常查询，不回归）', () => {
    const deployed: LatestDeployStatus = { stage: 'deploy', status: 'success', hasDeployRecord: true };
    expect(resolveInstanceListHasDeployRecord(deployed)).toBe(true);
  });

  it('stage 缺失时按部署阶段语义透传 hasDeployRecord', () => {
    const noStage: LatestDeployStatus = { status: 'success', hasDeployRecord: false };
    expect(resolveInstanceListHasDeployRecord(noStage)).toBe(false);
  });

  it('latest 状态尚未拉到（null/undefined）时不判定为有部署记录', () => {
    expect(resolveInstanceListHasDeployRecord(null)).toBe(undefined);
    expect(resolveInstanceListHasDeployRecord(undefined)).toBe(undefined);
  });
});

describe('shouldContinueDeployStatusPolling', () => {
  it('首次构建尚无部署记录时继续轮询部署状态', () => {
    expect(shouldContinueDeployStatusPolling({ stage: 'build', status: 'running', hasDeployRecord: false })).toBe(true);
  });

  it('已卸载（移除部署完成）后停止轮询，避免空态页空转 latest-status 与分批发布补查', () => {
    expect(
      shouldContinueDeployStatusPolling({
        hasDeployRecord: true,
        stage: 'deploy',
        status: 'uninstalled',
      }),
    ).toBe(false);
  });

  it('卸载中仍需轮询，等待后端推进到 uninstalled', () => {
    expect(shouldContinueDeployStatusPolling({ stage: 'deploy', status: 'uninstalling' })).toBe(true);
  });

  it('构建阶段即使状态为 uninstalled 也继续轮询（构建状态仍需跟踪）', () => {
    expect(shouldContinueDeployStatusPolling({ stage: 'build', status: 'uninstalled' })).toBe(true);
  });

  it('部署中 / 已部署等常规状态继续轮询', () => {
    expect(shouldContinueDeployStatusPolling({ stage: 'deploy', status: 'deploying' })).toBe(true);
    expect(shouldContinueDeployStatusPolling({ stage: 'deploy', status: 'deployed' })).toBe(true);
  });

  it('状态尚未拉到（null/undefined）时保持轮询，首次加载不能被跳过', () => {
    expect(shouldContinueDeployStatusPolling(null)).toBe(true);
    expect(shouldContinueDeployStatusPolling(undefined)).toBe(true);
  });
});

describe('shouldResetDeployStatusOnEnvChange', () => {
  const env = (name: string): EnvOutput => ({ name });

  it('环境选择器 refresh 重抛当前环境（名称未变）时不重置部署状态', () => {
    expect(shouldResetDeployStatusOnEnvChange(env('schnee'), 'schnee')).toBe(false);
  });

  it('切换到不同环境时重置部署状态（不回归）', () => {
    expect(shouldResetDeployStatusOnEnvChange(env('prod'), 'schnee')).toBe(true);
  });

  it('当前环境为空时（首次选择环境）允许重置', () => {
    expect(shouldResetDeployStatusOnEnvChange(env('schnee'), undefined)).toBe(true);
    expect(shouldResetDeployStatusOnEnvChange(env('schnee'), '')).toBe(true);
  });

  it('清空环境选择（env 缺失或 name 为空）时允许重置', () => {
    expect(shouldResetDeployStatusOnEnvChange(undefined, 'schnee')).toBe(true);
    expect(shouldResetDeployStatusOnEnvChange(env(''), 'schnee')).toBe(true);
  });
});
