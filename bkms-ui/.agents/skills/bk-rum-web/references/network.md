<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 请求、资源与 WebSocket

网络能力覆盖 Fetch、XMLHttpRequest、静态资源和 WebSocket。Fetch/XHR 由 SDK 自有单层 Patch 负责 Span、Trace Header、Resource Timing 和页面活动；静态资源由 PerformanceObserver 采集；WebSocket 只记录连接生命周期。

## 默认状态

| 能力      | 配置                 | 默认 |
| --------- | -------------------- | ---- |
| Fetch/XHR | `tracking.request`   | 开启 |
| 静态资源  | `tracking.resource`  | 开启 |
| WebSocket | `tracking.websocket` | 关闭 |

SDK 不采集任何请求 Body、响应 Body、WebSocket 消息内容、消息数量或消息字节数。

## Fetch/XHR Patch

`tracking.request=false` 时完全不 Patch Fetch/XHR。开启时，同一层实现负责：

1. 按浏览器解析相对地址的规则（`document.baseURI`，含 `<base href>`）把 URL 转成绝对 URL。
2. 排除 SDK 自身上报和 `excludedUrls`。
3. 按白名单探测既有 Trace Header，规划本次请求的 trace context。
4. 创建 `span_type=resource` 的 CLIENT Span，并把关联后端 Trace 的 Span Link 一并写入。
5. 需要时注入 `traceparent`。
6. 把请求开始/结束通知给 View/Action 页面活动。
7. 将响应或终止原因传给请求钩子，并为 Span 补充状态、异常和 Resource Timing。
8. 执行请求级 `beforeSend`。
9. 结束 Span，并进入全局过滤链路。

Patch 在插件 shutdown 时仅在全局方法仍是 SDK 安装版本的情况下恢复，避免覆盖 SDK 之后由业务安装的其他 Patch。

请求开始阶段的采集 Hook 异常会丢弃本条遥测，原生请求仍执行一次。SDK 不重试业务请求。XHR 每次 `send` 独立保存响应元数据，业务在完成回调中复用实例不会改写上一请求的结果。

## 请求 Span

Fetch 和 XHR 都生成名称为 `<http.request.method> <url.template>` 的 Resource Span：

| 字段                        | Fetch                                          | XHR                         |
| --------------------------- | ---------------------------------------------- | --------------------------- |
| `resource.type`             | `fetch`                                        | `xhr`                       |
| `http.request.method`       | `init.method`、Request method 或 `GET`，转大写 | `open()` method，转大写     |
| `url.full`                  | 绝对 URL，经脱敏                               | 同左                        |
| `url.template`              | 低基数路由模板，只含 path                      | 同左                        |
| `http.response.status_code` | 获得真实 Response status 时                    | `load` 且 `xhr.status>0` 时 |
| Span Kind                   | CLIENT                                         | CLIENT                      |

`url.template` 是给后端按路径聚合用的低基数维度（semconv `url.template`）。Fetch/XHR 和静态资源 Span 都取 pathname，并把数字 ID、UUID、长十六进制段折叠为 `:id`。例如，`/api/orders/1001` 与 `/api/orders/1002` 都归到 `/api/orders/:id`。

需要精确模板时用 `tracking.request.getUrlTemplate` 覆盖。Fetch/XHR 会传入未脱敏 URL，便于按 query 判断路由；静态资源先通过 `redactUrl` 脱敏，再把结果传给该 Hook。返回空值或抛错都回退到默认规则。两点已知代价：纯数字段无法与语义段区分，`/reports/2024/summary` 会变成 `/reports/:id/summary`；模板按 semconv 定义不含 host，跨域同路径会聚到一起。Fetch/XHR 仍可配合 `server.address` 区分；静态资源不再上报 server 字段，需要从保留的脱敏 `url.full` 提取来源。

这套折叠规则与 View 的 `view.url_template` 共用，但入口独立：页面路由和 API 路径的模板规则通常不同，所以 `tracking.view.getUrlTemplate` 与 `tracking.request.getUrlTemplate` 互不影响。

Span 时间统一由请求自身捕获的 epoch/相对时钟锚点换算，不与固定 `timeOrigin` 混算。匹配到 Resource Timing 时，Span 区间与静态资源同一口径：开始于条目 `startTime`（与 `timing.start_time` 对应），结束于开始加条目耗时；业务调用到浏览器真正开始取资源之间的排队不计入 Span。Session/View/Action 归属仍按业务调用时刻固化，不随导出起点改写。没有匹配时 Span 从业务调用时刻开始，结束于已知的 Fetch resolve/reject 或 XHR 终止时刻；shutdown 时，已配置请求级 `beforeSend` 且缺少终态上下文的请求直接丢弃。其余仍在飞行的请求使用停止时刻。回退写入 `timing.incomplete=true`；Fetch resolve 只代表响应头可用，这种回退耗时不能作为完整下载耗时。`http.response.status_code` 不上报 XHR 的本地占位值 `0`。

## 请求钩子与 Span Status

`tracking.request.beforeSend` 可以读取请求结果。上报的 Span 使用 HTTP 状态码和 OTel Status 表达请求状态。

| 条件 | 钩子中的 `event.resource.outcome.type` | OTel Status |
| --- | --- | --- |
| HTTP 状态码 ≥ 400（含 408、504） | `response` | ERROR |
| 其他 HTTP 响应（含 Fetch opaque 响应） | `response` | UNSET |
| Fetch 主动取消 / XHR `abort` | `abort` | UNSET |
| Fetch TimeoutError / XHR `timeout` | `timeout` | ERROR |
| Fetch 其他 reject、XHR `error` 或 XHR `load` 且状态码为 0 | `network_error` | ERROR |

HTTP 失败用 `http.response.status_code` 细分。SDK 不根据业务响应 JSON 中的 code 判断成功或失败；需要业务口径时使用 `request.beforeSend` 增加属性，或上报自定义事件。静态资源和 Fetch opaque 响应拿不到有效 HTTP 状态时不写 `http.response.status_code`，不因 `responseStatus=0` 推断成功或失败。SDK 不读取响应正文，响应头之后的断流、JSON 解析失败等需要业务侧补充诊断。

主动取消（Fetch `AbortError`、XHR `abort`）不是错误：Status 保持 `UNSET`，不记录 exception，也没有 `http.response.status_code`。数据里没有单独的“取消”字段，消费端按这条规则判断：`resource.type` 为 `fetch` 或 `xhr`，没有 `http.response.status_code`，且 Status 为 `UNSET`。timeout 与网络失败同样没有状态码，但 Status 是 `ERROR`，不会混进来。这条规则有两个例外：一是 Fetch 的 opaque Response（`no-cors`、`redirect: 'manual'`，状态码为 `0`），同样是 `UNSET` 且无状态码；二是 SDK 停止采集（`shutdown()` 或撤销授权）时尚未收到响应的在途请求，会被直接结束，也没有状态码、Status 为 `UNSET`。静态资源 Span 不设置 Status，不能直接套用，必须先按 `resource.type` 限定。

Fetch 在两个阶段可以识别取消：响应头到达之前；响应头已到达、SDK 仍在等待 Resource Timing（正文尚未接收完）期间，通过有效 signal（`init.signal` 覆盖 `Request.signal`）取消。后者同样按 `abort` / `timeout` 记录，不带状态码。Resource Timing 到达、请求已结算后的取消不会改写结果。XHR 取消发生在响应头之前或之后，都没有状态码。需要把取消写进数据，或者不上报取消的请求，在 `request.beforeSend` 里读取 `event.resource.outcome.type`，见下文“请求级 beforeSend”。

取消发生在响应头到达之前时，浏览器通常不提供请求时序和正文大小：`timing.request_start`、`timing.response_start` 为 `0`，三个 size 字段不写。这是请求没有完成，而不是跨域限制。XHR 在响应头到达后才取消时，时序详情可见，但正文大小可能为 `0`。

## URL 排除

```ts
tracking: {
  request: {
    excludedUrls: [
      '/health',
      /\/polling\/(?:[^?]+)(?:\?|$)/,
      url => new URL(url).hostname === 'analytics.example.com',
    ],
  },
}
```

Matcher 规则：

- 字符串：`absoluteUrl.includes(matcher)`，不是精确路径匹配。
- 正则：匹配前重置 `lastIndex=0`，可安全复用带 `g` 的正则。
- 函数：收到绝对 URL，返回 boolean。

命中 `excludedUrls` 的 Fetch/XHR 不创建 Span、不注入 Header、也不参与 View/Action 活动；该配置不作用于静态资源和 WebSocket。SDK 自身 `/v1/rum` 请求始终排除，比较时忽略 query、fragment 和末尾斜杠。

## W3C Trace Context

默认不向任何请求注入 Trace Header，包括同源请求。只有 `allowedTracingUrls` 显式命中时才注入：

```ts
tracking: {
  request: {
    allowedTracingUrls: [
      url => new URL(url).origin === 'https://api.example.com',
    ],
  },
}
```

字符串白名单必须是绝对 HTTP(S) URL，按 origin 和路径段边界匹配。例如 `https://api.example.com/v1` 匹配 `/v1`、`/v1/orders`，不匹配 `/v10` 或其他域名 query 中的该地址。字符串配置不接受用户名、密码、query、hash；复杂条件使用函数或正则。`excludedUrls` 保留子串匹配语义。

### 每个请求一条独立后端 Trace

注入的 `traceparent` **不复用** RUM Span 自身的 trace context，而是为每个命中白名单的请求生成一对全新的 trace-id / span-id：

```text
traceparent: 00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01
             │  └──────────── trace-id：32 位小写十六进制 ────────────┘
             └ version=00                       parent-id：16 位 ─────┘  sampled=01
```

这样后端按 trace-id 检索时，一条 Trace 只对应一个 API 请求，也不会把前端 Resource Span 混进后端链路。前后端的关联由 **Span Link** 承担，后端可按 `link.trace_id` 反查对应的 RUM Span。

SDK 注入或能解析为合法 OTel id 的既有上下文会产出一条 Link。下面是便于阅读的展开形式，OTLP 请求体中字段名为 `traceId` / `spanId`，`attributes` 是 KeyValue 数组：

```json
{
  "links": [
    {
      "trace_id": "4bf92f3577b34da6a3ce929d0e0e4736",
      "span_id": "00f067aa0ba902b7",
      "attributes": {
        "format": "traceparent",
        "injected": true
      }
    }
  ]
}
```

`attributes.format` 是命中的传播格式，`attributes.injected` 标记该上下文是否由 SDK 生成。自动 Link 仅保存这两个属性及规范化 id，不上报原始厂商 Header。

`tracestate` 不注入、不记录。Link Attributes 与 Span、Event 属性统一经过 `privacy.redactAttributes`，全局 `tracking.beforeSend` 可通过 `links`、`events` 检查或移除对应导出副本。

请求 Patch 只在当前 Session 已采样时创建 Span 并注入，因此发出的 flags 恒为 `01`。注入的 span-id 在前端没有对应的已上报 Span，后端 Trace 的根 Span 会以它作为 `parent_span_id`。

### 业务已有 Trace Header 时不注入

注入前 SDK 会先读取本次请求最终会发出的 Header，按下列优先级探测业务是否已经自行传播链路：

| 优先级 | `format` | Header | 能否解析出合法 OTel id |
| --- | --- | --- | --- |
| 1 | `traceparent` | `traceparent` | 能 |
| 2 | `sentry-trace` | `sentry-trace` | 能 |
| 3 | `b3` | `b3`（单头） | 能，64 位 trace-id 左侧补零到 128 位 |
| 4 | `b3-multi` | `x-b3-traceid` / `x-b3-spanid` / `x-b3-parentspanid` / `x-b3-sampled` / `x-b3-flags` | 同上 |
| 5 | `datadog` | `x-datadog-trace-id` / `x-datadog-parent-id` / `x-datadog-sampling-priority` / `x-datadog-origin` / `x-datadog-tags` | 能，十进制换算为 hex，128 位时从 `x-datadog-tags` 的 `_dd.p.tid` 拼接高位 |
| 6 | `sw8` | `sw8` | **不能**，SkyWalking 的 trace-id 不是 16 字节 hex |

探测到有效 W3C 上下文或其他厂商 Header 时，SDK 保留业务传播方式；能够解析合法 id 时写入 `injected=false` 的 Link。多种格式共存时按上述优先级处理。

几点需要注意：

- `traceparent` 与 SDK 注入的是同一个 Header，因此**格式非法时视作没有既有链路并覆盖注入**——这种值后端同样无法接续。其余格式只要 Header 存在就一律尊重。
- W3C v00 必须是固定长度的小写十六进制格式，不接受扩展后缀或大写 id。
- 解析不出合法 id 时（`sw8`、或 `b3: 0` 这类只有采样标记的值），SDK 不生成 Link，也不额外注入，不创建虚假的可跳转 id。
- 后端只解析 W3C `traceparent`。如果业务发的是 `b3` / `sw8` / Datadog 这类格式，SDK 不注入意味着后端不会生成 Trace，Link 中的 trace-id 在后端查不到。
- Fetch 读取的是 `init.headers`，缺省时回退到输入 `Request` 的 Headers；XHR 因为浏览器不提供读取请求头的 API，SDK 会额外 Patch `setRequestHeader()` 做快照，这层 Patch 仅在配置了 `allowedTracingUrls` 时安装，`open()` 时快照同步失效。

跨域注入会触发 CORS 预检，服务端至少需要允许：

```http
Access-Control-Allow-Origin: https://your-web.example.com
Access-Control-Allow-Headers: traceparent
```

如业务还有自定义 Header 或自有的 trace Header，应一并加入允许列表。

## 请求级 beforeSend

```ts
tracking: {
  request: {
    beforeSend(event, context) {
      event.attributes['biz.api_group'] = classifyApi(event.resource.url);
      if (
        event.resource.outcome.type === 'response' &&
        event.resource.outcome.statusCode === 404 &&
        event.resource.url?.includes('/optional/')
      ) {
        return false;
      }
    },
  },
}
```

`event.type` 固定为 `resource`；`event.resource` 包含 `transport`、`url`、`method` 和结构化 `outcome`：

```ts
type BkRumWebRequestOutcome =
  | { type: 'response'; statusCode?: number }
  | { type: 'abort' }
  | { type: 'timeout'; error?: unknown }
  | { type: 'network_error'; error?: unknown };
```

第二个参数保留原始浏览器上下文：

- Fetch：`request`、可选 `response`、可选 `error`。
- XHR：原始 `XMLHttpRequest` 实例，以及本次 send 的 `responseSnapshot`（status/statusText/responseURL/responseType）。原始实例可能已被业务复用，需要历史响应元数据时读取快照；快照不保存正文。

Hook 在 Resource Timing 合并或回退完成后调用，可以读取 `event.attributes` 中的交付类型、大小及原始 `timing.*`；七阶段的 `resource.<阶段>.start/duration` 不再自动生成。Timing 缺失时通过 `timing.incomplete=true` 识别。Hook 可原地修改、删除 `event.attributes`；删除也会移除请求开始时已写入的对应字段。返回 `false` 时 Span 正常结束但不会进入 Exporter。请求级 Hook 抛错时默认继续后续脱敏，`debug=true` 输出 warning。

之后仍会执行 `privacy.redactAttributes` 和全局 `tracking.beforeSend`。

需要把取消写进数据时，按 `outcome.type` 打标：

```ts
tracking: {
  request: {
    beforeSend(event) {
      if (event.resource.outcome.type === 'abort') {
        event.attributes['biz.request.aborted'] = true; // 属性名由业务自定
      }
    },
  },
}
```

不想上报取消的请求时，在同一个判断里返回 `false`。

## Resource Timing 匹配

成功 Fetch 的 Promise resolve 只代表响应头可用，SDK 继续等待浏览器在正文完成后产生的 Resource Timing，不主动克隆或读取业务响应体。XHR 终止事件和 Fetch reject 已有结束证据，只额外等待最多 200ms 补齐 Observer 通知。

- 使用去掉 fragment 后的绝对 URL 和 `initiatorType` 匹配。
- 以 `performance.now()` 记录原生 `fetch` / `send` 的调用窗口，只接收该窗口内开始的 Entry；不将 Date 毫秒时间用于匹配。
- 同 URL 请求按开始时间消歧，时钟精度不足而无法区分时放弃补全，不按入队顺序猜测。
- 已结束记录暂时保留以拦截迟到 Entry，防止它被其他请求认领；记录总量最多 1000 条，超出时淘汰最旧记录；已取得响应或终止结果的请求立即回退，尚未取得结果的请求在结果到达后回退。
- 成功 Fetch 从响应头可用起最多等待 60 秒。浏览器不支持 Resource Timing、等待超限、容量释放或 SDK shutdown 时使用有界回退，并标记 `timing.incomplete=true`。

匹配成功后，请求 Span 使用 Resource Timing 的结束时间，并增加 `timing.*` 原始时间点、协议、交付类型和大小字段；阶段耗时由接收端按时间点计算。页面活动在 Resource 完成或回退时结束，Session/View/Action 归属仍按请求起点固定。回退保留基础请求信息，不伪造下载完成时间或缺失的 Timing 字段。

## 静态资源

`tracking.resource=true` 时，Resource PerformanceObserver 为非 Fetch/XHR Entry 创建独立 Resource CLIENT Span。Timing-only 资源不猜测 HTTP method，Beacon 也不补写。资源按 Performance 相对区间关联 Session/View/Action。

Resource Span 命名优先使用脱敏后的 `url.template`：已知 method 时为 `METHOD <url.template>`，method 未知时直接使用模板路径，例如 `/static/js/app.8f3a9c1d.js`、`/static/css/main.css`、`/images/logo.svg`。模板缺失时才回退 `resource.<type>`，类型也缺失时回退 `resource`；不会用 `url.full` 重建名称。资源类别仍通过 `resource.type` 筛选。静态资源最终不再携带 `server.address` / `server.port`，跨域同路径需从脱敏 `url.full` 区分；Fetch/XHR（含 Timing-only 补报）仍保留 server 字段。文件名内的构建 hash 保留，不做启发式删除；如需自定义归一，沿用 `tracking.request.getUrlTemplate`。

`resource.type` 由 `initiatorType` 和 URL 扩展名归一（取值见下表），原始值保留在 `resource.initiator_type`。浏览器提供 `responseStatus` 时据此写 `http.response.status_code`，静态资源 Span 不设置 OTel Status。

Fetch/XHR Entry 优先回填已有请求 Span。仅首次即允许采集时，SDK 安装前的 buffered API 可补报 Timing-only Resource；仍遵守请求开关和 URL 排除。配置请求级 `beforeSend` 时关闭这种补报，因为历史 RT 无法提供真实 Request/XHR 上下文，也不能绕过过滤规则。运行期匹配失败不会再次生成独立资源。

重新授权仅采集新授权区间，旧条目和未授权期间开始的请求不重放。`flush`／`shutdown` 先同步读取 Observer 队列，再执行聚合检查点和请求结算。单条 Hook 异常不会阻断其他资源的处理。

| 字段                              | 说明                                                       |
| --------------------------------- | ---------------------------------------------------------- |
| `url.full`                        | 绝对 URL，经 `redactUrl` 脱敏                              |
| `url.template`                    | 脱敏后的低基数 pathname；默认折叠数字 ID、UUID 和长十六进制段 |
| `resource.type`                   | 归一化类型：document/xhr/fetch/beacon/css/js/image/font/media/other                                                   |
| `resource.initiator_type`         | 浏览器原始 initiatorType，例如 script/link/img/xmlhttprequest                                                         |
| `resource.size`                   | `decodedBodySize`（解压后 Body Size）                      |
| `resource.encoded_body_size`      | 编码后 Body Size                                           |
| `resource.transfer_size`          | `transferSize`（规范化传输大小；本地缓存为 `0`，协商缓存为 `300`，普通网络响应为 encoded size + `300`，不是精确流量） |
| `resource.protocol`               | `nextHopProtocol`，例如 `h2`                               |
| `resource.delivery_type` | `service_worker` 表示已确认由 SW 的 Cache Storage 交付，其他值见[字段协议](./span-protocol.md#g-resource) |
| `resource.render_blocking_status` | blocking / non-blocking，浏览器支持时                      |

当 `transferSize`、`encodedBodySize`、`decodedBodySize` 均为 `0`，同时 `requestStart`、`responseStart` 为 `0` 且 `nextHopProtocol` 为空时，SDK 将其视为浏览器未暴露 Resource Timing 详情，不上报大小和协议字段，避免把“未知”误报为真实的 `0`。

`resource.cache.hit` 不再生成，不能按其缺失统计未命中；重复的 `resource.decoded_body_size` 也不再生成，解码后大小统一读取 `resource.size`。`delivery_type=other` 只表示浏览器返回空交付类型，也不代表明确未命中。原始 SW 路由来源统一映射到 `timing.worker_matched_router_source` / `worker_final_router_source`，同时识别规范的 `*RouterSource` 名称和浏览器的 `*SourceType` 名称。

原始请求时间点统一使用 `timing.*`，不再双写 `resource.timing.*`。SW 路由来源与不完整标记也分别使用 `timing.worker_matched_router_source`、`timing.worker_final_router_source`、`timing.incomplete`；交付类型和大小仍使用 `resource.*` 字段，阶段开始偏移和耗时不再单独上报。

## 网络阶段字段

`resource.{worker,dns,connect,ssl,redirect,first_byte,download}.{start,duration}` 共 14 个派生字段已停止生成和上报，覆盖静态资源、实时 Fetch/XHR 和安装前 Timing-only 请求。`beforeSend` 不再自动收到这些字段；最终分类仍为 Resource 时，出口也会移除 Hook 写回的旧键。

原始 `timing.*` 时间点继续保留，由接收端计算阶段开始偏移和耗时。计算前需确认所需时间点存在、有限、非负、有序，且浏览器确实暴露了相应阶段；缺失、受限的 `0` 和 `timing.incomplete=true` 不能补成真实耗时。阶段为零或不可见时不绘制阶段条；公式和细分条件见[网络阶段计算](./telemetry-reference.md#网络阶段计算)。Safari 等返回 `duration=0` 但 `responseEnd` 有效时，总 Span duration 仍回退为 `responseEnd - startTime`。

跨域资源缺少 `Timing-Allow-Origin` 时，浏览器会清零或隐藏部分阶段。SDK 不伪造缺失值。需要完整瀑布时，资源服务端应返回：

```http
Timing-Allow-Origin: https://your-web.example.com
```

除阶段字段外，请求与静态资源 Span 还带 `timing.*` 原始时间点，见[遥测字段字典](./telemetry-reference.md#浏览器原始时间点字段)。

## 仅关闭静态资源 Span

`tracking.resource=false` 不会完全关闭 Resource Observer。Observer 仍用于：

- 把 Fetch/XHR Resource Timing 回填到请求 Span；
- 把静态资源完成通知给 View/Action 页面活动。

它只禁止为静态资源创建独立 Span。

## WebSocket 生命周期

`tracking.websocket=true` 时，SDK 使用 Proxy 包装全局 `WebSocket` 构造器，并保持静态常量、`instanceof` 和子类构造行为。每条连接生成 `websocket.connection.id`，随后发送四类瞬时 CLIENT Span：

| phase     | 时机                  | 额外字段                                      |
| --------- | --------------------- | --------------------------------------------- |
| `connect` | 构造 WebSocket 后立即 | 基础目标字段                                  |
| `open`    | `open` Event          | 无                                            |
| `error`   | `error` Event         | `websocket.error.phase`：`connect` 或 `runtime` |
| `close`   | `close` Event         | code、reason、was_clean                       |

Span 名按 `websocket.<websocket.phase> <url.template>` 生成，例如 `websocket.connect /ws/notifications`。路径来自浏览器解析后的连接地址，先经 `redactUrl`，再复用 `tracking.request.getUrlTemplate`；默认折叠数字 ID、UUID 和长十六进制路径段。名称使用属性脱敏后的模板，模板被删除或为空时回退 `websocket.<phase>`，不会用完整 URL 补名。每个阶段仍为瞬时 Span：`connect` 为构造时刻，`open`/`error`/`close` 使用浏览器事件的 `Event.timeStamp`。基础字段包括：

- `url.full`，经脱敏
- `url.template`，脱敏后的路径模板；跨域同路径结合 `server.address` 区分
- `url.scheme=ws|wss`
- `server.address`
- 存在显式端口时的 `server.port`

只有构造连接时 Session 已采样才会记录；SDK shutdown 后不再记录已有连接的事件。指向 SDK 上报地址的连接不采集。WebSocket 没有独立的排除配置，可在 `tracking.beforeSend` 中按 `url.full` 过滤。

`network.protocol.name` 常量不再生成和上报。查询连接事件时使用 `span_type=websocket` 与 `websocket.phase`，错误阶段使用 `websocket.error.phase`；关闭事件继续保留 `websocket.close.code`、`websocket.close.reason` 和 `websocket.close.was_clean`。端点筛选使用 `url.template`，`url.scheme` 与 server 字段继续保留；字段筛选方式见 [Span 名称与字段筛选](./span-protocol.md#span-名称与字段筛选)。

## 常见问题

### 请求重复

优先检查：

- 同页是否初始化多个 SDK 实例；
- 是否额外启用了 Fetch/XHR OpenTelemetry Instrumentation；
- 是否同时由微前端主、子应用初始化。

### 有请求 Span 但没有网络阶段

七阶段的 `resource.<阶段>.start/duration` 已停报，缺失是正常协议行为；阶段图应读取 `timing.*`。先检查 `timing.incomplete`：为 `true` 时表示没有可用的匹配 Entry，例如浏览器不支持、同 URL 消歧失败、等待或容量达到上限、SDK 已停止。未标记但无法计算详细阶段时，再检查跨域 TAO 限制或浏览器返回的时间点顺序。

### 后端没有收到 traceparent

检查 URL 是否真正命中 `allowedTracingUrls`、浏览器预检是否成功、服务端是否允许 `traceparent`，以及代理是否删除该 Header。

完整字段见[遥测字段字典](./telemetry-reference.md#请求与静态资源字段)。产品阶段图见[RUM 语义约定 · 资源加载时序](./span-protocol.md#_0x04-资源加载时序)。
