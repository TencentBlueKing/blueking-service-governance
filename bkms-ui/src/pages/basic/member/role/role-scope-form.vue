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
  <!-- 顶部范围配置：应用范围（全部应用 / 指定应用） + 生效环境（纵向 3 行：全部环境 / 按环境类型 / 指定环境） -->
  <Form.FormItem
    class="label-error-item"
    :label="$t('应用范围')"
    required
  >
    <template #labelAppend>
      <span
        v-if="appError"
        class="label-error"
        >{{ appError }}</span
      >
    </template>

    <div class="scope-radios w-full">
      <Radio.Group
        :model-value="model.appMode"
        @change="handleAppModeChange"
      >
        <Radio label="all">
          {{ $t('全部应用') }}
          <!-- 全角括号自带半字空白，不再额外加间距 -->
          <span class="ml-0 text-[12px] font-normal leading-[20px] bkms-text-secondary"
            >（{{ $t('所有应用都生效，包括新增的应用也会生效') }}）</span
          >
        </Radio>
        <Radio label="apps">{{ $t('指定应用') }}</Radio>
        <Select
          v-if="model.appMode === 'apps'"
          collapse-tags
          filterable
          :model-value="model.appIDs"
          multiple
          multiple-mode="tag"
          :placeholder="$t('选择应用')"
          @change="handleAppIDsChange"
        >
          <Select.Option
            v-for="app in appList"
            :id="app.id"
            :key="app.id"
            :name="app.displayName || app.name"
          />
        </Select>
      </Radio.Group>
    </div>
  </Form.FormItem>

  <Form.FormItem
    class="label-error-item"
    :label="$t('生效环境')"
    required
  >
    <template #labelAppend>
      <span
        v-if="envError"
        class="label-error"
        >{{ envError }}</span
      >
    </template>

    <div class="scope-radios w-full">
      <Radio.Group
        :model-value="model.envMode"
        @change="handleEnvModeChange"
      >
        <Radio label="all">
          {{ $t('全部环境') }}
          <span class="ml-0 text-[12px] font-normal leading-[20px] bkms-text-secondary"
            >（{{ $t('所有环境都生效，包括新增的环境也会生效') }}）</span
          >
        </Radio>
        <Radio label="types">
          {{ $t('按环境类型') }}
          <span class="ml-0 text-[12px] font-normal leading-[20px] bkms-text-secondary"
            >（{{ $t('针对所选环境类型生效，该类型下新增环境也会生效') }}）</span
          >
        </Radio>
        <div
          v-if="model.envMode === 'types'"
          class="env-type-panel box-border px-[16px] py-[10px] bkms-bg-page rounded-bkms-card"
        >
          <Checkbox.Group
            class="flex flex-wrap items-center gap-x-[24px] gap-y-[8px]"
            :model-value="model.envTypes"
            @change="handleEnvTypesChange"
          >
            <Checkbox
              v-for="option in envTypeOptions"
              :key="option.value"
              :label="option.value"
            >
              <Tag
                :class="[envTypeTagClassMap[option.value], 'cursor-pointer']"
                @click="toggleEnvType(option.value)"
              >
                {{ option.label }}
              </Tag>
            </Checkbox>
          </Checkbox.Group>
        </div>
        <Radio label="envs">{{ $t('指定环境') }}</Radio>
        <EnvGroupSelector
          v-if="model.envMode === 'envs'"
          :env-list="standardEnvList"
          :model-value="model.envIDs"
          value-key="id"
          @update:model-value="handleEnvIDsChange"
        />
      </Radio.Group>
    </div>
  </Form.FormItem>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue';

  import { Checkbox, Form, Radio, Select, Tag } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { envTypeMap, envTypeTagClassMap } from '~/composables/use-env-manager';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type { AppScopeMode, EnvScopeMode } from '~/pages/basic/member/core/scope-rules';

  const { t } = useI18n();

  /** 生效范围表单草稿结构 */
  interface ScopeDraft {
    appIDs: string[];
    appMode: AppScopeMode;
    envIDs: string[];
    envMode: EnvScopeMode;
    envTypes: string[];
    /** 历史角色里既无 id、按 name 也查不到的环境名，需要提示用户重新选择 */
    unresolvedEnvNames?: string[];
  }

  /** 生效范围表单双向绑定值 */
  const model = defineModel<ScopeDraft>({ required: true });
  const props = withDefaults(
    defineProps<{
      appList: AppInfoOutputObj[];
      envList?: EnvOutput[];
    }>(),
    {
      envList: () => [],
    },
  );

  /** 同步已选应用 id 列表 */
  function handleAppIDsChange(value: unknown) {
    model.value.appIDs = toStringList(value);
  }

  /** 切换应用范围模式，并在切换时清理对应无效选择 */
  function handleAppModeChange(value: unknown) {
    if (value === 'apps') {
      model.value.appMode = 'apps';
    } else {
      model.value.appMode = 'all';
      model.value.appIDs = [];
    }
  }

  /** 同步已选指定环境 id，用户重新选择后清除历史无法识别项 */
  function handleEnvIDsChange(value: unknown) {
    model.value.envIDs = toStringList(value);
    model.value.unresolvedEnvNames = [];
  }

  /** 切换环境范围模式 */
  function handleEnvModeChange(value: unknown) {
    model.value.envMode = value === 'types' || value === 'envs' ? value : 'all';
  }

  /** 同步已选环境类型 */
  function handleEnvTypesChange(value: unknown) {
    model.value.envTypes = toStringList(value);
  }

  /** bkui Tag 的 click 里调了 preventDefault，label 激活 checkbox 的默认行为被吞掉，点 Tag 需手动切换 */
  function toggleEnvType(value: string) {
    model.value.envTypes = model.value.envTypes.includes(value)
      ? model.value.envTypes.filter(item => item !== value)
      : [...model.value.envTypes, value];
  }

  /** 把组件返回值统一转成字符串数组 */
  function toStringList(value: unknown) {
    return Array.isArray(value) ? value.map(String) : [];
  }

  /** 环境类型单选项列表 */
  const envTypeOptions = computed(() =>
    Object.entries(envTypeMap).map(([value, config]) => ({ label: config.name, value })),
  );

  /** 角色范围只认空间级标准环境，特性环境随应用走，不在这里选 */
  const standardEnvList = computed(() => props.envList.filter(env => env.kind !== 'feature'));

  /** 点过一次提交才显示校验，之后随选择实时消失 */
  const showErrors = ref(false);

  /** 应用范围校验不通过：指定应用时至少选择一个应用 */
  const appInvalid = computed(() => model.value.appMode === 'apps' && model.value.appIDs.length === 0);
  /** 环境范围校验不通过：按类型/指定环境时至少选择一项，且不能存在无法识别的历史环境 */
  const envInvalid = computed(
    () =>
      (model.value.envMode === 'types' && model.value.envTypes.length === 0) ||
      (model.value.envMode === 'envs' &&
        (model.value.envIDs.length === 0 || (model.value.unresolvedEnvNames?.length ?? 0) > 0)),
  );

  /** 应用范围校验错误提示 */
  const appError = computed(() => (showErrors.value && appInvalid.value ? t('应用不能为空，请选择') : ''));
  /** 环境范围校验错误提示 */
  const envError = computed(() => {
    if (!showErrors.value || !envInvalid.value) return '';
    if (model.value.envMode === 'types') return t('环境类型不能为空，请选择');
    if (model.value.unresolvedEnvNames?.length) {
      return t('以下环境已不存在或无法识别：{0}，请重新选择', [model.value.unresolvedEnvNames.join(t('、'))]);
    }
    return t('环境不能为空，请选择');
  });

  /** 清空应用与环境范围的校验状态 */
  function clearValidate() {
    showErrors.value = false;
  }

  /** 校验生效范围是否完整 */
  function validate() {
    showErrors.value = true;
    return !appInvalid.value && !envInvalid.value;
  }

  defineExpose({ clearValidate, validate });
</script>

<style lang="postcss" scoped>
  /* 竖排。行高 22px，选项间距 8px */
  .scope-radios :deep(.bk-radio-group) {
    display: flex;
    flex-direction: column;
    row-gap: 8px;
    align-items: stretch;
    width: 100%;
  }

  .scope-radios :deep(.bk-radio) {
    align-self: flex-start;
    height: 22px;
    line-height: 22px;
  }

  .scope-radios :deep(.bk-radio-label) {
    line-height: 22px;
  }

  .scope-radios :deep(.bk-radio ~ .bk-radio) {
    margin-left: 0;
  }

  .env-type-panel :deep(.bk-checkbox) {
    height: 22px;
    margin: 0;
    line-height: 22px;
  }
</style>
