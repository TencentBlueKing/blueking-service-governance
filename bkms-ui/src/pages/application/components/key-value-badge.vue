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

<template>
  <div
    class="flex items-center border-[1px] border-bkms-navy-5 border-solid h-[32px] leading-[32px] bkms-text-body bkms-bg-card min-w-[160px] overflow-hidden rounded-bkms-field"
  >
    <div
      class="shrink-0 whitespace-nowrap bkms-bg-subtle h-full border-r-[1px] border-solid border-r-bkms-navy-5 px-[8px] text-center"
      :style="`min-width: ${keyWidth ? keyWidth : 0}px`"
    >
      {{ keyName }}
    </div>
    <div class="flex min-w-[100px] items-center pr-[8px]">
      <slot></slot>
    </div>
  </div>
</template>

<script lang="ts" setup>
  interface IProps {
    keyName: string;
    keyWidth: number;
  }

  defineProps<IProps>();
</script>
