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
  <div class="select-bottom-action-item flex h-full min-h-[40px] flex-1">
    <button
      class="flex h-full w-full flex-1 cursor-pointer items-center justify-center gap-[6px] bkms-text-body text-[12px] transition-colors hover:bg-bkms-neutral-7 active:bg-bkms-neutral-6"
      type="button"
      @click="emit('click', $event)"
    >
      <template v-if="$slots.create">
        <i class="bkms-icon bkms-icon-plus-circle text-[14px]"></i>
        <slot name="create"></slot>
      </template>
      <slot></slot>
    </button>
    <template v-if="refreshing !== undefined">
      <div class="my-auto h-[14px] w-px shrink-0 bg-bkms-neutral-5"></div>
      <button
        :aria-label="t('刷新')"
        class="flex h-full w-[40px] shrink-0 cursor-pointer items-center justify-center bkms-text-body transition-colors hover:bg-bkms-neutral-7 active:bg-bkms-neutral-6"
        type="button"
        @click.stop="emit('refresh')"
      >
        <div
          v-if="refreshing"
          class="flex h-[14px] w-[14px] shrink-0 items-center justify-center overflow-hidden"
        >
          <Loading
            :loading="true"
            mode="spin"
            theme="primary"
            size="small"
            class="scale-[0.4375]"
          />
        </div>
        <RightTurnLine
          v-else
          class="text-[14px]"
        />
      </button>
    </template>
  </div>
</template>

<script lang="ts" setup>
  import { Loading } from 'bkui-vue';
  import { RightTurnLine } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';

  interface IProps {
    /** 不传则不渲染刷新按钮；传入后按布尔值在刷新 icon 与 loading 间切换 */
    refreshing?: boolean;
  }

  interface IEmits {
    (e: 'click', event: MouseEvent): void;
    (e: 'refresh'): void;
  }

  // Boolean prop 缺失时 Vue 会补 false，显式 default: undefined 才能让「不传」与「传 false」区分开
  withDefaults(defineProps<IProps>(), { refreshing: undefined });
  const emit = defineEmits<IEmits>();
  const { t } = useI18n();
</script>
