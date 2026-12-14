# bkms-cli app deploy Reference

`bkms-cli app deploy` 用于管理应用的部署，包括创建部署、查看部署记录、更新已有部署（含分批发布）、删除部署以及部署前检查。支持 helm、trpc、taf 三种应用类型。分批发布的进度查询与手动操作见 [app-deploy-release.md](app-deploy-release.md)。

`--env` 参数支持多环境（逗号分隔），操作将对每个环境依次执行。`create`、`update`、`delete`、`list` 还支持 `--env-type` 参数按环境类型批量操作（如 `--env-type test,development`），将对指定类型下的所有环境依次执行。二者互斥，必须提供其一。

分批发布（`updateMode: Full` 或 `Config` + `batchRelease.strategy`）和 `app deploy release` 仅支持单个环境，不支持 `--env-type` 或逗号分隔的 `--env`。

## precheck

部署前检查：验证指定环境下应用配置文件、组件属性及 Polaris 服务标签中引用的环境变量是否已定义，所需集群组件是否已安装，以及环境与其他环境共用命名空间时应用是否使用了不支持的组件。仅支持 trpc 和 taf 应用。

命令退出码：0 = 全部检查通过；1 = 检查未通过或执行失败。

`-o json` / `-o yaml` 输出包含 `passed`（客户端根据各阻断项推导）、`undefinedVars`、`missingRequiredClusterAddons`、`unsupportedComponents` 四个字段。

```bash
# 检查 prod 环境部署前置条件
bkms-cli app deploy precheck --app myapp --env prod

# 以 JSON 格式输出（便于脚本处理）
bkms-cli app deploy precheck --app myapp --env prod -o json

# 检查通过示例输出：
# ✓ Pre-check passed for app myapp in env prod

# 检查失败示例输出（表格）：
# ✗ Pre-check FAILED: 2 undefined environment variable(s), 1 missing required cluster addon(s) found
#
#   KEY                            REFERENCED BY
#   APP_CONFIG                     appConfigFile:prod, component:app-config
#   UPSTREAM_HOST                  appConfigFile:prod
#
# Fix: use 'bkms-cli envvar create' to define missing variables, then re-run precheck.
#
#   MISSING CLUSTER ADDONS
#   Gamedeploy
#
# Fix: install the missing cluster addons from the environment page, then re-run precheck.
```

### 参数说明

| 参数 | 必填 | 说明 |
|------|------|------|
| `--app` | 是 | 应用 ID |
| `--env` | 是 | 环境名称 |
| `-o, --output` | 否 | 输出格式：json / yaml / table / jq=\<expr\> |

## create

创建新部署（触发发布）。通过 YAML spec 文件指定部署参数，字段因应用类型不同而有所差异。

### YAML spec 说明

**helm 应用**
```yaml
# 镜像 tag（必填）
imageTag: v1.0.0
# Chart 版本（可选）
chartVersion: 1.2.3
# Values 文件 ID（可选）
valuesFile: values-prod
# 泳道名称（可选）
trafficLane: canary
```

**平台托管应用（trpc / taf / blank）**
```yaml
# 镜像 tag（必填）
imageTag: v1.0.0
# 副本数，>= 1（必填）
replicas: 3
```

### 常用场景

```bash
# 平台托管应用部署
bkms-cli app deploy create --app myapp --env prod -f trpc-deploy.yaml

# 同时部署到多个环境
bkms-cli app deploy create --app myapp --env prod,staging,test -f trpc-deploy.yaml

# 按环境类型批量部署（test、development 类型下的所有环境）
bkms-cli app deploy create --app myapp --env-type test,development -f trpc-deploy.yaml

# helm 应用部署
bkms-cli app deploy create --app myapp --env prod -f helm-deploy.yaml

# 指定工作空间
bkms-cli app deploy create --workspace ws-demo --app myapp --env prod -f deploy.yaml
```

### 参数说明

| 参数 | 必填 | 说明 |
|------|------|------|
| `--app` | 是 | 应用 ID |
| `--env` | 二选一 | 环境名称（支持逗号分隔多环境） |
| `--env-type` | 二选一 | 环境类型（支持逗号分隔）：development / test / staging / production，展开为该类型下所有环境 |
| `-f, --deploy-spec-file` | 是 | 部署 spec 文件路径 |
| `--workspace` | 否 | 工作空间 ID |

## list

查看最近 10 条部署记录。支持按环境、关键字、泳道过滤。

### 返回字段（trpc/taf）

| 字段 | 说明 |
|------|------|
| `id` | 部署记录 ID |
| `imageTag` | 部署的镜像 Tag |
| `replicas` | 副本数 |
| `status` | 部署状态（Deploying / Success / Failed 等） |
| `operator` | 触发人 |
| `createdAt` | 创建时间 |

### 常用场景

```bash
# 列出 prod 环境最近部署记录
bkms-cli app deploy list --app myapp --env prod

# 列出多环境部署记录
bkms-cli app deploy list --app myapp --env prod,staging

# 按环境类型列出部署记录
bkms-cli app deploy list --app myapp --env-type test,development

# 按关键字过滤
bkms-cli app deploy list --app myapp --env prod --keyword v1.0

# JSON 格式输出
bkms-cli app deploy list --app myapp --env prod -o json

# 获取最新部署的镜像 tag
bkms-cli app deploy list --app myapp --env prod -o 'jq=.[0].imageTag'
```

### 参数说明

| 参数 | 必填 | 说明 |
|------|------|------|
| `--app` | 是 | 应用 ID |
| `--env` | 二选一 | 环境名称（支持逗号分隔多环境） |
| `--env-type` | 二选一 | 环境类型（支持逗号分隔）：development / test / staging / production，展开为该类型下所有环境 |
| `--keyword` | 否 | 关键字过滤 |
| `--trafficLane` | 否 | 泳道名称过滤 |
| `-o, --output` | 否 | 输出格式 |
| `--workspace` | 否 | 工作空间 ID |

## update

更新已有部署。仅支持平台托管应用（trpc、taf、blank）。支持四种更新模式；在 `Full` / `Config` 上额外添加 `batchRelease` 块时走分批发布：

| 模式 | YAML 字段 | 说明 |
|------|-----------|------|
| `Full` | `imageTag`（必填）, `batchRelease.strategy`（可选） | 全量更新（镜像 + 配置），重建 Workload 和 Pod；带 `batchRelease` 时为分批发布（镜像+配置） |
| `Config` | `batchRelease.strategy`（可选） | 仅更新配置，重建 Workload 和 Pod；带 `batchRelease` 时为分批发布（仅配置，复用当前镜像） |
| `Image` | `imageTag`, `strategy` | 仅更新镜像；strategy: `InplaceUpdate`（原地更新，推荐）或 `RollingUpdate` |
| `Grayscale` | `imageTag`, `instanceIDs` | 灰度更新指定实例，`instanceIDs` 用分号分隔 |

### 常用场景

```bash
# 全量更新（更新镜像和配置）
bkms-cli app deploy update --app myapp --env prod -f update-full.yaml

# 仅更新镜像（原地更新，推荐）
bkms-cli app deploy update --app myapp --env prod -f update-image.yaml

# 灰度更新指定实例
bkms-cli app deploy update --app myapp --env prod -f update-grayscale.yaml

# 分批发布：镜像+配置（Full + batchRelease，仅支持单个环境，实例数量沿用当前部署）
bkms-cli app deploy update --app myapp --env prod -f update-batch-release.yaml

# 分批发布：仅配置（Config + batchRelease，复用当前部署镜像）
bkms-cli app deploy update --app myapp --env prod -f update-batch-release-config.yaml

# 查询分批发布进度（update 提交后立即返回，不等待完成）
bkms-cli app deploy release status --app myapp --env prod

# 多环境同步更新
bkms-cli app deploy update --app myapp --env prod,staging -f update-image.yaml

# 按环境类型批量更新（test、development 类型下的所有环境）
bkms-cli app deploy update --app myapp --env-type test,development -f update-image.yaml
```

### YAML 示例

```yaml
# 全量更新（镜像 + 配置同时生效，重建 Workload 和 Pod）
updateMode: Full
imageTag: v1.1.0
```

```yaml
# 仅更新配置（不换镜像，重建 Workload 和 Pod，常用于 appspec 变更后重新部署）
updateMode: Config
```

```yaml
# 镜像原地更新（推荐，Pod 原地重启，不重建 Workload，影响最小）
updateMode: Image
imageTag: v1.1.0
strategy: InplaceUpdate
```

```yaml
# 滚动更新镜像（重建 Pod，适合需要优雅迁移的场景）
updateMode: Image
imageTag: v1.1.0
strategy: RollingUpdate
```

```yaml
# 灰度更新（仅更新指定 Pod，验证新版本）
updateMode: Grayscale
imageTag: v1.1.0
instanceIDs: "pod1;pod2"
```

```yaml
# 分批发布：镜像+配置（updateMode: Full + batchRelease，按工作空间发布策略逐批更新，提交后异步执行）
updateMode: Full
imageTag: v1.1.0
batchRelease:
  strategy: careful-rollout   # 发布策略 ID 或名称
```

```yaml
# 分批发布：仅配置（updateMode: Config + batchRelease，不换镜像，复用当前部署的镜像 Tag）
updateMode: Config
batchRelease:
  strategy: careful-rollout
# imageTag 在 Config 下会被忽略
```

### 分批发布说明

分批发布仅支持平台托管应用，且环境必须已有部署、实例数大于 0。通过现有更新模式 + `batchRelease` 块支持两种方式：

- **镜像+配置**：`updateMode: Full` + `imageTag` + `batchRelease.strategy`，按新镜像和当前配置分批发布。
- **仅配置**：`updateMode: Config` + `batchRelease.strategy`，CLI 使用当前部署记录的镜像 Tag，仅配置变更；`imageTag` 会被忽略。

- `batchRelease.strategy` 支持策略 ID 或名称，CLI 提交前会解析为策略 ID；可用 `bkms-cli workspace release-strategy list` 查询（见 [workspace-release-strategy.md](workspace-release-strategy.md)）。
- `batchRelease` 仅支持 `Full` / `Config`；`Image` / `Grayscale` 带 `batchRelease` 会在提交前报错。
- 旧的 `strategyID` / `releaseStrategy` 字段会被显式拒绝，请使用 `batchRelease.strategy`。
- 不支持 `replicas`、`strategy`、`instanceIDs` 字段。实例数量由 CLI 从当前部署记录获取后提交，不能修改；写了这些字段会在提交前报错。
- 仅支持单个 `--env`，不支持 `--env-type` 或逗号分隔多环境。
- `update` 提交成功后立即返回，服务端按批次推进。进度查询及暂停/继续/回退/跳过/回滚等操作使用 `bkms-cli app deploy release`（见 [app-deploy-release.md](app-deploy-release.md)）。

### 参数说明

| 参数 | 必填 | 说明 |
|------|------|------|
| `--app` | 是 | 应用 ID |
| `--env` | 二选一 | 环境名称（支持逗号分隔多环境；分批发布仅支持单个环境） |
| `--env-type` | 二选一 | 环境类型（支持逗号分隔）：development / test / staging / production，展开为该类型下所有环境；分批发布不支持 |
| `-f, --update-spec-file` | 是 | 更新 spec 文件路径 |
| `--workspace` | 否 | 工作空间 ID |

## delete

删除（卸载）应用在指定环境的部署。此操作会从集群中移除工作负载。`--env` 支持逗号分隔多环境，`--env-type` 支持按环境类型批量卸载。

- **helm 应用**：需通过 `--deploy-id` 指定要删除的部署记录 ID（从 `deploy list` 获取），且一次仅支持单个环境。
- **平台托管应用（trpc / taf / blank）**：删除整个环境部署，无需 `--deploy-id`。

### 常用场景

```bash
# 删除平台托管应用部署
bkms-cli app deploy delete --app myapp --env test

# 删除 helm 应用的指定部署
bkms-cli app deploy delete --app myapp --env test --deploy-id deploy1

# 删除多个环境部署
bkms-cli app deploy delete --app myapp --env test,staging

# 按环境类型批量卸载
bkms-cli app deploy delete --app myapp --env-type test,development
```

### 参数说明

| 参数 | 必填 | 说明 |
|------|------|------|
| `--app` | 是 | 应用 ID |
| `--env` | 二选一 | 环境名称（支持逗号分隔多环境） |
| `--env-type` | 二选一 | 环境类型（支持逗号分隔）：development / test / staging / production，展开为该类型下所有环境 |
| `--deploy-id` | helm 必填 | 部署记录 ID（helm 应用必须指定，从 `deploy list` 获取） |
