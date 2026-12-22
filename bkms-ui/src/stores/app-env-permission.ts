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

import { ref } from 'vue';

import { defineStore } from 'pinia';
import { EnvService } from '~/api/modules/v1/env';
import { ENV_LIST } from '~/common/permissions';
import { useLatestRequest } from '~/composables/use-latest-request';
import { useLoadStatus } from '~/composables/use-load-status';

import type { EnvOutput } from '~/@types/v1/env';

interface PendingRequest {
  appID: string;
  promise: Promise<void>;
}

function toEnvNameSet(envs: EnvOutput[]) {
  return new Set(envs.map(env => env.name).filter((name): name is string => !!name));
}

/**
 * 当前应用的环境列表与可部署环境集合，供发布入口共用。
 *
 * WHY：同一个页面有多个发布/观测入口组件各自调用 useSpaceRolePermission，
 * 若各自拉取会重复请求且状态不一致；收口到 store 后可共享 envList 缓存、
 * 复用同应用在途请求，并统一区分「加载中 / 无部署权限 / 接口失败」。
 *
 * envList 按应用缓存；可部署环境是权限结果，不缓存已完成结果，仅复用同应用的在途请求。
 */
export const useAppEnvPermissionStore = defineStore('appEnvPermission', () => {
  const appID = ref('');
  const envList = ref<EnvOutput[]>([]);
  const envListLoaded = ref(false);
  const deployableEnvNames = ref<Set<string>>(new Set());

  const deployLoadStatus = useLoadStatus();
  /** 两份数据独立维护请求序号：envList 可能命中缓存，deploy 每次重拉，互不影响过期判断 */
  const envRequestGuard = useLatestRequest();
  const deployRequestGuard = useLatestRequest();
  /** 同应用并发调用复用同一在途请求，完成后清空，下次加载重新发起 */
  let pendingEnv: null | PendingRequest = null;
  let pendingDeploy: null | PendingRequest = null;

  const deployableEnvsLoaded = deployLoadStatus.isLoaded;
  const deployableEnvsError = deployLoadStatus.isError;

  function resetState(targetAppID: string) {
    appID.value = targetAppID;
    envList.value = [];
    envListLoaded.value = false;
    deployableEnvNames.value = new Set();
  }

  /** 清空缓存和在途记录，并让旧请求的迟到响应全部失效 */
  function reset() {
    envRequestGuard.invalidate();
    deployRequestGuard.invalidate();
    pendingEnv = null;
    pendingDeploy = null;
    resetState('');
    deployLoadStatus.reset();
  }

  /** 切换应用时清空旧应用数据，过期响应的丢弃由各自的 requestGuard 负责 */
  function switchApp(targetAppID: string) {
    if (appID.value === targetAppID) return;
    resetState(targetAppID);
    deployLoadStatus.reset();
  }

  /** 实际请求环境列表：失败按空集合缓存，过期响应直接丢弃 */
  async function requestEnvList(targetAppID: string, seq: number) {
    try {
      const list = await EnvService.listAppEnvs({ appID: targetAppID });
      if (!envRequestGuard.isCurrent(seq)) return;
      envList.value = list;
      envListLoaded.value = true;
    } catch {
      if (!envRequestGuard.isCurrent(seq)) return;
      envList.value = [];
      envListLoaded.value = true;
    } finally {
      if (envRequestGuard.isCurrent(seq)) pendingEnv = null;
    }
  }

  /**
   * 环境列表用于展示名、特性环境来源解析，失败降级为空集合。
   * 按当前应用缓存；同应用并发调用复用同一在途请求。
   */
  async function loadEnvList(targetAppID: string) {
    if (envListLoaded.value) return;
    if (pendingEnv?.appID === targetAppID) return pendingEnv.promise;

    const seq = envRequestGuard.next();
    const promise = requestEnvList(targetAppID, seq);
    pendingEnv = { appID: targetAppID, promise };
    return promise;
  }

  /** 实际请求可部署环境：仅最新请求写回状态，失败保留空集合并标记 error */
  async function requestDeployableEnvs(targetAppID: string, seq: number) {
    try {
      const list = await EnvService.listAppEnvs({ appID: targetAppID, perm: ENV_LIST.PERM_DEPLOY });
      /** 切换应用后迟到的旧响应直接丢弃，避免覆盖新应用状态 */
      if (!deployRequestGuard.isCurrent(seq)) return;
      deployableEnvNames.value = toEnvNameSet(list);
      deployLoadStatus.succeed();
    } catch {
      if (!deployRequestGuard.isCurrent(seq)) return;
      deployableEnvNames.value = new Set();
      deployLoadStatus.fail();
    } finally {
      if (deployRequestGuard.isCurrent(seq)) pendingDeploy = null;
    }
  }

  /**
   * 可部署环境用于部署权限判定，失败时上层据此提示接口故障。
   * 每次加载都会重新请求，避免角色权限变更后仍沿用旧结果；仅同应用在途请求复用。
   */
  async function loadDeployableEnvs(targetAppID: string) {
    if (pendingDeploy?.appID === targetAppID) return pendingDeploy.promise;

    const seq = deployRequestGuard.next();
    deployableEnvNames.value = new Set();
    deployLoadStatus.start();
    const promise = requestDeployableEnvs(targetAppID, seq);
    pendingDeploy = { appID: targetAppID, promise };
    return promise;
  }

  /**
   * 按应用加载：envList 缓存复用，可部署环境每次重新拉取。
   * 同一页面多个权限消费组件同时调用时，由 store 内 pending 复用同一在途请求。
   */
  async function loadAppEnvPermission(targetAppID: string) {
    if (!targetAppID) {
      reset();
      return;
    }
    switchApp(targetAppID);
    await Promise.all([loadEnvList(targetAppID), loadDeployableEnvs(targetAppID)]);
  }

  return {
    appID,
    deployableEnvNames,
    deployableEnvsError,
    deployableEnvsLoaded,
    envList,
    loadAppEnvPermission,
  };
});
