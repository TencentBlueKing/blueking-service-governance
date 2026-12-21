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
  分隔文本溢出列表：把一组名称按分隔符拼成一段文案，放不下时尾部显示「... +N」，弹层展示剩余项。
  与 MoreTag 的区别：MoreTag 面向一组独立 Tag 的溢出，逐项保留完整项；本组件把各项渲染为以「、」连接的内联文本片段，
  不保留每个名称的独立 Tag 形态，溢出后追加省略号和 +N 文本，内部复用 MoreTag 的宽度测量与溢出逻辑。
-->
<template>
  <MoreTag
    class="text-list-overflow relative inline-flex min-w-0 max-w-full !w-auto !gap-0"
    :data="items"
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
    <template #more-content="{ items: remainingItems }">
      <span class="whitespace-nowrap">{{ remainingItems.join($t('、')) }}</span>
    </template>
  </MoreTag>
</template>

<script setup lang="ts">
  import { Tag } from 'bkui-vue';
  import MoreTag from '~/components/more-tag.vue';

  defineProps<{
    fitContent?: string;
    items: string[];
    prefix: string;
  }>();
</script>
