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
  <Skeleton
    :loading="!hasLoaded"
    :once="false"
  >
    <template #loading>
      <TopologySkeleton />
    </template>
    <div class="flex flex-col h-full custom-resource-topology">
      <FlexRow
        v-if="nodes.length > 0"
        class="h-[48px] py-[8px] px-[16px] shrink-0 bkms-bg-card shadow-[0_2px_4px_0_var(--bkms-shadow-hover)]"
      >
        <template #left>
          <div class="inline-flex items-center p-[2px] rounded-bkms-base bg-bkms-neutral-6">
            <button
              v-for="tab in tabs"
              :key="tab.name"
              :class="[
                'inline-flex items-center gap-[6px] h-[28px] px-[12px] text-[12px] rounded-bkms-field border-0 cursor-pointer transition-colors',
                activeTab === tab.name
                  ? 'bkms-bg-card bkms-text-brand font-500 shadow-[0_1px_2px_0_var(--bkms-shadow-card)]'
                  : 'bg-transparent bkms-text-secondary hover:bkms-text-title',
              ]"
              type="button"
              @click="activeTab = tab.name"
            >
              <i :class="[tab.icon, 'text-[14px]']"></i>
              <span>{{ tab.label }}</span>
            </button>
          </div>
        </template>
        <template #right>
          <div class="flex items-center gap-[8px]">
            <!-- 多异常循环步进定位 -->
            <div
              v-if="errorNodes.length > 0"
              class="inline-flex items-center h-[32px] rounded-bkms-field border border-bkms-danger-4 bg-bkms-danger-soft text-bkms-danger-3 text-[12px] shrink-0"
            >
              <template v-if="errorNodes.length > 1 && errorLocateActive">
                <button
                  class="flex items-center justify-center w-[24px] h-full border-0 bg-transparent text-bkms-danger-3 hover:bg-bkms-danger-5 cursor-pointer"
                  :title="$t('上一个')"
                  type="button"
                  @click="navigatePrevError"
                >
                  <i class="bkms-icon bkms-icon-angle-left text-[14px]" />
                </button>
                <button
                  class="flex items-center gap-[6px] h-full px-[6px] border-0 bg-transparent text-bkms-danger-3 font-500 tabular-nums cursor-pointer"
                  type="button"
                  @click="navigateNextError"
                >
                  <span class="size-[7px] rounded-bkms-full bg-bkms-danger-2 shrink-0"></span>
                  <span>{{ $t('异常') }} {{ currentErrorIndex + 1 }} / {{ errorNodes.length }}</span>
                </button>
                <button
                  class="flex items-center justify-center w-[24px] h-full border-0 bg-transparent text-bkms-danger-3 hover:bg-bkms-danger-5 cursor-pointer"
                  :title="$t('下一个')"
                  type="button"
                  @click="navigateNextError"
                >
                  <i class="bkms-icon bkms-icon-angle-right text-[14px]" />
                </button>
              </template>
              <button
                v-else
                class="flex items-center gap-[6px] h-full px-[10px] border-0 bg-transparent text-bkms-danger-3 font-500 tabular-nums cursor-pointer"
                type="button"
                @click="handleLocateFirstError"
              >
                <span class="size-[7px] rounded-bkms-full bg-bkms-danger-2 shrink-0"></span>
                <span>{{ $t('定位异常') }} ({{ errorNodes.length }})</span>
              </button>
            </div>
            <TopologySearch
              ref="searchRef"
              class="min-w-[420px]"
              :env-namespace="envNamespace"
              :nodes="searchableNodes"
              @locate="handleLocateNode"
              @update:keyword="handleSearchKeywordChange"
              @update:selected-ids="handleSearchSelect"
            />
          </div>
        </template>
      </FlexRow>
      <!-- 无资源空状态 -->
      <BkmsException
        v-if="hasLoaded && nodes.length === 0"
        class="large-exception py-[18px] px-[24px]"
        scene="part"
        type="empty"
      >
        <template #description>
          <div class="text-[20px] bkms-text-title mb-[16px]">{{ $t('暂无资源') }}</div>
          <div class="text-[14px] bkms-text-body">{{ $t('该环境下无任何资源') }}</div>
          <slot name="empty-deploy"></slot>
        </template>
      </BkmsException>
      <ResizeLayout
        v-else
        :border="false"
        class="flex-1 mt-[1px] min-h-0 custom-resize-layout"
        collapsible
        :initial-divide="260"
      >
        <template #aside>
          <TopologyStatistics
            ref="statisticsRef"
            v-model:visible-node-ids="visibleNodeIds"
            :nodes="nodes"
          />
        </template>
        <template #main>
          <ResourceTopology
            v-show="activeTab === 'topo'"
            class="h-full"
            :edges="edges"
            :env-namespace="envNamespace"
            :focus-seq="focusSeq"
            :focused-node-id="focusedNodeId"
            :nodes="nodes"
            :selected-node-ids="selectedNodeIds"
            :show-only-node-ids="visibleNodeIds"
            @clear-focus="clearFocusHighlight"
            @menu-click="handleShowResourceDetail"
            @node-click="handleNodeDblClick"
          />
          <ResourceList
            v-if="activeTab === 'list'"
            :env-namespace="envNamespace"
            :keyword="searchKeyword"
            :nodes="nodes"
            :show-only-node-ids="visibleNodeIds"
            @clear-filter="handleClearAllFilters"
            @locate="handleLocateFromList"
            @view-detail="handleShowResourceDetail"
          />
        </template>
      </ResizeLayout>
      <!-- 资源详情侧边栏 -->
      <NodeDetailSidebar
        v-model:is-show="showDetail"
        :active-tab="sidebarTab"
        :app-id="appDetail.appID"
        :env-name="props.envName"
        :node-data="sidebarNodeData"
      />
    </div>
  </Skeleton>
</template>

<script lang="ts" setup>
  import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue';

  import { useIntervalFn } from '@vueuse/core';
  import { ResizeLayout } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { ResourceTopologyDataOutputObj } from '~/@types/v1/topology';
  import { ApiServerService } from '~/api/modules/bkmsserver';
  import Skeleton from '~/components/skeleton/skeleton.vue';
  import { useAppDetail } from '~/stores/app-detail';

  import { getTopologyNodeStatus } from './constants';
  import NodeDetailSidebar from './node-detail-sidebar.vue';
  import ResourceList from './resource-list.vue';
  import ResourceTopology from './resource-topology.vue';
  import TopologySearch, { type SearchNode } from './topology-search.vue';
  import TopologySkeleton from './topology-skeleton.vue';
  import TopologyStatistics from './topology-statistics.vue';
  import { TopoNodeData } from './types';
  // import { generateMockTopologyData } from './utils/mock-data';

  const props = defineProps<{
    envName: string;
  }>();

  type TopologyData = Omit<ResourceTopologyDataOutputObj, 'nodes'> & {
    nodes: SearchNode[];
  };

  const { t } = useI18n();
  const appDetail = useAppDetail();
  // 轮询获取资源拓扑数据(30s)
  useIntervalFn(handleGetResourceTopology, 30000);

  const resourceData = shallowRef<TopologyData>();
  const hasLoaded = ref(false);
  const nodes = computed(() => resourceData.value?.nodes ?? []);
  const edges = computed(() => resourceData.value?.edges ?? []);
  const envNamespace = computed(() => resourceData.value?.metadata?.namespace ?? '');

  const tabs = computed(() => [
    {
      label: t('拓扑模式'),
      name: 'topo' as const,
      icon: 'bkms-icon bkms-icon-jiegou-shuxing',
    },
    {
      label: t('列表模式'),
      name: 'list' as const,
      icon: 'bkms-icon bkms-icon-shitu-liebiao-2',
    },
  ]);
  const activeTab = ref<'list' | 'topo'>('topo');

  const visibleNodeIds = ref<string[]>([]);
  const searchKeyword = ref('');
  const statisticsRef = ref<InstanceType<typeof TopologyStatistics>>();
  const searchRef = ref<InstanceType<typeof TopologySearch>>();

  /** 搜索组件可用的节点（受左侧过滤影响） */
  const searchableNodes = computed(() => {
    if (visibleNodeIds.value.length === 0) return nodes.value;
    const idSet = new Set(visibleNodeIds.value);
    return nodes.value.filter(n => idSet.has(n.id));
  });

  /** 当前可见范围内的异常节点（排除 App 根并稳定排序，避免 30s 轮询并发顺序变化导致步进跳重） */
  const errorNodes = computed(() =>
    searchableNodes.value
      .filter(n => n.kind !== 'App' && getTopologyNodeStatus(n) === 'error')
      .sort((a, b) => a.kind.localeCompare(b.kind) || a.name.localeCompare(b.name) || a.id.localeCompare(b.id)),
  );

  // 搜索 / 异常步进定位状态
  const selectedNodeIds = ref<string[]>([]);
  const focusedNodeId = ref('');
  const focusSeq = ref(0);
  const errorLocateActive = ref(false);
  const currentErrorIndex = ref(0);

  watch(errorNodes, list => {
    if (list.length === 0) {
      if (errorLocateActive.value) {
        selectedNodeIds.value = [];
        focusedNodeId.value = '';
      }
      errorLocateActive.value = false;
      currentErrorIndex.value = 0;
      return;
    }
    if (!errorLocateActive.value) return;
    // 仅当异常 ID 集合实际变化时更新 selectedNodeIds，避免 30s 轮询无变化时重复触发画布更新
    const nextIds = list.map(n => n.id);
    if (
      nextIds.length !== selectedNodeIds.value.length ||
      nextIds.some((id, idx) => id !== selectedNodeIds.value[idx])
    ) {
      selectedNodeIds.value = nextIds;
    }
    const matchedIdx = list.findIndex(n => n.id === focusedNodeId.value);
    if (matchedIdx >= 0) {
      currentErrorIndex.value = matchedIdx;
    } else {
      currentErrorIndex.value = 0;
      if (activeTab.value === 'topo') {
        focusedNodeId.value = list[0].id;
      }
    }
  });

  /** 递增的请求序号，只有最新一次请求的结果允许写入 resourceData */
  let latestRequestId = 0;
  /** 进行中的请求控制器，用于环境/应用切换时取消旧请求 */
  let pendingController: AbortController | null = null;

  /** 取消进行中的请求（同步清空句柄，保证可以立即发起新请求） */
  function abortPendingRequest() {
    pendingController?.abort();
    pendingController = null;
  }

  /** 在拓扑模式下聚焦到指定异常索引，并高亮所有异常节点 */
  async function focusErrorAt(index: number) {
    const list = errorNodes.value;
    if (list.length === 0) return;
    if (activeTab.value !== 'topo') {
      activeTab.value = 'topo';
      await nextTick();
    }
    const normalized = ((index % list.length) + list.length) % list.length;
    currentErrorIndex.value = normalized;
    errorLocateActive.value = true;
    selectedNodeIds.value = list.map(n => n.id);
    focusedNodeId.value = list[normalized].id;
    focusSeq.value += 1;
  }

  function handleClearAllFilters() {
    statisticsRef.value?.resetFilters();
    searchRef.value?.clear();
    searchKeyword.value = '';
  }

  /**
   * 获取资源拓扑数据
   * @param refresh 是否强制重新请求（环境/应用切换时取消进行中的旧请求）
   */
  async function handleGetResourceTopology(refresh = false) {
    const appID = appDetail.appID;
    const envName = props.envName;
    if (!appID || !envName) return;

    if (pendingController) {
      // 轮询：上一次请求仍未结束时跳过本次，避免请求叠加
      if (!refresh) return;
      // 环境/应用切换：取消旧请求，避免旧环境的响应回填到新环境
      abortPendingRequest();
    }

    const requestId = ++latestRequestId;
    const controller = new AbortController();
    pendingController = controller;
    /** 判断本次请求是否已过期：已有更新的请求，或应用/环境已切换 */
    const isStale = () => requestId !== latestRequestId || appID !== appDetail.appID || envName !== props.envName;

    try {
      const data = await ApiServerService.GetResourceTopology(
        {
          appID,
          envName,
          trafficLaneName: '',
        },
        { signal: controller.signal },
      );
      // 使用 mock 数据（开发调试用）
      // resourceData.value = generateMockTopologyData(5000, {
      //   appID: appDetail.appID,
      //   envName: props.envName,
      //   namespace: props.envName,
      // }) as TopologyData;
      // 响应已过期时丢弃，避免旧响应覆盖当前环境的拓扑数据
      if (isStale()) return;
      resourceData.value = data as TopologyData;
      hasLoaded.value = true;
    } catch (error) {
      // 主动取消或已过期的请求静默处理，最终状态由最新一次请求决定
      const isAborted = error instanceof DOMException && error.name === 'AbortError';
      if (isAborted || isStale()) return;
      throw error;
    } finally {
      // 仅清理自身句柄，避免误清新请求的状态
      if (pendingController === controller) pendingController = null;
    }
  }

  function handleLocateFirstError() {
    focusErrorAt(0);
  }

  /** 从列表模式跳转回拓扑模式并居中聚焦到该节点 */
  async function handleLocateFromList(nodeId: string) {
    errorLocateActive.value = false;
    activeTab.value = 'topo';
    await nextTick();
    selectedNodeIds.value = [nodeId];
    focusedNodeId.value = nodeId;
    focusSeq.value += 1;
  }

  async function handleLocateNode(nodeId: string) {
    errorLocateActive.value = false;
    if (activeTab.value !== 'topo') {
      activeTab.value = 'topo';
      await nextTick();
    }
    focusedNodeId.value = nodeId;
    focusSeq.value += 1;
  }

  function handleSearchKeywordChange(keyword: string) {
    searchKeyword.value = keyword;
  }

  function handleSearchSelect(ids: string[]) {
    errorLocateActive.value = false;
    selectedNodeIds.value = ids;
    if (ids.length === 0) focusedNodeId.value = '';
  }

  function navigateNextError() {
    focusErrorAt(currentErrorIndex.value + 1);
  }

  function navigatePrevError() {
    focusErrorAt(currentErrorIndex.value - 1);
  }

  /** 显示资源详情 */
  const showDetail = ref(false);
  const sidebarNodeData = ref<null | TopoNodeData>(null);
  const sidebarTab = ref<string>('overview');

  /** 取消定位/高亮框，保留当前搜索词 */
  function clearFocusHighlight() {
    errorLocateActive.value = false;
    selectedNodeIds.value = [];
    focusedNodeId.value = '';
  }

  /** 单击节点 → 退出定位态并打开侧栏（默认概览 Tab） */
  function handleNodeDblClick(data: TopoNodeData) {
    clearFocusHighlight();
    sidebarNodeData.value = data;
    sidebarTab.value = 'overview';
    showDetail.value = true;
  }

  /** 右键菜单点击 → 打开侧栏到对应 Tab */
  function handleShowResourceDetail(action: string, data: TopoNodeData) {
    // 右键菜单 action 映射到 tab name（YAML → yaml，其余 id 与 tab name 一致）
    const tabMap: Record<string, string> = { YAML: 'yaml' };
    const tab = tabMap[action] || action;
    sidebarNodeData.value = data;
    sidebarTab.value = tab;
    showDetail.value = true;
  }

  /** 重置状态 */
  function reset() {
    selectedNodeIds.value = [];
    focusedNodeId.value = '';
    visibleNodeIds.value = [];
    searchKeyword.value = '';
    errorLocateActive.value = false;
    currentErrorIndex.value = 0;
    hasLoaded.value = false;
    resourceData.value = undefined;
  }

  watch([() => props.envName, () => appDetail.appID], async () => {
    // 切换环境/应用时取消进行中的请求（含轮询），再重新拉取，避免旧响应用新环境的状态
    abortPendingRequest();
    reset();
    await handleGetResourceTopology(true);
  });

  // 组件卸载后不再需要响应，取消进行中的请求
  onBeforeUnmount(abortPendingRequest);

  onMounted(async () => {
    await handleGetResourceTopology();
  });
</script>

<style lang="postcss" scoped>
  :deep(.custom-resize-layout) {
    .bk-resize-layout-aside {
      position: relative;
      z-index: 2;
      border-right: 0;
      box-shadow: 0 2px 4px 0 var(--bkms-shadow-card);

      &::after {
        width: 0;
      }
    }
  }
</style>
