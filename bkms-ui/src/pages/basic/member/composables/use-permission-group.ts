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

import { computed } from 'vue';

import { useI18n } from 'vue-i18n';
import { availablePermissions, BASE_PERMISSION_KEYS } from '~/common/permissions';
import { PERMISSION_META_MAP } from '~/pages/basic/member/core/permission-meta';
import { getPermissionDisabledReason } from '~/pages/basic/member/core/scope-rules';

import { formatTooltipLines, usePermissionTooltip } from './use-permission-tooltip';

import type { PickerItem } from '../role/role-permission-item-list.vue';
import type { AppScopeMode, EnvScopeMode } from '~/pages/basic/member/core/scope-rules';

/** 构建单组权限选择项与统计：支持不同权限 key 分组共用同一套元数据与禁用规则 */
export function usePermissionGroup(options: {
  appMode: () => AppScopeMode;
  availablePermissionKeys: () => string[];
  effectiveValue: () => string[];
  envMode: () => EnvScopeMode;
  keys: readonly string[];
}) {
  const { t } = useI18n();
  const { permissionTooltipLines } = usePermissionTooltip();

  /** 后端下发的当前可用权限目录，用于过滤与名称兜底 */
  const availableItems = computed(() => availablePermissions(options.availablePermissionKeys()));
  /** 后端实际下发的可用权限 key 集合 */
  const availableKeySet = computed(() => new Set(availableItems.value.map(item => item.key)));
  /** 权限 key 到后端展示名兜底信息的映射 */
  const fallbackMetaMap = computed(() => new Map(availableItems.value.map(item => [item.key, item])));

  /** 拼接说明 Tooltip 时先去掉末尾句号，避免出现重复标点 */
  function trimTrailingPeriod(text: string): string {
    return text.replace(/[。.]+$/u, '');
  }

  /** 拼接权限说明与禁用原因：多项说明时禁用原因作为独立分点，单句说明时用句号连接 */
  function buildHelpTooltip(descriptionLines: string[], disabledTooltip: string): string {
    if (!descriptionLines.length) return disabledTooltip;
    if (!disabledTooltip) {
      return descriptionLines.length > 1 ? formatTooltipLines(descriptionLines) : descriptionLines[0];
    }
    const lines = descriptionLines.map(trimTrailingPeriod);
    const reason = trimTrailingPeriod(disabledTooltip);
    if (lines.length > 1) return formatTooltipLines([...lines, reason]);
    return t('{description}。{disabledTip}。', { description: lines[0], disabledTip: reason });
  }

  /** 把权限 key 转成选择器项：展示名、是否基础/管理员权限、禁用原因与说明 Tooltip */
  function buildItem(key: string): PickerItem {
    const meta = PERMISSION_META_MAP[key];
    const fallback = fallbackMetaMap.value.get(key);
    const isAdminOnly = Boolean(meta?.isAdminOnly);
    const isBase = !isAdminOnly && BASE_PERMISSION_KEYS.includes(key);
    const disabledReason = isAdminOnly ? '' : getPermissionDisabledReason(key, options.appMode(), options.envMode());
    const helpTooltip = buildHelpTooltip(permissionTooltipLines(meta), disabledReason ? t(disabledReason) : '');
    return {
      key,
      isAdminOnly,
      isBase,
      title: meta?.title || fallback?.operation || key,
      disabledReason,
      helpTooltip,
    };
  }

  /**
   * 按调用方传入的 keys 顺序筛出后端可用权限，再生成展示项；
   * keys 来自前端已知权限分组，后端未登记的权限会被忽略（需要走需求补充权限定义）
   */
  const items = computed<PickerItem[]>(() =>
    options.keys
      .filter(
        key =>
          PERMISSION_META_MAP[key]?.isAdminOnly || availableKeySet.value.size === 0 || availableKeySet.value.has(key),
      )
      .map(buildItem),
  );

  /** 统计该组可配置权限的已选数与总数（管理员专属项不计入） */
  const stats = computed(() => {
    const configurable = items.value.filter(item => !item.isAdminOnly);
    const checked = configurable.filter(
      item => !item.disabledReason && options.effectiveValue().includes(item.key),
    ).length;
    return { checked, total: configurable.length };
  });

  return { items, stats };
}
