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
  <!-- 统一 4 列紧凑网格保证三张卡片垂直对齐；空间管理第 4 项「成员与角色管理」跟在删除空间后面，不换行 -->
  <div
    class="grid grid-cols-4 gap-x-[12px] gap-y-[10px]"
    :class="containerClass"
  >
    <div
      v-for="item in items"
      :key="item.key"
      class="perm-item-row flex items-center gap-[4px] min-w-0 h-[22px]"
    >
      <span
        v-bk-tooltips="{
          content: cannotSelectTip(item),
          disabled: !cannotSelectTip(item),
        }"
        class="perm-item-check-wrap inline-flex shrink-0"
        :class="{ 'is-locked': Boolean(cannotSelectTip(item)) && !isSelectedDisabled(item) }"
      >
        <Checkbox
          class="perm-item-check"
          :disabled="item.isBase || item.isAdminOnly || (Boolean(item.disabledReason) && !isSelectedDisabled(item))"
          :model-value="item.isAdminOnly ? false : selectedKeys.includes(item.key)"
          @change="(checked: boolean) => emits('toggle', item.key, checked)"
        />
      </span>
      <UnderLineTips
        v-if="item.helpTooltip"
        class="perm-item-label text-[12px] leading-[18px] pb-[1px] truncate"
        :class="labelClass(item)"
        :description="item.helpTooltip"
        ext-cls="whitespace-pre-line"
        @click="handleLabelClick(item)"
      >
        {{ $t(item.title) }}
      </UnderLineTips>
      <span
        v-else
        class="perm-item-label text-[12px] leading-[18px] pb-[1px] truncate"
        :class="labelClass(item)"
        @click="handleLabelClick(item)"
      >
        {{ $t(item.title) }}
      </span>
      <Tag
        v-if="item.isBase"
        class="shrink-0"
        size="small"
      >
        {{ $t('必选') }}
      </Tag>
      <Tag
        v-else-if="item.isAdminOnly"
        class="shrink-0"
        size="small"
      >
        {{ $t('仅管理员') }}
      </Tag>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { Checkbox, Tag } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import UnderLineTips from '~/components/under-line-tips.vue';

  /** 权限选择项：展示名、禁用/管理员/基础权限标记与说明 Tooltip */
  export interface PickerItem {
    disabledReason: string;
    helpTooltip: string;
    isAdminOnly: boolean;
    isBase: boolean;
    key: string;
    title: string;
  }

  const props = withDefaults(
    defineProps<{
      containerClass?: string;
      items: PickerItem[];
      selectedKeys: string[];
    }>(),
    {
      containerClass: 'px-[16px] py-[12px]',
    },
  );

  const emits = defineEmits<{
    toggle: [key: string, checked: boolean];
  }>();

  const { t } = useI18n();

  /** 禁用 checkbox 悬停时只说明不能勾选的原因，权限说明仍挂在名称上 */
  function cannotSelectTip(item: PickerItem): string {
    if (item.isAdminOnly) {
      return t('仅内置「管理员」角色可用，自定义角色不支持授予');
    }
    if (item.isBase) {
      return t('基础查看权限，默认必选且不可取消');
    }
    if (!item.disabledReason) return '';
    if (isSelectedDisabled(item)) {
      return t('{reason}；当前已授予，取消勾选后将移除', { reason: t(item.disabledReason) });
    }
    return t(item.disabledReason);
  }

  /** 点击权限名称时切换勾选状态；历史已授予但被禁用的项允许取消 */
  function handleLabelClick(item: PickerItem) {
    if (item.isBase || item.isAdminOnly) return;
    const selected = props.selectedKeys.includes(item.key);
    if (item.disabledReason && !selected) return;
    emits('toggle', item.key, !selected);
  }

  /** 历史已授予、但当前范围下被禁用的权限：展示为已勾选，允许用户显式取消 */
  function isSelectedDisabled(item: PickerItem): boolean {
    return Boolean(item.disabledReason) && props.selectedKeys.includes(item.key);
  }

  /** 根据权限状态计算名称文案样式类 */
  function labelClass(item: PickerItem) {
    if (item.isAdminOnly) return 'bkms-text-disabled cursor-not-allowed';
    if (item.disabledReason) {
      return ['bkms-text-disabled', isSelectedDisabled(item) ? 'cursor-pointer' : 'cursor-not-allowed'];
    }
    return ['bkms-text-body', item.isBase ? 'cursor-default' : 'cursor-pointer'];
  }
</script>

<style lang="postcss" scoped>
  .perm-item-check {
    margin-left: 0;
  }

  .perm-item-check :deep(.bk-checkbox-label) {
    display: none;
  }

  /* 禁用 checkbox 自身不接收鼠标事件，悬停落到外层才能弹出不能勾选的原因 */
  .perm-item-check-wrap.is-locked {
    cursor: not-allowed;
  }

  .perm-item-check-wrap.is-locked .perm-item-check {
    pointer-events: none;
  }
</style>
