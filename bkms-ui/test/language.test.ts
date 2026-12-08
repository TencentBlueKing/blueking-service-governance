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
import { readBluekingLanguage, resolveLocale, toBluekingLanguageTag } from '~/common/language';

describe('blueking language', () => {
  it('reads blueking_language and defaults to zh-cn', () => {
    expect(readBluekingLanguage('')).toBe('zh-cn');
    expect(readBluekingLanguage('other=1')).toBe('zh-cn');
    expect(readBluekingLanguage('blueking_language=en')).toBe('en');
    expect(readBluekingLanguage('foo=1; blueking_language=zh-cn; bar=2')).toBe('zh-cn');
    expect(readBluekingLanguage('blueking_language=en-US')).toBe('en-US');
  });

  it('maps cookie values onto locale files', () => {
    expect(resolveLocale('zh-cn')).toBe('zh-CN');
    expect(resolveLocale('zh-CN')).toBe('zh-CN');
    expect(resolveLocale('')).toBe('zh-CN');
    expect(resolveLocale('fr')).toBe('zh-CN');
    expect(resolveLocale('en')).toBe('en-US');
    expect(resolveLocale('en-US')).toBe('en-US');
    expect(resolveLocale('EN')).toBe('en-US');
  });

  it('uses BlueKing language tags for html lang', () => {
    expect(toBluekingLanguageTag('zh-CN')).toBe('zh-cn');
    expect(toBluekingLanguageTag('zh-cn')).toBe('zh-cn');
    expect(toBluekingLanguageTag('en-US')).toBe('en');
    expect(toBluekingLanguageTag('en')).toBe('en');
  });
});
