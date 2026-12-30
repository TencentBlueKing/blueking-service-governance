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
  <svg
    v-if="type === 'all'"
    aria-hidden="true"
    fill="none"
    :height="size"
    stroke="currentColor"
    viewBox="0 0 12 12"
    :width="size"
  >
    <path
      d="M.75 2.25h10.5M2.75 6h6.5M4.75 9.75h2.5"
      stroke-linecap="round"
      stroke-width="1.25"
    />
  </svg>
  <ColorIcon
    v-else
    :icon="statusIconMap[type]"
    :size="size"
  />
</template>

<script setup lang="ts">
  import ColorIcon from '~/components/color-icon.vue';

  import { type NodeStatus } from './types';

  const { size = 16 } = defineProps<{
    size?: number;
    type: NodeStatus;
  }>();

  const statusIconMap: Record<Exclude<NodeStatus, 'all'>, string> = {
    healthy: 'normal',
    error: 'abnormal',
    warning: 'warning-2',
    unknown: 'status-unknown',
  };
</script>
