# 应用支持多个构建配置

一个应用可有多份构建配置：代码库等应用级字段共用，分支/构建方式等各自独立。

## 调整一：拆出 `build_sources`（已实现）

| 字段 | 调整后 |
|---|---|
| `sourceType`、代码库、`pipelineID`、`defaultConfigID` | `build_sources`（每应用一条） |
| 分支、Dockerfile、构建参数、`tagConfig`、`image`、流水线参数等 | `build_configs`（可多条） |
| `name`、`deleted`、`creator`、`updater` | `build_configs` 新增 |
| `pipelineType` | 删除，由来源推导 |

索引：`build_sources.appID` 唯一；`build_configs` 为 `appID+name` 部分唯一（仅 `deleted: false`）+ `appID` 普通索引。

要点：

- 代码库/流水线只存一份；流水线参数仍在配置上。
- 默认记在 `defaultConfigID`，默认不可删（先换默认再删），应用始终至少一份配置。
- 创建应用时同时建来源 + 名为 `default` 的配置；缺默认视为异常，不自动补建。
- 来源单独成表，避免应用包依赖反转。
- 配置软删除；记录只存配置 ID，展示时按 ID 取名称（含已删）。构建记录另存创建时的名称快照，见调整二。

业务经 `pkg/build/image` 的 `GetAppBuildConfig` / `GetAppBuildConfigForBuild` / `CreateAppBuildConfig` / `UpdateAppBuildConfig` / `DeleteAppBuildConfigs` 读写合成视图。整包更新 `PUT /apps/:appID/build-configs` 契约不变，只动默认配置。

## 调整三：管理接口（已实现）

| 接口 | 说明 |
|---|---|
| `GET/PUT .../build-source` | 查看来源；改代码库（对全部配置生效） |
| `GET/POST .../build-configs` | 列表（默认在前）、新建 |
| `GET/PUT/DELETE .../build-configs/:configID` | 查/改/删 |
| `POST .../clone`、`.../set-default` | 克隆、设默认 |

- 名称必填、≤32、未删除间不重名。
- 写接口仅代码仓库来源；流水线 / Helm / Agones 仍用整包 `PUT /build-configs`。
- 切换来源：临时名新配置 → 改来源 → 软删其余并改名为 `default`；改来源失败回滚临时配置。
- 改/删配置不拦截进行中的构建。

## 调整二：构建、制品、部署记录所属配置（已实现）

有了多份配置后，用户需要知道每次构建、每个镜像、每次部署来自哪份配置。

| 集合 | 新增字段 | 含义 | 名称怎么展示 |
|---|---|---|---|
| `build_records` | `buildConfigID`、`buildConfigName` | 构建所用配置；名称是**创建时的快照** | 列表直接返回记录上的名称；改名/软删除后仍显示当时名称 |
| `image_snapshots` | `buildConfigID` | 镜像来自哪份配置 | 按 ID 读配置当前名称（含已软删除）；文档不存在则为 `""` |
| `app_model_deploy_records` | `buildConfigID` | 部署镜像来自哪份配置 | 同制品 |

构建记录额外存名称：改名后历史构建仍应显示「当时用的那份叫什么」；这和调整一对「只存 ID」的设想不同，是产品明确要求的例外。制品、部署仍只存 ID。

接口不返回 `"--"`；前端自行决定空关联怎么展示。

### 写路径

#### 构建

执行构建、推荐版本号、构建并部署接受**可选** `buildConfigID`：

- 省略、空字符串、全空白 → 使用默认配置（`GetAppBuildConfig`）
- 非空 → 按 `appID + _id + deleted:false` 读取（`GetAppBuildConfigForBuild`）
- 非法 hex → 400；不存在 / 已删 / 他应用 / 无默认 → 404

可选而非强制传默认 ID：默认配置是服务端权威状态，省略时由服务端解析，兼容旧客户端，也避免调用方先查默认 ID 再传入、默认切换后 ID 过期。落库时必须写上解析后的具体 ID（和当时名称）。

同一配置允许并发构建（与改造前一致）。构建序号仍按应用递增，不按配置拆分。

解析与标识规范化：

- `ParseOptionalBuildConfigID`（`config.go`）：空/空白 → 未指定；非法 hex → `ErrInvalidBuildConfigID`
- `GetAppBuildConfigForBuild`（`store.go`）：在解析结果上读配置；列表筛选也复用解析 helper

#### 制品（镜像快照）

`buildConfigID` **只在补全镜像详情时**与 digest 同一次写入：

1. 用「Tag + 摘要」匹配本应用**成功**构建记录（`LatestSucceededRecordsByImages`）
2. 同一 tag+digest 多条取 `endedAt` 最近的一条
3. 命中则写入该记录的 `buildConfigID`；未命中则**清空**（避免留下上一次构建的配置）
4. 工作空间自定义镜像、运行时镜像的详情补全不改该字段
5. 应用标识未传入详情同步任务时不改该字段

列表 / 可部署 Tag 支持按 `buildConfigID` 筛选，以及 `unassociated=true`（只含未关联）；二者互斥。

#### 部署

部署记录只存调用方已经决定的 ID，`createDeployRecord` 不做二次推断。

| 场景 | 配置 ID 来源 |
|---|---|
| 构建并部署 | 复制本次构建记录的 ID；**不读快照**（构建刚成功时快照往往还没刷上） |
| 选择已有镜像 | 按应用仓库 + `imageTag` 读快照上的 ID；快照没有或为空则部署记录为空 |

`DeployParams` 用 `SkipSnapshotBuildConfigLookup` 区分上述两条路径。构建成功后的自动部署在 `buildpoll.startDeployAfterBuild` 传入构建记录 ID 并置该标记。

部署历史只按 `buildConfigID` 筛选，不提供「未关联」参数。存量部署不回填，显示空。

### 构建成功后：先摘要，再刷新快照

制品关联依赖构建记录上的 `imageDigest`。改造前构建成功后摘要任务与快照刷新**并行**，刷新时 digest 可能尚未写上，匹配失败。

改造后：

```text
构建终态成功
  ├─（若自动部署）先 triggerDeploy        ← 不依赖摘要/快照
  ├─ enqueue 摘要任务
  │     └─ 终态（成功 / ErrStopRetry / OnExhausted）后 refreshSnapshots
  └─ 仅当 enqueue 摘要失败时，在轮询侧立刻 refreshSnapshots
```

影响：

- **不变**：构建成功判定、构建记录落库、自动部署启动时机
- **会变晚**：该 tag 的快照详情补全与 `buildConfigID` 写入，大约晚「一次摘要任务」的耗时（主要是读镜像仓库）；摘要重试会放大延迟
- **收益**：刷新时通常已有 digest，tag+digest 匹配稳定，避免「刷了快照但配置关联不上」

### 不变的内容

- 镜像仓库不按配置拆分，所有配置共用一个应用仓库；语义化版本号仍按整个仓库递增
- 构建序号仍按应用递增
- Helm、Agones 应用不支持多配置，相关集合不改
- 自动构建触发策略空实现本次不改；后续实现时默认用默认配置

## 存量迁移与发布

| 迁移 | 内容 |
|---|---|
| `000035_build_sources_split`（已实现） | 每条存量配置生成一条 `build_sources`，配置补 `deleted: false`、名称写为 `default` 并删除移走的字段，调整索引 |
| `000036_build_config_assoc`（已实现） | 存量构建记录回填为默认配置 ID + 当时名称，并建三个普通索引；**不**在迁移里回填快照与部署数据 |

发布直接删旧字段。旧 Pod 窗口内失败可重试；用 `bkms-server check_build_sources [--fix]` 排查。回滚：新版本 `migrate down 1` 后再 helm 回滚。详见 `db/migrations/000035_build_sources_split.md`。
