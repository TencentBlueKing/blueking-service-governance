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

import bkui, { provideGlobalConfig } from 'bkui-vue';
import { bkZIndexManager } from 'bkui-vue/lib/shared';
import { bkuiGlobalConfig, syncBkuiLocale } from '~/common/bkui-locale';
import { readBluekingLanguage } from '~/common/language';

import type { UserModule } from '~/types';

import 'bkui-vue/dist/style.variable.css';
import '~/styles/theme/variables.css';

// Setup BKUI，并按蓝鲸语言 cookie 注入组件库 locale（Select/Input 默认 placeholder 等）
export const install: UserModule = ({ app }) => {
  // bkui 默认层级 MESSAGE(6000) < POPPER(8000)，Message/Notify 会被 Popover/下拉盖住；
  // 启动时抬高 message 层。setDefaultZIndex 会重置各层计数，须在挂载前只调用一次。
  bkZIndexManager.setDefaultZIndex({ message: 9000 });
  app.use(bkui);
  syncBkuiLocale(readBluekingLanguage());
  provideGlobalConfig(bkuiGlobalConfig, app);
};
