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
  <Sideslider
    v-model:is-show="isShow"
    quick-close
    render-directive="if"
    :width="820"
  >
    <template #header>
      <DividerHeader
        class="pr-[24px] w-full"
        :show-divider="Boolean(props.image?.name)"
        :title="t('Tag 列表')"
        :title-size="16"
      >
        <template v-if="props.image?.name">
          <div class="flex items-center min-w-0">
            <span
              class="truncate"
              :title="props.image.name"
            >
              {{ props.image.name }}
            </span>
            <Tag
              v-if="!isLoading && curExceptionType !== 'error'"
              class="ml-[8px] shrink-0"
              size="small"
            >
              {{ t('共 {0} 个 Tag', [tags.length]) }}
            </Tag>
          </div>
        </template>
      </DividerHeader>
    </template>

    <div
      v-bkloading="{ loading: isLoading, zIndex: 8 }"
      class="flex h-[calc(100vh-52px)] flex-col px-[24px] py-[16px] overflow-hidden"
    >
      <div class="flex items-center justify-between gap-[12px] mb-[12px] shrink-0">
        <Input
          v-model="keyword"
          class="w-[280px]"
          clearable
          data-testid="tag-search-input"
          :placeholder="t('搜索 Tag 名称')"
        >
          <template #suffix><Search class="text-[16px] bkms-text-secondary mr-[6px]" /></template>
        </Input>
        <Button
          data-testid="sync-tags-btn"
          :disabled="isLoading || syncing"
          :loading="syncing"
          @click="props.image && emit('sync', props.image)"
        >
          {{ t('同步 Tag') }}
        </Button>
      </div>

      <div class="flex-1 min-h-0">
        <Table
          auto-resize
          class="h-full"
          :data="displayedTags"
          height="100%"
          :row-config="{ isHover: true }"
          sync-resize
        >
          <template #empty>
            <TableException
              v-if="!isLoading"
              :type="curExceptionType"
              @clear="keyword = ''"
              @refresh="fetchTags"
            />
          </template>
          <TableColumn
            field="tag"
            :label="t('Tag 名称')"
            :min-width="240"
            show-overflow="tooltip"
          >
            <template #default="{ row }: { row: RuntimeImageTagOutputObj }">
              <div
                class="flex items-center min-w-0"
                :data-testid="`tag-row-${row.tag}`"
              >
                <span class="font-mono truncate">{{ row.tag }}</span>
                <Tag
                  v-if="row.tag === tags[0]?.tag"
                  class="ml-[8px] shrink-0"
                  size="small"
                  theme="info"
                >
                  {{ t('默认选中') }}
                </Tag>
              </div>
            </template>
          </TableColumn>
          <TableColumn
            field="size"
            :label="t('镜像大小')"
            :width="130"
          >
            <template #default="{ row }: { row: RuntimeImageTagOutputObj }">
              {{ Number(row.size) ? formatSize(Number(row.size)) : '--' }}
            </template>
          </TableColumn>
          <TableColumn
            field="builtAt"
            :label="t('构建时间')"
            :width="180"
          >
            <template #default="{ row }: { row: RuntimeImageTagOutputObj }">
              {{ row.builtAt ? formatDateString(row.builtAt) : '--' }}
            </template>
          </TableColumn>
        </Table>
      </div>
    </div>
  </Sideslider>
</template>

<script lang="ts" setup>
  import { computed, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Button, Input, Sideslider, Tag } from 'bkui-vue';
  import { Search } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { PlatmgtService } from '~/api/modules/v1';
  import { formatSize } from '~/common/util';
  import DividerHeader from '~/components/divider-header.vue';
  import TableException from '~/components/table-exception.vue';
  import useTableEmpty from '~/composables/use-table-empty';
  import useTime from '~/composables/use-time';

  import type { PlatRuntimeImageOutput, RuntimeImageTagOutputObj } from '~/@types/v1/platmgt';

  const props = defineProps<{ image: null | PlatRuntimeImageOutput; syncing: boolean }>();
  const emit = defineEmits<{ sync: [image: PlatRuntimeImageOutput] }>();
  const { t } = useI18n();
  const { formatDateString } = useTime();
  const isShow = defineModel<boolean>('isShow');
  const isLoading = ref(false);
  const keyword = ref('');
  const tags = ref<RuntimeImageTagOutputObj[]>([]);
  const { setTypeToError, clearErrorType, curExceptionType } = useTableEmpty({
    filters: computed(() => keyword.value.trim()),
  });

  // 保留服务端的自然降序，搜索不改变构建页默认选中的首项
  const displayedTags = computed(() => {
    const q = keyword.value.trim().toLowerCase();
    return q ? tags.value.filter(item => item.tag?.toLowerCase().includes(q)) : tags.value;
  });

  let fetchSeq = 0;

  async function fetchTags() {
    const targetId = props.image?.id;
    if (!targetId || !isShow.value) return;

    // 抽屉快速切换时，旧请求不得覆盖新镜像的列表
    const seq = ++fetchSeq;
    isLoading.value = true;
    clearErrorType();
    try {
      const res = await PlatmgtService.listPlatRuntimeImageTags({ imageID: targetId }, { validateCode: false });
      if (seq === fetchSeq) tags.value = res?.results ?? [];
    } catch (err) {
      // 查询异常和没有 Tag 是两种状态，失败时提供重试而不是引导重新同步
      if (seq !== fetchSeq) return;

      console.error(err);
      tags.value = [];
      setTypeToError();
    } finally {
      if (seq === fetchSeq) isLoading.value = false;
    }
  }

  watch(
    [
      () => (isShow.value ? props.image?.id : undefined),
      () => props.syncing,
      () => props.image?.snapshotStatus?.lastDetailSyncedAt,
    ],
    ([id, syncing, detailTime], [previousID, wasSyncing, previousDetailTime]) => {
      // 关闭时使在途查询失效；重新打开时不沿用上一张镜像的搜索条件
      if (!id) {
        fetchSeq++;
        return;
      }

      if (id !== previousID) {
        keyword.value = '';
        tags.value = [];
        fetchTags();
        return;
      }

      // 同步结束后重读快照并保留搜索条件，兼容两轮列表轮询之间已完成的详情任务
      if (!syncing && (wasSyncing || detailTime !== previousDetailTime)) fetchTags();
    },
    { immediate: true },
  );
</script>
