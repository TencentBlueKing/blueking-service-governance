<!--
 - TencentBlueKing is pleased to support the open source community by making
 - 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 - Copyright (C) Tencent. All rights reserved.
 - Licensed under the MIT License (the "License"); you may not use this file except
 - in compliance with the License. You may obtain a copy of the License at
 -
 -  http://opensource.org/licenses/MIT
 -
 - Unless required by applicable law or agreed to in writing, software distributed under
 - the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 - either express or implied. See the License for the specific language governing permissions and
 - limitations under the License.
 -
 - We undertake not to change the open source license (MIT license) applicable
 - to the current version of the project delivered to anyone in the future.
-->

<template>
  <Navigation
    :class="['h-full', theme, { 'hide-title': !needTitle, 'no-header-page': !showDefaultHeader }]"
    :default-open="navigationDefaultOpen"
    v-bind="$attrs"
    @toggle-click="setOpen"
  >
    <template #menu>
      <Menu
        v-model:active-key="activeKey"
        v-bkloading="{ loading }"
        class="min-h-[50vh] mt-[6px]"
        :collapse="!navigationOpen"
        :opened-keys="openedKeys"
      >
        <template v-for="item in list">
          <!-- 导航组 -->
          <Menu.Group
            v-if="'foldName' in item"
            :key="`group-${item.key}`"
            :fold-name="$t(item.foldName)"
            :name="$t(item.name)"
          >
            <Menu.Item
              v-for="child in item.children"
              :key="child.key"
              :disabled="child.disabled"
            >
              {{ $t(child.name) }}
              <template
                v-if="child.icon"
                #icon
              >
                <i :class="`bkms-icon bkms-icon-${child.icon}`"></i>
              </template>
            </Menu.Item>
          </Menu.Group>
          <!-- 可展开的菜单 -->
          <Menu.Submenu
            v-else-if="'title' in item"
            :key="`sub-${item.key}`"
            :title="$t(item.title)"
          >
            <Menu.Item
              v-for="child in item.children"
              :key="child.key"
              :disabled="child.disabled"
            >
              {{ $t(child.name) }}
              <template
                v-if="child.icon"
                #icon
              >
                <i :class="`bkms-icon bkms-icon-${child.icon}`"></i>
              </template>
            </Menu.Item>
          </Menu.Submenu>
          <Menu.Item
            v-else
            :key="item.key"
            :disabled="item.disabled"
          >
            {{ $t(item.name) }}
            <template
              v-if="item.icon"
              #icon
            >
              <i :class="`bkms-icon bkms-icon-${item.icon}`"></i>
            </template>
          </Menu.Item>
        </template>
      </Menu>
    </template>
    <slot></slot>
    <template #side-header>
      <slot name="side-header"></slot>
    </template>
    <template #side-icon>
      <slot name="side-icon"></slot>
    </template>
    <template
      v-if="showDefaultHeader"
      #header
    >
      <slot name="header">
        <span class="text-[16px]">
          {{
            activeItem && 'name' in activeItem
              ? $t(activeItem.name)
              : activeItem && 'title' in activeItem
                ? $t(activeItem.title)
                : ''
          }}
        </span>
      </slot>
    </template>
  </Navigation>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Menu, Navigation } from 'bkui-vue';
  import { cloneDeep } from 'lodash-es';
  import usePersistentStorage from '~/composables/use-persistent-storage';

  import type { NavigationItem } from '~/config/navigation/types';

  interface DefaultOpenConfig {
    /** 是否强制使用value，若为true，则使用传入的value，否则使用存储的值 */
    force?: boolean;
    /** 是否默认展开 */
    value?: boolean;
  }

  const activeKey = defineModel<string>('activeKey', { required: true });

  const props = withDefaults(
    defineProps<{
      bg?: string;
      defaultOpen?: DefaultOpenConfig;
      list: Array<NavigationItem>;
      needTitle?: boolean;
      openedKeys?: string[];
      theme?: 'dark' | 'light';
    }>(),
    {
      bg: 'var(--bkms-bg-page)',
      defaultOpen: () => ({ value: true }),
      needTitle: true,
      theme: 'light',
      openedKeys: () => [],
    },
  );

  // 使用导航存储hooks，支持持久化展开状态
  const { useNavigation } = usePersistentStorage();
  const { isOpen: navigationOpen, setOpen } = useNavigation(props.defaultOpen, true);

  const navigationDefaultOpen = computed(() => {
    return props.defaultOpen?.force ? props.defaultOpen?.value : navigationOpen.value;
  });

  const loading = ref(true);

  const formatList = computed(() =>
    cloneDeep(props.list).reduce((acc, cur) => {
      if ('children' in cur) {
        acc.push(...cur.children);
      } else {
        acc.push(cur);
      }
      return acc;
    }, [] as NavigationItem[]),
  );

  watch(
    () => props.list,
    newList => {
      // 当菜单列表有数据时，关闭 loading
      if (newList && newList.length > 0) {
        loading.value = false;
      }
    },
    { deep: true, immediate: true },
  );

  const activeItem = computed(() => formatList.value.find(item => item.key === activeKey.value));

  // 当 layout 为 'empty' 时，不显示默认 header 的顶部导航
  const showDefaultHeader = computed(() => {
    // 先直接从 list 中查找当前 activeKey 对应的菜单项
    const currentItem = props.list
      .flatMap(item => ('children' in item ? item.children : [item]))
      .find(item => item.key === activeKey.value);

    // 如果找不到对应菜单项，默认显示 header
    if (!currentItem) {
      return true;
    }

    return currentItem.meta?.layout !== 'empty';
  });
</script>

<style lang="postcss" scoped>
  /* 对齐 design-visual（圆角留边、hover/选中渐变底、选中图标渐变字） */
  :deep(.bk-menu) {
    /* 列宽取自 bkui 折叠宽 60 - nav-slider-list 左右 margin 8×2；bkui 改折叠宽时只需改这一处 */
    --bkms-nav-icon-col: 44px;
    --bkms-nav-icon-size: 18px;

    /* 撑满容器宽（而非 bkui 写死的 260px），两种状态下高亮块两侧留边都在、圆角完整；
       只取消宽度过渡，否则 hover 收回时菜单宽度缓动、图标列已撑满会把图标甩出可视区 */
    width: 100%;
    transition: width 0s;

    .bk-menu-item {
      width: auto;
      transition: width 0s;

      /* 两态共用同一列宽，避免折叠时图标横向弹跳 */
      .item-icon {
        flex: 0 0 var(--bkms-nav-icon-col);
      }

      &:hover {
        background-image: linear-gradient(
          155deg,
          var(--bkms-neutral-7) 0%,
          var(--bkms-neutral-6) 51%,
          var(--bkms-neutral-5) 100%
        );
      }

      &.is-active {
        background-image: linear-gradient(
          155deg,
          var(--bkms-brand-7) 0%,
          var(--bkms-brand-6) 51%,
          var(--bkms-brand-5) 100%
        );
      }
    }

    .bk-menu-submenu .submenu-header {
      overflow: hidden;

      .submenu-header-icon {
        flex: 0 0 var(--bkms-nav-icon-col);
      }
    }

    /* 分组标题以图标本身为左对齐起点：图标在列内居中，左偏移由列宽与图标尺寸推导。
       宽度跟随容器，展开显示全名、折叠由 bkui 改用 foldName 短名，两态左边缘同在 x=21 不跳 */
    .bk-menu-group .group-name {
      box-sizing: border-box;
      justify-content: flex-start;
      width: 100%;
      padding: 0 0 0 calc((var(--bkms-nav-icon-col) - var(--bkms-nav-icon-size)) / 2);
      margin: 0;
      overflow: hidden;
      text-align: left;
    }
  }

  .light :deep(.bk-navigation-wrapper .navigation-nav .nav-slider),
  .light :deep(.bk-menu) {
    background-color: var(--bkms-bg-card);
  }

  .light :deep(.bk-navigation-wrapper .navigation-nav .nav-slider) {
    border-right: 1px solid var(--bkms-line-default) !important;
  }

  .light :deep(.bk-menu-group .group-name) {
    color: var(--bkms-text-secondary) !important;
  }

  :deep(.bk-navigation-wrapper .navigation-container .container-header) {
    z-index: 1;
    justify-content: start;
    color: var(--bkms-text-title);
    border-bottom: none;
    box-shadow: 0 3px 4px 0 var(--bkms-shadow-header);
  }

  :deep(.bk-navigation-wrapper .navigation-container .container-content) {
    background-color: v-bind(bg);
    background-attachment: fixed;
  }

  .light :deep(.bk-menu .bk-menu-item) {
    i {
      color: var(--bkms-text-secondary);
    }

    .item-content {
      color: var(--bkms-text-body);
    }
  }

  .light :deep(.bk-menu .is-active) {
    i,
    .item-content {
      color: var(--bkms-text-brand);
    }
  }

  /* 选中态图标渐变字，原 bkui.css 规则，特异性高于上面的 light 纯色 i */
  :deep(.bk-menu .bk-menu-item.is-active .item-icon i) {
    color: transparent;
    background-image: linear-gradient(180deg, var(--bkms-brand-3) 0%, var(--bkms-brand-1) 100%);
    background-clip: text;
  }

  .light :deep(.bk-navigation-title) {
    border-bottom: 1px solid var(--bkms-line-light) !important;
  }

  :deep(.bk-navigation-title) {
    padding: 10px 8px;
  }

  .hide-title :deep(.bk-navigation-title) {
    display: none;
  }

  :deep(.bk-navigation-wrapper .navigation-nav .nav-slider-list) {
    position: relative;
    padding: 0;
  }

  .light :deep(.bk-navigation-wrapper .navigation-nav .footer-icon) {
    &:hover {
      color: var(--bkms-text-secondary) !important;
      background: var(--bkms-neutral-6) !important;
    }
  }

  /* 隐藏默认 header 区域 */
  .no-header-page :deep(.bk-navigation-wrapper .navigation-container .container-header) {
    display: none !important;
    height: 0 !important;
  }
</style>
