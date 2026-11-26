# 北极星接入点

## 1. 背景

社区版业务使用自建北极星（如腾讯云 TSE 北极星），一个空间内不同集群可能连接不同的北极星。北极星在平台内有 4 条链路：

| 链路 | 改造前的接入信息来源 |
| --- | --- |
| 服务注册（OpenAPI） | depservice `polaris` 服务 `default` 方案的 `baseUrl`，请求不带鉴权头 |
| 实例注册（集群 `bcs-polaris-operator`） | 集群插件安装参数 |
| 实例查询（SDK） | 进程级单例，启动时用 `config.Polaris.Address/JoinPoint` 初始化 |
| tRPC 框架配置 | 只注入 `plugins.registry.polaris.service`，不注入地址 |

方案：空间管理员登记“北极星接入点”，再把接入点绑定到集群；环境、北极星配置、operator 都由集群绑定推导出所用接入点。
4 条链路都改为从**解析得到的接入点**（`accesspoint.AccessPoint`）取接入信息，不再各自读全局配置。

## 2. 接入点类型与能力

| 类型 | ID | 来源 | 是否入库 |
| --- | --- | --- | --- |
| `platform` 平台托管 | 固定为 `platform` | SDK 地址取自 `config.Polaris`，OpenAPI 地址取自 depservice `polaris/default` 方案的 `baseUrl` | 否，不可编辑 |
| `workspace` 空间自建 | ObjectID hex | 空间管理员登记 | 是 |

自建接入点只登记 `clientHosts`（IP 或域名，1–10 个），端口固定：OpenAPI 为 `8090`，SDK 为 `8091`。
OpenAPI 只用第一个地址（`http://{clientHosts[0]}:8090`），SDK 使用全部地址（`host:8091`）。
地址由用户填写、平台主动访问，为避免 SSRF：建立连接前按解析后的 IP 拒绝回环、链路本地（含云元数据地址）与未指定地址；
不跟随重定向；非北极星的响应不回显响应体。内网私有地址不限制，自建北极星通常就部署在内网。

两类接入点的差异全部表达为能力字段（`accesspoint.Capabilities`，`CapabilitiesOf(kind)`）。**后端只看能力，不判断接入点类型或版本**。
能力不通过接口下发：两类接入点不会同时出现（见第 3 节），前端按 `/frontend-features` 区分两种模式即可：

| 能力 | `platform` | `workspace` | 消费方 |
| --- | --- | --- | --- |
| `weightFactor` 权重因子、动态权重 | true | false | 05 |
| `namespaceSource` 命名空间来源 | `fixed`（Test/Production/Development/Pre-release） | `live`（实时读取北极星） | 05 |
| `serviceTokenRequired` 引入已有服务时需服务 Token | true | false | 05 |
| `injectClientToken` 向 Pod 注入 `{instanceKey}_polarisToken` | true | false | 05 |

## 3. 两版差异的处理

内部版与社区版同仓，差异只由配置驱动，不在代码里散落版本判断，内部仓库不新增 overlay 文件。

| 配置 | 默认值 | 社区版 | 内部版 |
| --- | --- | --- | --- |
| `polaris.allowWorkspaceAccessPoints` | `false` | `true` | `false` |
| `polaris.address` / `polaris.joinPoint` | 空 | 不使用 | `joinPoint` |

开关决定集群使用哪种接入点，两种模式互斥，不做隐式回退：

- `allowWorkspaceAccessPoints=true`：只有空间自建接入点，集群必须显式绑定，未绑定的集群不能使用北极星；
  平台托管接入点不出现在列表中，也不能被绑定。

`allowWorkspaceAccessPoints=false` 时：

- 只有平台托管接入点，所有集群自动使用它，用户无需操作；
- 第 6 节的接入点接口全部不注册（`server.go` 按开关决定是否调用 `accesspoint.Register`）。
  平台托管接入点的能力与命名空间只由后端通过 `Resolver` 在进程内使用，前端沿用现有界面，不需要通过接口读取。

前端通过 `GET /frontend-features`（`pkg/misc/frontendfeature`）读取 `polarisWorkspaceAccessPoint`，
它的值就是 `allowWorkspaceAccessPoints`。为 false 时前端隐藏接入点管理、集群绑定、组件安装等入口。
开关只由后端配置决定，不另设前端部署变量，避免前后端两份配置不一致；前端隐藏入口只是展示层面的处理，
后端接口仍按上面的规则各自拦截。

内部版的私有 SDK 通过 go.work replace 替换 `libs/bkms-adapter`，见第 7 节。

## 4. 解析规则

`accesspoint.Resolver`（`NewResolver(db)`，也由 `accesspoint.FxModule` 提供）是各链路获取接入点的唯一入口：

| 方法 | 规则 | 调用方 |
| --- | --- | --- |
| `ResolveByID(ctx, ws, id)` | `platform` 返回平台托管接入点（不可用时 `ErrAccessPointNotFound`，见 4.1）；其余 ID 查库且必须属于该空间，否则 `ErrAccessPointNotFound` | 02、04 |
| `ResolveByCluster(ctx, ws, clusterID)` | `allowWorkspaceAccessPoints=false` 返回平台托管；否则查集群绑定，未绑定返回 `ErrClusterNotBound`，不回退平台托管（见 4.2） | 03、04、05 |
| `ResolveIDsByClusters(ctx, ws, clusterIDs)` | 规则同 `ResolveByCluster` 的批量版本，只返回集群 ID 到接入点 ID 的映射，未绑定的集群不在结果中；用于环境输出的 `polarisAccessPointID` | 03 |
| `ResolveForPolarisConfig(ctx, cfg)` | `cfg.AccessPointID` 为空（内部版存量数据）或为 `platform` 按平台托管处理；其余按配置所属应用的空间调用 `ResolveByID` | 05、06（见第 7 节） |

- 解析结果里的 Token 是明文，只在服务端内部使用，不能出现在接口响应、日志与审计记录中。
- 数据库查询失败返回包装后的错误，**不静默回退**到平台托管接入点，避免把服务注册到错误的北极星。
- `ResolveForPolarisConfig` 的参数是接口 `PolarisConfigRef`（由 `polaris.PolarisConfig` 实现），
  因为 `addon/polaris` 依赖本包，本包不能反向引用 `polaris.PolarisConfig`。
  `PolarisConfig` 上没有空间 ID，因此需要多查一次应用。

### 4.1 平台托管接入点是否可用

`PlatformAvailable()` 等价于 `allowWorkspaceAccessPoints=false`：平台托管接入点只在不允许空间自建接入点时可用。
此时它是唯一的接入点，内部版可以不配地址，由私有 SDK 使用内置接入点。
`polaris.address` / `polaris.joinPoint` 只在这种模式下使用，开关打开时即使配置了也不提供平台托管接入点。

不可用时，平台托管接入点不出现在接入点列表中，解析 `platform` 返回 `ErrAccessPointNotFound`。

存量 `PolarisConfig`（`accessPointID` 为空）只来自内部版，内部版的平台托管接入点总是可用，因此不受影响；
社区版没有存量数据，不需要为存量配置放宽这条规则。

### 4.2 开关打开时集群必须显式绑定

允许空间自建接入点时，集群只能使用绑定的自建接入点，`PolarisClusterBinding.AccessPointID` 不会是 `platform`。
未绑定的集群没有托底，`ResolveByCluster` 直接返回 `ErrClusterNotBound`，
避免管理员解绑后集群悄悄换到另一个北极星。集群绑定视图与环境的 `polarisAccessPointID` 在未绑定时都为空。

### 4.3 删除接入点要检查北极星配置

`PolarisConfig.accessPointID` 记录的是服务实际所在的北极星，不随环境或绑定变化。
生效环境清空后集群可以被解绑，此时接入点已没有绑定，但配置仍固定在它上面。
如果允许删除，配置之后的 `ResolveForPolarisConfig` 会返回 `ErrAccessPointNotFound`，删除服务、查询实例都无法进行，
北极星上的服务成为孤儿。

因此删除接入点（02）要同时满足两个条件，任一不满足都返回 `ErrAccessPointInUse`：

1. 没有绑定集群；
2. 没有北极星配置的 `accessPointID` 等于它。错误详情中列出这些配置的应用与名称。

第 2 条的查询是 `polaris` store 中的 `ListConfigUsagesByAccessPoint(ctx, db, accessPointID)`。
本包只声明同签名的函数类型 `accesspoint.ConfigUsageLister`，由删除接口的 handler 把 `polaris.ListConfigUsagesByAccessPoint`
传给删除逻辑：`addon/polaris` 依赖本包，本包不能直接调用它；`accesspoint/handler` 引用 `addon/polaris` 不构成循环。
相反方向不需要限制：配置固定在接入点上，生效环境为空时换绑原来的集群不会影响配置后续的操作。

### 4.4 移除空间集群要先解绑

集群从空间移除后，它的绑定记录不会出现在集群绑定视图中，却仍会阻止删除接入点。
因此 `binding` 包向 `workspace/cluster` 注册 `PreRemoveHook`（`polaris.check_cluster_binding`），
集群仍绑定接入点时返回 `cluster.ClusterInUseError{PolarisBound: true}`，需先解绑再移除。
检查由本模块注册而不是由 `workspace/cluster` 直接查询绑定，核心模块不依赖北极星。

### 4.5 北极星配置按接入点路由（05）

- **推导与固定**：创建配置时对生效环境逐个调用 `ResolveByCluster`，所有环境必须得到同一个接入点，
  否则返回 `ErrAccessPointMismatch`（错误信息带上两个环境名），集群未绑定返回 `ErrClusterNotBound`（带环境名）；
  生效范围为空时使用平台托管接入点，不可用时返回 `ErrScopeEnvRequired`。结果写入 `PolarisConfig.accessPointID`。
  修改生效范围时只校验新加入的环境，它们的集群必须绑定到配置固定的接入点。
- **OpenAPI 路由**：`PolarisPlatformManager` 用 `depservice.WithPlanConfig` 在单次调用内覆盖 `polaris/default` 方案的
  `baseUrl`，并带上接入点 Token（`X-Polaris-Token`）与 `isUntrusted` 标记，不修改库中的方案。
  创建时 provider 把 `accessPointID` 写入依赖服务实例的配置，更新与删除按实例记录解析接入点；
  导入已有服务的接口带可选的 `accessPointID`，为空表示平台托管接入点。解析失败返回错误，不回退平台托管接入点。
- **能力落地**：
  - `serviceTokenRequired=false` 时导入不要求、不校验服务 Token；PolarisConfig CR 的 `token` 每次下发时取接入点的 Token，
    因此更换接入点 Token 后下次部署或重新绑定即生效；为 true 时沿用配置中的服务 Token。
  - `injectClientToken=false` 时环境变量不含 `{instanceKey}_polarisToken`。
  - `weightFactor=false` 时拒绝开启权重因子与动态权重（`ErrWeightFactorUnsupported`），关闭请求直接忽略；
    CR 不下发 `dynamicWeight`，调整环境权重的 JSON Patch 也只改权重。
  - 命名空间（`AccessPoint.AllowsNamespace`）：`fixed` 只允许固定列表（`ErrInvalidNamespace`）；
    `live` 不预先读取北极星，命名空间不存在时按北极星服务端的配置处理：默认开启 `namespace.autoCreate`，
    创建服务时会自动创建命名空间；查询已有服务时返回服务不存在。
- **tRPC 框架地址**：暂不实现，`PolarisRegistryPatcher` 不向框架配置注入北极星地址。
- **输出**：配置的创建、更新、查询输出 `accessPointID`（存量配置为 `platform`）与 `accessPointName`。

## 5. 数据模型

两个集合都是租户集合（`TenantScoped: true`），索引见迁移 `000028_polaris_access_points_idx`。
该迁移还给 `polaris_configs` 新增了 `accessPointID` 索引，供删除接入点前查询（见 4.3）。

| 集合 | 模型 | 索引 |
| --- | --- | --- |
| `polaris_access_points` | `PolarisAccessPoint` | 唯一 `workspaceID + name` |
| `polaris_cluster_bindings` | `PolarisClusterBinding` | 唯一 `workspaceID + clusterID`（不做跨空间唯一）；`workspaceID + accessPointID` |

- 自建接入点的 Token 选填，通过 store 的 Encode/Decode 钩子用 `crypto.AESEncrypt` 加密存储。
  Token 只写入 `PolarisConfig` CR，不放进 operator 安装参数，不注入 Pod；更换 Token 下次部署生效。
- `lastConnectivity` 记录最近一次连通测试：`{ok, reason, message, consoleAuth, checkedAt}`，
  `reason` 取值 `networkUnreachable` / `tokenInvalid`。
- `PolarisConfig` 新增 `accessPointID`：创建时由生效环境的集群绑定推导并固定，之后不变；为空表示平台托管。


### 5.1 组件安装复用集群插件接口

`bcs-polaris-operator` 是内置的集群 Addon（`clusteraddon/assets/addons/bcs-polaris-operator.yaml`，
名称为 `accesspoint.OperatorAddonName`），环境的“集群组件”页也能安装它。北极星不单独提供安装接口，

## 6. REST API 契约

路由注册在 `accesspoint/router.go`，handler 在 `accesspoint/handler`，请求与响应结构在 `accesspoint/serializer`。
接入点管理的 6 个接口已实现，业务逻辑在 `accesspoint.Manager`；集群绑定的 3 个接口与组件期望 values 接口在 `accesspoint/binding`。

| 接口 | 路由 | 权限 | 实现方 |
| --- | --- | --- | --- |
| 接入点列表 | `GET /workspaces/{ws}/polaris-access-points` | 空间查看 | 已实现 |
| 创建接入点 | `POST /workspaces/{ws}/polaris-access-points` | 空间编辑 | 已实现 |
| 更新接入点 | `PATCH /workspaces/{ws}/polaris-access-points/{accessPointID}` | 空间编辑 | 已实现 |
| 删除接入点 | `DELETE /workspaces/{ws}/polaris-access-points/{accessPointID}` | 空间编辑 | 已实现 |
| 连通测试 | `POST /workspaces/{ws}/polaris-access-points/connectivity-test` | 空间编辑 | 已实现 |
| 命名空间 | `GET /workspaces/{ws}/polaris-access-points/{accessPointID}/namespaces` | 空间查看 | 已实现 |
| 替换绑定集群 | `PUT /workspaces/{ws}/polaris-access-points/{accessPointID}/clusters` | 空间编辑 | 已实现 |
| 集群绑定视图 | `GET /workspaces/{ws}/polaris-clusters` | 空间查看 | 已实现 |
| 绑定单个集群 | `PUT /workspaces/{ws}/polaris-clusters/{clusterID}` | 空间编辑 | 已实现 |
| 组件期望 values | `GET /workspaces/{ws}/polaris-operator-values?accessPointID=` | 空间查看 | 已实现 |

以上接口只在 `allowWorkspaceAccessPoints=true` 时注册，此时平台托管接入点不可用，因此接口只处理空间自建接入点：
列表不返回平台托管接入点，路径中的 `accessPointID` 传 `platform` 时返回 `NOT_FOUND`。

另有全局接口 `GET /frontend-features`（登录即可访问，已实现）向前端下发 `polarisWorkspaceAccessPoint`，见第 3 节。

更新接口的字段都是指针：缺省表示不修改；`token` 显式传空字符串表示清除。
创建与更新接口只处理接入点本身，不携带绑定的集群，绑定集群使用替换绑定集群或绑定单个集群接口。

serializer 只用 binding 校验必填。地址格式、数量上限、名称重复由领域逻辑校验。

### 6.1 错误码

领域错误定义在 `accesspoint/errors.go`，handler 统一用 `accesspoint.APIError(err, msg)` 包装。
错误码（决定 HTTP 状态码）用仓库通用的 `bkerrs.ErrCode`；只有前端需要按类型做特殊处理、而不只是展示错误信息的错误，
才附带详情码（`bkerrs.ErrDetailCodePolaris*`），与仓库已有的 `ENV_CLUSTER_NAMESPACE_OCCUPIED` 等一致：

| 领域错误 | 错误码 | 详情码 | 触发场景 |
| --- | --- | --- | --- |
| `ErrAccessPointNotFound` | `NOT_FOUND` | 无 | 接入点不存在或不属于该空间 |
| `ErrAccessPointNameExists` | `ALREADY_EXISTS` | 无 | 名称重复 |
| `ErrAccessPointConflict` | `ABORTED` | 无 | 修改地址或 Token 时，连通测试期间接入点被其他请求修改或删除 |
| `ErrAccessPointInvalid` | `INVALID_ARGUMENT` | 无 | 地址格式错误、数量越界、集群不在候选范围内 |
| `ErrConnectivityFailed` | `INVALID_REQUEST` | 无 | 保存前重跑连通测试未通过（网络不通、Token 无效），失败原因写在错误信息里 |
| `ErrClusterNotBound` | `INVALID_REQUEST` | 无 | 允许自建接入点时，北极星配置选择了未绑定集群上的环境，或将被使用的环境改到未绑定集群 |
| `ErrAccessPointInUse` | `INVALID_REQUEST` | `POLARIS_ACCESS_POINT_IN_USE` | 删除仍绑定集群、或仍有北极星配置锁定使用的接入点 |
| `ErrClusterInUse` | `INVALID_REQUEST` | `POLARIS_CLUSTER_IN_USE` | 解绑或换绑的集群上有环境被北极星配置使用 |
| `ErrAccessPointMismatch` | `INVALID_REQUEST` | 无 | 允许自建接入点时，修改被北极星配置使用的环境的集群，新集群解析出的接入点与配置锁定的接入点不一致 |
| `ErrAccessPointUnreachable` | `INVALID_REQUEST` | 无 | 实时读取自建北极星的命名空间失败 |

- 结构化的连通失败原因由连通测试接口的 `reason` 返回，前端在保存前调用它展示；保存失败时展示错误信息即可。
- 前端可以通过 `/frontend-features` 隐藏入口、通过环境的 `polarisAccessPointID` 过滤可选环境，
  因此 `CLUSTER_NOT_BOUND` 不需要详情码。
- 两个 `IN_USE` 详情码在 `extras` 中列出占用方（集群、北极星配置）供前端展示。领域错误实现 `Extras()`，
  由 `APIError` 统一附加。`POLARIS_CLUSTER_IN_USE` 的 `extras` 为
  `{"clusterIDs": [...], "configs": [{"clusterID", "envName", "appID", "configName"}]}`（`ClusterInUseError`）。

## 7. SDK 适配层与实例查询（06）

`libs/bkms-adapter/polaris` 只提供按接入点多实例化的工厂，原来的进程级单例 `Provider` / `Init` 已移除：

```go
type Consumer interface {
    GetInstances(ctx context.Context, namespace, serviceName string) ([]*Instance, error)
    Close() error
}

func NewConsumer(ctx context.Context, joinPoint string, addresses []string) (Consumer, error)
```

- 开源实现不支持 `joinPoint`，忽略它并通过 `slog` 告警，只使用 `addresses`；`addresses` 为空时返回错误
  （开源 SDK 本身也要求地址非空，改造前单例在这种情况下同样启动失败）。
- 进程内同时存在多个 SDK 上下文，开源实现因此关闭了两项进程级共享资源：统计上报（每个上下文默认监听 28080 端口）
  与本地缓存持久化（默认共用 `./polaris/backup`，不同接入点上的同名服务会互相覆盖）。
- 内部私有实现（`bkms-adapter-te`）需要提供同名的 `Consumer` 与 `NewConsumer`，可以继续保留自己的 `Provider`，
  bkms-server 已不再引用它。接口只依赖 `context`、字符串与 `Instance`，私有 SDK 可以满足。

`pkg/infras/polaris` 在适配层之上维护进程级的消费端池：

- `GetInstances(ctx, endpoint, namespace, serviceName)` 按 `Endpoint{Name, JoinPoint, Addresses}` 选择消费端，
  调用方通过 `AccessPoint.SDKEndpoint()` 得到它。缓存键是 `joinPoint + 排序后的地址列表` 的 SHA-256，
  名称不参与，因此改名不会重建消费端；地址修改后旧缓存键不再被引用。
- 懒加载、并发安全：同一缓存键的并发首次请求用 singleflight 只创建一个消费端；创建失败不缓存，下次请求重试。
- 数量上限 200，超限返回 `ErrTooManyConsumers`；后台每 5 分钟清理超过 30 分钟未使用的消费端并调用 `Close`。
- 创建或查询失败的错误信息带接入点名称；各接入点的消费端相互独立，一个接入点不可达不影响其他接入点。

调用方都按 `ResolveForPolarisConfig` 解析配置固定的接入点后查询：`PolarisPlatformManager.ListPolarisServiceInstances`
（实例列表、实例 watch 插件、实例匹配都经由它，同一次调用内按接入点 ID 只解析一次）与 `instancestats.Collector`。
存量配置（`accessPointID` 为空）解析为平台托管接入点，查询行为与改造前一致。

启动时 `webserver` 只在平台托管接入点可用（`allowWorkspaceAccessPoints=false`）时用 `accesspoint.PlatformSDKEndpoint()`
预热消费端，失败即退出，与改造前一致；允许空间自建接入点时跳过预热。预热的端点与解析得到的平台托管接入点相同，会被实例查询复用。

