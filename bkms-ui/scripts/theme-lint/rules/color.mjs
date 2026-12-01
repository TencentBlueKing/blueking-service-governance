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

/**
 * theme-lint/rules/color —— 颜色维度规则
 *
 *   no-hardcoded-color  写死色值（hex / rgb / hsl）                    存量清零前 warn
 *   no-default-palette  uno 默认调色板类名（text-red-500）               error
 *   prefer-uno-class    class 内用 var() 而非 uno 注册类                 error
 *   no-foreign-var      var() 引用不在 --bkms-* 白名单且非同文件局部变量  存量清零前 warn
 *
 * 这四条是工厂落地之前写的，挂载样板各自内联；新规则请用 shared.createThemeRule。
 * 下次做功能性改动时顺手迁到工厂，不要为迁移而迁移。
 */
import {
  COLOR_KINDS,
  hexOfVar,
  isThemeVar,
  layerOfClass,
  layerOfVar,
  nearestClasses,
  nearestVars,
  suggestClass,
  suggestShadowVar,
  suggestVar,
} from '../map.mjs';
import {
  ARBITRARY_RE,
  isClassContext,
  literalValue,
  makeBaseOf,
  makeLocOf,
  makeMatchLoc,
  makeReportAt,
  maskCssComments,
  normalizeArbitrary,
  propertyNameOf,
  scriptVisitors,
  STYLE_DECL_RE,
  styleBlocks,
  templateVisitors,
  VAR_RE,
  varCallText,
  withTemplate,
} from './shared.mjs';

/** 单个任意值里的色值（用于 class 场景的类名建议）。只认 hex / rgb / hsl，命名色（text-[red]）不查 */
const ANY_COLOR_RE = /#[0-9a-fA-F]{3,8}\b|rgba?\([^)]*\)|hsla?\([^)]*\)/;
const COLOR_RE = new RegExp(ANY_COLOR_RE.source, 'g');
// 引号内的 data URI 可能带空白与 `#`；无引号分支允许一层嵌套括号（foo(bar).svg#id），整段等长置空
const URL_ANY_RE = /url\(\s*(?:'[^']*'|"[^"]*"|(?:[^()'"\s]|\([^()'"\s]*\))*)\s*\)/gi;
function maskUrlRefs(text) {
  return text.replace(URL_ANY_RE, m => ' '.repeat(m.length));
}
/** 单次提取用非全局版：带 g 的 String.match 不返回捕获组 */
const VAR_ONE_RE = /var\(\s*(--[\w-]+)/;
/** 复合任意值里也能取到令牌，但整段替换会丢掉 var() 以外的结构，只有独占整段才给修复 */
const VAR_ONLY_RE = /^var\(\s*(--[\w-]+)\s*\)$/;
/** 同一份源的全局版：数任意值里有几个色值、把色值剥掉看剩余形态。不能复用带 g 的 lastIndex */
const ANY_COLOR_G_RE = new RegExp(ANY_COLOR_RE.source, 'g');

/**
 * 候选目标（注册类 / var()）代表的色值：灯泡里带上具体 hex，才看得出换成的是哪个颜色。
 * 类名去掉工具类前缀（含方向）后就是令牌名，与 var() 走同一条解析链。
 */
function targetWithHex(target) {
  if (!target) return target;
  const name = target.startsWith('var(')
    ? target.slice(4, -1).trim()
    : `--${target.replace(/^(?:text|bg|border|fill|stroke|ring|divide|outline|from|via|to|shadow)(?:-[a-z]{1,2})?-/, '')}`;
  const hex = hexOfVar(name);
  return hex ? `${target}（${hex}）` : target;
}
/** 任意值后的透明度修饰符：bg-[#fff]/50、bg-[#fff]/50%、bg-[#fff]/[0.5]；末尾边界防止只吃到一半 */
const ALPHA_SUFFIX_RE = /^\/(\[[^\]]+\]|\d+(?:\.\d+)?%?)(?![\w%])/;
/** 3 位 hex 歧义大（'#101' 可能是编号），只在颜色语境（属性名已知 / class 任意值）才认定 */
const SHORT_HEX_RE = /^#[0-9a-fA-F]{3}$/;

const UNO_PALETTE = [
  'slate',
  'gray',
  'zinc',
  'neutral',
  'stone',
  'red',
  'orange',
  'amber',
  'yellow',
  'lime',
  'green',
  'emerald',
  'teal',
  'cyan',
  'sky',
  'blue',
  'indigo',
  'violet',
  'purple',
  'fuchsia',
  'pink',
  'rose',
];
const COLOR_UTILITY_KINDS = COLOR_KINDS.filter(k => k !== 'shadow');
/** 边框 / 分隔线在 kind 与调色板之间还有一层方向词：border-t-red-500、divide-x-red-500 */
const DIRECTIONAL_KINDS = { border: '(?:-[trblxyse])?', divide: '(?:-[xy])?' };
const PLAIN_KINDS = COLOR_UTILITY_KINDS.filter(k => !(k in DIRECTIONAL_KINDS));
/** shadow / ring-offset 无注册类，不能进 COLOR_UTILITY_KINDS，只在调色板判定里单列 */
const KIND_PREFIX = `(?:${PLAIN_KINDS.join('|')}|border${DIRECTIONAL_KINDS.border}|divide${DIRECTIONAL_KINDS.divide}|shadow|ring-offset)`;
const UNO_PALETTE_RE = new RegExp(`${KIND_PREFIX}-(?:${UNO_PALETTE.join('|')})-(?:50|[1-9]\\d{2})(?![\\w-])`, 'g');

/** style 属性名 → 语义组，用于给更准的 var() 建议 */
const GROUP_BY_PROPERTY = {
  color: 'text',
  fill: 'text',
  background: 'bg',
  backgroundColor: 'bg',
  borderColor: 'line',
  borderTopColor: 'line',
  borderBottomColor: 'line',
  borderLeftColor: 'line',
  borderRightColor: 'line',
};

/**
 * 透明度修饰符 → 百分比字符串。裸 /数字 是百分数（/1 → 1%），方括号内裸数字是 0~1 比例
 * （/[1] → 100%、/[0.5] → 50%），方括号内带 % 才是显式百分数（/[1%] → 1%）。
 */
function alphaRatio(raw) {
  const bracketed = raw.startsWith('[') && raw.endsWith(']');
  const value = bracketed ? raw.slice(1, -1) : raw;
  const explicitPercent = value.endsWith('%');
  const numeric = explicitPercent ? value.slice(0, -1) : value;
  // parseFloat 会吞掉尾随字符，/[0.5junk] 不能被当成合法的 50%
  if (!/^(?:\d+(?:\.\d+)?|\.\d+)$/.test(numeric)) return null;
  const n = Number(numeric);
  if (!Number.isFinite(n)) return null;
  const pct = bracketed && !explicitPercent ? n * 100 : n;
  // 越界（/150、/[1.5]）拼不出有意义的 color-mix，走「只报不修」
  if (pct < 0 || pct > 100) return null;
  return `${Number(pct.toFixed(2))}%`;
}

/**
 * 半透明类名：uno 只给 rgb()/hex 这类实色加 alpha，var() 色值的 `/50` 会被静默丢弃
 * （border-bkms-neutral-10/50 生成的就是不带 alpha 的 border-color）。
 * 按 uno.config 规则 4 落到 color-mix 任意值，alpha 语义才保得住。
 */
function colorMixClass(prefix, varName, ratio) {
  if (!varName) return null;
  return `${prefix}-[color-mix(in_srgb,var(${varName})_${ratio},transparent)]`;
}

/** 属性名 → 语义组；业务里多为 iconBgColor / badgeColor 这类复合名，按后缀兜底 */
function groupOfProperty(name) {
  if (!name) return null;
  if (GROUP_BY_PROPERTY[name]) return GROUP_BY_PROPERTY[name];
  if (/background|bgcolor/i.test(name)) return 'bg';
  if (/border/i.test(name)) return 'line';
  if (/colou?r/i.test(name)) return 'text';
  return null;
}

/**
 * 任意值是不是「复合值」：只有「归一后整串就是一个色值」才判单值。
 * bg-[linear-gradient(…#F8B64F…)] / bg-[url(…)] 整体替换成单一注册类会丢内容；
 * border-[1px_solid_#fff] 这类边框简写同理——套用注册类会把 1px solid 一起抹掉。
 * 两种都只报不修（曾经的实现会整串替换，渐变和简写都被吃掉）。
 */
function isCompoundArbitrary(inner) {
  const colors = inner.match(ANY_COLOR_G_RE) ?? [];
  // 多色值一定是复合；一个色值都没有时交给调用方（那里已经先验过 ANY_COLOR_RE）
  if (colors.length !== 1) return colors.length > 1;
  // 单色：除色值外还夹着别的 token（1px_solid、函数调用、第二个值）即为复合
  return inner.trim() !== colors[0];
}

/**
 * 源令牌与目标类是否跨层（色阶 ↔ 语义）。
 * 同值不代表同层：--bkms-brand-2 与 bkms-text-brand 现在同色，语义层一旦分叉就改错了，
 * 所以跨层只给候选，由人工确认。no-hardcoded-color 的 hex→类是从「无层」到「有层」，不适用此判定。
 * 层判定复用 map.mjs 的色阶 / 语义表，不再维护第二份正则。
 */
function isCrossLayer(name, target) {
  const from = layerOfVar(name);
  const to = layerOfClass(target);
  return Boolean(from && to) && from !== to;
}

/** 内联 style 属性的值是一段 CSS 声明，属性名拿不到，仍按色阶兜底诊断 */
function isInlineStyleContext(node) {
  let p = node.parent;
  while (p) {
    if (p.type === 'VAttribute') {
      const key = p.key;
      if (key?.type === 'VDirectiveKey') return key.argument?.type === 'VIdentifier' && key.argument.name === 'style';
      return key?.name === 'style';
    }
    if (p.type === 'VElement' || p.type === 'Program' || p.type === 'VDocumentFragment') return false;
    p = p.parent;
  }
  return false;
}

/** 工具类前缀 → { kind, dir }：border-t → { kind: 'border', dir: 't' } */
function kindOfUtility(prefix) {
  // drop-shadow 是 filter 版阴影，与 shadow 同属「uno 未注册类、class 内 var() 合法」的例外；
  // 不能交给下面的按 `-` 切分（会切出 head=drop），那样色值会被静默放过
  if (prefix === 'drop-shadow') return { kind: 'shadow' };
  const [head, dir] = prefix.split('-');
  if (head === 'border' && dir) return { kind: 'border', dir };
  // divide-x / divide-y 只定义分隔线宽度，颜色只有不带方向的 divide-<color>：
  // 压平成 divide-<color> 会把横向分隔线改成四向，方向和语义一起被改
  if (head === 'divide' && (dir === 'x' || dir === 'y')) return { kind: 'unregistered' };
  if (head === 'shadow') return { kind: 'shadow' };
  // ring-offset-* 没有对应的 uno 注册类：按 ring 处理会把外发光环修成实心环，语义被改
  if (head === 'ring' && dir === 'offset') return { kind: 'unregistered' };
  return COLOR_UTILITY_KINDS.includes(head) ? { kind: head } : null;
}

/** 注册类名 → 对应令牌 var：bkms-bg-card → --bkms-bg-card、bg-bkms-neutral-1 → --bkms-neutral-1 */
function varOfClass(target) {
  const idx = typeof target === 'string' ? target.indexOf('bkms-') : -1;
  return idx < 0 ? null : `--${target.slice(idx)}`;
}

export default {
  'no-hardcoded-color': {
    meta: {
      type: 'problem',
      docs: { description: '禁止写死色值，改用主题令牌' },
      fixable: 'code',
      hasSuggestions: true,
      schema: [],
      messages: {
        useClass: '写死色值 {{value}}，改用 uno 注册类 {{target}}',
        useClassUnknown: '写死色值 {{value}}，token 层无同值色值：新增 token 或改用最近的语义类',
        useVar: '写死色值 {{value}}，改用 {{target}}',
        useVarUnknown: '写死色值 {{value}}，token 层无同值色值：先新增 token（src/styles/theme/tokens）',
        shadow: '写死色值 {{value}}，改用 {{utility}}-[…{{target}}]（uno 未注册阴影类，class 内 var() 属例外）',
        unregistered: '写死色值 {{value}}，{{utility}} 未注册 uno 类：先补注册再改（不自动修复，避免语义被改）',
        compound:
          '写死色值 {{value}} 位于 {{utility}} 的复合值（渐变 / 函数参数）里：换成单一注册类会丢内容，请手工改写',
        alpha: '写死色值 {{value}} 带透明度修饰：注册类会把 /alpha 静默丢弃，改用 color-mix 保留半透明',
        suggestClass: '改用 {{target}}（最接近，语义需自行确认）',
        suggestVar: '改用 {{target}}（最接近，语义需自行确认）',
      },
    },
    create(context) {
      const sourceCode = context.sourceCode;
      const locOf = makeLocOf(sourceCode);
      const baseOf = makeBaseOf(sourceCode);
      const reportAt = makeReportAt(context);

      /** inner 是屏蔽 url() 后的副本；rawInner 保留原结构，复合判断必须看它，否则 url 被置空后会误判成单色值 */
      function checkClassToken(node, token, inner, rawInner, base, text, inClass) {
        const [whole, prefix] = token;
        const utility = kindOfUtility(prefix);
        if (!utility) return;
        const hex = inner.match(ANY_COLOR_RE)?.[0];
        if (!hex) return;

        const index = (base ?? node.range[0] + 1) + token.index;
        const report = (extra, length = whole.length) => reportAt(node, base, index, length, extra);

        // shadow / unregistered 都必须排在复合值之前：shadow-[0_0_8px_#fff] 的整串本来就不是
        // 单个色值，先判复合会把它从「阴影例外」降级成通用的 compound 文案
        if (utility.kind === 'shadow') {
          const target = suggestShadowVar(hex);
          report({
            messageId: 'shadow',
            data: { value: hex, target: target ?? 'var(--bkms-shadow-*)', utility: prefix },
          });
          return;
        }

        // 未注册的类（ring-offset-*）只报不修：替换成 ring-* 会改掉语义
        if (utility.kind === 'unregistered') {
          report({ messageId: 'unregistered', data: { value: hex, utility: prefix } });
          return;
        }

        // 复合值（渐变 / 函数参数 / 边框简写 / url 片段）只报不修：整段替换会连其余内容一起抹掉
        if (isCompoundArbitrary(rawInner)) {
          report({ messageId: 'compound', data: { value: hex, utility: prefix } });
          return;
        }

        const target = suggestClass(hex, utility.kind, { dir: utility.dir });
        // 带 /alpha 时注册类的 alpha 会被 uno 静默丢弃（50% 变 100%），改落 color-mix
        const alphaMatch = text.slice(token.index + whole.length).match(ALPHA_SUFFIX_RE);
        if (alphaMatch) {
          const ratio = alphaRatio(alphaMatch[1]);
          const mix = target && ratio ? colorMixClass(prefix, varOfClass(target), ratio) : null;
          report(
            {
              messageId: 'alpha',
              data: { value: hex, target },
              fix:
                mix && inClass
                  ? fixer => fixer.replaceTextRange([index, index + whole.length + alphaMatch[0].length], mix)
                  : undefined,
            },
            whole.length + alphaMatch[0].length,
          );
          return;
        }

        const replace = fixer => fixer.replaceTextRange([index, index + whole.length], target);
        report({
          messageId: target ? 'useClass' : 'useClassUnknown',
          data: { value: hex, target },
          // 非 class 语境（script 里的普通字符串）只提示不改：那里可能只是文案 / 选择器数据
          fix: target && inClass ? replace : undefined,
          // 无同值 token 时给相近候选，灯泡里点选（人工确认语义）
          suggest:
            target || !inClass
              ? undefined
              : nearestClasses(hex, utility.kind, { dir: utility.dir }).map(cls => ({
                  messageId: 'suggestClass',
                  data: { target: targetWithHex(cls) },
                  fix: fixer => fixer.replaceTextRange([index, index + whole.length], cls),
                })),
        });
      }

      function check(node) {
        const text = literalValue(node);
        if (text === null) return;

        const base = baseOf(node, text);
        const inClass = isClassContext(node);
        let inClassToken = false;
        for (const token of text.matchAll(ARBITRARY_RE)) {
          const rawInner = normalizeArbitrary(token[2]);
          const inner = maskUrlRefs(rawInner);
          if (!ANY_COLOR_RE.test(inner)) continue;
          inClassToken = true;
          checkClassToken(node, token, inner, rawInner, base, text, inClass);
        }
        if (inClassToken || inClass) return;

        const propName = propertyNameOf(node);
        const inlineStyle = isInlineStyleContext(node);
        const group = groupOfProperty(propName) ?? (inlineStyle ? 'inline' : null);
        // 普通字符串（href / 文案 / 变量值）里的 hex 只是数据，仅凭形态当色值改写会破坏业务语义
        if (group === null) return;
        // group 非 null 且走到这里时 propName 一定非 null（groupOfProperty(null) 返回 null 已 return），
        // 所以 canFix 等价于 inlineStyle：script 对象字段（Canvas / 三方配置）一律只诊断、不 fix、不给候选
        const canFix = inlineStyle;
        const safe = maskUrlRefs(text);
        const scanBase = base ?? node.range[0] + 1;
        for (const m of safe.matchAll(COLOR_RE)) {
          // 无颜色语境时 3 位 hex 不认（getByText('#101') 这类编号会误报）
          if (group === null && SHORT_HEX_RE.test(m[0])) continue;
          const start = scanBase + m.index;
          const end = start + m[0].length;
          const target = suggestVar(m[0], { group });
          reportAt(node, base, start, m[0].length, {
            messageId: target ? 'useVar' : 'useVarUnknown',
            data: { value: m[0], target },
            fix: target && canFix ? fixer => fixer.replaceTextRange([start, end], target) : undefined,
            suggest:
              target || !canFix
                ? undefined
                : nearestVars(m[0], { group }).map(v => ({
                    messageId: 'suggestVar',
                    data: { target: targetWithHex(v) },
                    fix: fixer => fixer.replaceTextRange([start, end], v),
                  })),
          });
        }
      }

      /** CSS 语境（style 块 / .css 文件）报一处色值：一律给 var()，class 内才给注册类 */
      function reportVarAt(start, raw, group) {
        const end = start + raw.length;
        const target = suggestVar(raw, { group });
        context.report({
          loc: locOf(start, raw.length),
          messageId: target ? 'useVar' : 'useVarUnknown',
          data: { value: raw, target },
          fix: target ? fixer => fixer.replaceTextRange([start, end], target) : undefined,
          suggest: target
            ? undefined
            : nearestVars(raw, { group }).map(v => ({
                messageId: 'suggestVar',
                data: { target: targetWithHex(v) },
                fix: fixer => fixer.replaceTextRange([start, end], v),
              })),
        });
      }

      /** .vue 的 <style> 块 */
      function checkStyleBlock(styleText, blockStart) {
        const text = maskCssComments(styleText);
        for (const decl of text.matchAll(STYLE_DECL_RE)) {
          const value = decl[2];
          const valueStart = blockStart + decl.index + decl[0].lastIndexOf(value);
          const group = groupOfProperty(decl[1]);
          for (const m of maskUrlRefs(value).matchAll(COLOR_RE)) reportVarAt(valueStart + m.index, m[0], group);
        }
      }

      /** 独立 .css 文件（@eslint/css 的 CSS AST：Value 节点的文本与偏移） */
      function checkCssDeclaration(node) {
        const valueNode = node.value;
        if (valueNode?.type !== 'Value') return;
        const text = sourceCode.getText(valueNode);
        const base = valueNode.loc.start.offset;
        const group = groupOfProperty(node.property?.name ?? node.property);
        for (const m of maskUrlRefs(text).matchAll(COLOR_RE)) reportVarAt(base + m.index, m[0], group);
      }

      const isVue = context.filename.endsWith('.vue');
      const scriptVisitor = {
        ...scriptVisitors(check),
        Program() {
          if (!isVue) return;
          for (const block of styleBlocks(sourceCode)) checkStyleBlock(block.text, block.start);
        },
      };
      return { ...withTemplate(context, templateVisitors(check), scriptVisitor), Declaration: checkCssDeclaration };
    },
  },

  'no-default-palette': {
    meta: {
      type: 'problem',
      docs: { description: '禁止使用 uno 默认调色板类名' },
      schema: [],
      messages: {
        banned: '{{value}} 是 uno 默认调色板，属写死色值的间接形态：改用 bkms-* 注册类或语义 shortcut',
      },
    },
    create(context) {
      const locOfMatch = makeMatchLoc(context.sourceCode);

      function check(node) {
        const text = literalValue(node);
        if (text === null || !isClassContext(node)) return;
        for (const m of text.matchAll(UNO_PALETTE_RE)) {
          context.report({
            node,
            loc: locOfMatch(node, text, m),
            messageId: 'banned',
            data: { value: m[0] },
          });
        }
      }
      return withTemplate(context, templateVisitors(check), scriptVisitors(check));
    },
  },

  'prefer-uno-class': {
    meta: {
      type: 'problem',
      docs: { description: 'class 内必须使用 uno 注册类，禁止 var() 任意值' },
      fixable: 'code',
      hasSuggestions: true,
      schema: [],
      messages: {
        banned: 'class 内禁止 var() 任意值（{{value}}）：改用 uno 注册类 {{target}}',
        bannedUnknown: 'class 内禁止 var() 任意值（{{value}}）：该令牌无注册类，先补 uno 注册',
        unregistered: 'class 内禁止 var() 任意值（{{value}}）：{{utility}} 工具类未注册 uno 类，先补注册',
        crossLayer: 'class 内禁止 var() 任意值（{{value}}）：{{target}} 与源令牌不同层，值相同但语义会分叉，确认后再改',
        compound:
          'class 内禁止 var() 任意值（{{value}}）：任意值中还含 var() 之外的结构（渐变 / 边框简写 / 回退值 / alpha 等），整类替换会丢结构，请手工改写',
        alpha: 'class 内禁止 var() 任意值（{{value}}）：注册类会丢弃 /alpha，改用 {{target}}',
        suggestClass: '改用 {{target}}（跨令牌层，语义需自行确认）',
      },
    },
    create(context) {
      const baseOf = makeBaseOf(context.sourceCode);
      const reportAt = makeReportAt(context);

      function check(node) {
        const text = literalValue(node);
        if (text === null || !isClassContext(node)) return;
        const base = baseOf(node, text);
        const scanBase = base ?? node.range[0] + 1;
        for (const token of text.matchAll(ARBITRARY_RE)) {
          const [whole, prefix, inner] = token;
          const name = inner.match(VAR_ONE_RE)?.[1];
          if (!name || !isThemeVar(name)) continue;
          const singleVar = VAR_ONLY_RE.test(inner.trim());

          const utility = kindOfUtility(prefix);
          // 非颜色工具类（rounded-[var(--bkms-radius-card)] 这类）由各自维度的规则认领：
          // 在这里落 bannedUnknown 会给出「该令牌无注册类」这种事实错误的 error
          if (!utility) continue;
          // 例外（uno.config 规则 4/5）：阴影类未注册（shadow-[…var(--bkms-*) ] 是唯一写法）；
          // color-mix 是半透明场景的合法写法
          if (utility.kind === 'shadow' || inner.includes('color-mix(')) continue;

          const start = scanBase + token.index;

          // 缺注册的是工具类本身（ring-offset-*），不是令牌：不能复用 bannedUnknown 的文案
          if (utility.kind === 'unregistered') {
            reportAt(node, base, start, whole.length, {
              messageId: 'unregistered',
              data: { value: name, utility: prefix },
            });
            continue;
          }

          const target = suggestClass(hexOfVar(name), utility.kind, { dir: utility.dir, name });
          const end = start + whole.length;
          const replace = fixer => fixer.replaceTextRange([start, end], target);
          // 源是色阶 token、目标是语义类（或反过来）：值相同但层不同，语义层将来分叉就改错了
          const crossLayer = Boolean(target) && isCrossLayer(name, target);

          // 带 /alpha 时注册类会把 alpha 静默丢弃：用源令牌本身拼 color-mix，alpha 和层都不变。
          // 跨层也走这里——把任意值换成注册类（含 suggestion）同样会留下孤立的 `/50`。
          const alphaMatch = text.slice(token.index + whole.length).match(ALPHA_SUFFIX_RE);
          if (alphaMatch) {
            const ratio = alphaRatio(alphaMatch[1]);
            const mix = ratio ? colorMixClass(prefix, name, ratio) : null;
            reportAt(node, base, start, whole.length + alphaMatch[0].length, {
              messageId: singleVar ? 'alpha' : 'compound',
              data: { value: name, target: mix ?? 'color-mix' },
              fix:
                singleVar && mix
                  ? fixer => fixer.replaceTextRange([start, end + alphaMatch[0].length], mix)
                  : undefined,
            });
            continue;
          }

          reportAt(node, base, start, whole.length, {
            messageId: !singleVar ? 'compound' : crossLayer ? 'crossLayer' : target ? 'banned' : 'bannedUnknown',
            data: { value: name, target },
            fix: singleVar && target && !crossLayer ? replace : undefined,
            suggest:
              singleVar && crossLayer
                ? [{ messageId: 'suggestClass', data: { target: targetWithHex(target) }, fix: replace }]
                : undefined,
          });
        }
      }
      return withTemplate(context, templateVisitors(check), scriptVisitors(check));
    },
  },

  'no-foreign-var': {
    meta: {
      type: 'problem',
      docs: { description: 'var() 只放行 --bkms-* 与同文件局部变量' },
      schema: [],
      messages: {
        banned: 'var({{value}}) 不在白名单：只放行 --bkms-*（及同文件内定义的局部变量）',
      },
    },
    create(context) {
      const sourceCode = context.sourceCode;
      const baseOf = makeBaseOf(sourceCode);
      const locOf = makeLocOf(sourceCode);
      // 同文件局部变量：.vue 的 <style> 块、.css 整份文件都在 sourceCode.text 里
      const locals = new Set([...sourceCode.text.matchAll(/(--[\w-]+)\s*:/g)].map(m => m[1]));

      /** 从绝对偏移开始扫 var()：template / script / style 块 / .css 共用一条路径 */
      function scanVars(text, start, node) {
        for (const m of text.matchAll(VAR_RE)) {
          if (isThemeVar(m[1]) || locals.has(m[1])) continue;
          // `var(--注入变量, var(--bkms-*))` 是有意的主题扩展点：外部可覆盖，未覆盖时回退到令牌
          const call = varCallText(text, m.index);
          const fallback = call.slice(call.indexOf(',') + 1);
          if (call.includes(',') && /var\(\s*--bkms-/.test(fallback)) continue;
          context.report({
            loc: start === null ? node.loc : locOf(start + m.index, m[0].length),
            messageId: 'banned',
            data: { value: m[1] },
          });
        }
      }

      function check(node) {
        const text = literalValue(node);
        if (text === null) return;
        scanVars(text, baseOf(node, text), node);
      }

      /** .vue 的 <style> 块：内容不是 Literal，只能从 documentFragment 取文本（注释置空） */
      function checkStyleBlock(styleText, blockStart) {
        scanVars(maskCssComments(styleText), blockStart);
      }

      /** 独立 .css：@eslint/css 的 Declaration.value 是 Value 节点 */
      function checkCssDeclaration(node) {
        const valueNode = node.value;
        if (valueNode?.type !== 'Value') return;
        scanVars(sourceCode.getText(valueNode), valueNode.loc.start.offset);
      }

      const isVue = context.filename.endsWith('.vue');
      const scriptVisitor = {
        ...scriptVisitors(check),
        Program() {
          if (!isVue) return;
          for (const block of styleBlocks(sourceCode)) checkStyleBlock(block.text, block.start);
        },
      };
      return { ...withTemplate(context, templateVisitors(check), scriptVisitor), Declaration: checkCssDeclaration };
    },
  },
};
