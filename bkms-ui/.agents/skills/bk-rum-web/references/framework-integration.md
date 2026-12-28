<!-- 本文件由 packages/rum-web/scripts/gen-skill-references.mjs 从 wikis 自动生成，请勿手改。 -->

# 框架与路由集成

SDK 不绑定 Vue、React 或具体 Router。框架集成主要解决四件事：单例初始化、View 边界、低基数路由模板、登录/卸载生命周期。

## 先选择 View 模式

默认自动采集无需框架配置。需要按 Router 的成功导航和路由定义精确采集时，配置 `tracking.view.source`，传入项目已有实例；无需替换路由创建函数，也无需设置 `manual` 或自行订阅导航。

### 自动模式

适合大多数 History/hash SPA：

```ts
tracking: {
  view: {
    tracking: 'auto',
    getUrlTemplate: groupRoute,
  },
}
```

SDK 监听 `history.pushState/replaceState`、`popstate` 和 `hashchange`。pathname 或 hash 路径变化创建新 View，query-only 变化和页内锚点不会创建。优点是接入少、能较早观测；缺点是无法直接读取 Router 的 route record 模板。

### 手动模式

适合 Router route record 是唯一可信边界、非 URL 页面状态或微前端统一路由：

```ts
tracking: {
  view: { tracking: 'manual' },
}
```

每次路由确认后调用 `startView()`。建议先 `await rum.start()`，启动完成前的 `startView()` 只保留最新一次路由意图；不要同时使用自动模式，否则会重复 View。手动模式下 BFCache 恢复不会自动创建 View，需要在 `pageshow`（`event.persisted === true`）里同样调用 `startView()`，该 View 记为 `bf_cache`（见 [View 与路由](./views-routing.md#手动-view-模式)）。

## 通用单例模块

```ts
// rum.ts
import { BkRumWeb } from '@blueking/rum-web';

export const rum = new BkRumWeb({
  application: {
    name: 'frontend-app',
    environment: import.meta.env.MODE,
    version: __APP_VERSION__,
  },
  transport: {
    endpoint: window.__RUM_ENDPOINT__,
    token: window.__RUM_TOKEN__,
  },
  tracking: {
    blankScreen: { rootSelector: '#app' },
  },
});
```

模块必须只在应用入口导入一次。组件 render/setup 中不要创建实例；热更新时也要避免重复执行构造逻辑。

## Vue Router 4 / 5

```ts
import { BkRumWeb } from '@blueking/rum-web';
import { vueRouterSource } from '@blueking/rum-web/vue-router';
import router from './router';

const rum = new BkRumWeb({
  application: { name: 'order-web' },
  transport: { endpoint: 'https://rum.example.com' },
  tracking: { view: { source: vueRouterSource(router) } },
});
```

正常安装和使用原有 Router。SDK 启动时同步当前已解析页面，未完成首次导航则等待成功通知。Hash、History 和 Memory 都读取逻辑路由；最深匹配记录的路径作为 `view.name` 和 `view.url_template`。

## Vue Router 3

Vue 2 项目使用独立入口，适配普通 `currentRoute` 和 `onReady`：

```ts
import { vueRouter3Source } from '@blueking/rum-web/vue-router3';

// BkRumWeb 配置中的 tracking
tracking: { view: { source: vueRouter3Source(router) } }
```

现有 `trackVueRouterViews(rum, router)` 继续支持 Router 4/5 的旧手动接入，必须由业务卸载；与 `source` 同时使用会报配置错误。

## React Router：Data Router

适用于 `createBrowserRouter`、`createHashRouter`、`createMemoryRouter` 创建的实例。创建函数和 `RouterProvider` 保持原样：

```ts
import { BkRumWeb } from '@blueking/rum-web';
import { reactRouterSource } from '@blueking/rum-web/react-router';
import { router } from './router';

export const rum = new BkRumWeb({
  application: { name: 'react-order-center' },
  transport: { endpoint: 'https://rum.example.com' },
  tracking: { view: { source: reactRouterSource(router) } },
});
```

适配器使用已提交的 location 和 matches；pending loader、取消的导航和同页 revalidation 不建立目标 View。相对嵌套路径拼接为完整模板，pathless layout 和 index route 不额外增加路径段。

## React Router：声明式 Router

对于 `<BrowserRouter>`、`<HashRouter>`、`<MemoryRouter>`，在组件外创建来源，并在 Router 内同步已提交的位置：

```ts
// rum.ts
import { BkRumWeb, createViewSource } from '@blueking/rum-web';

export const viewSource = createViewSource();
export const rum = new BkRumWeb({
  application: { name: 'react-order-center' },
  transport: { endpoint: 'https://rum.example.com' },
  tracking: { view: { source: viewSource } },
});
```

```tsx
import { BrowserRouter, useLocation } from 'react-router-dom';
import { ReactRouterView } from '@blueking/rum-web/react-router';
import { viewSource } from './rum';

function RumRouteSync() {
  return <ReactRouterView source={viewSource} location={useLocation()} />;
}

function App() {
  return (
    <BrowserRouter>
      <RumRouteSync />
      <AppRoutes />
    </BrowserRouter>
  );
}
```

同步发生在提交后的 effect 中，不在 render 中产生 View。Strict Mode 的重复 effect 按逻辑路径去重。此方式不能从 location 还原 route record：默认折叠数字 ID 等路径段，精确名称可通过组件的 `name`、`urlTemplate` 属性提供。Data Router 和同步组件选一种。

## Angular Router

在能够注入 Router 的客户端初始化位置创建一次 SDK，传入已有实例：

```ts
import { Router } from '@angular/router';
import { BkRumWeb } from '@blueking/rum-web';
import { angularRouterSource } from '@blueking/rum-web/angular-router';

export function createRum(router: Router) {
  return new BkRumWeb({
    application: { name: 'angular-order-center' },
    transport: { endpoint: 'https://rum.example.com' },
    tracking: { view: { source: angularRouterSource(router) } },
  });
}
```

适配器只消费 `NavigationEnd`，采用重定向后的逻辑路径，拼接 primary outlet 的路由定义作为模板。自定义 matcher 或辅助 outlet 无法仅用 primary path 表达时回退到通用路径归一规则。框架捕获的错误仍按本文后面的错误接入说明单独处理。

## 多页应用 MPA

每个 HTML 文档初始化 SDK，使用 `tracking: { view: { routeMode: 'document' } }`。整页跳转和刷新创建初始 View，同文档 query/hash 变化不创建；同源且存储配置一致时可沿用有效 Session。

## 生命周期与页面规则

- `/orders/42` → `/orders/43` 创建两个 View，模板均为 `/orders/:id`。相邻相同路径的通知去重，再次返回旧路径仍是新 View。
- query-only 和页内 fragment 默认不划分 View。需要按 query、state 或其他业务条件划分时，使用下方自定义来源或现有 manual 接入。
- `source` 与显式 `tracking: 'auto'` 冲突；源码内部使用 manual 引擎，但用户无需配置。`routeMode` 不决定框架来源的页面划分。
- SDK `start()` 安装订阅；`shutdown()` 自动移除。普通组件卸载不应关闭应用级 SDK。
- 撤权期间只保留当前页面意图，不导出；再次授权使用最新页面。BFCache 恢复由公共来源管理，避免与 Session 续期重复建立 View。
- 成功导航不代表内容已渲染完成。业务可用时间仍通过 `setViewLoadingTime()` 或 `addTiming()` 提供。
- 使用 Memory Router 时，名称和模板来自逻辑路由，`view.url` 仍表示浏览器真实地址并应用隐私规则。

## 自定义页面来源

```ts
import { createViewSource } from '@blueking/rum-web';

const source = createViewSource();
// 在初始化配置中设置 tracking.view.source = source。
// 业务页面确认切换时通知；key 仅用于去重，不会作为遥测属性导出。
source.update({
  key: '/orders/42?tab=detail',
  name: '订单详情',
  urlTemplate: '/orders/:id',
});
```

也可实现 `BkRumWebViewSource` 的 `getCurrent()` 和 `subscribe(listener)`。只返回已经提交的页面；尚未就绪返回 undefined，subscribe 返回卸载函数。`BkRumWebViewSnapshot` 包含实际页面 `key` 和 `startView` 支持的名称、模板、URL、自定义属性。

## 已验证版本

下表记录本仓库实际运行的组合，不表示所有历史或未来版本都已验证。

| 框架 / Router | 已验证版本 | 验证范围 |
| --- | --- | --- |
| Vue 2 / Vue Router 3 | 2.7.16 / 3.6.5 | 真实 abstract Router、首次解析、取消、重定向 |
| Vue 3 / Vue Router 4 | 3.5.34 / 4.6.3 | 真实 Memory Router、动态参数与导航 |
| Vue 3 / Vue Router 5 | 3.5.34 / 5.0.6 | Memory、真实浏览器 Hash / History |
| React / React Router 6 | 19.2.0 / 6.30.3 | 真实 Data Memory Router、loader 取消、重定向 |
| React / React Router 7 | 19.2.0 / 7.9.4 | Data Router、浏览器声明式 MemoryRouter、Strict Mode |
| Angular | 20.3.0（zoneless） | 浏览器真实 Router、导航守卫和重定向 |
| MPA | 当前测试 Chrome | 整页跳转、刷新、同源 Session 延续 |

这些入口按需加载；Vue、Angular 适配器通过结构化接口接收实例，React 子入口以 React 为可选 peer。核心入口和 CDN 基础包不包含框架运行时。其他 Vue 2 / React Router 版本、Next.js/Nuxt 均不能仅凭框架名称宣称兼容，应使用对应已验证适配或通用采集。

## Hash Router

自动模式会观察 hash。默认 URL 清洗会移除 hash，所以 `view.url` 看不到 hash 内容，但 `getUrlTemplate(rawUrl)` 仍可在清洗前解析它：

```ts
getUrlTemplate(rawUrl) {
  const url = new URL(rawUrl, location.href);
  const hashPath = url.hash.replace(/^#/, '').split('?')[0] || '/';
  return hashPath.replace(/\/orders\/[^/]+/, '/orders/:id');
}
```

`auto` 模式下，指向页面中已有元素 ID 的锚点（如 `#section-a`）不会创建 View；找不到对应元素的 hash（例如目标尚未渲染）会被当作路由变化。大量动态锚点的页面可使用 `routeMode: 'history'` 或 `'document'` 避免创建 View，或改用 manual；配置框架 source 时采用 Router 的逻辑路径。

## Next.js / SSR

SDK 是浏览器 SDK，必须只在客户端构造。不要在 Node SSR 阶段创建：

```ts
let rum: BkRumWeb | undefined;

export async function getRum() {
  if (typeof window === 'undefined') return undefined;
  if (rum) return rum;

  const { BkRumWeb } = await import('@blueking/rum-web');
  rum = new BkRumWeb({
    application: { name: 'next-portal' },
    transport: { endpoint: window.__RUM_ENDPOINT__ },
    tracking: { blankScreen: { rootSelector: '#__next' } },
  });
  return rum;
}
```

这只是环境隔离模式，不绑定某个 Next.js 版本。App Router/Pages Router 的手动 View 边界应使用对应 Router 的官方客户端导航 API，并确保每次确认导航只调用一次。能被 History API 正确识别时优先 auto。

## 登录态同步

```ts
export function onLogin(user: { rumId: string }) {
  rum.setUser({ id: user.rumId });
}

export function onLogout() {
  rum.setUser({ id: undefined });
}
```

更新只影响后续 Span。应用首屏已经知道用户时，应放进 `context.user`，减少初始事件缺失用户关联。ID 需要业务预先脱敏。

## Consent 异步初始化

```ts
const rum = new BkRumWeb({
  application: { name: 'consent-app' },
  transport: { endpoint: window.__RUM_ENDPOINT__ },
  privacy: { trackingConsent: 'not-granted' },
});

consentManager.onChange(async allowed => {
  await rum.setTrackingConsent(allowed ? 'granted' : 'not-granted');
});
```

manual View 的 `startView()` 会保留最新路由意图，授权并建立有效 Session 后消费，撤权再授权时重建新的 View，不回放之前的 Span。授权前路由变化仍应同步当前页面；`tracking.view.source` 和旧的 `trackVueRouterViews()` 已处理这一点。自动模式由 View 插件建立当前 View。

这个示例适用于“授权前可以构造、但不能采集和发送”的策略。若合规要求授权前连 UA / UA-CH 这类 Device Resource 快照都不能读取，应把 `new BkRumWeb()` 本身也延迟到首次授权后；只设置 `trackingConsent: 'not-granted'` 不会推迟构造阶段的 Device Resource 读取。

## 框架捕获的错误

Vue `app.config.errorHandler`、React Error Boundary 等捕获的异常未必到达全局错误入口。应调用 `rum.reportError(error, { attributes, componentStack })`，React 可传 `info.componentStack`；按业务约定保留原框架 handler。只在 SDK 启动并建立有效 View 后报告，同一故障避免再调用 `console.error`（开启采集时）或重复手动报告。

## 微前端

推荐主应用持有唯一实例：

```ts
// host
const rumBridge = {
  reportAction: rum.reportAction,
  reportError: rum.reportError,
  reportCustomEvent: rum.reportCustomEvent,
  setUser: rum.setUser,
  startView: rum.startView,
  setViewName: rum.setViewName,
};

window.__BK_RUM__ = rumBridge;
```

子应用只调用受控桥接：

```ts
window.__BK_RUM__?.reportCustomEvent({
  name: 'sub_app_mounted',
  attributes: { 'app.sub_app': 'alarm' },
});
```

路由边界由一个责任方维护：

- 主应用知道所有 route：主应用 manual `startView()`；
- 子应用拥有内部 route：通过桥接请求主应用创建 View；
- 不要主应用 auto、子应用 manual 同时工作。

不要向子应用暴露 `setRuntimeAttributes` 或原始 tracer，避免破坏 Session/View 语义。

## 应用卸载与重新挂载

普通 SPA 生命周期不需要 `shutdown()`。只有整个应用永久卸载、测试清理或容器销毁时调用：

```ts
await rum.shutdown();
```

实例 shutdown 后不可 restart。微前端子应用卸载时不应关闭主应用实例。

## 框架接入验收

1. 同一页面只有一个 `BkRumWeb`；
2. auto/manual 只选一种路由边界；
3. 首个 View 与每次导航各一组生命周期，不重复；
4. `view.name` 与 `view.url_template` 不含动态 ID 和 query；
5. blank root 对应真实挂载节点；
6. 登录/登出正确更新或清除 user；
7. SSR 不在服务端构造浏览器 SDK；
8. React Strict Mode/HMR 不重复初始化或创建 View；
9. 微前端只有一个责任方管理 View；
10. 页面退出前不依赖 `shutdown()`，SDK 自身会在 hidden/pagehide 尽力 flush。
