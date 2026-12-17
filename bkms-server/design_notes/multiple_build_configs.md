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

## 调整二：记录关联配置（待实现）

| 集合 | 字段 |
|---|---|
| `build_records` / `image_snapshots` / `app_model_deploy_records` | `buildConfigID` |

只存 ID；名称展示时从配置取。镜像快照在补全详情时用「Tag+摘要」匹配成功构建写入；构建成功后先回写摘要再刷新快照。镜像仓库与构建序号仍按应用；Helm/Agones 不改。

## 迁移与发布

| 迁移 | 内容 |
|---|---|
| `000035`（已实现） | 存量拆 `build_sources`，配置名 `default`，调索引 |
| `000036`（待实现） | 构建记录回填默认；镜像快照 Go 子命令回填；部署不回填 |

发布直接删旧字段。旧 Pod 窗口内失败可重试；用 `bkms-server check_build_sources [--fix]` 排查。回滚：新版本 `migrate down 1` 后再 helm 回滚。详见 `db/migrations/000035_build_sources_split.md`。
