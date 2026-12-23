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
  <div class="border bkms-line-default rounded-bkms-card overflow-hidden">
    <div class="flex border-b bkms-line-default text-[12px]">
      <span class="w-[110px] shrink-0 px-[16px] py-[10px] bg-bkms-neutral-8 bkms-text-secondary">{{
        $t('应用范围')
      }}</span>
      <OverflowTitle
        class="min-w-0 flex-1 px-[16px] py-[10px] bkms-text-body"
        :content="apps"
        resizeable
        type="tips"
      />
    </div>
    <div class="flex text-[12px]">
      <span class="w-[110px] shrink-0 px-[16px] py-[10px] bg-bkms-neutral-8 bkms-text-secondary">{{
        $t('生效环境')
      }}</span>
      <OverflowTitle
        class="min-w-0 flex-1 px-[16px] py-[10px] bkms-text-body"
        :content="envs"
        resizeable
        type="tips"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
  import { OverflowTitle } from 'bkui-vue';

  defineProps<{
    apps: string;
    envs: string;
  }>();
</script>
