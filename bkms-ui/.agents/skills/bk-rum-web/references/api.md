<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# API 参考

本文只描述 `src/index.ts` 当前公开导出的 API。日常接入优先使用 `BkRumWeb` 的生命周期、上下文和手动上报方法；运行时底层方法主要服务自定义插件。

## 创建实例

```ts
import { BkRumWeb } from '@blueking/rum-web';

const rum = new BkRumWeb({
  application: { name: 'order-center' },
  transport: { endpoint: 'https://rum.example.com' },
});
```

构造函数会同步完成：

1. 校验并解析配置；
2. 创建 Resource、`WebTracerProvider`、Session sampler、过滤处理器和 exporter；
3. 获得 instrumentation name 为 `bk-rum` 的 Tracer；
4. 如果 `autoStart !== false`，触发 `start()` 但不等待它完成。

构造函数不会创建 MeterProvider 或 LoggerProvider。`autoStart` 的异步失败只会在控制台输出 `[bk-rum-web] auto start failed` 警告。需要等待启动完成时调用 `await rum.start()`；需要自己处理启动失败时，设置 `autoStart: false` 并显式启动。

CDN bundle 的默认导出会挂到：

```js
window.BkRumWeb;
```

它只提供这个构造函数，不挂载 ESM 入口里的插件工厂、schema 常量或 TypeScript 类型。

## 生命周期 API

### `start(): Promise<void>`

安装内置/自定义插件、全局 OTel context/propagator，并启用 extensions 中的 instrumentation。

```ts
const rum = new BkRumWeb({
  application: { name: 'order-center' },
  transport: { endpoint: 'https://rum.example.com' },
  autoStart: false,
});

await rum.start();
```

行为：

- 重复调用不会重复安装插件。启动进行中时返回同一次启动的 Promise，启动完成后才 resolve，因此 `autoStart: true` 下也可以用 `await rum.start()` 等待启动完成；
- `enabled: false` 时把实例标记为已启动，但不安装采集；
- Consent 为 `not-granted` 时不安装采集，之后可授权启动；
- 单个插件初始化失败不会阻断其余插件，`debug: true` 时打印警告；
- 整体启动异常会清理已安装内容并恢复到可再次启动的 idle 状态；
- 调用过 `shutdown()` 后再调用会抛错，必须创建新实例。

### `flush(): Promise<void>`

先同步 drain 浏览器队列，再按启动顺序调用插件 `flush()`，最后 `forceFlush()` Trace Provider。单个插件异常不会阻止其余插件清理。

```ts
await rum.flush();
```

适用于测试、关键跳转前尽力发送和联调。它不是服务端持久化确认，也无法突破浏览器退出时的网络限制。

对于 View，`flush()` 提交尚未发送的变化，包括 3 秒窗口内的数据变化、query 更新与页面状态变化；没有变化时不额外生成 View Span。没有固定周期检查点，单纯时间增长不会触发上报；累计时长在下一次实际快照中结算。

### `shutdown(): Promise<void>`

按插件启动顺序的逆序执行 shutdown，关闭 instrumentations，flush Provider，移除页面生命周期监听并销毁 Provider。

```ts
await rum.shutdown();
```

调用后立即停止记录新事件；启动尚未完成时调用，会等当前启动步骤结束后收尾。重复调用安全。关闭后实例不可重启，也不应继续上报。

### `setTrackingConsent(consent): Promise<void>`

```ts
await rum.setTrackingConsent('granted');
await rum.setTrackingConsent('not-granted');
```

参数类型：`'granted' | 'not-granted'`。

- 可以在任意时刻调用，包括启动过程中；多次调用以最后一次为准，返回的 Promise 在采集状态对齐后 resolve；
- 授权：安装插件并开始新/共享 Session；
- 撤销：立即停止记录新事件，随后关闭插件/instrumentation、清理运行时 Session 关联并 flush。启动完成后撤销时，关闭插件产生的收尾事件（View end、CLS/INP、进行中的 Action）仍会记录；
- 实例尚未 `start()`（`autoStart: false`）或已经 `shutdown()` 时只更新授权状态；
- 状态没有变化时不执行任何操作。

Consent 只控制 SDK 采集生命周期，不负责展示弹窗、记录法律依据或删除已被 Collector 接收的数据。

## 用户与 View API

### `setUser(user): void`

```ts
rum.setUser({ id: 'user-001' });
rum.setUser({ id: undefined }); // 清除 user.id
```

`BkRumWebUserContext` 当前只有可选 `id`。更新影响后续创建的 Span，不回写已结束 Span。SDK 对 ID 原样透传，不 hash、不脱敏。

### `startView(options?): void`

```ts
rum.startView({
  name: '订单详情',
  url: location.href,
  attributes: { 'biz.page_kind': 'detail' },
});
```

`BkRumWebStartViewOptions`：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `name` | `string` | View 展示名；缺省时使用 `view.url_template` |
| `url` | `string` | View URL；缺省时使用当前 `location.href` |
| `urlTemplate` | `string`     | Router 匹配的低基数模板，优先于 URL 推断       |
| `attributes` | `Attributes` | 该 View 生命周期内附加到后续 Span 的自定义属性 |

保存最新路由意图，在允许采集且有有效 Session 后建立 View；首次 hidden 或未授权时不导出，也不丢失意图；已 shutdown 的实例忽略该调用。推荐 `tracking.view.tracking: 'manual'` 时使用。View 自定义属性不能覆盖 `RUM_ATTRIBUTES` 中的字段；在新 View 开始时旧 View 属性会被清除。

```ts
const rum = new BkRumWeb({
  application: { name: 'manual-view-app' },
  transport: { endpoint: 'https://rum.example.com' },
  autoStart: false,
  tracking: { view: { tracking: 'manual' } },
});

await rum.start();
rum.startView({ name: '订单详情' });
```

### `setViewName(name): void`

立即更新当前 View 名称，变化按 3 秒窗口合并为 View update 生命周期 Span：

```ts
rum.setViewName('订单详情');
```

没有采样 Session 时调用被忽略。`autoStart: true` 刚构造完时调用会应用到初始自动 View；其他没有 View 的时刻（例如手动模式首个 `startView()` 之前）调用会被丢弃，`setViewLoadingTime()` 相同。`view.name` 默认取 `view.url_template`；`startView({ name })` 或 `setViewName()` 提供的名称优先。

### `setViewLoadingTime(): void`

以调用时刻减 View 开始时刻作为手动 `view.loading_time`，变化按 3 秒窗口合并为 View update：

```ts
requestAnimationFrame(() => rum.setViewLoadingTime());
```

适用于业务明确知道页面“可用”时刻的场景。它不接受数值参数，时间点就是调用当下；没有采样 Session 时被忽略。

### View 上下文与业务时间点

```ts
rum.setViewContext({ 'biz.page_kind': 'detail' });
rum.setViewContextProperty('biz.order_id', '42');
rum.setViewContextProperty('biz.order_id', undefined);
const context = rum.getViewContext();
rum.addTiming('content.ready');
rum.addTiming('data.ready', 240);
```

`setViewContext` 替换当前 View 的业务属性，`setViewContextProperty` 更新或删除一个字段；均经过脱敏与字段保护，从调用时刻影响后续事件，变化按 3 秒窗口合并为 View update。相同值不触发更新，数组按内容比较。`getViewContext` 返回副本。没有有效 View 时修改命令不产生遥测。

`addTiming(name, elapsed?)` 上报 `view.custom_timings.<name>`，单位是相对 View 起点的 ms；省略 elapsed 使用调用时刻，显式数值不是 epoch。无效/负数/未来值忽略，同名覆盖，最多 100 个名称。

`tracking.view.source` 接收 `BkRumWebViewSource`，SDK 管理首次同步、去重、恢复和卸载。`createViewSource()` 从主入口导出，返回带 `update(BkRumWebViewSnapshot)` 的来源。`key` 是实际页面身份，仅用于去重，其他字段与 `startView` 相同。

框架子入口：`/vue-router` 导出 `vueRouterSource`；`/vue-router3` 导出 `vueRouter3Source`；`/react-router` 导出 `reactRouterSource`、`ReactRouterView`；`/angular-router` 导出 `angularRouterSource`。完整示例与已验证版本见[框架接入](./framework-integration.md)。

`trackVueRouterViews(rum, router)` 保留旧版 Vue 手动接入，必须配置 manual，返回幂等卸载函数；与 source 同时使用会报错。详见 [Vue Router 接入](./views-routing.md#vue-router-标准接入)。

## 手动事件 API

两个手动 API 都不维护启动前队列。默认构造函数触发的 autoStart 是异步的；构造后立即同步调用可能发生在 View 插件建立上下文之前。需要可靠接收首个业务事件时，先 `await rum.start()`；manual View 再调用 `startView()`，最后才调用手动事件 API。

### `reportAction(payload): void`

```ts
rum.reportAction({
  name: '立即购买',
  attributes: {
    'biz.product_type': 'subscription',
  },
});
```

参数：

```ts
interface BkRumWebActionEventPayload {
  name: string;
  attributes?: Attributes;
}
```

立即创建并结束名为 `custom` 的 Span，将传入的名称写入 `action.name`，生成新的 `action.id`，设置 `action.type=custom` 和 `span_type=action`，并合并 `context.attributes.page()`（不含 `custom` Hook）。事件标识和时间直接使用 OTLP Span ID 与开始时间。它不是一个持续的自动 Action 窗口，不会等待或关联调用之后的请求。

未命中 Session 采样时静默丢弃。

### `reportError(error, context?): void`

```ts
rum.reportError(error, {
  attributes: { 'biz.scene': 'checkout' },
  componentStack: info.componentStack, // 可选，例如 React Error Boundary 提供的组件栈
  fingerprint: 'checkout.submit_failed', // 可选，业务提供的稳定分组键
});
```

`error` 接受 `unknown`，包括跨 realm Error、字符串和 Promise rejection 值。第二参数类型为 `BkRumWebErrorContext`，包含可选 `attributes?: Attributes`、`componentStack?: string`、`fingerprint?: string`。归一结果生成 `span_type=error`、`error.source=custom`、ERROR Status，以及一个主 `exception` 和可用的 `exception.cause` Event。消息保留在 Status message 与主 Event 的 `exception.message`，不再生成 Span 的 `error.message/error.handled`。组件栈、分组键、截断标记分别位于主 Event 的 `error.component_stack/error.fingerprint/error.truncated`，进入 `beforeSend` 前已迁移；Hook 删除后不会回填。

该 API 合并页面/错误公共属性，受 Consent、有效 Session/View、Session 采样及全局 `beforeSend` 约束；与自动 Error 插件共享 `tracking.error.maxPerMinute` 预算。`tracking.error=false` 仅关闭自动错误监听。API 不抛出采集异常，超额错误只进入抑制摘要；不提供离线排队。详见[错误与安全](./errors-security.md)。

### `reportCustomEvent(payload): void`

```ts
rum.reportCustomEvent({
  name: 'order.checkout',
  attributes: { 'biz.payment_method': 'card' },
});

rum.reportCustomEvent({
  name: 'order.checkout_failed',
  error: new Error('payment rejected'),
});
```

参数：

```ts
interface BkRumWebCustomEventPayload {
  name: string;
  attributes?: Attributes;
  error?: Error;
}
```

产出 Span 名为 `custom.<name>`，同时写 `span_type=custom`。传入 `error` 时记录 exception Event，并将 Span Status 设为 ERROR。

该 API 保留业务事件语义；需要纳入错误统计及统一错误归一时使用 `reportError()`。

`name` 会进入 Span name，必须使用非空的有限枚举，不要拼订单号、URL、用户输入等高基数内容。运行时没有非空校验：空字符串会生成 `custom.` Span，不会仅因 name 为空抛错或自动丢弃，但这类数据没有可用语义。未采样时静默丢弃；`debug: true` 会额外打印 dropped warning。

## 扩展注册 API

### `use(plugin): BkRumWeb`

链式注册 `BkRumWebPlugin`：

```ts
const rum = new BkRumWeb({
  application: { name: 'demo' },
  transport: { endpoint: 'https://rum.example.com' },
  autoStart: false,
});

rum.use(myPlugin).use(otherPlugin);
await rum.start();
```

只能在第一次 `start()` 前调用；否则抛错。也可以通过 `extensions.plugins` 在构造配置中注册。

### `useInstrumentation(instrumentation): BkRumWeb`

把标准 OTel instrumentation 绑定到 SDK 私有 WebTracerProvider：

```ts
rum.useInstrumentation(instrumentation);
```

同样只能在第一次 `start()` 前调用。如果 `enabled: false`，该方法不会加入配置。Instrumentation 创建的 Span 仍必须具有有效的 Session/View/采样运行时上下文，才会通过 SDK 的过滤处理器。

## 自定义插件运行时 API

以下方法在实例上公开，但主要面向 `BkRumWebPlugin.init(context)`：

| API | 作用 |
| --- | --- |
| `startSpan(name, attributes?, options?)` | 按 Session 采样和历史时间上下文创建 Span |
| `getRuntimeAttributes()` | 复制当前 Session/View/User/Device/Action 属性 |
| `getRuntimeAttributesAt(timestamp)` | 按 epoch ms 回查该时刻的关联上下文 |
| `setRuntimeAttributes(attributes, changedAt?)` | 修改后续公共运行时属性 |
| `applyRedact(attributes)` | 调用配置的 `redactAttributes` |
| `isSampled()` | 当前 Session 是否命中采样；撤销授权或调用 `shutdown()` 后返回 `false` |
| `isSessionActive()` / `isViewActive()` | 是否存在有效关联 ID |
| `onSessionLifecycle(listener)` | 监听 renewed/expired，返回取消函数 |
| `notifySessionLifecycle(event)` | 发布 Session 生命周期事件，一般仅 Session 扩展使用 |
| `tracer` | SDK 私有 OTel Tracer |
| `config` | 已解析的 `ResolvedBkRumWebConfig` |

`BkRumWeb` 类实现上还公开了 `registerInstrumentations()`，但 `BkRumWebInstance` 接口有意不把它作为普通实例契约；自定义扩展应通过 Plugin Context 的同名方法调用，常规接入应使用启动前的 `useInstrumentation()`。

### `startSpan()`

```ts
const span = context.startSpan(
  'custom.operation',
  { 'biz.operation': 'calculate' },
  {
    startTime: occurredAt,
    contextTime: occurredAt,
    kind: SpanKind.INTERNAL,
  },
);

span.end(endedAt);
```

`BkRumWebStartSpanOptions`：

| 字段 | 说明 |
| --- | --- |
| `startTime` | OTel `TimeInput`；浏览器场景常用 epoch milliseconds |
| `contextTime` | 用哪个 epoch ms 回查 Session/View/Action；缺省时复用数字型 `startTime` |
| `contextAttributes` | 完整运行时属性快照。提供时替代自动上下文读取，缺失字段不会由 Processor 补回；仍执行脱敏与 Session 采样。用于已冻结归属的迟到指标。 |
| `kind` | SpanKind，默认 `INTERNAL` |
| `rumSpanType` | 传入时按 `span_type` 规则用脱敏后的属性生成 Span 名；不传则保留 `name` |
| `links` | `Link[]`，关联其他 Trace。OpenTelemetry 只允许在创建时传入，Span 结束前无法追加；内置请求插件用它把后端 Trace 关联回 Resource Span |

运行时属性先合并，显式 `attributes` 后合并，因此显式同名字段优先；整体再经过 `redactAttributes`。当前未采样，或 `contextTime` 时刻没有已采样的 Session 时，返回 OTel non-recording Span，调用方仍可安全 `end()`。指向历史时间时，当时缺失的关联字段不会用当前值补齐。

插件 Context 还提供 `collectionStart` 和 `getViewHistory()`：前者标识本次采集区间及物理文档首次采集资格；后者返回最多 100 个 View 的最后上下文、相对起止时间与原生交互计数边界的隔离副本。这些是内部关联数据，不会作为 `relativeStartedAt` 等字段上报。

延迟到达的 PerformanceEntry 应同时设置真实 `startTime` 和 `contextTime`，避免把旧事件错误关联到新的 View。

### `setRuntimeAttributes()` 的边界

它是扩展底层能力，不是常规业务标签 API。传入 `session.id` 会触发采样决定重算；错误修改 `view.*` 会破坏关联历史。`action.id`/`action.ids` 不接受全局改写，由 SDK 按独立 Action 区间维护。普通业务字段更适合通过 context Hook、View attributes 或事件 payload 添加。

## 配置解析函数

```ts
import { resolveConfig } from '@blueking/rum-web';
```

`resolveConfig(options)` 校验必填项、补默认值、构造最终 `/v1/rum` URL、合并鉴权头，并生成 Resource attributes。它主要用于测试和高级集成，不会启动 SDK。

## 根入口的运行时导出

以下值可以从 `@blueking/rum-web` 在运行时 import：

| 导出 | 用途 |
| --- | --- |
| `BkRumWeb` | SDK 主类 |
| `resolveConfig` | 解析并校验 `BkRumWebOptions`，不启动 SDK |
| `createPlugin` | 保留传入 Plugin 对象及其类型推断 |
| `FilteringSpanProcessor` | SDK 的 RUM 上下文与导出过滤 Processor |
| `RumRuntimeContext` | User/Session/View/Action 运行时快照和历史关联实现 |
| `createActionPlugin` | 内置自动 Action 插件工厂 |
| `createBlankScreenPlugin` | 内置白屏插件工厂 |
| `createCommonInstrumentationsPlugin` | 内置 Fetch/XHR 请求插件工厂 |
| `createCspViolationPlugin` | 内置 CSP 插件工厂 |
| `createDevicePlugin` | 内置 Device 运行时插件工厂 |
| `createErrorPlugin` | 内置 Error 插件工厂 |
| `createLongTaskPlugin` | 内置 Long Task 插件工厂 |
| `createResourcePlugin` | 内置 Resource Timing 插件工厂 |
| `createSessionPlugin` | 内置 Session 插件工厂 |
| `createWebVitalsPlugin` | 内置 Web Vitals 插件工厂 |
| `createWebSocketPlugin` | 内置 WebSocket 插件工厂 |
| `EXCLUDED_ACTIVITY_MUTATIONS_ATTRIBUTE` | 值为 `data-bk-excluded-activity-mutations`，标记不延长页面活动的 DOM 子树 |
| `RUM_ATTRIBUTES` | SDK 公共字段 key 常量表 |
| `RUM_SPAN_TYPE` | RUM Span 大类常量表 |
| `buildRumSpanAttributes` | 根据 spanType 生成 `span_type` 属性 |

内置插件工厂适合 SDK 定制或组合插件。普通接入使用 `tracking` 开关即可；不要把同一个内置工厂再放进 `extensions.plugins`，否则可能重复监听和上报。

## 根入口的 TypeScript 类型导出

配置：

- `BkRumWebOptions`
- `BkRumWebApplicationConfig`
- `BkRumWebTransportConfig`、`BkRumWebBatchConfig`
- `BkRumWebTrackingConfig`、`BkRumWebViewConfig`、`BkRumWebRequestConfig`
- `BkRumWebPrivacyConfig`、`BkRumWebTrackingConsent`
- `BkRumWebContextConfig`、`BkRumWebAttributesConfig`
- `BkRumWebExtensionsConfig`
- `BkRumWebUrlMatcher`、`BkRumWebAttributeValue`
- `BkRumWebBeforeSendEvent`、`BkRumWebRequestEvent`、`BkRumWebRequestContext`、`BkRumWebRequestOutcome`
- `BkRumWebActionEventPayload`、`BkRumWebCustomEventPayload`
- `ResolvedApplicationConfig`、`ResolvedBkRumWebConfig`、`ResolvedConfigHooks`、`ResolvedTransportConfig`、`ResolvedViewConfig`

实例与运行时：

- `BkRumWebInstance`
- `BkRumWebUserContext`
- `BkRumWebStartViewOptions`、`BkRumWebViewContext`
- `BkRumWebSessionLifecycleEvent`
- `BkRumWebPlugin`、`BkRumWebRuntimeContext`
- `PluginManager`：当前是 type-only 导出，不能从根入口 `new PluginManager()`

插件参数：

- `BkRumWebActionPluginOptions`
- `BkRumWebBlankScreenPluginOptions`
- `BkRumWebDevicePluginOptions`
- `BkRumWebLongTaskPluginOptions`
- `BkRumWebSessionConfig`

模型：

- `RumAttributeKey`
- `RumSpanClassification`
- `RumSpanType`

`BkRumWebStartSpanOptions` 当前用于方法签名，但没有从 package 根入口单独导出；调用方通常由 `context.startSpan()` 的参数类型自动推导。
