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
  <div class="border bkms-line-default rounded-bkms-card bkms-bg-card overflow-hidden">
    <div
      class="flex flex-wrap items-center justify-between px-[16px] py-[8px] bkms-bg-head text-[12px]"
      :class="
        collapsible
          ? ['gap-[8px] cursor-pointer select-none', { 'border-b bkms-line-default': expanded }]
          : ['gap-[6px]', 'border-b bkms-line-default']
      "
      @click="toggleExpanded"
    >
      <div class="flex flex-wrap items-center gap-[6px] min-w-0">
        <AngleDownFill
          v-if="collapsible"
          class="transition-transform bkms-text-secondary shrink-0"
          :class="expanded ? 'rotate-180' : 'rotate-90'"
          :height="16"
          :width="16"
        />
        <span class="font-bold bkms-text-title">{{ title }}</span>
        <slot name="title-extra" />
      </div>
      <slot name="right" />
    </div>
    <slot v-if="!collapsible" />
    <div
      v-else
      v-show="expanded"
    >
      <slot />
    </div>
  </div>
</template>

<script setup lang="ts">
  import { AngleDownFill } from 'bkui-vue/lib/icon';

  const props = withDefaults(
    defineProps<{
      collapsible?: boolean;
      title: string;
    }>(),
    {
      collapsible: false,
    },
  );

  const expanded = defineModel<boolean>('expanded', { default: true });

  function toggleExpanded() {
    if (!props.collapsible) return;
    expanded.value = !expanded.value;
  }
</script>
