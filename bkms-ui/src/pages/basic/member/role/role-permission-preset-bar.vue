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
  <div class="flex flex-wrap items-center gap-[8px] mb-[12px]">
    <span class="text-[12px] bkms-text-secondary">{{ $t('常用预设') }}：</span>
    <Button
      v-for="preset in presets"
      :key="preset.id"
      v-bk-tooltips="{
        content: preset.disabledTip,
        disabled: !preset.disabled || !preset.disabledTip,
      }"
      class="preset-btn"
      :class="{
        'is-preset-active': preset.active,
        'is-preset-disabled': preset.disabled,
      }"
      :data-active="preset.active ? 'true' : 'false'"
      :disabled="preset.disabled"
      :selected="preset.active"
      size="small"
      @click="!preset.disabled && emits('apply', preset.effectiveKeys)"
    >
      {{ $t(preset.label) }}
    </Button>
  </div>
</template>

<script setup lang="ts">
  import { Button } from 'bkui-vue';

  /** 预设按钮展示项：激活/禁用状态、禁用原因与生效权限 key */
  export interface PermissionPresetItem {
    active: boolean;
    disabled: boolean;
    disabledTip: string;
    effectiveKeys: string[];
    id: string;
    label: string;
  }

  defineProps<{
    presets: PermissionPresetItem[];
  }>();

  const emits = defineEmits<{
    apply: [keys: string[]];
  }>();
</script>

<style lang="postcss" scoped>
  .preset-btn.bk-button {
    height: 28px;
    padding: 0 12px;
    font-size: 12px;
    line-height: 26px;
    color: var(--bkms-text-body);
    background-color: var(--bkms-neutral-6);
    border-color: transparent;
  }

  .preset-btn.bk-button:hover:not(.is-disabled, .is-preset-active) {
    color: var(--bkms-text-brand);
    background-color: var(--bkms-bg-active);
    border-color: transparent;
  }

  .preset-btn.bk-button.is-preset-active,
  .preset-btn.bk-button.is-preset-active:hover,
  .preset-btn.bk-button.is-preset-active:active,
  .preset-btn.bk-button.is-selected {
    font-weight: 500;
    color: var(--bkms-text-brand);
    background-color: var(--bkms-bg-active);
    border-color: transparent;
  }

  .preset-btn.bk-button.is-preset-disabled,
  .preset-btn.bk-button.is-disabled {
    color: var(--bkms-text-disabled);
    cursor: not-allowed;
    background-color: var(--bkms-bg-head);
    border-color: var(--bkms-line-default);
  }
</style>
