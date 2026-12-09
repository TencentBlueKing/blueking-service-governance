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
  <div class="overflow-hidden rounded-bkms-card bkms-bg-card p-[16px] shadow-[0_2px_4px_0_var(--bkms-shadow-card)]">
    <Skeleton
      :loading="loading"
      theme="gray"
    >
      <template #loading>
        <div class="mb-[16px] flex items-center justify-between">
          <Layout.shape :width="320" />
          <Layout.shape :width="520" />
        </div>
        <Layout.table />
      </template>
      <div class="mb-[16px] flex items-center">
        <Radio.Group
          v-model="filter"
          class="cluster-bind-filter"
          type="capsule"
        >
          <Radio.Button label="all">
            <div class="flex items-center justify-center">
              {{ $t('全部') }}
              <span :class="countBadgeClass(filter === 'all')">{{ clusters.length }}</span>
            </div>
          </Radio.Button>
          <Radio.Button label="unbound">
            <div class="flex items-center justify-center">
              {{ $t('未绑定') }}
              <span :class="countBadgeClass(filter === 'unbound')">{{ unboundCount }}</span>
            </div>
          </Radio.Button>
          <Radio.Button label="operatorPending">
            <div class="flex items-center justify-center">
              {{ $t('待处理') }}
              <span :class="countBadgeClass(filter === 'operatorPending')">{{ operatorPendingCount }}</span>
            </div>
          </Radio.Button>
        </Radio.Group>
        <SearchSelect
          v-model="searchValue"
          class="ml-auto !w-[520px] bkms-bg-card relative z-[100]"
          :data="searchSelectData"
          :placeholder="
            createPlaceholder({
              type: 'searchSelect',
              labels: ['集群 ID', '集群名称', '环境', '北极星接入点', '是否安装组件'],
            })
          "
          unique-select
          value-behavior="need-key"
        />
      </div>
      <Table
        v-bkloading="{ loading, zIndex: 8 }"
        class="bkms-bg-card"
        :data="filteredClusters"
        :row-config="{ isHover: true }"
        :row-height="56"
      >
        <template #empty>
          <TableException
            v-if="hasSearch"
            type="search"
            @clear="searchValue = []"
          />
          <Exception
            v-else
            class="py-[40px]"
            scene="part"
            type="empty"
          >
            <div class="text-[14px] bkms-text-body">
              {{
                filter === 'unbound'
                  ? $t('暂无未绑定的集群')
                  : filter === 'operatorPending'
                    ? $t('组件都已安装')
                    : $t('没有符合条件的集群')
              }}
            </div>
          </Exception>
        </template>
        <TableColumn
          field="clusterID"
          :label="$t('集群')"
          min-width="180"
        >
          <template #default="{ row }: { row: PolarisSpaceCluster }">
            <div class="leading-[20px]">
              <div class="truncate bkms-text-title">{{ row.clusterID }}</div>
              <div
                v-if="row.clusterName"
                class="truncate bkms-text-secondary"
              >
                {{ row.clusterName }}
              </div>
            </div>
          </template>
        </TableColumn>
        <TableColumn
          field="envs"
          :label="$t('环境')"
          min-width="260"
          :show-overflow="false"
        >
          <template #default="{ row }: { row: PolarisSpaceCluster }">
            <MoreTag
              v-if="row.envs.length"
              :data="row.envs.map(env => env.displayName || env.name)"
              popover-theme="popover-dark-translucent"
            />
            <span
              v-else
              class="bkms-text-secondary"
            >
              {{ $t('暂无环境') }}
            </span>
          </template>
        </TableColumn>
        <TableColumn
          field="accessPointID"
          :label="$t('北极星接入点')"
          min-width="180"
        >
          <template #default="{ row }: { row: PolarisSpaceCluster }">
            <span
              v-if="row.accessPointID"
              class="bkms-text-title"
            >
              {{ getAccessPointName(row.accessPointID) }}
            </span>
            <span
              v-else
              v-bk-tooltips="{
                content: $t('集群上的环境连不上北极星：不能添加北极星配置，tRPC 应用部署前检查会失败'),
                disabled: !row.envs.length,
              }"
              class="inline-flex items-center"
            >
              <StatusDotIcon
                icon="warning"
                :size="12"
              />
              <span
                :class="
                  row.envs.length ? 'border-b border-dashed border-bkms-line-input leading-[20px]' : 'leading-[20px]'
                "
              >
                {{ $t('未绑定') }}
              </span>
            </span>
          </template>
        </TableColumn>
        <TableColumn
          :label="$t('是否安装组件')"
          width="160"
        >
          <template #default="{ row }: { row: PolarisSpaceCluster }">
            <OperatorState
              v-if="getPoint(row)"
              :state="getOperatorState(getPoint(row)!, row.clusterID).state"
            />
            <span
              v-else
              class="bkms-text-disabled"
              >--</span
            >
          </template>
        </TableColumn>
        <TableColumn
          fixed="right"
          :label="$t('操作')"
          :show-overflow="false"
          width="200"
        >
          <template #default="{ row }: { row: PolarisSpaceCluster }">
            <Button
              v-if="!row.accessPointID"
              text
              theme="primary"
              @click="emit('bind', row)"
            >
              {{ $t('绑定接入点') }}
            </Button>
            <div
              v-else
              class="flex items-center gap-[8px]"
            >
              <Button
                v-if="getOperatorAction(row)"
                text
                theme="primary"
                @click="emit('install', getPoint(row)!)"
              >
                {{ getOperatorAction(row) }}
              </Button>
              <span
                v-bk-tooltips="{
                  content: $t('集群上的环境正被北极星配置使用，不能更换接入点'),
                  disabled: !row.inUse,
                }"
                class="inline-flex"
              >
                <Button
                  :disabled="row.inUse"
                  text
                  theme="primary"
                  @click="emit('bind', row)"
                >
                  {{ $t('更换接入点') }}
                </Button>
              </span>
            </div>
          </template>
        </TableColumn>
      </Table>
    </Skeleton>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Button, Exception, Radio, SearchSelect } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import MoreTag from '~/components/more-tag.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import Skeleton from '~/components/skeleton/skeleton.vue';
  import StatusDotIcon from '~/components/status-dot-icon.vue';
  import TableException from '~/components/table-exception.vue';
  import { useSearchPlaceholder } from '~/composables/use-search-placeholder';

  import OperatorState, { type OperatorStateInfo, type OperatorStateKey } from './operator-state.vue';

  import type { ISearchItem, ISearchValue } from 'bkui-vue/lib/search-select/utils';
  import type { PolarisAccessPoint, PolarisSpaceCluster } from '~/@types/polaris-access-point';

  const props = defineProps<{
    accessPoints: PolarisAccessPoint[];
    clusters: PolarisSpaceCluster[];
    getAccessPointName: (id?: string) => string;
    getOperatorState: (point: PolarisAccessPoint, clusterID?: string) => OperatorStateInfo;
    loading?: boolean;
  }>();
  const emit = defineEmits<{
    (e: 'bind', cluster: PolarisSpaceCluster): void;
    (e: 'install', point: PolarisAccessPoint): void;
  }>();

  const { t } = useI18n();
  const { createPlaceholder } = useSearchPlaceholder();
  const filter = defineModel<'all' | 'operatorPending' | 'unbound'>('filter', { default: 'all' });
  const searchValue = ref<ISearchValue[]>([]);
  const hasSearch = computed(() => searchValue.value.length > 0);
  /**
   * 绑定后行位置冻结：首次进入按优先级排好序，之后绑/装只改内容不挪行；
   * 组件重新挂载（刷新页面）才重新按优先级排。
   */
  const frozenOrder = ref<string[]>([]);

  const operatorStateLabel = computed<Record<OperatorStateKey, string>>(() => ({
    failed: t('安装失败'),
    installing: t('安装中'),
    notInstalled: t('未安装'),
    outdated: t('待更新'),
    queryFailed: t('状态查询失败'),
    ready: t('已安装'),
  }));

  const OPERATOR_STATE_ORDER: OperatorStateKey[] = ['notInstalled', 'installing', 'ready', 'failed', 'outdated'];

  /** 和接入点列表同一套：多字段 SearchSelect，是否安装组件可多选 */
  const searchSelectData = computed<ISearchItem[]>(() => [
    { id: 'clusterID', name: t('集群 ID') },
    { id: 'clusterName', name: t('集群名称') },
    { id: 'env', name: t('环境') },
    { id: 'accessPoint', name: t('北极星接入点') },
    {
      id: 'operatorState',
      name: t('是否安装组件'),
      multiple: true,
      children: OPERATOR_STATE_ORDER.map(id => ({
        id,
        name: operatorStateLabel.value[id],
      })),
    },
  ]);

  function conditionText(condition: ISearchValue) {
    return (condition.values || [])
      .map(item => String(item.id || item.name || ''))
      .join(' ')
      .toLowerCase();
  }

  /** 胶囊上的数量：选中浅蓝底蓝字，未选中白底，和部署总览的环境筛选一致 */
  function countBadgeClass(active: boolean) {
    return [
      'ml-[4px] h-[16px] rounded-bkms-full px-[6px] leading-[16px]',
      active ? 'bkms-bg-active bkms-text-brand' : 'bkms-bg-card',
    ];
  }

  /** 按组件状态给出具体要做的事，都在接入点的「安装组件」步骤里完成 */
  function getOperatorAction(cluster: PolarisSpaceCluster) {
    const point = getPoint(cluster);
    if (!point) return '';
    return {
      failed: t('重新安装'),
      installing: t('查看进度'),
      notInstalled: t('安装组件'),
      outdated: t('更新组件'),
      queryFailed: '',
      ready: '',
    }[props.getOperatorState(point, cluster.clusterID).state];
  }

  function getPoint(cluster: PolarisSpaceCluster) {
    return props.accessPoints.find(point => point.id === cluster.accessPointID);
  }

  function isOperatorPending(cluster: PolarisSpaceCluster) {
    const point = getPoint(cluster);
    return !!point && props.getOperatorState(point, cluster.clusterID).pending;
  }

  function matchCluster(cluster: PolarisSpaceCluster, condition: ISearchValue) {
    if (condition.id === 'operatorState') {
      const selected = (condition.values || []).map(item => item.id);
      if (!selected.length) return true;
      const point = getPoint(cluster);
      if (!point) return false;
      return selected.includes(props.getOperatorState(point, cluster.clusterID).state);
    }
    const keyword = conditionText(condition);
    if (!keyword) return true;
    if (condition.id === 'clusterID') return cluster.clusterID.toLowerCase().includes(keyword);
    if (condition.id === 'clusterName') return (cluster.clusterName || '').toLowerCase().includes(keyword);
    if (condition.id === 'env') {
      return cluster.envs.some(env => (env.displayName || env.name || '').toLowerCase().includes(keyword));
    }
    if (condition.id === 'accessPoint') {
      return props.getAccessPointName(cluster.accessPointID).toLowerCase().includes(keyword);
    }
    return true;
  }

  const unboundCount = computed(() => props.clusters.filter(cluster => !cluster.accessPointID).length);
  const operatorPendingCount = computed(() => props.clusters.filter(isOperatorPending).length);

  function seedOrder(clusters: PolarisSpaceCluster[]) {
    return [...clusters].sort((a, b) => sortWeight(a) - sortWeight(b)).map(cluster => cluster.clusterID);
  }

  /** 有环境却没绑定的最急，其次是组件没就绪；没有环境的未绑定集群不影响使用，排最后 */
  function sortWeight(cluster: PolarisSpaceCluster) {
    if (!cluster.accessPointID) return cluster.envs.length ? 0 : 3;
    return isOperatorPending(cluster) ? 1 : 2;
  }

  watch(
    () => props.clusters,
    clusters => {
      if (!clusters.length) {
        frozenOrder.value = [];
        return;
      }
      if (!frozenOrder.value.length) {
        frozenOrder.value = seedOrder(clusters);
        return;
      }
      const existing = new Set(clusters.map(cluster => cluster.clusterID));
      const known = new Set(frozenOrder.value);
      const newcomers = clusters
        .filter(cluster => !known.has(cluster.clusterID))
        .sort((a, b) => sortWeight(a) - sortWeight(b))
        .map(cluster => cluster.clusterID);
      frozenOrder.value = [...frozenOrder.value.filter(id => existing.has(id)), ...newcomers];
    },
    { immediate: true },
  );

  const filteredClusters = computed(() => {
    const orderIndex = new Map(frozenOrder.value.map((id, index) => [id, index]));
    return props.clusters
      .filter(cluster => {
        if (filter.value === 'unbound' && cluster.accessPointID) return false;
        if (filter.value === 'operatorPending' && !isOperatorPending(cluster)) return false;
        return searchValue.value.every(condition => matchCluster(cluster, condition));
      })
      .sort(
        (a, b) =>
          (orderIndex.get(a.clusterID) ?? Number.MAX_SAFE_INTEGER) -
          (orderIndex.get(b.clusterID) ?? Number.MAX_SAFE_INTEGER),
      );
  });
</script>

<style lang="postcss" scoped>
  /* 去掉胶囊选中项左侧分隔竖线 */
  .cluster-bind-filter :deep(.bk-radio-button::before) {
    display: none;
  }
</style>
