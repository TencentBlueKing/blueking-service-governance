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
 */

import { ref } from 'vue';

import { WorkspaceService } from '~/api/modules/v1';
import { useSpaceStore } from '~/stores/space';

import type { ImageRegistryCredentialOutputObj } from '~/@types/v1/workspace';

/**
 * 镜像仓库凭据按需获取。
 *
 * 后端每次调用凭据接口都会写操作记录，因此页面加载阶段不能预取；
 * 只在用户实际查看或复制时请求，并缓存结果避免重复记录。
 */
export function useImageRegistryCredential() {
  const credential = ref<ImageRegistryCredentialOutputObj | null>(null);
  const isLoading = ref(false);

  async function loadCredential(workspaceID?: string, force = false) {
    if (credential.value && !force) return credential.value;

    const id = workspaceID || useSpaceStore().currentSpace;
    if (!id) return null;

    isLoading.value = true;
    try {
      const data = await WorkspaceService.getWorkspaceImageRegistryCredential({ workspaceID: id });
      credential.value = data ?? null;
      return credential.value;
    } finally {
      isLoading.value = false;
    }
  }

  return { credential, isLoading, loadCredential };
}
