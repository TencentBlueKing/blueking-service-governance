<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# View、路由与页面稳定时间

View 表示一次可独立分析的页面体验。初始文档加载、SPA 路由、BFCache 恢复、Session 续期和业务手动划分都可以创建新 View。View 是普通 RUM Span 的必要上下文，不能关闭。

## View 类型

| `view.loading_type` | 创建场景 | `span_type` |
| --- | --- | --- |
| `initial_load`      | 起点仍属于当前 Session 的首次文档 View               | `view`      |
| `route_change`      | SPA 路由、手动划分；晚于初始 Session 的首次手动 View | `view`      |
| `bf_cache` | 从 Back/Forward Cache 恢复（手动模式由恢复后的 `startView()` 产生） | `view` |
| `session_renewal` | Session 过期后新 Session 接管当前页面 | `view` |

每个 View 都生成新的 `view.id`。View 的 URL、路由模板、名称和自定义属性作为运行时上下文挂到其间发生的普通 Span。

## 自动路由模式

`tracking.view.tracking` 默认为 `auto`。SDK：

- 启动时创建初始 View；
- 观察 `history.pushState()`、`history.replaceState()`、`popstate` 和 `hashchange`；
- 根据 `routeMode` 判断逻辑路径是否改变；
- query-only 变化不创建 View；
- 指向当前页面真实元素 ID 的 hash 视为页内锚点，不创建 View。

`tracking.view.routeMode`：

| 模式           | 页面边界与默认模板                                                 |
| -------------- | ------------------------------------------------------------------ |
| `auto`（默认） | `#/`、`#!/` 识别为 Hash 路由，其余用 pathname 与锚点启发式         |
| `hash`         | hash 内逻辑路径；忽略 hash 内 query/二级锚点，不受 DOM ID 碰撞影响 |
| `history`      | pathname；fragment 不创建 View                                     |
| `document`     | 不因同文档 URL 变化创建 View；新文档仍创建 initial_load            |

MPA 整页跳转、SPA 首次打开和刷新都是新文档加载；只有同文档导航才使用上述比较规则。整页 query 导航仍创建 initial_load。BFCache 恢复使用 bf_cache，不复用文档下载时间。

同 View 的 URL 变化也会立即更新脱敏后的 `view.url` 和历史上下文，不改变 View ID。query、页内锚点等未改变逻辑路由的变化不单独启动三秒更新，最新 URL 随下一次隐藏/冻结、flush、其他数据更新或 end 提交；请求、错误等事件仍使用发生时的 URL。默认脱敏仍移除 query/hash；Hash 页面身份由逻辑路径生成的 `view.url_template` 和 `view.name` 保留，不能靠放开所有 URL 参数解决页面聚合。

## 手动 View 模式

框架路由希望完全控制边界时：

```ts
const bkRumWeb = new BkRumWeb({
  application: { name: 'order-web' },
  autoStart: false,
  transport: { endpoint: 'https://rum.example.com' },
  tracking: {
    view: { tracking: 'manual' },
  },
});

await bkRumWeb.start();
bkRumWeb.startView({
  name: '订单详情',
  url: location.href,
  attributes: { 'biz.page_owner': 'order-team' },
});
```

`startView()` 保存最新手动路由意图；尚未启动、未授权或没有有效 Session 时不会导出，允许采集后再建立 View。已 shutdown 的实例忽略该调用。手动模式第一次 `startView()` 之前没有有效 View，因此普通 Span 不会导出。

第一个手动 View 只有在文档起点仍属于当前 Session、且实例从构造时起就获准采集时，才记为 `initial_load`，回溯到 `performance.timeOrigin` 并携带导航时间；否则记为 `route_change`，使用当前有效时间，避免起点与 Session 不匹配而漏报。应尽早调用。

手动模式下 BFCache 恢复不会自动创建 View：需要业务在 `pageshow`（`event.persisted === true`）里调用 `startView()`。恢复后第一个仍指向原页面（pathname 与路由 hash 相同）的 View 记为 `bf_cache`，起点是恢复时刻；指向其他页面时记为 `route_change`。

`attributes` 会经过 `redactAttributes`，并删除 SDK 所有保留字段；业务无法通过 View attributes 覆盖 `session.*`、`view.*` 或 `span_type`。

## View 名称和路由模板

默认 `view.url_template` 取当前路由模式的逻辑路径并把数字 ID、UUID、长十六进制段折叠为 `:id`。例如 `/#/orders/42` 默认得到 `/orders/:id`。请求和静态资源仍使用 URL pathname，走独立的 `tracking.request.getUrlTemplate`，不解析为 Hash 页面路由。

`view.name` 是视图名称，`view.url_template` 是路由模板（如 `/orders/:id`）。SDK 优先使用 `startView({ name })` 或 `setViewName()` 设置的名称；未显式设置时，`view.name` 默认取 `view.url_template`。

```ts
tracking: {
  view: {
    getUrlTemplate(url) {
      return new URL(url, location.href).pathname
        .replace(/\/orders\/[^/]+/, '/orders/:id')
        .replace(/\/users\/[^/]+/, '/users/:id');
    },
  },
}
```

`getUrlTemplate()` 应返回低基数、稳定的路由模板。默认实现已经会把数字 ID、UUID 和长十六进制段替换为 `:id`，但它只能按形状猜：纯数字段无法与语义段区分，`/reports/2024/summary` 会被折成 `/reports/:id/summary`。路由规则明确的应用应显式提供模板，不要依赖猜测。

`startView({ urlTemplate: '/orders/:orderId' })` 可以直接使用 Router 的匹配模板，优先于 URL 推断。前序页面也保留旧 View 的显式模板。

运行期可修改名称：

```ts
bkRumWeb.setViewName('订单详情-只读');
```

名称变化不会创建新 View，但会立即更新运行时上下文，并将 View update 纳入 3 秒合并窗口，此后的 Span 使用新名称。传入与当前相同的名称时不触发更新。`autoStart: true` 启动阶段的调用会应用到初始自动 View；其他没有 View 的时刻调用被丢弃。

名称、URL 与业务属性更新从调用时刻生效；历史事件仍使用其发生时的快照。

```ts
rum.setViewContext({ 'biz.page_kind': 'detail' }); // 替换业务 View 属性
rum.setViewContextProperty('biz.order_id', '42'); // 更新一个属性；undefined 删除
const attributes = rum.getViewContext();
rum.addTiming('content.ready'); // 调用时刻相对 View 起点的毫秒
rum.addTiming('data.ready', 240); // 显式提供相对 View 起点的毫秒，不是 epoch
```

业务属性经过脱敏与保留字段过滤；custom timings 同名后一次覆盖，最多 100 个名称。负数、非有限值及未来时间忽略，名称规范为字母/数字/点/下划线/短横线且最多 100 字符。

## URL 与前序页面

- `view.url`：当前 URL，经 `privacy.redactUrl`。
- `view.url_template`：聚合路由模板。
- `view.previous`：前一个原始 URL 经脱敏；初始加载为空字符串。
- `view.previous_url_template`：前一个 URL 的聚合路由模板；初始加载为空字符串。
- `view.referrer`：仅初始自动加载写入并脱敏。

用于路由判断的是原始 URL，写入遥测的是脱敏 URL。自定义 `redactUrl` 不会影响是否切换 View。

## View 生命周期 Span

Span 名使用 `view.name`：

| phase | 触发 |
| --- | --- |
| `start` | 创建 View |
| `update` | Loading Time、名称/属性/timing 变化按 3 秒窗口合并；flush 提交待发送变化；隐藏/冻结及时提交 |
| `end` | 新 View、pagehide、BFCache、Session 过期或 SDK shutdown |

普通变化从第一次变化起等待 3 秒，窗口内只生成一条包含最新状态的快照；后续变化不会重置截止时间。运行时上下文仍从调用时刻生效，不影响请求、错误等事件归属。相同属性值（包括内容相同的数组）、名称、timing 或相同来源的加载耗时不触发更新。

query-only 等未改变逻辑路由的 URL 变化只标记待提交，不单独安排三秒更新；手动模式中逻辑路由已经变化、但尚未调用 `startView()` 时，URL 更新仍进入三秒合并窗口。

`flush()` 会提前提交待发送变化，没有变化时不额外生成 View Span。SDK 不再每 60 秒生成周期快照；单纯时间增长不会触发上报，前台时长仍在内部随实际快照结算，停留时长由快照时间与 View 起点推导。页面隐藏或冻结时及时提交状态快照；恢复可见只记录状态，不额外安排三秒更新，恢复状态随下一次快照提交。结束 View 时，`end` 包含尚未发送的最新字段，并取消旧 View 的更新任务。

每条生命周期 Span 都是瞬时事件，实际生成快照时才在内部递增 `view.version`；该字段对 `beforeSend` 可见，最终 Debug/OTLP 不上报。常见 `view.end_reason`：

- 自动路由的触发源：`pushState`、`replaceState`、`popstate`、`hashchange`
- `manual`
- `bfcache`
- `pagehide`
- `session_expired`
- `shutdown`

服务端按应用、`session.id`、`view.id` 聚合，以 Span `startTime`（OTLP `startTimeUnixNano`）排序，结合 `view.phase` 判断生命周期；重复传输按 `trace_id + span_id`（OTLP `traceId + spanId`）去重，不依赖网络到达顺序。同毫秒同 phase 的多个快照或墙钟回拨时，不保证严格修订先后，不能用 Span ID 代替修订序号。

最终快照不再携带 `view.time_spent`、`view.foreground_time`、`view.is_active`、`view.page_states` 或 `outcome.type`。累计停留时长用快照的 Span 时间减去 `view.started_at`（统一为毫秒）计算，进行状态用 `view.phase` 判断。内部仍维护前台时长与页面状态，供现有检查点流程和 `beforeSend` 使用；它们在最终出口隐藏。接收端无法仅凭剩余字段精确还原前台有效浏览时长。

检查点和 flush 不修改 Session 用户活动时间，也不强制结束 View。没有可靠 end 时，最后检查点只代表已观测时长下界。View 按上述时间与生命周期规则选择快照；Vital 仍上报 `vital.version`，同一指标按最大版本覆盖。不能把多个累计快照相加。

## 初始导航时间

初始 View 尝试从 `PerformanceNavigationTiming` 读取：

| 字段 | 浏览器原值 | 单位 |
| --- | --- | --- |
| `timing.response_start`         | `responseStart`            | 相对 `performance.timeOrigin` 的 ms |
| `timing.dom_interactive`    | `domInteractive`           | 同上                                |
| `timing.dom_content_loaded_event_end` | `domContentLoadedEventEnd` | 同上                                |
| `timing.dom_complete`       | `domComplete`              | 同上                                |
| `timing.load_event_end`         | `loadEventEnd`             | 同上                                |

`timing.dom_interactive` 和 `timing.dom_complete` 由原 `view.dom_interactive`、`view.dom_complete` 改名，仍要求有限且大于 `0`；其余 `timing.*` 保留有限、非负的浏览器原始值，包含 `0`。它们是相对导航起点的时间，不是 epoch 时间戳。两项 DOM 时间的值、单位和各 phase 获取时机不变，旧字段不再生成；最终 View 发送副本也会删除 Hook 写回的旧键。三个重复的 `view.first_byte`、`view.dom_content_loaded`、`view.load_event` 同样不再生成。初始 View 的原始时间点见[遥测字段字典](./telemetry-reference.md#浏览器原始时间点字段)。

## 自动 View Loading Time

`tracking.view.loadingTime` 默认 `true`。SDK 同时等待：

1. 页面活动进入稳定状态；
2. 初始加载的 `window.load` / `loadEventEnd` 可用；
3. BFCache 恢复后的首帧已经渲染（双 `requestAnimationFrame`）。

页面活动包括：

- Fetch/XHR 开始和结束；
- 静态 Resource 完成；
- DOM Mutation；
- `window.open` 等活动总线事件。

页面从 View 创建后先观察 100ms：没有任何页面活动时，活动侧不提供候选值；发生过活动后，所有请求完成且连续 100ms 无新活动即认为稳定。等待没有超时上限，永不结束的请求需要排除。

- 初始加载：只要能取得 `loadEventEnd`，即使前 100ms 没有其他活动，也可生成 Loading Time；最终取 `loadEventEnd` 与页面活动结束耗时的较大值。
- SPA/Session Renewal：只有观察到页面活动时才生成自动 Loading Time，取 View 开始到页面活动结束的耗时。
- BFCache：以 `pageshow` 事件时刻为起点，时间戳不可用时回退到 SDK 处理时刻；即使没有页面活动，也可使用恢复后首帧（双 `requestAnimationFrame`）的耗时作为候选值；有页面活动时，取首帧耗时与页面活动结束耗时的较大值。
- 页面在计算期间变为 hidden：取消自动计算，不上报不可靠结果。
- **创建 View 时页面已经是 hidden：完全不启动自动计算**，之后回到前台也不会补算。后台标签页预加载、`target=_blank` 打开的页面因此常常没有 `view.loading_time`；这类场景需要 `setViewLoadingTime()` 手动确认。

`view.loading_time_source=auto` 表示自动计算。

## 排除长轮询和无关活动

持续连接、埋点和轮询可能让页面永远无法稳定：

```ts
tracking: {
  view: {
    excludedActivityUrls: [
      /\/events\/stream(?:\?|$)/,
      url => new URL(url).pathname === '/health',
    ],
  },
}
```

匹配项支持字符串包含、正则和函数。该配置只决定请求/资源是否延长 View/Action 活动窗口，不等于关闭请求 Span；完全不采集应使用 `tracking.request.excludedUrls`。

DOM 子树可使用导出的 `EXCLUDED_ACTIVITY_MUTATIONS_ATTRIBUTE` 对应属性 `data-bk-excluded-activity-mutations` 标记，使其 Mutation 不延长页面活动。

## 手动覆盖 Loading Time

业务知道真实渲染完成点时：

```ts
await renderAsyncContent();
bkRumWeb.setViewLoadingTime();
```

SDK 计算“调用时刻 - View 开始时间”，取消仍在进行的自动计算，并将变化纳入 update 合并窗口：

- `view.loading_time_source=manual`
- 多次调用以后一次为准；同一 3 秒窗口内的变化只生成一次 update，相同值和来源不重复更新。
- 没有采样有效 View 时忽略。

## BFCache

自动模式中，页面以 `pagehide.persisted=true` 进入 BFCache 时：

1. 结束当前 View，`view.end_reason=bfcache`。
2. 保存旧 View 的名称、URL 和自定义属性。
3. `pageshow.persisted=true` 时创建新的 `bf_cache` View，View 开始时间为 `pageshow` 事件时刻：由 `event.timeStamp` 回推（`Date.now() - (performance.now() - event.timeStamp)`），因此先于 SDK 执行的业务 `pageshow` 回调也计入 Loading Time；`timeStamp` 不可用时退回 SDK 处理时刻。
4. 恢复后首帧渲染且页面活动结束后，将 `view.loading_time` 纳入 `update` 合并窗口；`flush()` 或结束 View 可以提前提交。

冻结时间不会计入旧 View 或恢复后的新 View。如果恢复时 Session 已过期，SDK 等到新 Session 建立后恢复 View，起点不得早于新 Session 的生效时间。已有待执行的恢复命令保留 `bf_cache`；由 Session 生命周期直接重建时标记 `session_renewal`。

以上步骤只适用于自动模式。手动模式需要业务或 Router 集成显式恢复 View（见[手动 View 模式](#手动-view-模式)）；下文 `trackVueRouterViews()` 包含此处理，并避免与 Session 续期重复创建。

## 常见问题

### SPA 只有初始 View

检查路由是否只改变 query；自动模式明确忽略 query-only 变化。需要以 query 区分业务页面时使用手动 View。

### View Loading Time 一直没有出现

检查：

- 页面是否在计算期间进入后台；
- 页面是否完全没有可观察活动；
- 是否有未结束长轮询；
- `tracking.view.loadingTime` 是否为 `false`；
- 是否在手动模式首次 `startView()` 前观察数据。

### View 数量过多

确认是否同时使用自动模式和框架 `startView()`。手动同步路由时必须设 `tracking: 'manual'`。

## 框架来源接入

配置 `tracking.view.source` 可接入现有 Vue Router 3/4/5、React Data Router 或 Angular Router 实例。SDK 自动管理订阅和 View 生命周期，用户无需设置 manual 或调用卸载函数。React 声明式 Router 可用 `createViewSource()` 与 `ReactRouterView` 连接。配置 source 后，请只由该来源划分页面，避免另行调用 startView 重复计数。

完整配置和版本边界见[框架与路由集成](./framework-integration.md)。下面保留已有 Vue 手动辅助函数的接入说明。

## Vue Router 标准接入

`trackVueRouterViews()` 直接接收 Vue Router 实例，不依赖或打包 Vue。Hash 和 HTML5 History 模式使用同一套逻辑路由接口：

```ts
import { BkRumWeb, trackVueRouterViews } from '@blueking/rum-web';
import { createRouter, createWebHashHistory } from 'vue-router';

const router = createRouter({
  history: createWebHashHistory(), // History 模式可换成 createWebHistory()
  routes,
});
const rum = new BkRumWeb({
  application: { name: 'order-web' },
  autoStart: false,
  transport: { endpoint: 'https://rum.example.com' },
  tracking: { view: { tracking: 'manual' } },
});

await rum.start();
const stopTrackingViews = trackVueRouterViews(rum, router);
app.use(router);
app.mount('#app');

// 应用/微前端卸载时，先移除 Router 订阅，再关闭 SDK。
// stopTrackingViews();
// await rum.shutdown();
```

- 必须配置 `tracking.view.tracking='manual'`，否则辅助函数抛出配置错误；它不会在运行时修改 SDK 配置。
- 如果 Router 已完成首次解析，立即以当前路由创建 View；否则等待首次成功的 `afterEach`。
- 取消、守卫拦截、重复等失败导航不创建 View；成功导航只在逻辑 `path` 改变时创建，query-only 和同路径页内 hash 不创建。
- 采用最深匹配记录的参数化路径作为 `view.name`、`view.url_template`，例如 `/orders/:orderId`；未匹配路由回退到默认路径模板。页面 URL 仍由 SDK 按真实地址和隐私规则处理。
- 同一 SDK 与 Router 重复注册复用同一监听和卸载函数；卸载可重复调用。不要再额外写一套 `afterEach(startView)`，否则仍会重复创建 View。
- BFCache 恢复即使没有 `afterEach` 也会重建当前匹配路由的 View，标记为 `bf_cache`；如果 Session 续期已经恢复 View，则跳过重复创建。卸载同时移除恢复监听。
- 导航提交不等于主体内容可用。业务内容完成时仍可调用 `setViewLoadingTime()` 或 `addTiming()`；query/state 本身代表新业务页面时，应改用业务自己的手动 View 集成。

此辅助函数面向 Vue Router 的 `currentRoute.value`/`afterEach` 接口；不自动为 React Router、Nuxt 或 Vue Router 3 提供兼容分支。
