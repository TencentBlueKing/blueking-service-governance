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
  <Alert
    v-if="visible"
    class="mb-[16px]"
    theme="warning"
  >
    <template #title>
      <i18n-t keypath="工作空间绑定的私有构建机状态异常，请前往蓝盾项目 {0} 进行检查。">
        <a
          class="inline-flex items-center bkms-text-brand"
          :href="bkciNodeListUrl"
          rel="noopener noreferrer"
          target="_blank"
        >
          {{ projectCode }}
          <i class="bkms-icon bkms-icon-jump-link ml-[2px]"></i>
        </a>
      </i18n-t>
    </template>
  </Alert>
</template>

<script setup lang="ts">
  import { computed, onWatcherCleanup, ref, watch } from 'vue';

  import { Alert } from 'bkui-vue';
  import { BkintegrationsBkciService } from '~/api/modules/v1';
  import { buildBkciNodeListUrl, shouldShowBuildNodeStatusWarning } from '~/composables/use-build-node-status';
  import { useSpaceStore } from '~/stores/space';

  import type { BuildNodeBindingStateOutput } from '~/@types/v1/bkintegrations-bkci';

  const spaceStore = useSpaceStore();
  const state = ref<BuildNodeBindingStateOutput | null>(null);

  const projectCode = computed(() => state.value?.projectCode || '');
  const bkciNodeListUrl = computed(() => buildBkciNodeListUrl(projectCode.value));
  const visible = computed(() => shouldShowBuildNodeStatusWarning(state.value));

  async function loadBuildNodeBinding(workspaceID: string) {
    // 切换空间时立即移除旧项目链接，不等新请求返回
    state.value = null;
    if (!workspaceID) return;

    // 即使切回同一空间，也只接受最近一次查询的结果
    let stale = false;
    onWatcherCleanup(() => {
      stale = true;
    });

    // 辅助查询失败时保持静默，不干扰用户发起构建
    const next = await BkintegrationsBkciService.getBuildNodeBinding({ workspaceID }, { interceptorErr: false }).catch(
      () => null,
    );
    if (!stale) state.value = next;
  }

  watch(() => spaceStore.currentSpace, loadBuildNodeBinding, { immediate: true });
</script>
