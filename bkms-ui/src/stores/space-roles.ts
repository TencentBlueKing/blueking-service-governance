/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *  http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

import { ref, watch } from 'vue';

import { defineStore } from 'pinia';
import { WorkspaceService } from '~/api/modules/v1/workspace';
import { useLatestRequest } from '~/composables/use-latest-request';
import { useAppDetail } from '~/stores/app-detail';
import { useSpaceStore } from '~/stores/space';

import type { ListWorkspaceRolesOutput, ListWorkspaceRolesRequest, RoleOutputObj } from '~/@types/v1/workspace';

/** 后端返回结构即业务结构，内置角色排在自定义角色之后 */
function normalizeSpaceRoles(value: RoleOutputObj[]): RoleOutputObj[] {
  // 接口按创建时间正序返回；自定义角色新→旧展示（最新在最上面），内置角色保持接口顺序排在后面
  const custom = value.filter(role => !role.builtin).reverse();
  return [...custom, ...value.filter(role => role.builtin)];
}

/** 空间角色。角色配置页和各个发布入口共用一份，改完立刻反映到按钮上 */
export const useSpaceRolesStore = defineStore('spaceRoles', () => {
  const appDetailStore = useAppDetail();
  const spaceStore = useSpaceStore();

  const hasLoaded = ref(false);
  const loading = ref(false);
  const error = ref(false);
  const permissions = ref<string[]>([]);
  const roles = ref<RoleOutputObj[]>([]);
  const workspaceID = ref('');

  const requestGuard = useLatestRequest();

  async function fetchRolesList(targetWorkspaceID: string, force = true) {
    if (!targetWorkspaceID) return;
    // 同一空间已加载且非强制刷新时复用缓存，避免重复请求
    if (!force && workspaceID.value === targetWorkspaceID && hasLoaded.value) return;
    const seq = requestGuard.next();
    // 切换空间时先清空，避免请求在途时用旧空间角色判定新空间权限
    if (workspaceID.value !== targetWorkspaceID) {
      hasLoaded.value = false;
      roles.value = [];
      permissions.value = [];
    }
    error.value = false;
    loading.value = true;
    try {
      const res = await WorkspaceService.listWorkspaceRoles<ListWorkspaceRolesRequest, ListWorkspaceRolesOutput>(
        { workspaceID: targetWorkspaceID },
        { needRes: true },
      );
      // 过期响应直接丢弃，避免先发后到的旧空间数据覆盖新空间
      if (!requestGuard.isCurrent(seq)) return;
      permissions.value = res.permissions ?? [];
      roles.value = normalizeSpaceRoles(res.data ?? []);
      hasLoaded.value = true;
      error.value = false;
      workspaceID.value = targetWorkspaceID;
    } catch {
      if (!requestGuard.isCurrent(seq)) return;
      /** 同空间已有可用数据时保留旧数据，避免瞬时刷新失败导致全站权限按钮不可用 */
      if (!hasLoaded.value || workspaceID.value !== targetWorkspaceID) {
        permissions.value = [];
        roles.value = [];
        hasLoaded.value = false;
        error.value = true;
      }
      workspaceID.value = targetWorkspaceID;
    } finally {
      if (requestGuard.isCurrent(seq)) loading.value = false;
    }
  }

  /**
   * 跟随当前空间自动加载角色列表，切换空间后重新拉取。
   * 以路由所在的当前空间为准：appDetail 离开应用详情页不会清空，优先取它会用到过期空间。
   */
  watch(
    () => spaceStore.currentSpace || appDetailStore.appDetail?.workspaceID,
    workspaceID => {
      if (workspaceID) void fetchRolesList(workspaceID, false);
    },
    { immediate: true },
  );

  return { error, fetchRolesList, hasLoaded, loading, permissions, roles, workspaceID };
});
