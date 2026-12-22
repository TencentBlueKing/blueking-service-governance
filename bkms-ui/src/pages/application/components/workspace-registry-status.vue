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
  <div
    v-if="failed"
    class="flex items-center gap-[8px]"
  >
    <span>{{ $t('镜像仓库加载失败') }}</span>
    <Button
      text
      theme="primary"
      @click="emit('retry')"
    >
      {{ $t('重试') }}
    </Button>
  </div>
  <Loading
    v-else-if="loading"
    :loading="true"
    size="small"
  >
    <span class="bkms-text-secondary text-[12px] leading-[20px]">{{ $t('正在加载空间镜像仓库') }}</span>
  </Loading>
</template>

<script lang="ts" setup>
  import { Button, Loading } from 'bkui-vue';

  defineProps<{
    failed?: boolean;
    loading?: boolean;
  }>();
  const emit = defineEmits<{ retry: [] }>();
</script>
