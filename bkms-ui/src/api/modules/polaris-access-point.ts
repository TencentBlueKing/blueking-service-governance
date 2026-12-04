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
import {
  POLARIS_ADDON_NAME,
  POLARIS_TOKEN_MASK,
  PolarisServiceError,
  comparePolarisValues,
  formatPolarisSDKAddresses,
  mergePolarisOperatorValues,
} from '~/common/polaris-operator';
import { parseYamlValues } from '~/common/util';
import type { Config } from '~/api/interceptors';
import type { ClusterAddonInfoOutput } from '~/@types/v1/cluster-addon';
import type {
  FailureReason,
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

const DEFAULT_NAMESPACE = 'bcs-system';

type WorkspaceParams = { workspaceID: string };
type AccessPointParams = WorkspaceParams & { accessPointID: string };

function withConfig(config?: Config): Config {
  return { interceptorErr: false, ...config };
}

function toAccessPoint(output: AccessPointOutput, boundClusters: PolarisSpaceCluster[] = []): PolarisAccessPoint {
  const connectivity = output.lastConnectivity;
  return {
    accessToken: output.hasToken ? POLARIS_TOKEN_MASK : '',
    boundClusters,
    clientHosts: output.clientHosts || [],
    consoleURL: output.consoleURL || '',
    enableClientAuth: !!connectivity?.consoleAuth,
    id: output.id || '',
    lastCheckedAt: connectivity?.checkedAt,
    lastCheckMessage: connectivity?.message,
    lastCheckStatus: !connectivity ? undefined : connectivity.ok ? 'success' : 'failed',
    name: output.name || '',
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
  const clusters = await PolarisAccessPointsService.listPolarisClusters({ workspaceID }, config);
  return (clusters || []).map(toSpaceCluster);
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

/** 保存本身的后续步骤失败时保留接入点 ID，供页面切换为重试绑定 */
function toFollowUpError(error: unknown, accessPointID: string, created: boolean) {
  if (error instanceof PolarisServiceError) {
    error.created = created;
    return error;
  }
  return new PolarisServiceError(
    'SAVE_FOLLOW_UP_FAILED',
    error instanceof Error ? error.message : String(error),
    accessPointID,
    created,
  );
}

/** 写操作后重新拉取接入点，保证 boundClusters 是真实绑定关系 */
async function refreshAccessPoint(
  workspaceID: string,
  accessPointID: string,
  config?: Config,
): Promise<PolarisAccessPoint> {
  const points = await fetchAccessPoints({ workspaceID }, config);
  const found = points.find(point => point.id === accessPointID);
  if (!found) throw new PolarisServiceError('SAVE_FOLLOW_UP_FAILED', 'access point not found after save', accessPointID);
  return found;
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
  // Helm release 查询失败（如集群不可达）时 status 为 unknown，不能当成已安装
  if (/unknown/i.test(status)) return 'queryFailed';
  return undefined;
}

function toOperator(
  item: PolarisOperatorValuesOutput,
  addon?: ClusterAddonInfoOutput,
): PolarisClusterOperator {
  const installInfo = addon?.installInfo;
  const status = mapOperatorStatus(installInfo?.status);
  const installed = status !== 'queryFailed' && !!installInfo?.status && installInfo.status !== 'uninstalled';
  // accessPointID 是期望绑定；实际指向只能从 release 的北极星 values 比对得出
  const configMatches = installed && comparePolarisValues(item.values, parseYamlValues(installInfo?.currentValues)).matched;
  return {
    accessPointID: item.accessPointID,
    availableVersions: addon?.chartInfo?.availableVersions || [],
    chartVersion: installInfo?.currentChartVersion,
    clusterID: item.clusterID || '',
    configMatches,
    defaultChartVersion: addon?.chartInfo?.defaultChartVersion || '',
    installed,
    installedAccessPointID: configMatches ? item.accessPointID : undefined,
    message: installInfo?.message,
    namespace: installInfo?.namespace || DEFAULT_NAMESPACE,
    status,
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
    const { accessToken, clientHosts, consoleURL, name, workspaceID } = params;
    const created = await PolarisAccessPointsService.createPolarisAccessPoint(
      {
        clientHosts,
        consoleURL,
        name,
        token: accessToken || undefined,
        workspaceID,
      },
      cfg,
    );
    const createdID = created.id || '';
    if (!createdID) throw new Error('create access point returned no id');
    // POST 已成功：后续失败必须把 ID 抛给页面，否则重试会重复创建
    try {
      if (params.clusterIDs.length) {
        await PolarisAccessPointsService.replacePolarisAccessPointClusters(
          { accessPointID: createdID, clusterIDs: params.clusterIDs, workspaceID },
          cfg,
        );
      }
      return await refreshAccessPoint(workspaceID, createdID, cfg);
    } catch (error) {
      throw toFollowUpError(error, createdID, true);
    }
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
    const { accessPointID, accessToken, clientHosts, clusterIDs, consoleURL, name, workspaceID } = params;
    const updateInput: UpdatePolarisAccessPointRequest = { accessPointID, workspaceID };
    if (name !== undefined) updateInput.name = name;
    if (consoleURL !== undefined) updateInput.consoleURL = consoleURL;
    if (clientHosts?.length) updateInput.clientHosts = clientHosts;
    if (accessToken !== undefined) updateInput.token = accessToken;

    const hasBasicUpdate = Object.keys(updateInput).some(key => key !== 'accessPointID' && key !== 'workspaceID');
    if (hasBasicUpdate) await PolarisAccessPointsService.updatePolarisAccessPoint(updateInput, cfg);
    try {
      if (clusterIDs !== undefined) {
        await PolarisAccessPointsService.replacePolarisAccessPointClusters(
          { accessPointID, clusterIDs, workspaceID },
          cfg,
        );
      }
      return await refreshAccessPoint(workspaceID, accessPointID, cfg);
    } catch (error) {
      throw toFollowUpError(error, accessPointID, false);
    }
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
    const { accessPointID, accessToken, clientHosts, consoleURL, workspaceID } = params;
    const result = await PolarisAccessPointsService.testPolarisAccessPointConnectivity(
      {
        clientHosts: clientHosts || [],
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
   * 查询范围以集群绑定关系（各接入点 boundClusters 的并集）为准，
   * operator-values 可能滞后于绑定关系，不能用它的 clusters 决定请求范围。
   * 集群数量有限，用 Promise.all 并发查询。
   */
  listClusterOperators: async (
    params: WorkspaceParams,
    config?: Config,
  ): Promise<PolarisClusterOperator[]> => {
    const cfg = withConfig(config);
    // 查询失败必须让页面看到，不能静默返回 [] 冒充「未安装」
    const [valuesResult, clusters] = await Promise.all([
      PolarisAccessPointsService.listPolarisOperatorValues({ workspaceID: params.workspaceID }, cfg),
      PolarisAccessPointsService.listPolarisClusters({ workspaceID: params.workspaceID }, cfg),
    ]);
    const addonName = valuesResult.addonName || POLARIS_ADDON_NAME;
    const valuesByCluster = new Map(
      (valuesResult.clusters || [])
        .filter(item => item.clusterID)
        .map(item => [item.clusterID as string, item]),
    );
    const clusterByID = new Map(
      (clusters || [])
        .filter(cluster => !!cluster.clusterID && !!cluster.accessPointID)
        .map(cluster => [cluster.clusterID as string, cluster]),
    );
    const clusterIDs = [...clusterByID.keys()];
    const addons = await Promise.all(
      clusterIDs.map(async clusterID => {
        // 空间维度接口返回裸 {addons}，无 data 包装，必须取完整响应体
        const result = await ClusterAddonService.listClusterAddons(
          { clusterID, workspaceID: params.workspaceID },
          { ...cfg, needRes: true },
        );
        return (result?.addons || []).find(addon => addon.name === addonName);
      }),
    );
    return clusterIDs.map((clusterID, index) =>
      toOperator(
        valuesByCluster.get(clusterID) || { clusterID, accessPointID: clusterByID.get(clusterID)?.accessPointID },
        addons[index],
      ),
    );
  },

  /** 安装/更新组件：以 currentValues 为基础覆盖期望 values，再调集群插件接口 */
  installOperator: async (
    params: InstallPolarisOperatorInput & AccessPointParams,
    config?: Config,
  ): Promise<void> => {
    const cfg = withConfig(config);
    const { accessPointID, chartVersion, clusterID, workspaceID } = params;
    // 写操作前置查询失败必须终止，不能拿空配置去 upsert
    const [valuesResult, addonResult] = await Promise.all([
      PolarisAccessPointsService.listPolarisOperatorValues({ accessPointID, workspaceID }, cfg),
      ClusterAddonService.listClusterAddons({ clusterID, workspaceID }, { ...cfg, needRes: true }),
    ]);
    const target = valuesResult.clusters?.find(item => item.clusterID === clusterID);
    if (!target?.values || !Object.keys(target.values).length) {
      throw new PolarisServiceError(
        'PRECHECK_FAILED',
        `cluster ${clusterID} is no longer bound to access point ${accessPointID} or has no expected values`,
        accessPointID,
      );
    }
    const addonName = valuesResult.addonName || POLARIS_ADDON_NAME;
    const addon = (addonResult?.addons || []).find(item => item.name === addonName);
    // 已安装以 currentValues 为基础，未安装以示例 values 为基础，再用期望 values 覆盖
    const baseValues = parseYamlValues(addon?.installInfo?.currentValues || addon?.chartInfo?.exampleValues);
    const values = mergePolarisOperatorValues(baseValues, target.values);
    // 已安装时沿用原命名空间；未安装交由后端取插件默认命名空间
    const namespace = addon?.installInfo?.namespace;
    await ClusterAddonService.upsertClusterAddon(
      { addonName, chartVersion, clusterID, values, workspaceID, ...(namespace ? { namespace } : {}) },
      cfg,
    );
  },

  /**
   * 环境上 operator 的实际指向。用集群插件 currentValues 与服务端期望 values 比对得出，
   * 不能拿环境绑定的期望接入点 ID 当作组件实际指向；无法识别时按不一致返回。
   */
  getEnvOperator: async (
    params: WorkspaceParams & { envID: string },
    config?: Config,
  ): Promise<EnvPolarisOperatorOutput> => {
    const cfg = withConfig(config);
    let loadFailed = false;
    let env: { polarisAccessPointID?: string; cluster?: { clusterID?: string } } | undefined;
    let points: PolarisAccessPoint[] = [];
    try {
      env = (await EnvService.getEnv({ envID: params.envID }, cfg)) as typeof env;
    } catch {
      loadFailed = true;
    }
    try {
      points = await fetchAccessPoints({ workspaceID: params.workspaceID }, cfg);
    } catch {
      loadFailed = true;
    }
    const expectedAccessPointID = env?.polarisAccessPointID || '';
    const expectedAccessPoint = points.find(point => point.id === expectedAccessPointID);
    const expectedServer = formatPolarisSDKAddresses(expectedAccessPoint?.clientHosts).join(',');

    const clusterID = env?.cluster?.clusterID;
    let addon: ClusterAddonInfoOutput | undefined;
    if (clusterID) {
      try {
        const result = await ClusterAddonService.listClusterAddons(
          { clusterID, workspaceID: params.workspaceID },
          { ...cfg, needRes: true },
        );
        addon = (result?.addons || []).find(item => item.name === POLARIS_ADDON_NAME);
      } catch {
        loadFailed = true;
      }
    }

    const installInfo = addon?.installInfo;
    const installed = !!installInfo?.status && installInfo.status !== 'uninstalled';
    let configMatches = true;
    let actualAccessPointID: string | undefined;
    let actualServer = '';
    // 平台默认北极星没有自建接入点的期望 values，不参与比对
    if (expectedAccessPoint) {
      let expectedValues: Record<string, unknown> | undefined;
      try {
        const valuesResult = await PolarisAccessPointsService.listPolarisOperatorValues(
          { accessPointID: expectedAccessPointID, workspaceID: params.workspaceID },
          cfg,
        );
        expectedValues = valuesResult?.clusters?.find(item => item.clusterID === clusterID)?.values;
      } catch {
        loadFailed = true;
      }
      configMatches = comparePolarisValues(expectedValues, parseYamlValues(installInfo?.currentValues)).matched;
      if (configMatches) {
        actualAccessPointID = expectedAccessPointID;
        actualServer = expectedServer;
      }
    }

    return {
      actualAccessPointID,
      actualServer,
      configMatches,
      loadFailed,
      expectedAccessPointID,
      expectedServer,
      installed,
    };
  },

  /** TODO: 真实接口尚无出口 IP 端点，后端补齐后删除这个桩 */
  getNetworkInfo: async (_params: WorkspaceParams, _config?: Config): Promise<PolarisNetworkInfoOutput> => ({
    egressIPs: [],
  }),
};
