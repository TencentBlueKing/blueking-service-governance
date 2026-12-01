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
 * theme-lint/rules/radius —— 圆角维度规则
 *
 *   no-hardcoded-radius  写死圆角长度与形状值（rounded-[6px]、border-radius: 0、50%、999px）  warn
 *   prefer-radius-class  圆角必须走注册类：uno 内置刻度 / 尺度档 / 尺度档直连  warn
 *   no-stacked-radius    同一元素的多个圆角类压在同一角上（静态 class 与 :class 绑定都查）  error
 *
 * 与颜色最大的差别：同值一对多是常态（md 档有 base/field/control/card/overlay/tab/menu 七个语义档），
 * 所以只有「同值档位唯一且场景明确」才自动修，其余一律给候选由人挑场景；无场景词时 base 兜底。
 * 零值（0 / 0px / 0%）映射 none 形状档唯一，直接自动修；形状档不进语义候选池。
 * 非零百分比与 ≥100px 都读不到元素几何（非正方形上 50% 是椭圆、100px 可能带直边，
 * 9999px 是胶囊），只给人工确认的建议，不自动改形状。
 */
import {
  isRadiusScaleVar,
  isRadiusSemanticVar,
  isRadiusShapeVar,
  nearestRadiusSemantics,
  radiusScaleVarPx,
  radiusSemantics,
} from '../map.mjs';
import {
  arbitraryUtilities,
  classTokens,
  createThemeRule,
  isClassContext,
  isInlineStyleContext,
  maskCssComments,
  propertyNameOf,
  selectorOf,
  STYLE_DECL_RE,
  VAR_RE,
  varCallText,
} from './shared.mjs';

/** 圆角工具类：rounded / rounded-t / rounded-tl（两字母方向必须排在单字母前，否则 tl 会被拆成 t + l） */
const RADIUS_CLASS_RE = /^rounded(?:-(tl|tr|bl|br|t|r|b|l))?(?:-(.+))?$/;
/** uno 内置圆角刻度：值随根字号浮动（项目根字号 12px），不是令牌 */
const UNO_RADIUS_SCALE = ['sm', 'md', 'lg', 'xl', '2xl', '3xl'];
/** uno 内置形状类：换成项目注册的 rounded-bkms-none / rounded-bkms-full */
const SHAPE_BUILTIN = ['none', 'full'];
/**
 * 非 class 语境可判定为圆角类名的形态：任意值（rounded-[…]）与注册类（rounded-bkms-*），含方向。
 * 裸 rounded / rounded-lg 在 title、文案里是常见英文词，按类名判会误报。
 */
const RADIUS_LOOKS_LIKE_CLASS_RE = /^rounded(?:-(?:tl|tr|bl|br|t|r|b|l))?-(?:\[|bkms-)/;
/** 圆角属性名：kebab（border-radius / border-top-left-radius）与 camel（borderRadius）通吃 */
const RADIUS_PROPERTY_RE = /^border[-]?(?:top|bottom)?[-]?(?:left|right)?[-]?radius$/i;
/** 声明尾部的 !important：只替换值本体，标记保留 */
const IMPORTANT_RE = /\s*!important\s*$/i;
/** 内联 style / script 字符串里的圆角声明（属性名不一定能拿到，只能按文本扫） */
const RADIUS_DECL_TEXT_RE = /border-radius\s*:\s*([^;}"']+)/g;
/** 圆角类覆盖的角：整体与 t/r/b/l 会压到别的方向上，tl/tr/br/bl 只占单角 */
const RADIUS_CORNERS = {
  '': ['tl', 'tr', 'br', 'bl'],
  t: ['tl', 'tr'],
  r: ['tr', 'br'],
  b: ['br', 'bl'],
  l: ['tl', 'bl'],
  tl: ['tl'],
  tr: ['tr'],
  br: ['br'],
  bl: ['bl'],
};
/** 叠加判定放宽到 uno 内置刻度：叠加本身就违规，不必先要求它走注册类 */
const RADIUS_CLASS_TAIL_RE = /^(?:bkms-[\w-]+|\[[^\]]*\]|none|full|sm|md|lg|xl|2xl|3xl)$/;
/**
 * 场景词 → 语义档：只用于候选排序（6px 有七个同值档，base 为无场景归属时的兜底）。
 * 命不中不报错，由 radiusSemantics 把 base 排到最前。
 */
const RADIUS_HINTS = [
  [/popover|dropdown|tooltip|dialog|modal|overlay|notify|message/i, 'overlay'],
  [/menu|nav|sidebar/i, 'menu'],
  [/tab/i, 'tab'],
  [/tag|badge/i, 'tag'],
  [/input|field|textarea|search|select/i, 'field'],
  [/scroll|thumb/i, 'scroll'],
  [/btn|button|radio|switch|pagination|cascader|picker|upload|collapse/i, 'control'],
  [/card|panel|box|section|wrapper/i, 'card'],
];

/**
 * 两个分支是否可能同时生效：只有同一三元表达式的 then/else（或对象取反键）互斥；
 * 无条件项、不同三元之间、以及顶层三元的不同条件都可能共存。
 */
function branchesMayCoexist(a, b) {
  if (!a || !b) return true;
  // 嵌套三元保守跳过：所有 token 共享 skip 组，恒判不共存
  if (a.startsWith('skip') && b.startsWith('skip')) return false;
  if (a === b) return true;
  const groupOf = s => {
    const id = s.match(/^(arr|top)(\d+):/);
    if (id) return { group: `${id[1]}${id[2]}`, dir: s.slice(id[0].length) };
    // 嵌套三元保守跳过：每个 token 独享一个 group，永不判为叠加
    if (s.startsWith('skip')) return { group: s, dir: '' };
    const obj = s.match(/^obj:(.+)$/);
    if (obj) return { group: 'obj', dir: obj[1] };
    return { group: '', dir: s };
  };
  const ga = groupOf(a);
  const gb = groupOf(b);
  if (ga.group !== gb.group) return true;
  if (ga.dir === gb.dir) return true;
  if (ga.group === 'obj') return ga.dir.replace(/^!/, '') !== gb.dir.replace(/^!/, '');
  return !((ga.dir === 'then' && gb.dir === 'else') || (ga.dir === 'else' && gb.dir === 'then'));
}

/** class 里的圆角类名：内置刻度 / 档位类 / 档位任意值 / 未注册的 var 任意值 */
function checkRadiusClassName(node, className, start, text, h, fixable) {
  const radius = radiusClassOf(className);
  if (!radius) return;
  const { dir, tail } = radius;
  const hint = radiusHintOf(text);
  const classOf = t => radiusClassNameOf(dir, t.label);

  // rounded-[var(--bkms-radius-*)]：形状档合法，语义令牌只差注册类，尺度档只给候选
  if (tail?.startsWith('[') && tail.endsWith(']')) {
    const inner = radiusArbitrary(tail.slice(1, -1));
    // 整段必须是单个 var()：含 var() 的复合表达式换注册类会丢结构，只报不修。
    // px / 百分比 / 0 由 no-hardcoded-radius 诊断；rem / 关键字等 opaque 值它不认，这里兜住避免门禁漏报。
    if (!/^var\(\s*--bkms-radius-[\w-]+\s*\)$/.test(inner)) {
      if (inner.includes('var(') || radiusValueOf(inner).kind === 'opaque') {
        h.report(node, start, className.length, {
          messageId: inner.includes('var(') ? 'compound' : 'opaque',
          data: { value: inner },
        });
      }
      return;
    }
    const name = inner.match(/var\(\s*(--bkms-radius-[\w-]+)\s*\)/)?.[1];
    if (!name) return;
    if (isRadiusShapeVar(name)) return;
    if (isRadiusScaleVar(name)) {
      const { candidates } = radiusCandidates(radiusScaleVarPx(name), hint);
      h.report(node, start, className.length, {
        messageId: 'bannedStep',
        data: { value: name, targets: candidates.map(classOf).join(' / ') },
        suggest: fixable
          ? h.suggest(
              candidates,
              'suggestRadius',
              t => h.replace(start, className.length, classOf(t)),
              t => `${classOf(t)}（${t.px}px）`,
            )
          : undefined,
      });
      return;
    }
    // 语义档必须真的存在：拼错时 auto-fix 会产出 uno 没注册的类名，比不修更伤
    if (!isRadiusSemanticVar(name)) {
      h.report(node, start, className.length, { messageId: 'unknownSemantic', data: { value: name } });
      return;
    }
    const label = name.replace('--bkms-radius-', '');
    h.report(node, start, className.length, {
      messageId: 'unregistered',
      data: { value: name, target: radiusClassNameOf(dir, label) },
      fix: fixable ? h.replace(start, className.length, radiusClassNameOf(dir, label)) : undefined,
    });
    return;
  }

  // 注册类（rounded-bkms-*）：语义档与形状档合法，尺度档只在迁移过渡期允许
  if (tail?.startsWith('bkms-')) {
    // 档位存在才算档位：uno 不会为不存在的档位生成类，报它既非事实也给不出候选
    const scale = `--bkms-radius-${tail.slice('bkms-'.length)}`;
    if (isRadiusShapeVar(scale)) return;
    const px = radiusScaleVarPx(scale);
    if (px === null) return;
    const { candidates } = radiusCandidates(px, hint);
    h.report(node, start, className.length, {
      messageId: 'bannedStep',
      data: { value: className, targets: candidates.map(classOf).join(' / ') },
      suggest: fixable
        ? h.suggest(
            candidates,
            'suggestRadius',
            t => h.replace(start, className.length, classOf(t)),
            t => `${classOf(t)}（${t.px}px）`,
          )
        : undefined,
    });
    return;
  }

  if (tail && SHAPE_BUILTIN.includes(tail)) {
    const target = radiusClassNameOf(dir, tail);
    h.report(node, start, className.length, {
      messageId: 'useBuiltinShape',
      data: { value: className, target },
      fix: fixable ? h.replace(start, className.length, target) : undefined,
    });
    return;
  }

  // 未注册的尾巴（rounded-foo）不是本规则的目标
  if (tail && !UNO_RADIUS_SCALE.includes(tail)) return;

  // 裸 rounded / rounded-t 与内置刻度（rounded-lg）：值随根字号浮动，换算不出可靠档位
  h.report(node, start, className.length, { messageId: 'bannedScale', data: { value: className } });
}

/** class 里的圆角任意值：rounded[-方向]-[6px] */
function checkRadiusClassText(node, text, h, fixable) {
  const base = h.baseOf(node, text);
  const scanBase = base ?? node.range[0] + 1;
  const hint = radiusHintOf(text);
  for (const utility of arbitraryUtilities(text, scanBase)) {
    const radius = radiusClassOf(utility.prefix);
    if (!radius) continue;
    checkRadiusValue(node, radiusArbitrary(utility.inner), h, {
      mode: 'class',
      dir: radius.dir,
      hint,
      span: {
        start: base === null ? null : utility.start,
        length: utility.whole.length,
        fixable: fixable && base !== null,
      },
    });
  }
}

/** 独立 .css 的 Declaration */
function checkRadiusCss(node, h) {
  const valueNode = node.value;
  if (valueNode?.type !== 'Value') return;
  const property = node.property?.name ?? node.property;
  if (!RADIUS_PROPERTY_RE.test(property)) return;
  const text = h.sourceCode.getText(valueNode);
  const raw = text.replace(IMPORTANT_RE, '').trim();
  const hint = radiusHintOf(selectorOf(h.sourceCode.text, valueNode.loc.start.offset));
  checkRadiusValue(null, raw, h, {
    mode: 'var',
    hint,
    multiline: true,
    span: { start: valueNode.loc.start.offset + text.indexOf(raw), length: raw.length, fixable: true },
  });
}

/** 圆角声明里的尺度档直连（border-radius: var(--bkms-radius-md)）：尺度档只该被语义层引用 */
function checkRadiusScaleVar(node, text, start, h) {
  for (const m of text.matchAll(VAR_RE)) {
    if (isRadiusShapeVar(m[1])) continue;
    if (!isRadiusScaleVar(m[1])) continue;
    const px = radiusScaleVarPx(m[1]);
    const { candidates } = radiusCandidates(px);
    const at = start === null ? null : start + m.index;
    // VAR_RE 只吃到令牌名，不含右括号；按配对括号取整段，避免建议留下多出来的 )
    const length = varCallText(text, m.index).length;
    h.report(node, at, length, {
      messageId: 'bannedVar',
      data: { value: m[1], targets: candidates.map(t => t.label).join(' / ') },
      suggest: h.suggest(
        candidates,
        'suggestRadius',
        t => h.replace(at, length, `var(${t.name})`),
        t => `var(${t.name})（${t.px}px）`,
      ),
    });
  }
}

/** .vue 的 <style> 块 */
function checkRadiusStyleBlock({ text: styleText, start }, h) {
  const text = maskCssComments(styleText);
  for (const decl of text.matchAll(STYLE_DECL_RE)) {
    if (!RADIUS_PROPERTY_RE.test(decl[1])) continue;
    const raw = decl[2].replace(IMPORTANT_RE, '').trim();
    const valueStart = start + decl.index + decl[0].indexOf(raw);
    checkRadiusValue(null, raw, h, {
      mode: 'var',
      hint: radiusHintOf(selectorOf(text, decl.index)),
      multiline: true,
      span: { start: valueStart, length: raw.length, fixable: true },
    });
  }
}

/** 内联 style / script 字符串：属性名已知就用整串，否则扫 border-radius: 声明 */
function checkRadiusText(node, text, h) {
  const base = h.baseOf(node, text);
  const scanBase = base ?? node.range[0] + 1;
  const hint = radiusHintOf(text);
  const property = propertyNameOf(node);
  // 此处只处理内联 style 与 script 字段：只有内联 style 可确认是 CSS 消费；
  // script 对象字段可能是 Canvas / 三方配置，只诊断不改写（独立 CSS / <style> 走 checkStyle/CSS 路径，不经过这里）
  const fixable = isInlineStyleContext(node) && base !== null;
  if (property && RADIUS_PROPERTY_RE.test(property)) {
    const raw = text.replace(IMPORTANT_RE, '').trim();
    checkRadiusValue(node, raw, h, {
      mode: 'var',
      hint,
      span: {
        start: base === null ? null : scanBase + text.indexOf(raw),
        length: raw.length,
        fixable,
      },
    });
    return;
  }
  for (const m of text.matchAll(RADIUS_DECL_TEXT_RE)) {
    const raw = m[1].replace(IMPORTANT_RE, '').trim();
    checkRadiusValue(node, raw, h, {
      mode: 'var',
      hint,
      span: {
        start: base === null ? null : scanBase + m.index + m[0].length - m[1].length + m[1].indexOf(raw),
        length: raw.length,
        fixable,
      },
    });
  }
}

/**
 * 一个圆角值。span 是「要被整体替换掉的文本」：class 场景是整个类名（rounded-[4px]），
 * 声明场景是值本体（4px）——两者长度不同，拿值长度当替换长度会留下残片。
 */
function checkRadiusValue(node, raw, h, { mode, dir, hint, span, multiline }) {
  const value = raw.trim();
  const parts = value.split(/\s+/);
  // 多值简写一律报：令牌化后四角并列同样逐角跟改，语义归属也读不出来
  if (parts.length > 1) {
    const split = compoundSplit(value);
    h.report(node, span.start, span.length, {
      messageId: 'compound',
      data: { value },
      suggest: split && span.start !== null ? compoundSuggestions(split, span, h, multiline) : undefined,
    });
    return;
  }
  const parsed = radiusValueOf(value);
  if (parsed.kind === 'zero') {
    reportShapeValue(node, value, h, { mode, dir, span });
    return;
  }
  if (parsed.kind === 'percent' || parsed.kind === 'large') {
    reportUncertainShape(node, value, parsed.kind, h, { mode, dir, span });
    return;
  }
  if (parsed.kind !== 'px') return;
  reportRadiusValue(node, value, parsed.px, h, { mode, dir, hint, span });
}

/**
 * 同一 class / @apply 里的圆角类叠加：两个类的覆盖角有交集就报。
 * 带变体前缀（hover: / dark: / [&>*]:）的令牌跳过——它们作用于别的状态，不算叠加。
 * branchOf 区分互斥表达式分支，只有同分支的类才可能同时生效。
 */
function checkStackedRadius(node, text, base, h, branchOf = () => '', locatable = true) {
  const list = [];
  const seen = new Set();
  // 裸 token 管静态 class 与字符串外的表达式；字符串字面量内部再扫一遍，
  // 否则 :class="['a', 'b']" 与 :class="{ 'a': ok }" 这两种主流写法整段漏检
  const candidates = [];
  for (const m of text.matchAll(/[^\s"'`]+/g)) candidates.push({ raw: m[0], start: m.index });
  for (const m of text.matchAll(/'([^']*)'|"([^"]*)"|`([^`]*)`/g)) {
    const inner = m[1] ?? m[2] ?? m[3] ?? '';
    for (const t of inner.matchAll(/[^\s]+/g)) candidates.push({ raw: t[0], start: m.index + 1 + t.index });
  }
  for (const { raw, start } of candidates) {
    if (raw.includes(':')) continue;
    const name = raw.replace(/^!/, '');
    const radius = radiusClassOf(name);
    if (!radius) continue;
    if (radius.tail !== undefined && !RADIUS_CLASS_TAIL_RE.test(radius.tail)) continue;
    const tokenStart = base + start + raw.length - name.length;
    // 裸 token 与字符串扫描会命中同一个位置，按偏移去重
    if (seen.has(tokenStart)) continue;
    seen.add(tokenStart);
    list.push({
      name,
      start: tokenStart,
      corners: RADIUS_CORNERS[radius.dir ?? ''],
      branch: branchOf(start + raw.length - name.length),
    });
  }
  // 两轮扫描打乱了源码顺序，按偏移还原，建议里「删哪个」才符合阅读顺序
  list.sort((a, b) => a.start - b.start);
  for (let i = 1; i < list.length; i++) {
    // 同名类重复写不构成叠加：uno 对同一个类只生成一条规则，谁赢都一样
    const conflict = list
      .slice(0, i)
      .find(
        p =>
          p.name !== list[i].name &&
          branchesMayCoexist(p.branch, list[i].branch) &&
          p.corners.some(c => list[i].corners.includes(c)),
      );
    if (!conflict) continue;
    // 留哪个由人定：整体档与方向档谁是错的取决于设计意图，两条建议各删一个
    // 删类名连带吃掉一侧空格，否则留下连续空格；@apply 后面的空格属于指令，只能往后吃
    const drop = target => {
      if (!locatable) return undefined;
      const end = target.start + target.name.length;
      const source = h.sourceCode.text;
      if (/\s/.test(source[end] ?? '')) return h.replace(target.start, target.name.length + 1, '');
      const stripBefore =
        /\s/.test(source[target.start - 1] ?? '') && !/@apply\s+$/.test(source.slice(0, target.start));
      return stripBefore
        ? h.replace(target.start - 1, target.name.length + 1, '')
        : h.replace(target.start, target.name.length, '');
    };
    h.report(node, locatable ? list[i].start : null, list[i].name.length, {
      messageId: 'stacked',
      data: { value: list[i].name, conflict: conflict.name },
      suggest: [
        { messageId: 'dropLater', data: { value: list[i].name }, fix: drop(list[i]) },
        { messageId: 'dropEarlier', data: { value: conflict.name }, fix: drop(conflict) },
      ],
    });
  }
}

/** 多值简写里「两侧清零 + 两侧同语义」的拆分：只认 0 x x 0 / x 0 0 x 两种历史形态 */
function compoundSplit(value) {
  const parts = value.split(/\s+/);
  if (parts.length !== 4) return null;
  const isNone = p => ['none', 'var(--bkms-radius-none)'].includes(p.toLowerCase()) || radiusValueOf(p).kind === 'zero';
  const [tl, tr, br, bl] = parts;
  const norm = p => (isNone(p) ? 'none' : p.toLowerCase());
  if (norm(tl) !== norm(bl) || norm(tr) !== norm(br)) return null;
  if (isNone(tl) && !isNone(tr)) {
    return { overall: tr, cleared: ['border-start-start-radius', 'border-end-start-radius'] };
  }
  if (isNone(tr) && !isNone(tl)) {
    return { overall: tl, cleared: ['border-start-end-radius', 'border-end-end-radius'] };
  }
  return null;
}

/**
 * 拆开建议 = 整体语义 + 单角清零。整体已是指令牌就直接用，px / 形状值走候选映射；
 * 尺度档直连与未知值不猜——猜错等于替人换语义。
 * CSS 语境按原声明缩进换行，内联 style / script 字符串里换行会破坏值，只能单行。
 */
function compoundSuggestions({ overall, cleared }, span, h, multiline) {
  const source = h.sourceCode.text;
  const decl = declarationSpanOf(source, span);
  if (!decl) return undefined;
  const suffix = /!important/i.test(source.slice(decl.start, decl.start + decl.length)) ? ' !important' : '';
  const lineIndent = source.slice(source.lastIndexOf('\n', decl.start - 1) + 1, decl.start).match(/^\s*/)?.[0];
  const joiner = multiline ? `;\n${lineIndent || '  '}` : '; ';
  const build = name =>
    [`border-radius: ${name}${suffix}`, ...cleared.map(p => `${p}: var(--bkms-radius-none)${suffix}`)].join(joiner);
  const one = target => [
    { messageId: 'suggestSplit', data: { target }, fix: h.replace(decl.start, decl.length, build(target)) },
  ];

  const varName = overall.match(/^var\(\s*(--bkms-radius-[\w-]+)\s*\)$/)?.[1];
  if (varName) {
    if (!isRadiusSemanticVar(varName) && !isRadiusShapeVar(varName)) return undefined;
    return one(overall);
  }
  const parsed = radiusValueOf(overall);
  if (parsed.kind !== 'px') return undefined;
  return h.suggest(
    radiusCandidates(parsed.px).candidates,
    'suggestSplit',
    t => h.replace(decl.start, decl.length, build(`var(${t.name})`)),
    t => `var(${t.name})`,
  );
}

/**
 * 值 span → 整条声明 span。拆开建议要换掉 `border-radius: <值> [!important]` 整条：
 * 只换值会把属性名留在前面、把 !important 留在末尾，应用后就是重复声明。
 * script 对象（borderRadius: '…'）的值外层是引号，扫不到「属性:」，返回 null 表示不给建议。
 */
function declarationSpanOf(source, span) {
  let start = span.start;
  while (start > 0 && /\s/.test(source[start - 1])) start -= 1;
  if (source[start - 1] !== ':') return null;
  start -= 1;
  while (start > 0 && /\s/.test(source[start - 1])) start -= 1;
  const nameEnd = start;
  while (start > 0 && /[\w-]/.test(source[start - 1])) start -= 1;
  if (start === nameEnd) return null;
  let end = span.start + span.length;
  const tail = /^\s*!important/i.exec(source.slice(end, end + 16));
  if (tail) end += tail[0].length;
  return { start, length: end - start };
}

/**
 * :class 表达式里各 token 所在的互斥分支：
 * 三元 then/else、对象里条件互为取反的两个 key 不会同时生效，不按叠加报。
 * 其余条件（含不同条件文本）都可能同时为真，一律保持同分支告警。
 * getText 带 HTML 属性外层引号，先剥掉再按 JS 表达式解析。
 */
/** 顶层是否出现多个 ?：嵌套三元无法用单个冒号配对，分支判定不可靠 */
function hasNestedTernary(text) {
  let count = 0;
  let depth = 0;
  let quote = null;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quote) {
      if (c === '\\') i++;
      else if (c === quote) quote = null;
      continue;
    }
    if (c === '"' || c === "'" || c === '`') {
      quote = c;
      continue;
    }
    if (c === '(' || c === '[' || c === '{') depth++;
    else if (c === ')' || c === ']' || c === '}') depth--;
    else if (c === '?' && depth === 0 && ++count > 1) return true;
  }
  return false;
}

/** 节点是否位于 :class 绑定表达式内——绑定层统一检查，字面量层跳过 */
function isInsideClassBinding(node) {
  let p = node.parent;
  while (p) {
    if (p.type === 'VExpressionContainer') return true;
    if (p.type === 'VAttribute' || p.type === 'VElement') return false;
    p = p.parent;
  }
  return false;
}

function makeBranchKeyOf(text) {
  const wrapped = text.length >= 2 && (text[0] === '"' || text[0] === "'") && text.at(-1) === text[0];
  const expr = wrapped ? text.slice(1, -1) : text;
  const at = start => start - (wrapped ? 1 : 0);

  // 数组里的三元：topLevelIndex 会把方括号内的 ? 视为嵌套而漏掉。
  // 逐元素识别内联三元，用 then:/else: 作互斥 key（不绑条件文本，两个三元之间仍可能同时为真）；
  // 不含三元的元素保持默认分支，真并发数组照常报叠加。
  if (expr.trimStart().startsWith('[') && expr.trimEnd().endsWith(']')) {
    const open = expr.indexOf('[');
    const close = expr.lastIndexOf(']');
    const items = splitTopLevel(expr.slice(open + 1, close), ',');
    const ternaries = [];
    for (const item of items) {
      const q = topLevelIndex(item.text, '?');
      if (q < 0) continue;
      // 嵌套三元的 ? / : 在同一括号深度，配不对就会把内层 else 误当外层 else
      if (hasNestedTernary(item.text)) return () => 'skip';
      const c = topLevelIndex(item.text.slice(q + 1), ':');
      ternaries.push({
        id: ternaries.length,
        start: open + 1 + item.start,
        length: item.text.length,
        question: q,
        colon: c < 0 ? -1 : q + 1 + c,
      });
    }
    if (ternaries.length) {
      return start => {
        const pos = at(start);
        for (const t of ternaries) {
          const rel = pos - t.start;
          if (rel < 0 || rel >= t.length) continue;
          if (rel <= t.question) return `arr${t.id}:cond`;
          return t.colon < 0 || rel < t.colon ? `arr${t.id}:then` : `arr${t.id}:else`;
        }
        return '';
      };
    }
  }

  if (expr.trimStart().startsWith('{') && expr.trimEnd().endsWith('}')) {
    const innerStart = expr.indexOf('{') + 1;
    const inner = expr.slice(innerStart, expr.lastIndexOf('}'));
    const entries = splitTopLevel(inner, ',').map(entry => {
      const colon = topLevelIndex(entry.text, ':');
      const cond =
        colon < 0
          ? ''
          : entry.text
              .slice(colon + 1)
              .trim()
              .replace(/\s+/g, '');
      return {
        start: innerStart + entry.start,
        end: innerStart + entry.start + entry.text.length,
        cond,
      };
    });
    const [first, second] = entries;
    const exclusive =
      entries.length === 2 &&
      first.cond &&
      second.cond &&
      first.cond.replace(/^!/, '') === second.cond.replace(/^!/, '') &&
      first.cond.startsWith('!') !== second.cond.startsWith('!');
    if (!exclusive) return () => '';
    return start => {
      const entry = entries.find(e => at(start) >= e.start && at(start) < e.end);
      return entry ? `obj:${entry.cond}` : '';
    };
  }
  const question = topLevelIndex(expr, '?');
  if (question >= 0) {
    if (hasNestedTernary(expr)) return () => 'skip';
    const colonOffset = topLevelIndex(expr.slice(question + 1), ':');
    const colon = colonOffset < 0 ? -1 : question + 1 + colonOffset;
    const thenKey = 'top0:then';
    const elseKey = 'top0:else';
    return start => {
      const pos = at(start);
      if (pos <= question) return 'cond';
      return colon < 0 || pos < colon ? thenKey : elseKey;
    };
  }
  return () => '';
}

/** :class 绑定拿到的是源码原文，字符串里的 \n 会黏在类名上；等长置空保持偏移 */
function maskJsEscapes(text) {
  return text.replace(/\\(?:.|\r?\n)/g, m => ' '.repeat(m.length));
}

/** uno 用 `_` 转义空格，判定前先还原 */
function radiusArbitrary(inner) {
  return inner.replace(/_/g, ' ').trim();
}

/** 同值语义档；档位里没有同值时（2px / 10px）退到最近档位 */
function radiusCandidates(px, hint) {
  const same = radiusSemantics(px, hint);
  return same.length ? { candidates: same, exact: true } : { candidates: nearestRadiusSemantics(px), exact: false };
}

/** 圆角注册类名：rounded-bkms-{语义|形状}，方向保留；语义档与色阶 text-bkms-* 同形 */
function radiusClassNameOf(dir, label) {
  return `rounded-${dir ? `${dir}-` : ''}bkms-${label}`;
}

/** 圆角工具类拆解：rounded-t-[6px] → { dir: 't', tail: '[6px]' }；不是圆角类返回 null */
function radiusClassOf(className) {
  const m = className.match(RADIUS_CLASS_RE);
  return m ? { dir: m[1], tail: m[2] } : null;
}

function radiusHintOf(text) {
  return RADIUS_HINTS.find(([re]) => re.test(text))?.[1];
}

/**
 * 圆角值归类：zero（0 / 0%）/ percent（非零百分比）/ large（≥100px）/ px / opaque（关键字等）。
 * zero 映射 none 形状档；percent / large 与 full 档几何不等价，只给人工确认的建议。
 * 只认 px：rem/em 在项目里没有可依赖的基准（根字号被设成 12px），换算只会更错。
 */
function radiusValueOf(raw) {
  const value = raw.trim().toLowerCase();
  if (/^0(?:\.0+)?(?:px)?$/.test(value)) return { kind: 'zero' };
  if (/^-?\d+(?:\.\d+)?%$/.test(value)) {
    return Number.parseFloat(value) === 0 ? { kind: 'zero' } : { kind: 'percent' };
  }
  const m = value.match(/^(-?\d+(?:\.\d+)?)px$/);
  if (!m) return { kind: 'opaque' };
  const px = Number(m[1]);
  if (px === 0) return { kind: 'zero' };
  // ≥100px 也可能是大尺寸元素上的带直边圆角方形，不能从数值推出「原本是胶囊」
  if (px >= 100) return { kind: 'large' };
  return { kind: 'px', px };
}

/**
 * 写死圆角上报一处。mode 决定修复产物：class 落语义类（保留方向），CSS 落 var()。
 * 只有「同值语义档唯一且场景明确」才自动改——同值多个时语义由场景决定，替人选就是引入漂移。
 */
function reportRadiusValue(node, raw, px, h, { mode, dir, hint, span }) {
  const { candidates, exact } = radiusCandidates(px, hint);
  const targetOf = t => (mode === 'class' ? radiusClassNameOf(dir, t.label) : `var(${t.name})`);
  const unique = exact && candidates.length === 1;

  if (unique) {
    const target = targetOf(candidates[0]);
    h.report(node, span.start, span.length, {
      messageId: mode === 'class' ? 'useClass' : 'useVar',
      data: { value: raw, target },
      // 非 class 语境的字符串可能只是数据 / 文案，只报不修
      fix: span.fixable ? h.replace(span.start, span.length, target) : undefined,
    });
    return;
  }

  h.report(node, span.start, span.length, {
    messageId: exact
      ? mode === 'class'
        ? 'useClassMulti'
        : 'useVarMulti'
      : mode === 'class'
        ? 'useClassUnknown'
        : 'useVarUnknown',
    data: { value: raw, targets: candidates.map(t => t.label).join(' / ') },
    suggest: span.fixable
      ? h.suggest(
          candidates,
          'suggestRadius',
          t => h.replace(span.start, span.length, targetOf(t)),
          t => `${targetOf(t)}（${t.px}px）`,
        )
      : undefined,
  });
}

/** 零值映射到 none 唯一，直接自动修 */
function reportShapeValue(node, raw, h, { mode, dir, span }) {
  const target = mode === 'class' ? radiusClassNameOf(dir, 'none') : 'var(--bkms-radius-none)';
  h.report(node, span.start, span.length, {
    messageId: mode === 'class' ? 'useClassShape' : 'useVarShape',
    data: { value: raw, target },
    fix: span.fixable ? h.replace(span.start, span.length, target) : undefined,
  });
}

/** 百分比与大像素值换 full 都会改变几何形状，只给需要人工点选的建议 */
function reportUncertainShape(node, raw, kind, h, { mode, dir, span }) {
  const target = mode === 'class' ? radiusClassNameOf(dir, 'full') : 'var(--bkms-radius-full)';
  const messageId = `${mode === 'class' ? 'useClass' : 'useVar'}${kind === 'percent' ? 'Percent' : 'Large'}`;
  h.report(node, span.start, span.length, {
    messageId,
    data: { value: raw, target },
    suggest: span.fixable
      ? [{ messageId: 'suggestShapeManual', data: { target }, fix: h.replace(span.start, span.length, target) }]
      : undefined,
  });
}

/** 顶层按 sep 切段，每段保留相对原文本的起点 */
function splitTopLevel(text, sep) {
  const parts = [];
  let start = 0;
  for (;;) {
    const at = topLevelIndex(text.slice(start), sep);
    if (at < 0) break;
    parts.push({ text: text.slice(start, start + at), start });
    start += at + 1;
  }
  parts.push({ text: text.slice(start), start });
  return parts;
}

/** 顶层分隔符位置：跳过引号与括号内部，避免把三元/对象语法里的冒号当成键分隔符 */
function topLevelIndex(text, target) {
  let depth = 0;
  let quote = null;
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quote) {
      if (c === '\\') {
        i++;
        continue;
      }
      if (c === quote) quote = null;
      continue;
    }
    if (c === '"' || c === "'" || c === '`') {
      quote = c;
      continue;
    }
    if (c === '(' || c === '[' || c === '{') depth++;
    if (c === ')' || c === ']' || c === '}') depth--;
    if (depth === 0 && c === target) return i;
  }
  return -1;
}

export default {
  'no-hardcoded-radius': createThemeRule({
    meta: {
      type: 'problem',
      docs: { description: '禁止写死圆角长度，改用圆角语义令牌' },
      fixable: 'code',
      hasSuggestions: true,
      schema: [],
      messages: {
        useClass: '写死圆角 {{value}}，改用 uno 注册类 {{target}}',
        useClassMulti: '写死圆角 {{value}}：{{targets}} 同值，按场景择一',
        useClassUnknown: '写死圆角 {{value}}：档位无同值，最近的语义档是 {{targets}}',
        useVar: '写死圆角 {{value}}，改用 {{target}}',
        useVarMulti: '写死圆角 {{value}}：{{targets}} 同值，按场景择一',
        useVarUnknown: '写死圆角 {{value}}：档位无同值，最近的语义档是 {{targets}}',
        useClassShape: '写死圆角形状 {{value}}，改用注册类 {{target}}',
        useVarShape: '写死圆角形状 {{value}}，改用 {{target}}',
        useClassPercent: '百分比圆角 {{value}}：{{target}} 与它的几何形状不等价，不自动修复',
        useVarPercent: '百分比圆角 {{value}}：{{target}} 与它的几何形状不等价，不自动修复',
        useClassLarge: '大像素圆角 {{value}}：{{target}} 与它的几何形状不等价，不自动修复',
        useVarLarge: '大像素圆角 {{value}}：{{target}} 与它的几何形状不等价，不自动修复',
        suggestShapeManual: '改用 {{target}}（几何形状需人工确认）',
        compound: '圆角多值简写 {{value}}：整体语义写 border-radius，单角覆盖写 border-start/end-*-radius',
        suggestRadius: '改用 {{target}}（语义需自行确认）',
        suggestSplit: '拆成 {{target}} + 单角清零',
      },
    },
    check(node, text, h) {
      const inClass = isClassContext(node);
      // script 里的动态类名同样是 class，扫描口径一致；只有 class 语境才给自动修
      checkRadiusClassText(node, text, h, inClass);
      if (!inClass) checkRadiusText(node, text, h);
    },
    checkStyle: checkRadiusStyleBlock,
    checkCss: checkRadiusCss,
  }),

  'prefer-radius-class': createThemeRule({
    meta: {
      type: 'problem',
      docs: { description: '圆角必须走语义注册类，禁用 uno 内置刻度与档位直连' },
      fixable: 'code',
      hasSuggestions: true,
      schema: [],
      messages: {
        bannedScale: '{{value}} 是 uno 内置圆角刻度（值随根字号浮动）：改用语义档 rounded-bkms-<场景>',
        bannedStep: '{{value}} 是圆角档位：档位只该被语义层引用，改用语义档 {{targets}}',
        bannedVar: '圆角值直接引用档位 {{value}}：改用语义档 var()（{{targets}}）',
        unregistered: '禁止圆角 var() 任意值（{{value}}）：改用语义类 {{target}}',
        compound: '复合圆角任意值（{{value}}）：整段换成注册类会丢计算结构，请手工改写',
        opaque: '圆角值 {{value}} 无法换算为语义档：请手工改用 var(--bkms-radius-*)，不要保留不可识别的任意值',
        unknownSemantic:
          '未知圆角语义档 {{value}}：令牌里没有它，先新增令牌（src/styles/theme/tokens/radius.css）或改用现有语义档',
        useBuiltinShape: '{{value}} 是 uno 内置形状类：改用项目注册类 {{target}}',
        suggestRadius: '改用 {{target}}（语义需自行确认）',
      },
    },
    check(node, text, h) {
      const inClass = isClassContext(node);
      const base = h.baseOf(node, text);
      const scanBase = base ?? node.range[0] + 1;
      const at = start => (base === null ? null : start);
      for (const { name, start } of classTokens(text, scanBase)) {
        // 非 class 语境只认形态特殊的类名：裸 rounded / rounded-lg 在文案、数据里是常见英文词
        if (!inClass && !RADIUS_LOOKS_LIKE_CLASS_RE.test(name)) continue;
        checkRadiusClassName(node, name, at(start), text, h, inClass);
      }
      if (inClass) return;
      const property = propertyNameOf(node);
      if (property && RADIUS_PROPERTY_RE.test(property)) {
        checkRadiusScaleVar(node, text, at(scanBase), h);
        return;
      }
      for (const m of text.matchAll(RADIUS_DECL_TEXT_RE)) {
        checkRadiusScaleVar(node, m[1], at(scanBase + m.index + m[0].length - m[1].length), h);
      }
    },
    checkStyle({ text: styleText, start }, h) {
      const text = maskCssComments(styleText);
      for (const decl of text.matchAll(STYLE_DECL_RE)) {
        if (!RADIUS_PROPERTY_RE.test(decl[1])) continue;
        checkRadiusScaleVar(null, decl[2], start + decl.index + decl[0].indexOf(decl[2]), h);
      }
    },
    checkCss(node, h) {
      const valueNode = node.value;
      if (valueNode?.type !== 'Value') return;
      const property = node.property?.name ?? node.property;
      if (!RADIUS_PROPERTY_RE.test(property)) return;
      checkRadiusScaleVar(null, h.sourceCode.getText(valueNode), valueNode.loc.start.offset, h);
    },
  }),

  'no-stacked-radius': createThemeRule({
    meta: {
      type: 'problem',
      docs: { description: '同一元素的多个圆角类不能压在同一角上' },
      hasSuggestions: true,
      schema: [],
      messages: {
        stacked: '圆角类叠加：{{value}} 与 {{conflict}} 压在同一角上，uno 生成顺序不可控，只留一个来源',
        dropLater: '删掉 {{value}}',
        dropEarlier: '删掉 {{value}}',
      },
    },
    check(node, text, h) {
      if (!isClassContext(node)) return;
      // :class 绑定里的字面量交给 checkBinding 整段处理：逐条检查既看不到跨项叠加，又会重复报
      if (isInsideClassBinding(node)) return;
      const base = h.baseOf(node, text);
      checkStackedRadius(node, text, base ?? node.range[0] + 1, h, () => '', base !== null);
    },
    checkBinding(node, text, h) {
      const base = h.baseOf(node, text);
      checkStackedRadius(node, maskJsEscapes(text), base ?? node.range[0] + 1, h, makeBranchKeyOf(text), base !== null);
    },
    checkStyle({ text: styleText, start }, h) {
      const text = maskCssComments(styleText);
      for (const m of text.matchAll(/@apply\s+([^;]+);/g)) {
        checkStackedRadius(null, m[1], start + m.index + m[0].indexOf(m[1]), h);
      }
    },
  }),
};
