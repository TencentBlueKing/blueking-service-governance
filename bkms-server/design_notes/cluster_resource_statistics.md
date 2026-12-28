# 集群容量与空间资源统计

`pkg/core/cluster/capacity` 提供两类查询：

- `GetClusterCapacity`：供空间侧和平台侧的集群列表、详情展示整个集群的 CPU、内存和 Service IP 容量及使用情况。
- `GetClusterNamespaceUsages`：仅供平台总览按空间统计实例数和 CPU、内存的申请量与限制值。集群列表和详情不调用此方法。

两类查询均通过 BCS API 网关发起，单集群查询超时上限为 `30s`。PromQL 集中在 [promql.go](../pkg/core/cluster/capacity/promql.go) 中维护。

## 1. 集群资源统计（`GetClusterCapacity`）

### 1.1 数据来源与采集方式

每个集群并发查询 BCS 集群概览和 Service IP 已用数量。Service IP 上限由本地计算。

| 维度 | 数据来源 | 单位换算 | 说明 |
| --- | --- | --- | --- |
| CPU（总量 / Requests 装箱量 / 实际使用量） | BCS `GET /monitor/api/metrics/projects/{projectCode}/clusters/{clusterID}/overview` | 核（保留 2 位小数） | 直接复用 BCS 集群概览接口，确保集群装箱率、使用率与 BCS 页面口径一致 |
| 内存（总量 / Requests 装箱量 / 实际使用量） | 同上 | Bytes → GiB（`/ 1024^3`，保留 2 位小数） | 同上 |
| Service IP 上限（`Total`） | 本地根据 `bcs.ClusterNetworkSettings` 计算 | 个 | 见下方第 1.2 节 |
| Service IP 已用（`Used`） | BCS Monitor PromQL（见下方） | 个（四舍五入取整） | 空向量按 `0` 处理 |

Service IP 已用数量 PromQL：
```promql
count(kube_service_info{cluster_id="<clusterID>", provider="BK_MONITOR", cluster_ip!="", cluster_ip!="None"})
```
> 排除无 ClusterIP 的 `ExternalName` Service 与 `cluster_ip="None"` 的 Headless Service。

### 1.2 Service IP 上限计算

`CalcMaxServiceIPs` 按以下顺序确定上限：

1. 若 `NetworkSettings.MaxServiceNum > 0`，直接使用该值。虚拟集群的配置值未必等于 CIDR 地址数。
2. 否则解析 IPv4 `ServiceIPv4CIDR`，按 `2^(32 - prefixLen)` 计算地址总数，不扣减网络地址与广播地址。
3. 缺失或非法网段（含 `/0`）返回 `0`，表示上限不可用。

### 1.3 统计口径

BKMS 直接使用 BCS `/overview` 返回的 CPU 和内存数据，只做单位换算和舍入，不额外按 Pod 阶段过滤。BCS 的 BK Monitor 实现计算 Requests 时没有显式排除 `Succeeded` 或 `Failed` Pod。

## 2. 空间资源统计（`GetClusterNamespaceUsages`）

一个集群可以承载多个 BKMS 空间，一个空间的环境也可以分布在多个集群。BCS 集群概览只返回整集群的数据，无法区分各空间的资源。因此，平台接口 `GET /plat-mgt/workspaces/resource-usages` 通过环境绑定的集群 ID 和命名空间，将监控数据归到对应空间。

### 2.1 数据来源与采集方式

每个集群通过 `bcs-monitor` 的瞬时查询接口（`/v4/monitor/query/api/v1/query`）并发执行 **6 条 PromQL**：前两条统计实例状态，后四条统计容器声明的资源申请量和限制值。

| 指标常量 | PromQL | 用途 |
| --- | --- | --- |
| `MetricPodStatusPhase` | `count by (namespace, phase) (kube_pod_status_phase{cluster_id="<id>", provider="BK_MONITOR"} == 1)` | 统计各命名空间不同阶段的 Pod 数 |
| `MetricPodStatusReady` | `count by (namespace) (kube_pod_status_phase{..., phase="Running"} == 1 and on(namespace, pod) kube_pod_status_ready{..., condition="true"} == 1)` | 统计处于 `Running` 且 `Ready=true` 的健康运行实例数 |
| `MetricCPURequests` | `sum by (namespace) (kube_pod_container_resource_requests_cpu_cores{...} <activePodFilter>)` | 活跃 Pod 的容器 CPU Requests（核） |
| `MetricCPULimits` | `sum by (namespace) (kube_pod_container_resource_limits_cpu_cores{...} <activePodFilter>)` | 活跃 Pod 的容器 CPU Limits（核） |
| `MetricMemoryRequests` | `sum by (namespace) (kube_pod_container_resource_requests_memory_bytes{...} <activePodFilter>)` | 活跃 Pod 的容器内存 Requests（转换为 GiB） |
| `MetricMemoryLimits` | `sum by (namespace) (kube_pod_container_resource_limits_memory_bytes{...} <activePodFilter>)` | 活跃 Pod 的容器内存 Limits（转换为 GiB） |

其中 `<activePodFilter>` 仅用于空间统计的 4 条 Requests / Limits 查询：
```promql
and on(namespace, pod) (kube_pod_status_phase{cluster_id="<id>", provider="BK_MONITOR", phase=~"Pending|Running"} == 1)
```

### 2.2 空间资源汇总方式

统计范围是空间内环境绑定的命名空间，不按应用归属过滤。非 BKMS 部署的 Pod 也按以下规则参与统计。

1. [loadNamespaceUsages](../pkg/platmgt/overview/loader.go) 对每个物理集群调用一次 `GetClusterNamespaceUsages`，得到按命名空间分组的指标。
2. [aggregateWorkspaceUsages](../pkg/platmgt/overview/service.go) 在每个空间内按 `(集群 ID, 命名空间)` 去重。多个环境共用同一集群的同一命名空间时，环境分别计数，资源和实例只计一次。
3. `results` 返回各空间的实例数、CPU 和内存的 Requests / Limits，**不代表实时 CPU、内存消耗**。`statistics` 返回平台实例数，按 `(集群 ID, 命名空间)` 跨空间去重。

### 2.3 实例数统计口径

- `Succeeded` 阶段的 Pod（如已完成的一次性 Job）**不计入** `InstanceCount`。
- `RunningInstanceCount` 仅统计 `phase="Running"` 且 `Ready=true` 的 Pod，并以同次查询中 `Running` 总数为上限（防止两条查询采样时间略有错位导致就绪数超过运行数）。
- `AbnormalInstanceCount = InstanceCount - RunningInstanceCount`，包含 `Pending`、`Failed`、`Unknown` 以及处于 `Running` 但未 Ready（如探针失败、CrashLoopBackOff）的 Pod。
- `PendingInstanceCount` 为 `phase="Pending"` 的 Pod 数量（属于 `AbnormalInstanceCount` 的子集）。

### 2.4 Requests / Limits 统计口径

- 只累加 `Pending` 和 `Running` Pod 的资源声明，避免尚未清理的终态 Pod 抬高用量。与实例数不同，`Failed` 和 `Unknown` Pod 计入异常实例，但不计入 Requests / Limits。
- 集群概览还可能包含系统命名空间和未绑定到 BKMS 的命名空间。由于统计范围和 Pod 过滤条件不同，各空间的 Requests 之和不一定等于集群概览的 Requests。

### 2.5 已知数据限制

- 当前监控未采集 `kube_pod_status_reason`，暂无法在 `Failed` 阶段中单独排除已驱逐（`Evicted`）但未清理的 Pod。
- 缺少 `namespace`（或 `phase`，对 `MetricPodStatusPhase` 而言）标签的异常样本会被跳过并打印警告日志。

---

## 3. 错误处理与降级策略

- **集群容量查询（`GetClusterCapacity`）**：
  - BCS `/overview` 失败：视为集群容量查询失败，丢弃结果并返回 `*MetricError{Name: MetricClusterOverview}`。
  - 仅 Service IP 查询失败：保留已成功获取的 CPU 与内存数据，同时返回 `*MetricError{Name: MetricServiceIPUsed}`，由调用方决定报错或局部降级展示。
- **命名空间用量查询（`GetClusterNamespaceUsages`）**：
  - 6 条查询使用 `errgroup.WithContext` 并发执行，任一条失败即取消同组其余查询并返回 `*MetricError`。
  - 平台总览保留其他集群的统计结果，将 `statistics.incomplete` 置为 `true`，并在受影响空间的 `failedClusters` 中列出失败集群。
- **对外错误文案**：统一通过 `FormatQueryError` 将上游 `bcs.MonitorError` / `MetricError` 映射为本地化提示，不向上游透传原始 PromQL 或监控响应详情。

---

## 4. 跨租户与身份约定

本包本身不感知租户切换逻辑，直接通过 `platformaccount.MustGetCaller(ctx)` 初始化 BCS 客户端。
- 空间侧调用：请求上下文已处于当前空间所属租户。
- 平台管理跨租户调用：由 `pkg/platmgt/overview` 在调用前按集群所属租户解析虚拟账号并写入上下文；跨租户缺失平台虚拟账号时拒绝回退管理员身份，直接记录错误并跳过该集群查询。
