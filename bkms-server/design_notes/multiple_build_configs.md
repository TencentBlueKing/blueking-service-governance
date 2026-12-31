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
| `GET/PUT .../build-source` | 查看来源；修改共享代码库，可同时批量修改指定配置的默认分支 |
| `GET/POST .../build-configs` | 列表（默认在前）、新建 |
| `GET/PUT/DELETE .../build-configs/:configID` | 查/改/删 |
| `POST .../clone`、`.../set-default` | 克隆、设默认 |

- 名称必填、≤32、未删除间不重名。
- `PUT /build-source` 必传 `codeRepo`，可附带 `branchUpdates: [{configID, defaultBranch}]`。配置 ID 必须属于当前应用且未删除、不可重复；未列出的配置保留原分支。分支是否存在由前端查询目标仓库确认。
- 保存前校验整批配置，逐份更新有变化的分支，最后切换共享来源并记录一次审计。跨集合写入非原子，失败时可能已有部分分支生效；刷新确认后重新提交，已生效的分支会跳过。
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
| 镜像制品 & 可部署镜像列表 | **不加字段、不建新表** | `image_snapshots`、`DetailSyncTask`、`buildpoll` 保持零侵入。查询制品列表与可部署镜像 Tag 下拉列表时，按应用查询 `build_records`（`status=success` 且 `imageDigest != ""`）反推镜像与配置映射，再在 `image_snapshots` 上分页过滤；支持按 `buildConfigID` 筛选（不提供未关联配置筛选）。不做存量快照全量回填。*（若未来单应用成功构建记录数显著增长导致反查变慢，可演进为独立的租户隔离关联表 `image_build_configs` 提前落库关联结果，仍保持 `image_snapshots` 零侵入，对外 API 零变更。）* |
| 源码构建部署状态（`build_auto_deploy_records`） | `buildConfigID` | 保存实际使用的配置 ID（含默认配置）。`latest-status` 按 ID 查询当前名称（含软删除配置），返回 `buildConfigID` 和 `buildConfigName`。未关联的历史记录不回填，两字段为空。 |
| 部署记录（`app_model_deploy_records`） | 不关联 | 部署历史仍通过镜像 `tag` 定位产物。直接部署的 `latest-status` 中构建配置 ID 和名称为空。 |


## 迁移与发布

| 迁移 | 内容 |
|---|---|
| `000035`（已实现） | 存量拆 `build_sources`，配置名 `default`，调索引 |
| `000037`（PR 1 实现） | `build_records` 建索引（`appID+buildConfigID+createdAt`、`appID+status+imageDigest+endedAt`），存量构建记录回填 `defaultConfigID`；镜像快照不需迁移/回填；部署记录不回填 |

发布直接删旧字段。旧 Pod 窗口内失败可重试；用 `bkms-server check_build_sources [--fix]` 排查。回滚：新版本 `migrate down 1` 后再 helm 回滚。详见 `db/migrations/000035_build_sources_split.md` 与 `db/migrations/000037_build_record_build_config.md`。
