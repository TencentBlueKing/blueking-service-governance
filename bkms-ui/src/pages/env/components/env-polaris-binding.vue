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
  <FieldItem
    v-if="visible"
    class="!w-auto"
    :container-height="22"
    field-direction="left"
    :field-value="$t('北极星接入点')"
    field-width="auto"
    value-color="var(--bkms-text-title)"
  >
    <template #value>
      <span
        v-if="unbound"
        class="inline-flex items-center"
      >
        <span class="bkms-text-secondary">{{ $t('未绑定') }}</span>
        <Help
          v-bk-tooltips="{ content: unboundTip, placement: 'top', width: 320 }"
          class="ml-[4px] cursor-pointer text-[14px] bkms-text-secondary"
        />
        <RouterLink
          class="ml-[12px] bkms-text-brand"
          :to="manageLocation"
        >
          {{ $t('去绑定') }}
        </RouterLink>
      </span>
      <span
        v-else
        class="inline-flex items-center"
      >
        <span>{{ getAccessPointName(boundID) }}</span>
        <a
          v-if="consoleURL"
          v-bk-tooltips="$t('打开北极星控制台')"
          class="ml-[6px] inline-flex shrink-0 bkms-text-brand"
          :href="consoleURL"
          rel="noopener noreferrer"
          target="_blank"
        >
          <Share />
        </a>
      </span>
    </template>
  </FieldItem>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  import { Help, Share } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { RouterLink } from 'vue-router';
  import usePolarisAccessPoints, { getEnvAccessPointID } from '~/composables/use-polaris-access-points';

  import type { EnvDetailOutput } from '~/@types/v1/env';

  const props = defineProps<{
    env: EnvDetailOutput;
    workspaceID: string;
  }>();

  const { t } = useI18n();
  const { accessPointEnabled, getAccessPoint, getAccessPointName, isSpaceMode } = usePolarisAccessPoints(
    () => props.workspaceID,
  );

  const boundID = computed(() => getEnvAccessPointID(props.env));
  /** 平台统一提供北极星时（内部版）不展示 */
  const visible = computed(() => !!props.env?.id && (accessPointEnabled.value || !!boundID.value));
  const unbound = computed(() => isSpaceMode.value && !boundID.value);
  const consoleURL = computed(() => {
    const raw = getAccessPoint(boundID.value)?.consoleURL?.trim() || '';
    if (!raw) return '';
    return /^https?:\/\//i.test(raw) ? raw : `http://${raw}`;
  });
  const unboundTip = computed(() =>
    t(
      '未绑定北极星接入点时，该环境不能添加北极星配置、不能安装 bcs-polaris-operator，tRPC 应用部署前检查会失败。请在空间设置的「北极星接入点」里，编辑接入点并勾选该环境所在的集群。',
    ),
  );
  /** 绑定关系统一在空间设置的接入点里维护 */
  const manageLocation = computed(() => ({
    name: 'basicItem',
    params: { space: props.workspaceID, menuName: 'polarisAccessPoint' },
  }));
</script>
