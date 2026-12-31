<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# RUM 语义约定

两份文档不重复维护同一套字段规范：一个记录实现现状，一个定义稳定承诺。

「[遥测字段字典](./telemetry-reference.md)」对照当前 `src/` 列出 SDK **实际产出**的 Span 与 Attribute。它回答现在上报了哪些字段；其中包含尚未纳入本约定的字段，不代表这些字段都已形成稳定承诺。

「RUM 语义约定」是前后端共同遵循的语义契约。字段经过评审并标记为 Stable 后，才成为对外稳定承诺。本页字段口径与当前浏览器 SDK 实现对齐；后端入库后派生的字段单独标记为 Backend。

如果两份文档对不上，先查「遥测字段字典」确认 SDK 现在上报了什么。代码中出现了某个字段，并不表示它已经稳定；只有在本页标记为 Stable，前后端才需要长期兼容这个字段。

| 状态                                                             | 描述             |
| -------------------------------------------------------------- | -------------- |
| ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | 当前 SDK 已上报，保持现状。 |
| ![Development](https://img.shields.io/badge/-development-blue) | 当前 SDK 已上报，口径仍可能调整。    |
| ![Backend](https://img.shields.io/badge/-backend-orange)       | 由后端生成，前端不直接上报。 |

原则：

- 浏览器 SDK 只上报原始 RUM Span（OTLP/HTTP JSON Trace），不创建 Metric 或 Log Provider。
- Web Vitals 由 SDK 以 `span_type=vital` 的 Span 上报（`vital.metric` = `cls` / `fcp` / `inp` / `lcp` / `ttfb`）；分位数和跨会话聚合由接收端派生。
- 控制字段规模：只约定当前实现真正使用的字段；未上报字段不要当作采集端契约。

当前字段表描述最终发送协议。部分字段仍存在于内部状态和 `beforeSend`，但在 Vital 快照合并后从 Debug/OTLP 发送副本移除；公开常量和必要计算保留。`vital.scope` 仅内部及 Hook 保留，合并后停报；`vital.version` 继续传输以保证跨批次修订排序。`view.loading_type`、`view.url`、`view.name` 保持上报。

最终发送协议不含 Session 的 start_time/last_activity_time/has_replay、device.id、View 状态及重复导航字段、自动 Action name/name_source、Resource 重复大小和 cache.hit 及七阶段 start/duration、Long Task 冗余属性、Vital 分段和部分归因；具体范围见各节。错误元信息迁到主 exception Event，抑制摘要改用 custom.*，在 Hook 前完成；Hook 删除的 Event/属性/Status 不会从旧值重建。

## 0x01 用户真实监控模型

```text
Session
└── View
    ├── Vital：FCP / LCP / CLS / INP / TTFB
    ├── Action
    ├── Resource
    ├── Error
    ├── Long Task
    ├── WebSocket
    └── Custom
```

## 0x02 公共字段

### a. 顶层字段

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `time`           | ![Backend](https://img.shields.io/badge/-backend-orange)       | str     | 数据上报时间                                                               | 毫秒时间戳字符串。                                                                          |
| `app_name`       | ![Backend](https://img.shields.io/badge/-backend-orange)       | str     | 应用                                                                           | --                                                                          |
| `bk_biz_id`      | ![Backend](https://img.shields.io/badge/-backend-orange)       | str     | 业务 ID                                                                          | --                                                                          |
| `trace_id`       | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str     | Trace ID                                                                       | --                                                                          |
| `span_name` *[1]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str     | 可读的低基数 Span 名称                                                               | 由 SDK 根据 `span_type` 和领域字段生成。                                                   |
| `span_id`        | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str     | Span ID                                                                        | --                                                                          |
| `parent_span_id` | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str     | 父 Span ID                                                                      | --                                                                          |
| `status` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | Status | Span 执行状态 | 包含 `code` 和 `message`。只有错误 Span（含 `reportError()`、CSP 和白屏 detected）、带 Error 的自定义事件和失败的 Fetch/XHR 设置 `ERROR`；被主动取消的 Fetch/XHR 保持 `UNSET`。 |
| `kind`           | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | enum    | [调用类型](https://opentelemetry.io/zh/docs/concepts/signals/traces/#span-kind) | 枚举值：<br>- 未定义：0<br>- 内部调用：1<br>- 同步被调：2<br>- 同步主调：3<br>- 异步主调：4<br>- 异步被调：5 |
| `resource`       | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | object  | 资源信息                                                                           | 服务、环境、SDK 等描述信息。                                                            |
| `events`         | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | Event[] | 事件列表                                                                           | 异常详情和 Long Task 脚本明细通过 Span Event 承载。                                       |
| `links`          | ![Development](https://img.shields.io/badge/-development-blue) | Link[]  | [Span 链接](https://opentelemetry.io/docs/concepts/signals/traces/#span-links)   | 链接的存在是为了 Span 同其他 Span 建立关联，从而表明存在因果关系。                                     |
| `attributes`     | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | object  | 属性                                                                             | 浏览器、设备、网络、异常等各类语义标签和度量。                                                     |
| `start_time`     | ![Backend](https://img.shields.io/badge/-backend-orange)       | int     | 开始时间（微秒）                                                                       | 后端入库字段。SDK 线上传输使用 OTLP `startTimeUnixNano`（纳秒十进制字符串）。 |
| `end_time`       | ![Backend](https://img.shields.io/badge/-backend-orange)       | int     | 结束时间（微秒）                                                                       | 同上，对应 `endTimeUnixNano`。                           |
| `elapsed_time`   | ![Backend](https://img.shields.io/badge/-backend-orange)       | int     | 耗时（微秒）                                                                         | 后端由起止时间相减；浏览器 SDK 不单独上报该 Attribute。     |

**[1] `span_name`**：

| `attributes.span_type` | 生成规则 | 示例 |
| --- | --- | --- |
| `session` | `session.<attributes.session.phase>` | `session.start` |
| `view` | `attributes.view.name` | `订单详情` |
| `resource` | `<attributes.http.request.method> <attributes.url.template>`；method 未知时（静态资源、Timing-only 补报）仅用模板路径<br />缺少模板时为 `resource.<attributes.resource.type>` | `GET /api/orders/:id`<br />`/static/app.js` |
| `action`               | 取最终 `attributes.action.type`。点击目标见 `attributes.action.target.name`，手动操作名见 `attributes.action.name`                                                                | `click`、`custom`                                                  |
| `error` | 自动错误：异常类型<br />白屏：`blank_screen.<attributes.blank_screen.phase>`<br />CSP 违规：`csp.<effective_directive>` | `TypeError`、`ResourceError`<br />`blank_screen.detected`<br />`csp.script-src-elem` |
| `vital` | 大写的 `attributes.vital.metric` | `LCP` |
| `long_task` | `attributes.long_task.entry_type` | `long-animation-frame` |
| `websocket`            | `websocket.<attributes.websocket.phase> <attributes.url.template>`                                                | `websocket.connect /ws/notifications`                                               |
| `custom` | `custom.<name>` | `custom.checkout_success` |

Resource 名称使用脱敏后的 `url.template`；模板缺失时回退 `resource.<type>`，类型也缺失时回退 `resource`，不使用 `url.full` 重建名称，也不猜测 HTTP method。静态文件名中的构建 hash 按现有模板规则保留；Fetch/XHR 可结合 `server.address` 区分跨域同路径，静态资源不再上报 server.address/port，需结合脱敏后的 url.full 识别来源。

WebSocket 的路径沿用 `tracking.request.getUrlTemplate`，在 URL 脱敏后生成，名称读取属性脱敏后的模板；模板缺失时回退 `websocket.<phase>`。白屏统一按 `blank_screen.<phase>` 命名：`detected` 为 Error，`recovered` / `observation` 为 Custom；原因保留在 `blank_screen.reason`，手动 Custom 事件仍使用 `custom.<name>`。

名称不额外拼接事件 ID、完整 URL、错误消息、时间戳或指标数值。业务传入的 View、Action 和 Custom 名称必须保持稳定。

#### Span 名称与字段筛选

本页的 `span_name` 对应 SDK 上传的 OTLP Span `name`。名称用于阅读，类型、阶段、路径和原因的筛选应使用各自的属性，避免把显示名称当作固定分类。

| 查询意图 | 筛选条件（Span Attributes） |
| --- | --- |
| WebSocket 建连 | `span_type=websocket` 且 `websocket.phase=connect`；限定端点时再加 `url.template=/ws/notifications` |
| 空白视口故障 | `span_type=error` 且 `blank_screen.phase=detected` 且 `blank_screen.reason=empty_viewport` |
| 根节点缺失故障 | `span_type=error` 且 `blank_screen.phase=detected` 且 `blank_screen.reason=missing_root` |

WebSocket 的 open/error/close 阶段采用同样的属性筛选方式；按 `websocket.connection.id` 关联同一条连接，跨域同路径再结合 `server.address`。WebSocket 不上报 `network.protocol.name`；`websocket.phase`、`websocket.error.phase`、close 数据以及 `url.scheme`、server 字段保留。白屏恢复与未知观测分别使用 `blank_screen.phase=recovered` / `observation`，两者均为 Custom Span，不计入白屏错误数。

WebSocket 的路径脱敏与模板兜底见[网络采集](./network.md#websocket-生命周期)，白屏阶段及原因见[白屏上报协议](./blank-screen.md#上报协议)。

### b. Resource

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `resource.service.name`                                                                                                | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str    | 服务         | --                                             |
| `resource.service.version`                                                                                             | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str    | 版本          | --                                             |
| [`resource.deployment.environment.name`](https://opentelemetry.io/docs/specs/semconv/resource/deployment-environment/) | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str    | 环境          | 如 `development`、`production`、`staging`、`test`。 |
| `resource.session.sample_rate`                                                                                         | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | number | 会话采样率 | 取值范围为 `0`～`1`。                                 |
| `resource.telemetry.sdk.version`                                                                                       | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str    | SDK 版本      | --                                             |
| [`resource.telemetry.sdk.language`](https://opentelemetry.io/docs/specs/semconv/resource/#telemetry-sdk)               | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | enum   | SDK 语言          | `webjs`。                                       |
| `resource.telemetry.sdk.name` *[1]*                                                                                    | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str    | SDK 名称      | --                                             |
| `resource.device.type`                                                                                                 | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | enum   | 设备类型        | 当前仅为 `desktop`、`mobile`。                     |
| `resource.user_agent.name`                                                                                             | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str    | 浏览器        | 通常指的是浏览器的名称，如 `Chrome`、`Edge`。                 |
| `resource.user_agent.version` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 浏览器版本 | 公开的浏览器版本，如 `123.0.6312.86`、`18.5`。仅能识别主版本时如 `123`。 |
| `resource.user_agent.os.name`                                                                                          | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str    | 操作系统       | 如 `macOS`、`Windows`、`Android`。                 |

**[1] `resource.telemetry.sdk.name`**：固定为 `blueking`，不要把 npm 包名 `@blueking/rum-web` 当作该字段值。

### c. Status

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `status.code`    | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | int | 状态码  | 0（未设置）<br />1（正常）<br />2（异常） |
| `status.message` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 状态描述 | JS、Promise、资源错误、`reportError()` 和带 Error 的自定义事件写入错误消息；请求失败、CSP 和白屏只设置 `status.code`。 |

Error Span（包含 CSP、白屏 detected）默认使用 ERROR Status；`status.message` 在全局 Hook 前后均按 `error.message` 属性键脱敏。

### d. Event

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `events[].name` *[1]*                                                   | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | 事件           |                      |
| `events[].timestamp`                                                    | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | int    | 事件发生时间            | SDK 传输为 OTLP Event UnixNano；后端可转为微秒。 |
| `events[].attributes.exception.type`                                    | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | 异常类型          | 如 `TypeError`。       |
| `events[].attributes.exception.message` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 异常消息 | 如 `Failed to fetch`。请求异常时消息只在这里。 |
| `events[].attributes.exception.stacktrace`                              | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | 异常堆栈          |                      |
| `events[].attributes.error.component_stack` | ![Development](https://img.shields.io/badge/-development-blue) | str | 组件栈 | 主 exception Event，reportError 可选，最多 16384 字符并受共享预算限制。 |
| `events[].attributes.error.fingerprint` | ![Development](https://img.shields.io/badge/-development-blue) | str | 业务分组键 | 主 exception Event，最多 256 字符；接收端改读此位置。 |
| `events[].attributes.error.truncated` | ![Development](https://img.shields.io/badge/-development-blue) | boolean | 信息被截断 | 主 exception Event；文本预算、cause 循环或深度限制导致截断时为 true。 |
| `events[].attributes.long_task.script.duration`                         | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 脚本耗时（ms）      |                      |
| `events[].attributes.long_task.script.execution_start`                  | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 脚本执行开始时间（ms）  |                      |
| `events[].attributes.long_task.script.forced_style_and_layout_duration` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 强制样式与布局耗时（ms） |                      |
| `events[].attributes.long_task.script.pause_duration`                   | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 脚本暂停耗时（ms）      |                      |
| `events[].attributes.long_task.script.source_char_position`             | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 源码字符位置        |                      |
| `events[].attributes.long_task.script.invoker`                          | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | 脚本触发来源           |                      |
| `events[].attributes.long_task.script.invoker_type`                     | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | 脚本触发类型         |                      |
| `events[].attributes.long_task.script.source_function_name`             | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | 脚本函数名          |                      |
| `events[].attributes.long_task.script.source_url`                       | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | 已脱敏的脚本 URL    |                      |
| `events[].attributes.long_task.script.window_attribution`               | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | 脚本窗口关系     |                      |
| `events[].attributes.long_task.attribution.name` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 归因名称 | 仅 `long_task.attribution` 事件，下同。浏览器提供时存在。 |
| `events[].attributes.long_task.attribution.container_type` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 归因容器类型 | 浏览器提供时存在。 |
| `events[].attributes.long_task.attribution.container_id` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 归因容器 ID | 浏览器提供时存在。 |
| `events[].attributes.long_task.attribution.container_name` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 归因容器名称 | 浏览器提供时存在。 |
| `events[].attributes.long_task.attribution.container_src` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 已脱敏的归因容器 URL | 浏览器提供时存在。 |

**[1] `events[].name`**：异常事件固定为 `exception`；长任务事件为 `long_task.script`（Long Animation Frame）或 `long_task.attribution`（Long Tasks）。

---

### e. Link

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `links[].trace_id` | ![Development](https://img.shields.io/badge/-development-blue) | str | 关联 TraceID |     |
| `links[].span_id`  | ![Development](https://img.shields.io/badge/-development-blue) | str | 关联 SpanID  |     |
| `links[].attributes.format` | ![Development](https://img.shields.io/badge/-development-blue) | enum | 传播格式 | `traceparent`、`sentry-trace`、`b3`、`b3-multi`、`datadog`、`sw8`。 |
| `links[].attributes.injected` | ![Development](https://img.shields.io/badge/-development-blue) | boolean | 是否由 SDK 注入 | `false` 表示业务已自带 trace Header。 |

**[1] `links[].trace_id`**：`span_type=resource` 且 `resource.type` 为 `xhr` 或 `fetch`、请求命中 `tracking.request.allowedTracingUrls`，且生成或解析到合法 OTel trace context 时写入一条 Link，记录注入或探测到的后端 Trace。

## 0x03 Attributes

### a. 基础字段

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.user.id`         | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str  | 用户 ID   | --                                             |
| `attributes.span_type` *[1]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | enum | 事件类型 | --                                             |

**[1] `attributes.span_type`**：

| 值           | 描述                   |
| ----------- | -------------------- |
| `session`   | Session 创建、轮换或结束。    |
| `view`      | 页面首次加载或路由视图生命周期。     |
| `resource`  | 静态资源、Fetch 或 XHR 请求。 |
| `error`     | 浏览器错误、白屏或 CSP 违规。    |
| `vital`     | Web 性能指标。       |
| `long_task` | Long Task 或长动画帧。     |
| `action`    | 用户操作或主动上报的 Action。   |
| `websocket` | WebSocket 生命周期事件。    |
| `custom`    | 主动上报的自定义事件。          |

### b. [error](https://opentelemetry.io/docs/specs/semconv/registry/attributes/error/)

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.error.source` *[1]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen)  | str     | 错误来源       | --                                                                   |
| `attributes.code.column` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | int | 代码列号 | 仅 `window.error`。 |
| `attributes.code.filepath` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 代码文件路径 | 仅 `window.error`。经 `redactUrl` 脱敏。 |
| `attributes.code.lineno` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | int | 代码行号 | 仅 `window.error`。 |

**[1] `attributes.error.source`**：

| 值           | 描述                   |
| ----------- | -------------------- |
| `window.error`       | 未捕获的 JS 异常      |
| `unhandledrejection` | 未处理的 Promise 异常 |
| `resource`           | 资源加载错误          |
| `custom` | `reportError()` 主动上报 |
| `console` | 开启 console 采集时的 console 错误 |
| `csp`                | CSP 违规          |
| `blank_screen` | 白屏 detected |

一般错误不再写入 Span 的 `error.message/error.handled`；摘要从 `status.message` 或主 exception Event 的 `exception.message` 读取，`error.source` 继续区分入口。资源错误的 Event/Status 消息为 `Resource load failed: <小写标签名>`，资源 URL 仅保留在经脱敏的 `url.full`，不再复制进摘要。`component_stack/fingerprint/truncated` 保留原键名并迁到主 exception Event，见 Event 表；它们是项目自定义字段，`exception.stacktrace` 仍只存 JS 栈。

Error 插件和 `reportError()` 最多记录 10 层 `exception.cause` Event，保留每层 type/message/stacktrace 与从直接原因到更深原因的顺序，不再写 `exception.cause.depth`；不增加 Error Span 数。CSP 和白屏不经过这条迁移路径；CSP 与白屏 detected 保留 `error.handled=false`，固定 `error.message` 不再生成和上报，也不新增 Status message 或 exception Event。原因读取 CSP directive 或 `blank_screen.reason`。

### c. [browser](https://opentelemetry.io/docs/specs/semconv/registry/attributes/browser/)

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.browser.screen.height` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | int | 屏幕高度（CSS px） | -- |
| `attributes.browser.screen.width` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | int | 屏幕宽度（CSS px） | -- |
| `attributes.browser.viewport.height` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | int | 可视区域高度（CSS px） | -- |
| `attributes.browser.viewport.width` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | int | 可视区域宽度（CSS px） | -- |

### d. [network](https://opentelemetry.io/docs/specs/semconv/registry/attributes/network/)

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.network.connection.type` | ![Development](https://img.shields.io/badge/-development-blue) | enum | 网络连接类型    | 直接使用浏览器 `navigator.connection.type` 的原始值；字段不存在时不上报。 |
| `attributes.network.effective_type`  | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str  | 网络质量  | --                                                          |
| `attributes.network.status`          | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | enum | 网络状态  | `connected`、`not_connected`。                                |

**[1] `attributes.network.connection.type`**：表示设备当前使用的物理网络连接方式。SDK 直接上报
[`navigator.connection.type`](https://wicg.github.io/netinfo/#connectiontype-enum)；浏览器不支持该 API
或没有返回 `type` 时不携带该字段。

| 值          | 描述       | 备注                                      |
| ---------- | -------- | --------------------------------------- |
| `bluetooth` | 蓝牙网络     | 通过蓝牙网络连接。                               |
| `cellular`  | 蜂窝移动网络   | 不表示具体移动网络代际。                            |
| `ethernet`  | 以太网      | --                                      |
| `mixed`     | 混合连接     | 浏览器同时使用多种连接方式。                          |
| `none`      | 无网络连接    | 通常与 `network.status=not_connected` 同时出现。 |
| `other`     | 其他连接方式   | 浏览器知道连接类型，但不属于已列出的类型。                   |
| `unknown`   | 未知连接方式   | 已建立网络连接，但浏览器无法或不愿提供连接类型。                |
| `wifi`      | Wi-Fi 网络 | 仅表示通过 Wi-Fi 连接，不代表网络一定快。                 |
| `wimax`     | WiMAX 网络 | 通过 WiMAX 连接。                             |

**[2] `attributes.network.effective_type`**：表示浏览器根据延迟和下载速度估算出的实际网络质量。

| 值          | 描述       | 备注                                      |
| ---------- | -------- | --------------------------------------- |
| `slow-2g` | 极慢 | 页面和图片加载非常慢，通常只能满足少量文本传输。   |
| `2g`      | 较慢 | 简单页面可以打开，图片、脚本和接口请求可能明显缓慢。 |
| `3g`      | 中等 | 普通网页基本可用，但大资源和复杂页面仍可能等待。   |
| `4g`      | 较快 | 延迟和带宽表现较好，适合大多数 Web 应用。    |

### e. session

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.session.id`               | ![Stable](https://img.shields.io/badge/-stable-lightgreen)  | str     | 会话 ID    | --                                              |
| `attributes.session.type`             | ![Stable](https://img.shields.io/badge/-stable-lightgreen)  | enum    | 会话类型     | 当前固定为 `user`。                                   |
| `attributes.session.phase` *[1]*      | ![Stable](https://img.shields.io/badge/-stable-lightgreen)  | enum    | 会话阶段 | --                                              |
| `attributes.tab.id`                     | ![Development](https://img.shields.io/badge/-development-blue) | str     | 标签页分组标识   | 与 Session/View 分开，不用于结束去重。         |

**[1] `attributes.session.phase`**：

| 值           | 描述                   |
| ----------- | -------------------- |
| `start` | 创建首个 Session。          |
| `rotate` | 旧 Session 到期后创建新 Session。 |
| `end`    | 共享状态提交者确认 Session 超时结束，使用旧 ID 和逻辑截止时间。 |

生命周期 Span 为瞬时事件，`start`/`rotate` 的 Span 时间就是会话起点。`session.start_time/last_activity_time/has_replay` 不再上报，内部续期和历史归属保持。会话总时长需关联起点与 end；缺少起点时不能恢复完整时长。多个 Tab 的本地 View 结束不等于多次 Session 结束；接收侧按应用隔离范围、Session ID 与 phase 幂等处理，并允许网络重试或缺少 end。

### f. view

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| --- | --- | --- | --- | --- | --- |
| `attributes.view.id`                  | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str    | 页面 ID                   |                                               |
| `attributes.view.name` *[1]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 页面名称 | 如 `/apm/home`。 |
| `attributes.view.loading_type` *[2]*  | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str    | 页面加载类型                  | --                                            |
| `attributes.view.url`                 | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str    | 页面 URL                  | 如 `https://example.com/cur`。                  |
| `attributes.view.previous_url_template` | ![Development](https://img.shields.io/badge/-development-blue) | str  | 上一个页面                | 与 `view.url_template` 使用同一规则；初始 View 为空字符串。 |
| `attributes.view.referrer`            | ![Development](https://img.shields.io/badge/-development-blue) | str    | 初始来源 URL              | 仅首次加载且值非空时上报，需进行 URL 脱敏。                      |
| `attributes.view.url_template` *[3]*  | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | str    | 页面                  | 如 `/apm/home`。                                |
| `attributes.view.loading_time` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 页面加载耗时（ms） | 计算完成后上报；页面进入后台、关闭 `loadingTime` 或没有页面活动等候选时不上报。 |
| `attributes.view.loading_time_source` | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | enum   | 页面加载计时方式                | `auto`、`manual`。                              |
| `attributes.view.phase` *[4]*         | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | enum   | 页面阶段                | 枚举值：<br>- start<br>- update<br>- end          |
| `attributes.view.started_at` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 页面开始时间（ms） | 初始 View（含 manual 模式的第一个 View）：`performance.timeOrigin`（epoch ms）；起点已不属于当前 Session 时按 `route_change` 取创建时刻<br />BFCache View：`pageshow` 事件时刻<br />其他 View：创建时刻 |
| `attributes.view.end_reason` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 页面结束原因 | 仅 `end`：`pushState`、`replaceState`、`popstate`、`hashchange`、`manual`、`pagehide`、`bfcache`、`session_expired`、`shutdown`。 |
| `attributes.view.custom_timings.<name>` | ![Development](https://img.shields.io/badge/-development-blue) | number                                               | 业务耗时（ms）       | 相对当前 View 起点；同名更新，最多 100 项。                                                                                  |

**[1] `attributes.view.name`**：优先使用 `startView({ name })` 或 `setViewName()` 设置的名称；未显式设置时，默认取 `attributes.view.url_template`。

**[2] `attributes.view.loading_type`**：

| 值           | 描述                   |
| ----------- | -------------------- |
| `initial_load`    | 初始加载    |
| `route_change`    | 路由切换        |
| `session_renewal` | 会话续期后重建         |
| `bf_cache`        | 前进后退缓存恢复 |

**[3] `attributes.view.url_template`**：用于聚合的页面路径。Hash 模式取逻辑路由路径，History/document 取 pathname；默认把数字 ID、UUID 和长十六进制段替换为 `:id`。显式 `startView({ urlTemplate })` 优先于 `tracking.view.getUrlTemplate`，可由 Router matched 路由提供准确模板。query-only 变化只更新 URL 上下文，不建立新 View；URL 本身仍经过隐私脱敏。

**[4] `attributes.view.phase`**：当前 View Span 的生命周期阶段。一个 View 不用一条长 Span 表达，而是发送多条瞬时生命周期 Span。

除 Loading Time、名称与上下文变化外，提交待更新内容的 flush、页面隐藏和冻结也会产生 update 检查点；单纯时间增长不生成周期快照。`view.version` 继续在内部递增并对 `beforeSend` 可见，最终 Debug/OTLP 不上报。接收端按应用、`session.id`、`view.id` 聚合，以 Span `startTime`（OTLP `startTimeUnixNano`）排序并结合 `view.phase` 判断生命周期；重复传输按 `trace_id + span_id`（OTLP `traceId + spanId`）去重。同毫秒同 phase 的多个快照或墙钟回拨时，不保证严格修订先后，不能用网络到达顺序或 Span ID 代替修订序号。

停留时长由选定快照的 Span `startTime` 减 `view.started_at` 得到，自定义 timing 随该快照读取，不对多份快照求和；缺失 end 时最后检查点只提供已观察下界。检查点不更新 Session 用户活动时间。view.time_spent/foreground_time/is_active/page_states 仍在内部计算但不再上报，前台时长和状态历史不能从当前协议精确重建；View Span 为瞬时快照，不能用 Span duration 替代停留时长。以下三条 Span 是简化示例，实际 update 可以有多条。

```text
逻辑 View：view.id=view-A（initial_load）
│
├── Span #1：phase=start
│   │
│   ├── 上报时机：View 创建
│   ├── view.loading_time       = 不存在
│   ├── timing.response_start         = 120     ← 创建时已可读取
│   ├── timing.dom_interactive    = 不存在   ← 此时还是 0
│   ├── timing.dom_content_loaded_event_end = 0
│   ├── timing.dom_complete       = 不存在
│   └── timing.load_event_end         = 0
│
│   SDK 创建 View 时读取一次 PerformanceNavigationTiming。
│   timing.dom_interactive/dom_complete 只写有限且大于 0 的值；其他原始 timing 时间点保留有效的 0。
│
├── Span #2：phase=update
│   │
│   ├── 上报时机：Loading Time 计算完成
│   ├── view.loading_time       = 820
│   ├── timing.response_start         = 120
│   ├── timing.dom_interactive    = 350
│   ├── timing.dom_content_loaded_event_end = 420
│   ├── timing.dom_complete       = 680
│   └── timing.load_event_end         = 700
│
│   SDK 等待以下两个条件完成：
│   ├── load 事件已完成
│   └── 页面请求、资源和 DOM 活动结束
│
│   然后重新读取 PerformanceNavigationTiming，
│   将导航字段、timing.* 和 Loading Time 一起放入 update Span。
│
└── Span #3：phase=end
    │
    ├── 上报时机：路由切换、页面离开、Session 过期或 SDK 关闭
    ├── view.loading_time       = 820
    ├── timing.response_start         = 120
    ├── timing.dom_interactive    = 350
    ├── timing.dom_content_loaded_event_end = 420
    ├── timing.dom_complete       = 680
    └── timing.load_event_end         = 700

    end 前补读初始导航已产生的时间点，再携带最终属性快照。
```

```text
时间 ───────────────────────────────────────────────────────────>

View A  ███████████████████████████████│
        ├─ 查询订单 Action
        └──── GET /api/orders ─────────┘
                                       │ 路由切换
View B                                 ███████████████████████│
                                       ├─ 查询用户 Action
                                       └── GET /api/users ────┘
```

### g. resource

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.resource.initiator_type`               | ![Stable](https://img.shields.io/badge/-stable-lightgreen)  | str     | 原始发起方式            | PerformanceResourceTiming.initiatorType。                              |
| `attributes.resource.type` *[1]*             | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | enum    | 资源类型                | --                                                                      |
| `attributes.resource.size`                         | ![Stable](https://img.shields.io/badge/-stable-lightgreen)  | int     | 资源大小                | decodedBodySize，解压后正文大小（bytes）；不是 transferSize。                                                                     |
| `attributes.resource.transfer_size` *[6]*          | ![Stable](https://img.shields.io/badge/-stable-lightgreen)  | int     | 传输大小                | --                                                                     |
| `attributes.resource.encoded_body_size`      | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | int     | 压缩后大小             | --                                                                      |
| `attributes.resource.protocol`               | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str     | 资源协议                | 浏览器提供下一跳协议时存在，如 `h2`、`h3`、`http/1.1`。                                   |
| `attributes.resource.delivery_type` *[4]*          | ![Stable](https://img.shields.io/badge/-stable-lightgreen)  | str     | 资源获取方式            | 有交付类型或最终缓存路由时上报。`service_worker` 表示已确认 SW 缓存命中。               |
| `attributes.resource.render_blocking_status` *[5]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen)  | enum    | 渲染阻塞状态            | 浏览器支持该字段时存在。                                               |

`resource.{worker,dns,connect,ssl,redirect,first_byte,download}.{start,duration}` 共 14 个派生字段已停报：静态资源、实时 Fetch/XHR 和安装前 Timing-only 请求均不再自动生成，`beforeSend` 也不再自动收到；最终 `span_type=resource` 的发送副本会删除 Hook 写回的旧键。

Resource 原始时间点、SW 路由来源与 Timing 完整性标记统一见 [timing](#n-timing)，不再输出 `resource.timing.*`。接收端按[网络阶段计算](./telemetry-reference.md#网络阶段计算)中的公式及本页资源加载时序的可见性规则派生阶段，不能把浏览器隐藏的 `0`、缺失或倒序时间点直接当作耗时。

**[1] `attributes.resource.type`**：

| 值           | 描述                   |
| ----------- | -------------------- |
| `fetch` / `xhr`            | API 请求。                                                          |
| `document`                 | 文档类型，例如 frame/iframe 发起的资源；不表示已单独采集初始 HTML。 |
| `js` / `css`               | 脚本与样式文件。                                                    |
| `image` / `font` / `media` | 图片、字体和音视频。                                                |
| `beacon` | Beacon 请求；仅来自 Resource Timing，不写 `http.request.method`。 |
| `other`                    | 无法确认的资源类型。                                                |

`attributes.resource.initiator_type` 单独保留浏览器原始发起方式；例如 CSS 发起图片请求时，type 为 image，initiator_type 为 css。Timing-only 资源无法确认 HTTP method 时省略该字段。

**[2] 单位**：资源大小为 bytes；`timing.*` 原始时间点为毫秒。当传输、正文大小和请求时序全部不可见时，大小字段不上报。

**[3] 缓存与交付信息**

`resource.cache.hit` 不再上报，解压后大小统一使用 `resource.size`，不再双写 `resource.decoded_body_size`。内部仍可使用原始 Resource Timing 判断缓存，接收端应按明确的交付证据处理：排除 `worker_start`、`worker_router_evaluation_start`、`worker_cache_lookup_start` 或 SW 路由来源指示的参与后，`delivery_type=cache` 表示 HTTP 缓存交付；与 `transfer_size=0` 同时成立时才可按本地非网络交付展示。筛选 `attributes.resource.delivery_type = 'service_worker'` 可取得已确认由 Service Worker 的 Cache Storage 交付的资源。

缺失或 `other` 不代表未命中缓存，也不能仅凭 `transfer_size=0` 与正文非零下结论。SDK 将原始空 `deliveryType` 归一为 `other`，接收端不能精确重建内部基于原始空值的兜底分支。协商缓存仍可能经过网络，`transfer_size` 可以为 `300`。

SDK 读取 SW 来源时优先使用规范名 `workerMatchedRouterSource` / `workerFinalRouterSource`，不可用时读取浏览器别名，并统一写入 `timing.*_router_source`。

**[4] `attributes.resource.delivery_type`**：

| 常见值                     | 描述                                |
| ----------------------- | --------------------------------- |
| `cache`                 | 浏览器报告缓存交付。排除 SW 参与后，可用于识别本地或经网络校验的 HTTP 缓存。                      |
| `other`                 | 浏览器返回空交付类型；不能据此确认是否使用缓存。                          |
| `navigational-prefetch` | 由导航预取缓冲区交付。                       |
| `service_worker`        | 已确认由 Service Worker 的 Cache Storage 交付，包含可识别的 Fetch Handler 缓存响应及静态路由缓存命中。 |

规范来源：[Resource Timing](https://www.w3.org/TR/resource-timing/)、[Prefetch](https://wicg.github.io/nav-speculation/prefetch.html)、[Chromium Cache Storage Timing](https://chromium.googlesource.com/chromium/src/+/lkgr/docs/experiments/service-worker-static-routing-api-timing-info.md)。

静态路由最终来源为 `cache` 时上报 `service_worker`，即使浏览器未提供 `deliveryType`。浏览器原始 `deliveryType` 为 `cache-storage` 时也归入 `service_worker`，但最终来源明确为 `network` 时优先按回源处理，保留浏览器交付类型。其余非空值原样上报，空字符串归一为 `other`，缺失则省略。仅有 SW 启动时间、缓存查询时间、匹配缓存规则或传输大小为零，都不足以确认 SW 缓存命中。

**[5] `attributes.resource.render_blocking_status`**：

| 值           | 描述                   |
| ----------- | -------------------- |
| `blocking`     | 可能阻塞渲染。 |
| `non-blocking` | 不阻塞渲染。 |

取值定义见 [Resource Timing](https://www.w3.org/TR/resource-timing/)。浏览器不支持该字段时，SDK 不写入。

**[6] `attributes.resource.transfer_size`**：

这是浏览器按规范返回的传输大小，响应头部分使用固定 `300` 字节估值，不是抓包得到的精确网络流量。字段是否可见还受浏览器实现和 Timing-Allow-Origin 影响。

根据 [Resource Timing 的 `transferSize` 定义](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-transfersize)，浏览器按以下规则返回值：

| 缓存模式 | 返回值 |
| --- | --- |
| `local`：直接使用本地缓存 | `0` |
| `validated`：经网络校验后复用缓存 | `300` |
| 其他情况 | 编码后的响应正文大小（`encodedBodySize`）加 `300` |

其中，`300` 是规范用于替代实际 HTTP 响应头总字节数的固定值，避免通过响应头大小推断某些 Cookie 是否存在，详见 [隐私问题讨论](https://github.com/w3c/resource-timing/issues/238)。

### h. action

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.action.id` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | Action 自身的操作 ID；不用于子事件关联 | -- |
| `attributes.action.ids`                    | ![Development](https://img.shields.io/badge/-development-blue) | str[]  | Resource/Error/Long Task 关联的全部 Action ID；无关联时不写                                                |
| `attributes.action.name` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | custom Action 的业务名称。自动点击的目标名称见 `attributes.action.target.name` | -- |
| `attributes.action.type` *[2]*             | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str   | 操作类型   | --     |
| `attributes.action.target.name` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 操作元素 | 仅自动点击。 |
| `attributes.action.target.tag` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 操作元素标签 | 仅自动点击。 |
| `attributes.action.target.selector`        | ![Development](https://img.shields.io/badge/-development-blue) | str    | 自动点击目标唯一定位结果，最长 512 字符；稳定属性/ID 优先，结构回退，Shadow 边界为非标准 CSS 的 `::shadow` |
| `attributes.action.target.path`            | ![Development](https://img.shields.io/badge/-development-blue) | str[]  | 自动点击 composedPath 中 Element 的 selector，目标到祖先最多 10 项、总长 2048 字符                         |
| `attributes.action.target.width`           | ![Development](https://img.shields.io/badge/-development-blue) | number | 自动点击目标宽度，CSS px                                                                                   |
| `attributes.action.target.height`          | ![Development](https://img.shields.io/badge/-development-blue) | number | 自动点击目标高度，CSS px                                                                                   |
| `attributes.action.position.x`             | ![Development](https://img.shields.io/badge/-development-blue) | number | 自动点击相对目标的横坐标，CSS px                                                                           |
| `attributes.action.position.y`             | ![Development](https://img.shields.io/badge/-development-blue) | number | 自动点击相对目标的纵坐标，CSS px                                                                           |
| `attributes.action.end_reason` *[4]*       | ![Development](https://img.shields.io/badge/-development-blue) | enum   | 自动 Action 结束观察的原因                                                                                 |
| `attributes.action.frustration.type` *[3]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str[] | 异常点击类型   | --     |

Action 自身的 `action.id` 始终为单字符串；Resource/Error/Long Task 只使用 `action.ids` 数组，不双写旧 `action.id`。逐 Action 记录有效区间及所属 Session/View，按子事件发生时间匹配全部关联；无 `span_type` 的通用 OpenTelemetry Span 不自动推测 Action 归属。View/Session 边界关闭自动 Action，已开始请求晚到结束仍保留原关联。计数 `action.error.count`、`action.resource.count`、`action.long_task.count` 由服务端派生，客户端不写。

目标快照在 click 捕获时生成，不保证跨发布稳定，也不能还原浏览器未暴露的关闭 Shadow Root。名称默认使用 text 模式，显式名称优先，再提取可访问名称和安全文本；可设置 explicit 仅使用显式名称。输入值或可编辑内容不被读取。`data-bk-privacy=mask` 阻止文本/可访问名称但允许显式业务标签；目标或祖先为 `data-bk-privacy=hidden` 或被隐藏时跳过整个 Action。selector/path 也遵循目标隐私规则：mask 下不采集 ID/test data 属性，只保留显式标签和结构。`aria-hidden` 仅过滤文本，不丢弃可见目标点击；键盘激活不填鼠标位置。无法在上限内唯一定位时省略，不截断为无效定位字符串。

**Action 页面稳定耗时**：`action.loading_time` 已停止生成和上报，`beforeSend` 不再自动收到，最终 Action 出口也删除 Hook 写回的旧键。仅当 `span_type=action`、`action.type=click` 且 `action.end_reason=activity_end` 时，接收端将原生 Span duration 换算为毫秒作为稳定耗时；OTLP 纳秒时间戳先精确求差，再除以 1,000,000。`no_activity` 为瞬时 Span；超时与生命周期中断结束于截止或中断时刻，这些情况、缺失结束原因及 custom Action 均不能据此认定加载完成，也不补 `0`。Error/Long Task 不延长页面加载窗口，尾部 100ms 安静确认只用于子事件关联，不计入 Span。

**[2] `attributes.action.type`**：

| 值           | 描述                   |
| ----------- | -------------------- |
| `click` | 可见页面中的可信主键 click，包括浏览器由键盘激活控件产生的 click。 |
| `custom`            | 通过 `reportAction({ name })` 主动上报；Span 名为 `custom`，业务名称见 `action.name`。                                   |

**[3] `attributes.action.frustration.type`**：

| 值          | 描述       | 备注                                      |
| ---------- | -------- | --------------------------------------- |
| `rage_click`  | 愤怒点击 | [a] `1 s` 内对同一 DOM 元素连续点击至少 `3` 次，且相邻点击距离不超过 `100 px`。<br />[b] 滚动或文本选择会中断或撤销判定。     |
| `dead_click`  | 无响应点击 | [a] 点击后未检测到请求、资源加载、DOM 变化或打开窗口，也没有输入、滚动或文本选择。<br />[b] 链接、文本输入框等难以可靠判断的目标会排除；Error/Long Task 不作为加载活动。 |
| `error_click` | 报错点击   | 通过采样和 beforeSend 等过滤进入 SDK 发送流，且 `action.ids` 包含该 Action 的前端错误。                                                                                  |

该字段为数组，同一个 Action 可以同时命中多个值；未命中时不写入。消费端应按集合处理，不依赖数组顺序。这些信号是 SDK 的启发式判断，不等同于业务操作失败。

Rage 当前仍保留三次独立 Action 各自标记，不合并、不输出挫败分组 ID。`reportAction()` 只产生瞬时动作，不建立关联窗口；持续型手动 Action API 不属于当前协议。

**[4] `attributes.action.end_reason`**：

| 值                | 含义                                        |
| ----------------- | ------------------------------------------- |
| `activity_end` | 有页面活动并正常稳定，可用 Span duration 计算稳定耗时 |
| `no_activity`     | 验证窗口内无页面活动                        |
| `timeout`         | 到达配置的最长观察时间                      |
| `view_change`     | 所属 View 结束或切换                        |
| `session_expired` | 所属 Session 结束                           |
| `page_hidden`     | 页面切到后台                                |
| `page_exit`       | 页面退出                                    |
| `shutdown`        | 插件停止                                    |

该字段仅用于自动 Action。普通 flush 只发送已准备好的 Span，不强制结束观察或把它标记为加载完成。挫败通过 `action.frustration.type` 表达，不代替结束原因，也不表示业务成功。

### i. http & [url](https://opentelemetry.io/docs/specs/semconv/registry/attributes/url/) & server

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.url.full` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 完整 URL（已脱敏） | 如 `https://example.com/apm`。Resource 与 WebSocket 上报。 |
| `attributes.url.scheme`                | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | URL 协议     | 仅 WebSocket 上报，取值 `ws` / `wss`。 |
| `attributes.url.template` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 低基数路径模板 | 如 `/api/orders/:id`。Resource 与 WebSocket 上报。 |
| `attributes.http.request.method` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 请求方法 | Fetch/XHR 使用实际方法；静态资源及 Timing-only 补报（含 Beacon）无法确认方法，不写。 |
| `attributes.http.response.status_code` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | int | HTTP 状态码 | 如 `200`、`404`。浏览器提供大于 `0` 的状态码时上报。Fetch/XHR（`attributes.resource.type` 为 `fetch` 或 `xhr`）没有该字段时：`status.code = 2` 是超时或网络失败，`status.code = 0` 是被主动取消。例外：Fetch 的 opaque Response（状态码为 `0`）和 SDK 停止采集时仍在进行的请求，同样是 `status.code = 0` 且无状态码。静态资源不设置 `status.code`，不适用这条规则。 |
| `attributes.server.address` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 服务器地址 | 如 `example.com`。Fetch/XHR（含 Timing-only 补报）与 WebSocket 上报，静态 Resource 不上报。 |
| `attributes.server.port`               | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | int | 服务器端口     | 上报范围同 `server.address`，仅 URL 显式带端口时上报。 |

### j. vital

Vital 是可修订的瞬时指标快照。相同作用域中的同一指标保持 `vital.id`，快照变化时递增 `vital.version`。接收端按 ID 取最大版本后，再计算分布和跨 View 聚合；不能累加各版本 value 或将修订重复计为新样本。Span 时间为指标发生时刻：FCP/LCP/TTFB 取对应条目时刻（BFCache 为恢复后首帧），CLS/INP 使用内部保留的相对时刻换算（vital.cls.time/vital.inp.time 不再上报）；发生时刻未知（如 CLS/INP 为 0）时取观测时刻。所有修订都限制在所属 View 的起止区间内，迟到修订不会落到 View 结束之后。Session/View 关联使用原归属时间，没有 `vital.final` 字段。

`vital.scope` 在内部及 `beforeSend` 中保留，参与同批合并后从最终发送副本移除。当前内置指标由接收端分类：CLS/INP 为 `view`；FCP/LCP/TTFB 且 `view.loading_type=initial_load` 为 `document`，`bf_cache` 为 `activation`；条件缺失、不符合组合或自定义指标记为未知，不猜测。文档指标固定关联初始 View，即使首次 paint 晚于 SPA 重定向也不改挂 route_change；BFCache 指标关联恢复 View。当前没有 Soft Navigation 指标采集。

所属 View 活跃时每次快照刷新用户、View 名称及业务上下文，结束后冻结最终元数据；Session/View 身份不变。性能条目归属及 CLS/INP 相对时间使用 View 独立保存的相对起止时间，与 Performance API 共用时钟；epoch 时间仅用于上下文关联及 OTLP 时间戳。

活跃及已结束 View 的 CLS/INP 共用约 30 秒普通合并窗口，文档 LCP 候选使用独立的约 10 秒窗口；后续变化不推迟截止时间，性能条目持续计算，LCP 普通窗口到期不提前发布 CLS/INP。flush、hidden、freeze、View 边界、shutdown 绕过普通窗口，立即结算已观测值；值、归因和业务上下文无变化时不生成新版本。同一次 export 中同一应用、Session、View、作用域和指标身份只保留最大版本的完整快照，因此收到的版本可以不连续；跨批次仍按版本覆盖，不能用最大 value 代替最新版本。检查点本身不结束 View 或为 Session 续期；后台任务节流及导出器批处理可能延迟实际发送，普通窗口不是服务端可见时间保证。结束 View 的 CLS/INP 状态允许迟到修订 5 分钟，总保留状态最多 100 个；条目按 startTime 所在的半开区间归属，过期条目不会改挂当前 View。shutdown 先导出最后已观测的 LCP 等指标，再断开原生 observer、监听和待执行任务，不等待浏览器尚未产生的未来条目。

初始化先恢复保留范围内的 View 历史，再处理 buffered 条目；首次 manual View、BFCache 恢复 View 尚未就绪时有界等待关联。撤权再授权不重复采集同一文档的 FCP/LCP/TTFB。BFCache 的 FCP/LCP 是恢复后双 animation frame 的绘制近似值，TTFB 为 0；不要与新文档首屏样本混为一类。当前没有自定义 duration vital 或自动 INP–LoAF 脚本关联。

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.vital.id`                         | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | 指标 ID           |                                      |
| `attributes.vital.version`                            | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 指标快照版本                   | 从 1 递增；同 ID 取最大版本覆盖。                                        |
| `attributes.vital.metric`                     | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | enum   | 指标                  |                                      |
| `attributes.vital.value`                      | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 指标值                |                                      |
| `attributes.vital.inp.interaction_target` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 交互目标元素 | `data-bk-action-name`（或配置的 `nameAttribute`）的显式名称，否则为标签名。 |
| `attributes.vital.inp.target_selector`                | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | 目标 selector                  | 使用 Action 相同的节点隐私和结构定位策略；可能缺失。                     |
| `attributes.vital.inp.interaction_type` *[4]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str | 交互类型 | --- |
| `attributes.vital.lcp.target`                 | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | LCP 元素选择器              | 如 `div`。                             |
| `attributes.vital.lcp.url`                    | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | LCP 资源 URL（已脱敏）      | --                                   |
| `attributes.vital.cls.target_selector`                | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | str    | 主要偏移的目标 selector        | 该 Shift 中前后矩形并集面积最大的 source，遵守 Action 隐私规则。         |

**[1] `attributes.vital.metric`**：

| 值          | 描述       | 备注                                      |
| ---------- | -------- | --------------------------------------- |
| cls | [CLS（累积布局偏移）](https://web.dev/articles/cls) | SDK 按逻辑 View 的布局偏移窗口计算最大累计分数；建议控制在 0.1 或更低。 |
| inp  | [INP（交互到下一次绘制）](https://web.dev/articles/inp) | SDK 按逻辑 View 的交互数量选近似 p98 候选，在检查点和结束后迟到条目到达时持续修订。                                                                                   |
| lcp  | [LCP（最大内容绘制）](https://web.dev/articles/lcp) | Core Web Vital 中的一个重要且稳定的指标，测量从页面开始加载，到视窗中可见的最大图像、文本块或视频的渲染时间，用于衡量页面加载的速度（用户感受：页面主要内容出来了）。        |
| fcp  | [FCP（首次内容绘制）](https://web.dev/articles/fcp)     | 文档首次内容绘制耗时；不代表业务主体已经可用，也不能单独用于白屏判定。                                                                                                |
| ttfb | [TTFB（首字节耗时）](https://web.dev/articles/ttfb)            | 从用户开始导航到页面到响应首字节开始传输之间所经历的时间。                                                                     |

**[2] `attributes.vital.value`**：CLS 单位为 `1`，FCP、INP、LCP、TTFB 单位为 `ms`。

**[3] CLS 归因**：按 SDK View 使用“相邻偏移间隔小于 1 秒、窗口最长 5 秒”规则取最大累计窗口，归因选择该窗口内最大的单次 Shift；后续较小位移不覆盖主要来源。source 按前后矩形并集面积选择，节点消失时仍计算原矩形面积，不计算两矩形间的空白。累计值输出四位小数，窗口比较保留原始精度。浏览器支持 Layout Shift 但没有偏移时可发 0；不支持时不伪造 0。归因只上报 `vital.cls.target_selector`。

**[4] `attributes.vital.inp.interaction_type`**：浏览器 Event Timing 的事件名，如 `click`、`keydown`、`pointerdown`、`pointerup`。候选 observer 阈值为 40ms，并观察 first-input；计数使用独立低阈值 observer 与原生 interactionCount，结束 View 冻结并校正跨边界迟到计数。已收到归属当前 View、带有效 interactionId 的条目但尚无候选可发 INP 0，后续候选以更高版本修订；没有交互或 API 不支持时不发。仅覆盖物理文档起点（内部 `relativeStartedAt === 0`）的 View 允许在没有自身有效条目时，凭原生交互计数大于 0 补零；首次手动 View 若回溯到该起点也适用；起点非零的 View 仍需自身有效条目，不能把跨边界完成造成的原生计数增长当作本 View 的交互。降级计数仍为受浏览器能力约束的估算。

每个 interactionId 取最慢条目作为候选，保留最慢 10 个，按交互次数选近似 p98。分段归因合并同 interactionId 或固定参考渲染时刻 ±8ms 内的条目；同批次完成合并后再裁剪分组状态。值限制为最多 60,000ms。

目标名称/selector 优先使用可信输入时按 Action 隐私策略捕获的字符串，最多缓存 100 项、只匹配 10 秒内的输入，不保留 DOM 节点。匹配到禁止采集结果时不回退读取 DOM；无法唯一匹配或安全定位时允许字段缺失。

LCP 四段、INP 三段、TTFB 五段仍在内部计算（用于主值与修订），对应属性不上报，接收端不能直接通过它们做阶段分析。


### k. blank_screen

> _**白屏（Blank Screen）**：非 Web 标准指标。文档就绪、页面可见且活动稳定后，对主要内容区域采样；至少 5 个点有可解释证据、空白比例达到阈值，且在无新活动的二次检测中仍成立时，才确认故障。加载态与证据不足不能作为白屏错误。_

Span 名统一为 `blank_screen.<phase>`，故障原因单独保存在 `blank_screen.reason`。`phase=detected` 的 `span_type` 为 `error`（导出时 Status 默认置为 `ERROR`）；`recovered` 与 `observation` 的 `span_type` 为 `custom`。持续故障只确认一次，恢复后再次空白可以生成新故障 ID；持续复检和上报不续期 Session。

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.blank_screen.reason` *[1]*         | ![Stable](https://img.shields.io/badge/-stable-lightgreen)      | str     | 白屏判定原因           |                    |
| `attributes.blank_screen.empty_sample_count`   | ![Stable](https://img.shields.io/badge/-stable-lightgreen)      | int     | 空白点数量            |                    |
| `attributes.blank_screen.phase`                             | ![Development](https://img.shields.io/badge/-development-blue) | str    | 事件阶段              | detected / recovered / observation                |
| `attributes.blank_screen.state` | ![Development](https://img.shields.io/badge/-development-blue) | str | 观测状态 | 仅 observation：loading / unknown；detected/recovered 不上报 |
| `attributes.blank_screen.trigger`                           | ![Development](https://img.shields.io/badge/-development-blue) | str    | 本次检查来源          | view、document_ready、visible 或活动类型          |
| `attributes.blank_screen.id`                                | ![Development](https://img.shields.io/badge/-development-blue) | str    | 故障 ID               | detected 与对应 recovered 共用                    |
| `attributes.blank_screen.valid_sample_count`                | ![Development](https://img.shields.io/badge/-development-blue) | int    | 有效点数              | 空白点与内容点之和                                |
| `attributes.blank_screen.ignored_sample_count`              | ![Development](https://img.shields.io/badge/-development-blue) | int    | 忽略点数              | 暴露的 loading 点                                 |
| `attributes.blank_screen.unknown_sample_count`              | ![Development](https://img.shields.io/badge/-development-blue) | int    | 无法判断点数          | 未计入有效分母                                    |
| `attributes.blank_screen.first_detected_at` / `detected_at` | ![Development](https://img.shields.io/badge/-development-blue) | number | 首次候选/二次确认时间 | epoch ms                                          |
| `attributes.blank_screen.duration`                         | ![Development](https://img.shields.io/badge/-development-blue) | number | 观测故障时长          | ms；仅 recovered，首次候选至恢复，包含中间后台时间 |

恢复时刻读取 recovered Span 的原生 `startTime`（OTLP `startTimeUnixNano`，换算为 epoch ms）；`blank_screen.duration` 继续由 SDK 按 `max(0, 恢复时刻 - first_detected_at)` 计算，不表示两个采样间每个像素持续空白。存在采样计数时，空白比例由 `empty_sample_count / valid_sample_count` 推导；有效点数为 0 时按 0 计算，但表示没有有效证据，不能据此判断页面健康。`blank_screen.recovered_at`、`blank_screen.empty_ratio`、`blank_screen.strategy_version` 不再上报。

**[1] `attributes.blank_screen.reason`**：

| 值           | 描述                   |
| ----------- | -------------------- |
| `empty_viewport` | 配置的采样根元素存在，有效采样点的空白比例达到白屏阈值。                                                        |
| `missing_root`   | 未找到 `rootSelector` 指定的根元素，SDK 回退到 `body`（不可用时使用 `documentElement`）检测，且回退检测仍达到白屏阈值。 |
| `loading_visible`       | 采样区域大部分仍处于 loading/skeleton。                                                                                  |
| `insufficient_evidence` | 采样证据不足，包含无法判断的 Canvas/iframe 等内容。                                                                      |
| `activity_timeout`      | 请求或相关活动超过 maxWait 仍未稳定。                                                                                    |
| `document_not_ready`    | 文档超过 maxWait 仍处于 loading，不能把未返回正文认定为白屏。                                                            |
| `detection_unavailable` | 采样不可用或 root selector 无法执行。                                                                                    |

后五种 reason 用于 observation，不计入 Error。没有实际采样时不伪造 sample count，也不推导空白比例。算法边界与配置见[白屏检测](../features/blank-screen.md)。

### l. longtask

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.long_task.entry_type` *[1]*         | ![Stable](https://img.shields.io/badge/-stable-lightgreen)      | str    | 长任务类型               | --  |
| `attributes.long_task.blocking_duration` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 主线程阻塞耗时（ms） | 仅 `long-animation-frame`。 |
| `attributes.long_task.first_ui_event_timestamp` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 首个交互事件时间（ms） | 仅 `long-animation-frame`。 |
| `attributes.long_task.render_start` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 渲染阶段开始时间（ms） | 仅 `long-animation-frame`。 |
| `attributes.long_task.style_and_layout_start` | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 样式与布局阶段开始时间（ms） | 仅 `long-animation-frame`。 |

`long_task.id` 已停止生成和上报，`beforeSend` 不再自动收到，最终 Long Task 出口也删除 Hook 写回的旧键。记录身份使用原生 `trace_id + span_id`（OTLP `traceId + spanId`）；脚本和 attribution Event 直接隶属于该 Span，不需要单独的 Long Task ID。

Long Task Span 的原生起止和脚本 Event.time 保留，仍按发生时所属 View 的相对时钟锚点换算。long_task.start_time、脚本 start_time/truncated 仍可内部保留，但不出网；name/script_count/dropped_script_count 和 attribution.index 不再生成。原始脚本总数、主动裁剪数和字符串截断标记无法由当前 events 数量或 OTLP droppedEventsCount 等价恢复。

剩余 first_ui_event_timestamp/render_start/style_and_layout_start/script.execution_start 均维持文档相对毫秒语义，不与 epoch 时间直接混算；相对起点停报后，单条记录不保证具备全部细阶段对齐锚点。LoAF 名称可由 entry_type 理解，旧 Long Tasks 的 name 不再提供额外上下文维度。maxScripts、4096 字符限制、32 KiB 脚本属性预算、重脚本优先和事件时间排序继续生效。

**[1] `attributes.long_task.entry_type`**：

| 值           | 描述                   |
| ----------- | -------------------- |
| `long-animation-frame`   | 通过 Long Animation Frame API 采集，包含主线程阻塞、渲染、样式与布局阶段以及脚本归因信息。 |
| `long-task`              | 通过 Long Tasks API 采集，用于不支持 Long Animation Frame API 的浏览器，只提供长任务基础信息。 |

### m. custom

Error 插件和手动错误共享每分钟预算，超额结算 `custom.error_suppressed`（custom/warning），包含 `custom.suppressed_count` 与 `custom.suppression_reason=rate_limit`；它不属于 Error 数，也不能恢复被抑制错误的内容。CSP、白屏不使用此预算。

`reportCustomEvent()` 产生 `custom.<name>` Span。`reportAction({ name })` 产生名为 `custom` 的 Action Span，业务名称写入 `action.name`。

### n. timing

`attributes.timing.*` 是浏览器 Resource Timing / Navigation Timing 的原始时间点，Resource 与 `initial_load` 的 View 共用该命名空间，不再双写 `attributes.resource.timing.*`。`unload_event_*`、`dom_interactive`、`dom_content_loaded_event_*`、`dom_complete`、`load_event_*`、`activation_start` 仅出现在 `initial_load` 的 View 上。数值时间点相对 `performance.timeOrigin`，单位 ms；`timing.dom_interactive/dom_complete` 仅写有限且大于 0 的值，其他原始时间点保留有效的 0。Resource 另保留来源与完整性字段。

| 字段               | 状态                                                             | 类型      | 描述                                                                             | 备注                                                                          |
| ---------------- | -------------------------------------------------------------- | ------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------- |
| `attributes.timing.start_time` *[1]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 资源开始时间 | 导航起点为 `0`，属于有效值。 |
| `attributes.timing.redirect_start` *[2]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 重定向开始时间 |  |
| `attributes.timing.redirect_end` *[3]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 重定向结束时间 |  |
| `attributes.timing.fetch_start` *[4]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 最终资源获取开始时间 |  |
| `attributes.timing.worker_start` *[5]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | Service Worker 介入时间 |  |
| `attributes.timing.worker_router_evaluation_start` *[6]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | Service Worker 静态路由评估开始时间 |  |
| `attributes.timing.worker_cache_lookup_start` *[7]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | Service Worker 缓存查询开始时间 |  |
| `attributes.timing.domain_lookup_start` *[8]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | DNS 查询开始时间 |  |
| `attributes.timing.domain_lookup_end` *[9]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | DNS 查询结束时间 |  |
| `attributes.timing.connect_start` *[10]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 连接开始时间 |  |
| `attributes.timing.secure_connection_start` *[11]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | TLS 握手开始时间 | 非零值不代表本次一定发生 TLS 握手。 |
| `attributes.timing.connect_end` *[12]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 连接完成时间 |  |
| `attributes.timing.request_start` *[13]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 请求开始时间 |  |
| `attributes.timing.response_start` *[14]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 首个响应开始时间 | 可能指向 1xx 临时响应。 |
| `attributes.timing.final_response_headers_start` *[15]* | ![Development](https://img.shields.io/badge/-development-blue) | number | 最终响应头开始时间 | 瀑布图暂不使用。 |
| `attributes.timing.response_end` *[16]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | 响应结束时间 |  |
| `attributes.timing.unload_event_start` *[17]* | ![Development](https://img.shields.io/badge/-development-blue) | number | 上一页面卸载开始时间 | 瀑布图暂不使用。 |
| `attributes.timing.unload_event_end` *[18]* | ![Development](https://img.shields.io/badge/-development-blue) | number | 上一页面卸载完成时间 | 瀑布图暂不使用。 |
| `attributes.timing.dom_interactive`                       | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | number  | DOM 可交互时间                     | 仅初始 View；有限且大于 0。                                                                          |
| `attributes.timing.dom_content_loaded_event_start` *[19]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | `DOMContentLoaded` 事件开始时间 |  |
| `attributes.timing.dom_content_loaded_event_end` *[20]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | `DOMContentLoaded` 事件结束时间 |  |
| `attributes.timing.dom_complete`                          | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | number  | DOM 完成时间                       | 仅初始 View；有限且大于 0。                                                                          |
| `attributes.timing.load_event_start` *[21]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | `load` 事件开始时间 |  |
| `attributes.timing.load_event_end` *[22]* | ![Stable](https://img.shields.io/badge/-stable-lightgreen) | number | `load` 事件结束时间 |  |
| `attributes.timing.activation_start` *[23]* | ![Development](https://img.shields.io/badge/-development-blue) | number | 预渲染页面激活开始时间 | 瀑布图暂不使用。 |
| `attributes.timing.worker_matched_router_source`          | ![Development](https://img.shields.io/badge/-development-blue) | string  | Service Worker 静态路由匹配来源     | 仅 Resource；可能不同于最终来源。                                                                   |
| `attributes.timing.worker_final_router_source`            | ![Development](https://img.shields.io/badge/-development-blue) | string  | Service Worker 最终来源             | 仅 Resource；兼容浏览器 SourceType 与 RouterSource 命名。                                           |
| `attributes.timing.incomplete`                            | ![Stable](https://img.shields.io/badge/-stable-lightgreen)     | boolean | 请求 Timing 不完整                  | Fetch/XHR 未取得可用匹配条目时为 true；回退耗时不能视作完整下载耗时，也不等同于跨域时序详情不可见。 |

**[1] [`attributes.timing.start_time`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceEntry/startTime)**：资源获取开始时间。

**[2] [`attributes.timing.redirect_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/redirectStart)**：发起首次 HTTP 重定向的资源获取开始时间。

**[3] [`attributes.timing.redirect_end`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/redirectEnd)**：浏览器收到最后一次重定向响应的最后一个字节后的时间。

**[4] [`attributes.timing.fetch_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/fetchStart)**：浏览器开始获取资源前的时间。

**[5] [`attributes.timing.worker_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/workerStart)**：Service Worker 介入本次资源请求的时间。未拦截资源时为 0。

**[6] [`attributes.timing.worker_router_evaluation_start`](https://w3c.github.io/resource-timing/#dom-performanceresourcetiming-workerrouterevaluationstart)**：Service Worker 静态路由规则评估开始时间。

**[7] [`attributes.timing.worker_cache_lookup_start`](https://w3c.github.io/resource-timing/#dom-performanceresourcetiming-workercachelookupstart)**：Service Worker 静态路由开始查询 Cache Storage 的时间。

**[8] [`attributes.timing.domain_lookup_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/domainLookupStart)**：浏览器开始查询资源域名前的时间。

**[9] [`attributes.timing.domain_lookup_end`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/domainLookupEnd)**：浏览器完成资源域名查询后的时间。

**[10] [`attributes.timing.connect_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/connectStart)**：浏览器开始与服务器建立连接以获取资源前的时间。

**[11] [`attributes.timing.secure_connection_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/secureConnectionStart)**：浏览器开始握手以建立安全连接前的时间。

**[12] [`attributes.timing.connect_end`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/connectEnd)**：浏览器完成与服务器建立连接后的时间。

**[13] [`attributes.timing.request_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/requestStart)**：浏览器开始从服务器、缓存或本地资源请求数据前的时间。

**[14] [`attributes.timing.response_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/responseStart)**：浏览器收到响应首字节后的时间，响应可能是临时响应。

**[15] [`attributes.timing.final_response_headers_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/finalResponseHeadersStart)**：浏览器收到最终响应首字节后的时间。

**[16] [`attributes.timing.response_end`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceResourceTiming/responseEnd)**：浏览器收到资源最后一个字节后，或传输连接关闭前的时间，以先发生者为准。

**[17] [`attributes.timing.unload_event_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceNavigationTiming/unloadEventStart)**：上一页面的 unload 事件处理程序开始执行前的时间。

**[18] [`attributes.timing.unload_event_end`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceNavigationTiming/unloadEventEnd)**：上一页面的 unload 事件处理程序执行完成后的时间。

**[19] [`attributes.timing.dom_content_loaded_event_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceNavigationTiming/domContentLoadedEventStart)**：当前文档的 DOMContentLoaded 事件处理程序开始执行前的时间。

**[20] [`attributes.timing.dom_content_loaded_event_end`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceNavigationTiming/domContentLoadedEventEnd)**：当前文档的 DOMContentLoaded 事件处理程序执行完成后的时间。

**[21] [`attributes.timing.load_event_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceNavigationTiming/loadEventStart)**：当前文档的 load 事件处理程序开始执行前的时间。

**[22] [`attributes.timing.load_event_end`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceNavigationTiming/loadEventEnd)**：当前文档的 load 事件处理程序执行完成后的时间。

**[23] [`attributes.timing.activation_start`](https://developer.mozilla.org/en-US/docs/Web/API/PerformanceNavigationTiming/activationStart)**：文档开始预渲染到实际被激活之间的时间长度。

## 0x04 资源加载时序

### a. W3C Resource Timing

字段定义见 [PerformanceResourceTiming](https://www.w3.org/TR/resource-timing/#the-performanceresourcetiming-interface)。下表按生命周期排序。

| 字段 | 含义 | attribute |
| --- | --- | --- |
| `startTime` | 这次取资源开始 | `attributes.timing.start_time` |
| `redirectStart` | 第一次重定向开始 | `attributes.timing.redirect_start` |
| `redirectEnd` | 最后一次重定向的响应收完 | `attributes.timing.redirect_end` |
| `workerStart` | Service Worker 开始处理这次请求；未拦截时为 `0` | `attributes.timing.worker_start` |
| `workerRouterEvaluationStart` | Service Worker 静态路由开始评估 | `attributes.timing.worker_router_evaluation_start` |
| `workerCacheLookupStart` | Service Worker 静态路由开始查 Cache Storage，不代表命中 | `attributes.timing.worker_cache_lookup_start` |
| `fetchStart` | 重定向结束后，开始取最终资源 | `attributes.timing.fetch_start` |
| `domainLookupStart` | DNS 查询开始 | `attributes.timing.domain_lookup_start` |
| `domainLookupEnd` | DNS 查询结束 | `attributes.timing.domain_lookup_end` |
| `connectStart` | 开始建立到服务器的连接 | `attributes.timing.connect_start` |
| `secureConnectionStart` | 可见 TLS 握手开始时间；复用连接时也可能被钳到 `fetchStart`，不能单凭非零值判断本次发生握手 | `attributes.timing.secure_connection_start` |
| `connectEnd` | 连接建立完成，TLS 包含在内 | `attributes.timing.connect_end` |
| `requestStart` | 开始向服务器发请求 | `attributes.timing.request_start` |
| `firstInterimResponseStart` | 中间响应，例如 `103` | — |
| `responseStart` | 首个响应开始；存在 1xx 时指向首个临时响应，否则指向最终响应头 | `attributes.timing.response_start` |
| `finalResponseHeadersStart` | 最终响应头开始；不保证浏览器均支持 | `attributes.timing.final_response_headers_start` |
| `responseEnd` | 最后一字节到达，或连接先关闭 | `attributes.timing.response_end` |
| `duration` | 总耗时，`responseEnd − startTime` | — |
| `name` | 资源 URL | `attributes.url.full` |
| `entryType` | 性能条目类型，固定为 `resource` | — |
| `initiatorType`               | 发起方式，如 `script`、`link`、`img`、`fetch`                                              | `attributes.resource.initiator_type`               |
| `navigationId` | 所属页面导航的 ID | — |
| `nextHopProtocol` | 网络协议，如 `h2`、`h3` | `attributes.resource.protocol` |
| `deliveryType`                | 资源获取方式，结合最终 SW 路由来源归一后上报                                          | `attributes.resource.delivery_type`                |
| `responseStatus` | HTTP 状态码 | `attributes.http.response.status_code` |
| `contentType` | 响应内容类型 | — |
| `contentEncoding` | 响应内容编码，如 `gzip`、`br` | — |
| `transferSize` | 规范化传输大小；本地缓存为 `0`，不是精确网络流量 | `attributes.resource.transfer_size` |
| `encodedBodySize` | 压缩后正文大小 | `attributes.resource.encoded_body_size` |
| `decodedBodySize` | 解码/解压后正文大小 | `attributes.resource.size` |
| `renderBlockingStatus` | 渲染阻塞状态 | `attributes.resource.render_blocking_status` |
| `serverTiming` | 服务端返回的 Server-Timing 指标 | — |
| `workerMatchedRouterSource` | Service Worker 静态路由命中的来源 | `attributes.timing.worker_matched_router_source` |
| `workerFinalRouterSource` | Service Worker 最终使用的来源 | `attributes.timing.worker_final_router_source` |

### b. 阶段划分

下表使用 `attributes.timing` 上报字段计算阶段。绘图时，阶段时间点无效、顺序异常或计算耗时小于等于 `0`，均不画阶段条。

| 阶段 | 计算 | 术语介绍 | 用户感受 | 官方定义 |
| --- | --- | --- | --- | --- |
| 重定向 | `attributes.timing.redirect_end − attributes.timing.redirect_start` | 服务器返回 3xx 和新地址后，浏览器立即请求新地址，可能经过多次跳转，每次都多一次往返。 | 浏览器正在按服务器给出的新地址重新请求。 | W3C：[redirectStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-redirectstart)、[redirectEnd](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-redirectend) |
| 发起前等待 | C 类（`attributes.timing.redirect_end` 非零）：`attributes.timing.fetch_start − attributes.timing.redirect_end`<br />C 类（`attributes.timing.redirect_end` 缺失或为 `0`）：`attributes.timing.fetch_start − attributes.timing.start_time`<br />D｜E 类耗时为 `终点 − 起点`。<br />[a] 有重定向时，起点取 `redirect_end`，否则取 `start_time`。<br />[b] `domain_lookup_start` 有值且满足 `校验下界 ≤ domain_lookup_start ≤ connect_start` 时，终点取 `domain_lookup_start`，否则取 `fetch_start`。<br />[c] 校验下界取 `fetch_start`，该字段缺失时取 `0`。 | 从资源请求开始或重定向结束算起，浏览器在 DNS 查询或复用连接前的准备与等待时间。 | 浏览器正在准备获取资源。 | W3C：[fetchStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-fetchstart) |
| [资源调度] 正在排队 | B 类（`attributes.timing.redirect_end` 非零）：`attributes.timing.worker_start − attributes.timing.redirect_end`<br />B 类（`attributes.timing.redirect_end` 缺失或为 `0`）：`attributes.timing.worker_start − attributes.timing.start_time` | 请求在连接开始前被排入队列，原因可能是有更高优先级的请求，或者同一来源的连接数已满。 | 浏览器正在排队，等待处理这次请求。 | W3C：[workerStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-workerstart)；DevTools：`[资源调度] 正在排队` |
| [ServiceWorker] 启动 | `attributes.timing.fetch_start − attributes.timing.worker_start` | 浏览器启动 Service Worker，以便由它处理这次请求。 | 浏览器正在启动 Service Worker。 | W3C：[workerStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-workerstart)；DevTools：[ServiceWorker] 启动 |
| [ServiceWorker] 向 ServiceWorker 发送的请求 | `attributes.timing.request_start − attributes.timing.fetch_start` | 浏览器把请求发送给 Service Worker 处理。 | 浏览器正在把请求发送给 Service Worker。 | W3C：[requestStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-requeststart)；DevTools：`[ServiceWorker] 向 ServiceWorker 发送的请求` |
| [ServiceWorker] respondWith | 有首字节时间：`attributes.timing.response_start − attributes.timing.request_start`<br />无首字节时间：`attributes.timing.response_end − attributes.timing.request_start`<br />`attributes.timing.request_start = 0` 时，起点改用 `attributes.timing.fetch_start` | Service Worker 拦截请求后自行提供响应，例如读缓存或访问网络。 | Service Worker 正在处理请求，浏览器在等它交回响应。 | W3C：[Service Worker `respondWith`](https://w3c.github.io/ServiceWorker/#fetch-event-respondwith)；DevTools：`[ServiceWorker] respondWith` |
| DNS查询 | `attributes.timing.domain_lookup_end − attributes.timing.domain_lookup_start` | 浏览器通过 DNS 把资源域名解析为 IP 地址。 | 浏览器正在解析请求的 IP 地址。 | W3C：[domainLookupStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-domainlookupstart)、[domainLookupEnd](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-domainlookupend) |
| 连接建立 | 有 TLS建连：`attributes.timing.secure_connection_start − attributes.timing.connect_start`<br />无 TLS建连：`attributes.timing.connect_end − attributes.timing.connect_start` | 浏览器通过 TCP 握手与服务器建立连接。 | 浏览器正在和服务器建立连接。 | W3C：[connectStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-connectstart)、[connectEnd](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-connectend) |
| TLS建连 | `attributes.timing.connect_end − attributes.timing.secure_connection_start` | 浏览器与服务器协商加密方式并验证服务器身份，建立安全连接。 | 浏览器正在和服务器确认身份、协商加密。 | W3C：[secureConnectionStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-secureconnectionstart)；Fetch：[复用连接的时间点钳制](https://fetch.spec.whatwg.org/#clamp-and-coarsen-connection-timing-info) |
| 等待首字节 | D｜E 类：`attributes.timing.response_start − attributes.timing.connect_end`<br />B 类：`attributes.timing.response_start − attributes.timing.request_start`（`attributes.timing.request_start = 0` 时改用 `attributes.timing.fetch_start`）<br />C 类：`attributes.timing.response_start − attributes.timing.fetch_start` | 浏览器发出请求后，等待服务器准备并返回响应第一个字节的时间。 | 浏览器正在发送请求并等待服务器回应。 | W3C：[requestStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-requeststart)、[responseStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-responsestart) |
| 内容传输 | 有首字节时间：`attributes.timing.response_end − attributes.timing.response_start`<br />B｜C 类无首字节时间：`attributes.timing.response_end − attributes.timing.fetch_start` | 浏览器接收响应内容，从第一个字节到最后一个字节。 | 浏览器正在接收响应内容。 | W3C：[responseStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-responsestart)、[responseEnd](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-responseend) |
| 总耗时 | `attributes.timing.response_end − attributes.timing.start_time` | 从请求开始到收到响应最后一个字节的总时长。 | 从这次请求开始，到浏览器收完全部内容为止。 | W3C：[Timing-Allow-Origin](https://www.w3.org/TR/resource-timing/#sec-timing-allow-origin) |

### c. 瀑布图

`timing.incomplete=true` 时只展示回退观测时长并注明数据不完整（未匹配到 Resource Timing 的 Fetch/XHR 没有任何请求时间点），不绘制猜测的网络阶段。其他条目按 A→E 顺序匹配，先检查时序可见性，再区分交付路径；大小字段缺失与 `0` 含义不同，不参与 A 类判断。所有瀑布图在基础图上进一步修改，标为「可选」的阶段按图下表格的显示条件绘制。

| 瀑布图类型 | 说明 | 判断条件 | 备注 |
| --- | --- | --- | --- |
| A. 明细不可见或缺失 | 只能展示已观测到的总耗时 | `attributes.timing.request_start` 为 `0` 或缺失，且 `attributes.timing.response_start` 为 `0` 或缺失 | TAO 限制、网络失败、主动取消或缺少 Timing 都可能出现，不以正文大小推断原因。主动取消的 Fetch/XHR（没有 `attributes.http.response.status_code` 且 `status.code = 0`）可标注“已取消”；跨域成功的请求有状态码。 |
| B. Service Worker 响应 | 主请求由 SW 的 `fetch` 事件交回响应 | 以下条件同时满足：<br />[1] `attributes.timing.worker_start > 0`；<br />[2] `attributes.timing.connect_end = 0` 或 `attributes.timing.connect_end = attributes.timing.fetch_start`；<br />[3] `attributes.timing.worker_matched_router_source` 缺失或等于 `fetch-event`；<br />[4] `attributes.timing.worker_final_router_source` 缺失或不等于 `cache`。 | SW 转发网络时，主请求的时间点反映页面与 SW 的交互。 |
| C. 非网络响应 | 主请求没有可见的 DNS查询、建连和 TLS建连阶段 | `attributes.timing.connect_end = 0` 或等于 `attributes.timing.fetch_start`，且满足任一：<br />[1] `attributes.resource.delivery_type = cache && attributes.resource.transfer_size = 0` 且无上文列出的 SW 参与证据；<br />[2] `attributes.resource.delivery_type = service_worker` | HTTP 缓存复用使用显式交付信息并排除 SW 参与，不能仅凭 transfer 为 `0`、正文非零或 delivery_type 缺失推断。协商缓存仍可经过网络阶段。 |
| D. 连接复用 | DNS查询、建连耗时为 `0` ms | 以下条件同时满足：<br />[1] `attributes.timing.domain_lookup_start = attributes.timing.domain_lookup_end = attributes.timing.connect_start = attributes.timing.connect_end`；<br />[2] `attributes.timing.connect_end ≠ 0` | -- |
| E. 网络请求 | 普通请求、缓存重新验证等 | 以下条件同时满足：<br />[1] 未匹配 A、B、C、D 类；<br />[2] `attributes.timing.connect_start > 0 && attributes.timing.connect_end > 0` | -- |

图例：`=` 阶段条，`-` 浅色条，`·` 分隔线。

#### A. 明细不可见

**基础图**

```text
startTime                            responseEnd
------------------------------------------------  总耗时
```

#### B. Service Worker 响应

**基础图**

```text
startTime                                  responseEnd
======                                                  重定向（可选）
      ====                                              [资源调度] 正在排队
          ====                                          [ServiceWorker] 启动
              =                                         [ServiceWorker] 向 ServiceWorker 发送的请求（可选）
               =================                        [ServiceWorker] respondWith
               =================                        等待首字节（可选）
                                ======================  内容传输
```

| 显示条件 | 阶段 | 说明 |
| --- | --- | --- |
| `startTime ≤ redirectStart < redirectEnd` | 重定向 | ServiceWorker 可以构造重定向请求，也可以拦截被重定向的请求。 |
| `requestStart > fetchStart` | [ServiceWorker] 向 ServiceWorker 发送的请求 | 通常为 `0` |
| `responseStart > 0` | 等待首字节 | 与 [ServiceWorker] respondWith 同起止。 |

> `responseStart = 0` (部分浏览器在 ServiceWorker 场景下，不记录 responseStart)：「内容传输」改用 fetchStart -> responseEnd。

#### C. 非网络响应

**基础图**

```text
startTime                                  responseEnd
======                                                  重定向（可选）
      ========                                          发起前等待
              ============                              等待首字节
                          ============================  内容传输
```

| 显示条件 | 阶段 | 说明 |
| --- | --- | --- |
| `startTime ≤ redirectStart < redirectEnd` | 重定向 | 该请求未缓存时经历过重定向，最终缓存请求包含重定向阶段。 |

#### D. 连接复用

**基础图**

```text
startTime                            responseEnd
======                                            重定向（可选）
      ====                                        发起前等待
········ 连接复用：DNS查询、连接建立、TLS建连 ········
          ====================                    等待首字节
                              ==================  内容传输
```

> 为区分缓存场景，连接复用场景需要展示 DNS查询、建立连接、TLS建连阶段

| 显示条件 | 阶段 | 说明 |
| --- | --- | --- |
| `startTime ≤ redirectStart < redirectEnd` | 重定向 | 该请求经历重定向，最终一跳复用已有连接。 |

#### E. 网络请求

**基础图**

```text
startTime                            responseEnd
======                                            重定向（可选）
      ===                                         发起前等待
         =====                                    DNS查询（可选）
              ====                                连接建立（可选）
                  ====                            TLS建连（可选）
                      ============                等待首字节
                                  ==============  内容传输
```

| 显示条件 | 阶段 | 说明 |
| --- | --- | --- |
| `startTime ≤ redirectStart < redirectEnd` | 重定向 | 最终请求前发生可见重定向时展示。                                                      |
| `domainLookupStart > 0` | DNS查询 | DNS查询使用缓存或复用现有解析结果时。                                                   |
| `connectStart > 0` | 连接建立 | 有 TLS建连 时计算到 `secureConnectionStart`；两者相等时没有独立的连接建立条。                   |
| `secureConnectionStart > 0` | TLS建连 | 只有 `connectEnd − secureConnectionStart` 为正且时间点有效时才绘制；非零时间点本身不代表有握手阶段。 |

## 0x05 页面加载时序

### a. W3C Navigation Timing

字段定义见 [PerformanceNavigationTiming](https://www.w3.org/TR/navigation-timing-2/#sec-PerformanceNavigationTiming)。下表按生命周期排序，与 Resource 相同的字段在此不再赘述。

| 字段 | 含义 | attribute |
| --- | --- | --- |
| `unloadEventStart` | 开始卸载上一页面 | `attributes.timing.unload_event_start` |
| `unloadEventEnd` | 上一页面卸载完成 | `attributes.timing.unload_event_end` |
| `domInteractive`             | HTML 解析完成                                                                                                                                 | `attributes.timing.dom_interactive`                                                      |
| `domContentLoadedEventStart` | 即将派发 DOMContentLoaded | `attributes.timing.dom_content_loaded_event_start` |
| `domContentLoadedEventEnd` | DOMContentLoaded 处理完成 | `attributes.timing.dom_content_loaded_event_end` |
| `domComplete`                | 文档进入 complete 状态                                                                                                                        | `attributes.timing.dom_complete`                                                         |
| `loadEventStart` | 即将派发 load | `attributes.timing.load_event_start` |
| `loadEventEnd` | load 处理完成 | `attributes.timing.load_event_end` |
| `activationStart` | 预渲染文档被激活，见 [Prerendering](https://wicg.github.io/nav-speculation/prerendering.html#dom-performancenavigationtiming-activationstart) | `attributes.timing.activation_start` |
| `type` | 导航类型，如 `navigate`、`reload`、`back_forward` | — |
| `redirectCount` | 同源重定向次数 | — |

**SDK View**

| 字段 | 含义 | attribute |
| --- | --- | --- |
| View 开始时间 | 本次页面访问的起点，即首次加载页面、进入新路由或从浏览器历史缓存恢复页面的时间。 | `attributes.view.started_at` |
| Loading Time | 从开始访问页面，到资源加载、接口请求和页面内容更新完成的耗时。 | `attributes.view.loading_time` |

### b. 阶段划分

以下导航阶段适用于 `attributes.view.loading_type = initial_load`时，按 c 节瀑布图展示即可。

**Navigation Timing 阶段**

| 阶段 | 计算 | 术语介绍 | 用户感受 | 官方定义 |
| --- | --- | --- | --- | --- |
| 重定向 | `attributes.timing.redirect_end − attributes.timing.redirect_start` | 服务器返回 3xx 和新地址后，浏览器立即请求新地址，可能经过多次跳转，每次都多一次往返。 | 浏览器正在按服务器给出的新地址重新请求。 | W3C：[redirectStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-redirectstart)、[redirectEnd](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-redirectend) |
| 发起前等待 | 终点为 `attributes.timing.fetch_start`，起点取 `attributes.timing.redirect_end`，缺失或为 `0` 时取 `attributes.timing.start_time`。 | 浏览器开始获取资源前的准备时间。 | 浏览器正在准备获取资源。 | W3C：[fetchStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-fetchstart) |
| DNS查询 | `attributes.timing.domain_lookup_end − attributes.timing.domain_lookup_start` | 浏览器通过 DNS 把资源域名解析为 IP 地址。 | 浏览器正在解析请求的 IP 地址。 | W3C：[domainLookupStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-domainlookupstart)、[domainLookupEnd](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-domainlookupend) |
| 建立连接 | 有 TLS建连：`attributes.timing.secure_connection_start − attributes.timing.connect_start`<br />无 TLS建连：`attributes.timing.connect_end − attributes.timing.connect_start` | 浏览器通过 TCP 握手与服务器建立连接。 | 浏览器正在和服务器建立连接。 | W3C：[connectStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-connectstart)、[connectEnd](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-connectend) |
| TLS建连 | `attributes.timing.secure_connection_start > 0` 时：`attributes.timing.connect_end − attributes.timing.secure_connection_start`；未发生 TLS建连时为 `0`。 | 浏览器与服务器协商加密方式并验证服务器身份，建立安全连接。 | 浏览器正在和服务器确认身份、协商加密。 | W3C：[secureConnectionStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-secureconnectionstart)；Fetch：[复用连接的时间点钳制](https://fetch.spec.whatwg.org/#clamp-and-coarsen-connection-timing-info) |
| 等待首字节 | `attributes.timing.response_start − attributes.timing.connect_end`（`response_start > connect_end > 0` 时计算） | 浏览器发出请求后，等待服务器准备并返回响应第一个字节的时间。 | 浏览器正在发送请求并等待服务器回应。 | W3C：[requestStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-requeststart)、[responseStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-responsestart) |
| 内容传输 | `attributes.timing.response_end − attributes.timing.response_start`（`response_end > response_start > 0` 时计算） | 浏览器接收响应内容，从第一个字节到最后一个字节。 | 浏览器正在接收响应内容。 | W3C：[responseStart](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-responsestart)、[responseEnd](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-responseend) |
| DOM 解析 | `attributes.timing.dom_interactive − attributes.timing.response_end` | 主文档内容接收完成后，浏览器完成剩余 HTML 解析、DOM 构建及相关同步脚本执行所用的时间。 | 页面结构正在生成，内容开始陆续出现。 | W3C：[responseEnd](https://www.w3.org/TR/resource-timing/#dom-performanceresourcetiming-responseend)、[domInteractive](https://www.w3.org/TR/navigation-timing-2/#dom-performancenavigationtiming-dominteractive) |
| 资源加载 | `attributes.timing.load_event_start − attributes.timing.dom_interactive` | HTML 解析完成后，浏览器等待并执行 defer 脚本和模块脚本，处理 DOMContentLoaded 事件，并等待图片、iframe、async 脚本等子资源加载完成。 | 页面结构已就绪，脚本和其他资源继续加载、执行。 | HTML：[The end](https://html.spec.whatwg.org/multipage/parsing.html#the-end)；W3C：[loadEventStart](https://www.w3.org/TR/navigation-timing-2/#dom-performancenavigationtiming-loadeventstart) |
| 页面趋于稳定 | `max(attributes.timing.load_event_end, attributes.view.loading_time) − attributes.timing.load_event_start` | 浏览器派发 load 事件并执行处理函数，之后接口请求、资源和 DOM 变化继续进行，直到页面活动结束。 | 页面内容加载完成，逐渐稳定下来。 | W3C：[loadEventStart](https://www.w3.org/TR/navigation-timing-2/#dom-performancenavigationtiming-loadeventstart)、[loadEventEnd](https://www.w3.org/TR/navigation-timing-2/#dom-performancenavigationtiming-loadeventend)；DevTools：`L` |

### c. 瀑布图

```text
startTime                                                   loadEventEnd
======                                                                    重定向（可选）
      ===                                                                 发起前等待
         =====                                                            DNS查询
              ====                                                        建立连接
                  ====                                                    TLS建连
                      ============                                        等待首字节
                                  ==========                              内容传输
                                            ==========                    DOM 解析
                                                      ===============     资源加载
                                                                     ===  页面趋于稳定（可选）
```

| 显示条件 | 阶段 | 说明 |
| --- | --- | --- |
| `startTime ≤ redirectStart < redirectEnd` | 重定向 | 最终文档请求前存在可见重定向时展示；`startTime = 0` 为有效值。 |
| `loadEventStart > 0 && loadEventEnd ≥ loadEventStart && attributes.view.loading_time_source = auto && loading_time > 0 && max(loadEventEnd, loading_time) > loadEventStart` | 页面趋于稳定 | load 已处理完成，且自动 Loading Time 有效时绘制；终点取 `loadEventEnd` 与自动 `loading_time` 的较大值。 |

> 内容传输与 DOM 解析实际是同时进行，本图为便于理解将两者首尾衔接展示。
>
> 满足 0x04 的连接复用条件时，按连接复用场景渲染 DNS查询、建立连接和 TLS建连。
