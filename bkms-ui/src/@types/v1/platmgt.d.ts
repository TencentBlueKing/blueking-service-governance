/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// 模块：platmgt

export interface ListRoleBindingsRequest {
  /**
   * 用户名关键字
   */
  keyword?: string;
}

export type AssignRolesRequest = AssignRolesInput;

export interface ListRolesRequest {
}

export interface RevokeRoleRequest {
  /**
   * 平台管理员用户名
   */
  username: string;
}

export interface ListPlatRuntimeImagesRequest {
  /**
   * 镜像类型：builder / runner
   */
  type: string;
  /**
   * 搜索关键字
   */
  keyword?: string;
}

export type CreatePlatRuntimeImageRequest = CreatePlatRuntimeImageInput;

export type UpdatePlatRuntimeImageRequest = UpdatePlatRuntimeImageInput & {
  /**
   * 基础镜像 ID
   */
  imageID: string;
};

export interface DeletePlatRuntimeImageRequest {
  /**
   * 基础镜像 ID
   */
  imageID: string;
  /**
   * 确认删除的完整镜像仓库地址，不含 Tag
   */
  name: string;
}

export interface SyncPlatRuntimeImageRequest {
  /**
   * 基础镜像 ID
   */
  imageID: string;
}

export interface ListPlatRuntimeImageTagsRequest {
  /**
   * 基础镜像 ID
   */
  imageID: string;
}

export interface ListPlatRuntimeImageUsagesRequest {
  /**
   * 基础镜像 ID
   */
  imageID: string;
}

export interface ListPlatWorkspacesRequest {
  /**
   * 搜索关键词，匹配空间 ID / 空间名称
   */
  keyword?: string;
  /**
   * 空间状态过滤：Ready / Processing / Disabled
   */
  state?: string;
  /**
   * 租户 ID 过滤，为空时返回全部租户的工作空间
   */
  tenantID?: string;
  /**
   * 排序字段：id / displayName / updatedAt
   */
  sortBy?: string;
  /**
   * 排序方向：asc / desc
   */
  sortOrder?: string;
  /**
   * 页码，从 1 开始
   */
  page: number;
  /**
   * 每页数量，支持 5/10/20/50/100
   */
  pageSize: number;
}

export interface GetPlatWorkspaceStatsRequest {
}

export interface GetPlatWorkspaceRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
}

export interface GetWorkspaceRoleStatusRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * 角色 Code
   */
  roleCode: string;
  /**
   * 用户名
   */
  username: string;
}

export type GrantWorkspaceAdminRequest = GrantAdminInput & {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
};

export interface RevokeWorkspaceAdminRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
}

export interface ListPlatCfgSwitchesRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
}

export type UpdatePlatCfgSwitchRequest = UpdatePlatCfgSwitchInput & {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * 开关标识：bscp / rainbowTConf
   */
  key: string;
};

export interface GetPlatWorkspaceImageRegistryRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
}

export type UpdatePlatWorkspaceImageRegistryRequest = UpdateImageRegistryInput & {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
};

export interface ListRoleBindingsResponse {
  data?: RoleBindingOutput[];
}

export interface AssignRolesInput {
  /**
   * 平台管理员角色编码
   */
  roleCode: RoleCode;
  /**
   * 平台管理员用户名列表
   */
  usernames: string[];
}

export interface ListRolesResponse {
  data?: RoleOutput[];
}

export interface ListPlatRuntimeImagesResponse {
  data?: PlatRuntimeImageOutput[];
}

export interface CreatePlatRuntimeImageInput {
  description?: string;
  name: string;
  type: "builder" | "runner";
}

export interface PlatRuntimeImageResponse {
  data?: PlatRuntimeImageOutput;
}

export interface UpdatePlatRuntimeImageInput {
  description?: string;
}

export interface RefreshAppImagesOutput {
  data?: RefreshResultInfoOutputObj;
}

export interface ListRuntimeImageTagsOutput {
  data?: PaginatedRuntimeImageTagOutputObjs;
}

export interface ListPlatRuntimeImageUsagesResponse {
  data?: ImageUsage[];
}

export interface ListWorkspacesResponse {
  data?: PaginatedWorkspaceOutput;
}

export interface WorkspaceStatsResponse {
  data?: WorkspaceStatsOutput;
}

export interface GetWorkspaceResponse {
  data?: WorkspaceInfoOutput;
}

export interface GetRoleStatusResponse {
  data?: RoleStatusOutput;
}

export interface GrantAdminInput {
  /**
   * 是否授予临时管理员。true 表示临时管理员，false 表示永久管理员
   * 使用指针类型以区分字段缺失（nil）和显式传递 false 两种情况；
   * 由于 false 具有明确语义，当前 IsTemporary 字段强制必传， 避免默认值误解
   */
  isTemporary: boolean;
}

export interface PlatCfgSwitchListResponse {
  data?: PlatCfgSwitchOutput[];
}

export interface UpdatePlatCfgSwitchInput {
  /**
   * 是否开启；使用指针以区分字段缺失与显式传 false
   */
  enabled: boolean;
}

export interface PlatCfgSwitchResponse {
  data?: PlatCfgSwitchOutput;
}

export interface ImageRegistryResponse {
  data?: ImageRegistryOutput;
}

export interface UpdateImageRegistryInput {
  /**
   * 外部镜像仓库密码；留空表示沿用该空间已有外部仓库的密码
   */
  password?: string;
  /**
   * 外部镜像仓库地址，形如 mirrors.tencent.com/my-namespace，不带协议前缀
   */
  registry?: string;
  /**
   * 目标镜像仓库类型：builtin（切回平台镜像仓库，其余字段不生效）/ external（外部镜像仓库）
   */
  type: "builtin" | "external";
  /**
   * 外部镜像仓库账号
   */
  username?: string;
}

export interface ImageRegistryOutput {
  /**
   * 镜像密码，配置缺失时为空
   */
  password?: string;
  /**
   * 镜像仓库地址（含命名空间），配置缺失时为空
   */
  registry?: string;
  /**
   * 镜像仓库类型：builtin（平台镜像仓库）/ external（外部镜像仓库）
   */
  type?: string;
  /**
   * 镜像账号，配置缺失时为空
   */
  username?: string;
}

export interface PlatCfgSwitchOutput {
  /**
   * 是否开启
   */
  enabled?: boolean;
  /**
   * 开关标识：bscp / rainbowTConf
   */
  key?: string;
  /**
   * 展示名称
   */
  name?: string;
  /**
   * 最近修改时间，从未设置过时为 null
   */
  updatedAt?: string;
  /**
   * 最近修改人，从未设置过时为空
   */
  updater?: string;
}

export interface RoleStatusOutput {
  /**
   * 当前目标用户是否拥有指定工作空间角色
   */
  hasRole?: boolean;
}

export interface WorkspaceInfoOutput {
  /**
   * 创建时间
   */
  createdAt?: string;
  /**
   * 创建人
   */
  creator?: string;
  /**
   * 工作空间描述
   */
  description?: string;
  /**
   * 工作空间展示名称
   */
  displayName?: string;
  /**
   * 工作空间 ID
   */
  id?: string;
  /**
   * 工作空间状态
   */
  state?: string;
  /**
   * 所属租户 ID
   */
  tenantID?: string;
  /**
   * 更新时间
   */
  updatedAt?: string;
  /**
   * 更新人
   */
  updater?: string;
}

export interface WorkspaceStatsOutput {
  /**
   * Disabled 状态工作空间数量
   */
  disabledCount?: string;
  /**
   * Processing 状态工作空间数量
   */
  processingCount?: string;
  /**
   * Ready 状态工作空间数量
   */
  readyCount?: string;
  /**
   * TotalCount 工作空间总数
   */
  totalCount?: string;
}

export interface PaginatedWorkspaceOutput {
  /**
   * 总数
   */
  count?: string;
  /**
   * 当前页码
   */
  page?: number;
  /**
   * 每页数量
   */
  pageSize?: number;
  /**
   * 当前页结果
   */
  results?: WorkspaceWithStatsOutput[];
  /**
   * 按当前筛选条件命中的工作空间状态统计，基于未分页的完整结果集计算，不受 page / pageSize 影响
   */
  statistics?: WorkspaceStatsOutput;
}

export interface WorkspaceWithStatsOutput {
  /**
   * 应用数量
   */
  appCount?: number;
  /**
   * 创建人
   */
  creator?: string;
  /**
   * 工作空间描述
   */
  description?: string;
  /**
   * 工作空间展示名称
   */
  displayName?: string;
  /**
   * 环境数量
   */
  envCount?: number;
  /**
   * 工作空间 ID
   */
  id?: string;
  /**
   * 工作空间状态
   */
  state?: string;
  /**
   * 所属租户 ID
   */
  tenantID?: string;
  /**
   * 更新时间
   */
  updatedAt?: string;
  /**
   * 更新人
   */
  updater?: string;
}

export interface ImageUsage {
  appCreator?: string;
  appDisplayName?: string;
  appID?: string;
  appName?: string;
  configNames?: string[];
  workspaceID?: string;
  workspaceName?: string;
}

export interface PaginatedRuntimeImageTagOutputObjs {
  /**
   * 满足条件的总记录数
   */
  count?: string;
  /**
   * 当前页的镜像 TAG 列表
   */
  results?: RuntimeImageTagOutputObj[];
  /**
   * 快照状态信息
   */
  snapshotStatus?: SnapshotStatusInfoOutputObj;
}

export interface RuntimeImageTagOutputObj {
  /**
   * 镜像构建时间
   */
  builtAt?: string;
  /**
   * 摘要
   */
  digest?: string;
  /**
   * 镜像大小
   */
  size?: string;
  /**
   * 镜像标签名
   */
  tag?: string;
}

export interface SnapshotStatusInfoOutputObj {
  /**
   * 最后成功详情同步时间
   */
  lastDetailSyncedAt?: string;
  /**
   * 最后失败信息（为空表示无失败）
   */
  lastError?: string;
  /**
   * 最后成功刷新时间
   */
  lastRefreshedAt?: string;
  /**
   * 当前刷新状态：idle / refreshing / detail_syncing
   */
  refreshStatus?: string;
  /**
   * 仓库实例唯一标识，便于排查问题
   */
  repoKey?: string;
}

export interface RefreshResultInfoOutputObj {
  /**
   * 本次新增标签数量
   */
  addedTagCnt?: string;
  /**
   * 提示信息
   */
  message?: string;
  /**
   * 本次删除标签数量
   */
  removedTagCnt?: string;
  /**
   * 刷新状态：success / refreshing（已有刷新在进行中）/ failed
   */
  status?: string;
}

export interface PlatRuntimeImageOutput {
  createdAt?: string;
  description?: string;
  id?: string;
  name?: string;
  snapshotStatus?: SnapshotStatusInfoOutputObj;
  tagCount?: number;
  type?: string;
  updatedAt?: string;
}

export interface RoleOutput {
  /**
   * 角色名称
   */
  name?: string;
  /**
   * 角色编码
   */
  roleCode?: RoleCode;
}

export type RoleCode = "admin";

export interface RoleBindingOutput {
  /**
   * 创建时间
   */
  createdAt?: string;
  /**
   * 添加人
   */
  creator?: string;
  /**
   * 平台管理员角色编码
   */
  roleCode?: RoleCode;
  /**
   * 更新时间
   */
  updatedAt?: string;
  /**
   * 更新人
   */
  updater?: string;
  /**
   * 平台管理员用户名
   */
  username?: string;
}
