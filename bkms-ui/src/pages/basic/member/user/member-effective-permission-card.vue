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
  <SectionCard :title="$t(group.title)">
    <template #right>
      <span class="bkms-text-secondary">
        {{ $t('已生效 {0} 项', [group.items.length]) }}
      </span>
    </template>

    <template v-if="group.items.length">
      <!-- 表头：左侧「操作权限」；右侧两列网格「生效范围 | 来源角色」 -->
      <div
        class="perm-scope-row px-[16px] py-[8px] border-b bkms-line-subtle text-[12px] leading-[20px] font-normal bkms-text-secondary"
      >
        <div>{{ $t('操作权限') }}</div>
        <div class="perm-scope-cols">
          <div>{{ $t('生效范围') }}</div>
          <div>{{ $t('来源角色') }}</div>
        </div>
      </div>
      <!-- 权限行：左侧操作权限，右侧按生效范围拆成多行，每行对应一条来源角色 -->
      <div
        v-for="item in permissionItems"
        :key="item.key"
        class="perm-scope-row px-[16px] py-[10px] border-b bkms-line-subtle last:border-b-0"
      >
        <!-- 操作权限列 -->
        <div class="flex items-center pt-[1px]">
          <span
            v-bk-tooltips="{
              content: item.helpTooltip,
              disabled: !item.helpTooltip,
              extCls: 'whitespace-pre-line',
            }"
            class="text-[12px] font-bold bkms-text-body leading-[20px]"
            :class="{
              'border-b border-dashed border-b-bkms-neutral-3 cursor-help': Boolean(item.helpTooltip),
            }"
          >
            {{ $t(item.title) }}
          </span>
        </div>

        <!-- 右侧内容列：每行内再分为「生效范围 | 来源角色」两列 -->
        <div class="min-w-0 flex flex-col gap-[6px]">
          <div
            v-for="(scope, index) in item.scopes"
            :key="index"
            class="perm-scope-cols text-[12px] leading-[20px]"
          >
            <!-- 生效范围列：按权限生效类型区分展示形态 -->
            <div class="perm-scope-value min-w-0 flex flex-wrap items-center gap-y-[4px] bkms-text-body">
              <!-- 空间级：全部空间 -->
              <template v-if="scope.kind === 'space'">
                <span>{{ $t('全部空间') }}</span>
              </template>
              <!-- 应用级：全部应用，或指定应用 + 所有环境生效 -->
              <template v-else-if="scope.kind === 'app' && scope.appScope">
                <span
                  v-if="scope.appScope.mode === 'all'"
                  class="font-bold bkms-text-body"
                  >{{ $t('全部应用') }}</span
                >
                <ScopeNameList
                  v-else
                  class="font-bold bkms-text-body"
                  fit-content=".perm-scope-value"
                  :names="scope.appNames"
                  :prefix="$t('指定应用：')"
                />
                <Tag
                  class="ml-[6px] shrink-0"
                  size="small"
                >
                  {{ $t('所有环境生效') }}
                </Tag>
              </template>
              <!-- 环境级：全部环境，或按环境类型/指定环境；观测数据额外标注按环境隔离 -->
              <template v-else-if="scope.kind === 'env' && scope.envScope">
                <span v-if="scope.envScope.mode === 'all'">{{ $t('全部环境') }}</span>
                <div
                  v-else
                  class="min-w-0 max-w-full flex flex-wrap items-center gap-x-[4px] gap-y-[4px]"
                >
                  <ScopeNameList
                    v-if="scope.envTypeNames.length"
                    fit-content=".perm-scope-value"
                    :names="scope.envTypeNames"
                    :prefix="$t('按环境类型：')"
                  />
                  <span
                    v-if="scope.envTypeNames.length && scope.envNames.length"
                    class="shrink-0"
                    >{{ $t('；') }}</span
                  >
                  <ScopeNameList
                    v-if="scope.envNames.length"
                    fit-content=".perm-scope-value"
                    :names="scope.envNames"
                    :prefix="$t('指定环境：')"
                  />
                  <span v-if="!scope.envTypeNames.length && !scope.envNames.length">{{ $t('未选择环境') }}</span>
                </div>
                <Tag
                  v-if="item.key === OBSERVATION_PERMISSION_KEY"
                  class="ml-[6px] shrink-0"
                  size="small"
                  theme="info"
                >
                  {{ $t('按环境隔离') }}
                </Tag>
              </template>
              <!-- 应用 + 环境级：应用范围 · 环境范围 -->
              <template v-else-if="scope.appScope && scope.envScope">
                <span
                  v-if="scope.appScope.mode === 'all'"
                  class="font-bold bkms-text-body shrink-0"
                  >{{ $t('全部应用') }}</span
                >
                <ScopeNameList
                  v-else
                  class="font-bold bkms-text-body"
                  fit-content=".perm-scope-value"
                  :names="scope.appNames"
                  :prefix="$t('指定应用：')"
                />
                <span class="mx-[6px] bkms-text-disabled shrink-0">·</span>
                <span
                  v-if="scope.envScope.mode === 'all'"
                  class="shrink-0"
                  >{{ $t('全部环境') }}</span
                >
                <div
                  v-else
                  class="min-w-0 max-w-full flex flex-wrap items-center gap-x-[4px] gap-y-[4px]"
                >
                  <ScopeNameList
                    v-if="scope.envTypeNames.length"
                    fit-content=".perm-scope-value"
                    :names="scope.envTypeNames"
                    :prefix="$t('按环境类型：')"
                  />
                  <span
                    v-if="scope.envTypeNames.length && scope.envNames.length"
                    class="shrink-0"
                    >{{ $t('；') }}</span
                  >
                  <ScopeNameList
                    v-if="scope.envNames.length"
                    fit-content=".perm-scope-value"
                    :names="scope.envNames"
                    :prefix="$t('指定环境：')"
                  />
                </div>
              </template>
            </div>

            <!-- 来源角色列 -->
            <RoleTagOverflow
              class="perm-scope-sources min-w-0"
              :roles="sourceRoleTags(scope)"
            />
          </div>
        </div>
      </div>
    </template>

    <div
      v-else
      class="px-[16px] py-[12px] text-[12px] bkms-text-secondary"
    >
      {{ $t('未授予此类权限') }}
    </div>
  </SectionCard>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { Tag } from 'bkui-vue';
  import { OBSERVATION_PERMISSION_KEY } from '~/common/permissions';

  import { usePermissionTooltip } from '../composables/use-permission-tooltip';
  import { useRoleScopeDisplay } from '../composables/use-role-scope-display';
  import RoleTagOverflow, { type RoleTagItem } from './role-tag-overflow.vue';
  import ScopeNameList from './scope-name-list.vue';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type { EffectivePermissionGroup } from '~/pages/basic/member/core/member-effective';

  const props = defineProps<{
    appList: AppInfoOutputObj[];
    envList: EnvOutput[];
    group: EffectivePermissionGroup;
  }>();

  const { permissionTooltip } = usePermissionTooltip();
  const { mergedAppScopeNames, mergedEnvNames, mergedEnvTypeNames } = useRoleScopeDisplay(
    () => props.appList,
    () => props.envList,
  );

  /** 一次性生成每个权限项的 Tooltip 文案与范围名称列表，避免模板里多处重复调用 */
  /** 补充每个权限项的 Tooltip 文案与合并后的范围名称列表 */
  const permissionItems = computed(() =>
    props.group.items.map(item => ({
      ...item,
      helpTooltip: permissionTooltip(item.key),
      scopes: item.scopes.map(scope => ({
        ...scope,
        appNames: scope.appScope ? mergedAppScopeNames(scope.appScope) : [],
        envTypeNames: scope.envScope ? mergedEnvTypeNames(scope.envScope) : [],
        envNames: scope.envScope ? mergedEnvNames(scope.envScope) : [],
      })),
    })),
  );

  /** 来源角色列：生效来源排在前面，被更宽范围吸收的角色排在后面 */
  /** 合并来源角色标签：生效来源在前，被吸收角色在后 */
  function sourceRoleTags(scope: { absorbedRoles: RoleTagItem[]; sourceRoles: RoleTagItem[] }): RoleTagItem[] {
    return [...scope.sourceRoles, ...scope.absorbedRoles];
  }
</script>

<style scoped>
  .perm-scope-row {
    display: grid;
    grid-template-columns: 164px minmax(0, 1fr);
    column-gap: 16px;
    align-items: start;
  }

  .perm-scope-cols {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 48%);
    column-gap: 16px;
    align-items: start;
  }
</style>
