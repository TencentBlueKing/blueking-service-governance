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

import { describe, expect, it } from 'vitest';

import { winningDecls } from '../theme-codemod/scripts/lib/css-blocks.mjs';

const decl = (prop, important = false) => ({ prop, important });

describe('gen-overrides 声明胜出判定', () => {
  it('同重要性取后出现（border → border-left → border 保留最后的 border）', () => {
    const winners = winningDecls([decl('border'), decl('border-left'), decl('border')]);
    expect(winners.get('border').index).toBe(2);
    expect(winners.get('border-left').index).toBe(1);
  });

  it('!important 胜过普通声明，即使它先出现', () => {
    const winners = winningDecls([decl('color', true), decl('color'), decl('background')]);
    expect(winners.get('color').index).toBe(0);
    expect(winners.get('color').important).toBe(true);
  });

  it('两个 !important 同属性仍取后出现', () => {
    const winners = winningDecls([decl('color', true), decl('color', true)]);
    expect(winners.get('color').index).toBe(1);
  });
});
