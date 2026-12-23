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
  <main class="flex h-[calc(100%+32px)] -mx-[16px] -my-[16px] min-h-0 bkms-bg-page">
    <!-- 骨架屏必须包住整个 ResizeLayout：只包主区会让侧栏在加载态空白 -->
    <Skeleton
      :loading="pageLoading"
      theme="gray"
    >
      <template #loading>
        <div class="flex h-full w-full">
          <div class="w-[280px] shrink-0 flex flex-col gap-[12px] px-[16px] py-[12px]">
            <Layout.shape
              height="32px"
              width="100%"
            />
            <Layout.shape
              height="32px"
              width="100%"
            />
            <Layout.shape
              height="36px"
              width="100%"
            />
            <Layout.shape
              height="36px"
              width="100%"
            />
          </div>
          <div class="flex-1 flex flex-col gap-[16px] px-[24px] py-[18px]">
            <Layout.shape
              height="20px"
              width="160px"
            />
            <Layout.shape
              height="40px"
              width="100%"
            />
            <div class="flex items-center gap-[16px]">
              <Layout.shape
                height="20px"
                width="110px"
              />
              <Layout.shape
                height="20px"
                width="50%"
              />
            </div>
            <Layout.table :rows="8" />
          </div>
        </div>
      </template>
      <ResizeLayout
        :border="false"
        class="flex-1 min-w-0 min-h-0"
        collapsible
        :initial-divide="280"
        :max="400"
        :min="280"
      >
        <template #aside>
          <div class="h-full w-full bkms-bg-page flex flex-col min-h-0">
            <div class="px-[16px] py-[12px]">
              <Radio.Group
                v-model="perspective"
                class="perspective-switch mb-[12px] flex w-full"
                type="capsule"
              >
                <Radio.Button
                  class="flex-1"
                  label="role"
                  >{{ $t('角色视角') }}</Radio.Button
                >
                <Radio.Button
                  class="flex-1"
                  label="member"
                  >{{ $t('成员视角') }}</Radio.Button
                >
              </Radio.Group>
              <Button
                v-if="perspective === 'role'"
                v-bk-tooltips="{ content: $t('仅空间管理员可以修改'), disabled: canManage }"
                class="w-full mb-[12px] bkms-bg-card"
                :disabled="!canManage"
                @click="openRoleCreate()"
              >
                <Plus
                  :height="24"
                  :width="24"
                />
                {{ $t('新建角色') }}
              </Button>
              <Button
                v-else
                v-bk-tooltips="{ content: $t('仅空间管理员可以修改'), disabled: canManage }"
                class="w-full mb-[12px] bkms-bg-card"
                :disabled="!canManage"
                @click="isAddMemberShow = true"
              >
                <Plus
                  :height="24"
                  :width="24"
                />
                {{ $t('新增成员') }}
              </Button>
              <Input
                v-model.trim="keyword"
                clearable
                :placeholder="
                  createPlaceholder({
                    type: 'searchSelect',
                    labels: perspective === 'role' ? ['角色名称'] : ['成员'],
                  })
                "
                type="search"
              />
            </div>
            <div
              v-if="perspective === 'role'"
              class="flex-1 min-h-0 flex flex-col"
            >
              <ContentSkeleton
                :loading="spaceRolesStore.loading"
                theme="gray"
              >
                <template #loading>
                  <div class="flex flex-col gap-[16px] px-[16px] mt-[16px]">
                    <Layout.shape
                      v-for="n in 7"
                      :key="n"
                      class="!block"
                      height="20px"
                      width="100%"
                    />
                  </div>
                </template>
                <EntityListRow
                  v-if="!keyword.trim()"
                  :active="activeId === 'all'"
                  :count="workspaceUsers.length"
                  divided
                  @select="activeId = 'all'"
                >
                  <span class="inline-flex shrink-0 w-[20px] justify-center">
                    <i
                      :class="[
                        'bkms-icon bkms-icon-quanbu-xuanzhong text-[20px]',
                        activeId === 'all' ? 'bkms-text-brand' : 'bkms-text-secondary',
                      ]"
                    ></i>
                  </span>
                  <span class="text-[12px] truncate ml-[8px]">{{ $t('全部') }}</span>
                </EntityListRow>
                <div
                  v-if="filteredRoles.length"
                  class="flex-1 overflow-auto mb-[16px] mt-[8px]"
                >
                  <EntityListItem
                    v-for="role in filteredRoles"
                    :key="role.roleCode"
                    :active="isSelected(role.roleCode)"
                    :entity="role"
                    type="role"
                    @select="selectRole(role.roleCode)"
                  >
                    <template #actions>
                      <!-- 角色（含内置）可见：克隆到新角色；无管理权限时置灰，上层拦截 -->
                      <i
                        v-bk-tooltips="actionTip($t('克隆'))"
                        class="bkms-icon bkms-icon-clone p-[3px] text-[16px]"
                        :class="actionClass()"
                        @click="openRoleCreate(role)"
                      ></i>
                      <!-- 内置角色只有克隆；编辑和删除入口只给自定义角色 -->
                      <template v-if="!role.builtin">
                        <EditLine
                          v-bk-tooltips="actionTip($t('编辑'))"
                          class="p-[3px] text-[16px]"
                          :class="actionClass()"
                          @click="openRoleEdit(role)"
                        />
                        <Del
                          v-bk-tooltips="actionTip($t('删除'))"
                          class="p-[3px] text-[16px]"
                          :class="actionClass('danger')"
                          @click="requestDeleteRole(role)"
                        />
                      </template>
                    </template>
                  </EntityListItem>
                </div>
                <div
                  v-else
                  class="flex-1 overflow-auto"
                >
                  <TableException
                    v-if="keyword"
                    type="search"
                    @clear="keyword = ''"
                  />
                  <div
                    v-else
                    class="py-[16px] px-[12px] text-[12px] bkms-text-disabled text-center"
                  >
                    {{ $t('暂无数据') }}
                  </div>
                </div>
              </ContentSkeleton>
            </div>
            <div
              v-else
              class="flex-1 min-h-0 flex flex-col"
            >
              <ContentSkeleton
                :loading="memberListLoading"
                theme="gray"
              >
                <template #loading>
                  <div class="flex flex-col gap-[16px] px-[16px] pt-[8px]">
                    <Layout.shape
                      v-for="n in 7"
                      :key="n"
                      class="!block"
                      height="20px"
                      width="100%"
                    />
                  </div>
                </template>
                <div class="flex-1 overflow-auto mb-[16px] mt-[8px]">
                  <EntityListItem
                    v-for="item in filteredMembers"
                    :key="item.username"
                    :active="item.username === activeMemberUsername"
                    :entity="item"
                    type="user"
                    @select="activeMemberUsername = item.username || ''"
                  >
                    <template #actions>
                      <Del
                        v-bk-tooltips="actionTip($t('删除'))"
                        class="p-[3px] text-[16px]"
                        :class="actionClass('danger')"
                        @click="requestDeleteMember(item)"
                      />
                    </template>
                  </EntityListItem>
                  <TableException
                    v-if="!filteredMembers.length && keyword"
                    type="search"
                    @clear="keyword = ''"
                  />
                  <div
                    v-else-if="!filteredMembers.length"
                    class="py-[16px] px-[12px] text-[12px] bkms-text-disabled text-center"
                  >
                    {{ $t('暂无数据') }}
                  </div>
                </div>
              </ContentSkeleton>
            </div>
            <div class="px-[16px] py-[12px] border-t bkms-line-light shrink-0">
              <Button
                text
                theme="primary"
                @click="openPermissionMatrix"
                >{{ $t('查看内置权限模型') }}</Button
              >
            </div>
          </div>
        </template>
        <template #main>
          <div
            class="flex-1 min-w-0 min-h-0 h-full bkms-bg-card"
            :class="perspective === 'member' && !memberListLoading ? 'overflow-hidden' : 'overflow-auto'"
          >
            <!-- 视图一：角色视角选中某个具体角色时的详情，默认视图 -->
            <SpaceRoles
              v-if="perspective === 'role' && activeId !== 'all'"
              v-model:active-id="activeId"
              :app-list="appList"
              :can-manage="canManage"
              :env-list="envList"
              :refresh-key="roleMembersRefreshKey"
              :removing-username="removingUsername"
              @add-member="openRoleMember"
              @clone-role="openRoleCreate"
              @delete-role="requestDeleteRole"
              @edit-role="openRoleEdit"
              @remove-member="removeRoleMember"
              @role-updated="refreshMemberPageData"
            />
            <!-- 视图二：角色视角的全部成员 / 某角色的成员表 -->
            <MemberTable
              v-else-if="perspective === 'role'"
              :app-list="appList"
              :can-manage="canManage"
              :env-list="envList"
              :loading="memberListLoading"
              :menu-loading="spaceRolesStore.loading"
              :role-filter="activeId"
              :users="workspaceUsers"
              @add-member="isAddMemberShow = true"
              @changed="refreshMemberPageData"
              @refresh="refreshMemberPageData"
            />
            <!-- 视图三：成员视角选中成员的详情 -->
            <MemberPerspective
              v-else
              :app-list="appList"
              :can-manage="canManage"
              :env-list="envList"
              :loading="memberListLoading"
              :member="activeMember"
              @changed="refreshMemberPageData"
            />
          </div>
        </template>
      </ResizeLayout>
    </Skeleton>
  </main>

  <Sideslider
    v-model:is-show="isMatrixShow"
    :title="$t('内置权限模型')"
    :width="960"
  >
    <PermissionMatrix
      :key="matrixKey"
      class="px-[24px] pt-[18px]"
    />
  </Sideslider>

  <!-- 成员视角的「新增成员」：把用户加进空间，可同时选角色 -->
  <MemberAddSlider
    v-model:is-show="isAddMemberShow"
    :app-list="appList"
    :can-manage="canManage"
    :env-list="envList"
    @added="refreshMemberPageData"
  />

  <!-- 角色视角的「新建角色」和「克隆」，source 为克隆来源；克隆只带来源的生效范围和权限，不带成员 -->
  <RoleCreateDrawer
    v-model:is-show="isRoleCreateShow"
    :app-list="appList"
    :env-list="envList"
    :source="roleCreateSource"
    @created="handleRoleCreated"
  />

  <!-- 角色详情「编辑角色」：合并生效范围与权限配置，保持与新建/克隆一致的联动体验 -->
  <RoleEditDrawer
    v-model:is-show="isRoleEditShow"
    :app-list="appList"
    :env-list="envList"
    :role="actionRole"
    @saved="handleRoleEditSaved"
  />

  <!-- 角色详情「新增成员」：只往当前角色加人，和上面的空间新增成员不同 -->
  <RoleMemberDialog
    v-model:is-show="isRoleMemberShow"
    :role="actionRole"
    @saved="handleRoleMemberSaved"
  />
</template>

<script setup lang="ts">
  import { computed, h, onMounted, ref, watch } from 'vue';

  import { Button, InfoBox, Input, Message, Radio, ResizeLayout, Sideslider } from 'bkui-vue';
  import { Del, EditLine, Plus } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { AppService, EnvService } from '~/api/modules/v1';
  import { WorkspaceService } from '~/api/modules/v1/workspace';
  import ContentSkeleton from '~/components/skeleton/content-skeleton.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import UserDisplay from '~/components/user-display.vue';
  import { useLatestRequest } from '~/composables/use-latest-request';
  import { useSearchPlaceholder } from '~/composables/use-search-placeholder';
  import { useSpaceStore } from '~/stores/space';
  import { useSpaceRolesStore } from '~/stores/space-roles';
  import { useUserNameStore } from '~/stores/user-name';

  import EntityListItem from './components/entity-list-item.vue';
  import EntityListRow from './components/entity-list-row.vue';
  import { type EditableRole, type RemoveMemberParams, useSpaceRoleUpdate } from './composables/use-space-role-update';
  import PermissionMatrix from './role/permission-matrix.vue';
  import RoleCreateDrawer from './role/role-create-drawer.vue';
  import RoleEditDrawer from './role/role-edit-drawer.vue';
  import RoleMemberDialog from './role/role-member-dialog.vue';
  import SpaceRoles from './role/space-roles.vue';
  import MemberAddSlider from './user/member-add-slider.vue';
  import MemberPerspective from './user/member-perspective.vue';
  import MemberTable from './user/member-table.vue';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type { RoleOutputObj, WorkspaceDetailOutputObj, WorkspaceUserOutputObj } from '~/@types/v1/workspace';

  const spaceStore = useSpaceStore();
  const spaceRolesStore = useSpaceRolesStore();
  const userNameStore = useUserNameStore();
  const { t } = useI18n();
  const { createPlaceholder } = useSearchPlaceholder();
  const memberRequestGuard = useLatestRequest();
  const { removeRoleMember: updateRemoveRoleMember } = useSpaceRoleUpdate();

  /** 角色列表搜索关键词 */
  const keyword = ref('');
  /** 底部详情区当前展示的实体类型（角色或成员） */
  const perspective = ref<'member' | 'role'>('role');
  /** 'all' 是「全部成员」视图的哨兵值，不对应任何真实角色 */
  const activeId = ref('all');
  /** 页面初始化数据加载状态 */
  const initLoading = ref(true);

  /** 弹层状态 */
  /** 是否展示权限矩阵弹窗 */
  const isMatrixShow = ref(false);
  /** 权限矩阵每次打开都重建，避免沿用上次点过的高亮列 */
  const matrixKey = ref(0);
  /** 是否展示新增成员抽屉 */
  const isAddMemberShow = ref(false);
  /** 是否展示新建/克隆角色抽屉 */
  const isRoleCreateShow = ref(false);
  /** 是否展示编辑角色抽屉 */
  const isRoleEditShow = ref(false);
  /** 是否展示角色成员管理弹窗 */
  const isRoleMemberShow = ref(false);
  /** 非 null 表示克隆，新建角色时为 null */
  const roleCreateSource = ref<null | RoleOutputObj>(null);
  /** 角色编辑类弹层共用的操作对象，不随视图切换清空 */
  const actionRole = ref<null | RoleOutputObj>(null);
  /** 当前空间信息 */
  const workspace = ref<WorkspaceDetailOutputObj>();
  /** 当前空间应用列表，供范围选择使用 */
  const appList = ref<AppInfoOutputObj[]>([]);
  /** 当前空间环境列表，供范围选择使用 */
  const envList = ref<EnvOutput[]>([]);
  /** 成员视角的选中项与列表；角色编码在这里映射成角色对象，供详情和范围摘要复用 */
  const activeMemberUsername = ref('');
  /** 空间成员用户列表 */
  const workspaceUsers = ref<WorkspaceUserOutputObj[]>([]);
  /** 成员列表加载状态 */
  const memberListLoading = ref(false);
  /** 正在移出角色的成员，用于该行等待提示 */
  const removingUsername = ref('');
  /** 角色成员变更后自增，驱动角色详情成员列表重新拉取 */
  const roleMembersRefreshKey = ref(0);

  /**
   * 首屏加载使用页面级 Skeleton，后续切换/刷新由各列表与子组件自己渲染骨架；
   * 角色请求失败时结束骨架，避免页面卡在 loading（错误由全局拦截器提示）。
   */
  const pageLoading = computed(() => {
    if (initLoading.value) return true;
    if (spaceRolesStore.error) return false;
    return !spaceRolesStore.hasLoaded;
  });
  /** 管理权限取自工作空间详情，角色列表本身不包含这个信息 */
  const canManage = computed(() => Boolean(workspace.value?.currentUserIsSpaceAdmin));
  /** 当前空间角色列表 */
  const roles = computed(() => spaceRolesStore.roles);
  /** 按关键词过滤后的角色列表 */
  const filteredRoles = computed(() => {
    const text = keyword.value.trim().toLowerCase();
    if (!text) return roles.value;
    return roles.value.filter(role => (role.name ?? '').toLowerCase().includes(text));
  });
  /** 由角色成员聚合出的空间成员列表 */
  const memberList = computed(() =>
    workspaceUsers.value.map(user => ({
      roles: (user.roles ?? [])
        .map(ref => roles.value.find(role => role.roleCode === ref.roleCode))
        .filter((role): role is RoleOutputObj => Boolean(role)),
      username: user.username ?? '',
    })),
  );
  /** 按关键词过滤后的成员列表 */
  const filteredMembers = computed(() => {
    const text = keyword.value.trim().toLowerCase();
    if (!text) return memberList.value;
    return memberList.value.filter(item => {
      const displayName = userNameStore.getDisplayName(item.username).toLowerCase();
      return displayName.includes(text) || item.username.toLowerCase().includes(text);
    });
  });
  /** 当前选中的成员详情，用于成员视角展示 */
  const activeMember = computed(
    () => memberList.value.find(item => item.username === activeMemberUsername.value) || null,
  );

  /** 只读态只做视觉禁用；真正的权限兜底在各操作函数里，避免漏拦 */
  function actionClass(tone: 'danger' | 'default' = 'default') {
    if (!canManage.value) return 'cursor-not-allowed bkms-text-disabled';
    return tone === 'danger'
      ? 'cursor-pointer bkms-text-secondary hover:text-bkms-danger-2'
      : 'cursor-pointer bkms-text-secondary hover:bkms-text-brand';
  }
  /** 把「仅空间管理员可修改」收敛到一处，避免每个按钮重复拼 tooltip */
  function actionTip(label: string) {
    return canManage.value ? label : t('仅空间管理员可以修改');
  }

  /** 删除确认的通用内容：对象名称 + 灰底影响说明 */
  function confirmContent(label: string, name: ReturnType<typeof h> | string, notice: string) {
    return h('div', [
      h('div', [`${label}：`, h('span', { class: 'bkms-text-title' }, name)]),
      h('p', { class: 'mt-[16px] px-[16px] py-[12px] bkms-bg-page' }, notice),
    ]);
  }

  /** 新建或克隆成功后刷新角色与成员数据，并选中新角色 */
  async function handleRoleCreated(roleName: string) {
    await refreshMemberPageData();
    const created = spaceRolesStore.roles.find(role => role.name === roleName);
    if (created?.roleCode) activeId.value = created.roleCode;
  }

  /** 生效范围/权限变化会影响成员的汇总范围展示，保存后同步选中角色并刷新成员数据 */
  function handleRoleEditSaved() {
    syncActiveRole();
    void refreshMemberPageData();
  }

  /** 角色成员变化后要同时刷新角色详情成员表、空间成员列表与管理员标记 */
  function handleRoleMemberSaved() {
    syncActiveRole();
    roleMembersRefreshKey.value += 1;
    void refreshMemberPageData();
  }

  /**
   * 应用和环境列表两个视图都要用来翻译资源范围，放在页面级拉一次。
   * 这三项失败只降级为空值，页面仍可用，所以这里关掉默认错误提示。
   */
  async function init(workspaceID: string) {
    if (!workspaceID) return;
    initLoading.value = true;
    try {
      const [detail, apps, envs] = await Promise.all([
        WorkspaceService.getWorkspace({ workspaceID }, { validateCode: false }).catch(() => undefined),
        AppService.listApps({ workspaceID }, { interceptorErr: false }).catch(() => []),
        EnvService.listEnvs({ workspaceID }, { interceptorErr: false }).catch(() => []),
      ]);
      workspace.value = detail;
      appList.value = apps || [];
      envList.value = envs || [];
    } finally {
      initLoading.value = false;
    }
  }

  /** 列表项与「全部」哨兵值共用同一套选中判断 */
  function isSelected(roleID?: string) {
    return roleID === activeId.value;
  }

  async function loadMembers(workspaceID: string) {
    if (!workspaceID) {
      memberRequestGuard.invalidate();
      workspaceUsers.value = [];
      memberListLoading.value = false;
      return;
    }
    const request = memberRequestGuard.next();
    memberListLoading.value = true;
    try {
      const users = await WorkspaceService.listWorkspaceUsers({ workspaceID });
      if (!memberRequestGuard.isCurrent(request)) return;
      workspaceUsers.value = users;
      void userNameStore.resolveUserNames(users.map(user => user.username));
    } catch (error) {
      if (!memberRequestGuard.isCurrent(request)) return;
      console.error(error);
      workspaceUsers.value = [];
    } finally {
      if (memberRequestGuard.isCurrent(request)) memberListLoading.value = false;
    }
    if (memberRequestGuard.isCurrent(request) && !activeMemberUsername.value) {
      activeMemberUsername.value = memberList.value[0]?.username || '';
    }
  }

  /** 打开内置权限模型：重建矩阵以回到默认高亮列 */
  function openPermissionMatrix() {
    matrixKey.value += 1;
    isMatrixShow.value = true;
  }

  /** 传 source 表示克隆，会以它预填生效范围和权限；新建时不带成员 */
  function openRoleCreate(source?: RoleOutputObj) {
    if (!canManage.value) return;
    roleCreateSource.value = source || null;
    isRoleCreateShow.value = true;
  }

  /** 编辑角色：合并生效范围与权限，在同一个抽屉里联动调整 */
  function openRoleEdit(role: RoleOutputObj) {
    if (!canManage.value || role.builtin) return;
    actionRole.value = role;
    isRoleEditShow.value = true;
  }

  /** 角色编辑类弹层共用 actionRole，避免为每个弹层维护一份当前角色 */
  function openRoleMember(role: RoleOutputObj) {
    actionRole.value = role;
    isRoleMemberShow.value = true;
  }

  /**
   * 写角色/成员可能让当前用户失去空间管理员身份（如把自己移出管理员角色），
   * 管理按钮的可用态取自工作空间详情，写操作后需要重新拉取。
   */
  async function refreshCanManage() {
    const workspaceID = spaceStore.currentSpace;
    if (!workspaceID) return;
    const detail = await WorkspaceService.getWorkspace({ workspaceID }, { validateCode: false }).catch(() => undefined);
    if (detail) workspace.value = detail;
  }

  /**
   * 写操作完成后由页面统一刷新三份相互影响的数据：
   * 角色列表（角色配置/成员关系，供各视图权限与角色名展示）、
   * 空间成员列表（成员视角/角色成员表的用户与聚合范围）、
   * 空间详情（当前用户的管理员标记）。
   * 子组件只负责写操作并 emit 事件，不再自行拉取，避免刷新散落多处或漏刷；
   * 三个请求互相独立，并发发起减少等待。
   */
  async function refreshMemberPageData() {
    await Promise.all([
      spaceRolesStore.fetchRolesList(spaceStore.currentSpace),
      loadMembers(spaceStore.currentSpace),
      refreshCanManage(),
    ]);
  }

  /** 单角色移除，成功提示由 hook 统一给出；这里只做权限兜底和等待提示 */
  async function removeRoleMember({ role, username }: { role: RoleOutputObj; username: string }) {
    if (!canManage.value) return;
    const params: RemoveMemberParams = {
      role: role as EditableRole,
      username,
    };
    removingUsername.value = username;
    try {
      await updateRemoveRoleMember(params);
      roleMembersRefreshKey.value += 1;
      await refreshMemberPageData();
    } finally {
      removingUsername.value = '';
    }
  }

  /** 成员视角删除成员即移出空间，影响说明与角色视角的成员表保持一致 */
  function requestDeleteMember(member: { username: string }) {
    if (!canManage.value) return;
    InfoBox({
      title: t('确定删除该成员？'),
      contentAlign: 'left',
      content: confirmContent(
        t('成员'),
        h(UserDisplay, { value: member.username }),
        t('删除后该用户将退出此空间的所有角色，请谨慎操作！'),
      ),
      confirmText: t('删除'),
      cancelText: t('取消'),
      confirmButtonTheme: 'danger',
      onConfirm: async () => {
        await WorkspaceService.removeWorkspaceUser(
          { userID: member.username, workspaceID: spaceStore.currentSpace },
          { validateCode: false },
        );
        if (activeMemberUsername.value === member.username) activeMemberUsername.value = '';
        await refreshMemberPageData();
        Message({ theme: 'success', message: t('删除成功') });
      },
    });
  }

  /** 删除角色要二次确认，影响说明里会提示该角色成员将失去权限 */
  function requestDeleteRole(role: RoleOutputObj) {
    if (!canManage.value || role.builtin) return;
    InfoBox({
      title: t('确定删除该角色？'),
      contentAlign: 'left',
      content: confirmContent(t('角色'), role.name ?? '', t('删除后，该角色下的成员将失去此角色的所有权限')),
      confirmText: t('删除'),
      cancelText: t('取消'),
      confirmButtonTheme: 'danger',
      onConfirm: async () => {
        await WorkspaceService.deleteWorkspaceRole({
          roleCode: role.roleCode!,
          workspaceID: spaceStore.currentSpace,
        });
        await refreshMemberPageData();
        Message({ theme: 'success', message: t('删除成功') });
      },
    });
  }

  /** 列表点击只切换详情，不打开任何编辑弹层 */
  function selectRole(roleID?: string) {
    if (!roleID) return;
    activeId.value = roleID;
  }

  /** 只有角色编辑弹层保存时才会触发，此时 actionRole 必然有值 */
  function syncActiveRole() {
    activeId.value = actionRole.value?.roleCode ?? '';
  }

  /** 角色列表刷新后选中项可能已不存在，回落到第一个；'all' 视图不参与回落 */
  watch(
    roles,
    list => {
      if (activeId.value === 'all') return;
      if (list.length && !list.some(role => role.roleCode === activeId.value)) activeId.value = list[0].roleCode ?? '';
    },
    { immediate: true },
  );

  /** 切视角时清空选中并回到默认：角色视角停在「全部」，成员视角由 loadMembers 选中首个成员 */
  watch(perspective, value => {
    keyword.value = '';
    activeId.value = 'all';
    activeMemberUsername.value = '';
    if (value === 'member') void loadMembers(spaceStore.currentSpace);
    else void spaceRolesStore.fetchRolesList(spaceStore.currentSpace);
  });

  onMounted(() => {
    const workspaceID = spaceStore.currentSpace;
    void init(workspaceID);
    void loadMembers(workspaceID);
  });
</script>

<style lang="postcss" scoped>
  :deep(.bk-resize-layout) {
    > .bk-resize-layout-aside {
      transition: none !important;

      .bk-resize-layout-aside-content {
        display: flex;
      }
    }

    > .bk-resize-layout-main {
      display: flex;
      min-width: 0;
      min-height: 0;
    }
  }

  :deep(.bk-resize-layout-collapsed) {
    /* 收起后宽度为 0，组件默认 border-right 会剩 1px 线 */
    > .bk-resize-layout-aside {
      min-width: 0;
      border-right-width: 0;
    }
  }

  .perspective-switch {
    :deep(.bk-radio-button) {
      flex: 1;
      min-width: 0;
    }
  }
</style>
