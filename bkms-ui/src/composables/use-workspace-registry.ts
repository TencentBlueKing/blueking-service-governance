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

import { type MaybeRefOrGetter, computed, reactive, toValue, watch } from 'vue';

import { uniqueId } from 'lodash-es';
import { WorkspaceService } from '~/api/modules/v1/workspace';
import { cancelRequest } from '~/api/request-queue';

export interface WorkspaceRegistryState {
  data: null | { registry: string; username?: string };
  failed: boolean;
  loading: boolean;
  retry: () => Promise<void>;
}

/** 构建镜像、运行镜像和镜像仓库来源共享同一次空间查询。 */
export function useWorkspaceRegistry(
  workspaceID: MaybeRefOrGetter<string>,
  needsRegistry: MaybeRefOrGetter<boolean> = true,
) {
  const registryState = reactive<WorkspaceRegistryState>({ data: null, failed: false, loading: false, retry: load });
  const repoInfoLoading = computed(() => registryState.loading);
  // ImageModeSelect 的推送指引只在用户查看时另行获取密码。
  const workspaceRepoInfo = computed(() => {
    const data = registryState.data;
    return data ? { repositoryAddress: data.registry, username: data.username ?? '', password: '' } : null;
  });

  // getWorkspace 默认每次都是新请求 ID，拦截器不会自动取消上一次查询。
  let requestTag = '';
  let loaded = false;

  async function cancelInFlight() {
    if (!requestTag) return;

    const tag = requestTag;
    requestTag = '';
    await cancelRequest(tag);
  }

  async function load() {
    const id = toValue(workspaceID);
    // 同一空间内切换来源，复用已完成或进行中的查询，包括未绑定仓库的结果。
    if (!id || !toValue(needsRegistry) || loaded || registryState.loading) return;

    requestTag = uniqueId('workspace-registry-');
    const currentTag = requestTag;
    registryState.loading = true;
    registryState.failed = false;
    try {
      const { imageRegistry } = await WorkspaceService.getWorkspace(
        { workspaceID: id },
        { interceptorErr: false, id: currentTag },
      );
      // 取消请求或测试里未真正 abort 的旧响应，都不能写回当前空间。
      if (currentTag !== requestTag || toValue(workspaceID) !== id) return;

      loaded = true;
      registryState.data = imageRegistry?.registry
        ? { registry: imageRegistry.registry, username: imageRegistry.username }
        : null;
    } catch (error) {
      if (isAbortError(error) || currentTag !== requestTag) return;
      if (toValue(workspaceID) === id) registryState.failed = true;
    } finally {
      if (currentTag === requestTag) registryState.loading = false;
    }
  }

  watch(
    [() => toValue(workspaceID), () => toValue(needsRegistry)],
    async ([id], [previousID]) => {
      // 首次监听没有旧空间，直接查询，避免首屏先闪成未配置。
      // 关闭侧栏或切换空间后，先取消旧查询，再按新空间重新拉取。
      if (previousID !== undefined && id !== previousID) {
        loaded = false;
        registryState.data = null;
        registryState.loading = false;
        registryState.failed = false;
        await cancelInFlight();
      }

      void load();
    },
    { immediate: true },
  );

  return { registryState, workspaceRepoInfo, repoInfoLoading };
}

function isAbortError(error: unknown) {
  return error instanceof DOMException && error.name === 'AbortError';
}
