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
  <Table
    border
    :cell-class-name="handleCellClassName"
    :column-config="{
      isHover: true,
      isCurrent: false,
    }"
    :data="tableData"
    :header-cell-class-name="handleHeaderCellClassName"
    :merge-cells="mergeCellsConfig"
    :row-class-name="handleRowClassName"
    :row-config="{
      isHover: false,
      isCurrent: false,
    }"
    @cell-click="handleBeforeSelect"
    @header-cell-click="handleBeforeSelect"
  >
    <TableColumn
      field="resource"
      :label="$t('资源类型')"
    >
      <template #default="{ row }">
        {{ $t(row.resource) }}
      </template>
    </TableColumn>
    <TableColumn
      class-name="last:bg-[blue]"
      field="operation"
      :label="$t('操作')"
    >
      <template #default="{ row }">
        {{ $t(row.operation) }}
      </template>
    </TableColumn>
    <TableColumn
      field="admin"
      :label="$t('管理员')"
    >
      <template #default="{ row }">
        <Done
          v-if="row.admin"
          :fill="curColumn === 'admin' ? 'var(--bkms-success-2)' : 'var(--bkms-neutral-4)'"
          :height="26"
          :width="24"
        />
        <Error
          v-else
          :fill="curColumn === 'admin' ? 'var(--bkms-danger-2)' : 'var(--bkms-neutral-4)'"
          :height="26"
          :width="18"
        />
      </template>
    </TableColumn>
    <TableColumn
      field="developer"
      :label="$t('开发者')"
    >
      <template #default="{ row }">
        <Done
          v-if="row.developer"
          :fill="curColumn === 'developer' ? 'var(--bkms-success-2)' : 'var(--bkms-neutral-4)'"
          :height="26"
          :width="24"
        />
        <Error
          v-else
          :fill="curColumn === 'developer' ? 'var(--bkms-danger-2)' : 'var(--bkms-neutral-4)'"
          :height="26"
          :width="18"
        />
      </template>
    </TableColumn>
    <TableColumn
      field="sre"
      label="SRE"
    >
      <template #default="{ row }">
        <Done
          v-if="row.sre"
          :fill="curColumn === 'sre' ? 'var(--bkms-success-2)' : 'var(--bkms-neutral-4)'"
          :height="26"
          :width="24"
        />
        <Error
          v-else
          :fill="curColumn === 'sre' ? 'var(--bkms-danger-2)' : 'var(--bkms-neutral-4)'"
          :height="26"
          :width="18"
        />
      </template>
    </TableColumn>
    <TableColumn
      field="operator"
      :label="$t('运营者')"
    >
      <template #default="{ row }">
        <Done
          v-if="row.operator"
          :fill="curColumn === 'operator' ? 'var(--bkms-success-2)' : 'var(--bkms-neutral-4)'"
          :height="26"
          :width="24"
        />
        <Error
          v-else
          :fill="curColumn === 'operator' ? 'var(--bkms-danger-2)' : 'var(--bkms-neutral-4)'"
          :height="26"
          :width="18"
        />
      </template>
    </TableColumn>
  </Table>
</template>
<script setup lang="ts">
  import { ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Done, Error } from 'bkui-vue/lib/icon';
  import { PERMISSION_LIST } from '~/common/permissions';

  /** 权限矩阵表格列定义 */
  interface IColumn {
    field: string;
  }
  /** 权限矩阵对外事件定义 */
  interface IEmits {
    (e: 'change', val: IRole): void;
  }
  /** 权限矩阵入参：角色、权限数据与是否只读 */
  type IProps = {
    active?: IRole;
  };
  /** 权限矩阵中的角色列信息 */
  type IRole = 'admin' | 'developer' | 'operator' | 'sre';
  /** 表格合并单元格配置 */
  interface MergeCells {
    col: number;
    colspan: number;
    row: number;
    rowspan: number;
  }
  /** 权限矩阵行数据结构 */
  interface Row {
    admin: boolean;
    developer: boolean;
    operation: string;
    operator: boolean;
    resource: string;
    sre: boolean;
  }

  const props = defineProps<IProps>();

  const emits = defineEmits<IEmits>();

  /** 内置权限模型是系统固定说明，与空间实际授权无关，始终全量展示 */
  const tableData: Row[] = PERMISSION_LIST;

  /** 「资源类型」列按连续相同的资源合并，跟着权限清单走，增删权限项不用改这里 */
  const mergeCellsConfig = tableData.reduce<MergeCells[]>((cells, item, index) => {
    const last = cells[cells.length - 1];
    if (last && tableData[last.row].resource === item.resource) last.rowspan += 1;
    else cells.push({ row: index, col: 0, rowspan: 1, colspan: 1 });
    return cells;
  }, []);

  /** 列是否可高亮配置 */
  /** 当前要高亮显示的权限列 key */
  const curColumn = ref<IRole | undefined>(props.active || 'developer');
  /** 只读模式下禁止勾选/取消勾选 */
  function handleBeforeSelect({ column }: { column: IColumn }) {
    if (column.field === 'operation' || column.field === 'resource') return;
    curColumn.value = column.field as IRole;
  }
  /**
   * 单元格样式
   */
  function handleCellClassName({ column }: { column: IColumn }) {
    if (curColumn.value === column.field && column.field === 'operator') {
      return 'bkms-bg-brand-soft bkms-line-active border-l-[1px] border-r-[2px] active-cell';
    }
    if (curColumn.value === column.field) {
      return 'bkms-bg-brand-soft bkms-line-active border-x active-cell';
    }
    return '';
  }
  /**
   * 表头单元格样式
   */
  function handleHeaderCellClassName({ column }: { column: IColumn }) {
    if (curColumn.value === column.field && column.field === 'operator') {
      return 'bkms-line-active border border-r-[2px] border-t-[2px] border-b-0';
    }
    if (curColumn.value === column.field) {
      return 'bkms-line-active border border-t-[2px] border-b-0';
    }
    return '';
  }
  /**
   * 行样式
   */
  function handleRowClassName({ rowIndex }: { rowIndex: number }) {
    if (rowIndex === tableData.length - 1) {
      return 'last-row';
    }
    return '';
  }

  watch(
    () => props.active,
    (val: IRole | undefined) => {
      if (!val) return;
      curColumn.value = val;
    },
  );
  watch(curColumn, (val: IRole | undefined) => {
    if (!val) return;
    emits('change', val);
  });
</script>
<style scoped lang="postcss">
  :deep(.vxe-body--row.last-row) {
    .active-cell {
      border-bottom: 2px solid var(--bkms-line-active);
    }
  }

  .col--current {
    --vxe-ui-table-border-color: var(--bkms-line-active);
  }
</style>
