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

/** 蓝鲸语言 cookie 名。取值是 zh-cn / en，缺省按中文处理。 */
const BLUEKING_LANGUAGE_COOKIE = 'blueking_language';

export type BluekingLanguageTag = 'en' | 'zh-cn';

/**
 * 读取蓝鲸语言 cookie。
 * 未设置、空值或运行环境没有 document 时返回 zh-cn。
 */
export function readBluekingLanguage(cookieSource?: string) {
  const cookie = cookieSource ?? (typeof document === 'undefined' ? '' : document.cookie);
  const match = cookie.match(new RegExp(`(?:^|;\\s*)${BLUEKING_LANGUAGE_COOKIE}=([^;]*)`));
  const value = match?.[1]?.trim();
  if (!value) return 'zh-cn';
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

/**
 * 把蓝鲸语言 tag 映射到现有词条文件。
 * en / en-US 使用 en-US；zh-cn 以及无法识别的值使用 zh-CN。
 */
export function resolveLocale(language: string) {
  const normalized = language.trim().toLowerCase();
  if (normalized === 'en' || normalized === 'en-us') return 'en-US';
  return 'zh-CN';
}

/** 页面 lang 使用蓝鲸 tag，而不是词条文件名。 */
export function toBluekingLanguageTag(locale: string): BluekingLanguageTag {
  return locale.trim().toLowerCase().startsWith('en') ? 'en' : 'zh-cn';
}
