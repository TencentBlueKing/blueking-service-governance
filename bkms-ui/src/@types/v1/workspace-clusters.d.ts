/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// 模块：workspace-clusters

export interface ListClusterCandidatesRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
}

export interface ListWorkspaceClustersRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * 只返回使用该 Token 的集群
   */
  tokenID?: string;
}

export type RegisterClustersRequest = WorkspaceClusterCreateInput & {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
};

export interface RemoveWorkspaceClusterRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * 集群 ID
   */
  clusterID: string;
}

export interface GetWorkspaceClusterCapacityRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * 集群 ID
   */
  clusterID: string;
}

export type SwitchClusterTokenRequest = TokenRefInput & {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * 集群 ID
   */
  clusterID: string;
};

export interface ClusterCandidateListResponse {
  data?: ClusterCandidateOutput[];
}

export interface WorkspaceClusterListResponse {
  data?: WorkspaceClusterOutput[];
}

export interface WorkspaceClusterCreateInput {
  /**
   * 待接入的集群 ID，须属于空间关联的 BCS 项目
   */
  clusterIDs: string[];
  /**
   * 新 Token 的明文，只能包含可见 ASCII 字符，最长 1024
   */
  token?: string;
  /**
   * 已有 Token 的 ID
   */
  tokenID?: string;
}

export interface ClusterEmptyResponse {
}

export interface ClusterCapacityResponse {
  data?: ClusterCapacityOutput;
}

export interface TokenRefInput {
  /**
   * 新 Token 的明文，只能包含可见 ASCII 字符，最长 1024
   */
  token?: string;
  /**
   * 已有 Token 的 ID
   */
  tokenID?: string;
}

export interface WorkspaceClusterResponse {
  data?: WorkspaceClusterOutput;
}

export interface WorkspaceClusterOutput {
  /**
   * 权限检测结果
   */
  check?: ClusterCheckOutput;
  /**
   * 集群 ID
   */
  clusterID?: string;
  /**
   * 接入时的集群名称
   */
  clusterName?: string;
  /**
   * 接入时间
   */
  createdAt?: string;
  /**
   * 接入人
   */
  creator?: string;
  /**
   * 使用该集群的环境（含特性环境），按创建时间排序；没有环境时为空数组
   */
  envs?: WorkspaceClusterEnvOutput[];
  /**
   * 是否为联邦 Host 集群，按配置 bcs.federationClusterIDs 判断
   */
  isFederation?: boolean;
  /**
   * 是否为共享集群
   */
  isShared?: boolean;
  /**
   * 使用的 Token；Token 记录缺失时为 null
   */
  token?: WorkspaceClusterTokenOutput;
  /**
   * 最近修改时间
   */
  updatedAt?: string;
  /**
   * 最近修改人
   */
  updater?: string;
}

export interface ClusterCheckOutput {
  /**
   * 检测状态；权限检测方式确定前固定为 unchecked（未检测）
   */
  status?: CheckStatus;
}

export interface WorkspaceClusterEnvOutput {
  /**
   * 环境展示名称
   */
  displayName?: string;
  /**
   * 环境 ID
   */
  id?: string;
  /**
   * 环境名称
   */
  name?: string;
  /**
   * 环境分类：development / test / staging / production
   */
  type?: string;
}

export interface WorkspaceClusterTokenOutput {
  /**
   * Token ID
   */
  id?: string;
  /**
   * 是否为空间的默认 Token
   */
  isDefault?: boolean;
  /**
   * 脱敏后的 Token
   */
  masked?: string;
}

export type CheckStatus = "unchecked";

export interface ClusterCapacityOutput {
  clusterID?: string;
  clusterName?: string;
  cpu?: ResourceUsageOutput;
  envs?: ClusterBoundEnvOutput[];
  memory?: ResourceUsageOutput;
  projectCode?: string;
  serviceIP?: ServiceIPUsageOutput;
  updatedAt?: string;
}

export interface ResourceUsageOutput {
  /**
   * 资源申请量之和
   */
  requests?: number;
  /**
   * 可分配总量
   */
  total?: number;
  /**
   * 实际使用量
   */
  used?: number;
}

export interface ClusterBoundEnvOutput {
  envDisplayName?: string;
  envID?: string;
  envName?: string;
  /**
   * 环境分类：development / test / staging / production
   */
  type?: string;
  workspaceID?: string;
  workspaceName?: string;
}

export interface ServiceIPUsageOutput {
  /**
   * BCS 网络配置容量，0 表示未知，不保证是实际生效的配额
   */
  total?: number;
  /**
   * 已分配 ClusterIP 的 Service 数量
   */
  used?: number;
}

export interface ClusterCandidateOutput {
  /**
   * 集群 ID
   */
  clusterID?: string;
  /**
   * 集群名称
   */
  clusterName?: string;
  /**
   * 集群环境，如 prod
   */
  environment?: string;
  /**
   * 是否为联邦 Host 集群，按配置 bcs.federationClusterIDs 判断
   */
  isFederation?: boolean;
  /**
   * 是否为共享集群
   */
  isShared?: boolean;
  /**
   * 是否已接入空间
   */
  registered?: boolean;
  /**
   * 集群状态，如 RUNNING
   */
  status?: string;
  /**
   * 集群类型，如 virtual（虚拟）、single（独立）
   */
  type?: string;
}
