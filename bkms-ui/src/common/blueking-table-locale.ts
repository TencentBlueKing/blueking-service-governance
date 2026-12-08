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
 * @blueking/table 设置面板（字段设置 / 高级设置 / 行高）文案在组件内硬编码中文，
 * 当前版本未暴露 locale API。在面板挂载到 DOM 后按 vue-i18n 词条替换。
 * 通过 window.i18n 取值，避免与 modules/i18n 循环依赖。
 *
 * TODO: 跟进 @blueking/table 上游 locale / i18n 能力，具备后删除本 DOM 补丁与 MutationObserver。
 */
const SETTING_MENU_SELECTOR = '.bk-vxe-table-setting-menu';

/** 设置面板内会出现的硬编码中文（整段 text node trim 后精确匹配） */
const HARDCODED_ZH_KEYS = new Set(['字段设置', '高级设置', '全选', '表格行高', '小', '中', '大']);

/** 仅 Table 设置面板使用的精简英文（避免污染页面其它「高级设置」文案） */
const TABLE_PANEL_EN_OVERRIDES: Record<string, string> = {
  高级设置: 'Settings',
};

let observerStarted = false;
let patchTimer: ReturnType<typeof setTimeout> | undefined;

/** 启动设置面板文案同步，并在语言切换时重跑（面板再次打开 / 切换 Tab 时也会自动替换） */
export function syncBluekingTableLocale(_localeOrTag?: string) {
  if (typeof document === 'undefined' || !document.body) return;
  // 中文环境无需改写；仅英文启动 observer，避免全站 DOM 变更开销
  if (!isEnglishLocale()) return;

  if (!observerStarted) {
    observerStarted = true;
    const observer = new MutationObserver(mutations => {
      for (const mutation of mutations) {
        // 切换「高级设置」时节点加在已有菜单内部，需用 closest / target 识别
        if (mutation.target instanceof Element && mutation.target.closest(SETTING_MENU_SELECTOR)) {
          schedulePatch();
          return;
        }
        for (const node of Array.from(mutation.addedNodes)) {
          if (!(node instanceof Element)) continue;
          if (isSettingPanelMutation(node)) {
            schedulePatch();
            return;
          }
        }
      }
    });
    observer.observe(document.body, { childList: true, subtree: true });
  }

  schedulePatch();
}

function hasHardcodedZhText(root: ParentNode) {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  let current = walker.nextNode();
  while (current) {
    const trimmed = (current.textContent ?? '').trim();
    if (trimmed && HARDCODED_ZH_KEYS.has(trimmed)) return true;
    current = walker.nextNode();
  }
  return false;
}

function isEnglishLocale() {
  const locale = window.i18n?.locale as string | undefined | { value?: string };
  const value = typeof locale === 'string' ? locale : locale?.value;
  return String(value ?? '')
    .trim()
    .toLowerCase()
    .startsWith('en');
}

/** 仅设置面板及其 teleported tippy（命中硬编码中文）才触发 patch，避免泛匹配所有 tippy */
function isSettingPanelMutation(node: Element) {
  if (
    node.matches(SETTING_MENU_SELECTOR) ||
    node.querySelector(SETTING_MENU_SELECTOR) ||
    node.closest(SETTING_MENU_SELECTOR)
  ) {
    return true;
  }
  // tippy 常挂到 body：只检查 tippy 根/内容节点，不在任意子树里扫 .tippy-content
  if (node.classList.contains('tippy-content')) {
    return hasHardcodedZhText(node);
  }
  if (node.classList.contains('tippy-box') || node.hasAttribute('data-tippy-root')) {
    const tippyContent = node.querySelector('.tippy-content');
    return tippyContent ? hasHardcodedZhText(tippyContent) : false;
  }
  return false;
}

function patchSettingMenus(root: ParentNode = document.body) {
  root.querySelectorAll(SETTING_MENU_SELECTOR).forEach(menu => {
    translateTextNodes(menu);
  });
}

function schedulePatch() {
  if (patchTimer) clearTimeout(patchTimer);
  // tippy / Vue 切 Tab 可能在同一 tick 内多次插入，稍延后确保节点齐全
  patchTimer = setTimeout(() => {
    if (!isEnglishLocale()) return;
    patchSettingMenus();
  }, 16);
}

function translateKey(key: string) {
  if (TABLE_PANEL_EN_OVERRIDES[key]) {
    return TABLE_PANEL_EN_OVERRIDES[key];
  }
  const translate = window.i18n?.t;
  if (!translate) return key;
  return String(translate(key));
}

function translateTextNodes(root: ParentNode) {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  let current = walker.nextNode();
  while (current) {
    const textNode = current as Text;
    const raw = textNode.textContent ?? '';
    const trimmed = raw.trim();
    if (trimmed && HARDCODED_ZH_KEYS.has(trimmed)) {
      const translated = translateKey(trimmed);
      if (translated && translated !== trimmed) {
        textNode.textContent = raw.replace(trimmed, translated);
      }
    }
    current = walker.nextNode();
  }
}
