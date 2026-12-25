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
    ref="tableContainerRef"
    class="h-full p-[16px] bkms-bg-page flex flex-col"
  >
    <div
      class="flex-1 min-h-0 bkms-bg-card rounded-bkms-card shadow-[0_2px_4px_0_var(--bkms-shadow-card)] overflow-hidden"
    >
      <Table
        :data="sortedNodes"
        :max-height="tableMaxHeight"
      >
        <template #empty>
          <TableException
            :type="hasActiveFilter ? 'search' : 'empty'"
            @clear="emit('clear-filter')"
          />
        </template>
        <TableColumn
          :label="$t('资源名称')"
          :min-width="240"
          show-overflow="tooltip"
        >
          <template #default="{ row }">
            <div class="flex items-center gap-[8px] min-w-0">
              <component
                :is="KIND_ICON_ASIDE_MAP[row.kind]"
                v-if="KIND_ICON_ASIDE_MAP[row.kind]"
                class="w-[16px] h-[16px] shrink-0"
              />
              <span
                v-else
                class="bkms-icon bkms-icon-space-basic text-[16px] shrink-0 bkms-text-secondary"
              ></span>
              <Button
                class="truncate"
                text
                theme="primary"
                @click="emit('view-detail', 'overview', toTopoNodeData(row))"
              >
                {{ row.name }}
              </Button>
            </div>
          </template>
        </TableColumn>
        <TableColumn
          :label="$t('类型')"
          show-overflow="tooltip"
          :width="180"
        >
          <template #default="{ row }">
            <span>{{ row.kind }}</span>
          </template>
        </TableColumn>
        <TableColumn
          :label="$t('命名空间')"
          show-overflow="tooltip"
          :width="160"
        >
          <template #default="{ row }">
            <span
              v-if="isEscapedNamespace(row, envNamespace)"
              class="px-[6px] py-[1px] text-[12px] rounded-bkms-field bkms-bg-brand-soft bkms-text-brand"
            >
              {{ row.namespace }}
            </span>
            <span v-else-if="row.namespace">{{ row.namespace }}</span>
            <span
              v-else
              class="bkms-text-secondary"
              >{{ $t('集群级') }}</span
            >
          </template>
        </TableColumn>
        <TableColumn
          :label="$t('状态')"
          :width="150"
        >
          <template #default="{ row }">
            <span
              v-bk-tooltips="{
                content: row.reason,
                disabled: !row.reason,
              }"
              class="inline-flex items-center gap-[6px]"
            >
              <TopologyStatusIcon
                :size="12"
                :type="getTopologyNodeStatus(row)"
              />
              <span>{{ row.status || 'Unknown' }}</span>
            </span>
          </template>
        </TableColumn>
        <TableColumn
          fixed="right"
          :label="$t('操作')"
          :width="220"
        >
          <template #default="{ row }">
            <div class="flex items-center gap-[16px] min-h-[22px]">
              <Button
                text
                theme="primary"
                @click="emit('view-detail', 'overview', toTopoNodeData(row))"
              >
                {{ $t('概览') }}
              </Button>
              <Button
                text
                theme="primary"
                @click="emit('view-detail', 'yaml', toTopoNodeData(row))"
              >
                YAML
              </Button>
              <Button
                text
                theme="primary"
                @click="emit('locate', row.id)"
              >
                {{ $t('在拓扑中定位') }}
              </Button>
            </div>
          </template>
        </TableColumn>
      </Table>
    </div>
  </div>
</template>

<script lang="ts" setup>
  import { computed, ref } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Button } from 'bkui-vue';
  import { TopologyNode } from '~/@types/topology';
  import TableException from '~/components/table-exception.vue';
  import { useElementHeight } from '~/composables/use-element-height';

  import { getTopologyNodeStatus, isEscapedNamespace, KIND_ICON_ASIDE_MAP, matchesTopologyNode } from './constants';
  import TopologyStatusIcon from './topology-status-icon.vue';

  import type { NodeStatus, TopoNodeData } from './types';

  const props = withDefaults(
    defineProps<{
      envNamespace?: string;
      keyword?: string;
      nodes: TopologyNode[];
      showOnlyNodeIds?: string[];
    }>(),
    {
      envNamespace: '',
      keyword: '',
      showOnlyNodeIds: () => [],
    },
  );

  const emit = defineEmits<{
    'clear-filter': [];
    locate: [nodeId: string];
    'view-detail': [action: string, nodeData: TopoNodeData];
  }>();

  const tableContainerRef = ref<HTMLElement>();
  const { height: containerHeight } = useElementHeight(tableContainerRef, { defaultHeight: 400 });
  const tableMaxHeight = computed(() => Math.max(200, containerHeight.value - 32));

  /** 状态严重度排序权重：异常 → 告警 → 未知 → 正常 */
  const STATUS_SORT_ORDER: Record<NodeStatus, number> = {
    error: 0,
    warning: 1,
    unknown: 2,
    healthy: 3,
    all: 4,
  };

  const hasActiveFilter = computed(() => props.showOnlyNodeIds.length > 0 || props.keyword.trim().length > 0);

  const sortedNodes = computed(() => {
    const visibleSet = props.showOnlyNodeIds.length > 0 ? new Set(props.showOnlyNodeIds) : null;
    const filtered = props.nodes.filter(node => {
      if (node.kind === 'App') return false;
      if (visibleSet && (!node.id || !visibleSet.has(node.id))) return false;
      return matchesTopologyNode(node, props.keyword);
    });

    return filtered.sort((a, b) => {
      const sa = STATUS_SORT_ORDER[getTopologyNodeStatus(a)];
      const sb = STATUS_SORT_ORDER[getTopologyNodeStatus(b)];
      if (sa !== sb) return sa - sb;
      const kindDiff = (a.kind ?? '').localeCompare(b.kind ?? '');
      if (kindDiff !== 0) return kindDiff;
      return (a.name ?? '').localeCompare(b.name ?? '');
    });
  });

  function toTopoNodeData(node: TopologyNode): TopoNodeData {
    return {
      ...node,
      collapsed: false,
      nodeStatus: getTopologyNodeStatus(node),
    };
  }
</script>
