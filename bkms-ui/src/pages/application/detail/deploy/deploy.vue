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
  <div class="flex flex-col h-full overflow-hidden">
    <FeatureEnv
      v-if="isFeatureEnvPage"
      :error="featureEnvError"
      :list="featureEnvList"
      :loading="featureEnvLoading"
      @back="leaveFeatureEnvPage"
      @create="handleShowCreateFeatureEnv"
      @deleted="handleFeatureEnvDeleted"
      @deploy="handleDeployFeatureEnvFromList"
      @deploy-removed="refreshFeatureEnvData"
      @refresh="fetchFeatureEnvList"
    />
    <TabHeader
      v-else
      v-model:active-tab="activeTab"
      :tabs="tabList"
      :title="$t('部署管理')"
    >
      <template #title-extra>
        <Button
          v-if="canManageFeatureEnvs"
          class="feature-env-entry float-right"
          text
          theme="primary"
          @click="goFeatureEnvPage"
        >
          <i18n-t keypath="应用关联的特性环境：{0} 个">
            <span class="font-bold">{{ featureEnvCount || '--' }}&nbsp;</span>
          </i18n-t>
        </Button>
      </template>
    </TabHeader>

    <!-- 与构建管理一致：内容区透出导航容器灰色底，仅 TabHeader 为白底 -->
    <div
      v-if="!isFeatureEnvPage"
      class="flex flex-1 min-h-0 flex-col overflow-hidden"
    >
      <!-- 部署总览是跨环境视角，事件与部署历史只需要环境选择器，两者都不出现顶部栏；用 v-show 保留环境列表请求 -->
      <FlexRow
        v-show="isTopBarVisible"
        class="mx-[24px] mt-[20px] mb-[16px] shrink-0 bkms-filter-bar shadow-[0_2px_4px_0_var(--bkms-shadow-hover)] px-[12px] py-[8px]"
      >
        <template #left>
          <div class="flex">
            <!--
              事件、部署历史把选择器挪进页面筛选行；Teleport 是移动同一个实例，不会重建导致环境列表重复请求。
              Teleport 只在 to 变化时才重新解析目标节点，投放点又要等对应 Tab 渲染出来才存在，
              所以停留在顶部栏时把 to 指向 body 占位，靠 to 的变化触发重新解析。
            -->
            <Teleport
              :disabled="!isEnvSelectInline"
              :to="isEnvSelectInline ? DEPLOY_ENV_SELECT_SLOT_SELECTOR : 'body'"
            >
              <EnvSelectPanel
                :key="envSelectRefreshKey"
                ref="envSelectPanelRef"
                v-model="curEnv"
                v-model:model-values="curEnvs"
                class="mr-[16px]"
                enable-visible-env-settings
                :filter-visible-envs="activeTab === 'instance' || activeTab === 'overview'"
                init-first-env-when-empty
                :mode="envSelectMode"
                :multi-selectable="isEnvMultiSelectable"
                :perm="ENV_LIST.PERM_VIEW"
                preserve-missing-model-value
                @update:deploy-status-list="handleDeployStatusListUpdate"
                @update:env-list="envList = $event"
                @update:item="handleEnvChange"
                @update:items="handleEnvsChange"
                @update:loading="envListLoading = $event"
                @update:mode="handleEnvModeChange"
              />
            </Teleport>
            <!-- 部署状态 -->
            <KeyValueBadge
              v-if="isDeployStatusVisible && !isMultiEnvMode"
              class="min-w-[240px] text-[12px]"
              :key-name="deployStatusKeyName"
              :key-width="64"
            >
              <ColorIcon
                class="ml-[8px] mr-[4px]"
                :icon="curDeployStatus?.icon || ''"
                :size="12"
              />
              <span class="leading-[20px] bkms-text-body">{{ curDeployStatus?.text }}</span>
              <i
                v-if="curDeployStatus?.message"
                v-bk-tooltips="{
                  content: curDeployStatus?.message,
                  theme: 'dark',
                  extCls: 'max-w-[50%]',
                }"
                class="bkms-icon bkms-icon-circle-info ml-[4px] cursor-pointer text-[16px] text-bkms-navy-5"
              ></i>
            </KeyValueBadge>
          </div>
        </template>
        <template
          v-if="isCrossEnvDeployVisible || (isDeployStatusVisible && !isMultiEnvMode)"
          #right
        >
          <div
            v-if="isCrossEnvDeployVisible"
            class="flex items-center gap-[12px]"
          >
            <span class="text-[12px] bkms-text-secondary">{{ $t('针对左侧已选的 {0} 个环境', [curEnvs.length]) }}</span>
            <Button
              :disabled="!curEnvs.length"
              theme="primary"
              @click="handleShowCrossEnvDeploy"
              >{{ $t('部署') }}</Button
            >
          </div>
          <template v-else>
            <PermissionButton
              :bk-tooltips="{ content: fullUpdateDisabledReason, disabled: !fullUpdateDisabledReason }"
              :disabled="!!fullUpdateDisabledReason"
              :loading="precheckLoading"
              :permission="curEnvButtonPermission"
              theme="primary"
              @click="handleShowFullUpdateDialog"
            >
              {{ $t('部署') }}
            </PermissionButton>
            <!-- 扩缩容 -->
            <ScaleInstance
              :before-open="fetchEffectiveDeploySpec"
              :effective-replicas="effectiveDeploySpec?.replicas"
              @update="fetchEffectiveDeploySpec"
            />
            <Popover
              ref="morePopoverRef"
              placement="bottom"
              theme="light"
              trigger="click"
            >
              <i
                :class="[
                  'inline-block bkms-bg-card ml-[6px] size-[32px] leading-[32px]',
                  'border border-bkms-navy-5 rounded-bkms-menu cursor-pointer',
                  'bkms-icon bkms-icon-more-fill',
                ]"
              ></i>
              <template #content>
                <PermissionButton
                  :permission="curEnvButtonPermission"
                  text
                  @click="handleRemoveDeploy()"
                >
                  {{ $t('移除部署') }}
                </PermissionButton>
              </template>
            </Popover>
          </template>
        </template>
      </FlexRow>
      <!-- 无可用环境空状态 -->
      <BkmsException
        v-if="activeTab !== 'overview' && !hasAvailableEnv && !isEnvListLoading"
        class="large-exception px-[24px] py-[20px]"
        scene="part"
        type="empty"
      >
        <template #title>
          <div class="text-[20px] leading-[28px] font-medium">
            {{ $t('暂无可用的环境') }}
          </div>
        </template>
        <template #description>
          <div class="text-[14px] leading-[22px]">
            {{ $t('环境必须先配置集群资源后才能部署应用') }}
          </div>
        </template>
        <Button
          class="mt-[8px]"
          theme="primary"
          @click="router.push({ name: 'env', params: { space: spaceStore.currentSpace } })"
        >
          {{ $t('前往配置') }}
        </Button>
      </BkmsException>
      <div
        v-else-if="activeTab === 'topo'"
        class="flex-1 min-h-0 px-[24px] pb-[20px]"
      >
        <ResourceTopology :env-name="curEnv" />
      </div>
      <div
        v-else
        :class="[
          'flex-1 min-h-0',
          activeTab === 'event' || activeTab === 'history' ? '' : 'px-[24px] pb-[20px]',
          isTopBarVisible ? '' : activeTab === 'event' || activeTab === 'history' ? '' : 'pt-[20px]',
          // 部署总览、事件和部署历史：内容区域固定，表格内部滚动；其他页面整体滚动
          activeTab === 'overview' || activeTab === 'event' || activeTab === 'history'
            ? 'flex flex-col overflow-hidden'
            : 'overflow-auto',
        ]"
      >
        <DeployOverview
          v-if="activeTab === 'overview'"
          ref="deployOverviewRef"
          :env-list="envList"
          @create-feature-env="handleShowCreateFeatureEnv"
          @deploy="handleOverviewDeploy"
          @refresh-env-list="refreshEnvSelectPanel"
          @update:deploy-targets="handleOverviewDeployTargetsUpdate"
          @view-instances="handleViewEnvInstances"
        />
        <template v-else-if="activeTab === 'instance'">
          <!--
            分批发布控制横幅 / 灰度发布进度视图互斥渲染：
            点击横幅「查看发布详情」后隐藏横幅并切换为独立进度视图，点「返回实例列表」复原。
          -->
          <BatchReleaseBanner
            v-if="batchReleaseView && !isBatchReleaseProgressActive"
            class="mb-[16px]"
            :pending-action="batchReleasePendingAction"
            :progress="batchReleaseProgress"
            :view="batchReleaseView"
            @action="handleBatchReleaseAction"
            @close="handleBatchReleaseClose"
            @view-progress="showBatchReleaseProgress = true"
          />
          <BatchReleaseProgressPanel
            v-else-if="isBatchReleaseProgressActive && batchReleaseView"
            :key="curEnv"
            class="mb-[16px]"
            :ended-at="latestDeployStatus?.endedAt"
            :env-item="trpcDeployStore.curEnvItem"
            :env-name="curEnv"
            :pending-action="batchReleasePendingAction"
            :progress="batchReleaseProgress"
            :started-at="latestDeployStatus?.startedAt"
            :view="batchReleaseView"
            @action="handleBatchReleaseAction"
            @back="showBatchReleaseProgress = false"
          />
          <!--
            进度回查中的骨架占位，避免横幅数据返回后突然撑开布局。
            仅在「还没有任何进度快照但正在回查」时展示（环境切换 / 首次加载）；
            快照仍在（如已关闭的完成态横幅）时不展示，否则关闭后每轮轮询都会闪出骨架。
          -->
          <div
            v-else-if="batchReleaseShowSkeleton"
            data-testid="batch-release-skeleton"
          >
            <Layout.shape
              class="mb-[16px]"
              :height="30"
              :width="'100%'"
            />
          </div>
          <!-- 构建状态提示 -->
          <Alert
            v-if="isBuildAlertVisible"
            class="mb-[16px] shrink-0"
            :closable="buildAlertInfo!.closable"
            :theme="buildAlertInfo!.theme"
          >
            <template #icon>
              <ColorIcon
                v-if="buildAlertInfo!.theme === 'info'"
                icon="loading"
                :size="14"
              />
              <Success
                v-else-if="buildAlertInfo!.theme === 'success'"
                fill="var(--bkms-success-3)"
                height="14px"
                width="14px"
              />
              <Close
                v-else-if="buildAlertInfo!.theme === 'error'"
                fill="var(--bkms-danger-2)"
                height="14px"
                width="14px"
              />
              <Warn
                v-else
                fill="var(--bkms-warning-2)"
                height="14px"
                width="14px"
              />
              <span class="bkms-text-body text-[12px] font-bold ml-[8px]">{{ buildAlertInfo!.statusText }}</span>
            </template>
            <template #default>
              <div class="flex px-[24px] gap-[36px] text-[12px] h-[18px] leading-[18px]">
                <span>{{ latestRevisionLabel }}: {{ latestRevisionText }}</span>
                <span>{{ $t('镜像 Tag') }}: {{ latestDeployStatus?.imageTag || '--' }}</span>
                <span>{{ $t('操作人') }}: <UserDisplay :value="latestDeployStatus?.operator" /></span>
                <Button
                  class="inline-flex items-center"
                  text
                  theme="primary"
                  @click="handleGotoPipeline"
                >
                  {{ $t('查看日志') }}
                </Button>
              </div>
            </template>
          </Alert>
          <div class="rounded-bkms-card bkms-bg-card p-[16px] shadow-[0_2px_4px_0_var(--bkms-shadow-card)]">
            <template v-if="isMultiEnvMode || isDeployStatusVisible">
              <!--
                单环境：进度视图展示时隐藏（保持实例 Watch 活跃与页面状态，返回时零成本还原）。
                InstanceList 模板是多根片段，v-show 直接挂在组件上不会生效，必须包一层真实元素承载 v-show。
              -->
              <div
                v-if="!isMultiEnvMode"
                v-show="!isBatchReleaseProgressActive"
              >
                <InstanceList
                  :key="curEnv"
                  ref="instanceListRef"
                  :has-deploy-record="instanceListHasDeployRecord"
                  :permission="curEnvButtonPermission"
                  @remove-deploy="handleRemoveDeploy"
                />
              </div>
              <!-- 多环境 -->
              <MultiEnvInstanceTable
                v-else
                ref="multiEnvInstanceTableRef"
                :deploy-statuses="deployStatusList"
                :requestable-env-names="requestableMultiEnvNames"
                @remove-deploy="handleRemoveDeploy"
              />
            </template>
            <!-- 未部署状态 -->
            <Skeleton
              v-else
              :full-height="false"
              :loading="initLoading"
            >
              <template #loading>
                <div class="flex items-center justify-between mb-[12px]">
                  <div class="flex items-center gap-[8px]">
                    <Layout.shape />
                    <Layout.shape />
                  </div>
                  <Layout.shape :width="348" />
                </div>
                <Layout.table />
              </template>
              <BkmsException
                v-if="!initLoading"
                class="large-exception"
                scene="part"
                type="empty"
              >
                <template #description>
                  <div class="bkms-text-body text-[14px] leading-[22px]">
                    {{ $t('该环境尚未部署应用') }}
                  </div>
                </template>
                <PermissionButton
                  :bk-tooltips="{ content: currentEnvDeployDisabledReason, disabled: !currentEnvDeployDisabledReason }"
                  class="mt-[8px]"
                  :disabled="!curEnv || !!currentEnvDeployDisabledReason"
                  :loading="precheckLoading"
                  :permission="curEnvDeployPermission"
                  theme="primary"
                  @click="handleShowQuicklyDeploy"
                >
                  {{ $t('立即部署') }}
                </PermissionButton>
              </BkmsException>
            </Skeleton>
          </div>
        </template>
        <DeployEvent v-else-if="activeTab === 'event'" />
        <DeployHistory v-else-if="activeTab === 'history'" />
      </div>
    </div>
    <!-- 立即部署 -->
    <QuicklyDeploy
      v-model:is-show="isShowQuicklyDeploy"
      :effective-replicas="effectiveDeploySpec?.replicas"
      :is-prod-env="isProdEnv"
      :target-envs="overviewDeployTargets"
      @update="handleQuickDeploySuccess"
      @update:deploy-status-list="handleDeployStatusListUpdate"
      @view-release-detail="handleShowReleaseDetail"
    />
    <CrossEnvDeploy
      v-if="isAppModelAppType(appDetailStore.appType)"
      :key="appDetailStore.appID"
      v-model:is-show="isShowCrossEnvDeploy"
      :env-list="envList"
      :initial-env-names="crossEnvInitialNames"
      @deployed="handleCrossEnvDeployed"
    />
    <!-- 移除部署 -->
    <RemoveDeploy
      v-model:is-show="isShowRemoveDeploy"
      @update="handleRemoveDeploySuccess"
    />
    <!--全量更新-->
    <FullUpdate
      v-model:is-show="showFullUpdateDialog"
      :canary-in-progress="isCanaryInProgress"
      :effective-replicas="effectiveDeploySpec?.replicas"
      :is-prod-env="isProdEnv"
      :latest-build-id="buildLogInfo.buildID"
      :latest-build-status="buildLogInfo.status"
      @update="handleUpdateDeploySuccess"
      @view-release-detail="handleShowReleaseDetail"
    />
    <!-- 普通部署在打开侧栏前统一执行“资源规格”和“环境变量”预检查 -->
    <EnvVarPrecheckDialog
      v-model:is-show="isShowPrecheckDialog"
      :env-id="precheckEnvId"
      :env-name="precheckEnvName"
      :mismatches="federationMismatches"
      :missing-required-cluster-addons="missingRequiredClusterAddons"
      :undefined-vars="undefinedVars"
      :unsupported-components="unsupportedComponents"
      @cancel="cancelDeploy"
      @go-modify="cancelDeploy"
      @still-deploy="continueDeploy"
    />
    <!-- 构建日志 -->
    <ViewBuildLog
      v-model:visible="showBuildLog"
      :build-info="buildLogInfo"
    />
    <CreateFeatureEnv
      v-model:is-show="isShowCreateFeatureEnv"
      @created="refreshFeatureEnvData"
      @deploy="handleDeployFeatureEnv"
    />
  </div>
</template>
<script lang="ts" setup>
  import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue';

  import { Alert, Button, Popover } from 'bkui-vue';
  import { Close, Success, Warn } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { AppSpecResourcesOutput } from '~/@types/v1/app-spec';
  import { LatestDeployStatus } from '~/@types/v1/deploy';
  import { EnvOutput, FeatureEnvOutput } from '~/@types/v1/env';
  import { AppSpecService, EnvService } from '~/api/modules/v1';
  import { APP_BUILD_STATUS, BUILD_INTERRUPT_STATUSES } from '~/common/enums/build';
  import { APP_DEPLOY_STATUS, DEPLOY_FAILED_STATUSES, DEPLOY_SOURCE, RELEASE_MODE } from '~/common/enums/deploy';
  import { ENV_LIST, PERMISSION_KEY } from '~/common/permissions';
  import ColorIcon from '~/components/color-icon.vue';
  import FlexRow from '~/components/flex-row.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import TabHeader from '~/components/tab-header.vue';
  import { isAppModelAppType, isHelmLikeAppType } from '~/composables/app-type';
  import { useAlertVisibility } from '~/composables/use-alert-visibility';
  import { useAppVisibleEnvs } from '~/composables/use-app-visible-envs';
  import { type DeployStatusInfo, useDeployStatusMap } from '~/composables/use-deploy-status';
  import { buildEnvSelectionScopeKey } from '~/composables/use-go-deploy-env';
  import useInterval from '~/composables/use-interval';
  import useIsFederationEnv from '~/composables/use-is-federation-env';
  import { useSpaceRolePermission } from '~/composables/use-space-role-permission';
  import { useUrlQuerySync } from '~/composables/use-url-query-sync';
  import ViewBuildLog from '~/pages/application/detail/components/view-build-log/index.vue';
  import { useAppDetail } from '~/stores/app-detail';
  import { useAppEnvPermissionStore } from '~/stores/app-env-permission';
  import { useDeployEnvStore } from '~/stores/deploy-env';
  import { useSpaceStore } from '~/stores/space';
  import { useTrpcDeployStore } from '~/stores/trpc-deploy';

  import KeyValueBadge from '../../components/key-value-badge.vue';
  import ResourceTopology from '../../components/topo/index.vue';
  import { DEPLOY_ENV_SELECT_SLOT_SELECTOR } from './constants';
  import CreateFeatureEnv from './create-feature-env.vue';
  import CrossEnvDeploy from './cross-env-deploy.vue';
  import DeployEvent from './deploy-event.vue';
  import DeployHistory from './deploy-history.vue';
  import {
    resolveInstanceListHasDeployRecord,
    shouldContinueDeployStatusPolling,
    shouldResetDeployStatusOnEnvChange,
  } from './deploy-status-rules';
  import EnvVarPrecheckDialog from './env-var-precheck-dialog.vue';
  import FeatureEnv from './feature-env.vue';
  import { isBatchReleaseOccupied } from './instance-list/batch-release';
  import BatchReleaseBanner from './instance-list/components/batch-release-banner.vue';
  import BatchReleaseProgressPanel from './instance-list/components/batch-release-progress-panel.vue';
  import { useBatchReleaseControl } from './instance-list/composables/use-batch-release-control';
  import FullUpdate from './instance-list/full-update.vue';
  import InstanceList from './instance-list/instance-list.vue';
  import MultiEnvInstanceTable from './instance-list/multi-env-instance-table.vue';
  import ScaleInstance from './instance-list/scale-instance.vue';
  import DeployOverview from './overview/deploy-overview.vue';
  import { type DeployOverviewCanaryProgress, toCanaryProgress } from './overview/use-deploy-overview';
  import QuicklyDeploy from './quickly-deploy.vue';
  import RemoveDeploy from './remove-deploy.vue';
  import { DeployableAppType, useDeployAPIs } from './use-deploy';
  import { useDeployPrecheck } from './use-deploy-precheck';

  import type { DeployOverviewDeployTarget } from './overview/use-deploy-overview';
  import type { AppDeployedEnvOutputObj } from '~/@types/v1/app';
  import type { TabItem } from '~/components/tab-header.vue';
  import type {
    BuildAlertTheme,
    BuildInfo,
    BuildStatus,
  } from '~/pages/application/detail/components/view-build-log/type';

  interface DeletedFeatureEnvPayload {
    envName: string;
    sourceEnvName?: string;
  }

  const route = useRoute();
  const router = useRouter();
  const appDetailStore = useAppDetail();
  const appEnvPermissionStore = useAppEnvPermissionStore();
  const { getEnvDeployDisabledReason, isEnvVisible } = useAppVisibleEnvs();
  const currentEnvDeployDisabledReason = computed(() => getEnvDeployDisabledReason(trpcDeployStore.curEnvItem));
  const isFederationEnv = useIsFederationEnv(() => trpcDeployStore.curEnvItem);
  const { getAppDeployStatusInfo } = useDeployStatusMap();
  const { getPermission } = useSpaceRolePermission();
  const { t, locale } = useI18n();
  const isEnglish = computed(() => locale.value.startsWith('en'));
  // 状态徽标按中文四字留宽，英文整词会和右侧状态图标挤在一起。
  const deployStatusKeyName = computed(() => (isEnglish.value ? 'Status' : t('部署状态')));
  /** 当前环境是否正在灰度发布：以 latest-status 的 inProgressReleaseMode 为准（失败态灰度已中止）。 */
  const isCanaryInProgress = computed(() => isBatchReleaseOccupied(latestDeployStatus.value));
  // 灰度进行中「部署」保持可用：提交前由部署侧栏二次确认，确认后结束本次灰度并按新配置更新实例。
  // 普通集群的隐藏环境仍可进入仅镜像维护，联邦集群不支持该操作；
  // 但灰度进行中只剩「仅镜像（原地重启）」这一条可用路径，而原地重启不支持灰度环境，因此入口保持禁用。
  const fullUpdateDisabledReason = computed(() => {
    if (isFederationEnv.value) return currentEnvDeployDisabledReason.value;
    if (currentEnvDeployDisabledReason.value && isCanaryInProgress.value) return t('灰度发布中不支持原地重启');
    return '';
  });
  const {
    cancelDeploy,
    continueDeploy,
    federationMismatches,
    isShowPrecheckDialog,
    missingRequiredClusterAddons,
    unsupportedComponents,
    precheck,
    precheckEnvName,
    precheckEnvId,
    undefinedVars,
  } = useDeployPrecheck();

  // 环境列表（从 EnvSelect 组件 emit 获取）
  const envSelectPanelRef = ref<null | {
    refresh?: () => Promise<void>;
    refreshDeployStatuses?: () => Promise<void>;
    refreshEnvList?: () => Promise<void>;
  }>(null);
  const envList = ref<EnvOutput[]>([]);
  const envSelectRefreshKey = ref(0);
  const envListLoading = ref(true);
  const deployStatusList = ref<AppDeployedEnvOutputObj[]>([]);
  const isEnvListLoading = computed(() => !appDetailStore.appID || appDetailStore.loading || envListLoading.value);

  // 构建日志侧滑：点击构建状态「查看日志」时打开
  const showBuildLog = ref(false);

  // 是否有可用环境（有环境且至少一个不是 NotReady）
  const hasAvailableEnv = computed(() =>
    envList.value.some(
      env =>
        env.status !== 'NotReady' && (activeTab.value !== 'instance' || isEnvVisible(env) || env.name === curEnv.value),
    ),
  );

  // 该规格只服务实例页的部署/扩缩容操作；总览使用聚合接口中的资源数据，不应触发此请求。
  const effectiveDeploySpec = ref<AppSpecResourcesOutput>();
  /** 获取当前单环境生效的副本规格，并丢弃环境或 Tab 切换后的过期响应。 */
  async function fetchEffectiveDeploySpec() {
    const appID = appDetailStore.appID;
    const envName = curEnv.value;
    const curEnvItemName = trpcDeployStore.curEnvItem?.name;
    if (activeTab.value === TAB_NAMES.overview) return;
    if (!appID || !envName || trpcDeployStore.curEnvItem?.status === 'NotReady') {
      effectiveDeploySpec.value = undefined;
      return;
    }
    if (envName !== curEnvItemName) return;
    // 非 trpc/taf 类型应用不请求该接口
    if (isHelmLikeAppType(appDetailStore.appType)) {
      effectiveDeploySpec.value = undefined;
      return;
    }
    const res = await AppSpecService.getEnvEffectiveAppSpecResources(
      {
        appID,
        envName,
      },
      { interceptorErr: false },
    ).catch(() => null);
    // 请求返回前应用/环境可能已切换或被销毁，过期结果不能覆盖新状态。
    if (
      activeTab.value === TAB_NAMES.overview ||
      appID !== appDetailStore.appID ||
      envName !== curEnv.value ||
      envName !== trpcDeployStore.curEnvItem?.name
    ) {
      return;
    }
    effectiveDeploySpec.value = res || undefined;
  }

  const envStore = useDeployEnvStore();
  const curEnv = computed({
    get: () => envStore.currentEnv,
    set: val => envStore.updateCurrentEnv(val),
  });

  /** 读取字符串路由参数；数组参数取第一项，缺失时返回空字符串。 */
  function getRouteParam(name: string) {
    const value = route.params[name];
    return Array.isArray(value) ? value[0] : value || '';
  }

  // 环境缓存 key。与「去部署」写入方共用 buildEnvSelectionScopeKey。
  const envSelectionScopeKey = computed(() => buildEnvSelectionScopeKey(getRouteParam('space'), getRouteParam('name')));

  const initialEnvSelection = computed(() =>
    envSelectionScopeKey.value ? envStore.getAppEnvSelection(envSelectionScopeKey.value) : undefined,
  );

  const routeEnvName = computed(() => {
    const envName = route.query.envName;
    return Array.isArray(envName) ? envName[0] || '' : envName || '';
  });

  /** 环境选择恢复完成后移除一次性 envName query，避免它持续覆盖用户后续选择。 */
  function clearRouteEnvName() {
    if (!('envName' in route.query)) return;
    const { envName: _envName, ...query } = route.query;
    router.replace({ query });
  }

  const curEnvs = ref<string[]>([...(initialEnvSelection.value?.selectedEnvs || [])]);
  const requestableMultiEnvNames = computed(() => {
    const deployStatusEnvNames = new Set(
      deployStatusList.value.map(item => item.name).filter((name): name is string => !!name),
    );
    return curEnvs.value.filter(envName => deployStatusEnvNames.has(envName));
  });
  const spaceStore = useSpaceStore();
  const trpcDeployStore = useTrpcDeployStore();
  const isDeployStatusVisible = computed(() => {
    if (!latestDeployStatus.value) return false;
    const { stage, status } = latestDeployStatus.value;
    if (stage === 'build') return true;
    // deploy 阶段：未卸载时展示
    return status !== APP_DEPLOY_STATUS.UNINSTALLED;
  });
  const isProdEnv = computed(() => trpcDeployStore.curEnvItem?.type === 'production');
  const canManageFeatureEnvs = computed(() => isAppModelAppType(appDetailStore.appType));

  const initLoading = ref(true);
  const precheckLoading = ref(false);
  const isShowQuicklyDeploy = ref(false);
  const isShowRemoveDeploy = ref(false);
  const FEATURE_ENV_PAGE_QUERY = 'feature-envs';
  const isFeatureEnvPage = computed(() => canManageFeatureEnvs.value && route.query.view === FEATURE_ENV_PAGE_QUERY);
  // 单环境 Tab 只限制当前展示模式，不改写用户在多环境 Tab 中选择的模式。
  const preferredEnvMode = ref<'multi' | 'single'>(initialEnvSelection.value?.mode || 'single');
  const isMultiEnvMode = computed({
    get: () => isEnvMultiSelectable.value && preferredEnvMode.value === 'multi',
    set: value => {
      preferredEnvMode.value = value ? 'multi' : 'single';
    },
  });
  // 入口按选择模式展示，多环境模式仅选一个目标时也使用多环境部署流程。
  const isCrossEnvDeployVisible = computed(
    () => activeTab.value === 'instance' && isMultiEnvMode.value && isAppModelAppType(appDetailStore.appType),
  );
  const isShowCrossEnvDeploy = ref(false);
  const crossEnvInitialNames = ref<string[]>([]);
  const multiEnvInstanceTableRef = ref<InstanceType<typeof MultiEnvInstanceTable>>();

  async function handleCrossEnvDeployed(envNames: string[]) {
    // 侧栏关闭且本次操作有成功发起的部署时，同步全部部署目标（含失败环境）。
    curEnvs.value = [...envNames];
    await refreshEnvSelectPanel();
    await nextTick();
    multiEnvInstanceTableRef.value?.handleRefreshAll();
    fetchFeatureEnvList();
  }

  function handleShowCrossEnvDeploy() {
    // 侧栏接收选择快照，之后增删部署目标不改变实例列表的环境筛选。
    crossEnvInitialNames.value = [...curEnvs.value];
    isShowCrossEnvDeploy.value = true;
  }

  const TAB_NAMES = {
    overview: 'overview',
    instance: 'instance',
    topo: 'topo',
    event: 'event',
    history: 'history',
  } as const;
  const SINGLE_ENV_TABS: string[] = [TAB_NAMES.topo, TAB_NAMES.event, TAB_NAMES.history];

  // Tab 与 URL query（activeTab）双向同步锚定；多环境模式不限制 Tab 切换。
  // 环境选择只保留在页面状态中，避免旧 env query 持续覆盖用户后续选择。
  const { fields } = useUrlQuerySync({
    activeTab: {
      queryKey: 'activeTab',
      data: {
        allowed: Object.values(TAB_NAMES),
        // 缓存为多环境时首次仍进入实例列表，但不覆盖 URL 或用户后续点击的 Tab。
        default: initialEnvSelection.value?.mode === 'multi' ? TAB_NAMES.instance : TAB_NAMES.overview,
      },
    },
  });
  const activeTab = fields.activeTab;
  /** 仅部署总览、实例列表支持多环境；其余 Tab 关闭多选入口。 */
  const isEnvMultiSelectable = computed(() => !SINGLE_ENV_TABS.includes(activeTab.value));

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

  const tabList = computed<TabItem[]>(() => [
    { label: t('部署总览'), name: 'overview' },
    { label: t('实例列表'), name: 'instance' },
    { label: t('资源拓扑'), name: 'topo' },
    { label: t('事件'), name: 'event' },
    { label: t('部署历史'), name: 'history' },
  ]);

  /** 单环境实例列表：分批发布控制横幅的数据与操作。 */
  const instanceListRef = ref<InstanceType<typeof InstanceList> | null>(null);
  const {
    handleAction: handleBatchReleaseAction,
    handleClose: handleBatchReleaseClose,
    reset: resetBatchRelease,
    resetForSwitch: resetBatchReleaseForSwitch,
    showSkeleton: batchReleaseShowSkeleton,
    pendingAction: batchReleasePendingAction,
    progress: batchReleaseProgress,
    refresh: refreshBatchRelease,
    view: batchReleaseView,
  } = useBatchReleaseControl({
    getAppID: () => appDetailStore.appID || '',
    getEnvName: () => trpcDeployStore.curEnvItem?.name || '',
    // 占用判定以 latest-status 的 inProgressReleaseMode 为准（分批发布失败后不再占用环境）
    getLatestStatus: () => latestDeployStatus.value,
    // 仅单环境实例列表展示：多环境表格、联邦集群与其它 Tab 都不涉及分批发布控制。
    isEnabled: () =>
      activeTab.value === TAB_NAMES.instance &&
      !isMultiEnvMode.value &&
      !isFederationEnv.value &&
      isAppModelAppType(appDetailStore.appType),
    refreshInstances: () => instanceListRef.value?.handleListReleaseInstances?.(),
    refreshDeployStatus: () => envSelectPanelRef.value?.refreshDeployStatuses?.(),
  });

  /**
   * 灰度发布进度视图显隐：点击横幅「查看发布详情」进入，点「返回实例列表」退出。
   * 横幅消失（切 Tab、发布关闭、完成被关闭）或切换环境时复位回横幅态。
   */
  const showBatchReleaseProgress = ref(false);
  const isBatchReleaseProgressActive = computed(() => !!batchReleaseView.value && showBatchReleaseProgress.value);

  watch(batchReleaseView, view => {
    if (!view) showBatchReleaseProgress.value = false;
  });
  watch(curEnv, () => {
    showBatchReleaseProgress.value = false;
  });
  // 应用 / 环境切换时立刻丢弃旧环境的分批发布快照并展示骨架，等待新环境回查结果，避免旧横幅被「直接替换」。
  watch([() => appDetailStore.appID, () => trpcDeployStore.curEnvItem?.name], () => {
    resetBatchReleaseForSwitch();
  });

  /** 这些 Tab 只需要环境选择器，选择器下沉到页面自己的筛选行 */
  const INLINE_ENV_SELECT_TABS = ['event', 'history'];
  const isTopBarVisible = computed(
    () => activeTab.value !== 'overview' && !INLINE_ENV_SELECT_TABS.includes(activeTab.value),
  );

  const curEnvPermission = computed(() => getPermission(PERMISSION_KEY.ENV_DEPLOY, trpcDeployStore.curEnvItem));
  const curEnvButtonPermission = computed(() => ({
    loading: curEnvPermission.value.loading,
    disabled: !curEnvPermission.value.allowed,
    tooltip: curEnvPermission.value.message,
  }));
  const curEnvDeployPermission = computed(() => ({
    ...curEnvButtonPermission.value,
    ignorePermission: !curEnv.value || !trpcDeployStore.curEnvItem?.name,
  }));

  const isEnvSelectInline = ref(false);

  // 切 Tab 或离开特性环境页时投放点会随旧页面一起销毁，先把选择器收回顶部栏，等新页面挂载完再投放过去。
  let envSelectTeleportGeneration = 0;
  watch(
    [activeTab, hasAvailableEnv, isEnvListLoading, isFeatureEnvPage],
    async () => {
      const generation = ++envSelectTeleportGeneration;
      isEnvSelectInline.value = false;
      await nextTick();
      if (generation !== envSelectTeleportGeneration || isFeatureEnvPage.value) return;
      isEnvSelectInline.value =
        (hasAvailableEnv.value || isEnvListLoading.value) && INLINE_ENV_SELECT_TABS.includes(activeTab.value);
    },
    { immediate: true },
  );

  const isRestoringEnvSelection = ref(false);
  const envSelectMode = computed(() => (isMultiEnvMode.value ? 'multi' : 'single'));

  /** 按应用恢复缓存的单/多环境选择，并让一次性定位参数拥有最高优先级。 */
  function restoreAppEnvSelection() {
    if (!envSelectionScopeKey.value) {
      nextTick(clearRouteEnvName);
      return;
    }
    isRestoringEnvSelection.value = true;
    const selection = envStore.getAppEnvSelection(envSelectionScopeKey.value);
    const targetName = routeEnvName.value;
    const selectedEnvs = [...(selection?.selectedEnvs || [])];
    curEnvs.value = selectedEnvs;
    preferredEnvMode.value = targetName ? 'single' : selection?.mode || 'single';
    // 旧单选缓存的环境保存在 selectedEnvs 中；恢复后分别记忆单选值与多选列表。
    const currentEnv =
      targetName || selection?.currentEnv || (selection?.mode === 'single' ? selectedEnvs[0] || '' : '');
    envStore.updateCurrentEnv(currentEnv);
    envStore.updateSelectedEnvs(curEnvs.value);
    if (targetName) {
      // 先将路由指定环境写入缓存，再清理 URL；新标签页首次加载和后续手动选择均可正确恢复。
      envStore.updateAppEnvSelection(envSelectionScopeKey.value, {
        mode: 'single',
        currentEnv,
      });
    }
    nextTick(() => {
      isRestoringEnvSelection.value = false;
      clearRouteEnvName();
    });
  }

  // 同步环境列表到 store
  watch(
    envList,
    list => {
      envStore.updateEnvList(list);
    },
    { immediate: true },
  );

  // 同步多选环境到 store
  watch(
    [envSelectionScopeKey, routeEnvName],
    () => {
      restoreAppEnvSelection();
    },
    { immediate: true },
  );

  watch(
    [curEnvs, curEnv, preferredEnvMode],
    ([envs, currentEnv, mode]) => {
      envStore.updateSelectedEnvs(envs);
      if (isRestoringEnvSelection.value || !envSelectionScopeKey.value) return;
      envStore.updateAppEnvSelection(envSelectionScopeKey.value, {
        mode,
        currentEnv,
        selectedEnvs: envs,
      });
    },
    { deep: true },
  );

  /** 部署状态 */
  const curDeployStatus = computed(
    ():
      | (DeployStatusInfo & {
          isFailed: boolean;
          isRunning?: boolean;
          message?: string;
        })
      | null => {
      let latest = latestDeployStatus.value;
      if (!latest) return null;

      let statusInfo: DeployStatusInfo;
      let isFailed = false;
      let isRunning = false;
      if (latest.stage === 'build') {
        // 构建失败类状态映射为"部署失败"，其余（running/success）映射为"部署中"
        // success 时 stage 会从 build → deploy，但轮询可能尚未更新 stage，仍展示"部署中"
        const isBuildFailed =
          (BUILD_INTERRUPT_STATUSES as readonly string[]).includes(latest.status!) ||
          latest.status === APP_BUILD_STATUS.FAILED;
        // 构建失败或中断都是部署失败
        statusInfo = isBuildFailed
          ? getAppDeployStatusInfo(APP_DEPLOY_STATUS.FAILED)
          : getAppDeployStatusInfo(APP_DEPLOY_STATUS.DEPLOYING);
        isFailed = isBuildFailed;
        isRunning = !isBuildFailed;
      } else {
        statusInfo = getAppDeployStatusInfo(latest.status || '');
        isFailed = (DEPLOY_FAILED_STATUSES as readonly string[]).includes(latest.status!);
        isRunning = latest.status === APP_DEPLOY_STATUS.DEPLOYING;
        // 分批发布进行中：部署状态补充为「灰度发布中」，与部署总览状态列保持一致
        if (latest.status === APP_DEPLOY_STATUS.DEPLOYING && latest.inProgressReleaseMode === RELEASE_MODE.CANARY) {
          const progress = canaryProgress.value;
          statusInfo =
            progress?.currentBatch != null
              ? {
                  icon: 'loading',
                  text: t('灰度发布中 · 第 {0}/{1} 批', [progress.currentBatch, progress.totalBatches]),
                }
              : { icon: 'loading', text: t('灰度发布中') };
        }
      }

      return {
        ...statusInfo,
        message: latest.message || undefined,
        isFailed,
        isRunning,
      };
    },
  );

  const latestDeployStatus = ref<LatestDeployStatus | null>(null);
  /** 分批发布进行中的批次进度；由横幅控制器的完整进度派生，用于部署状态展示「灰度发布中」。 */
  const canaryProgress = computed<DeployOverviewCanaryProgress | null>(() =>
    toCanaryProgress(batchReleaseProgress.value),
  );

  // 首次构建时仍展示部署状态和实例列表，待有部署记录后再查询实例。
  const instanceListHasDeployRecord = computed(() => resolveInstanceListHasDeployRecord(latestDeployStatus.value));

  /** 构建状态 Alert 信息 */
  interface BuildAlertInfo {
    closable: boolean;
    status: BuildStatus;
    statusText: string;
    theme: BuildAlertTheme;
  }

  /** 是否为构建完成后自动部署（源码构建） */
  const isLatestBuildAutoDeploy = computed(() => {
    const latest = latestDeployStatus.value;
    if (!latest) return false;
    if (latest.deploySource) {
      return latest.deploySource === DEPLOY_SOURCE.BUILD_AUTO_DEPLOY;
    }
    return !!latest.isBuildAutoDeploy;
  });

  const buildAlertInfo = computed<BuildAlertInfo | null>(() => {
    const latest = latestDeployStatus.value;
    if (!latest || !isLatestBuildAutoDeploy.value) return null;

    if (latest.stage === 'build') {
      const status = latest.status!;
      if (status === APP_BUILD_STATUS.RUNNING) {
        return { status: 'running', theme: 'info', closable: false, statusText: t('构建中...') };
      }
      if (status === APP_BUILD_STATUS.SUCCESS) {
        return { status: 'success', theme: 'success', closable: true, statusText: t('构建成功') };
      }
      if ((BUILD_INTERRUPT_STATUSES as readonly string[]).includes(status)) {
        return { status: 'warning', theme: 'warning', closable: true, statusText: t('构建中断') };
      }
      // FAILED / POLLING_TIMEOUT / POLLING_BROKEN
      return { status: 'failed', theme: 'error', closable: true, statusText: t('构建失败') };
    }
    // stage !== 'build' 且为构建自动部署时，构建已完成进入部署阶段
    return { status: 'success', theme: 'success', closable: true, statusText: t('构建成功') };
  });

  // 历史记录只有 branch；新记录用 revision，Tag / Commit 不再标成代码分支
  const latestRevisionText = computed(
    () => latestDeployStatus.value?.revision || latestDeployStatus.value?.branch || '--',
  );
  const latestRevisionLabel = computed(() => {
    const revisionType = latestDeployStatus.value?.revisionType;
    if (revisionType === 'tag') return 'Tag';
    if (revisionType === 'commit') return 'Commit';
    return t('代码分支');
  });

  /** 统一组装构建日志信息，供日志侧滑和全量更新状态同步使用。 */
  const buildLogInfo = computed<BuildInfo>(() => ({
    buildID: latestDeployStatus.value?.buildID || '',
    imageTag: latestDeployStatus.value?.imageTag || '',
    operator: latestDeployStatus.value?.operator || '',
    pipelineID: latestDeployStatus.value?.pipelineID || '',
    revision: latestDeployStatus.value?.revision || latestDeployStatus.value?.branch || '',
    revisionType: latestDeployStatus.value?.revisionType,
    status: buildAlertInfo.value?.status || 'failed',
  }));

  /** 构建状态 key：用于 useAlertVisibility 判断是否展示 */
  const buildStatusKey = computed(() => {
    const latest = latestDeployStatus.value;
    if (!latest || !isLatestBuildAutoDeploy.value) return undefined;
    if (latest.stage === 'build') return latest.status;
    return APP_BUILD_STATUS.SUCCESS;
  });

  const { isVisible: isBuildAlertVisible } = useAlertVisibility(buildStatusKey, {
    seenKeys: [APP_BUILD_STATUS.RUNNING],
    alwaysShowKeys: [APP_BUILD_STATUS.FAILED, ...BUILD_INTERRUPT_STATUSES],
  });

  /** 获取当前环境最近一次部署状态，供实例页状态提示及轮询刷新使用。 */
  async function handleGetLatestDeployStatus() {
    const appID = appDetailStore.appID;
    const envName = trpcDeployStore.curEnvItem?.name;
    if (activeTab.value === TAB_NAMES.overview) return;
    if (!appID || !envName) {
      initLoading.value = false;
      return;
    }
    try {
      const prevDeployStatus = latestDeployStatus.value?.status;
      // 根据应用类型获取对应的部署 API
      const deployAPIs = useDeployAPIs(appDetailStore.appType as DeployableAppType);
      // 获取部署列表
      const res = await deployAPIs.listLatestDeployRecords!(
        {
          appID,
          envName,
        },
        { interceptorErr: false },
      );
      // 切换应用/环境期间可能存在未完成请求，过期响应直接丢弃。
      if (
        activeTab.value === TAB_NAMES.overview ||
        appID !== appDetailStore.appID ||
        envName !== trpcDeployStore.curEnvItem?.name
      ) {
        return;
      }
      const nextLatestDeployStatus = res as unknown as LatestDeployStatus;
      latestDeployStatus.value = nextLatestDeployStatus;
      if (prevDeployStatus && prevDeployStatus !== nextLatestDeployStatus.status) {
        await envSelectPanelRef.value?.refreshDeployStatuses?.();
      }
      // 分批发布进行中时补查进度，部署状态展示「灰度发布中 · 第 N/M 批」，横幅展示批次控制；
      // 非分批发布清空进度，已结束的记录仍需补查一次以展示「已完成 / 失败」结果。
      await refreshBatchRelease(nextLatestDeployStatus);
      // 移除部署完成后环境已没有任何可推进的状态，停止 latest-status 轮询，
      // 避免空态页持续空转请求（分批发布补查也会跟着停掉，骨架屏不再反复闪烁）。
      if (!shouldContinueDeployStatusPolling(nextLatestDeployStatus)) stop();
    } catch (err) {
      // 旧环境销毁后返回的 404 不应停止或污染新环境轮询。
      if (appID !== appDetailStore.appID || envName !== trpcDeployStore.curEnvItem?.name) return;
      stop();
      console.error(err);
    } finally {
      if (appID === appDetailStore.appID && envName === trpcDeployStore.curEnvItem?.name) {
        initLoading.value = false;
      }
    }
  }
  /** 打开最近一次源码构建对应的日志侧栏。 */
  function handleGotoPipeline() {
    showBuildLog.value = true;
  }

  /** 由于部署/移除部署后端存在延时，因此轮询请求数据
   *  由此更新 curReleaseName 从而刷新实例列表数据
   */
  const { start, stop, timer } = useInterval(handleGetLatestDeployStatus, 5000); // 轮询

  // 多环境共享选择器已有的状态列表，避免各表格分别请求，且不依赖单环境轮询是否已停止。
  const { start: startMultiEnvStatusPolling, stop: stopMultiEnvStatusPolling } = useInterval(async () => {
    await envSelectPanelRef.value?.refreshDeployStatuses?.();
  }, 5000);

  watch(
    [isMultiEnvMode, activeTab, isFeatureEnvPage],
    ([isMulti, tab, isFeaturePage]) => {
      if (isMulti && tab === TAB_NAMES.instance && !isFeaturePage) {
        startMultiEnvStatusPolling();
      } else {
        stopMultiEnvStatusPolling();
      }
    },
    { immediate: true },
  );

  /** 同步单环境选择到页面状态和部署 Store，并触发当前环境数据重新加载。 */
  function handleEnvChange(env?: EnvOutput) {
    // 环境选择器 refresh 后会重抛当前环境；先取旧环境名再更新 Store，环境未变化时
    // 保留最新部署状态与实例快照，只有真正切换环境（或清空选择）才允许重置。
    const prevEnvName = trpcDeployStore.curEnvItem?.name;
    trpcDeployStore.updateCurEnvItem(env);
    if (!shouldResetDeployStatusOnEnvChange(env, prevEnvName)) return;
    latestDeployStatus.value = null;
    initLoading.value = true;
  }

  function handleEnvModeChange(mode: 'multi' | 'single') {
    if (isEnvMultiSelectable.value) preferredEnvMode.value = mode;
  }

  /** 将多选环境名称同步到共享 Store，供多环境实例表格请求数据。 */
  function handleEnvsChange(items: EnvOutput[]) {
    // 同步多选环境到 store
    envStore.updateSelectedEnvs(items.map(item => item?.name ?? ''));
  }

  /**
   * 恢复 latest-status 轮询。
   * 已卸载环境会主动停止轮询；本页重新发起部署后状态不再是 uninstalled，需要重新开启以跟踪进度。
   */
  function resumeDeployStatusPolling() {
    if (timer.value) return;
    if (!appDetailStore.appID || !trpcDeployStore.curEnvItem?.name) return;
    if (!shouldContinueDeployStatusPolling(latestDeployStatus.value)) return;
    start();
  }

  const deployOverviewRef = ref<InstanceType<typeof DeployOverview>>();

  /** 环境选择器刷新部署状态后，同步检查总览表格是否需要重新拉取。 */
  function handleDeployStatusListUpdate(list: AppDeployedEnvOutputObj[]) {
    deployStatusList.value = list;
    deployOverviewRef.value?.syncDeployStatuses?.(list);
  }

  // undefined 表示从实例列表打开；数组（包括空数组）表示从总览打开并启用目标环境选择器。
  const overviewDeployTargets = ref<DeployOverviewDeployTarget[] | undefined>();

  /** 从总览打开复用的 QuicklyDeploy，并把当前可部署环境作为目标选项传入。 */
  function handleOverviewDeploy(targets: DeployOverviewDeployTarget[]) {
    overviewDeployTargets.value = targets;
    isShowQuicklyDeploy.value = true;
  }

  /** 环境列表可能在侧栏打开后才返回，仅在总览模式下持续更新侧栏选项。 */
  function handleOverviewDeployTargetsUpdate(targets: DeployOverviewDeployTarget[]) {
    if (overviewDeployTargets.value !== undefined) {
      overviewDeployTargets.value = targets;
    }
  }

  /** 部署成功后按入口刷新：总览刷新聚合数据，实例页刷新当前环境及环境选择器的部署状态。 */
  async function handleQuickDeploySuccess() {
    if (overviewDeployTargets.value !== undefined) {
      await Promise.all([refreshEnvSelectPanel(), deployOverviewRef.value?.load()]);
      fetchFeatureEnvList();
      return;
    }
    // 首次部署从实例页发起，成功后需同步更新顶部环境选择器的部署状态图标和“仅显示已部署环境”筛选结果。
    await Promise.all([handleGetLatestDeployStatus(), refreshEnvSelectPanel()]);
    // 从未部署环境发起部署：此前为省掉空转已停止轮询，状态不再 uninstalled 后需要恢复。
    resumeDeployStatusPolling();
    fetchFeatureEnvList();
  }

  /** 从实例列表打开快速部署，并关闭总览入口专用的目标环境选择模式。 */
  async function handleShowQuicklyDeploy() {
    const env = trpcDeployStore.curEnvItem;
    if (!env?.name || precheckLoading.value || currentEnvDeployDisabledReason.value) return;

    precheckLoading.value = true;
    try {
      const precheckPassed = await precheck(env);
      if (!precheckPassed) return;
      if (trpcDeployStore.curEnvItem?.name !== env.name) return;

      await fetchEffectiveDeploySpec();
      if (trpcDeployStore.curEnvItem?.name !== env.name) return;

      // 清空总览目标是入口标记，保证实例列表仍读取当前环境，不显示目标环境选择器。
      overviewDeployTargets.value = undefined;
      isShowQuicklyDeploy.value = true;
    } catch (error) {
      console.warn(error);
    } finally {
      precheckLoading.value = false;
    }
  }

  /** 总览下钻：切到实例列表并把选中环境切成该环境 */
  function handleViewEnvInstances(envName: string) {
    const env = envList.value.find(item => item.name === envName);
    if (!env) return;
    isMultiEnvMode.value = false;
    envStore.updateCurrentEnv(envName);
    trpcDeployStore.updateCurEnvItem(env);
    latestDeployStatus.value = null;
    initLoading.value = true;
    // 环境选择由部署 Store 维护，URL 只锚定页签。
    const { env: _env, ...query } = route.query;
    router.replace({
      query: {
        ...query,
        activeTab: TAB_NAMES.instance,
      },
    });
  }

  const showFullUpdateDialog = ref(false);
  /** 打开当前环境的全量更新侧栏。 */
  async function handleShowFullUpdateDialog() {
    const env = trpcDeployStore.curEnvItem;
    if (!env?.name || precheckLoading.value || fullUpdateDisabledReason.value) return;

    precheckLoading.value = true;
    try {
      // 隐藏环境只允许实例镜像维护，不调用会被后端名单拦截的创建部署预检。
      if (!currentEnvDeployDisabledReason.value && !(await precheck(env))) return;
      if (trpcDeployStore.curEnvItem?.name !== env.name) return;
      await fetchEffectiveDeploySpec();
      if (trpcDeployStore.curEnvItem?.name !== env.name) return;
      showFullUpdateDialog.value = true;
    } catch (error) {
      console.warn(error);
    } finally {
      precheckLoading.value = false;
    }
  }
  /**
   * 灰度发布提交后跳转「发布详情」：发布成功或失败（表单校验不通过除外）都直接展示批次进度。
   * 总览入口可能部署到非当前环境，需先切到目标环境的实例列表；进度尚未落库时先留在实例列表，由轮询兜底。
   */
  async function handleShowReleaseDetail(envName?: string) {
    const targetEnvName = envName || trpcDeployStore.curEnvItem?.name || '';
    if (!targetEnvName) return;

    if (targetEnvName !== trpcDeployStore.curEnvItem?.name) {
      const targetEnv = envList.value.find(item => item.name === targetEnvName);
      if (targetEnv) trpcDeployStore.updateCurEnvItem(targetEnv);
      latestDeployStatus.value = null;
      initLoading.value = true;
    }
    // 发布详情只在单环境实例列表中渲染：退出多环境并把当前环境对齐到部署目标。
    isMultiEnvMode.value = false;
    envStore.updateCurrentEnv(targetEnvName);
    // activeTab 由 URL 派生，必须等 replace 完成后再刷新状态，否则仍按总览页直接返回。
    if (activeTab.value !== TAB_NAMES.instance) {
      await router.replace({ query: { ...route.query, activeTab: TAB_NAMES.instance } });
    }

    // 先拿到最新部署状态并回查批次进度，再切到进度视图，避免面板没有数据可渲染。
    await handleGetLatestDeployStatus();
    // 从已卸载空态发起灰度发布时同样需要恢复轮询，否则面板进度不会继续推进。
    resumeDeployStatusPolling();
    const latest = latestDeployStatus.value;
    showBatchReleaseProgress.value =
      !!batchReleaseView.value ||
      latest?.inProgressReleaseMode === RELEASE_MODE.CANARY ||
      latest?.releaseMode === RELEASE_MODE.CANARY;

    // 总览入口发起的部署：同步刷新聚合数据与特性环境，返回实例列表时数据不滞后。
    if (overviewDeployTargets.value !== undefined) {
      await Promise.all([refreshEnvSelectPanel(), deployOverviewRef.value?.load()]);
      fetchFeatureEnvList();
    }
  }

  /** 全量更新成功后按构建模式决定是否关闭侧栏；源码构建需保留侧栏展示实时日志。 */
  function handleUpdateDeploySuccess(keepOpen: boolean) {
    if (!keepOpen) {
      showFullUpdateDialog.value = false;
    }
  }

  // 特性环境
  const isShowCreateFeatureEnv = ref(false);
  const featureEnvList = ref<FeatureEnvOutput[]>([]);
  const featureEnvLoading = ref(false);
  const featureEnvError = ref(false);
  let featureEnvRequestId = 0;
  const featureEnvCount = computed(() => featureEnvList.value.length);

  /** 获取应用关联的特性环境，并防止应用切换后的迟到响应污染新应用。 */
  async function fetchFeatureEnvList() {
    const requestId = ++featureEnvRequestId;
    const appID = appDetailStore.appID;
    const requestCanManageFeatureEnvs = canManageFeatureEnvs.value;
    if (!requestCanManageFeatureEnvs || !appID) {
      featureEnvList.value = [];
      featureEnvError.value = false;
      featureEnvLoading.value = false;
      return;
    }

    featureEnvLoading.value = true;

    // 请求发起后，应用、应用类型或请求代际任一变化都视为过期响应，直接丢弃。
    const isStale = () =>
      requestId !== featureEnvRequestId ||
      appID !== appDetailStore.appID ||
      requestCanManageFeatureEnvs !== canManageFeatureEnvs.value;

    try {
      const list = await EnvService.listFeatureEnvs({
        appID,
        with_deploy_status: true,
      });
      if (isStale()) return;
      featureEnvList.value = list;
      featureEnvError.value = false;
    } catch (err) {
      if (isStale()) return;
      console.error(err);
      featureEnvList.value = [];
      featureEnvError.value = true;
    } finally {
      // 过期响应不写回，避免覆盖新一轮请求的 loading 状态。
      if (!isStale()) featureEnvLoading.value = false;
    }
  }

  /** 特性环境删除后选择回退环境：优先来源环境，其次任一可用标准环境。 */
  function getFeatureEnvDeleteFallbackEnv(payload: DeletedFeatureEnvPayload) {
    // 销毁当前特性环境后优先切回来源环境；来源不可用时再退到其它可用环境。
    const sourceEnv = payload.sourceEnvName
      ? envList.value.find(env => env.name === payload.sourceEnvName && env.status !== 'NotReady')
      : undefined;
    if (sourceEnv) return sourceEnv;

    return envList.value.find(env => env.name !== payload.envName && env.status !== 'NotReady');
  }

  /** Open the feature environment page. */
  function goFeatureEnvPage() {
    if (!canManageFeatureEnvs.value) return;
    const { envVars: _envVars, ...query } = route.query;
    router.push({ query: { ...query, view: FEATURE_ENV_PAGE_QUERY } });
  }

  /** 首次部署特性环境：先切到该环境的实例页，再做部署预检，通过后打开快速部署侧栏。 */
  async function handleDeployFeatureEnv(env: EnvOutput) {
    if (!env.name || precheckLoading.value) return;

    precheckLoading.value = true;
    try {
      // 预检弹窗挂在当前部署页上。先离开特性环境列表并选中目标环境，弹窗才出现在实例页上。
      if (isFeatureEnvPage.value) await leaveFeatureEnvPage();
      // 先写入目标环境再重建选择器，实例页和后续部署侧栏都选中刚创建的特性环境。
      isMultiEnvMode.value = false;
      envStore.updateCurrentEnv(env.name);
      trpcDeployStore.updateCurEnvItem(env);
      activeTab.value = TAB_NAMES.instance;
      latestDeployStatus.value = null;
      effectiveDeploySpec.value = undefined;
      initLoading.value = true;
      overviewDeployTargets.value = undefined;
      envSelectRefreshKey.value += 1;
      await nextTick();

      const precheckPassed = await precheck(env);
      if (!precheckPassed) return;
      // 预检等待期间用户可能已切走环境，避免把部署侧栏开到另一个环境上。
      if (trpcDeployStore.curEnvItem?.name !== env.name) return;

      isShowQuicklyDeploy.value = true;
    } catch (error) {
      console.warn(error);
    } finally {
      precheckLoading.value = false;
    }
  }

  /** 特性环境列表的字段是 EnvOutput 子集，优先复用完整环境信息。 */
  function handleDeployFeatureEnvFromList(env: FeatureEnvOutput) {
    if (!env.name) return;
    const knownEnv = envList.value.find(item => item.name === env.name);
    handleDeployFeatureEnv(
      knownEnv || {
        displayName: env.displayName,
        id: env.id,
        kind: 'feature',
        ownerAppID: appDetailStore.appID,
        name: env.name,
        status: env.status,
        type: env.type,
      },
    );
  }

  /** 删除特性环境后修正单/多选环境状态，避免后续继续请求已销毁环境。 */
  function handleFeatureEnvDeleted(payload: DeletedFeatureEnvPayload) {
    const fallbackEnv = getFeatureEnvDeleteFallbackEnv(payload);
    // 多环境选择中移除已销毁环境，并补入兜底环境，避免实例面板继续请求已删除环境。
    if (curEnvs.value.includes(payload.envName)) {
      const nextEnvSet = new Set(curEnvs.value.filter(envName => envName !== payload.envName));
      if (fallbackEnv?.name) {
        nextEnvSet.add(fallbackEnv.name);
      }
      curEnvs.value = Array.from(nextEnvSet);
      envStore.updateSelectedEnvs(curEnvs.value);
    }

    const isCurrentEnvDeleted =
      curEnv.value === payload.envName || trpcDeployStore.curEnvItem?.name === payload.envName;
    if (isCurrentEnvDeleted) {
      // 当前环境已被销毁，先停掉旧环境轮询，再切换到来源/兜底环境触发新环境加载。
      stop();
      latestDeployStatus.value = null;
      effectiveDeploySpec.value = undefined;
      activeTab.value = 'instance';

      if (fallbackEnv?.name) {
        initLoading.value = true;
        envStore.updateCurrentEnv(fallbackEnv.name);
        trpcDeployStore.updateCurEnvItem(fallbackEnv);
      } else {
        initLoading.value = false;
        envStore.updateCurrentEnv('');
        trpcDeployStore.updateCurEnvItem(undefined);
      }
    }

    refreshFeatureEnvData();
  }

  function handleShowCreateFeatureEnv() {
    if (!canManageFeatureEnvs.value) return;
    isShowCreateFeatureEnv.value = true;
  }

  function leaveFeatureEnvPage() {
    const { view, envVars: _envVars, ...query } = route.query;
    if (view !== FEATURE_ENV_PAGE_QUERY) return;
    return router.push({ query });
  }

  /** 重新拉取环境列表和部署状态，避免部署侧栏使用 EnvSelect 的旧缓存。 */
  async function refreshEnvSelectPanel() {
    await envSelectPanelRef.value?.refresh?.();
  }

  /** 重新创建环境选择器并刷新总览、特性环境列表，确保三处数据一致。 */
  function refreshFeatureEnvData() {
    envSelectRefreshKey.value += 1;
    deployOverviewRef.value?.load();
    fetchFeatureEnvList();
    void appEnvPermissionStore.refreshEnvList();
  }

  // 移除部署
  const morePopoverRef = ref<InstanceType<typeof Popover> | null>(null);
  /** 打开移除部署确认；表格行入口会先将目标环境同步为当前环境。 */
  function handleRemoveDeploy(env?: EnvOutput) {
    morePopoverRef.value?.hide();
    if (env) {
      trpcDeployStore.updateCurEnvItem(env);
    }
    isShowRemoveDeploy.value = true;
  }
  /** 移除部署成功后更新当前状态，并刷新环境状态、总览。 */
  async function handleRemoveDeploySuccess() {
    latestDeployStatus.value = {
      ...(latestDeployStatus.value || {}),
      hasDeployRecord: false,
      stage: 'deploy',
      status: APP_DEPLOY_STATUS.UNINSTALLED,
    };
    initLoading.value = false;
    // 已卸载环境不再有可推进的状态，先清掉分批发布快照（避免横幅盖在未部署空态上），再停止轮询。
    resetBatchRelease();
    await refreshEnvSelectPanel();
    deployOverviewRef.value?.load();
    fetchFeatureEnvList();
    stop();
  }

  // 切换空间停止轮询并重置状态
  // 实例相关请求统一由“应用 + 当前环境 + Tab”驱动；总览不依赖单环境数据，进入后立即停止轮询。
  watch(
    () => spaceStore.currentSpace,
    (newSpace, oldSpace) => {
      if (oldSpace && newSpace !== oldSpace) {
        stop();
        // 清空当前环境项，避免跨工作空间请求
        trpcDeployStore.updateCurEnvItem(undefined);
      }
    },
  );

  watch(
    [() => appDetailStore.appID, () => trpcDeployStore.curEnvItem?.name, activeTab],
    async () => {
      if (activeTab.value === TAB_NAMES.instance) {
        initLoading.value = true;
      }
      latestDeployStatus.value = null;
      if (activeTab.value === TAB_NAMES.overview) {
        effectiveDeploySpec.value = undefined;
        initLoading.value = false;
        stop();
        return;
      }
      await handleGetLatestDeployStatus();
      await fetchEffectiveDeploySpec();
      if (activeTab.value === TAB_NAMES.overview) return;
      // 当前环境被销毁并清空、或环境已卸载时，不重新开启一个只会空转的轮询。
      resumeDeployStatusPolling();
    },
    { immediate: true },
  );

  watch(
    [() => appDetailStore.appID, () => appDetailStore.appType],
    () => {
      featureEnvList.value = [];
      fetchFeatureEnvList();
    },
    { immediate: true },
  );

  watch(isFeatureEnvPage, show => {
    if (show) {
      fetchFeatureEnvList();
    }
  });

  onBeforeUnmount(() => {
    trpcDeployStore.updateCurEnvItem(undefined);
    stop();
  });
</script>
