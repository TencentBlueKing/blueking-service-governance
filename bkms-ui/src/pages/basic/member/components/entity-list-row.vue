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
    :class="[
      'group flex items-center justify-between px-[16px] cursor-pointer',
      divided ? 'border-b-[1px] border-b-bkms-neutral-6 h-[36px]' : 'min-h-[36px] py-[4px]',
      active ? 'bg-bkms-brand-6 bkms-text-brand' : 'bkms-text-body',
      { 'hover:bg-bkms-neutral-6': !active },
    ]"
    @click="emits('select')"
  >
    <div class="flex items-center flex-1 min-w-0">
      <slot></slot>
    </div>
    <span
      v-if="count !== undefined"
      :class="[
        'text-[12px] px-[8px] rounded-bkms-control shrink-0',
        active ? 'bg-bkms-brand-2 bkms-text-inverse' : 'bkms-text-body bg-bkms-neutral-6',
        { 'group-hover:hidden': Boolean($slots.actions) },
      ]"
      >{{ count }}</span
    >
    <div
      v-if="$slots.actions"
      class="hidden shrink-0 items-center group-hover:flex"
      @click.stop
    >
      <slot name="actions"></slot>
    </div>
  </div>
</template>

<script setup lang="ts">
  withDefaults(
    defineProps<{
      active: boolean;
      count?: number;
      divided?: boolean;
    }>(),
    {
      divided: false,
    },
  );

  const emits = defineEmits<{
    select: [];
  }>();
</script>
