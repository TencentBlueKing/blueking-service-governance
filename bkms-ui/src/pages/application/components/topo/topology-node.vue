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
    ref="nodeRef"
    class="antialiased"
    :style="
      nodeCount > MINIMAP_NODE_MAX || !isIntersecting
        ? null
        : {
            zoom: scaleFactor,
            transform: `scale(${1 / scaleFactor})`,
            transformOrigin: 'top left',
          }
    "
  >
    <template v-if="isIntersecting">
      <div
        :class="[
          'relative flex items-center px-[8px] py-[4px] rounded-bkms-base border border-bkms-neutral-10 shadow-[0_4px_8px_0_var(--bkms-shadow-float)]',
          data.data?.kind !== 'App' ? 'topo-node cursor-pointer' : '',
          stateClass,
        ]"
        :style="nodeStyle"
      >
        <div
          class="flex items-center justify-center size-[32px] rounded-bkms-control shrink-0 mr-[8px]"
          :style="{
            background: statusConfig.iconBgColor,
            color: statusConfig.color,
          }"
        >
          <component
            :is="KIND_ICON_MAP[data.data?.kind || '']"
            v-if="KIND_ICON_MAP[data.data?.kind || '']"
            :class="['size-[24px] svg-icon', data.data?.kind === 'PolarisConfig' ? 'bkms-text-inverse' : '']"
          />
          <span
            v-else
            class="text-[16px] font-600 bkms-text-inverse"
          >
            {{ data.data?.kind?.charAt(0) || '?' }}
          </span>
        </div>
        <div class="flex-1 min-w-0 leading-none">
          <div
            :class="[
              'text-[12px] font-500 bkms-text-title truncate leading-[20px]',
              statusConfig.badgeIconColor ? 'mr-[20px]' : '',
            ]"
            :title="data.data?.name"
          >
            {{ data.data?.name }}
          </div>
          <div class="flex items-center gap-[4px] text-[12px] text-bkms-navy-4 leading-[20px] min-w-0">
            <span class="shrink-0">{{ KIND_SHORT_MAP[data.data?.kind || ''] ?? data.data?.kind }}</span>
            <span
              v-if="showEscapedNamespace"
              class="px-[4px] text-[10px] leading-[16px] rounded-bkms-field bkms-bg-brand-soft bkms-text-brand truncate"
              :title="data.data?.namespace"
            >
              {{ data.data?.namespace }}
            </span>
          </div>
        </div>
        <Popover
          v-if="statusConfig.badgeIconColor"
          ext-cls="!py-[4px] !px-[8px]"
          max-width="500"
          placement="top"
        >
          <i
            class="absolute right-[8px] top-[50%] translate-y-[-60%] text-[16px] bkms-icon bkms-icon-info-circle-shape"
            :style="{ color: statusConfig.badgeIconColor }"
          />
          <template #content>
            {{
              data.data?.reason
                ? `${data.data?.status ?? 'unknown'}：${data.data.reason}`
                : `${data.data?.status ?? 'unknown'}`
            }}
          </template>
        </Popover>
        <template v-if="data.data?.hasChildren">
          <svg
            v-if="data.data?.collapsed"
            class="absolute top-[50%] translate-y-[-50%] left-full pointer-events-none z-[-1]"
            :style="{ width: `${EDGE_LENGTH / 2}px`, height: '1px' }"
          >
            <line
              stroke="var(--bkms-viz-line)"
              stroke-width="1"
              x1="0"
              :x2="EDGE_LENGTH / 2"
              y1="0.5"
              y2="0.5"
            />
          </svg>
          <span
            class="collapse-btn custom-collapse absolute top-[50%] translate-y-[-50%] select-none rounded-bkms-full flex items-center justify-center w-[14px] h-[14px] cursor-pointer"
            :style="{ left: `calc(100% + ${EDGE_LENGTH / 2 - 7}px)` }"
            @click.stop.prevent="handleCollapse"
            @pointerdown.stop
            @pointerenter.stop
          >
            <svg
              class="custom-collapse pointer-events-none"
              fill="none"
              height="8"
              viewBox="0 0 8 8"
              width="8"
            >
              <line
                stroke="currentColor"
                stroke-linecap="round"
                stroke-width="1.2"
                x1="1.5"
                x2="6.5"
                y1="4"
                y2="4"
              />
              <line
                v-if="data.data?.collapsed"
                stroke="currentColor"
                stroke-linecap="round"
                stroke-width="1.2"
                x1="4"
                x2="4"
                y1="1.5"
                y2="6.5"
              />
            </svg>
          </span>
        </template>
      </div>
    </template>
    <div
      v-else
      class="bkms-bg-card rounded-bkms-card shadow-[0_4px_8px_0_var(--bkms-shadow-float)]"
      :style="{
        width: `${NODE_WIDTH}px`,
        height: `${NODE_HEIGHT}px`,
      }"
    ></div>
  </div>
</template>

<script lang="ts" setup>
  import { computed, ref, useTemplateRef } from 'vue';

  import { useIntersectionObserver } from '@vueuse/core';
  import { Popover } from 'bkui-vue';

  import {
    EDGE_LENGTH,
    isEscapedNamespace,
    KIND_ICON_MAP,
    KIND_SHORT_MAP,
    MINIMAP_NODE_MAX,
    NODE_HEIGHT,
    NODE_SCALE_FACTOR,
    NODE_WIDTH,
    normalizeStatus,
    STATUS_CONFIG,
  } from './constants';

  import type { TopoNodeData } from './types';

  // 节点属性定义
  const props = withDefaults(
    defineProps<{
      data: {
        data: TopoNodeData;
        /** 节点 ID（G6 内置节点 ID） */
        id: string;
        /** 节点状态 (G6 内置的状态) */
        // https://g6.antv.antgroup.com/manual/element/state
        states?: string[];
      };
      /** 环境默认命名空间（用于标识跨命名空间部署的节点） */
      envNamespace?: string;
      // 节点总数
      nodeCount: number;
      /** 超采样缩放因子，默认取 constants 中定义的值 */
      scaleFactor?: number;
    }>(),
    {
      envNamespace: '',
      scaleFactor: NODE_SCALE_FACTOR,
    },
  );

  const emit = defineEmits<{ (e: 'toggleCollapse', nodeId: string): void }>();

  // 状态优先级配置：[G6 状态名, 对应样式类]
  const stateClassMap = [
    ['focused', 'is-focused'],
    ['highlighted', 'is-highlighted'],
    ['selected', 'is-selected'],
  ] as const;

  const statusConfig = computed(
    () => STATUS_CONFIG[props.data.data?.nodeStatus ?? normalizeStatus(props.data.data?.status ?? 'unknown')],
  );

  const showEscapedNamespace = computed(() => isEscapedNamespace(props.data.data ?? {}, props.envNamespace));

  const stateClass = computed(() =>
    props.data.data?.kind === 'App'
      ? ''
      : (stateClassMap.find(([state]) => props.data.states?.includes(state))?.[1] ?? ''),
  );

  const nodeStyle = computed(() => ({
    background: statusConfig.value.bgColor,
    width: `${NODE_WIDTH}px`,
    height: `${NODE_HEIGHT}px`,
  }));

  function handleCollapse() {
    emit('toggleCollapse', props.data.id);
  }

  const nodeRef = useTemplateRef<HTMLElement>('nodeRef');
  // 节点是否在视口内
  const isIntersecting = ref(false);

  useIntersectionObserver(
    nodeRef,
    ([entry], _observerElement) => {
      // entry 对应的就是原生的 IntersectionObserverEntry
      isIntersecting.value = entry.isIntersecting;
    },
    {
      // 指定容器
      root: document.getElementById('topology-graph')?.getElementsByTagName('div')[0],
      // 💡 核心配置：设置缓冲区
      // 表示将视口的判定边界向外扩大多少像素
      rootMargin: '200px',
    },
  );
</script>

<style scoped>
  .svg-icon :deep(svg) {
    width: 100%;
    height: 100%;
  }

  .collapse-btn {
    color: var(--bkms-navy-4);
    background: var(--bkms-viz-bg-card);
    border: 1px solid var(--bkms-viz-line);
    box-shadow: 0 1px 2px var(--bkms-shadow-card);
    transition:
      color 0.15s ease,
      border-color 0.15s ease,
      background-color 0.15s ease;
  }

  .collapse-btn:hover {
    color: var(--bkms-text-brand);
    background: var(--bkms-bg-brand-soft);
    border-color: var(--bkms-line-active);
    box-shadow: 0 1px 3px var(--bkms-shadow-button);
  }

  .topo-node.is-focused,
  .topo-node.is-selected {
    outline: 1.5px solid var(--bkms-line-active);
    box-shadow:
      0 0 0 3px color-mix(in srgb, var(--bkms-line-active) 14%, transparent),
      0 4px 8px 0 var(--bkms-shadow-float);
  }

  .topo-node.is-highlighted {
    outline: 1.5px solid var(--bkms-brand-4);
  }

  /* hover 时改变背景，但排除折叠按钮 hover 的情况 */
  .topo-node:hover:not(:has(.collapse-btn:hover)) {
    background: linear-gradient(90deg, var(--bkms-neutral-8) 0%, var(--bkms-neutral-9) 100%) !important;
  }
</style>
