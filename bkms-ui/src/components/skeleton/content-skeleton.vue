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
  <Skeleton
    :full-height="fullHeight"
    :loading="loading"
    :once="once"
    :theme="theme"
  >
    <template #loading>
      <slot name="loading" />
    </template>
    <slot />
  </Skeleton>
</template>

<script setup lang="ts">
  import Skeleton from './skeleton.vue';

  withDefaults(
    defineProps<{
      fullHeight?: boolean;
      loading?: boolean;
      once?: boolean;
      theme?: 'gray' | 'white';
    }>(),
    {
      fullHeight: false,
      loading: true,
      once: false,
      theme: 'white',
    },
  );
</script>
