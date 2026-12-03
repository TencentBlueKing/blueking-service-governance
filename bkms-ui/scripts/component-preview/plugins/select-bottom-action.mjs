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
 * SelectBottomAction 预览插件。
 *
 * create 是 $slots.create 守卫的插槽，推导在真实态下不会传它，只会露出默认 slot 的灰色填充块，
 * 看不到「+ 文案」这个核心形态，所以用变体把新增 / 普通两种内容显式给出来。
 *
 * 样例一律走 inline 纯文本：非 inline 会渲染成品牌色虚线块，把按钮变成一条色块，与真实形态差很远。
 * 宽度按 Select 下拉的实际宽度给（360），否则按钮铺满画布，比例失真。
 *
 * 容器 select-bottom-action 没有 script setup，不在清单内；操作项之间的短竖线依赖容器，预览里看不到。
 * 基础 / hover / 点击三态属于交互态，静态预览只能呈现基础态。
 */
export default {
  name: 'select-bottom-action',

  containerWidth: {
    'components/select-bottom-action/select-bottom-action-item': 360,
  },

  propOverrides: {
    // refreshing 推导出的 false 会让「新增操作 / 普通操作」也长出刷新按钮；
    // 条目级置 undefined，只有「带刷新 / 刷新中」变体显式传值时才渲染。
    'components/select-bottom-action/select-bottom-action-item': { refreshing: undefined },
  },

  previewVariants: {
    'components/select-bottom-action/select-bottom-action-item': [
      {
        label: '新增操作',
        slotOverrides: {
          create: { sample: { text: '创建应用' }, inline: true },
        },
      },
      {
        label: '普通操作',
        slotOverrides: {
          default: { sample: { text: '空间管理' }, inline: true },
        },
      },
      {
        label: '带刷新',
        props: { refreshing: false },
        slotOverrides: {
          create: { sample: { text: '新建模板' }, inline: true },
        },
      },
      {
        label: '刷新中',
        props: { refreshing: true },
        slotOverrides: {
          create: { sample: { text: '新建模板' }, inline: true },
        },
      },
    ],
  },
};
