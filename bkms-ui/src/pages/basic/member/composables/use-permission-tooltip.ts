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

/** 权限说明 Tooltip：统一返回单句说明 */
export function usePermissionTooltip() {
  const { t } = useI18n();

  function permissionTooltip(metaOrKey: PermissionMeta | string | undefined): string {
    const meta = typeof metaOrKey === 'string' ? PERMISSION_META_MAP[metaOrKey] : metaOrKey;
    return meta?.description ? t(meta.description) : '';
  }

  return { permissionTooltip };
}
