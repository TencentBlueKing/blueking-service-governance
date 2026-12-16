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
    :close-icon="!isDeleting"
    :esc-close="!isDeleting"
    :quick-close="false"
    :width="usages?.length ? 820 : 560"
  >
    <template #header>
      <div class="flex flex-col items-center pt-[10px]">
        <SvgIcon
          :height="42"
          icon="bkms-icon-tishi"
          :width="42"
        />
        <span class="bkms-text-title text-[20px] leading-[32px] mt-[18px]">
          {{ usages?.length ? t('无法删除基础镜像') : t('确认删除基础镜像？') }}
        </span>
      </div>
    </template>
    <div
      v-if="showConfirmation"
      class="bkms-bg-page rounded-bkms-card mb-[16px] py-[12px] px-[16px] text-[14px] bkms-text-body"
    >
      {{ t('暂无应用引用。仅从平台基础镜像列表中移除，不会删除远端镜像或 Tag。') }}
    </div>
    <i18n-t
      class="mb-[16px] text-[12px] leading-[20px] bkms-text-body"
      :keypath="showConfirmation ? '请输入{0}的完整仓库地址：{1} 进行确认' : '{0}：{1}'"
      tag="div"
    >
      <span>{{ image?.type === 'builder' ? t('构建镜像') : t('运行镜像') }}</span>
      <button
        v-bk-tooltips="t('点击复制')"
        class="break-all text-left font-bold text-bkms-danger-2 cursor-pointer rounded-bkms-overlay px-[4px] hover:bkms-bg-danger"
        data-testid="copy-image-name"
        type="button"
        @click="copyText(image?.name ?? '')"
      >
        {{ image?.name }}
      </button>
    </i18n-t>
    <p v-if="isLoading">{{ t('正在查询应用引用…') }}</p>
    <template v-else-if="usages?.length">
      <div class="flex items-center justify-between gap-[12px] mb-[12px]">
        <span class="bkms-text-body">
          {{ $t('该镜像被 {0} 个应用引用，请先更换构建配置中的镜像再删除。', [usages.length]) }}
          <span
            v-if="usages.length > usagePreviewLimit"
            class="text-[12px] bkms-text-secondary"
          >
            ({{ t('仅展示前 5 条') }})
          </span>
        </span>
        <button
          v-bk-tooltips="t('复制完整引用清单')"
          class="inline-flex h-[22px] w-[22px] shrink-0 cursor-pointer items-center justify-center border-0 bg-transparent p-0 bkms-text-brand hover:opacity-80"
          data-testid="copy-image-usages"
          type="button"
          @click="copyUsages"
        >
          <Copy
            height="16"
            width="16"
          />
        </button>
      </div>
      <Table
        auto-resize
        :data="usages.slice(0, usagePreviewLimit)"
        :row-config="{ isHover: true }"
        :row-height="56"
      >
        <TableColumn
          field="workspaceName"
          :label="t('工作空间')"
          :min-width="170"
          show-overflow="tooltip"
        >
          <template #default="{ row }: { row: ImageUsage }">
            <div class="leading-[20px]">
              <div class="truncate">{{ row.workspaceName || row.workspaceID || '--' }}</div>
              <div
                v-if="row.workspaceName"
                class="truncate bkms-text-secondary"
              >
                {{ row.workspaceID }}
              </div>
            </div>
          </template>
        </TableColumn>
        <TableColumn
          field="appName"
          :label="t('应用')"
          :min-width="170"
          show-overflow="tooltip"
        >
          <template #default="{ row }: { row: ImageUsage }">
            <div class="leading-[20px]">
              <div class="truncate">{{ row.appDisplayName || row.appName || row.appID }}</div>
              <div
                v-if="row.appDisplayName"
                class="truncate bkms-text-secondary"
              >
                {{ row.appName }}
              </div>
            </div>
          </template>
        </TableColumn>
        <TableColumn
          field="configNames"
          :label="t('构建配置')"
          :min-width="170"
          show-overflow="tooltip"
        >
          <template #default="{ row }: { row: ImageUsage }">{{ row.configNames?.join(', ') || '--' }}</template>
        </TableColumn>
        <TableColumn
          field="appCreator"
          :label="t('应用创建人')"
          show-overflow="tooltip"
          :width="140"
        >
          <template #default="{ row }: { row: ImageUsage }">
            <UserDisplay :value="row.appCreator" />
          </template>
        </TableColumn>
      </Table>
    </template>
    <Input
      v-else-if="showConfirmation"
      v-model="confirmedName"
      clearable
      data-testid="delete-image-name"
      :disabled="isDeleting"
      :placeholder="t('请输入镜像仓库地址')"
    />
    <p
      v-if="errorMessage"
      class="mt-[8px] text-bkms-danger-2"
      role="alert"
    >
      {{ errorMessage }}
    </p>
    <template #footer>
      <div class="flex justify-center gap-[8px]">
        <Button
          v-if="showConfirmation"
          data-testid="confirm-delete-image"
          :disabled="!canDelete"
          :loading="isDeleting"
          theme="danger"
          @click="handleDelete"
        >
          {{ t('删除') }}
        </Button>
        <Button
          v-else-if="!isLoading"
          data-testid="refresh-image-usages"
          theme="primary"
          @click="fetchUsages"
        >
          {{ usages ? t('刷新') : t('重试') }}
        </Button>
        <Button
          :disabled="isDeleting"
          @click="isShow = false"
        >
          {{ showConfirmation ? t('取消') : t('关闭') }}
        </Button>
      </div>
    </template>
  </Dialog>
</template>

<script lang="ts" setup>
  import { computed, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Button, Dialog, Input, Message } from 'bkui-vue';
  import { Copy } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { PlatmgtService } from '~/api/modules/v1';
  import { copyText } from '~/common/util';

  import type { ImageUsage, PlatRuntimeImageOutput } from '~/@types/v1/platmgt';

  const props = defineProps<{ image: null | PlatRuntimeImageOutput }>();
  const isShow = defineModel<boolean>('isShow');
  const emit = defineEmits<{ deleted: [] }>();
  const { t } = useI18n();
  // 只截断弹窗预览，引用总数、删除判断和复制清单均使用全部应用
  const usagePreviewLimit = 5;
  const usages = ref<ImageUsage[] | null>(null);
  const isLoading = ref(false);
  const isDeleting = ref(false);
  const confirmedName = ref('');
  const errorMessage = ref('');

  // 只有明确返回空列表才允许输入名称，查询中或失败时不展示删除按钮
  const showConfirmation = computed(() => usages.value?.length === 0);
  const canDelete = computed(
    () =>
      showConfirmation.value && !isDeleting.value && !!props.image?.name && confirmedName.value === props.image.name,
  );

  let fetchSeq = 0;
  watch(
    () => (isShow.value ? props.image?.id : undefined),
    id => {
      // 关闭或换行时作废旧请求，不能给另一条记录放行
      if (!id) {
        fetchSeq++;
        return;
      }

      fetchUsages();
    },
    { immediate: true },
  );

  function copyUsages() {
    // 清单带上空间和应用 ID，方便跨空间定位同名应用
    if (!usages.value?.length) return;

    const rows = usages.value.map(item =>
      [
        [item.workspaceName, item.workspaceID].filter(Boolean).join(' / '),
        [item.appDisplayName, item.appName, item.appID].filter(Boolean).join(' / '),
        item.configNames?.join(', '),
        item.appCreator || '--',
      ].join('\t'),
    );
    const columns = [t('工作空间'), t('应用'), t('构建配置'), t('应用创建人')];
    copyText([props.image?.name, columns.join('\t'), ...rows].join('\n'));
  }

  async function fetchUsages() {
    const imageID = props.image?.id;
    if (!imageID) return;

    // 刷新后需要重新确认，不能沿用上一次的查询结果或输入
    const seq = ++fetchSeq;
    isLoading.value = true;
    usages.value = null;
    confirmedName.value = '';
    errorMessage.value = '';
    try {
      const data = await PlatmgtService.listPlatRuntimeImageUsages({ imageID }, { interceptorErr: false });
      if (seq !== fetchSeq) return;

      if (Array.isArray(data)) usages.value = data;
      else errorMessage.value = t('请求异常');
    } catch (err) {
      const response = err as { error?: { message?: string } };
      if (seq === fetchSeq) errorMessage.value = response?.error?.message || t('请求异常');
    } finally {
      if (seq === fetchSeq) isLoading.value = false;
    }
  }

  async function handleDelete() {
    // 同步锁住提交和关闭操作，避免重复请求或将结果显示在下一个弹窗
    if (!props.image?.id || !canDelete.value) return;

    isDeleting.value = true;
    errorMessage.value = '';
    try {
      // 提交用户实际输入的名称，由删除接口校验名称和引用
      await PlatmgtService.deletePlatRuntimeImage(
        { imageID: props.image.id, name: confirmedName.value },
        { interceptorErr: false },
      );
      Message({ message: t('删除成功'), theme: 'success' });
      isShow.value = false;
      emit('deleted');
    } catch (err) {
      // 确认期间出现引用时重新展示应用清单，不让管理员对着旧结果重复提交
      const response = err as { error?: { code?: string; message?: string } };
      if (response?.error?.code === 'INVALID_REQUEST') {
        await fetchUsages();
        if (usages.value?.length || !usages.value) return;
      }

      // 其他失败保留输入，在弹窗内展示原因，不重复弹出全局错误
      errorMessage.value = response?.error?.message || t('请求异常');
    } finally {
      isDeleting.value = false;
    }
  }
</script>
