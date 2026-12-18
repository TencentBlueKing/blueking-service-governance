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

import { ref, shallowRef, watch } from 'vue';

import { random } from 'bkui-vue/lib/shared';
import { defineStore } from 'pinia';
import { CfgswitchService } from '~/api/modules/v1/cfgswitch';
import { WorkspaceService } from '~/api/modules/v1/workspace';
import { i18n } from '~/modules/i18n';

import type {
  CreateWorkspaceRequest,
  DeleteWorkspaceRequest,
  ListWorkspacesRequest,
  UpdateWorkspaceInfoRequest,
  WorkspaceInfoOutputObj,
} from '~/@types/v1/workspace';

type RainbowTConfStatus = 'disabled' | 'enabled' | 'error' | 'idle' | 'loading';

export const useSpaceStore = defineStore('space', () => {
  const list = ref<WorkspaceInfoOutputObj[]>([]);
  const currentSpace = ref<string>('');
  const routeViewKey = shallowRef(random(10));
  // 当前空间详情
  const workspaceDetail = ref<null | WorkspaceInfoOutputObj>(null);
  const isBoundExistedBKCIProject = ref<boolean>(false);
  const isLoading = ref<boolean>(false);
  const rainbowTConfStatus = ref<RainbowTConfStatus>('idle');
  let workspaceRevision = 0;

  watch(
    currentSpace,
    () => {
      workspaceRevision += 1;
      rainbowTConfStatus.value = 'idle';
    },
    { flush: 'sync' },
  );

  async function fetchRainbowTConf() {
    const workspaceID = currentSpace.value;
    if (!workspaceID || rainbowTConfStatus.value === 'loading') return;

    const revision = workspaceRevision;
    rainbowTConfStatus.value = 'loading';
    try {
      const switches = await CfgswitchService.getCfgSwitches({ workspaceID }, { interceptorErr: false });
      if (revision !== workspaceRevision) return;
      rainbowTConfStatus.value = switches?.rainbowTConf === true ? 'enabled' : 'disabled';
    } catch {
      if (revision === workspaceRevision) {
        rainbowTConfStatus.value = 'error';
      }
    }
  }

  // 空间状态
  enum SpaceState {
    Disabled = 'Disabled',
    Processing = 'Processing',
    Ready = 'Ready',
  }

  // 空间分类
  const statusTab = ref('');

  // 使用全局 i18n 实例（store setup 内不可调用组件级 useI18n，vue-i18n ≥11.1.12 会抛错）
  const repositoryTypeMap: Record<string, string> = {
    system: i18n.global.t('系统内置'),
  };

  function getRepositoryTypeName(type?: string) {
    if (type && repositoryTypeMap?.[type]) {
      return repositoryTypeMap[type];
    }
    if (type) {
      return type;
    }
    return '--';
  }

  // 兼容既有调用方：获取失败时返回空数组，并保留上一次成功的列表。
  function handleGetWorkspaceList(params?: Partial<ListWorkspacesRequest>) {
    return refreshWorkspaceList(params).catch(() => []);
  }

  // 显式刷新入口：失败时保留列表并抛错，供错误空态和轮询判断请求结果。
  async function refreshWorkspaceList(params?: Partial<ListWorkspacesRequest>) {
    isLoading.value = true;
    try {
      list.value = await WorkspaceService.listWorkspaces(params);
      validateSpace();
      return list.value;
    } finally {
      isLoading.value = false;
    }
  }
  // 创建空间
  async function handleCreateWorkspace(params: CreateWorkspaceRequest) {
    return await WorkspaceService.createWorkspace(params)
      .then(() => true)
      .catch(() => false);
  }
  // 更新空间
  async function handleUpdateWorkspace(params: UpdateWorkspaceInfoRequest) {
    return await WorkspaceService.updateWorkspaceInfo(params)
      .then(() => true)
      .catch(() => false);
  }
  // 删除空间
  async function handleDeleteWorkspace(params: DeleteWorkspaceRequest) {
    return await WorkspaceService.deleteWorkspace(params)
      .then(() => true)
      .catch(() => false);
  }

  // 更新当前space缓存
  function updateCurrentSpace(space: string) {
    currentSpace.value = space;
    validateSpace();
    updateSpaceSource();
  }

  // 更新当前space source
  function updateSpaceSource() {
    const spaceData = list.value.find(space => space.id === currentSpace.value);
    if (spaceData) {
      workspaceDetail.value = spaceData;
      isBoundExistedBKCIProject.value = spaceData.bkSystems?.isBoundExistedBKCIProject ?? false;
    } else {
      workspaceDetail.value = null;
      isBoundExistedBKCIProject.value = false;
    }
  }

  // 校验space正确
  function validateSpace() {
    if (!currentSpace.value || !list.value?.length) return;
    const exist = list.value.find(item => item.id === currentSpace.value);
    if (!exist) {
      console.warn(`${currentSpace.value} is not in workspace list`);
      currentSpace.value = '';
    }
  }

  function handleChangeStatusTab(type: string) {
    statusTab.value = type;
  }

  // 详情接口确认空间可访问后，同步修正可能已过期的空间列表缓存。
  function upsertWorkspace(workspace: WorkspaceInfoOutputObj) {
    const index = list.value.findIndex(item => item.id === workspace.id);
    if (index === -1) {
      list.value.push(workspace);
      return;
    }
    list.value.splice(index, 1, workspace);
  }

  function refreshRouteViewKey() {
    routeViewKey.value = random(10);
  }

  return {
    list,
    currentSpace,
    workspaceDetail,
    isBoundExistedBKCIProject,
    isLoading,
    rainbowTConfStatus,
    fetchRainbowTConf,
    statusTab,
    // 对外保持 spaceState 键名不变，避免影响大量既有调用方（spaceStore.spaceState.XXX）
    spaceState: SpaceState,
    routeViewKey,
    getRepositoryTypeName,
    validateSpace,
    updateCurrentSpace,
    handleGetWorkspaceList,
    refreshWorkspaceList,
    handleCreateWorkspace,
    handleUpdateWorkspace,
    handleDeleteWorkspace,
    handleChangeStatusTab,
    upsertWorkspace,
    refreshRouteViewKey,
  };
});
