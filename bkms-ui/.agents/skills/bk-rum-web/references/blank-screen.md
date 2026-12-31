<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 白屏检测

Blank Screen 插件检测主要内容区域是否疑似缺少渲染内容。默认开启；DOM 采样提供证据，View 内的活动、文档就绪和可见性决定检查时机。它不做截图或像素扫描，也不把业务可用性等同于 DOM 存在。

## 状态与事件

采样结果分为四种：

| state     | 含义                                                   |
| --------- | ------------------------------------------------------ |
| `blank`   | 至少 5 个采样点有可解释证据，空白比例达到 threshold    |
| `content` | 有效采样足够，空白比例低于 threshold                   |
| `loading` | 大多数采样点被 loading/skeleton 覆盖，或活动长期未结束 |
| `unknown` | 文档尚未就绪、采样不足、不支持判断的媒体或检测不可用   |

只有稳定窗口中的两次 `blank` 才产生白屏 Error。`loading` 与 `unknown` 是观测状态，不能记为健康，也不计为白屏错误。

每次持续故障生成一个 `blank_screen.id`，只报告一次 `detected`。之后采样恢复为 `content` 时发送 `recovered`，再变白可以生成新故障。View 切换会销毁旧状态，不会把旧 View 的确认或恢复挂到新 View；没有观察到恢复时，不伪造恢复事件。

## 配置

```ts
tracking: {
  blankScreen: {
    rootSelector: '#app',
    threshold: 0.8,
    checkDelay: 1000,
    confirmationDelay: 200,
    maxWait: 10000,
    ignoreSelectors: ['.order-skeleton'],
  },
}
```

| 配置                | 默认      | 含义                                                    |
| ------------------- | --------- | ------------------------------------------------------- |
| `rootSelector`      | `body`    | 检测主要业务内容；节点不存在时回退 body/documentElement |
| `threshold`         | `0.8`     | 有效采样点中的空白比例，限制到 0..1                     |
| `checkDelay`        | `1000ms`  | 最后一次相关活动后的稳定等待                            |
| `confirmationDelay` | `200ms`   | 空白候选的确认间隔；新活动取消候选                      |
| `maxWait`           | `10000ms` | 文档/活动最长等待和低频复检间隔，最小 100ms             |
| `ignoreSelectors`   | `[]`      | 追加到内置 loading 选择器                               |

内置忽略选择器：`[data-loading="true"]`、`[aria-busy="true"]`、`.loading`、`.is-loading`、`.spinner`、`.skeleton`、`.bk-loading`。非法 ignore selector 被忽略；非法 root selector 导致 `unknown/detection_unavailable`。

`tracking.view.excludedActivityUrls` 同样排除不相关的请求和资源活动；不要让长轮询无限阻塞稳定判断。

## MPA、SPA 与检查时机

- 首次文档仍为 `readyState=loading` 时不确认白屏；DOMContentLoaded 后重新等待稳定。超出 maxWait 只报告 `unknown/document_not_ready`，不把尚未返回的正文判成白屏。
- SDK 持续订阅共享活动总线。请求、资源、DOM 变化及错误可触发新检查；首次正常或全被 loading 忽略后不会永久停止。
- 新活动会取消 check/confirmation 候选并重新等待；pending 请求未完成时不能因切回前台而跳过等待。
- 等待超过 maxWait，报告 `loading/activity_timeout` 或文档未知；此时不强行把采样空白转成 Error。
- 没有新活动时也以 maxWait 低频复检，以覆盖 CSS/可见状态变化。连续相同观测状态只报告一次。
- hidden/freeze 取消检查和未确认候选；恢复可见/resume 重新进入相同稳定规则。检测和复检不会通知 Session 用户活动，不给 Session 续期。
- SPA 同 View 内的 query 更新、组件崩溃或内容清空仍可以通过活动触发检查。新 View 则重新建立自己的故障状态。

SDK 只能观察它开始运行之后的活动，不能知道此前未被仪器记录的 pending 请求。关键业务内容是否就绪仍可结合业务信号、框架错误与 View Loading Time 诊断。

## 采样证据与成本边界

对主要内容根节点的可见矩形做 20%、50%、80% 九点采样；根节点缺失或没有尺寸时使用视口。每个点按 `elementsFromPoint()` 从上到下分析：

- 根节点自身的直接文本也可作为内容，通过 Range 判断采样位置是否命中文本。
- 空布局 div/main 不作为内容，嵌套空壳也一样。
- 检查祖先的 display/opacity，避免把透明应用容器内的子元素当成可见内容。
- 不透明的空顶层覆盖会阻止继续使用被遮挡的底层内容；被它挡住的 loading 也不能排除采样。
- 正常加载的图片、文本及常用原生输入控件可以提供内容证据。
- Canvas、iframe、WebGL 容器、SVG、背景图和伪元素等无法可靠判断的内容采用 `unknown`，不直接当健康或空白。
- loading 点不进入有效分母；至少需要 5 个有效点，避免一个空点和八个被忽略点构成白屏结论。

每点最多处理 32 层命中元素、24 层祖先、32 个直接文本节点与 32 个文字矩形。超过可解释范围时保守使用 unknown，不遍历整棵业务 DOM。

这仍是启发式。稀疏页面、复杂裁剪/混合/滤镜、pointer-events 对命中测试的影响、文本与背景同色等不能保证识别。配置 rootSelector 应指向主要业务主体，而不是仅有菜单/导航栏的页面外壳；不要据自动采样单独证明业务不可用。

## 上报协议

| phase         | Span 名                    | span_type |
| ------------- | -------------------------- | --------- |
| `detected`    | `blank_screen.detected`    | `error`   |
| `recovered`   | `blank_screen.recovered`   | `custom`  |
| `observation` | `blank_screen.observation` | `custom`  |

名称统一使用生命周期阶段，判定原因保留在 `blank_screen.reason`，例如 `empty_viewport`、`missing_root`。

所有事件携带公共 Session/View 上下文；时间戳是本次观测时刻，均为瞬时 Span。detected 保留 ERROR Status、`error.source=blank_screen` 和 `blank_screen.reason`，不再生成固定模板的 `error.message`，也不伪造 exception 堆栈。

| 字段                                | 含义                                                                                                                                      |
| ----------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| `blank_screen.phase`                | 生命周期阶段：detected / recovered / observation                                                                                          |
| `blank_screen.state`                | 仅 observation 携带，区分 loading 与 unknown；detected/recovered 的状态由 phase 表达                                                        |
| `blank_screen.trigger`              | view、document_ready、visible 或活动类型                                                                                                  |
| `blank_screen.reason`               | empty_viewport / missing_root，或 loading_visible / insufficient_evidence / activity_timeout / document_not_ready / detection_unavailable |
| `blank_screen.empty_sample_count` | 空白点数 |
| `blank_screen.valid_sample_count`   | 空白与内容证据点数                                                                                                                        |
| `blank_screen.ignored_sample_count` | loading 忽略点数                                                                                                                          |
| `blank_screen.unknown_sample_count` | 无法判断的点数                                                                                                                            |
| `blank_screen.id`                   | 已确认故障及对应恢复共用的关联 ID                                                                                                         |
| `blank_screen.first_detected_at`    | 第一次空白候选的 epoch ms                                                                                                                 |
| `blank_screen.detected_at`          | 二次确认的 epoch ms                                                                                                                       |
| `blank_screen.duration`             | 首次候选到恢复观测的 ms，仅 recovered；包含这期间的后台时间，不代表精确可见故障时长                                                       |

`blank_screen.empty_ratio`、`blank_screen.recovered_at`、`blank_screen.strategy_version` 已停止生成和上报。内部比例和 threshold 判定保持不变；有实际采样数量时，接收端可按 `valid_sample_count > 0 ? empty_sample_count / valid_sample_count : 0` 还原比例。有效点为 0 时的比例 0 只是算法约定，不能当作健康，仍须结合 observation 的 state；采样数量缺失时不补成 0。

恢复观测时间改读 recovered Span 的原生起止时间。`blank_screen.duration` 继续保留，表示 `max(0, 恢复观测时间 - first_detected_at)`；它是持续白屏的观测时长，与该瞬时 Span 自身为 0 的 duration 不同。`first_detected_at`、准确的二次确认时间 `detected_at`、故障 ID 和四项采样数量均保留。

按原因筛选故障时同时限定 `blank_screen.phase=detected`，因为恢复事件也可能携带相同的 `blank_screen.reason`。字段筛选方式见 [Span 名称与字段筛选](./span-protocol.md#span-名称与字段筛选)。

loading/unknown 观测不写入白屏错误计数。恢复事件不增加 Error 数；服务端可以按故障 ID 关联恢复，按 View 聚合故障数量。

## 无法覆盖的启动失败

SDK 和主业务包一起加载且 SDK 尚未执行时，主包下载/执行失败无法由本地白屏插件自报。MPA HTML 本身没有加载 SDK、History 深链接返回错误页面，也有同类盲区。需要独立启动路径、业务启动信号或外部合成探测覆盖，不能靠降低 threshold 解决。
