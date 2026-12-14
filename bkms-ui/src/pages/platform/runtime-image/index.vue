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
  <div class="flex flex-col h-full">
    <Alert
      class="mb-[16px]"
      closable
      theme="info"
      :title="t('平台基础镜像供所有空间应用在平台通用构建中选用，支持添加、同步及调整 Tag 顺序，不支持删除。')"
    />

    <div class="flex flex-col flex-1 p-[16px] bg-[#fff] shadow-[0_2px_4px_0_#1919290d]">
      <div class="flex items-center justify-between gap-[12px] mb-[16px]">
        <div class="flex items-center gap-[12px]">
          <Radio.Group
            class="shrink-0"
            :model-value="activeType"
            type="capsule"
            @change="handleTypeChange"
          >
            <Radio.Button label="builder">{{ t('构建镜像（Builder）') }}</Radio.Button>
            <Radio.Button label="runner">{{ t('运行镜像（Runner）') }}</Radio.Button>
          </Radio.Group>
          <Button
            data-testid="add-runtime-image-btn"
            theme="primary"
            @click="openFormDialog(null)"
          >
            {{ t('添加基础镜像') }}
          </Button>
        </div>
        <Input
          v-model="searchKeyword"
          class="w-[360px]"
          clearable
          :placeholder="t('搜索镜像仓库地址或描述')"
        >
          <template #suffix><Search class="text-[16px] text-[#979ba5] mr-[6px] mt-[2px]" /></template>
        </Input>
      </div>

      <Table
        v-bkloading="{ loading: isLoading, zIndex: 8 }"
        class="flex-1"
        :data="tableData"
        :row-config="{ isHover: true, isCurrent: true }"
      >
        <template #empty>
          <TableException
            :type="curExceptionType"
            @clear="searchKeyword = ''"
            @refresh="fetchRuntimeImages"
          />
        </template>
        <TableColumn
          field="name"
          :label="t('镜像仓库地址')"
          min-width="260"
          show-overflow="tooltip"
        >
          <template #default="{ row }: { row: PlatRuntimeImageOutput }">
            <span class="font-mono text-[#313238]">{{ row.name || '--' }}</span>
          </template>
        </TableColumn>
        <TableColumn
          field="description"
          :label="t('描述')"
          min-width="200"
          show-overflow="tooltip"
        >
          <template #default="{ row }: { row: PlatRuntimeImageOutput }">{{ row.description || '--' }}</template>
        </TableColumn>
        <TableColumn
          field="tagCount"
          :label="t('Tag 数量')"
          width="100"
        />
        <TableColumn
          :label="t('同步状态')"
          width="160"
        >
          <template #default="{ row }: { row: PlatRuntimeImageOutput }">
            <div class="inline-flex items-center gap-[6px]">
              <Tag
                size="small"
                :theme="statusInfo(row).theme"
              >
                {{ statusInfo(row).label }}
              </Tag>
              <span
                v-if="row.snapshotStatus?.lastError"
                v-bk-tooltips="{ content: row.snapshotStatus.lastError }"
                class="text-[12px] text-[#ea3636] cursor-help"
              >
                {{ t('失败原因') }}
              </span>
            </div>
          </template>
        </TableColumn>
        <TableColumn
          :label="t('最近同步时间')"
          width="180"
        >
          <template #default="{ row }: { row: PlatRuntimeImageOutput }">
            {{ row.snapshotStatus?.lastRefreshedAt ? formatDateString(row.snapshotStatus.lastRefreshedAt) : '--' }}
          </template>
        </TableColumn>
        <TableColumn
          :label="t('操作')"
          width="220"
        >
          <template #default="{ row }: { row: PlatRuntimeImageOutput }">
            <div class="flex items-center gap-[12px]">
              <Button
                text
                theme="primary"
                @click="((sortingImage = row), (isShowTagDrawer = true))"
              >
                {{ t('Tag 排序') }}
              </Button>
              <Button
                :loading="syncingImageId === row.id"
                text
                theme="primary"
                @click="handleSyncRow(row)"
              >
                {{ t('同步 Tag') }}
              </Button>
              <Button
                text
                theme="primary"
                @click="openFormDialog(row)"
              >
                {{ t('编辑描述') }}
              </Button>
            </div>
          </template>
        </TableColumn>
      </Table>
    </div>

    <Dialog
      v-model:is-show="isShowFormDialog"
      :close-icon="!isSubmitting"
      :esc-close="!isSubmitting"
      :quick-close="false"
      :width="editingImage ? 480 : 560"
    >
      <template #header>
        <DividerHeader
          class="pr-[24px]"
          :show-divider="Boolean(editingImage?.name)"
          :title="editingImage ? t('编辑描述') : t('添加基础镜像')"
          :title-size="20"
        >
          <span
            v-if="editingImage?.name"
            class="truncate text-[#979ba5]"
            :title="editingImage.name"
          >
            {{ editingImage.name }}
          </span>
        </DividerHeader>
      </template>
      <Alert
        v-if="!editingImage"
        class="mb-[16px]"
        theme="info"
        :title="t('添加前将校验远端仓库可达且存在可用 Tag；基础镜像添加后不支持删除，请确认仓库地址无误。')"
      />
      <Form
        ref="formRef"
        form-type="vertical"
        :model="formData"
        :rules="formRules"
      >
        <template v-if="!editingImage">
          <Form.FormItem
            :label="t('镜像类型')"
            property="type"
            required
          >
            <Radio.Group v-model="formData.type">
              <Radio label="builder">{{ t('构建镜像（Builder）') }}</Radio>
              <Radio label="runner">{{ t('运行镜像（Runner）') }}</Radio>
            </Radio.Group>
          </Form.FormItem>
          <Form.FormItem
            :label="t('镜像仓库地址')"
            property="name"
            required
          >
            <Input
              v-model.trim="formData.name"
              data-testid="repo-name-input"
              :placeholder="t('不含 tag 的仓库地址，如 mirrors.example.com/bkms/python')"
            />
          </Form.FormItem>
        </template>
        <Form.FormItem
          class="!mb-[8px]"
          :label="t('描述')"
          property="description"
        >
          <Input
            v-model="formData.description"
            :maxlength="512"
            :placeholder="editingImage ? t('留空则清空描述') : t('选填')"
            :rows="editingImage ? 4 : 3"
            show-word-limit
            type="textarea"
          />
        </Form.FormItem>
      </Form>
      <template #footer>
        <Button
          class="mr-[8px]"
          data-testid="submit-image-btn"
          :loading="isSubmitting"
          theme="primary"
          @click="handleSubmitForm"
        >
          {{ editingImage ? t('保存') : isSubmitting ? t('校验并同步中...') : t('确定') }}
        </Button>
        <Button
          :disabled="isSubmitting"
          @click="isShowFormDialog = false"
        >
          {{ t('取消') }}
        </Button>
      </template>
    </Dialog>

    <TagSortSideslider
      v-model:is-show="isShowTagDrawer"
      :image="sortingImage"
      @updated="fetchRuntimeImages"
    />
  </div>
</template>

<script lang="ts" setup>
  import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Alert, Button, Dialog, Form, Input, Message, Radio, Tag } from 'bkui-vue';
  import { Search } from 'bkui-vue/lib/icon';
  import { debounce } from 'lodash-es';
  import { useI18n } from 'vue-i18n';
  import { PlatmgtService } from '~/api/modules/v1';
  import DividerHeader from '~/components/divider-header.vue';
  import TableException from '~/components/table-exception.vue';
  import useTableEmpty from '~/composables/use-table-empty';
  import useTime from '~/composables/use-time';

  import TagSortSideslider from './components/tag-sort-sideslider.vue';

  import type { PlatRuntimeImageOutput } from '~/@types/v1/platmgt';

  const { t } = useI18n();
  const { formatDateString } = useTime();

  const activeType = ref<'builder' | 'runner'>('builder');
  const searchKeyword = ref('');
  const isLoading = ref(false);
  const tableData = ref<PlatRuntimeImageOutput[]>([]);
  const syncingImageId = ref('');
  const isShowFormDialog = ref(false);
  const isSubmitting = ref(false);
  const editingImage = ref<null | PlatRuntimeImageOutput>(null);
  const formRef = ref<InstanceType<typeof Form>>();
  const formData = reactive<{ description: string; name: string; type: 'builder' | 'runner' }>({
    type: 'builder',
    name: '',
    description: '',
  });
  const isShowTagDrawer = ref(false);
  const sortingImage = ref<null | PlatRuntimeImageOutput>(null);

  const { setTypeToError, clearErrorType, curExceptionType } = useTableEmpty({ filters: searchKeyword });

  const formRules = computed(() => ({
    ...(editingImage.value
      ? {}
      : {
          name: [
            { required: true, message: t('请输入镜像仓库地址'), trigger: 'blur' },
            {
              validator: (v: string) => {
                const s = v.trim();
                return Boolean(s) && !/\s/.test(s) && !s.includes('@') && !(s.split('/').pop() ?? '').includes(':');
              },
              message: t('镜像仓库地址不能包含 :tag、@digest 或空白字符'),
              trigger: 'blur',
            },
          ],
        }),
    description: [
      { validator: (v: string) => v.length <= 512, message: t('描述不能超过 512 个字符'), trigger: 'blur' },
    ],
  }));

  let fetchSeq = 0;

  async function fetchRuntimeImages() {
    const seq = ++fetchSeq;
    isLoading.value = true;
    clearErrorType();
    try {
      const keyword = searchKeyword.value.trim();
      const data =
        (await PlatmgtService.listPlatRuntimeImages(
          { type: activeType.value, ...(keyword ? { keyword } : {}) },
          { validateCode: false },
        )) ?? [];
      if (seq === fetchSeq) tableData.value = data;
    } catch (err) {
      if (seq !== fetchSeq) return;
      console.error(err);
      setTypeToError();
      tableData.value = [];
    } finally {
      if (seq === fetchSeq) isLoading.value = false;
    }
  }

  function statusInfo(row: PlatRuntimeImageOutput): { label: string; theme?: 'danger' | 'info' | 'success' } {
    const status = row.snapshotStatus?.refreshStatus;
    if (status === 'refreshing') return { label: t('同步中'), theme: 'info' };
    if (status === 'detail_syncing') return { label: t('详情同步中'), theme: 'info' };
    if (row.snapshotStatus?.lastError) return { label: t('同步异常'), theme: 'danger' };
    if (!row.snapshotStatus?.lastRefreshedAt) return { label: t('未同步') };
    return { label: t('已同步'), theme: 'success' };
  }

  const debouncedFetch = debounce(fetchRuntimeImages, 300);
  watch(searchKeyword, () => debouncedFetch());
  onBeforeUnmount(() => debouncedFetch.cancel());

  async function handleSubmitForm() {
    if (isSubmitting.value || !(await formRef.value?.validate().catch(() => false))) return;
    isSubmitting.value = true;
    try {
      if (editingImage.value?.id) {
        await PlatmgtService.updatePlatRuntimeImage(
          { imageID: editingImage.value.id, description: formData.description },
          { validateCode: false },
        );
        Message({ message: t('保存成功'), theme: 'success' });
      } else {
        const created = await PlatmgtService.createPlatRuntimeImage(
          { type: formData.type, name: formData.name.trim(), description: formData.description },
          { validateCode: false },
        );
        Message({ message: t('添加成功，已同步 {0} 个 Tag', [created?.tagCount ?? 0]), theme: 'success' });
        if (created?.type === 'builder' || created?.type === 'runner') activeType.value = created.type;
      }
      isShowFormDialog.value = false;
      await fetchRuntimeImages();
    } catch (err) {
      console.error(err);
    } finally {
      isSubmitting.value = false;
    }
  }

  async function handleSyncRow(row: PlatRuntimeImageOutput) {
    if (!row.id || syncingImageId.value) return;
    syncingImageId.value = row.id;
    try {
      const res = await PlatmgtService.syncPlatRuntimeImage({ imageID: row.id }, { validateCode: false });
      Message({
        message:
          res?.status === 'refreshing'
            ? t('该镜像正在同步中，请稍后刷新查看')
            : t('同步完成：新增 {0} 个，移除 {1} 个', [res?.addedTagCnt ?? 0, res?.removedTagCnt ?? 0]),
        theme: 'success',
      });
    } catch (err) {
      console.error(err);
    } finally {
      syncingImageId.value = '';
      await fetchRuntimeImages();
    }
  }

  function handleTypeChange(nextType: boolean | number | string) {
    if (nextType !== 'builder' && nextType !== 'runner') return;
    debouncedFetch.cancel();
    activeType.value = nextType;
    fetchRuntimeImages();
  }

  function openFormDialog(row: null | PlatRuntimeImageOutput) {
    editingImage.value = row;
    formData.type = activeType.value;
    formData.name = row?.name ?? '';
    formData.description = row?.description ?? '';
    formRef.value?.clearValidate();
    isShowFormDialog.value = true;
  }

  onMounted(fetchRuntimeImages);
</script>
