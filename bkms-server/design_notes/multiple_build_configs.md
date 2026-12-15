# 应用支持多个构建配置：数据结构变更

## 背景

原来一个应用只能有一份构建配置（`build_configs` 以 `appID` 唯一）。现在要支持多份。

多份配置之间，有些内容必须一致（同一个应用只有一个代码库），有些内容各自独立（分支、构建方式等）。原结构把两类字段混在一份配置里，直接放开唯一索引会让代码库在多份配置上各存一份，修改时容易不一致。

## 调整一：拆出应用级的构建来源（已实现）

把应用级字段从 `build_configs` 移到新集合 `build_sources`，每个应用一条；`build_configs` 只保留配置自己的字段，一个应用可以有多条。

| 字段 | 调整前 | 调整后 |
|---|---|---|
| 来源类型 `sourceType` | `build_configs` | `build_sources` |
| 代码库 `codeRepo.type / repoAlias / repoURL` | `build_configs` | `build_sources.codeRepo` |
| 流水线 `pipeline.pipelineID` | `build_configs` | `build_sources.pipelineID` |
| 默认配置 | 无（只有一份） | `build_sources.defaultConfigID` |
| 分支、构建目录、Dockerfile、构建参数、构建方式、平台构建配置等 `codeRepo` 其余字段 | `build_configs` | 不变 |
| 流水线参数 `pipeline.params` | `build_configs` | 不变 |
| `tagConfig`、`image` | `build_configs` | 不变 |
| 流水线类型 `pipelineType` | `build_configs` | 删除，由来源推导（代码仓库来源为 `dockerfile`，流水线来源为流水线 ID） |
| 名称 `name`、删除标记 `deleted`、创建人 `creator`、更新人 `updater` | 无 | `build_configs` 新增 |

索引：`build_configs` 的 `appID` 唯一索引改为 `appID + name` 部分唯一索引（只约束 `deleted: false`，即未删除的配置之间名称不重复，删除后可以再建同名配置）加 `appID` 普通索引；`build_sources` 以 `appID` 唯一。

为什么这样拆：

- **代码库、流水线只存一份**：修改代码库或流水线对应用的全部配置生效，不需要同步多份。流水线来源每个应用只有一条流水线、一份配置；流水线参数仍留在配置上，与代码仓库来源下的构建选项对称：来源记录从哪里构建，配置记录怎么构建。
- **默认配置记在来源上**，而不是在配置上加 `isDefault`：一个应用天然只有一份默认配置，切换默认只改一条文档。默认配置不能删除，要删除先把其他配置设为默认，因此应用始终至少有一份配置。
- **创建应用时同时创建来源和一份名为 `default` 的默认配置**。名称不随默认配置的切换变化，是否为默认以 `defaultConfigID` 为准。来源上缺少默认配置属于异常数据，需要配置内容的流程（发起构建、部署时取镜像信息等）报"构建配置不存在"，不自动补建。
- **单独成表**，而不是放进 `apps`：应用包被构建包依赖，构建来源放进应用会让依赖方向反过来。
- **配置只做软删除**：构建、制品、部署记录只存配置 ID，名称只存在配置上；展示时一次查出应用的全部配置（含已删除的）按 ID 取名称。这样改名后所有记录显示新名称，配置删除后记录仍能显示名称，不需要在记录里冗余名称再做同步。删除整个应用时仍物理删除。

对代码的影响：业务代码不直接读写这两个集合，统一通过 `pkg/build/image` 的 `GetAppBuildConfig` / `CreateAppBuildConfig` / `UpdateAppBuildConfig` / `DeleteAppBuildConfigs`，拿到的是来源（`BuildSource`）与一份配置（`BuildConfig`）合成的 `AppBuildConfig`。整包更新接口 `PUT /apps/:appID/build-configs` 的请求与返回结构不变，只读写默认配置。

## 调整三：构建来源与构建配置管理接口（已实现）

| 接口 | 说明 |
|---|---|
| `GET / PUT /apps/:appID/build-source` | 查看构建来源；修改代码库，对全部配置生效 |
| `GET / POST /apps/:appID/build-configs` | 列出配置（默认配置排第一，其余按创建时间）、新建配置 |
| `GET / PUT / DELETE /apps/:appID/build-configs/:configID` | 查看、修改、删除配置 |
| `POST /apps/:appID/build-configs/:configID/clone` | 以新名称复制配置 |
| `POST /apps/:appID/build-configs/:configID/set-default` | 设为默认配置 |

规则：

- 名称必填，最长 32 个字符，未删除的配置间不重名。
- 写接口只支持代码仓库来源。流水线来源与 Helm、Agones 应用只有一份配置，写接口返回 400，读接口照常可用，修改仍走整包更新 `PUT /build-configs`：它一次保存来源与默认配置，流水线与流水线参数需要一起修改，正好适用。
- 切换来源类型也走整包更新 `PUT /build-configs`：原有配置全部软删除，以请求内容新建一份名为 `default` 的默认配置。旧的构建、制品、部署记录仍关联已删除的旧配置。
- 配置的修改、删除不受正在进行的构建限制：构建发起时已读取配置内容并提交给流水线，之后的改动不影响该次构建。

## 调整二：构建、制品、部署记录所属配置（待实现）

有了多份配置后，用户需要知道每次构建、每个镜像、每次部署来自哪份配置。

| 集合 | 新增字段 | 含义 |
|---|---|---|
| `build_records` | `buildConfigID` | 构建时所用的配置 |
| `image_snapshots` | `buildConfigID` | 镜像来自哪份配置，可由构建记录推导 |
| `app_model_deploy_records` | `buildConfigID` | 部署所用镜像来自哪份配置 |

三类记录都只存 ID，名称在展示时从配置取（见调整一的软删除）。

镜像快照的配置来源：用"Tag + 摘要"匹配本应用成功的构建记录得出，只在补全镜像详情时与摘要一起写入。为了让补全详情时构建记录已有摘要，构建成功后改为先回写摘要、再刷新镜像快照（原来两者并行）。

不变的内容：

- 镜像仓库不按配置拆分，所有配置共用一个应用仓库；语义化版本号仍按整个仓库递增。
- 构建序号仍按应用递增。
- Helm、Agones 应用不支持多配置，相关集合不改。

## 存量迁移与发布

| 迁移 | 内容 |
|---|---|
| `000035_build_sources_split`（已实现） | 每条存量配置生成一条 `build_sources`，配置补 `deleted: false`、名称写为 `default` 并删除移走的字段，调整索引 |
| `000036`（待实现） | 存量构建记录回填为默认配置；存量镜像快照由 Go 子命令回填；存量部署记录不回填，因为无法区分平台构建与手动推送的镜像 |

发布时迁移直接删除旧字段，不做新旧双写。迁移完成到旧 Pod 全部下线之间发起的构建与部署会失败，重试即可，已确认可以接受。

这期间旧 Pod 写入的数据由 `bkms-server check_build_sources` 排查，加 `--fix` 修复，详见 `cmd/migration/check_build_sources.go`。

回滚要先用新版本执行 `migrate down 1` 恢复数据，再 helm 回滚；直接回滚旧版本时，它的迁移任务不认识新的数据库版本，会起不来。迁移步骤与回滚限制见 `db/migrations/000035_build_sources_split.md`。
