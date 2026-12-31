<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# RUM 数据模型

SDK 的数据模型遵循一个明确边界：浏览器上报可重放、可关联的原始 RUM Span，服务端负责跨事件聚合。本文解释 OTLP 层级、字段分层、关联关系、时间语义和派生规则；逐字段定义见[遥测字段字典](./telemetry-reference.md)。

## OTLP 层级

Exporter 使用 OTLP/HTTP JSON。请求主体遵循 OpenTelemetry Trace 导出结构：

```text
resourceSpans[]
└── resource.attributes[]          应用、环境、SDK、设备、采样率
    scopeSpans[]
    ├── scope.name = "bk-rum"
    └── spans[]
        ├── traceId / spanId / parentSpanId
        ├── name / kind / startTimeUnixNano / endTimeUnixNano
        ├── attributes[]           RUM 上下文与事件字段
        ├── events[]               exception、Long Task 归因等
        ├── links[]                关联请求对应的后端 Trace
        └── status                 OpenTelemetry Span Status
```

`/v1/rum` 是本 SDK 约定的接收路径，但 Body 仍是 OTLP Trace JSON，不是自定义扁平 JSON 数组。

## 五层字段

| 层级               | 示例                                                        | 生命周期      | 负责方                     |
| ------------------ | ----------------------------------------------------------- | ------------- | -------------------------- |
| Resource           | `service.name`、`telemetry.sdk.version`、`session.sample_rate` | SDK 实例固定  | 配置解析和 Device Resource |
| OpenTelemetry Span | `traceId`、`spanId`、`kind`、开始/结束时间、Status          | 单个 Span     | OpenTelemetry Provider     |
| RUM 运行时上下文   | `session.id`、`view.id`、`action.ids`、`user.id`               | 随运行时变化  | `RumRuntimeContext`        |
| RUM 分类     | `span_type`                                 | 单个原始 Span | 内置插件或手动 API         |
| 领域字段           | `resource.*`、`vital.*`、`error.*`、`blank_screen.*`        | 单项能力决定  | 对应插件                   |

服务端派生字段不属于以上五层，不应伪装成浏览器原始字段。

## Resource 属性

Resource 在构造时创建，同一 SDK 实例的全部 Span 共用。基础字段包括：

| 字段                          | 来源                                         |
| ----------------------------- | -------------------------------------------- |
| `service.name`                | `application.name`                           |
| `service.version`             | `application.version`，未配置时不存在        |
| `deployment.environment.name` | `application.environment`，默认 `production` |
| `session.sample_rate`         | 解析后的 `session.sampleRate`                |
| `telemetry.sdk.name`          | 固定 `blueking`                            |
| `telemetry.sdk.language`      | 固定 `webjs`                                 |
| `telemetry.sdk.version`       | 当前 npm 包版本                              |

默认开启 Device 时，还会写入 `user_agent.name`、`user_agent.version`、`user_agent.os.name` 和 `device.type` 四个字段，全部来自 UA / UA-CH 解析。SDK 不读取设备内存或逻辑处理器数。Resource 在构造时经过 `privacy.redactAttributes`。授权采集后，Chrome / Edge 可通过 `fullVersionList` 补全浏览器版本，整份 Resource 随即重新脱敏。首批与后续 Span 共用最终快照。

## 关联模型

```text
User（业务提供，可变）
└── Session（15 分钟无活动 / 最长 4 小时）
    ├── View A（初始加载）
    │   ├── Action 1
    │   │   ├── Request / Resource
    │   │   └── Error / Long Task
    │   ├── Vital
    │   └── Blank Screen
    └── View B（SPA、手动、BFCache 或 Session 续期）
        └── ...
```

- `user.id`：业务方传入，可在 Session 内变化。
- `session.id`：Session 插件生成，是采样和访问会话边界。
- `view.id`：每个 View 新生成，是普通 RUM Span 的必要关联字段。
- `action.id`：自动/手动 Action 自身的单个字符串身份。
- `action.ids`：Resource/Error/Long Task 的关联数组，按事件发生时间匹配全部 Action 区间及 Session/View；多个窗口可重叠，不双写单值字段。

普通 Span 没有有效 Session 和 View 时不会导出。Session 生命周期 Span允许没有 View。

## Span 标识与时间

| 字段                      | 含义                                                 |
| ------------------------- | ---------------------------------------------------- |
| OTLP `traceId` / `spanId` | OpenTelemetry 调用链标识，也是原始 Span 的唯一标识   |
| Span start/end            | 事件在 Trace 时间轴上的区间，OTLP 序列化为纳秒字符串 |

服务端使用 `traceId + spanId` 做原始 Span 幂等和调用链还原，没有额外的事件 ID 字段。瞬时事件的开始时间就是事件发生时间；Resource 等区间 Span 的 start/end 表示真实持续区间。

PerformanceObserver 的回调时间可能晚于事件发生时间。Resource/Long Task 使用条目时间创建 Span并回查上下文；Vital 快照的 Span 时间是指标发生时刻，身份使用所属 document/activation/view 的起点。

各类 Span 的 start/end 口径：

| `span_type`                | start                                                        | end                                                   |
| -------------------------- | ------------------------------------------------------------ | ----------------------------------------------------- |
| `resource`（静态资源）     | Resource Timing `startTime`                                  | start + 条目 duration                                 |
| `resource`（Fetch/XHR）    | 有匹配条目时同静态资源；否则为业务调用时刻                   | 条目结束；无条目时为回退完成时刻（`timing.incomplete=true`） |
| `long_task`                | 条目 `startTime`                                             | start + duration                                      |
| `action`（自动点击）       | 点击事件时刻                                                 | `activity_end` 为最后一次页面活动（Span duration 可派生稳定耗时）；`no_activity` 为瞬时；超时/中断为截止或中断时刻 |
| `vital`                    | 指标发生时刻：FCP/LCP/TTFB 取条目时刻，CLS 取 `vital.cls.time`，INP 取 `vital.inp.time`；未知时取观测时刻。均限制在所属 View 区间内 | 同 start                                              |
| `session` / `view` / `websocket` / `error` / `custom` | 事件发生时刻（浏览器事件使用 `Event.timeStamp`）  | 同 start                                              |

`action` 的关联窗口（决定哪些 Resource/Error/Long Task 写入 `action.ids`）比 Span 区间多出最后活动后的 100ms 安静确认，二者分开维护：Span 只表达动作本身。

Fetch/XHR 的 Session/View/Action 归属在业务调用时固化；拿到 Resource Timing 后只改写导出的起止时间，使 `span.start` 与 `timing.start_time` 对应，与静态资源可在同一瀑布图中对齐。

Vital 的 View 区间使用与 PerformanceEntry 一致的相对时间，独立保存 epoch 时间用于身份和上报，避免墙钟调整或休眠漂移导致错归属。活跃 View 在快照生成时读取最新用户及业务属性；结束时冻结完整上下文，迟到指标不会带入新 View 的用户，也不会补回已删除的属性。

## 生命周期事件

Session、View 和 WebSocket 使用瞬时生命周期 Span：

- `span_type=session`：`session.phase=start|rotate|end`
- `span_type=view`：`view.phase=start|update|end`
- `span_type=websocket`：`websocket.phase=connect|open|error|close`，名称为 `websocket.<phase> <url.template>`；无模板时只保留阶段。

这些 Span 的开始时间与结束时间相同；持续时间由相邻生命周期事件的时间戳在服务端推导，不通过一个数小时不结束的长 Span 表达。

View 每次发出 start/update/end 都会在内部递增 `view.version`，`beforeSend` 仍可见，最终 Debug/OTLP 不上报。服务端按应用、`session.id`、`view.id` 聚合，以 Span `startTime`（OTLP `startTimeUnixNano`）排序，结合 `view.phase` 识别 start/update/end 生命周期；重复传输按 `trace_id + span_id`（OTLP `traceId + spanId`）去重，不再依赖 `view.version`。网络到达顺序可能与发生顺序不同；同毫秒同 phase 的多个快照或墙钟回拨时，剩余字段不保证严格修订先后，Span ID 也不是修订序号。

View 快照保留 `view.started_at` 和 `view.phase`；累计停留时长用 Span 时间减去 `view.started_at` 推导，不再上报 `view.time_spent`、`view.is_active`。`view.foreground_time` 和 `view.page_states` 仍在内部维护，但最终停报，接收端无法从剩余字段精确重建前台时长。隐藏/冻结和 flush 检查点不会续 Session。SDK 不因时间增长生成周期快照；服务端按上述时间与生命周期规则选择快照，不能累计相加。缺 end 时快照只提供最后观测下界，结合其他事件推算的结束时间应标记为估算，不能直接用后台或跨 View 请求的最大结束时间替代真实结束时间，也不能据此补算前台时长。

Vital 使用稳定 `vital.id` 和递增 `vital.version`，同一指标允许结束 View 后修订；按最大版本覆盖而不是按 value 取最大（INP 的 p98 可能下降）。白屏名称统一为 `blank_screen.<phase>`：`detected` 是 Error，`recovered`/`observation` 是 Custom；原因由 `blank_screen.reason` 表达，不把恢复和未知状态累计为错误数。名称与属性的查询约定见 [Span 名称与字段筛选](./span-protocol.md#span-名称与字段筛选)。

## RUM 分类字段

每个内置事件使用统一分类：

| 字段             | 说明                                                                                                |
| ---------------- | --------------------------------------------------------------------------------------------------- |
| `span_type`      | 大类：`session`、`view`、`resource`、`vital`、`error`、`long_task`、`action`、`websocket`、`custom` |

`span_type` 表示 Span 类别。例如带异常的 `custom.checkout` 使用 `span_type=custom`，Span Status 为 ERROR。具体子类由 `resource.type`、`vital.metric`、`error.source`、`blank_screen.reason` 等领域字段表达。

状态码和失败细节见 [遥测字段字典 · 请求与静态资源](./telemetry-reference.md#请求与静态资源字段)。

## Span Kind 与 Status

- Fetch、XHR、静态资源和 WebSocket 生命周期使用 `SpanKind.CLIENT`。
- 其他内置 RUM Span 默认使用 `SpanKind.INTERNAL`。
- Fetch/XHR 的 HTTP 状态码大于等于 400、请求超时和网络异常会设置 Span Status ERROR；主动 abort 保持 UNSET。静态资源 Span 不设置 Status。
- 错误采集（JS、Promise、资源加载、可选 console 和 `reportError()`）和带 `error` 的 Custom Event 设置 Span Status ERROR 并记录标准 exception Event。CSP 与白屏 detected 同为 `span_type=error`，导出时 Status 默认置为 ERROR，但不带 Status message，也没有 exception Event。

## 属性合并与保留字段

`context.startSpan()` 先读取运行时属性，再合并调用方显式传入的属性，因此显式属性可以覆盖同名运行时值。Processor 只补充缺失字段，不覆盖已经存在的字段。

内置 API 的保护程度不同：

- `startView({ attributes })` 会删除所有 SDK 保留字段，不能覆盖 Session、View、分类和采样字段。
- `reportAction()` 的固定 Action/分类字段在自定义 attributes 之后写入，不能被 payload 覆盖。
- `reportCustomEvent()` 的固定分类字段在 payload attributes 之后写入，业务不能覆盖；事件名称只写入 Span name。
- 直接调用 `startSpan()` 属于高级 API，调用方对字段正确性负责。

## URL 与属性脱敏

默认 `redactUrl` 删除 username、password、query 和 fragment，保留 scheme、host、port 和 path。它用于 SDK 明确认定为 URL 的字段。

`redactAttributes` 用于 Resource 属性，并在最终导出前处理所有 Span、Event、Link 属性，包括第三方 Instrumentation。`tracking.beforeSend` 可修改或删除 attributes/events/links 的导出副本；Hook 前后都会脱敏，应保持幂等。

自动 Error、Fetch 网络异常和 Custom Event 的 `exception` message/stacktrace 同样经过最终脱敏。自动 Error 的消息保留在 Status message 和 exception Event，不再双写顶层 `error.message`；组件栈、业务 fingerprint 和截断标记作为 exception Event 属性，不拼进标准 `exception.stacktrace`。修改导出副本不会回写已结束的原 Span；过滤或脱敏抛错时丢弃该条遥测。

最终字段投影发生在这些 Hook 和 Vital 合并之后。`session.start_time`、`session.last_activity_time`、`device.id`、`vital.scope` 等内部字段可以在 Hook 中读取，但最终不上报；Debug 显示的也是投影结果。`vital.version` 继续传输以保留跨批修订顺序；当前内置指标的作用域由接收端按指标和仍上报的 `view.loading_type` 分类，规则见[性能体验](./performance.md)。`view.url`、`view.name` 也保持上报。

`action.loading_time`、`long_task.id` 已从源头停止生成，Hook 不再自动收到，最终对应类型的发送副本也会删除 Hook 写回值。自动 click 仅在 `action.end_reason=activity_end` 时使用 Span duration（ms）作为稳定耗时，其他原因或原因缺失不补 `0`。Long Task 以原生 `trace_id + span_id` 识别，嵌套 Event 的归属不变。

详见[隐私、Consent 与字段治理](./privacy.md)。

## Span Event

部分多值或标准语义不放在 Span 顶层：

- `recordException()` 产生名为 `exception` 的标准 Span Event，包含 `exception.type`、`exception.message` 和可用时的 `exception.stacktrace`。
- LoAF 的每个脚本产生 `long_task.script` Event。
- Legacy Long Tasks 的每条 attribution 产生 `long_task.attribution` Event。

Span Event 继承所属 Span 的 Session/View/Action 关系，不需要重复写这些关联字段。

## 服务端派生

SDK 当前不直接生成以下数据：

- Session/View duration 和事件数；
- 请求量、资源量、错误率、Action 数和 Long Task 数；
- Counter、Histogram、P50/P75/P95/P99；
- 错误 fingerprint/group 和风暴控制；
- 影响用户数、地理信息和采样率修正后的总体量；
- Trace 关键路径、父子层级和服务拓扑。

这些数据应从原始 Span 派生。浏览器 SDK 不应为了减少传输而在本地丢弃可用于准确聚合的原始错误或 CSP 事件。
