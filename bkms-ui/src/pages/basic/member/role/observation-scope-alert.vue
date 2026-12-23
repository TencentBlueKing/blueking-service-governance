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
 - either express or implied. See the License for the specific language governing permissions
 - and limitations under the License.
 -
 - We undertake not to change the open source license (MIT license) applicable
 - to the current version of the project delivered to anyone in the future.
-->

<template>
  <Alert
    v-if="visible"
    theme="warning"
  >
    {{ $t('观测数据按环境隔离。指定应用后，仍能看到这些环境里其他应用的观测数据。') }}
  </Alert>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { Alert } from 'bkui-vue';

  const props = withDefaults(
    defineProps<{
      appLimited: boolean;
      builtin?: boolean;
      hasObservationPermission: boolean;
    }>(),
    { builtin: false },
  );

  /** 仅在非内置角色、指定应用且拥有观测权限时展示告警 */
  const visible = computed(() => !props.builtin && props.appLimited && props.hasObservationPermission);
</script>
