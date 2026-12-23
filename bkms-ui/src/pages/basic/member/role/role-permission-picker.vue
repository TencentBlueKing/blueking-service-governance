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
  <div class="w-full leading-[20px]">
    <PermissionPresetBar
      :presets="presets"
      @apply="applyPreset"
    />

    <!-- 3 张独立圆角卡片：应用权限 / 环境管理 / 空间管理，底色统一灰白；范围差异只靠徽标区分 -->
    <div class="flex flex-col gap-[10px]">
      <!-- 卡片 1：应用权限（应用管理不区分环境；部署与观测按生效环境；头栏可展开收起） -->
      <SectionCard
        v-model:expanded="expandedMap['app-perm']"
        collapsible
        :title="$t('应用权限')"
      >
        <template #right>
          <div class="flex items-center gap-[8px] text-[12px]">
            <Tag
              class="scope-badge-app shrink-0"
              size="small"
            >
              {{ appSubjectLabel }}
            </Tag>
            <span class="bkms-text-secondary">
              {{ $t('已选 {0}/{1}', [appCardStats.checked, appCardStats.total]) }}
            </span>
          </div>
        </template>

        <!-- 上半区：应用管理（中性白底 · 不区分环境） -->
        <div class="neutral-scoped-zone py-[12px]">
          <div class="flex flex-wrap items-center gap-[6px] px-[16px] mb-[6px] text-[12px]">
            <span class="font-medium bkms-text-title">{{ $t('应用管理') }}</span>
            <Tag
              class="scope-badge-neutral shrink-0"
              size="small"
            >
              {{ $t('所有环境生效') }}
            </Tag>
          </div>
          <PermissionItemList
            container-class="px-[16px] py-[2px]"
            :items="appEntityItems"
            :selected-keys="selectedValue"
            @toggle="handleToggle"
          />
        </div>

        <!-- 下半区：部署与观测（按生效环境；底色与应用管理一致，不再铺浅蓝） -->
        <div class="env-scoped-zone py-[12px]">
          <div class="flex flex-wrap items-center gap-[6px] px-[16px] mb-[6px] text-[12px]">
            <span class="font-medium bkms-text-title">{{ $t('部署与观测') }}</span>
            <Tag
              v-if="envScopeAll"
              class="scope-badge-neutral shrink-0"
              size="small"
            >
              {{ $t('所有环境生效') }}
            </Tag>
            <Tag
              v-else
              class="scope-badge-env shrink-0"
              size="small"
              theme="info"
            >
              {{ $t('按环境生效')
              }}<span
                class="scope-badge-env-suffix"
                :class="{ 'is-empty': envScopeBadgeEmpty }"
                >{{ envScopeBadgeSuffix }}</span
              >
            </Tag>
          </div>
          <PermissionItemList
            container-class="px-[16px] pt-[2px]"
            :items="appEnvItems"
            :selected-keys="selectedValue"
            @toggle="handleToggle"
          />
          <ObservationScopeAlert
            v-if="showObservationAlert"
            :app-limited="scopeOptions.appMode === 'apps'"
            class="mx-[16px] mt-[8px] leading-[18px]"
            :has-observation-permission="hasObservationPermission"
          />
        </div>
      </SectionCard>

      <!-- 卡片 2：环境管理（按生效环境；卡片灰白底，与空间管理一致） -->
      <SectionCard
        v-model:expanded="expandedMap['env-manage']"
        class="env-scoped-card"
        collapsible
        :title="$t('环境管理')"
      >
        <template #title-extra>
          <Tag
            v-if="envScopeAll"
            class="scope-badge-neutral shrink-0"
            size="small"
          >
            {{ $t('所有环境生效') }}
          </Tag>
          <Tag
            v-else
            class="scope-badge-env shrink-0"
            size="small"
            theme="info"
          >
            {{ $t('按环境生效')
            }}<span
              class="scope-badge-env-suffix"
              :class="{ 'is-empty': envScopeBadgeEmpty }"
              >{{ envScopeBadgeSuffix }}</span
            >
          </Tag>
        </template>
        <template #right>
          <span class="text-[12px] bkms-text-secondary">
            {{ $t('已选 {0}/{1}', [envManageStats.checked, envManageStats.total]) }}
          </span>
        </template>
        <PermissionItemList
          :items="envManageItems"
          :selected-keys="selectedValue"
          @toggle="handleToggle"
        />
      </SectionCard>

      <!-- 卡片 3：空间管理（中性灰白视觉语言 · 所有环境生效；指定应用时仍保持展开） -->
      <SectionCard
        v-model:expanded="expandedMap['space-manage']"
        collapsible
        :title="$t('空间管理')"
      >
        <template #title-extra>
          <Tag
            class="scope-badge-neutral shrink-0"
            size="small"
          >
            {{ $t('所有环境生效') }}
          </Tag>
        </template>
        <template #right>
          <span class="text-[12px] bkms-text-secondary">
            {{ $t('已选 {0}/{1}', [spaceManageStats.checked, spaceManageStats.total]) }}
          </span>
        </template>
        <PermissionItemList
          :items="spaceManageItems"
          :selected-keys="selectedValue"
          @toggle="handleToggle"
        />
      </SectionCard>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Tag } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { ADMIN_ONLY_MEMBER_ROLE_KEY, BASE_PERMISSION_KEYS, PERMISSION_KEY } from '~/common/permissions';
  import { PERMISSION_META_MAP } from '~/pages/basic/member/core/permission-meta';
  import {
    APP_ENTITY_PERMISSION_KEYS,
    APP_ENV_PERMISSION_KEYS,
    ENV_MANAGE_PERMISSION_KEYS,
    filterAllowedPermissions,
    getPermissionDisabledReason,
    normalizeSubmittedPermissions,
    PERMISSION_PRESETS,
    SPACE_MANAGE_PERMISSION_KEYS,
  } from '~/pages/basic/member/core/scope-rules';
  import { useSpaceRolesStore } from '~/stores/space-roles';

  import { useEnvScopeBadge } from '../composables/use-env-scope-badge';
  import { usePermissionGroup } from '../composables/use-permission-group';
  import ObservationScopeAlert from './observation-scope-alert.vue';
  import PermissionItemList from './role-permission-item-list.vue';
  import PermissionPresetBar from './role-permission-preset-bar.vue';

  import type { EnvOutput } from '~/@types/v1/env';
  import type {
    AppScopeMode,
    EnvScopeMode,
    EnvScopeSelection,
    PermissionPreset,
  } from '~/pages/basic/member/core/scope-rules';

  /** 权限选择器依赖的应用 / 环境范围上下文 */
  export type PermissionPickerScope = {
    /** 已选应用 id 列表，仅指定应用模式使用 */
    appIds?: string[];
    /** 应用生效范围 */
    appMode?: AppScopeMode;
    /** 环境列表，用于展示环境范围徽标 */
    envList?: EnvOutput[];
  } & Partial<EnvScopeSelection>;

  const props = withDefaults(
    defineProps<{
      /** 范围切换时是否自动剔除当前范围下不可用的权限；抽屉回填场景关闭以避免误删历史权限 */
      cleanOnScopeChange?: boolean;
      modelValue: string[];
      scope?: PermissionPickerScope;
    }>(),
    {
      cleanOnScopeChange: true,
      scope: () => ({}),
    },
  );

  const emits = defineEmits<{
    'update:modelValue': [value: string[]];
  }>();

  const { t } = useI18n();
  const spaceRolesStore = useSpaceRolesStore();

  /** 补齐调用方未传入的范围字段默认值，避免模板四处判空 */
  const scopeOptions = computed(() => ({
    appIds: [] as string[],
    appMode: 'all' as AppScopeMode,
    envList: [] as EnvOutput[],
    envMode: 'all' as EnvScopeMode,
    envIDs: [] as string[],
    envTypes: [] as string[],
    ...props.scope,
  }));

  /** 三张权限卡片的展开状态，默认全部展开 */
  const expandedMap = ref<Record<string, boolean>>({
    'app-perm': true,
    'env-manage': true,
    'space-manage': true,
  });

  /** 当前范围内真正有效的权限（自动补齐基础查看权限并过滤不可用项） */
  const effectiveValue = computed(() =>
    filterAllowedPermissions(props.modelValue, scopeOptions.value.appMode, scopeOptions.value.envMode),
  );

  /** 当前勾选的已知权限（保留历史已授予但当前范围下被禁用的项，便于展示与显式取消） */
  const selectedValue = computed(() => normalizeSubmittedPermissions(props.modelValue));

  /** 各权限分组共用的上下文，具体权限 key 由下方各组调用时传入 */
  const groupOptions = {
    appMode: () => scopeOptions.value.appMode,
    availablePermissionKeys: () => spaceRolesStore.permissions,
    effectiveValue: () => effectiveValue.value,
    envMode: () => scopeOptions.value.envMode,
  };

  const { items: appEntityItems, stats: appEntityStats } = usePermissionGroup({
    ...groupOptions,
    keys: APP_ENTITY_PERMISSION_KEYS,
  });
  const { items: appEnvItems, stats: appEnvStats } = usePermissionGroup({
    ...groupOptions,
    keys: APP_ENV_PERMISSION_KEYS,
  });
  const { items: envManageItems, stats: envManageStats } = usePermissionGroup({
    ...groupOptions,
    keys: ENV_MANAGE_PERMISSION_KEYS,
  });
  const { items: spaceManageItems, stats: spaceManageStats } = usePermissionGroup({
    ...groupOptions,
    keys: SPACE_MANAGE_PERMISSION_KEYS,
  });

  /** 应用权限卡片包含「应用管理」与「部署与观测」两组，统计合并展示 */
  const appCardStats = computed(() => ({
    checked: appEntityStats.value.checked + appEnvStats.value.checked,
    total: appEntityStats.value.total + appEnvStats.value.total,
  }));

  /** 后端下发的可用权限集合；为空时按本地权限表全量处理 */
  const availablePresetKeySet = computed(() => new Set(spaceRolesStore.permissions));

  /** 当前有效权限中是否包含查看观测数据 */
  const hasObservationPermission = computed(() => effectiveValue.value.includes(PERMISSION_KEY.APP_OBSERVATION_VIEW));

  /** 指定应用且勾选观测数据时，提示观测数据只能按环境隔离 */
  const showObservationAlert = computed(() => scopeOptions.value.appMode === 'apps' && hasObservationPermission.value);

  /** 应用权限头栏的作用范围徽标 */
  const appSubjectLabel = computed(() => {
    if (scopeOptions.value.appMode === 'all') return t('作用于：全部应用');
    return t('作用于：已选 {0} 个应用', [scopeOptions.value.appIds.length]);
  });

  /** 环境范围徽标：根据环境列表与当前范围摘要出「按环境类型/指定环境」 */
  const {
    empty: envScopeBadgeEmpty,
    isAll: envScopeAll,
    suffix: envScopeBadgeSuffix,
  } = useEnvScopeBadge(() => ({
    envList: scopeOptions.value.envList,
    envMode: scopeOptions.value.envMode,
    envIDs: scopeOptions.value.envIDs,
    envTypes: scopeOptions.value.envTypes,
  }));

  /** 顶部常用预设按钮的完整展示状态 */
  const presets = computed(() => PERMISSION_PRESETS.map(resolvePreset));

  /** 已命中的预设再点一次时清掉可选权限，回到仅查看 */
  function applyPreset(optionalKeys: string[]) {
    const nextKeys = isPresetActive(optionalKeys)
      ? [...BASE_PERMISSION_KEYS]
      : [...BASE_PERMISSION_KEYS, ...optionalKeys];
    emits(
      'update:modelValue',
      filterAllowedPermissions(nextKeys, scopeOptions.value.appMode, scopeOptions.value.envMode),
    );
  }

  /** 应用或环境范围变化时，过滤预设中不再可用的权限并记录禁用原因 */
  function filterPresetKeys(keys: string[]) {
    const allowedKeys: string[] = [];
    let blockedReason = '';
    for (const key of keys) {
      const reason = getPermissionDisabledReason(key, scopeOptions.value.appMode, scopeOptions.value.envMode);
      if (reason) {
        blockedReason ||= reason;
      } else {
        allowedKeys.push(key);
      }
    }
    return { allowedKeys, blockedReason };
  }

  /** 勾选/取消权限：基础权限、管理员专属权限不响应；当前禁用的项仅允许取消历史已授予项 */
  function handleToggle(key: string, checked: boolean) {
    if (
      BASE_PERMISSION_KEYS.includes(key) ||
      key === ADMIN_ONLY_MEMBER_ROLE_KEY ||
      PERMISSION_META_MAP[key]?.isAdminOnly
    ) {
      return;
    }
    const disabledReason = getPermissionDisabledReason(key, scopeOptions.value.appMode, scopeOptions.value.envMode);
    if (disabledReason && (checked || !selectedValue.value.includes(key))) return;
    const next = checked
      ? [...selectedValue.value, key]
      : selectedValue.value.filter(item => item !== key || BASE_PERMISSION_KEYS.includes(item));
    emits('update:modelValue', [...new Set([...BASE_PERMISSION_KEYS, ...next])]);
  }

  /** 当前可选权限是否恰好命中某个预设的可选权限集合 */
  function isPresetActive(optionalKeys: string[]) {
    const currentOptional = effectiveValue.value.filter(key => !BASE_PERMISSION_KEYS.includes(key));
    return currentOptional.length === optionalKeys.length && optionalKeys.every(key => currentOptional.includes(key));
  }

  /** 补全预设配置为按钮展示所需的状态 */
  function resolvePreset(preset: PermissionPreset) {
    const availableKeys = preset.keys.filter(
      key => availablePresetKeySet.value.size === 0 || availablePresetKeySet.value.has(key),
    );
    const { allowedKeys, blockedReason } = filterPresetKeys(availableKeys);
    const disabled = availableKeys.length > 0 && allowedKeys.length === 0;
    return {
      ...preset,
      active: !disabled && isPresetActive(allowedKeys),
      disabled,
      disabledTip: blockedReason ? t(blockedReason) : '',
      effectiveKeys: allowedKeys,
    };
  }

  /** 切换到指定应用时展开空间管理卡片，保证「查看空间」必选仍然可见 */
  watch(
    () => scopeOptions.value.appMode,
    appMode => {
      if (appMode === 'apps') expandedMap.value['space-manage'] = true;
    },
  );

  /** 应用范围或生效环境变化时，清理已变为不可用的权限 */
  watch([() => scopeOptions.value.appMode, () => scopeOptions.value.envMode], ([nextAppMode, nextEnvMode]) => {
    if (!props.cleanOnScopeChange) return;
    const currentNormalized = normalizeSubmittedPermissions(props.modelValue);
    const allowed = filterAllowedPermissions(currentNormalized, nextAppMode, nextEnvMode);
    const changed =
      allowed.length !== currentNormalized.length || allowed.some(key => !currentNormalized.includes(key));
    if (changed) emits('update:modelValue', allowed);
  });
</script>

<style lang="postcss" scoped>
  /* 未选环境时，后缀提示弱于「按环境生效」，避免和已选范围抢视觉 */
  .scope-badge-env-suffix.is-empty {
    opacity: 0.62;
  }

  /* 卡片 1 上半区：中性白底（不区分环境） */
  .neutral-scoped-zone {
    background-color: var(--bkms-bg-card);
  }

  /* 卡片 1 下半区：部署与观测，白底，仅用顶部分割线与应用管理分开 */
  .env-scoped-zone {
    background-color: var(--bkms-bg-card);
    border-top: 1px solid var(--bkms-line-default);
  }

  /* 卡片 2：环境管理，灰白卡片，与空间管理同一套底色 */
  .env-scoped-card {
    background-color: var(--bkms-bg-card);
  }
</style>
