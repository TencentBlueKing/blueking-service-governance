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
  <div class="flex items-center">
    <template v-if="!isShow">
      <div class="flex-1 font-mono tracking-wider">{{ placeholder }}</div>
      <span v-bk-tooltips="{ content: disabledTip, disabled: !disabled }">
        <Eye
          class="ml-[4px]"
          :class="disabled ? 'cursor-not-allowed opacity-40' : 'cursor-pointer hover:bkms-text-brand'"
          :fill="iconFill"
          @click="handleToggle"
        />
      </span>
    </template>
    <template v-else>
      <span class="bkms-text-title">{{ value || emptyValuePlaceholder }}</span>
      <Unvisible
        class="ml-[4px] cursor-pointer hover:bkms-text-brand"
        :fill="iconFill"
        @click="handleToggle"
      />
    </template>
  </div>
</template>

<script lang="ts" setup>
  import { ref, watch } from 'vue';

  import { Eye, Unvisible } from 'bkui-vue/lib/icon';

  interface IProps {
    /** 展开前执行的异步校验；返回 false 时保持掩码，用于凭据按需获取 */
    beforeShow?: () => Promise<boolean>;
    disabled?: boolean;
    disabledTip?: string;
    emptyValuePlaceholder?: string;
    iconFill?: string;
    placeholder?: string;
    showValue?: boolean;
    value: string;
  }

  const props = withDefaults(defineProps<IProps>(), {
    disabled: false,
    disabledTip: '',
    showValue: false,
    placeholder: '********',
    emptyValuePlaceholder: '--',
    /* 与操作图标规范色一致：Neutral/4，不用遗留 MagicBox 灰 */
    iconFill: 'var(--bkms-neutral-4)',
  });
  const emit = defineEmits(['toggle']);

  const isShow = ref(false);
  const isChecking = ref(false);

  const handleToggle = async () => {
    if (props.disabled || isChecking.value) return;

    if (isShow.value) {
      isShow.value = false;
      emit('toggle', false);
      return;
    }

    if (props.beforeShow) {
      isChecking.value = true;
      try {
        if (!(await props.beforeShow())) return;
      } finally {
        isChecking.value = false;
      }
    }

    isShow.value = true;
    emit('toggle', true);
  };

  watch(
    () => props.showValue,
    newVal => {
      isShow.value = newVal;
    },
  );

  watch(
    () => props.disabled,
    disabled => {
      if (disabled) isShow.value = false;
    },
  );
</script>
