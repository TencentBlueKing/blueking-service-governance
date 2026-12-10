/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *  http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

// import viteCompression from 'vite-plugin-compression';
import VueI18n from '@intlify/unplugin-vue-i18n/vite';
import Vue from '@vitejs/plugin-vue';
import VueJsx from '@vitejs/plugin-vue-jsx';
import figlet from 'figlet';
import path from 'node:path';
import Unocss from 'unocss/vite';
import Components from 'unplugin-vue-components/vite';
import { defineConfig, loadEnv } from 'vite';
import VueDevTools from 'vite-plugin-vue-devtools';
import Layouts from 'vite-plugin-vue-layouts';
import SvgLoader from 'vite-svg-loader';

import { designerBundleBudgetPlugin } from './scripts/designer-bundle-budget.mjs';
import { designerGeneratedFallbackPlugin } from './scripts/designer-generated-fallback.mjs';
import layerCss from './scripts/postcss-layer-css.mjs';

export default ({ mode }: { mode: string }) => {
  const env = loadEnv(mode, process.cwd(), 'BK_');
  const isDev = mode === 'development';

  // 多租户联调：bk_token Cookie 域在租户环境，本地拿不到，由代理注入请求头（凭据在 .env.tenant.local）；非 tenant 模式下为空对象，零影响。
  const devIdentityHeaders = {
    ...(env.BK_DEV_BK_TOKEN ? { 'X-User-Bk-Token': env.BK_DEV_BK_TOKEN } : {}),
    ...(env.BK_DEV_TENANT_ID ? { 'X-Bk-Tenant-Id': env.BK_DEV_TENANT_ID } : {}),
  };

  return defineConfig({
    base: env.BK_STATIC_URL,

    // 第三方样式与 theme 的 generated / manual 入层（层序见 index.html），让 uno 工具类无需 ! 即可压过组件覆写；
    // tokens / themes / variables.css 保持无层：色值是定义，桥接变量必须压过组件库
    css: {
      postcss: {
        plugins: [layerCss()],
      },
    },

    server: {
      host: env.BK_APP_HOST,
      port: Number(env.BK_APP_PORT),
      allowedHosts: [env.BK_ALLOWED_HOST],
      // https: {},
      open: true,
      proxy: {
        '/simple_account': {
          target: env.BK_API_BASE_URL,
          changeOrigin: true,
          secure: true,
          headers: { ...devIdentityHeaders },
        },
        '/i18n': {
          target: env.BK_API_BASE_URL,
          changeOrigin: true,
          secure: true,
          headers: { ...devIdentityHeaders },
        },
        '/bkms': {
          target: env.BK_API_BASE_URL,
          changeOrigin: true,
          secure: true,
          toProxy: true,
          headers: {
            referer: env.BK_API_BASE_URL,
            origin: env.BK_API_BASE_URL,
            ...devIdentityHeaders,
          },
        },
        '/generic': {
          target: env.BK_STATIC_URL,
          changeOrigin: true,
          secure: true,
        },
        '/bcsapi': {
          target: env.BK_BCS_API_BASE_URL,
          changeOrigin: true,
          secure: false, // 忽略证书错误
          toProxy: true,
          headers: {
            referer: env.BK_BCS_API_BASE_URL,
          },
        },
        '/ms': {
          target: env.BK_REPO_URL,
          changeOrigin: true,
          secure: true,
          toProxy: true,
          headers: {
            referer: env.BK_REPO_URL,
          },
        },
        // 公告网关不处理带 X-Bk-Tenant-Id 的跨域预检（OPTIONS 404）。浏览器只打同源路径，由代理补到网关。
        '/bk-notice-proxy': {
          target: (env.BK_API_URL_TMPL || '').replace('{api_name}', 'bk-notice'),
          changeOrigin: true,
          secure: false,
          rewrite: requestPath => requestPath.replace(/^\/bk-notice-proxy/, ''),
          headers: {
            ...devIdentityHeaders,
          },
        },
        '/api-bk-user-selector': {
          target: (env.BK_API_URL_TMPL || '').replace('{api_name}', 'bk-user-web'),
          changeOrigin: true,
          secure: false,
          cookieDomainRewrite: '',
          rewrite: path => 'prod/' + path.replace(/^\/api-bk-user-selector/, ''),
          headers: {
            'sec-fetch-site': 'same-origin',
            'sec-fetch-mode': 'cors',
            'sec-fetch-dest': 'empty',
            // 与 /simple_account、/bkms 同理：本地拿不到租户环境的 bk_token Cookie，
            // bk-user 网关用户认证失败（401）时组件静默回退显示原始 ID
            ...devIdentityHeaders,
          },
        },
      },
    },

    optimizeDeps: {
      include: [
        'monaco-editor/esm/vs/editor/editor.worker',
        'monaco-editor/esm/vs/language/json/json.worker',
        'monaco-editor/esm/vs/language/css/css.worker',
        'monaco-editor/esm/vs/language/html/html.worker',
        'monaco-editor/esm/vs/language/typescript/ts.worker',
      ],
    },

    // 环境变量前缀
    envPrefix: 'BK_',

    // 生产镜像不产出 .map，降低源码泄露风险（Nginx 侧仍会拒绝 .map 访问）
    build: {
      sourcemap: isDev,
    },

    // 路径别名
    resolve: {
      alias: {
        '~/': `${path.resolve(__dirname, 'src')}/`,
        '@/': `${path.resolve(__dirname, 'src')}/`,
        '@root/': `${path.resolve(__dirname)}/`,
      },
    },

    plugins: [
      designerGeneratedFallbackPlugin(),
      designerBundleBudgetPlugin(),
      // https://github.com/vitejs/vite-plugin-vue/tree/main/packages/plugin-vue
      Vue({
        template: {
          compilerOptions: { isCustomElement: tag => tag === 'bk-user-display-name' },
        },
      }),

      // viteCompression({
      //   filter: /\.js|.css$/,
      //   threshold: 1,
      // }),
      // https://github.com/vitejs/vite-plugin-vue/tree/main/packages/plugin-vue-jsx
      VueJsx(),

      // https://github.com/JohnCampionJr/vite-plugin-vue-layouts
      Layouts(),

      // https://github.com/antfu/unplugin-vue-components
      Components({
        // allow auto load markdown components under `./src/components/`
        extensions: ['vue', 'md'],
        // allow auto import and register components used in markdown
        include: [/\.vue$/, /\.vue\?vue/, /\.md$/],
        dts: 'src/components.d.ts',
      }),

      // https://github.com/antfu/unocss
      // see uno.config.ts for config
      Unocss({
        inspector: isDev, // 仅在开发环境启用 UnoCSS 检查器 https://unocss.net/tools/inspector
      }),

      // https://github.com/intlify/bundle-tools/tree/main/packages/unplugin-vue-i18n
      VueI18n({
        runtimeOnly: true,
        compositionOnly: true,
        fullInstall: true,
        include: [path.resolve(__dirname, 'locales/**')],
      }),

      // https://github.com/jpkleemans/vite-svg-loader
      SvgLoader({
        defaultImport: 'component',
        // 隔离 SVG 内部 ID，避免优化后的渐变/遮罩引用与全局 iconcool sprite 冲突。
        svgoConfig: {
          plugins: ['preset-default', 'prefixIds'],
        },
      }),

      // 仅本地 dev server 启用，避免生产/镜像构建占用额外内存
      ...(isDev ? [VueDevTools()] : []),

      // 注入版本号到 index.html
      {
        name: 'html-version',
        transformIndexHtml(html) {
          return html.replace('__BK_BKMS_APP_VERSION__', process.env.BKMS_APP_VERSION || '--');
        },
      },
    ],

    // https://github.com/vitest-dev/vitest
    test: {
      include: ['test/**/*.test.ts'],
      environment: 'jsdom',

      // 场景级 UI 用例的渲染耗时与机器性能/负载强相关（慢机或并行 worker 竞争下
      // findBy* 轮询可能比快机慢 2~4 倍），统一放宽单条用例超时，
      // 保证结果与执行机器无关；仅影响真实挂起的用例失败时长。
      testTimeout: 30_000,
      // 刻意不开 restoreMocks：全局 restore 会清空 mock 工厂里一次性 mockResolvedValue
      // 的实现（height-chain 即被清挂），spyOn 泄漏由每文件 jsdom 隔离兜底，见 TEST_PILOT_LOG
      // 未处理错误（bkui FormItem 校验 reject 等组件库缺陷）由 setup.ts 全局处理器
      // 分类：预期降为 warning，非预期由 afterAll 抛错变红——vitest 不再报告它们是因为
      // setup.ts 的处理器接管，与本开关无关；保持默认 false 作兜底，防错误绕过拦截后漏报。
      dangerouslyIgnoreUnhandledErrors: false,
      // jsdom 环境垫片（ResizeObserver / PointerEvent 等）：须在测试文件 import 组件链之前执行
      setupFiles: ['test/setup.ts'],
      // bkui-vue / monaco-editor 在 vitest（SSR 解析）下无法定位入口（ESM-only / exports 条件问题）；
      // bkui-vue 主入口与 lib/ 子路径（如 bkui-vue/lib/shared）alias 到真实文件，
      // monaco-editor alias 到极简 stub（测试加载链不触达其 API）。仅影响 vitest，不影响构建。
      // 路径统一 POSIX 分隔符（Vite 内部按 POSIX 处理 alias replacement）
      alias: (() => {
        const root = __dirname.replaceAll('\\', '/');
        return [
          { find: /^bkui-vue$/, replacement: `${root}/node_modules/bkui-vue/lib/index.js` },
          { find: /^bkui-vue\/lib\//, replacement: `${root}/node_modules/bkui-vue/lib/` },
          { find: /^monaco-editor$/, replacement: `${root}/test/stubs/monaco-editor.ts` },
        ];
      })(),
    },

    ssr: {
      // TODO: workaround until they support native ESM
      noExternal: ['workbox-window', /vue-i18n/],
    },

    // 定义变量
    define: {
      // 欢迎语
      BK_BKMS_WELCOME: JSON.stringify(
        figlet.textSync('Welcome To BKMS', {
          width: 120,
        }),
      ),
      // 版本
      BK_BKMS_VERSION: JSON.stringify(
        `version: ${process.env.BKMS_APP_VERSION || '--'}, commitID: ${process.env.BK_CI_GIT_REPO_HEAD_COMMIT_ID || '--'}, build: ${process.env.BK_CI_BUILD_NUM || 'dev'}`,
      ),
    },
  });
};
