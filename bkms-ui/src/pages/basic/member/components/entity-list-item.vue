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
  <EntityListRow
    :active="active"
    :count="entityCount"
    @select="emits('select')"
  >
    <EntityAvatar
      :active="active"
      :type="type"
    />
    <span class="text-[12px] truncate ml-[8px]">
      <UserDisplay
        v-if="type === 'user'"
        :value="entityLabel"
      />
      <template v-else>{{ entityLabel }}</template>
    </span>
    <Tag
      v-if="entityBuiltin"
      class="ml-[8px] pointer-events-none shrink-0"
      size="small"
    >
      {{ $t('内置') }}
    </Tag>
    <template #actions>
      <slot name="actions" />
    </template>
  </EntityListRow>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { Tag } from 'bkui-vue';
  import UserDisplay from '~/components/user-display.vue';

  import EntityAvatar from './entity-avatar.vue';
  import EntityListRow from './entity-list-row.vue';

  import type { SpaceRoleOutputObj } from '~/api/modules-temp/v1/space-roles.d';

  const props = defineProps<{
    active: boolean;
    entity: SpaceRoleOutputObj | { roles: SpaceRoleOutputObj[]; username: string };
    type: 'role' | 'user';
  }>();

  const emits = defineEmits<{
    select: [];
  }>();

  /** 当前实体的展示名称：用户取 username，角色取 name */
  const entityLabel = computed(() =>
    props.type === 'role' ? (props.entity as SpaceRoleOutputObj).name : (props.entity as { username: string }).username,
  );
  /** 当前实体是否为内置角色 */
  const entityBuiltin = computed(() => (props.type === 'role' ? (props.entity as SpaceRoleOutputObj).builtin : false));
  /** 成员列表不展示数量，只有角色列表需要成员数 */
  const entityCount = computed(() =>
    props.type === 'role' ? (props.entity as SpaceRoleOutputObj).members.length : undefined,
  );
</script>
