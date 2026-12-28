---
name: bk-rum-web
description: 帮助业务方在前端应用里接入、使用和配置蓝鲸 RUM 浏览器上报 SDK（npm 包 @blueking/rum-web，核心类 BkRumWeb）。只要用户提到蓝鲸 RUM 接入、前端监控上报、页面访问/接口/资源/JS 错误/Web Vitals/白屏/会话采集、BkRumWeb 配置、OTLP 上报、采样、脱敏、自定义插件或手动上报业务事件（reportCustomEvent / reportAction），即使没有点名 SDK 名称，也应使用本 skill。
---

# 蓝鲸 RUM Web SDK 接入助手

`@blueking/rum-web` 是蓝鲸 RUM 的浏览器上报 SDK，基于 OpenTelemetry Web SDK，把页面访问、接口请求、静态资源、JS 错误、Web Vitals、白屏、设备、会话、用户动作等浏览器事件统一转成 RUM Span，通过唯一的 OTLP HTTP Trace 通道上报到 collector。

本 skill 面向**集成使用方**：帮助把 SDK 接入到自己的前端应用，包括安装、配置、按需开关采集能力、框架集成、隐私脱敏、排障和手动上报。不覆盖 SDK 源码本身的开发维护。

## 怎么用本 skill

1. 先读下面的「核心心智模型」，它是理解入口分组、采样和信号关联的前提。
2. 再按「任务路由」跳到对应的 `references/*.md` 拿完整细节和可复制的代码示例。不要凭记忆写配置，`references` 是权威来源。
3. 给出配置时，默认从最小接入起步，再按用户实际诉求逐项打开能力，避免一次性堆满所有插件。

## 任务路由

根据用户诉求，读取对应参考文件（都在本 skill 的 `references/` 下）：

| 用户想做的事                                                                                | 读取                                  |
| ------------------------------------------------------------------------------------------- | ------------------------------------- |
| 第一次接入、安装、最小示例、CDN、第一次数据验证                                             | `references/getting-started.md`       |
| 生产上线、采样容量、Collector/CORS、灰度与验收                                              | `references/production.md`            |
| 评估 SDK 能力边界、默认开关、浏览器 API、信号产出和降级行为                                 | `references/capabilities.md`          |
| 理解源码模块、初始化顺序、运行时上下文、过滤链路和 Hook 时机                                | `references/architecture.md`          |
| 理解 OTLP 层级、Session/View/Action 关联、字段归属和服务端派生                              | `references/data-model.md`            |
| 配置 Session、用户、Device、持久化和跨 Tab                                                  | `references/session-context.md`       |
| 配置自动/手动 View、Router、BFCache 和 View Loading Time                                    | `references/views-routing.md`         |
| 配置 Fetch/XHR、Resource Timing、Trace Header 和 WebSocket                                  | `references/network.md`               |
| 配置自动 Action、手动 Action、命名和 Rage/Dead/Error Click                                  | `references/actions.md`               |
| 配置 Web Vitals、Long Task 及其浏览器降级                                                   | `references/performance.md`           |
| 配置 JS/Promise/资源错误、exception 和 CSP Violation                                        | `references/errors-security.md`       |
| 配置白屏根节点、阈值、忽略元素和处理误报                                                    | `references/blank-screen.md`          |
| 写自定义 BkRumWebPlugin、接入第三方 OpenTelemetry Instrumentation                               | `references/extensions.md`            |
| 查全部配置项、默认值、Endpoint、插件参数和 Hook                                              | `references/configuration.md`         |
| 查公开 API（start/flush/shutdown/setUser/startView/reportAction/reportCustomEvent 等）      | `references/api.md`                   |
| Vue / React / Router / SSR / 微前端集成                                                     | `references/framework-integration.md` |
| URL/属性脱敏、Consent、低基数路由、user.id 和服务端隐私责任                                  | `references/privacy.md`               |
| 查 Transport、OTLP JSON、批量队列、重试、keepalive、Session 采样和 CORS                    | `references/transport-sampling.md`    |
| 查 Span 名称、字段筛选、前后端语义约定和协议映射                                                   | `references/span-protocol.md`         |
| 查当前 SDK 实际发出的 Span、OTLP Envelope、Resource/Span/Event 完整字段字典                 | `references/telemetry-reference.md`   |
| 没有数据、手动事件没上报、白屏误报、接口 Span 太多、字段缺失等排障                          | `references/troubleshooting.md`       |

> `references/` 由 `packages/rum-web/scripts/gen-skill-references.mjs` 从 SDK 的 `wikis/` 自动生成，请勿手改。如内容过期，让维护者重新执行 `pnpm --filter @blueking/rum-web skill:refs`。

## 核心心智模型

### 单一 Trace 信号

SDK 只创建 Trace Provider。页面、请求、资源、错误、Vital、白屏和生命周期事件都编码为 RUM Span；计数、直方图、分位数、错误分组和跨事件聚合由服务端完成。

### 内置采集与扩展

SDK 把能力拆成两类：

- **内置采集**：统一放在 `tracking`，包括 View、请求、资源、错误、Web Vitals、Action 等；其中 Fetch/XHR 由 SDK 自有的单一请求生命周期直接 patch，创建 `<METHOD> <url.template>` CLIENT Span。
- **扩展**：接入方的 RUM 插件放在 `extensions.plugins`，标准 OpenTelemetry instrumentation 放在 `extensions.instrumentations`。它们都使用 SDK 私有 provider，并遵循 Consent 生命周期。

### 会话级确定性采样

`session.sampleRate`（0–1，默认 1）是**会话级确定性采样**，不是单条 Span 级。决定由 `application.name + session.id` 的稳定 hash 得出，同一 Session 的所有 Span 决定一致。插件仍维护必要的浏览器生命周期，但未命中时数据不会导出，`reportAction()`、`reportCustomEvent()` 会被静默丢弃。调试时临时设 `sampleRate: 1` 和 `debug: true`。

### 运行时上下文

SDK 维护公共上下文并自动挂到后续 Span 上：`user.id`（业务方提供，SDK 原样透传、不 hash 不脱敏）、`session.id`（Session 生成/轮换）、`view.*`（View 管理器维护）和 Action 关联（Resource、Error、Long Task 上的 `action.ids`）。运行中可用 `setUser()` 更新用户；手动 View 使用 `startView()` 划界、`setViewName()` 改名。

### 数据归一

使用 `span_type` 检索 SDK 原生 Span 的类别。具体子类由 `resource.type`、`vital.metric`、`error.source` 等领域字段表达；Fetch/XHR 与静态资源统一为 resource，通过 `resource.type` 区分。

## 最小接入速查

npm：

```javascript
import { BkRumWeb } from '@blueking/rum-web';

const bkRumWeb = new BkRumWeb({
  application: { name: 'demo-app', environment: 'production', version: '1.0.0' },
  transport: { endpoint: 'https://your-otlp-collector', token: 'your-report-token' },
  context: { user: { id: window.USER_ID } },
});
```

CDN：

```html
<script src="https://unpkg.com/@blueking/rum-web@0.1.0/dist/bk-rum-web.global.js"></script>
<script>
  new window.BkRumWeb({
    application: { name: 'demo-app', environment: 'production' },
    transport: { endpoint: 'https://your-otlp-collector', token: 'your-report-token' },
  });
</script>
```

`transport.endpoint` 是必填上报根地址，可以包含网关前缀，但不要包含最终 `/v1/rum`；SDK 去除末尾斜杠后自动追加 `/v1/rum`。SDK 不创建 Metric/Log Provider，所有原始 RUM 事件统一走 Trace Span。`token` 作为 `Authorization: Bearer <token>` 默认头。构造后默认 `autoStart: true` 异步启动；如果要确保首个手动事件不丢，应先 `await start()`。

## 默认采集能力清单

只配 `application` + `transport` 即默认开启：

- 基础能力：Session、View；内置采集：`request`、`action`、`resource`、`error`、`webVitals`、`blankScreen`、`device`

View Loading Time 默认开启；默认关闭、按需打开：`longTask`、`cspViolation`、`websocket`。关闭默认能力时显式设为 `false`。各能力参数按「任务路由」读取对应主题 reference。

## 关键易错点

- **单实例**：`fetch`/`xhr`/`action`/`websocket` 会 patch 或监听全局 API，同页面只应初始化一个 SDK 实例，微前端只在主应用初始化一次。
- **`use()` / `useInstrumentation()` 必须在 `start()` 之前**：要注册自定义插件或 instrumentation，请设 `autoStart: false` 再手动 `start()`。
- **采样影响手动上报**：未命中采样时 `reportAction()` / `reportCustomEvent()` 静默丢弃，排查时先确认采样。
- **手动事件不排队**：异步 autoStart 尚未建立 View 时立即调用的手动事件可能被过滤；确定性时序先 `await start()`，manual View 再先调用 `startView()`。
- **隐私要业务显式配置**：SDK 不猜哪些字段敏感，URL、属性需通过 `privacy` / `request.beforeSend` 显式处理；SDK 不采集 HTTP Body；`user.id` 需 hash 的话要在传入前处理。`tracking.beforeSend` 之后会再执行一次 `redactAttributes`，脱敏函数应保持幂等。
- **Consent**：未授权初始化时配置 `privacy.trackingConsent: 'not-granted'`，按用户选择调用 `setTrackingConsent()`（任意时刻可调用，以最后一次为准）；撤销授权会立即停止记录并解除 patch。该配置不会阻止构造阶段读取 Device Resource 快照；要求授权前零读取时必须延迟构造 SDK。
- **单一信号**：只有 `/v1/rum` Trace 通道；计数、直方图、分位数、错误指纹和跨事件聚合由服务端完成。
- **低基数路由**：`tracking.view.getUrlTemplate` 与 `tracking.request.getUrlTemplate` 分别把页面路由和请求路径归类成 `/user/:id`，避免高基数 URL 污染指标维度。默认已按形状折叠数字 ID、UUID 和长十六进制段。
- **手动 View 的时机**：`startView()` 保留最新一次路由意图，允许采集且有有效 Session 后建立 View；手动事件不排队，首个业务事件应在 `await start()` 和 `startView()` 之后上报。
- **Action 命名隐私**：默认 `nameCollection: 'text'`，显式 `data-bk-action-name` 优先，再读取可访问名称和安全 DOM 文本；设置 `explicit` 仅使用显式名称。输入值和可编辑正文不采集，mask/hidden 等节点隐私规则继续生效。
