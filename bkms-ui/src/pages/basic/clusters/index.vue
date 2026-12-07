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
    :full-height="false"
    :loading="showSkeleton"
    theme="gray"
  >
    <template #loading>
      <section class="p-[16px] bkms-bg-card shadow-[0_2px_4px_0_var(--bkms-shadow-header)]">
        <div class="mb-[12px] flex items-center gap-[8px]">
          <Layout.shape
            height="16px"
            type="rect"
            width="40px"
          />
          <Layout.shape
            height="16px"
            type="rect"
            width="52px"
          />
        </div>
        <div class="grid grid-cols-3 gap-[12px]">
          <div
            v-for="card in 3"
            :key="card"
            class="relative min-w-0 border border-solid border-bkms-neutral-6 rounded-bkms-card"
          >
            <div class="flex w-full min-h-[60px] flex-col gap-[4px] px-[15px] py-[10px] text-left">
              <Layout.shape
                height="16px"
                type="rect"
                :width="card === 1 ? '32px' : '112px'"
              />
              <Layout.shape
                height="14px"
                type="rect"
                width="88px"
              />
            </div>
          </div>
        </div>
      </section>
      <section class="mt-[16px] p-[16px] bkms-bg-card shadow-[0_2px_4px_0_var(--bkms-shadow-header)]">
        <div class="mb-[16px] flex items-center justify-between gap-[8px]">
          <Layout.shape
            class="shrink-0"
            height="32px"
            type="rect"
            width="96px"
          />
          <div class="w-[560px] min-w-0">
            <Layout.shape
              height="32px"
              type="rect"
              width="100%"
            />
          </div>
        </div>
        <Layout.table />
      </section>
    </template>
    <Loading
      class="min-h-[200px]"
      :loading="loading && loaded"
    >
      <section
        v-if="tokens.length"
        class="p-[16px] bkms-bg-card shadow-[0_2px_4px_0_var(--bkms-shadow-header)]"
      >
        <div class="mb-[12px] flex items-center gap-[8px]">
          <span>Token</span>
          <span class="text-bkms-neutral-3">{{ t('共 {0} 个', [tokens.length]) }}</span>
        </div>
        <div
          ref="tokenGrid"
          class="grid gap-[12px]"
          :style="{ gridTemplateColumns: 'repeat(' + columnCount + ', minmax(0, 1fr))' }"
        >
          <template
            v-for="(token, index) in visibleCards"
            :key="token?.id ?? 'all'"
          >
            <div
              class="group relative min-w-0 border border-solid rounded-bkms-card"
              :class="
                tokens.length > 1 && selectedTokenID === token?.id
                  ? 'border-bkms-brand-4 bg-bkms-brand-7'
                  : 'border-bkms-neutral-6'
              "
            >
              <component
                :is="tokens.length > 1 ? 'button' : 'div'"
                :aria-pressed="tokens.length > 1 ? selectedTokenID === token?.id : undefined"
                class="flex w-full min-h-[60px] flex-col gap-[4px] px-[15px] py-[10px] text-left"
                :class="{ 'cursor-pointer': tokens.length > 1 }"
                :type="tokens.length > 1 ? 'button' : undefined"
                @click="selectTokenCard(token)"
              >
                <span class="flex min-h-[20px] items-center gap-[8px]">
                  <span :class="{ 'font-mono': token }">{{ token ? token.masked : t('全部') }}</span>
                  <Tag
                    v-if="token?.isDefault"
                    size="small"
                    theme="info"
                    >{{ t('默认') }}</Tag
                  >
                </span>
                <span class="text-bkms-neutral-3">
                  {{ token ? t('用于 {0} 个集群', [token.clusterCount]) : t('共 {0} 个集群', [clusters.length]) }}
                </span>
              </component>
              <div
                v-if="token"
                class="token-card-actions pointer-events-none absolute right-[15px] top-[9px] flex gap-[8px] opacity-0 group-hover:pointer-events-auto group-hover:opacity-100 group-focus-within:pointer-events-auto group-focus-within:opacity-100"
              >
                <Button
                  v-if="!token.isDefault"
                  text
                  theme="primary"
                  @click="setDefault(token)"
                  >{{ t('设为默认') }}</Button
                >
                <Button
                  text
                  theme="primary"
                  @click="openReplace(token)"
                  >{{ t('更换') }}</Button
                >
                <Button
                  text
                  theme="primary"
                  @click="confirmDeleteToken(token)"
                  >{{ t('删除') }}</Button
                >
              </div>
            </div>
            <Button
              v-if="index === columnCount - 1 && cards.length > columnCount"
              :aria-expanded="expanded"
              class="col-span-full justify-self-start -mt-[4px]"
              text
              theme="primary"
              @click="expanded = !expanded"
            >
              {{ expanded ? t('收起') : t('展开全部') }}
              <AngleDownLine :class="{ 'rotate-180': expanded }" />
            </Button>
          </template>
        </div>
      </section>
      <section
        v-if="loaded && !clusters.length"
        class="px-[16px] py-[48px] bkms-bg-card shadow-[0_2px_4px_0_var(--bkms-shadow-header)]"
        :class="{ 'mt-[16px]': tokens.length }"
      >
        <BkmsException
          :description="t('从容器项目中选择集群并配置 Token')"
          scene="part"
          :title="t('空间还没有接入集群')"
          type="empty"
        >
          <Button
            theme="primary"
            @click="openAttach"
            >{{ t('接入集群') }}</Button
          >
        </BkmsException>
      </section>
      <section
        v-else-if="loaded"
        class="p-[16px] bkms-bg-card shadow-[0_2px_4px_0_var(--bkms-shadow-header)]"
        :class="{ 'mt-[16px]': tokens.length }"
      >
        <div class="mb-[16px] flex items-center justify-between gap-[8px]">
          <Button
            class="shrink-0"
            theme="primary"
            @click="openAttach"
          >
            <Plus
              class="mr-[4px]"
              :height="24"
              :width="24"
            />
            {{ t('接入集群') }}
          </Button>
          <SearchSelect
            v-model="searchValue"
            class="relative z-[10] w-[560px] min-w-0"
            v-bind="searchSelectBind"
            :data="clusterSearchSelectData"
            :placeholder="
              createPlaceholder({
                type: 'searchSelect',
                labels: ['集群', '集群 ID', '在用环境', '接入人'],
                maxShowCount: 4,
              })
            "
            unique-select
            value-behavior="need-key"
          />
        </div>
        <Table
          border="default"
          :data="visibleClusters"
          :row-config="{ isHover: true }"
          :row-height="56"
          :sort-config="{ remote: false }"
        >
          <template #empty>
            <TableException
              :type="searchValue.length ? 'search' : 'empty'"
              @clear="clearClusterSearch"
            />
          </template>
          <TableColumn
            field="clusterName"
            :label="t('集群')"
            min-width="200"
          >
            <template #default="{ row }">
              <div>{{ row.clusterName }}</div>
              <div class="mt-[4px] text-bkms-neutral-3">{{ row.clusterID }}</div>
            </template>
          </TableColumn>
          <TableColumn
            field="token"
            label="Token"
            min-width="170"
          >
            <template #default="{ row }">
              <div class="font-mono">{{ row.token?.masked ?? '--' }}</div>
              <div
                v-if="row.token?.isDefault"
                class="mt-[4px] text-bkms-neutral-3"
              >
                {{ t('默认') }}
              </div>
            </template>
          </TableColumn>
          <TableColumn
            field="envs"
            :label="t('在用环境')"
            min-width="90"
          >
            <template #default="{ row }">
              <span
                v-bk-tooltips="{
                  content: getEnvTooltip(row),
                  disabled: !getEnvCount(row),
                  placement: 'top',
                }"
                :class="getEnvCount(row) ? 'cursor-default border-b border-dashed border-b-bkms-neutral-3' : undefined"
              >
                {{ getEnvLabel(row) }}
              </span>
            </template>
          </TableColumn>
          <TableColumn
            field="creator"
            :label="t('接入人')"
            min-width="90"
          >
            <template #default="{ row }"><UserDisplay :value="row.creator" /></template>
          </TableColumn>
          <TableColumn
            field="createdAt"
            :label="t('接入时间')"
            min-width="132"
            :sort-by="getCreatedAt"
            sortable
          >
            <template #default="{ row }">
              <span v-bk-tooltips="getRelativeTime(row.createdAt).tooltip">{{
                getRelativeTime(row.createdAt).text
              }}</span>
            </template>
          </TableColumn>
          <TableColumn
            field="operations"
            fixed="right"
            :label="t('操作')"
            width="150"
          >
            <template #default="{ row }">
              <div class="cluster-row-actions flex gap-[12px]">
                <Button
                  text
                  theme="primary"
                  @click="openSwitch(row)"
                  >{{ t('更换 Token') }}</Button
                >
                <Button
                  text
                  theme="primary"
                  @click="confirmRemoveCluster(row)"
                  >{{ t('移除') }}</Button
                >
              </div>
            </template>
          </TableColumn>
        </Table>
      </section>

      <ClusterTokenDialog
        v-model:is-show="showClusterDialog"
        :candidates="candidates"
        :candidates-loading="candidatesLoading"
        :cluster="selectedCluster"
        :loading="saving"
        :mode="selectedCluster ? 'switch' : 'attach'"
        :project-code="bcsProject?.bkBCSProjectCode"
        :project-id="bcsProject?.bkBCSProjectID"
        :project-name="bcsProject?.bkBCSProjectCode"
        :tokens="tokens"
        @attach="attachClusters"
        @switch="switchClusterToken"
      />
      <ReplaceTokenDialog
        v-model:is-show="showReplaceDialog"
        :loading="saving"
        :token="selectedToken"
        @submit="replaceToken"
      />
    </Loading>
  </Skeleton>
</template>

<script setup lang="ts">
  import { computed, h, onMounted, ref, shallowRef } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { useElementSize } from '@vueuse/core';
  import { Button, InfoBox, Loading, Message, SearchSelect, Tag } from 'bkui-vue';
  import { AngleDownLine, Plus } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { ClusterTokensService } from '~/api/modules/v1/cluster-tokens';
  import { WorkspaceClustersService } from '~/api/modules/v1/workspace-clusters';
  import Layout from '~/components/skeleton/skeleton-layout';
  import { type ISearchValue, type ISelectKey, useTableSearchSelect } from '~/composables/use-search';
  import { useSearchPlaceholder } from '~/composables/use-search-placeholder';
  import { formatRelativeTimeWithTooltip } from '~/composables/use-time';
  import useUserSearch from '~/composables/use-user-search';
  import { useSpaceStore } from '~/stores/space';

  import ClusterTokenDialog from './components/cluster-token-dialog.vue';
  import ReplaceTokenDialog from './components/replace-token-dialog.vue';

  import type { ClusterTokenOutput, TokenInput } from '~/@types/v1/cluster-tokens';
  import type {
    ClusterCandidateOutput,
    TokenRefInput,
    WorkspaceClusterCreateInput,
    WorkspaceClusterOutput,
  } from '~/@types/v1/workspace-clusters';

  const { t } = useI18n();
  const { createPlaceholder } = useSearchPlaceholder();
  const spaceStore = useSpaceStore();
  // 多租户环境下接入人支持远程人员搜索（配置装饰与 hooks 由 composable 统一提供）
  const { decorateSearchData, searchSelectBind } = useUserSearch('creator');
  const workspaceID = spaceStore.currentSpace;
  const bcsProject = computed(() => spaceStore.workspaceDetail?.bkSystems);
  const tokens = ref<ClusterTokenOutput[]>([]);
  const clusters = ref<WorkspaceClusterOutput[]>([]);
  const candidates = ref<ClusterCandidateOutput[]>([]);
  const loading = ref(true);
  const loaded = ref(false);
  const showSkeleton = computed(() => loading.value && !loaded.value);
  const candidatesLoading = ref(false);
  // 区分先后打开的弹窗，避免上一次保存关掉或转住后一次。
  const dialogRevision = ref(0);
  const savingRevision = ref<number>();
  const saving = computed(() => savingRevision.value === dialogRevision.value);
  const selectedTokenID = ref<string>();
  const selectedToken = ref<ClusterTokenOutput>();
  const selectedCluster = ref<WorkspaceClusterOutput>();
  const showClusterDialog = ref(false);
  const showReplaceDialog = ref(false);
  const expanded = ref(false);
  const tokenGrid = ref<HTMLElement>();
  const { width } = useElementSize(tokenGrid);
  // 连续刷新时只采纳最后一次列表结果。
  let listRequest = 0;

  const cards = computed(() => (tokens.value.length > 1 ? [null, ...tokens.value] : tokens.value));
  // 一条 Token 占满整行，不按卡片宽度拆列。
  const columnCount = computed(() =>
    tokens.value.length === 1 ? 1 : Math.max(1, Math.floor((width.value + 12) / (280 + 12))),
  );
  const visibleCards = computed(() => (expanded.value ? cards.value : cards.value.slice(0, columnCount.value)));
  const clusterSearchData = shallowRef<ISelectKey<WorkspaceClusterOutput>[]>([
    {
      name: t('集群'),
      id: 'clusterName',
      placeholder: t('集群'),
      field: 'clusterName',
      fuzzy: true,
    },
    {
      name: t('集群 ID'),
      id: 'clusterID',
      placeholder: t('集群 ID'),
      field: 'clusterID',
      fuzzy: true,
    },
    {
      name: t('在用环境'),
      id: 'envs',
      placeholder: t('在用环境'),
      field: 'envs',
      fuzzy: true,
      handleFilter: (row, values) => {
        const count = getEnvCount(row);
        const display = getEnvLabel(row).toLowerCase();
        const envTexts = (row.envs ?? []).map(env => (env.displayName || env.name || '').toLowerCase());
        const queries = searchQueries(values);
        if (!queries.length) return true;
        return queries.some(query =>
          /^\d+$/.test(query)
            ? String(count) === query
            : display.includes(query) || envTexts.some(text => text.includes(query)),
        );
      },
    },
    {
      name: t('接入人'),
      id: 'creator',
      placeholder: t('接入人'),
      field: 'creator',
      fuzzy: true,
    },
  ]);
  // 接入人项的远程/本地行为由 decorateSearchData 按多租户标记；过滤仍用上面的字段配置
  const clusterSearchSelectData = computed(() => decorateSearchData(clusterSearchData.value));
  const clustersByToken = computed(() =>
    clusters.value.filter(row => !selectedTokenID.value || row.token?.id === selectedTokenID.value),
  );
  const { searchValue, tableDataMatchSearch: visibleClusters } = useTableSearchSelect(
    clustersByToken,
    clusterSearchData,
  );

  function attachClusters(data: WorkspaceClusterCreateInput) {
    return saveDialog(
      () => WorkspaceClustersService.registerClusters({ workspaceID, ...data }),
      () => {
        showClusterDialog.value = false;
      },
    );
  }

  function clearClusterSearch() {
    searchValue.value = [];
  }

  function confirmDeleteToken(token: ClusterTokenOutput) {
    InfoBox({
      title: t('确定删除该 Token？'),
      content: t('删除后列表中不再保留这条 Token，接入集群时需重新填写或选用其他 Token。'),
      confirmButtonTheme: 'danger',
      confirmText: t('删除'),
      cancelText: t('取消'),
      beforeClose: (action: string) =>
        action !== 'confirm' ||
        mutate(() => ClusterTokensService.deleteClusterToken({ workspaceID, tokenID: token.id! })),
    });
  }

  function confirmRemoveCluster(cluster: WorkspaceClusterOutput) {
    InfoBox({
      title: t('确定移除集群？'),
      content: h('div', [
        h('div', t('集群：{0}', [cluster.clusterName])),
        h('div', t('移除后，新建环境时不能再选择这个集群。')),
      ]),
      confirmButtonTheme: 'danger',
      confirmText: t('移除'),
      cancelText: t('取消'),
      beforeClose: (action: string) =>
        action !== 'confirm' ||
        mutate(() => WorkspaceClustersService.removeWorkspaceCluster({ workspaceID, clusterID: cluster.clusterID! })),
    });
  }

  function getCreatedAt({ row }: { row: WorkspaceClusterOutput }) {
    return Date.parse(row.createdAt!);
  }

  function getEnvCount(row: WorkspaceClusterOutput) {
    return row.envs?.length ?? 0;
  }

  function getEnvLabel(row: WorkspaceClusterOutput) {
    const count = getEnvCount(row);
    return count ? t('{0} 个', [count]) : '--';
  }

  function getEnvTooltip(row: WorkspaceClusterOutput) {
    return (row.envs ?? [])
      .map(env => env.displayName || env.name || '')
      .filter(Boolean)
      .join('、');
  }

  function getRelativeTime(createdAt: string) {
    return formatRelativeTimeWithTooltip(createdAt, { alwaysRelative: true });
  }

  async function loadData() {
    const request = ++listRequest;
    loading.value = true;
    try {
      const [tokenList, clusterList] = await Promise.all([
        ClusterTokensService.listClusterTokens({ workspaceID }),
        WorkspaceClustersService.listWorkspaceClusters({ workspaceID }),
      ]);
      if (request !== listRequest) return;
      tokens.value = tokenList;
      clusters.value = clusterList;
      loaded.value = true;
      // 一条 Token 不筛选表格；选中项已不在列表中时回到全量。
      if (tokenList.length <= 1 || !tokenList.some(token => token.id === selectedTokenID.value)) {
        selectedTokenID.value = undefined;
      }
    } catch {
      // api/fetch 已统一处理请求错误。
    } finally {
      if (request === listRequest) loading.value = false;
    }
  }

  async function mutate(request: () => Promise<unknown>, onSaved?: () => void) {
    try {
      await request();
    } catch {
      // api/fetch 已统一处理请求错误。
      return false;
    }
    onSaved?.();
    void loadData();
    return true;
  }

  async function openAttach() {
    dialogRevision.value += 1;
    selectedCluster.value = undefined;
    showClusterDialog.value = true;
    // 候选集群还在加载时不重复请求。
    if (candidatesLoading.value) return;
    candidates.value = [];
    candidatesLoading.value = true;
    try {
      candidates.value = await WorkspaceClustersService.listClusterCandidates({ workspaceID });
    } catch {
      // api/fetch 已统一处理请求错误。
    } finally {
      candidatesLoading.value = false;
    }
  }

  function openReplace(token: ClusterTokenOutput) {
    dialogRevision.value += 1;
    selectedToken.value = token;
    showReplaceDialog.value = true;
  }

  function openSwitch(cluster: WorkspaceClusterOutput) {
    dialogRevision.value += 1;
    selectedCluster.value = cluster;
    showClusterDialog.value = true;
  }

  function replaceToken(data: TokenInput) {
    const tokenID = selectedToken.value!.id!;
    return saveDialog(
      () => ClusterTokensService.replaceClusterToken({ workspaceID, tokenID, ...data }),
      () => {
        showReplaceDialog.value = false;
      },
    );
  }

  async function saveDialog(request: () => Promise<unknown>, close: () => void) {
    if (saving.value) return;
    const revision = dialogRevision.value;
    savingRevision.value = revision;
    try {
      await mutate(request, () => {
        if (dialogRevision.value === revision) close();
      });
    } finally {
      if (savingRevision.value === revision) savingRevision.value = undefined;
    }
  }

  function searchQueries(values: ISearchValue['values']) {
    return values
      .flatMap(item => [item.id, item.name])
      .map(value => value?.trim().toLowerCase())
      .filter((value): value is string => Boolean(value));
  }

  function selectTokenCard(token: ClusterTokenOutput | null) {
    // 只有一条时卡片不可筛选。
    if (tokens.value.length > 1) selectedTokenID.value = token?.id;
  }

  function setDefault(token: ClusterTokenOutput) {
    return mutate(
      () => ClusterTokensService.setDefaultClusterToken({ workspaceID, tokenID: token.id! }),
      () => Message({ theme: 'success', message: t('已设为默认 Token') }),
    );
  }

  function switchClusterToken(data: TokenRefInput) {
    const clusterID = selectedCluster.value!.clusterID!;
    return saveDialog(
      () => WorkspaceClustersService.switchClusterToken({ workspaceID, clusterID, ...data }),
      () => {
        showClusterDialog.value = false;
      },
    );
  }

  onMounted(loadData);
</script>

<style scoped>
  /* bk-button-text 默认 line-height:1，中文下沿会被裁掉 */
  .token-card-actions :deep(.bk-button-text),
  .cluster-row-actions :deep(.bk-button-text) {
    line-height: 20px;
  }
</style>
