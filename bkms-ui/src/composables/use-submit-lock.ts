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

import { ref } from 'vue';

/**
 * 提交锁：按 key 标记「请求在途」，请求结束（成功或失败）才释放，期间重复提交被忽略
 *
 * 不用防抖/节流：那两者按固定时间窗放行，请求比窗口慢时依旧重复，比窗口快时又会误拦。
 * 这里锁的生命周期严格等于请求的生命周期，没有任何定时器。
 *
 * 交互层（Enter、按钮点击）用它接管防重：把发请求的函数交给 runWithLock，加锁执行、finally 释放；
 * 锁状态可读（isLocked），便于在请求期间禁用按钮等 UI。
 */
export default function useSubmitLock() {
  const lockedKeys = ref<Set<string>>(new Set());

  /** 该 key 是否有请求在途 */
  function isLocked(key: string): boolean {
    return lockedKeys.value.has(key);
  }

  /**
   * 加锁执行异步任务
   * @param key 锁标识，如行 id、表单名
   * @param task 真正发请求的异步任务
   * @returns 任务返回值；该 key 已在请求中时返回 undefined，任务不会执行。
   *          注意：undefined 无法区分「被锁丢弃」与「任务本身返回 undefined」，不能作为提交成功判据
   */
  async function runWithLock<T>(key: string, task: () => Promise<T>): Promise<T | undefined> {
    if (lockedKeys.value.has(key)) return undefined;
    lockedKeys.value.add(key);
    try {
      return await task();
    } finally {
      lockedKeys.value.delete(key);
    }
  }

  return { isLocked, runWithLock };
}
