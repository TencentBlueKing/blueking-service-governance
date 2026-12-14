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
    :before-close="handleBeforeClose"
    quick-close
    render-directive="if"
    :width="820"
  >
    <template #header>
      <DividerHeader
        class="pr-[24px] w-full"
        :show-divider="Boolean(props.image?.name)"
        :title="t('Tag 管理与排序')"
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
              class="ml-[8px] shrink-0"
              size="small"
            >
              {{ t('共 {0} 个 Tag', [orderedTags.length]) }}
            </Tag>
          </div>
        </template>
      </DividerHeader>
    </template>

    <div
      v-bkloading="{ loading: isLoading, zIndex: 8 }"
      class="flex h-[calc(100vh-108px)] flex-col px-[24px] py-[16px] overflow-hidden"
    >
      <Alert
        class="mb-[12px] shrink-0"
        theme="info"
        :title="t('应用将按以下顺序展示并默认选中第 1 项；增量同步的新 Tag 默认按自然降序插到最前面。')"
      />

      <div class="flex items-center justify-between gap-[12px] mb-[12px] shrink-0">
        <div class="flex items-center gap-[8px] flex-1 min-w-0">
          <Input
            v-model="keyword"
            class="w-[280px]"
            clearable
            data-testid="tag-search-input"
            :placeholder="t('搜索 Tag 名称')"
          >
            <template #suffix><Search class="text-[16px] text-[#979ba5] mr-[6px]" /></template>
          </Input>
          <span
            v-if="isFiltered"
            class="text-[12px] text-[#979ba5]"
          >
            {{ t('过滤态已禁用拖拽，可点击「移至顶部」') }}
          </span>
        </div>
        <div class="flex items-center gap-[8px] shrink-0">
          <Button
            data-testid="sync-tags-btn"
            :disabled="isBusy"
            :loading="busyAction === 'sync'"
            @click="handleSyncTags"
          >
            {{ t('同步 Tag') }}
          </Button>
          <Button
            data-testid="reset-tag-order-btn"
            :disabled="!canReorder"
            :loading="busyAction === 'reset'"
            @click="handleResetOrder"
          >
            {{ t('按自然降序重排') }}
          </Button>
        </div>
      </div>

      <div class="flex-1 min-h-0 overflow-y-auto border border-[#dcdee5] rounded-[2px]">
        <table class="w-full border-collapse text-[12px]">
          <thead class="sticky top-0 z-[2] bg-[#fafbfd] text-[#313238] border-b border-[#dcdee5]">
            <tr class="h-[40px]">
              <th class="w-[72px] px-[12px] text-left font-medium">{{ t('排序') }}</th>
              <th class="px-[12px] text-left font-medium">{{ t('Tag 名称') }}</th>
              <th class="w-[110px] px-[12px] text-left font-medium">{{ t('镜像大小') }}</th>
              <th class="w-[170px] px-[12px] text-left font-medium">{{ t('构建时间') }}</th>
              <th class="w-[100px] px-[12px] text-left font-medium">{{ t('操作') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="displayedTags.length === 0">
              <td
                class="py-[48px] text-center text-[#979ba5]"
                colspan="5"
              >
                {{ isFiltered ? t('未找到匹配的 Tag') : t('暂无同步到的 Tag，请先点击「同步 Tag」') }}
              </td>
            </tr>
            <tr
              v-for="item in displayedTags"
              :key="item.tag"
              :class="[
                'h-[42px] border-b border-[#f0f1f5] hover:bg-[#f5f7fa]',
                draggingTag === item.tag ? 'opacity-50 bg-[#f0f5ff]' : '',
                dragOverTag === item.tag && draggingTag !== item.tag
                  ? draggingIdx < item.fullIndex
                    ? 'border-b-2 border-b-[#3a84ff]'
                    : 'border-t-2 border-t-[#3a84ff]'
                  : '',
              ]"
              :data-testid="`tag-row-${item.tag}`"
              :draggable="canDrag"
              @dragend="resetDrag"
              @dragover.prevent="canDrag && draggingTag && (dragOverTag = item.tag!)"
              @dragstart="handleDragStart(item.tag!, $event)"
              @drop.prevent="handleDrop(item.tag!)"
            >
              <td class="px-[12px] text-[#63656e] whitespace-nowrap">
                <span
                  :class="[
                    'mr-[6px] select-none',
                    canDrag ? 'cursor-grab text-[#979ba5]' : 'cursor-not-allowed text-[#dcdee5]',
                  ]"
                >
                  ⋮⋮
                </span>
                {{ item.fullIndex + 1 }}
              </td>
              <td class="px-[12px] text-[#313238]">
                <span class="font-mono">{{ item.tag }}</span>
                <Tag
                  v-if="item.fullIndex === 0"
                  class="ml-[8px]"
                  size="small"
                  theme="info"
                >
                  {{ t('默认选中') }}
                </Tag>
              </td>
              <td class="px-[12px] text-[#63656e] whitespace-nowrap">
                {{ Number(item.size) ? formatSize(Number(item.size)) : '--' }}
              </td>
              <td class="px-[12px] text-[#63656e] whitespace-nowrap">
                {{ item.builtAt ? formatDateString(item.builtAt) : '--' }}
              </td>
              <td class="px-[12px] whitespace-nowrap">
                <Button
                  :data-testid="`move-top-${item.tag}`"
                  :disabled="item.fullIndex === 0 || !canReorder"
                  text
                  theme="primary"
                  @click="handleMoveToTop(item.tag!)"
                >
                  {{ t('移至顶部') }}
                </Button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <template #footer>
      <div class="flex items-center gap-[8px] px-[24px]">
        <Button
          data-testid="save-tag-order-btn"
          :disabled="!hasUnsavedChanges || isBusy"
          :loading="busyAction === 'save'"
          theme="primary"
          @click="handleSaveOrder"
        >
          {{ t('保存排序') }}
        </Button>
        <Button
          :disabled="Boolean(busyAction)"
          @click="handleCancel"
        >
          {{ t('取消') }}
        </Button>
      </div>
    </template>
  </Sideslider>
</template>

<script lang="ts" setup>
  import { computed, ref, watch } from 'vue';

  import { Alert, Button, InfoBox, Input, Message, Sideslider, Tag } from 'bkui-vue';
  import { Search } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { PlatmgtService } from '~/api/modules/v1';
  import { formatSize } from '~/common/util';
  import DividerHeader from '~/components/divider-header.vue';
  import useTime from '~/composables/use-time';

  import type { PlatRuntimeImageOutput, RuntimeImageTagOutputObj } from '~/@types/v1/platmgt';

  const props = withDefaults(defineProps<{ image?: null | PlatRuntimeImageOutput }>(), { image: null });
  const emit = defineEmits<{ updated: [] }>();
  const { t } = useI18n();
  const { formatDateString } = useTime();
  const isShow = defineModel<boolean>('isShow');

  const isLoading = ref(false);
  const busyAction = ref<'' | 'reset' | 'save' | 'sync'>('');
  const keyword = ref('');
  const orderedTags = ref<RuntimeImageTagOutputObj[]>([]);
  const savedOrder = ref<string[]>([]);
  const draggingTag = ref<null | string>(null);
  const dragOverTag = ref<null | string>(null);

  const draggingIdx = computed(() => orderedTags.value.findIndex(item => item.tag === draggingTag.value));
  const isFiltered = computed(() => keyword.value.trim().length > 0);

  // 请求返回会替换排序基线，在途期间禁止修改；搜索时仅允许置顶
  const isBusy = computed(() => isLoading.value || Boolean(busyAction.value));
  const canReorder = computed(() => !isBusy.value && orderedTags.value.length > 1);
  const canDrag = computed(() => canReorder.value && !isFiltered.value);
  const hasUnsavedChanges = computed(
    () =>
      orderedTags.value.length !== savedOrder.value.length ||
      orderedTags.value.some((item, idx) => item.tag !== savedOrder.value[idx]),
  );
  const displayedTags = computed(() => {
    const q = keyword.value.trim().toLowerCase();
    return orderedTags.value
      .map((item, fullIndex) => ({ ...item, fullIndex }))
      .filter(item => !q || (item.tag ?? '').toLowerCase().includes(q));
  });

  function applyServerTags(results?: RuntimeImageTagOutputObj[]) {
    const list = results ?? [];
    orderedTags.value = [...list];
    savedOrder.value = list.map(item => item.tag ?? '');
  }

  let fetchSeq = 0;

  async function fetchTags() {
    const targetId = props.image?.id;
    if (!targetId) return;
    const seq = ++fetchSeq;
    isLoading.value = true;
    try {
      const res = await PlatmgtService.listPlatRuntimeImageTags({ imageID: targetId }, { validateCode: false });
      if (seq === fetchSeq && props.image?.id === targetId) applyServerTags(res?.results);
    } catch (err) {
      if (seq === fetchSeq) applyServerTags([]);
      console.error(err);
    } finally {
      if (seq === fetchSeq) isLoading.value = false;
    }
  }

  watch(isShow, visible => {
    if (!visible) return;
    keyword.value = '';
    resetDrag();
    applyServerTags([]);
    fetchTags();
  });

  function confirmAction(title: string, subTitle: string, confirmText = t('确认')): Promise<boolean> {
    return new Promise(resolve => {
      InfoBox({
        title,
        subTitle,
        confirmText,
        cancelText: t('取消'),
        onConfirm: () => resolve(true),
        onClose: () => resolve(false),
      });
    });
  }

  async function handleBeforeClose(): Promise<boolean> {
    if (busyAction.value) return false;
    if (!hasUnsavedChanges.value) return true;
    return await confirmAction(t('确认离开当前抽屉？'), t('当前有未保存的 Tag 排序修改，关闭后将会丢失。'));
  }

  async function handleCancel() {
    if (await handleBeforeClose()) isShow.value = false;
  }

  function handleDragStart(tag: string, event: DragEvent) {
    if (!canDrag.value) {
      event.preventDefault();
      return;
    }
    draggingTag.value = tag;
    event.dataTransfer?.setData('text/plain', tag);
  }

  function handleDrop(targetTag: string) {
    if (canDrag.value && draggingTag.value && draggingTag.value !== targetTag) {
      const fromIdx = orderedTags.value.findIndex(item => item.tag === draggingTag.value);
      const toIdx = orderedTags.value.findIndex(item => item.tag === targetTag);
      if (fromIdx !== -1 && toIdx !== -1) {
        const next = [...orderedTags.value];
        next.splice(toIdx, 0, next.splice(fromIdx, 1)[0]);
        orderedTags.value = next;
      }
    }
    resetDrag();
  }

  function handleMoveToTop(tag: string) {
    // 即使点击事件比禁用状态的 DOM 更新更早到达，也不能覆盖在途请求
    if (!canReorder.value) return;

    const idx = orderedTags.value.findIndex(item => item.tag === tag);
    if (idx <= 0) return;
    const next = [...orderedTags.value];
    next.unshift(next.splice(idx, 1)[0]);
    orderedTags.value = next;
  }

  async function handleResetOrder() {
    if (!props.image?.id || !canReorder.value) return;
    if (!(await confirmAction(t('确认按自然降序重置排序？'), t('重置后将立即覆盖当前保存的顺序。'), t('确认重置')))) {
      return;
    }
    await submitOrder({ reset: true }, 'reset', t('已按自然降序重置排序'));
  }

  async function handleSaveOrder() {
    if (!props.image?.id || isBusy.value || !hasUnsavedChanges.value) return;
    await submitOrder({ tags: orderedTags.value.map(item => item.tag ?? '') }, 'save', t('排序已保存'));
  }

  async function handleSyncTags() {
    if (!props.image?.id || isBusy.value) return;
    if (
      hasUnsavedChanges.value &&
      !(await confirmAction(t('确认重新同步 Tag？'), t('当前未保存的本地调整将被覆盖。')))
    ) {
      return;
    }

    // 弹窗等待期间状态可能改变，发起请求前再次检查互斥条件
    if (isBusy.value) return;

    resetDrag();
    busyAction.value = 'sync';
    try {
      const res = await PlatmgtService.syncPlatRuntimeImage({ imageID: props.image.id }, { validateCode: false });
      Message({
        message:
          res?.status === 'refreshing'
            ? t('该镜像正在同步中，请稍后刷新查看')
            : t('同步完成：新增 {0} 个，移除 {1} 个', [res?.addedTagCnt ?? 0, res?.removedTagCnt ?? 0]),
        theme: 'success',
      });
      await fetchTags();
    } catch (err) {
      console.error(err);
    } finally {
      // 同步失败也会更新仓库的错误状态，通知列表重新读取
      busyAction.value = '';
      emit('updated');
    }
  }

  function resetDrag() {
    draggingTag.value = null;
    dragOverTag.value = null;
  }

  async function submitOrder(payload: { reset?: boolean; tags?: string[] }, action: 'reset' | 'save', msg: string) {
    // 重置需要等待确认框，提交前检查是否已有其他操作进行中
    if (!props.image?.id || isBusy.value) return;

    resetDrag();
    busyAction.value = action;
    try {
      const data = await PlatmgtService.savePlatRuntimeImageTagOrder(
        { imageID: props.image.id, ...payload },
        { validateCode: false },
      );
      applyServerTags(data?.results);
      Message({ message: msg, theme: 'success' });
      emit('updated');
    } catch (err) {
      console.error(err);
    } finally {
      busyAction.value = '';
    }
  }
</script>
