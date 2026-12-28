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
  <Dialog
    v-model:is-show="isShow"
    dialog-type="show"
    quick-close
    render-directive="if"
    :width="800"
  >
    <template #header>
      <DividerHeader>
        <template #title>
          <span class="text-[16px]">{{ $t('来源环境变量') }}</span>
        </template>
        <span class="text-[12px] bkms-text-secondary"
          >{{ sourceEnvDisplayName
          }}<span v-if="loadState === 'ready'">{{
            sensitiveCount > 0
              ? $t('（共 {0} 个，含 {1} 个敏感变量）', [variables.length, sensitiveCount])
              : $t('（共 {0} 个）', [variables.length])
          }}</span></span
        >
      </DividerHeader>
    </template>
    <div class="flex flex-col gap-[12px]">
      <Alert theme="info">
        {{
          $t('仅复制来源环境的自定义环境变量，复制后与来源环境互不影响；内置与公共变量按环境规则自动生效，无需复制。')
        }}
      </Alert>
      <Input
        v-model.trim="searchValue"
        clearable
        :placeholder="$t('搜索变量名、变量值、描述')"
      >
        <template #suffix><Search class="mr-[6px] text-[16px] bkms-text-secondary" /></template>
      </Input>
      <div v-bkloading="{ loading: loadState === 'loading' }">
        <TableException
          v-if="loadState === 'error'"
          type="error"
          @refresh="emit('retry')"
        />
        <Table
          v-else
          auto-resize
          :data="filteredVariables"
          :max-height="380"
          :sort-config="{ remote: false, trigger: 'cell' }"
          :virtual-y-config="{ enabled: true, gt: 10 }"
        >
          <template #empty>
            <TableException
              :type="searchValue ? 'search' : 'empty'"
              @clear="searchValue = ''"
            />
          </template>
          <TableColumn
            field="key"
            label="Key"
            :min-width="180"
            show-overflow-tooltip
            sortable
          />
          <TableColumn
            field="isSensitive"
            :label="$t('是否敏感')"
            :width="100"
          >
            <template #header>
              <span
                v-bk-tooltips="
                  $t('敏感环境变量的值将在页面上以脱敏形式展示，只有应用进程内能够获取到这些变量的明文值。')
                "
                class="border-b border-dashed border-b-bkms-neutral-3"
              >
                {{ $t('是否敏感') }}
              </span>
            </template>
            <template #default="{ row }">
              <Tag
                :class="
                  row.isSensitive ? 'text-bkms-success-2 bkms-bg-success' : 'bkms-text-secondary bg-bkms-neutral-6'
                "
                :theme="row.isSensitive ? 'success' : 'default'"
              >
                {{ row.isSensitive ? $t('是') : $t('否') }}
              </Tag>
            </template>
          </TableColumn>
          <TableColumn
            field="value"
            label="Value"
            :min-width="200"
            show-overflow-tooltip
          >
            <template #default="{ row }">
              <SensitiveValuePlaceholder
                v-if="row.isSensitive"
                :aria-label="$t('敏感变量值已隐藏')"
              />
              <span v-else>{{ row.value || '--' }}</span>
            </template>
          </TableColumn>
          <TableColumn
            field="description"
            :label="$t('描述')"
            :min-width="180"
            show-overflow-tooltip
          >
            <template #default="{ row }">{{ row.description || '--' }}</template>
          </TableColumn>
        </Table>
      </div>
    </div>
  </Dialog>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Alert, Dialog, Input, Tag } from 'bkui-vue';
  import { Search } from 'bkui-vue/lib/icon';
  import SensitiveValuePlaceholder from '~/components/editable-variable-table/sensitive-value-placeholder.vue';
  import TableException from '~/components/table-exception.vue';

  import type { ScopedEnvVarOutputObj } from '~/@types/v1/envvars';

  const isShow = defineModel<boolean>('isShow');
  const props = defineProps<{
    loadState: 'error' | 'loading' | 'ready';
    sourceEnvDisplayName: string;
    sourceEnvId: string;
    variables: ScopedEnvVarOutputObj[];
  }>();
  const emit = defineEmits<{ retry: [] }>();
  const searchValue = ref('');
  const sensitiveCount = computed(() => props.variables.filter(variable => variable.isSensitive).length);
  const filteredVariables = computed(() => {
    const query = searchValue.value.toLowerCase();
    return props.variables.filter(variable =>
      [variable.key, variable.description, variable.isSensitive ? '' : variable.value].some(value =>
        (value || '').toLowerCase().includes(query),
      ),
    );
  });

  watch([isShow, () => props.sourceEnvId], () => {
    searchValue.value = '';
  });
</script>
