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
  <Dialog
    v-model:is-show="isShow"
    render-directive="if"
    :title="$t('更换 Token')"
    :width="600"
  >
    <div class="mb-[12px] text-[14px] leading-[22px] bkms-text-body">
      {{ $t('当前 Token {0}，用于 {1} 个集群。更换后这些集群都改用新 Token。', [token?.masked, token?.clusterCount]) }}
    </div>
    <Input
      v-model="newToken"
      :placeholder="$t('请输入')"
      type="password"
    />
    <template #footer>
      <Button
        :disabled="!newToken"
        :loading="loading"
        theme="primary"
        @click="emit('submit', { token: newToken })"
      >
        {{ $t('保存') }}
      </Button>
      <Button
        class="ml-[8px]"
        @click="isShow = false"
      >
        {{ $t('取消') }}
      </Button>
    </template>
  </Dialog>
</template>

<script setup lang="ts">
  import { ref, watch } from 'vue';

  import { Button, Dialog, Input } from 'bkui-vue';

  import type { ClusterTokenOutput, TokenInput } from '~/@types/v1/cluster-tokens';

  defineProps<{
    loading?: boolean;
    token: ClusterTokenOutput | undefined;
  }>();

  const emit = defineEmits<{ submit: [payload: TokenInput] }>();
  const isShow = defineModel<boolean>('isShow', { required: true });
  const newToken = ref('');

  watch(isShow, visible => {
    if (!visible) newToken.value = '';
  });
</script>
