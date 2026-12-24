# bkms-cli app gpa Reference

`bkms-cli app gpa` 用于查看应用在指定环境的 GPA（General Pod Autoscaler，自动扩缩容）配置及其在集群中的运行状态。每个应用在每个环境下最多有一份 GPA 配置。当前仅提供只读的 `get` 子命令；创建、修改、启停、删除请在平台页面操作。

GPA 支持两种扩缩容模式，可同时配置：

- 指标模式（`metrics`）：按 CPU / 内存平均使用率阈值在 `minReplicas` 和 `maxReplicas` 之间自动扩缩。
- 定时模式（`timeRanges`）：按 Crontab 表达式在命中时间段时将副本数调整为 `desiredReplicas`。

## 常用场景

查看某环境的 GPA 配置与当前状态。默认以表格展示扁平化摘要，`METRICS` 形如 `cpu:70%, memory:80%`，`TIME RANGES` 形如 `0 9 * * 1-5 => 3; 0 22 * * * => 1 (disabled)`。当运行状态存在异常信息时，表格下方会额外输出 `Status message: ...`。

```bash
bkms-cli app gpa get --app my-app --env prod
```

需要完整字段（规则备注、`status.statusMessage`、创建/更新时间等）或用于脚本处理时，使用结构化输出。

```bash
bkms-cli app gpa get --app my-app --env prod -o json
bkms-cli app gpa get --app my-app --env prod -o yaml
```

用 jq 表达式提取关键字段，例如判断扩缩容是否正常、当前副本数是多少。

```bash
bkms-cli app gpa get --app my-app --env prod -o 'jq=.status.phase'
bkms-cli app gpa get --app my-app --env prod -o 'jq=.status.currentReplicas'
bkms-cli app gpa get --app my-app --env prod -o 'jq=[.timeRanges[] | select(.enabled) | .schedule]'
```

## get

`get` 需要 `--app`（应用 ID 或名称）和 `--env`（环境名称）。

### 未配置与异常情况

- 未配置 GPA：默认/table 模式输出 `GPA is not configured for app <app> in env <env>`；`-o json/yaml/jq` 输出 `null`。两种情况均正常退出（exit 0），脚本中可用 `-o json` 并判断是否为 `null`。
- 环境不存在：报错退出，提示 `environment "<env>" not found for app "<app>"`。
- 已配置但已关闭（`enabled=false`）或集群中尚未生成 GPA 资源：`status` 为 `null`，表格中 `PHASE`、`CURRENT`、`DESIRED`、`LAST SCALE TIME` 为空。

### 返回字段

| 字段 | 说明 |
|------|------|
| `name` | 配置名称（同集群中 GPA 资源名） |
| `appID` / `envName` | 所属应用与环境 |
| `minReplicas` / `maxReplicas` | 最小 / 最大副本数 |
| `metrics[]` | 指标模式规则：`resource`（cpu / memory）、`averageUtilization`（使用率阈值，百分比） |
| `timeRanges[]` | 定时模式规则：`schedule`（5 段 Crontab）、`desiredReplicas`、`enabled`、`remark` |
| `computeByLimits` | true 时使用率以 limits 为基准计算，false 时以 requests 为基准 |
| `enabled` | 是否启用；false 时对工作负载不生效 |
| `createdAt` / `updatedAt` | 创建 / 更新时间 |
| `status` | 集群运行状态，可能为 `null` |
| `status.currentReplicas` / `status.desiredReplicas` | 当前 / 期望副本数 |
| `status.lastScaleTime` | 上次扩缩容时间（可能为空） |
| `status.phase` | 健康状态，见下表 |
| `status.statusMessage` | 异常 condition 的信息汇总，正常时为空 |

### phase 取值

| 值 | 含义 |
|------|------|
| `Active` | 扩缩容正常运作，副本数在 min/max 范围内 |
| `Limited` | 扩缩容逻辑正常，但已触达 min/max 边界 |
| `Paused` | 指标获取失败或无效，扩缩容被暂停 |
| `Failed` | 无法访问目标工作负载（不存在、API 不可达、权限不足等） |
| `Initializing` | 刚下发，控制器尚未写入状态，稍候会转为其他状态 |
| `Unknown` | 状态无法解析 |
