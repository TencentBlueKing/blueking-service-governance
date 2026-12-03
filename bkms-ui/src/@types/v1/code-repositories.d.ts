/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// 模块：code-repositories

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
