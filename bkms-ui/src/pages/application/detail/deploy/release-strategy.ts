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

import { APP_DEPLOY_STATUS } from '~/common/enums/deploy';

import { type TargetTexts, formatOptionTarget } from './release-preview';

import type { BatchReleaseProgressOutputObj, LatestDeployStatus } from '~/@types/v1/deploy';
import type { BatchOutputObj, ReleaseStrategyOutputObj } from '~/@types/v1/release-strategies';

/**
 * 分批发布准入被拒的原因；空串表示允许分批发布。
 * 顺序即展示优先级（见 resolveCanaryBlockReason），文案由使用方按 key 取 i18n。
 */
export type CanaryBlockReason =
  | ''
  | 'buildFromSource'
  | 'checkingWorkloadKind'
  | 'deploymentWorkload'
  | 'federationEnv'
  | 'firstDeploy'
  | 'inplaceRestart'
  | 'lockedStrategyUnavailable'
  | 'notAppModelApp'
  | 'replicasChanged';

export interface CanaryEligibilityInput {
  /** 是否为应用模型应用（tRPC / TAF） */
  isAppModelApp: boolean;
  /** 本次是否走「从源码构建」部署（构建部署不支持分批） */
  isBuildFromSource: boolean;
  isFederationEnv: boolean;
  /** 目标环境 / 泳道是否还没有可复用的部署（首次部署没有存量实例可分批） */
  isFirstDeploy: boolean;
  /** 本次是否走「仅镜像（原地重启）」（实例更新接口不支持分批） */
  isInplaceRestart: boolean;
  /**
   * 未结束的分批发布锁定的策略已删除或已被修改。
   * 后端按遗留 Rollout 的 spec 字节级比对批次，此时任何分批提交都会被拒，只能走单批发布。
   */
  lockedStrategyUnavailable?: boolean;
  /** 主工作负载类型；空串表示未知（不因此禁用，由后端兜底校验） */
  mainWorkloadKind: string;
  /** 实例数是否已被改成与当前生效值不同（分批更新沿用现有实例数，不能同时扩缩容） */
  replicasChanged: boolean;
  /** 分批发布资格检查（主工作负载 / 首次部署）是否进行中 */
  workloadKindLoading: boolean;
}

/** 发布方式：一次更新全部实例 / 按策略分批更新（枚举与部署记录共用 ~/common/enums/deploy） */
export type { ReleaseMode } from '~/common/enums/deploy';

/**
 * 未结束的分批发布所锁定的发布策略。
 *
 * 分批发布进行中或回滚后尚未结束时，集群里的 Rollout 仍带着上一次的批次，
 * 后端只接受批次完全一致的再次分批部署（否则返回 ErrStrategyChangeNotAllowed），
 * 因此前端把策略选择提前锁死，避免用户提交后才看到后端拒绝。
 */
export interface LockedCanaryStrategy {
  /** 发起时分批发布下发的批次（快照） */
  batches: BatchOutputObj[];
  /** 上次分批发布是否已完成回滚（false 表示仍在进行中 / 回滚中） */
  rolledBack: boolean;
  /** 发起时的策略 ID（快照，策略后续可能已被删除） */
  strategyID: string;
  /** 发起时的策略名称（快照） */
  strategyName: string;
}

/**
 * 锁定的策略当前是否还能用于本次分批发布。
 * - usable：策略仍存在且批次未变，可直接沿用；
 * - deleted：策略已被删除（后端物理删除），提交会返回 NotFound；
 * - modified：策略仍在但批次与发起时不同，后端 spec 比对会返回 ErrStrategyChangeNotAllowed。
 */
export type LockedStrategyState = 'deleted' | 'modified' | 'usable';

/** 发布策略下拉选项 */
export interface ReleaseStrategyOption {
  /** 平台内置策略（不可编辑，仅可克隆） */
  isBuiltin: boolean;
  label: string;
  value: string;
}

/**
 * 策略下拉选项：空间自定义策略在前、平台内置策略在后（各自保持接口返回顺序）。
 * sort 在现代引擎中稳定，不会打乱同组内的创建时间序。
 */
export function buildStrategyOptions(
  strategies: ReleaseStrategyOutputObj[] | undefined,
  texts: TargetTexts,
): ReleaseStrategyOption[] {
  return (strategies ?? [])
    .map(item => ({
      isBuiltin: item.isBuiltin === true,
      value: item.id ?? '',
      label: formatStrategyOptionLabel(item.name ?? '', item.batches, texts),
    }))
    .sort((a, b) => Number(a.isBuiltin) - Number(b.isBuiltin));
}

/** 选项摘要拼装：策略名 + 批次序列，如「生产谨慎发布(1个,25%,50%,全量)」 */
export function formatStrategyOptionLabel(
  name: string,
  batches: BatchOutputObj[] | undefined,
  texts: TargetTexts,
): string {
  const summary = (batches ?? []).map(batch => formatOptionTarget(batch.target, texts)).join(',');
  return summary ? `${name}(${summary})` : name;
}

/**
 * 判断目标环境 / 泳道是否属于首次部署（分批发布的准入前置检查）。
 *
 * 三种情况都按首次部署处理：
 * - 记录为空（接口 data 为 null）：既没有部署记录也没有构建记录；
 * - hasDeployRecord 为 false：只有构建记录（构建失败 / 未走到部署），工作负载从未创建；
 * - status 为 uninstalled：已下线，工作负载已被删除，本次部署等同重新创建。
 *
 * latest 为 undefined 表示调用方没能拿到状态（接口不可用或请求失败），同样无法证明存在存量实例，
 * 由调用方决定是否按首次部署拦截。
 */
export function isFirstDeployFromLatestStatus(latest?: LatestDeployStatus | null): boolean {
  if (!latest) return true;
  if (latest.hasDeployRecord === false) return true;
  return latest.status === APP_DEPLOY_STATUS.UNINSTALLED;
}

/**
 * 批次配置是否一致。
 * 后端把 Rollout spec 序列化后做字节级比较，只有真正进入 spec 的字段（目标实例数 / 百分比、
 * 暂停方式、暂停时长）相同才视为同一批次，顺序不同同样算修改。
 */
export function isSameBatchConfig(left: BatchOutputObj[] | undefined, right: BatchOutputObj[] | undefined): boolean {
  const leftBatches = left ?? [];
  const rightBatches = right ?? [];
  if (leftBatches.length !== rightBatches.length) return false;
  return leftBatches.every((batch, index) => {
    const target = rightBatches[index];
    return (
      (batch.target ?? '') === (target.target ?? '') &&
      (batch.pauseMode ?? '') === (target.pauseMode ?? '') &&
      (batch.pauseSeconds ?? 0) === (target.pauseSeconds ?? 0)
    );
  });
}

/**
 * 分批发布准入规则（实例列表「全量更新」与「快速部署」两个入口共用的唯一事实源）。
 * 返回首个不满足项的原因 key；空串表示允许分批发布。
 * 主工作负载未知（无部署记录）时不拦截，交由后端兜底校验。
 */
export function resolveCanaryBlockReason(input: CanaryEligibilityInput): CanaryBlockReason {
  if (!input.isAppModelApp) return 'notAppModelApp';
  if (input.isFederationEnv) return 'federationEnv';
  // 资格检查完成前不允许选择分批发布，避免「先选后禁」留下已选策略透传给后端
  if (input.workloadKindLoading) return 'checkingWorkloadKind';
  // 锁定的策略已删除 / 被修改：批次必然与遗留 Rollout 不一致，分批提交一定会被后端拒绝，
  // 且锁定状态下没有其它策略可选，只能改用单批发布（单批会先清理遗留 Rollout）
  if (input.lockedStrategyUnavailable) return 'lockedStrategyUnavailable';
  // 首次部署没有存量实例可灰度，所有实例本来就是一次创建，分批没有意义
  if (input.isFirstDeploy) return 'firstDeploy';
  if (input.mainWorkloadKind === 'Deployment') return 'deploymentWorkload';
  if (input.isInplaceRestart) return 'inplaceRestart';
  if (input.isBuildFromSource) return 'buildFromSource';
  // 分批更新不能与修改实例数同时进行；改回当前生效实例数后即可再次选择分批，因此排在最后
  if (input.replicasChanged) return 'replicasChanged';
  return '';
}

/**
 * 从分批发布进度解析「未结束的分批发布」及其锁定的发布策略。
 *
 * - deploying：发布进行中（含回滚中），本次部署会终止它，仍只能沿用同一策略；
 * - rolled-back：回滚已完成，但集群中的 Rollout 会保留到下一次发布结束，同样只能沿用；
 * - deployed / failed 等其它状态：本轮发布已结束，策略可自由选择。
 *
 * 历史记录缺少策略快照（strategyID 为空）时返回 null：无法确定该沿用哪个策略，
 * 交给后端校验兜底，避免前端锁死一个空策略导致无法提交。
 */
export function resolveLockedCanaryStrategy(
  progress: BatchReleaseProgressOutputObj | null | undefined,
): LockedCanaryStrategy | null {
  const strategyID = progress?.strategyID?.trim() ?? '';
  if (!strategyID) return null;
  const status = progress?.status ?? '';
  if (status !== APP_DEPLOY_STATUS.DEPLOYING && status !== APP_DEPLOY_STATUS.ROLLED_BACK) return null;
  return {
    batches: progress?.batches ?? [],
    rolledBack: status === APP_DEPLOY_STATUS.ROLLED_BACK,
    strategyID,
    strategyName: progress?.strategyName?.trim() ?? '',
  };
}

/**
 * 判断未结束分批发布锁定的策略是否仍可复用。
 *
 * strategiesLoaded 为 false（列表还在加载或请求失败）时乐观返回 usable：
 * 此时无法证明策略已不可用，交给后端校验兜底，避免网络抖动把合法的分批入口也锁死。
 */
export function resolveLockedStrategyState(
  locked: LockedCanaryStrategy | null,
  strategies: ReleaseStrategyOutputObj[],
  strategiesLoaded: boolean,
): '' | LockedStrategyState {
  if (!locked) return '';
  if (!strategiesLoaded) return 'usable';
  const current = strategies.find(item => item.id === locked.strategyID);
  if (!current) return 'deleted';
  return isSameBatchConfig(locked.batches, current.batches) ? 'usable' : 'modified';
}
