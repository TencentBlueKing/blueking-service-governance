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
  <div>
    <Teleport
      v-if="canTeleportHeader"
      to="#space-page-header"
    >
      <TabHeader
        v-if="isSpaceMode"
        v-model:active-tab="activeTab"
        :tabs="tabList"
        :title="$t('北极星接入点')"
      />
    </Teleport>
    <div
      v-if="platformDefault"
      class="mb-[16px] overflow-hidden rounded-bkms-card bkms-bg-card px-[16px] py-[12px] text-[12px] shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
    >
      <div class="flex items-center">
        <i class="bkms-icon bkms-icon-polaris mr-[8px] shrink-0 text-[16px] bkms-text-brand"></i>
        <span class="shrink-0 font-bold bkms-text-title">{{ platformDefault.name }}</span>
        <Tag
          class="ml-[8px] shrink-0"
          size="small"
        >
          {{ $t('平台默认') }}
        </Tag>
        <a
          class="ml-auto inline-flex shrink-0 items-center bkms-text-brand"
          :href="platformDefault.consoleURL"
          rel="noopener noreferrer"
          target="_blank"
        >
          {{ $t('打开控制台') }}
          <Share class="ml-[4px]" />
        </a>
      </div>
      <p class="mt-[8px] pl-[24px] leading-[20px] bkms-text-body">
        {{
          $t('集群未绑定接入点时，环境使用这一套。地址和 Token 由平台管理员维护，当前有 {0} 个环境在用。', [
            platformEnvCount,
          ])
        }}
      </p>
    </div>

    <Alert
      v-if="loadFailed"
      class="mb-[16px]"
      theme="warning"
    >
      {{ $t('接入点数据加载失败，当前状态可能不准确，请刷新页面重试') }}
    </Alert>

    <div
      v-if="isSpaceMode && activeTab === 'accessPoint'"
      class="overflow-hidden rounded-bkms-card bkms-bg-card p-[16px] shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
    >
      <Skeleton
        :loading="accessPointTabLoading"
        theme="gray"
      >
        <template #loading>
          <FlexRow class="mb-[16px]">
            <template #left>
              <Layout.shape :width="104" />
            </template>
            <template #right>
              <Layout.shape :width="520" />
            </template>
          </FlexRow>
          <Layout.table />
        </template>
        <FlexRow class="mb-[16px]">
          <template #left>
            <Button
              theme="primary"
              @click="handleCreate"
            >
              <Plus
                :height="24"
                :width="24"
              />
              {{ $t('新建接入点') }}
            </Button>
          </template>
          <template #right>
            <SearchSelect
              v-model="searchValue"
              class="w-[520px] bkms-bg-card relative z-[100]"
              :data="searchSelectData"
              :placeholder="
                createPlaceholder({
                  type: 'searchSelect',
                  labels: ['名称', 'ID', '客户端访问地址', '连通状态'],
                })
              "
              unique-select
              value-behavior="need-key"
            />
          </template>
        </FlexRow>
        <Table
          ref="tableRef"
          v-bkloading="{ loading, zIndex: 8 }"
          :data="filteredAccessPoints"
          :filter-config="{ remote: true }"
          :row-config="{ isHover: true }"
          :row-height="56"
          @filter-change="handleFilterChange"
        >
          <template #empty>
            <TableException
              v-if="hasAccessPointFilter"
              type="search"
              @clear="searchValue = []"
            />
            <Exception
              v-else
              class="py-[40px]"
              scene="part"
              type="empty"
            >
              <div class="text-[14px] bkms-text-body">{{ $t('还没有登记业务自己的北极星') }}</div>
              <div class="mt-[8px] text-[12px] bkms-text-secondary">
                {{
                  platformDefault
                    ? $t(
                        '当前空间的环境都使用平台默认北极星。业务使用腾讯云北极星时，在这里登记实例的访问地址和 Token。',
                      )
                    : $t('登记腾讯云北极星实例后，环境才能绑定它，应用才能注册北极星服务。')
                }}
              </div>
              <Button
                class="mt-[16px]"
                text
                theme="primary"
                @click="handleCreate"
              >
                {{ $t('立即新建') }}
              </Button>
            </Exception>
          </template>
          <TableColumn
            field="name"
            :label="$t('名称')"
            min-width="160"
          >
            <template #default="{ row }: { row: PolarisAccessPoint }">
              <div class="leading-[20px]">
                <div class="flex items-center">
                  <span class="truncate bkms-text-title">{{ row.name }}</span>
                  <a
                    v-bk-tooltips="$t('打开北极星控制台')"
                    class="ml-[6px] inline-flex shrink-0 bkms-text-brand"
                    :href="row.consoleURL"
                    rel="noopener noreferrer"
                    target="_blank"
                  >
                    <Share />
                  </a>
                </div>
                <div class="truncate bkms-text-secondary">
                  <UserDisplay :value="row.updater" /> ·
                  <span v-bk-tooltips="{ content: relativeTime(row.updatedAt).tooltip, placement: 'top' }">
                    {{ $t('{0}更新', [relativeTime(row.updatedAt).text]) }}
                  </span>
                </div>
              </div>
            </template>
          </TableColumn>
          <TableColumn
            field="clientHosts"
            :label="$t('客户端访问地址')"
            min-width="200"
          >
            <template #default="{ row }: { row: PolarisAccessPoint }">
              <span class="bkms-text-body">{{ getClientHosts(row).join('、') || '--' }}</span>
            </template>
          </TableColumn>
          <TableColumn
            field="boundClusters"
            :label="$t('绑定集群')"
            :show-overflow="false"
            width="130"
          >
            <template #default="{ row }: { row: PolarisAccessPoint }">
              <Popover
                v-if="row.boundClusters.length"
                placement="bottom"
                theme="light"
              >
                <Button
                  text
                  theme="primary"
                >
                  {{ row.boundClusters.length }}
                </Button>
                <template #content>
                  <div class="w-[360px] text-[12px] leading-[20px]">
                    <div
                      v-for="cluster in row.boundClusters"
                      :key="cluster.clusterID"
                      class="border-t border-solid border-bkms-line-light py-[6px] first:border-t-0"
                    >
                      <div class="flex items-start">
                        <div class="min-w-0 flex-1">
                          <div class="truncate bkms-text-title">{{ cluster.clusterID }}</div>
                          <div
                            v-if="cluster.clusterName"
                            class="truncate bkms-text-secondary"
                          >
                            {{ cluster.clusterName }}
                          </div>
                        </div>
                        <OperatorState
                          class="ml-auto shrink-0 pl-[12px]"
                          :state="getOperatorState(row, cluster.clusterID).state"
                        />
                      </div>
                    </div>
                  </div>
                </template>
              </Popover>
              <span v-else>0</span>
              <div v-if="getPendingOperatorCount(row)">
                <Button
                  v-bk-tooltips="$t('查看并处理各集群的 bcs-polaris-operator')"
                  class="!text-[12px] !text-bkms-warning-2"
                  text
                  @click="handleEdit(row, 2)"
                >
                  {{ $t('{0} 个集群待处理', [getPendingOperatorCount(row)]) }}
                </Button>
              </div>
            </template>
          </TableColumn>
          <TableColumn
            field="lastCheckStatus"
            :filters="statusFilterOptions"
            min-width="220"
            :show-overflow="false"
          >
            <template #header>
              <CustomFilter
                field="lastCheckStatus"
                :filters="statusFilterOptions"
                :label="$t('连通状态')"
                :show-all="false"
                :table-ref="tableRef"
              />
            </template>
            <template #default="{ row }: { row: PolarisAccessPoint }">
              <div class="min-w-0 leading-[20px]">
                <div class="flex items-center">
                  <ColorIcon
                    class="mr-[4px]"
                    :icon="row.lastCheckStatus === 'failed' ? 'abnormal' : 'normal'"
                  />
                  <span :class="row.lastCheckStatus === 'failed' ? 'text-bkms-danger-2' : 'bkms-text-title'">
                    {{ row.lastCheckStatus === 'failed' ? $t('连接失败') : $t('正常') }}
                  </span>
                  <Button
                    v-if="row.lastCheckStatus === 'failed'"
                    v-bk-tooltips="$t('处理好网络或 Token 后，用已保存的地址和 Token 再连一次')"
                    class="ml-[12px] !text-[12px]"
                    :loading="retestingID === row.id"
                    text
                    theme="primary"
                    @click="handleRetest(row)"
                  >
                    {{ $t('重新检测') }}
                  </Button>
                </div>
                <div
                  v-if="row.lastCheckStatus === 'failed' && row.lastCheckMessage"
                  v-bk-tooltips="{ content: row.lastCheckMessage, placement: 'top' }"
                  class="truncate bkms-text-secondary"
                >
                  {{ row.lastCheckMessage }}
                </div>
                <div
                  v-else
                  class="truncate bkms-text-secondary"
                >
                  <span v-bk-tooltips="{ content: relativeTime(row.lastCheckedAt).tooltip, placement: 'top' }">
                    {{ $t('{0}检测', [relativeTime(row.lastCheckedAt).text]) }}
                  </span>
                </div>
              </div>
            </template>
          </TableColumn>
          <TableColumn
            fixed="right"
            :label="$t('操作')"
            :show-overflow="false"
            width="180"
          >
            <template #default="{ row }: { row: PolarisAccessPoint }">
              <Button
                text
                theme="primary"
                @click="handleEdit(row)"
              >
                {{ $t('编辑') }}
              </Button>
              <Button
                class="ml-[16px]"
                text
                theme="primary"
                @click="handleRotateToken(row)"
              >
                {{ $t('更换 Token') }}
              </Button>
              <Button
                class="ml-[16px]"
                text
                theme="primary"
                @click="handleDelete(row)"
              >
                {{ $t('删除') }}
              </Button>
            </template>
          </TableColumn>
        </Table>
      </Skeleton>
    </div>
    <template v-else-if="isSpaceMode">
      <ClusterView
        v-if="customAccessPoints.length || clusterTabLoading"
        v-model:filter="clusterFilter"
        :access-points="customAccessPoints"
        :clusters="spaceClusters"
        :get-access-point-name="getAccessPointName"
        :get-operator-state="getOperatorState"
        :loading="clusterTabLoading"
        @bind="handleBindCluster"
        @install="point => handleEdit(point, 2)"
      />
      <Exception
        v-else
        class="bkms-bg-card py-[40px]"
        scene="part"
        type="empty"
      >
        <div class="text-[14px] bkms-text-body">{{ $t('还没有北极星接入点') }}</div>
        <div class="mt-[8px] text-[12px] bkms-text-secondary">{{ $t('先新建接入点，再把集群绑定到它') }}</div>
        <Button
          class="mt-[16px]"
          text
          theme="primary"
          @click="handleCreate"
        >
          {{ $t('新建接入点') }}
        </Button>
      </Exception>
    </template>

    <AccessPointSideslider
      v-model:is-show="isShowEdit"
      :edit-data="editData"
      :existing-names="list.map(item => item.name)"
      :initial-step="editStep"
      @confirm="handleSaved"
      @operators-change="applyOperators"
    />
    <RotateTokenDialog
      v-model:is-show="isShowRotate"
      :access-point="rotateTarget"
      @confirm="handleSaved"
    />
    <BindClusterDialog
      v-model:is-show="isShowBind"
      :access-points="customAccessPoints"
      :cluster="bindTarget"
      @confirm="handleClusterBound"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, h, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Alert, Button, Exception, InfoBox, Message, Popover, SearchSelect, Tag } from 'bkui-vue';
  import { Plus, Share } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { PolarisAccessPointService } from '~/api/modules/polaris-access-point';
  import { formatPolarisSDKAddresses, getPolarisOperatorState } from '~/common/polaris-operator';
  import ColorIcon from '~/components/color-icon.vue';
  import CustomFilter from '~/components/custom-filter.vue';
  import FlexRow from '~/components/flex-row.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import Skeleton from '~/components/skeleton/skeleton.vue';
  import TabHeader from '~/components/tab-header.vue';
  import TableException from '~/components/table-exception.vue';
  import usePolarisAccessPoints, { invalidatePolarisAccessPoints } from '~/composables/use-polaris-access-points';
  import useSearchFilter from '~/composables/use-search-filter';
  import { useSearchPlaceholder } from '~/composables/use-search-placeholder';
  import { formatRelativeTimeWithTooltip } from '~/composables/use-time';
  import { useUrlQuerySync } from '~/composables/use-url-query-sync';
  import { useSpaceStore } from '~/stores/space';

  import AccessPointSideslider from './access-point-sideslider.vue';
  import BindClusterDialog from './bind-cluster-dialog.vue';
  import ClusterView from './cluster-view.vue';
  import OperatorState, { type OperatorStateInfo } from './operator-state.vue';
  import RotateTokenDialog from './rotate-token-dialog.vue';

  import type { ISearchItem, ISearchValue } from 'bkui-vue/lib/search-select/utils';
  import type { PolarisAccessPoint, PolarisClusterOperator, PolarisSpaceCluster } from '~/@types/polaris-access-point';

  const { t } = useI18n();
  /** 页头节点比本页更晚插入，等这一轮渲染完再投 */
  const canTeleportHeader = ref(false);
  const spaceStore = useSpaceStore();
  const {
    available: accessPointsAvailable,
    list,
    loading,
    platformDefault,
    platformEnvCount,
    customAccessPoints,
    isSpaceMode,
    refresh,
    getAccessPointName,
  } = usePolarisAccessPoints(() => spaceStore.currentSpace);
  onMounted(() => {
    nextTick(() => {
      canTeleportHeader.value = !!document.getElementById('space-page-header');
    });
    // 左侧导航切回时 composable 里的缓存会瞬间命中，loading 来不及渲染；
    // 这里强制重新请求，并用 enteringLoading 保证骨架屏至少展示到请求完成
    enteringLoading.value = !!isSpaceMode.value;
    if (isSpaceMode.value) reload();
  });
  const spaceClusters = ref<PolarisSpaceCluster[]>([]);
  /** 前置查询失败要提示重试，不能把空数据当成「未绑定」 */
  const clustersLoadFailed = ref(false);
  const operatorsLoadFailed = ref(false);
  const clustersLoading = ref(false);
  const operatorsLoading = ref(false);
  /** 进入页面时强制刷新，持续到首次 reload 完成，避免缓存命中时骨架屏一闪而过 */
  const enteringLoading = ref(!!isSpaceMode.value);
  const accessPointTabLoading = computed(() => loading.value || enteringLoading.value);
  /** 集群绑定 Tab 依赖接入点、集群、operator 三份数据，任一在查就显示骨架屏 */
  const clusterTabLoading = computed(
    () => loading.value || clustersLoading.value || operatorsLoading.value || enteringLoading.value,
  );
  const loadFailed = computed(
    () => !accessPointsAvailable.value || clustersLoadFailed.value || operatorsLoadFailed.value,
  );

  /**
   * 特性开关由接口异步下发，默认关闭。
   * 页面挂载时开关可能尚未就绪，就绪后必须补一次加载，
   * 否则集群绑定与组件状态会一直为空，被误判成「未绑定」。
   */
  watch(isSpaceMode, enabled => {
    if (!enabled) return;
    enteringLoading.value = true;
    reload();
  });

  const operators = ref<PolarisClusterOperator[]>([]);
  /** 安装面板回写或新的列表请求会让更早的那次查询作废，避免旧响应把已安装盖回未安装 */
  let operatorLoadSeq = 0;
  let operatorPollTimer: ReturnType<typeof setTimeout> | undefined;

  function applyOperators(next: PolarisClusterOperator[]) {
    operatorLoadSeq += 1;
    operators.value = next;
  }

  async function loadClusters() {
    // 未开启空间自建接入点时集群绑定、组件安装都不展示，相关接口也不可用
    if (!isSpaceMode.value) return;
    clustersLoading.value = true;
    try {
      spaceClusters.value = await PolarisAccessPointService.listSpaceClusters({
        workspaceID: spaceStore.currentSpace,
      });
      clustersLoadFailed.value = false;
    } catch {
      clustersLoadFailed.value = true;
    } finally {
      clustersLoading.value = false;
    }
  }

  async function loadOperators() {
    if (!isSpaceMode.value) return;
    const seq = ++operatorLoadSeq;
    operatorsLoading.value = true;
    try {
      const next = await PolarisAccessPointService.listClusterOperators({
        workspaceID: spaceStore.currentSpace,
      });
      if (seq !== operatorLoadSeq) return;
      operators.value = next;
      operatorsLoadFailed.value = false;
    } catch {
      if (seq === operatorLoadSeq) operatorsLoadFailed.value = true;
    } finally {
      if (seq === operatorLoadSeq) operatorsLoading.value = false;
    }
  }
  loadClusters();
  loadOperators();

  /** 集群上 operator 相对这个接入点的状态；与安装面板共用同一判定 */
  function getOperatorState(point: PolarisAccessPoint, clusterID?: string): OperatorStateInfo {
    const state = getPolarisOperatorState(
      operators.value.find(item => item.clusterID === clusterID),
      point.id,
    );
    return { pending: state !== 'ready', state };
  }

  function getPendingOperatorCount(point: PolarisAccessPoint) {
    return point.boundClusters.filter(cluster => getOperatorState(point, cluster.clusterID).pending).length;
  }

  const isShowEdit = ref(false);

  /** 侧栏打开时由安装面板轮询；关掉后列表接着查，否则会停在安装中 */
  function scheduleOperatorPoll() {
    clearTimeout(operatorPollTimer);
    if (isShowEdit.value) return;
    if (!operators.value.some(item => item.status === 'installing')) return;
    operatorPollTimer = setTimeout(async () => {
      await loadOperators();
      scheduleOperatorPoll();
    }, 2000);
  }

  watch([operators, isShowEdit], scheduleOperatorPoll);
  onBeforeUnmount(() => clearTimeout(operatorPollTimer));

  /** 编辑侧栏打开时停在哪一步 */
  const editStep = ref(1);
  const editData = ref<PolarisAccessPoint>();
  const isShowRotate = ref(false);
  const rotateTarget = ref<PolarisAccessPoint>();
  const retestingID = ref<string>();

  /** 服务端存的就是客户端地址，直接透传 */
  function getClientHosts(point: PolarisAccessPoint) {
    return [...new Set(point.clientHosts)];
  }

  const { createPlaceholder } = useSearchPlaceholder();
  const tableRef = ref();
  const searchValue = ref<ISearchValue[]>([]);
  /** 和应用程序列表同一套：表头筛选回写成搜索框里的条件标签 */
  const searchSelectData = computed<ISearchItem[]>(() => [
    { id: 'name', name: t('名称') },
    { id: 'pointId', name: 'ID' },
    { id: 'clientHost', name: t('客户端访问地址') },
    {
      id: 'lastCheckStatus',
      name: t('连通状态'),
      multiple: true,
      children: [
        { id: 'success', name: t('正常') },
        { id: 'failed', name: t('连接失败') },
      ],
    },
  ]);
  const { filterOptions, handleFilterChange } = useSearchFilter(searchSelectData, searchValue, [
    'lastCheckStatus',
  ] as const);
  const statusFilterOptions = computed(() => filterOptions.value.lastCheckStatus);
  const hasAccessPointFilter = computed(() => searchValue.value.length > 0);
  const filteredAccessPoints = computed(() =>
    customAccessPoints.value.filter(point => searchValue.value.every(condition => matchAccessPoint(point, condition))),
  );

  function conditionText(condition: ISearchValue) {
    return (condition.values || [])
      .map(item => String(item.id || item.name || ''))
      .join(' ')
      .toLowerCase();
  }

  function connectivityStatus(point: PolarisAccessPoint) {
    return point.lastCheckStatus === 'failed' ? 'failed' : 'success';
  }

  function handleCreate() {
    editData.value = undefined;
    editStep.value = 1;
    isShowEdit.value = true;
  }

  function handleDelete(row: PolarisAccessPoint) {
    if (row.boundClusters.length) {
      InfoBox({
        type: 'warning',
        width: 480,
        title: t('接入点仍绑定着集群，暂不能删除'),
        content: h('div', { class: 'text-[12px] leading-[20px] bkms-text-body' }, [
          h('div', { class: 'mb-[12px]' }, t('请先编辑接入点，在「绑定集群」里取消勾选以下集群：')),
          h(
            'div',
            { class: 'rounded-bkms-base border border-solid border-bkms-line-light overflow-y-auto max-h-[180px]' },
            row.boundClusters.map((cluster, index) =>
              h(
                'div',
                {
                  class: [
                    'flex min-h-[36px] items-center gap-[8px] px-[16px] py-[6px] rounded-bkms-base',
                    index % 2 ? 'bkms-bg-head' : 'bkms-bg-card',
                  ],
                },
                [
                  h('span', { class: 'min-w-0 truncate' }, cluster.clusterID),
                  cluster.clusterName
                    ? h('span', { class: 'min-w-0 truncate bkms-text-secondary' }, cluster.clusterName)
                    : null,
                ],
              ),
            ),
          ),
        ]),
        headerAlign: 'center',
        footerAlign: 'center',
        contentAlign: 'left',
        confirmText: t('去编辑'),
        cancelText: t('取消'),
        onConfirm: () => handleEdit(row),
      });
      return;
    }
    InfoBox({
      title: t('确认删除接入点「{0}」？', [row.name]),
      content: t('当前没有集群绑定该接入点，删除后不影响已部署的应用。'),
      headerAlign: 'center',
      footerAlign: 'center',
      contentAlign: 'center',
      confirmButtonTheme: 'danger',
      confirmText: t('删除'),
      cancelText: t('取消'),
      onConfirm: async () => {
        await PolarisAccessPointService.deleteAccessPoint({
          workspaceID: spaceStore.currentSpace,
          accessPointID: row.id,
        });
        Message({ theme: 'success', message: t('删除成功') });
        await reload();
      },
    });
  }

  function handleEdit(row: PolarisAccessPoint, step = 1) {
    editData.value = row;
    editStep.value = step;
    isShowEdit.value = true;
  }

  async function handleRetest(row: PolarisAccessPoint) {
    retestingID.value = row.id;
    try {
      const result = await PolarisAccessPointService.testAccessPoint({
        clientHosts: getClientHosts(row),
        consoleURL: row.consoleURL,
        workspaceID: spaceStore.currentSpace,
        accessPointID: row.id,
      });
      Object.assign(row, {
        lastCheckStatus: result.success ? 'success' : 'failed',
        lastCheckMessage: result.message || '',
        lastCheckedAt: new Date().toISOString(),
      });
      Message({
        theme: result.success ? 'success' : 'error',
        message: result.success ? t('连接正常') : `${t('连接失败')}：${result.message || ''}`,
      });
    } finally {
      retestingID.value = undefined;
    }
  }

  function handleRotateToken(row: PolarisAccessPoint) {
    rotateTarget.value = row;
    isShowRotate.value = true;
  }

  function handleSaved() {
    reload();
  }

  function matchAccessPoint(point: PolarisAccessPoint, condition: ISearchValue) {
    if (condition.id === 'lastCheckStatus') {
      const selected = (condition.values || []).map(item => item.id);
      return !selected.length || selected.includes(connectivityStatus(point));
    }
    const keyword = conditionText(condition);
    if (!keyword) return true;
    if (condition.id === 'name') return point.name.toLowerCase().includes(keyword);
    if (condition.id === 'pointId') return point.id.toLowerCase().includes(keyword);
    if (condition.id === 'clientHost') {
      const hosts = getClientHosts(point);
      return [...hosts, ...formatPolarisSDKAddresses(hosts)].some(text => text.toLowerCase().includes(keyword));
    }
    return true;
  }

  function relativeTime(date?: string) {
    return formatRelativeTimeWithTooltip(date, { alwaysRelative: true });
  }

  const tabList = computed(() =>
    isSpaceMode.value
      ? [
          { label: t('接入点'), name: 'accessPoint' },
          { label: t('集群绑定'), name: 'cluster' },
        ]
      : [],
  );

  const { fields } = useUrlQuerySync({
    activeTab: {
      queryKey: 'activeTab',
      data: { allowed: ['accessPoint', 'cluster'], default: 'accessPoint' },
    },
  });
  const activeTab = fields.activeTab;
  /** 切换 Tab 重新拉一遍数据，让骨架屏和最新状态都出现 */
  watch(activeTab, () => {
    reload();
  });
  const clusterFilter = ref<'all' | 'operatorPending' | 'unbound'>('all');
  const isShowBind = ref(false);
  const bindTarget = ref<PolarisSpaceCluster>();

  function handleBindCluster(cluster: PolarisSpaceCluster) {
    bindTarget.value = cluster;
    isShowBind.value = true;
  }

  /** 绑定或更换接入点后立刻改本地状态并拉新数据；不自动打开安装侧栏，用户自己点「安装组件」 */
  async function handleClusterBound(point: PolarisAccessPoint) {
    const clusterID = bindTarget.value?.clusterID;
    if (clusterID) {
      spaceClusters.value = spaceClusters.value.map(cluster =>
        cluster.clusterID === clusterID ? { ...cluster, accessPointID: point.id } : cluster,
      );
    }
    await reload();
  }

  async function reload() {
    invalidatePolarisAccessPoints(spaceStore.currentSpace);
    // 未开启空间自建接入点：只剩平台默认接入点，不做任何查询
    if (!isSpaceMode.value) {
      spaceClusters.value = [];
      clustersLoadFailed.value = false;
      operatorsLoadFailed.value = false;
      enteringLoading.value = false;
      return;
    }
    try {
      await Promise.all([loadClusters(), loadOperators(), refresh()]);
    } finally {
      enteringLoading.value = false;
    }
  }
</script>
