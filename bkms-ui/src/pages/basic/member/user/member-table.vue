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
  <ContentSkeleton :loading="loading">
    <template #loading>
      <div class="px-[24px] py-[14px]">
        <Layout.shape
          class="mb-[12px] !block"
          height="22px"
          :width="120"
        />
        <div class="flex items-center justify-between mb-[12px]">
          <Layout.shape
            height="32px"
            :width="104"
          />
          <Layout.shape
            height="32px"
            :width="320"
          />
        </div>
        <Layout.table :rows="8" />
      </div>
    </template>
    <div class="px-[24px] py-[14px]">
      <h3 class="member-table-title text-[16px] font-bold bkms-text-title mb-[12px]">
        {{ heading }} ( {{ tableData.length }} )
      </h3>
      <FlexRow class="member-table-toolbar mb-[12px]">
        <template #left>
          <Button
            v-bk-tooltips="{ content: $t('仅空间管理员可以修改'), disabled: canManage }"
            :disabled="!canManage"
            theme="primary"
            @click="openAdd"
          >
            <Plus
              :height="24"
              :width="24"
            />
            {{ $t('新增成员') }}
          </Button>
        </template>
        <template #right>
          <Input
            v-model.trim="searchValue"
            class="w-[320px]"
            clearable
            :placeholder="$t('搜索用户名')"
            type="search"
          />
        </template>
      </FlexRow>

      <Table
        :data="tableData"
        :max-height="maxHeight"
        :pagination="tablePagination"
        :row-config="{ isHover: true, isCurrent: true }"
      >
        <template #empty>
          <TableException
            :type="curExceptionType"
            @clear="searchValue = ''"
            @refresh="refresh"
          />
        </template>
        <TableColumn
          field="username"
          :label="$t('用户名')"
          :width="220"
        >
          <template #default="{ row }: { row: Row }">
            <UserDisplay :value="row.username" />
          </template>
        </TableColumn>
        <TableColumn
          :label="$t('角色')"
          min-width="240"
        >
          <template #default="{ row }: { row: Row }">
            <span
              v-for="role in row.roles"
              :key="role.roleCode"
              class="inline-block mr-[4px] px-[8px] h-[20px] leading-[20px] text-[10px]"
              :class="roleTagClass(role)"
            >
              {{ role.name }}
            </span>
          </template>
        </TableColumn>
        <TableColumn
          :label="$t('应用')"
          min-width="160"
        >
          <template #default="{ row }: { row: Row }">
            {{ scopeText(row.appScope, row.envScope).apps }}
          </template>
        </TableColumn>
        <TableColumn
          :label="$t('环境')"
          min-width="180"
        >
          <template #default="{ row }: { row: Row }">
            {{ scopeText(row.appScope, row.envScope).envs }}
          </template>
        </TableColumn>
        <TableColumn
          :label="$t('可部署')"
          min-width="180"
        >
          <template #default="{ row }: { row: Row }">
            {{ row.deployableText }}
          </template>
        </TableColumn>
        <TableColumn
          :label="$t('操作')"
          :width="120"
        >
          <template #default="{ row }: { row: Row }">
            <Button
              v-bk-tooltips="{ content: $t('仅空间管理员可以修改'), disabled: canManage }"
              :disabled="!canManage"
              text
              theme="primary"
              @click="handleDeleteMember(row)"
              >{{ $t('删除成员') }}</Button
            >
          </template>
        </TableColumn>
      </Table>
    </div>
  </ContentSkeleton>
</template>

<script setup lang="ts">
  import type { Ref } from 'vue';
  import { computed, h, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Button, InfoBox, Input, Message } from 'bkui-vue';
  import { Plus } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { SpaceRoleService } from '~/api/modules-temp/space-roles';
  import { DEPLOY_PERMISSION_KEY } from '~/common/permissions';
  import Layout from '~/components/skeleton/skeleton-layout';
  import UserDisplay from '~/components/user-display.vue';
  import useDebouncedRef from '~/composables/use-debounce';
  import usePersistentStorage from '~/composables/use-persistent-storage';
  import useTableEmpty from '~/composables/use-table-empty';
  import useDynamicsHeight from '~/composables/use-table-height';
  import { useSpaceStore } from '~/stores/space';
  import { useSpaceRolesStore } from '~/stores/space-roles';
  import { useUserNameStore } from '~/stores/user-name';

  import { useRoleScopeDisplay } from '../composables/use-role-scope-display';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type {
    SpaceRoleAppScope,
    SpaceRoleEnvScope,
    SpaceRoleOutputObj,
    WorkspaceUserOutputObj,
    WorkspaceUserRoleRef,
  } from '~/api/modules-temp/v1/space-roles.d';

  interface Row {
    appScope: SpaceRoleAppScope;
    deployableText: string;
    envScope: SpaceRoleEnvScope;
    roles: WorkspaceUserRoleRef[];
    username: string;
  }

  const props = defineProps<{
    appList: AppInfoOutputObj[];
    canManage: boolean;
    envList: EnvOutput[];
    roleFilter?: string;
  }>();
  const emits = defineEmits<{
    'add-member': [];
  }>();

  const { t } = useI18n();
  const { memberScopeText, scopeText } = useRoleScopeDisplay(
    () => props.appList,
    () => props.envList,
  );
  const spaceStore = useSpaceStore();
  const spaceRolesStore = useSpaceRolesStore();
  const userNameStore = useUserNameStore();
  /** 表格高度 = 视口 - 两层页面头部 - 标题 - 工具行 - 容器留白，随窗口/侧栏变化重算 */
  const { maxHeight } = useDynamicsHeight(60, [
    '.bk-navigation-header',
    '.container-header',
    '.member-table-title',
    '.member-table-toolbar',
  ]);

  const workspaceUsers = ref<WorkspaceUserOutputObj[]>([]);
  const loading = ref(false);
  const searchValue = useDebouncedRef('', 300) as Ref<string>;
  const { curExceptionType } = useTableEmpty({ filters: searchValue });

  const roles = computed(() => spaceRolesStore.roles);
  const heading = computed(() => {
    if (!props.roleFilter || props.roleFilter === 'all') return t('全部');
    return roles.value.find(role => role.roleCode === props.roleFilter)?.name || t('全部');
  });
  const canManage = computed(() => props.canManage);

  /** 成员视角直接取后端成员列表；可部署范围按角色权限从角色数据交叉得出 */
  const allMembers = computed<Row[]>(() =>
    workspaceUsers.value.map(user => {
      const userRoles = user.roles
        .map(ref => roles.value.find(role => role.roleCode === ref.roleCode))
        .filter((role): role is SpaceRoleOutputObj => Boolean(role));
      const deployableRoles = userRoles.filter(role => role.permissions.includes(DEPLOY_PERMISSION_KEY));
      return {
        // 成员接口返回 all/apps、all/envs/envTypes 形态，这里转成范围摘要使用的 mode 形态
        appScope: { apps: user.appScope.apps || [], mode: user.appScope.all ? 'all' : 'apps' },
        deployableText: deployableRoles.length ? memberScopeText(deployableRoles).envs : t('不可部署'),
        envScope: {
          envs: user.envScope.envs || [],
          envTypes: user.envScope.envTypes || [],
          mode: user.envScope.all ? 'all' : user.envScope.envTypes?.length ? 'types' : 'envs',
        },
        roles: user.roles,
        username: user.username,
      };
    }),
  );

  const tableData = computed(() =>
    allMembers.value.filter(row => {
      const matchRole =
        !props.roleFilter || props.roleFilter === 'all' || row.roles.some(role => role.roleCode === props.roleFilter);
      if (searchValue.value) {
        const keyword = searchValue.value.toLowerCase();
        const displayName = userNameStore.getDisplayName(row.username).toLowerCase();
        const result2 = displayName.includes(keyword) || row.username.toLowerCase().includes(keyword);
        return matchRole && result2;
      }
      return matchRole;
    }),
  );

  const { usePagination } = usePersistentStorage();
  const { resetToFirstPage, tablePagination, updateCount } = usePagination({
    defaultLimit: 10,
    hideOnSinglePage: true,
  });

  const BUILTIN_TAG_CLASS: Record<string, string> = {
    admin: 'bg-bkms-success-6 text-bkms-success-1',
    developer: 'bkms-bg-warning text-bkms-warning-1',
    sre: 'bkms-bg-brand-soft bkms-text-brand',
    operator: 'bg-bkms-cyan-5 text-bkms-cyan-1',
  };

  async function fetchMembers() {
    if (!spaceStore.currentSpace) {
      workspaceUsers.value = [];
      return;
    }
    loading.value = true;
    try {
      workspaceUsers.value = await SpaceRoleService.listWorkspaceUsers({ workspaceID: spaceStore.currentSpace });
      void userNameStore.resolveUserNames(workspaceUsers.value.map(user => user.username));
    } catch (error) {
      console.error(error);
      workspaceUsers.value = [];
    } finally {
      loading.value = false;
    }
  }

  function handleDeleteMember(row: Row) {
    if (!canManage.value) return;
    InfoBox({
      title: t('确定删除该成员？'),
      contentAlign: 'left',
      content: h('div', [
        h('div', [`${t('成员')}：`, h(UserDisplay, { class: 'bkms-text-title', value: row.username })]),
        h(
          'p',
          { class: 'mt-[16px] px-[16px] py-[12px] bkms-bg-page' },
          t('删除后该用户将退出此空间的所有角色，请谨慎操作！'),
        ),
      ]),
      confirmText: t('删除'),
      cancelText: t('取消'),
      confirmButtonTheme: 'danger',
      onConfirm: async () => {
        await SpaceRoleService.removeWorkspaceUser(
          { userID: row.username, workspaceID: spaceStore.currentSpace },
          { validateCode: false },
        );
        await refresh();
        Message({ theme: 'success', message: t('删除成功') });
      },
    });
  }

  function openAdd() {
    if (!canManage.value) return;
    emits('add-member');
  }

  async function refresh() {
    await spaceRolesStore.fetchRolesList(spaceStore.currentSpace, true);
    spaceRolesStore.notifyRolesChanged();
    await fetchMembers();
  }

  function roleTagClass(role: WorkspaceUserRoleRef) {
    if (role.builtin) return BUILTIN_TAG_CLASS[role.roleCode] || 'bg-bkms-neutral-6 bkms-text-body';
    return 'bg-bkms-purple-7 text-bkms-purple-2';
  }

  watch(searchValue, () => {
    resetToFirstPage();
  });

  watch(
    () => props.roleFilter,
    () => {
      resetToFirstPage();
    },
  );

  watch(
    tableData,
    value => {
      updateCount(value.length);
    },
    { immediate: true },
  );

  watch(
    () => spaceStore.currentSpace,
    workspaceID => {
      void spaceRolesStore.fetchRolesList(workspaceID, true);
      void fetchMembers();
    },
    { immediate: true },
  );

  watch(
    () => spaceRolesStore.revision,
    () => {
      void fetchMembers();
    },
  );
</script>
