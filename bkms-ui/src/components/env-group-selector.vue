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
  <div class="grid grid-cols-[repeat(4,minmax(0,1fr))] gap-[12px]">
    <div
      v-for="group in groupedEnvList"
      :key="group.type"
      :aria-label="group.label"
      class="min-w-0"
      role="group"
    >
      <div
        :class="[
          'env-group-row min-h-[32px] grid grid-cols-[minmax(0,1fr)_auto_16px] items-center gap-x-[8px] px-[12px] py-[4px]',
          envTypeTagClassMap[group.type],
        ]"
      >
        <span class="min-w-0 truncate text-[12px] font-bold leading-[20px]">
          {{ group.label }}
        </span>
        <span
          v-if="!isEnglish"
          class="justify-self-end text-[12px] bkms-text-body whitespace-nowrap"
        >
          {{ $t('全选') }}
        </span>
        <span
          v-else
          aria-hidden="true"
        ></span>
        <Checkbox
          v-bk-tooltips="{ content: $t('全选'), disabled: !isEnglish }"
          class="env-group-checkbox justify-self-end shrink-0 bkms-bg-card"
          :disabled="props.disabled || getGroupEnvValues(group.envs).length === 0"
          :indeterminate="isGroupIndeterminate(group.envs)"
          :model-value="isGroupAllSelected(group.envs)"
          @change="handleGroupSelectAll(group.envs, $event)"
          @click.stop
        />
      </div>
      <div class="flex flex-col gap-[4px] mt-[4px]">
        <div
          v-for="env in group.envs"
          :key="env.id || env.name"
          v-bk-tooltips="{
            content: getCustomDisabledReason(env),
            disabled: !getCustomDisabledReason(env),
            placement: 'bottom',
          }"
          class="env-group-row h-[32px] grid grid-cols-[minmax(0,1fr)_auto_16px] items-center gap-x-[8px] px-[12px] bkms-bg-page cursor-pointer"
          :class="isEnvDisplayDisabled(env) ? 'opacity-60 cursor-not-allowed' : ''"
          @click="handleEnvItemClick(env)"
        >
          <div class="flex min-w-0 items-center">
            <ColorIcon
              v-if="props.showDeployIcon"
              class="shrink-0 mr-[8px]"
              :icon="getEnvStatusIcon(env)"
              :size="14"
            />
            <span
              class="min-w-0 truncate text-[12px] bkms-text-body"
              :title="env.displayName || env.name"
            >
              {{ env.displayName || env.name || '--' }}
            </span>
            <Tag
              v-if="isFeatureEnv(env)"
              class="bg-bkms-cyan-6 text-bkms-cyan-2 ml-[6px] shrink-0"
              size="small"
            >
              {{ $t('特性') }}
            </Tag>
          </div>
          <span aria-hidden="true"></span>
          <div
            class="flex justify-end"
            @click.stop
          >
            <Checkbox
              class="env-group-checkbox shrink-0 bkms-bg-card"
              :disabled="
                props.disabled ||
                !!getCustomDisabledReason(env) ||
                (!isEnvSelected(env) && isEnvStatusDisabled(env)) ||
                !getEnvValue(env)
              "
              :model-value="isEnvSelected(env)"
              @change="handleEnvSelect(env, $event)"
            />
          </div>
        </div>
        <div
          v-if="group.envs.length === 0"
          class="h-[40px] flex items-center justify-center bkms-bg-page text-[12px] bkms-text-secondary"
        >
          {{ $t('暂无数据') }}
        </div>
      </div>
    </div>
  </div>
</template>

<script lang="ts" setup>
  import { computed, ref, watch } from 'vue';

  import { Checkbox, Tag } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { AppService } from '~/api/modules/v1/app';
  import ColorIcon from '~/components/color-icon.vue';
  import { useDeployStatusMap } from '~/composables/use-deploy-status';
  import { envTypeTagClassMap } from '~/composables/use-env-manager';
  import { useLanguage } from '~/composables/use-language';
  import { useAppDetail } from '~/stores/app-detail';

  import type { AppDeployedEnvOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';

  const props = withDefaults(
    defineProps<{
      /** 外部提供的部署状态（包括空数组）；未提供时按需自行请求 */
      deployStatuses?: AppDeployedEnvOutputObj[];
      /** 整体禁用（只读态） */
      disabled?: boolean;
      /** 这些状态的环境不可勾选且不计入全选，如 ['NotReady'] */
      disabledStatuses?: string[];
      envList: EnvOutput[];
      /** 返回环境的业务禁用原因；有返回值时环境不可选择并展示提示 */
      getEnvDisabledReason?: (env: EnvOutput) => string | undefined;
      /** 是否显示环境部署状态图标；开启且未提供部署状态时才自行请求 */
      showDeployIcon?: boolean;
      /** v-model 值的来源字段：name（默认，兼容现有调用方）或 id */
      valueKey?: 'id' | 'name';
    }>(),
    {
      disabled: false,
      disabledStatuses: () => [],
      showDeployIcon: false,
      valueKey: 'name',
    },
  );

  const modelValue = defineModel<string[]>({ default: () => [] });
  const { t } = useI18n();
  const { isEnglish } = useLanguage();
  const { getDeployStatusInfo } = useDeployStatusMap();
  const appDetailStore = useAppDetail();
  const FEATURE_ENV_KIND = 'feature';

  const fetchedDeployStatuses = ref<AppDeployedEnvOutputObj[]>([]);
  /** 优先使用外部状态，按环境 ID 和名称派生索引。 */
  const appDeployStatusMap = computed(() => {
    const byID = new Map<string, AppDeployedEnvOutputObj>();
    const byName = new Map<string, AppDeployedEnvOutputObj>();
    (props.deployStatuses ?? fetchedDeployStatuses.value).forEach(status => {
      if (status.id) byID.set(status.id, status);
      if (status.name) byName.set(status.name, status);
    });
    return { byID, byName };
  });
  let deployStatusesRequest = 0;

  /** 获取当前应用在各环境的部署状态 */
  async function fetchDeployStatuses(appID: string) {
    const requestToken = ++deployStatusesRequest;
    const res = await AppService.getAppDeployStatuses({ appID }).catch(() => []);
    if (
      requestToken !== deployStatusesRequest ||
      appID !== appDetailStore.appID ||
      !props.showDeployIcon ||
      props.deployStatuses !== undefined
    )
      return;
    fetchedDeployStatuses.value = (res || []) as AppDeployedEnvOutputObj[];
  }

  function getEnvDeployStatus(env: EnvOutput) {
    const { byID, byName } = appDeployStatusMap.value;
    return (env.id ? byID.get(env.id) : undefined) || (env.name ? byName.get(env.name) : undefined);
  }

  /** 未提供外部状态时，保持开启图标且存在 appID 才请求的行为。 */
  watch(
    () => [props.showDeployIcon, appDetailStore.appID, props.deployStatuses !== undefined] as const,
    ([showDeployIcon, appID, hasDeployStatuses]) => {
      if (showDeployIcon && appID && !hasDeployStatuses) {
        fetchDeployStatuses(appID);
      } else {
        deployStatusesRequest += 1;
        fetchedDeployStatuses.value = [];
      }
    },
    { immediate: true },
  );

  /** 根据环境获取部署状态对应的 ColorIcon 图标名（与 env-select-panel.vue 保持一致） */
  function getEnvStatusIcon(env: EnvOutput): string {
    const deployStatus = getEnvDeployStatus(env)?.deployStatus;
    if (!deployStatus) return 'status-unknown';
    return getDeployStatusInfo(appDetailStore.appType || null, deployStatus).icon || 'status-unknown';
  }

  // 组件可用环境分组展示顺序
  const envTypeOrder = ['development', 'test', 'staging', 'production'] as const;
  // 环境分组类型，约束分组配置必须覆盖所有展示类型
  type EnvType = (typeof envTypeOrder)[number];

  // 四列面板英文用短标签，避免与全选控件抢宽度
  const envTypePanelMap = computed<Record<EnvType, { label: string }>>(() => ({
    development: {
      label: isEnglish.value ? 'Dev' : t('开发'),
    },
    test: {
      label: isEnglish.value ? 'Test' : t('测试'),
    },
    staging: {
      label: isEnglish.value ? 'Staging' : t('预发布'),
    },
    production: {
      label: isEnglish.value ? 'Prod' : t('生产'),
    },
  }));

  // 按环境类型将接口返回的环境列表归组，用于模板四列展示
  const groupedEnvList = computed(() =>
    envTypeOrder.map(type => ({
      type,
      ...envTypePanelMap.value[type],
      envs: props.envList.filter(env => env.type === type),
    })),
  );

  /** 获取业务层传入的环境禁用原因。 */
  function getCustomDisabledReason(env: EnvOutput) {
    return props.getEnvDisabledReason?.(env) || '';
  }

  /** 环境对应的 v-model 值 */
  function getEnvValue(env: EnvOutput): string | undefined {
    return props.valueKey === 'id' ? env.id : env.name;
  }

  // 获取分组内可用于提交的环境值列表（排除禁用状态）
  function getGroupEnvValues(envs: EnvOutput[]) {
    return envs
      .filter(env => !isEnvSelectionDisabled(env))
      .map(env => getEnvValue(env))
      .filter((value): value is string => !!value);
  }

  // 点击环境条目时切换勾选状态
  function handleEnvItemClick(env: EnvOutput) {
    if (props.disabled || !getEnvValue(env)) return;
    // 业务规则禁用的环境始终不可操作；状态禁用的环境保持原有“已选可取消”行为
    if (getCustomDisabledReason(env) || (isEnvStatusDisabled(env) && !isEnvSelected(env))) return;
    handleEnvSelect(env, !isEnvSelected(env));
  }

  // 切换单个环境勾选状态，并同步到 v-model
  function handleEnvSelect(env: EnvOutput, checked: boolean) {
    const envValue = getEnvValue(env);
    if (!envValue) return;
    if (getCustomDisabledReason(env) || (checked && isEnvStatusDisabled(env))) return;
    const selectedValues = modelValue.value || [];
    if (checked) {
      modelValue.value = selectedValues.includes(envValue) ? selectedValues : [...selectedValues, envValue];
      return;
    }

    modelValue.value = selectedValues.filter(value => value !== envValue);
  }

  // 切换分组全选状态，只影响当前分组内的环境
  function handleGroupSelectAll(envs: EnvOutput[], checked: boolean) {
    if (props.disabled) return;
    const groupEnvValues = getGroupEnvValues(envs);
    const selectedValues = modelValue.value || [];
    if (checked) {
      modelValue.value = [...new Set([...selectedValues, ...groupEnvValues])];
      return;
    }

    const groupEnvValueSet = new Set(groupEnvValues);
    modelValue.value = selectedValues.filter(value => !groupEnvValueSet.has(value));
  }

  /** 环境是否需要展示禁用样式。 */
  function isEnvDisplayDisabled(env: EnvOutput) {
    return props.disabled || !!getCustomDisabledReason(env) || (isEnvStatusDisabled(env) && !isEnvSelected(env));
  }

  // 判断单个环境是否已选中
  function isEnvSelected(env: EnvOutput) {
    const envValue = getEnvValue(env);
    return !!envValue && (modelValue.value || []).includes(envValue);
  }

  /** 环境是否因状态或业务规则不可加入选中值。 */
  function isEnvSelectionDisabled(env: EnvOutput) {
    return isEnvStatusDisabled(env) || !!getCustomDisabledReason(env);
  }

  /** 环境状态是否被禁用（如 NotReady），命中时不可新增但可取消已选 */
  function isEnvStatusDisabled(env: EnvOutput) {
    return props.disabledStatuses.includes(env.status || '');
  }

  function isFeatureEnv(env: EnvOutput) {
    return env.kind === FEATURE_ENV_KIND;
  }

  // 判断分组内可选环境是否已全部选中
  function isGroupAllSelected(envs: EnvOutput[]) {
    const groupEnvValues = getGroupEnvValues(envs);
    const selectedValues = modelValue.value || [];
    return groupEnvValues.length > 0 && groupEnvValues.every(value => selectedValues.includes(value));
  }

  // 判断分组是否处于半选状态
  function isGroupIndeterminate(envs: EnvOutput[]) {
    const groupEnvValues = getGroupEnvValues(envs);
    const selectedValues = modelValue.value || [];
    const selectedCount = groupEnvValues.filter(value => selectedValues.includes(value)).length;
    return selectedCount > 0 && selectedCount < groupEnvValues.length;
  }
</script>

<style lang="postcss" scoped>
  .env-group-row :deep(.env-group-checkbox.bk-checkbox),
  .env-group-row :deep(.bk-checkbox) {
    margin: 0;
    line-height: 1;
  }

  .env-group-row :deep(.bk-checkbox-input) {
    flex-shrink: 0;
  }
</style>
