<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 快速上手

本页用最少步骤完成安装、上报验证和第一个生产前配置。开始前需要一个接受 OTLP/HTTP JSON Trace 的 Collector 根地址；SDK 会固定请求 `<endpoint>/v1/rum`。也可以先安装自带 Skill，让 Cursor、Claude Code 或 Codex 按项目生成配置，见[用 AI 接入](/ai-setup)。

## 1. 安装

```bash
pnpm add @blueking/rum-web
```

也可以使用 npm 或 yarn。SDK 的 ESM 构建把 OpenTelemetry 依赖视为 package dependencies，由应用构建工具解析。

## 2. 最小初始化

在前端应用唯一入口创建一个实例：

```ts
// rum.ts
import { BkRumWeb } from '@blueking/rum-web';

export const rum = new BkRumWeb({
  application: {
    name: 'order-center',
  },
  transport: {
    endpoint: 'https://rum-collector.example.com',
  },
});
```

只有两个必填字段：

- `application.name`：稳定、低基数的应用名；
- `transport.endpoint`：上报根地址，不能为空。

构造后默认自动启动。最终请求：

```text
POST https://rum-collector.example.com/v1/rum
Content-Type: application/json
```

不要把 `/v1/rum` 写进 endpoint，否则会重复追加。

## 3. 验证接入

打开浏览器 DevTools：

1. Network 过滤 `v1/rum`；
2. 等待默认 batch 调度，或执行 `await rum.flush()`；
3. 确认 POST 返回 2xx；
4. 确认请求体顶层包含 `resourceSpans`；
5. 确认 Resource attributes 有 `service.name`，业务 Span 的 attributes 有 `session.id` 和 `view.id`。

联调阶段可以显式启动并打开调试：

```ts
export const rum = new BkRumWeb({
  application: { name: 'order-center' },
  transport: {
    endpoint: 'https://rum-collector.example.com',
    processor: 'simple',
  },
  session: { sampleRate: 1 },
  debug: true,
  autoStart: false,
});

await rum.start();
```

控制台会在 exporter 前打印 `[bk-rum-web][rum]` Span。验证完成后生产环境应恢复 `processor: 'batch'`。

## 4. 添加应用版本和鉴权

```ts
export const rum = new BkRumWeb({
  application: {
    name: 'order-center',
    environment: 'production',
    version: '2026.07.21',
  },
  transport: {
    endpoint: 'https://rum-collector.example.com',
    token: window.__RUM_WRITE_TOKEN__,
  },
});
```

`token` 会生成：

```text
Authorization: Bearer <token>
```

浏览器凭证对页面用户可见，必须是仅允许 RUM 写入的受限 token。自定义 header、重试、CORS 和 batch 规则见[上报协议、批处理与采样](./transport-sampling.md)。

## 5. 配置 Session 采样

```ts
session: {
  sampleRate: 0.2,
}
```

这是 Session 级稳定采样：同一 Session 要么全部采集，要么全部不导出，而不是每个 Span 随机抽样。默认值为 `1`。

测试手动事件时先保持 `1`；生产采样率根据访问量、每会话事件数和 Collector 容量评估。

## 6. 治理动态路由

默认规则会把 pathname 里的数字 ID、UUID 和长十六进制段折叠为 `:id`，因此 `/orders/1001` 与 `/orders/1002` 会归到同一个 `/orders/:id`。代价是纯数字段无法与语义段区分，`/reports/2024/summary` 也会变成 `/reports/:id/summary`。需要精确模板时自行覆盖：

```ts
tracking: {
  view: {
    getUrlTemplate(rawUrl) {
      const path = new URL(rawUrl, location.href).pathname;
      return path
        .replace(/\/orders\/[^/]+/g, '/orders/:id')
        .replace(/\/users\/[^/]+/g, '/users/:id');
    },
  },
}
```

这只治理聚合基数，不会清洗 `view.url`。URL 隐私需要另外配置 `privacy.redactUrl`。

## 7. 关联登录用户

```ts
rum.setUser({ id: 'internal-stable-id' });

// 登出
rum.setUser({ id: undefined });
```

也可以在构造时设置：

```ts
context: {
  user: { id: window.__USER__?.rumId },
}
```

SDK 原样透传 `user.id`，不会 hash。不要直接发送手机号、邮箱或可枚举的敏感账号标识。

需要先弹同意再采集时，不要依赖默认 `trackingConsent: 'granted'`：

```ts
const rum = new BkRumWeb({
  application: { name: 'order-center' },
  transport: { endpoint: 'https://rum-collector.example.com' },
  privacy: { trackingConsent: 'not-granted' },
});

async function onConsentGranted() {
  await rum.setTrackingConsent('granted');
}
```

默认 Consent 仍会在构造期读取 Device Resource（UA、设备类型）。若授权前不能读取设备信息，应推迟整个 `new BkRumWeb()`。完整边界见[隐私、Consent 与字段治理](./privacy.md)。

## 8. 手动上报业务事件

手动 Action：

```ts
rum.reportAction({
  name: 'submit-order',
  attributes: {
    'biz.order.channel': 'web',
  },
});
```

自定义事件：

```ts
rum.reportCustomEvent({
  name: 'checkout_completed',
  attributes: {
    'biz.payment.method': 'card',
  },
});
```

带错误：

```ts
rum.reportCustomEvent({
  name: 'checkout_failed',
  error: new Error('payment rejected'),
});
```

名称必须低基数，不要拼 ID 或用户输入。未命中 Session 采样时这些调用被静默丢弃。

手动事件不会在 SDK 启动期间排队。若首个事件的交付时序重要，请在 `await rum.start()` 完成后调用；manual View 还必须先 `startView()`。默认异步 autoStart 更适合不依赖“构造后立即上报”的自动采集场景。

## 9. CDN 接入

```html
<script src="https://unpkg.com/@blueking/rum-web@0.1.0/dist/bk-rum-web.global.js"></script>
<script>
  window.rum = new window.BkRumWeb({
    application: {
      name: 'legacy-portal',
      environment: 'production',
    },
    transport: {
      endpoint: 'https://rum-collector.example.com',
      token: window.__RUM_WRITE_TOKEN__,
    },
  });
</script>
```

生产 CDN 地址应固定 npm package 版本并使用你们认可的 CDN/SRI 策略，不要长期跟随 latest。全局 bundle 包含所需依赖，公开类名是 `window.BkRumWeb`。

CDN 入口**只暴露**这个类（以及 `export default`），不能像 ESM 那样从包里具名导入 `createXxxPlugin`、`RUM_ATTRIBUTES` 或 TypeScript 类型。需要插件工厂或 schema 常量时请走 npm ESM 构建。

## 默认会采集什么

最小配置默认开启：

- Session 与 View 生命周期；
- Fetch/XHR 和静态资源；
- JS、Promise、资源加载错误；
- CLS、FCP、INP、LCP、TTFB；
- 点击 Action 与挫败信号；
- 白屏检测；
- 设备、浏览器、屏幕和可用网络信息。

默认关闭 Long Task、WebSocket 和 CSP。所有数据都是原始 RUM Span，不会创建 Metric/Log Provider。精确默认值见[能力矩阵](./capabilities.md)。

## 自动 View 与手动 View

默认 auto 会监听 History API、pathname 和 hash。只有 Router 无法被正确识别，或业务需要完全控制边界时才用 manual：

```ts
const rum = new BkRumWeb({
  application: { name: 'manual-view-app' },
  transport: { endpoint: 'https://rum-collector.example.com' },
  autoStart: false,
  tracking: {
    view: { tracking: 'manual' },
  },
});

await rum.start();
rum.startView({
  name: 'order-detail',
  url: location.href,
});
```

`startView()` 会保留最新一次路由意图，允许采集且有有效 Session 后建立 View。不要同时保留 auto 路由追踪和 Router `afterEach` 手动创建，否则会重复 View。

## 接入后下一步

- 想让 AI 生成配置：[用 AI 接入](/ai-setup)
- 上线前逐项评审：[生产接入指南](./production.md)
- Vue、React、微前端：[框架与路由集成](./framework-integration.md)
- 查所有开关：[配置参考](./configuration.md)
- 理解服务端收到什么：[RUM 数据模型](./data-model.md)
- 查精确字段：[遥测字段字典](./telemetry-reference.md)
- 没有数据：[调试与排障](./troubleshooting.md)
