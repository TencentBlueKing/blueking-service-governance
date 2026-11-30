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
  <button
    class="select-bottom-action-item flex h-full min-h-[40px] w-full flex-1 cursor-pointer items-center justify-center gap-[6px] bkms-text-body text-[12px] transition-colors hover:bg-bkms-neutral-7 active:bg-bkms-neutral-6"
    type="button"
    @click="emit('click', $event)"
  >
    <template v-if="$slots.create">
      <i class="bkms-icon bkms-icon-plus-circle text-[14px]"></i>
      <slot name="create"></slot>
    </template>
    <slot></slot>
  </button>
</template>

<script lang="ts" setup>
  interface IEmits {
    (e: 'click', event: MouseEvent): void;
  }

  const emit = defineEmits<IEmits>();
</script>
