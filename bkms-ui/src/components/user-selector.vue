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
  <div :class="['user-selector-wrapper', { 'cursor-not-allowed': attrs.disabled }]">
    <BkUserSelector
      ref="bkSelectorRef"
      v-model="internalValue"
      :api-base-url="bkUserApiUrl"
      :current-user-id="currentUserId"
      :tenant-id="resolvedTenantId"
      v-bind="$attrs"
    />
    <Close
      v-if="showClearBtn"
      class="user-selector-clear-btn"
      @click="handleClear"
    />
  </div>
</template>

<script lang="ts" setup>
  import { computed, nextTick, ref, useAttrs, watch } from 'vue';

  import BkUserSelector from '@blueking/bk-user-selector';
  import { useFormItem } from 'bkui-vue/lib/form';
  import { Close } from 'bkui-vue/lib/icon';
  import { getBkUserApiUrl } from '~/common/bk-user-api';
  import { useUserStore } from '~/stores/user';

  import '@blueking/bk-user-selector/vue3/vue3.css';

  defineOptions({ inheritAttrs: false });

  interface Props {
    /** 是否显示清空按钮，仅在多选模式下生效 */
    clearable?: boolean;
    /** 快捷选中"我"时需要填写 */
    currentUserId?: string;
    modelValue?: string[];
    // 租户 ID
    tenantId?: string;
  }

  const props = withDefaults(defineProps<Props>(), {
    modelValue: () => [],
    currentUserId: '',
    clearable: false,
  });

  const userStore = useUserStore();
  const resolvedTenantId = computed(() => props.tenantId || userStore.tenantId || 'default');
  const bkUserApiUrl = getBkUserApiUrl();

  const emit = defineEmits<{
    'update:modelValue': [value: string[]];
  }>();

  const attrs = useAttrs();
  const bkSelectorRef = ref<{ focus: () => void }>();
  const formItem = useFormItem();

  /**
   * 第三方选择器不会通知外层 FormItem，选上人后手动按 change 重新校验，让报错消失。
   * 清空时不校验：表单重置也会清空，否则一打开抽屉就报错；空值留到提交时再拦。
   */
  watch(
    () => props.modelValue,
    value => {
      if (value?.length) void nextTick(() => formItem?.validate?.('change'));
    },
    { deep: true },
  );

  /** 打开选择器：走库暴露的 focus（置 isFocused 后聚焦输入框），只聚焦 DOM 不会展开下拉 */
  function focus() {
    bkSelectorRef.value?.focus();
  }

  defineExpose({ focus });

  /** 判断是否为多选模式 */
  const isMultiple = () => (attrs as Record<string, unknown>).multiple !== false;

  /** 是否显示清空按钮：clearable 开启且处于多选模式且有已选值 */
  const showClearBtn = computed(
    () => props.clearable && !attrs.disabled && isMultiple() && (props.modelValue ?? []).length > 0,
  );

  /** 清空已选用户 */
  const handleClear = () => {
    emit('update:modelValue', []);
  };

  /**
   * 处理单选/多选的数据格式转换
   * 统一对外暴露数组格式，内部根据模式转换
   */
  const internalValue = computed({
    get: () => {
      const value = props.modelValue ?? [];
      // 单选模式：返回第一个元素/多选模式：返回数组
      return !isMultiple() && value.length > 0 ? value[0] : value;
    },
    set: (value: string | string[]) => {
      // 统一转换为数组格式后 emit
      const arrayValue = Array.isArray(value) ? value : value ? [value] : [];
      emit('update:modelValue', arrayValue);
    },
  });
</script>
<style lang="postcss" scoped>
  .bk-user-selector {
    height: unset !important;
  }

  /* 设计稿标签高度 22px：用户标签和「+N」溢出标签都要压；库内 .user-tag 写死 24px，
     带 wrapper 提高优先级才压得过 .user-tag[data-v-*] */
  .user-selector-wrapper :deep(.bk-tag) {
    height: 22px;
  }

  .user-selector-wrapper {
    position: relative;
  }

  :deep(.tags-container.focused) {
    position: relative;
    z-index: 999;
    height: auto;
    max-height: none;
    overflow: visible;
  }

  /* 下拉面板依赖容器的 overflow 不被裁剪，限高只能落在标签列表上 */
  :deep(.tags-container.focused .tag-list) {
    max-height: 96px;
    overflow-y: auto;
  }

  .user-selector-clear-btn {
    position: absolute;
    top: 50%;
    right: 6px;
    z-index: 9999;
    color: var(--bkms-text-disabled);
    cursor: pointer;
    opacity: 0;
    transform: translateY(-50%);
    transition: opacity 0.2s ease;
  }

  .user-selector-clear-btn:hover {
    color: var(--bkms-text-secondary);
  }

  .user-selector-wrapper:hover .user-selector-clear-btn {
    opacity: 1;
  }
</style>
