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
  <CommonConfigForm
    ref="commonFormRef"
    :addon-info="addonInfo"
    :is-update="isUpdate"
    @update:form-data="handleCommonUpdate"
  />
  <Alert
    v-if="isSpaceMode && loadFailed"
    theme="error"
  >
    <template #title>
      {{ $t('北极星接入状态查询失败，请刷新后重试') }}
    </template>
  </Alert>
  <Alert
    v-else-if="unbound"
    theme="error"
  >
    <template #title>
      {{ $t('该环境尚未绑定北极星接入点，请先绑定后再安装组件。') }}
      <RouterLink
        class="ml-[4px] bkms-text-brand"
        :to="manageLocation"
      >
        {{ $t('去绑定') }}
      </RouterLink>
    </template>
  </Alert>
  <div
    v-else-if="isSpaceMode"
    v-bkloading="{ loading, size: 'small' }"
    class="rounded-bkms-base bg-bkms-neutral-7 p-[16px]"
  >
    <div class="mb-[12px] flex items-center text-[12px]">
      <span class="font-bold bkms-text-title">{{ $t('北极星接入参数') }}</span>
      <span class="ml-[8px] bkms-text-secondary">
        {{ $t('按集群绑定的接入点「{0}」自动生成，安装后 operator 会连接这套北极星', [accessPointName]) }}
      </span>
    </div>
    <div
      v-for="item in params"
      :key="item.key"
      class="flex min-h-[28px] items-start text-[12px] leading-[20px]"
    >
      <span class="w-[160px] shrink-0 font-mono bkms-text-body">{{ item.key }}</span>
      <span class="break-all bkms-text-title">{{ item.value || '--' }}</span>
    </div>
  </div>
  <Alert
    v-if="isSpaceMode && accessPointID"
    class="mt-[12px]"
    theme="warning"
  >
    <template #title>
      {{
        $t(
          '如果已在腾讯云 TSF 控制台「K8s 集群」里关联过该集群，集群的 polaris-system 下会有 polaris-controller。请先在 TSF 解除关联，避免和 bcs-polaris-operator 重复注册实例。',
        )
      }}
      <a
        class="ml-[4px] bkms-text-brand"
        href="https://cloud.tencent.com/document/product/1364/65869"
        rel="noopener noreferrer"
        target="_blank"
      >
        {{ $t('查看文档') }}
      </a>
    </template>
  </Alert>
</template>

<script setup lang="ts">
  import { computed, inject, ref, watch } from 'vue';
  import type { Ref } from 'vue';

  import { Alert, Message } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { RouterLink } from 'vue-router';
  import { PolarisAccessPointService } from '~/api/modules/polaris-access-point';
  import { formatPolarisSDKAddresses, getPolarisOpenAPIURL } from '~/common/polaris-operator';
  import usePolarisAccessPoints, { getEnvAccessPointID } from '~/composables/use-polaris-access-points';
  import { useSpaceStore } from '~/stores/space';

  import CommonConfigForm from './common-config-form.vue';

  import type { ClusterAddonInfoOutput } from '~/@types/v1/cluster-addon';

  defineProps<{
    addonInfo?: ClusterAddonInfoOutput | null;
    isUpdate?: boolean;
  }>();
  const emit = defineEmits<{ (e: 'update:formData', value: Record<string, unknown>): void }>();

  const spaceStore = useSpaceStore();
  const envID = inject<Ref<string>>('clusterAddonEnvID', ref(''));
  const { getAccessPoint, getAccessPointName, isSpaceMode } = usePolarisAccessPoints(() => spaceStore.currentSpace);
  const { t } = useI18n();

  const commonFormRef = ref<InstanceType<typeof CommonConfigForm>>();
  const loading = ref(false);
  const loadFailed = ref(false);
  const accessPointID = ref('');
  const commonData = ref<Record<string, unknown>>({});

  const accessPoint = computed(() => getAccessPoint(accessPointID.value));
  const unbound = computed(() => !loading.value && !loadFailed.value && isSpaceMode.value && !accessPointID.value);
  const accessPointName = computed(() => getAccessPointName(accessPointID.value));
  /** 未绑定接入点时把管理员带到空间设置里的接入点页面 */
  const manageLocation = computed(() => ({
    name: 'basicItem',
    params: { space: spaceStore.currentSpace, menuName: 'polarisAccessPoint' },
  }));
  const params = computed(() => [
    { key: 'polaris.serverAddress', value: formatPolarisSDKAddresses(accessPoint.value?.clientHosts).join(',') },
    { key: 'polaris.openAPI', value: getPolarisOpenAPIURL(accessPoint.value?.clientHosts) },
    { key: 'polaris.token', value: accessPoint.value ? '******' : '' },
  ]);

  function emitFormData() {
    emit('update:formData', {
      ...commonData.value,
      values: {
        polaris: {
          accessPointID: accessPointID.value,
          serverAddress: formatPolarisSDKAddresses(accessPoint.value?.clientHosts).join(',') || '',
          openAPI: getPolarisOpenAPIURL(accessPoint.value?.clientHosts) || '',
        },
      },
    });
  }

  function handleCommonUpdate(data: { chartVersion: string; namespace: string }) {
    commonData.value = data;
    emitFormData();
  }

  watch(accessPoint, emitFormData);

  watch(
    [envID, isSpaceMode],
    async ([id, spaceMode]) => {
      if (!id) return;
      // 未开启空间自建接入点时全部走平台默认接入点，不需要探测绑定情况，也不展示相关提示
      if (!spaceMode) {
        accessPointID.value = '';
        loadFailed.value = false;
        loading.value = false;
        return;
      }
      loading.value = true;
      try {
        const operator = await PolarisAccessPointService.getEnvOperator(
          { envID: id, workspaceID: spaceStore.currentSpace },
          { interceptorErr: false },
        );
        accessPointID.value = getEnvAccessPointID({ polarisAccessPointID: operator.expectedAccessPointID });
        loadFailed.value = operator.loadFailed;
      } catch {
        loadFailed.value = true;
      } finally {
        loading.value = false;
      }
    },
    { immediate: true },
  );

  defineExpose({
    validate: () => {
      if (unbound.value) {
        Message({ theme: 'error', message: t('请先给环境绑定北极星接入点') });
        return Promise.reject(new Error('polaris access point unbound'));
      }
      return commonFormRef.value?.validate();
    },
  });
</script>
