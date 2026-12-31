<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 生产接入指南

生产接入的目标不只是“有数据”，而是数据边界正确、基数可控、容量可估算、跨域链路稳定，并且出现故障时不影响业务页面。

## 推荐基线

```ts
import { BkRumWeb } from '@blueking/rum-web';

export const rum = new BkRumWeb({
  application: {
    name: 'order-center',
    environment: 'production',
    version: window.__APP_VERSION__,
  },
  transport: {
    endpoint: 'https://rum-collector.example.com',
    token: window.__RUM_WRITE_TOKEN__,
    processor: 'batch',
    timeoutMillis: 10_000,
  },
  session: {
    sampleRate: 0.2,
  },
  tracking: {
    view: {
      getUrlTemplate(rawUrl) {
        return new URL(rawUrl, location.href).pathname
          .replace(/\/orders\/[^/]+/g, '/orders/:id')
          .replace(/\/users\/[^/]+/g, '/users/:id');
      },
      excludedActivityUrls: [/\/events\/stream(?:\?|$)/, /\/analytics(?:\?|$)/],
    },
    request: {
      excludedUrls: [/\/health(?:\?|$)/],
      allowedTracingUrls: [rawUrl => new URL(rawUrl, location.href).origin === 'https://api.example.com'],
    },
    blankScreen: {
      rootSelector: '#app',
    },
  },
  privacy: {
    redactUrl(rawUrl) {
      if (!rawUrl) return rawUrl;
      const url = new URL(rawUrl, location.href);
      url.username = '';
      url.password = '';
      url.search = '';
      url.hash = '';
      url.pathname = url.pathname.replace(/\/orders\/[^/]+/g, '/orders/:id').replace(/\/users\/[^/]+/g, '/users/:id');
      return url.href;
    },
    redactAttributes(attributes) {
      const next = { ...attributes };
      delete next['biz.secret'];
      return next;
    },
  },
});
```

这只是结构基线，不能直接替代本应用的 URL、身份、隐私和容量评审。

## 1. 确定应用身份

建议：

- `application.name`：一个部署单元或前端产品的稳定名；
- `environment`：`production`、`staging` 等有限枚举；
- `version`：能映射到静态资源和 source map 的构建版本。

不要把租户、用户、主机、运行时间拼到这些 Resource 字段中。需要租户维度时使用经过评审的低基数自定义属性，并由服务端做权限隔离。

## 2. 估算采样与数据量

Session 采样率控制整体数据量。粗略估算：

```text
日 Span 量 ≈ 日 Session 数 × sampleRate × 采样 Session 的平均 Span 数
```

平均 Span 数受页面数、请求/资源数、错误、Vital、Action，以及 Long Task/CSP/WebSocket 开关影响。建议先在灰度环境或少量流量以 `sampleRate: 1` 测量，再回推生产比例。

采样策略注意：

- 同一 Session 采样决定稳定，适合还原完整用户旅程；
- 不支持按单一错误事件强制保留；
- 采样决定按当前页面配置的 `sampleRate` 与 `session.id` 计算：发布新采样率后，仍在有效期内的 Session 在新页面加载时会按新比例重新决定；
- 服务端不能用已采样原始条数直接当全量用户数，必须结合采样率建模。

## 3. 控制路由和事件基数

必须排查：

- `view.url_template` 是否含订单 ID、用户 ID、UUID；
- custom/action name 是否拼业务 ID；
- 自定义属性是否包含时间戳、随机值、整条 URL；
- error message 是否因为动态值导致无限分组。

SDK 不在浏览器做错误指纹。服务端应基于 stack/message 归一规则生成 error group，同时保留原始事件供诊断。

## 4. 配置隐私边界

至少审查：

- URL path/query/fragment；
- `user.id`；
- Error message 和 stack；
- Action 显式名称或 DOM 文本；
- CSP `original_policy`；
- Long Task source URL/function；
- View/Custom/Request Hook 添加的业务字段；
- 持久 Device ID 和 localStorage。

默认 URL 会删除 query/hash，但 path 不会模板化。完整边界见[隐私、Consent 与字段治理](./privacy.md)。

`tracking.beforeSend` 可修改 attributes、events、links 和 status 导出副本；Exception/cause 的 message/stacktrace 与 Status message 均可通过隐私 Hook 清洗。Hook 修改后会再次脱敏，但业务仍应避免在异常内容中写入密钥和个人信息。

初始 `trackingConsent: 'not-granted'` 不等于“构造时完全不读取浏览器信息”。只要 `tracking.device !== false`，构造实例仍会读取 Device Resource 快照，但不会发送；要求授权前零读取时，应延迟到授权后再 `new BkRumWeb()`。

## 5. 配置 Collector 与 CORS

验证真实浏览器请求，而不是只用 curl：

```text
POST <endpoint>/v1/rum
Content-Type: application/json
Authorization: Bearer ...
```

Collector 要求：

- OPTIONS 和 POST CORS 正确；
- body limit 能容纳 batch；
- 只接受受限 RUM 写入 token；
- 2xx 表示整批成功；
- 限流用 429/503 和合理 `Retry-After`；
- 能处理 OTLP JSON 的 `resourceSpans/scopeSpans/spans`；
- 对 tenant、service.name、environment 做校验；
- 具备服务端二次脱敏。

## 6. 谨慎开启 traceparent

默认不向任何业务请求注入，包括同源。只允许自有、已完成 CORS 和追踪评审的 API：

```ts
allowedTracingUrls: [
  rawUrl => {
    const url = new URL(rawUrl, location.href);
    return url.origin === 'https://api.example.com' && url.pathname.startsWith('/v2/');
  },
];
```

不要使用宽泛 `/./` 或所有 URL，避免向第三方发送 Trace ID，也避免触发额外预检。API 端必须允许 `traceparent` header，并正确接续 W3C Trace Context。

每个命中白名单的请求都会生成一条独立的后端 Trace，因此后端 Trace 数量约等于被注入的请求数。评估后端存储与采样容量时按这个量级估算，必要时在服务端做二次采样。

## 7. 排除长活动与噪声

两类配置语义不同：

- `request.excludedUrls`：匹配的 Fetch/XHR 不采集、不注入、不计入活动；
- `view.excludedActivityUrls`：仍采集请求，但不让它延长 View loading time。

长轮询、流式 Fetch、埋点上报通常使用第二类；健康检查、明确无诊断价值的高频请求可使用第一类。

## 8. 校准白屏和 Action

白屏：

- SPA 设置真实 root；
- 骨架/loading selector 是否合理；
- Canvas/iframe 页面是否适合九点 DOM 采样；
- 在弱网和首屏延迟场景验证误报。

Action：

- 默认 `text` 自动提取安全文本；只需显式业务标签时设置 `explicit`；
- 关键按钮添加稳定 `data-bk-action-name`；
- 不在显式名称中放用户或订单信息；
- 将 rage/dead/error click 当启发式信号，不当业务失败真值。

## 9. 控制可选高成本能力

默认关闭项应按问题启用：

| 能力 | 适合场景 | 主要风险 |
| --- | --- | --- |
| Long Task | 主线程卡顿和脚本归因 | 事件量、脚本 URL/函数信息 |
| CSP | 安全策略诊断 | `original_policy`、高频 violation |
| WebSocket | 连接失败/断开分析 | 全局 Proxy、长连接生命周期 |

先小流量评估平均每 Session 增量，再扩大采样。

## 10. 单实例与加载顺序

同一 window 只初始化一个实例，因为 SDK 会监听或 patch 全局能力。微前端应由主应用持有并向子应用暴露受控 API。

初始化越早，越能捕获首屏 navigation、资源和错误；但必须确保：

- endpoint/token 已可用；
- Consent 状态正确；
- `blankScreen.rootSelector` 已存在或会在检查前出现；
- 扩展已在 start 前注册。

构造后同步发出的 Fetch/XHR 不会被采集，需要覆盖它们时先 `await rum.start()` 再发请求。需要等待运行配置时使用 `autoStart: false`。

## 11. 业务故障隔离

SDK 设计为：

- 单个插件 init 失败不阻断其他插件；
- 非 debug 模式尽量不污染业务 Console；
- exporter 失败不会让业务 Fetch/XHR 失败；
- unsupported Performance API 时跳过对应能力。

但自定义 Hook/插件仍是业务代码：必须快速、同步、无副作用，不应发网络请求或抛异常。上线前对 `redactUrl`、`redactAttributes`、`getUrlTemplate`、两个 `beforeSend` 做异常与性能测试。

## 12. 灰度验收

建议按以下顺序：

1. 测试环境 sampleRate 1，验证所有默认 Span；
2. 检查实际 OTLP JSON 的敏感字段；
3. 验证跨域 Collector、鉴权、429/503；
4. 验证 SPA route、BFCache、手动/自动 View 无重复；
5. 弱网、后台、关闭页面时验证尽力 flush；
6. 观察平均 Span/Session、batch body、错误率和队列丢弃；
7. 1% 或内部用户灰度；
8. 调整 sampleRate/排除项；
9. 扩大流量并配置服务端监控告警。

## 13. 服务端建模验收

服务端需要理解：

- Session/View 生命周期通过多条 Span 表达，以 `session.phase`、`view.phase` 判断阶段；View 按应用、`session.id`、`view.id` 聚合，按 Span `startTime` 排序，重复传输用 `trace_id + span_id`（OTLP `traceId + spanId`）去重；
- `view.version` 仅内部及 `beforeSend` 可见，最终 Debug/OTLP 不上报；同毫秒同 phase 或墙钟回拨时，不保证严格修订先后。`vital.version` 仍上报，指标修订继续按最大版本覆盖；
- Action 自身为单值 `action.id`，Resource/Error/Long Task 用 `action.ids` 数组关联；服务端需按数组展开和去重派生 count，客户端不双写旧字段；
- `vital.value` 是原始指标；分位数服务端计算；
- `vital.scope` 合并后停报；当前内置 CLS/INP 按 view 分类，FCP/LCP/TTFB 根据仍上报的 `view.loading_type=initial_load/bf_cache` 分为 document/activation，条件缺失、不符合组合或自定义指标记为未知；
- `action.loading_time` 已停报，自动 click 仅在 `action.end_reason=activity_end` 时由 Span duration（ms）派生稳定耗时，其他原因或原因缺失不补 `0`；
- `long_task.id` 已停报，使用原生 `trace_id + span_id` 识别 Long Task，嵌套 Event 的归属不变；
- Resource 七阶段的 `start/duration` 派生字段已停报，接收端从 `timing.*` 计算；仅使用浏览器可见且有效的时间点，缺失或被隐藏的 `0` 不补成耗时；
- IP/geo、错误指纹、聚合数不是 SDK 字段；
- 事件时间直接使用 OTLP envelope 的 `startTimeUnixNano/endTimeUnixNano` 纳秒字符串；

字段级规则见[遥测字段字典](./telemetry-reference.md)。

## 上线清单

- [ ] 单实例、初始化位置明确
- [ ] application name/environment/version 稳定
- [ ] endpoint 最终为 `/v1/rum` 且 CORS 通过
- [ ] token 最小权限，可轮换
- [ ] sampleRate 有容量依据
- [ ] 动态路由已分组、URL 已脱敏
- [ ] user/action/error/custom 字段完成隐私评审
- [ ] traceparent 只对明确 API 白名单开启
- [ ] 流式/长轮询不延长 View loading
- [ ] 白屏 root 和阈值经过真实页面验证
- [ ] 可选高成本插件按需启用
- [ ] Collector 有二次校验、服务端聚合和告警
- [ ] 有版本回滚和关闭 `enabled`/采样的应急开关
