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

/**
 * 北极星接入点门面：对页面组件暴露原型同名的视图模型，
 * 内部对接 swagger 生成的 v1 接口，并负责字段翻译、operator 状态推导与 values 合并。
 */
import { ClusterAddonService } from '~/api/modules/v1/cluster-addon';
import { EnvService } from '~/api/modules/v1/env';
import { PolarisAccessPointsService } from '~/api/modules/v1/polaris-access-points';
import { parseYamlValues } from '~/common/util';
import type { Config } from '~/api/interceptors';
import type { ClusterAddonInfoOutput } from '~/@types/v1/cluster-addon';
import type {
  FailureReason,
  PolarisOperatorValuesListOutput,
  PolarisOperatorValuesOutput,
  UpdatePolarisAccessPointRequest,
} from '~/@types/v1/polaris-access-points';
import type { AccessPointOutput, PolarisClusterOutput } from '~/@types/v1/polaris-access-points';
import type {
  CreatePolarisAccessPointInput,
  EnvPolarisOperatorOutput,
  InstallPolarisOperatorInput,
  PatchPolarisAccessPointInput,
  PolarisAccessPoint,
  PolarisClusterOperator,
  PolarisNetworkInfoOutput,
  PolarisSpaceCluster,
  TestPolarisAccessPointInput,
  TestPolarisAccessPointOutput,
} from '~/@types/polaris-access-point';

/** OpenAPI 固定端口 */
const OPENAPI_PORT = 8090;
/** SDK（gRPC）固定端口 */
const SDK_PORT = 8091;
/** 接口只返回是否填写 Token，编辑时用等长圆点回显 */
const TOKEN_MASK = '•'.repeat(32);
/** 集群插件名称兜底值；正常由 operator-values 接口返回 */
const DEFAULT_ADDON_NAME = 'bcs-polaris-operator';
const DEFAULT_NAMESPACE = 'bcs-system';

type WorkspaceParams = { workspaceID: string };
type AccessPointParams = WorkspaceParams & { accessPointID: string };

function withConfig(config?: Config): Config {
  return { interceptorErr: false, ...config };
}

/** 客户端地址（IP/域名）→ 带 SDK 端口的地址 */
function clientHostsToSdkAddresses(hosts: string[] = []): string[] {
  return hosts.map(host => `${host}:${SDK_PORT}`);
}

/** 带端口的地址 → 客户端地址 */
function sdkAddressesToClientHosts(addresses: string[] = []): string[] {
  return addresses
    .map(address => address.replace(/:\d+$/, ''))
    .filter(Boolean);
}

/** 客户端地址 → OpenAPI 地址，取第一个地址 */
function clientHostsToOpenAPIURL(hosts: string[] = []): string {
  return hosts[0] ? `http://${hosts[0]}:${OPENAPI_PORT}` : '';
}

/** OpenAPI 地址 → 客户端地址；组件改造后一般直接传 clientHosts，这里仅作兜底 */
function openAPIURLToClientHosts(url?: string): string[] {
  if (!url) return [];
  const host = url
    .replace(/^https?:\/\//i, '')
    .split('/')[0]
    .split(':')[0]
    .trim();
  return host ? [host] : [];
}

function toAccessPoint(output: AccessPointOutput, boundClusters: PolarisSpaceCluster[] = []): PolarisAccessPoint {
  const clientHosts = output.clientHosts || [];
  const connectivity = output.lastConnectivity;
  return {
    accessToken: output.hasToken ? TOKEN_MASK : '',
    boundClusters,
    consoleURL: output.consoleURL || '',
    enableClientAuth: !!connectivity?.consoleAuth,
    id: output.id || '',
    lastCheckedAt: connectivity?.checkedAt,
    lastCheckMessage: connectivity?.message,
    lastCheckStatus: !connectivity ? undefined : connectivity.ok ? 'success' : 'failed',
    name: output.name || '',
    openAPIURL: clientHostsToOpenAPIURL(clientHosts),
    sdkAddresses: clientHostsToSdkAddresses(clientHosts),
    tokenUpdatedAt: undefined,
    updatedAt: output.updatedAt,
    updater: output.updater,
  };
}

function toSpaceCluster(output: PolarisClusterOutput): PolarisSpaceCluster {
  return {
    accessPointID: output.accessPointID || '',
    accessPointName: output.accessPointName,
    clusterID: output.clusterID || '',
    clusterName: output.clusterName,
    clusterStatus: output.clusterStatus,
    envs: (output.envs || []).map(env => ({
      displayName: env.name,
      id: env.id || '',
      isFeature: env.isFeature,
      name: env.name || '',
    })),
    inUse: !!output.inUse,
  };
}

function groupByAccessPoint(clusters: PolarisSpaceCluster[]) {
  const grouped = new Map<string, PolarisSpaceCluster[]>();
  for (const cluster of clusters) {
    if (!cluster.accessPointID) continue;
    const list = grouped.get(cluster.accessPointID) || [];
    list.push(cluster);
    grouped.set(cluster.accessPointID, list);
  }
  return grouped;
}

async function fetchClusters(workspaceID: string, config?: Config): Promise<PolarisSpaceCluster[]> {
  try {
    const clusters = await PolarisAccessPointsService.listPolarisClusters({ workspaceID }, config);
    return (clusters || []).map(toSpaceCluster);
  } catch {
    return [];
  }
}

async function fetchAccessPoints(params: WorkspaceParams, config?: Config): Promise<PolarisAccessPoint[]> {
  const cfg = withConfig(config);
  const [points, clusters] = await Promise.all([
    PolarisAccessPointsService.listPolarisAccessPoints(params, cfg),
    fetchClusters(params.workspaceID, cfg),
  ]);
  const grouped = groupByAccessPoint(clusters);
  return (points || []).map(point => toAccessPoint(point, grouped.get(point.id || '') || []));
}

/** 写操作后重新拉取接入点，保证 boundClusters 是真实绑定关系 */
async function refreshAccessPoint(
  workspaceID: string,
  accessPointID: string,
  config?: Config,
): Promise<PolarisAccessPoint> {
  const points = await fetchAccessPoints({ workspaceID }, config);
  const found = points.find(point => point.id === accessPointID);
  if (found) return found;
  // 列表尚未同步时兜底，至少保证组件能拿到 id 进入安装步骤
  return {
    boundClusters: [],
    consoleURL: '',
    enableClientAuth: false,
    id: accessPointID,
    name: '',
    openAPIURL: '',
    sdkAddresses: [],
  };
}

function mapFailureReason(reason?: FailureReason): TestPolarisAccessPointOutput['failedStep'] {
  if (reason === 'networkUnreachable') return 'network';
  if (reason === 'tokenInvalid') return 'token';
  return undefined;
}

function mapOperatorStatus(status?: string): PolarisClusterOperator['status'] {
  if (!status) return undefined;
  if (status === 'deployed') return 'deployed';
  if (status === 'failed') return 'failed';
  if (/install|upgrade|pending|progress/i.test(status)) return 'installing';
  return undefined;
}

/** args 按 name 合并，避免覆盖插件原有的其他参数 */
function mergeNamedArray(base: unknown[], override: unknown[]): unknown[] {
  const merged = new Map<string, unknown>();
  for (const item of [...base, ...override]) {
    if (item && typeof item === 'object' && 'name' in item) {
      merged.set(String((item as { name: unknown }).name), item);
    }
  }
  return [...merged.values()];
}

/** 期望 values 覆盖 currentValues；args 按 name 合并 */
function mergeValues(base: Record<string, unknown>, override: Record<string, unknown>): Record<string, unknown> {
  const result: Record<string, unknown> = { ...base };
  for (const [key, value] of Object.entries(override)) {
    if (key === 'args' && Array.isArray(value) && Array.isArray(result.args)) {
      result.args = mergeNamedArray(result.args, value);
    } else {
      result[key] = value;
    }
  }
  return result;
}

function toOperator(
  item: PolarisOperatorValuesOutput,
  addon?: ClusterAddonInfoOutput,
): PolarisClusterOperator {
  const installInfo = addon?.installInfo;
  const currentValues = parseYamlValues(installInfo?.currentValues);
  const polaris =
    currentValues.polaris && typeof currentValues.polaris === 'object'
      ? (currentValues.polaris as Record<string, unknown>)
      : {};
  const installedSdkAddresses = polaris.serverAddress;
  return {
    accessPointID: item.accessPointID,
    availableVersions: addon?.chartInfo?.availableVersions || [],
    chartVersion: installInfo?.currentChartVersion,
    clusterID: item.clusterID || '',
    defaultChartVersion: addon?.chartInfo?.defaultChartVersion || '',
    installed: !!installInfo?.status && installInfo.status !== 'uninstalled',
    installedOpenAPIURL: typeof polaris.openAPI === 'string' ? polaris.openAPI : undefined,
    installedSdkAddresses:
      typeof installedSdkAddresses === 'string' && installedSdkAddresses
        ? installedSdkAddresses.split(',').map(address => address.trim()).filter(Boolean)
        : undefined,
    message: installInfo?.message,
    namespace: installInfo?.namespace || DEFAULT_NAMESPACE,
    status: mapOperatorStatus(installInfo?.status),
  };
}

export const PolarisAccessPointService = {
  /** 空间可用的接入点；集群明细由 polaris-clusters 补齐 */
  listAccessPoints: fetchAccessPoints,

  /** 创建接入点并全量替换绑定集群 */
  createAccessPoint: async (
    params: CreatePolarisAccessPointInput & WorkspaceParams,
    config?: Config,
  ): Promise<PolarisAccessPoint> => {
    const cfg = withConfig(config);
    const { accessToken, consoleURL, name, sdkAddresses, workspaceID } = params;
    const created = await PolarisAccessPointsService.createPolarisAccessPoint(
      {
        clientHosts: sdkAddressesToClientHosts(sdkAddresses),
        consoleURL,
        name,
        token: accessToken || undefined,
        workspaceID,
      },
      cfg,
    );
    const createdID = created.id || '';
    if (!createdID) throw new Error('create access point returned no id');
    if (params.clusterIDs.length) {
      await PolarisAccessPointsService.replacePolarisAccessPointClusters(
        { accessPointID: createdID, clusterIDs: params.clusterIDs, workspaceID },
        cfg,
      );
    }
    return refreshAccessPoint(workspaceID, createdID, cfg);
  },

  /**
   * 更新接入点。基本信息/地址/Token 走 PATCH；clusterIDs 走独立的全量替换接口
   * （真实 API 明确 PATCH 不修改绑定集群）。
   */
  patchAccessPoint: async (
    params: AccessPointParams & PatchPolarisAccessPointInput,
    config?: Config,
  ): Promise<PolarisAccessPoint> => {
    const cfg = withConfig(config);
    const { accessPointID, accessToken, clusterIDs, consoleURL, name, sdkAddresses, workspaceID } = params;
    const updateInput: UpdatePolarisAccessPointRequest = { accessPointID, workspaceID };
    if (name !== undefined) updateInput.name = name;
    if (consoleURL !== undefined) updateInput.consoleURL = consoleURL;
    if (sdkAddresses?.length) updateInput.clientHosts = sdkAddressesToClientHosts(sdkAddresses);
    if (accessToken !== undefined) updateInput.token = accessToken;

    const hasBasicUpdate = Object.keys(updateInput).some(key => key !== 'accessPointID' && key !== 'workspaceID');
    if (hasBasicUpdate) await PolarisAccessPointsService.updatePolarisAccessPoint(updateInput, cfg);
    if (clusterIDs !== undefined) {
      await PolarisAccessPointsService.replacePolarisAccessPointClusters(
        { accessPointID, clusterIDs, workspaceID },
        cfg,
      );
    }
    return refreshAccessPoint(workspaceID, accessPointID, cfg);
  },

  deleteAccessPoint: async (params: AccessPointParams, config?: Config) =>
    await PolarisAccessPointsService.deletePolarisAccessPoint(params, withConfig(config)),

  /** 绑定/换绑/解绑单个集群；accessPointID 传空串表示解绑 */
  bindCluster: async (
    params: WorkspaceParams & { accessPointID: string; clusterID: string },
    config?: Config,
  ) => await PolarisAccessPointsService.bindPolarisCluster(params, withConfig(config)),

  /** 翻译连通测试结果：真实接口 reason → 原型 failedStep */
  testAccessPoint: async (
    params: TestPolarisAccessPointInput & WorkspaceParams,
    config?: Config,
  ): Promise<TestPolarisAccessPointOutput> => {
    const { accessPointID, accessToken, clientHosts, consoleURL, openAPIURL, workspaceID } = params;
    const result = await PolarisAccessPointsService.testPolarisAccessPointConnectivity(
      {
        clientHosts: clientHosts?.length ? clientHosts : openAPIURLToClientHosts(openAPIURL),
        consoleURL: consoleURL || '',
        id: accessPointID,
        token: accessToken,
        workspaceID,
      },
      withConfig(config),
    );
    return {
      clientAuthEnabled: result.consoleAuth,
      failedStep: mapFailureReason(result.reason),
      message: result.message,
      namespaces: result.namespaces || [],
      success: !!result.ok,
    };
  },

  listNamespaces: async (params: AccessPointParams, config?: Config) =>
    await PolarisAccessPointsService.listPolarisAccessPointNamespaces(params, withConfig(config)),

  listSpaceClusters: async (params: WorkspaceParams, config?: Config) =>
    await fetchClusters(params.workspaceID, withConfig(config)),

  /**
   * 组件状态：期望 values 来自 operator-values，安装状态/版本来自集群插件接口。
   * 集群数量有限，用 Promise.all 并发查询。
   */
  listClusterOperators: async (
    params: WorkspaceParams,
    config?: Config,
  ): Promise<PolarisClusterOperator[]> => {
    const cfg = withConfig(config);
    let valuesResult: PolarisOperatorValuesListOutput | undefined;
    try {
      valuesResult = await PolarisAccessPointsService.listPolarisOperatorValues({ workspaceID: params.workspaceID }, cfg);
    } catch {
      return [];
    }
    const addonName = valuesResult?.addonName || DEFAULT_ADDON_NAME;
    const clusterValues = valuesResult?.clusters || [];
    const addons = await Promise.all(
      clusterValues.map(async item => {
        if (!item.clusterID) return undefined;
        try {
          const result = await ClusterAddonService.listClusterAddons(
            { clusterID: item.clusterID, workspaceID: params.workspaceID },
            cfg,
          );
          return (result?.addons || []).find(addon => addon.name === addonName);
        } catch {
          return undefined;
        }
      }),
    );
    return clusterValues.map((item, index) => toOperator(item, addons[index]));
  },

  /** 安装/更新组件：以 currentValues 为基础覆盖期望 values，再调集群插件接口 */
  installOperator: async (
    params: InstallPolarisOperatorInput & AccessPointParams,
    config?: Config,
  ): Promise<void> => {
    const cfg = withConfig(config);
    const { accessPointID, chartVersion, clusterID, workspaceID } = params;
    const [valuesResult, addonResult] = await Promise.all([
      PolarisAccessPointsService.listPolarisOperatorValues({ accessPointID, workspaceID }, cfg).catch(
        () => undefined,
      ),
      ClusterAddonService.listClusterAddons({ clusterID, workspaceID }, cfg).catch(() => undefined),
    ]);
    const addonName = valuesResult?.addonName || DEFAULT_ADDON_NAME;
    const expected = valuesResult?.clusters?.find(item => item.clusterID === clusterID)?.values || {};
    const addon = (addonResult?.addons || []).find(item => item.name === addonName);
    // 已安装以 currentValues 为基础，未安装以示例 values 为基础，再用期望 values 覆盖
    const baseValues = parseYamlValues(addon?.installInfo?.currentValues || addon?.chartInfo?.exampleValues);
    const values = mergeValues(baseValues, expected);
    // 已安装时沿用原命名空间；未安装交由后端取插件默认命名空间
    const namespace = addon?.installInfo?.namespace;
    await ClusterAddonService.upsertClusterAddon(
      { addonName, chartVersion, clusterID, values, workspaceID, ...(namespace ? { namespace } : {}) },
      cfg,
    );
  },

  /**
   * 环境上 operator 的实际指向。真实接口无对应端点，用环境详情的期望接入点 ID
   * 叠加集群插件 currentValues 里的 polaris.accessPointID / serverAddress 推导。
   */
  getEnvOperator: async (
    params: WorkspaceParams & { envID: string },
    config?: Config,
  ): Promise<EnvPolarisOperatorOutput> => {
    const cfg = withConfig(config);
    const [env, points] = await Promise.all([
      EnvService.getEnv({ envID: params.envID }, cfg).catch(() => undefined),
      fetchAccessPoints({ workspaceID: params.workspaceID }, cfg),
    ]);
    const expectedAccessPointID = env?.polarisAccessPointID || '';
    const expectedAccessPoint = points.find(point => point.id === expectedAccessPointID);
    const expectedServer = expectedAccessPoint?.sdkAddresses.join(',') || '';

    const clusterID = env?.cluster?.clusterID;
    let addon: ClusterAddonInfoOutput | undefined;
    if (clusterID) {
      try {
        const result = await ClusterAddonService.listClusterAddons(
          { clusterID, workspaceID: params.workspaceID },
          cfg,
        );
        addon = (result?.addons || []).find(item => item.name === 'bcs-polaris-operator');
      } catch {
        addon = undefined;
      }
    }

    const installInfo = addon?.installInfo;
    const values = parseYamlValues(installInfo?.currentValues);
    const polaris = values.polaris && typeof values.polaris === 'object'
      ? (values.polaris as Record<string, unknown>)
      : {};
    const actualAccessPointID = typeof polaris.accessPointID === 'string' ? polaris.accessPointID : '';
    const actualServer = typeof polaris.serverAddress === 'string' ? polaris.serverAddress : '';
    const installed = !!installInfo?.status && installInfo.status !== 'uninstalled';

    return {
      actualAccessPointID: installed ? actualAccessPointID : undefined,
      actualServer: installed ? actualServer : undefined,
      expectedAccessPointID,
      expectedServer,
      installed,
    };
  },

  /** 真实接口无对应端点；降级为空列表，网络提示退化为通用文案 */
  getNetworkInfo: async (_params: WorkspaceParams, _config?: Config): Promise<PolarisNetworkInfoOutput> => ({
    egressIPs: [],
  }),
};
