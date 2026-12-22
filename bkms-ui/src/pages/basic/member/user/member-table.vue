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
  <ContentSkeleton :loading="loading || menuLoading">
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
          :show-overflow="false"
        >
          <template #default="{ row }: { row: Row }">
            <RoleTagOverflow
              :roles="row.roles"
              show-builtin
            />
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
  import { WorkspaceService } from '~/api/modules/v1/workspace';
  import { DEPLOY_PERMISSION_KEY } from '~/common/permissions';
  import ContentSkeleton from '~/components/skeleton/content-skeleton.vue';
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
  import RoleTagOverflow from './role-tag-overflow.vue';

  import type { RoleTagItem } from './role-tag-overflow.vue';
  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type {
    RoleAppScopeOutputObj,
    RoleEnvScopeOutputObj,
    RoleOutputObj,
    WorkspaceUserOutputObj,
  } from '~/@types/v1/workspace';

  /** 成员表格行数据（角色成员聚合后的展示结构） */
  interface Row {
    appScope: RoleAppScopeOutputObj;
    deployableText: string;
    envScope: RoleEnvScopeOutputObj;
    roles: RoleTagItem[];
    username: string;
  }

  const props = withDefaults(
    defineProps<{
      appList: AppInfoOutputObj[];
      canManage: boolean;
      envList: EnvOutput[];
      menuLoading?: boolean;
      roleFilter?: string;
    }>(),
    { menuLoading: false },
  );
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

  /** 空间成员用户列表 */
  const workspaceUsers = ref<WorkspaceUserOutputObj[]>([]);
  /** 成员列表加载状态 */
  const loading = ref(false);
  const searchValue = useDebouncedRef('', 300) as Ref<string>;
  const { curExceptionType } = useTableEmpty({ filters: searchValue });

  /** 空间角色列表 */
  const roles = computed(() => spaceRolesStore.roles);
  /** 当前表格标题（角色筛选名或全部成员） */
  const heading = computed(() => {
    if (!props.roleFilter || props.roleFilter === 'all') return t('全部');
    return roles.value.find(role => role.roleCode === props.roleFilter)?.name || t('全部');
  });
  /** 当前用户是否为空间管理员 */
  const canManage = computed(() => props.canManage);

  /** 成员视角直接取后端成员列表；可部署范围按角色权限从角色数据交叉得出 */
  const allMembers = computed<Row[]>(() =>
    workspaceUsers.value.map(user => {
      const userRoles = (user.roles ?? [])
        .map(ref => roles.value.find(role => role.roleCode === ref.roleCode))
        .filter((role): role is RoleOutputObj => Boolean(role));
      const deployableRoles = userRoles.filter(role => (role.permissions ?? []).includes(DEPLOY_PERMISSION_KEY));
      const appScope = user.appScope;
      const envScope = user.envScope;
      return {
        /** 成员接口返回 all/apps、all/envs/envTypes 形态，这里转成范围摘要使用的 mode 形态 */
        appScope: { apps: appScope?.apps || [], mode: appScope?.all ? 'all' : 'apps' },
        deployableText: deployableRoles.length ? memberScopeText(deployableRoles).envs : t('不可部署'),
        /** 成员可能同时有 envTypes 和 envs，非 all 统一标为 envs 即可； */
        /** scopeText 会根据两个数组的实际内容同时展示「按环境类型」与「指定环境」 */
        envScope: {
          envs: envScope?.envs || [],
          envTypes: envScope?.envTypes || [],
          mode: envScope?.all ? 'all' : 'envs',
        },
        roles: (user.roles ?? []).map(ref => ({
          builtin: ref.builtin,
          name: ref.name ?? '',
          roleCode: ref.roleCode ?? '',
        })),
        username: user.username ?? '',
      };
    }),
  );

  /** 表格展示数据：把角色聚合出的成员转换为行数据 */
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

  async function fetchMembers() {
    if (!spaceStore.currentSpace) {
      workspaceUsers.value = [];
      return;
    }
    loading.value = true;
    try {
      workspaceUsers.value = await WorkspaceService.listWorkspaceUsers({ workspaceID: spaceStore.currentSpace });
      const usernames = workspaceUsers.value.map(user => user.username!);
      void userNameStore.resolveUserNames(usernames);
    } catch (error) {
      console.error(error);
      workspaceUsers.value = [];
    } finally {
      loading.value = false;
    }
  }

  /** 确认并移除空间成员 */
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
        await WorkspaceService.removeWorkspaceUser(
          { userID: row.username, workspaceID: spaceStore.currentSpace },
          { validateCode: false },
        );
        await refresh();
        Message({ theme: 'success', message: t('删除成功') });
      },
    });
  }

  /** 打开新增成员抽屉 */
  function openAdd() {
    if (!canManage.value) return;
    emits('add-member');
  }

  async function refresh() {
    await spaceRolesStore.fetchRolesList(spaceStore.currentSpace);
    spaceRolesStore.notifyRolesChanged();
    await fetchMembers();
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
      void spaceRolesStore.fetchRolesList(workspaceID);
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
