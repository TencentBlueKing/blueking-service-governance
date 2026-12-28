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

import { BkRumWeb } from '@blueking/rum-web';

let rumInstance: BkRumWeb | undefined;

/**
 * 初始化蓝鲸 RUM 浏览器监控（单例，仅在浏览器端执行）。
 * 未配置 BK_RUM_ENDPOINT 或 BK_RUM_TOKEN 时跳过初始化，避免向无效地址上报。
 */
export function initRum(): BkRumWeb | undefined {
  if (rumInstance) return rumInstance;
  if (typeof window === 'undefined') return undefined;

  const endpoint = import.meta.env.BK_RUM_ENDPOINT?.trim();
  const token = import.meta.env.BK_RUM_TOKEN?.trim();
  if (!endpoint || !token) return undefined;
  const appName = import.meta.env.BK_RUM_APP_NAME?.trim() || 'stag.bkms.woa.com';

  rumInstance = new BkRumWeb({
    application: {
      name: appName,
      environment: import.meta.env.BK_NODE_ENV || 'production',
      version:
        window.BK_BKMS_APP_VERSION && window.BK_BKMS_APP_VERSION !== '--' ? window.BK_BKMS_APP_VERSION : undefined,
    },
    transport: {
      endpoint,
      token,
    },
    tracking: {
      // 项目使用 createWebHashHistory，按 hash 逻辑路径划分 View
      view: { routeMode: 'hash' },
      blankScreen: { rootSelector: '#app' },
    },
  });
  return rumInstance;
}
