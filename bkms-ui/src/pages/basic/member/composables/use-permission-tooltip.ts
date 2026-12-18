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

import { useI18n } from 'vue-i18n';
import { PERMISSION_META_MAP } from '~/pages/basic/member/core/permission-meta';

import type { PermissionMeta } from '~/pages/basic/member/core/permission-meta';

/** 把多行说明格式化为圆点分点列表，Tooltip 文案的圆点格式统一在此处理 */
export function formatTooltipLines(lines: string[]): string {
  return lines.map(line => `• ${line}`).join('\n');
}

/** 权限说明 Tooltip：多项换行并用 • 分点；单句保持原样 */
export function usePermissionTooltip() {
  const { t } = useI18n();

  /** 把权限元数据或 key 拆成说明文案的行列表（不含圆点） */
  function permissionTooltipLines(metaOrKey: PermissionMeta | string | undefined): string[] {
    const meta = typeof metaOrKey === 'string' ? PERMISSION_META_MAP[metaOrKey] : metaOrKey;
    if (!meta) return [];
    const items = (meta.descriptionItems ?? [])
      .map(item => {
        if (typeof item === 'string') return t(item).trim();
        return t(item.key, [t(item.param)]).trim();
      })
      .filter(Boolean);
    if (items.length) return items;
    return meta.description ? [t(meta.description)] : [];
  }

  /** 根据权限元数据或 key 生成权限说明 Tooltip 文案（多项使用 • 分点并换行） */
  function permissionTooltip(metaOrKey: PermissionMeta | string | undefined): string {
    const lines = permissionTooltipLines(metaOrKey);
    return lines.length > 1 ? formatTooltipLines(lines) : (lines[0] ?? '');
  }

  return { permissionTooltip, permissionTooltipLines };
}
