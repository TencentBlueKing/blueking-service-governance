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

import { computed, ref, toValue, watch } from 'vue';
import type { MaybeRefOrGetter } from 'vue';

import { PolarisAccessPointService } from '~/api/modules/polaris-access-point';
import { EnvService } from '~/api/modules/v1/env';
import { i18n } from '~/modules/i18n';
import { useFrontendFeaturesStore } from '~/stores/frontend-features';

import type { PolarisAccessPoint } from '~/@types/polaris-access-point';

/** 未绑定接入点在接口里用空串表示 */
export const PLATFORM_DEFAULT_ACCESS_POINT_ID = '';

/**
 * 真实环境接口用 platform 表示平台统一提供北极星（未开启空间自建接入点）。
 * 它不是一条接入点记录，仅作为哨兵值出现在 env.polarisAccessPointID。
 */
export const PLATFORM_ACCESS_POINT_ID = 'platform';

/** bkui Select 把空串当作未选择，下拉框里用这个值代表空串 */
export const PLATFORM_DEFAULT_SELECT_VALUE = '__platform_default__';

export function fromAccessPointSelectValue(value?: string) {
  return value === PLATFORM_DEFAULT_SELECT_VALUE ? PLATFORM_DEFAULT_ACCESS_POINT_ID : value || '';
}

export function toAccessPointSelectValue(id?: string) {
  return id || PLATFORM_DEFAULT_SELECT_VALUE;
}

/** 北极星环境类型，平台默认北极星固定使用这几个命名空间 */
export const DEFAULT_POLARIS_NAMESPACES = ['Development', 'Test', 'Pre-release', 'Production'];

export interface PolarisServiceURLParams {
  /** 控制台访问地址，缺省协议时补 http:// */
  consoleURL?: string;
  /** 平台北极星控制台打开的页面类型，默认服务详情 */
  legacyPage?: 'detail' | 'instance';
  namespace?: string;
  serviceName?: string;
  /**
   * 是否由北极星接入点提供控制台（打开北极星接入点开关）。
   * 接入点控制台的服务详情路由为 query 形式，与平台北极星（自研环境）的路径形式不同。
   */
  useAccessPointConsole: boolean;
}

interface AccessPointsResult {
  /** 接口不可用（后端未上线）时为 false */
  available: boolean;
  items: PolarisAccessPoint[];
}

/**
 * 北极星服务详情的控制台地址。
 * 接入点模式：{控制台接入点IP}/#/service-detail?name={polaris_name}&namespace={polaris_namespace}；
 * 平台模式：{控制台地址}/#/services/info/{page}/{namespace}/{serviceName}。
 */
export function buildPolarisServiceURL(params: PolarisServiceURLParams) {
  const base = normalizePolarisConsoleURL(params.consoleURL);
  if (!base) return '';
  const namespace = encodeURIComponent(params.namespace || '');
  const serviceName = encodeURIComponent(params.serviceName || '');
  if (params.useAccessPointConsole) {
    return `${base}/#/service-detail?name=${serviceName}&namespace=${namespace}`;
  }
  return `${base}/#/services/info/${params.legacyPage || 'detail'}/${namespace}/${serviceName}`;
}

/**
 * 北极星配置所属接入点：后端返回 accessPointID 时优先用它，
 * 否则从第一个生效环境的 polarisAccessPointID 推导。配置对象本身没有 polarisAccessPointID 字段。
 */
export function getConfigAccessPointID(
  config?: null | { accessPointID?: string; scopeEnvNames?: string[] },
  envList: Array<{ name?: string; polarisAccessPointID?: string }> = [],
) {
  if (config?.accessPointID) return config.accessPointID;
  const firstName = config?.scopeEnvNames?.[0];
  const env = firstName ? envList.find(item => item.name === firstName) : undefined;
  return getEnvAccessPointID(env);
}

/** 环境接口在接入点上线前不返回该字段，统一按未绑定处理 */
export function getEnvAccessPointID(env?: null | object) {
  return (
    (env as null | undefined | { polarisAccessPointID?: string })?.polarisAccessPointID ||
    PLATFORM_DEFAULT_ACCESS_POINT_ID
  );
}

/** 控制台访问地址归一化：缺省协议时补 http://，并去掉末尾斜杠 */
export function normalizePolarisConsoleURL(url?: string) {
  const raw = String(url ?? '').trim();
  if (!raw) return '';
  const withProtocol = /^https?:\/\//i.test(raw) ? raw : `http://${raw}`;
  return withProtocol.replace(/\/+$/, '');
}

const cache = new Map<string, Promise<AccessPointsResult>>();

/** 接入点增删改后调用，让其他页面下次读取时拿到新数据 */
export function invalidatePolarisAccessPoints(workspaceID: string) {
  cache.delete(workspaceID);
}

export default function usePolarisAccessPoints(workspaceID: MaybeRefOrGetter<string | undefined>) {
  const featuresStore = useFrontendFeaturesStore();
  const list = ref<PolarisAccessPoint[]>([]);
  /** 接入点列表查询失败时为 false，页面据此提示重试而不是显示「未绑定」 */
  const available = ref(true);
  const loaded = ref(false);
  const loading = ref(false);
  /** 内部版所有环境都用平台默认接入点，社区版由绑定关系统计 */
  const platformEnvCount = ref(0);

  /** 私有化/社区版：由部署配置的开关决定，开启时空间自建接入点 */
  const isSpaceMode = computed(() => featuresStore.polarisWorkspaceAccessPoint);
  /**
   * 平台默认接入点。社区版没有平台统一北极星，返回空；
   * 内部版由平台统一提供，真实接口不返回这条记录，前端按部署模式构造。
   */
  const platformDefault = computed<PolarisAccessPoint | undefined>(() => {
    const fromAPI = list.value.find(item => item.isPlatformDefault);
    if (fromAPI) return fromAPI;
    if (isSpaceMode.value) return undefined;
    return {
      boundClusters: [],
      clientHosts: [],
      consoleURL: import.meta.env.BK_POLARIS_URL || '',
      enableClientAuth: false,
      id: PLATFORM_DEFAULT_ACCESS_POINT_ID,
      isPlatformDefault: true,
      name: i18n.global.t('平台北极星'),
    };
  });
  const customAccessPoints = computed(() => list.value.filter(item => !item.isPlatformDefault));
  /**
   * 是否展示接入点菜单、选择项和列。
   * 只有开启空间自建接入点时才有这个概念；未开启时统一使用平台默认接入点。
   */
  const accessPointEnabled = computed(() => isSpaceMode.value);

  function getAccessPoint(id?: string) {
    if (!id) return platformDefault.value;
    return list.value.find(item => item.id === id);
  }

  function getAccessPointName(id?: string) {
    // 未绑定：社区版显示「未绑定」，内部版显示平台默认接入点名称
    if (!id || id === PLATFORM_ACCESS_POINT_ID) {
      if (isSpaceMode.value) return i18n.global.t('未绑定');
      return platformDefault.value?.name || i18n.global.t('平台北极星');
    }
    return getAccessPoint(id)?.name || id;
  }

  async function refresh(force = true) {
    const id = toValue(workspaceID);
    if (!id) {
      list.value = [];
      platformEnvCount.value = 0;
      loaded.value = true;
      return list.value;
    }
    loading.value = true;
    try {
      // 未开启空间自建接入点时接入点接口不可用，空间只有平台默认接入点，
      // 但仍要统计在用的环境数（环境接口本身可用，不属于接入点 API）
      if (!isSpaceMode.value) {
        list.value = [];
        // 不请求接入点接口，也就谈不上失败
        available.value = true;
        await loadPlatformEnvCount(id);
        return list.value;
      }
      const [result] = await Promise.all([fetchAccessPoints(id, force), loadPlatformEnvCount(id)]);
      available.value = result.available;
      list.value = result.items;
    } finally {
      loading.value = false;
      loaded.value = true;
    }
    return list.value;
  }

  /** 平台默认接入点覆盖空间内全部环境，统计在用的环境数量 */
  async function loadPlatformEnvCount(id: string) {
    if (isSpaceMode.value) {
      platformEnvCount.value = 0;
      return;
    }
    try {
      const envs = await EnvService.listEnvs({ workspaceID: id }, { interceptorErr: false });
      platformEnvCount.value = envs?.length || 0;
    } catch {
      platformEnvCount.value = 0;
    }
  }

  // 开关随部署配置变化时重新加载，避免启动时开关未就绪导致列表空白
  watch([() => toValue(workspaceID), isSpaceMode], () => refresh(false), { immediate: true });

  return {
    accessPointEnabled,
    available,
    customAccessPoints,
    getAccessPoint,
    getAccessPointName,
    isSpaceMode,
    list,
    loaded,
    loading,
    platformDefault,
    platformEnvCount,
    refresh,
  };
}

function fetchAccessPoints(workspaceID: string, force = false) {
  let request = cache.get(workspaceID);
  if (force || !request) {
    request = PolarisAccessPointService.listAccessPoints({ workspaceID }, { interceptorErr: false })
      .then(items => ({ available: true, items }))
      .catch(() => {
        cache.delete(workspaceID);
        return { available: false, items: [] };
      });
    cache.set(workspaceID, request);
  }
  return request;
}
