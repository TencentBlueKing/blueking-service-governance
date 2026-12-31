<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 错误与 CSP 安全事件

错误能力默认捕获 JavaScript 运行时错误、未处理 Promise Rejection 和资源加载失败，支持手动 `reportError()` 和可选 `console.error` 采集。预算内每次错误生成一个 Error Span；超额数量通过独立摘要上报。CSP Violation 默认关闭，错误分组仍由服务端完成。

## 默认状态

| 能力 | 配置 | 默认 |
| --- | --- | --- |
| JS / Promise / Resource Error | `tracking.error` | 开启 |
| console.error                 | `tracking.error.captureConsole` | 关闭 |
| CSP Violation | `tracking.cspViolation` | 关闭 |

关闭 `tracking.error` 关闭上述自动错误入口，不影响显式 `reportError()`、Blank Screen 和 CSP。所有入口仍受采集授权、SDK 启用状态和 Session 采样约束。

来自浏览器事件的错误（`window.error`、资源加载失败、`unhandledrejection`、CSP 违规）使用事件自身的 `Event.timeStamp` 作为 Span 时间；一般错误的 exception 事件使用同一时刻，不受监听器排队延迟影响。Zone 补报、console 和 `reportError()` 没有事件对象，使用调用时刻。

## JavaScript 运行时错误

监听冒泡阶段的 `window.error`，创建以异常类型命名的 Error Span：

- `span_type=error`
- `error.source=window.error`
- Span Status `message` 和主 `exception` Event 的 `exception.message`
- `code.filepath`
- `code.lineno`
- `code.column`

跨域脚本只暴露 `Script error.`，且 `code.filepath` 为空、没有 exception stack。排查时按 Status `message === 'Script error.'` 识别。要获得完整错误和 Stack，脚本资源需要正确配置 CORS，并使用合适的 `crossorigin` 属性。

## 未处理 Promise Rejection

监听 `unhandledrejection`，创建以异常类型命名的 Error Span：

- `error.source=unhandledrejection`
- Status `message` 和 Event `exception.message` 从 reason 归一

Reason 是 Error（包括同源 iframe 等其他 realm 的 Error）时保留其名称和堆栈；其他值采用有界序列化，不调用业务对象的 `toJSON`，循环、BigInt、undefined 或抛错的属性访问不会中断业务。

SDK 的 Zone 上下文依赖可能把原始 rejection 直接交给转发 handler，使标准 `PromiseRejectionEvent` 构造失败。Error 插件兼容该路径，正常事件已交付时不重复报告；停止采集时移除兼容监听，并保留业务 handler 的原有行为。

## 资源加载错误

在捕获阶段监听非 ErrorEvent 的 `error`，只处理 Event target 是 Element 的情况，创建名为 `ResourceError` 的 Error Span：

- `error.source=resource`
- `url.full`：从 `src`、`href` 或 `currentSrc` 读取并脱敏
- Status `message` 和 Event `exception.message`：固定格式 `Resource load failed: <小写标签名>`

失败元素的标签名包含在错误消息中。URL 经 `redactUrl` 后只写入独立的 `url.full`，不再复制到 Status 或 Event 消息；JS 错误的 `code.filepath` 也使用同一 URL 策略。资源错误没有浏览器异常栈，SDK 不制造采集代码自身的伪堆栈。

该事件与 Performance Resource Span 不同：它表示浏览器资源元素加载失败，可能没有 HTTP Status 或 Resource Timing。

## 标准 Exception Event

自动错误、console 错误和 `reportError()` 都会在 Span 内增加标准 `exception` Event：

| Event 字段 | 说明 |
| --- | --- |
| `exception.type` | Error 的 `name`；非 Error 值时为 `window.error`、`UnhandledRejection` 或 `ResourceError` |
| `exception.message`    | 归一并限制长度后的消息                                                                    |
| `exception.stacktrace` | Error 存在 Stack 时 |
| `error.component_stack` | 传入的组件栈，独立于 JS 异常栈                                                            |
| `error.fingerprint` | 传入的业务错误分组键                                                                          |
| `error.truncated` | 归一文本或 cause 链被截断时为 `true`                                                             |

Span Status 同时设为 ERROR，message 为归一错误消息。一般错误不再自动写顶层 `error.message`、`error.handled`，组件栈、分组键和截断标记移到主 `exception` Event；消息仍同时保存在 Status 和 Event 中。消费端读取主 Event 的元信息，历史数据可回退到原 Span 属性。业务传入的自定义属性不按 `error.*` 前缀整体删除。

`Error.cause` 最多展开 10 层，在同一 Span 内按因果链顺序写 `exception.cause` Event，不再写 `exception.cause.depth`，不额外增加错误次数。名称、消息、堆栈分别最多 256、4096、16384 个 UTF-16 字符；归一后的错误文本总预算为 32768 字符。cause 循环、链深或文本预算截断时，在主 `exception` Event 写 `error.truncated=true`。这些限制不等于最终 OTLP 请求的字节上限。

## 页面和 Action 关联

错误创建 Span 后，经过采样与 beforeSend 过滤，再通知 Action：

- 当前 View 自动写入 `view.id`。
- 按错误发生时间及 Session/View 写入全部匹配窗口的 `action.ids`。
- Action 插件据此标记 `error_click`。
- 被过滤的错误不触发 `error_click`；Error 不延长 View 或 Action 的 Loading Time。

## 错误公共属性

`context.attributes.error` 应用于自动 Error 插件、console 和 `reportError()`：

```ts
context: {
  attributes: {
    error: () => ({
      'biz.release_channel': releaseChannel,
    }),
  },
}
```

页面公共属性也会合并。采集、序列化或 Hook 抛错会终止当前错误上报，但不会逃出业务调用栈；debug 模式记录 warning。Hook 应保持纯函数。

## 手动业务错误

业务捕获的错误使用 `reportError(error, context?)`：

```ts
try {
  await submitOrder();
} catch (error) {
  bkRumWeb.reportError(error, {
    fingerprint: 'checkout.submit_failed',
    attributes: {
      'biz.scene': 'checkout',
    },
  });
}
```

它生成 `span_type=error`、`error.source=custom` 的 Span，按异常类型命名，参与错误与 Action 关联。可传 `attributes`、`componentStack` 和 `fingerprint`；后两者写为主 `exception` Event 的 `error.component_stack`、`error.fingerprint`，不会自动改变服务端分组规则。

`reportCustomEvent({ name, error })` 继续生成 `span_type=custom` 的业务事件。需要纳入错误统计时使用 `reportError()`，避免对同一故障同时调用两者。

## console 与错误风暴保护

```ts
tracking: {
  error: { captureConsole: true, maxPerMinute: 100 },
}
```

console 采集保留原始 `console.error` 调用，写 `error.source=console`；参数包含 Error 时保留其堆栈与 cause。一般错误不再用 `error.handled` 区分来源，业务可按 `error.source` 判断 console 与手动上报。停止采集或撤销授权时移除监听并恢复包装。

同一 SDK 实例的 JS、Promise、资源错误、console 和手动错误共享每分钟预算，默认 100 条，可配置为正整数。预算在错误归一和 `beforeSend` 之前扣除，所以随后被 Hook 过滤的错误也消耗预算。未采样会话不构建错误；CSP 和白屏走独立逻辑，不受该预算限制。

超额时只累加数量，`flush()`、停止采集、下一窗口首条错误或被抑制错误的 View/Session 改变时结算 `custom.error_suppressed`：包含 `custom.suppressed_count`、`custom.suppression_reason=rate_limit`，不含原始错误消息。原来的两个 `error.*` 摘要字段不再写入，历史数据查询可保留旧名称回退。摘要使用首条被抑制错误的时间和 View/Session；撤销授权时丢弃待发送摘要。摘要是 Custom Span，不计作新的 Error，也不能恢复被丢弃错误的类型、堆栈或 Action 归因。

## CSP Violation

启用：

```ts
tracking: {
  cspViolation: true,
}
```

插件监听 `document.securitypolicyviolation`。每个浏览器事件创建 `csp.<csp.effective_directive>` Error Span：

- `error.source=csp`
- `error.handled=false` 和 ERROR Status
- `csp.blocked_uri`
- `csp.violated_directive`
- `csp.effective_directive`
- `csp.disposition`
- `csp.source_file`
- `csp.line_number`
- `csp.column_number`
- `csp.status_code`
- `csp.original_policy`

当前实现不做去重、指纹或窗口节流，`csp.original_policy` 每条都携带。CSP 配置错误可能产生大量 Span，应配合 Session Sampling 和服务端风暴控制。

CSP 与白屏使用独立错误入口，固定 `error.message` 不再生成和上报；CSP 与白屏 detected 仍保留 `error.handled=false`、`error.source` 和 ERROR Status，不新增 Status message 或 exception Event。CSP 摘要由 `csp.effective_directive` 与 Span 名表达，白屏使用 `blank_screen.phase`、`blank_screen.reason` 与 Span 名；一般 JS/Promise/资源/console/手动错误的 Event 迁移不扩展到这两类事件。

## CSP URL 脱敏

`sourceFile` 经过 `redactUrl`。`blockedURI` 只有以 `http:`、`https:` 或 `//` 开头时按 URL 脱敏；`inline`、`eval`、`wasm-eval`、`self` 等 CSP 关键字原样保留。

## 数据量与服务端职责

预算内重复错误仍逐条保留；超额摘要表达丢失诊断详情的数量。服务端应：

- 结合主 `exception` Event 的业务 `error.fingerprint` 或异常类型、消息、Stack、文件位置等生成分组键；
- 建立错误组；
- 对告警和存储做风暴控制；
- 区分原始错误数、被抑制数量和采样修正口径，不把摘要当作原始错误；
- 使用 `session.id`、`view.id`、`action.ids` 关联影响范围。

## 隐私风险

错误消息、Stack、文件 URL、CSP Policy 和业务自定义属性都可能包含敏感信息。默认 URL 脱敏不处理任意错误消息。`redactAttributes` 覆盖 Span、Exception/cause Event、Link；Status message 按 `error.message` 键执行同一策略。`tracking.beforeSend(event, context)` 可修改 attributes、events、links 和 status 的导出副本（修改后再次脱敏），也能返回 `false` 丢弃整条 Span。

自动 Error 插件和手动错误提供 `context.type='error'` 与原始 `context.error`，用于同步过滤；该原始对象不会自动序列化上传。CSP、白屏等其他入口仍使用 `context.type='span'`。不要把原始对象直接复制到导出字段。

## 常见问题

### 同一错误上报两次

可能同时触发自动 `window.error`、显式 `reportError()` 或开启后的 `console.error`。SDK 不按内容去重；同一故障应选定一个报告入口。

### 只有 Script error.

这是浏览器跨域错误信息保护，不是 SDK 截断。检查脚本的 CORS Header 与 `crossorigin`。

### CSP 没有事件

确认浏览器实际触发 `securitypolicyviolation`、配置 `tracking.cspViolation=true`、不是只依赖服务端 `report-uri/report-to`，且 Session/View 有效。

完整字段见[遥测字段字典](./telemetry-reference.md#错误字段)和[CSP 字段](./telemetry-reference.md#csp-字段)。
