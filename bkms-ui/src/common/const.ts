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

export const STORAGE_VERSION = '0.0.1';
export const STORAGE_KEY = '_pinia_storage';

/** 生产环境不支持开发模式。 */
export const ENV_TYPE_PRODUCTION = 'production';

/** 与后端开启权重因子时写入的公式保持一致，用于比较和展示平台设置。 */
export const PLATFORM_WEIGHT_FACTOR_CONFIG = {
  func: 'linear',
  params: { a: 1, b: 1, min: -1, max: 1.5 },
};

export const BKMS_REGEX = {
  // 名称类型正则校验
  nameRegex: /^[a-z]+[-a-z0-9]*[a-z0-9]$/,
  IDRegex: /^[a-z][a-z0-9-]$/,
  appNameRegex: /^[a-z](?:[a-z0-9-]{0,18}[a-z0-9])?$/,
  imagePathSegmentRegex: /^[a-zA-Z0-9._-]+$/,
  envNameRegex: /^[a-z](?:[a-z0-9-]{0,18}[a-z0-9])?$/,
  envDisplayNameRegex: /^.{1,32}$/,
  fileNameRegex: /^[a-zA-Z0-9_-]{1,20}$/,
  appConfigFileNameRegex: /^[a-zA-Z0-9_.-]{1,64}$/,
  appConfigMountDirRegex: /^\/(?!\/)[^/]+(?:\/[^/]+)*\/?$/,
  spaceNameRegex: /^[a-z][a-z0-9-]{0,26}[a-z0-9]$/,
  spaceDisplayNameRegex: /^.{1,32}$/,
  instanceNameRegex: /^[a-z][a-z0-9-]{0,18}[a-z0-9]$/,
  serviceNameRegex: /^[a-z]([-a-z0-9]{0,61}[a-z0-9])?$/,
  laneNameRegex: /^[a-zA-Z0-9]([-_.a-zA-Z0-9]{0,61}[a-zA-Z0-9])?$/,
  componentNameRegex: /^[a-zA-Z][a-zA-Z0-9-]{0,18}[a-zA-Z0-9]$/,
  instanceKeyRegex: /^[a-zA-Z][a-zA-Z0-9_]{0,19}$/,
  instanceKeyNoLimitRegex: /^[a-zA-Z][a-zA-Z0-9_]*$/,
  envVarKeyRegex: /^[A-Za-z_][A-Za-z0-9_]*$/,
  polarisServiceNameRegex: /^[a-zA-Z0-9._-]{1,128}$/,
  kubernetesMetadataNameRegex: /^([A-Za-z0-9][-A-Za-z0-9_.]*)?[A-Za-z0-9]$/,
  kubernetesMetadataPrefixRegex: /^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$/,
  kubernetesLabelValueRegex: /^(([A-Za-z0-9][-A-Za-z0-9_.]*)?[A-Za-z0-9])?$/,
  // 正整数正则
  positiveIntegerRegex: /^[1-9]\d*$/,
  // 0%-100%或非负整数正则（允许0）
  percentOrNonNegativeIntegerRegex: /^(0|[1-9]\d*|([0-9]|[1-9]\d?|100)%)$/,
};

/**
 * 阈值为「次数」单位的监控指标集合（如 Pod 重启次数），
 * 其余监控指标默认使用百分比（%）单位
 */
export const COUNT_UNIT_METRICS = new Set(['kube_pod_container_status_restarts_total']);

/**
 * 阈值为「次数」单位的策略码集合，与 COUNT_UNIT_METRICS 对应，
 * 用于表单中根据所选 strategyCode 判断阈值单位
 */
export const COUNT_UNIT_STRATEGY_CODES = new Set(['pod_restart_frequent']);

// 文档地址常量
export const DOC_LINKS = {
  // 接入指引
  ACCESS_GUIDE: '/p/4017296948',
  // bkms-cli 使用文档
  BKMS_CLI: '/p/4017324213',
  // tRPC 开发模式文档
  TRPC_DEV_MODE: '/p/4017348583',
  // 流水线构建操作指引
  PIPELINE_BUILD_GUIDE: '/p/4017315972',
  // APM 观测配置指引 - tRPC Go
  APM_GUIDE_TRPC_GO: '/p/4013675212',
  // APM 观测配置指引 - tRPC C++
  APM_GUIDE_TRPC_CPP: '/p/4015427850',
  // APM 观测配置指引 - tRPC Python
  APM_GUIDE_TRPC_PYTHON: '/p/4013675223',
  // APM 观测配置指引 - TAF
  APM_GUIDE_TAF: '/p/4013675229',
  // APM 观测配置指引 - 通用语言
  APM_GUIDE_BLANK: '/p/4013675210',
  // 扩缩容稳定性
  SCALE_STABILITY: '/p/1015455438#%E6%89%A9%E7%BC%A9%E5%AE%B9%E7%A8%B3%E5%AE%9A%E6%80%A7',
  // 北极星心跳上报
  POLARIS_HEARTBEAT: '/p/342857543#%E4%B8%8A%E6%8A%A5%E5%BF%83%E8%B7%B3',
  // 北极星动态权重
  POLARIS_DYNAMIC_WEIGHT: '/p/4037433105',
  // 接入腾讯云北极星（文档中心尚未发布，发布后替换为正式页面）
  POLARIS_ACCESS_POINT: '/p/polaris-access-point',
  // 北极星实例注册生命周期
  POLARIS_INSTANCE_LIFECYCLE: '/p/4034655971',
  // HostPort 详细文档
  HOST_PORT: '/p/4036088770',
  // 应用仪表盘配置指引
  DASHBOARD_GUIDE: '/p/4037840772',
  // 配置文件说明
  CONFIG_FILE_GUIDE: '/p/4046793147',
};

/**
 * iframe 内部观测参数（route-change 同步到 URL 的 apmQuery 字段内容）
 */
export interface ApmQueryParams {
  dashboardId?: string;
  'filter-app_name'?: string;
  'filter-service_name'?: string;
  from?: string;
  interval?: string;
  isGroupByLimit?: boolean;
  method?: string;
  preciseFilter?: boolean;
  queryString?: string;
  refreshInterval?: number;
  sceneType?: string;
  timezone?: string;
  to?: string;
}

/**
 * 监控平台 APM 观测页默认参数（iframe 初始化 & route-change 回写共用）
 * 注意：dashboardId / filter-app_name / filter-service_name 等业务差异字段不在此处，由页面各自提供
 */
export const DEFAULT_APM_CONFIG = {
  method: 'AVG',
  interval: 'auto',
  from: 'now-1h',
  to: 'now',
  timezone: 'Asia/Shanghai',
  refreshInterval: -1,
  sceneType: 'overview',
  queryString: '',
  preciseFilter: false,
  isGroupByLimit: false,
} as const;
