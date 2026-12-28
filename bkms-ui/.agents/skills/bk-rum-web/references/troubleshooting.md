<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 调试与排障

排障建议从“有没有创建有效 Session/View”开始，再看 Span 过滤、批处理和网络出口。只盯 `/v1/rum` 请求很容易把采样、Consent 或关联问题误判成 Collector 故障。

## 最小诊断配置

在测试环境临时使用：

```ts
const rum = new BkRumWeb({
  application: { name: 'rum-debug' },
  transport: {
    endpoint: 'https://rum.example.com',
    processor: 'simple',
  },
  session: { sampleRate: 1 },
  debug: true,
  autoStart: false,
});

await rum.start();
```

这个配置的目的：

- 采样率 1 排除“Session 未命中”；
- simple 排除 5 秒批量等待；
- `debug: true` 在 exporter 前打印 Span，也显示插件初始化和部分丢弃警告；
- 显式 `await start()` 让启动错误可以被捕获。

生产问题确认后应恢复 batch，避免逐 Span 请求。

## 分层定位流程

### 1. 确认实例和配置

```ts
console.log(rum.config.application);
console.log(rum.config.transport.endpoint); // 应以 /v1/rum 结尾
```

检查：

- `application.name` 非空；
- `transport.endpoint` 非空且没有把 `/v1/rum` 手工写两次；
- 页面只创建了一个实例；
- 没有 `enabled: false`；
- 当前实例没有已经 `shutdown()`。

### 2. 确认 Consent 与启动

```ts
console.log(rum.config.trackingConsent);
await rum.start();
```

`not-granted` 不会安装采集插件。授权后必须调用：

```ts
await rum.setTrackingConsent('granted');
```

如果使用 `autoStart: true`，构造后立刻调用 `use()` 会抛错；扩展注册请改为 `autoStart: false`。构造后立即同步调用手动事件不会排队，可能因为 View 尚未建立而被过滤。必须保证首个手动事件不丢时，先 `await rum.start()`。

### 3. 确认 Session/View/采样

```ts
console.table(rum.getRuntimeAttributes());
console.log({
  sampled: rum.isSampled(),
  session: rum.isSessionActive(),
  view: rum.isViewActive(),
});
```

普通 Span 导出的必要条件：

- `isSampled() === true`；
- 有 `session.id`；
- 有 `view.id`。

`span_type=session` 是唯一可以没有 `view.id` 的内置 Span。

manual View 模式下，必须在 Session 建立后调用 `startView()`：

```ts
await rum.start();
rum.startView({ name: '首页' });
```

### 4. 确认 Span 到达 exporter

`debug: true` 会打印：

```text
[bk-rum-web][rum] [...ReadableSpan]
```

如果能看到 Span、看不到网络请求，重点检查 exporter、并发、页面退出和浏览器拦截。如果完全看不到 Span，重点检查 capability 开关、浏览器 API 支持、Session/View/采样和 beforeSend。

### 5. 确认网络和 Collector

Network 面板过滤 `v1/rum`，检查：

- URL、POST、请求体和 `Content-Type`；
- OPTIONS 预检；
- `Authorization` 和自定义 header；
- response status；
- Console 中 CORS、Mixed Content、CSP、ad blocker 错误；
- 响应是否真的是 2xx，而非页面网关返回的 30x/HTML。

## 完全没有 `/v1/rum` 请求

常见原因与证据：

| 原因 | 怎么确认 | 处理 |
| --- | --- | --- |
| batch 正在等待 | 调用 `await rum.flush()` | 联调临时 simple；生产保留 batch |
| 未命中采样 | `rum.isSampled() === false` | 测试环境设 `sampleRate: 1` |
| 未授权 | `rum.config.trackingConsent` | 授权后调用 `setTrackingConsent('granted')` |
| 没有 View | `rum.isViewActive() === false` | manual 模式调用 `startView()`；检查 View 插件 |
| SDK 未启动 | 显式 `await rum.start()` | 捕获启动异常 |
| 全部被 Hook 丢弃 | 暂时移除两个 beforeSend | 修正返回条件 |
| 页面没有产生结束 Span | 手动 `reportCustomEvent()` 后 flush | 再定位具体插件 |
| endpoint 被浏览器阻止 | Console/Network | 修复 HTTPS、CSP、CORS、扩展拦截 |

最小探针：

```ts
rum.reportCustomEvent({ name: 'rum_probe' });
await rum.flush();
```

若 `isSampled/session/view` 都为 true，探针仍无 exporter 日志，检查 `tracking.beforeSend` 是否返回 false。

## 有 debug Span，但请求失败

### CORS

典型表现：OPTIONS 失败、`TypeError: Failed to fetch`、响应在 DevTools 中不可读。

Collector 需要允许页面 origin、POST/OPTIONS 和实际 header。使用 token 时必须允许 `authorization`；自定义 header 也要列入 allow headers。

### URL 错误

SDK固定追加 `/v1/rum`。如果配置：

```ts
endpoint: 'https://rum.example.com/v1/rum'
```

最终是：

```text
https://rum.example.com/v1/rum/v1/rum
```

应传上报根地址。

### 401/403

检查：

- token 是否过期、是否误含 `Bearer ` 前缀；SDK 会自行添加；
- `headers.Authorization` 是否覆盖了 token 生成的 header；
- Collector 是否允许浏览器凭证和当前应用/租户；
- 预检是否允许 Authorization。

### 404/405

Collector 没有暴露 SDK 约定的 `/v1/rum` POST，或网关路径重写不一致。不要把它改成 `/v1/traces` 除非网关明确把 `/v1/rum` 转发到对应处理器。

### 413

批量 body 超过网关限制。降低 `maxExportBatchSize`，并确认 Collector body limit。队列大小影响内存与丢弃，不直接限定单个 body 字节数。

### 429/502/503/504

当前 exporter 会在总体 `timeoutMillis` 内重试，支持 `Retry-After`。持续失败时：

- 修复 Collector 容量或限流；
- 适当降低采样率；
- 避免同时开启高成本/高事件量能力；
- 不要仅无限增大客户端 queue 和 timeout。

## 手动事件不上报

手动事件与普通 Span 走同一链路，先按上面的分层定位流程确认启动、Consent、采样、Session/View、exporter 和网络。手动事件另外注意：

- 未采样时 `reportAction()` 和 `reportCustomEvent()` 直接返回，排查时设 `sampleRate: 1`；
- 默认 autoStart 是异步的，启动完成前的手动事件不排队；manual 模式要在 `await rum.start()` 后先调用 `startView()`，否则 Span 因缺少 `view.id` 被过滤；
- `name` 使用非空、低基数枚举。运行时不拒绝空字符串：`reportCustomEvent({ name: '' })` 生成名为 `custom.` 的 Span，`reportAction({ name: '' })` 生成名为 `custom`（回退到 `action.type`）的 Action Span，数据都不可用；
- attributes 只能使用合法 OTel Attribute 类型，`context.attributes.page/custom` 与 `privacy.redactAttributes` 不应抛错；
- 确认 `tracking.beforeSend` 没有按 name 返回 `false`；Custom Event 不经过请求级 `request.beforeSend`。

## Fetch/XHR 没有 Span

1. `tracking.request !== false`；
2. URL 没命中 `excludedUrls`；
3. `request.beforeSend` 没返回 false；
4. 请求是 SDK 启动之后发生；
5. 页面没有第二个实例/第三方库反复覆盖 `fetch` 或 XHR prototype；
6. SDK 自身 `/v1/rum` 请求会被有意排除；
7. Span 有 Session/View 并命中采样。

`resource.{worker,dns,connect,ssl,redirect,first_byte,download}.{start,duration}` 已停报，缺失不代表请求 Span 丢失。阶段图改用 `timing.*`；先检查 `timing.incomplete`，再检查跨域 `Timing-Allow-Origin` 和时间点有效性。成功 Fetch 从响应头可用起最多等待 60 秒取得正文完成后的 Resource Timing；XHR 终止和 Fetch reject 只额外等待最多 200ms 补齐通知。浏览器清理 buffer、匹配失败或等待超限时可能只保留基础属性，详见[请求与 Resource Timing 匹配](./network.md#resource-timing-匹配)。

## `traceparent` 没有注入

这是默认行为。只有 URL 明确命中 `allowedTracingUrls` 才注入，同源也不会自动注入：

```ts
tracking: {
  request: {
    allowedTracingUrls: ['https://api.example.com/'],
  },
}
```

跨域还需要服务端 CORS 允许请求头 `traceparent`。如果预检失败，缩小白名单并修复 API 服务的 CORS；不要把所有第三方 URL 加入白名单。

命中白名单却依然没有注入时，看 Span Link 的 `attributes.injected`。为 `false` 说明业务已经自行设置了 trace Header，SDK 尊重既有链路而不注入，此时 `attributes.format` 告诉你是哪种格式，自动 Link 不再保存原始 Header。注意不能只看 `format`：业务自带合法 `traceparent` 时它同样是 `traceparent`，与 SDK 注入无法区分。

## 后端按 `traceparent` 的 trace-id 查不到 RUM Span

注入的 trace-id 与 RUM Span 自身的 `traceId` **不是同一个值**，两者通过 Span Link 关联。后端应按 `span_type=resource` Span 的 `link.trace_id` 反查，而不是直接用 `traceId` 匹配。

如果 Link 的 `attributes.injected` 为 `false` 且 `attributes.format` 不是 `traceparent`，说明业务用的是 `b3` / `sw8` / Datadog 等格式。后端只解析 W3C `traceparent`，这种情况下后端不会生成 Trace，Link 里的 trace-id 自然查不到。

`sw8` 以及 `b3: 0` 这类只有采样标记的值，SDK 不额外注入，也不生成 Link。缺少 Link 不能直接推断没有业务 Trace Header，应在业务请求侧检查传播格式。

## 请求 Span 太多或 View loading 一直不结束

使用两个不同的排除入口：

```ts
tracking: {
  request: {
    excludedUrls: [/\/rum-noise/],
  },
  view: {
    excludedActivityUrls: [/\/events\/stream/, /\/long-poll/],
  },
}
```

- `request.excludedUrls`：完全不采集、不传播、不计活动；
- `view.excludedActivityUrls`：请求仍可采集，但不延长 View loading time，也不计入 Action 活动。

长轮询、SSE fetch、埋点和永不结束的流式请求通常应配置第二项。

## 静态资源字段不完整

常见原因：

- 浏览器不提供新字段；
- 跨域资源没有 `Timing-Allow-Origin`，大小和详细时序被限制；
- Service Worker/cache 让某些阶段为 0；
- Resource Timing buffer 已满；
- 条目时间顺序异常，SDK 会省略无效阶段而不是上报负值。

先判断 `span_type=resource` 的 Span 是否存在，再判断单个可选字段，不要把“字段缺失”当成“插件未工作”。

## Web Vitals 缺失或值不同

- 指标依赖浏览器支持和页面生命周期，不保证每个 View 都有五项；
- FCP/LCP/TTFB 只属于文档加载（或 BFCache 恢复），SPA 路由切换不会重新产生；
- CLS/INP 按约 30 秒、LCP 按约 10 秒的普通窗口生成检查点；`flush()`、页面转入 hidden/freeze、View 结束和 shutdown 会立即结算已观测值；同一 `vital.id` 取最大 `vital.version`；
- INP 需要真实 interaction；没有交互时缺失；
- 浏览器不支持 `layout-shift` 时没有 CLS；
- SPA 每个 View 的聚合边界由 SDK 维护，与只计算整页一次的工具可能不同；
- attribution 字段比核心 value 更依赖浏览器能力。

不要用刷新后立刻查看网络来断言缺失；先触发交互，再切换可见性或调用 `flush()`。

## Action 名称不符合预期

自动点击的 Span 名为 `click`。查看 `action.target.name` 可得到点击目标，默认 `nameCollection: 'text'` 按以下顺序取值。

1. 从点击元素和祖先读取 `data-bk-action-name`；
2. 没有显式名称时，尝试可访问名称，再读取点击目标的安全 DOM 文本；
3. 无可用名称或文本被节点隐私规则阻止时，使用元素标签名。

如果仍只有 `a`/`button`，检查是否显式设置了 `nameCollection: 'explicit'`，以及自身或祖先是否设置了 `mask`、`aria-hidden` 或可编辑属性。需要稳定业务名称时补 `data-bk-action-name`。

如果没有 Action：确认点击是主按钮、Action 开启、Session/View 有效，并检查页面是否有覆盖层/Shadow DOM 目标。`text` 模式推导名称时最多向上检查 20 层（含目标自身），自动文本遇到 `form`、`body` 即停止。

## Rage/Dead/Error Click 不符合预期

- Rage click：1 秒内对同一目标、相邻距离不超过 100px 的至少 3 次点击，中途滚动或选中文本会打断；报告会等待连击窗口；
- Error click：Action 生命周期内捕获到错误；
- Dead click：点击后没有请求、资源加载、长任务、DOM 变化、`window.open` 或错误，期间也没有输入、滚动或选择；链接、文本输入框等目标被排除；
- Action 最长默认 10 秒，页面活动安静后还需短暂确认。

这些是启发式信号，不是业务失败结论。服务端应保留原始 frustration type，结合 View/资源/错误分析。

## 白屏误报

按顺序检查：

1. `rootSelector` 是否指向实际应用根节点；
2. 页面是否用 Canvas/WebGL/iframe 等九点 DOM 采样难以识别的渲染方式；
3. 骨架屏/加载层是否被错误忽略；
4. 页面布局的主要内容是否避开了九个采样点；
5. `checkDelay` 是否覆盖真实异步渲染时间；
6. `threshold` 是否过低。

```ts
tracking: {
  blankScreen: {
    rootSelector: '#app',
    checkDelay: 2000,
    confirmationDelay: 300,
    threshold: 0.9,
    ignoreSelectors: ['.my-skeleton'],
  },
}
```

根节点不存在时回退检测 `body`，结果仍为空白才上报，原因记为 `missing_root`。同一持续故障只报告一次 `detected`，恢复后再次变白会生成新故障；配置在构造实例时读取，修改后需要重新加载页面验证。

## Long Task 没数据

- 默认关闭，需要 `tracking.longTask: true`；
- 需要 `PerformanceObserver`；
- 优先 `long-animation-frame`，否则回退 `longtask`；
- entry duration 必须达到 threshold；
- 浏览器可能只支持基础 Long Task，没有脚本归因；
- 页面后台、跨域 iframe 与浏览器实现会限制 attribution。

## CSP 没数据

- 默认关闭，需要 `tracking.cspViolation: true`；
- SDK 只能接收页面派发的 `securitypolicyviolation` 事件；
- Collector 自身被 CSP `connect-src` 阻止时，CSP Span 也无法上报；
- Report-Only 和强制策略的浏览器行为要用真实浏览器验证；
- `original_policy` 等字段可能被 `redactAttributes` 删除。

## WebSocket 和白屏如何筛选

WebSocket 名称包含路径模板，例如 `websocket.connect /ws/notifications`；白屏检测名称为 `blank_screen.detected`，具体原因通过 `blank_screen.reason` 筛选。先按 `span_type` 和对应 `phase` 查询，再按路径或原因缩小范围；字段条件见 [Span 名称与字段筛选](./span-protocol.md#span-名称与字段筛选)。

WebSocket 名称只有阶段时，检查 `privacy.redactAttributes` 是否删除或清空了 `url.template`。默认模板与 `tracking.request.getUrlTemplate` 的调用顺序见[WebSocket 生命周期](./network.md#websocket-生命周期)。

## WebSocket 没数据

- 默认关闭，需要 `tracking.websocket: true`；
- 只记录 connect/open/error/close 生命周期，不记录 message；
- SDK 启动前已经创建的连接无法追溯；
- 多实例或其他库重复 patch WebSocket 会造成冲突；
- 连接未关闭时没有 close Span；SDK shutdown 后不再记录该连接的事件；
- `tracking.request.excludedUrls` 对 WebSocket 不生效。

## View 重复、缺失或基数过高

- query-only 变化不会新建自动 View；
- pathname 或非纯锚点 hash 变化会触发；
- Router 同时手动 `startView()` 且使用 auto 会重复；
- 微前端多个实例会重复；
- 默认模板只按形状折叠数字 ID、UUID 和长十六进制段，识别不了 `/orders/abc-slug` 这类非数字动态段，需要用 `getUrlTemplate` 显式提供；
- `setViewName()` 是改名，不创建新 View；
- Session 续期和 BFCache 恢复会创建具有特定 loading type 的 View。

选择 auto 或 manual 一种边界来源，并配置低基数的 `view.url_template`。

## 队列丢数据

Batch queue 默认 2048。高事件量页面同时开启 Resource、Long Task、CSP、WebSocket 等能力时可能塞满。表现通常是 debug/OTel diag 中 dropped warning，而不是业务异常。

处理优先级：

1. 降低 `session.sampleRate`；
2. 关闭不需要的高量能力；
3. 排除噪声 URL/活动；
4. 确认 Collector 性能和网络成功率；
5. 再评估 queue/batch 大小，避免只增加浏览器内存。

## 插件初始化失败

PluginManager 会隔离单个插件异常：失败插件不进入 started 列表，其余插件继续。设置 `debug: true` 查看：

```text
[bk-rum-web] plugin "<name>" init failed
```

自定义插件应在 init 失败前自行清理已经安装的部分监听；因为 init 抛错后 PluginManager 不会为该插件调用 shutdown。

## 提交问题时应附带

- SDK 版本、浏览器版本、框架/路由模式；
- 精简后的构造配置（删除 token 和敏感字段）；
- `isSampled/isSessionActive/isViewActive` 结果；
- `/v1/rum` 请求 URL、status、CORS 信息；
- debug 模式的 Span name 和关键属性，不要粘贴敏感完整 body；
- 是否多实例、微前端、Service Worker、代理或浏览器扩展；
- 最小复现步骤以及预期/实际 Span 名。
