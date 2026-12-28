<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 自定义 Plugin 与 Instrumentation

扩展分为两类：RUM Plugin 使用 SDK Runtime Context，适合需要 Session/View/Action 语义的浏览器事件；OpenTelemetry Instrumentation 使用 SDK 私有 Trace Provider，适合复用标准生态实现。

## 如何选择

| 场景 | 推荐 |
| --- | --- |
| 需要读取 Session/View、按事件时间回查上下文 | RUM Plugin |
| 需要通知 View/Action 页面活动 | RUM Plugin |
| 需要跟随 Consent 安装和释放 DOM/API 副作用 | 两者均可，Plugin 更直接 |
| 已有标准 OTel Instrumentation | Instrumentation |
| 需要 Metric 或 Log | 当前 SDK 不支持 |

不要重复注册 Fetch/XHR、用户点击等与内置插件重叠的 Instrumentation，否则可能重复 Patch 和重复上报。

## Plugin 契约

```ts
interface BkRumWebPlugin {
  name: string;
  enabled?: boolean | ((config: ResolvedBkRumWebConfig) => boolean);
  init(context: BkRumWebRuntimeContext): void | Promise<void>;
  drain?(): void;
  flush?(): void | Promise<void>;
  shutdown?(): void | Promise<void>;
}
```

- `name` 用于诊断，不要求全局唯一，但推荐唯一。
- `enabled=false` 或函数返回 false 时不启动。
- `init` 按插件数组顺序等待执行。
- `flush` 先同步调用所有已启动插件的 `drain` 读取待交付队列，再按启动顺序逐个等待执行。`rum.flush()`（含页面 hidden / `pagehide` 的自动 flush 和 Session 过期时的 flush）会调用它；撤销授权和 `rum.shutdown()` 卸载插件前也会先 drain，再以 `reason='shutdown'` 调用一次，插件可据此把待发送内容并入收尾事件。
- `shutdown` 在上述 drain/flush 之后按启动顺序反向、逐个等待执行；单个插件异常不会阻止其余清理。
- 插件的 `init` 在等待外部资源时，可实现 `cancel()` 以便启动途中撤权或关闭时中断等待；返回 `false` 表示没有可中断的等待，卸载仍走 `shutdown`。
- 单个 init 抛错会被隔离；`debug=true` 时输出 warning。
- init 失败时会调用该插件的 `shutdown` 清理已经安装的副作用。
- 不要在 `init` 或 `shutdown` 里 `await` 实例的 `start()`、`setTrackingConsent()` 或 `shutdown()`：它们要等当前插件步骤结束，会相互等待。

## 注册时机

配置式：

```ts
new BkRumWeb({
  application: { name: 'demo' },
  transport: { endpoint: 'https://rum.example.com' },
  extensions: {
    plugins: [visibilityPlugin],
    instrumentations: [someInstrumentation],
  },
});
```

链式注册必须禁用自动启动：

```ts
const bkRumWeb = new BkRumWeb({
  application: { name: 'demo' },
  autoStart: false,
  transport: { endpoint: 'https://rum.example.com' },
});

bkRumWeb.use(visibilityPlugin);
bkRumWeb.useInstrumentation(someInstrumentation);
await bkRumWeb.start();
```

`start()` 后调用 `use()` 或 `useInstrumentation()` 会抛错。默认 `autoStart=true` 没有可靠的动态注册窗口。

## Runtime Context 能力

`init(context)` 可使用：

| API | 用途 |
| --- | --- |
| `context.config` | 已解析配置 |
| `context.startSpan()` | 创建带 RUM 上下文和脱敏的 Span |
| `context.tracer` | 直接使用 OTel Tracer |
| `getRuntimeAttributes()` | 当前上下文快照 |
| `getRuntimeAttributesAt(timestamp)` | 按事件时间回查上下文 |
| `getRuntimeContextAtRelativeTime(relativeTime)` | 按 Performance 相对起点查 Session/View/Action，返回 attributes 和用于上报的 epoch time；历史外返回 undefined |
| `setRuntimeAttributes()` | 更新高级公共属性 |
| `isSampled()` | 当前 Session 采样决定；撤销授权或 `shutdown()` 后为 `false` |
| `isSessionActive()` / `isViewActive()` | 有效上下文判断 |
| `onViewChange()` | 订阅 View |
| `onSessionLifecycle()` | 订阅 Session renewed/expired |
| `onActivity()` / `notifyActivity()` | 页面活动总线 |
| `applyRedact()` | 执行属性脱敏 |
| `flush()` | 请求 SDK 刷新 |
| `registerInstrumentations()` | 插件内注册额外 Instrumentation |
| `setUser()` | 更新 `user.id` |
| `setView()` / `onViewCommand()` | 直接操作 View 上下文与命令流，仅供替换内置 View 插件的场景 |

`setView()`、`onViewCommand()`、`onViewChange()`、`notifyActivity()` 和 `onActivity()` 只存在于 Plugin Context，**不在** `BkRumWebInstance` 公开接口上；业务代码应使用 `startView()` / `setViewName()`。

## 创建正确的自定义 Span

```ts
import {
  RUM_SPAN_TYPE,
  buildRumSpanAttributes,
  createPlugin,
} from '@blueking/rum-web';

let teardown = () => {};

const visibilityPlugin = createPlugin({
  name: 'visibility-change',
  init(context) {
    const onVisibilityChange = () => {
      if (!context.isSampled() || !context.isViewActive()) return;
      const occurredAt = Date.now();
      const span = context.startSpan(
        'custom.visibility_change',
        {
          ...buildRumSpanAttributes({
            spanType: RUM_SPAN_TYPE.custom,
          }),
          'document.visibility_state': document.visibilityState,
        },
        { startTime: occurredAt },
      );
      span.end(occurredAt);
    };

    document.addEventListener('visibilitychange', onVisibilityChange);
    teardown = () => document.removeEventListener('visibilitychange', onVisibilityChange);
  },
  shutdown() {
    teardown();
  },
});
```

`context.startSpan()` 会：

- 未采样时返回 NonRecording Span；
- 合并事件时刻的 Runtime Attributes；
- 默认使用 `SpanKind.INTERNAL`；
- 执行 `redactAttributes`；
- 进入统一 Processor 和 `beforeSend`。

自定义 Plugin 负责写入 `span_type` 和有意义的领域字段。事件标识与时间使用 OTLP Span ID 和 start/end；SDK 不会根据 Span Name 自动补齐分类字段。

## 迟到事件与 contextTime

PerformanceObserver 等回调可能延迟，直接传条目自身的相对时间即可：

```ts
const span = context.startSpan('custom.performance_entry', attributes, {
  startTime: entry.startTime,
});
span.end(entry.startTime + entry.duration);
```

`startTime` 接受任意 OpenTelemetry `TimeInput`：epoch 毫秒、`performance.now()` 相对毫秒、`Date` 或 `HrTime`。SDK 按 OpenTelemetry Span 相同的规则（不大于 `performance.now()` 的数字视为相对时间）归一为 epoch 毫秒，同时用于 Span 时间和 Session/View/Action 的历史归属，二者不会错开。相对时间按当前墙钟回推，不使用休眠后可能漂移的 `performance.timeOrigin`。该时刻没有已采样的 Session 时返回 non-recording Span；当时缺失的关联字段不会用当前值补齐。

需要让归属时刻与 Span 时间不同（例如按指标所属 View 的起点归属）时，再显式传入 epoch 毫秒的 `contextTime`。

## 清理副作用

Plugin 必须释放：

- Event Listener
- Performance/Mutation Observer
- Timer / Interval
- 全局 API Patch
- 未结束 Span
- 内部队列和订阅

推荐闭包保存 teardown，不依赖 `this` 动态修改 Plugin 对象：

```ts
const createResizePlugin = () => {
  let teardown = () => {};

  return createPlugin({
    name: 'resize',
    init(context) {
      const listener = () => context.startSpan('custom.resize').end();
      window.addEventListener('resize', listener);
      teardown = () => window.removeEventListener('resize', listener);
    },
    shutdown() {
      teardown();
      teardown = () => {};
    },
  });
};
```

## Consent 与重复初始化

初始 Consent 未授权时 Plugin 不执行 init。运行期流程：

```text
granted     → init
not-granted → shutdown，然后导出已结束的 Span
granted     → 再次 init
```

因此 Plugin 必须允许同一对象经历多次 init/shutdown，不应把“一生只初始化一次”作为假设。每次 init 前应确保上次状态已经清空。

## Instrumentation 行为

SDK 对每个 Instrumentation：

1. 设置私有 `WebTracerProvider`。
2. 如果 `getConfig().enabled` 为 false，则调用 `enable()`。
3. Consent 撤销或 SDK 停止时调用 `disable()`。

撤销授权后再次授权时，SDK 会重新启用它停用过的 Instrumentation。

OpenTelemetry Instrumentation 默认 `enabled: true`，构造时就自行打补丁，早于授权判断。要求授权前完全不打补丁时，构造时传 `{ enabled: false }`，由 SDK 启用。

Instrumentation 创建的 Span 由 `FilteringSpanProcessor.onStart()` 补充缺失的 RUM 上下文。它显式设置的同名属性优先，不会被 Processor 覆盖。

Instrumentation 不需要自己判断采样：Provider 上的 `RumSessionSampler` 在 Session 未采样时让所有 Span 变成 non-recording。但导出条件仍然适用——Instrumentation Span 必须在创建时就处于有效 Session + View 上下文中，否则会在 `onEnd` 被过滤掉。因此在 `start()` 之前或 manual View 尚未建立时产生的第三方 Span 会静默丢弃。

过滤层识别自上报请求时会同时检查 `url.full` 和 `http.url`。标准 OTel HTTP Instrumentation 写的是 `http.url`，所以它对 Collector 自身的请求也能被正确排除，不会形成上报回环。

限制：

- 当前稳定边界只有 Trace；
- SDK 不注册全局 Tracer Provider；
- 不提供 MeterProvider、LoggerProvider、`emitLog()`；
- Instrumentation 私有 attributes 不保证在创建时经过 `redactAttributes`；可用 `tracking.beforeSend` 统一处理顶层 attributes，但该 Hook 看不到 Span Events。扩展自行写入 Event 时必须在写入前完成脱敏。

## Plugin Manager 的错误模型

Plugin init 异常不会让 `start()` 失败，因为 Manager 逐个隔离；但 SDK 建立 Plugin Manager 或全局注册过程的其他异常仍可能使 start 回滚。需要让业务感知 Plugin 初始化失败时，应在插件内部暴露状态或自行上报诊断，不要依赖 `start()` reject。

## 发布扩展前检查

- 是否只在采样有效且有 View 时上报普通 Span；
- 是否使用稳定 Span Name，并让 `traceId + spanId` 唯一标识原始 Span；
- 是否写入正确分类和时间；
- 是否调用 URL/属性脱敏；
- 是否避免覆盖 SDK 保留字段；
- 是否在 shutdown 完整释放；
- 是否能承受 Consent 多次重启；
- 是否与内置 Patch 重复；
- 是否为高频事件设置合理的数据量边界。

公共 Plugin 类型和工厂见[API 参考](./api.md)。
