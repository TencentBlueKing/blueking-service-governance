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
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const VIRTUAL_PREFIX = '\0designer-generated:';
const GENERATED_DIR = 'src/pages/designer/generated';

/**
 * 设计器生成产物的构建期兜底：generated/* 被 .gitignore 忽略，正常由 component-preview 现场生成。
 * 生成失败且兜底写盘也失败（目录不可写）时，静态 import 的模块缺失会让 vite build 失败——
 * 而设计器只是内部工具，不该卡住主业务发布。这里在解析阶段把缺失模块指向空实现。
 */
export function designerGeneratedFallbackPlugin(
  root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..'),
) {
  const outputs = [
    {
      path: `${GENERATED_DIR}/component-catalog`,
      id: `${VIRTUAL_PREFIX}component-catalog`,
      code: 'export const componentCatalog = [];',
    },
    {
      path: `${GENERATED_DIR}/api-mock.json`,
      id: `${VIRTUAL_PREFIX}api-mock`,
      code: 'export default {};',
    },
  ];
  const files = outputs.map(o => ({ ...o, file: path.join(root, o.path) }));
  return {
    name: 'designer-generated-fallback',
    enforce: 'pre',
    resolveId(id, importer) {
      const clean = id.split('?')[0];
      // 构建时拿到的是相对 specifier（../generated/...），dev 是 /src/... URL，还有 @root/ 别名：
      // 统一归一化成绝对路径再与产物比对，避免匹配过窄漏掉 build 侧
      let resolved = null;
      if (clean.startsWith('.')) resolved = importer ? path.resolve(path.dirname(importer), clean) : null;
      else if (clean.startsWith('@root/')) resolved = path.join(root, clean.slice('@root/'.length));
      else if (path.isAbsolute(clean)) {
        // dev 的 /src/... URL 是站点根相对路径，要映射到项目 root；文件系统绝对路径原样保留
        resolved = clean.startsWith('/src/') ? path.join(root, clean) : clean;
      } else if (clean.startsWith(GENERATED_DIR)) resolved = path.join(root, clean);
      if (!resolved) return null;

      const base = resolved.replace(/\.(js|ts|json)$/, '');
      for (const output of files) {
        if (base !== output.file.replace(/\.(js|ts|json)$/, '')) continue;
        const candidates = [output.file, `${output.file}.js`, `${output.file}.ts`];
        if (candidates.some(f => fs.existsSync(f))) return null;
        return output.id;
      }
      return null;
    },
    load(id) {
      const output = files.find(o => o.id === id);
      if (!output) return null;
      // 监听产物路径：dev 下生成器补出产物后自动重新解析，无需重启
      this.addWatchFile(output.file);
      console.warn(`[designer-generated-fallback] ${output.path} 缺失，使用空模块继续构建`);
      return output.code;
    },
  };
}
