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
    :loading="isLoading"
    theme="gray"
  >
    <template #loading>
      <Layout.table />
      <Layout.shape class="mt-[16px]" />
    </template>
    <div class="min-w-0">
      <Alert
        class="mb-[16px]"
        theme="info"
      >
        {{
          $t(
            '环境最终生效的变量由系统内置、公共与自定义变量共同组成。此处配置的自定义变量优先级最高，同名时将覆盖其他配置。',
          )
        }}
        <Button
          text
          theme="primary"
          @click="showEnvBgVarsSlider = true"
        >
          {{ $t('查看内置与公共环境变量') }}
        </Button>
      </Alert>

      <div class="rounded-bkms-card bkms-bg-card p-[16px] shadow-[0_2px_4px_0_var(--bkms-shadow-card)]">
        <div class="mb-[16px] flex flex-wrap gap-[12px] justify-between">
          <div class="flex gap-[8px]">
            <Button
              theme="primary"
              @click="handleAddVariable"
            >
              <Plus
                :height="24"
                :width="24"
              />
              {{ $t('自定义变量') }}
            </Button>
            <Button
              class="bkms-bg-card"
              @click="showImportSlider = true"
            >
              <i class="bkms-icon bkms-icon-daoru mr-[6px] bkms-text-secondary"></i>
              {{ $t('导入') }}
            </Button>
            <Button
              class="bkms-bg-card"
              :loading="isExporting"
              @click="handleExport"
            >
              <i class="bkms-icon bkms-icon-daochu mr-[6px] bkms-text-secondary"></i>
              {{ $t('导出') }}
            </Button>
            <Button
              v-if="!hidePublicEnvVars"
              outline
              theme="primary"
              @click="showPublicEnvVarsSlider = true"
            >
              <i class="bkms-icon bkms-icon-variable mr-[6px] text-[14px]"></i>
              {{ $t('公共环境变量') }}
            </Button>
          </div>
          <Input
            v-model.trim="searchKeyword"
            class="w-[430px] max-w-full bkms-bg-card"
            clearable
            :placeholder="$t('搜索变量名、变量值、描述')"
          >
            <template #suffix>
              <Search
                class="text-[16px] bkms-text-secondary mr-[6px] mt-[2px] hover:bkms-text-brand"
              />
            </template>
          </Input>
        </div>

        <!-- 变量管理-可编辑 -->
        <EditableVariableTable
          ref="editableTableRef"
          :disable-key-edit="true"
          :list="filteredList"
          :search-keyword="searchKeyword"
          @add="handleAddItem"
          @clear="searchKeyword = ''"
          @delete="handleDeleteItem"
          @edit="handleEditItem"
        />
      </div>

      <!-- 环境变量侧栏 -->
      <EnvBgVarsSideslider
        v-model:visible="showEnvBgVarsSlider"
        :env-id="env"
        :title="$t('内置与公共环境变量')"
      />
      <PublicEnvVarsSideslider
        v-if="!hidePublicEnvVars"
        v-model:visible="showPublicEnvVarsSlider"
        :space="workspace"
      />
      <!-- 环境变量导入侧栏 -->
      <EnvVarsImportSideslider
        v-model:visible="showImportSlider"
        :download-template-request="handleDownloadTemplateRequest"
        :import-request="handleImportRequest"
        :preview-request="handlePreviewRequest"
        :target-name="envDisplayName || envName"
        :target-tag="envTypeConfig?.name"
        template-filename="single-env-vars-template.env"
        @success="getEnvConfigList"
      />
    </div>
  </Skeleton>
</template>
<script lang="ts" setup>
  import { computed, ref, watch } from 'vue';

  import { Alert, Button, Input, Message } from 'bkui-vue';
  import { Plus, Search } from 'bkui-vue/lib/icon';
  import { cloneDeep } from 'lodash-es';
  import { useI18n } from 'vue-i18n';
  import { useRoute } from 'vue-router';
  import { EnvvarsService } from '~/api/modules/v1';
  import { sortByDate } from '~/common/util';
  import EditableVariableTable, { type EnvVariableConfig } from '~/components/editable-variable-table/index.vue';
  import EnvVarsImportSideslider from '~/components/env-vars-import-sideslider.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import { envTypeMap } from '~/composables/use-env-manager';
  import { useFileExport } from '~/composables/use-file-export';
  import { type IInputKey, useTableSearchInput } from '~/composables/use-search';
  import useSubmitLock from '~/composables/use-submit-lock';
  import { useEnvDetailStore } from '~/stores/env-detail';

  import EnvBgVarsSideslider from '../application/detail/base-info/trpc/env-bg-vars-sideslider.vue';
  import PublicEnvVarsSideslider from './public-env-vars/public-env-vars-sideslider.vue';

  import type { DownloadSingleEnvVarTemplateRequest, ExportEnvScopedEnvVarsRequest } from '~/@types/v1/envvars';

  interface EnvVarTarget {
    displayName: string;
    id: string;
    name: string;
    type: string;
    workspaceId: string;
  }

  const props = withDefaults(
    defineProps<{
      // 是否隐藏公共环境变量
      hidePublicEnvVars?: boolean;
      // 内嵌使用时传入完整目标环境，避免环境信息来自多个不一致的 props。
      target?: EnvVarTarget;
    }>(),
    { hidePublicEnvVars: false },
  );

  const { t } = useI18n();
  const route = useRoute();
  const envDetailStore = useEnvDetailStore();
  // 内嵌在特性环境页时环境信息由 target 提供，独立环境页则回落到路由与 store。
  const currentTarget = computed<EnvVarTarget>(() => {
    if (props.target) return props.target;

    const name = envDetailStore.currentEnv?.name || '';
    return {
      id: String(route.params.envId || ''),
      workspaceId: String(route.params.space || ''),
      name,
      displayName: envDetailStore.currentEnv?.displayName || name,
      type: envDetailStore.currentEnv?.type || '',
    };
  });
  const env = computed(() => currentTarget.value.id);
  const workspace = computed(() => currentTarget.value.workspaceId);
  const envName = computed(() => currentTarget.value.name);
  const envDisplayName = computed(() => currentTarget.value.displayName || envName.value);

  // 环境变量列表
  const variableList = ref<EnvVariableConfig[]>([]);
  const isLoading = ref(false);
  const showEnvBgVarsSlider = ref(false);
  const showPublicEnvVarsSlider = ref(false);
  const showImportSlider = ref(false);
  const { exportFile, isExporting } = useFileExport();
  const envTypeConfig = computed(() => envTypeMap[currentTarget.value.type]);

  /** 搜索配置 */
  const searchKeys = ref<IInputKey[]>([
    { field: 'key', id: 'key', fuzzy: true },
    { field: 'value', id: 'value', fuzzy: true },
    { field: 'description', id: 'description', fuzzy: true },
  ]);
  const { searchValue: searchKeyword, tableDataMatchSearch: filteredList } = useTableSearchInput(
    variableList,
    searchKeys,
  );
  // key → scopedEnvVarID 映射，用于编辑/删除时获取 ID
  const scopedEnvVarIdMap = ref<Map<string, string>>(new Map());

  // 获取环境变量列表
  async function getEnvConfigList() {
    const requestedEnvId = env.value;
    if (!requestedEnvId) return;
    isLoading.value = true;
    const list = await EnvvarsService.listDetailedEnvScopedEnvVars({
      envID: requestedEnvId,
    }).catch(() => []);
    if (requestedEnvId !== env.value) return;
    sortByDate(list, item => item.scopedEnvVar?.createdAt);
    // 维护 key → scopedEnvVarID 映射
    const idMap = new Map<string, string>();
    const mappedList: EnvVariableConfig[] = [];
    list.forEach(item => {
      const { scopedEnvVar, conflictedInfo } = item;
      if (!scopedEnvVar) return;
      idMap.set(scopedEnvVar.key ?? '', scopedEnvVar.id ?? '');
      mappedList.push({
        key: scopedEnvVar.key ?? '',
        value: scopedEnvVar.value ?? '',
        description: scopedEnvVar.description ?? '',
        isSensitive: scopedEnvVar.isSensitive ?? false,
        conflictedInfo: conflictedInfo || undefined,
      });
    });
    scopedEnvVarIdMap.value = idMap;
    variableList.value = mappedList;
    isLoading.value = false;
  }

  const editableTableRef = ref<InstanceType<typeof EditableVariableTable>>();
  const { runWithLock } = useSubmitLock();

  // 新增
  function handleAddItem(item: EnvVariableConfig) {
    return runWithLock(item.key, () =>
      handleEnvVarOperation(
        () =>
          EnvvarsService.createScopedEnvVar({
            workspaceID: workspace.value,
            scopeType: 'env',
            scopeValue: envName.value,
            key: item.key,
            value: item.value,
            description: item.description,
            isSensitive: item.isSensitive,
          }),
        t('新增成功'),
      ),
    );
  }

  // 添加变量
  function handleAddVariable() {
    editableTableRef.value?.addVariable();
  }

  // 删除
  function handleDeleteItem(item: EnvVariableConfig) {
    const scopedEnvVarID = scopedEnvVarIdMap.value.get(item.key);
    if (!scopedEnvVarID || !workspace.value) return;
    handleEnvVarOperation(
      () =>
        EnvvarsService.deleteScopedEnvVar({
          workspaceID: workspace.value,
          scopedEnvVarID,
        }),
      t('删除成功'),
    );
  }

  function handleDownloadTemplateRequest() {
    return EnvvarsService.downloadSingleEnvVarTemplate<DownloadSingleEnvVarTemplateRequest, Response>(undefined, {
      originalResponse: true,
    });
  }

  // 编辑 - 当前版本 key 不可修改
  function handleEditItem(newItem: EnvVariableConfig, originalItem: EnvVariableConfig) {
    const scopedEnvVarID = scopedEnvVarIdMap.value.get(originalItem.key);
    if (!scopedEnvVarID || !workspace.value) return;

    return runWithLock(originalItem.key, () =>
      handleEnvVarOperation(
        () =>
          EnvvarsService.updateScopedEnvVar({
            workspaceID: workspace.value,
            scopedEnvVarID,
            key: newItem.key,
            ...(newItem.value !== undefined ? { value: newItem.value } : {}),
            description: newItem.description,
            isSensitive: newItem.isSensitive,
          }),
        t('修改成功'),
      ),
    );
  }

  // 环境变量操作
  async function handleEnvVarOperation(operation: () => Promise<void>, successText: string) {
    try {
      await operation();
      await getEnvConfigList();
      Message({
        message: successText,
        theme: 'success',
        delay: 1500,
      });
    } catch (err: unknown) {
      const error = err as { error?: { message?: string }; message?: string };
      Message({
        message: error?.message || error?.error?.message,
        theme: 'error',
      });
      variableList.value = cloneDeep(variableList.value);
    }
  }

  // 环境变量导出
  function handleExport() {
    if (!env.value) return;
    return exportFile({
      request: () =>
        EnvvarsService.exportEnvScopedEnvVars<ExportEnvScopedEnvVarsRequest, Response>(
          { envID: env.value },
          { originalResponse: true },
        ),
      fallbackFilename: `env-${envName.value}-scoped-env-vars.env`,
    });
  }

  function handleImportRequest(file: File) {
    return EnvvarsService.importEnvScopedEnvVar({ envID: env.value, file }, { interceptorErr: false, multipart: true });
  }

  function handlePreviewRequest(file: File) {
    return EnvvarsService.previewEnvScopedEnvVar(
      { envID: env.value, file },
      { interceptorErr: false, multipart: true },
    );
  }

  // 初始化
  watch(
    env,
    async () => {
      await getEnvConfigList();
    },
    { immediate: true },
  );
</script>
