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

import type { ComponentDefOutputObj } from '~/@types/v1/component-defs';

export type SpaceComponentCategory = 'builtin' | 'personal' | 'share';

type ClassifiableComponent = Pick<
  ComponentDefOutputObj,
  'isBuiltin' | 'managedByWorkspaceIDs' | 'scopeType' | 'scopeWorkspaceIDs'
>;

/** 当前空间是否可管理该组件（编辑 / 删除） */
export function canManageSpaceComponent(
  item: Pick<ComponentDefOutputObj, 'managedByWorkspaceIDs'>,
  currentSpace: string,
): boolean {
  return (item.managedByWorkspaceIDs ?? []).includes(currentSpace);
}

/**
 * 将组件归入组件管理页的三个分类。
 * 无管理空间的历史数据也必须落入某一类，避免「全部」计数与卡片数量不一致。
 */
export function getSpaceComponentCategory(item: ClassifiableComponent, currentSpace: string): SpaceComponentCategory {
  if (canManageSpaceComponent(item, currentSpace)) return 'personal';
  if (item.isBuiltin) return 'builtin';

  const managedBy = item.managedByWorkspaceIDs ?? [];
  if (managedBy.some(id => id !== currentSpace)) return 'share';

  // 历史数据可能未写入 managedByWorkspaceIDs：本空间生效的归入本空间，其余按共享展示
  if (item.scopeType === 'workspace' && (item.scopeWorkspaceIDs ?? []).includes(currentSpace)) {
    return 'personal';
  }
  return 'share';
}
