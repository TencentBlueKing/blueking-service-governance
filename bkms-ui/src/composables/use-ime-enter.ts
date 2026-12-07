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
 * 回车事件的输入法守卫
 *
 * bkui-vue 的 Input 在 keydown Enter 时先抛 enter，之后才判断是否处于中文输入，且不判 isComposing，
 * 导致输入法组合中按 Enter 上屏会误触发 @enter。原生 @keydown.enter 同理。
 *
 * @example
 * const { guardEnter } = useImeEnterGuard();
 * // bkui-vue Input：@enter 参数为 (value, event)
 * <Input @enter="guardEnter(handleSubmit)" />
 * <Input @enter="guardEnter(() => saveRow(row))" />
 * // 原生输入框：@keydown.enter 参数为 event
 * <input @keydown.enter="guardEnter(handleEnter)" />
 */
export default function useImeEnterGuard() {
  function guardEnter<T extends unknown[]>(handler: (...args: T) => unknown) {
    return (...args: T) => {
      if (isImeComposing(args[args.length - 1])) return;
      return handler(...args);
    };
  }

  return { guardEnter };
}

/**
 * 判断事件是否处于输入法组合中
 *
 * Safari 旧版本在组合态下 isComposing 为 false，只给 keyCode 229，所以两个都要判。
 */
function isImeComposing(evt: unknown): boolean {
  if (!evt || typeof evt !== 'object') return false;
  const { isComposing, keyCode } = evt as { isComposing?: boolean; keyCode?: number };
  return isComposing === true || keyCode === 229;
}
