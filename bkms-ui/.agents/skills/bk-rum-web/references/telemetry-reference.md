<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 遥测字段字典

本页是对照 `src/` 手工维护的**当前实现事实**字典，记录 SDK 实际产出的 RUM Span、Resource Attribute、Span Attribute 和 Span Event。它面向 Collector 接入、后端建模、查询规则、告警配置和数据验收。SDK 当前只上报 Trace Span，不产出 OpenTelemetry Metric 或 Log。前后端长期兼容承诺见 [RUM 语义约定](./span-protocol.md)。

本文字段表描述最终 Debug/OTLP 发送结构。字段存在于采集代码或 `beforeSend`，不代表最终上报：Session/View 状态、性能分段及时间归属所需字段仍可内部保留，在 Vital 合并之后由最终导出投影移除。公开常量继续保留；`vital.scope` 在内部和 Hook 中保留，合并后停报，`vital.version` 继续上报用于跨批次修订排序。`view.loading_type`、`view.url`、`view.name` 保持上报。

错误元信息迁到主 exception Event、抑制摘要改用 custom.*，两项在进入 `beforeSend` 前完成。Hook 删除 Event、属性或 Status message 后，出口不回填；普通投影字段在 Hook 后仍会从发送副本移除。

## 快速定位

一条 RUM Span 的信息按以下层级组合。建模时应保持层级分工，不要把所有字段压成一套无差别标签：

| 层级                   | 主要字段                                                        | 适合回答的问题                                    |
| ---------------------- | --------------------------------------------------------------- | ------------------------------------------------- |
| SDK 与应用 Resource    | `service.*`、`deployment.environment.name`、`telemetry.sdk.*`   | 哪个应用、环境、版本和 SDK 产生了数据？           |
| RUM 运行时上下文       | `session.id`、`view.id`、`action.ids`、`user.id`、设备和网络字段 | 事件属于哪个 Session、View、Action 和用户上下文？ |
| 公共分类               | `span_type`                                     | 这是什么类型的信号？                      |
| 领域属性               | `resource.*`、`error.*`、`vital.*`、`long_task.*` 等            | 具体发生了什么，耗时、来源和诊断细节是什么？      |
| OTLP Envelope 与 Event | `traceId`、`spanId`、时间戳、`status`、`events`                 | 如何定位单条记录、关联调用链和读取异常/脚本归因？ |

推荐先用 Resource 字段限定应用和环境，再以 `span_type` 选择信号类型，最后使用领域字段细分。Session/View 聚合优先使用 `session.id`、`view.id`；路由聚合优先使用低基数的 `view.url_template`，不要直接按完整 URL 或原始 path 建立高基数索引。

## 阅读约定

- `类型` 指 OpenTelemetry Attribute Value 类型；数组表示同一字段可以同时关联多个值。
- `条件` 说明字段何时出现。字段缺失通常表示对应插件未开启、浏览器 API 不支持、事件阶段不适用或浏览器未暴露数据，不应直接解释为数值 `0`。
- `epoch ms` 表示自 1970-01-01 UTC 起的毫秒数；`相对 timeOrigin ms` 表示相对当前文档 `performance.timeOrigin` 的高精度毫秒数；接收端派生的 Resource 阶段开始偏移则相对 `timing.start_time`，SDK 不再单独上报该偏移。
- OTLP 的 `traceId`、`spanId`、`startTimeUnixNano` 等 Envelope 字段不是 Span Attribute，查询时要与 `attributes` 下的 RUM 字段区分。
- 未注明 Span Kind 的内置 Span 为 `INTERNAL`；请求、静态资源和 WebSocket Span 为 `CLIENT`。
- URL 字段是否脱敏以各表说明为准。业务仍应通过 `redactUrl` 和 `redactAttributes` 清理 token、用户标识等敏感信息。

## 上报准入与字段覆盖

字段存在不等于 Span 一定会被导出。当前采集链路依次受以下条件约束：

1. SDK 必须启用、获得采集授权，并且当前 Session 命中确定性采样。
2. 普通 Span 导出时必须同时具备有效的 `session.id` 和 `view.id`；`span_type=session` 是唯一例外，它允许没有 View，但仍必须属于已采样 Session。
3. 指向 SDK Collector 自身的请求会被过滤；请求级 `tracking.request.beforeSend` 和全局 `tracking.beforeSend` 返回 `false` 时也会丢弃 Span。

因此，插件已开启但没有数据时，应先检查授权、`session.sample_rate`、Session/View 是否已建立、浏览器能力和 beforeSend 过滤，而不是只检查字段解析。

属性合并和脱敏遵循以下优先级：

- SDK 原生 Span 先带入运行时上下文，再由本次事件属性覆盖同名字段，合并结果统一经过 `redactAttributes`。
- `reportAction`、`reportCustomEvent` 的 payload Attribute 位于固定 RUM 分类字段之前，不能覆盖 `span_type` 和对应事件标识字段。
- `startView({ attributes })` 会过滤 SDK 保留字段；这些属性在 View 有效期内成为运行时上下文，并随该 View 的 Span 上报。
- 第三方 Instrumentation 已写入的 Attribute 优先，SDK 只补齐缺失的运行时属性。第三方自身字段以及 Event/Link 属性也会在导出前经过 `redactAttributes`。

## OTLP Span Envelope

每条 Span 除 RUM Attribute 外还包含 OpenTelemetry 标准字段：

| OTLP 字段           | 类型/格式           | 条件             | 详细说明                                                                                                                                                                                                                      |
| ------------------- | ------------------- | ---------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `traceId`           | 32 位十六进制字符串 | 必有             | 16 字节 Trace ID。同一条调用链上的 Span 使用同一个值。注意注入到后端的 `traceparent` 使用的是另一个独立 trace-id，不等于本字段，两者通过 `links` 关联。                                                                        |
| `spanId`            | 16 位十六进制字符串 | 必有             | 当前 Span 的 8 字节唯一 ID，与 `traceId` 一起唯一定位本次 Span。                                                                                                                                                              |
| `parentSpanId`      | 16 位十六进制字符串 | 有活动父 Span 时 | 父 Span ID。没有活动父上下文的 RUM 根 Span不包含该字段；缺失不代表数据异常。                                                                                                                                                  |
| `links`             | link[]              | 注入或探测到 Trace Header 时 | 关联的其他 Trace。Resource Span 用它指向本次请求对应的后端 Trace，每项含 `traceId`、`spanId`、`traceFlags`。后端可按 `link.trace_id` 反查 RUM Span。                                            |
| `name`              | string              | 必有             | 可读的低基数 Span 名称。SDK 根据 `span_type` 和领域字段生成，稳定一级分类仍使用 `span_type` 查询。                                                                                                                |
| `kind`              | enum number/string  | 必有             | OpenTelemetry Span Kind。SDK 内置值为 `INTERNAL` 或 `CLIENT`；不同 OTLP JSON 实现可能编码为枚举数字或名称。                                                                                                                   |
| `startTimeUnixNano` | epoch ns 字符串     | 必有             | Span 开始时间。OTLP JSON 使用十进制字符串保存纳秒整数，避免 JavaScript Number 精度丢失。                                                                                                                                      |
| `endTimeUnixNano`   | epoch ns 字符串     | 必有             | Span 结束时间。瞬时生命周期事件通常与开始时间相同；Resource Span 的差值表示请求或资源加载耗时。                                                                                                                               |
| `attributes`        | key-value[]/object  | 可选             | 本页记录的 Resource 之外的字段位于这里。具体 JSON 形态取决于 Collector/Exporter 是否已将 OTLP KeyValue 数组展开。                                                                                                             |
| `events`            | event[]             | 可选                         | Span 内的时间点事件。当前包括 `exception`、`exception.cause`、`long_task.script` 和 `long_task.attribution`。每个 Event 有独立时间戳和 Attributes。                                                                                              |
| `status` | object | 可选 | OpenTelemetry 状态。自动浏览器错误、`reportError()`、带 Error 的自定义事件和失败请求设置 `ERROR`；CSP 与白屏 detected 在导出时默认置为 `ERROR`（不自动补 message）。WebSocket 错误保持 `UNSET`。Status message 与异常 Event 均经过 Hook 前后脱敏；`UNSET` 不等于业务成功。 |

## Resource Attribute

Resource Attribute 描述产生 Span 的 SDK 实例和运行环境，同一实例的所有 Span 共用：

| 字段                             | 类型   | 条件                                          | 来源与详细说明                                                                                                |
| -------------------------------- | ------ | --------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| `service.name`                   | string | 必有                                          | 来自 `application.name`。标识被监控的前端应用，是按应用聚合、路由和授权的主维度。                             |
| `service.version`                | string | 配置 `application.version` 时                 | 来自应用版本配置，通常填写发布版本或构建号，用于比较发布前后性能和错误变化。                                  |
| `deployment.environment.name`    | string | 必有                                          | 来自 `application.environment`，未配置时为 `production`。用于区分生产、预发布、测试等环境。                   |
| `session.sample_rate`            | number | 必有                                          | 解析后的 `session.sampleRate`，范围 `0..1`。表示配置的 Session 采样概率，不表示当前某条 Span 的采样结果。     |
| `telemetry.sdk.name`             | string | 必有                                          | 固定为 `blueking`，用于识别蓝鲸浏览器 RUM SDK。                                                               |
| `telemetry.sdk.language`         | string | 必有                                          | 固定为 `webjs`，表示浏览器 JavaScript SDK。                                                                   |
| `telemetry.sdk.version`          | string | 必有                                          | 当前 npm 包版本，用于排查字段能力或采集行为是否受 SDK 版本影响。                                              |
| `user_agent.name`                | string | `tracking.device !== false` 且有浏览器环境 | 从 User-Agent 识别，取值 `Edge`、`Chrome`、`Firefox`、`Safari` 或 `Other`。识别不到时为 `Other`。             |
| `user_agent.version`             | string | 能识别浏览器版本时                         | 浏览器公开的最精确版本，如 `123.0.6312.86` 或 `18.5`。精简 Chromium UA 只记录主版本，识别不到时缺失。                                  |
| `user_agent.os.name`             | string | `tracking.device !== false` 且有浏览器环境 | 从 User-Agent / User-Agent Client Hints 推断，取值 `iOS`、`Android`、`macOS`、`Windows`、`Linux` 或 `Other`。 |
| `device.type`                    | string | `tracking.device !== false` 且有浏览器环境 | `mobile` 或 `desktop`。根据 `userAgentData.mobile` 或移动端 User-Agent 特征推断，不代表具体硬件型号。         |

`tracking.device=false` 时 SDK 构造的 Resource 不写入设备 Resource 字段。Resource 在 SDK 初始化时经过 `redactAttributes`。首次取得更精确的浏览器版本后，整份 Resource 会再次脱敏，同一实例的所有上报共用最终结果。当前实现不读取 `navigator.deviceMemory` 或逻辑处理器数量，因此不会出现 `device.memory_gib` 一类硬件容量字段。

## 运行时公共属性

普通 Span 创建时会继承创建时刻的 Session/View 运行时上下文；历史事件可按事件发生时间回查。Action 关联只自动补充给 `span_type=resource/error/long_task`，以逐 Action 的有效区间及所属 Session/View 匹配；未声明 `span_type` 的通用 OpenTelemetry Span 不自动推测关联。同一页面内 Session 轮换后，迟到事件仍按发生时间归属原 Session。

| 字段                             | 类型   | 条件                                          | 来源与详细说明                                                                                                |
| -------------------------------- | ------ | --------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| `user.id`                 | string   | 调用 `setUser({ id })` 后       | 业务提供的用户 ID，SDK 原样写入并经过 `redactAttributes`。建议使用不可逆标识，避免直接上传手机号、邮箱等个人信息。                   |
| `session.id`              | string   | Session 有效                    | SDK 生成的 Session 关联 ID。15 分钟无活动或 4 小时最大生命周期到期后会更换；同一 Session 的事件可用它聚合。                          |
| `session.type`            | string   | Session 有效                    | 固定为 `user`。                                                                                 |
| `view.id`                 | string   | View 有效                       | 当前页面视图的关联 ID。首次加载、有效 SPA 路由变化、BFCache 恢复或 Session 续建都会创建新 View。                                     |
| `view.name`               | string   | View 有效期内                   | 视图名称优先使用 `startView({ name })` 或 `setViewName()` 的显式值，未设置时取 `view.url_template`。                              |
| `view.url`                | string   | View 有效                       | 创建 View 时的完整 URL，经 `redactUrl` 脱敏。与当前实时 `location.href` 不一定相同。                                                 |
| `view.url_template`     | string   | View 有效                       | 低基数路由模板。默认把数字 ID、UUID 和长十六进制路径段归一为 `:id`，也可由 `getUrlTemplate` 自定义。                                   |
| `view.loading_type`       | string   | View 有效                       | View 创建类型：`initial_load` 首次文档加载、`route_change` SPA 路由、`bf_cache` BFCache 恢复、`session_renewal` Session 到期后续建。 |
| `action.ids`              | string[] | Resource/Error/Long Task 命中 Action 区间 | 事件关联的全部 Action ID。允许多个重叠窗口；无关联时不写。已开始请求晚到结束保留原关联，不双写旧 `action.id`。                       |
| `browser.viewport.width`  | number   | Device 插件开启且有浏览器环境 | 当前 CSS viewport 宽度，单位 CSS px，来源 `window.innerWidth`；窗口 resize/屏幕旋转后更新到后续 Span。                               |
| `browser.viewport.height` | number   | Device 插件开启且有浏览器环境 | 当前 CSS viewport 高度，单位 CSS px，来源 `window.innerHeight`。                                                                     |
| `browser.screen.width`    | number   | Device 插件开启且有 `window.screen` | 当前屏幕宽度，单位 CSS px；不是物理像素，不能直接推导设备分辨率。                                                                    |
| `browser.screen.height`   | number   | Device 插件开启且有 `window.screen` | 当前屏幕高度，单位 CSS px；不是当前网页可用区域高度。                                                                                |
| `network.status`          | string   | Device 插件开启 | 根据 `navigator.onLine` 取 `connected` 或 `not_connected`；表示浏览器判断的联网状态，不保证目标服务实际可达。                        |
| `network.effective_type`  | string   | Device 插件开启且支持 Network Information API | 浏览器估算的有效网络类型，常见为 `slow-2g`、`2g`、`3g`、`4g`。它反映体验模型，不等同于真实无线制式。                                 |
| `network.connection.type` | string   | Device 插件开启且浏览器提供 `connection.type` | 浏览器返回的原始连接类型，例如 `wifi`、`cellular`、`ethernet`；多数 Safari/Firefox 环境可能缺失。                                    |

`device.id` 在 Device 插件内部仍按现有配置生成或持久化，但不再随 RUM Span 发送；接收端不能继续用它关联跨 Session 设备。

默认 `context.attributes.page()` 返回空对象，不附加独立页面属性。页面地址使用 View 创建时冻结并经过 `redactUrl` 的 `view.url`，低基数路由聚合使用 `view.url_template`；业务需要额外页面维度时可自定义该 Hook。

## RUM 公共分类字段

| 字段                             | 类型   | 条件                                          | 来源与详细说明                                                                                                |
| -------------------------------- | ------ | --------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| `span_type`    | string | 所有 SDK 原生 RUM Span | 稳定的 RUM 一级分类：`session`、`view`、`resource`、`error`、`vital`、`long_task`、`action`、`websocket` 或 `custom`。 |

HTTP 响应使用 `http.response.status_code`，错误来源使用 `error.source`（CSP 为 `csp`），白屏原因使用 `blank_screen.reason`；Action 挫败使用 `action.frustration.type`，Vital 使用指标值与消费端阈值判断，WebSocket 使用 `websocket.phase` 及 error/close 字段。

## Span 清单

| Span 名                      | Kind     | `span_type` | 领域分类字段                      | 默认状态/入口                     | 表达的事件                                         |
| ---------------------------- | -------- | ----------- | --------------------------------- | --------------------------------- | -------------------------------------------------- |
| `session.<phase>`            | INTERNAL | `session`   | `session.phase`                   | 始终随 SDK 启动                   | Session 创建、轮换和结束生命周期。                 |
| `<view.name>`               | INTERNAL | `view`      | `view.phase`                      | 自动；可切为手动 View             | 初始页面或 SPA View 的 start/update/end 快照。     |
| `<method> <url.template>` / `<url.template>` | CLIENT   | `resource`  | `resource.type`                   | 请求、静态资源默认开启            | Fetch/XHR 保留真实 method；静态资源使用模板路径。                                  |
| `<exception.type>`              | INTERNAL | `error`     | `error.source=window.error`       | 错误采集默认开启                  | `window.error` 捕获的 JavaScript 运行时错误。      |
| `<exception.type>` | INTERNAL | `error`     | `error.source=unhandledrejection` | 错误采集默认开启                  | 未处理的 Promise rejection。                       |
| `ResourceError`     | INTERNAL | `error`     | `error.source=resource`           | 错误采集默认开启                  | script、img、link、media 等元素资源加载失败。      |
| `<VITAL_METRIC>`          | INTERNAL | `vital`     | `vital.metric`                    | 默认开启                          | 单项用户体验指标及归因。                           |
| `click`            | INTERNAL | `action`    | `action.type=click`               | 自动 Action 默认开启              | 自动点击 Action 及其页面活动、错误和挫败归因。               |
| `custom`             | INTERNAL | `action`    | `action.type=custom`              | `reportAction({ name })`          | 手动 Action 的业务名称见 `action.name`。 |
| `blank_screen.detected`     | INTERNAL | `error`     | `blank_screen.reason`             | 默认开启                          | 视口九宫格连续检测确认的白屏。                               |
| `blank_screen.recovered` / `blank_screen.observation` | INTERNAL | `custom` | `blank_screen.phase` | 默认开启 | 白屏恢复或证据不足的观测；原因保留在 `blank_screen.reason`。 |
| `<long_task.entry_type>`          | INTERNAL | `long_task` | `long_task.entry_type`            | `tracking.longTask`，默认关闭     | Long Animation Frame，或不支持时回退的 Long Task。 |
| `csp.<effective_directive>`              | INTERNAL | `error`     | `error.source=csp`                | `tracking.cspViolation`，默认关闭 | 浏览器 `securitypolicyviolation` 事件。            |
| `websocket.<phase> <url.template>`         | CLIENT   | `websocket` | `websocket.phase`                 | `tracking.websocket`，默认关闭    | 同一 WebSocket 连接的四类生命周期事件。                      |
| `custom.<name>`              | INTERNAL | `custom`    | Span 名                           | `reportCustomEvent`               | 主动上报的业务事件。                               |

Span 名使用领域字段、脱敏后的模板路径和业务提供的稳定名称，不额外拼接唯一 ID、完整 URL、错误消息、时间戳或指标数值。Resource 的 `url.template` 不可用时回退 `resource.<type>`，类型也缺失时回退 `resource`；不使用 `url.full` 补名，也不猜测 HTTP method。

## Session 字段

`session.phase` 适用于 `span_type=session`，其余 Session 上下文随所属遥测关联。Session 在 15 分钟无有效输入后过期，并受 4 小时最大生命周期限制；页面可见、后台请求不会续期。

| 字段                 | 类型    | 条件/取值              | 来源与详细说明                                                                                                    |
| -------------------- | ------- | ---------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `session.phase`      | string  | `start`、`rotate`、`end` | `start` 表示没有可复用记录时创建；`rotate` 表示旧 Session 到期后创建新 Session；`end` 表示当前 Session 失效。   |
| `session.id`         | string  | 所有阶段               | 当前生命周期事件所描述的 Session ID。`end` 事件写旧 ID，`rotate` 事件写新 ID。                                    |
| `session.type`       | string  | 所有阶段，固定 `user`  | 表示按真实用户浏览活动划分的 Session。                                                                            |
| `tab.id`                     | string  | 浏览器页面上下文         | 标签页分组标识，优先保存在 sessionStorage；不可用时退回内存。不是 Session ID，也不是结束去重键。              |

Session Span 允许没有 `view.id`：SDK 先建立 Session，再创建初始 View。它显式关联所描述的 Session，旧 Session 的 end 不继承新 View。复用本地仍有效的 Session 记录（上次访问或其他 Tab 创建）时不产生 session Span。过期与续建原因只出现在插件内部的生命周期事件上（`expired`：`inactivity` / `maxLifetime` / `external`；`renewed`：`init` / `inactivity` / `maxLifetime` / `shared`），不写成 Span Attribute。

`session.end` 仅由提交超时结束的一方发起，Span 时间为逻辑截止时间。其他 Tab 结束自己的 View，不重复发送同一共享 end。接收侧仍需按应用、Session ID、phase 幂等处理重试，并允许缺失 end；迟到请求的接收时间不能延长 Session。

`session.start_time`、`session.last_activity_time`、`session.has_replay` 不出现在最终 RUM Span 中，内部续期、过期、历史归属保持不变。会话总时长需要关联 start/rotate 与 end；缺少起点时不能恢复完整时长。

## View 字段

适用于 `span_type=view`。同一 View 会产生多条瞬时生命周期快照，而不是一条持续到页面离开的长 Span。`view.version` 仅在内部递增并对 `beforeSend` 可见，最终 Debug/OTLP 不上报。

| 字段                       | 类型   | 条件/单位                                                 | 来源与详细说明                                                                                                                           |
| -------------------------- | ------ | --------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `view.phase`                 | string | `start`、`update`、`end`                                  | `start` 创建 View；`update` 写入指标/上下文或生成隐藏/冻结、flush 检查点，不因时间增长周期上报；`end` 关闭 View。                                        |
| `view.id`                  | string | 所有阶段                                                  | View 关联 ID。同一 View 的 start/update/end 使用相同值，可与该 View 内其他 Span 关联。                                                   |
| `view.started_at`          | number | epoch ms                                                  | 初始 View（含 manual 模式的第一个 View）：`performance.timeOrigin`；起点已不属于当前 Session 时按 `route_change` 取创建时刻。<br />BFCache：`pageshow` 事件时刻，不可用时采用 SDK 处理时刻兜底。<br />路由/续建 View：创建时刻。 |
| `view.name`                | string | View 有效期内                                             | 优先使用 `startView({ name })` 或 `setViewName()` 的显式值，未设置时取 `view.url_template`。                                          |
| `view.url`                   | string | 所有阶段                                                  | 经 `redactUrl` 脱敏的 URL；同 View 内 URL 变化按生效时间更新，历史快照保留。                                                             |
| `view.url_template`      | string | 所有阶段                                                  | 当前 URL 的低基数路由模板。数字 ID、UUID、长十六进制段默认折叠为 `:id`，用于稳定聚合动态路由。                                           |
| `view.previous_url_template` | string | 所有阶段                                                  | 优先保留旧 View 的 Router 显式模板，否则由 getUrlTemplate 生成；初始 View 为空字符串。                                                   |
| `view.loading_type`        | string | 所有阶段                                                  | `initial_load`、`route_change`、`bf_cache` 或 `session_renewal`，含义见运行时公共属性。                                                  |
| `view.loading_time`        | number | 计算完成后，ms                                            | 从 View 开始到页面活动稳定的耗时；初始加载取 load event 与页面活动结束中的较晚者，BFCache View 另以恢复后第二帧为候选。`tracking.view.loadingTime: false`、页面进入后台或没有任何候选时不写。                                                                                         |
| `view.loading_time_source` | string | 有 `view.loading_time` 时                               | `auto` 表示 SDK 自动观察页面活动；`manual` 表示业务调用 `setViewLoadingTime()`。                                                         |
| `view.end_reason`          | string | 仅 `end`                                                  | 结束原因：`pushState`、`replaceState`、`popstate`、`hashchange`、`manual`、`pagehide`、`bfcache`、`session_expired` 或 `shutdown`。它说明为何关闭旧 View，不是新 View 的加载类型。  |
| `view.previous`            | string | 所有阶段                                                  | 创建 View 时记录的前序 URL，经 `redactUrl` 脱敏；初始 View 为空字符串。                                                                  |
| `view.referrer`            | string | 仅 `initial_load` 且值非空                                | `document.referrer` 经 `redactUrl` 脱敏。                                                                                                |

接收端按应用、`session.id`、`view.id` 聚合，以 Span `startTime`（OTLP `startTimeUnixNano`）排序，结合 `view.phase` 判断生命周期；重复传输按 `trace_id + span_id`（OTLP `traceId + spanId`）去重。同毫秒同 phase 的多个快照或墙钟回拨时，不保证严格修订先后，不能用网络到达顺序或 Span ID 代替修订序号。

`view.time_spent`、`view.foreground_time`、`view.is_active`、`view.page_states` 保留内部计算和状态驱动，但不再上报。停留时长可由快照的 Span `startTime` 减 `view.started_at` 得到；View 是瞬时快照，不能使用其 Span duration 代替，也不能把多个快照累加。缺失 end 时只能取最后快照得到已观察下界，前台有效时长及状态历史不能精确重建。

导航时间点保留 `timing.response_start`、`timing.dom_content_loaded_event_end`、`timing.load_event_end`，不再重复写 `view.first_byte`、`view.dom_content_loaded`、`view.load_event`。

只有 pathname 或具有路由意义的 hash path 变化才自动创建新 View；仅 query 或锚点变化不会创建，因此不能假设每次地址栏变化都有新的 `view.id`。

业务里程碑字段：

| 字段                         | 类型/单位    | 语义                                                                                      |
| ---------------------------- | ------------ | ----------------------------------------------------------------------------------------- |
| `view.custom_timings.<name>` | number，ms   | 业务里程碑相对View起点时间，同名覆盖                                                      |

`routeMode=auto` 默认识别 `#/`/`#!/`；Hash模板基于逻辑路径，原始URL仍默认去除query/hash。`startView({urlTemplate})` 优先采用框架路由定义。首次手动View跨Session时使用有效的新起点，不回填旧文档起点。

## 请求与静态资源字段

适用于 `span_type=resource`。Fetch/XHR 由请求插件建 Span，再合并匹配的 Resource Timing；静态资源由 Resource Observer 直接建 Span。

| 字段                       | 类型   | 条件/单位                                                 | 来源与详细说明                                                                                                                           |
| -------------------------- | ------ | --------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `url.full`                        | string  | 有有效请求/资源 URL               | 绝对 URL，经 `redactUrl` 脱敏。用于定位请求目标；不要假设 query 中仍保留原始参数。                                                              |
| `url.template`                    | string  | 有有效请求/资源 URL               | 低基数 path。Fetch/XHR 和静态资源默认把数字 ID、UUID、长十六进制段折叠为 `:id`，例如 `/api/orders/:id`，可由 `tracking.request.getUrlTemplate` 覆盖。静态资源先通过 `redactUrl` 脱敏，再生成模板。按路径聚合时用它，不要用 `url.full`。 |
| `server.address`                  | string  | Fetch/XHR，URL 可解析                        | URL 的 `hostname`，不含端口。相对 URL 按 `document.baseURI` 解析，包含当前页面目录和 `<base href>`。模板不含 host，跨域同路径会聚到一起，需要区分来源时配合该字段。                                                                                                                                                          |
| `server.port`                     | number  | Fetch/XHR，URL 显式包含端口                  | URL 的显式端口号。使用协议默认端口且 URL 未写端口时缺失。                                                                                                                                                                                                                                                                    |
| `resource.type`                   | string  | 必有                              | 归一化类型：document/xhr/fetch/beacon/css/js/image/font/media/other。                                                                                                                                                                                                                                                        |
| `resource.initiator_type`         | string  | 有原始来源时                      | 浏览器原始 initiatorType；XHR 为 xmlhttprequest。                                                                                                                                                                                                                                                                            |
| `http.request.method`             | string  | 方法已知时                        | Fetch/XHR 为实际大写方法；Beacon 为 POST；其他 Timing-only 资源省略，不推测 GET。                                                                                                                                                                                                                                            |
| `http.response.status_code`       | number  | 获得真实 HTTP Response            | HTTP 响应状态，只写大于 `0` 的有效状态码。abort、timeout、网络失败和 opaque Response 没有可用状态码时缺失，不使用 `0` 代替。Fetch/XHR 中，缺失且 Status 为 `UNSET` 表示被主动取消（Fetch 的 opaque Response、SDK 停止采集时仍在进行的请求是例外），timeout 与网络失败的 Status 是 `ERROR`。                    |
| `resource.size`                   | number  | 有 Resource Timing 详情           | `decodedBodySize`，解压后响应体大小，单位 bytes，不含响应头；缓存命中也能反映真实体积。Fetch/XHR 合并 Resource Timing 后同样会带上。            |
| `timing.incomplete`               | boolean | Fetch/XHR 没有可用匹配 Timing 时  | 为 `true` 表示使用了回退时间，可能只有响应头到达或终止时间；不能据此推断完整正文已下载。匹配到 Timing 时不写入；跨域 TAO 隐藏详情与该字段含义不同。                                                                                                                                                                          |
| `resource.protocol`               | string  | 浏览器提供非空 `nextHopProtocol`  | 实际传输协议，例如 `h2`、`h3`、`http/1.1`。                                                                                                     |
| `resource.delivery_type`          | string  | 存在 `deliveryType` 或最终缓存路由 | `service_worker` 表示已确认由 SW 的 Cache Storage 交付。其余沿用浏览器取值，空串记为 `other`。                                                                                                                                                                                                                              |
| `resource.render_blocking_status` | string  | 浏览器支持 `renderBlockingStatus` | 资源是否阻塞渲染，常见为 `blocking` 或 `non-blocking`，适合定位影响首屏的 CSS/脚本。                                                            |
| `resource.encoded_body_size`      | number  | 有 Resource Timing 详情 | 编码/压缩后的响应体大小，单位 bytes，不包含响应头。跨域且没有 Timing-Allow-Origin 时可能为 `0`。                                                |
| `resource.transfer_size` | number | 有 Resource Timing 详情 | `transferSize`，单位 bytes，包含规范估算的响应头开销：本地缓存为 `0`，协商缓存为 `300`，普通网络响应为 encoded size + `300`。受 Timing-Allow-Origin 影响也可能为 `0`，不能单独用于判断缓存命中或精确网络流量。 |

静态资源 Span 在 `responseStatus` 大于 0 时写入 `http.response.status_code`，OTLP Status 保持 `UNSET`。

`resource.decoded_body_size` 与 `resource.cache.hit` 不再上报；解压后大小统一读取 `resource.size`。HTTP 缓存判断应使用 `resource.delivery_type`、SW 来源及原始 Timing 的明确证据，字段缺失或 `other` 不能按未命中统计。静态资源不再携带 `server.address/server.port`，实时与安装前 Timing-only Fetch/XHR 以及 WebSocket 保留；静态来源在采集时标记，不依赖可被 Hook 修改的 method/type。

大小字段全部缺失表示没有可用详情，不能补成 `0`。当原生传输量和正文大小均为 `0`、请求与首字节时间均为 `0` 且协议为空时，SDK 会省略这组大小字段；其余情况保留浏览器提供的值。

命中 `allowedTracingUrls` 且能生成或解析合法 OTel 上下文时，请求带一条 Span Link：

| 字段       | 类型    | 说明                                                     |
| ---------- | ------- | -------------------------------------------------------- |
| `format`   | string  | traceparent/sentry-trace/b3/b3-multi/datadog。           |
| `injected` | boolean | true 表示 SDK 生成并注入，false 表示使用业务既有上下文。 |

Link 保存规范化 `trace_id` / `span_id`，不上报原始厂商 Header。sw8 或仅采样标记等无法映射为合法 id 时，不生成随机占位 Link，也不额外注入。Link Attributes 统一经过 `privacy.redactAttributes`，全局 `tracking.beforeSend` 可访问导出副本中的 `links` / `events`。`tracestate` 不注入、不记录。

### 网络阶段计算

`resource.{worker,dns,connect,ssl,redirect,first_byte,download}.{start,duration}` 共 14 个派生字段已停止生成和上报，覆盖静态、实时 Fetch/XHR 及安装前 Timing-only 请求；`beforeSend` 不再自动收到它们，最终 `span_type=resource` 的出口也会删除 Hook 写回的旧键。`timing.*`、资源大小、类型和原生 Span 起止时间保留。

下表仅供接收端迁移计算，不是当前 SDK 输出字段。结果单位为 ms：开始偏移相对 `timing.start_time`，耗时为结束时间减开始时间；公式使用浏览器原始属性名，对应的 `timing.*` 键见[资源加载时序映射](./span-protocol.md#_0x04-资源加载时序)。例如首字节等待耗时为 `timing.response_start - timing.request_start`，下载耗时为 `timing.response_end - timing.response_start`。

| 旧字段（已停报）               | 条件                                   | 接收端参考公式与使用方式                                                                         |
| ------------------------------ | -------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `resource.redirect.start`      | 存在合法重定向时间且同源/TAO 可见      | `redirectStart - entry.startTime`，表示重定向阶段开始偏移。                                      |
| `resource.redirect.duration`   | 同上                                   | `redirectEnd - redirectStart`，表示全部可见重定向耗时。                                          |
| `resource.worker.start`        | Service Worker 在 fetch 之前介入       | `workerStart - entry.startTime`，表示 Service Worker 启动偏移。                                  |
| `resource.worker.duration`     | 同上                                   | `fetchStart - workerStart`，包含 Service Worker 启动及其前置处理时间。                           |
| `resource.dns.start`           | 实际发生或浏览器暴露 DNS 阶段          | `domainLookupStart - entry.startTime`。连接复用、缓存或 TAO 限制时可能缺失。                     |
| `resource.dns.duration`        | 同上                                   | `domainLookupEnd - domainLookupStart`，DNS 解析耗时。                                            |
| `resource.connect.start`       | 实际发生或浏览器暴露连接阶段           | `connectStart - entry.startTime`。连接复用时可能缺失。                                           |
| `resource.connect.duration`    | 同上                                   | `connectEnd - connectStart`，包含建立 TCP/其他传输连接以及其中的 TLS 时间。                      |
| `resource.ssl.start`           | `secureConnectionStart` 位于连接阶段内 | `secureConnectionStart - entry.startTime`，表示 TLS 握手开始偏移。HTTP 或缺少详细时间时不写。    |
| `resource.ssl.duration`        | 同上                                   | `connectEnd - secureConnectionStart`，TLS 握手耗时。                                             |
| `resource.first_byte.start`    | 网络时间点完整且有序                   | `requestStart - entry.startTime`，表示请求发送阶段开始偏移。                                     |
| `resource.first_byte.duration` | 同上                                   | `responseStart - requestStart`，表示从开始发送请求到收到响应首字节的耗时，包含网络和服务端处理。 |
| `resource.download.start`      | 网络时间点完整且有序                   | `responseStart - entry.startTime`，表示响应下载开始偏移。                                        |
| `resource.download.duration`   | 同上                                   | `responseEnd - responseStart`，表示读取响应数据的耗时。                                          |

接收端计算前须验证所需时间点存在、有限、非负、属于同一条 Resource Timing 且顺序正确；完整网络链路为 `startTime ≤ fetchStart ≤ domainLookupStart ≤ domainLookupEnd ≤ connectStart ≤ connectEnd ≤ requestStart ≤ responseStart ≤ responseEnd`。DNS 还需 `fetchStart < domainLookupEnd`，连接需 `fetchStart < connectEnd`，TLS 需位于有效连接区间；Worker 需 `0 < workerStart < fetchStart` 且不早于 `startTime`；重定向需 `startTime ≤ redirectStart ≤ redirectEnd ≤ fetchStart` 且 `redirectEnd > startTime`。

`timing.*` 保留浏览器返回的有效数值 `0`，但它可能表示阶段未发生或细节被隐藏；字段存在、值非负或 `timing.incomplete` 缺失都不证明阶段可见。请求/首字节时间为 `0`、跨域 TAO 限制或缺少所需字段时，不应直接套公式得到实际耗时；`timing.incomplete=true` 时仅展示回退观测时长。只有确认阶段可见后才解释差值，零耗时或无效阶段不画阶段条，未知不补成 `0`。交付路径与连接复用的进一步判断见[资源加载时序](./span-protocol.md#_0x04-资源加载时序)。

Fetch/XHR 在 HTTP 状态码 ≥ 400、超时或网络错误时设置 Status ERROR，主动取消保持 UNSET。无响应时，请求钩子可通过 `event.resource.outcome.type` 区分取消、超时和网络错误。

## 浏览器原始时间点字段

Resource 与初始 View 的原始时间点统一使用 `timing.*`，不再双写 `resource.timing.*`；完整白名单与浏览器字段映射见 [RUM 语义约定：timing](./span-protocol.md#n-timing)。

- resource：读取 `PerformanceResourceTiming` 的 16 个时间点。
- 初始 view：复用上述 16 个请求时间点，另外读取 `unloadEventStart/End`、`domInteractive`、`domContentLoadedEventStart/End`、`domComplete`、`loadEventStart/End`、`activationStart` 共 9 个专属时间点。

初始 View 每次上报 start/update/end 时，都会重新读取导航时间点。DOM 时间改用 `timing.dom_interactive/dom_complete`，不再写入旧的 `view.dom_interactive/dom_complete`；三个重复的 View 导航字段在最终导出时移除。

数值 `timing.*` 为相对 `performance.timeOrigin` 的浏览器原始时间点，类型为 number，单位 ms。`timing.dom_interactive/dom_complete` 只写入有限且大于 0 的值；其他原始时间点保留有效的 0，不补写浏览器未提供的字段。

| 字段                     | 类型/条件                         | 含义                                                       |
| ------------------------ | --------------------------------- | ---------------------------------------------------------- |
| `timing.dom_interactive` | number，仅初始 View，有限且大于 0 | `domInteractive`：HTML 解析完成，文档进入 interactive 状态。 |
| `timing.dom_complete`    | number，仅初始 View，有限且大于 0 | `domComplete`：文档及其依赖资源处理完成，进入 complete 状态。 |

Resource 还可包含以下非时间点字段：

| 字段                                  | 类型    | 含义                                                                |
| ------------------------------------- | ------- | ------------------------------------------------------------------- |
| `timing.worker_matched_router_source` | string  | Service Worker 静态路由匹配的来源，可能不同于最终来源。             |
| `timing.worker_final_router_source`   | string  | Service Worker 最终采用的来源。                                     |
| `timing.incomplete`                   | boolean | Fetch/XHR 未取得可用匹配 Timing 时为 true；缺失不保证所有阶段可见。 |

Fetch/XHR 只有匹配到 Resource Timing 条目时才带请求时间点：成功 Fetch 从响应头可用起最多等待 60 秒，XHR 终止与 Fetch reject 最多再等 200ms，详见[请求与 Resource Timing 匹配](./network.md#resource-timing-匹配)。

## 错误字段

自动浏览器错误、可选 console 以及 `reportError()` 都将 OTLP Status 设为 `ERROR`，并记录 `exception` Span Event。CSP 与白屏 detected 导出时同样默认置为 `ERROR`，但没有伪造的 exception 堆栈。错误来源由 `error.source` 表达。

| 字段                 | 类型    | 适用范围                 | 来源与详细说明                                                                                                                                                               |
| -------------------- | ------- | ------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `error.handled` | boolean | CSP、白屏 detected | 固定为 false；一般错误不再生成此属性。 |
| `error.source` | string | 错误 | `window.error`、`unhandledrejection`、`resource`、`custom`、`console`、`csp`、`blank_screen`。 |
| `code.filepath` | string | `error.source=window.error` | `ErrorEvent.filename` 经 `redactUrl` 清洗；未提供或跨域屏蔽时可能为空。 |
| `code.lineno`        | number  | `error.source=window.error`          | `ErrorEvent.lineno`，错误在脚本中的 1-based 行号；浏览器无法定位时可能为 `0`。                                                                                               |
| `code.column`        | number  | `error.source=window.error`          | `ErrorEvent.colno`，错误列号；具体是否 0-based 由浏览器实现决定。                                                                                                            |
| `url.full`           | string  | `error.source=resource` | 加载失败元素的 `src`、`href` 或 `currentSrc`，经 `redactUrl` 脱敏。浏览器拿不到资源地址时可能为空字符串。                                                                    |

一般错误不再生成 Span 的 `error.message/error.handled`，摘要读取 `status.message` 或主 exception Event 的 `exception.message`；`error.source` 继续区分采集入口。CSP/白屏 detected 保留 `error.handled=false`，固定 `error.message` 不再生成和上报，也不新增 Status message 或 exception Event；原因读取 CSP directive 或 `blank_screen.reason`。跨域脚本错误可结合消息 `Script error.` 与空 `code.filepath` 判断。资源错误的 Event/Status 消息为 `Resource load failed: <小写标签名>`，资源地址仅保留在经脱敏的 `url.full`，不再复制进摘要；需要按标签聚合时在服务端解析该消息。

Span Status message 按 `error.message` 键经过 `redactAttributes`，Exception/cause Event 属性也执行脱敏；全局 `beforeSend` 修改之后再次清洗。

`context.attributes.error()` 返回的业务 Attribute 合并到 Error 插件和 `reportError()`，不应用于独立 CSP/白屏插件。

### 错误抑制摘要

上述 Error 插件及 `reportError()` 共享每 SDK 每分钟预算，默认 100 条。超额结算为 `custom.error_suppressed`，`span_type=custom`，包含 `custom.suppressed_count: number` 和 `custom.suppression_reason='rate_limit'`。时间和 Session/View 取首条被抑制错误；摘要不包含错误内容，不增加 Error 数。CSP/白屏不使用此预算。服务端应分别呈现原始错误数与抑制数。

## Exception Span Event

以下场景可能包含名为 `exception` 的 Span Event：自动浏览器错误、console、`reportError()`、Fetch timeout/network reject、Fetch/XHR 同步抛出的 Error、带 `error` 的 `custom.<name>`。主动 abort 不记录 exception。一般错误在源头构建一个主 exception Event；请求和旧 Custom Error 仍可使用 OpenTelemetry `recordException`：

| Event 字段             | 类型   | 条件              | 来源与详细说明                                                                                |
| ---------------------- | ------ | ----------------- | --------------------------------------------------------------------------------------------- |
| `exception.type`       | string | 能识别异常类型    | Error 的 `name`；非 Error 值时由 SDK 补类型：Promise rejection 为 `UnhandledRejection`，资源错误为 `ResourceError`，`window.error` 抛非 Error 值时为 `window.error`。 |
| `exception.message`    | string | 能提取异常消息    | Error message 或归一后的异常文本，用于错误检索和展示。                                        |
| `exception.stacktrace` | string | Error 带 stack 时 | 浏览器提供的调用栈。跨域、非 Error rejection 或浏览器安全策略可能导致缺失。                   |
| `error.component_stack` | string | 主 exception Event，可选 | reportError 提供的组件栈，最多 16384 字符，受共享文本预算限制。 |
| `error.fingerprint` | string | 主 exception Event，可选 | reportError 提供的分组键，最多 256 字符；保留键名，只迁移层级。 |
| `error.truncated` | boolean | 主 exception Event，可选 | 文本预算、cause 循环或层数上限导致信息截断时为 true。 |

请求的 HTTP 非成功状态只设置 Span Attribute/Status，不会自动生成 exception Event；只有实际抛出 Error 时才记录异常。

Error 插件和 `reportError()` 的 `Error.cause` 最多展开 10 层，作为同一 Span 的 `exception.cause` Event，保留每层的 type/message/stacktrace 及从直接原因到更深原因的事件顺序，不再写 `exception.cause.depth`。资源错误使用 `exception.type=ResourceError`，不生成采集器自身的伪堆栈。

## Web Vitals 字段

`span_type=vital` 上报 CLS、FCP、INP、LCP 和 TTFB。文档 FCP/LCP/TTFB 固定绑定初始 View，BFCache 指标绑定恢复 View；CLS/INP 按 View 时间区间汇总。活跃及已结束 View 的 CLS/INP 共用约 30 秒普通合并窗口，LCP 候选使用独立的约 10 秒窗口；后续变化不推迟截止时间，性能条目持续计算。flush、hidden、freeze、View 结束及 shutdown 立即结算已观测值，无变化不生成新版本；迟到条目仍按原 View 修订。检查点不是用户活动，两个窗口均不保证网络送达时间。

| 字段                       | 类型   | 条件/单位                                                 | 来源与详细说明                                                                                                                           |
| -------------------------- | ------ | --------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `vital.metric` | string | 必有      | 指标名的小写值：`cls`、`fcp`、`inp`、`lcp`、`ttfb`。Span 名使用对应的大写值。                        |
| `vital.value`  | number | 必有      | 指标值。CLS 是无量纲分数；FCP、INP、LCP、TTFB 单位均为 ms。非有限值不会上报。                           |
| `vital.id`      | string | 必有      | SDK 生成的稳定指标 ID；同一作用域内同一指标的修订保持不变。                                |
| `vital.version` | number | 必有      | 从 1 开始递增的快照版本。仅筛选参数或网络类型变化时，CLS/INP 保留原版本。详见[修订条件](./performance.md#spa-语义)。 |

`vital.scope` 不再上报，仍在内部和 `beforeSend` 中保留并参与同批合并。接收端对当前内置指标按以下规则分类：CLS/INP 为 `view`；FCP/LCP/TTFB 且 `view.loading_type=initial_load` 为 `document`，`bf_cache` 为 `activation`。所需条件缺失、不符合组合或自定义指标记为未知，不猜测，也不新增替代属性。

服务端按 `vital.id` 取最大版本，不能累加各次 value，也不能将每个快照算作新的 View 样本。Span 起止时间为指标发生时刻（FCP/LCP/TTFB 取条目时刻，CLS/INP 根据内部保留的发生时刻换算，未知时取观测时刻；这两个相对时间属性不再上报），并限制在所属 View 区间内；原 Session/View 身份保持不变；没有 `vital.final`。普通 SPA 路由不会重算文档 FCP/LCP；当前没有 Soft Navigation 指标采集。

所属 View 仍活跃时，每次生成快照前刷新用户、View 名称和业务上下文；结束后冻结最终上下文。文档/恢复指标也使用所属 View 的这份上下文，不改挂后续 View。View 的相对起止时间与 `PerformanceEntry.startTime` 共用时钟，CLS/INP 归属和相对耗时不混用 `Date.now()`；epoch 时间仅用于事件身份关联及 OTLP 时间戳。

查询时可按 `vital.metric` 和 `vital.value` 评估性能。FCP 只有上面三个公共字段；BFCache 恢复的 FCP/LCP 使用双 animation frame 近似恢复绘制时间，不是新的文档首屏。

已结束 CLS/INP 状态允许迟到更新 5 分钟，总状态最多 100 个，按 entry.startTime 的半开区间归属。超出保留范围不改挂当前 View。初始化先恢复保留的 View 历史；首次 manual View 或 BFCache 恢复 View 尚未建立时，指标有界等待关联。授权恢复不会重新采集同一文档的首屏指标。flush/hidden 只是检查点，不结束 View 或续期 Session；shutdown 先导出最后已观测值，再断开原生 observer 和监听，无法等待未来才生成的浏览器条目。

### LCP Attribution

原生 LCP observer 保存当前候选，在合并检查点、首次可信交互或生命周期检查点发布；不必等首次交互才有 LCP。LCP 四段耗时仍在内部计算，但不再上报；最终只保留下列资源和目标字段，缺失不代表 LCP 无效。

| 字段                               | 类型   | 单位/条件               | 来源与详细说明                                                                     |
| ---------------------------------- | ------ | ----------------------- | ---------------------------------------------------------------------------------- |
| `vital.lcp.url`                    | string | LCP 是图片等 URL 资源时 | LCP 资源 URL，经 `redactUrl` 脱敏。文本 LCP 没有资源 URL，因此缺失。               |
| `vital.lcp.target`                 | string | 能安全定位 LCP 元素时   | 观测候选时按 Action 隐私规则快照 selector；无法安全获取时省略，不回退原始 DOM ID。 |

### CLS Attribution

CLS 的 time、前后矩形和 DPR 不再上报；内部仍用矩形选择目标、用时间计算原生 Span 时间。CLS 归因选取最大累计窗口内最大的单次 Shift，不会被同窗口后续较小偏移覆盖。来源节点按 previous/current 两矩形的并集面积选择，包含节点消失时的原矩形，不计算包围盒中间的空白。

| 字段                       | 类型   | 条件/单位                                                 | 来源与详细说明                                                                                                                           |
| -------------------------- | ------ | --------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `vital.cls.target_selector`                | string | 能安全定位时      | 主要 Shift 中并集受影响面积最大的 source 节点，采用 Action 隐私规则。 |

浏览器/source/安全节点定位不可用时省略相应字段。不产生 `vital.cls.load_state` 或 `vital.cls.largest_shift_*`；`load_state` 的归因映射已移除，最终出口也剔除 Hook 写回的该字段。

CLS 忽略 `hadRecentInput=true` 的偏移，并按“相邻偏移间隔小于 1 秒、窗口最长 5 秒”的 Session Window 规则取最大窗口累计值。浏览器支持 Layout Shift 时，新建或恢复出的活跃 View 安排一次普通窗口初始检查，没有位移也可发送 0；生命周期结算可提前提交，不支持时不伪造 0。

### INP Attribution

有有效候选时，SDK 将选中的近似 p98 交互写入以下字段：

| 字段                               | 类型   | 单位/条件               | 来源与详细说明                                                                     |
| ---------------------------------- | ------ | ----------------------- | ---------------------------------------------------------------------------------- |
| `vital.inp.interaction_target`  | string | 能安全定位交互元素时 | Action 显式命名模式的名称或标签回退，不采集整段 DOM 文本。       |
| `vital.inp.target_selector`     | string | 能安全定位交互元素时 | 优先使用交互时已按 Action 隐私规则捕获的 selector。              |
| `vital.inp.interaction_type`    | string | 有候选时             | Performance Event 名，例如 `click`、`keydown`。                  |

INP 候选 observer 阈值为 40ms，另观察 first-input，并以独立低阈值流计数。浏览器支持且已收到归属当前 View、带有效 interactionId 的条目但无候选时可以发送 0，迟到候选再修订；无交互或不支持时不发送。仅覆盖物理文档起点（内部 `relativeStartedAt === 0`）的 View 允许在没有自身有效条目时，凭原生交互计数大于 0 补零；首次手动 View 若回溯到该起点也适用；起点非零的 View 不凭原生计数差值补零，避免把旧 View 跨边界才完成的交互算到新 View。原生 interactionCount 在 View 结束时冻结，并校正跨边界迟到交互；降级使用 interactionId 范围估算，仍受浏览器条目分辨率限制。保留最慢 10 个候选，选近似 p98；值上限为 60,000ms。

INP 三段耗时与相对时间不再上报。内部分段归因合并同 interactionId 或渲染时刻位于固定参考帧 ±8ms 内的条目；同一批次合并后再裁剪分组，只保留与 10 个候选关联的状态。三段与 60 秒限幅后的值共用终点，避免超长处理使阶段总和大于上报值。交互目标快照只匹配 10 秒内的输入，最多保留 100 项，仅存已通过隐私规则的字符串；目标被路由卸载后仍可使用已有快照，禁止采集的结果不触发 DOM 回退。

### TTFB Attribution

TTFB 五段耗时不再上报。内部仍按文档 Navigation Timing 的相邻边界计算，prerender 从 activationStart 扣除预渲染时间，各段非负且总和等于 `vital.value`；BFCache 恢复时为 0。主值、发生时刻和归属不变，接收端不再直接获得这组分段分析字段。

Attribution 字段受浏览器能力和指标实现影响，缺失不代表指标本身无效。当前 SDK 有意只选取诊断价值较高的标量字段，不上传原始 Performance Entry、DOM 节点或完整归因对象。

## Action 字段

Action Span 的 `name` 取最终 `action.type`。自动点击为 `click`，手动上报为 `custom`。要区分具体操作，分别查看 `action.target.name` 和 `action.name`。

| 字段                      | 类型     | 自动 Click               | 手动 Action    | 来源与详细说明                                                                                            |
| ------------------------- | -------- | ------------------------ | -------------- | --------------------------------------------------------------------------------------------------------- |
| `action.id`               | string   | 必有             | 必有           | Action 自身的唯一 ID，始终为单个字符串。子事件通过 `action.ids` 数组关联，不再使用同名字段。                                           |
| `action.type`             | string   | 固定 `click`             | 固定 `custom`  | 区分自动点击和 `reportAction` 主动上报。                                                                  |
| `action.name` | string | 不上报 | payload `name` | 手动上报时记录业务传入的名称。自动点击的该属性仅供内部和 Hook 使用。 |
| `action.target.name`      | string   | 必有             | 不写           | 自动点击提取的目标名称，最多 100 字符；默认从显式名称、可访问名称或安全文本提取，无可用名称时回退小写 tag 名。                                                   |
| `action.target.tag`       | string   | 必有                     | 不写           | 实际点击目标的原始 `tagName`，SDK 转为小写。                                                              |
| `action.target.selector`  | string   | 可定位且隐私允许 | 不写           | 采集时的目标唯一定位结果，最长 512 字符；稳定属性/ID 优先，结构回退。Shadow 边界为非标准 CSS 的 `::shadow` 标记，不保证跨部署稳定。    |
| `action.target.path`      | string[] | 可定位且隐私允许 | 不写           | composedPath 中 Element 的 selector，目标到祖先顺序，最多 10 项、总长 2048 字符；不是原始 DOM 或完整属性。                             |
| `action.target.width`     | number   | 可测量且隐私允许 | 不写           | 目标宽度，CSS px。                                                                                                                     |
| `action.target.height`    | number   | 可测量且隐私允许 | 不写           | 目标高度，CSS px。                                                                                                                     |
| `action.position.x`       | number   | 可测量且隐私允许 | 不写           | 点击相对目标的横坐标，CSS px。                                                                                                         |
| `action.position.y`       | number   | 可测量且隐私允许 | 不写           | 点击相对目标的纵坐标，CSS px。                                                                                                         |
| `action.end_reason`       | string   | 必有             | 不写           | `activity_end`、`no_activity`、`timeout`、`view_change`、`session_expired`、`page_hidden`、`page_exit` 或 `shutdown`。                 |
| `action.frustration.type` | string[] | 检出挫败信号时           | 不写           | 可包含 `rage_click`、`dead_click`、`error_click`；一次 Action 可同时命中多个值。                          |

`action.loading_time` 已停止生成和上报，Hook 不再自动收到；最终 Action 发送副本也会删除 Hook 写回的旧键。接收端仅对 `span_type=action`、`action.type=click` 且 `action.end_reason=activity_end` 的记录，将 Span duration 换算为毫秒作为页面稳定耗时；OTLP 纳秒时间戳先精确求差，再除以 1,000,000。Span 起止不包含尾部 100ms 安静确认等待。`no_activity` 的瞬时 Span、超时、中断、原因缺失或 custom Action 都不据此派生加载耗时，不补 `0`。Error/Long Task 仅关联，不延长页面活动窗口。

`rage_click` 表示 1 秒内对同一目标、相邻距离不超过 100px 的连续至少三次点击，参与的每个 Action 各自打标，不合并也不写分组 ID；`dead_click` 表示点击后没有页面活动、输入、滚动或选择等反馈（链接、表单输入等会排除）；`error_click` 仅由通过过滤进入 SDK 发送流、且 `action.ids` 包含该 Action 的 Error 触发。具体类型由 `action.frustration.type` 表达；未命中时不写该数组。这些启发式信号不等同于业务成功或失败。

`action.error.count`、`action.resource.count`、`action.long_task.count` 仍由服务端从子事件 `action.ids` 派生，客户端不写。普通 flush 只发送准备好的 Span，不强行结束活动窗口。自动点击随 View 边界关闭，已经开始的请求晚到仍使用原关联。

`reportAction({ attributes })` 的业务 Attribute 会合并到手动 Action Span，但固定分类和事件字段由 SDK 写入。业务应避免复用本页保留字段名。

## 白屏字段

Span 名分别为 `blank_screen.detected`、`blank_screen.recovered`、`blank_screen.observation`；阶段用于区分故障、恢复和未知观测，原因由 `blank_screen.reason` 表达。字段筛选方式见 [Span 名称与字段筛选](./span-protocol.md#span-名称与字段筛选)。

当前检测算法按View持续监听活动并节流复检，等待文档就绪；候选空白经二次确认，活动变化重置候选。每次持续故障仅一个 detected，恢复后允许再次故障。

| 字段                                | 类型/条件            | 语义                                                                                                                                                |
| ----------------------------------- | -------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `blank_screen.phase`                | string               | detected / recovered / observation                                                                                                                  |
| `blank_screen.state` | string，仅 observation | loading / unknown；detected/recovered 不上报此字段 |
| `blank_screen.reason`               | string               | detected: empty_viewport/missing_root；observation: loading_visible/insufficient_evidence/activity_timeout/document_not_ready/detection_unavailable |
| `blank_screen.trigger`              | string               | View、页面活动、visible、document_ready等触发来源                                                                                                   |
| `blank_screen.id`                   | string，故障及恢复   | 同一次持续故障的关联ID                                                                                                                              |
| `blank_screen.first_detected_at`    | epoch ms，故障及恢复 | 首次候选空白时刻                                                                                                                                    |
| `blank_screen.detected_at`          | epoch ms，故障及恢复 | 二次确认时刻                                                                                                                                        |
| `blank_screen.duration`             | ms，恢复             | 首次候选至恢复；不是两个采样之间每个像素持续空白的证明                                                                                              |
| `blank_screen.empty_sample_count`   | number，有采样结果   | 空白点数                                                                                                                                            |
| `blank_screen.valid_sample_count`   | number，有采样结果   | 可解释的空白/内容点数                                                                                                                               |
| `blank_screen.ignored_sample_count` | number，有采样结果   | loading覆盖点数                                                                                                                                     |
| `blank_screen.unknown_sample_count` | number，有采样结果   | 媒体、Shadow DOM或预算不足等未知点数                                                                                                                |

恢复时刻读取 recovered Span 的原生 `startTime`（OTLP `startTimeUnixNano`，换算为 epoch ms）；`blank_screen.duration` 保留，SDK 按 `max(0, 恢复时刻 - first_detected_at)` 计算，包含中间后台时间。空白有效点比例可由 `empty_sample_count / valid_sample_count` 推导；有效点数为 0 时按 0 计算，但表示没有有效证据，不能视为页面健康。未采样时不补比例。`recovered_at`、`empty_ratio`、`strategy_version` 不再上报。

仅 detected 使用 `span_type=error`（导出时 Status 默认置为 `ERROR`，不记录 exception Event）；recovered 与 observation 使用 `span_type=custom`，不得累计为错误。未知、持续 loading、文档未就绪或有效点少于 5 个时均不报告白屏；不采集截图、DOM全文、root selector或异常堆栈。`maxWait` 默认10000ms，长等待产生诊断状态并继续有界复检。

## Long Task 字段

支持 Long Animation Frame API 时优先采集其脚本归因；否则回退到 Long Tasks API。默认阈值为 50ms。

### Span 顶层字段

| 字段                       | 类型   | 条件/单位                                                 | 来源与详细说明                                                                                                                           |
| -------------------------- | ------ | --------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `long_task.entry_type`               | string | 必有                            | `long-animation-frame` 或 `long-task`，表示使用的浏览器 Performance Entry 类型。                   |
| `long_task.blocking_duration`        | number | 仅 LoAF，ms                     | 浏览器计算的阻塞时间，表示超出可接受帧预算、真正阻塞交互响应的部分，不等于完整持续时间。            |
| `long_task.first_ui_event_timestamp` | number | LoAF 提供时，相对 timeOrigin ms | 该帧内首个 UI Event 的时间点；可判断长帧是否直接阻塞用户输入。                                     |
| `long_task.render_start`             | number | LoAF 提供时，相对 timeOrigin ms | 浏览器开始本帧渲染阶段的时间点。                                                                   |
| `long_task.style_and_layout_start`   | number | LoAF 提供时，相对 timeOrigin ms | 本帧开始样式计算和布局的时间点，可与 `render_start` 分析渲染阶段开销。                             |

`long_task.id` 已停止生成和上报，Hook 不再自动收到；最终 Long Task 出口也删除 Hook 写回的旧键。使用 `trace_id + span_id`（OTLP `traceId + spanId`）识别和去重记录；script/attribution Event 直接隶属于该 Span，无需独立 ID 关联。

`long_task.name/script_count/dropped_script_count` 和 attribution 的 index 不再生成；`long_task.start_time`、脚本 start_time/truncated 仍可内部保留，但最终不出网。原始脚本总数、主动丢弃数量及字符串截断标记不能从最终 events 数量或 OTLP droppedEventsCount 等价恢复。

Span 持续时间就是 `PerformanceEntry.duration`，不另写 `long_task.duration`。开始时间按原始相对时间解析发生时的 Session/View 及时钟锚点，再转换为 epoch，迟到条目不会直接改挂当前页面。

保留的 first_ui_event_timestamp/render_start/style_and_layout_start/script.execution_start 仍为文档相对时间。由于相对起点不再传输，单条记录不保证能把这些细阶段点全部对齐到 epoch；Span 和脚本 Event 的原生时间线仍准确。

### `long_task.script` Span Event

LoAF 默认优先保留耗时最长的 64 个脚本，再按开始时间排序。`maxScripts` 上限 128；清洗后字符串上限 4096 字符，所有选中脚本 attributes 的 JSON 总预算 32 KiB（UTF-8）。该预算不包含 OTLP Envelope 或 Hook 后续新增字段。Event 时间戳为 `Span 开始时间 + script.startTime - entry.startTime`。

| Event 字段                                          | 类型   | 单位               | 来源与详细说明                                                          |
| --------------------------------------------------- | ------ | ------------------ | ----------------------------------------------------------------------- |
| `long_task.script.duration`                         | number | ms                 | 当前脚本时序条目的总持续时间。                                          |
| `long_task.script.execution_start`                  | number | 相对 timeOrigin ms | 脚本实际开始执行的文档相对时间点；不能直接与 epoch Event.time 相减。              |
| `long_task.script.forced_style_and_layout_duration` | number | ms                 | 脚本触发同步样式计算/布局的耗时，用于定位 layout thrashing。            |
| `long_task.script.invoker`                          | string | -                  | 浏览器给出的调用来源描述，例如事件处理器、计时器或脚本回调；可能包含 URL，不经过 `redactUrl`。            |
| `long_task.script.invoker_type`                     | string | -                  | 调用来源类别，具体枚举由 Long Animation Frame API 实现提供。            |
| `long_task.script.pause_duration`                   | number | ms                 | 脚本执行期间暂停的时间，例如同步等待或浏览器内部暂停。                  |
| `long_task.script.source_char_position`             | number | 字符偏移           | 脚本函数在源文件中的字符位置；无法定位时可能为浏览器默认值。            |
| `long_task.script.source_function_name`             | string | -                  | 浏览器识别的源函数名；匿名函数可能为空字符串。                          |
| `long_task.script.source_url`                       | string | URL                | 脚本源 URL，经 `redactUrl` 脱敏；内联或无法定位脚本时可能为空。         |
| `long_task.script.window_attribution`               | string | -                  | 脚本所属窗口上下文归因，例如当前窗口或其他 frame；值由浏览器 API 提供。 |

### `long_task.attribution` Span Event

Legacy Long Task 的每个 attribution 条目生成一个 Event，Event 时间戳与 Long Task Span 开始时间相同。

| Event 字段             | 类型   | 条件              | 来源与详细说明                                                                                |
| ---------------------- | ------ | ----------------- | --------------------------------------------------------------------------------------------- |
| `long_task.attribution.container_id`   | string | 浏览器提供时 | 归因容器元素的 ID，常用于定位 iframe。                                                  |
| `long_task.attribution.container_name` | string | 浏览器提供时 | 归因容器的 name。                                                                       |
| `long_task.attribution.container_src`  | string | 浏览器提供时 | 归因容器的 src，经 `redactUrl` 脱敏。                                                   |
| `long_task.attribution.container_type` | string | 浏览器提供时 | 容器类型，例如 `iframe`，具体值由浏览器 Long Tasks API 提供。                           |
| `long_task.attribution.name`           | string | 浏览器提供时 | 归因名称，例如 `self`、`same-origin-ancestor`、`cross-origin-descendant` 等浏览器分类。 |

## CSP 字段

适用于 `error.source=csp`，来自浏览器 `SecurityPolicyViolationEvent`。该 Span 固定为 `span_type=error`、`error.source=csp`；最终 Processor 将默认 Status 置为 `ERROR`，保留 `error.handled=false`，固定 `error.message` 不再上报，也不自动增加 Status message 或 exception Event。

| 字段                             | 类型   | 条件                                          | 来源与详细说明                                                                                                |
| -------------------------------- | ------ | --------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| `csp.blocked_uri`         | string | 浏览器提供时     | 被策略阻止的资源地址或 CSP 关键字。HTTP(S)/协议相对 URL 会经 `redactUrl`；`inline`、`eval`、`wasm-eval`、`self` 等关键字保持原值。 |
| `csp.violated_directive`  | string | 必有             | 原策略中被违反的完整 directive 文本，可能包含策略值。                                                                              |
| `csp.effective_directive` | string | 必有             | 浏览器最终用于判定的指令名，例如 `script-src-elem`，更适合低基数聚合。                                                             |
| `csp.disposition`         | string | 必有             | 策略处理方式，通常为 `enforce` 或 `report`；前者实际阻止，后者仅报告。                                                             |
| `csp.source_file`         | string | 能定位触发代码时 | 触发违规的源文件 URL，经 `redactUrl` 脱敏；不一定等于被阻止资源。                                                                  |
| `csp.line_number`         | number | 浏览器提供时     | 触发违规代码的行号；无法定位时可能为 `0`。                                                                                         |
| `csp.column_number`       | number | 浏览器提供时     | 触发违规代码的列号；无法定位时可能为 `0`。                                                                                         |
| `csp.status_code`         | number | 必有             | 违规文档的 HTTP 状态码，由浏览器事件提供；本地文档或无法确定时可能为 `0`。                                                         |
| `csp.original_policy`     | string | 必有             | 浏览器应用的原始 CSP 策略文本，便于还原规则；可能较长并包含内部域名，应通过 `redactAttributes` 评估脱敏。                          |
| `error.source`            | string | 必有，固定 `csp` | 把 CSP 违规纳入统一错误来源维度。                                                                                                  |

## WebSocket 字段

每个被采集的 WebSocket 连接会分别产生 connect/open/error/close 瞬时 Span；四条记录通过 `websocket.connection.id` 关联。名称为 `websocket.<phase> <url.template>`，例如 `websocket.open /ws/notifications`；模板被属性脱敏删除或为空时回退 `websocket.<phase>`。

| 字段                 | 类型    | 条件/取值              | 来源与详细说明                                                                                                    |
| -------------------- | ------- | ---------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `websocket.phase`           | string  | 必有                   | `connect`：构造 WebSocket；`open`：连接成功；`error`：连接或运行期错误；`close`：关闭。                           |
| `websocket.connection.id`   | string  | 必有                   | SDK 为单个 WebSocket 实例生成的连接 ID，用于串联该连接的所有生命周期 Span。                                       |
| `url.full`                  | string  | 必有                   | WebSocket URL 经 `redactUrl` 脱敏；即使 URL 解析失败也保留脱敏后的原字符串。                                      |
| `url.template` | string | 脱敏未删除时 | 浏览器解析后的连接地址先经 `redactUrl`，再由 `tracking.request.getUrlTemplate` 生成路径模板，用于 Span 命名与路径聚合。 |
| `url.scheme`                | string  | URL 可解析             | `ws` 或 `wss`，由 URL protocol 去除末尾冒号得到。                                                                 |
| `server.address`            | string  | URL 可解析             | WebSocket URL 的 hostname，不含端口。                                                                             |
| `server.port`               | number  | URL 显式包含端口       | 显式端口号；协议默认端口未写入 URL 时缺失。                                                                       |
| `websocket.error.phase`     | string  | 仅 `error`             | `connect` 表示 open 前错误；`runtime` 表示连接曾成功打开后发生错误。浏览器 error Event 通常不暴露更详细原因。     |
| `websocket.close.code`      | number  | 仅 `close`             | `CloseEvent.code`，例如正常关闭常见 `1000`；具体协议语义按 WebSocket Close Code 解释。                            |
| `websocket.close.reason`    | string  | 仅 `close`             | 对端/调用方提供的关闭原因文本，可能为空。该值不是 URL，不经过 `redactUrl`，敏感内容应由 `redactAttributes` 清理。 |
| `websocket.close.was_clean` | boolean | 仅 `close`             | 浏览器判断连接是否完成干净关闭握手；`false` 常见于网络中断或异常终止。                                            |

使用 `websocket.phase=error` 检索 WebSocket 错误；连接状态由 `websocket.phase`、`websocket.error.phase` 和 close 字段表达。WebSocket 不上报 `network.protocol.name`，`url.scheme`、server 与关闭数据继续保留。SDK 不采集 WebSocket 消息内容、数量或字节数。`tracking.request.excludedUrls` 对 WebSocket 不生效。

## Custom Event 字段

`reportCustomEvent({ name, attributes, error })` 创建 `custom.<name>`：

| 字段                             | 类型   | 条件                                          | 来源与详细说明                                                                                                |
| -------------------------------- | ------ | --------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| `span_type`    | string | 必有，固定 `custom` | 将主动业务事件归入 Custom 类别。                       |

调用方传入的 `name` 只进入 Span 名 `custom.<name>`，应使用稳定低基数名称，不要放用户 ID、随机值或其他用户输入。Custom Event 还会依次合并 `context.attributes.page()`、`context.attributes.custom()` 和 payload `attributes`，最后统一经过 `redactAttributes`。业务自定义值必须符合 OpenTelemetry Attribute 类型：string、number、boolean 或相应数组；不要传对象、函数或嵌套 JSON。业务应避免覆盖 `span_type` 等保留字段。

## 业务扩展与外部 Instrumentation 字段

固定字典无法穷举以下接入方字段：

- `context.attributes.page()`：合并到 SDK 创建的多数 Span；未配置时默认返回空对象。
- `context.attributes.error()`：合并到三类自动错误 Span。
- `context.attributes.custom()`：合并到 `custom.<name>`。
- `startView({ attributes })`：合并到该 View 的生命周期 Span 和运行时上下文，但 SDK 会过滤 RUM 保留字段，避免覆盖核心关联关系。
- `reportAction/reportCustomEvent` 的 payload `attributes`。
- `useInstrumentation()` 注册的第三方 OpenTelemetry Instrumentation 字段；只要创建时具备采样 Session/View 上下文，也可能进入同一导出链路。

这些字段同样必须是合法 OpenTelemetry Attribute，并会进入全局 `tracking.beforeSend`。SDK API、View 和自定义插件写入的属性会经过 `redactAttributes`；第三方 Instrumentation 自带属性及 Event/Link 属性也在最终导出阶段经过该钩子。后端建模时应把接入方自定义字段与本页 SDK 稳定字段分开治理。

过滤器会读取第三方 HTTP Instrumentation 常用的 `http.url`，以识别并丢弃指向 SDK Collector 的自身上报请求；BK RUM 内置请求插件实际写入的是 `url.full`，不会主动产生 `http.url`。

## 采集边界

SDK 只发送 Trace Span：没有 Metric 或 Log，不采集 HTTP 请求/响应 Body 与业务 Header、WebSocket 消息内容和 Session Replay。计数、分位数、时长聚合和错误分组由服务端从原始 Span 派生。
