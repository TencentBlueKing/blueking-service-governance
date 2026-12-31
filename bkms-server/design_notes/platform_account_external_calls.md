# 平台级虚拟账号与外部系统调用

本文说明 BKMS 调用外部系统时的身份选择原则、多租户平台级虚拟账号（下称“虚拟账号”）的设计，以及各关键调用点的当前策略。

---

## 一、背景

BKMS 调用蓝盾、BCS、BSCP 等外部系统时，原先大多透传当前登录用户的凭证（`bk_ticket` 或 `access_token`），依赖 BKMS 在权限中心为内置角色（管理员、开发者、SRE、运营者）授予的外部系统权限。

引入空间自定义角色后，自定义角色按设计**不授予外部系统权限**，成员仍以本人身份调用外部系统会失败；后台轮询任务也会遇到触发者登录态过期的问题。

为此引入平台级虚拟账号：**先由 BKMS 完成自身鉴权，通过后统一使用当前租户配置的虚拟账号调用外部系统**，内置角色与自定义角色行为一致。

---

## 二、配置、接口与授权

### 2.1 多租户配置

管理员在用户管理后台为目标租户创建虚拟账号（仅持 `access_token`，不用于登录），并在服务配置中按租户声明（`bkms-server/configs/config.yaml`、`charts/bkms-server/values.yaml`）：

```yaml
platformAccount:
  enabled: false
  # 按租户配置的平台账号列表；启用时至少配置一项且 tenantID 不能重复
  accounts:
    - tenantID: default
      username: ""
      # 虚拟账号的 access_token，敏感信息，禁止打印到日志或返回前端
      accessToken: ""
```

- `enabled: true` 时：`accounts` 非空，每项 `tenantID`、`username`、`accessToken` 均必填且 `tenantID` 唯一；单租户模式（`tenant.enableMultiTenantMode: false`）必须包含 `tenantID: default`。
- 未启用或当前请求的租户未在 `accounts` 中配置时，该租户自动回退为使用请求用户本人身份，行为与引入前一致。

### 2.2 代码接口

`pkg/infras/account/platformaccount`：

| 函数 | 行为 | 适用场景 |
| --- | --- | --- |
| `Get(ctx) (auth.User, bool)` | 返回 `ctx` 租户对应的虚拟账号；未启用、`ctx` 缺租户或未配置时返回 `false`（不回落到 `default`） | 加入管理员角色、成员列表隐藏、迁移命令 |
| `GetCaller(ctx) (auth.User, error)` | 命中租户虚拟账号时返回虚拟账号，否则回退 `auth.GetUser(ctx)` | 后台任务、可能无登录用户的降级查询 |
| `MustGetCaller(ctx) auth.User` | 命中租户虚拟账号时返回虚拟账号，否则回退 `auth.MustGetUser(ctx)` | 常规请求处理路径 |

### 2.3 授权与成员隐藏

- **新建空间**：`core/workspace/dependency.go` 的 `AddPlatformAccount`（在 `InitWorkspaceUser` 末尾调用）将当前租户的虚拟账号加入空间管理员角色。
- **存量空间**：执行迁移命令 `grant_platform_account --srvCfg=<配置> [--dry-run] [--tenant-id=a,b] [--workspace-id=x,y]`，按空间所属租户批量补入管理员角色（跳过未配置虚拟账号的租户，可幂等重跑）。
- **成员隐藏**：`perm.LocalManager.ListRoleMembers` 在当前租户启用了虚拟账号时自动过滤掉该账号，使其不出现在成员列表、告警组同步等路径中，也不会被成员管理接口误删。
- **上线顺序**：先准备各租户账号与 token → 用含配置的文件跑完 `grant_platform_account` → 再发布开启 `platformAccount.enabled: true` 的服务配置。后续接入新租户同样先跑 `--tenant-id=<新租户>` 再开启该租户配置。

---

## 三、身份判定原则与开发约定

### 3.1 判定顺序

1. **外部系统要求本人授权，或凭证需交给本人使用**：必须用本人（如 Git OAuth、下发给 CLI 的 BCS token）。
2. **外部资源标识由前端传入**（业务 ID、项目 ID 等），BKMS 无法独立鉴权：必须用本人，避免越权访问其他空间资源。
3. **创建空间**：用本人（虚拟账号此时尚未入组，且绑定项目/业务应归属创建人）。
4. **BKMS 已完成鉴权，且外部资源标识取自后端数据**（空间、环境、部署记录）：使用虚拟账号。

> **安全底线**：虚拟账号拥有所有已授权空间的外部权限，使用虚拟账号前必须在 BKMS 侧完成权限校验，且外部资源标识必须来自后端记录，调用身份只由后端决定。

### 3.2 后台任务与编码约定

- `taskq` 通过 `infras/taskq/envelope.go`（`_authUser`）在任务投递时持久化触发者身份，未启用虚拟账号时后台任务仍沿用触发者凭证；启用后 `GetCaller` 使用虚拟账号，避免触发者 `bk_ticket` 过期导致构建轮询失败。
- 数据对象方法不得隐式从 `ctx` 取用户构造客户端（参考 `infras/cloudapi/bscp/types.go` `File.Content` 改为复用获取它的客户端）。
- 新增或修改外部系统调用时，需按 3.1 节确定身份，并同步更新第四节清单。

---

## 四、关键调用点清单

路径均相对于 `bkms-server/pkg/`；仅涉及应用凭证或与用户权限无关的调用（如 kubeinsight、DBM、北极星、权限中心、蓝鲸监控等）不在此列。

### 4.1 已使用虚拟账号

| 系统 | 调用点 | 位置 | 说明 |
| --- | --- | --- | --- |
| 蓝盾 | 同步内置流水线 | `bkintegrations/bkci/manager.go` `PipelineManager.WithCaller` | 镜像构建、Chart 构建前初始化/同步模板 |
| 蓝盾 | 触发内置流水线构建 | `build/image/build.go`、`build/chart/build.go` | 自定义流水线仍走本人 |
| 蓝盾 | 构建状态轮询 | `server/taskqtask/buildpoll/poll.go`、`chartbuildpoll/poll.go` | 未启用时回退触发者 |
| 蓝盾 | 查看构建日志 | `build/build/handler/build_log.go`、`build/chart/handler/build_log.go` | 入口校验应用查看权限 |
| 蓝盾 | 构建触发专用流水线 | `bkintegrations/bkci/trigger_pipeline.go` `Ensure`/`Cleanup` | 为构建触发预留 |
| 蓝盾 | 查询代码库分支/标签 | `bkintegrations/handler/bkci.go`、`build/build/handler/build_config.go` → `infras/sourcectl/controllers/bkci_git.go` | 分支列表校验空间查看权限；切换代码库前检查默认分支校验应用编辑权限 |
| BCS | 实例事件 / 拓扑节点事件 | `workload/instance/handler/event.go`、`workload/topology/service.go` | 集群/命名空间/项目取自部署或环境记录 |
| BCS | 部署总览集群名称 / 空间可用集群 | `deploy/overview/cluster_names.go`、`core/workspace/cluster/bcs_clusters.go` | 应用凭证 + 虚拟账号用户名，项目取自空间记录 |
| BCS | 集群容量与命名空间资源用量 | `core/cluster/capacity/cluster.go`、`core/cluster/capacity/service_ip.go`、`core/cluster/capacity/namespace.go` | 使用目标租户虚拟账号访问 `bk-bcs` 和 `bcs-api-gateway`，项目 Code 取自空间记录 |
| BCS | 空间集群资源水位列表与详情 | `core/workspace/cluster/cluster_mgr.go` | 校验空间查看权限后，使用当前租户虚拟账号查询空间所属项目。列表按 `ListAvailable` 限定集群范围，复用项目元数据逐集群查询容量 |
| BCS | 平台管理视角集群元数据（名称/网络配置） | `platmgt/overview/binding.go` | 平台管理跨租户汇总时切换到目标空间租户虚拟账号查询项目集群列表 |

### 4.2 有意保持本人身份的关键例外

| 系统 | 调用点 | 位置 | 保持原因 |
| --- | --- | --- | --- |
| 蓝盾 | 登记/执行自定义流水线与查询变量 | `build/image/build.go`、`bkintegrations/handler/bkci.go` | 防止借管理员虚拟账号执行项目内任意自定义流水线 |
| 蓝盾 | Git OAuth 授权与首次关联代码库 | `bkintegrations/handler/bkci.go`、`core/coderepo/service.go`、`bkintegrations/bkci/repository.go` | 首次关联依赖调用者本人 Git OAuth。`POST /apps/{appID}/build-source/branch-check` 按需登记，取消编辑后蓝盾和 BKMS 均保留登记，不修改应用来源或配置 |
| 蓝盾 | 查询与绑定构建机及后续流水线同步 | `bkintegrations/bkci/build_node.go`、`manager.go` `SyncBuildAgent` | 需在绑定时验证本人在蓝盾拥有该构建机使用权 |
| 蓝盾 | 空间关联蓝盾项目启停、创建空间初始化 | `core/workspace/statechange/bkci.go`、`dependency.go` | 需本人具备项目管理权限，或虚拟账号尚未入组 |
| BSCP | 引用 BSCP 服务的配置读取与校验 | `core/app/appcfg/bscp.go`、`appcfg/handler/`、`appcfgfiledef/` | 业务/服务由用户带入，平台不代为授权（`File.Content` 复用同一客户端） |
| BCS | WebConsole、获取用户 BCS token、开发模式重启 | `workload/instance/handler/webconsole.go`、`infras/account/bcstoken/`、`server/taskqtask/devmoderestart/` | 终端仅校验应用白名单；BCS token 交付用户 CLI / 直连集群 |
| 通用 | 创建空间、各外部系统透传选择接口（BCS/HCM/CMDB/BSCP） | `bkintegrations/handler/{bcs,bkhcm,bkcc,bscp}.go` | 前端传入外部资源 ID，必须按本人鉴权 |

---

## 五、已知限制与后续待办

### 已知限制

- **蓝盾外部审计与通知**：外部系统视角仅见虚拟账号，审计需依赖 BKMS 操作记录；内置流水线默认失败通知按触发人发送，改用虚拟账号后真实用户不再收到蓝盾默认邮件通知。
- **已关联代码库的 OAuth 归属**：蓝盾按首次关联人的 OAuth 拉代码，关联人离职或 OAuth 失效时构建会失败（现有行为，与虚拟账号无关）。
- **Token 生命周期**：虚拟账号 `access_token` 为租户级单点依赖，需明确续期机制。

### 后续待办

- **Helm 仓库凭证兜底创建**（`workload/helmcore/credential/credential.go` `EnsureCredential`）：老空间缺少凭证时触发，确认管理员模板含凭证权限后建议改用虚拟账号。
- **BSCP 配置管理扩展**（`extension/bscpcfg/service/manager.go` `InitMetadata`/`CreateEnvBinding`）：部署时仅注入本地凭证快照，不调用 BSCP；但开启配置管理、绑定环境目前仍用本人身份，需决定保持本人限制还是扩展模板改用虚拟账号。
- **账密代码库登记**（`bkintegrations/bkci/repository.go`）：无需 Git OAuth，但目前仍依赖调用者本人在蓝盾建凭证的权限，后续需评估 BKMS 侧约束后决定是否切虚拟账号。
- **停用后成员隐藏**：当前仅在 `enabled: true` 时过滤虚拟账号，若启用后又关闭开关，需考虑按配置用户名隐藏或提供退出管理员组命令。
