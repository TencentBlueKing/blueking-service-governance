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
  <div class="role-tag-overflow relative w-full min-w-0">
    <MoreTag
      :data="roles"
      :gap="gap"
      :more-tag-width="40"
    >
      <template #default="{ item }: { item: RoleTagItem }">
        <span
          class="inline-flex items-center shrink-0 px-[6px] py-[1px] rounded-bkms-tag text-[11px] leading-[20px]"
          :class="roleTagClass(item)"
        >
          {{ item.name }}
          <span
            v-if="showBuiltin && item.builtin"
            class="ml-[2px] opacity-75"
            >({{ $t('内置') }})</span
          >
        </span>
      </template>
      <template #more-trigger="{ count }: { count: number }">
        <span
          class="inline-flex items-center shrink-0 px-[6px] py-[1px] rounded-bkms-tag text-[11px] leading-[20px] bg-bkms-neutral-6 bkms-text-body cursor-pointer"
        >
          +{{ count }}
        </span>
      </template>
    </MoreTag>
  </div>
</template>

<script setup lang="ts">
  import MoreTag from '~/components/more-tag.vue';

  const BUILTIN_TAG_CLASS: Record<string, string> = {
    admin: 'bg-bkms-success-6 text-bkms-success-1',
    developer: 'bkms-bg-warning text-bkms-warning-1',
    sre: 'bkms-bg-brand-soft bkms-text-brand',
    operator: 'bg-bkms-cyan-5 text-bkms-cyan-1',
  };

  /** 角色标签项：名称、样式类与 tooltip 等展示信息 */
  export interface RoleTagItem {
    builtin?: boolean;
    name: string;
    roleCode: string;
  }

  /** 根据角色类型返回标签样式类（内置/自定义/吸收状态等） */
  function roleTagClass(role: RoleTagItem) {
    if (role.builtin) return BUILTIN_TAG_CLASS[role.roleCode] || 'bg-bkms-neutral-6 bkms-text-body';
    return 'bg-bkms-purple-7 text-bkms-purple-2';
  }

  withDefaults(
    defineProps<{
      gap?: number;
      roles: RoleTagItem[];
      showBuiltin?: boolean;
    }>(),
    {
      gap: 4,
      showBuiltin: false,
    },
  );
</script>
