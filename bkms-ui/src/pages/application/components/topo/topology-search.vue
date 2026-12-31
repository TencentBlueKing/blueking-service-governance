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
  <div
    ref="searchWrapperRef"
    class="topo-search relative"
  >
    <!-- 搜索输入框 -->
    <div
      :class="[
        'topo-search__input group flex items-center h-[32px] border rounded-bkms-field transition-colors',
        isFocused ? 'bkms-line-active bkms-bg-card' : 'border-bkms-navy-5 bkms-bg-card hover:bkms-line-hover',
      ]"
    >
      <input
        ref="inputRef"
        v-model="inputValue"
        class="flex-1 h-full px-[10px] text-[12px] bkms-text-body outline-none bg-transparent placeholder-bkms-navy-5"
        :placeholder="t('搜索资源名称、类型或命名空间')"
        @focus="handleFocus"
        @keydown.enter="handleEnter"
      />
      <!-- 清除按钮 -->
      <span
        v-if="inputValue"
        :class="[
          'flex items-center justify-center w-[20px] h-[20px] cursor-pointer text-bkms-navy-5 hover:bkms-text-secondary shrink-0 transition-opacity',
          isFocused ? 'opacity-100' : 'opacity-0 group-hover:opacity-100',
        ]"
        @click.stop="handleClear"
      >
        <i class="bkms-icon bkms-icon-close-circle-shape text-[14px]" />
      </span>
      <template v-if="!showDropdown">
        <!-- 有命中结果时显示计数和翻页 -->
        <div
          v-if="inputValue && matchedNodes.length > 0"
          class="flex items-center gap-[2px] text-[12px] bkms-text-secondary shrink-0"
        >
          <span
            class="flex items-center justify-center w-[20px] h-[20px] cursor-pointer hover:bkms-text-brand rounded-bkms-field hover:bg-bkms-neutral-6"
            :title="t('上一个')"
            @click.stop="navigatePrev"
          >
            <i class="bkms-icon bkms-icon-angle-left text-[14px]" />
          </span>
          <span class="tabular-nums">{{ currentIndex + 1 }} / {{ matchedNodes.length }}</span>
          <span
            class="flex items-center justify-center w-[20px] h-[20px] cursor-pointer hover:bkms-text-brand rounded-bkms-field hover:bg-bkms-neutral-6"
            :title="t('下一个')"
            @click.stop="navigateNext"
          >
            <i class="bkms-icon bkms-icon-angle-right text-[14px]" />
          </span>
        </div>
        <!-- 无结果提示 -->
        <span
          v-else-if="inputValue && matchedNodes.length === 0"
          class="text-[12px] text-bkms-navy-5 shrink-0 pr-[4px]"
        >
          {{ t('无结果') }}
        </span>
      </template>
      <!-- 搜索图标（始终显示，可点击触发搜索） -->
      <span
        class="flex items-center justify-center w-[32px] h-full cursor-pointer bkms-text-secondary hover:bkms-text-brand"
        @click="handleSearchClick"
      >
        <i class="bkms-icon bkms-icon-sousuo text-[14px]" />
      </span>
    </div>

    <!-- 下拉搜索结果面板 -->
    <Teleport to="body">
      <div
        v-show="showDropdown"
        ref="dropdownRef"
        class="topo-search-dropdown fixed z-[9999] bkms-bg-card rounded-bkms-overlay shadow-[0_3px_8px_0_var(--bkms-shadow-popover)] border bkms-line-default max-h-[320px] overflow-y-auto py-[4px]"
        :style="dropdownStyle"
      >
        <!-- 有结果 -->
        <template v-if="matchedNodes.length > 0">
          <div
            v-for="(node, index) in matchedNodes"
            :key="node.id"
            :class="[
              'topo-search-item flex items-center justify-between gap-[8px] h-[34px] px-[12px] cursor-pointer text-[12px] bkms-text-body hover:bkms-bg-page',
            ]"
            @click="handleSelect(index)"
          >
            <div class="flex items-center gap-[8px] min-w-0">
              <TopologyStatusIcon
                :size="10"
                :type="getTopologyNodeStatus(node)"
              />
              <span
                class="truncate"
                :title="node.name"
                >{{ node.name }}</span
              >
            </div>
            <div class="flex items-center gap-[6px] shrink-0">
              <span
                v-if="isEscapedNamespace(node, envNamespace)"
                class="px-[6px] py-[1px] text-[11px] rounded-bkms-field bkms-bg-brand-soft bkms-text-brand"
                :title="node.namespace"
              >
                {{ node.namespace }}
              </span>
              <span class="px-[6px] py-[1px] text-[11px] rounded-bkms-field bg-bkms-neutral-6 bkms-text-secondary">
                {{ KIND_SHORT_MAP[node.kind] ?? node.kind }}
              </span>
            </div>
          </div>
        </template>
        <!-- 无结果 -->
        <div
          v-else-if="inputValue"
          class="flex items-center justify-center gap-[8px] h-[32px] px-[12px] text-[12px] text-bkms-navy-5"
        >
          <i class="bkms-icon bkms-icon-sousuo text-[14px]" />
          <span>{{ t('无结果') }}</span>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script lang="ts" setup>
  import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

  import { onClickOutside } from '@vueuse/core';
  import { useI18n } from 'vue-i18n';
  import { TopologyNodeOutputObj } from '~/@types/v1/topology';
  import useImeEnterGuard from '~/composables/use-ime-enter';

  import { getTopologyNodeStatus, isEscapedNamespace, KIND_SHORT_MAP, matchesTopologyNode } from './constants';
  import TopologyStatusIcon from './topology-status-icon.vue';

  /** 搜索场景中使用的节点类型（id/name/kind 保证存在） */
  export type SearchNode = Omit<TopologyNodeOutputObj, 'id' | 'kind' | 'name'> & {
    id: string;
    kind: string;
    name: string;
  };

  const props = withDefaults(
    defineProps<{
      /** 环境默认命名空间（用于标识跨命名空间资源） */
      envNamespace?: string;
      nodes?: SearchNode[];
    }>(),
    {
      envNamespace: '',
      nodes: () => [],
    },
  );

  const emit = defineEmits<{
    /** 当前定位的节点 ID（用于拓扑图定位） */
    locate: [nodeId: string];
    /** 搜索关键字变化（供列表模式同步过滤） */
    'update:keyword': [keyword: string];
    /** 选中/高亮的节点 ID 列表（所有匹配项） */
    'update:selectedIds': [ids: string[]];
  }>();

  const { t } = useI18n();

  const inputRef = ref<HTMLInputElement>();
  const searchWrapperRef = ref<HTMLDivElement>();
  const dropdownRef = ref<HTMLDivElement>();
  const inputValue = ref('');
  const isFocused = ref(false);
  const showDropdown = ref(false);
  const currentIndex = ref(0);
  /** 程序回填搜索框时为 true，避免触发 watch 重新打开下拉 */
  let isSettingValue = false;

  // 下拉面板位置
  const dropdownStyle = ref<Record<string, string>>({});

  function updateDropdownPosition() {
    if (!searchWrapperRef.value) return;
    const rect = searchWrapperRef.value.getBoundingClientRect();
    dropdownStyle.value = {
      top: `${rect.bottom + 4}px`,
      left: `${rect.left}px`,
      width: `${rect.width}px`,
    };
  }

  // 搜索匹配：统一复用 matchesTopologyNode（支持名称、Kind、简称、命名空间与状态）
  const matchedNodes = computed(() => {
    const candidates = props.nodes.filter(node => node.kind !== 'App');
    if (!inputValue.value.trim()) return candidates;
    return candidates.filter(node => matchesTopologyNode(node, inputValue.value));
  });

  // 筛选或轮询缩小匹配列表时夹紧索引，避免顶部计数出现 4 / 2
  watch(
    () => matchedNodes.value.length,
    len => {
      if (len === 0 || currentIndex.value >= len) currentIndex.value = 0;
    },
  );

  watch(inputValue, val => {
    emit('update:keyword', val.trim());
    if (isSettingValue) return;
    if (isFocused.value) {
      showDropdown.value = true;
      updateDropdownPosition();
    }
  });

  function handleFocus() {
    isFocused.value = true;
    if (matchedNodes.value.length > 0) {
      showDropdown.value = true;
      updateDropdownPosition();
    }
  }

  // 点击外部关闭下拉
  onClickOutside(
    searchWrapperRef,
    () => {
      showDropdown.value = false;
      isFocused.value = false;
    },
    { ignore: [dropdownRef] },
  );

  // 执行搜索（Enter 和点击搜索图标共用）—— 按 inputValue 实际值搜索
  function executeSearch() {
    if (!inputValue.value) {
      emit('update:selectedIds', []);
      showDropdown.value = false;
      inputRef.value?.blur();
      isFocused.value = false;
      return;
    }
    const ids = matchedNodes.value.map(n => n.id);
    emit('update:selectedIds', ids);
    // 定位到第一个匹配节点
    if (matchedNodes.value.length > 0) {
      currentIndex.value = 0;
      const node = matchedNodes.value[0];
      emit('locate', node.id);
    }
    showDropdown.value = false;
    inputRef.value?.blur();
    isFocused.value = false;
  }

  // 清除搜索
  function handleClear() {
    inputValue.value = '';
    currentIndex.value = 0;
    showDropdown.value = false;
    emit('update:selectedIds', []);
  }

  // Enter 确认当前选中（点击搜索图标复用同一个 executeSearch，不受回车守卫影响）
  const handleEnter = useImeEnterGuard(executeSearch);

  // 点击搜索图标
  function handleSearchClick() {
    executeSearch();
  }

  // 选中某个搜索结果（点击下拉列表项）
  function handleSelect(index: number) {
    const node = matchedNodes.value[index];
    if (node) {
      // 回填节点名称到搜索框
      isSettingValue = true;
      inputValue.value = node.name;
      nextTick(() => {
        isSettingValue = false;
        // 回填后 matchedNodes 已重新计算，用新的匹配结果来确定 selectedIds
        const newMatchedIds = matchedNodes.value.map(n => n.id);
        emit('update:selectedIds', newMatchedIds);
        // 找到被点击节点在新列表中的正确索引
        const newIndex = matchedNodes.value.findIndex(n => n.id === node.id);
        currentIndex.value = newIndex >= 0 ? newIndex : 0;
      });
      emit('locate', node.id);
    }
    showDropdown.value = false;
    inputRef.value?.blur();
    isFocused.value = false;
  }

  // 上一个/下一个命中项（同步刷新高亮集合，避免从「定位异常」切回搜索翻页后残留异常高亮）
  function navigateNext() {
    if (matchedNodes.value.length === 0) return;
    currentIndex.value = (currentIndex.value + 1) % matchedNodes.value.length;
    const node = matchedNodes.value[currentIndex.value];
    emit(
      'update:selectedIds',
      matchedNodes.value.map(n => n.id),
    );
    if (node) emit('locate', node.id);
  }

  function navigatePrev() {
    if (matchedNodes.value.length === 0) return;
    currentIndex.value = (currentIndex.value - 1 + matchedNodes.value.length) % matchedNodes.value.length;
    const node = matchedNodes.value[currentIndex.value];
    emit(
      'update:selectedIds',
      matchedNodes.value.map(n => n.id),
    );
    if (node) emit('locate', node.id);
  }

  // 监听窗口 resize 更新下拉位置
  onMounted(() => {
    window.addEventListener('resize', updateDropdownPosition);
  });

  onBeforeUnmount(() => {
    window.removeEventListener('resize', updateDropdownPosition);
  });

  defineExpose({
    clear: handleClear,
    focus: () => inputRef.value?.focus(),
  });
</script>
