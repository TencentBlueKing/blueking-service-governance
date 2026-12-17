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

import { APP_DEPLOY_STATUS } from '~/common/enums/deploy';

import type { LatestDeployStatus } from '~/@types/v1/deploy';
import type { EnvOutput } from '~/@types/v1/env';

/**
 * 首次构建尚无部署记录时，查询实例会返回 NOT_FOUND。
 * 重新构建时旧实例可能仍在运行，因此构建阶段仅在明确无部署记录时跳过查询。
 */
export function resolveInstanceListHasDeployRecord(latest: LatestDeployStatus | null | undefined): boolean | undefined {
  if (!latest) return undefined;
  if (latest.stage === 'build') return latest.hasDeployRecord !== false;
  return latest.hasDeployRecord;
}

/**
 * 是否还需要继续轮询 latest-status。
 *
 * 已卸载（uninstalled）的环境没有任何可推进的部署状态：继续每 5s 请求只会空转，
 * 还会让实例页的分批发布补查反复闪出骨架屏、并把历史 canary 记录误当成进行中的横幅。
 * 构建阶段（build）仍要轮询，此时后端可能还没聚合出部署状态。
 * 未拿到状态（null）时保持原有行为，避免首次加载就丢掉轮询。
 */
export function shouldContinueDeployStatusPolling(latest: LatestDeployStatus | null | undefined): boolean {
  if (!latest) return true;
  if (latest.stage === 'build') return true;
  return latest.status !== APP_DEPLOY_STATUS.UNINSTALLED;
}

/**
 * 环境选择器 refresh 后会重抛当前环境；环境未变化时应保留最新部署状态与实例快照，
 * 避免构建中把状态置空导致实例列表被清空，只能等下一轮轮询才恢复。
 * 注意：prevEnvName 必须在更新部署 Store 的当前环境之前读取，否则恒判为「未变化」。
 */
export function shouldResetDeployStatusOnEnvChange(
  env: EnvOutput | undefined,
  prevEnvName: string | undefined,
): boolean {
  return !env?.name || env.name !== prevEnvName;
}
