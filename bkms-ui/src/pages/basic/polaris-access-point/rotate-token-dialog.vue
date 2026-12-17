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
    :quick-close="false"
    :title="$t('更换 Token')"
    :width="520"
    @closed="handleClosed"
  >
    <div
      class="mb-[16px] rounded-bkms-base bg-bkms-neutral-7 px-[16px] py-[12px] text-[12px] leading-[20px] bkms-text-body"
    >
      <div>{{ $t('接入点') }}：{{ accessPoint?.name }}</div>
      <div>{{ $t('OpenAPI 地址') }}：{{ openAPIURL }}</div>
    </div>
    <Form
      ref="formRef"
      class="rotate-token-form"
      form-type="vertical"
      :model="formModel"
    >
      <Form.FormItem
        class="!mb-0"
        :label="$t('新 Token')"
        property="accessToken"
        required
        :rules="[{ required: true, message: $t('Token 不能为空'), trigger: 'blur' }]"
      >
        <Input
          v-model.trim="formModel.accessToken"
          :placeholder="$t('请输入新的 Token')"
          type="password"
        />
      </Form.FormItem>
    </Form>
    <Alert
      v-if="errorMessage"
      class="mt-[12px]"
      theme="error"
      :title="`${$t('新 Token 连通测试未通过')}：${errorMessage}`"
    />
    <div class="mt-[12px] text-[12px] leading-[20px] bkms-text-secondary">
      {{
        $t(
          '保存前会用新 Token 做一次连通测试。保存后平台立即改用新 Token，旧 Token 请在北极星控制台确认无调用后再停用。',
        )
      }}
    </div>
    <template #footer>
      <div class="flex justify-end gap-[8px]">
        <Button
          :loading="submitting"
          theme="primary"
          @click="handleConfirm"
        >
          {{ $t('确定') }}
        </Button>
        <Button
          :disabled="submitting"
          @click="isShow = false"
        >
          {{ $t('取消') }}
        </Button>
      </div>
    </template>
  </Dialog>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Alert, Button, Dialog, Form, Input, Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { PolarisAccessPointService } from '~/api/modules/polaris-access-point';
  import { getPolarisOpenAPIURL } from '~/common/polaris-operator';
  import { useSpaceStore } from '~/stores/space';

  import type { PolarisAccessPoint } from '~/@types/polaris-access-point';

  const isShow = defineModel<boolean>('isShow');
  const props = defineProps<{ accessPoint?: PolarisAccessPoint }>();
  const emit = defineEmits<{ (e: 'confirm', point: PolarisAccessPoint): void }>();

  const { t } = useI18n();
  const spaceStore = useSpaceStore();
  const openAPIURL = computed(() => getPolarisOpenAPIURL(props.accessPoint?.clientHosts));
  const formRef = ref();
  const formModel = ref({ accessToken: '' });
  const submitting = ref(false);
  const errorMessage = ref('');

  function handleClosed() {
    formModel.value.accessToken = '';
    errorMessage.value = '';
  }

  watch(
    () => formModel.value.accessToken,
    () => {
      errorMessage.value = '';
    },
  );

  async function handleConfirm() {
    if (!props.accessPoint || submitting.value) return;
    const valid = await formRef.value?.validate().catch(() => false);
    if (!valid) {
      errorMessage.value = '';
      return;
    }
    submitting.value = true;
    errorMessage.value = '';
    try {
      const workspaceID = spaceStore.currentSpace;
      const result = await PolarisAccessPointService.testAccessPoint({
        clientHosts: props.accessPoint.clientHosts,
        consoleURL: props.accessPoint.consoleURL,
        workspaceID,
        accessToken: formModel.value.accessToken,
      });
      if (!result.success) {
        errorMessage.value = result.message || t('请求异常');
        return;
      }
      const saved = await PolarisAccessPointService.patchAccessPoint({
        workspaceID,
        accessPointID: props.accessPoint.id,
        accessToken: formModel.value.accessToken,
      });
      Message({ theme: 'success', message: t('Token 已更换') });
      emit('confirm', saved);
      isShow.value = false;
    } finally {
      submitting.value = false;
    }
  }
</script>

<style lang="postcss" scoped>
  .rotate-token-form :deep(.bk-form-error) {
    position: static;
  }
</style>
