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
  <div class="text-[12px] leading-[20px]">
    <Exception
      v-if="!rows.length"
      class="py-[40px]"
      scene="part"
      type="empty"
    >
      <div class="text-[14px] bkms-text-body">{{ $t('还没有绑定集群') }}</div>
      <div class="mt-[8px] bkms-text-secondary">{{ $t('在上一步绑定集群后，这里为它们安装 bcs-polaris-operator') }}</div>
    </Exception>
    <template v-else>
      <div class="mb-[12px] bkms-text-body">
        {{ $t('绑定的集群需要安装 bcs-polaris-operator，连接这套北极星后才能注册和发现服务') }}
      </div>

      <div class="mb-[12px] rounded-bkms-base bg-bkms-neutral-7 px-[16px] py-[12px]">
        <div class="mb-[6px] font-bold bkms-text-title">{{ $t('安装参数') }}</div>
        <div
          v-for="item in params"
          :key="item.key"
          class="flex min-h-[22px] items-start"
        >
          <span class="w-[160px] shrink-0 font-mono bkms-text-body">{{ item.key }}</span>
          <span class="break-all bkms-text-title">{{ item.value }}</span>
        </div>
        <div class="mt-[4px] bkms-text-secondary">{{ $t('按本接入点自动生成，接入点地址或 Token 变化后需要更新') }}</div>
      </div>

      <div class="mb-[8px]">
        <span class="font-bold text-[14px] leading-[22px] bkms-text-title">{{ $t('安装集群') }}</span>
      </div>
      <Radio.Group
        v-model="stateFilter"
        class="install-state-filter mb-[12px]"
        type="capsule"
      >
        <Radio.Button label="all">
          <div class="flex items-center justify-center">
            {{ $t('全部') }}
            <span :class="countBadgeClass(stateFilter === 'all')">{{ rows.length }}</span>
          </div>
        </Radio.Button>
        <Radio.Button
          v-for="item in stateSummary"
          :key="item.state"
          :label="item.state"
        >
          <div class="flex items-center justify-center">
            <StatusDotIcon
              :icon="stateIcon[item.state]"
              :size="12"
            />
            {{ stateLabel[item.state] }}
            <span :class="countBadgeClass(stateFilter === item.state)">{{ item.count }}</span>
          </div>
        </Radio.Button>
      </Radio.Group>

      <div class="rounded-bkms-base border border-solid border-bkms-line-default">
        <div class="flex h-[42px] items-center gap-[12px] bkms-bg-head px-[16px] bkms-text-title">
          <span class="min-w-0 flex-1">{{ $t('集群') }}</span>
          <span class="w-[88px] shrink-0">{{ $t('命名空间') }}</span>
          <span class="w-[104px] shrink-0">{{ $t('Chart 版本') }}</span>
          <span class="w-[84px] shrink-0">{{ $t('状态') }}</span>
          <span class="w-[64px] shrink-0">{{ $t('操作') }}</span>
        </div>
        <div
          v-if="!visibleRows.length"
          class="border-t border-solid border-bkms-line-light py-[24px] text-center bkms-text-secondary"
        >
          {{ $t('没有符合条件的集群') }}
        </div>
        <div
          v-for="row in visibleRows"
          :key="row.clusterID"
          class="border-t border-solid border-bkms-line-light px-[16px] py-[10px]"
        >
          <div class="flex items-start gap-[12px]">
            <div class="min-w-0 flex-1">
              <div class="break-all bkms-text-title">{{ row.clusterID }}</div>
              <div
                v-if="row.clusterName"
                class="break-all bkms-text-secondary"
              >
                {{ row.clusterName }}
              </div>
            </div>
            <span class="w-[88px] shrink-0 bkms-text-body">{{ row.namespace }}</span>
            <div class="w-[104px] shrink-0">
              <Select
                v-if="row.action"
                v-model="versions[row.clusterID]"
                :clearable="false"
                :disabled="!!installingCluster"
                :filterable="false"
                :input-search="false"
                size="small"
              >
                <Select.Option
                  v-for="version in row.operator?.availableVersions || []"
                  :id="version"
                  :key="version"
                  :name="version"
                />
              </Select>
              <span
                v-else
                class="bkms-text-body"
              >
                {{ versions[row.clusterID] || row.operator?.chartVersion || '--' }}
              </span>
            </div>
            <span class="inline-flex w-[84px] shrink-0 items-center">
              <svg
                v-if="row.state === 'installing'"
                aria-hidden="true"
                class="mr-[4px] h-[14px] w-[14px] shrink-0"
              >
                <use xlink:href="#bkms-icon-loading" />
              </svg>
              <StatusDotIcon
                v-else
                :icon="stateIcon[row.state]"
                :size="12"
              />
              <span class="leading-[20px]">{{ stateLabel[row.state] }}</span>
            </span>
            <span class="w-[64px] shrink-0">
              <Button
                v-if="row.action"
                :disabled="!!installingCluster && installingCluster !== row.clusterID"
                :loading="installingCluster === row.clusterID"
                text
                theme="primary"
                @click="handleInstall(row.clusterID)"
              >
                {{ actionLabel[row.action] }}
              </Button>
              <span
                v-else
                class="bkms-text-disabled"
                >--</span
              >
            </span>
          </div>
          <div
            v-if="row.state === 'outdated'"
            class="mt-[8px] rounded-bkms-base bkms-bg-warning-soft px-[12px] py-[6px] bkms-text-body"
          >
            {{
              row.operator?.accessPointID === accessPoint.id
                ? $t('地址已变化，更新后组件才会连到新地址')
                : $t('当前连接「{0}」', [getAccessPointName(row.operator?.accessPointID)])
            }}
          </div>
          <div
            v-if="row.state === 'failed' && row.operator?.message"
            class="mt-[8px] flex rounded-bkms-base bkms-bg-danger-soft px-[12px] py-[6px] bkms-text-body"
          >
            <span class="shrink-0 text-bkms-danger-2">{{ $t('失败原因') }}：</span>
            <span class="min-w-0 break-all">{{ row.operator.message }}</span>
          </div>
        </div>
      </div>

      <Alert
        class="mt-[12px]"
        theme="warning"
      >
        <template #title>
          {{
            $t(
              '如果已在腾讯云 TSF 控制台「K8s 集群」里关联过这些集群，集群的 polaris-system 下会有 polaris-controller。请先在 TSF 解除关联，避免和 bcs-polaris-operator 重复注册实例。',
            )
          }}
        </template>
      </Alert>
    </template>
  </div>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue';

  import { Alert, Button, Exception, Message, Radio, Select } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { PolarisAccessPointService } from '~/api/modules/polaris-access-point';
  import StatusDotIcon from '~/components/status-dot-icon.vue';
  import usePolarisAccessPoints from '~/composables/use-polaris-access-points';

  import type { PolarisAccessPoint, PolarisClusterOperator } from '~/@types/polaris-access-point';

  type RowState = 'failed' | 'installing' | 'notInstalled' | 'outdated' | 'ready';

  const props = defineProps<{
    accessPoint: PolarisAccessPoint;
    workspaceID: string;
  }>();
  /** 有集群在安装中时，父组件可以提示关闭不会中断安装 */
  const emit = defineEmits<{
    (e: 'operators-change', operators: PolarisClusterOperator[]): void;
    (e: 'update:installing', value: boolean): void;
  }>();

  const POLL_INTERVAL = 2000;

  const { t } = useI18n();
  const { getAccessPointName } = usePolarisAccessPoints(() => props.workspaceID);
  const operators = ref<PolarisClusterOperator[]>([]);
  const versions = reactive<Record<string, string>>({});
  const installingCluster = ref('');
  const stateFilter = ref<'all' | RowState>('all');
  /** 点过全部安装后先锁住；出现新的可安装或可更新集群时再解开 */
  const installAllLocked = ref(false);
  const installAllRunning = ref(false);
  let pollTimer: ReturnType<typeof setTimeout> | undefined;

  const stateIcon: Record<RowState, string> = {
    failed: 'abnormal',
    installing: 'running',
    notInstalled: 'unknown',
    outdated: 'warning',
    ready: 'normal',
  };
  const STATE_ORDER: RowState[] = ['notInstalled', 'ready', 'installing', 'failed', 'outdated'];
  const actionLabel = computed(() => ({
    install: t('安装'),
    retry: t('重试'),
    update: t('更新'),
  }));
  const stateLabel = computed<Record<RowState, string>>(() => ({
    failed: t('安装失败'),
    installing: t('安装中'),
    notInstalled: t('未安装'),
    outdated: t('待更新'),
    ready: t('已安装'),
  }));

  const params = computed(() => [
    { key: 'polaris.serverAddress', value: (props.accessPoint?.sdkAddresses || []).join(',') },
    { key: 'polaris.openAPI', value: props.accessPoint?.openAPIURL || '--' },
    { key: 'polaris.token', value: '******' },
  ]);

  const rows = computed(() =>
    (props.accessPoint?.boundClusters || []).map(({ clusterID, clusterName }) => {
      const operator = operators.value.find(item => item.clusterID === clusterID);
      const state = getState(operator);
      const action = { failed: 'retry', notInstalled: 'install', outdated: 'update' }[state as string] as
        'install' | 'retry' | 'update' | undefined;
      return {
        action,
        clusterID,
        clusterName,
        namespace: operator?.namespace || 'bcs-system',
        operator,
        state,
      };
    }),
  );
  const pendingRows = computed(() => rows.value.filter(row => row.action));
  /** 未安装、安装失败、地址变化，都可以再装或再更新 */
  const hasActionable = computed(() =>
    pendingRows.value.some(row => row.action === 'install' || row.action === 'retry' || row.action === 'update'),
  );
  /** 五种状态都列出，数量为 0 也能切换，避免筛选项随数据跳动 */
  const stateSummary = computed(() =>
    STATE_ORDER.map(state => ({ count: rows.value.filter(row => row.state === state).length, state })),
  );
  const visibleRows = computed(() =>
    stateFilter.value === 'all' ? rows.value : rows.value.filter(row => row.state === stateFilter.value),
  );

  /** 胶囊上的数量：选中浅蓝底蓝字，未选中白底，和集群绑定的筛选一致 */
  function countBadgeClass(active: boolean) {
    return [
      'ml-[4px] h-[16px] rounded-bkms-full px-[6px] leading-[16px]',
      active ? 'bkms-bg-active bkms-text-brand' : 'bkms-bg-card',
    ];
  }
  const hasInstalling = computed(() => rows.value.some(row => row.state === 'installing'));

  function connectionStale(operator?: PolarisClusterOperator) {
    if (!operator?.installed || operator.accessPointID !== props.accessPoint.id || !operator.installedOpenAPIURL) {
      return false;
    }
    return (
      operator.installedOpenAPIURL !== props.accessPoint.openAPIURL ||
      (operator.installedSdkAddresses || []).join(',') !== (props.accessPoint?.sdkAddresses || []).join(',')
    );
  }

  function getState(operator?: PolarisClusterOperator): RowState {
    // 安装中 / 失败只认当前接入点，避免上一步保存后误显示别的接入点的安装进度
    if (operator?.status === 'installing' && operator.accessPointID === props.accessPoint.id) {
      return 'installing';
    }
    if (operator?.status === 'failed' && operator.accessPointID === props.accessPoint.id) return 'failed';
    if (!operator?.installed) return 'notInstalled';
    if (operator.accessPointID !== props.accessPoint.id || connectionStale(operator)) return 'outdated';
    return 'ready';
  }

  function clustersMissingChartVersion(clusterIDs: string[]) {
    return clusterIDs.filter(id => !versions[id]);
  }

  function notifyMissingChartVersion(clusterIDs: string[]) {
    Message({
      theme: 'warning',
      message:
        clusterIDs.length === 1
          ? t('请先为 {0} 选择 Chart 版本', [clusterIDs[0]])
          : t('请先为待安装集群选择 Chart 版本'),
    });
  }

  async function handleInstall(clusterID: string) {
    if (clustersMissingChartVersion([clusterID]).length) {
      notifyMissingChartVersion([clusterID]);
      return;
    }
    installingCluster.value = clusterID;
    const current = operators.value.find(item => item.clusterID === clusterID);
    if (current) {
      current.status = 'installing';
      current.installed = false;
      publishOperators();
    }
    try {
      await PolarisAccessPointService.installOperator({
        workspaceID: props.workspaceID,
        accessPointID: props.accessPoint.id,
        clusterID,
        chartVersion: versions[clusterID],
      });
      await loadOperators();
    } finally {
      installingCluster.value = '';
    }
  }

  async function handleInstallAll() {
    if (installAllLocked.value || installAllRunning.value) return;
    const clusterIDs = pendingRows.value.map(row => row.clusterID);
    const missing = clustersMissingChartVersion(clusterIDs);
    if (missing.length) {
      notifyMissingChartVersion(missing);
      return;
    }
    installAllRunning.value = true;
    installAllLocked.value = true;
    try {
      for (const clusterID of clusterIDs) await handleInstall(clusterID);
      Message({ theme: 'success', message: t('已开始在 {0} 个集群安装 bcs-polaris-operator', [clusterIDs.length]) });
    } finally {
      installAllRunning.value = false;
      if (hasActionable.value) installAllLocked.value = false;
    }
  }

  watch(hasActionable, actionable => {
    if (actionable && !installAllRunning.value) installAllLocked.value = false;
  });

  async function loadOperators() {
    operators.value = await PolarisAccessPointService.listClusterOperators({ workspaceID: props.workspaceID }).catch(
      () => operators.value,
    );
    operators.value.forEach(item => {
      versions[item.clusterID] ||= item.defaultChartVersion || item.availableVersions?.[0] || '';
    });
    publishOperators();
  }

  function publishOperators() {
    emit(
      'operators-change',
      operators.value.map(item => ({
        ...item,
        installedSdkAddresses: item.installedSdkAddresses ? [...item.installedSdkAddresses] : undefined,
      })),
    );
  }

  function schedulePoll() {
    clearTimeout(pollTimer);
    if (!hasInstalling.value) return;
    pollTimer = setTimeout(async () => {
      await loadOperators();
      schedulePoll();
    }, POLL_INTERVAL);
  }

  watch(hasInstalling, installing => {
    emit('update:installing', installing);
    schedulePoll();
  });

  watch(() => props.accessPoint.id, loadOperators, { immediate: true });

  onBeforeUnmount(() => clearTimeout(pollTimer));

  defineExpose({
    pendingCount: computed(() => pendingRows.value.length),
    showInstallAll: computed(() => true),
    installAllDisabled: computed(() => installAllLocked.value || pendingRows.value.length === 0),
    installAll: handleInstallAll,
  });
</script>

<style lang="postcss" scoped>
  .install-state-filter :deep(.bk-radio-group) {
    flex-wrap: wrap;
    row-gap: 8px;
  }
</style>
