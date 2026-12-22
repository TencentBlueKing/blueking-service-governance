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

/**
 * 并发请求竞态守卫：同一数据源连续发起多个异步请求时，只接受最后一次请求的结果，
 * 避免先发后到的旧响应覆盖新数据（如快速切换角色/空间/应用场景）。
 *
 * 用法：
 * ```ts
 * const requestGuard = useLatestRequest();
 *
 * async function load(id: string) {
 *   const seq = requestGuard.next();
 *   const data = await fetchData(id);
 *   if (!requestGuard.isCurrent(seq)) return; // 已有更新的请求，丢弃本次结果
 *   state.value = data;
 * }
 *
 * function reset() {
 *   requestGuard.invalidate(); // 清空/切换上下文且不发新请求时，让在途请求全部过期
 *   state.value = null;
 * }
 * ```
 *
 * 注意：每次真正发起请求前都必须调用 next()；loading 等共享状态在 `finally`
 * 里同样要用 `isCurrent(seq)` 保护，否则旧请求结束会提前关闭新请求的 loading。
 */
export function useLatestRequest() {
  let seq = 0;

  function next() {
    seq += 1;
    return seq;
  }

  function isCurrent(requestSeq: number) {
    return requestSeq === seq;
  }

  /** 让所有在途请求过期（如重置/切换上下文时） */
  function invalidate() {
    seq += 1;
  }

  return { invalidate, isCurrent, next };
}
