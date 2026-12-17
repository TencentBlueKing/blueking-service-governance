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

import { useRoute, useRouter } from 'vue-router';
import { useAppDetail } from '~/stores/app-detail';
import { useDeployEnvStore } from '~/stores/deploy-env';
import { useSpaceStore } from '~/stores/space';

/**
 * 部署页按该 key 恢复某个应用的单/多环境选择。
 * 写入方和 deploy.vue 的读取方共用此函数，避免 `${space}:${appName}` 的拼接规则分叉。
 */
export function buildEnvSelectionScopeKey(space?: string, appName?: string) {
  if (!space || !appName) return '';
  return `${space}:${appName}`;
}

/**
 * 跳到部署页并定位到指定环境。
 * HostPort 等「去部署」新开标签页；当前页跳转只调用 prepareDeployEnvSelection，导航方式由调用方决定。
 */
export function useGoDeployEnv() {
  const route = useRoute();
  const router = useRouter();
  const appDetailStore = useAppDetail();
  const deployEnvStore = useDeployEnvStore();
  const spaceStore = useSpaceStore();

  /**
   * 解析当前空间；指定环境时写成该应用的单环境选择，避免部署页先读到历史 multi 缓存。
   * 不负责跳转。
   */
  function prepareDeployEnvSelection(envName?: string) {
    const spaceParam = route.params.space;
    const space = (Array.isArray(spaceParam) ? spaceParam[0] : spaceParam) || spaceStore.currentSpace;
    if (envName) {
      deployEnvStore.updateCurrentEnv(envName);
      deployEnvStore.updateAppEnvSelection(buildEnvSelectionScopeKey(space, appDetailStore.app), {
        mode: 'single',
        selectedEnvs: [envName],
      });
    }
    return space;
  }

  function goDeployEnv(envName: string) {
    const space = prepareDeployEnvSelection(envName);
    const resolved = router.resolve({
      name: 'detail',
      params: {
        space,
        name: appDetailStore.app,
        menuName: 'deployment',
        type: appDetailStore.appType,
      },
      query: { activeTab: 'instance', envName },
    });
    window.open(resolved.href, '_blank');
  }

  return { goDeployEnv, prepareDeployEnvSelection };
}
