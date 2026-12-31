<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 架构与数据流

本页解释 SDK 从构造、启动、采集到导出的完整路径。它面向需要理解运行机制、排查数据缺失或开发扩展插件的读者；配置字段见[配置参考](./configuration.md)，上报字段见[遥测字段字典](./telemetry-reference.md)。

## 设计边界

SDK 只创建 OpenTelemetry Trace Provider。Session、View、请求、资源、错误、Web Vitals、Action 等浏览器事件都编码为 Span，经唯一的 OTLP/HTTP 通道发送到 `<transport.endpoint>/v1/rum`。

浏览器端负责：

- 从浏览器 API 读取单次事件事实；
- 建立 Session、View、Action 关联；
- 计算必须依赖浏览器状态的 View/Action Loading Time、CLS、INP、挫败信号和白屏结果；
- 完成 Session 采样、URL/属性脱敏、过滤和发送。

浏览器端不负责：

- 创建 Metric 或 Log Provider；
- 计算跨事件 Counter、Histogram、分位数或错误率；
- 生成错误指纹、错误组、地理信息或影响用户数；
- 采集请求或响应 Body；
- 保存 Session Replay 或 Browser Profile。

## 模块职责

| 模块 | 主要职责 |
| --- | --- |
| `core/config.ts` | 输入校验、默认值、Endpoint、Resource 属性与 Hook |
| `core/sdk.ts` | Provider、Exporter、Processor、公开 API 和 SDK 生命周期 |
| `core/runtime-context.ts` | User、Session、View、Action 当前快照与历史归属 |
| `core/plugin.ts`          | 插件契约、顺序启动、同步 drain、顺序 flush、反向 shutdown           |
| `core/processor.ts` | 上下文补齐、自上报过滤、有效性过滤和 `beforeSend` |
| `core/vital-exporter.ts` | 同批 Vital 按完整身份与版本合并 |
| `core/export-projection.ts` | 生成最终上报副本，停报内部保留字段；不修改采集状态 |
| `core/sampling.ts` | Session 级确定性采样 |
| `core/page-activity.ts` | View Loading Time 共用的页面活动稳定判断 |
| `core/action-activity.ts` | 请求、资源、DOM、错误、Long Task 等活动总线 |
| `core/route-observer.ts` | History 与 hash 路由观察 |
| `core/trace-context.ts` | 请求 Trace Context 规划与既有 Trace Header 探测 |
| `core/request-timing.ts`、`core/performance-timing.ts` | Resource Timing 匹配与浏览器原始时间点 |
| `core/url.ts` | URL 补全、匹配规则和路径模板 |
| `plugins/*.ts` | 浏览器 API 监听、事件归一和单项体验语义 |
| `schema/*.ts` | RUM 公共字段和 Span 类型 |

## 构造阶段

`new BkRumWeb(options)` 会同步完成以下工作：

1. `resolveConfig()` 校验 `application.name` 和 `transport.endpoint`。
2. 解析应用、传输、采样、Hook 和默认配置。
3. 创建 OpenTelemetry Resource；默认 Device 开启时会在此同步读取 UA / UA-CH（浏览器名与版本、OS、`mobile` 标记）快照，这一步早于 Consent 插件生命周期。
4. 创建 `OTLPTraceExporter`，目标固定为 `<endpoint>/v1/rum`；在其外侧依次接入 Debug、最终字段投影与 Vital 快照合并。
5. 按 `transport.processor` 创建 `BatchSpanProcessor` 或 `SimpleSpanProcessor`。
6. 在外层包裹 `FilteringSpanProcessor`。
7. 创建带 `RumSessionSampler` 的 `WebTracerProvider`。
8. 创建空的 `RumRuntimeContext`；此时尚无有效 `session.id` 和 `view.id`。

`autoStart` 默认为 `true`，构造函数触发 `start()` 但不等待它完成：插件按顺序异步安装，可见页面上的 Session 插件要先完成跨 Tab 事务（取得 Web Locks 锁），其余插件（包括 Fetch/XHR Patch）随后依次安装，因此构造后同步发出的请求不会被采集。需要控制启动时机或动态注册 Plugin、Instrumentation 时，使用 `autoStart: false` 并显式 `await start()`；只需等待启动完成时直接 `await rum.start()`。

## 启动顺序

获得 Consent 且 `enabled=true` 时，插件严格按以下顺序初始化：

1. `session`：创建或恢复 Session，计算当前 Session 采样决定。
2. `device`：写入设备、视口和网络上下文。
3. `activity`：安装 DOM Mutation 页面活动观察器。
4. `page-view`：建立初始或手动 View。
5. `resource`：观察 Resource Timing；Fetch/XHR Entry 只用于回填请求 Span。
6. `request`：Patch Fetch/XHR，负责请求 Span、Trace Header 和活动计数。
7. `error`。
8. `web-vitals`。
9. `blank-screen`。
10. `action`。
11. 按配置启用 `websocket`、`long-task`、`csp-violation`。
12. 初始化 `extensions.plugins`。
13. 所有插件完成后注册 `extensions.instrumentations`。

这个顺序保证大多数采集插件启动前已经存在 Session 和 View。单个插件初始化失败会被隔离：失败插件不会加入已启动列表；`debug: true` 时输出 warning，其余插件继续启动。

## SDK 生命周期状态

实例内部状态为 `idle → starting → started → stopped`：

- 重复调用 `start()` 不会重复安装插件，启动中返回同一次启动的 Promise。
- `enabled=false` 时 `start()` 进入 `started`，但不启动采集。
- `shutdown()` 幂等；完成后 Provider 已销毁，同一实例不能重新启动。
- `use()` 和 `useInstrumentation()` 只能在 `idle` 状态调用。
- `setTrackingConsent()` 在 `starting` 和 `started` 状态停止或重新启动采集插件。启动、授权切换和 `shutdown()` 串行执行：进行中的变更在当前步骤结束后按最新状态对齐，撤销和关闭会立即停止记录。

`shutdown()` 会按启动顺序的反方向关闭插件，再刷新并关闭 Trace Provider。插件因此必须在 `shutdown()` 中释放自己创建的监听、Observer、Timer、Patch 和未结束 Span。

## 一条事件的处理链路

内置插件生成事件时，公共路径如下：

1. 从 DOM Event、Performance Entry、网络回调或业务调用中取得真实发生时间。
2. 使用当前时间或 `getRuntimeAttributesAt(timestamp)` 查找事件发生时的 Session、View、Action。
3. 写入 `span_type` 及对应领域字段，事件时间直接使用 Span start/end。
4. 通过 `context.startSpan()` 创建 Span，并应用 `privacy.redactAttributes`。
5. OpenTelemetry Provider 在 Span 创建时执行 Session sampler。
6. `FilteringSpanProcessor.onStart()` 只补充 Span 尚未显式提供的运行时属性；指向历史时间的 Span 使用该时间点的上下文。
7. Span 结束后，Processor 检查 Session/View、内部丢弃标记和自上报 URL。
8. 执行 `tracking.beforeSend`；返回 `false` 时丢弃。
9. 进入 Batch 或 Simple Processor。
10. `VitalSnapshotExporter` 先按完整身份与版本合并同批指标，再由 `RumExportProjectionExporter` 裁剪最终上报副本。
11. Debug 与 OTLP 读取同一份最终字段；Exporter 序列化为 OTLP/HTTP JSON，通过 Fetch POST 到 `/v1/rum`。

字段投影位于关联、`beforeSend`、脱敏与 Vital 合并之后。Session 时间、设备 ID、View 前台状态及部分性能归因等内部属性仍可服务计算和 Hook，但不会进入最终协议；不回读原始值恢复 Hook 已删除的内容，也不修改原 Span。

详细 HTTP 行为见[上报协议、批处理与采样](./transport-sampling.md)。

## 运行时上下文

`RumRuntimeContext` 保存后续 Span 自动继承的属性：

- `user.id`
- `session.id`、`session.type`，以及内部使用、最终停报的 `session.start_time`、`session.last_activity_time`
- `view.id`、`view.url`、`view.url_template`、`view.loading_type` 和 `view.name`；`view.name` 优先使用显式名称，否则取 URL 模板
- 逐 Action 区间内的 `action.ids` 数组，仅 Resource/Error/Long Task 自动关联
- Device 插件产生的视口、屏幕、网络和设备 ID；设备 ID 仅保留在内部和 Hook 视图，最终停报
- View 自定义属性

`context.attributes.page` 不是持久运行时快照；内置插件在创建具体 Span 时读取，Instrumentation 则由 Processor 的补齐函数在 onStart 时读取。

上下文不仅保存当前值，还保留最多 100 个 Session、View 生效区间和 100 个已关闭 Action 区间，尚未结束的 Action 另行保留。PerformanceObserver 可能在事件结束后才回调，插件可以按事件真实时间回查历史上下文，避免把旧页面的 Resource、Vital 或 Long Task 归到新 View。Session 轮换后同样按发生时间归属原 Session。

## Span 导出条件

普通 Span 必须同时满足：

- 当前 SDK `enabled=true`；
- Session 命中 `session.sampleRate`；
- Span 带有效 `session.id`；
- Span 带有效 `view.id`；
- 不是 SDK 自身 `/v1/rum` 请求；
- 未被请求级 `beforeSend` 标记丢弃；
- 未被全局 `tracking.beforeSend` 丢弃。

`span_type=session` 的生命周期 Span 是例外：它允许只有采样有效的 `session.id`，因为 Session start 可能早于 View 创建，Session end 可能发生在 View 已清理之后。

## OpenTelemetry 全局对象

SDK 使用 `ZoneContextManager` 和 `W3CTraceContextPropagator`。它们是页面级全局对象，多个 SDK 实例通过引用计数共享，最后一个实例退出时才释放。

这不代表推荐多个实例。Fetch、XHR、WebSocket 和全局事件监听仍可能被多实例重复安装；同一页面应只运行一个 SDK 实例，微前端由主应用统一持有。

## Flush 时机

`flush()` 先同步读取所有插件的待交付队列，再按顺序执行检查点，最后调用 Trace Provider `forceFlush()`。SDK 自动在以下时机尽力刷新：

- `window.pagehide`
- `document.visibilityState` 变为 `hidden`
- Session 过期并结束旧生命周期
- 撤销 Tracking Consent
- `shutdown()`

页面生命周期触发的 flush 是尽力而为，不等于浏览器一定完成网络发送。关键业务流程可以显式 `await bkRumWeb.flush()`。

## SDK 与服务端契约

服务端至少需要：

- 以 `trace_id + span_id`（OTLP `traceId + spanId`）对重复传输去重；
- 以 `session.id`、`view.id`、子事件 `action.ids` 关联事件；
- 按应用、`session.id`、`view.id` 聚合 View，以 Span `startTime` 排序并结合 `view.phase` 识别生命周期；`view.version` 仅内部和 `beforeSend` 可见，最终 Debug/OTLP 不上报，同毫秒同 phase 或墙钟回拨时不保证严格修订先后；
- 容忍网络批处理导致的乱序和迟到；
- 使用 `session.sample_rate` 修正聚合；
- 从原始 Span 派生计数、分布、分位数和错误分组。

字段分层和服务端派生边界见[RUM 数据模型](./data-model.md)。
