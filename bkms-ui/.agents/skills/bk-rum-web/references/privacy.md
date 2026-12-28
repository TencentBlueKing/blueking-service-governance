<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 隐私、Consent 与字段治理

浏览器 RUM 天然接触 URL、错误信息、页面文本、用户标识和业务属性。SDK 提供采集授权与脱敏入口，但不会替业务判断哪些数据属于敏感信息，也不会替代服务端权限、留存和删除机制。

## 默认采集边界

当前 SDK：

- 不采集 Fetch/XHR 请求体和响应体；
- 不采集普通业务请求/响应 header；
- 不采集 WebSocket message 内容；
- 默认 Action 使用 `text` 模式，显式 `data-bk-action-name` 优先，再读取可访问名称和安全 DOM 文本；不读取输入值或可编辑正文，可显式设为 `explicit` 只使用业务标签；
- 默认 URL 清洗会移除 username、password、query 和 fragment；
- 会采集错误 message/stack、资源 URL、View URL、CSP 原始策略、显式业务属性；
- Web Vitals 会带元素定位信息：LCP、CLS、INP 的目标选择器，以及 INP 目标的 `data-bk-action-name` 或标签名（不受 `nameCollection` 控制）；
- `user.id` 由业务提供，SDK 原样透传；
- 可选 `persistentId: true` 会把匿名设备 ID 写入 localStorage。

“默认不采集 Body”不代表所有字段都安全。URL path、错误堆栈、DOM 显式名称和自定义属性仍可能包含个人信息或密钥。

## Consent 生命周期

需要先授权后采集时：

```ts
const rum = new BkRumWeb({
  application: { name: 'portal' },
  transport: { endpoint: 'https://rum.example.com' },
  privacy: { trackingConsent: 'not-granted' },
});

// 用户同意后
await rum.setTrackingConsent('granted');

// 用户撤回后
await rum.setTrackingConsent('not-granted');
```

`setTrackingConsent()` 可以在任意时刻调用，包括启动尚未完成时，最终状态以最后一次设置为准。

从 `not-granted` 首次切换到 `granted` 时，自动 View 和已排队的手动 View 从本次采集边界开始。文档首屏指标只在初始即允许采集时补采，延后授权的页面仍采集授权后的 CLS、INP 和后续 BFCache 恢复指标。

`not-granted` 状态下不会安装内置插件、自定义插件或 instrumentation。撤销时 SDK 会：

1. 立即停止记录新事件；
2. 关闭插件并解除监听/patch；
3. 关闭注册的 instrumentation；
4. 清除运行时 Session 关联；
5. flush 已经结束、仍在队列中的数据；
6. 释放本实例持有的全局 OTel context/propagator 引用。

注意：

- 撤销不是“删除已上报数据”；删除和留存策略必须由服务端实现；
- 启动完成后撤销时，第 2 步会为授权期间尚未结束的内容生成收尾事件（View end、CLS/INP、进行中的 Action）并随队列发送，进行中的请求 Span 也会就地结束并发送；启动完成前撤销则不生成收尾事件；
- 静态资源、Web Vitals 和 Long Task 读取浏览器缓冲区。只有构造时 `trackingConsent` 就是 `granted` 的实例会补报采集开始前已缓冲的条目（例如图片和脚本加载）；之后才授权或撤销后再授权时，只采集从该时刻起的条目，不回补此前的数据；
- 撤销时会尽力发送队列中的既有数据。如果你的合规策略要求撤销时直接丢弃未发送数据，当前 SDK 不提供该选项；
- SDK 不提供 Consent UI、Cookie 分类或法律依据记录；
- 页面中有多个 SDK 实例时，全局 OTel 对象按引用计数释放，但全局监听仍可能重复，因此仍应使用单实例。

构造阶段有一个重要边界：`new BkRumWeb()` 会先解析配置并创建 OpenTelemetry Resource。只要 `tracking.device !== false`，这个过程会同步读取 `navigator.userAgent` 与 UA-CH（`userAgentData.platform` / `mobile`），生成 `user_agent.*` 和 `device.type` 四个 Resource 字段，即使初始 Consent 是 `not-granted` 或 `enabled: false`；这些值此时不会发送，Device 插件的 ID/视口/网络监听也不会启动。Chrome / Edge 的高精度版本查询只在启用设备采集且获得授权后发起，每个实例最多一次。导出最多等待版本查询 100 ms，超时沿用 UA 快照。Safari 和 Firefox 直接保留 UA 公开的版本。

如果你的合规定义连“读取 User-Agent”都必须晚于授权，应在获得授权后再构造 SDK，而不是只依赖 `trackingConsent`。

## URL 脱敏

默认逻辑：

```text
https://user:pass@example.com/orders/123?token=abc#detail
→ https://example.com/orders/123
```

默认只移除认证信息、query 和 fragment，不改写 path。动态订单号、用户 ID、文件名等仍需要自定义：

```ts
privacy: {
  redactUrl(rawUrl) {
    // 初始 View 的 view.previous 等场景会传入空字符串
    if (!rawUrl) return rawUrl;
    const url = new URL(rawUrl, location.href);
    url.username = '';
    url.password = '';
    url.search = '';
    url.hash = '';
    url.pathname = url.pathname
      .replace(/\/orders\/[^/]+/g, '/orders/:id')
      .replace(/\/users\/[^/]+/g, '/users/:id');
    return url.href;
  },
}
```

`redactUrl` 覆盖而不是叠加默认实现；自定义时必须自己删除 query、fragment 和认证信息。

SDK 在写入 View、referrer、请求、静态资源、错误资源的 `url.full`、LCP 资源、WebSocket、CSP、Long Task source 等 URL 字段时调用该 Hook。自定义插件直接写入名为 URL 的任意属性不会被自动识别，插件必须显式调用 `context.config.hooks.redactUrl()`。

### 不经过 `redactUrl` 的内容

以下内容可能带原始 URL 或敏感文本：

| 内容 | 处理方式 |
| --- | --- |
| `websocket.close.reason`、`csp.original_policy` | `redactAttributes` |
| `long_task.script.invoker`（Event 属性） | `redactAttributes`（Long Task 插件写 Event 前会调用） |

## 路由模板不是 URL 脱敏

```ts
tracking: {
  view: {
    getUrlTemplate(url) {
      return new URL(url, location.href).pathname.replace(/\/orders\/[^/]+/, '/orders/:id');
    },
  },
}
```

`getUrlTemplate` 只生成低基数 `view.url_template`，不会改写 `view.url`。要保护原 URL，仍需 `privacy.redactUrl`。建议两者使用相同的动态段规则，但用途不同：

- `redactUrl`：隐私和敏感数据边界；
- `getUrlTemplate`：聚合维度和查询基数。

请求侧的 `tracking.request.getUrlTemplate` 同理，只生成 `url.template`，不影响 `url.full` 的脱敏。Fetch/XHR 会传入**未脱敏**的请求 URL，因此自定义实现不要把 query 里的原值拼进返回的模板。静态资源先通过 `redactUrl` 脱敏，再把结果传给该 Hook，避免模板重新暴露已从 `url.full` 移除的路径信息。

未配置 `context.attributes.page` 时默认返回空对象，不存在独立的默认页面属性路径。页面地址统一由经过 `redactUrl` 的 `view.url` 表达，聚合维度使用 `view.url_template`；业务通过该 Hook 添加的属性仍需自行确保不包含敏感信息。

## 属性脱敏

```ts
privacy: {
  redactAttributes(attributes) {
    const next = { ...attributes };
    delete next['enduser.email'];
    delete next['biz.access_token'];

    // error.message 仍用于 Status message 脱敏；其他键来自异常 Event。
    for (const key of ['error.message', 'exception.message', 'exception.stacktrace', 'error.component_stack', 'error.fingerprint']) {
      if (typeof next[key] === 'string') {
        next[key] = next[key].replace(/[\w.+-]+@[\w.-]+/g, '<email>');
      }
    }
    return next;
  },
}
```

当前调用边界：

- SDK 构造 Resource attributes 时调用。取得更精确的浏览器版本后，SDK 将完整的原始属性与新版本一并交给此钩子，使用返回的整份快照导出。
- `BkRumWeb.startSpan()` 合并运行时与显式属性后调用；
- 内置/自定义插件也可以显式调用 `context.applyRedact()`；
- Filter processor 在全局 `tracking.beforeSend` 前后统一处理 Span、Event 和 Link 属性；Status message 按 `error.message` 键经过同一策略，删除该键也会删除导出的 Status message。同一对象可能经过多次脱敏，Hook 应保持幂等。

每次调用接收一个 Attributes 对象，包括第三方 Instrumentation 的字段和 `recordException()` 产生的 exception message/stacktrace。任一最终脱敏调用抛错时，整条遥测会丢弃，不回退发送原始数据。

一般错误的组件栈、fingerprint、截断标记已在源头移入主 exception Event 的同名属性；Span 不再自动生成 error.message/error.handled。`beforeSend` 应从 `event.status.message` 或 exception Event 读取消息，从主 Event.attributes 读取三个元信息。CSP/白屏不再生成固定 error.message，仍保留 error.handled；摘要读取 directive/reason。抑制摘要的新键为 custom.suppressed_count/custom.suppression_reason，按旧键写的过滤或脱敏规则需要同步迁移。

Hook 删除整个 Event、事件属性或 Status message 后，出口不重新创建或回填。普通停报字段可能仍在内部上下文和 beforeSend 中可见；最终投影在二次脱敏与 Vital 合并之后，仅从发送副本删除指定字段，Debug/OTLP 不再包含它们。仍需保留的内部状态不等于继续出网，字段投影也不能代替业务隐私规则。

`tracking.beforeSend` 的新增字段也会再次脱敏：

```ts
tracking: {
  beforeSend(event) {
    // 导出前仍会经过 redactAttributes
    event.attributes['biz.region'] = 'ap-guangzhou';
  },
}
```

`redactAttributes` 应满足：

- 返回普通的合法 OTel Attributes 对象；
- 不抛异常；
- 不执行网络请求或昂贵计算；
- 不原地依赖第三方对象结构，推荐复制后修改；
- 同一输入得到稳定结果，避免字段在不同 Span 间随机变化。

## Request 局部过滤

只针对 Fetch/XHR：

```ts
tracking: {
  request: {
    excludedUrls: [/\/auth\/refresh(?:\?|$)/],
    beforeSend(event) {
      delete event.attributes['server.address'];
      if (event.resource.url?.includes('/private/')) return false;
    },
  },
}
```

执行边界：

- `excludedUrls` 在建 Span 和注入 trace header 之前判断，适合完全排除；
- `request.beforeSend` 在请求结束、属性已组装后执行，返回 false 丢弃该请求 Span；
- `tracking.beforeSend` 是所有 Span 的最终业务过滤；
- URL 在请求 Hook 前已经经过 `redactUrl`，但 `context.request` / `xhr` 仍是原浏览器对象，Hook 不应把其中原始敏感值重新复制到 attributes。

## Action 文本隐私

默认是 `nameCollection: 'text'`，优先使用显式业务标签，再读取可访问名称和安全 DOM 文本。若只需要显式业务标签，配置：

```ts
tracking: {
  action: { nameCollection: 'explicit' },
}
```

此配置让 SDK 向上查找 `data-bk-action-name`，没有时退回标签名。建议模板只写稳定业务动作：

```html
<button data-bk-action-name="submit-order">提交订单</button>
```

不要写：

```html
<button data-bk-action-name="submit-order-for-user-13800138000">提交订单</button>
```

文本名称最多 100 字符。输入值、textarea/select 和可编辑正文不被读取，`data-bk-privacy="mask"` 阻止文本和可访问名称采集，仍允许显式业务标签。页面展示的用户名或消息仍可能进入名称，可使用节点隐私属性、`explicit` 模式或 `redactAttributes` 控制。

## User ID

```ts
rum.setUser({ id: hashUserId(rawUserId) });
```

SDK 不执行 hash。推荐：

- 使用稳定、不可直接还原的内部标识；
- 不发送手机号、邮箱、身份证、昵称；
- hash 时使用服务端管理的盐或 HMAC 方案，避免简单 SHA 对小空间标识可枚举；
- 登出时 `setUser({ id: undefined })`；
- 服务端限制谁能查询 `user.id`。

## Device ID 与存储

默认 `tracking.device` 开启，但 `persistentId` 默认 false：设备 ID 只活在当前 Device 插件的采集周期；撤销再授权会重新初始化插件并生成新 ID。启用持久化：

```ts
tracking: {
  device: {
    persistentId: true,
    storageKey: 'MY_APP_RUM_DEVICE_ID',
  },
}
```

这会写入 localStorage，可能受 Cookie/本地存储合规策略约束。SDK 不提供自动过期或删除 API；业务需在撤销授权时按自身策略清理指定 key。Session 也会使用 localStorage 维持跨 Tab 状态，撤销 Consent 不会自动删除该 Record；重新授权可能在 Record 有效时复用 Session ID。

## 错误与 CSP 数据

资源错误的消息只包含元素标签名，资源地址经 `redactUrl` 后只写入 `url.full`；普通异常 message/stack 不会自动执行 URL 字符串解析。Error/Long Task 的 `beforeSend` 第二参数可能持有原始异常或 PerformanceEntry，仅供同步判断，不自动序列化；不要直接复制到上报属性。

错误可能包含：

- Status message、exception.message，以及业务手动添加的消息；CSP/白屏固定 Span 摘要已停报；
- exception message、type 和 stacktrace；可通过 `redactAttributes` 或 `tracking.beforeSend` 的 events 导出副本治理；
- 主 exception Event 上的 error.component_stack、error.fingerprint 和 error.truncated；
- 源文件 URL、行列号；
- Promise rejection 的字符串化内容；
- 资源加载失败 URL。

CSP Span 可能包含 `blocked_uri`、`source_file`、`original_policy` 等字段。`original_policy` 可能暴露内部域名或安全策略结构。开启 `cspViolation` 前应确认服务端访问控制，并用 `redactAttributes` 删除不应出浏览器的数据。

## 自定义属性规范

推荐命名：`biz.<domain>.<field>`，例如 `biz.order.channel`。值只允许 OTel Attribute 支持的标量或同类型数组。

不要上报：

- token、cookie、密码、密钥；
- 完整请求/响应 Body；
- 未经处理的邮箱、手机号、身份证；
- 用户自由输入文本；
- 每条事件都唯一但无法用于诊断的高基数值；
- 超大字符串、序列化 DOM、整段应用状态。

## 服务端责任

SDK 不实现以下能力：

- IP 到地理位置的派生与脱敏；
- 错误指纹、聚合计数、分位数；
- 字段级访问控制；
- 租户鉴权和 token 轮换；
- 数据保留、删除、导出；
- Consent 法律依据存档；
- 敏感字段二次扫描。

生产链路应在 Collector/处理管道再做一次 allowlist 或脱敏，不能只依赖浏览器 Hook。

## 上线评审清单

1. `redactUrl` 覆盖 path 中的动态 ID，且仍删除 query/fragment/认证信息；
2. `view.url_template` 是低基数模板；
3. `user.id` 已按公司规范处理；
4. Action 未开启不必要的文本采集；
5. CSP、错误 stack、自定义字段经过字段评审；
6. 浏览器 token 是最小权限且可轮换；
7. `persistentId` 和 Session localStorage 满足存储授权要求；
8. Collector 有二次校验、权限、留存和删除能力；
9. 撤销 Consent 后的“flush 既有队列”行为符合产品政策；
10. 用真实页面抓包检查最终 OTLP JSON，而不仅是配置代码审查。
