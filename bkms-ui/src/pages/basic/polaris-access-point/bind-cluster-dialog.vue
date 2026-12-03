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
    :title="cluster?.accessPointID ? $t('更换接入点') : $t('绑定接入点')"
    :width="520"
    @closed="targetID = ''"
  >
    <div class="mb-[16px] rounded-bkms-base bg-bkms-neutral-7 px-[16px] py-[12px] text-[12px] leading-[20px] bkms-text-body">
      <div>
        <div>{{ $t('集群') }}：{{ cluster?.clusterID }}</div>
        <div
          v-if="cluster?.clusterName"
          class="bkms-text-secondary"
        >
          {{ cluster.clusterName }}
        </div>
        <div v-if="cluster?.accessPointID">
          {{ $t('当前接入点') }}：{{ accessPoints.find(point => point.id === cluster?.accessPointID)?.name }}
        </div>
      </div>
    </div>
    <Alert
      v-if="isSwapBlocked"
      class="mb-[12px]"
      theme="error"
      :title="$t('集群上的环境正被北极星配置使用，不能更换接入点。请先在应用里把这些环境从北极星配置的可用环境中移除')"
    />
    <div class="mb-[6px] text-[12px] bkms-text-body">{{ $t('北极星接入点') }}</div>
    <Select
      v-model="targetID"
      :clearable="false"
      :filterable="false"
      :input-search="false"
    >
      <Select.Option
        v-for="point in accessPoints"
        :id="point.id"
        :key="point.id"
        :disabled="point.id === cluster?.accessPointID"
        :name="point.name"
      />
    </Select>
    <ol class="mt-[12px] text-[12px] leading-[20px] bkms-text-secondary">
      <li
        v-for="(text, index) in bindHints"
        :key="text"
        class="mt-[4px] flex items-start first:mt-0"
      >
        <span
          class="mr-[8px] mt-[2px] flex h-[16px] w-[16px] shrink-0 items-center justify-center rounded-full bg-bkms-neutral-7 text-[12px] leading-[16px] bkms-text-body"
        >
          {{ index + 1 }}
        </span>
        <span>{{ text }}</span>
      </li>
    </ol>
    <template #footer>
      <div class="flex justify-end gap-[8px]">
        <Button
          :disabled="!targetID || isSwapBlocked"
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
  import { computed, ref } from 'vue';

  import { Alert, Button, Dialog, Message, Select } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { PolarisAccessPointService } from '~/api/modules/polaris-access-point';
  import { useSpaceStore } from '~/stores/space';

  import type { PolarisAccessPoint, PolarisSpaceCluster } from '~/@types/polaris-access-point';

  const isShow = defineModel<boolean>('isShow');
  const props = defineProps<{ accessPoints: PolarisAccessPoint[]; cluster?: PolarisSpaceCluster }>();
  const emit = defineEmits<{ (e: 'confirm', point: PolarisAccessPoint): void }>();

  const { t } = useI18n();
  const bindHints = computed(() => [
    t('现有和以后新建的环境，都会连到这个接入点'),
    t('保存后还要安装或更新 bcs-polaris-operator，连上后服务才能注册'),
  ]);
  const spaceStore = useSpaceStore();
  const targetID = ref('');
  const submitting = ref(false);
  /** 集群上的环境正被北极星配置使用时，后端会拒绝换绑，前端先拦下 */
  const isSwapBlocked = computed(() => !!props.cluster?.accessPointID && !!props.cluster?.inUse);

  /** 绑定与换绑都走单集群接口，PUT 会直接覆盖集群当前的接入点 */
  async function handleConfirm() {
    const cluster = props.cluster;
    const target = props.accessPoints.find(point => point.id === targetID.value);
    if (!cluster || !target || submitting.value || isSwapBlocked.value) return;
    submitting.value = true;
    try {
      const workspaceID = spaceStore.currentSpace;
      const isSwap = !!cluster.accessPointID;
      await PolarisAccessPointService.bindCluster({
        workspaceID,
        clusterID: cluster.clusterID,
        accessPointID: target.id,
      });
      Message({
        theme: 'success',
        message: isSwap
          ? t('已更换为「{0}」，请更新集群组件', [target.name])
          : t('已绑定到「{0}」，请为集群安装组件', [target.name]),
      });
      // 集群明细由调用方 reload 拉取，避免重复请求
      emit('confirm', target);
      isShow.value = false;
    } finally {
      submitting.value = false;
    }
  }
</script>
