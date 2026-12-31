<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 配置参考

本文按 `BkRumWebOptions` 的当前 TypeScript 定义列出全部公开配置、默认值和约束。源码只校验真正必填的字段；浏览器兼容、隐私与基数治理仍需要接入方负责。

## 完整结构

```text
new BkRumWeb({
  application: { name, environment?, version? },
  transport: {
    endpoint,
    token?, headers?, processor?, batch?, timeoutMillis?, concurrencyLimit?,
  },
  autoStart?,
  enabled?,
  debug?,
  session: { sampleRate?, storageKey? },
  context: { user?, attributes? },
  privacy: { trackingConsent?, redactUrl?, redactAttributes? },
  tracking: {
    request?, resource?, error?, webVitals?, action?, blankScreen?, device?,
    longTask?, websocket?, cspViolation?, view?, beforeSend?,
  },
  extensions: { plugins?, instrumentations? },
});
```

## 顶层配置

| 配置 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `application` | `BkRumWebApplicationConfig` | 必填 | 应用 Resource 信息 |
| `transport` | `BkRumWebTransportConfig` | 必填 | 唯一 Trace 上报通道 |
| `autoStart` | `boolean` | `true` | 构造后异步调用 `start()` |
| `enabled` | `boolean` | `true` | `false` 时不启动采集；Provider 仍会构造，便于公开 API 形态稳定 |
| `debug` | `boolean` | `false` | 打印待导出 Span，并显示部分插件初始化/丢弃警告 |
| `session` | `BkRumWebSessionConfig` | `{ sampleRate: 1 }` | 会话采样和存储 key |
| `context` | `BkRumWebContextConfig` | 无 | 初始用户及按事件读取的自定义属性 |
| `privacy` | `BkRumWebPrivacyConfig` | 已授权、默认 URL 清洗 | Consent 与脱敏 Hook |
| `tracking` | `BkRumWebTrackingConfig` | 见能力矩阵 | 内置采集开关和参数 |
| `extensions` | `BkRumWebExtensionsConfig` | 空数组 | 自定义 RUM 插件和 OTel instrumentation |

如果要调用 `use()` 或 `useInstrumentation()`，必须设置 `autoStart: false`，先注册再 `await start()`。

`enabled: false` 和初始 `trackingConsent: 'not-granted'` 都不阻止构造阶段创建 Provider/Resource。默认 Device 开启时，稳定 Device Resource 快照也会在构造时读取；它们只阻止后续插件采集和 Span 发送。对“授权前不能读取浏览器设备信息”有严格要求时，应延后整个构造调用。

## application

| 配置 | 类型 | 默认 | 上报位置 |
| --- | --- | --- | --- |
| `name` | `string` | 必填、非空 | Resource `service.name`，也参与 Session 稳定采样 |
| `environment` | `string` | `'production'` | Resource `deployment.environment.name` |
| `version` | `string` | 不发送 | Resource `service.version` |

`name` 应稳定且低基数，不要包含用户、构建时间或路由。`version` 推荐使用可以定位前端构建产物的版本号或 commit 标识。

## transport

| 配置 | 类型 | 默认 | 说明 |
| --- | --- | ---: | --- |
| `endpoint` | `string` | 必填、非空 | 上报根地址；去除末尾 `/` 后追加 `/v1/rum` |
| `token` | `string` | 无 | 生成默认 `Authorization: Bearer <token>` |
| `headers` | `Record<string, string>` | 无 | 自定义头；同名时覆盖 token 生成的头。`Content-Type` 固定为 `application/json`，不能覆盖 |
| `processor` | `'batch' \| 'simple'` | `'batch'` | 批量或逐 Span 导出 |
| `batch` | `BkRumWebBatchConfig` | OTel 默认值 | 仅 batch 模式生效 |
| `timeoutMillis` | `number` | `10000`（OTel exporter 默认） | exporter 请求及重试的总期限，必须大于 0 |
| `concurrencyLimit` | `number` | `30`（OTel exporter 默认） | 同时进行中的导出上限，超出时该批导出失败并丢弃 |

`batch` 子项由 SDK 原样传给 `BatchSpanProcessor`。未配置时沿用锁定的 `@opentelemetry/sdk-trace-base` 默认值：

| 配置 | 默认 | 说明 |
| --- | ---: | --- |
| `maxQueueSize` | `2048` | 队列满后丢弃新的已结束 Span |
| `maxExportBatchSize` | `512` | 单批 Span 上限，不能有效超过 queue size |
| `scheduledDelayMillis` | `5000` | 批量调度等待 |
| `exportTimeoutMillis` | `30000` | processor 等待 export 的上限 |

完整协议与重试语义见[上报协议、批处理与采样](./transport-sampling.md)。

## session

| 配置 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `sampleRate` | `number` | `1` | 0–1 的 Session 级确定性采样率；越界会截断 |
| `storageKey` | `string` | 按应用和 endpoint host 生成 | 跨 Tab 共享 Session 状态的 localStorage key |

15 分钟无活动和 4 小时最大生命周期是当前固定行为，不是公开配置项。localStorage 不可用时退化为页面进程内存，无法跨页面/Tab 共享。详见[Session、用户与设备上下文](./session-context.md)。

## context

```ts
context: {
  user: { id: 'user-001' },
  attributes: {
    page: () => ({ 'biz.module': 'order' }),
    error: () => ({ 'biz.release_channel': 'gray' }),
    custom: () => ({ 'biz.tenant': 'tenant-a' }),
  },
}
```

| 配置 | 调用时机 | 合并到 |
| --- | --- | --- |
| `user.id` | 构造时，之后可用 `setUser()` 更新 | 运行时 `user.id` |
| `attributes.page()` | 插件创建相关 Span、过滤层补属性时 | 页面/请求/事件 Span，具体取决于调用插件 |
| `attributes.error()` | 错误插件创建自动错误 Span 时 | JS、Promise、资源加载错误（不含白屏和 CSP） |
| `attributes.custom()` | `reportCustomEvent()` 时 | Custom Span |

Hook 每次调用都应返回新的普通对象，且不能抛异常。SDK 不 hash、不改写 `user.id`。如果 ID 敏感，接入方必须在传入前完成不可逆处理。

未配置 `attributes.page` 时默认返回空对象。页面地址由 `view.url` 表达，低基数路由由 `view.url_template` 表达；该 Hook 只用于补充业务自定义的页面维度。

属性合并优先级不是全局统一的：各插件会先组合公共字段、Hook 字段和事件字段，`startSpan()` 再用运行时上下文作为底层。精确字段请以对应能力页和[RUM 数据模型](./data-model.md)为准。

## privacy

| 配置 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `trackingConsent` | `'granted' \| 'not-granted'` | `'granted'` | 初始化时是否安装采集插件 |
| `redactUrl` | `(url: string) => string` | 去除认证信息、query、fragment | 所有按规范写入的 URL 在入 Span 前清洗 |
| `redactAttributes` | `(attributes) => attributes` | 原样返回 | 过滤插件和 Resource 属性；导出前对 Span、Event、Link 属性再次过滤（应保持幂等），补全浏览器版本时再次过滤整份 Resource |

`redactUrl` 可能收到空字符串（例如初始 View 的 `view.previous`），自定义实现应先原样返回空值。`redactAttributes` 必须返回合法 OpenTelemetry `Attributes`，删除字段时返回新对象最安全。

Consent 与各 Hook 的覆盖边界见[隐私、Consent 与字段治理](./privacy.md)。

## tracking 默认开关

| 配置 | 默认 | 类型/参数 | 作用 |
| --- | --- | --- | --- |
| `request` | 开 | `boolean \| BkRumWebRequestConfig` | Fetch/XHR、可选 traceparent |
| `resource` | 开 | `boolean` | 静态资源 PerformanceResourceTiming |
| `error`        | 开               | `boolean \| BkRumWebErrorConfig`               | runtime、Promise、资源加载错误及可选 console |
| `webVitals` | 开 | `boolean` | CLS/FCP/INP/LCP/TTFB |
| `action` | 开 | `boolean \| BkRumWebActionPluginOptions` | 点击 Action 与挫败信号 |
| `blankScreen` | 开 | `boolean \| BkRumWebBlankScreenPluginOptions` | 白屏检测 |
| `device` | 开 | `boolean \| BkRumWebDevicePluginOptions` | Resource 与运行时设备属性 |
| `longTask` | 关 | `boolean \| BkRumWebLongTaskPluginOptions` | LoAF/Long Task |
| `websocket` | 关 | `boolean` | WebSocket 连接生命周期 |
| `cspViolation` | 关 | `boolean` | CSP violation |
| `view` | 自动、loading 开 | `BkRumWebViewConfig` | View 边界、命名和 loading time |
| `beforeSend`   | 无               | `(event, context) => boolean \| void`     | 所有结束 Span 的最终业务过滤       |

Session、Activity 和 Page View 上下文是关联模型的基础，不提供统一的 `tracking.session: false` 或 `tracking.activity: false` 开关。

## request

```ts
tracking: {
  request: {
    excludedUrls: [/\/health(?:\?|$)/],
    allowedTracingUrls: [url => new URL(url, location.href).origin === 'https://api.example.com'],
    beforeSend(event, context) {
      if (event.resource.outcome.type === 'response' && event.resource.outcome.statusCode === 404) return false;
      event.attributes['biz.api_group'] = 'order';
    },
  },
}
```

| 配置 | 默认 | 说明 |
| --- | --- | --- |
| `excludedUrls` | 无 | 匹配后不建请求 Span、不注入 trace header，也不计入 View/Action 活动。只作用于 Fetch/XHR，不影响静态资源和 WebSocket |
| `allowedTracingUrls` | 无                      | 字符串按绝对 HTTP(S) origin + 路径段匹配；只有明确匹配的 URL 才注入 W3C `traceparent`，同源也不例外；注入的是独立 trace context，并通过 Span Link 关联回 RUM Span。业务已自行设置 trace Header 时不注入 |
| `beforeSend` | 无 | 只作用于 Fetch/XHR 请求事件；`event.resource.outcome` 区分 response/abort/timeout/network_error，返回 `false` 丢弃请求 Span |
| `getUrlTemplate` | 折叠动态段后的 pathname | 生成低基数 `url.template`，例如 `/api/orders/:id`。Fetch/XHR 传入未脱敏的绝对 URL，静态资源和 WebSocket 传入经 `redactUrl` 处理后的 URL；返回空值或抛错时回退到默认规则 |

URL matcher 支持 string、RegExp 或函数，匹配对象是按浏览器规则（`document.baseURI`）补全后的绝对 URL。

- string：URL 包含该字符串即匹配；
- RegExp：对完整 URL 执行 `test`，SDK 会重置 `lastIndex`；
- function：返回 true 即匹配；
- 单个 matcher 或数组均可。

请求插件不采集请求体、响应体和常规业务 header。详见[网络请求、资源与链路传播](./network.md)。

## view

| 配置 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `source` | `BkRumWebViewSource` | 无 | 可选框架/业务页面来源；自动使用 manual 引擎，与显式 auto 冲突 |
| `tracking` | `'auto' \| 'manual'` | `'auto'` | 自动监听 History/hash，或只接受 `startView()` |
| `routeMode`            | `'auto' \| 'hash' \| 'history' \| 'document'` | `'auto'`                   | 同文档导航身份与默认模板规则；MPA 可明确选择 document           |
| `loadingTime` | `boolean` | `true` | 自动计算初始加载和路由稳定耗时 |
| `getUrlTemplate`       | `(url) => string \| undefined`                | 折叠动态段后的逻辑路由路径 | 生成低基数 `view.url_template`，显式 startView urlTemplate 优先 |
| `excludedActivityUrls` | URL matcher | 无 | 不让长轮询/流式/埋点请求延长 View loading time |

`getUrlTemplate` 返回 `undefined` 或抛错时回退到默认规则：Hash 路由取逻辑路径，History/document 取 pathname，再把数字 ID、UUID、长十六进制段折叠为 `:id`。View 与 request 模板是独立入口。query-only 只更新 URL；history 忽略 fragment，hash 按逻辑路径划界，document 不创建同文档导航 View。auto 识别标准 `#/`、`#!/` 路由，对非标准 hash 保留锚点启发式（跳到页面中已有元素 ID 的锚点不会创建 View）；框架路由可配置 `source` 获取精确的成功导航和模板，详见[框架接入](./framework-integration.md)与[View、路由与页面加载](./views-routing.md)。

## action

| 配置 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `actionNameAttribute` | `string` | `'data-bk-action-name'` | 从目标或祖先读取显式名称 |
| `maxDuration` | `number` | `10000` | Action 最长持续时间，非法或非正数回退默认 |
| `nameCollection`      | `'explicit' \| 'text'` | `'text'`                | 显式名称优先，再从可访问名称/安全 DOM 文本推导；explicit 仅使用显式名称 |

`text` 可能采集用户界面文本，开启前必须做隐私评审。详见[用户操作与挫败信号](./actions.md)。

## blankScreen

| 配置 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `rootSelector` | `string` | `'body'` | 应用根节点；找不到时回退检测 `body`，若结果仍为空白，原因记为 `missing_root` |
| `threshold` | `number` | `0.8` | 九点采样中的空白比例阈值，截断至 0–1 |
| `checkDelay` | `number` | `1000` | 页面活动稳定后的首检延迟 |
| `confirmationDelay` | `number` | `200` | 两次白屏结果的确认间隔 |
| `maxWait`           | `number`   | `10000`                    | 文档/活动最长等待与低频复检间隔（ms），最小 100；超时只报告观测状态 |
| `ignoreSelectors` | `string[]` | 内置 loading/skeleton 列表 | 追加忽略元素，不替换内置列表 |

SPA 应将 `rootSelector` 指向真实挂载节点。详见[白屏检测](./blank-screen.md)。

## device

| 配置 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `persistentId` | `boolean` | `false` | 是否把匿名设备 ID 持久化到 localStorage |
| `storageKey` | `string` | `BK_RUM_DEVICE_ID_<应用 hash>` | 持久设备 ID 的 key |

`persistentId: false` 时，每次 Device 插件初始化都会创建新的设备 ID，只在当前采集周期内稳定；撤销再授予 Consent 会重新初始化插件并换 ID。`tracking.device: false` 时不安装 Device 插件：`device.id`、视口和网络字段，以及 `user_agent.*`、`device.type` Resource 属性都不会生成。详见[Session、用户与设备上下文](./session-context.md)。

## error

| 配置 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `captureConsole` | `boolean` | `false` | 自动采集 `console.error`，保留原调用及 Error 堆栈 |
| `maxPerMinute` | `number` | `100` | 同一 SDK 的自动/手动错误共享预算；须为正的安全整数，否则回退默认 |

预算在归一和 `beforeSend` 之前扣除，超额数量通过 `custom.error_suppressed` 摘要上报。CSP、白屏独立，不使用此预算。`error: false` 关闭自动入口，不关闭 `reportError()`；手动错误此时使用默认预算。详见[错误与安全](./errors-security.md)。

## longTask

| 配置 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `threshold` | `number` | `50` | 最低 duration，非法或负数回退默认 |
| `maxScripts` | `number` | `64` | 每帧最多保留的脚本数，向下取整、上限 128、允许 0；非法或负数回退默认 |

优先使用 Long Animation Frame API，不支持时回退 Long Tasks API；两者的可用字段不同。详见[性能体验与长任务](./performance.md)。

## tracking.beforeSend

```ts
tracking: {
  beforeSend(event) {
    if (event.attributes.span_type === 'resource' && String(event.attributes['url.full'] ?? '').includes('/noise')) {
      return false;
    }
    event.attributes['biz.reviewed'] = true;
  },
}
```

事件结构：

```ts
interface BkRumWebBeforeSendEvent {
  signal: 'span';
  name: string;
  attributes: Record<string, unknown>;
  events?: TimedEvent[];
  links?: Link[];
  status?: SpanStatus;
}

type BkRumWebBeforeSendContext =
  | { type: 'span' }
  | { type: 'error'; error: unknown }
  | { type: 'long_task'; performanceEntry: PerformanceEntry };
```

该 Hook 在 Span 结束、导出过滤阶段执行：

- 返回 `false` 丢弃；返回 `void` 保留；
- 可原地修改或删除 `attributes` 中的字段，以及 `events`、`links`、`status` 导出副本；
- 第二参数提供自动 Error 插件/`reportError` 的原始异常或 Long Task 的原始 Entry，其他入口为 `type: 'span'`；原始对象仅供同步检查，不自动上传；
- Hook 前后均对 Span/Event/Link 属性脱敏，Status message 按 `error.message` 键执行相同策略；`redactAttributes` 应保持幂等；
- 全局 Hook 或最终脱敏抛错时丢弃该条 Span，`debug: true` 时打印 warning，不影响业务请求。

## extensions

| 配置 | 类型 | 默认 | 说明 |
| --- | --- | --- | --- |
| `plugins` | `BkRumWebPlugin[]` | `[]` | 使用 SDK RUM runtime context 的插件 |
| `instrumentations` | `Instrumentation[]` | `[]` | 绑定 SDK 私有 WebTracerProvider 的 OTel instrumentation |

两类扩展都在 SDK 获得 Consent 后启动，并在撤销 Consent/shutdown 时关闭。使用方法见[插件与 OpenTelemetry 扩展](./extensions.md)。

## 可复制的生产模板

```ts
const rum = new BkRumWeb({
  application: {
    name: 'order-center',
    environment: 'production',
    version: '2026.07.21',
  },
  transport: {
    endpoint: 'https://rum.example.com',
    token: 'limited-browser-write-token',
    processor: 'batch',
  },
  session: { sampleRate: 0.2 },
  tracking: {
    view: {
      getUrlTemplate(url) {
        return new URL(url, location.href).pathname.replace(/\/orders\/[^/]+/, '/orders/:id');
      },
      excludedActivityUrls: [/\/events\/stream(?:\?|$)/],
    },
    request: {
      excludedUrls: [/\/health(?:\?|$)/],
      allowedTracingUrls: [url => new URL(url, location.href).origin === 'https://api.example.com'],
    },
    blankScreen: { rootSelector: '#app' },
  },
  privacy: {
    redactAttributes(attributes) {
      const next = { ...attributes };
      delete next['biz.secret'];
      return next;
    },
  },
});
```
