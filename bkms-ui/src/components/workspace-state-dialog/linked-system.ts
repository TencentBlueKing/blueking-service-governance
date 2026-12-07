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

import type {
  LinkedSystemResBlockOutputObj,
  LinkedSystemResOutputObj,
  WorkspaceRefOutputObj,
} from '~/@types/v1/workspace';

export const LINKED_SYSTEMS = ['bkci', 'bkmonitor', 'bcs'] as const;
export type LinkedSystem = (typeof LINKED_SYSTEMS)[number];

export const LINKED_SYSTEM_FAIL_REASONS = ['notFound', 'permission', 'unavailable', 'unknown'] as const;
export type LinkedSystemFailReason = (typeof LINKED_SYSTEM_FAIL_REASONS)[number];

/** 接口用 null 表示可启停；生成类型是可选字段，这里显式兼容 null。 */
export type LinkedSystemResource = Omit<LinkedSystemResOutputObj, 'blocked' | 'system'> & {
  blocked?: LinkedSystemResBlockOutputObj | null;
  system: LinkedSystem;
};

export interface LinkedSystemResultItem {
  detail?: string;
  id?: string;
  name?: string;
  reason?: LinkedSystemFailReason;
  requestID?: string;
  success?: boolean;
  system: LinkedSystem;
}

export interface LinkedSystemRowView extends LinkedSystemResource {
  checked: boolean;
  cleanupWarning: boolean;
  hint: string;
  isBlocked: boolean;
  selectable: boolean;
}

export type TranslateFn = (key: string, values?: unknown[]) => string;

export const SYSTEM_LINK: Record<LinkedSystem, string> = {
  bkci: 'devops',
  bcs: 'bcs',
  bkmonitor: 'monitor',
};

/** 按 blocked 对象计算行的可勾选、占用提示与清理告警。 */
export function buildLinkedSystemRows(
  resources: LinkedSystemResource[],
  options: {
    isDisable: boolean;
    selected: LinkedSystem[];
    t: TranslateFn;
    unknownStateHint: string;
  },
): LinkedSystemRowView[] {
  const { isDisable, selected, t, unknownStateHint } = options;
  const selectedSet = new Set(selected);
  return listLinkedSystemResourcesForDisplay(resources, isDisable).map(item => {
    const unsupported = item.system === 'bcs' || item.blocked?.reason === 'unsupported';
    const actionable = isDisable ? item.state === 'Ready' : item.state !== 'Ready';
    // inUse 只拦停用；启用时仍会一并启用。
    const isBlocked = isDisable && actionable && !unsupported && !!item.blocked;
    const selectable = actionable && !unsupported && !isBlocked;
    const checked = selectedSet.has(item.system);
    return {
      ...item,
      isBlocked,
      selectable,
      checked,
      hint: getLinkedSystemRowHint(item, {
        unsupported,
        isBlocked,
        selectable,
        isDisable,
        t,
        unknownStateHint,
      }),
      cleanupWarning: item.system === 'bkci' && isDisable && selectable && checked,
    };
  });
}

/** 停用时默认勾选「随空间创建」且当前可勾选的资源。 */
export function getDefaultSelectedLinkedSystems(rows: LinkedSystemRowView[], isDisable: boolean): LinkedSystem[] {
  return isDisable ? rows.filter(row => row.selectable && row.origin === 'created').map(row => row.system) : [];
}

export function getFailReasonTexts(t: TranslateFn): Record<LinkedSystemFailReason, string> {
  return {
    notFound: t('项目在对应平台已不存在'),
    permission: t('没有该项目的管理权限，请联系项目管理员'),
    unavailable: t('平台暂时无法响应，请稍后重试'),
    unknown: t('平台返回错误，请到对应平台查看'),
  };
}

export function getInUseHint(usedByWorkspaces: undefined | WorkspaceRefOutputObj[], t: TranslateFn): string {
  const workspaces = (usedByWorkspaces || [])
    .map(workspace => t('空间「{0}」（{1}）', [workspace.displayName || workspace.id || '--', workspace.id || '--']))
    .join('、');
  return t('{0}还在使用这个项目，不能随本空间停用', [workspaces]);
}

export function getLinkedSystemRowHint(
  item: LinkedSystemResource,
  options: {
    isBlocked: boolean;
    isDisable: boolean;
    selectable: boolean;
    t: TranslateFn;
    unknownStateHint: string;
    unsupported: boolean;
  },
): string {
  const { isBlocked, isDisable, selectable, t, unknownStateHint, unsupported } = options;
  if (unsupported) return t('不支持停用，空间停用后保持原状');
  if (isDisable && item.blocked?.reason === 'inUse') return getInUseHint(item.blocked.usedByWorkspaces, t);
  // 未知 blocked.reason 时回退展示原始原因（与现网一致；后续可换成通用文案）
  if (isBlocked) return item.blocked?.reason || '';
  if (item.state === 'Unknown') return unknownStateHint;
  if (selectable && isDisable && item.origin === 'bound') {
    return t('新建空间前已存在，停用后其他使用它的团队也会受影响');
  }
  return '';
}

export function getSystemLabels(t: TranslateFn): Record<LinkedSystem, string> {
  return {
    bkci: t('蓝盾'),
    bcs: t('容器项目'),
    bkmonitor: t('监控'),
  };
}

/**
 * 已停用空间是否仍有可补停的关联资源。
 * bcs / unsupported / inUse（blocked 非空）不能补停；列表阶段不判断平台管理权限。
 */
export function hasStoppableLinkedSystemResource(
  resources: Array<Pick<LinkedSystemResOutputObj, 'blocked' | 'state' | 'system'>> | null | undefined,
): boolean {
  return (
    resources?.some(resource => resource.system !== 'bcs' && resource.state === 'Ready' && !resource.blocked) ?? false
  );
}

export function isLinkedSystem(system?: string): system is LinkedSystem {
  return (LINKED_SYSTEMS as readonly string[]).includes(system || '');
}

export function isLinkedSystemFailReason(reason?: string): reason is LinkedSystemFailReason {
  return (LINKED_SYSTEM_FAIL_REASONS as readonly string[]).includes(reason || '');
}

/**
 * 停用模式展示全部资源；启用模式展示待启用且平台支持启停的资源。
 * Unknown / inUse 在启用时也要纳入；unsupported 排除。
 */
export function listLinkedSystemResourcesForDisplay(
  resources: LinkedSystemResource[],
  isDisable: boolean,
): LinkedSystemResource[] {
  const list = isDisable
    ? resources
    : resources.filter(item => item.state !== 'Ready' && item.blocked?.reason !== 'unsupported');
  // 接口已按蓝盾、监控、容器排序；兜底确保容器始终在最后。
  return [...list].sort((left, right) => Number(left.system === 'bcs') - Number(right.system === 'bcs'));
}

/** 限制并发的 map，避免对已停用空间做无界扇出。 */
export async function mapWithConcurrency<T, R>(
  items: T[],
  concurrency: number,
  mapper: (item: T, index: number) => Promise<R>,
): Promise<R[]> {
  if (!items.length) return [];
  const limit = Math.max(1, concurrency);
  const results = new Array<R>(items.length);
  let nextIndex = 0;
  async function worker() {
    while (nextIndex < items.length) {
      const index = nextIndex;
      nextIndex += 1;
      results[index] = await mapper(items[index], index);
    }
  }
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, () => worker()));
  return results;
}

/** 过滤未知 system，避免平台映射出现 undefined。 */
export function normalizeLinkedSystemResources(resources: LinkedSystemResOutputObj[] = []): LinkedSystemResource[] {
  return resources.flatMap(item => (isLinkedSystem(item.system) ? [{ ...item, system: item.system }] : []));
}

/** 重载后保留仍可选的已勾选项，避免 INVALID_REQUEST 刷新冲掉用户选择。 */
export function preserveSelectedLinkedSystems(
  rows: LinkedSystemRowView[],
  previousSelected: LinkedSystem[],
): LinkedSystem[] {
  const previous = new Set(previousSelected);
  return rows.filter(row => row.selectable && previous.has(row.system)).map(row => row.system);
}

/**
 * 停用提交后，若服务端返回占用类 INVALID_REQUEST，应刷新关联资源列表。
 */
export function shouldRefreshLinkedResourcesAfterDisableError(error: unknown): boolean {
  return (error as null | { error?: { code?: string } })?.error?.code === 'INVALID_REQUEST';
}
