# BKMSApp 运行时模型迁移：M8 执行与 M9 分阶段收口计划

状态：M0–M7 已合并主干，M8 迁移工具 `bkms-server app_runtime_migrate`（`scan` / `backup` / `backfill` / `verify` / `restore`）及配套单测已完成。本文规划接下来的 4 个执行阶段，供后续会话直接承接推进。

## 背景与拆分原则

原总体方案的阶段 6（M9）计划在 M8 回填后直接删除所有旧路由、旧字段与兼容层。结合当前发布现状，需将 M9 拆分为 **M9a / M9b / M9c** 三个子阶段：

1. **Web UI 可率先清理（M9a）**：UI 随服务发布即时生效；一旦存量数据完成回填且服务端不再新增旧类型数据，UI 即可假定所有托管应用均为 `type=bkmsApp`，无需保留 `trpc`/`taf` 应用类型兼容分支。
2. **服务端旧路由需采取「软过渡」而非直接删除（M9b）**：旧版本 `bkms-cli` 仍分散在用户本地，短期内不能直接下线旧 HTTP 路由；同时也不希望依赖“定期重复跑数据迁移”兜底，因此通过**旧路由内部软过渡到 `bkmsApp` 新模型**的方式，既保障旧版 CLI 在过渡期内尽量可用，又从源头保证数据库不再新增任何 `type=trpc/taf` 脏数据。
3. **旧 CLI 退场后再彻底删除（M9c）**：待观测确认旧路由流量在一个完整发布周期内归零、旧版 CLI 完成淘汰后，再执行破坏性删除（旧路由、`BRIDGE-ONLY`、旧 Go 字段、数据库 `$unset`、一次性迁移工具与 CLI 兼容层）。

---

## 阶段一（M8 执行与验收）：存量数据回填

**目标**：完成各环境存量 `trpc` / `taf` 数据向 `bkmsApp` 的安全回填，验收通过后将线上活跃数据收敛为纯 `bkmsApp`。

> 迁移工具位置：`cmd/migration/app_runtime_migrate.go`、`pkg/workload/appmodelcore/runtimemigrate/`。  
> 若计划在生产回填前先堵住旧 CLI 继续写入 `type=trpc/taf`，可先上线**阶段三 §1（软过渡适配）**，再执行生产全量回填，避免回填窗口期内新产生旧类型记录。

### 任务清单

1. **前置盘点与冲突清零**
   * 在只读副本或预发环境执行：
     ```bash
     ./build/bkms-server app_runtime_migrate scan --srvCfg <cfg> --taf-language cpp --details
     ```
   * 逐项处理阻塞性冲突：
     * tRPC 双源语言冲突（`Application.trpcSpec.language` vs `AppModel.workload.trpcConfig.language`）；
     * 目录外语言（复核 M2 兼容目录中的语言清单）；
     * 框架 `app_config_file_defs` 缺失 / 多条 / 挂载路径为空（按需配合 `repair_trpc_taf_framework_defs` 修复后人工复核）；
     * 残留 `fileContent` 但 `app_config_files` 缺少规范默认文件。
2. **恢复闭环演练**
   * 在测试/预发环境完整跑通 `backup → backfill --execute → verify → restore --execute`，确认回滚不覆盖迁移后的用户编辑。
3. **生产分批回填与核对**
   * 导出脱敏备份清单（`0600` 权限，不含配置正文、环境变量值与凭据）：
     ```bash
     ./build/bkms-server app_runtime_migrate backup --srvCfg <cfg> --taf-language cpp --output m8-backup.json
     ```
   * 先 dry-run，再按 `--workspace-id` / `--limit` 灰度 `--execute`，最后全量执行：
     ```bash
     ./build/bkms-server app_runtime_migrate backfill --srvCfg <cfg> --backup-file m8-backup.json --execute --batch-size 50
     ```
   * 执行全量与清单逐条核对：
     ```bash
     ./build/bkms-server app_runtime_migrate verify --srvCfg <cfg> --backup-file m8-backup.json
     ```
4. **退出条件**
   * [ ] `verify` 退出码为 0：零残留 `type=trpc/taf`、零目录外 `language`、零阻塞 `Inspect` 问题、每个 AppModel 应用仅有 1 条框架 def 且 `Join(MountDir, Name)` 一致。
   * [ ] 抽检历史部署记录、资源快照、配置文件版本回放正常。
   * [ ] 复核 M2 为存量兼容补入目录的语言，确认移出目录或经产品确认转为正式支持。

---

## 阶段二（M9a）：UI 率先清理旧类型兼容

**前提**：全量存量数据已回填为 `bkmsApp`，且服务端已保证不再写入新的 `type=trpc/taf` 应用（建议配合阶段三 §1 软过渡落地）。

**目标**：`bkms-ui` 彻底假定平台托管应用均为 `type=bkmsApp`，只按 `runtime.framework` 与 `runtimeMods` 区分能力与展示，删除旧 `trpc`/`taf` 应用类型兼容分支。

### 任务清单

1. **移除旧 Spec 更新路由分支**
   * `bkms-ui/src/composables/use-spec-field.ts`：删除 `appType === APP_TYPES.TRPC` / `APP_TYPES.TAF` 调用 `updateAppTrpcSpec` / `updateAppTafSpec` 的逻辑，统一调用 `AppService.updateAppStartupConfig`。
2. **收敛应用类型枚举与展示辅助函数**
   * `bkms-ui/src/common/app-types.ts`、`bkms-ui/src/composables/app-type.ts`：
     * `APP_TYPES` 从 5 值收敛为 3 值（`bkmsApp` / `helm` / `agones`），删除 `APP_TYPES.TRPC`、`APP_TYPES.TAF`；
     * `APP_MODEL_APP_TYPES` 简化为 `[APP_TYPES.BKMS_APP]`；
     * 清理 `getAppDisplayKind` 等处针对 `type === 'trpc' | 'taf'` 的分支。
3. **清理残留的 `appType` 框架硬编码**
   * `bkms-ui/src/pages/application/template/helm-chart/helm-file-list.vue`：将 `appDetailStore.appType === 'taf'` 改为读取 `runtime?.framework` 或 `getFrameworkFileFormat`。
   * `bkms-ui/src/pages/application/create.vue`、`bkms-ui/src/pages/application/components/type-icon.vue` 等处改用 `APP_FRAMEWORKS` 替代 `APP_TYPES.TRPC/TAF`。
   * `bkms-ui/src/pages/env/cluster-components/cluster-components.vue`：待阶段三清理完集群组件 YAML 旧登记值后，移除 `hiddenAppTypes = new Set(['trpc', 'taf'])`。
4. **前端路由与目录整理（按需）**
   * `bkms-ui/src/modules/router.ts` 中的 `/create/trpc`、`/create/taf` 重定向按外部书签兼容需求决定保留或下线。
   * 逐步重命名/整理语义过时的旧目录（如 `pages/application/detail/base-info/trpc/`、`pages/application/template/trpc/`、`taf/`）。
5. **验收**
   * `pnpm lint`、typecheck 通过；tRPC / TAF / blank / Helm / Agones 创建、详情、配置编辑、部署、构建部署全流程联调通过。

---

## 阶段三（M9b）：服务端软过渡治理与无破坏性收口（旧 CLI 兼容期）✅ 已完成

**目标**：在不删除旧 HTTP 路由、尽可能保持旧版 `bkms-cli` 能力可用的前提下，**从源头杜绝新增 `type=trpc/taf` 数据**、建立旧路由流量观测以推进 CLI 升级，并清理后端内部遗留债。

> **核心策略：软过渡，不做定期重复迁移。** 旧路由继续响应请求，但内部读写全部走 `bkmsApp` 新模型。
>
> **旧 CLI（pre-#327）核查结论**：旧版 `bkms-cli` 的 `CreateApp` 解码 `AppMinimal` 不对 `type` 做 switch，可兼容 `type="bkmsApp"`；而 `CreateDeploy` / `EditStartCommandHandler` 按 `app.Type` 分派，遇到 `bkmsApp` 会返回 `unknown app type: bkmsApp`，需引导升级 `bkms-cli`。直接调用旧 HTTP 路由的流水线、脚本或第三方系统可平滑享受全部软过渡。

### 1. 旧路由软过渡适配（逐路由盘点）

| 旧路由 | 所在位置 | 当前行为 | 软过渡改造方案 |
| --- | --- | --- | --- |
| `POST /workspaces/:workspaceID/apps`（`type=trpc/taf`） | `pkg/core/app/handler/app.go` | 仍创建旧 `type=trpc/taf` 文档与旧 `TrpcConfig`/`TafConfig` | 改为内部将 `type=trpc/taf` 翻译为 `bkmsApp` 参数（`framework=trpc/taf`、`language` 取 `trpcSpec.language` 或 TAF 默认 `cpp`、`frameworkConfig={}`、`frameworkConfigVersion=1`），复用 `lifecycle.Create` 落库；确保库内**不再产生任何新旧类型记录**。同时核查响应体字段对旧版 `bkms-cli` 的兼容性。 |
| `PUT /apps/:appID/trpc-spec`、`PUT /apps/:appID/taf-spec` | `pkg/core/app/handler/app_trpc.go`、`app_taf.go` | **目前直接拒绝 `type=bkmsApp`（返回 400）** | 取消对 `bkmsApp` 的硬拒绝：按 `mods.Of(app).Stack.Framework` 校验框架匹配（`trpc` / `taf`），将请求中的启动字段（`command` / `args` / `shCommand`）及合法变更转发到 `lifecycle.UpdateStartupConfig`（拒绝变更 `language`、不回写旧 `TrpcConfig`/`TafConfig`）；若请求携带了框架文件挂载变更，按现行 `app_config_file_defs` 规则兼容处理或返回明确提示。 |
| `/apps/:appID/envs/:envName/trpc-deploys*`、`/taf-deploys*` | `pkg/deploy/handler/trpc_deploy.go`、`taf_deploy.go` | 已直接委托给 `listAppModelDeployRecords` / `preCheckDeploy` / `createAppModelDeploy` / `deleteAppModelDeploy` | **已天然兼容 `bkmsApp`**；补充单测确认对回填后的 `bkmsApp` 均正常工作，并加上框架校验与废弃观测。 |
| `/apps/:appID/envs/:envName/trpc-build-deploys`、`/taf-build-deploys` | `pkg/build/autodeploy/handler/build_auto_deploy.go` | 已委托给 `createAppModelBuildDeploy(c, FrameworkTRPC/TAF)` | **已天然兼容 `bkmsApp`**；补充单测与废弃观测。 |

> **实施前核查项**：检查旧版本 `bkms-cli`（升级 #327 之前的发布版本）在 `GET /apps/:appID`、`GET /workspaces/:workspaceID/apps` 收到 `type: "bkmsApp"` 时的实际行为（列表展示、deploy、appspec edit、create），确认旧 CLI 哪些子命令能平滑工作、哪些必须提示升级，形成用户升级指引。

### 2. 旧路由观测与退场推进
* 为上述 4 组旧路由统一写入 `Deprecation: true` 响应头，并将废弃观测收口到 `apitracking`（通过 `ginutils.MarkDeprecatedRoute` / `MarkDeprecatedRouteVariant` 在 `event=api_call` 访问日志中附加 `deprecated=true` 及可选 `deprecated_variant`）。
* 基于 `apitracking` 的 APM 离线统计定期盘点仍有调用的流水线与用户，推动升级到新版 `bkms-cli`。

### 3. 服务端无破坏性内部收口
* **清理集群组件旧登记值**：移除 `pkg/core/env/clusteraddon/assets/addons/*.yaml`（5 个内置 addon）中的 `trpc` / `taf` 旧登记值，仅保留 `bkmsApp`，并同步刷新库内内置组件定义。
* **消化 M3/M4.5 遗留项**（见 `bkms_app_runtime_model_milestones.md` 遗留项表）：
  * **L-3**：`devMode` 渲染层彻底改读能力 `props` 路径，不再依赖 `AppSpec` 持久化路径。
  * **L-9**：核对并收口 BSCP workload 类型渲染与展示逻辑。
* **测试夹具去旧化**：将 `pkg/common/testutil/dbfactory/appmodel_app.go` 及各业务包单测（除旧路由软过渡专属回归测试外）逐步改为构造 `bkmsApp`，减小阶段四改动面。

### 4. 验收
* 旧路由对已回填 `bkmsApp` 的创建/编辑/部署/构建部署均有单测或 Bruno 回归覆盖；
* 确认通过旧 `POST /apps` 创建后，数据库中落库为 `type=bkmsApp` 且 `verify` 依然通过；
* `make lint && make test` 全量通过。

---

## 阶段四（M9c）：旧 CLI 退场后的彻底下线与数据库字段清理

**前置门槛（全部满足方可启动）**：
* [ ] 阶段三观测指标显示全部旧路由调用量在一个完整发布周期内**归零**；
* [ ] 旧版本 `bkms-cli` 已正式淘汰；
* [ ] 线上零 `type=trpc/taf` 活跃记录，且确认不再需要 M8 回滚。

### 任务清单

1. **删除服务端旧路由与 Handler**
   * `pkg/core/app/`：删除 `PUT /apps/:appID/trpc-spec`、`PUT /apps/:appID/taf-spec`、`app_trpc.go` / `app_taf.go`；`POST /workspaces/:workspaceID/apps` 移除 `trpc`/`taf` 分支。
   * `pkg/deploy/`：删除 `/trpc-deploys*`、`/taf-deploys*` 路由及 `trpc_deploy.go` / `taf_deploy.go`。
   * `pkg/build/autodeploy/`：删除 `/trpc-build-deploys`、`/taf-build-deploys`。
2. **删除 `BRIDGE-ONLY` 兼容代码与旧常量**
   * 全局检索并删除所有 `BRIDGE-ONLY` 标记代码（`pkg/core/appruntime/{errors,stack,catalog,capability,listquery,types}.go`、`pkg/core/appruntime/runtimemod/mod.go`、`pkg/core/app/app.go`）。
   * 删除 `AppTypeTRPC`、`AppTypeTAF` 常量、双源归一化逻辑与列表查询的旧类型展开。
3. **删除 Go 模型旧字段并清理数据库历史字段**
   * 代码删除：`Application.TrpcSpec`、`Workload.Type`、`Workload.TrpcConfig`、`Workload.TafConfig`（删除前确认 `pkg/core/render/migrate/draft.go` 等历史 `fileContent` 迁移代码已无使用方）。
   * 数据库清理：编写分批、可审计的一次性清理命令/脚本，对 `applications` 执行 `$unset: { trpcSpec: "" }`，对 `app_models` 执行 `$unset: { "workload.type": "", "workload.trpcConfig": "", "workload.tafConfig": "" }`。
4. **下线一次性迁移工具并刷新契约与测试**
   * 删除 `cmd/migration/app_runtime_migrate.go` 与 `pkg/workload/appmodelcore/runtimemigrate/`。
   * 重新生成 Swagger（`make apidocs`）与前端生成类型（`bkms-ui`: `pnpm gen:api:v1`）。
   * 清理 Bruno 用例中对旧路由的引用，确保全部走 `bkmsApp` 新契约。
5. **清理 `bkms-cli` 旧类型兼容分支**
   * 清理 `bkms-cli/pkg/utils/apptype`、`pkg/client/client.go`、`pkg/handler/appspec/edit.go` 等处的旧 `type=trpc/taf` 双路分支与旧接口方法，并同步更新 `.agents/prompts/` 文档。
6. **最终门禁验收**
   * `bkms-server`（`make lint && make test` + 全量 Bruno）、`bkms-ui`（`pnpm lint` + typecheck + 联调）、`bkms-cli`（单测 + E2E）全部通过；tRPC / TAF / blank / Helm / Agones 五类核心路径回归通过。

---

## 阶段总览与建议执行顺序

| 顺序 | 阶段 | 核心产出 | 关键说明 |
| --- | --- | --- | --- |
| 1 | **M9b-§1（可前置）** | 旧路由软过渡适配 + 观测埋点 | **建议在生产 M8 回填前先上线**，确保回填期间旧 CLI 既不断服也不再产生旧类型记录 |
| 2 | **M8 执行** | 生产 `scan` / `backup` / `backfill` / `verify` 闭环 | 活跃数据全部收敛为 `bkmsApp` |
| 3 | **M9a（UI 清理）** | `bkms-ui` 删除 `trpc`/`taf` AppType 兼容 | M8 验收通过后可立即开展 |
| 4 | **M9b-§3（内部收口）** | 清理 Addon YAML 旧登记值 + L-3/L-9 + 测试夹具去旧化 | 与 M9a 并行或紧随其后，无外部破坏性 |
| 5 | **M9c（彻底下线）** | 删旧路由 / `BRIDGE-ONLY` / 旧字段 / `$unset` / 迁移工具 / CLI 兼容 | 严格等待旧路由流量归零、旧 CLI 淘汰后执行 |
