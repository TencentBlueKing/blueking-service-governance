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
          height="40px"
          width="100%"
        />
        <div
          v-for="n in 2"
          :key="n"
          :class="n === 1 ? 'mb-[24px]' : ''"
        >
          <div class="flex items-center justify-between mb-[16px]">
            <Layout.shape
              :height="18"
              :width="120"
            />
            <Layout.shape
              :height="18"
              :width="64"
            />
          </div>
          <Layout.shape
            class="mb-[8px] !block"
            :height="14"
            :width="48"
          />
          <div class="flex flex-col gap-[8px] mb-[16px]">
            <Layout.shape
              v-for="i in 2"
              :key="i"
              class="!block"
              height="40px"
              width="100%"
            />
          </div>
          <Layout.shape
            class="mb-[8px] !block"
            :height="14"
            :width="32"
          />
          <div class="flex flex-col gap-[8px]">
            <Layout.shape
              v-for="i in 3"
              :key="i"
              class="!block"
              height="40px"
              width="100%"
            />
          </div>
        </div>
      </div>
    </template>
    <div
      v-if="member"
      class="h-full min-h-0 flex flex-col"
    >
      <!-- 成员名、并集提示和视角 Tab 固定在详情顶部，不随下方权限内容滚动 -->
      <div class="member-perspective-header shrink-0 px-[24px] pt-[14px] bkms-bg-card">
        <div class="flex items-center mb-[16px]">
          <EntityAvatar
            active
            :size="24"
            type="user"
          />
          <h3 class="ml-[8px] text-[16px] font-bold bkms-text-title">
            <UserDisplay :value="member.username" /> ( {{ member.roles.length }} )
          </h3>
        </div>
        <Alert
          v-if="member.roles.length > 1"
          class="mb-[16px]"
          theme="info"
        >
          {{ $t('成员权限取所有角色的并集') }}
        </Alert>
        <Radio.Group
          v-if="member.roles.length > 1"
          v-model="viewMode"
          class="member-view-switch mb-[16px]"
          type="capsule"
          @change="resetBodyScroll"
        >
          <Radio.Button label="role">{{ $t('角色视角') }}</Radio.Button>
          <Radio.Button label="aggregate">{{ $t('聚合视角') }}</Radio.Button>
        </Radio.Group>
      </div>
      <div
        ref="bodyRef"
        class="member-perspective-body flex-1 min-h-0 overflow-auto px-[24px] pb-[14px]"
      >
        <MemberEffectivePermissionsPanel
          v-if="member.roles.length > 1 && viewMode === 'aggregate'"
          :app-list="appList"
          :env-list="envList"
          :member="member"
        />
        <template v-if="member.roles.length <= 1 || viewMode === 'role'">
          <ToggleCard
            v-for="role in member.roles"
            :key="role.roleCode"
            class="mb-[24px] last:mb-0"
            content-class="!mt-[16px] !pt-0"
            type="normal"
          >
            <template #title>
              <span class="ml-[8px] font-bold text-[14px] select-none">{{ $t('角色') }}：{{ role.name }}</span>
              <Tag
                v-if="role.builtin"
                class="ml-[8px] pointer-events-none"
                size="small"
              >
                {{ $t('内置') }}
              </Tag>
            </template>
            <template
              v-if="canManage"
              #header-right
            >
              <Button
                size="small"
                text
                theme="primary"
                @click="handleQuitRole(role)"
              >
                {{ isSelf ? $t('退出该角色') : $t('移出该角色') }}
              </Button>
            </template>
            <h5 class="mb-[8px] text-[12px] font-bold bkms-text-title">{{ $t('生效范围') }}</h5>
            <RoleScopeView
              :apps="roleScopeText(role).apps"
              :envs="roleScopeText(role).envs"
            />
            <h5 class="mt-[16px] mb-[8px] text-[12px] font-bold bkms-text-title">{{ $t('权限') }}</h5>
            <RolePermissionView
              :env-list="envList"
              :env-scope="role.envScope"
              :is-admin="role.builtin && role.roleCode === 'admin'"
              :permissions="role.permissions ?? []"
            />
          </ToggleCard>
        </template>
      </div>
    </div>
    <div
      v-else
      class="h-full flex items-center justify-center"
    >
      <BkmsException
        scene="part"
        :title="$t('暂无数据')"
        type="empty"
      />
    </div>
  </ContentSkeleton>
</template>

<script setup lang="ts">
  import { computed, h, ref, watch } from 'vue';

  import { Alert, Button, InfoBox, Radio, Tag } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import ContentSkeleton from '~/components/skeleton/content-skeleton.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import UserDisplay from '~/components/user-display.vue';
  import { useSpaceStore } from '~/stores/space';
  import { useSpaceRolesStore } from '~/stores/space-roles';
  import { useUserStore } from '~/stores/user';

  import EntityAvatar from '../components/entity-avatar.vue';
  import { useRoleScopeDisplay } from '../composables/use-role-scope-display';
  import { type EditableRole, type RemoveMemberParams, useSpaceRoleUpdate } from '../composables/use-space-role-update';
  import RolePermissionView from '../role/role-permission-view.vue';
  import RoleScopeView from '../role/role-scope-view.vue';
  import MemberEffectivePermissionsPanel from './member-effective-permissions-panel.vue';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type { RoleOutputObj } from '~/@types/v1/workspace';

  const props = withDefaults(
    defineProps<{
      appList: AppInfoOutputObj[];
      canManage: boolean;
      envList: EnvOutput[];
      loading?: boolean;
      member: null | { roles: RoleOutputObj[]; username: string };
    }>(),
    { loading: false },
  );

  const { t } = useI18n();
  const { removeRoleMember } = useSpaceRoleUpdate();
  const spaceStore = useSpaceStore();
  const spaceRolesStore = useSpaceRolesStore();
  const userStore = useUserStore();
  /** 操作对象是否为当前登录用户 */
  const isSelf = computed(() => props.member?.username === userStore.currentUsername);
  const { roleScopeText } = useRoleScopeDisplay(
    () => props.appList,
    () => props.envList,
  );
  /** 成员详情展示视角：角色视角或聚合视角 */
  const viewMode = ref<'aggregate' | 'role'>('role');
  /** 详情滚动容器引用，用于切换时重置滚动位置 */
  const bodyRef = ref<HTMLElement | null>(null);

  /** 让成员退出指定角色（唯一角色时提示将失去全部权限） */
  function handleQuitRole(role: RoleOutputObj) {
    const member = props.member;
    if (!member) return;
    const { username } = member;
    const isLastRole = member.roles.length === 1;
    InfoBox({
      title: t('确定让该成员退出这个角色？'),
      contentAlign: 'left',
      content: h('div', [
        h('div', [`${t('成员')}：`, h(UserDisplay, { class: 'bkms-text-title', value: username })]),
        h('div', { class: 'mt-[4px]' }, [`${t('角色')}：`, h('span', { class: 'bkms-text-title' }, role.name)]),
        h(
          'p',
          { class: 'mt-[16px] px-[16px] py-[12px] bkms-bg-page' },
          isLastRole
            ? t('这是该成员唯一的角色，退出后他在此空间将没有权限')
            : t('退出后该成员将失去此角色的所有权限，其他角色不受影响'),
        ),
      ]),
      confirmText: t('退出'),
      cancelText: t('取消'),
      confirmButtonTheme: 'danger',
      onConfirm: async () => {
        const params: RemoveMemberParams = {
          role: role as EditableRole,
          username,
        };
        await removeRoleMember(params);
        await spaceRolesStore.fetchRolesList(spaceStore.currentSpace);
      },
    });
  }

  /** 将详情内容区滚动位置重置到顶部 */
  function resetBodyScroll() {
    if (bodyRef.value) bodyRef.value.scrollTop = 0;
  }

  watch(
    () => props.member?.username,
    () => {
      viewMode.value = 'role';
      resetBodyScroll();
    },
  );
</script>
