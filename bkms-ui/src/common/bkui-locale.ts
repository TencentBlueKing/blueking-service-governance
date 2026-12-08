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

import { reactive } from 'vue';
import { en, zhCn } from 'bkui-vue/lib/locale';

import type { Language } from 'bkui-vue/lib/locale';

/** bkui 全局配置（provideGlobalConfig 会 watch 此对象） */
export const bkuiGlobalConfig = reactive<{ locale: Language }>({
  locale: zhCn,
});

/** 按应用 locale / 蓝鲸语言 tag 同步 bkui Select/Input 等默认文案 */
export function syncBkuiLocale(localeOrTag: string) {
  bkuiGlobalConfig.locale = localeOrTag.trim().toLowerCase().startsWith('en') ? en : zhCn;
}
