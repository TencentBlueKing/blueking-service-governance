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

import { useRouter } from 'vue-router';

export const FORBIDDEN_REASON = {
  ENV: 'env',
  SPACE: 'space',
} as const;

export type ForbiddenReason = (typeof FORBIDDEN_REASON)[keyof typeof FORBIDDEN_REASON];

/** 无权限时统一跳转 403 页，由 403 页按 reason 展示对应文案 */
export function useForbiddenRedirect() {
  const router = useRouter();

  function redirectTo403(type: ForbiddenReason) {
    void router.replace({
      name: '403',
      query: { type },
    });
  }

  return { redirectTo403 };
}
