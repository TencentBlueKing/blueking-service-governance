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
  <div class="text-left text-[14px] leading-[22px] bkms-text-body">
    <div class="mb-[16px] bkms-bg-page px-[16px] py-[12px]">
      <template
        v-for="(part, index) in impactParts"
        :key="index"
      >
        <strong
          v-if="part.bold"
          class="font-bold bkms-text-title"
          >{{ part.text }}</strong
        >
        <template v-else>{{ part.text }}</template>
      </template>
    </div>

    <div class="overflow-hidden rounded-bkms-control border border-solid bkms-line-light">
      <div :class="[RESULT_GRID, 'bg-bkms-neutral-6 py-[6px] bkms-text-title']">
        <!-- 启用失败详情只含失败项时不展示「启用成功：0」，避免统计失真 -->
        <span v-if="summaryMode === 'failuresOnly'"
          >{{ translate('关联项目') }}：{{ failedLabel }}：<span class="text-bkms-danger-2">{{
            failedCount
          }}</span></span
        >
        <span v-else
          >{{ translate('关联项目') }}：{{ successLabel }}：<span class="text-bkms-success-2">{{ successCount }}</span
          ><span class="ml-[8px]"
            >{{ failedLabel }}：<span class="text-bkms-danger-2">{{ failedCount }}</span></span
          ></span
        >
      </div>
      <div class="max-h-[240px] overflow-y-auto">
        <div
          v-for="item in sortedResults"
          :key="`${item.system}-${item.id}`"
          :class="[RESULT_GRID, 'items-center py-[8px] text-[12px] leading-[20px] even:bkms-bg-subtle']"
        >
          <div class="min-w-0">
            <div class="bkms-text-title">
              {{ SYSTEM_LABEL[item.system] }}
            </div>
            <div class="flex min-w-0">
              <span
                v-if="item.reason === 'notFound'"
                class="min-w-0 truncate bkms-text-secondary"
              >
                {{ item.name || item.id }}
              </span>
              <span
                v-else
                class="inline-flex max-w-full min-w-0 cursor-pointer items-center bkms-text-secondary hover:bkms-text-brand"
                @click="item.id && emit('openLink', item.system, item.id)"
              >
                <span class="truncate">{{ item.name || item.id }}</span>
                <Share class="ml-[4px] shrink-0 bkms-text-brand" />
              </span>
            </div>
          </div>
          <FailStatus
            :detail="item.detail || ''"
            :label="statusText(item)"
            :reason-text="item.success ? '' : FAIL_REASON_TEXT[item.reason || 'unknown']"
            :request-line="!item.success && item.requestID ? translate('请求 ID：{0}', [item.requestID]) : ''"
            :success="!!item.success"
            :translate="translate"
          />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, defineComponent, h } from 'vue';
  import type { PropType } from 'vue';

  import { Popover } from 'bkui-vue';
  import { Copy, Share } from 'bkui-vue/lib/icon';
  import { copyText } from '~/common/util';
  import StatusDotIcon from '~/components/status-dot-icon.vue';

  import {
    type LinkedSystem,
    type LinkedSystemResultItem,
    type TranslateFn,
    getFailReasonTexts,
    getSystemLabels,
  } from './linked-system';

  export type { LinkedSystemResultItem } from './linked-system';

  interface Props {
    isEnableAction: boolean;
    results: LinkedSystemResultItem[];
    /** full：展示成功/失败计数；failuresOnly：启用失败详情只含失败项时使用 */
    summaryMode?: 'failuresOnly' | 'full';
    /** InfoBox 会 createApp 独立挂载，用不了全局 i18n，由调用方传入 t */
    translate: TranslateFn;
  }

  const props = withDefaults(defineProps<Props>(), { summaryMode: 'full' });
  const emit = defineEmits<{
    openLink: [system: LinkedSystem, id: string];
  }>();

  const RESULT_GRID = 'grid grid-cols-[minmax(0,1fr)_120px] gap-x-[16px] px-[16px]';

  const SYSTEM_LABEL = computed(() => getSystemLabels(props.translate));
  const FAIL_REASON_TEXT = computed(() => getFailReasonTexts(props.translate));

  const successCount = computed(() => props.results.filter(item => item.success).length);
  const failedCount = computed(() => props.results.length - successCount.value);
  const successLabel = computed(() =>
    props.isEnableAction ? props.translate('启用成功') : props.translate('停用成功'),
  );
  const failedLabel = computed(() =>
    props.isEnableAction ? props.translate('启用失败') : props.translate('停用失败'),
  );
  const sortedResults = computed(() => [...props.results].sort((a, b) => Number(a.success) - Number(b.success)));

  // InfoBox 独立应用里用不了 i18n-t，只能拆开译文再插入加粗片段。
  // 约定：传给 t() 的 values 必须是字面量 '{0}'/'{1}'，译文需原样保留这些占位符，再 split 插入加粗。
  const impactParts = computed(() => {
    const stayEnabled = props.translate('保持启用');
    const handleFailed = props.isEnableAction
      ? props.translate('先到对应平台处理失败项目')
      : props.translate('到对应平台手动停用');
    const hasSuccess = props.summaryMode !== 'failuresOnly' && successCount.value > 0;
    const highlights = props.isEnableAction
      ? hasSuccess
        ? [stayEnabled, handleFailed]
        : [handleFailed]
      : [stayEnabled, handleFailed];
    const sentence = props.isEnableAction
      ? hasSuccess
        ? props.translate('启用成功的项目{0}。启用失败的项目请{1}，再重新启用空间。', ['{0}', '{1}'])
        : props.translate('启用失败的项目请{0}，再重新启用空间。', ['{0}'])
      : props.translate('停用失败的项目{0}，可以{1}。', ['{0}', '{1}']);
    return sentence.split(/(\{[01]\})/).map(part => {
      const index = ['{0}', '{1}'].indexOf(part);
      return index < 0 ? { text: part, bold: false } : { text: highlights[index], bold: true };
    });
  });

  function statusText(item: LinkedSystemResultItem) {
    if (item.success) return props.isEnableAction ? props.translate('启用成功') : props.translate('停用成功');
    return props.isEnableAction ? props.translate('启用失败') : props.translate('停用失败');
  }

  // bkTooltips 会把内容转成 innerHTML，按钮点击会丢；失败详情用 Popover，复制按钮才能点
  const FailStatus = defineComponent({
    name: 'LinkedSystemResourceFailStatus',
    props: {
      label: { type: String, required: true },
      success: { type: Boolean, required: true },
      reasonText: { type: String, default: '' },
      detail: { type: String, default: '' },
      requestLine: { type: String, default: '' },
      translate: { type: Function as PropType<TranslateFn>, required: true },
    },
    setup(failProps) {
      function renderStatus() {
        return h('span', { class: 'inline-flex items-center bkms-text-body' }, [
          h(StatusDotIcon, { icon: failProps.success ? 'normal' : 'abnormal' }),
          h(
            'span',
            { class: failProps.success ? '' : 'border-b border-dashed border-b-bkms-neutral-3 cursor-pointer' },
            failProps.label,
          ),
        ]);
      }
      return () => {
        if (failProps.success || !failProps.reasonText) return renderStatus();
        const copyValue = [failProps.reasonText, failProps.detail, failProps.requestLine].filter(Boolean).join('\n');
        return h(
          Popover,
          { placement: 'top', theme: 'popover-dark-translucent', width: 360 },
          {
            default: renderStatus,
            content: () =>
              h('div', { class: 'relative break-all whitespace-pre-wrap pr-[24px] leading-[20px]' }, [
                h('div', failProps.reasonText),
                failProps.detail && h('div', { class: 'mt-[4px] text-bkms-navy-5' }, failProps.detail),
                failProps.requestLine && h('div', { class: 'mt-[4px] text-bkms-navy-5' }, failProps.requestLine),
                h(Copy, {
                  class:
                    'absolute right-0 top-[2px] cursor-pointer text-[14px] text-bkms-navy-5 hover:bkms-text-inverse',
                  title: failProps.translate('复制'),
                  onClick: (event: Event) => {
                    event.stopPropagation();
                    copyText(copyValue);
                  },
                }),
              ]),
          },
        );
      };
    },
  });
</script>
