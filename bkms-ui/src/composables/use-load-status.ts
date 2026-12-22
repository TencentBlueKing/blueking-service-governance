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

import { computed, ref } from 'vue';

export type LoadStatus = 'error' | 'idle' | 'loaded' | 'loading';

/**
 * 异步加载状态机：用单一 status 描述加载生命周期，避免 loading / loaded / error 多个布尔互相矛盾。
 * isLoaded 包含 error，表示已有结论、不再处于首次加载中；可通过 isError 进一步区分成功或失败。
 *
 * 用法：
 * ```ts
 * const loadStatus = useLoadStatus();
 * loadStatus.start();
 * try {
 *   await fetchData();
 *   loadStatus.succeed();
 * } catch {
 *   loadStatus.fail();
 * }
 * // 模板/上层判定：
 * loadStatus.isLoading; // 是否加载中
 * loadStatus.isLoaded;  // 是否已有结论（成功或失败）
 * loadStatus.isError;   // 是否失败
 * ```
 */
export function useLoadStatus() {
  const status = ref<LoadStatus>('idle');
  const isLoading = computed(() => status.value === 'loading');
  const isLoaded = computed(() => status.value === 'loaded' || status.value === 'error');
  const isError = computed(() => status.value === 'error');

  /** 开始加载：进入 loading，isLoaded/isError 均为 false */
  function start() {
    status.value = 'loading';
  }

  /** 加载成功：isLoaded 为 true，isError 为 false */
  function succeed() {
    status.value = 'loaded';
  }

  /** 加载失败：isLoaded 与 isError 均为 true，便于上层区分「已有结论」和「加载中」 */
  function fail() {
    status.value = 'error';
  }

  /** 重置回初始 idle，清空成功/失败结论 */
  function reset() {
    status.value = 'idle';
  }

  return { fail, isError, isLoaded, isLoading, reset, start, status, succeed };
}
