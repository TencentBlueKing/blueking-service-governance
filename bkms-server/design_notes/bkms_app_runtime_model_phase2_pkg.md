# 阶段 2 收尾：能力包划分（M3）

状态：已合并，PR #307。

对应 [里程碑](./bkms_app_runtime_model_milestones.md) M3。前置为 M2（PR #302）合入。本阶段移动能力声明并调整包名与引用，顺带把 L-2、L-4、L-7 的执行代码移入能力包；只移动，不改逻辑。

> M4.5 调整：本阶段规划的"执行代码移入能力包"不符合总体方案 §1 第 3 条与 §4.1（模块使用 props 和已有执行器执行），能力包移入 `core/appruntime` 后还会让 `core` 依赖业务层，已撤回。能力包只放声明，L-7 的执行函数移到 `extension/addon/polaris`，L-1、L-5、L-9 的目标同步修改，见 §5 与 [M4.5](./bkms_app_runtime_model_phase3_framework.md)。

---

## 1. 决策

| 问题 | 结论 |
| --- | --- |
| 目录粒度 | 一个能力一个目录；北极星两个能力合并为 `polaris/` |
| 移动范围 | 移动能力声明（Spec、Props、常量）；执行代码中 L-2、L-4、L-7 随本阶段移入，其余留在原包，见 §5 |
| 执行函数入参 | 能力包内的执行函数接收 `mods.Of(app).<能力>`，不自行解析技术栈，避免与 `mods` 循环依赖 |
| 框架协议实现 | `pkg/workload/appmodelcore/framework/*` 不在本阶段拆分，单独在 M4.5 做 |
| 组装包 | `Set`、`Of`、`Resolve`、`Matrix` 保留在 `runtimemod/mods`，调用方继续使用 `mods.Of`；该目录只剩组装与测试 |
| 基础包 | `pkg/core/appruntime/runtimemod` 不动 |

---

## 2. 目标结构

```
pkg/core/appruntime/runtimemod/                   基础：ModID、ReasonCode、Mod、Spec、查表工厂、对外结构（不变）
pkg/core/appruntime/runtimemod/mods/              组装：Set、Of、Resolve、Matrix、Public（保留）
pkg/core/appruntime/capability/frameworkfile/     框架配置文件
pkg/core/appruntime/capability/devmode/           开发模式
pkg/core/appruntime/capability/platformbuild/     平台构建：声明 + DockerfileLanguage
pkg/core/appruntime/capability/admincommand/      admin 命令
pkg/core/appruntime/capability/apmservicename/    APM 服务名提取
pkg/core/appruntime/capability/polaris/           servicecheck.go（服务名校验声明；执行函数 M4.5 移到 extension/addon/polaris）、frameworkpatch.go（注册信息注入）
pkg/core/appruntime/capability/bscpworkloadmeta/  BSCP 元信息自动填充
```

依赖方向（不允许反向）：

```
执行代码 ──▶ runtimemod/mods ──▶ pkg/core/appruntime/capability/<能力> ──▶ runtimemod ──▶ appruntime
    └──────────────────────────────▶ pkg/core/appruntime/capability/<能力>（取 Props、常量，调用执行函数）
```

- `pkg/core/appruntime/capability/<能力>`：不依赖 `runtimemod/mods`。声明只依赖 `runtimemod`、`appruntime`；执行函数可依赖底层领域包（M3 时 `polaris` 依赖 `core/app/appcfg`），但不能依赖引用它的业务包。M4.5 起需要框架知识的执行函数移到使用方，能力包不再依赖 `appcfg`，见 [M4.5](./bkms_app_runtime_model_phase3_framework.md)。
- `runtimemod/mods`：依赖各能力包、`runtimemod`、`appruntime`、`core/app`、`common/logging`。它虽然位于基础包目录下，但职责是组装，不属于基础包。
- 反向依赖会形成循环，编译期即报错，不再另加 import 约束测试。

---

## 3. 命名调整

包名已表达能力，去掉标识符中重复的能力前缀。只改名字，不改值。

| 原标识符（`mods.`） | 新标识符 |
| --- | --- |
| `FrameworkFile`、`FrameworkFileProps`、`FrameworkFileFormat`、`FrameworkFileYAML`、`FrameworkFileTAF` | `frameworkfile.Spec`、`Props`、`Format`、`FormatYAML`、`FormatTAF` |
| `DevMode`、`DevModeProps`、`DevModeScriptSet`、`DevModeScriptSetTRPC`、`DevModeScriptSetTAF` | `devmode.Spec`、`Props`、`ScriptSet`、`ScriptSetTRPC`、`ScriptSetTAF` |
| `DevModePathScriptsSubDir`、`DevModeTrpcWorkPath`、`DevModeTrpcMountPath`、`DevModeTrpcBinaryPath`、`DevModeTafWorkPath`、`DevModeTafMountPath` | `devmode.ScriptsSubDir`、`TrpcWorkPath`、`TrpcMountPath`、`TrpcBinaryPath`、`TafWorkPath`、`TafMountPath` |
| `PlatformBuild`、`PlatformBuildProps` | `platformbuild.Spec`、`Props` |
| `AdminCommand`、`AdminCommandProps`、`AdminProtocol`、`AdminProtocolTRPC`、`AdminProtocolTAF` | `admincommand.Spec`、`Props`、`Protocol`、`ProtocolTRPC`、`ProtocolTAF` |
| `TrpcAdminConfigLayout`、`TrpcAdminLayoutNested`、`TrpcAdminLayoutFlat`、`TrpcAdminLayoutNestedPrefixed` | `admincommand.TrpcConfigLayout`、`TrpcLayoutNested`、`TrpcLayoutFlat`、`TrpcLayoutNestedPrefixed` |
| `APMServiceName`、`APMServiceNameProps`、`APMConfigParser`、`APMConfigParserTrpcYAML`、`APMConfigParserTafXML` | `apmservicename.Spec`、`Props`、`Parser`、`ParserTrpcYAML`、`ParserTafXML` |
| `PolarisServiceCheck`、`PolarisServiceCheckProps` | `polaris.ServiceCheck`、`ServiceCheckProps` |
| `PolarisFrameworkPatch`、`PolarisFrameworkPatchProps` | `polaris.FrameworkPatch`、`FrameworkPatchProps` |
| `BSCPWorkloadMeta`、`BSCPWorkloadMetaProps` | `bscpworkloadmeta.Spec`、`Props` |

保持不变：`mods.Set` / `Of` / `Resolve` / `Matrix`、`Set` 的字段名（`DevMode`、`PlatformBuild` 等）、`runtimemod.ModXxx` 常量、对外 JSON。

**同名包导入约定。** 引用方已有同名包时，能力包统一以 `<名称>cap` 为别名导入。已知冲突：

| 能力包 | 冲突的引用方 | 别名 |
| --- | --- | --- |
| `capability/devmode` | `extension/component/devmode`、`appspec/sections/devmode` 及引用它们的文件 | `devmodecap` |
| `capability/polaris` | `extension/addon/polaris` 等 5 个 `polaris` 包 | `polariscap` |

---

## 4. 改动清单

| 类别 | 文件 | 改动 |
| --- | --- | --- |
| 新增 | `pkg/core/appruntime/capability/<能力>/`（8 个声明文件） | 从 `runtimemod/mods` 移入并按 §3 改名 |
| 删除 | `runtimemod/mods` 下 8 个声明文件 | 只保留 `set.go` 与测试 |
| 组装与测试 | `mods/set.go`、`mods/set_test.go`、`mods/declaration_test.go` | 改为引用各能力包，只改 import 与标识符 |
| 引用方 | `pkg/extension/component/devmode/{constants,devmode}.go`、`pkg/workload/appmodelcore/appdefaults/resolve.go`、`pkg/workload/appmodelcore/appspec/handler/dev_mode.go`、`pkg/workload/appmodelcore/{trpc,taf}/admincmd/admin_cmd.go`、`pkg/observability/bkmonitor/apm.go` | 只改引用 Props、常量的 import 与标识符；只调用 `mods.Of` 的文件不改 |
| 引用方测试 | `pkg/extension/component/devmode/helpers_test.go`、`pkg/workload/appmodelcore/appdefaults/resolve_test.go`、`pkg/workload/appmodelcore/trpc/admincmd/admin_cmd_test.go` | 同上 |
| L-2 | `extension/component/devmode/constants.go`；引用方 `appspec/sections/devmode/spec.go` 及若干测试 | 删除路径常量别名与重复的 `ScriptsSubDir`，引用方直接用 `capability/devmode` |
| L-4 | `build/image/build.go`、`build/build/service.go` | `getPlatformDockerfileLanguage` 移入 `platformbuild.DockerfileLanguage`，构建前置校验与实际构建共用 |
| L-7 | `extension/addon/polaris/trpc_validate.go` → `config_warnings.go`；`core/app/appcfg/trpc_utils.go` 删除 | 逐环境校验、提示文案、tRPC 服务名解析移入 `polaris.CheckServiceName`；addon 只保留 immediate 判断与应用加载；解析测试随迁 |
| 文档 | 总体方案 §4.5、phase1 §6、里程碑 M2 / M3 状态 | 同步新路径 |

实施顺序：

1. 新建 `pkg/core/appruntime/capability/<能力>/`，移入声明并改名，补全导出注释。
2. `mods/set.go` 与测试改为引用各能力包。
3. 批量替换引用方 import 与标识符，按 §3 处理别名。
4. 删除 `mods` 下的声明文件，`go build ./...`、`make lint`、`make test`。
5. 更新文档。

---

## 5. 遗留项

本阶段处理了 L-2、L-4、L-7，其余执行代码仍在原包。下表登记所有遗留项，后续每个里程碑结束前按"检查方式"复核。

> 检查时注意：仓库 `.gitignore` 的 `build/` 会让 `rg` 跳过 `pkg/build`，检索需加 `--no-ignore-vcs`。

| 编号 | 能力 / 事项 | 执行代码当前位置 | 目标 | 处理时机 | 检查方式 |
| --- | --- | --- | --- | --- | --- |
| L-1 ✅ | devMode 执行代码 | 已满足（M2 切换到能力 props，M4.5 修改目标后关闭）：`extension/component/devmode`、`appspec/sections/devmode`、`appspec/handler/dev_mode.go`、`appdefaults` 只通过 `mods.Of(app).DevMode` 的 props 工作，不读 AppType | 执行代码留在原模块（M4.5 前的目标"收敛到 `capability/devmode`"已撤回） | M4.5 | `rg -n -g '!*_test.go' 'AppTypeTRPC\|AppTypeTAF\|FrameworkTRPC\|FrameworkTAF' pkg/extension/component/devmode pkg/workload/appmodelcore/appspec pkg/workload/appmodelcore/appdefaults` 无结果 |
| L-2 ✅ | devMode 路径常量重复 | 已处理：别名常量删除，引用方直接用 `capability/devmode` | — | M3 | `rg -n 'TrpcWorkPath =' pkg/extension` 无结果 |
| L-3 ✅ | devMode 渲染仍读 AppSpec 持久化路径 | 已处理（M9b）：`workload/builder.go`、`appspec/sections/devmode`、`appdefaults` 与 `devmode/handler` 均改读能力 `props`，`AppSpec.DevMode` 中 `WorkPath`/`MountPath` 已删除 | 只用能力参数；AppSpec 中两字段删除 | M9b | `rg -n 'DevMode\.WorkPath' pkg/workload/appmodelcore/workload` 无结果 |
| L-4 ✅ | platformBuild 执行代码 | 已处理：取 Dockerfile 语言移入 `platformbuild.DockerfileLanguage`；其余构建流程与技术栈无关，留在 `pkg/build` | — | M3 | `rg --no-ignore-vcs -n 'PlatformBuild\.Require' pkg` 无结果 |
| L-5 ✅ | adminCommand 执行代码 | 已处理：协议实现在 `appmodelcore/framework/*`（M4.5）；按 props 分派留在使用方；管理命令接口不再合并（M5 + M6 决定）（M4.5 前的目标"能力壳进 `capability/admincommand`"已撤回） | — | M4.5 | `ls pkg/workload/appmodelcore/*/admincmd` 不存在（M4.5 已满足） |
| L-6 ✅ | apmServiceName 执行代码 | 已处理（M4.5）：解析实现移入 `framework/{trpc,taf}/*conf`，错误约定移入 `capability/apmservicename`；分派留在 `bkmonitor`（进能力包会与 `trpcconf` 互相引用） | — | M4.5 | `ls pkg/observability/bkmonitor/telemetry_config.go` 不存在 |
| L-7 ✅ | 北极星服务名校验 | 已处理：校验与 tRPC 服务名解析移入 `polaris.CheckServiceName`；addon 只保留 immediate 判断与应用加载 | M4.5：解析移入 `framework/trpc/trpcconf`，执行函数移到 `extension/addon/polaris`（避免 `core` 依赖 `workload`） | M3 | `rg -n 'ParseServiceNames' pkg` 只出现在 `trpcconf` 与 `extension/addon/polaris` |
| L-8 ✅ | 北极星注册信息注入 | 已处理（M4.5）：补丁器随 `framework/trpc/patcher` 移动；开关已由能力声明控制 | — | M4.5 | `rg -l 'package patcher' pkg/workload` 无结果 |
| L-9 ✅ | BSCP 元信息自动填充 | 已处理（M9b）：`extension/bscpcfg/handler/metadata.go` 与 `cmd/migration/app_bscpcfg_mgr.go` 不再硬编码 `GameDeployment`；env binding 输出按 `workload.MainWorkloadKind(env)` 动态解析（联邦集群返回 `Deployment`，普通集群返回 `GameDeployment`） | 执行代码留在 `extension/bscpcfg`，通过 `mods.Of(app).BSCPWorkloadMeta` 取 props；工作负载类型按渲染结果取值 | M9b | `rg -n 'k8skind\.GameDeploy' pkg/extension/bscpcfg/handler/metadata.go cmd` 无结果 |
| L-10 | frameworkFile 无执行端读取 | 内容校验按存储的 `FileFormat` 分派（`core/app/appcfg`）；M5 + M6 起新建应用按能力决定是否建框架文件，`app-config-file-defs` 拒绝为 blank 新建 framework 文件 | 前端改读能力集合 | M7 | `rg --no-ignore-vcs -n '\.FrameworkFile\.' pkg` 有消费方 |
| L-11 ✅ | 框架协议实现未拆分 | 已处理（M4.5）：`appmodelcore/{trpc,taf}` 移到 `pkg/workload/appmodelcore/framework/{trpc,taf}`；standard 插件删除，blank 不走插件 | — | M4.5 | `ls pkg/workload/appmodelcore/framework` 存在且 `appmodelcore/{trpc,taf}` 已移除 |

遗留项同步登记到里程碑文档的"遗留项"一节，处理后在两处同时标记完成。

---

## 6. 验收

- diff 只包含文件与函数移动、import 与标识符替换、注释；无逻辑改动。
- `runtimemod/mods` 下只剩 `set.go` 与测试，能力声明全部位于 `pkg/core/appruntime/capability/<能力>/`。
- 对外 JSON 不变：golden 测试原样通过。
- `go build ./...`、`make lint`、`make test` 通过（`bkintegrations/bkci` 等既有环境相关失败除外）。
- 文档中的包路径与代码一致；遗留项已登记到里程碑文档。
