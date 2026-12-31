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

import type { Component } from 'vue';

import configCategoryIcon from '~/assets/category-icons/config.svg';
import crdCategoryIcon from '~/assets/category-icons/crd.svg';
import gameCrdCategoryIcon from '~/assets/category-icons/game-crd.svg';
import hpaCategoryIcon from '~/assets/category-icons/hpa.svg';
import networkCategoryIcon from '~/assets/category-icons/network.svg';
import otherCategoryIcon from '~/assets/category-icons/other.svg';
import rbacCategoryIcon from '~/assets/category-icons/rbac.svg';
import storageCategoryIcon from '~/assets/category-icons/storage.svg';
import workloadCategoryIcon from '~/assets/category-icons/workload.svg';
import cRoleIcon from '~/assets/k8s-icons/c-role.svg';
import cmIcon from '~/assets/k8s-icons/cm.svg';
import crbIcon from '~/assets/k8s-icons/crb.svg';
import crdIcon from '~/assets/k8s-icons/crd.svg';
import cronjobIcon from '~/assets/k8s-icons/cronjob.svg';
import deployIcon from '~/assets/k8s-icons/deploy.svg';
import dsIcon from '~/assets/k8s-icons/ds.svg';
import epIcon from '~/assets/k8s-icons/ep.svg';
import groupIcon from '~/assets/k8s-icons/group.svg';
import hpaIcon from '~/assets/k8s-icons/hpa.svg';
import ingIcon from '~/assets/k8s-icons/ing.svg';
import jobIcon from '~/assets/k8s-icons/job.svg';
import limitsIcon from '~/assets/k8s-icons/limits.svg';
import netpolIcon from '~/assets/k8s-icons/netpol.svg';
import nsIcon from '~/assets/k8s-icons/ns.svg';
import pcIcon from '~/assets/k8s-icons/pc.svg';
import podIcon from '~/assets/k8s-icons/pod.svg';
import pspIcon from '~/assets/k8s-icons/psp.svg';
import pvIcon from '~/assets/k8s-icons/pv.svg';
import pvcIcon from '~/assets/k8s-icons/pvc.svg';
import quotaIcon from '~/assets/k8s-icons/quota.svg';
import rbIcon from '~/assets/k8s-icons/rb.svg';
import roleIcon from '~/assets/k8s-icons/role.svg';
import rsIcon from '~/assets/k8s-icons/rs.svg';
import saIcon from '~/assets/k8s-icons/sa.svg';
import scIcon from '~/assets/k8s-icons/sc.svg';
import secretIcon from '~/assets/k8s-icons/secret.svg';
import stsIcon from '~/assets/k8s-icons/sts.svg';
import svcIcon from '~/assets/k8s-icons/svc.svg';
import userIcon from '~/assets/k8s-icons/user.svg';
import volIcon from '~/assets/k8s-icons/vol.svg';

import type { NodeStatus } from './types';
import type { TopologyNode } from '~/@types/topology';

/** K8s 资源 Kind 到 SVG 图标组件的映射 */
export const KIND_ICON_MAP: Record<string, Component> = {
  ClusterRole: cRoleIcon,
  ConfigMap: cmIcon,
  ClusterRoleBinding: crbIcon,
  CustomResourceDefinition: crdIcon,
  CronJob: cronjobIcon,
  Deployment: deployIcon,
  DaemonSet: dsIcon,
  Endpoints: epIcon,
  Group: groupIcon,
  HorizontalPodAutoscaler: hpaIcon,
  Ingress: ingIcon,
  Job: jobIcon,
  LimitRange: limitsIcon,
  NetworkPolicy: netpolIcon,
  Namespace: nsIcon,
  PolarisConfig: pcIcon,
  Pod: podIcon,
  PodSecurityPolicy: pspIcon,
  PersistentVolume: pvIcon,
  PersistentVolumeClaim: pvcIcon,
  ResourceQuota: quotaIcon,
  RoleBinding: rbIcon,
  Role: roleIcon,
  ReplicaSet: rsIcon,
  ServiceAccount: saIcon,
  StorageClass: scIcon,
  Secret: secretIcon,
  StatefulSet: stsIcon,
  Service: svcIcon,
  User: userIcon,
  Volume: volIcon,
  Helm: deployIcon,
  HookTemplate: deployIcon,
  GameDeployment: deployIcon,
  GameStatefulSet: dsIcon,
};

// 状态映射（判定顺序：error -> warning -> healthy，避免 NotReady 被 ready 子串误判为正常）
export const HEALTHY_KEYWORDS = [
  'running',
  'healthy',
  'active',
  'bound',
  'available',
  'ready',
  'completed',
  'succeeded',
];
export const WARNING_KEYWORDS = [
  'notready',
  'terminating',
  'deployed',
  'warning',
  'pending',
  'progressing',
  'syncing',
  'applying',
  'suspended',
];
export const ERROR_KEYWORDS = [
  'degraded',
  'notfound',
  'missing',
  'unavailable',
  'failed',
  'error',
  'crashloopbackoff',
  'imagepullbackoff',
  'evicted',
  'terminated',
];

// 日志：Running、CrashLoopBackOff、Error、Completed、Succeeded 状态可查看日志
export const LOG_ALLOWED_STATUSES = ['running', 'crashloopbackoff', 'error', 'completed', 'succeeded'];

/** Kind 的缩写映射，用于节点展示 */
export const KIND_SHORT_MAP: Record<string, string> = {
  ClusterRole: 'ClusterRole',
  ConfigMap: 'ConfigMap',
  ClusterRoleBinding: 'CRB',
  CustomResourceDefinition: 'CRD',
  CronJob: 'CronJob',
  Deployment: 'Deployment',
  DaemonSet: 'DaemonSet',
  Endpoints: 'Endpoints',
  HorizontalPodAutoscaler: 'HPA',
  Ingress: 'Ingress',
  Job: 'Job',
  LimitRange: 'LimitRange',
  NetworkPolicy: 'NetworkPolicy',
  Namespace: 'Namespace',
  Pod: 'Pod',
  PodSecurityPolicy: 'PSP',
  PersistentVolume: 'PV',
  PersistentVolumeClaim: 'PVC',
  ResourceQuota: 'Quota',
  RoleBinding: 'RoleBinding',
  Role: 'Role',
  ReplicaSet: 'ReplicaSet',
  ServiceAccount: 'SA',
  StorageClass: 'StorageClass',
  Secret: 'Secret',
  StatefulSet: 'StatefulSet',
  Service: 'Service',
  Helm: 'Helm',
  HookTemplate: 'HookTemplate',
  GameDeployment: 'GameDeployment',
  GameStatefulSet: 'GameStatefulSet',
};

/** 节点状态颜色配置 */
export const STATUS_CONFIG: Record<
  NodeStatus,
  {
    badgeIconColor?: string;
    bgColor: string;
    color?: string;
    iconBgColor: string;
  }
> = {
  all: {
    bgColor: 'var(--bkms-bg-card)',
    iconBgColor: 'linear-gradient(90deg, var(--bkms-brand-3) 0%, var(--bkms-brand-4) 100%)',
  },
  healthy: {
    bgColor: 'var(--bkms-bg-card)',
    iconBgColor: 'linear-gradient(90deg, var(--bkms-cyan-2) 0%, var(--bkms-cyan-3) 100%)',
    color: 'var(--bkms-cyan-3)',
  },
  warning: {
    bgColor:
      'linear-gradient(90deg, var(--bkms-bg-danger-soft) 0%, var(--bkms-neutral-10) 50%, var(--bkms-bg-card) 100%)',
    iconBgColor: 'linear-gradient(90deg, var(--bkms-warning-2) 0%, var(--bkms-warning-3) 100%)',
    badgeIconColor: 'var(--bkms-warning-2)',
    color: 'var(--bkms-warning-3)',
  },
  error: {
    bgColor:
      'linear-gradient(90deg, var(--bkms-bg-danger-soft) 0%, var(--bkms-neutral-10) 50%, var(--bkms-bg-card) 100%)',
    iconBgColor: 'linear-gradient(90deg, var(--bkms-danger-2) 0%, var(--bkms-danger-3) 100%)',
    badgeIconColor: 'var(--bkms-danger-2)',
    color: 'var(--bkms-danger-3)',
  },
  unknown: {
    bgColor: 'var(--bkms-bg-card)',
    iconBgColor: 'linear-gradient(90deg, var(--bkms-brand-3) 0%, var(--bkms-brand-4) 100%)',
    badgeIconColor: 'var(--bkms-brand-3)',
    color: 'var(--bkms-brand-4)',
  },
};

/** 拓扑节点归一化状态（与图上节点展示一致） */
export function getTopologyNodeStatus(node: TopologyNode): NodeStatus {
  return normalizeStatus(node.status);
}

/** 后端 status 字段到前端 NodeStatus 的映射（异常/告警优先于健康，避免 NotReady/Unavailable 命中子串） */
export function normalizeStatus(status?: string): NodeStatus {
  if (!status) return 'unknown';
  const lower = status.toLowerCase();

  if (ERROR_KEYWORDS.some(k => lower.includes(k))) return 'error';
  if (WARNING_KEYWORDS.some(k => lower.includes(k))) return 'warning';
  if (HEALTHY_KEYWORDS.some(k => lower.includes(k))) return 'healthy';
  return 'unknown';
}

/** 节点尺寸（视觉尺寸，即用户看到的实际大小） */
export const NODE_WIDTH = 240;
export const NODE_HEIGHT = 48;
/**
 * HTML 节点超采样倍率。
 * G6 Canvas 渲染器中，HTML 节点通过 CSS transform 缩放，会导致放大后文字模糊。
 * 在 Vue 组件内部使用 CSS zoom: SCALE_FACTOR + transform: scale(1/SCALE_FACTOR)，
 * 让浏览器以更高像素密度渲染 DOM，画布放大 SCALE_FACTOR 倍以内仍然清晰。
 */
export const NODE_SCALE_FACTOR = 2;
/** 节点之间边的长度 */
export const EDGE_LENGTH = 100;
/** 隐藏中间节点后的虚线桥接额外水平长度，避免 ⋯ 胶囊挤在圆角和箭头之间 */
export const BRIDGE_EXTRA_LENGTH = 56;
// minimap 超过一定数量节点时，不绘制内嵌状态色块
export const MINIMAP_NODE_LIMIT = 100;
// 超过一定数量节点时，不使用 minimap
export const MINIMAP_NODE_MAX = 1000;

/** 缩进树布局（G6 hierarchy indented） */
export const DAGRE_LAYOUT_OPTIONS = {
  type: 'indented' as const,
  direction: 'LR' as const,
  indent: NODE_WIDTH + EDGE_LENGTH,
  getHeight: () => NODE_HEIGHT,
  getWidth: () => NODE_WIDTH,
  // 每个节点的第一个子节点是否换行
  dropCap: false,
  // 使用 Web Worker 加速布局计算
  useWorker: true,
};

/** 自定义节点类型 */
export const CUSTOM_NODE_TYPE = 'resource-node';

/** 资源类别 */
export type ResourceCategory =
  'config' | 'crd' | 'hpa' | 'network' | 'rbac' | 'storage' | 'tkex-crd' | 'unknown' | 'workload';

export interface ResourceCategoryMeta {
  icon: Component;
  id: ResourceCategory;
  kinds: Set<string>;
  label: string;
}

// 工作负载
const WORKLOAD_KINDS = new Set([
  'Deployment',
  'StatefulSet',
  'DaemonSet',
  'Job',
  'CronJob',
  'Pod',
  'ReplicaSet',
  'GameDeployment',
  'GameStatefulSet',
]);

// 网络
const NETWORK_KINDS = new Set([
  'Ingress',
  'Service',
  'Endpoints',
  'NetworkPolicy',
  'MultiClusterService',
  'PortPool',
  'PortBinding',
  'Listener',
  'Egress',
  'PolarisConfig',
]);

// 配置
const CONFIG_KINDS = new Set(['BscpConfig', 'ConfigMap', 'Secret', 'BkLogConfig', 'BcsDbPrivConfig']);

// 存储
const STORAGE_KINDS = new Set(['PersistentVolume', 'PersistentVolumeClaim', 'StorageClass', 'Volume']);

// RBAC
const RBAC_KINDS = new Set(['ServiceAccount', 'Role', 'ClusterRole', 'RoleBinding', 'ClusterRoleBinding']);

// HPA
const HPA_KINDS = new Set(['HorizontalPodAutoscaler', 'GeneralPodAutoscaler', 'FedGeneralPodAutoscaler']);

// CRD
const CRD_KINDS = new Set(['CustomResourceDefinition']);

// TKEx CRD（不含与原生重名的 Ingress，避免按 kind 查表覆盖 NETWORK_KINDS）
const TKEX_CRD_KINDS = new Set([
  'HookTemplate',
  'HookRun',
  'Rollout',
  'RolloutGroup',
  'SidecarSet',
  'ImageLoader',
  'ControllerConfig',
]);

/** 资源分类元信息，按展示顺序排列 */
export const RESOURCE_CATEGORIES: ResourceCategoryMeta[] = [
  { id: 'workload', label: '工作负载', icon: workloadCategoryIcon, kinds: WORKLOAD_KINDS },
  { id: 'network', label: '网络', icon: networkCategoryIcon, kinds: NETWORK_KINDS },
  { id: 'config', label: '配置', icon: configCategoryIcon, kinds: CONFIG_KINDS },
  { id: 'storage', label: '存储', icon: storageCategoryIcon, kinds: STORAGE_KINDS },
  { id: 'rbac', label: 'RBAC', icon: rbacCategoryIcon, kinds: RBAC_KINDS },
  { id: 'hpa', label: 'HPA', icon: hpaCategoryIcon, kinds: HPA_KINDS },
  { id: 'crd', label: 'CRD', icon: crdCategoryIcon, kinds: CRD_KINDS },
  { id: 'tkex-crd', label: 'TKEx CRD', icon: gameCrdCategoryIcon, kinds: TKEX_CRD_KINDS },
];

/** 未归入固定分类的 Kind 用圆圈三点，避免和 TKEx CRD 的立方体撞形 */
export const UNKNOWN_CATEGORY_ICON = otherCategoryIcon;

/** Kind -> 资源类别 快速查表 */
export const KIND_CATEGORY_MAP: Record<string, ResourceCategory> = Object.fromEntries(
  RESOURCE_CATEGORIES.flatMap(cat => [...cat.kinds].map(kind => [kind, cat.id])),
) as Record<string, ResourceCategory>;

/** 根据 kind 获取所属类别，未匹配归入 unknown */
export function getKindCategory(kind: string): ResourceCategory {
  return KIND_CATEGORY_MAP[kind] ?? 'unknown';
}

/** 判断节点是否部署在非环境默认命名空间 */
export function isEscapedNamespace(node: Pick<TopologyNode, 'kind' | 'namespace'>, envNamespace?: string): boolean {
  return Boolean(node.namespace && envNamespace && node.namespace !== envNamespace && node.kind !== 'App');
}

/** 统一判断节点是否命中搜索关键词（名称、Kind、Kind 简称、命名空间、状态） */
export function matchesTopologyNode(node: TopologyNode, keyword: string): boolean {
  const kw = keyword.trim().toLowerCase();
  if (!kw) return true;
  const kind = node.kind ?? '';
  const shortKind = KIND_SHORT_MAP[kind] ?? '';
  return (
    (node.name ?? '').toLowerCase().includes(kw) ||
    kind.toLowerCase().includes(kw) ||
    shortKind.toLowerCase().includes(kw) ||
    (node.namespace ?? '').toLowerCase().includes(kw) ||
    (node.status ?? '').toLowerCase().includes(kw)
  );
}
