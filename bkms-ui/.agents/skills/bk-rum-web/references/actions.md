<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 用户 Action 与挫败信号

Action 表示一次用户操作及其页面活动观察窗口。SDK 默认自动监听 click，也提供 `reportAction()` 上报瞬时业务动作。自动 Action 才计算 Loading Time、页面活动和挫败信号；时间窗口关联是推断，不保证每个请求或 DOM 变化都由点击直接触发。

## 自动 Action 生命周期

插件在 `window` 上以 capture + passive 监听 `click`，只接收可见页面中的可信事件（`isTrusted=true`），且要求 `event.button === 0`。保留浏览器由键盘激活控件产生的可信 click；右键、中键、脚本派发和隐藏页面中的 click 不创建自动 Action。本实现不使用 pointerdown/pointerup 生命周期。

一次 click 的处理过程：

1. 从 Event 取得真实发生时间和浏览器暴露的 composed target；关闭的 Shadow Root 不保证暴露内部目标。
2. 生成单个 `action.id`，保存当时的 Session/View 上下文和目标快照，包括名称、selector、path、尺寸、位置及命名来源。
3. 注册该 Action 的有效时间区间。Resource、Error、Long Task 按事件发生时间和所属 Session/View 查询全部匹配的 Action，使用 `action.ids` 数组关联。
4. 观察请求、DOM Mutation、Resource 和 `window.open`；错误、长任务和用户行为另用于关联或挫败判断。
5. 点击后 100ms 内出现页面活动时，等待所有跟踪中的请求完成并连续 100ms 无活动；否则以 `no_activity` 结束观察。
6. 最长等待 `maxDuration`，默认 10 秒；View 切换、Session 过期、页面隐藏/退出及 shutdown 也会结束观察。
7. 关闭 Action 的有效区间，停止吸收新区间的事件。已开始请求晚到结束仍保留开始时的关联。
8. 最多再等待到 click 后 1 秒完成 Rage Click 判断。
9. 创建并结束名为 `click` 的 Action Span，点击目标名称写入 `action.target.name`。

上报等待期不会延长 Action 关联窗口。Action 自身的 `action.id` 始终是字符串；子事件仅使用 `action.ids: string[]`，不双写旧 `action.id`。多个窗口重叠时允许多关联。未声明 `span_type` 的通用 OpenTelemetry Span 不自动推测 Action 归属。

## Action 活动

会影响 Loading Time 的活动：

- Fetch/XHR 开始和结束；
- 静态资源完成；
- DOM Mutation；
- `window.open`。

Error 和 Long Task 不延长 Loading Time。通过过滤且关联到 Action 的 Error 可标记 `error_click`。`view.excludedActivityUrls` 命中的请求/资源不参与 Action 活动；带 `data-bk-excluded-activity-mutations` 的节点及后代 Mutation 也被排除。

Span 起止时间只表达动作本身：正常稳定（`activity_end`）时结束于最后一次页面活动；无活动（`no_activity`）为瞬时 Span；达到上限或生命周期中断时结束于截止或中断时刻。尾部 100ms 安静确认只用于关联 Resource/Error/Long Task，不计入 Span 时长。

`action.loading_time` 已停止生成和上报，`beforeSend` 不再自动收到；最终 Action 发送副本也会删除 Hook 写回的旧键。接收端仅在 `span_type=action`、`action.type=click` 且 `action.end_reason=activity_end` 时，将 Span duration 换算为**毫秒**作为页面稳定耗时。OTLP 纳秒时间戳应先精确求差，再除以 1,000,000。没有活动、超时、中断、缺少结束原因或手动 Action 都不按此规则生成加载耗时，也不补成 `0`。

| `action.end_reason` | 含义                 | 接收端页面稳定耗时 |
| ------------------- | -------------------- | --------------------- |
| `activity_end`      | 已出现活动并正常稳定 | 自动 click 使用 Span duration（ms） |
| `no_activity`       | 验证窗口内无页面活动 | 不派生                |
| `timeout`           | 达到 `maxDuration`   | 不派生                |
| `view_change`       | 所属 View 结束或切换 | 不派生                |
| `session_expired`   | 所属 Session 结束    | 不派生                |
| `page_hidden`       | 页面切到后台         | 不派生                |
| `page_exit`         | 页面退出             | 不派生                |
| `shutdown`          | 插件停止             | 不派生                |

## 自动命名

默认配置：

```ts
tracking: {
  action: {
    actionNameAttribute: 'data-bk-action-name',
    maxDuration: 10_000,
    nameCollection: 'text',
  },
}
```

默认 `text` 模式优先从目标元素向上查找指定属性，找不到时继续提取可访问名称和安全 DOM 文本，最后使用目标标签名。`tracking.action` 未设置、为 `true` 或对象中省略 `nameCollection` 时均采用此模式；显式设置 `nameCollection: 'explicit'` 则只查找指定属性，再回退标签名。稳定命名示例：

```html
<button data-bk-action-name="提交订单">提交</button>
```

这次点击的 Span 名为 `click`，目标信息在以下两个属性中。

- `action.target.name=提交订单`
- `action.target.tag=button`

目标名称会合并连续空白、截断到 100 字符。

## 文本命名模式

默认 `nameCollection='text'` 会在没有显式名称时尝试可访问名称及 DOM 文本：先向上查找安全的 `aria-labelledby`、`aria-label`、关联 label、`alt`、`title`，再读取目标的安全文本，最后回退到标签名。SDK 不读取输入值，也不采集 textarea、select、contenteditable 的正文或可编辑内容。

`data-bk-privacy="mask"` 阻止文本及可访问名称采集，仍允许显式业务标签。目标或跨 Shadow 祖先为 `data-bk-privacy="hidden"`、`hidden`，或由 CSS 隐藏时，跳过整个自动 Action。`aria-hidden="true"` 仅限制文本采集，不丢弃可见装饰图标上的点击。mask 子树中的 selector/path 只保留显式业务标签和结构，不携带 ID/test data 属性。键盘激活的 click 不上报鼠标位置。

内部采集仍区分 `explicit`、`accessible_name`、`text` 和 `fallback` 命名来源，但不再生成 `action.name_source` 上报属性。需要只使用业务显式标签时设置 `nameCollection: 'explicit'`；名称、selector 和 path 都受目标隐私规则约束。

## 目标定位与坐标

- `action.target.selector` 优先使用稳定属性、非动态 ID，再回退到结构定位，并验证唯一性；最长 512 字符，单个 DOM/Shadow 根内最多回溯 20 层。无法在上限内定位时省略，不截断成无效 selector。它描述采集时的 DOM，不保证跨版本稳定。Shadow DOM 边界使用 `::shadow` 标记，该标记不是标准 CSS，不能把完整字符串直接传给 `querySelector`。
- `action.target.path` 为事件 `composedPath()` 中 Element 的 selector 数组，顺序从目标到祖先，最多 10 项、总长度最多 2048 字符。它不是 HTML、完整属性或文本内容的快照，不读取任意 dataset 或 href。
- `action.target.width` / `height` 是目标尺寸，`action.position.x` / `y` 是相对目标的点击坐标，单位均为 CSS px，不是屏幕物理像素。
- 这些字段在 click 捕获时读取；目标不可定位或隐私策略不允许时，相应字段可以缺失。关闭的 Shadow Root 内部结构以浏览器实际暴露范围为限。

## Rage Click

满足以下条件时标记 `rage_click`：

- 1 秒内至少三次 click；
- 点击目标是同一个 DOM Element；
- 相邻点击坐标距离不超过 100px；
- 期间没有 scroll 或 selectionchange 中断点击链。

前三次点击仍各自保留独立 Action Span，并带 Rage Click 语义，不合并成一条事件。

## Dead Click

点击后没有页面活动，且没有 input、scroll 或文本选择时，候选为 `dead_click`。以下目标因行为难以可靠判断而排除：

- 带 href 的链接；
- `select`、`textarea`、`canvas`；
- `contenteditable`；
- 文本类 input；
- 指向以上控件的 label。

button、checkbox、radio、range、reset、submit input 仍可判断。

## Error Click

Error 通过采样和 `beforeSend` 等过滤进入 SDK 发送流后，按其 `action.ids` 标记对应 Action 的 `error_click`。被过滤的 Error 不参与判断，也不延长页面活动窗口。关联与挫败判断使用同一组 ID；Error 不要求是 Action Span 的 Trace 子 Span。进入发送流不代表服务端已经成功入库。

## 挫败状态与字段

自动 Action 通过挫败信号和结束原因判断观测结果：

| 条件 | `action.frustration.type` | 含义 |
| ---- | ------------------------- | ---- |
| 无错误、无挫败 | 不写入 | 未观察到挫败，不代表业务成功 |
| 有关联前端错误 | 包含 `error_click` | 错误已通过采样和过滤 |
| Rage/Dead Click | 包含对应的 `rage_click` / `dead_click` | 可与其他信号同时存在 |

关键字段：

- `action.id`
- `action.type=click`
- `action.target.name`
- `action.target.tag`
- `action.target.selector`、`action.target.path`
- `action.target.width` / `height`、`action.position.x` / `y`
- `action.end_reason`
- `action.frustration.type`，按 `rage_click`、`dead_click`、`error_click` 固定顺序的数组

未命中挫败信号时不写 `action.frustration.type`。是否超时或中断应查看 `action.end_reason`。自动点击的 `action.name` 仅在内部和 `beforeSend` 中保留，最终上报通过 `action.target.name` 展示点击目标。完整字段见[遥测字段字典](./telemetry-reference.md#action-字段)。

SDK 不在 Action Span 中写请求数、资源数、错误数或 Long Task 数；服务端通过子事件 `action.ids` 关联 Action 自身的 `action.id` 后派生。

## 手动 Action

```ts
bkRumWeb.reportAction({
  name: '立即支付',
  attributes: {
    'biz.order_type': 'normal',
  },
});
```

它立即创建并结束一个手动 Action Span。

- 新生成独立 `action.id`；
- `action.type=custom`；
- Span 名为 `custom`，业务名称记录为 `action.name=立即支付`；
- `span_type=action`，保留业务传入的 `action.name`；
- 不建立活动窗口；
- 不计算 Loading Time 或挫败信号；
- 不把该 ID 挂到后续请求/错误。

未采样、未授权或没有有效 View 时不会导出。`reportAction()` 未采样时静默返回。当前没有持续型 `startAction` / `stopAction` API，也没有 Rage 分组协议。

## Flush 与页面退出

普通 `flush()` 只发送已经准备好的 Span，不强制终结仍在观察或等待 Rage 判断的 Action。View 切换、页面隐藏、pagehide、Session 过期或 shutdown 按对应原因结束自动 Action；只有正常稳定的动作可按 Span 时长派生稳定耗时。Session 共享结束快照不可用等无法恢复旧边界的情况，遵循 [Session 上下文](./session-context.md) 的保守清理规则。

## 常见问题

### Action 名称只有标签名

默认文本模式下，检查点击目标是否有可提取文字，以及自身或祖先是否设置了 `mask`、`aria-hidden` 或可编辑属性；显式配置 `nameCollection: 'explicit'` 时，没有业务标签也会回退。可为元素或祖先添加 `data-bk-action-name`，或配置其他 `actionNameAttribute`。显式名称的向上查找跨越 Shadow DOM 边界，Web Component 内部元素也能继承宿主上的 data 属性。

### 右键或中键点击没有 Action

预期行为，只有 `event.button === 0` 的主键点击会创建 Action。需要记录其他交互时用 `reportAction()`。

### 点击有请求但没有 action.loading_time

该属性已停报，缺失是正常协议行为。自动 click 仅在 `action.end_reason=activity_end` 时可用 Span duration（ms）得到稳定耗时；其余原因或原因缺失不补 `0`。如未观察到稳定，检查请求是否命中 `view.excludedActivityUrls`、是否在 click 之前已经开始，以及 Action 是否在有效 Session/View 内发生。Span 时长不包含尾部 100ms 确认等待，中断时长不能当作加载完成耗时。

### Dead Click 过多

确认自定义控件是否由普通 `div` 实现但实际承担输入/跳转行为；可让点击产生可观察活动、改用语义化元素，或关闭自动 Action 并使用手动上报。当前配置没有单独关闭某一种挫败信号的选项。
