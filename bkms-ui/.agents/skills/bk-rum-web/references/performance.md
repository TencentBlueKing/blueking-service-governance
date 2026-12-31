<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# Web Vitals 与 Long Task

性能能力把浏览器提供的核心体验指标和主线程阻塞转换为原始 Span。`webVitals` 默认开启；`longTask` 默认关闭。SDK 不创建 Histogram，分布和分位数由服务端从原始值派生。

## Web Vitals 总览

`span_type=vital` 覆盖以下指标，Span 名使用大写指标名：

| 指标 | `vital.metric` | 单位 | 当前采集方式 |
| --- | --- | --- | --- |
| Cumulative Layout Shift | `cls` | 无量纲 | 每个 SDK View 独立计算 session window |
| First Contentful Paint    | `fcp`          | ms     | 原生 Paint Timing observer           |
| Interaction to Next Paint | `inp` | ms | 每个 SDK View 维护交互候选近似 p98 |
| Largest Contentful Paint  | `lcp`          | ms     | 原生 LCP observer 与候选快照          |
| Time to First Byte        | `ttfb`         | ms     | 文档 Navigation Timing              |

SDK 自行管理这些 observer、事件监听和任务；停止采集时会结算已观测值并释放它们，不再依赖第三方 `onFCP/onLCP/onTTFB` 回调的生命周期。浏览器不支持某项 API 时跳过该项，不用 0 伪造支持。

## 公共 Vital 字段

每条 Vital Span 包含：

- `vital.metric`
- `vital.value`
- `vital.id`
- `vital.version`：同一指标快照递增版本
- `span_type=vital`

Vital Span 是瞬时 INTERNAL Span，时间表示指标发生时刻，并限制在所属 View 的起止区间内；发生时刻未知时取观测时刻。Session/View 关联仍使用原归属时间。非法、负数值不报。当前不写 `vital.rating`、`navigationType` Attribute，消费端可按指标阈值评估 `vital.value`。

`vital.version` 继续上报，用于处理跨批次修订与乱序。`vital.scope` 保留在内部和 `beforeSend` 中参与同批快照合并，合并后的最终投影停报，Debug/OTLP 均不携带。`view.loading_type`、`view.url`、`view.name` 继续按现状上报。

当前内置指标的接收端分类规则如下；它是消费侧派生规则，SDK 不新增替代 scope 字段：

| 条件 | 派生作用域 |
| --- | --- |
| `vital.metric=cls/inp` | `view` |
| `vital.metric=fcp/lcp/ttfb` 且 `view.loading_type=initial_load` | `document` |
| `vital.metric=fcp/lcp/ttfb` 且 `view.loading_type=bf_cache` | `activation` |

所需条件缺失、不符合上述组合或属于自定义指标时记为未知，不猜测。版本排序仍使用 `vital.version`，不改用到达顺序。

`vital.id` 在一个作用域中的同一指标上保持稳定；值、归因或业务上下文变化时增加版本。仅 `session.last_activity_time` 推进或上下文对象的键顺序变化不会重发指标；实际修订仍携带当前作用域的上下文。服务端按 `vital.id` 取最大 `vital.version`，**不能把修订值相加，也不能把每次快照当成一个新的页面样本**。重复 flush 没有变化时不重复发；同一 View 替换上下文时删除的业务字段不会在后续指标中残留。没有 `vital.final` 字段。

最终上报前会去除分段、相对时间、CLS 矩形和 DPR 等字段，内部计算与快照签名保持原有行为。这些字段仍可能出现在 `beforeSend` 中；它们的变化也仍可能引起更高版本，即使投影后的业务内容相同。最终 OTLP 不携带 `session.start_time`、`session.last_activity_time`；SDK 的内部会话活动和指标归属状态继续保留。

Session/View 身份固定在原作用域；仍活跃的所属 View 在生成快照前刷新用户、View 名称和业务上下文，结束后冻结最终上下文。文档指标晚于 SPA 导航到达时继续使用已结束初始 View 的上下文，不借用新页面的用户或业务字段。

## FCP、LCP 与 TTFB 的 View 归属

文档初始 FCP/LCP/TTFB 固定关联文档初始 View，内部作用域为 `document`。即使 SPA 首屏重定向发生在第一次 paint 之前，也不会把文档累计值挂到新的 route_change View。缺少合法的文档初始 View 时不向当前 View 补报这些指标。

BFCache 的 `back-forward-cache` 指标绑定本次恢复的 View，内部作用域为 `activation`，也不会随恢复后的 SPA 路由漂移。普通 SPA 导航没有新的文档 Navigation Timing；当前没有开启 Soft Navigation 采集，不能将这些文档指标理解为每次 SPA 路由的 FCP/LCP。

BFCache 恢复时的 FCP/LCP 使用 `pageshow` 后双 `requestAnimationFrame` 近似恢复绘制时间，不代表浏览器重新产生了文档首次绘制；TTFB 为 0。恢复指标按本次 activation 时间匹配恢复 View，View 尚未就绪时先有界暂存。

初始化会恢复保留范围内的 View 历史，再归属浏览器 buffered 条目；首次手动 View 尚未建立时也会有界暂存待关联指标。首次手动 View 建立后可接收文档指标，不能无限追溯已被浏览器或 SDK 裁剪的条目。撤销同意会停止采集，再授权继续当前文档，不会重新制造 `initial_load` 或重复采集该文档的 FCP/LCP/TTFB；重新加载文档仍是新的首屏。

文档 LCP 会保留当前候选，使用独立的约 10 秒普通合并窗口，可在首次交互之前上报；首次可信 click/keydown、页面隐藏或结束会收束观测窗口。显式 shutdown 会先取出已排队条目并导出最后已知候选。FCP/LCP 排除首次隐藏后的首屏绘制；prerender 的文档指标以激活时间为基准。

最终上报的 Attribution 字段：

| 指标 | 字段 |
| --- | --- |
| LCP  | `vital.lcp.url`、`vital.lcp.target` |
| FCP | 无归因字段 |
| TTFB | 当前无独立归因字段 |

LCP URL 经过 `redactUrl`；目标 selector 在观测候选时按 Action 的节点隐私与结构定位规则快照，之后节点移除不会清空已经安全捕获的 selector。无法安全定位时省略，不回退透传原始 DOM ID。

LCP 四段和 TTFB 五段只保留在内部归因中，最终上报时移除：`vital.lcp.time_to_first_byte/resource_load_delay/resource_load_duration/element_render_delay`，以及 `vital.ttfb.waiting_duration/cache_duration/dns_duration/connection_duration/request_duration`。SDK 仍按原方式匹配 LCP 资源和计算非负分段，不改变主指标值和修订行为；接收端不再获得这些阶段的瓶颈分解。

## 每个 View 的 CLS

SDK 不直接使用整页生命周期累计的 web-vitals CLS，而是按 SDK View 重新计算：

- 忽略 `hadRecentInput=true` 的 Layout Shift；
- 相邻 Shift 间隔小于 1 秒且窗口总长小于 5 秒时进入同一 session window；
- 取所有 session window 中累计值最大的一个；
- 数值保留四位小数；
- 浏览器支持 Layout Shift 时，检查点可以发送值为 0 的 CLS；不支持 `layout-shift` 时（如部分 Safari、Firefox 版本）无法测量，不发送 CLS Span，也不伪造 0；
- 归因选取最大累计窗口内最大的单次 Shift；同一窗口后续的小位移不会覆盖主要来源；
- 从该 Shift 的 sources 中按 previous/current 两个矩形的并集面积选择节点，覆盖节点消失等情况；不把两个矩形间的空白算进面积；
- 内部同时记录该 Shift 的相对 View 时间、前后矩形和当时的 DPR；累计最大窗口改变时同步切换归因，最终只输出安全的目标 selector。

CLS 评级参考阈值：

- `<= 0.1`：good
- `<= 0.25`：needs-improvement
- `> 0.25`：poor

最终归因保留 `vital.cls.target_selector`，无法安全定位时省略。不再上报 `vital.cls.time`、`vital.cls.previous_rect.x/y/width/height`、`vital.cls.current_rect.x/y/width/height` 和 `vital.cls.device_pixel_ratio`。内部相对时间仍用于构造 Span 时间，矩形仍用于选择主要位移节点。不输出 `vital.cls.largest_shift_*`。

## 每个 View 的 INP

SDK 将交互计数与慢交互候选分开：

1. 按 interactionId 选择同次交互中 duration 最大的候选；归因额外合并同交互，以及渲染时刻落在固定参考帧 ±8ms 内的条目，取最早输入/处理开始与最晚处理结束。
2. duration 上限保护为 60,000ms；三段耗时共用这个值对应的终点并裁剪处理区间，保证非负且总和等于上报值。模态对话框等导致 processingEnd 超出绘制终点时也遵守此约束。
3. 保留当前 View 最慢的 10 个候选。
4. 候选 observer 的 durationThreshold 为 40ms，并用 first-input 覆盖第一次较快交互。
5. 独立低阈值 observer（配置 durationThreshold=0，实际分辨率受浏览器约束）维护 interactionId 范围，避免只有慢候选参与计数；原生 interactionCount 可用时优先结合它，View 结束冻结原生边界并校正跨边界迟到交互。
6. 取排序候选中接近 p98 的位置，而不是简单最大值。
7. 无交互或 API 不支持时不发 INP；已收到归属当前 View、带有效 interactionId 的条目但尚无候选时可发 0，之后迟到候选以更高版本修订。它不是“未支持”的替代值。

仅覆盖物理文档起点的 View（内部 `relativeStartedAt === 0`）允许在没有自身有效条目时，凭原生交互计数大于 0 回退为 INP=0；首次手动 View 若回溯到该起点也适用。起点非零的 View 仍需要自身有效条目，不能仅凭原生计数差值补零；旧 View 中开始、跨边界才完成的交互可能让该差值增长，不能据此认定新 View 发生了交互。

INP 评级参考阈值：

- `<= 200ms`：good
- `<= 500ms`：needs-improvement
- `> 500ms`：poor

最终上报的 Attribution：

- `vital.inp.interaction_target`
- `vital.inp.interaction_type`
- `vital.inp.target_selector`

`vital.inp.time`、`vital.inp.input_delay`、`vital.inp.processing_duration`、`vital.inp.presentation_delay` 保留在内部归因，最终上报时移除；Span 时间仍取内部候选分组的输入发生时刻。

同一 observer 批次先完成处理区间分组，再裁剪分组状态；较短条目也能补全保留候选的处理阶段。跨批次只保留与最慢 10 个候选相关的分组，内存不随交互总数增长。

Target 采用 Action 的显式命名模式：显式 Action 名称或标签回退，不自动采集整段 DOM 文本；selector 使用同一节点隐私策略。可信输入发生时先捕获经过隐私处理的字符串，快照匹配有效期为 10 秒，缓存最多 100 项；条目到达时按事件类型和时间匹配，用于目标已被路由卸载的情况。匹配到“禁止采集”结果时不会回退读取 DOM，定位歧义或信息不足时允许缺失。计数降级仍基于 interactionId 间隔估算，受浏览器实现和可交付条目限制，并非精确的业务点击计数。

## SPA 语义

FCP、LCP、TTFB 使用文档/恢复作用域；CLS 和 INP 的内部作用域为 `view`。同 ID 的名称或上下文修改不清空指标；新 View 创建时关闭旧 View 的时间区间，开始新的累计。

View 另存与 `PerformanceEntry.startTime` 同一时钟的相对起止时间，用于条目归属和 CLS/INP 的相对时间；epoch 时间保留给 Session 上下文和 OTLP 时间戳。系统墙钟调整不会直接移动性能条目的 View 边界。Hash、History 和手动 SPA View 使用同样的区间规则；MPA 新文档重新开始文档指标。

结束 View 的 CLS/INP 状态最多接受 5 分钟内到达的条目，并限制总保留状态最多 100 个；过期状态在后续处理时裁剪。条目按 startTime 落入的 View 半开区间归属，迟到修订保持原 Session/View，超出保留范围的条目不改挂当前 View。

`flush()`、hidden、freeze、View 边界和显式 shutdown 会先读取 observer 已排队条目，再生成有变化的快照；结束 View 的迟到条目到达后也会更新快照。普通 flush/hidden 不结束 View、不为 Session 续期。shutdown 结算后才关闭回调；它无法等待尚未由浏览器产生的未来条目，也不保证系统强杀前一定发送成功。

活跃及已结束 View 的 CLS/INP 共用约 30 秒的普通合并窗口；从首次待处理变化开始计时，后续变化不会推迟截止时间。支持 Layout Shift 时，新建或恢复出的活跃 View 也会安排一次初始检查，没有位移时可得到 CLS=0；之后不持续轮询。observer 持续处理条目，窗口到期时读取两个指标的最新值、归因和上下文；无变化不生成新版本，也不会因时间增长持续生成快照。LCP 候选使用独立的约 10 秒普通窗口，其到期不会提前发布 CLS/INP。

同一 View 内，仅改变普通 URL 或 hash 路由的查询参数、`network.effective_type`、`network.connection.type`、`action.id`、`action.ids` 或 `session.last_activity_time` 时，下一次检查会跳过已有的 CLS/INP。实际生成新版本时，Span 仍携带所属 View 当前的已脱敏 URL 和网络类型。

指标值、主要位移或交互的发生时刻与目标、路由路径、View 名称、用户和业务属性变化仍可产生修订。例如，INP 耗时仍是 264 ms，但选中的交互从一次点击换到另一次点击，SDK 会保留新的发生时刻和归因。如需让筛选条件参与指标修订，可用 `setViewContextProperty` 将它作为显式业务属性。

迟到条目仍按原 View 合并；保留期或容量到期时，先提交已经接收但尚未发送的修订，再释放状态。`flush`、hidden、freeze、View 边界与 shutdown 会绕过普通窗口，立即结算已观测值；重复结算无变化时不生成新版本。检查点不算用户活动。浏览器后台节流可能延迟任务，网络发送还遵循导出器批处理，30 秒和 10 秒均不是服务端可见时间保证。

同一次 export 中，相同应用、Session、View、内部 `vital.scope`、`vital.metric` 和 `vital.id` 的完整快照只发送最大 `vital.version`；新版本整体替换旧版本，保留最新归因及上下文删除语义。INP 可能下降，因此不按最大数值合并。合并发生在 `beforeSend` 和脱敏之后，各版本仍先执行 Hook；缺少有效身份或版本的记录保留原导出行为。随后投影移除 `vital.scope`，不改变上述合并身份。它不跨 export 批次去重，也不改变 simple 模式逐条发送；接收端仍需按版本合并。详见[传输与批处理](./transport-sampling.md)。

字段精简在上述合并之后执行，Debug 与 OTLP 读取同一份投影结果。Hook 删除或改写版本、作用域、身份时，SDK 继续使用 Hook 后的字段判断是否能合并；出口不会恢复被 Hook 删除的内容。

当前不提供 Soft Navigation 指标、自定义 duration vital 或自动将 INP 关联到 LoAF 脚本根因；下面的 Long Task/LoAF 是独立采集能力。

## Long Task 启用

```ts
tracking: {
  longTask: {
    threshold: 50,
    maxScripts: 64,
  },
}
```

阈值默认为 50ms；有效的非负有限值生效，非法值回退 50。浏览器 Performance API 通常本身只产生超过 50ms 的 Entry，把阈值设得更低不保证获得更多数据。

## API 选择与降级

插件按优先级只观察一种 Entry：

1. 浏览器支持 `long-animation-frame`：使用 LoAF。
2. 否则支持 `longtask`：使用 Legacy Long Tasks。
3. 都不支持：跳过插件，不抛业务异常。

不会同时观察两种 API，因此不产生重复 Span。初始化时 buffered entries 先合并到下一个宏任务处理，等待 Session/View 上下文就绪。

同一 SDK 重建插件时不会再次消费同一个 Entry；撤销授权后重新采集只接受新采集边界之后的条目，不回放未授权期间的历史。`flush()`、View/Session 边界排空和 shutdown 会读取 observer 已排队的条目；shutdown 排空后再断开观察。

## Long Task Span

每条合格 Entry 生成 `span_type=long_task` 的 INTERNAL Span。Span 名使用 `long_task.entry_type`，持续时间等于浏览器 Entry duration：

- `long_task.entry_type=long-animation-frame|long-task`
- LoAF 原生 `long_task.blocking_duration`
- LoAF 的 `long_task.first_ui_event_timestamp`
- LoAF 的 `long_task.render_start`
- LoAF 的 `long_task.style_and_layout_start`

Span 按 `entry.startTime` 查找当时的 Session/View 和时钟锚点，避免系统时钟调整或迟到交付把条目挂到错误页面；找不到保留上下文时丢弃。结束时间加上 `entry.duration`，不另写 `long_task.duration`。Action 也按发生时间关联，不因 Long Task 延长加载窗口。

`long_task.id` 已停止生成和上报，`beforeSend` 不再自动收到，最终 Long Task 发送副本也会删除 Hook 写回的旧键。使用原生 `trace_id + span_id`（OTLP `traceId + spanId`）识别和去重这条长任务；脚本与 attribution Event 保持嵌套在所属 Span 内，不需要独立的 Long Task ID。

不再生成 `long_task.name`、`long_task.script_count`、`long_task.dropped_script_count`。内部 `long_task.start_time` 在最终上报时移除，Span 原生起止时间保留。剩余 `first_ui_event_timestamp/render_start/style_and_layout_start` 仍是文档 Performance Timeline 相对时间；不能直接减去 epoch Span 起点，缺少文档时钟锚点时也不能只靠该条 Span 还原帧内偏移。

该 Span 也会通知 Action Activity，使活动中的 Action 能关联此 Long Task。

## LoAF 脚本 Event

LoAF 保留的脚本写为 `long_task.script` Span Event：

- `long_task.script.duration`
- `long_task.script.execution_start`
- `long_task.script.forced_style_and_layout_duration`
- `long_task.script.invoker`
- `long_task.script.invoker_type`
- `long_task.script.pause_duration`
- `long_task.script.source_char_position`
- `long_task.script.source_function_name`
- `long_task.script.source_url`，经过 URL 脱敏
- `long_task.script.window_attribution`

Event 时间使用 `Span 开始时间 + script.startTime - entry.startTime`，与所属帧共用时钟锚点。

每帧按耗时优先选取最多 `maxScripts` 个脚本，默认 64、上限 128、允许 0；然后按开始时间排序写 Event。脱敏后单个字符串最多 4096 字符。预算仍按内部 attributes 的 JSON 累计不超过 32 KiB（UTF-8）执行，包括内部 `long_task.script.start_time` 与截断时的 `long_task.script.truncated=true`，避免改变脚本入选边界；这不是最终 OTLP 请求大小上限。最终上报前移除这两个属性，Event 原生时间和脚本裁剪保持原有行为。

接收端不再获得原始脚本总数、丢弃数量和截断标记；帧总耗时和 blocking duration 不受明细裁剪影响，不能将已上报 Event 数当作原始脚本数。

## Legacy Attribution Event

Legacy Long Tasks 的每条 attribution 写为 `long_task.attribution` Span Event：

- `long_task.attribution.container_id`
- `long_task.attribution.container_name`
- `long_task.attribution.container_src`，经过 URL 脱敏
- `long_task.attribution.container_type`
- `long_task.attribution.name`

归因 Event 保持浏览器提供的顺序，不再生成 `long_task.attribution.index`。Legacy API 不提供可靠 blocking duration，SDK不会从总 duration 猜测。

## 成本与隐私

Long Task 会为每个 Entry 建 Span，并可能附带多个脚本 Event；在主线程问题严重的应用中数据量可观。建议结合 Session 采样开启。

脚本 URL、函数名、Invoker 和 DOM target 可能暴露内部路径或业务命名。`source_url` 和 `container_src` 会走 `redactUrl`；`invoker` 可能包含 URL，但不经过它。所有 Long Task Event attributes 在写入前还会经过 `redactAttributes`。`tracking.beforeSend(event, context)` 可修改 events 导出副本，并通过 `context.type='long_task'`、`context.performanceEntry` 同步检查原始条目；原始对象不会自动上传，Hook 修改的导出属性仍会再次脱敏。

## 常见问题

### 没有 Long Task 数据

在控制台检查 `PerformanceObserver.supportedEntryTypes`。不支持两种 API时是正常降级；还要确认插件已开启、Session 被采样、存在有效 View、Entry duration 达到阈值。

### 查看当前 CLS/INP

调用 `await bkRumWeb.flush()` 可以生成当前指标检查点，不需要切换 View 或关闭 SDK。检索时按 `vital.id` 选择最大版本；检查点之后仍可能出现同一 View 的指标修订。

完整字段见[遥测字段字典](./telemetry-reference.md#web-vitals-字段)和[Long Task 字段](./telemetry-reference.md#long-task-字段)。
