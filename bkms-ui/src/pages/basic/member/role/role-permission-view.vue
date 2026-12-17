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
    v-if="grantedGroups.length"
    class="border bkms-line-default rounded-bkms-card overflow-hidden"
  >
    <div
      v-for="group in grantedGroups"
      :key="group.resource"
      class="flex border-b bkms-line-default last:border-b-0"
    >
      <span class="w-[110px] shrink-0 px-[16px] py-[12px] bg-bkms-neutral-8 text-[12px] bkms-text-secondary">
        {{ $t(group.resource) }}
      </span>
      <div class="flex-1 grid grid-cols-[repeat(auto-fill,minmax(140px,1fr))] gap-y-[8px] px-[16px] py-[12px]">
        <span
          v-for="item in group.items"
          :key="item.key"
          class="flex items-center text-[12px] bkms-text-body"
        >
          <Done
            class="mr-[4px] shrink-0"
            fill="var(--bkms-success-2)"
            :height="16"
            :width="16"
          />
          {{ $t(item.operation) }}
        </span>
      </div>
    </div>
  </div>
  <div
    v-else
    class="px-[16px] py-[12px] border bkms-line-default text-[12px] bkms-text-secondary"
  >
    {{ $t('暂无权限') }}
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { Done } from 'bkui-vue/lib/icon';
  import { permissionGroups } from '~/common/permissions';
  import { useSpaceRolesStore } from '~/stores/space-roles';

  const props = defineProps<{
    permissions: string[];
  }>();

  const spaceRolesStore = useSpaceRolesStore();
  const groups = computed(() => permissionGroups(spaceRolesStore.permissions));
  const grantedGroups = computed(() =>
    groups.value
      .map(group => ({ ...group, items: group.items.filter(item => props.permissions.includes(item.key)) }))
      .filter(group => group.items.length),
  );
</script>
