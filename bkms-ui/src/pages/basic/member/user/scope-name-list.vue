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
  <MoreTag
    class="scope-name-list relative inline-flex min-w-0 max-w-full !w-auto !gap-0"
    :data="names"
    :fit-content="fitContent"
    :gap="0"
    :more-tag-width="40"
    :popover-theme="'dark'"
  >
    <template #default="{ item, index }">
      <span class="whitespace-nowrap">{{ (index === 0 ? prefix : $t('、')) + item }}</span>
    </template>
    <template #more-trigger="{ count }">
      <span class="flex items-center shrink-0">
        <span>...</span>
        <Tag
          class="ml-[4px] shrink-0"
          size="small"
        >
          +{{ count }}
        </Tag>
      </span>
    </template>
    <template #more-content="{ items }">
      <span class="whitespace-nowrap">{{ items.join($t('、')) }}</span>
    </template>
  </MoreTag>
</template>

<script setup lang="ts">
  import { Tag } from 'bkui-vue';
  import MoreTag from '~/components/more-tag.vue';

  defineProps<{
    fitContent?: string;
    names: string[];
    prefix: string;
  }>();
</script>
