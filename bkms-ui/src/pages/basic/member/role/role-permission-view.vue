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
    v-if="hasAnyPermission"
    class="flex flex-col gap-[10px]"
  >
    <!-- 卡片 1：应用权限（应用管理不区分环境；部署与观测按生效环境，Tag 直接写出类型或环境名） -->
    <SectionCard
      v-if="appEntityItems.length || appEnvItems.length"
      :title="$t('应用权限')"
    >
      <div
        v-if="appEntityItems.length"
        class="neutral-scoped-zone px-[16px] py-[10px]"
      >
        <div class="flex flex-wrap items-center gap-[6px] mb-[8px] text-[12px]">
          <span class="font-medium bkms-text-title">{{ $t('应用管理') }}</span>
          <Tag
            class="scope-badge-neutral shrink-0"
            size="small"
            >{{ $t('所有环境生效') }}</Tag
          >
        </div>
        <RolePermissionViewList :items="appEntityItems" />
      </div>

      <div
        v-if="appEnvItems.length"
        class="env-scoped-zone px-[16px] py-[10px]"
        :class="{ 'has-top-border': appEntityItems.length > 0 }"
      >
        <div class="flex flex-wrap items-center gap-[6px] mb-[8px] text-[12px]">
          <span class="font-medium bkms-text-title">{{ $t('部署与观测') }}</span>
          <Tag
            v-if="envScopeAll"
            class="scope-badge-neutral shrink-0"
            size="small"
            >{{ $t('所有环境生效') }}</Tag
          >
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
        <RolePermissionViewList :items="appEnvItems" />
      </div>
    </SectionCard>

    <!-- 卡片 2：环境管理（仅当拥有至少一项环境管理权限时展示，灰白卡片与编辑抽屉一致） -->
    <SectionCard
      v-if="envManageItems.length"
      class="env-scoped-card"
      :title="$t('环境管理')"
    >
      <template #title-extra>
        <Tag
          v-if="envScopeAll"
          class="scope-badge-neutral shrink-0"
          size="small"
          >{{ $t('所有环境生效') }}</Tag
        >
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
      <div class="px-[16px] py-[10px]">
        <RolePermissionViewList :items="envManageItems" />
      </div>
    </SectionCard>

    <!-- 卡片 3：空间管理（中性灰白视觉语言 · 不区分环境；内置管理员含「成员与角色管理」） -->
    <SectionCard
      v-if="spaceManageItems.length"
      :title="$t('空间管理')"
    >
      <template #title-extra>
        <Tag
          class="scope-badge-neutral shrink-0"
          size="small"
          >{{ $t('所有环境生效') }}</Tag
        >
      </template>
      <div class="px-[16px] py-[10px]">
        <RolePermissionViewList :items="spaceManageItems" />
      </div>
    </SectionCard>
  </div>
  <div
    v-else
    class="px-[16px] py-[12px] border bkms-line-default rounded-bkms-card text-[12px] bkms-text-secondary"
  >
    {{ $t('暂无权限') }}
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { Tag } from 'bkui-vue';
  import { ADMIN_ONLY_MEMBER_ROLE_KEY, availablePermissions } from '~/common/permissions';
  import { PERMISSION_META_MAP } from '~/pages/basic/member/core/permission-meta';
  import {
    APP_ENTITY_PERMISSION_KEYS,
    APP_ENV_PERMISSION_KEYS,
    ENV_MANAGE_PERMISSION_KEYS,
    SPACE_MANAGE_PERMISSION_KEYS,
  } from '~/pages/basic/member/core/scope-rules';
  import { useSpaceRolesStore } from '~/stores/space-roles';

  import { useEnvScopeBadge } from '../composables/use-env-scope-badge';
  import { usePermissionTooltip } from '../composables/use-permission-tooltip';
  import RolePermissionViewList, { type ViewPermissionItem } from './role-permission-view-list.vue';

  import type { EnvOutput } from '~/@types/v1/env';
  import type { RoleEnvScopeOutputObj } from '~/@types/v1/workspace';

  const props = withDefaults(
    defineProps<{
      envList?: EnvOutput[];
      envScope?: RoleEnvScopeOutputObj;
      isAdmin?: boolean;
      permissions: string[];
    }>(),
    {
      envList: () => [],
      envScope: () => ({ envs: [], envTypes: [], mode: 'all' }),
      isAdmin: false,
    },
  );

  const spaceRolesStore = useSpaceRolesStore();
  const { permissionTooltip } = usePermissionTooltip();
  /** 生效范围徽标：根据环境列表与角色 envScope 计算「按环境类型/指定环境」摘要 */
  const {
    empty: envScopeBadgeEmpty,
    isAll: envScopeAll,
    suffix: envScopeBadgeSuffix,
  } = useEnvScopeBadge(() => ({
    envList: props.envList,
    envMode: (props.envScope.mode as 'all' | 'envs' | 'types') || 'all',
    envRefs: (props.envScope.envs ?? []).map(env => ({ id: env.id!, name: env.name! })),
    envTypes: props.envScope.envTypes ?? [],
  }));

  /** 后端新增未知权限时，从权限目录操作名构造兜底展示名 */
  const fallbackOperationMap = computed(() => {
    const map = new Map<string, string>();
    for (const item of availablePermissions(spaceRolesStore.permissions)) {
      map.set(item.key, item.operation);
    }
    return map;
  });

  /**
   * 已授予权限集合；内置管理员额外包含前端展示用的「成员与角色管理」；
   * 后续仅按已知权限分组展示，未登记的后端权限不兜底展示
   */
  /** 当前角色已授予的权限集合（内置管理员额外包含成员与角色管理） */
  const grantedKeySet = computed(() => {
    const set = new Set(props.permissions);
    if (props.isAdmin) {
      set.add(ADMIN_ONLY_MEMBER_ROLE_KEY);
    }
    return set;
  });

  /** 按权限表的固定顺序筛选已授权项，并附带展示名与说明 Tooltip */
  /** 按权限表顺序筛选已授权项，并附带展示名与说明 Tooltip */
  function buildItems(keys: readonly string[]): ViewPermissionItem[] {
    return keys
      .filter(key => grantedKeySet.value.has(key))
      .map(key => {
        const meta = PERMISSION_META_MAP[key];
        return {
          key,
          title: meta?.title || fallbackOperationMap.value.get(key) || key,
          helpTooltip: permissionTooltip(meta),
        };
      });
  }

  /** 按三张卡片分组展示 */
  /** 应用管理权限项 */
  const appEntityItems = computed(() => buildItems(APP_ENTITY_PERMISSION_KEYS));
  /** 部署与观测权限项 */
  const appEnvItems = computed(() => buildItems(APP_ENV_PERMISSION_KEYS));
  /** 环境管理权限项 */
  const envManageItems = computed(() => buildItems(ENV_MANAGE_PERMISSION_KEYS));
  /** 空间管理权限项 */
  const spaceManageItems = computed(() => buildItems(SPACE_MANAGE_PERMISSION_KEYS));

  /** 当前角色是否存在任一可展示权限 */
  const hasAnyPermission = computed(
    () =>
      appEntityItems.value.length > 0 ||
      appEnvItems.value.length > 0 ||
      envManageItems.value.length > 0 ||
      spaceManageItems.value.length > 0,
  );
</script>

<style lang="postcss" scoped>
  .neutral-scoped-zone {
    background-color: var(--bkms-bg-card);
  }

  .env-scoped-zone {
    background-color: var(--bkms-bg-card);
  }

  .env-scoped-zone.has-top-border {
    border-top: 1px solid var(--bkms-line-default);
  }

  .env-scoped-card {
    background-color: var(--bkms-bg-card);
  }

  /* 未选环境时，后缀提示弱于「按环境生效」，与创建角色抽屉一致 */
  .scope-badge-env-suffix.is-empty {
    opacity: 0.62;
  }
</style>
