/* eslint-disable */
// gen-api-v1.js 自动生成，请勿手动修改
// 来源：apps/bkms-server/docs/apis/swagger.json
// 模块：app

export interface GetAppRuntimeDefinitionsRequest {
}

export interface GetAppIDAutoSuffixRequest {
}

export interface GetAppRequest {
  /**
   * 应用 ID
   */
  appID: string;
}

export interface DeleteAppRequest {
  /**
   * 应用 ID
   */
  appID: string;
}

export interface GetAppDeployOverviewRequest {
  /**
   * 应用 ID
   */
  appID: string;
}

export interface GetAppDeployStatusesRequest {
  /**
   * 应用 ID
   */
  appID: string;
}

export type UpdateAppDisplayNameRequest = UpdateAppDisplayNameInput & {
  /**
   * 应用 ID
   */
  appID: string;
};

export type UpdateHelmSpecRequest = UpdateHelmSpecInput & {
  /**
   * 应用 ID
   */
  appID: string;
};

export interface GetAppRuntimeModsRequest {
  /**
   * 应用 ID
   */
  appID: string;
}

export type UpdateAppStartupConfigRequest = UpdateAppStartupConfigInput & {
  /**
   * 应用 ID
   */
  appID: string;
};

export type UpdateAppTafSpecRequest = UpdateAppModelSpecInput & {
  /**
   * 应用 ID
   */
  appID: string;
};

export type UpdateAppTrpcSpecRequest = UpdateAppModelSpecInput & {
  /**
   * 应用 ID
   */
  appID: string;
};

export type UpdateAppVisibleEnvsRequest = UpdateAppVisibleEnvsInput & {
  /**
   * 应用 ID
   */
  appID: string;
};

export interface ListAppsRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * 应用名过滤
   */
  appName?: string;
}

export type CreateAppRequest = CreateAppInput & {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
};

export interface ResolveAppRequest {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
  /**
   * 应用 ID 或名称
   */
  app: string;
}

export type CreateBKMSAppRequest = CreateBKMSAppInput & {
  /**
   * 工作空间 ID
   */
  workspaceID: string;
};

export interface GetAppRuntimeDefinitionsOutput {
  data?: AppRuntimeDefinitionsOutputObj;
}

export interface GetAppIDAutoSuffixOutput {
  /**
   * 后缀字符串
   */
  suffix?: string;
}

export interface GetAppOutput {
  data?: AppDetailOutputObj;
}

export interface EmptyOutput {
}

export interface GetAppDeployOverviewOutput {
  /**
   * 已关联（AppIDs）环境行
   */
  data?: AppDeployOverviewEnvObj[];
}

export interface GetAppDeployStatusesOutput {
  /**
   * 应用部署的环境列表，包含标准环境和当前应用拥有的特性环境
   */
  data?: AppDeployedEnvOutputObj[];
}

export interface UpdateAppDisplayNameInput {
  /**
   * 待更新的应用显示名
   */
  displayName: string;
}

export interface UpdateHelmSpecInput {
  /**
   * 待更新的 Helm Chart 配置
   */
  helmSpec: HelmSpecInput;
}

export interface GetAppRuntimeModsOutput {
  data?: PublicView;
}

export interface UpdateAppStartupConfigInput {
  /**
   * 容器启动参数，整体替换
   */
  args?: string[];
  /**
   * 容器启动命令，整体替换
   */
  command?: string[];
  /**
   * 框架扩展配置：缺省不修改，null 拒绝，对象（含 {}）整体替换并重新校验
   */
  frameworkConfig?: Record<string, unknown>;
  /**
   * 容器启动脚本，整体替换；与 command、args 互斥，不能为纯空白
   */
  shCommand?: string;
}

export interface UpdateAppModelSpecInput {
  /**
   * 应用模型规范
   */
  appModelSpec: AppModelSpecInput;
}

export interface UpdateAppVisibleEnvsInput {
  /**
   * 可见标准环境名称，必填；显式传空数组表示清空配置
   */
  visibleEnvNames: string[];
}

export interface ListAppsOutput {
  data?: AppInfoOutputObj[];
}

export interface CreateAppInput {
  /**
   * 应用模型规范（type 为 trpc/taf 时需要）
   */
  appModelSpec?: AppModelSpecInput;
  /**
   * 构建配置
   */
  buildConfig: BuildConfigInput;
  /**
   * Helm 应用描述规范（type 为 helm/agones 时需要）
   */
  helmSpec?: HelmSpecInput;
  /**
   * 应用 ID. 应用在全局范围内的唯一标识，默认情况下基于 name 自动生成，在 name 后追加后缀。
   * 长度范围 1~63 个字符，以小写字母开头，可包含小写字母、数字、中划线，不能以中划线结尾
   */
  id: string;
  /**
   * 应用名称. 长度范围 1~63 个字符，以小写字母开头，可包含小写字母、数字、中划线，不能以中划线结尾
   */
  name: string;
  /**
   * 应用类型
   */
  type: "trpc" | "taf" | "helm" | "agones";
}

export interface CreateAppOutput {
  data?: AppOutputObj;
}

export interface ResolveAppOutput {
  data?: ResolveAppOutputObj;
}

export interface CreateBKMSAppInput {
  /**
   * 应用模型规范
   */
  appModelSpec: BKMSAppModelSpecInput;
  /**
   * 构建配置
   */
  buildConfig: BuildConfigInput;
  /**
   * 框架：trpc、taf、blank，可选值见 /app-runtime-definitions
   */
  framework: string;
  /**
   * 框架配置文件。框架支持框架配置文件时必填，blank 不能传
   */
  frameworkConfigFile?: FrameworkConfigFileInput;
  /**
   * 应用 ID. 应用在全局范围内的唯一标识，默认情况下基于 name 自动生成，在 name 后追加后缀。
   * 长度范围 1~63 个字符，以小写字母开头，可包含小写字母、数字、中划线，不能以中划线结尾
   */
  id: string;
  /**
   * 语言：go、cpp、nodejs、python，须为框架支持的语言（nodejs 仅 blank 支持，python 支持 blank 与 trpc）
   */
  language: string;
  /**
   * 应用名称. 长度范围 1~63 个字符，以小写字母开头，可包含小写字母、数字、中划线，不能以中划线结尾
   */
  name: string;
}

export interface BKMSAppModelSpecInput {
  /**
   * 容器启动参数
   */
  args?: string[];
  /**
   * 容器启动命令
   */
  command?: string[];
  /**
   * 容器环境变量
   */
  envVars?: VariableInput[];
  /**
   * 框架扩展配置，按框架严格校验；缺省为空对象
   */
  frameworkConfig?: Record<string, unknown>;
  /**
   * 容器启动脚本，以 /bin/sh 执行，与 command、args 互斥，不能为纯空白
   */
  shCommand?: string;
}

export interface BuildConfigInput {
  /**
   * 镜像仓库配置
   */
  imageBuildConfig?: ImageBuildConfigInput;
  /**
   * 流水线配置
   */
  pipelineBuildConfig?: PipelineBuildConfigInput;
  /**
   * 代码仓库配置
   */
  repoBuildConfig?: RepoBuildConfigInput;
  /**
   * 来源类型
   */
  sourceType: "imageRegistry" | "codeRepository" | "pipeline";
}

export interface FrameworkConfigFileInput {
  /**
   * 文件内容
   */
  content?: string;
  /**
   * 挂载目录
   */
  mountDir: string;
  /**
   * 文件名
   */
  name: string;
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

export interface RepoBuildConfigInput {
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

export interface VariableInput {
  /**
   * 变量描述
   */
  description?: string;
  /**
   * 是否敏感
   */
  isSensitive?: boolean;
  /**
   * 变量名
   */
  key: string;
  /**
   * 变量值
   */
  value?: string;
}

export interface ResolveAppOutputObj {
  id?: string;
  name?: string;
}

export interface AppOutputObj {
  /**
   * 应用显示名称
   */
  displayName?: string;
  /**
   * 应用 ID
   */
  id?: string;
  /**
   * 应用名称
   */
  name?: string;
  /**
   * 应用类型
   */
  type?: string;
  /**
   * 工作空间 ID
   */
  workspaceID?: string;
}

export interface AppModelSpecInput {
  /**
   * 容器启动参数
   */
  args?: string[];
  /**
   * 容器启动命令
   */
  command?: string[];
  /**
   * 容器环境变量，仅创建应用时生效；更新 tRPC/TAF Spec 时为兼容旧客户端接收但忽略
   */
  envVars?: VariableInput[];
  /**
   * 容器启动脚本，以 /bin/sh 执行，与 command、args 互斥，不能为纯空白；开发模式下 tRPC 应用需在脚本中以绝对路径启动二进制
   */
  shCommand?: string;
  /**
   * TAF 框架配置
   */
  tafSpec?: TafSpecInput;
  /**
   * tRPC 框架配置
   */
  trpcSpec?: TrpcSpecInput;
}

export interface HelmSpecInput {
  /**
   * Helm 源配置
   */
  helmSource: HelmSourceInput;
}

export interface HelmSourceInput {
  /**
   * BCS 仓库配置。如果 repoType 为 BCSRepo，bcsRepoConfig 需要有有效值
   */
  bcsRepoConfig?: BCSRepoConfigInput;
  /**
   * Git 仓库配置。如果 repoType 为 GitRepo，gitRepoConfig 需要有有效值
   */
  gitRepoConfig?: HelmGitRepoConfigInput;
  /**
   * Helm 仓库配置。如果 repoType 为 HelmRepo，helmRepoConfig 需要有有效值
   */
  helmRepoConfig?: HelmRepoConfigInput;
  /**
   * 仓库类型
   */
  repoType: "GitRepo" | "HelmRepo" | "BCSRepo";
  /**
   * Value 文件列表
   */
  valueFiles?: string[];
}

export interface BCSRepoConfigInput {
  /**
   * Chart 名称
   */
  chartName: string;
  /**
   * 项目 Code
   */
  projectCode: string;
  /**
   * 仓库名称
   */
  repoName: string;
}

export interface HelmGitRepoConfigInput {
  /**
   * 仓库密码，仅 bare_git 代码源使用，账号不变时不传则沿用已保存的
   */
  password?: string;
  /**
   * 代码库别名，仅 bkci_git 代码源使用
   */
  repoAlias?: string;
  /**
   * 代码库地址
   */
  repoURL: string;
  /**
   * 代码库分支
   */
  revision: string;
  /**
   * Helm Chart 目录
   */
  sourceDir: string;
  /**
   * 代码源名称，取值见 code-repositories/source-providers 接口
   */
  type: string;
  /**
   * 仓库账号，仅 bare_git 代码源使用，公开仓库不填
   */
  username?: string;
}

export interface HelmRepoConfigInput {
  /**
   * Chart 名称
   */
  chartName: string;
  /**
   * 密码（可选）
   */
  password?: string;
  /**
   * 仓库地址，仅支持 http / https
   */
  repoURL: string;
  /**
   * 用户名（可选）
   */
  username?: string;
}

export interface TafSpecInput {
  /**
   * 配置文件内容
   */
  fileContent?: string;
  /**
   * 配置文件名，创建应用时必填，写入 framework def，应用模型不保存。
   * todo 兼容：更新时可不传；传了仍同步到 def。更新改走 def 接口后，该字段只用于创建。
   */
  fileName?: string;
  /**
   * 配置文件路径，创建应用时必填，写入 framework def 的挂载目录，应用模型不保存。
   * todo 兼容：更新时可不传；传了仍同步到 def。更新改走 def 接口后，该字段只用于创建。
   */
  filePath?: string;
}

export interface TrpcSpecInput {
  /**
   * 配置文件内容
   */
  fileContent?: string;
  /**
   * 配置文件名，创建应用时必填，写入 framework def，应用模型不保存。
   * todo 兼容：更新时可不传；传了仍同步到 def。更新改走 def 接口后，该字段只用于创建。
   */
  fileName?: string;
  /**
   * 配置文件路径，创建应用时必填，写入 framework def 的挂载目录，应用模型不保存。
   * todo 兼容：更新时可不传；传了仍同步到 def。更新改走 def 接口后，该字段只用于创建。
   */
  filePath?: string;
  /**
   * 编程语言
   */
  language: "go" | "cpp" | "python";
}

export interface AppInfoOutputObj {
  /**
   * 创建时间
   */
  createdAt?: string;
  /**
   * 创建人
   */
  creator?: string;
  /**
   * 应用部署的环境列表
   */
  deployedEnvs?: AppDeployedEnvOutputObj[];
  /**
   * 应用显示名称
   */
  displayName?: string;
  /**
   * 应用框架（trpc/taf/blank）；Helm/Agones 为空
   */
  framework?: string;
  /**
   * 应用 ID
   */
  id?: string;
  /**
   * 应用使用的编程语言
   */
  language?: string;
  /**
   * 应用最近一次成功写操作时间
   */
  lastOperatedAt?: string;
  /**
   * 应用最近一次成功写操作的操作人
   */
  lastOperator?: string;
  /**
   * 应用名称
   */
  name?: string;
  /**
   * 应用类型
   */
  type?: string;
  /**
   * 工作空间 ID
   */
  workspaceID?: string;
}

export interface AppDeployedEnvOutputObj {
  /**
   * 分批发布摘要，随后台轮询更新，无进行中的分批发布时为 null
   */
  batchRelease?: BatchReleaseSummaryObj;
  /**
   * 部署状态
   */
  deployStatus?: string;
  /**
   * 环境展示名称
   */
  displayName?: string;
  /**
   * 环境 ID
   */
  id?: string;
  /**
   * 部署的镜像 Tag
   */
  imageTag?: string;
  /**
   * 环境类别（standard / feature）
   */
  kind?: string;
  /**
   * 环境名称（英文标识）
   */
  name?: string;
  /**
   * 泳道名称，空字符串表示默认泳道
   */
  trafficLaneName?: string;
  /**
   * 环境类型（development / test / staging / production）
   */
  type?: string;
}

export interface BatchReleaseSummaryObj {
  /**
   * 当前批次状态：pending / updating / timed-paused / manual-paused / completed
   */
  batchPhase?: string;
  /**
   * 当前批次序号，从 0 开始，-1 表示回滚，尚未进入批次或全部批次已走完时为 null
   */
  currentBatchIndex?: number;
  /**
   * 发起部署时的策略快照中的批次总数
   */
  totalBatches?: number;
}

export interface PublicView {
  /**
   * Framework 框架，helm、agones 应用为空。
   */
  framework?: string;
  /**
   * Language 语言，未记录时为空。
   */
  language?: string;
  /**
   * Mods 能力 ID 到能力的映射，包含全部能力；新增能力只会增加 key。
   */
  mods?: Record<string, PublicModView>;
  /**
   * SchemaVersion 结构版本号。
   */
  schemaVersion?: number;
  /**
   * Type 应用类型，如 bkmsApp、helm。
   */
  type?: string;
}

export interface PublicModView {
  /**
   * Props 对外参数，没有时省略。
   */
  props?: unknown;
  /**
   * ReasonCode 不支持的原因，支持时省略。
   */
  reasonCode?: ReasonCode;
  /**
   * Supported 是否支持。
   */
  supported?: boolean;
}

export type ReasonCode = "unsupported_app_type" | "unsupported_stack" | "invalid_stack";

export interface AppDeployOverviewEnvObj {
  /**
   * 自动扩缩容配置摘要，可选：无 GPA 配置时为 null
   */
  autoscaling?: DeployOverviewAutoscalingObj;
  /**
   * 默认泳道进行中的分批发布摘要，随后台轮询更新，无进行中的分批发布时为 null
   */
  batchRelease?: BatchReleaseSummaryObj;
  /**
   * 环境绑定的业务集群信息
   */
  cluster?: DeployOverviewClusterObj;
  /**
   * 部署状态（原始枚举）
   */
  deployStatus?: string;
  /**
   * 环境展示名称
   */
  envDisplayName?: string;
  /**
   * 环境 ID
   */
  envID?: string;
  /**
   * 环境类别（standard / feature）
   */
  envKind?: string;
  /**
   * 环境名称（英文标识）
   */
  envName?: string;
  /**
   * 环境类型（development / test / staging / production）
   */
  envType?: string;
  /**
   * 部署的镜像 Tag；无部署记录时为空字符串
   */
  imageTag?: string;
  /**
   * 实例数，可选：集群查询失败或缺少 workload 时为 null
   */
  instances?: DeployOverviewInstancesObj;
  /**
   * 最近一次部署开始时间，可选：无部署记录时不返回该字段
   */
  lastDeployStartedAt?: string;
  /**
   * 资源规格（集群 GameDeployment 主容器实际值）
   */
  resources?: DeployOverviewResourcesObj;
}

export interface DeployOverviewAutoscalingObj {
  /**
   * 利用率计算基准：true 以 limits 为基准，false 以 requests 为基准
   */
  computeByLimits?: boolean;
  /**
   * 是否启用
   */
  enabled?: boolean;
  /**
   * 最大副本数
   */
  maxReplicas?: number;
  /**
   * 指标模式扩缩容指标列表，仅配置定时扩缩容时为空数组
   */
  metrics?: DeployOverviewAutoscalingMetricObj[];
  /**
   * 最小副本数
   */
  minReplicas?: number;
  /**
   * 集群 GPA CR 运行状态，可选：未启用 / CR 缺失 / 查询失败时为 null
   */
  status?: DeployOverviewAutoscalingStatusObj;
}

export interface DeployOverviewClusterObj {
  /**
   * 集群 ID
   */
  clusterID?: string;
  /**
   * 集群展示名（来自 BCS）；拉取失败时为空字符串
   */
  clusterName?: string;
  /**
   * 集群类型
   */
  clusterType?: string;
  /**
   * 集群命名空间
   */
  namespace?: string;
  /**
   * 项目 code
   */
  projectCode?: string;
}

export interface DeployOverviewInstancesObj {
  /**
   * 存在但未 Ready 的 Pod 数，不含被驱逐的 Pod
   */
  abnormal?: number;
  /**
   * 期望副本数（workload spec.replicas）
   */
  expected?: number;
  /**
   * Ready Pod 数
   */
  running?: number;
}

export interface DeployOverviewResourcesObj {
  /**
   * CPU limits（Kubernetes quantity 字符串），可选：未配置时不返回该字段
   */
  cpuLimits?: string;
  /**
   * CPU requests，可选：未配置时不返回该字段
   */
  cpuRequests?: string;
  /**
   * Memory limits，可选：未配置时不返回该字段
   */
  memoryLimits?: string;
  /**
   * Memory requests，可选：未配置时不返回该字段
   */
  memoryRequests?: string;
}

export interface DeployOverviewAutoscalingMetricObj {
  /**
   * 平均使用率阈值（百分比）
   */
  averageUtilization?: number;
  /**
   * 指标资源类型：cpu / memory
   */
  resource?: string;
}

export interface DeployOverviewAutoscalingStatusObj {
  /**
   * 当前副本数
   */
  currentReplicas?: number;
  /**
   * 期望副本数
   */
  desiredReplicas?: number;
  /**
   * 上次扩缩容时间（RFC3339 字符串），可选：尚未发生扩缩容时为空字符串
   */
  lastScaleTime?: string;
  /**
   * Phase：Active / Paused / Limited / Failed / Initializing / Unknown
   */
  phase?: string;
  /**
   * 非 True condition 的汇总消息，可选：一切正常时为空字符串
   */
  statusMessage?: string;
}

export interface AppDetailOutputObj {
  /**
   * 应用模型规范
   */
  appModelSpec?: AppModelSpecOutputObj;
  /**
   * 构建配置
   */
  buildConfig?: BuildConfigOutputObj;
  /**
   * 创建人
   */
  creator?: string;
  /**
   * 应用显示名称
   */
  displayName?: string;
  /**
   * 框架
   */
  framework?: string;
  /**
   * Helm 应用描述规范
   */
  helmSpec?: HelmSpecOutputObj;
  /**
   * 应用 ID
   */
  id?: string;
  /**
   * 编程语言
   */
  language?: string;
  /**
   * 应用名称
   */
  name?: string;
  /**
   * 应用类型
   */
  type?: string;
  /**
   * 可见标准环境名称；未配置时为空数组
   */
  visibleEnvNames?: string[];
  /**
   * 工作空间 ID
   */
  workspaceID?: string;
}

export interface AppModelSpecOutputObj {
  /**
   * 容器启动参数
   */
  args?: string[];
  /**
   * 容器启动命令
   */
  command?: string[];
  /**
   * 应用组件
   */
  components?: ComponentOutputObj[];
  /**
   * 容器环境变量
   */
  envVars?: VariableOutputObj[];
  /**
   * 框架扩展配置，仅 bkmsApp 应用返回
   */
  frameworkConfig?: Record<string, unknown>;
  /**
   * 容器启动脚本，以 /bin/sh 执行
   */
  shCommand?: string;
  /**
   * TAF 框架配置
   */
  tafSpec?: TafSpecOutputObj;
  /**
   * tRPC 框架配置
   */
  trpcSpec?: TrpcSpecOutputObj;
}

export interface BuildConfigOutputObj {
  /**
   * 镜像仓库配置
   */
  imageBuildConfig?: ImageBuildConfigOutputObj;
  /**
   * 流水线配置
   */
  pipelineBuildConfig?: PipelineBuildConfigOutputObj;
  /**
   * 代码仓库配置
   */
  repoBuildConfig?: RepoBuildConfigOutputObj;
  /**
   * 来源类型
   */
  sourceType?: string;
  /**
   * 镜像 Tag 配置
   */
  tagConfig?: TagConfigOutputObj;
}

export interface HelmSpecOutputObj {
  /**
   * Helm 源配置
   */
  helmSource?: HelmSourceOutputObj;
}

export interface HelmSourceOutputObj {
  /**
   * BCS 仓库配置
   */
  bcsRepoConfig?: BCSRepoConfigOutputObj;
  /**
   * Git 仓库配置
   */
  gitRepoConfig?: HelmGitRepoConfigOutputObj;
  /**
   * Helm 仓库配置
   */
  helmRepoConfig?: HelmRepoConfigOutputObj;
  /**
   * 仓库类型
   */
  repoType?: string;
  /**
   * Value 文件列表
   */
  valueFiles?: string[];
}

export interface BCSRepoConfigOutputObj {
  /**
   * Chart 名称
   */
  chartName?: string;
  /**
   * 项目 Code
   */
  projectCode?: string;
  /**
   * 仓库名称
   */
  repoName?: string;
}

export interface HelmGitRepoConfigOutputObj {
  /**
   * 代码库别名
   */
  repoAlias?: string;
  /**
   * 代码库地址
   */
  repoURL?: string;
  /**
   * 代码库分支
   */
  revision?: string;
  /**
   * Helm Chart 目录
   */
  sourceDir?: string;
  /**
   * 代码库类型
   */
  type?: string;
}

export interface HelmRepoConfigOutputObj {
  /**
   * Chart 名称
   */
  chartName?: string;
  /**
   * 仓库地址
   */
  repoURL?: string;
  /**
   * 用户名
   */
  username?: string;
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
   * 用户名
   */
  username?: string;
}

export interface PipelineBuildConfigOutputObj {
  /**
   * 构建流水线参数
   */
  params?: Record<string, string>;
  /**
   * 流水线 ID
   */
  pipelineID?: string;
}

export interface RepoBuildConfigOutputObj {
  /**
   * 默认分支
   */
  defaultBranch?: string;
  /**
   * DockerBuildArgs Docker 构建参数
   */
  dockerBuildArgs?: Record<string, string>;
  /**
   * Dockerfile 文件路径，仅 imageBuildMode=repositoryDockerfile 时有效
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
   * 代码库别名
   */
  repoAlias?: string;
  /**
   * 代码库地址
   */
  repoURL?: string;
  /**
   * 源码目录
   */
  sourceDir?: string;
  /**
   * 代码库类型
   */
  type?: string;
}

export interface TagConfigOutputObj {
  /**
   * 自定义 Tag 选项
   */
  customOpts?: CustomTagOptsOutputObj;
  /**
   * 版本号类型
   */
  type?: string;
}

export interface CustomTagOptsOutputObj {
  /**
   * 自定义前缀
   */
  prefix?: string;
  /**
   * 是否包含构建时间
   */
  withBuildTime?: boolean;
  /**
   * 是否包含分支/Tag 名称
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

export interface ComponentOutputObj {
  /**
   * 组件名称
   */
  name?: string;
  /**
   * 组件属性
   */
  properties?: Record<string, unknown>;
  /**
   * 引用的空间组件名
   */
  refWorkspaceCompName?: string;
  /**
   * 组件生效的环境列表
   */
  scopeEnvNames?: string[];
  /**
   * 组件生效范围类型
   */
  scopeType?: string;
  /**
   * 组件类型
   */
  type?: string;
  /**
   * 组件版本
   */
  version?: string;
}

export interface VariableOutputObj {
  /**
   * 变量描述
   */
  description?: string;
  /**
   * 是否敏感
   */
  isSensitive?: boolean;
  /**
   * 变量名
   */
  key?: string;
  /**
   * 变量值
   */
  value?: string;
}

export interface TafSpecOutputObj {
  /**
   * 配置文件内容
   */
  fileContent?: string;
  /**
   * 配置文件名。
   * todo 兼容：详情仍返回该字段，值从 framework def 填回。调用方改读 def 后删除。
   */
  fileName?: string;
  /**
   * 配置文件路径。
   * todo 兼容：详情仍返回该字段，值从 framework def 填回。调用方改读 def 后删除。
   */
  filePath?: string;
}

export interface TrpcSpecOutputObj {
  /**
   * 配置文件内容
   */
  fileContent?: string;
  /**
   * 配置文件名。
   * todo 兼容：详情仍返回该字段，值从 framework def 填回。调用方改读 def 后删除。
   */
  fileName?: string;
  /**
   * 配置文件路径。
   * todo 兼容：详情仍返回该字段，值从 framework def 填回。调用方改读 def 后删除。
   */
  filePath?: string;
  /**
   * 编程语言
   */
  language?: string;
}

export interface AppRuntimeDefinitionsOutputObj {
  /**
   * 框架目录
   */
  frameworks?: FrameworkDefOutputObj[];
  /**
   * 每个合法技术栈组合的能力集合
   */
  matrix?: PublicView[];
}

export interface FrameworkDefOutputObj {
  /**
   * frameworkConfig 的 schema 版本
   */
  configVersion?: number;
  /**
   * 框架名
   */
  name?: string;
  /**
   * 支持的语言
   */
  supportedLanguages?: string[];
}
