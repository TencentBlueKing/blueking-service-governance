<!--
 - TencentBlueKing is pleased to support the open source community by making
 - 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 - Copyright (C) Tencent. All rights reserved.
 - Licensed under the MIT License (the "License"); you may not use this file except
 - in compliance with the License. You may obtain a copy of the License at
 -
 -  http://opensource.org/licenses/MIT
 -
 - Unless required by applicable law or agreed to in writing, software distributed under
 - the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 - either express or implied. See the License for the specific language governing permissions and
 - limitations under the License.
 -
 - We undertake not to change the open source license (MIT license) applicable
 - to the current version of the project delivered to anyone in the future.
-->

<!--
  统一 bkui Select 的 extension（下拉底栏）：铺满 bkui 的 40px 底栏，
  内部放 SelectBottomActionItem（基础/hover/点击三态，多个操作项之间自动补短竖线），
  刷新、loading 等非按钮内容直接塞默认 slot。
  项目里所有 Select 的 #extension 都走这里，不要再手写 div + Button。
-->
<template>
  <div class="flex h-full w-full items-stretch">
    <slot></slot>
  </div>
</template>

<style lang="postcss" scoped>
  /* 多个操作项之间夹短竖线，与设计稿「底部操作」2/3 个操作的形态一致 */
  :deep(.select-bottom-action-item + .select-bottom-action-item) {
    position: relative;
  }

  :deep(.select-bottom-action-item + .select-bottom-action-item)::before {
    position: absolute;
    top: 50%;
    left: 0;
    width: 1px;
    height: 12px;
    content: '';
    background-color: var(--bkms-line-default);
    transform: translateY(-50%);
  }
</style>
