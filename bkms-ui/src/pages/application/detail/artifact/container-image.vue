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
  <div class="w-full">
    <Skeleton
      :full-height="false"
      :loading="isLoading"
      theme="gray"
    >
      <template #loading>
        <FlexRow class="flex">
          <template #left>
            <Layout.shape
              :height="32"
              :width="120"
            />
          </template>
          <template #right>
            <Layout.shape
              :height="32"
              :width="400"
            />
          </template>
        </FlexRow>
        <Layout.shape
          class="mt-[12px]"
          :height="32"
          width="100%"
        />
        <Layout.table class="mt-[16px]" />
      </template>
      <FlexRow lclass="flex">
        <template #left>
          <Button
            v-bk-tooltips="$t('将远程镜像源中的镜像同步至服务治理平台')"
            class="mr-[8px]"
            :loading="isRefreshing"
            theme="primary"
            @click="handleRefreshImages"
          >
            <i class="bkms-icon bkms-icon-sync-data text-[14px] mr-[8px]"></i>
            {{ $t('一键同步') }}
          </Button>
        </template>
        <template #right>
          <div class="flex">
            <SearchSelect
              v-model="searchValue"
              class="w-[400px] bkms-bg-card relative z-[100]"
              :data="artifactSearchData"
              :placeholder="
                createPlaceholder({
                  type: 'searchSelect',
                  labels: [' Tag'],
                })
              "
              unique-select
              value-behavior="need-key"
            />
          </div>
        </template>
      </FlexRow>
      <Alert
        v-if="hasSnapshotLastError"
        class="my-[12px]"
        theme="warning"
      >
        {{ t('部分制品的镜像信息同步失败，大小、更新时间、摘要可能显示不完整。') }}
        <Button
          class="ml-[6px]"
          text
          theme="primary"
          @click="handleRefreshImages"
        >
          {{ $t('重新同步') }}
        </Button>
      </Alert>
      <Table
        ref="tableRef"
        v-bkloading="{ loading: isLoading, zIndex: 8 }"
        auto-resize
        class="mt-[16px] w-full artifact-table"
        :data="artifactList"
        :expand-config="expandConfig"
        :pagination="count > 0 ? pagination : undefined"
        :row-config="{
          isHover: true,
          isCurrent: true,
        }"
        :settings="settings"
        :show-settings="true"
        :sort-config="sortConfig"
        sync-resize
        :tooltip-config="tooltipConfig"
        @page-limit-change="pageSizeChange"
        @page-value-change="pageChange"
        @setting-change="handleSettingChange"
      >
        <template #empty>
          <TableException
            :type="curExceptionType"
            @clear="handleClearFilters"
            @refresh="fetchArtifactList"
          />
        </template>
        <!-- 展开行 -->
        <TableColumn
          fixed="left"
          type="expand"
          width="30"
        >
          <template #content="{ row }">
            <ExpandContent
              :env-name-display-map="envNameDisplayMap"
              :row="row"
            />
          </template>
        </TableColumn>
        <TableColumn
          field="tag"
          fixed="left"
          :label="t('镜像 Tag')"
          show-overflow="tooltip"
          :width="200"
        >
          <template #default="{ row }">
            <div class="flex min-w-0 items-center">
              <span class="artifact-tag-text truncate">
                {{ row.tag || '--' }}
              </span>
              <Tag
                v-if="row.isPromoted"
                v-bk-tooltips="{
                  content: getPromotedTooltipContent(row),
                  extCls: 'promoted-tag-tooltip',
                }"
                class="ml-[8px] shrink-0"
                theme="success"
                @mouseenter.stop="handlePromotedTagMouseEnter"
              >
                <div class="flex items-center gap-[4px] relative">
                  <Done
                    class="absolute left-[-7px]"
                    :height="26"
                    :width="26"
                  ></Done>
                  <span class="ml-[18px]">{{ $t('已晋级') }}</span>
                </div>
              </Tag>
            </div>
          </template>
        </TableColumn>
        <!-- 源材料：与构建管理一致，分支 / Tag 为纯文本，Commit 为链接 -->
        <TableColumn
          field="sourceMaterial"
          :label="t('源材料')"
          show-overflow="tooltip"
          :width="200"
        >
          <template #default="{ row }: { row: AppImageOutputObj }">
            <div
              v-if="row.sourceMaterial"
              class="flex min-w-0 max-w-full items-center"
            >
              <!-- 与蓝盾一致：分支 / Tag / CommitID 都用分支图标标修订，短哈希另用 commit 图标 -->
              <span class="bkms-icon bkms-icon-branchs mr-[5px] shrink-0"></span>
              <span class="truncate">{{ row.sourceMaterial.revision }}</span>
              <template v-if="row.sourceMaterial.commitID">
                <span class="bkms-icon bkms-icon-commit mx-[5px] shrink-0 text-[18px]"></span>
                <Button
                  class="shrink-0"
                  :disabled="!row.sourceMaterial.commitURL"
                  text
                  theme="primary"
                  @click.stop="handleToCommit(row.sourceMaterial.commitURL || '')"
                >
                  {{ row.sourceMaterial.commitID.slice(0, 8) }}
                </Button>
              </template>
            </div>
            <span v-else>--</span>
          </template>
        </TableColumn>
        <TableColumn
          field="size"
          :label="t('大小')"
          show-overflow="tooltip"
          :width="120"
        >
          <template #default="{ row }">
            {{ formatSize(row.size) }}
          </template>
        </TableColumn>
        <TableColumn
          field="builtAt"
          :label="t('构建时间')"
          show-overflow="tooltip"
          :width="180"
        >
          <template #default="{ row }">
            {{ row.builtAt ? formatDateString(row.builtAt) : '--' }}
          </template>
        </TableColumn>
        <!-- 摘要 -->
        <TableColumn
          field="digest"
          :label="t('摘要')"
          :min-width="100"
        >
          <template #default="{ row }">
            <HoverCopy
              :copy-value="row.digest"
              :text="formatDigest(row.digest)"
              :tooltip="row.digest"
            />
          </template>
        </TableColumn>
        <TableColumn
          field="deployedEnvs"
          :label="t('已部署环境')"
          :min-width="200"
        >
          <template #default="{ row }">
            <MoreTag
              v-if="row.deployedEnvs?.length"
              :data="groupDeployedEnvs(row.deployedEnvs, getEnvDisplayName)"
            >
              <template #default="{ item }: { item: DeployedEnvTag }">
                <Tag
                  v-bk-tooltips="{ content: item.displayNames.join('、') }"
                  :class="item.tagClass"
                >
                  {{ item.label }}（{{ item.count }}）
                </Tag>
              </template>
            </MoreTag>
            <span v-else>--</span>
          </template>
        </TableColumn>
        <!-- 操作列 -->
        <TableColumn
          fixed="right"
          :label="t('操作')"
          :width="200"
        >
          <template #default="{ row }">
            <div class="flex items-center gap-[16px]">
              <Button
                :disabled="row.isPromoted"
                text
                theme="primary"
                @click.stop="handlePromote(row)"
              >
                {{ t('晋级') }}
              </Button>
              <Button
                text
                theme="primary"
                @click.stop="handleDelete(row)"
              >
                {{ t('删除') }}
              </Button>
            </div>
          </template>
        </TableColumn>
      </Table>
    </Skeleton>

    <!-- 晋级确认弹窗 -->
    <Dialog
      v-model:is-show="isPromoteDialogShow"
      footer-align="center"
      header-align="center"
      :title="t('确认晋级')"
      :width="480"
    >
      <Alert
        v-if="showPromoteRiskAlert"
        class="mb-[24px]"
        theme="warning"
      >
        {{ t('该镜像尚未部署到任何测试环境，请确认是否仍要晋级') }}
      </Alert>
      <div class="rounded-bkms-base bkms-bg-page px-[16px] py-[12px]">
        <FieldItem
          :container-height="32"
          :field-value="t('镜像 Tag')"
          :field-width="90"
          :value="promoteRow?.tag || '--'"
          value-color="var(--bkms-neutral-1)"
        />
        <FieldItem
          class="!h-auto !items-start"
          :container-height="32"
          :field-value="t('已部署环境')"
          :field-width="90"
          value-color="var(--bkms-neutral-1)"
        >
          <template #value>
            <div class="flex flex-wrap gap-[4px]">
              <Tag
                v-for="env in promoteRow?.deployedEnvs || []"
                :key="env.envName"
                :class="envTypeTagClassMap[env.envType || '']"
              >
                {{ resolveDeployedEnvDisplayName(env, getEnvDisplayName) }}
              </Tag>
              <span v-if="!promoteRow?.deployedEnvs?.length">--</span>
            </div>
          </template>
        </FieldItem>
      </div>
      <div class="mt-[12px] text-[12px] bkms-text-secondary">
        {{ t('制品仅在手动晋级后，才允许被部署到生产类型环境中：') }}
      </div>
      <div class="mt-[8px] flex flex-wrap gap-[4px]">
        <Tag
          v-for="envName in productionEnvNames"
          :key="envName"
          :class="envTypeTagClassMap[envNameTypeMap[envName] || '']"
        >
          {{ getEnvDisplayName(envName) }}
        </Tag>
        <span
          v-if="!productionEnvNames.length"
          class="text-[12px] bkms-text-secondary"
          >--</span
        >
      </div>
      <template #footer>
        <Button
          :loading="isPromoting"
          theme="primary"
          @click="confirmPromote"
        >
          {{ t('确定') }}
        </Button>
        <Button
          class="ml-[8px]"
          :disabled="isPromoting"
          @click="isPromoteDialogShow = false"
        >
          {{ t('取消') }}
        </Button>
      </template>
    </Dialog>

    <!-- 删除镜像 Tag 确认弹窗 -->
    <DeleteImageTagDialog
      v-model:is-show="isDeleteDialogShow"
      :get-env-display-name="getEnvDisplayName"
      :image-usages="imageUsages"
      :is-loading-usages="isLoadingUsages"
      :row="deleteRow"
      @closed="handleDeleteDialogClose"
      @perm-error="handlePermErrorShow"
      @success="fetchArtifactList"
    />

    <!-- 无删除权限提示弹窗 -->
    <PermErrorDialog v-model:is-show="isPermErrorShow" />
  </div>
</template>

<script lang="ts" setup>
  import { computed, defineAsyncComponent, h, nextTick, onBeforeUnmount, ref, shallowRef, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Alert, Button, Dialog, Message, SearchSelect, Tag } from 'bkui-vue';
  import { Done } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { AppImageOutputObj } from '~/@types/v1/images';
  import { EnvService, ImagesService } from '~/api/modules/v1';
  import { formatSize, hasErrorCode, showApiErrorMessage } from '~/common/util';
  import { sourceMaterialText } from '~/components/code-revision/revision';
  import FieldItem from '~/components/field-item.vue';
  import MoreTag from '~/components/more-tag.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import useAppEnvNameMapping from '~/composables/use-app-env-name-mapping';
  import { groupDeployedEnvs, resolveDeployedEnvDisplayName } from '~/composables/use-deployed-envs';
  import { envTypeTagClassMap } from '~/composables/use-env-manager';
  import usePageConf from '~/composables/use-page';
  import { useSearchPlaceholder } from '~/composables/use-search-placeholder';
  import useTableEmpty from '~/composables/use-table-empty';
  import { useTableSettings } from '~/composables/use-table-settings';
  import useTime from '~/composables/use-time';
  import { useAppDetail } from '~/stores/app-detail';
  import { useUserNameStore } from '~/stores/user-name';

  import DeleteImageTagDialog from './components/delete-image-tag-dialog.vue';
  import PermErrorDialog from './components/perm-error-dialog.vue';

  import type { ISearchValue } from 'bkui-vue/lib/search-select/utils';
  import type { ImageTagUsagesOutputObj } from '~/@types/v1/images';
  import type { DeployedEnvTag } from '~/composables/use-deployed-envs';

  import 'tippy.js/dist/tippy.css';
  import 'tippy.js/themes/light.css';

  const ARTIFACT_POLLING_INTERVAL = 60 * 1000;

  const tableRef = ref<null | { getVxeTableInstance?: () => { closeTooltip?: () => void } }>(null);

  const ExpandContent = defineAsyncComponent(() => import('./components/artifact-expand.vue'));

  const { t } = useI18n();
  const { createPlaceholder } = useSearchPlaceholder();
  const { formatDateString, formatRelativeTime } = useTime();

  const appDetailStore = useAppDetail();
  const userNameStore = useUserNameStore();

  const { envNameDisplayMap, fetchEnvNameDisplayMap, getEnvDisplayName } = useAppEnvNameMapping();
  /** 环境 name → type 映射 */
  const envNameTypeMap = ref<Record<string, string>>({});

  const artifactList = ref<AppImageOutputObj[]>([]);
  const count = ref(0);
  const { pagination, pageChange, pageSizeChange } = usePageConf(
    artifactList,
    {
      current: 1,
      limit: 10,
      remote: true,
      onPageChange: () => fetchArtifactList(),
      onPageSizeChange: () => fetchArtifactList(),
    },
    count,
  );
  const sortConfig = ref({
    multiple: false,
    trigger: 'cell',
  });

  // 列设置：镜像 Tag 是行标识，不可隐藏
  const { settings, handleSettingChange } = useTableSettings('artifact-image-table', {
    defaultChecked: ['tag', 'sourceMaterial', 'size', 'builtAt', 'digest', 'deployedEnvs'],
    disabled: ['tag'],
  });

  const tooltipConfig = {
    contentMethod: ({
      cell,
      column,
      row,
    }: {
      cell: HTMLElement;
      column: { field?: string };
      row: AppImageOutputObj;
    }) => {
      if (column.field === 'tag') {
        // 截断发生在内部 .artifact-tag-text 上，单元格自身不溢出，需按内部文本溢出判断
        const textElement = cell.querySelector<HTMLElement>('.artifact-tag-text');
        if (textElement && textElement.scrollWidth > textElement.clientWidth) {
          return row.tag || '';
        }
        // 未溢出：已晋级行"已晋级"标识自带 tooltip，抑制默认 tooltip 避免冲突
        return row.isPromoted ? '' : undefined;
      }
      // 源材料内容溢出时展示完整修订 + commit 短哈希，与构建管理一致
      if (column.field === 'sourceMaterial') {
        const overflowElement = cell.children[0] as HTMLElement | undefined;
        if (row.sourceMaterial && overflowElement && overflowElement.scrollWidth > overflowElement.clientWidth) {
          return sourceMaterialText(row.sourceMaterial);
        }
      }
      return undefined;
    },
  };

  /** table 折叠配置项 */
  const expandConfig = {
    showIcon: true,
    trigger: 'row',
    iconOpen: 'bkms-icon bkms-icon-down-shape !text-bkms-navy-5 hover:!bkms-text-body p-[2px]',
    iconClose: 'bkms-icon bkms-icon-right-shape !text-bkms-navy-5 hover:!bkms-text-body p-[2px]',
  };

  const artifactSearchData = shallowRef([
    {
      name: 'Tag',
      id: 'tag',
      multiple: false,
    },
  ]);
  const searchValue = ref<ISearchValue[]>([]);
  const { setTypeToError, clearErrorType, curExceptionType } = useTableEmpty({
    filters: searchValue,
  });

  const searchKeyword = computed(() => {
    if (!searchValue.value || searchValue.value.length === 0) return '';
    const searchItem = searchValue.value[0];
    return searchItem?.values?.[0]?.id || '';
  });

  const isLoading = ref(false);
  const isRefreshing = ref(false);
  const snapshotLastError = ref('');
  const snapshotRefreshStatus = ref('idle');
  const hasSnapshotLastError = computed(() => Boolean(snapshotLastError.value));
  const shouldPollArtifactList = computed(() => snapshotRefreshStatus.value !== 'idle');

  let pollingTimer: null | ReturnType<typeof setTimeout> = null;

  /** 获取制品列表 */
  async function fetchArtifactList(showMessage = false) {
    if (!appDetailStore.appID) return;
    isLoading.value = true;
    try {
      const res = await ImagesService.listAppImages({
        appID: appDetailStore.appID,
        keyword: searchKeyword.value,
        page: pagination.value.current,
        pageSize: pagination.value.limit,
      });

      artifactList.value =
        res?.results?.map(item => ({
          ...item,
          repo: item.repository,
          artifact: `${item.repository}:${item.tag}`,
        })) || [];
      void userNameStore.resolveUserNames(artifactList.value.map(item => item.promotedBy));
      count.value = Number(res?.count) || 0;
      productionEnvNames.value = res.productionEnvNames || [];
      snapshotLastError.value = res.snapshotStatus?.lastError || '';
      snapshotRefreshStatus.value = res.snapshotStatus?.refreshStatus || 'idle';
      clearErrorType();

      if (shouldPollArtifactList.value) {
        startPolling();
      } else {
        stopPolling();
        if (showMessage) {
          Message({ message: t('镜像同步成功'), theme: 'success' });
        }
      }
    } catch {
      setTypeToError();
      artifactList.value = [];
      count.value = 0;
      snapshotRefreshStatus.value = 'idle';
      stopPolling();
    } finally {
      isLoading.value = false;
    }
  }

  /** 获取本应用可用环境列表（含特性环境）的环境类型映射，仅页面初始化时调用一次 */
  async function fetchEnvTypeMap() {
    if (!appDetailStore.appID) return;
    const envList = await EnvService.listAppEnvs({ appID: appDetailStore.appID }).catch(() => []);
    const typeMap: Record<string, string> = {};
    envList.forEach(env => {
      if (env.name && env.type) typeMap[env.name] = env.type;
    });
    envNameTypeMap.value = typeMap;
  }

  /** 格式化摘要，截取冒号后前8位 */
  function formatDigest(digest?: string) {
    if (!digest) return '';
    return digest.includes(':') ? digest.split(':')[1].slice(0, 8) : digest.slice(0, 8);
  }

  function getEnvTooltipContent(envNames: string[]) {
    return envNames.map(getEnvDisplayName).join('、');
  }

  /** tooltip 由指令脱离组件树渲染，不能挂载依赖注入的组件，姓名在这里解析成文本 */
  function getPromotedByText(promotedBy?: string) {
    const id = promotedBy?.trim();
    if (!id) return '--';
    return userNameStore.getDisplayName(id) || id;
  }

  function getPromotedTooltipContent(row: AppImageOutputObj) {
    const productionEnvText = productionEnvNames.value.length ? getEnvTooltipContent(productionEnvNames.value) : '--';
    const promotedAtText = row.promotedAt ? formatRelativeTime(row.promotedAt) : '--';

    return h('div', [
      h('div', `${t('可部署到生产类型环境')}：${productionEnvText}`),
      h(
        'div',
        {
          style: {
            color: 'var(--bkms-neutral-3)',
          },
        },
        t('由 {0} 于 {1} 晋级', [getPromotedByText(row.promotedBy), promotedAtText]),
      ),
    ]);
  }

  function handleClearFilters() {
    searchValue.value = [];
    fetchArtifactList();
  }

  /**
   * hover「已晋级」Tag 时：阻断 mouseenter 冒泡避免触发表格 tooltip，
   * 并关闭可能已打开的表格 tooltip（如先 hover 溢出文本再移入 Tag）
   */
  function handlePromotedTagMouseEnter() {
    tableRef.value?.getVxeTableInstance?.()?.closeTooltip?.();
  }

  /** 跳转代码仓库 commit 页 */
  function handleToCommit(url: string) {
    if (url) window.open(url, '_blank');
  }

  function startPolling() {
    stopPolling();
    pollingTimer = setTimeout(() => {
      void fetchArtifactList();
    }, ARTIFACT_POLLING_INTERVAL);
  }

  function stopPolling() {
    if (pollingTimer) {
      clearTimeout(pollingTimer);
      pollingTimer = null;
    }
  }

  /** 晋级弹窗 */
  const isPromoteDialogShow = ref(false);
  const isPromoting = ref(false);
  const promoteRow = ref<AppImageOutputObj | null>(null);
  const productionEnvNames = ref<string[]>([]);
  const showPromoteRiskAlert = computed(() => {
    const deployedEnvs = promoteRow.value?.deployedEnvs || [];
    return !deployedEnvs.some(env => env.envType === 'test');
  });

  /** 确认晋级 */
  async function confirmPromote() {
    if (!promoteRow.value) return;
    isPromoting.value = true;
    try {
      await ImagesService.promoteAppImage({
        appID: appDetailStore.appID,
        tag: promoteRow.value?.tag ?? '',
      });
      isPromoteDialogShow.value = false;
      await fetchArtifactList();
    } finally {
      isPromoting.value = false;
    }
  }

  /** 打开晋级确认弹窗 */
  function handlePromote(row: AppImageOutputObj) {
    promoteRow.value = row;
    isPromoteDialogShow.value = true;
  }

  /** 删除弹窗 */
  const isDeleteDialogShow = ref(false);
  const isLoadingUsages = ref(false);
  const deleteRow = ref<AppImageOutputObj | null>(null);
  const imageUsages = ref<ImageTagUsagesOutputObj | null>(null);
  /** 权限错误弹窗 */
  const isPermErrorShow = ref(false);

  /** 点击删除按钮：先查询占用情况，再打开弹窗 */
  async function handleDelete(row: AppImageOutputObj) {
    deleteRow.value = row;
    imageUsages.value = null;
    isDeleteDialogShow.value = true;
    isLoadingUsages.value = true;

    try {
      const res = await ImagesService.listAppImageUsages({
        appID: appDetailStore.appID,
        tag: row.tag ?? '',
      });
      imageUsages.value = res;
    } finally {
      isLoadingUsages.value = false;
    }
  }

  /** 关闭删除弹窗时重置状态 */
  function handleDeleteDialogClose() {
    imageUsages.value = null;
    deleteRow.value = null;
  }

  function handlePermErrorShow() {
    isDeleteDialogShow.value = false;
    nextTick(() => {
      isPermErrorShow.value = true;
    });
  }

  /** 刷新镜像快照 */
  async function handleRefreshImages() {
    if (isRefreshing.value) return;
    isRefreshing.value = true;
    try {
      await ImagesService.refreshAppImages(
        { appID: appDetailStore.appID },
        { interceptorErr: false, needStatus: true },
      );
      await fetchArtifactList(true);
    } catch (err) {
      if (hasErrorCode(err, 'IMAGE_REPOSITORY_NOT_FOUND')) {
        Message({ message: t('镜像仓库为空或不存在'), theme: 'error', delay: 8000 });
      } else {
        showApiErrorMessage(err);
      }
    } finally {
      isRefreshing.value = false;
    }
  }

  watch(
    () => appDetailStore.appID,
    async appID => {
      await Promise.all([
        appID ? fetchEnvNameDisplayMap(appID) : Promise.resolve({}),
        fetchEnvTypeMap(),
        fetchArtifactList(),
      ]);
    },
    {
      immediate: true,
    },
  );

  watch(searchKeyword, async () => {
    if (pagination.value.current === 1) {
      await fetchArtifactList();
    } else {
      pageChange(1);
    }
  });

  onBeforeUnmount(() => {
    stopPolling();
  });
</script>

<style lang="postcss" scoped>
  :deep(.artifact-table) {
    ::-webkit-scrollbar {
      height: 8px !important;
    }

    .vxe-cell--sort {
      height: 20px;
      padding: 0 3px;
    }
  }

  :deep(.bk-dialog-footer) {
    padding-top: 0;
    padding-bottom: 16px;
    background-color: var(--bkms-bg-card);
    border: none;
  }

  :deep(.promoted-tag-tooltip .tippy-content) {
    white-space: pre-line;
  }

  :deep(.bk-modal-body) {
    .bk-modal-header {
      .bk-dialog-header {
        padding-top: 48px;
      }
    }

    .bk-modal-footer {
      .bk-dialog-footer {
        padding-top: 0;
        padding-bottom: 24px;
        background-color: unset;
        border: none;
      }
    }
  }
</style>
