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

import { computed, reactive, watch } from 'vue';

import { WorkspaceService } from '~/api/modules/v1/workspace';

export interface WorkspaceRegistryState {
  data: null | { registry: string; username?: string };
  failed: boolean;
  loading: boolean;
  retry: () => Promise<void>;
}

/** 构建镜像、运行镜像和镜像仓库来源共享同一次空间查询。 */
export function useWorkspaceRegistry(getWorkspaceID: () => string, needsRegistry = () => true) {
  const registryState = reactive<WorkspaceRegistryState>({ data: null, failed: false, loading: false, retry: load });
  const repoInfoLoading = computed(() => registryState.loading);
  // ImageModeSelect 的推送指引只在用户查看时另行获取密码。
  const workspaceRepoInfo = computed(() => {
    const data = registryState.data;
    return data ? { repositoryAddress: data.registry, username: data.username ?? '', password: '' } : null;
  });

  let version = 0;
  let loaded = false;
  async function load() {
    const workspaceID = getWorkspaceID();
    // 同一空间内切换来源，复用已完成或进行中的查询，包括未绑定仓库的结果。
    if (!workspaceID || !needsRegistry() || loaded || registryState.loading) return;

    const current = version;
    registryState.loading = true;
    registryState.failed = false;
    try {
      const { imageRegistry } = await WorkspaceService.getWorkspace({ workspaceID }, { interceptorErr: false });
      if (current !== version) return;

      loaded = true;
      registryState.data = imageRegistry?.registry
        ? { registry: imageRegistry.registry, username: imageRegistry.username }
        : null;
    } catch {
      if (current === version) registryState.failed = true;
    } finally {
      if (current === version) registryState.loading = false;
    }
  }

  watch(
    [getWorkspaceID, needsRegistry],
    ([workspaceID], [previousID]) => {
      // 关闭侧栏或切换空间后，旧请求不能回填新表单，也不能提前结束加载。
      if (workspaceID !== previousID) {
        version++;
        loaded = false;
        registryState.data = null;
        registryState.loading = false;
        registryState.failed = false;
      }

      void load();
    },
    { immediate: true },
  );

  return { registryState, workspaceRepoInfo, repoInfoLoading };
}
