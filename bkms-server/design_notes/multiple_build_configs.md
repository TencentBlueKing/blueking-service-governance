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
- 配置软删除；记录只存配置 ID，展示时按 ID 取名称（含已删）。

业务经 `pkg/build/image` 的 `GetAppBuildConfig` / `CreateAppBuildConfig` / `UpdateAppBuildConfig` / `DeleteAppBuildConfigs` 读写合成视图。整包更新 `PUT /apps/:appID/build-configs` 契约不变，只动默认配置。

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

## 调整二：记录关联配置

### 核心原则

- **只存 ID，不冗余名称快照**：`build_configs` 已软删除，所有关联记录只存 `buildConfigID`（`bson:"buildConfigID,omitempty"`），对外展示时按 ID 批量查 `build_configs`（含已删）取名称。
- **配置共用应用镜像仓库**：同一应用的不同配置共用仓库；镜像属于哪份配置由本应用成功构建记录按 `tag + imageDigest` 实时推导，同一镜像多条命中取最近完成（`endedAt` 最大）的一条，匹配不到视为未关联（展示 `--`）。
- **范围边界**：镜像仓库与构建序号仍按应用；Helm / Agones 不改；自动构建触发策略（当前空实现）不改；并发构建及删除/改名配置不拦截。

### 数据与接口设计

| 模块 | 存储字段 | 关联与查询策略 |
|---|---|---|
| 构建记录（`build_records`） | `buildConfigID` | 执行构建 / 推荐版本号 / 构建并部署接口增加可选 `buildConfigID`（缺省用默认配置）；构建记录列表支持按 `buildConfigID` 筛选；存量记录经迁移回填 `defaultConfigID`。 |
| 镜像制品 & 可部署镜像列表 | **不加字段、不建新表**（方案 B） | `image_snapshots`、`DetailSyncTask`、`buildpoll` 保持零侵入。查询制品列表与可部署镜像 Tag 下拉列表时，按应用查询 `build_records`（`status=success` 且 `imageDigest != ""`）反推镜像与配置映射，再在 `image_snapshots` 上分页过滤；支持按 `buildConfigID` 及 `unassociated=true`（未关联配置）筛选。不做存量快照全量回填。*（若未来单应用成功构建记录数显著增长导致反查变慢，可演进为独立的租户隔离关联表 `image_build_configs` 提前落库关联结果，仍保持 `image_snapshots` 零侵入，对外 API 零变更。）* |
| 部署记录（`app_model_deploy_records`）及源码构建部署状态（`build_auto_deploy_records`） | `buildConfigID` | 构建并部署时写入所选 `buildConfigID`（同步体现在部署页构建状态条）；选已有镜像部署时从上述镜像关联逻辑反查写入（无关联则留空）；部署历史支持按 `buildConfigID` 筛选；存量部署记录不回填。 |

### 分阶段 PR 拆分

- **PR 1（本变更，设计文档 + 构建记录）**：更新本设计文档；合并 `GetAppBuildConfig(ctx, db, appID, opts...)`（经 `WithConfigID` 指定配置）；`build_records` 写 `buildConfigID`；迁移 `000037` 回填存量并建索引；执行构建 / 构建并部署 / 推荐版本号 / 构建记录列表接入。
- **PR 2（镜像制品）**：基于方案 B 实现制品列表与可部署镜像 Tag 下拉列表的配置展示与筛选（含 `unassociated=true`）。
- **PR 3（部署记录）**：部署记录与源码构建部署状态条关联 `buildConfigID`、部署历史展示与筛选。

## 迁移与发布

| 迁移 | 内容 |
|---|---|
| `000035`（已实现） | 存量拆 `build_sources`，配置名 `default`，调索引 |
| `000037`（PR 1 实现） | `build_records` 建索引（`appID+buildConfigID+createdAt`、`appID+status+imageDigest+endedAt`），存量构建记录回填 `defaultConfigID`；镜像快照不需迁移/回填；部署记录不回填 |

发布直接删旧字段。旧 Pod 窗口内失败可重试；用 `bkms-server check_build_sources [--fix]` 排查。回滚：新版本 `migrate down 1` 后再 helm 回滚。详见 `db/migrations/000035_build_sources_split.md` 与 `db/migrations/000037_build_record_build_config.md`。
