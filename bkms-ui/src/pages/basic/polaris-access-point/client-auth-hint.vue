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
  <span>
    {{ enabled ? $t('客户端鉴权已开启') : $t('客户端鉴权未开启') }}
    <a
      class="ml-[8px] inline-flex items-center bkms-text-brand"
      href="https://cloud.tencent.com/document/product/1364/70436"
      rel="noopener noreferrer"
      target="_blank"
    >
      {{ $t('了解客户端鉴权') }}
      <Share class="ml-[2px]" />
    </a>
  </span>
</template>

<script setup lang="ts">
  import { Share } from 'bkui-vue/lib/icon';

  /** 北极星服务端参数 auth.default.clientOpen */
  defineProps<{ enabled: boolean }>();
</script>
