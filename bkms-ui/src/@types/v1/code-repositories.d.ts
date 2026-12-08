/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// 模块：code-repositories

export interface ListSourceProvidersRequest {
}

export interface ListCodeRepositoriesRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * 别名或地址关键字，忽略大小写
   */
  keyword?: string;
  /**
   * 页码，最小为 1
   */
  page: number;
  /**
   * 每页数量，可选值: 5, 10, 20, 50, 100
   */
  pageSize: number;
}

export type TestCodeRepositoryConnectivityRequest = ConnectivityTestInput & {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
};

export type ListCodeRepositoryRefsRequest = ListRefsInput & {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
};

export interface ListSourceProvidersOutput {
  data?: SourceProviderOutput[];
}

export interface ListCodeRepositoriesOutput {
  data?: ListCodeRepositoriesData;
}

export interface ConnectivityTestInput {
  /**
   * 仓库密码，仅 bare_git 方式使用，账号不变时不传则沿用已保存的
   */
  password?: string;
  /**
   * 代码库别名，仅bkci_git 方式使用
   */
  repoAlias?: string;
  /**
   * 仓库 HTTP(S) 地址，以 .git 结尾
   */
  repoURL: string;
  /**
   * 代码源名称，即配置 sourceProviders 中的 name
   */
  type: string;
  /**
   * 仓库账号，仅 bare_git 方式使用，公开仓库不填
   */
  username?: string;
}

export interface EmptyOutput {
}

export interface ListRefsInput {
  /**
   * 引用类型：branch 分支 / tag Tag
   */
  kind: "branch" | "tag";
  /**
   * 页码，最小为 1
   */
  page: number;
  /**
   * 每页数量
   */
  pageSize: 5 | 10 | 20 | 50 | 100;
  /**
   * 仓库密码，仅 bare_git 方式使用，账号不变时不传则沿用已保存的
   */
  password?: string;
  /**
   * 代码库别名，仅bkci_git 方式使用
   */
  repoAlias?: string;
  /**
   * 仓库 HTTP(S) 地址，以 .git 结尾
   */
  repoURL: string;
  /**
   * 名称关键字，忽略大小写
   */
  search?: string;
  /**
   * 代码源名称，即配置 sourceProviders 中的 name
   */
  type: string;
  /**
   * 仓库账号，仅 bare_git 方式使用，公开仓库不填
   */
  username?: string;
}

export interface ListRefsOutput {
  data?: RefOutput[];
}

export interface RefOutput {
  linkUrl?: string;
  name?: string;
  path?: string;
  sha?: string;
}

export interface ListCodeRepositoriesData {
  /**
   * Count 过滤后的总条数
   */
  count?: number;
  /**
   * Results 当前页的代码库
   */
  results?: CodeRepositoryOutput[];
}

export interface CodeRepositoryOutput {
  alias?: string;
  /**
   * BkCI 蓝盾登记信息，未登记时为 null
   */
  bkci?: BkCIRegistrationOutput;
  createdAt?: string;
  creator?: string;
  /**
   * HasCredential 是否配置了仓库账号密码
   */
  hasCredential?: boolean;
  /**
   * Kind 代码库类别
   */
  kind?: "managed" | "bkci";
  /**
   * Type 代码源名称
   */
  type?: string;
  updatedAt?: string;
  url?: string;
  /**
   * Username 仓库账号，密码不返回
   */
  username?: string;
}

export interface BkCIRegistrationOutput {
  /**
   * 蓝盾代码库 Hash ID
   */
  id?: string;
  /**
   * 蓝盾代码库类型
   */
  type?: string;
}

export interface SourceProviderOutput {
  /**
   * 展示名
   */
  displayName?: string;
  /**
   * 名称，即代码库配置的 type
   */
  name?: string;
  /**
   * 托管平台类型：bare_git 任意 Git 仓库（账号密码可选）/ bkci_git 蓝盾 OAuth 授权的 Git 仓库
   */
  spec?: "bare_git" | "bkci_git";
}
