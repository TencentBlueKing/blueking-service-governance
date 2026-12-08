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

import { computed, ref } from 'vue';

import { defineStore } from 'pinia';
import { CodeRepositoriesService } from '~/api/modules/v1/code-repositories';

import type { SourceProviderOutput } from '~/@types/v1/code-repositories';

/**
 * 平台已启用的代码源。
 * 与功能开关分开请求。失败时保留 error 以便重试；成功的空列表表示代码源不可用。
 */
export const useSourceProvidersStore = defineStore('source-providers', () => {
  const providers = ref<SourceProviderOutput[]>([]);
  const loaded = ref(false);
  const error = ref(false);
  const unavailable = computed(() => loaded.value && providers.value.length === 0);
  let pending: null | Promise<boolean> = null;

  async function ensure() {
    if (loaded.value) return true;
    if (pending) return pending;

    error.value = false;
    pending = CodeRepositoriesService.listSourceProviders(undefined, { interceptorErr: false })
      .then(res => {
        providers.value = res ?? [];
        loaded.value = true;
        error.value = false;
        return true;
      })
      .catch(err => {
        error.value = true;
        console.error('获取代码源失败:', err);
        return false;
      })
      .finally(() => {
        pending = null;
      });

    return pending;
  }

  return { providers, loaded, error, unavailable, ensure };
});
