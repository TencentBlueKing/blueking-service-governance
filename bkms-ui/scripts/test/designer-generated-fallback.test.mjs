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

import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { build, createServer } from 'vite';
import { afterAll, describe, expect, it } from 'vitest';

import { designerGeneratedFallbackPlugin } from '../designer-generated-fallback.mjs';

describe('设计器生成产物缺失时的构建兜底', () => {
  const tmpRoots = [];
  afterAll(() => {
    for (const dir of tmpRoots) fs.rmSync(dir, { recursive: true, force: true });
  });

  // 传不存在的 root 模拟「generated 目录不可写 / 产物缺失」
  const plugin = designerGeneratedFallbackPlugin('/__nonexistent_project_root__');

  // 用真实临时目录作 importer：Windows 下虚构的 /xxx 绝对路径会被 path.resolve 补盘符，
  // 与 path.join(root) 的结果不一致，导致相对 specifier 的用例假阴性
  const importerRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'designer-fallback-importer-'));
  tmpRoots.push(importerRoot);
  const importer = path.join(importerRoot, 'src/pages/designer/preview/index.ts');

  it('component-catalog 缺失时解析为空模块', () => {
    const id = plugin.resolveId('/src/pages/designer/generated/component-catalog', importer);
    expect(id).toBe('\0designer-generated:component-catalog');
    expect(plugin.load.call({ addWatchFile() {} }, id)).toContain('export const componentCatalog = []');
  });

  it('api-mock.json 虚拟 id 不带 .json，避免 vite:json 二次解析', () => {
    const id = plugin.resolveId('/src/pages/designer/generated/api-mock.json', importer);
    expect(id).toBe('\0designer-generated:api-mock');
    expect(id).not.toMatch(/\.json$/);
    expect(plugin.load.call({ addWatchFile() {} }, id)).toContain('export default {}');
  });

  it('相对 specifier 与 @root/ 别名都能兜底，无关模块不拦截', () => {
    const localPlugin = designerGeneratedFallbackPlugin(importerRoot);
    expect(localPlugin.resolveId('../generated/component-catalog', importer)).toBe(
      '\0designer-generated:component-catalog',
    );
    expect(localPlugin.resolveId('../generated/api-mock.json', importer)).toBe('\0designer-generated:api-mock');
    expect(localPlugin.resolveId('@root/src/pages/designer/generated/api-mock.json', importer)).toBe(
      '\0designer-generated:api-mock',
    );
    expect(plugin.resolveId('/src/pages/designer/generated/api-mock.json?t=123', importer)).toBe(
      '\0designer-generated:api-mock',
    );
    expect(plugin.resolveId('/vendor/api-mock.json', importer)).toBeNull();
    expect(plugin.resolveId('/some/other/component-catalog', importer)).toBeNull();
  });

  it('真实 Vite 管线里两个缺失模块都能解析（不被 vite:json 阻断）', async () => {
    const server = await createServer({
      configFile: false,
      root: process.cwd(),
      plugins: [designerGeneratedFallbackPlugin('/__nonexistent_project_root__')],
      server: { middlewareMode: true },
      optimizeDeps: { noDiscovery: true, include: [] },
      logLevel: 'silent',
    });
    const warn = console.warn;
    console.warn = () => {};
    try {
      for (const [id, expected] of [
        ['/src/pages/designer/generated/component-catalog', 'componentCatalog'],
        ['/src/pages/designer/generated/api-mock.json', '"default"'],
      ]) {
        const result = await server.transformRequest(id, { ssr: true });
        expect(result?.code).toContain(expected);
      }
    } finally {
      console.warn = warn;
      await server.close();
    }
  });

  it('真实 vite build：相对 specifier 的缺失产物能被兜底解析', async () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'designer-fallback-'));
    tmpRoots.push(dir);
    fs.mkdirSync(path.join(dir, 'src/pages/designer/preview'), { recursive: true });
    fs.writeFileSync(
      path.join(dir, 'src/pages/designer/preview/entry.js'),
      `import { componentCatalog } from '../generated/component-catalog';
import apiMock from '../generated/api-mock.json';
console.log(componentCatalog, apiMock);\n`,
    );

    const warn = console.warn;
    console.warn = () => {};
    try {
      const result = await build({
        configFile: false,
        root: dir,
        plugins: [designerGeneratedFallbackPlugin(dir)],
        build: {
          write: false,
          minify: false,
          rollupOptions: { input: path.join(dir, 'src/pages/designer/preview/entry.js') },
        },
        optimizeDeps: { noDiscovery: true, include: [] },
        logLevel: 'silent',
      });
      const outputs = Array.isArray(result) ? result.flatMap(r => r.output) : result.output;
      const code = outputs.map(o => o.code).join('\n');
      expect(code).toContain('componentCatalog');
      expect(code).toContain('{}');
    } finally {
      console.warn = warn;
    }
  });
});
