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

/** 北极星接入点视图模型，供接入点管理页面使用；字段由门面从真实 v1 接口翻译而来 */
export interface CreatePolarisAccessPointInput {
  accessToken: string;
  /** 绑定的集群，提交的是完整列表；集群上现有和以后新建的环境都连到这个接入点 */
  clusterIDs: string[];
  /** 客户端地址（IP/域名，不含端口），与服务端契约一致 */
  clientHosts: string[];
  consoleURL: string;
  name: string;
}

/** 集群上 bcs-polaris-operator 的实际指向；无法从 release 识别时按不一致处理 */
export interface EnvPolarisOperatorOutput {
  /** 仅在实际 values 与期望 values 一致时才有值 */
  actualAccessPointID?: string;
  actualServer?: string;
  /** 实际 release 配置是否与集群绑定的期望配置一致 */
  configMatches: boolean;
  /** 查询链路任一环失败时为 true，页面应提示重试而不是误判为未安装/未绑定 */
  loadFailed: boolean;
  expectedAccessPointID: string;
  expectedServer: string;
  installed: boolean;
}

/** 在集群上安装或更新 bcs-polaris-operator，连接参数按接入点生成 */
export interface InstallPolarisOperatorInput {
  chartVersion: string;
  clusterID: string;
}

/** 集群上的环境被北极星配置使用时，该集群不能解绑 */
export type PatchPolarisAccessPointInput = Partial<CreatePolarisAccessPointInput>;

/** 北极星接入点：一套北极星服务端的连接信息 */
export interface PolarisAccessPoint {
  /** 访问令牌，接口只返回脱敏值（占位掩码） */
  accessToken?: string;
  boundClusters: PolarisSpaceCluster[];
  /** 客户端地址（IP/域名，不含端口）；带端口的展示地址由展示层拼接 */
  clientHosts: string[];
  consoleURL: string;
  /** 服务端参数 auth.default.clientOpen，由最近一次连通测试读到 */
  enableClientAuth: boolean;
  id: string;
  /** 真实 API 无平台默认接入点概念，门面不返回；保留可选字段让原型分支自然隐藏 */
  isPlatformDefault?: boolean;
  lastCheckedAt?: string;
  lastCheckMessage?: string;
  lastCheckStatus?: 'failed' | 'success';
  name: string;
  updatedAt?: string;
  updater?: string;
}

/** 集群上的环境摘要 */
export interface PolarisAccessPointBoundEnv {
  displayName?: string;
  id: string;
  /** 是否特性环境 */
  isFeature?: boolean;
  name: string;
  /** 真实接口不返回引用明细，仅保留类型兼容；解绑判断使用集群的 inUse */
  references?: PolarisEnvReference[];
  type?: string;
}

/** 空间里的集群。接入点按集群绑定：一个集群装一个 bcs-polaris-operator，只能连一套北极星 */
export interface PolarisSpaceCluster {
  /** 集群绑定的接入点，未绑定为空串 */
  accessPointID: string;
  accessPointName?: string;
  clusterID: string;
  clusterName?: string;
  clusterStatus?: string;
  envs: PolarisAccessPointBoundEnv[];
  /** 集群上有环境被北极星配置使用，为 true 时不能解绑或换绑 */
  inUse?: boolean;
}

/** 集群上 bcs-polaris-operator 的状态，一个集群只装一套 */
export interface PolarisClusterOperator {
  /** 期望绑定的接入点（来自 polaris-operator-values），不代表组件实际指向 */
  accessPointID?: string;
  availableVersions: string[];
  chartVersion?: string;
  clusterID: string;
  /** 实际 release 配置与期望配置一致时才能确认组件连接这个接入点 */
  configMatches: boolean;
  defaultChartVersion: string;
  installed: boolean;
  /** 仅在 configMatches 为 true 时返回，等于期望接入点 ID */
  installedAccessPointID?: string;
  /** 安装失败的原因 */
  message?: string;
  namespace: string;
  status?: 'deployed' | 'failed' | 'installing' | 'queryFailed';
}

/** 引用了某个环境的北极星配置（真实接口不返回，仅保留类型兼容） */
export interface PolarisEnvReference {
  appDisplayName?: string;
  appID: string;
  appName: string;
  appType?: string;
  configName: string;
  featureEnvDisplayName?: string;
  featureEnvName?: string;
  polarisName: string;
}

/** 平台访问北极星时的网络信息，用于在北极星侧配置白名单 */
export interface PolarisNetworkInfoOutput {
  /** bkms 服务端访问 OpenAPI 时的出口 IP */
  egressIPs: string[];
}

export interface TestPolarisAccessPointInput {
  /** 编辑时不重填令牌，按已保存的令牌测试 */
  accessPointID?: string;
  accessToken?: string;
  /** 控制台访问地址，真实连通测试接口必填 */
  consoleURL?: string;
  /** 客户端地址（不含端口） */
  clientHosts?: string[];
  openAPIURL?: string;
}

export interface TestPolarisAccessPointOutput {
  /** 服务端参数 auth.default.clientOpen；旧版本北极星读不到时不返回 */
  clientAuthEnabled?: boolean;
  /** 失败的环节：network 网络不通，token 令牌无效，permission 令牌没有命名空间权限 */
  failedStep?: 'network' | 'permission' | 'token';
  message?: string;
  /** 北极星服务端上已有的命名空间 */
  namespaces: string[];
  success: boolean;
  /** 真实接口不返回版本号，组件展示为 -- */
  version?: string;
}
