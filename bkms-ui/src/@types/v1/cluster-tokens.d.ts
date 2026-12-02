/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// 模块：cluster-tokens

export interface ListClusterTokensRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
}

export type CreateClusterTokenRequest = TokenInput & {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
};

export type ReplaceClusterTokenRequest = TokenInput & {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * Token ID
   */
  tokenID: string;
};

export interface DeleteClusterTokenRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * Token ID
   */
  tokenID: string;
}

export interface SetDefaultClusterTokenRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * Token ID
   */
  tokenID: string;
}

export interface ClusterTokenListResponse {
  data?: ClusterTokenOutput[];
}

export interface TokenInput {
  /**
   * Token 明文，只能包含可见 ASCII 字符，最长 1024
   */
  token: string;
}

export interface ClusterTokenResponse {
  data?: ClusterTokenOutput;
}

export interface ClusterEmptyResponse {
}

export interface ClusterTokenOutput {
  /**
   * 使用该 Token 的集群数量
   */
  clusterCount?: number;
  /**
   * 创建时间
   */
  createdAt?: string;
  /**
   * 创建人
   */
  creator?: string;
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
  /**
   * 最近配置时间
   */
  updatedAt?: string;
  /**
   * 最近配置人（新建或更换 Token 值）
   */
  updater?: string;
}
