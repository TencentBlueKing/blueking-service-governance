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
  <div v-if="member">
    <Alert
      v-if="effective.hasAdminRole"
      class="mb-[16px]"
      theme="info"
    >
      {{ $t('该成员拥有内置「管理员」角色，因此拥有当前空间的全部权限，包括成员与角色管理。') }}
    </Alert>

    <div class="mb-[16px] px-[16px] py-[12px] bkms-bg-page rounded-bkms-card">
      <div class="flex flex-wrap items-center justify-between gap-[8px] text-[12px]">
        <span class="font-medium bkms-text-title">
          {{ $t('已合并角色（{0}）', [effective.roles.length]) }}
        </span>
        <span class="bkms-text-secondary">
          {{ $t('共 {0} 项生效权限', [effective.totalPermissions]) }}
        </span>
      </div>
      <div class="mt-[8px] min-w-0">
        <RoleTagOverflow
          :gap="6"
          :roles="effective.roles"
          show-builtin
        />
      </div>
    </div>

    <div class="flex flex-col gap-[12px]">
      <EffectivePermissionCard
        v-for="group in effective.groups"
        :key="group.id"
        :app-list="appList"
        :env-list="envList"
        :group="group"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { Alert } from 'bkui-vue';
  import { type EffectiveRole, computeMemberEffectivePermissions } from '~/pages/basic/member/core/member-effective';
  import { useSpaceRolesStore } from '~/stores/space-roles';

  import EffectivePermissionCard from './member-effective-permission-card.vue';
  import RoleTagOverflow from './role-tag-overflow.vue';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type { RoleOutputObj } from '~/@types/v1/workspace';

  const props = defineProps<{
    appList: AppInfoOutputObj[];
    envList: EnvOutput[];
    member: null | { roles: RoleOutputObj[]; username: string };
  }>();

  const spaceRolesStore = useSpaceRolesStore();

  /** 成员多角色取并集后的聚合权限结果 */
  const effective = computed(() =>
    computeMemberEffectivePermissions((props.member?.roles || []) as EffectiveRole[], {
      availablePermissionKeys: spaceRolesStore.permissions,
      envList: props.envList,
    }),
  );
</script>
