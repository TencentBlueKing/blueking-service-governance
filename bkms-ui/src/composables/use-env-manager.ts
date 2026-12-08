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

import { ApiServerService } from '~/api/modules/bkmsserver';
import { EnvService } from '~/api/modules/v1/env';
import { i18n } from '~/modules/i18n';
import { useSpaceStore } from '~/stores/space';

import type { LocationQueryRaw, RouteLocationRaw } from 'vue-router';
import type { EnvDetailOutput, EnvOutput, FeatureEnvSourceOutput } from '~/@types/v1/env';

export const ENV_DETAIL_MENUS = ['basicInfo', 'observability', 'setting'] as const;
export type EnvDetailMenu = (typeof ENV_DETAIL_MENUS)[number];
export const DEFAULT_ENV_DETAIL_MENU: EnvDetailMenu = 'basicInfo';

const envTypeDisplayOrder = ['production', 'staging', 'gray', 'canary', 'test', 'qa', 'development'];

/** listAppEnvs 可能携带来源环境对象，用于兼容不同空间的特性环境返回结构。 */
export type EnvWithSource = EnvOutput & {
  sourceEnv?: FeatureEnvSourceOutput;
};

export interface StandardEnvMap {
  byDisplayName: Map<string, EnvOutput>;
  byID: Map<string, EnvOutput>;
  byName: Map<string, EnvOutput>;
}

interface EnvTypeConfig {
  name: string;
}

/** 生成环境详情页路由，供列表、外链和子页返回复用。 */
export function envDetailLocation(
  envId: string,
  menuName: string = DEFAULT_ENV_DETAIL_MENU,
  query?: LocationQueryRaw,
): RouteLocationRaw {
  const spaceStore = useSpaceStore();
  return {
    name: 'envDetailItem',
    params: {
      space: spaceStore.currentSpace,
      envId,
      menuName: isEnvDetailMenu(menuName) ? menuName : DEFAULT_ENV_DETAIL_MENU,
    },
    query,
  };
}

export function isEnvDetailMenu(value: unknown): value is EnvDetailMenu {
  return typeof value === 'string' && (ENV_DETAIL_MENUS as readonly string[]).includes(value);
}

/**
 * 分类名称在读取时翻译。语言包异步加载，模块初始化时调用 t()
 * 会把中文 key 固化，英文环境下首页等处的分类标签无法切换。
 */
function envTypeConfig(key: string): EnvTypeConfig {
  return {
    get name() {
      return i18n.global.t(key);
    },
  };
}

export const envTypeMap: Record<string, EnvTypeConfig> = {
  development: envTypeConfig('开发'),
  test: envTypeConfig('测试'),
  staging: envTypeConfig('预发布'),
  production: envTypeConfig('生产'),
};

/** 环境分类无边框 Tag 颜色，统一供列表及选择器使用。 */
export const envTypeTagClassMap: Record<string, string> = {
  development: 'env-tag-development',
  test: 'env-tag-test',
  staging: 'env-tag-staging',
  production: 'env-tag-production',
};

/** 环境首字头像底色，与分类 Tag 对应。 */
export const envTypeAvatarColorMap: Record<string, string> = {
  development: 'var(--bkms-brand-2)',
  test: 'var(--bkms-cyan-2)',
  staging: 'var(--bkms-warning-1)',
  production: 'var(--bkms-success-1)',
};

/** 建立标准环境索引，避免 id/name/displayName 的 key 空间互相冲突。 */
export function buildStandardEnvMap(standardEnvs: EnvOutput[]) {
  const standardEnvMap: StandardEnvMap = {
    byDisplayName: new Map(),
    byID: new Map(),
    byName: new Map(),
  };
  standardEnvs.forEach(env => {
    addStandardEnvMapItem(standardEnvMap.byID, env.id, env);
    addStandardEnvMapItem(standardEnvMap.byName, env.name, env);
    addStandardEnvMapItem(standardEnvMap.byDisplayName, env.displayName, env);
  });
  return standardEnvMap;
}

/** 获取特性环境的来源标准环境，优先 sourceEnvID，兼容 sourceEnv 对象。 */
export function getFeatureSourceEnv(env: EnvOutput, standardEnvMap: StandardEnvMap) {
  const featureEnv = env as EnvWithSource;
  if (featureEnv.sourceEnvID) {
    const sourceEnv = standardEnvMap.byID.get(featureEnv.sourceEnvID);
    if (sourceEnv) return sourceEnv;
  }
  if (featureEnv.sourceEnv?.id) {
    const sourceEnv = standardEnvMap.byID.get(featureEnv.sourceEnv.id);
    if (sourceEnv) return sourceEnv;
  }
  if (featureEnv.sourceEnv?.name) {
    const sourceEnv = standardEnvMap.byName.get(featureEnv.sourceEnv.name);
    if (sourceEnv) return sourceEnv;
  }
  if (featureEnv.sourceEnv?.displayName) {
    return standardEnvMap.byDisplayName.get(featureEnv.sourceEnv.displayName);
  }
}

/** 按环境类型排列现有环境；特性环境排在最后，同类型保持原顺序。 */
export function sortEnvsByType(envs: EnvOutput[]): EnvOutput[] {
  const rank = (env: EnvOutput) => {
    if (env.kind === 'feature') return envTypeDisplayOrder.length + 1;
    const index = envTypeDisplayOrder.indexOf(env.type?.toLowerCase() || '');
    return index === -1 ? envTypeDisplayOrder.length : index;
  };
  return [...envs].sort((a, b) => rank(a) - rank(b));
}

export default function useEnvManager() {
  const spaceStore = useSpaceStore();

  const envDetail = ref<EnvDetailOutput>();
  const loading = ref<boolean>(false);
  const envList = ref<EnvOutput[]>([]);
  const envComponents = ref<Record<string, unknown>>({});
  const envNameMapping = ref<Record<string, string>>({});

  /**
   * 获取环境详情
   * @param env 环境 ID
   */
  async function handleGetEnvDetail(env: string) {
    if (!env) return;
    loading.value = true;
    const data = await ApiServerService.GetEnv({
      envID: env,
    }).catch(() => {});
    loading.value = false;
    if (!data) return;

    envDetail.value = data;
    return envDetail.value;
  }

  /**
   * 获取环境列表。
   * 传入 workspaceID 时以它为准（创建应用等页面的路由空间）；否则用全局当前空间。
   * 两者都为空时不发请求，避免打出 /workspaces//envs。
   */
  async function handleGetEnvList(workspaceID = spaceStore.currentSpace) {
    if (!workspaceID) {
      envList.value = [];
      return envList.value;
    }
    loading.value = true;
    const data = await ApiServerService.ListEnvs({
      workspaceID,
    }).catch(() => []);
    loading.value = false;
    envList.value = data;
    return envList.value;
  }

  /** 获取当前应用可用的环境列表，包含标准环境及应用专用的特性环境。 */
  async function getAppEnvList(appID: string) {
    if (!appID) {
      envList.value = [];
      return envList.value;
    }

    loading.value = true;
    const data = await EnvService.listAppEnvs({ appID }).catch(() => []);
    loading.value = false;
    envList.value = data;
    return envList.value;
  }

  /**
   * 获取环境组件列表
   * @param env 环境 ID
   */
  async function handleGetEnvComponents(env: string) {
    if (!env) return;
    loading.value = true;
    const listEnvComps = (
      ApiServerService as {
        ListEnvComps?: (params: { envID: string }) => Promise<Record<string, unknown>>;
      }
    ).ListEnvComps;
    const data = listEnvComps ? await listEnvComps({ envID: env }).catch(() => ({})) : {};
    loading.value = false;
    envComponents.value = data;
    return envComponents.value;
  }

  /** 生成环境名称 - 环境展示名称的映射 */
  async function generateEnvNameMapping() {
    const mapping: Record<string, string> = {};
    envList.value.forEach((env: EnvOutput) => {
      if (env.name) {
        mapping[env.name] = env.displayName || env.name;
      }
    });
    envNameMapping.value = mapping;
    return mapping;
  }

  return {
    envDetail,
    loading,
    envList,
    envComponents,
    envNameMapping,
    handleGetEnvDetail,
    handleGetEnvList,
    getAppEnvList,
    handleGetEnvComponents,
    generateEnvNameMapping,
  };
}

function addStandardEnvMapItem(map: Map<string, EnvOutput>, key: string | undefined, env: EnvOutput) {
  if (key && !map.has(key)) {
    map.set(key, env);
  }
}
