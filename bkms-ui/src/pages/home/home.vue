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
  <div class="h-full overflow-auto min-w-[1366px]">
    <!-- 无空间：引导页 -->
    <template v-if="!skeletonLoading && displaySpaces.length === 0">
      <EmptyHome
        @create="isShowCreateSpace = true"
        @guide="handleGuide"
      />
    </template>

    <!-- 有空间 -->
    <template v-else>
      <div class="flex justify-center mb-[50px]">
        <div class="max-w-[1600px] w-full mt-[24px] px-[24px] pb-[24px]">
          <Skeleton
            :full-height="false"
            :loading="skeletonLoading"
          >
            <template #loading>
              <div class="flex items-center justify-between p-[16px]">
                <div class="flex items-center">
                  <Layout.shape
                    :height="60"
                    :width="60"
                  />
                  <div class="flex flex-col ml-[16px]">
                    <Layout.shape
                      :height="32"
                      :width="160"
                    />
                    <Layout.shape
                      class="mt-[6px]"
                      :height="22"
                      :width="120"
                    />
                  </div>
                </div>
                <Layout.shape
                  :height="32"
                  :width="110"
                />
              </div>
              <div class="flex items-center justify-between px-[16px] pt-[16px] my-[16px]">
                <Layout.shape
                  :height="30"
                  :width="200"
                />
                <Layout.shape
                  :height="30"
                  :width="200"
                />
              </div>
              <div class="grid grid-cols-2 gap-[16px] pb-[24px] px-[16px]">
                <Layout.shape
                  v-for="i in 2"
                  :key="i"
                  :height="300"
                  width="100%"
                />
              </div>
            </template>

            <!-- 顶部问候栏 -->
            <div
              class="flex items-center justify-between p-[16px] mb-[24px] rounded-bkms-card bkms-bg-card shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
            >
              <div class="flex items-center">
                <div
                  class="w-[60px] h-[60px] rounded-bkms-base bkms-bg-brand-soft flex items-center justify-center mr-[16px]"
                >
                  <Coffee class="w-[28px] h-[28px] animate-bounce-coffee" />
                </div>
                <div>
                  <div class="text-[20px] font-bold bkms-text-title">
                    {{ greetingText }}，
                    <span class="bg-clip-text text-transparent bg-gradient-to-r from-bkms-purple-2 to-bkms-brand-2">
                      <UserDisplay :value="userStore.userInfo.user_id" /> ~
                    </span>
                  </div>
                  <div class="text-[14px] bkms-text-secondary mt-[4px]">{{ $t('欢迎回到蓝鲸服务治理平台') }} ~</div>
                </div>
              </div>
              <Button
                theme="primary"
                @click="isShowCreateSpace = true"
              >
                <Plus
                  :height="24"
                  :width="24"
                />
                {{ $t('新建空间') }}
              </Button>
            </div>

            <!-- 最近操作区域 -->
            <div class="flex items-center justify-between mb-[16px]">
              <span class="text-[16px] font-bold bkms-text-title">{{ $t('最近操作') }}</span>
              <Button
                text
                theme="primary"
                @click="handleGoAllSpaces"
              >
                {{ $t('启用空间') }}（{{ enableSpaceCount }}）
                <i class="bkms-icon bkms-icon-expand-small rotate-270 text-[16px] bkms-text-brand"></i>
              </Button>
            </div>

            <!-- 空间卡片列表 -->
            <div :class="['grid gap-[16px]', displaySpaces.length === 1 ? 'grid-cols-1' : 'grid-cols-2']">
              <div
                v-for="(space, spaceIndex) in displaySpaces"
                :key="space.id"
                class="flex h-full flex-col overflow-hidden bkms-bg-card rounded-bkms-card shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
              >
                <!-- 卡片头部 -->
                <div class="flex shrink-0 items-center justify-between p-[16px]">
                  <div
                    class="flex items-center"
                    :class="isProcessing(space) ? 'cursor-not-allowed' : 'cursor-pointer'"
                    @click="handleOpenSpace(space)"
                  >
                    <div
                      class="w-[40px] h-[40px] rounded-bkms-base flex items-center justify-center bkms-text-inverse text-[18px] font-bold mr-[12px] shrink-0"
                      :style="{
                        backgroundColor: isProcessing(space) ? 'var(--bkms-neutral-4)' : getSpaceColor(spaceIndex),
                      }"
                    >
                      {{ getFirstChar(space?.displayName ?? '') }}
                    </div>
                    <div class="flex flex-col">
                      <span class="text-[14px] font-bold bkms-text-title">{{ space.displayName }}</span>
                      <span
                        v-if="isProcessing(space)"
                        class="mt-[2px] flex items-center text-[12px] leading-[20px] bkms-text-secondary"
                      >
                        <SvgIcon
                          class="mr-[4px] shrink-0"
                          height="14px"
                          icon="bkms-icon-loading"
                          width="14px"
                        />
                        {{ $t('初始化中') }}
                      </span>
                      <span
                        v-else
                        class="text-[12px] bkms-text-secondary"
                      >
                        {{ $t('共 {0} 个应用', [space.apps?.length ?? 0]) }}
                      </span>
                    </div>
                  </div>
                  <Button
                    :disabled="isProcessing(space)"
                    text
                    theme="primary"
                    @click="handleOpenSpace(space)"
                  >
                    {{ $t('进入空间') }}
                    <i
                      class="bkms-icon bkms-icon-expand-small rotate-270 text-[16px]"
                      :class="isProcessing(space) ? 'text-bkms-neutral-5' : 'bkms-text-brand'"
                    ></i>
                  </Button>
                </div>

                <div
                  v-if="isProcessing(space)"
                  class="flex min-h-[150px] flex-1 flex-col px-[16px] pb-[16px]"
                >
                  <div
                    class="flex flex-1 flex-col items-center justify-center rounded-bkms-card bg-bkms-neutral-8 text-[12px] leading-[20px]"
                  >
                    <span class="bkms-text-body text-[14px]">{{ $t('空间还在初始化') }}</span>
                    <span class="bkms-text-secondary mt-[4px]">{{ $t('完成后即可进入') }}</span>
                  </div>
                </div>
                <div
                  v-else
                  class="p-[16px] pt-[0]"
                >
                  <Table
                    class="w-full"
                    :data="(space.apps ?? []).slice(0, 5)"
                    :row-height="42"
                    show-overflow="tooltip"
                  >
                    <template #empty>
                      <TableException />
                    </template>
                    <TableColumn
                      field="name"
                      :label="$t('应用名称')"
                      :min-width="120"
                      show-overflow="tooltip"
                    >
                      <template #default="{ row }: { row: AppInfoOutputObj }">
                        <div class="flex items-center leading-[22px]">
                          <TypeIcon
                            classes="min-w-[40px] inline-block"
                            :framework="row.framework"
                            :language="row.language"
                            :show-label="false"
                            :type="row.type"
                          />
                          <Button
                            class="app-name-button"
                            text
                            theme="primary"
                            @click="handleShowAppDetail(space?.id ?? '', row)"
                            >{{ row.name || '--' }}</Button
                          >
                        </div>
                      </template>
                    </TableColumn>
                    <TableColumn
                      field="deployedEnvs"
                      :label="$t('已部署环境')"
                      :min-width="220"
                    >
                      <template #default="{ row }: { row: AppInfoOutputObj }">
                        <div class="flex gap-[4px]">
                          <MoreTag
                            v-if="groupEnvs(row?.deployedEnvs ?? []).length"
                            :data="groupEnvs(row?.deployedEnvs ?? [])"
                          >
                            <template #default="{ item: env }: { item: GroupedEnv }">
                              <Popover
                                :disabled="!env.envs.some(item => item.displayName || item.name)"
                                :popover-delay="[100, 0]"
                                theme="popover-dark-translucent"
                                trigger="hover"
                              >
                                <Tag :class="['mr-[4px]', env.tagClass]">
                                  {{ env.label }}（{{ env.envs.length }}）
                                </Tag>
                                <template #content>
                                  <div class="flex flex-col gap-[6px]">
                                    <div
                                      v-for="item in env.envs"
                                      :key="`${item.id}:${item.trafficLaneName ?? ''}`"
                                      class="flex items-center gap-[6px]"
                                    >
                                      <ColorIcon
                                        :icon="
                                          row.type && item?.deployStatus
                                            ? getDeployStatusInfo(row.type as AppType, item.deployStatus)?.icon
                                            : ''
                                        "
                                        :size="12"
                                      />
                                      <span>{{ item.displayName || item.name }}</span>
                                      <span class="bkms-text-secondary">
                                        （{{
                                          row.type && item?.deployStatus
                                            ? getDeployStatusInfo(row.type as AppType, item.deployStatus)?.text
                                            : '--'
                                        }}）
                                      </span>
                                    </div>
                                  </div>
                                </template>
                              </Popover>
                            </template>
                          </MoreTag>
                          <span
                            v-else
                            class="bkms-text-secondary"
                            >--</span
                          >
                        </div>
                      </template>
                    </TableColumn>
                    <TableColumn
                      field="lastOperatedAt"
                      :label="$t('最后操作时间')"
                      :min-width="100"
                    >
                      <template #default="{ row }: { row: AppInfoOutputObj }">
                        <span
                          v-bk-tooltips="{
                            content: formatRelativeTimeWithTooltip(row.lastOperatedAt).tooltip,
                            disabled: !formatRelativeTimeWithTooltip(row.lastOperatedAt).tooltip,
                          }"
                          class="bkms-text-secondary"
                          >{{ formatRelativeTimeWithTooltip(row.lastOperatedAt).text }}</span
                        >
                      </template>
                    </TableColumn>
                  </Table>
                </div>
              </div>
            </div>
          </Skeleton>
        </div>
      </div>
    </template>

    <!-- 新增空间 -->
    <TeamSpace
      v-model:is-show="isShowCreateSpace"
      @confirm="handleRefresh"
    />
  </div>
</template>

<script setup lang="ts">
  import { computed, onMounted, ref } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Button, Popover, Tag } from 'bkui-vue';
  import { Plus } from 'bkui-vue/lib/icon';
  import { useRouter } from 'vue-router';
  import { WorkspaceService } from '~/api/modules/v1';
  import { DOC_LINKS } from '~/common/const';
  import ColorIcon from '~/components/color-icon.vue';
  import MoreTag from '~/components/more-tag.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import { AppType } from '~/composables/app-type';
  import { useDeployStatusMap } from '~/composables/use-deploy-status';
  import { envTypeMap, envTypeTagClassMap } from '~/composables/use-env-manager';
  import { formatRelativeTimeWithTooltip, useGreeting } from '~/composables/use-time';
  import { useAppDetail } from '~/stores/app-detail';
  import { useSpaceStore } from '~/stores/space';
  import { useUserStore } from '~/stores/user';

  import TypeIcon from '../application/components/type-icon.vue';
  import EmptyHome from './empty-home.vue';
  import TeamSpace from './team-space.vue';
  import { useProcessingWorkspacePoll } from './use-processing-workspace-poll';
  import Coffee from '@/assets/coffee.svg';

  import type { AppDeployedEnvOutputObj, AppInfoOutputObj, WorkspaceWithAppsOutputObj } from '~/@types/v1/workspace';

  interface GroupedEnv {
    envs: AppDeployedEnvOutputObj[];
    label: string;
    tagClass: string;
  }

  const router = useRouter();
  const spaceStore = useSpaceStore();
  const userStore = useUserStore();
  const appDetailStore = useAppDetail();
  const { getDeployStatusInfo } = useDeployStatusMap();

  const skeletonLoading = ref(false);
  const isShowCreateSpace = ref(false);

  // 可用空间数量
  const enableSpaceCount = computed(
    () =>
      spaceStore.list?.filter(
        item => item.state === spaceStore.spaceState.Ready || item.state === spaceStore.spaceState.Processing,
      ).length ?? 0,
  );

  // 空间 icon 颜色循环
  const spaceColors = [
    'var(--bkms-brand-2)',
    'var(--bkms-success-2)',
    'var(--bkms-warning-2)',
    'var(--bkms-purple-2)',
    'var(--bkms-accent-orange)',
    'var(--bkms-danger-2)',
  ];

  function groupEnvs(envs: AppDeployedEnvOutputObj[]): GroupedEnv[] {
    const standardGroups: Record<string, AppDeployedEnvOutputObj[]> = {};
    const featureEnvs: AppDeployedEnvOutputObj[] = [];
    for (const env of envs) {
      if (env.kind === 'feature') {
        featureEnvs.push(env);
      } else if (env.type) {
        (standardGroups[env.type] ??= []).push(env);
      }
    }
    const groups = Object.entries(standardGroups).map(([type, envs]) => ({
      envs,
      label: envTypeMap[type]?.name ?? type,
      tagClass: envTypeTagClassMap[type],
    }));
    if (featureEnvs.length) {
      groups.push({
        envs: featureEnvs,
        label: window.i18n.t('特性'),
        tagClass: 'bg-bkms-cyan-6 text-bkms-cyan-2',
      });
    }
    return groups;
  }

  // 概览列表（含应用，接口只返回 Ready）
  const overviewList = ref<WorkspaceWithAppsOutputObj[]>([]);
  // 刚变为可进入、概览尚未返回的空间，避免卡片先消失
  const bridgingReady = ref<WorkspaceWithAppsOutputObj[]>([]);

  // 初始化中的空间排在最近操作前面。同一空间只保留一张卡片。
  const displaySpaces = computed<WorkspaceWithAppsOutputObj[]>(() => {
    const processing = spaceStore.list
      .filter(item => item.state === spaceStore.spaceState.Processing)
      .slice()
      .sort((left, right) => createdAtValue(right.createdAt) - createdAtValue(left.createdAt))
      .map(item => ({
        ...item,
        apps: [],
      }));
    const processingIds = new Set(processing.flatMap(item => (item.id ? [item.id] : [])));
    const bridge = bridgingReady.value.filter(item => item.id && !processingIds.has(item.id));
    const bridgeIds = new Set(bridge.flatMap(item => (item.id ? [item.id] : [])));
    const overview = overviewList.value.filter(
      item => !item.id || (!processingIds.has(item.id) && !bridgeIds.has(item.id)),
    );
    return [...processing, ...bridge, ...overview];
  });

  function createdAtValue(value?: string) {
    const time = Date.parse(value ?? '');
    return Number.isNaN(time) ? 0 : time;
  }

  function handleOpenSpace(space: WorkspaceWithAppsOutputObj) {
    if (isProcessing(space)) return;
    handleChangeSpace(space);
  }

  function isProcessing(space: WorkspaceWithAppsOutputObj) {
    return space.state === spaceStore.spaceState.Processing;
  }

  // 问候语
  const { greetingText } = useGreeting();

  // 获取空间首字符
  function getFirstChar(name: string) {
    return name?.charAt(0) || '?';
  }

  function getSpaceColor(index: number) {
    return spaceColors[index % spaceColors.length];
  }

  // 切换空间
  function handleChangeSpace(space: WorkspaceWithAppsOutputObj) {
    spaceStore.updateCurrentSpace(space.id ?? '');
    router.push({ name: 'app', params: { space: space.id ?? '' } });
  }

  // 跳转全部空间
  function handleGoAllSpaces() {
    router.push({ name: 'spaceList' });
  }

  // 查看接入指引
  function handleGuide() {
    window.open(`${import.meta.env.BK_DOC_URL}${DOC_LINKS.ACCESS_GUIDE}`, '_blank');
  }

  // 刷新：新建空间后重新拉取
  async function handleRefresh() {
    await Promise.all([spaceStore.handleGetWorkspaceList(), loadOverview()]);
  }

  // 进入应用详情
  function handleShowAppDetail(spaceId: string, app: AppInfoOutputObj) {
    spaceStore.updateCurrentSpace(spaceId);
    appDetailStore.setNavigationApp(spaceId, app);
    router.push({
      name: 'detail',
      params: {
        space: spaceId,
        name: app.name,
        menuName: 'info',
        type: app.type || '',
      },
    });
  }

  // 获取概览数据（空间 + 应用）
  async function loadOverview() {
    const res = await WorkspaceService.listWorkspacesOverview({ limit: 6 }).catch(() => []);
    overviewList.value = Array.isArray(res) ? res : [];
  }

  function overviewIdSet() {
    return new Set(overviewList.value.flatMap(item => (item.id ? [item.id] : [])));
  }

  // 列表已变为可进入时先留住卡片；仅当概览已包含该空间时才撤掉 bridge。
  async function revealReadySpaces(ids: string[]) {
    const done = new Set(ids.filter(Boolean));
    if (!done.size) return;

    const pinMissing = () => {
      const overviewIds = overviewIdSet();
      const existing = new Set(bridgingReady.value.flatMap(item => (item.id ? [item.id] : [])));
      const pinned = spaceStore.list.flatMap(item =>
        item.id && done.has(item.id) && !overviewIds.has(item.id) && !existing.has(item.id)
          ? [{ ...item, apps: [] }]
          : [],
      );
      if (pinned.length) bridgingReady.value = [...bridgingReady.value, ...pinned];
    };

    const releaseAppeared = () => {
      const overviewIds = overviewIdSet();
      bridgingReady.value = bridgingReady.value.filter(
        item => !item.id || !done.has(item.id) || !overviewIds.has(item.id),
      );
    };

    pinMissing();
    for (let attempt = 0; attempt < 3; attempt++) {
      await loadOverview();
      releaseAppeared();
      const overviewIds = overviewIdSet();
      if ([...done].every(id => overviewIds.has(id))) return;
    }
    // 概览仍未带回时继续保留 bridge，避免完成提示后卡片消失。
  }

  useProcessingWorkspacePoll({
    reload: () => spaceStore.refreshWorkspaceList(),
    onReady: revealReadySpaces,
  });

  onMounted(async () => {
    skeletonLoading.value = true;
    try {
      await Promise.all([spaceStore.handleGetWorkspaceList(), loadOverview()]);
    } finally {
      skeletonLoading.value = false;
    }
  });
</script>

<style lang="postcss" scoped>
  @keyframes bounce-coffee {
    0% {
      transform: translateY(0);
    }

    40% {
      transform: translateY(-6px);
    }

    100% {
      transform: translateY(0);
    }
  }

  .animate-bounce-coffee {
    animation: bounce-coffee 1.5s cubic-bezier(0.25, 0.46, 0.45, 0.94) 0.5s infinite;
  }

  :deep(.app-name-button .bk-button-text) {
    line-height: 22px;
  }
</style>
