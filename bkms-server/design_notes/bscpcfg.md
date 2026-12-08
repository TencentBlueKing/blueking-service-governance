# 应用配置管理（bscpcfg）

本文介绍应用配置管理模块的设计。该模块让 bkms 应用通过 BSCP（蓝鲸服务配置平台）下发配置文件，并向目标工作负载注入 bscp sidecar。

---

## 1. 领域概念

| 概念 | 说明 |
|------|------|
| **空间配置开关** | `workspace_cfg_switches` 中 `key = bscp` 的记录，由平台管理员按空间设置，决定该空间能否使用配置管理，见第 6 节 |
| **Metadata** | 应用级元信息（postHookID、mountPath、workload 等），是所有环境绑定的前置条件，一个 app 一条记录 |
| **EnvBinding** | 某个环境到 BSCP 的绑定关系（BscpEnvID / BscpAppID），一个 app+env 一条记录 |
| **Snapshot** | Metadata + EnvBinding 的聚合视图，运行时使用，不持久化 |
| **PodFragment** | sidecar 注入产出的 pod 片段（initContainer、sidecar、volume、volumeMount），由 `bscpcfg.Build` 产出 |
| **Store** | 统一存储接口，聚合 Metadata / EnvBinding 的 CRUD |
| **Manager** | 业务管理器，封装 BSCP API 调用、Credential 管理和 Store 操作 |

概念间关系：

```text
Metadata(1) ──→ EnvBinding(N)
```

---

## 2. BSCP 层级映射

BSCP 新版 API 采用「项目（Project）→ 环境（Environment）→ App」三级结构。bkms 的映射关系如下：

| bkms 概念 | BSCP 概念 | 对应方式 |
|-----------|-----------|----------|
| Workspace | Project | 1:1，通过 `BkSystems.BkBSCPProjectID / BkBSCPProjectKey` 绑定 |
| App | App | 1:1，BSCP App 名称直接使用 bkms appID |
| Env | Environment | 按 envName 名称匹配（大小写不敏感），不存在则自动创建 |

```mermaid
graph TD
    WS[Workspace<br>BkSystems.BkBSCPProjectID / Key] -->|绑定| PROJ[BSCP Project]
    APP[bkms App] -->|App name = appID| BAPP[BSCP App]
    ENV[bkms Env: dev] -->|envName 匹配| BENV[BSCP Environment: dev]
    BAPP -->|属于| BENV
    BENV -->|属于| PROJ
```

---

## 3. 数据模型

### Metadata（一个 App 一条记录）

| 字段 | 说明 |
|------|------|
| `appID` | bkms 应用 ID（唯一键） |
| `postHookID` | 后置脚本 ID，用于把配置文件同步到共享卷 |
| `workloadKind` / `workloadName` | 目标工作负载类型与名称 |
| `mountPath` | 配置在业务容器内的挂载路径 |

### EnvBinding（一个 App+Env 一条记录）

| 字段 | 说明 |
|------|------|
| `appID` | bkms 应用 ID |
| `envName` | bkms 环境名称 |
| `bscpEnvID` | BSCP 环境 ID |
| `bscpEnvName` | BSCP 环境名称（sidecar `env_name` 环境变量来源） |
| `bscpAppID` | BSCP App ID |

### workspace（BkSystems）中的 BSCP 字段

项目、credential、token 等 workspace 级信息统一存于 `BkSystems`，绑定 BSCP 项目时写入：

| 字段 | 说明 |
|------|------|
| `bkBSCPProjectID` / `bkBSCPProjectKey` | 绑定的 BSCP 项目 ID / Key |
| `bscpCredentialID` | BSCP Credential ID（绑定项目时创建） |
| `bscpToken` | BSCP Credential 令牌（sidecar 拉取配置用，不对外返回） |

---

## 4. Sidecar 注入

`workload/bscpcfg` 包把配置管理所需的资源注入到目标工作负载，产出一个 `PodFragment`，包含：

- **init 容器**（`bscp-init`）：启动时拉取配置到临时目录
- **sidecar 容器**（`bscp-sidecar`）：运行时监听配置变更，并通过后置脚本把文件同步到共享卷
- **共享卷**（`bscp-temp` / `bscp-share`）：init、sidecar 与业务容器之间共享

注入的环境变量（biz、token、project_key 等来自 workspace，feed_addrs 来自全局配置）：

| 变量 | 值来源 | 说明 |
|------|--------|------|
| `biz` | `BkSystems.BkCCBizID` | 业务 ID |
| `app` | `EnvBinding.AppID` | App 名称（= bkms appID） |
| `feed_addrs` | 全局配置 `bscp.feedAddr` | feed server 地址 |
| `token` | `BkSystems.BscpToken` | 访问令牌 |
| `temp_dir` | 常量 | 临时目录 |
| `project_key` | `BkSystems.BkBSCPProjectKey` | 项目 Key |
| `env_name` | `EnvBinding.BscpEnvName` | 环境名称 |

---

## 5. Credential 与权限

- Credential 在**项目级别**管理（固定名称 `bkms-credential`），绑定 BSCP 项目时创建并存入 workspace 的 `BkSystems.BscpCredentialID / BscpToken`。
- 刷新 Credential scope 时只遍历当前项目下的 App，避免跨项目影响；scope 规则为「App 名称 + `/**`」。
- 创建环境绑定后，通过 `addBSCPPermissions` 把 BSCP App 追加到 workspace 的 IAM 权限组合（管理员与内置角色），只增不删。

---

## 6. 边界 / 限制

- **一对一绑定**：一个 app+env 只绑定一个 BSCP App，不支持一个 app 绑定多个 BSCP 服务。
- **环境名称对齐**：bkms 环境名与 BSCP 环境名保持一致，创建绑定时按名称匹配，未命中则自动创建。
- **激活方式**：配置管理是否可用由空间级配置开关决定（`pkg/extension/cfgswitch`）。平台管理员在空间详情中通过
  `GET /plat-mgt/workspaces/{workspaceID}/cfg-switches` 查看、`PUT /plat-mgt/workspaces/{workspaceID}/cfg-switches/bscp` 设置；
  前端通过 `GET /workspaces/{workspaceID}/cfg-switches` 读取以决定是否展示对应 tab。开关没有记录时视为关闭。
  开关关闭时：
  - `/apps/{appID}/bscpcfg/**` 全部接口（含读取与删除）返回 `NO_PERMISSION`；
  - 部署渲染（`workload/bscpcfg.BuildFromStore`）不再注入 BSCP 容器，已绑定的应用再次部署后也会移除。
  `app-bscpcfg-mgr enable` 命令只负责初始化 PostHook 与 Metadata，不再控制开关。
- **workspace 绑定前置**：使用前必须通过 `bind-bscp-project` 命令（或创建 workspace 时自动）绑定 workspace 与 BSCP 项目，写入 `BkSystems.BkBSCPProjectID / Key` 并创建 credential。
- **BSCP 对接开关**：BSCP 对接默认关闭，需显式配置 `featureIntegrations.enableBSCP: true` 才启用。未启用时，`/bscp`、`/apps/:appID/bscpcfg` 路由以及应用配置中 BSCP 来源的读写均返回 `BSCP_DISABLED`，本地来源配置不受影响；创建 workspace 时跳过 BSCP 绑定，`bind-bscp-project` 命令直接报错。启用后，未启用期间创建的 workspace 需逐个执行 `bind-bscp-project` 补绑。
