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
  <div class="flex flex-col h-full overflow-hidden">
    <div
      ref="wrapperRef"
      class="min-h-0 flex-1 overflow-hidden"
    >
      <div
        class="flex min-h-0 max-h-full flex-col overflow-hidden rounded-bkms-card bkms-bg-card p-[16px] shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
      >
        <Skeleton
          :loading="isLoading"
          theme="gray"
        >
          <template #loading>
            <div class="flex mb-[16px]">
              <Layout.shape
                class="mr-[16px]"
                :width="300"
              />
              <Layout.shape :width="400" />
            </div>
            <Layout.table />
          </template>
          <div
            ref="headerRef"
            class="mb-[16px] shrink-0"
          >
            <FlexRow
              average
              lclass="flex"
            >
              <template #left>
                <DatePicker
                  v-model="dateRange"
                  class="w-[300px] mr-[16px]"
                  :placeholder="$t('请选择操作时间范围')"
                  type="daterange"
                  @change="handleListRecord"
                />
                <SearchSelect
                  v-model="searchValue"
                  class="w-[520px] bkms-bg-card relative z-[100]"
                  v-bind="searchSelectBind"
                  :data="searchSelectData"
                  :placeholder="
                    createPlaceholder({
                      type: 'searchSelect',
                      labels: ['操作人', '操作类型', '操作结果'],
                    })
                  "
                  unique-select
                  value-behavior="need-key"
                >
                </SearchSelect>
              </template>
            </FlexRow>
          </div>
          <Table
            v-bkloading="{ loading: isLoading, zIndex: 8 }"
            :data="list"
            :filter-config="{ remote: true }"
            :max-height="tableMaxHeight"
            :pagination="pagination.count > 0 ? pagination : undefined"
            :row-config="{
              isHover: true,
              isCurrent: true,
            }"
            :row-height="40"
            :virtual-y-config="{ enabled: true, gt: 0 }"
            @filter-change="handleFilterChange"
            @page-limit-change="handlePageLimitChange"
            @page-value-change="handlePageValueChange"
          >
            <template #empty>
              <TableException
                :type="curExceptionType"
                @clear="
                  () => {
                    searchValue = [];
                    dateRange = ['', ''];
                  }
                "
                @refresh="handleListRecord"
              />
            </template>
            <TableColumn
              field="resourceType"
              :filters="filterOptions.resourceType"
              :label="$t('资源类型')"
              width="150"
            >
              <template #default="{ row }">
                <span>{{ row.resourceTypeDisplayName }}</span>
              </template>
            </TableColumn>
            <TableColumn
              field="operationType"
              :filters="filterOptions.operationType"
              :label="$t('操作类型')"
              :width="isEnglish ? 140 : 120"
            >
              <template #default="{ row }">
                <span>
                  {{ row.operationTypeDisplayName }}
                </span>
              </template>
            </TableColumn>
            <TableColumn
              field="attributeDisplayName"
              :label="$t('资源属性')"
              width="150"
            >
              <template #default="{ row }">
                {{ row.attributeDisplayName || '--' }}
              </template>
            </TableColumn>
            <TableColumn
              field="resourceID"
              :label="$t('资源 ID')"
              min-width="150"
            >
            </TableColumn>
            <TableColumn
              field="accessType"
              :label="$t('环境')"
              width="150"
            >
              <template #default="{ row }">
                {{ getOperationEnvDisplayName(row?.group) }}
              </template>
            </TableColumn>
            <TableColumn
              field="result"
              :filters="filterOptions.result"
              :label="$t('操作结果')"
              :width="isEnglish ? 140 : 120"
            >
              <template #default="{ row }">
                <span>{{ getResultDisplayName(row.result) }}</span>
              </template>
            </TableColumn>
            <TableColumn
              field="username"
              :label="$t('操作人')"
              width="150"
            >
              <template #default="{ row }">
                <UserDisplay :value="row.username" />
              </template>
            </TableColumn>
            <TableColumn
              field="createdAt"
              :label="$t('操作时间')"
              width="200"
            >
              <template #default="{ row }">
                {{ row.createdAt ? formatTimeByTimezone(row.createdAt) : '' }}
              </template>
            </TableColumn>
            <TableColumn
              fixed="right"
              :label="$t('操作')"
              :show-overflow="false"
              :width="150"
            >
              <template #default="{ row }">
                <Button
                  text
                  theme="primary"
                  @click.stop="handleShowLog(row)"
                >
                  {{ $t('查看详情') }}
                </Button>
              </template>
            </TableColumn>
          </Table>
        </Skeleton>
      </div>
    </div>
  </div>
  <!-- 操作详情 -->
  <Sideslider
    v-model:is-show="isShow"
    class="record-detail"
    :title="$t('操作详情')"
    :width="960"
  >
    <template #default>
      <!-- 代码编辑器 -->
      <MsEditor
        class="w-[100%] !h-[calc(100vh-52px)] p-[20px]"
        is-diff
        :model-value="curRow?.yamlAfter"
        :options="{
          enableSplitViewResizing: false,
          lineNumbersMinChars: 2,
        }"
        :original="curRow?.yamlBefore"
        readonly
      >
        <template #title>
          <div class="grid grid-cols-2 gap-[18px] text-[12px] text-center leading-[22px]">
            <div
              class="justify-self-start inline-flex items-center justify-center w-fit min-w-[52px] h-[22px] px-[8px] whitespace-nowrap bg-bkms-navy-3 rounded-bkms-menu"
            >
              {{ $t('操作前') }}
            </div>
            <div
              class="justify-self-start inline-flex items-center justify-center w-fit min-w-[52px] h-[22px] px-[8px] whitespace-nowrap bg-bkms-diff-after rounded-bkms-base text-bkms-success-2"
            >
              {{ $t('操作后') }}
            </div>
          </div>
        </template>
      </MsEditor>
    </template>
  </Sideslider>
</template>
<script lang="ts" setup>
  import { computed, ComputedRef, onMounted, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Button, DatePicker, SearchSelect, Sideslider } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { OperationRecordFilterOptionsOutputObj, OperationRecordOutputObj } from '~/@types/v1/operation-audit';
  import { OperationAuditService } from '~/api/modules/v1';
  import { convertToYaml, formatTimeByTimezone, mapKeys } from '~/common/util';
  import MsEditor from '~/components/monaco-editor/ms-editor.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import { useElementHeight } from '~/composables/use-element-height';
  import { useLanguage } from '~/composables/use-language';
  import { getOperationEnvDisplayName } from '~/composables/use-operation-audit';
  import useSearchFilter from '~/composables/use-search-filter';
  import { useSearchPlaceholder } from '~/composables/use-search-placeholder';
  import useTableEmpty from '~/composables/use-table-empty';
  import useUserSearch from '~/composables/use-user-search';
  import { useSpaceStore } from '~/stores/space';

  import type { DatePickerValueType } from 'bkui-vue/lib/date-picker/interface';
  import type { ICommonItem, ISearchItem, ISearchValue } from 'bkui-vue/lib/search-select/utils';

  // 扩展类型，添加 YAML 格式数据
  interface ExtendedOperationRecord extends OperationRecordOutputObj {
    yamlAfter?: string;
    yamlBefore?: string;
  }

  // 引入国际化
  const { t } = useI18n();
  const { isEnglish } = useLanguage();
  const { createPlaceholder } = useSearchPlaceholder();
  const spaceStore = useSpaceStore();

  // 多租户环境下操作人支持远程人员搜索（配置装饰与 hooks 由 composable 统一提供）
  const { decorateSearchData, searchSelectBind } = useUserSearch();

  const operationFilters = ref<OperationRecordFilterOptionsOutputObj>();
  // 操作记录列表
  const isLoading = ref(false);
  const wrapperRef = ref<HTMLElement>();
  const { height: wrapperHeight } = useElementHeight(wrapperRef);
  /** wrapperRef 不包含外层 padding，仅需扣除白卡片的上下内边距 */
  const availableHeight = computed(() => Math.max(wrapperHeight.value - 32, 0));
  const headerRef = ref<HTMLElement>();
  const { height: headerHeight } = useElementHeight(headerRef, {
    watchSource: isLoading,
    defaultHeight: 40,
  });
  const tableMaxHeight = computed(() => Math.max(availableHeight.value - headerHeight.value - 16, 0));
  const list = ref<OperationRecordOutputObj[]>([]);
  const pagination = ref({
    count: 0,
    limit: 10,
    current: 1,
    remote: true,
  });
  const curRow = ref<ExtendedOperationRecord>();
  // 日期范围
  const dateRange = ref<DatePickerValueType>(['', '']);
  // 操作详情
  const isShow = ref(false);
  // 搜索条件值
  const searchValue = ref<ISearchValue[]>([]);
  // 搜索条件配置（操作人项的远程/本地行为由 decorateSearchData 按多租户标记）
  const searchSelectData: ComputedRef<ISearchItem[]> = computed(() =>
    decorateSearchData([
      { name: t('操作人'), id: 'username' },
      {
        name: t('资源类型'),
        id: 'resourceType',
        children: mapKeys(operationFilters.value?.resourceTypes || [], {
          name: 'displayName',
          id: 'value',
        }) as unknown as ICommonItem[],
      },
      {
        name: t('操作类型'),
        id: 'operationType',
        children: mapKeys(operationFilters.value?.operationTypes || [], {
          name: 'displayName',
          id: 'value',
        }) as unknown as ICommonItem[],
      },
      {
        name: t('操作结果'),
        id: 'result',
        children: mapKeys(operationFilters.value?.operationResults || [], {
          name: 'displayName',
          id: 'value',
        }) as unknown as ICommonItem[],
      },
    ]),
  );

  const { filterOptions, handleFilterChange } = useSearchFilter(searchSelectData, searchValue, [
    'resourceType',
    'operationType',
    'result',
  ] as const);
  // 表格空状态管理
  const { setTypeToError, clearErrorType, curExceptionType } = useTableEmpty({
    filters: [searchValue, dateRange],
  });

  function getResultDisplayName(result: string): string {
    const displayName = operationFilters.value?.operationResults?.find(item => item.value === result)?.displayName;
    return displayName || '';
  }

  // 从 searchValue 中获取对应字段的值数组
  function getValuesFromSearchValue(field: string): string {
    const searchItem = searchValue.value.find(item => item.id === field);
    if (!searchItem) return '';
    return searchItem.values?.[0].id || '';
  }

  // 获取操作记录列表
  async function handleListRecord() {
    isLoading.value = true;
    try {
      const params = {
        workspaceID: spaceStore.currentSpace,
        operationType: getValuesFromSearchValue('operationType'),
        resourceType: getValuesFromSearchValue('resourceType'),
        result: getValuesFromSearchValue('result'),
        username: getValuesFromSearchValue('username'),
        page: pagination.value.current,
        pageSize: pagination.value.limit,
      };
      if (dateRange.value instanceof Array && dateRange.value[0] && dateRange.value[1]) {
        Object.assign(params, {
          startedAt: (dateRange.value[0] as Date)?.toISOString(),
          endedAt: (dateRange.value[1] as Date)?.toISOString(),
        });
      }
      const res = await OperationAuditService.listOperationRecords(params);
      list.value = res?.results || [];
      pagination.value.count = Number(res?.count) || 0;
      clearErrorType();
    } catch (error) {
      console.error(error);
      setTypeToError();
    } finally {
      isLoading.value = false;
    }
  }

  function handlePageLimitChange(val: number) {
    pagination.value.limit = val;
    handleListRecord();
  }

  function handlePageValueChange(val: number) {
    pagination.value.current = val;
    handleListRecord();
  }

  // 查看操作详情
  function handleShowLog(row: OperationRecordOutputObj) {
    curRow.value = {
      ...row,
      yamlBefore: convertToYaml(row.data?.before || ''),
      yamlAfter: convertToYaml(row.data?.after || ''),
    };
    isShow.value = true;
  }

  async function initFilterOptions() {
    operationFilters.value = await OperationAuditService.listOperationRecordFilterOptions();
  }

  watch(
    searchValue,
    () => {
      // 筛选条件变化后重置分页到第一页（覆盖新增/删除/清空场景）
      pagination.value.current = 1;
      handleListRecord();
    },
    { deep: true },
  );

  onMounted(() => {
    handleListRecord();
    initFilterOptions();
  });
</script>

<style lang="postcss">
  .bk-search-select-menu {
    .menu-content {
      .menu-item {
        padding: 0 8px !important;
      }
    }
  }
</style>
