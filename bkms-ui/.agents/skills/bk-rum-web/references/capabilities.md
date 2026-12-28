<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 能力矩阵

本页用于快速判断：是否默认启用、监听什么浏览器来源、产出什么 Span、在哪些情况下退化。精确算法和字段继续进入对应专题页。

## 总体边界

SDK 只产生原始 RUM Span：

- 一个 `WebTracerProvider`；
- 一个 OTLP/HTTP JSON 出口 `<endpoint>/v1/rum`；
- 不创建 Metric/Log Provider；
- 不在浏览器聚合计数、分位数、直方图或错误指纹；
- 服务端从原始 Session/View/Action/Resource/Error/Vital Span 派生统计。

普通 Span 必须命中 Session 采样，并关联有效 `session.id` 与 `view.id` 才能导出；Session 生命周期 Span 可以没有 View。

## 全部能力

| 能力 | 配置/API | 默认 | 浏览器来源 | 主要 Span | 详情 |
| --- | --- | --- | --- | --- | --- |
| Session | `session` | 基础能力 | localStorage、Web Locks、活动、visibility、storage | `session.<phase>` | [Session 上下文](./session-context.md) |
| View / Router | `tracking.view` | auto | Navigation Timing、History、hash、BFCache | `<view.name>` | [View 与路由](./views-routing.md) |
| View Loading Time | `tracking.view.loadingTime` | 开 | 请求/资源/DOM/`window.open` 活动 | `<view.name>` update | [View 与路由](./views-routing.md) |
| Fetch/XHR | `tracking.request` | 开 | fetch、XMLHttpRequest、Resource Timing | `<method> <url.template>` CLIENT | [网络](./network.md) |
| Trace Header | `allowedTracingUrls` | 无白名单 | W3C Trace Context | 被观测请求的 `traceparent` + Resource Span Link | [网络](./network.md) |
| 静态资源             | `tracking.resource`                                    | 开       | Resource PerformanceObserver              | `<url.template>` CLIENT                     | [网络](./network.md)                   |
| JS Error | `tracking.error` | 开 | window error | `<exception.type>` | [错误与安全](./errors-security.md) |
| Promise rejection | `tracking.error` | 开 | unhandledrejection | `<exception.type>` | [错误与安全](./errors-security.md) |
| 资源加载错误 | `tracking.error` | 开 | capture error | `ResourceError` | [错误与安全](./errors-security.md) |
| console.error | `tracking.error.captureConsole` | 关 | console 调用 | `<exception.type>` | [错误与安全](./errors-security.md) |
| 手动错误 | `reportError()` | 可调用 | 业务调用 | `<exception.type>` | [错误与安全](./errors-security.md) |
| Web Vitals | `tracking.webVitals` | 开 | PerformanceObserver、Navigation Timing | `<VITAL>` | [性能体验](./performance.md) |
| 自动 Action          | `tracking.action`                                      | 开       | click、Activity 总线                      | `click`                                | [用户操作](./actions.md)               |
| 手动 Action          | `reportAction()`                                       | 可调用   | 业务调用                                  | `custom`（业务名称见 `action.name`）         | [用户操作](./actions.md)               |
| Custom event | `reportCustomEvent()` | 可调用 | 业务调用 | `custom.<name>` | [API](./api.md) |
| Blank Screen         | `tracking.blankScreen`                                 | 开       | DOM 九点采样、页面活动                    | `blank_screen.<phase>`                         | [白屏](./blank-screen.md)              |
| Device | `tracking.device` | 开 | UA/UA-CH、Screen、Network Information | Resource/运行时属性 | [Session 上下文](./session-context.md) |
| Long Task | `tracking.longTask` | 关 | LoAF 或 Long Tasks | `<long_task.entry_type>` | [性能体验](./performance.md) |
| CSP | `tracking.cspViolation` | 关 | securitypolicyviolation | `csp.<effective_directive>` | [错误与安全](./errors-security.md) |
| WebSocket            | `tracking.websocket`                                   | 关       | WebSocket constructor/events              | `websocket.<phase> <url.template>` CLIENT                      | [网络](./network.md)                   |
| RUM Plugin | `extensions.plugins` / `use()` | 无 | 插件决定 | `context.startSpan()` | [扩展](./extensions.md) |
| OTel Instrumentation | `extensions.instrumentations` / `useInstrumentation()` | 无 | instrumentation 决定 | instrumentation Span | [扩展](./extensions.md) |

“默认开”仍要求 `enabled: true`、Consent 为 granted、SDK 已 start、Session 被采样。浏览器缺少所需 API 时对应插件通常静默降级。

## 默认开关配置展开

以下配置与只传 application/transport 的能力开关等价：

```ts
tracking: {
  request: true,
  resource: true,
  error: true,
  webVitals: true,
  action: true,
  blankScreen: true,
  device: true,
  longTask: false,
  websocket: false,
  cspViolation: false,
  view: {
    tracking: 'auto',
    loadingTime: true,
  },
}
```

Session、Activity、Page View 关联基础不提供整体关闭开关。`tracking.view` 可以改 manual，但仍需要 View 才能导出普通 Span。

## 浏览器降级矩阵

| 缺失/限制 | 降级结果 |
| --- | --- |
| `PerformanceObserver` 不支持 resource | Fetch/XHR 基础 Span仍可有；资源时序和静态资源跳过 |
| Long Animation Frame 不支持 | 尝试 Long Tasks API |
| 两种长任务 API 都不支持 | 不产生 Long Task，不阻断页面 |
| Event Timing 等指标 API 不支持 | 对应 FCP/LCP/INP 缺失 |
| 不支持 `layout-shift` | 不上报 CLS |
| 跨域资源无 TAO | 详细 timing/size 可能缺失 |
| Network Information 不支持            | network.\* 运行时字段缺失                         |
| UA-CH 不支持 | 回退 userAgent 解析 |
| localStorage 抛错 | Session/Device 持久化退回内存 |
| Web Locks 不可用 | Session 退回当前页面内存，不跨刷新、新文档和 Tab 共享 |
| `elementsFromPoint` 不支持 | 白屏使用单个 `elementFromPoint` |
| 插件 init 抛错 | 隔离插件；debug 模式警告 |
| 页面快速退出 | flush/keepalive 尽力发送，不保证交付 |

## SDK 明确不提供

- HTTP request/response Body；
- WebSocket message；
- OpenTelemetry Metric/Log；
- 客户端 Counter/Histogram/分位数；
- IP、geo、ASN；
- 自动计算错误 fingerprint 和服务端错误分组（支持手动传入 fingerprint）；
- Session replay；不再生成 `session.has_replay`；
- 自动 user.id hash；
- 自动识别框架路由规则（默认只按形状折叠动态路径段；需要路由模板时接入 `./vue-router`、`./vue-router3`、`./react-router`、`./angular-router` 路由集成或提供 `getUrlTemplate`）；
- 离线持久队列和 exactly-once 交付；
- 服务端 trace 聚合、留存、权限与删除。

## 成本和风险选择

| 入口 | 主要影响 | 建议 |
| --- | --- | --- |
| `session.sampleRate` | 全局 Span 量 | 先测平均 Span/Session，再定比例 |
| `resource` | 页面资源多时事件量大 | 通常保留；用服务端采样/聚合 |
| `longTask` | 卡顿高时大量事件和脚本字段 | 问题驱动、小流量开启 |
| `cspViolation` | 策略异常时事件风暴 | 先评估并脱敏 original policy |
| `websocket` | 全局构造器 patch、长连接 | 只在连接可观测确有需求时开 |
| Action `text`        | DOM 文本隐私               | 按需设置 mask 或 explicit，使用稳定 data name |
| Device persistent ID | 跨 Session 关联 | 需 Consent/存储政策支持 |
| traceparent | CORS 与第三方泄露 | 精确 allowlist |

## 阅读路径

- 想先跑起来：[快速上手](./getting-started.md)
- 准备上线：[生产接入指南](./production.md)
- 查全部配置：[配置参考](./configuration.md)
- 查 Span 和字段：[遥测字段字典](./telemetry-reference.md)
- 理解内部流程：[架构与数据流](./architecture.md)
