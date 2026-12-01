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

import { expandShortHex } from '../theme-codemod/scripts/lib/css-blocks.mjs';

describe('check-overrides 短 hex 展开', () => {
  it('非灰阶短 hex 逐字符翻倍，不与覆写侧 / 生成端的 normalizeHex 漂移', () => {
    expect(expandShortHex('#abc')).toBe('#aabbcc');
    expect(expandShortHex('#f00')).toBe('#ff0000');
    expect(expandShortHex('color: #abc; background: #0f0')).toBe('color: #aabbcc; background: #00ff00');
  });

  it('大写短 hex 归一为小写，6 / 8 位不二次展开', () => {
    expect(expandShortHex('#ABC')).toBe('#aabbcc');
    expect(expandShortHex('#abcdef')).toBe('#abcdef');
    expect(expandShortHex('#12345678')).toBe('#12345678');
  });
});
