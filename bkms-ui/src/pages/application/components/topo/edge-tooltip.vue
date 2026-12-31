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
  <Transition name="edge-tooltip-fade">
    <div
      v-if="visible"
      :class="[
        'w-max max-w-[400px] absolute translate-y-[-50%] z-100',
        placement === 'right' ? 'translate-x-[12px]' : 'translate-x-[calc(-100%-12px)]',
      ]"
      :style="{ left: `${x}px`, top: `${y}px` }"
      @pointerenter="emit('pointerenter')"
      @pointerleave="emit('pointerleave')"
    >
      <div
        class="bkms-bg-card rounded-bkms-overlay shadow-[0_2px_12px_0_var(--bkms-shadow-popover)] py-[12px] px-[16px] text-[12px] leading-[20px] bkms-text-body break-words"
      >
        <template v-if="hiddenNodes?.length">
          <div class="mb-[6px]">{{ $t('已隐藏中间节点') }}：</div>
          <div class="flex flex-col gap-[4px]">
            <Tag
              v-for="item in hiddenNodes"
              :key="item.id || `${item.kind}-${item.name}`"
              class="w-fit max-w-full h-[auto] break-all"
            >
              {{ [item.kind, item.name].filter(Boolean).join(' / ') }}
            </Tag>
          </div>
        </template>
        <template v-else>
          <div>{{ `${$t('关系')}：${relation}` }}</div>
          <template v-if="reason">
            <div class="flex">
              <div class="shrink-0">{{ $t('原因') }}：</div>
              <div class="flex-1 min-w-0 flex flex-col gap-[8px]">
                <span class="whitespace-normal break-words">{{ reason.summary }}</span>
                <Tag
                  v-if="reason.type"
                  class="w-fit max-w-full h-[auto] break-all"
                  >{{ `type：${reason.type}` }}</Tag
                >
                <Tag
                  v-if="reason.sourceFieldPath"
                  class="w-fit max-w-full h-[auto] break-all"
                  >{{ `from：${reason.sourceFieldPath}` }}</Tag
                >
                <Tag
                  v-if="reason.targetFieldPath"
                  class="w-fit max-w-full h-[auto] break-all"
                  >{{ `to：${reason.targetFieldPath}` }}</Tag
                >
              </div>
            </div>
          </template>
        </template>
      </div>
      <div
        :class="[
          'absolute top-1/2 -translate-y-1/2 w-0 h-0 border-t-[6px] border-t-transparent border-b-[6px] border-b-transparent',
          placement === 'right'
            ? 'left-[-5px] border-r-[6px] border-r-bkms-neutral-10 drop-shadow-[-2px_0_2px_var(--bkms-shadow-card)]'
            : 'right-[-5px] border-l-[6px] border-l-bkms-neutral-10 drop-shadow-[2px_0_2px_var(--bkms-shadow-card)]',
        ]"
      />
    </div>
  </Transition>
</template>

<script lang="ts" setup>
  import { Tag } from 'bkui-vue';
  import { EdgeReason } from '~/@types/topology';

  import type { HiddenAncestor } from './utils/effective-topology';

  const emit = defineEmits<{
    pointerenter: [];
    pointerleave: [];
  }>();

  withDefaults(
    defineProps<{
      hiddenNodes?: HiddenAncestor[];
      placement?: 'left' | 'right';
      reason?: EdgeReason;
      relation: string;
      visible: boolean;
      x: number;
      y: number;
    }>(),
    {
      placement: 'left',
    },
  );
</script>

<style scoped>
  .edge-tooltip-fade-enter-active,
  .edge-tooltip-fade-leave-active {
    transition: opacity 0.15s ease;
  }

  .edge-tooltip-fade-enter-from,
  .edge-tooltip-fade-leave-to {
    opacity: 0;
  }

  .edge-tooltip-fade-leave-active {
    pointer-events: none;
  }

  :deep(.bk-tag-text) {
    overflow: auto;
    text-overflow: initial;
    white-space: normal;
  }
</style>
