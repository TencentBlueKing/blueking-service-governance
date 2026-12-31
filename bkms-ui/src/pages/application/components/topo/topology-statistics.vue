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
  <div class="h-full py-[12px] px-[16px] flex flex-col bkms-bg-card">
    <div class="leading-[40px] flex items-center justify-between px-[10px]">
      <span class="bkms-text-title font-bold">{{ $t('状态') }}</span>
      <Button
        text
        theme="primary"
        @click="resetFilters"
        >{{ $t('全选') }}</Button
      >
    </div>
    <Select
      v-model="status"
      class="h-[32px]"
      :clearable="false"
      :placeholder="$t('请选择状态')"
      @toggle="isStatusPopoverShow = !isStatusPopoverShow"
    >
      <template #trigger>
        <div
          :class="[
            'px-[12px] flex items-center justify-between group bkms-text-body border-[1px] h-full text-[14px] cursor-pointer rounded-bkms-base',
            isStatusPopoverShow
              ? 'bkms-bg-card bkms-line-active'
              : 'bg-bkms-neutral-6 border-[transparent] hover:bg-bkms-neutral-6',
          ]"
        >
          <div class="flex items-center gap-[8px]">
            <TopologyStatusIcon
              :size="12"
              :type="status"
            />
            <span class="whitespace-nowrap bkms-text-body text-[12px]">
              {{ statusLabel[status] }} ( {{ statusCounts[status] }} )
            </span>
          </div>
          <AngleDownFill
            :class="['text-bkms-navy-5 group-hover:bkms-text-secondary', isStatusPopoverShow ? '' : 'rotate-180']"
          />
        </div>
      </template>
      <Select.Option
        v-for="item in statusOptions"
        :id="item.value"
        :key="item.value"
        :name="item.label"
      >
        <div class="flex items-center gap-[8px]">
          <TopologyStatusIcon
            :size="12"
            :type="item.value"
          />
          <span>{{ item.label }} ( {{ item.count }} )</span>
        </div>
      </Select.Option>
    </Select>

    <div class="flex-1 overflow-y-auto">
      <div
        v-for="item in categorizedNodes"
        :key="item.id"
        class="mt-[4px]"
      >
        <div
          class="flex items-center gap-[8px] h-[40px] px-[10px] bkms-text-title cursor-pointer select-none hover:bkms-bg-page"
          @click="toggleCategory(item.id)"
        >
          <component
            :is="item.icon"
            v-if="item.icon"
            class="category-icon w-[16px] h-[16px] shrink-0"
          />
          <span
            v-else
            class="w-[16px] h-[16px] shrink-0"
          ></span>
          <span class="flex-1 min-w-0 ellipsis">{{ $t(item.label) }}</span>
          <AngleDownLine
            class="text-[12px] bkms-text-secondary shrink-0 transition-transform"
            :class="isCategoryExpanded(item.id) ? '' : '-rotate-90'"
          />
        </div>

        <FlexRow
          v-for="resource in item.kinds"
          v-show="isCategoryExpanded(item.id)"
          :key="resource.kind"
          class="h-[32px] px-[10px] rounded-bkms-base hover:bkms-bg-page cursor-pointer"
          :class="isKindVisible(resource.kind) ? 'bkms-bg-page bkms-text-title' : 'bkms-text-secondary'"
          lclass="flex items-center gap-[8px]"
          @click="toggleResourceNodes(resource)"
        >
          <template #left>
            <!-- 无框勾选替代整行蓝底：选中显示勾，未选中保留圆点占住分类图标列 -->
            <span class="w-[16px] h-[16px] shrink-0 flex items-center justify-center leading-none">
              <Done
                v-if="isKindVisible(resource.kind)"
                class="bkms-text-brand"
                fill="currentColor"
                :height="22"
                :width="22"
              />
              <span v-else>·</span>
            </span>
            <span
              class="max-w-[150px] ellipsis"
              :title="pluralize(resource.kind)"
              >{{ pluralize(resource.kind) }}</span
            >
          </template>
          <template #right>
            <span
              class="px-[8px] py-[2px] rounded-bkms-base"
              :class="
                isKindVisible(resource.kind)
                  ? 'bkms-bg-active bkms-text-brand'
                  : 'bg-bkms-neutral-6 bkms-text-secondary'
              "
              >{{ resource.nodes.length }}</span
            >
          </template>
        </FlexRow>
      </div>
    </div>
  </div>
</template>

<script lang="ts" setup>
  import { computed, ref, watch } from 'vue';

  import { Button, Select } from 'bkui-vue';
  import { AngleDownFill, AngleDownLine, Done } from 'bkui-vue/lib/icon';
  import pluralize from 'pluralize';
  import { useI18n } from 'vue-i18n';
  import { TopologyNodeOutputObj } from '~/@types/v1/topology';

  /** 统计面板中使用的节点类型（id/kind 保证存在） */
  type SearchNode = Omit<TopologyNodeOutputObj, 'id' | 'kind'> & {
    id: string;
    kind: string;
  };

  import {
    type ResourceCategory,
    getKindCategory,
    getTopologyNodeStatus,
    RESOURCE_CATEGORIES,
    UNKNOWN_CATEGORY_ICON,
  } from './constants';
  import TopologyStatusIcon from './topology-status-icon.vue';
  import { type CategoryGroup, type NodeStatus, type StatusCounts, KindGroup, TOPO_NODE_STATUS_ORDER } from './types';

  const props = withDefaults(
    defineProps<{
      nodes?: SearchNode[];
    }>(),
    {
      nodes: () => [],
    },
  );

  const visibleNodeIds = defineModel<string[]>('visibleNodeIds', { required: true });

  const { t } = useI18n();

  // 状态筛选
  const status = ref<NodeStatus>('all');
  const statusLabel = computed(
    () =>
      ({
        all: t('全部'),
        healthy: t('正常'),
        error: t('异常'),
        warning: t('告警'),
        unknown: t('其他'),
      }) satisfies Record<NodeStatus, string>,
  );
  const statusCounts = computed<StatusCounts>(() => {
    const counts: StatusCounts = {
      all: props.nodes.length,
      healthy: 0,
      error: 0,
      warning: 0,
      unknown: 0,
    };
    for (const node of props.nodes) counts[getTopologyNodeStatus(node)] += 1;
    return counts;
  });
  const statusOptions = computed(() =>
    TOPO_NODE_STATUS_ORDER.map(status => ({
      label: statusLabel.value[status],
      value: status,
      count: statusCounts.value[status],
    })).filter(item => item.count > 0),
  );
  const isStatusPopoverShow = ref(false);

  // 状态改变时，重置资源过滤为全选并同步更新可见节点
  watch(status, () => {
    isAllKindsSelected.value = true;
    visibleResourceKinds.value = [...allKinds.value];
    syncVisibleNodeIds();
  });

  // 节点分类列表
  const nodesForCategoryList = computed(() => {
    if (status.value === 'all') return props.nodes || [];
    return props.nodes.filter(n => getTopologyNodeStatus(n) === status.value);
  });

  const categorizedNodes = computed<CategoryGroup[]>(() =>
    buildCategorizedGroups(nodesForCategoryList.value, t('其他')),
  );

  /** 按类别 -> kind 对节点分组，类别顺序固定，kind 按字母排序；基于当前状态筛选 */
  function buildCategorizedGroups(allNodes: SearchNode[], unknownLabel: string): CategoryGroup[] {
    const byKind = new Map<string, TopologyNodeOutputObj[]>();
    for (const n of allNodes) {
      const list = byKind.get(n.kind);
      if (list) list.push(n);
      else byKind.set(n.kind, [n]);
    }

    const byCategory = new Map(RESOURCE_CATEGORIES.map(c => [c.id, [] as KindGroup[]]));
    const unknownKindGroups: KindGroup[] = [];

    for (const [kind, kindNodes] of byKind) {
      const category = getKindCategory(kind);
      const group: KindGroup = { kind, nodes: kindNodes };
      if (category === 'unknown') unknownKindGroups.push(group);
      else byCategory.get(category)!.push(group);
    }

    const sortKindGroups = (groups: KindGroup[]) => {
      groups.sort((a, b) => a.kind.localeCompare(b.kind));
      return groups;
    };

    const ordered: CategoryGroup[] = RESOURCE_CATEGORIES.map(meta => ({
      icon: meta.icon,
      id: meta.id,
      kinds: sortKindGroups([...byCategory.get(meta.id)!]),
      label: meta.label,
    })).filter(g => g.kinds.length > 0);

    if (unknownKindGroups.length > 0) {
      ordered.push({
        icon: UNKNOWN_CATEGORY_ICON,
        id: 'unknown',
        kinds: sortKindGroups([...unknownKindGroups]),
        label: unknownLabel,
      });
    }

    return ordered;
  }

  /** 恢复默认：状态改为全部，资源过滤全选 */
  function resetFilters() {
    status.value = 'all';
    isAllKindsSelected.value = true;
    visibleResourceKinds.value = [...allKinds.value];
    visibleNodeIds.value = [];
  }

  /** 点击资源分类列表中的资源，更新可见节点列表 */
  const allKinds = computed(() => categorizedNodes.value.flatMap(g => g.kinds.map(k => k.kind)));
  const visibleResourceKinds = ref<string[]>([]);
  /** 显式记录当前是否处于 Kind 全选态，避免 30s 轮询新增异常 Kind 时因数组长度变化而漏滤 */
  const isAllKindsSelected = ref(true);

  watch(
    () => props.nodes,
    () => {
      if (isAllKindsSelected.value) {
        visibleResourceKinds.value = [...allKinds.value];
      } else {
        const validSet = new Set(allKinds.value);
        visibleResourceKinds.value = visibleResourceKinds.value.filter(k => validSet.has(k));
      }
      if (status.value !== 'all' || !isAllKindsSelected.value) {
        syncVisibleNodeIds();
      }
    },
    { immediate: true },
  );

  /** 根据当前状态和资源过滤，同步可见节点列表（内容未变化时不重写引用，避免轮询触发假筛选重排） */
  function syncVisibleNodeIds() {
    let next: string[];
    if (isAllKindsSelected.value && status.value === 'all') {
      // 全部状态 + 全部资源选中 = 不过滤
      next = [];
    } else if (isAllKindsSelected.value) {
      // 非全部状态 + 全部资源选中 = 仅按状态过滤；结果为空时用占位 ID，避免空数组被视为"不过滤"
      const filtered = nodesForCategoryList.value.map(node => node.id);
      next = filtered.length > 0 ? filtered : ['__none__'];
    } else {
      // 按当前状态和资源类型过滤
      const filtered = nodesForCategoryList.value
        .filter(node => visibleResourceKinds.value.includes(node.kind))
        .map(node => node.id);
      next = filtered.length > 0 ? filtered : ['__none__'];
    }

    const prev = visibleNodeIds.value;
    if (prev.length === next.length && next.every((id, idx) => prev[idx] === id)) return;
    visibleNodeIds.value = next;
  }

  /** 分类默认展开；折叠只收起菜单，不改当前资源筛选 */
  const collapsedCategoryIds = ref(new Set<ResourceCategory>());

  function isCategoryExpanded(id: ResourceCategory) {
    return !collapsedCategoryIds.value.has(id);
  }

  function isKindVisible(kind: string) {
    return visibleResourceKinds.value.includes(kind);
  }

  function toggleCategory(id: ResourceCategory) {
    const next = new Set(collapsedCategoryIds.value);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    collapsedCategoryIds.value = next;
  }

  function toggleResourceNodes(resource: KindGroup) {
    if (visibleResourceKinds.value.includes(resource.kind)) {
      visibleResourceKinds.value = visibleResourceKinds.value.filter(kind => kind !== resource.kind);
    } else {
      visibleResourceKinds.value.push(resource.kind);
    }
    isAllKindsSelected.value =
      allKinds.value.length > 0 && allKinds.value.every(kind => visibleResourceKinds.value.includes(kind));
    syncVisibleNodeIds();
  }

  defineExpose({
    resetFilters,
  });
</script>

<style scoped>
  .category-icon,
  .category-icon :deep(svg) {
    width: 16px;
    height: 16px;
  }
</style>
