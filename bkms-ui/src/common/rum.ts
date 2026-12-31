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
 * BK_RUM_ENDPOINT / BK_RUM_TOKEN / BK_RUM_APP_NAME 三者缺一即跳过初始化，
 * 避免向无效地址上报，或把遥测静默归属到错误的应用名下。
 */
export function initRum(): BkRumWeb | undefined {
  if (rumInstance) return rumInstance;
  if (typeof window === 'undefined') return undefined;

  const endpoint = import.meta.env.BK_RUM_ENDPOINT?.trim();
  const token = import.meta.env.BK_RUM_TOKEN?.trim();
  const appName = import.meta.env.BK_RUM_APP_NAME?.trim();
  if (!endpoint || !token || !appName) {
    // 三项都为空说明未启用 RUM，静默跳过；仅部分配置时给出不含 Token 的告警，避免静默误归属。
    if (endpoint || token || appName) {
      console.warn(
        '[rum] 蓝鲸 RUM 配置不完整，已跳过初始化：需同时配置 BK_RUM_ENDPOINT、BK_RUM_TOKEN、BK_RUM_APP_NAME',
      );
    }
    return undefined;
  }

  try {
    rumInstance = new BkRumWeb({
      application: {
        name: appName,
        environment: import.meta.env.BK_RUM_ENVIRONMENT?.trim() || import.meta.env.BK_NODE_ENV || 'production',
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
  } catch (error) {
    // RUM 是可选的观测能力，构造阶段同步抛异常不应阻断业务启动；构造失败不保存单例。
    console.warn('[rum] 蓝鲸 RUM 初始化失败，已跳过上报（不影响业务启动）:', error);
    return undefined;
  }
  return rumInstance;
}
