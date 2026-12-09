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
 * 任意形态的 handler：形参由调用方的绑定决定（无参、bkui 的 (value, event)、行内的 (row, value, event)）
 */
type AnyHandler = (...args: never[]) => unknown;

/**
 * 回车事件的输入法守卫
 *
 * bkui-vue 的 Input 在 keydown Enter 时先抛 enter，之后才判断是否处于中文输入，且不判 isComposing，
 * 导致输入法组合中按 Enter 上屏会误触发 @enter；原生 @keydown.enter 同理。
 * 本 hook 在 handler 外套一层：最后一个实参（键盘事件）处于组合态时直接返回，不执行 handler。
 *
 * @param handler 需要守卫的 handler
 * @returns 带守卫的监听器，实参原样透传；模板必须绑它的名字，不能绑原始 handler
 * @example
 * // 固定 handler：bkui 的 @enter 参数为 (value, event)
 * const handleSubmitEnter = useImeEnterGuard(handleSubmit);
 * <Input @enter="handleSubmitEnter" />
 * @example
 * // 行内逐条参数（如表格行）：$event 只是组件抛出的值（事件在第二个实参），用剩余参数转发
 * const handleRowEnter = useImeEnterGuard(saveRow);
 * <Input @enter="(...args: unknown[]) => handleRowEnter(row, ...args)" />
 * @remarks
 * 模板里有两处写法会静默出错：
 * 1. 事件值必须是「监听器」，不能是返回监听器的调用表达式。`@enter="xxx(handler)"` 会被编译成
 *    `$event => (xxx(handler))`，每次事件只创建监听器并丢弃，handler 不执行且不报错；
 * 2. bkui-vue 的 Input 上不要写 `@keydown.enter` 修饰符：它把 keydown 也按组件事件重抛，
 *    修饰符拿到的是值而不是事件对象，直接抛 TypeError。
 */
export default function useImeEnterGuard(handler: AnyHandler) {
  return (...args: unknown[]) => {
    // 键盘事件必须是最后一个实参：bkui 的 @enter 抛 (value, event)，原生 @keydown.enter 抛 event
    if (isImeComposing(args[args.length - 1])) return;
    return (handler as (...innerArgs: unknown[]) => unknown)(...args);
  };
}

/**
 * 判断透传进来的实参是否是输入法组合中的键盘事件
 *
 * Safari 旧版本在组合态下 isComposing 为 false，只给 keyCode 229，所以两个都要判。
 *
 * @param evt 透传进来的最后一个实参，可能是事件对象，也可能是值/undefined
 * @returns 处于输入法组合中返回 true
 */
function isImeComposing(evt: unknown): boolean {
  if (!evt || typeof evt !== 'object') return false;
  const { isComposing, keyCode } = evt as { isComposing?: boolean; keyCode?: number };
  return isComposing === true || keyCode === 229;
}
