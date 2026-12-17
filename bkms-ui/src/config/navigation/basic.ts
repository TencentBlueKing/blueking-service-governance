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

import appDefaultConfig from '~/pages/basic/app-default-config/index.vue';
import basic from '~/pages/basic/base-info/basic.vue';
import buildNode from '~/pages/basic/build-node/index.vue';
import clusters from '~/pages/basic/clusters/index.vue';
import frameworkTemplates from '~/pages/basic/framework-templates/index.vue';
import member from '~/pages/basic/member/index.vue';
import operationHistory from '~/pages/basic/operation-history/index.vue';
import polarisAccessPoint from '~/pages/basic/polaris-access-point/index.vue';
import releaseStrategies from '~/pages/basic/release-strategies/index.vue';

import { i18n } from '../../modules/i18n';

import type { NavigationItem } from './types';

/**
 * 空间设置导航配置
 * - 基础：基本信息、成员管理
 * - 配置：应用默认配置、构建机、框架配置模板
 * - 其他：操作记录
 */
export const BASIC_NAVIGATION: NavigationItem[] = [
  {
    key: 'basicGroup',
    name: i18n.global.t('基础'),
    foldName: i18n.global.t('基础'),
    children: [
      {
        key: 'info',
        name: i18n.global.t('基本信息'),
        icon: 'basic-info',
        component: basic,
      },
      {
        key: 'member',
        name: i18n.global.t('成员管理'),
        icon: 'usergroup',
        component: member,
      },
    ],
  },
  {
    key: 'defaultConfigGroup',
    name: i18n.global.t('配置'),
    foldName: i18n.global.t('配置'),
    children: [
      {
        key: 'clusters',
        name: i18n.global.t('集群管理'),
        icon: 'build',
        component: clusters,
      },
      {
        key: 'releaseStrategies',
        name: i18n.global.t('发布策略'),
        icon: 'release-strategies',
        component: releaseStrategies,
      },
      {
        key: 'appDefaultConfig',
        name: i18n.global.t('应用默认配置'),
        icon: 'setting-fill',
        component: appDefaultConfig,
      },
      {
        key: 'buildNode',
        name: i18n.global.t('私有构建机'),
        icon: 'chuangjianyingyong',
        component: buildNode,
      },
      {
        key: 'frameworkTemplates',
        name: i18n.global.t('框架配置模板'),
        icon: 'shezhi',
        component: frameworkTemplates,
      },
      {
        key: 'polarisAccessPoint',
        name: i18n.global.t('北极星接入点'),
        icon: 'polaris',
        component: polarisAccessPoint,
      },
    ],
  },
  {
    key: 'otherGroup',
    name: i18n.global.t('其他'),
    foldName: i18n.global.t('其他'),
    children: [
      {
        key: 'history',
        name: i18n.global.t('操作记录'),
        icon: 'historical-tasks',
        component: operationHistory,
      },
    ],
  },
];
