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
  <div class="flex flex-col h-full">
    <FlexRow class="px-[12px] py-[8px] bkms-filter-bar shadow-[0_2px_4px_0_var(--bkms-shadow-hover)] mb-[16px]">
      <template #left>
        <div class="flex items-center">
          <EnvSelectPanel
            v-model="curEnv"
            v-model:item="curEnvItem"
            class="w-[240px] mr-[16px]"
            enable-visible-env-settings
            :filter-visible-envs="activeTab !== TAB_NAMES.history"
            init-first-env-when-empty
            :perm="ENV_LIST.PERM_VIEW"
            type="helm"
          />
          <!-- 泳道 -->
          <LaneSelect
            v-if="laneList.length"
            v-model="curLaneName"
            :list="laneList"
            type="helm"
          />
          <div
            v-if="deployHistoryList.length"
            class="flex items-center border border-bkms-navy-5 bkms-bg-card rounded-bkms-field"
          >
            <span class="px-[8px] py-[6px] border-r border-r-bkms-navy-5">{{ $t('部署状态') }}</span>
            <StatusIcon
              class="px-[8px]"
              :status="latestDeployStatus"
              :status-color-map="statusColorMap"
              :status-text-map="statusTextMap"
            />
          </div>
        </div>
      </template>
      <template
        v-if="deployHistoryList.length"
        #right
      >
        <div class="flex items-center gap-[12px]">
          <Button
            v-bk-tooltips="{
              content: updateButtonDisabledTip,
              disabled: !isUpdateButtonDisabled,
            }"
            :disabled="isUpdateButtonDisabled"
            theme="primary"
            @click="handleShowDeployDialog('Recreate')"
            >{{ $t('更新') }}
          </Button>
          <Popover
            ref="moreOperationsRef"
            ext-cls="more-operations"
            :offset="12"
            placement="bottom"
            theme="light"
          >
            <Ellipsis
              class="transform-rotate-90 w-[24px] h-[24px] p-[3px] rounded-bkms-full cursor-pointer bkms-text-body text-[20px] hover:bg-bkms-neutral-6"
            />
            <template #content>
              <div
                v-bk-tooltips="{
                  content: deployActionDisabledTip,
                  disabled: !deployActionDisabledTip,
                }"
                :class="[
                  'px-[12px] py-[6px]',
                  deployActionDisabledTip
                    ? 'cursor-not-allowed bkms-text-disabled'
                    : 'cursor-pointer hover:bg-bkms-neutral-6 hover:bkms-text-brand',
                ]"
                @click="handleRemoveDeploy"
              >
                {{ $t('移除部署') }}
              </div>
            </template>
          </Popover>
        </div>
      </template>
    </FlexRow>
    <!-- 存在部署的应用 -->
    <Tab
      v-model:active="activeTab"
      class="flex-1 overflow-hidden"
      :label-height="40"
      type="unborder-card"
    >
      <Tab.TabPanel
        :name="TAB_NAMES.topo"
        render-directive="if"
      >
        <template #label>
          {{ $t('资源拓扑') }}
        </template>
        <ResourceTopology :env-name="curEnv">
          <template #empty-deploy>
            <Button
              v-bk-tooltips="{
                content: !curEnv ? '' : currentEnvDeployDisabledReason || deployActionDisabledTip,
                disabled: !!curEnv && !currentEnvDeployDisabledReason && !deployActionDisabledTip,
              }"
              class="mt-[8px]"
              :disabled="!curEnv || Boolean(currentEnvDeployDisabledReason || deployActionDisabledTip)"
              theme="primary"
              @click="handleShowDeployDialog('RollingUpdate')"
            >
              {{ $t('立即部署') }}
            </Button>
          </template>
        </ResourceTopology>
      </Tab.TabPanel>
      <Tab.TabPanel
        :name="TAB_NAMES.history"
        render-directive="show"
      >
        <template #label>
          {{ $t('部署历史') }}
        </template>
        <!-- 空状态 -->
        <BkmsException
          v-if="!deployHistoryLoading && !deployHistoryList.length && !hasSearchValue"
          class="large-exception"
          scene="part"
          type="empty"
        >
          <template #description>
            <div class="bkms-text-body text-[14px] leading-[22px]">{{ $t('该环境尚未部署应用') }}</div>
          </template>
          <Button
            v-bk-tooltips="{
              content: !curEnv ? '' : currentEnvDeployDisabledReason || deployActionDisabledTip,
              disabled: !!curEnv && !currentEnvDeployDisabledReason && !deployActionDisabledTip,
            }"
            :disabled="!curEnv || Boolean(currentEnvDeployDisabledReason || deployActionDisabledTip)"
            theme="primary"
            @click="handleShowDeployDialog('RollingUpdate')"
            >{{ $t('立即部署') }}</Button
          >
        </BkmsException>
        <deployHistory
          v-else
          :env-display-name="curEnvItem?.displayName"
          :env-name="curEnv"
          :initial-loading="deployHistoryLoading"
          :lane-name="curLaneName"
          :skip-initial-fetch="skipInitialFetch"
          @search-change="search => (hasSearchValue = search.trim() !== '')"
        />
      </Tab.TabPanel>
    </Tab>
    <!-- 部署/更新 -->
    <DeployApplication
      v-model:is-show="isShowDeploy"
      :deploy-type="curDeployType"
      :env-item="curEnvItem"
      :lane-name="curLaneName"
      @deploy="getDeployHistories"
    />
  </div>
</template>
<script setup lang="ts">
  import { computed, h, ref, watch } from 'vue';

  import { Button, InfoBox, Message, Popover, Tab } from 'bkui-vue';
  import { Ellipsis } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { DeleteHelmDeployRequest } from '~/@types/v1/deploy';
  import { EnvOutput } from '~/@types/v1/env';
  import { DeployService } from '~/api/modules/v1';
  import { DEPLOY_PERMISSION_KEY, ENV_LIST } from '~/common/permissions';
  import { isHelmLikeAppType } from '~/composables/app-type';
  import { useAppVisibleEnvs } from '~/composables/use-app-visible-envs';
  import { useSpaceRolePermission } from '~/composables/use-space-role-permission';
  import { useUrlQuerySync } from '~/composables/use-url-query-sync';
  import { useAppDetail } from '~/stores/app-detail';

  import ResourceTopology from '../../components/topo/index.vue';
  import DeployApplication from './deploy-application.vue';
  import deployHistory from './deploy-history.vue';
  import removeInfoxBox from './remove-infoxBox.vue';
  import { useHelmDeploy } from './use-helm-deploy';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const appDetailStore = useAppDetail();
  const { getPermission } = useSpaceRolePermission();
  // 部署应用
  const {
    laneList,
    deployHistoryList,
    latestDeployStatus,
    statusColorMap,
    statusTextMap,
    handleListDeployHistories,
    handleGetChartList,
    handleGetLanesList,
  } = useHelmDeploy();

  const curEnv = ref('');
  const curEnvItem = ref<EnvOutput>();
  const { getEnvDeployDisabledReason } = useAppVisibleEnvs();
  const currentEnvDeployDisabledReason = computed(() => getEnvDeployDisabledReason(curEnvItem.value));
  const deployHistoryLoading = ref(false);
  const skipInitialFetch = ref(false);
  const hasSearchValue = ref(false);
  const isShowDeploy = ref(false);
  const curDeployType = ref<'Recreate' | 'RollingUpdate'>('Recreate');

  // 环境失效或切换应用后关闭旧表单，避免把已预览的配置提交到新的目标环境。
  watch([() => appDetailStore.appID, curEnv], () => {
    isShowDeploy.value = false;
  });

  // Tab 名称常量（模板与校验同源）
  const TAB_NAMES = {
    topo: 'topo',
    history: 'history',
  } as const;

  // Tab 与 URL query（activeTab）双向同步锚定，环境选择仅保留在页面状态中。
  const { fields } = useUrlQuerySync({
    activeTab: {
      queryKey: 'activeTab',
      data: {
        allowed: Object.values(TAB_NAMES),
        default: TAB_NAMES.topo,
      },
    },
  });
  const activeTab = fields.activeTab;

  // 兼容旧链接：部署环境属于页面状态，不在 URL 中保留。
  watch(
    () => route.query.env,
    env => {
      if (env === undefined) return;
      const { env: _env, ...query } = route.query;
      router.replace({ query });
    },
    { immediate: true },
  );

  // 泳道
  const curLaneName = ref('');
  const moreOperationsRef = ref<InstanceType<typeof Popover>>();
  const curEnvPermission = computed(() => getPermission(DEPLOY_PERMISSION_KEY, curEnvItem.value));
  const deployActionDisabledTip = computed(() => curEnvPermission.value.message);

  const isUpdateButtonDisabled = computed(() => {
    if (currentEnvDeployDisabledReason.value || deployActionDisabledTip.value || !curEnv.value) return true;
    const status = latestDeployStatus.value;
    return ['pending-upgrade', 'pending-install', 'pending-rollback', 'uninstalling'].includes(status);
  });

  // 禁用提示
  const updateButtonDisabledTip = computed(() => {
    if (currentEnvDeployDisabledReason.value) return currentEnvDeployDisabledReason.value;
    if (deployActionDisabledTip.value) return deployActionDisabledTip.value;
    const status = latestDeployStatus.value;
    const statusTips: Record<string, string> = {
      'pending-upgrade': t('部署进行中，请勿重复部署'),
      'pending-install': t('部署进行中，请勿重复部署'),
      'pending-rollback': t('回滚中，请稍后再试'),
      uninstalling: t('卸载中，请稍后再试'),
    };
    return statusTips[status] || '';
  });

  // 获取部署历史
  async function getDeployHistories() {
    if (!appDetailStore.appID || !curEnv.value) {
      deployHistoryList.value = [];
      return;
    }
    deployHistoryLoading.value = true;
    skipInitialFetch.value = true; // 标记跳过子组件初始化获取
    await handleListDeployHistories({
      page: 1,
      pageSize: 10,
      envName: curEnv.value,
      trafficLaneName: curLaneName.value,
    });
    deployHistoryLoading.value = false;
  }

  // 移除部署
  async function handleRemoveDeploy() {
    moreOperationsRef.value?.hide();
    InfoBox({
      title: t('确认移除部署？'),
      content: () =>
        h(removeInfoxBox, {
          t,
          displayName: curEnvItem.value?.displayName,
          curEnv: curEnv.value,
          laneName: laneList.value.length ? curLaneName.value : undefined,
        }),
      confirmText: t('移除'),
      cancelText: t('取消'),
      confirmButtonTheme: 'danger',
      onConfirm: async () => {
        const params = {
          appID: appDetailStore.appID,
          envName: curEnvItem.value?.name,
          deployID: deployHistoryList.value?.[0]?.id || '',
          trafficLaneName: curLaneName.value,
        } as DeleteHelmDeployRequest;
        try {
          await DeployService.deleteHelmDeploy(params);
          getDeployHistories();
          Message({
            theme: 'success',
            message: t('移除部署成功'),
          });
        } catch (_error) {
          Message({
            theme: 'error',
            message: t('移除部署失败'),
          });
        }
      },
    });
  }
  // 显示部署弹窗
  function handleShowDeployDialog(type: 'Recreate' | 'RollingUpdate') {
    if (!curEnv.value || currentEnvDeployDisabledReason.value) return;
    isShowDeploy.value = true;
    curDeployType.value = type;
  }

  // 环境变化，获取泳道列表和部署历史
  watch(
    () => curEnv.value,
    async (newEnv, oldEnv) => {
      if (!newEnv) {
        curLaneName.value = '';
        laneList.value = [];
        deployHistoryList.value = [];
        return;
      }
      if (newEnv && newEnv !== oldEnv) {
        curLaneName.value = '';
        // 重新获取泳道列表
        await handleGetLanesList(newEnv);
        curLaneName.value = laneList.value[0]?.name || '';
        deployHistoryList.value = [];
        getDeployHistories();
      }
    },
  );

  // 泳道变化时获取部署历史
  watch(
    () => curLaneName.value,
    newLane => {
      if (newLane && curEnv.value) {
        getDeployHistories();
      }
    },
  );

  // 切换tab到history时获取部署历史
  // watch(activeTab, () => {
  //   if (curEnv.value) {
  //     getDeployHistories();
  //   }
  // });

  // 获取 Chart 列表
  watch(
    () => appDetailStore.appID,
    newAppID => {
      if (newAppID && isHelmLikeAppType(appDetailStore.appType)) {
        handleGetChartList(newAppID);
        getDeployHistories();
      }
    },
    { immediate: true },
  );

  watch(
    () => appDetailStore.app,
    async () => {
      await appDetailStore.fetchAppDetail();
    },
    { immediate: true },
  );
</script>

<style lang="postcss">
  .more-operations {
    padding: 6px 0 !important;
  }
</style>

<style lang="postcss" scoped>
  :deep(.bk-tab-header) {
    padding: 0 24px;
    background-color: var(--bkms-bg-card);
  }

  :deep(.bk-tab-header-nav .bk-tab-header-item) {
    padding: 0 !important;
    margin-right: 32px !important;
    font-size: 14px;
  }

  :deep(.bk-tab-content) {
    height: 100%;
    overflow: auto;
    background-color: var(--bkms-bg-card);

    &:has(.custom-resource-topology) {
      padding: 0 !important;
    }
  }
</style>
