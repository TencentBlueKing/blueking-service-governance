# BKMSApp 运行时模型：里程碑

以 [总体方案](./bkms_app_runtime_model.md) 为指导原则，按"一个里程碑一个 PR"拆分。各项设计细节、兼容约束与验证门禁以总体方案为准，本文只列每个 PR 的范围、行为变化与退出条件。

相关文档：[阶段 0 冻结决策](./bkms_app_runtime_model_phase0.md)、[能力集合方案](./bkms_app_runtime_model_phase1.md)。

## 拆分规则

- 一个里程碑只提一个 PR。
- PR 内先新增、后切换；纯目录移动单独成里程碑，不与逻辑改动混合。
- 每个里程碑结束时系统可独立上线；兼容窗口规则见总体方案 §5.3、§6.2。

## 总览

| 里程碑 | 目标 | 总体方案阶段 | 原规划步骤 | 状态 |
| --- | --- | --- | --- | --- |
| M0 | 新模型字段、框架目录、兼容读取、扫描工具 | 0、1 | — | ✅ #225 |
| M1 | 能力集合新路径（只新增，不接入） | 2 | 1 | ✅ |
| M2 | 能力执行端切换到能力集合 | 2、3D | 1 | ✅ #302 |
| M3 | 能力 pkg 划分（纯移动） | — | 1 | ✅ #307 |
| M4 | 运行链路识别 bkmsApp：渲染分派、部署预检、集群依赖等 | 3A、3C、3E | 2 | ✅ #309 |
| M4.5 | 框架协议实现拆到 `appmodelcore/framework/*`，能力包移到 `core/appruntime/capability`（纯移动） | 3A、3D | 2 | ✅ #311 |
| M5 + M6 | 新 API 上线（只写新字段），blank 后端闭环；旧 API 不变 | 3B、3F、4（服务端） | 2 | 🚧 |
| M7 | 前端接入，切换响应 type | 4（客户端） | 3 | ⬜ |
| M8 | 存量回填，切换主读写 | 5 | 4 | ⬜ |
| M9 | 下线旧接口，删除旧模型与兼容代码 | 6 | 5 | ⬜ |

CLI 的双识别与升级由用户跟进，需在 M7 切换 type 前发布：识别 `type=bkmsApp` 及 `framework` / `language`，部署、构建部署改用 `bkmsapp-deploys` / `build-deploys`。与前端接入同期安排。

---

## M1 能力集合新路径

**范围：** `runtimemod` 基础包（Spec 与查表工厂）、8 个能力声明、`Set` 与 `Of(app)`、`Public` / `Matrix`、`CapabilityStack`；taf / blank 完整 golden、`Set` 字段反射对齐。

**行为变化：** 无。生产代码不调用新路径。

**退出条件：** 测试覆盖能力目录全部合法组合；`make lint`、`make test` 通过。

---

## M2 能力执行端切换

状态：已合并，PR #302。实现说明见 [阶段 2 实现](./bkms_app_runtime_model_phase2.md)。

**范围：** 8 个能力的消费点改读 `mods.Of(app)`，删除对应的类型分支。

| 能力 | 切换要点 |
| --- | --- |
| devMode | 脚本集与路径只来自 props；删除"非 TAF 即 tRPC"兜底 |
| platformBuild | 可用性与 Dockerfile 语言来自 props |
| adminCommand | 协议与配置键布局来自 props。|
| apmServiceName | 解析器来自 props |
| polarisServiceCheck | 判断依据由 `Workload.Type` 改为 Application |
| polarisFrameworkPatch | 渲染 patch 链按能力判断；trpc 专用 |
| bscpWorkloadMeta | 是否自动填充按能力判断；工作负载类型取实际渲染结果，不再写死 GameDeployment |
| frameworkFile | 内容校验按 props.format 选择解析器；Helm 仍按 YAML |

**行为变化：**

- TAF 且 `Workload.Type` 为空：由 tRPC 脚本改为 TAF 脚本（修复）。
- TAF 框架文件不再被 YAML 校验误拦（修复）。
- blank 开启 devMode 返回能力错误。
- platformBuild 不支持时返回统一能力错误。
- `Workload.Type` 为空的 tRPC 应用开始收到 Polaris 校验警告。
- Helm 应用不能再通过 API 创建 plain 文件（UI 本就不暴露）。plain 与一键构建部署按基座处理，改判 `IsAppModelType`，不走能力集合。

**上线前：** 只读副本执行 `scan_app_runtime_model`，确认受影响记录数与未知 language。存量若有目录外语言，先补入目录（只做存量兼容，不开放创建），再上线。

> ⚠️ **注意：** 为存量补入目录的语言属于临时兼容项，必须在代码中以 BRIDGE-ONLY 标注，并登记到 M8 的迁移后检查项。若不清理，这些语言会长期留在目录与能力矩阵中，被误当作产品支持的语言。

**退出条件：** 能力判断场景下不再读取 `AppType` / `Workload.Type` / `TrpcSpec.Language`；每个 supported 组合有执行器覆盖测试。

---

## M3 能力 pkg 划分

状态：已合并，PR #307。方案见 [M3 能力包划分](./bkms_app_runtime_model_phase2_pkg.md)。

**范围：** 能力声明移到 `pkg/core/appruntime/capability/<能力>/`（一个能力一个包，北极星两个能力合并为 `polaris`），并去掉标识符中重复的能力前缀；组装 `Set` / `Of` 保留在 `runtimemod/mods`；顺带处理遗留项 L-2、L-4、L-7；其余执行代码不动；`pkg/workload/appmodelcore/framework/*` 随 M4。

**行为变化：** 无，只移动代码，不改逻辑。

**退出条件：** `mods` 下只剩组装与测试；能力包不依赖 `runtimemod/mods`；遗留项已登记；`make lint`、`make test` 通过。

---

## M4 运行链路识别 bkmsApp

状态：已合并，PR #309。方案见 [M4 运行链路识别 bkmsApp](./bkms_app_runtime_model_phase3_runtime.md)。

**目标：** 部署、渲染等运行链路改为按管理方式（`IsAppModelType`）或 framework 判断，不再比较 `type == "trpc"` 这类字面值。只改判断逻辑，不改数据。

**为什么需要：** 今天应用 type 只有 trpc / taf，字面值比较都能命中；blank 只能是 `bkmsApp`，M7 后所有应用也都是 `bkmsApp`，这些比较会全部落空。

| 事项 | 现状 | 改为 |
| --- | --- | --- |
| 渲染插件选择 | 按 `Workload.Type` 选插件，空值默认 trpc（`workload/builder.go`、`plugin/plugin.go`） | 按 `mods.Of(app).Stack.Framework` 选；blank 对应 standard 插件（M4.5 起不走插件）；去掉空值兜底 |
| 部署预检（泳道） | 只认 trpc / taf，bkmsApp 落入 default 报错（`deploy/pre_checker.go`） | 按 `IsAppModelType` |
| 旧类型专属接口的类型校验 | 严格比较 expectedAppType（部署预检、部署状态、一键构建部署、trpc-spec / taf-spec） | 按 framework 核对 |
| 容器名内置变量 | 只给 trpc / taf 注入（`envvars/listers.go`） | 按 `IsAppModelType` |
| 集群 addon 必装检查 | 用 `app.Type` 匹配 YAML 里的 trpc / taf（`clusteraddon/query.go`） | AppModel 类应用按 framework 匹配；YAML、库内记录、前端不变。按管理方式表达移到 M5 + M6 |
| 框架文件名称、目录能否修改 | 比较 `"trpc"`、`"taf"`（`appcfg/config_kind_policy.go`） | 按 framework |
| 组件引用查询、监控指标类型归一 | — | 经核实已兼容 bkmsApp，不改 |

框架配置文件的挂载信息已由 #274 收敛到 def（含迁移 000021），M4 不再处理。

**行为变化：** 无。上线前扫描测试、正式环境，存量渲染插件全部不变。

**退出条件：** trpc / taf 新旧渲染清单逐项一致（含 `trpc-init`、`/taf-config-template` 等资源名）；不再有对 trpc / taf 字面值的运行时判断；Helm / Agones 无回归。

---

## M4.5 框架协议实现拆分

状态：已合并，PR #311。方案见 [M4.5 框架协议实现拆分](./bkms_app_runtime_model_phase3_framework.md)。

**范围：** `appmodelcore/{trpc,taf}` 拆到 `appmodelcore/framework/{trpc,taf}`；`pkg/capability` 移到 `core/appruntime/capability`，`pkg` 下不新增顶级目录；APM 与北极星服务名的 tRPC / TAF 配置解析移入 `framework/*/*conf`。处理遗留项 L-5（协议实现）、L-6、L-8、L-11。除 standard 插件外只移动，不改逻辑。

**行为变化：** blank 不再走 standard 插件，改为跳过插件步骤，渲染结果不变；standard 插件与 `WorkloadTypeStandard` 删除。其余零逻辑 diff。

**退出条件：** `appmodelcore/{trpc,taf}` 已移除；`make lint`、`make test` 通过。

---

## M5 + M6 新 API 与 blank 闭环

状态：已合并（PR #320）。方案见 [新 API 与 blank 闭环](./bkms_app_runtime_model_phase4_api.md)。

**范围：** 新增 bkmsApp 创建、修改、能力查询、部署与一键构建部署接口，新应用只写新字段；详情返回 `frameworkConfig`；集群组件定义追加 `bkmsApp`（trpc / taf 待废弃）；旧 spec 更新接口拒绝 bkmsApp 应用；用新接口跑通 tRPC、TAF、blank 的完整链路。

**不做（相对原规划）：** 旧 API 改薄适配层、新旧字段双写、跨集合事务、旧路由埋点、合并管理命令接口。原因见方案 §6。

**行为变化：** 只新增接口；旧接口仅对 `type=bkmsApp` 的应用拒绝 spec 更新，其余不变。

**退出条件：** 新接口创建的三种应用完整走通部署链路；旧 Bruno 用例通过；`make lint`、`make test` 通过。

---

## M7 前端接入

状态：已合并（UI PR #335、CLI PR #327）。

**范围：** UI 改读能力集合与能力目录，配置、部署、构建部署改用新 API，`type` 三值识别；集群组件页改为只按 `bkmsApp` 分组（不再展示 trpc / taf 旧值）；门槛满足后服务端输出 `type=bkmsApp` 并开放 blank 创建。

**门槛：** CLI 新版本已发布。

**退出条件：** UI 不再硬编码技术栈能力；三种框架产品流程联调通过。

---

## M8 存量回填

状态：迁移工具已实现（`bkms-server app_runtime_migrate`，含 `scan` / `backup` / `backfill` / `verify` / `restore` 五个子命令及单元测试，原 `scan_app_runtime_model` 已移除），待按计划执行生产回填。详细执行与后续收口计划见 [M8 执行与 M9 分阶段收口计划](./bkms_app_runtime_model_phase5_6_followup.md)。

**范围：** 按总体方案 §6 执行回填与主读写切换，交付模块化 Go CLI 子命令 `app_runtime_migrate`：

| 子命令 | 作用 |
| --- | --- |
| `scan` | 只读统计与冲突盘点，输出脱敏汇总与样本 |
| `backup` | 导出脱敏记录级备份与迁移清单 |
| `backfill` | 幂等、默认 dry-run、按原值条件更新，支持分批/限流/断点续跑 |
| `verify` | 核对目标数与完成数、目录语言与框架 def 挂载路径一致性 |
| `restore` | 按备份清单条件回滚，仅恢复迁移字段，不覆盖迁移后的用户编辑 |

**框架 def 核对（总体方案 §3.4）：** 挂载信息已由 #274 与迁移 000021 收敛到 def，无需重复回填。这里只核对迁移报告：多条框架 def 的应用、fileName/filePath 为空的应用，按需执行 `repair_trpc_taf_framework_defs` 后人工处理。

**行为变化：** 新字段成为主读写来源；旧字段继续保留至 M9c 清理。

**迁移后检查：**

- [ ] 复核 M2 为存量兼容补入目录的语言：确认对应应用已迁移或已处理，再决定从目录移除，或经产品确认后转为正式支持。
- [ ] `verify` 结果中无目录外 language。
- [ ] 每个 AppModel 应用只有一条框架 def，且 `Join(MountDir, Name)` 与回填前的挂载路径一致。

**退出条件：** 冲突为零；历史部署与文件版本回放正确；恢复演练通过；迁移后检查项全部完成。

---

## M9 下线与清理（拆分为 M9a / M9b / M9c）

考虑到旧版本 `bkms-cli` 仍有用户在使用、短期无法直接下线旧 HTTP 路由，而 Web UI 随发布即时生效，M9 拆分为三个子阶段推进（详见 [M8 执行与 M9 分阶段收口计划](./bkms_app_runtime_model_phase5_6_followup.md)）：

- **M9a（UI 率先清理）**：M8 回填完成后，清理 `bkms-ui` 中 `APP_TYPES.TRPC/TAF`、旧 spec 更新分支与残留 `appType` 硬编码。
- **M9b（服务端软过渡治理与无破坏性收口）**：保留旧路由但内部软过渡至 `bkmsApp`（防止产生新的旧类型数据、尽量维持旧 CLI 能力），增加旧路由观测埋点，并清理 Addon YAML 旧登记值与 L-3 / L-9 遗留项。
- **M9c（旧 CLI 退场后彻底删除）**：旧路由调用量在完整发布周期内归零、旧版 CLI 淘汰后，删除旧路由、`BRIDGE-ONLY`、旧 Go 字段、库内 `$unset` 旧字段、一次性迁移工具与 `bkms-cli` 旧兼容分支。

---

## 遗留项

M3 移动了能力声明并处理了 L-2、L-4、L-7，其余执行代码仍在原包。M4.5 起执行代码不再移入能力包（见总体方案 §4.5），遗留项的目标是执行端只通过能力 props 工作。每个里程碑结束前按"检查方式"复核，处理后在此处与 [M3 能力包划分](./bkms_app_runtime_model_phase2_pkg.md) §5 同时标记。检索需加 `--no-ignore-vcs`，否则 `rg` 会因 `.gitignore` 的 `build/` 跳过 `pkg/build`。

| 编号 | 事项 | 处理时机 | 状态 |
| --- | --- | --- | --- |
| L-1 | devMode 执行端只通过能力 props 选择脚本与路径，不读 AppType；执行代码留在原模块（M2 已满足） | M4.5 | ✅ |
| L-2 | `extension/component/devmode/constants.go` 中的路径常量别名 | M3 | ✅ |
| L-3 | devMode 渲染仍读 AppSpec 持久化路径（M9b 已移除 `devMode.Spec.WorkPath`/`MountPath` 与 `builder.go` 反向覆盖，统一改读能力 props） | M9b | ✅ |
| L-4 | platformBuild 执行代码迁移 | M3 | ✅ |
| L-5 | adminCommand 协议实现进 `appmodelcore/framework/*`（M4.5 已完成）；管理命令接口按能力分派，不再合并（M5 + M6 决定） | M4.5 | ✅ |
| L-6 | APM 解析实现进 `pkg/workload/appmodelcore/framework/*`；分派留在 bkmonitor | M4.5 | ✅ |
| L-7 | 北极星服务名校验迁移（M4.5 起执行函数位于 `extension/addon/polaris`） | M3 | ✅ |
| L-8 | 北极星补丁器进 `pkg/workload/appmodelcore/framework/trpc` | M4.5 | ✅ |
| L-9 | BSCP 工作负载类型按渲染结果取值（M9b 已移除 `InitMetadata` / 迁移脚本 `GameDeployment` 硬编码，env binding 响应按 `workload.MainWorkloadKind(env)` 动态解析） | M9b | ✅ |
| L-10 | frameworkFile 后端已接入：新建应用按能力决定是否建框架文件，`app-config-file-defs` 拒绝为不支持的技术栈（blank）新建 framework 文件（M5 + M6）；前端改读能力集合 | M7 | 🚧 |
| L-11 | 框架协议实现拆分到 `pkg/workload/appmodelcore/framework/*`；standard 插件删除，blank 不走插件 | M4.5 | ✅ |

各项的当前位置、目标与检查命令见 M3 文档 §5。
