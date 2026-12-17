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
  <div class="grid grid-cols-[repeat(auto-fill,minmax(148px,1fr))] gap-x-[12px] gap-y-[8px]">
    <span
      v-for="item in items"
      :key="item.key"
      class="flex items-center text-[12px] bkms-text-body min-w-0"
    >
      <Done
        class="mr-[4px] shrink-0"
        fill="var(--bkms-success-2)"
        :height="16"
        :width="16"
      />
      <UnderLineTips
        v-if="item.helpTooltip"
        class="perm-view-label leading-[18px] pb-[1px] truncate cursor-help"
        :description="item.helpTooltip"
        ext-cls="whitespace-pre-line"
      >
        {{ $t(item.title) }}
      </UnderLineTips>
      <span
        v-else
        class="perm-view-label leading-[18px] pb-[1px] truncate"
      >
        {{ $t(item.title) }}
      </span>
    </span>
  </div>
</template>

<script setup lang="ts">
  import { Done } from 'bkui-vue/lib/icon';
  import UnderLineTips from '~/components/under-line-tips.vue';

  /** 只读权限项：权限 key、展示名与说明 Tooltip */
  export interface ViewPermissionItem {
    helpTooltip: string;
    key: string;
    title: string;
  }

  defineProps<{
    items: ViewPermissionItem[];
  }>();
</script>
