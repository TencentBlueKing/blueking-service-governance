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
  <span class="inline-flex items-center">
    <svg
      v-if="state === 'installing'"
      aria-hidden="true"
      class="mr-[4px] h-[14px] w-[14px] shrink-0"
    >
      <use xlink:href="#bkms-icon-loading" />
    </svg>
    <StatusDotIcon
      v-else
      :icon="dots[state]"
      :size="12"
    />
    <span class="leading-[20px]">{{ labels[state] }}</span>
  </span>
</template>

<script lang="ts">
  export type OperatorStateInfo = { pending: boolean; state: OperatorStateKey };
  export type OperatorStateKey = 'failed' | 'installing' | 'notInstalled' | 'outdated' | 'queryFailed' | 'ready';
</script>

<script setup lang="ts">
  import { computed } from 'vue';

  import { useI18n } from 'vue-i18n';
  import StatusDotIcon from '~/components/status-dot-icon.vue';

  defineProps<{ state: OperatorStateKey }>();

  const { t } = useI18n();
  const dots: Record<OperatorStateKey, string> = {
    failed: 'abnormal',
    installing: 'loading',
    notInstalled: 'warning-2',
    outdated: 'warning-2',
    queryFailed: 'abnormal',
    ready: 'normal',
  };
  const labels = computed<Record<OperatorStateKey, string>>(() => ({
    failed: t('安装失败'),
    installing: t('安装中'),
    notInstalled: t('未安装'),
    outdated: t('待更新'),
    queryFailed: t('状态查询失败'),
    ready: t('已安装'),
  }));
</script>
