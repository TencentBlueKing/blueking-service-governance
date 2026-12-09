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

import { getCurrentScope, onScopeDispose, ref } from 'vue';

/**
 * 提交锁：按 key 标记"请求在途"，接口返回（成功或失败）才释放，期间重复提交被忽略
 *
 * 不用防抖/节流：那两者按固定时间窗放行，请求比窗口慢时依旧重复，比窗口快时又会误拦。
 * 这里锁的生命周期严格等于请求的生命周期，没有任何定时器。
 *
 * 两种用法：
 * 1. 请求在本地：`runWithLock(key, () => service.save())`，await 结束（成功或失败）自动释放；
 * 2. 请求在别处（如子组件 emit 给父级）：`acquire(key)` 拿锁，父级接口返回后 `release(key)`；
 *    拿到 undefined 说明该 key 正在请求中，本次提交直接忽略。
 */
export default function useSubmitLock() {
  const lockedKeys = ref<Set<string>>(new Set());

  function isLocked(key: string): boolean {
    return lockedKeys.value.has(key);
  }

  /**
   * 加锁
   * @param key 锁标识，如行 id、表单名
   * @returns 释放函数；该 key 已在请求中时返回 undefined，调用方应跳过本次提交
   */
  function acquire(key: string): (() => void) | undefined {
    if (lockedKeys.value.has(key)) return undefined;
    lockedKeys.value.add(key);
    return () => {
      lockedKeys.value.delete(key);
    };
  }

  /** 按 key 释放锁，与 acquire 配套使用 */
  function release(key: string) {
    lockedKeys.value.delete(key);
  }

  /** 释放全部锁，用于列表整体刷新或失败回滚 */
  function releaseAll() {
    lockedKeys.value.clear();
  }

  /**
   * 加锁执行异步任务，请求返回（成功或失败）后自动释放
   * @param key 锁标识
   * @param task 真正发请求的异步任务
   * @returns 任务返回值；锁已存在时返回 undefined 且不执行任务
   */
  async function runWithLock<T>(key: string, task: () => Promise<T>): Promise<T | undefined> {
    const releaseLock = acquire(key);
    if (!releaseLock) return undefined;
    try {
      return await task();
    } finally {
      releaseLock();
    }
  }

  if (getCurrentScope()) {
    onScopeDispose(releaseAll);
  }

  return { isLocked, acquire, release, releaseAll, runWithLock };
}
