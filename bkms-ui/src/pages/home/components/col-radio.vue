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
  <Radio.Group
    v-model="modelValue"
    class="col-radio-group text-[12px]"
    :with-validate="false"
    @change="handleChange"
  >
    <template
      v-for="item in data"
      :key="item.value"
    >
      <Radio
        class="col-radio-item"
        :label="item.value"
      >
        <!-- 标题一行、tips 下一行，圆点与首行标题对齐，避免英文长文案挤变形 -->
        <span class="col-radio-content">
          <span class="col-radio-name">
            <span>{{ item.name }}</span>
            <i
              v-if="!item.isHideIcon"
              class="bkms-icon bkms-icon-warning-circle text-[14px] bkms-text-secondary"
            ></i>
          </span>
          <span
            v-if="item?.tips"
            class="col-radio-tips"
          >
            {{ item.tips }}
          </span>
        </span>
      </Radio>
      <slot
        v-if="item.value === modelValue"
        name="current"
      >
      </slot>
    </template>
  </Radio.Group>
</template>

<script lang="ts" setup>
  import { Radio } from 'bkui-vue';
  interface IProps {
    data: {
      isHideIcon?: boolean;
      name: string;
      tips?: string;
      value: string;
    }[];
  }
  const modelValue = defineModel<string>('modelValue');
  defineProps<IProps>();
  const emit = defineEmits(['change']);
  function handleChange(val: string) {
    emit('change', val);
  }
</script>

<style lang="postcss" scoped>
  .col-radio-group {
    display: flex;
    flex-direction: column;
    gap: 12px;
    width: 100%;
  }

  .col-radio-item {
    margin-left: 0 !important;
    height: auto;
    align-items: flex-start;
    white-space: normal;
    max-width: 100%;
  }

  /* 纵向列表取消 bkui 默认的兄弟项左间距，否则英文场景会错位/挤压 */
  .col-radio-group :deep(.bk-radio ~ .bk-radio) {
    margin-left: 0;
  }

  .col-radio-group :deep(.bk-radio-input) {
    flex-shrink: 0;
    width: 16px;
    height: 16px;
    min-width: 16px;
    min-height: 16px;
    margin-top: 2px; /* 与 20px 行高的首行文字光学对齐 */
  }

  .col-radio-group :deep(.bk-radio-label) {
    display: block;
    min-width: 0;
    flex: 1;
    margin-left: 6px;
    font-size: 12px;
    line-height: 20px;
    white-space: normal;
  }

  .col-radio-content {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .col-radio-name {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--bkms-text-body);
  }

  .col-radio-tips {
    color: var(--bkms-text-secondary);
    word-break: break-word;
    overflow-wrap: anywhere;
  }
</style>
