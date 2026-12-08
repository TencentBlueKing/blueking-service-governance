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
  <Popover
    :arrow="false"
    ext-cls="language-switcher-popover"
    placement="bottom"
    theme="light"
    trigger="hover"
  >
    <div
      class="language-switcher flex items-center justify-center w-[32px] h-[32px] mr-[8px] text-[18px] text-bkms-navy-4 cursor-pointer rounded-bkms-full hover:bkms-text-inverse hover:bg-[color-mix(in_srgb,var(--bkms-neutral-10)_10%,transparent)]"
    >
      <i :class="currentLanguageIcon" />
    </div>
    <template #content>
      <ul class="language-switcher-menu flex flex-col w-max p-0 m-0 bkms-text-body bkms-bg-card">
        <li
          v-for="item in languages"
          :key="item.id"
          :class="[
            'language-switcher-item flex items-center h-[32px] px-[12px] whitespace-nowrap cursor-pointer list-none hover:bkms-text-brand hover:bkms-bg-active',
            { 'bkms-text-brand bkms-bg-active': item.id === currentLanguage },
          ]"
          @click="switchLanguage(item.id)"
        >
          <i :class="['language-switcher-item-icon mr-[6px] text-[18px]', item.icon]" />
          {{ $t(item.label) }}
        </li>
      </ul>
    </template>
  </Popover>
</template>

<script lang="ts" setup>
  import { computed, ref } from 'vue';

  import { Message, Popover } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { setSiteLanguage } from '~/api/modules/user';
  import { toBluekingLanguageTag } from '~/common/language';
  import { useLanguage } from '~/composables/use-language';

  import type { BluekingLanguageTag } from '~/common/language';

  const languages: Array<{ icon: string; id: BluekingLanguageTag; label: string }> = [
    { id: 'zh-cn', label: '中文', icon: 'bkms-icon bkms-icon-yuyanqiehuanzhongwen' },
    { id: 'en', label: '英文', icon: 'bkms-icon bkms-icon-yuyanqiehuanyingwen' },
  ];

  const { t } = useI18n();
  const { locale } = useLanguage();
  const pending = ref(false);
  const currentLanguage = computed(() => toBluekingLanguageTag(locale.value));
  const currentLanguageIcon = computed(() => languages.find(item => item.id === currentLanguage.value)?.icon);

  async function switchLanguage(language: BluekingLanguageTag) {
    if (pending.value || language === currentLanguage.value) return;
    pending.value = true;
    try {
      await setSiteLanguage(language);
      window.location.reload();
    } catch (error) {
      const message = error instanceof Error ? error.message.trim() : '';
      // 网关 502/HTML 等场景后端可能无 message，仍需给用户反馈
      Message({ theme: 'error', message: message || t('切换语言失败') });
      pending.value = false;
    }
  }
</script>

<style lang="postcss">
  /* teleported：覆盖 bk-popover 默认 padding: 12px，宽度随内容收紧 */
  .language-switcher-popover.bk-popover.bk-pop2-content {
    @apply w-max min-w-[unset] py-[6px] px-0;
  }
</style>
