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
  <div class="flex w-[280px] shrink-0 flex-col gap-[8px]">
    <div class="flex max-h-[320px] flex-1 flex-col gap-[8px] overflow-y-auto">
      <div
        v-for="(batch, index) in batches"
        :key="batch.key"
        :aria-pressed="batch.key === activeKey"
        class="group relative flex h-[56px] w-full shrink-0 cursor-pointer flex-col justify-center gap-[2px] border border-solid px-[12px] py-[8px] text-left outline-none transition-colors"
        :class="cardClass(batch)"
        :data-batch-key="batch.key"
        data-testid="batch-card"
        role="button"
        tabindex="0"
        @click="emit('select', batch.key)"
        @keydown.enter.prevent="emit('select', batch.key)"
        @keydown.space.prevent="emit('select', batch.key)"
      >
        <span class="flex min-w-0 items-center gap-[6px] pr-[20px]">
          <span class="truncate text-[12px] font-700 leading-[20px] text-bkms-neutral-1">
            {{ formatBatchCardTitle(batch, index, t) }}
          </span>
          <Tag
            v-if="isFullPercentBatch(batch)"
            class="shrink-0 !bg-bkms-brand-6 !text-bkms-brand-2"
            data-testid="batch-full-tag"
            size="small"
          >
            {{ t('全量') }}
          </Tag>
        </span>
        <!-- 第二行：有校验错误时用红色错误文案替换暂停说明，未修正前不可提交 -->
        <span
          v-if="errors[batch.key]"
          class="truncate text-[12px] leading-[20px] text-bkms-danger-2"
          data-testid="batch-card-error"
        >
          {{ errors[batch.key] }}
        </span>
        <span
          v-else
          class="truncate text-[12px] leading-[20px] text-bkms-neutral-3"
        >
          {{ formatBatchPauseText(batch, t) }}
        </span>

        <!-- 删除入口：仅 hover 时出现，默认与选中态均隐藏；至少保留一个批次 -->
        <Button
          v-if="!readonly && batches.length > 1"
          :aria-label="t('删除')"
          class="pointer-events-none absolute right-[12px] top-[18px] flex h-[20px] w-[20px] items-center justify-center rounded-bkms-tag text-[14px] text-bkms-neutral-3 opacity-0 transition-opacity group-hover:pointer-events-auto group-hover:opacity-100 hover:bg-bkms-neutral-6 hover:text-bkms-danger-2"
          data-testid="batch-remove"
          text
          :title="t('删除')"
          type="button"
          @click.stop="emit('remove', batch.key)"
        >
          <Del />
        </Button>
      </div>
    </div>

    <Button
      v-if="!readonly"
      v-bk-tooltips="{
        content: t('已达 100%，不能添加后续批次'),
        disabled: !hasFullPercentBatch,
      }"
      class="flex h-[32px] w-full shrink-0 items-center justify-center rounded-bkms-control border border-dashed text-[14px] leading-[20px] transition-colors"
      :class="
        hasFullPercentBatch
          ? 'border-bkms-neutral-5 bg-bkms-neutral-8 text-bkms-navy-5'
          : 'border-bkms-navy-5 bkms-bg-card text-bkms-brand-2 hover:border-bkms-brand-2 hover:bg-bkms-brand-7'
      "
      :disabled="hasFullPercentBatch"
      @click="emit('add')"
    >
      <i class="bkms-icon bkms-icon-jiahao mr-[2px] text-[16px]"></i>
      {{ t('发布批次') }}
    </Button>
    <div
      v-if="!readonly && !hasFullPercentBatch"
      class="text-[12px] leading-[20px] text-bkms-neutral-3"
      data-testid="full-percent-tip"
    >
      {{ t('最后一批完成后，剩余未更新的实例将自动更新。') }}
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { Button, Tag } from 'bkui-vue';
  import { Del } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';

  import { formatBatchCardTitle, formatBatchPauseText, PERCENT_TARGET_MAX } from '../utils';

  import type { StrategyBatchForm } from '../utils';

  interface Props {
    /** 当前选中的批次 key */
    activeKey: string;
    batches: StrategyBatchForm[];
    /** 批次行级错误，key 为批次 key */
    errors: Record<string, string>;
    /** 只读模式隐藏新增与删除入口 */
    readonly?: boolean;
  }

  const props = withDefaults(defineProps<Props>(), {
    readonly: false,
  });

  const emit = defineEmits<{
    add: [];
    remove: [key: string];
    select: [key: string];
  }>();

  const { t } = useI18n();

  /** 是否存在累计 100% 的批次；没有则提示最后一批完成后自动全量更新剩余实例 */
  const hasFullPercentBatch = computed(() =>
    props.batches.some(batch => batch.targetUnit === 'percent' && batch.targetValue === PERCENT_TARGET_MAX),
  );

  /** 卡片三态样式：默认白底、悬停浅灰底、选中浅蓝底带左侧色条；校验失败统一红框 */
  function cardClass(batch: StrategyBatchForm): string[] {
    const isActive = batch.key === props.activeKey;
    const isError = Boolean(props.errors[batch.key]);
    if (isActive) {
      return [
        'rounded-bkms-control bg-bkms-brand-7',
        isError ? 'border-bkms-danger-2' : 'border-bkms-brand-2',
        "before:absolute before:left-0 before:top-0 before:h-full before:w-[4px] before:rounded-l-bkms-control before:bg-bkms-brand-2 before:content-['']",
      ];
    }
    return [
      'rounded-bkms-control bkms-bg-card hover:bg-bkms-neutral-7',
      isError ? 'border-bkms-danger-2' : 'border-bkms-neutral-5',
    ];
  }

  /** 单个批次是否为累计 100% 的全量批次 */
  function isFullPercentBatch(batch: StrategyBatchForm): boolean {
    return batch.targetUnit === 'percent' && batch.targetValue === PERCENT_TARGET_MAX;
  }
</script>
