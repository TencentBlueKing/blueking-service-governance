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
  <ContentSkeleton
    v-if="activeRole || memberLoading"
    :loading="memberLoading"
  >
    <template #loading>
      <div class="px-[24px] py-[14px]">
        <div class="flex items-center mb-[12px]">
          <Layout.shape
            :height="24"
            type="circle"
            :width="24"
          />
          <Layout.shape
            class="ml-[8px]"
            :height="20"
            :width="140"
          />
        </div>
        <Layout.shape
          class="mb-[16px] !block"
          height="48px"
          width="100%"
        />
        <div class="flex items-center justify-between mb-[12px]">
          <Layout.shape
            :height="18"
            :width="60"
          />
          <Layout.shape
            :height="18"
            :width="32"
          />
        </div>
        <div class="flex flex-col gap-[8px] mb-[24px]">
          <Layout.shape
            v-for="n in 2"
            :key="n"
            class="!block"
            height="40px"
            width="100%"
          />
        </div>
        <div class="flex items-center justify-between mb-[12px]">
          <Layout.shape
            :height="18"
            :width="48"
          />
          <Layout.shape
            :height="18"
            :width="32"
          />
        </div>
        <div class="flex flex-col gap-[8px] mb-[24px]">
          <Layout.shape
            v-for="n in 3"
            :key="n"
            class="!block"
            height="40px"
            width="100%"
          />
        </div>
        <Layout.shape
          class="mb-[12px] !block"
          :height="18"
          :width="72"
        />
        <Layout.shape
          class="mb-[12px] !block"
          height="32px"
          :width="104"
        />
        <Layout.table :rows="5" />
      </div>
    </template>
    <div
      v-if="activeRole"
      class="px-[24px] py-[14px]"
    >
      <div class="flex items-center gap-[8px] mb-[16px]">
        <EntityAvatar
          active
          :size="24"
          type="role"
        />
        <h3 class="text-[16px] font-bold bkms-text-title">{{ activeRole.name }} ( {{ memberUsernames.length }} )</h3>
        <Tag
          v-if="activeRole.builtin"
          size="small"
        >
          {{ $t('内置') }}
        </Tag>
        <Button
          v-if="!activeRole.builtin"
          v-bk-tooltips="manageTooltip"
          :disabled="!canManage"
          size="small"
          @click="handleEdit"
        >
          <EditLine
            class="mr-[4px]"
            :height="14"
            :width="14"
          />
          {{ $t('编辑') }}
        </Button>
        <Button
          v-bk-tooltips="manageTooltip"
          :disabled="!canManage"
          size="small"
          @click="handleClone"
        >
          <i class="bkms-icon bkms-icon-clone mr-[4px]"></i>
          {{ $t('克隆') }}
        </Button>
        <Dropdown
          v-if="!activeRole.builtin"
          placement="bottom-start"
          :popover-options="{ clickContentAutoHide: true }"
          trigger="click"
        >
          <PopConfirm
            :cancel-text="$t('取消')"
            :confirm-config="{ loading: renaming }"
            :confirm-text="$t('确定')"
            placement="bottom-start"
            :popover-options="{
              extCls: 'bk-pop-confirm-box role-rename-popconfirm',
              isShow: renameVisible,
              trigger: 'manual',
            }"
            :title="$t('重命名角色')"
            width="280"
            @cancel="closeRename"
            @confirm="submitRename"
          >
            <Button
              class="role-more-btn"
              size="small"
            >
              <i class="bkms-icon bkms-icon-more-fill"></i>
            </Button>
            <template #content>
              <div class="pb-[16px]">
                <Input
                  ref="renameInputRef"
                  v-model.trim="renameDraft.name"
                  class="w-full"
                  clearable
                  :placeholder="$t('角色名称')"
                  @input="renameError = ''"
                  @keydown.enter="submitRename"
                />
                <div
                  v-if="renameError"
                  class="mt-[4px] text-[12px] text-bkms-danger-2"
                >
                  {{ renameError }}
                </div>
              </div>
            </template>
          </PopConfirm>
          <template #content>
            <Dropdown.DropdownMenu>
              <Dropdown.DropdownItem
                v-bk-tooltips="manageTooltipRight"
                :class="{ 'is-disabled': !canManage }"
                @click="handleRename"
              >
                {{ $t('重命名') }}
              </Dropdown.DropdownItem>
              <Dropdown.DropdownItem
                v-bk-tooltips="manageTooltipRight"
                :class="{ 'is-disabled': !canManage, 'role-more-delete': canManage }"
                @click="handleDelete"
              >
                {{ $t('删除') }}
              </Dropdown.DropdownItem>
            </Dropdown.DropdownMenu>
          </template>
        </Dropdown>
      </div>
      <Alert
        v-if="activeRole.builtin"
        class="bkms-alert-icon-top mb-[16px]"
        theme="info"
      >
        {{ $t('内置角色的权限和生效范围不可修改，可克隆为自定义角色后再调整。') }}
      </Alert>

      <div class="mb-[12px] flex items-center justify-between">
        <h3 class="text-[14px] font-bold bkms-text-title">{{ $t('生效范围') }}</h3>
      </div>
      <RoleScopeView
        :apps="roleScopeText(activeRole).apps"
        :envs="roleScopeText(activeRole).envs"
      />

      <div class="mt-[24px] mb-[12px] flex items-center justify-between">
        <h3 class="text-[14px] font-bold bkms-text-title">{{ $t('权限') }}</h3>
      </div>
      <ObservationScopeAlert
        :app-limited="activeRole.appScope?.mode === 'apps'"
        :builtin="activeRole.builtin"
        class="mb-[12px]"
        :has-observation-permission="(activeRole.permissions ?? []).includes(PERMISSION_KEY.APP_OBSERVATION_VIEW)"
      />
      <RolePermissionView
        :env-list="envList"
        :env-scope="activeRole.envScope"
        :is-admin="activeRole.builtin && activeRole.roleCode === BUILTIN_ROLE.ADMIN"
        :permissions="activeRole.permissions ?? []"
      />

      <div class="mt-[24px] mb-[12px]">
        <h3 class="text-[14px] font-bold bkms-text-title">{{ $t('成员信息') }} ( {{ memberUsernames.length }} )</h3>
      </div>
      <FlexRow class="mb-[12px]">
        <template #left>
          <div class="flex items-center gap-[8px]">
            <Button
              v-bk-tooltips="manageTooltip"
              :disabled="!canManage"
              theme="primary"
              @click="emits('addMember', activeRole)"
            >
              <Plus
                :height="24"
                :width="24"
              />
              {{ $t('新增成员') }}
            </Button>
          </div>
        </template>
      </FlexRow>
      <Table
        :data="memberRows"
        :pagination="memberPagination"
        :row-config="{ isHover: true, isCurrent: true }"
        @page-limit-change="updateLimit"
        @page-value-change="updateCurrent"
      >
        <template #empty>
          <TableException
            :type="curExceptionType"
            @refresh="fetchRoleMembers"
          />
        </template>
        <TableColumn
          field="username"
          :label="$t('用户名')"
          min-width="220"
        >
          <template #default="{ row }: { row: { username: string } }">
            <UserDisplay :value="row.username" />
          </template>
        </TableColumn>
        <TableColumn
          :label="$t('操作')"
          :width="120"
        >
          <template #default="{ row }: { row: { username: string } }">
            <PopConfirm
              :content="$t('移除后，{0} 将失去该角色的所有权限', [displayName(row.username)])"
              :disabled="!canManage"
              placement="top"
              :title="$t('确认移除该成员？')"
              trigger="click"
              width="280"
              @confirm="emits('removeMember', { role: activeRole, username: row.username })"
            >
              <Button
                v-bk-tooltips="manageTooltip"
                :disabled="!canManage || removingUsername === row.username"
                :loading="removingUsername === row.username"
                text
                theme="primary"
              >
                {{ $t('移除') }}
              </Button>
            </PopConfirm>
          </template>
        </TableColumn>
      </Table>
    </div>
  </ContentSkeleton>
</template>

<script setup lang="ts">
  import { computed, nextTick, reactive, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Alert, Button, Dropdown, Input, PopConfirm, Tag } from 'bkui-vue';
  import { EditLine, Plus } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { WorkspaceService } from '~/api/modules/v1/workspace';
  import { BUILTIN_ROLE, PERMISSION_KEY } from '~/common/permissions';
  import ContentSkeleton from '~/components/skeleton/content-skeleton.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import UserDisplay from '~/components/user-display.vue';
  import { useLatestRequest } from '~/composables/use-latest-request';
  import usePersistentStorage from '~/composables/use-persistent-storage';
  import useTableEmpty from '~/composables/use-table-empty';
  import { useSpaceStore } from '~/stores/space';
  import { useSpaceRolesStore } from '~/stores/space-roles';
  import { useUserNameStore } from '~/stores/user-name';

  import EntityAvatar from '../components/entity-avatar.vue';
  import { useRoleScopeDisplay } from '../composables/use-role-scope-display';
  import { type EditableRole, useSpaceRoleUpdate } from '../composables/use-space-role-update';
  import ObservationScopeAlert from './observation-scope-alert.vue';
  import RolePermissionView from './role-permission-view.vue';
  import RoleScopeView from './role-scope-view.vue';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type { RoleOutputObj } from '~/@types/v1/workspace';

  const props = defineProps<{
    appList: AppInfoOutputObj[];
    canManage: boolean;
    envList: EnvOutput[];
    /** 角色成员发生变更时由父级自增，触发成员列表重新拉取 */
    refreshKey?: number;
    /** 正在移出的成员，用于该行等待提示 */
    removingUsername?: string;
  }>();

  const emits = defineEmits<{
    (e: 'addMember', role: RoleOutputObj): void;
    (e: 'cloneRole', role: RoleOutputObj): void;
    (e: 'deleteRole', role: RoleOutputObj): void;
    (e: 'editRole', role: RoleOutputObj): void;
    (e: 'removeMember', payload: { role: RoleOutputObj; username: string }): void;
    (e: 'roleUpdated'): void;
  }>();

  function closeRename() {
    renameVisible.value = false;
  }

  function handleClone() {
    if (!canManage.value || !activeRole.value) return;
    emits('cloneRole', activeRole.value);
  }

  function handleDelete() {
    if (!canManage.value || !activeRole.value || activeRole.value.builtin) return;
    emits('deleteRole', activeRole.value);
  }

  function handleEdit() {
    if (!canManage.value || !activeRole.value || activeRole.value.builtin) return;
    emits('editRole', activeRole.value);
  }

  function handleRename() {
    if (!canManage.value || !activeRole.value || activeRole.value.builtin) return;
    renameDraft.name = activeRole.value.name ?? '';
    renameError.value = '';
    renameVisible.value = true;
  }

  /** 判断新名称是否与已有角色重名（排除当前角色自身） */
  function nameTaken(value: string) {
    const name = String(value || '').trim();
    return spaceRolesStore.roles.some(
      role => role.roleCode !== activeRole.value?.roleCode && (role.name ?? '').trim() === name,
    );
  }

  async function submitRename() {
    const role = activeRole.value;
    if (!role || role.builtin || renaming.value) return;
    const name = renameDraft.name.trim();
    if (!name) {
      renameError.value = t('角色名称不能为空');
      return;
    }
    if (nameTaken(name)) {
      renameError.value = t('角色名称已存在');
      return;
    }
    renameError.value = '';
    renaming.value = true;
    try {
      await renameRole({ role: role as EditableRole, name });
      emits('roleUpdated');
      renameVisible.value = false;
    } finally {
      renaming.value = false;
    }
  }

  const { roleScopeText } = useRoleScopeDisplay(
    () => props.appList,
    () => props.envList,
  );
  const { t } = useI18n();
  const { renameRole } = useSpaceRoleUpdate();
  const spaceStore = useSpaceStore();
  const spaceRolesStore = useSpaceRolesStore();
  const userNameStore = useUserNameStore();

  /** 是否展示角色重命名气泡 */
  const renameVisible = ref(false);
  /** 重命名提交中状态 */
  const renaming = ref(false);
  /** 名称输入框引用，用于打开气泡时聚焦 */
  const renameInputRef = ref<{ focus: () => void }>();
  /** 重命名草稿 */
  const renameDraft = reactive({ name: '' });
  /** 重命名校验错误 */
  const renameError = ref('');

  /** 当前选中的角色 id（与父级双向绑定） */
  const activeId = defineModel<string>('activeId', { default: '' });

  /** 当前角色下的成员用户名列表 */
  const memberUsernames = ref<string[]>([]);
  /** 当前角色成员行数据（含角色信息用于详情展示） */
  const memberRows = computed(() => memberUsernames.value.map(username => ({ username })));
  /** 角色成员详情加载状态 */
  const memberLoading = ref(false);
  const memberRequestGuard = useLatestRequest();
  /** 角色成员表无搜索过滤，仅需区分错误态与空态 */
  const { clearErrorType, curExceptionType, setTypeToError } = useTableEmpty({ filters: () => null });

  const { usePagination } = usePersistentStorage();
  const {
    resetToFirstPage,
    tablePagination: memberPagination,
    updateCount,
    updateCurrent,
    updateLimit,
  } = usePagination({
    defaultLimit: 10,
    hideOnSinglePage: true,
    storageKey: 'role-member-table',
  });

  /** 当前空间角色列表 */
  const roles = computed(() => spaceRolesStore.roles);
  /** 当前选中的角色 */
  const activeRole = computed(() => roles.value.find(role => role.roleCode === activeId.value));
  /** 当前用户是否为空间管理员，可管理角色 */
  const canManage = computed(() => props.canManage);
  /** 非管理员操作统一提示 */
  const manageTooltip = computed(() => ({
    content: t('仅空间管理员可以修改'),
    disabled: canManage.value,
  }));
  /** 下拉菜单项右侧展示的管理员操作提示 */
  const manageTooltipRight = computed(() => ({
    ...manageTooltip.value,
    placement: 'right' as const,
  }));

  /** 把用户名转换为展示名 */
  function displayName(username: string) {
    return userNameStore.getDisplayName(username) || username;
  }

  async function fetchRoleMembers() {
    const workspaceID = spaceStore.currentSpace;
    const roleCode = activeId.value;
    const request = memberRequestGuard.next();
    if (!workspaceID || !roleCode) {
      memberUsernames.value = [];
      memberLoading.value = false;
      clearErrorType();
      return;
    }
    memberLoading.value = true;
    clearErrorType();
    try {
      const usernames = await WorkspaceService.listWorkspaceRoleUsers({
        workspaceID,
        roleCode,
      });
      if (!memberRequestGuard.isCurrent(request)) return;
      memberUsernames.value = usernames;
      void userNameStore.resolveUserNames(usernames);
    } catch (error) {
      if (!memberRequestGuard.isCurrent(request)) return;
      console.error(error);
      memberUsernames.value = [];
      setTypeToError();
    } finally {
      if (memberRequestGuard.isCurrent(request)) memberLoading.value = false;
    }
  }

  watch(
    memberRows,
    rows => {
      updateCount(rows.length);
    },
    { immediate: true },
  );

  watch(renameVisible, show => {
    if (show) void nextTick(() => renameInputRef.value?.focus());
  });

  watch(
    () => activeId.value,
    () => {
      resetToFirstPage();
      closeRename();
      renameDraft.name = '';
      renameError.value = '';
    },
  );

  watch(
    [() => activeId.value, () => spaceStore.currentSpace],
    () => {
      void fetchRoleMembers();
    },
    { immediate: true },
  );

  watch(
    () => props.refreshKey,
    () => {
      void fetchRoleMembers();
    },
  );
</script>

<style lang="postcss" scoped>
  :global(.role-rename-popconfirm .bk-pop-confirm-title) {
    padding-bottom: 12px;
  }

  .role-more-btn.bk-button {
    width: 26px;
    padding: 0;
  }

  :deep(.bk-dropdown-item.is-disabled) {
    color: var(--bkms-text-disabled);
    cursor: not-allowed;
  }

  :deep(.bk-dropdown-item.role-more-delete:hover) {
    color: var(--bkms-danger-2);
  }
</style>
