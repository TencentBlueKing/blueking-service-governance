/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// 模块：builds

export interface ListBuildConfigsRequest {
  /**
   * 应用 ID
   */
  appID: string;
}

export type UpdateBuildConfigRequest = UpdateBuildConfigInput & {
  /**
   * 应用 ID
   */
  appID: string;
};

export type CreateBuildConfigRequest = SaveBuildConfigInput & {
  /**
   * 应用 ID
   */
  appID: string;
};

export interface GetBuildConfigRequest {
  /**
   * 应用 ID
   */
  appID: string;
  /**
   * 构建配置 ID
   */
  configID: string;
}

export type UpdateBuildConfigContentRequest = SaveBuildConfigInput & {
  /**
   * 应用 ID
   */
  appID: string;
  /**
   * 构建配置 ID
   */
  configID: string;
};

export interface DeleteBuildConfigRequest {
  /**
   * 应用 ID
   */
  appID: string;
  /**
   * 构建配置 ID
   */
  configID: string;
}

export type CloneBuildConfigRequest = CloneBuildConfigInput & {
  /**
   * 应用 ID
   */
  appID: string;
  /**
   * 被克隆的构建配置 ID
   */
  configID: string;
};

export interface SetDefaultBuildConfigRequest {
  /**
   * 应用 ID
   */
  appID: string;
  /**
   * 构建配置 ID
   */
  configID: string;
}

export interface GetBuildSourceRequest {
  /**
   * 应用 ID
   */
  appID: string;
}

export type UpdateBuildSourceRequest = UpdateBuildSourceInput & {
  /**
   * 应用 ID
   */
  appID: string;
};

export interface ListBuildRecordsRequest {
  /**
   * 应用 ID
   */
  appID: string;
  /**
   * 搜索关键字
   */
  keyword?: string;
  /**
   * 按构建配置 ID 筛选
   */
  buildConfigID?: string;
  /**
   * 分页参数：页码，从 1 开始
   */
  page: number;
  /**
   * 分页参数：每页数量，支持 5/10/20/50/100
   */
  pageSize: number;
}

export type CreateBuildRequest = CreateBuildInput & {
  /**
   * 应用 ID
   */
  appID: string;
};

export interface DownloadBuildLogsRequest {
  /**
   * 应用 ID
   */
  appID: string;
  /**
   * 蓝盾构建 ID
   */
  buildID: string;
}

export interface StreamBuildLogsRequest {
  /**
   * 应用 ID
   */
  appID: string;
  /**
   * 蓝盾构建 ID
   */
  buildID: string;
}

export interface GetRecommendedImageTagRequest {
  /**
   * 应用 ID
   */
  appID: string;
  /**
   * 构建配置 ID（留空使用应用默认配置）
   */
  buildConfigID?: string;
  /**
   * 代码来源类型 branch / tag / commit（仅 custom 类型使用）
   */
  revisionType?: string;
  /**
   * 分支名 / Tag 名 / CommitID（仅 custom 类型使用）
   */
  revision?: string;
  /**
   * 兼容字段：按分支检出，revision 为空时生效
   */
  branch?: string;
}

export interface ListBuildConfigsOutput {
  /**
   * 构建配置列表
   */
  data?: BuildConfigDetailOutputObj[];
}

export interface UpdateBuildConfigInput {
  /**
   * 代码仓库构建配置
   */
  codeRepo?: RepositoryBuildConfigInput;
  /**
   * 镜像仓库配置
   */
  image?: ImageBuildConfigInput;
  /**
   * 蓝盾流水线配置
   */
  pipeline?: PipelineBuildConfigInput;
  /**
   * 构建来源：codeRepository / imageRegistry / pipeline
   */
  sourceType: "codeRepository" | "imageRegistry" | "pipeline";
  /**
   * 镜像 Tag 配置
   */
  tagConfig?: TagConfigInput;
}

export interface UpdateBuildConfigOutput {
  /**
   * 构建配置详情
   */
  data?: BuildConfigOutputObj;
}

export interface SaveBuildConfigInput {
  /**
   * 构建选项
   */
  codeRepo?: RepositoryBuildOptionsInput;
  /**
   * 配置名称（未删除间唯一，最长 32）
   */
  name: string;
  /**
   * 镜像 Tag 配置
   */
  tagConfig?: TagConfigInput;
}

export interface BuildConfigOutput {
  /**
   * 构建配置详情
   */
  data?: BuildConfigDetailOutputObj;
}

export interface CloneBuildConfigInput {
  /**
   * 新配置名称（未删除间唯一，最长 32）
   */
  name: string;
}

export interface BuildSourceOutput {
  /**
   * 构建来源
   */
  data?: BuildSourceOutputObj;
}

export interface UpdateBuildSourceInput {
  /**
   * 代码库
   */
  codeRepo: CodeRepoInput;
}

export interface ListBuildRecordsOutput {
  /**
   * 构建记录分页结果
   */
  data?: PaginatedBuildRecordOutputObjs;
}

export interface CreateBuildInput {
  /**
   * 兼容字段：按分支检出，仅在 revision 为空且 revisionType 为空或 branch 时生效
   */
  branch?: string;
  /**
   * 本次构建使用的构建配置 ID；留空时使用应用默认构建配置
   */
  buildConfigID?: string;
  /**
   * 本次构建使用的镜像 Tag
   */
  imageTag?: string;
  /**
   * 代码修订：分支名、Tag 名或 CommitID（7–40 位十六进制）
   */
  revision?: string;
  /**
   * 代码来源类型（branch / tag / commit），缺省为 branch
   */
  revisionType?: "branch" | "tag" | "commit";
}

export interface CreateBuildOutput {
  /**
   * 新创建的构建记录
   */
  data?: BuildRecordOutputObj;
}

export interface GetRecommendedImageTagOutput {
  /**
   * 推荐的镜像 Tag
   */
  data?: string;
}

export interface BuildRecordOutputObj {
  /**
   * 产物地址
   */
  artifact?: string;
  /**
   * 本次构建使用的构建配置 ID；历史未关联记录为空
   */
  buildConfigID?: string;
  /**
   * 本次构建使用的构建配置名称；历史未关联记录为空
   */
  buildConfigName?: string;
  /**
   * 蓝盾构建 ID
   */
  buildID?: string;
  /**
   * 提交哈希
   */
  commitID?: string;
  /**
   * 结束时间
   */
  endedAt?: string;
  /**
   * 额外元数据
   */
  extras?: Record<string, string>;
  /**
   * 构建序号
   */
  num?: string;
  /**
   * 操作人
   */
  operator?: string;
  /**
   * 构建参数
   */
  params?: Record<string, string>;
  /**
   * 蓝盾流水线 ID
   */
  pipelineID?: string;
  /**
   * 代码仓库地址
   */
  repoURL?: string;
  /**
   * 代码版本
   */
  revision?: string;
  /**
   * 代码来源类型（branch / tag / commit），本功能上线前的记录为 branch
   */
  revisionType?: string;
  /**
   * 开始时间
   */
  startedAt?: string;
  /**
   * 构建状态
   */
  status?: string;
  /**
   * 自动触发时关联的触发策略 ID，手动触发为空
   */
  triggerPolicyID?: string;
  /**
   * 触发方式：manual 手动，auto 自动
   */
  triggerType?: string;
}

export interface PaginatedBuildRecordOutputObjs {
  /**
   * 记录总数
   */
  count?: string;
  /**
   * 当前页结果
   */
  results?: BuildRecordOutputObj[];
}

export interface CodeRepoInput {
  /**
   * 仓库密码，仅 bare_git 代码源使用，账号不变时不传则沿用已保存的
   */
  password?: string;
  /**
   * 代码库别名，仅 bkci_git 代码源使用
   */
  repoAlias?: string;
  /**
   * 代码仓库地址
   */
  repoURL: string;
  /**
   * 代码源名称，取值见 code-repositories/source-providers 接口
   */
  type: string;
  /**
   * 仓库账号，仅 bare_git 代码源使用，公开仓库不填
   */
  username?: string;
}

export interface BuildSourceOutputObj {
  /**
   * 应用 ID
   */
  appID?: string;
  /**
   * 代码库，仅代码仓库来源返回
   */
  codeRepo?: CodeRepoOutputObj;
  /**
   * 默认构建配置 ID
   */
  defaultConfigID?: string;
  /**
   * 流水线，仅流水线来源返回
   */
  pipeline?: PipelineOutputObj;
  /**
   * 构建来源
   */
  sourceType?: string;
  /**
   * 更新时间
   */
  updatedAt?: string;
}

export interface CodeRepoOutputObj {
  /**
   * 蓝盾侧仓库别名
   */
  repoAlias?: string;
  /**
   * 代码仓库地址
   */
  repoURL?: string;
  /**
   * 代码源名称
   */
  type?: string;
}

export interface PipelineOutputObj {
  /**
   * 蓝盾流水线 ID
   */
  pipelineID?: string;
}

export interface BuildConfigDetailOutputObj {
  /**
   * 应用 ID
   */
  appID?: string;
  /**
   * 代码仓库构建配置
   */
  codeRepo?: RepositoryBuildConfigOutputObj;
  /**
   * 创建时间
   */
  createdAt?: string;
  /**
   * 创建人（迁移配置可为空）
   */
  creator?: string;
  /**
   * 构建配置 ID
   */
  id?: string;
  /**
   * 镜像仓库配置
   */
  image?: ImageBuildConfigOutputObj;
  /**
   * 是否为默认配置
   */
  isDefault?: boolean;
  /**
   * 配置名称
   */
  name?: string;
  /**
   * 蓝盾流水线配置
   */
  pipeline?: PipelineConfigOutputObj;
  /**
   * 实际执行的流水线类型
   */
  pipelineType?: string;
  /**
   * 构建来源
   */
  sourceType?: string;
  /**
   * 镜像 Tag 配置
   */
  tagConfig?: TagConfigOutput;
  /**
   * 更新时间
   */
  updatedAt?: string;
  /**
   * 最近一次修改人（迁移配置可为空）
   */
  updater?: string;
}

export interface RepositoryBuildConfigOutputObj {
  /**
   * 默认构建分支
   */
  defaultBranch?: string;
  /**
   * DockerBuildArgs Docker 构建参数
   */
  dockerBuildArgs?: Record<string, string>;
  /**
   * Dockerfile 路径，仅 imageBuildMode=repositoryDockerfile 时有效
   */
  dockerfile?: string;
  /**
   * ImageBuildMode 镜像构建方式：repositoryDockerfile 表示使用仓库 Dockerfile，platform 表示平台通用构建
   */
  imageBuildMode?: string;
  /**
   * PlatformBuildConfig 平台通用构建配置，仅 imageBuildMode=platform 时返回
   */
  platformBuildConfig?: PlatformBuildConfigOutputObj;
  /**
   * 蓝盾侧仓库别名
   */
  repoAlias?: string;
  /**
   * 代码仓库地址
   */
  repoURL?: string;
  /**
   * 构建目录
   */
  sourceDir?: string;
  /**
   * 代码仓库类型
   */
  type?: string;
}

export interface ImageBuildConfigOutputObj {
  /**
   * 镜像名称
   */
  name?: string;
  /**
   * 是否复用空间仓库凭证
   */
  useWorkspaceCredential?: boolean;
  /**
   * 镜像仓库用户名
   */
  username?: string;
}

export interface PipelineConfigOutputObj {
  /**
   * 流水线额外参数
   */
  params?: Record<string, string>;
  /**
   * 蓝盾流水线 ID
   */
  pipelineID?: string;
}

export interface TagConfigOutput {
  /**
   * 自定义 Tag 配置
   */
  customOpts?: CustomTagOptsOutput;
  /**
   * Tag 生成策略
   */
  type?: string;
}

export interface CustomTagOptsOutput {
  /**
   * 自定义前缀
   */
  prefix?: string;
  /**
   * 是否拼接构建时间
   */
  withBuildTime?: boolean;
  /**
   * 是否拼接代码版本
   */
  withRevision?: boolean;
}

export interface PlatformBuildConfigOutputObj {
  /**
   * 构建产物目录，原样返回存储值；未配置时为空串，生效值为语言默认值
   */
  artifactDir?: string;
  /**
   * 构建阶段基础镜像
   */
  builderImage?: string;
  /**
   * 命令配置
   */
  commands?: BuildCommandsOutputObj;
  /**
   * 打包额外文件路径，相对构建目录
   */
  extraFiles?: string[];
  /**
   * 运行阶段基础镜像
   */
  runnerImage?: string;
}

export interface BuildCommandsOutputObj {
  /**
   * 编译命令列表
   */
  build?: string[];
  /**
   * 编译前置命令列表
   */
  preBuild?: string[];
  /**
   * 运行环境命令列表
   */
  runtimeEnv?: string[];
  /**
   * 启动命令
   */
  start?: string;
}

export interface RepositoryBuildOptionsInput {
  /**
   * 默认构建分支
   */
  defaultBranch: string;
  /**
   * DockerBuildArgs Docker 构建参数
   */
  dockerBuildArgs?: Record<string, string>;
  /**
   * Dockerfile 路径，空表示默认路径。仅 imageBuildMode=repositoryDockerfile 时有效
   */
  dockerfile?: string;
  /**
   * ImageBuildMode 镜像构建方式：repositoryDockerfile 表示使用仓库 Dockerfile，platform 表示平台通用构建
   */
  imageBuildMode?: "platform" | "repositoryDockerfile";
  /**
   * PlatformBuildConfig 平台通用构建配置，仅 imageBuildMode=platform 时有效；Dockerfile 是流水线内部中间产物
   */
  platformBuildConfig?: PlatformBuildConfigInput;
  /**
   * 构建目录，空表示仓库根目录；非空时必须是仓库内相对路径，不能以 / 开头，也不能包含 .. 路径段
   */
  sourceDir?: string;
}

export interface TagConfigInput {
  /**
   * 自定义 Tag 配置，仅当 type=custom 时生效
   */
  customOpts?: CustomTagOptsInput;
  /**
   * Tag 生成策略：semver 或 custom
   */
  type: "semver" | "custom";
}

export interface CustomTagOptsInput {
  /**
   * 自定义前缀
   */
  prefix?: string;
  /**
   * 是否拼接构建时间
   */
  withBuildTime?: boolean;
  /**
   * 是否拼接代码版本
   */
  withRevision?: boolean;
}

export interface PlatformBuildConfigInput {
  /**
   * 构建产物目录，可选，构建命令可通过 ${BKMS_ARTIFACT_DIR} 引用。
   * go / cpp：为空时默认 /out，目录内全部内容会拷贝到运行镜像的 /app。
   * python：为空时默认 /app，源码整体拷入该目录并以它作为工作目录。
   * 必须是绝对路径、不能是根目录、不能包含 .. 路径段，
   * 只允许字母、数字和 . _ - /，最长 128；保存时会去掉末尾 / 等冗余写法
   */
  artifactDir?: string;
  /**
   * 构建阶段基础镜像；python 只有运行阶段，可留空
   */
  builderImage?: string;
  /**
   * 命令配置
   */
  commands?: BuildCommandsInput;
  /**
   * 打包额外文件路径，相对构建目录；空列表表示不额外拷贝。
   * python 会把源码整体拷入产物目录，额外文件随源码落在产物目录下，不再单独拷贝
   */
  extraFiles?: string[];
  /**
   * 运行阶段基础镜像
   */
  runnerImage?: string;
}

export interface BuildCommandsInput {
  /**
   * 编译命令列表
   */
  build?: string[];
  /**
   * 编译前置命令列表
   */
  preBuild?: string[];
  /**
   * 运行环境命令列表
   */
  runtimeEnv?: string[];
  /**
   * 启动命令。留空时镜像入口为 /app/<镜像名>；填写后入口为 shell 形式
   */
  start?: string;
}

export interface BuildConfigOutputObj {
  /**
   * 应用 ID
   */
  appID?: string;
  /**
   * 代码仓库构建配置
   */
  codeRepo?: RepositoryBuildConfigOutputObj;
  /**
   * 创建时间
   */
  createdAt?: string;
  /**
   * 镜像仓库配置
   */
  image?: ImageBuildConfigOutputObj;
  /**
   * 蓝盾流水线配置
   */
  pipeline?: PipelineConfigOutputObj;
  /**
   * 实际执行的流水线类型
   */
  pipelineType?: string;
  /**
   * 构建来源
   */
  sourceType?: string;
  /**
   * 镜像 Tag 配置
   */
  tagConfig?: TagConfigOutput;
  /**
   * 更新时间
   */
  updatedAt?: string;
}

export interface RepositoryBuildConfigInput {
  /**
   * 默认构建分支
   */
  defaultBranch: string;
  /**
   * DockerBuildArgs Docker 构建参数
   */
  dockerBuildArgs?: Record<string, string>;
  /**
   * Dockerfile 路径，空表示默认路径。仅 imageBuildMode=repositoryDockerfile 时有效
   */
  dockerfile?: string;
  /**
   * ImageBuildMode 镜像构建方式：repositoryDockerfile 表示使用仓库 Dockerfile，platform 表示平台通用构建
   */
  imageBuildMode?: "platform" | "repositoryDockerfile";
  /**
   * 仓库密码，仅 bare_git 代码源使用，账号不变时不传则沿用已保存的
   */
  password?: string;
  /**
   * PlatformBuildConfig 平台通用构建配置，仅 imageBuildMode=platform 时有效；Dockerfile 是流水线内部中间产物
   */
  platformBuildConfig?: PlatformBuildConfigInput;
  /**
   * 代码库别名，仅 bkci_git 代码源使用
   */
  repoAlias?: string;
  /**
   * 代码仓库地址
   */
  repoURL: string;
  /**
   * 构建目录，空表示仓库根目录；非空时必须是仓库内相对路径，不能以 / 开头，也不能包含 .. 路径段
   */
  sourceDir?: string;
  /**
   * 代码源名称，取值见 code-repositories/source-providers 接口
   */
  type: string;
  /**
   * 仓库账号，仅 bare_git 代码源使用，公开仓库不填
   */
  username?: string;
}

export interface ImageBuildConfigInput {
  /**
   * 镜像名称，不包含 Tag
   */
  name: string;
  /**
   * 镜像仓库密码
   */
  password?: string;
  /**
   * 复用当前空间仓库凭证，不填时使用自定义凭证或匿名访问
   */
  useWorkspaceCredential?: boolean;
  /**
   * 镜像仓库用户名
   */
  username?: string;
}

export interface PipelineBuildConfigInput {
  /**
   * 流水线额外参数
   */
  params?: Record<string, string>;
  /**
   * 蓝盾流水线 ID
   */
  pipelineID: string;
}
