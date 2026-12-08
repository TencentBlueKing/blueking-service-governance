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

import dayjs from 'dayjs';
import { describe, expect, it } from 'vitest';
import { syncDayjsLocale } from '~/common/dayjs-locale';
import useTime from '~/composables/use-time';
import { i18n } from '~/modules/i18n';

const durationMessages = {
  '{0}小时': '{0}小时',
  '{0}分': '{0}分',
  '{0}秒': '{0}秒',
};

const englishDurationMessages = {
  '{0}小时': '{0} hr',
  '{0}分': '{0} min',
  '{0}秒': '{0} sec',
};

describe('useTime duration', () => {
  it('formats and parses Chinese and English durations', () => {
    const start = 0;
    const end = (3600 + 120 + 3) * 1000;
    const { calculateTimeDifference, parseTimeToSeconds } = useTime();

    i18n.global.setLocaleMessage('zh-CN', durationMessages);
    i18n.global.locale.value = 'zh-CN';
    const zhText = calculateTimeDifference(start, end);
    expect(zhText).toBe('1小时2分3秒');
    expect(parseTimeToSeconds(zhText)).toBe(3723);

    i18n.global.setLocaleMessage('en-US', englishDurationMessages);
    i18n.global.locale.value = 'en-US';
    const enText = calculateTimeDifference(start, end);
    expect(enText).toBe('1 hr 2 min 3 sec');
    expect(parseTimeToSeconds(enText)).toBe(3723);
    expect(parseTimeToSeconds('2 hours 5 minutes 9 seconds')).toBe(2 * 3600 + 5 * 60 + 9);
  });
});

describe('syncDayjsLocale', () => {
  it('follows the vue-i18n locale', () => {
    syncDayjsLocale('en-US');
    expect(dayjs.locale()).toBe('en');
    syncDayjsLocale('zh-CN');
    expect(dayjs.locale()).toBe('zh-cn');
  });
});
