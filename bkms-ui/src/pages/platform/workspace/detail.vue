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
  <section class="min-h-full bkms-bg-page">
    <MsHeader
      class="!shadow-none"
      :title="t('空间详情')"
      :trigger-back="handleBack"
    >
      <span class="mx-[8px] h-[20px] w-[1px] bkms-bg-title"></span>
      <span class="text-[16px] leading-[24px] bkms-text-secondary">{{ workspaceTitle }}</span>
    </MsHeader>

    <TabHeader
      v-model:active-tab="activeTab"
      :tabs="tabs"
    />

    <div
      v-show="activeTab === 'overview'"
      class="p-[24px]"
    >
      <!-- 加载失败 -->
      <BkmsException
        v-if="isError"
        class="mt-[120px]"
        :description="t('空间详情加载失败，请稍后重试')"
        scene="part"
        :title="t('加载失败')"
        type="500"
      >
        <Button
          theme="primary"
          @click="fetchWorkspaceDetail"
        >
          {{ t('重试') }}
        </Button>
      </BkmsException>

      <Skeleton
        v-else
        :loading="isLoading"
        :once="false"
      >
        <template #loading>
          <!-- 基本信息骨架屏 -->
          <div class="min-h-[160px] p-[24px] pt-[28px] mb-[24px]">
            <div class="flex items-center">
              <Layout.shape
                :height="72"
                :width="72"
              />
              <div class="flex-1 min-w-0 ml-[26px]">
                <Layout.shape
                  :height="20"
                  :width="180"
                />
                <div class="grid grid-cols-4 gap-x-[80px] mt-[8px]">
                  <Layout.formItem
                    :item-height="22"
                    :item-width="80"
                    :label-height="22"
                    :label-width="48"
                  />
                </div>
                <div class="flex mt-[8px]">
                  <Layout.shape
                    class="mr-[20px]"
                    :height="22"
                    :width="48"
                  />
                  <Layout.shape
                    :height="22"
                    width="60%"
                  />
                </div>
              </div>
            </div>
          </div>

          <!-- 快捷操作骨架屏 -->
          <div>
            <Layout.shape
              :height="42"
              width="100%"
            />
            <div class="flex items-center h-[100px] px-[120px]">
              <Layout.shape
                :height="20"
                :width="120"
              />
              <Layout.shape
                class="ml-[12px]"
                :height="20"
                :width="180"
              />
              <Layout.shape
                class="ml-[12px]"
                :height="32"
                :width="140"
              />
            </div>
          </div>
        </template>

        <!-- 空间基本信息 -->
        <div
          class="flex items-center min-h-[160px] p-[24px] pt-[28px] bkms-bg-card shadow-[0_2px_4px_0_var(--bkms-shadow-card)] rounded-bkms-card"
        >
          <!-- 首字母头像 -->
          <div
            class="relative flex shrink-0 items-center justify-center w-[72px] h-[72px] text-[32px] font-bold bkms-text-inverse rounded-bkms-base bg-bkms-brand-2"
          >
            {{ workspaceInitial }}
          </div>

          <div class="min-w-0 ml-[26px] flex flex-col">
            <div class="text-[16px] font-bold bkms-text-title truncate">
              {{ workspaceTitle }}
            </div>
            <div class="flex flex-col">
              <div class="flex flex-wrap gap-x-[80px]">
                <ProbeDetailItem
                  :label="t('状态')"
                  :line-height="22"
                >
                  <StatusIcon
                    :status="workspaceDetail?.state || ''"
                    :status-color-map="workspaceStatusColorMap"
                    :status-text-map="workspaceStatusTextMap"
                  />
                </ProbeDetailItem>
                <ProbeDetailItem
                  :label="t('创建者')"
                  :line-height="22"
                >
                  <UserDisplay :value="workspaceDetail?.creator" />
                </ProbeDetailItem>
                <ProbeDetailItem
                  :label="t('更新者')"
                  :line-height="22"
                >
                  <UserDisplay :value="workspaceDetail?.updater" />
                </ProbeDetailItem>
              </div>
              <ProbeDetailItem
                :label="t('描述')"
                :line-height="22"
                :value="workspaceDetail?.description || '--'"
              />
            </div>
          </div>
        </div>

        <!-- 镜像仓库 -->
        <BkmsContent
          class="mt-[24px] shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
          :collapsible="true"
          :edit-disabled="imageRegistryLoadFailed"
          :edit-disabled-tips="t('镜像仓库加载失败，请刷新页面后再修改')"
          :show-edit-icon="true"
          :title="t('镜像仓库')"
          @edit="handleEditImageRegistry"
        >
          <div class="flex items-center min-h-[80px] px-[120px] bkms-bg-card">
            <div
              v-if="imageRegistryLoadFailed"
              class="flex items-center text-[14px] text-bkms-danger-2"
            >
              <span>{{ t('镜像仓库加载失败') }}</span>
              <Button
                class="ml-[8px]"
                text
                theme="primary"
                @click="fetchWorkspaceDetail"
              >
                {{ t('重试') }}
              </Button>
            </div>
            <div
              v-else-if="!imageRegistry?.registry"
              class="text-[14px] bkms-text-secondary"
            >
              {{ t('暂未配置镜像仓库') }}
            </div>
            <div
              v-else
              class="flex flex-wrap gap-x-[80px]"
            >
              <ProbeDetailItem
                :label="t('仓库类型')"
                :line-height="22"
                :value="imageRegistryTypeText"
              />
              <ProbeDetailItem
                :label="t('镜像仓库地址')"
                :line-height="22"
                :value="imageRegistry.registry"
              />
              <ProbeDetailItem
                :label="t('镜像账号')"
                :line-height="22"
                :value="imageRegistry.username || '--'"
              />
              <ProbeDetailItem
                :label="t('镜像密码')"
                :line-height="22"
              >
                <SecretToggle :value="imageRegistry.password || ''" />
              </ProbeDetailItem>
            </div>
          </div>
        </BkmsContent>

        <!-- 快捷操作 -->
        <BkmsContent
          class="mt-[24px] shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
          :collapsible="true"
          :title="t('快捷操作')"
        >
          <div class="flex items-center h-[100px] px-[120px] text-[14px] bkms-text-body bkms-bg-card">
            <span>{{ t('空间权限') }}：</span>
            <span class="mr-[12px] bkms-text-title">{{ quickPermissionText }}</span>
            <!-- 管理员：退出空间 | 非管理员：成为管理员 -->
            <Button
              :class="{ 'mr-[1px]': !isCurrentUserWorkspaceAdmin }"
              :loading="isPermissionSubmitting"
              :style="{
                borderRadius: 'var(--bkms-radius-base)',
                ...(isCurrentUserWorkspaceAdmin
                  ? {}
                  : {
                      borderStartEndRadius: 'var(--bkms-radius-none)',
                      borderEndEndRadius: 'var(--bkms-radius-none)',
                    }),
              }"
              :theme="quickPermissionButtonTheme"
              @click="handleQuickPermissionAction"
            >
              {{ quickPermissionButtonText }}
            </Button>
            <!-- 非管理员可申请临时管理员 -->
            <Dropdown
              v-if="!isCurrentUserWorkspaceAdmin"
              placement="bottom-end"
              :popover-options="{ boundary: 'body', clickContentAutoHide: true }"
              trigger="click"
            >
              <Button
                class="!min-w-[32px] !px-0"
                style="
                  border-radius: var(--bkms-radius-base);
                  border-start-start-radius: var(--bkms-radius-none);
                  border-end-start-radius: var(--bkms-radius-none);
                "
                theme="primary"
              >
                <AngleDownLine class="text-[12px]" />
              </Button>
              <template #content>
                <Dropdown.DropdownMenu>
                  <Dropdown.DropdownItem @click="handleGrantWorkspaceAdmin(true)">
                    {{ t('成为临时管理员，2 小时后自动退出') }}
                  </Dropdown.DropdownItem>
                </Dropdown.DropdownMenu>
              </template>
            </Dropdown>
            <!-- 管理员可访问空间 -->
            <Button
              v-if="isCurrentUserWorkspaceAdmin"
              v-bk-tooltips="{
                content: $t('空间已停用'),
                disabled: !isWorkspaceDisabled,
              }"
              class="ml-[8px]"
              :disabled="isWorkspaceDisabled"
              text
              theme="primary"
              @click="handleVisitWorkspace"
            >
              {{ $t('访问空间') }}
              <i class="bkms-icon bkms-icon-jump-link ml-[4px]"></i>
            </Button>
          </div>
        </BkmsContent>
      </Skeleton>
    </div>

    <FeatureManagement
      v-if="hasOpenedFeatures"
      :key="workspaceID"
      :active="activeTab === 'features'"
      :workspace-id="workspaceID"
    />

    <ImageRegistryDialog
      v-model:is-show="isImageRegistryDialogShow"
      :registry="imageRegistry"
      :workspace-id="workspaceID"
      @saved="imageRegistry = $event"
    />
  </section>
</template>

<script setup lang="ts">
  import { computed, onMounted, ref, watch } from 'vue';

  import { Button, Dropdown, Message } from 'bkui-vue';
  import { AngleDownLine } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { useRoute, useRouter } from 'vue-router';
  import { PlatmgtService } from '~/api/modules/v1';
  import BkmsContent from '~/components/bkms-content.vue';
  import MsHeader from '~/components/ms-header.vue';
  import SecretToggle from '~/components/secret-toggle.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import Skeleton from '~/components/skeleton/skeleton.vue';
  import StatusIcon from '~/components/status-icon.vue';
  import TabHeader from '~/components/tab-header.vue';
  import { useSpaceStore } from '~/stores/space';
  import { useUserStore } from '~/stores/user';

  import ProbeDetailItem from '../../application/detail/app-config/components/probe-detail-item.vue';
  import FeatureManagement from './components/feature-management.vue';
  import ImageRegistryDialog from './components/image-registry-dialog.vue';

  import type { ImageRegistryOutput, WorkspaceInfoOutput } from '~/@types/v1/platmgt';

  const { t } = useI18n();
  const route = useRoute();
  const router = useRouter();
  const spaceStore = useSpaceStore();
  const userStore = useUserStore();

  const activeTab = ref('overview');
  /** 首次进入特性管理时挂载组件，切回概览后保留列表状态和尚未完成的提交。 */
  const hasOpenedFeatures = ref(false);
  const tabs = computed(() => [
    { name: 'overview', label: t('概览') },
    { name: 'features', label: t('特性管理') },
  ]);

  // --- state ---
  const workspaceDetail = ref<null | WorkspaceInfoOutput>(null);
  /** 当前用户是否为空间管理员 */
  const isCurrentUserWorkspaceAdmin = ref(false);
  const isLoading = ref(false);
  const isError = ref(false);
  const isPermissionSubmitting = ref(false);
  /** 空间当前生效的镜像仓库，含明文密码，仅通过 SecretToggle 展示 */
  const imageRegistry = ref<ImageRegistryOutput | null>(null);
  /** 与「未配置」分开：加载失败时不能打开编辑弹窗，否则会默认选中平台仓库并可能误切换 */
  const imageRegistryLoadFailed = ref(false);
  const isImageRegistryDialogShow = ref(false);
  /** 竞态控制：workspaceID 快速切换时，仅最后一次请求的结果生效 */
  const requestSequence = ref(0);

  const workspaceID = computed(() => String(route.params.workspaceID || ''));
  /** 当前登录用户名 */
  const currentUsername = computed(() => userStore.currentUsername);
  const quickPermissionText = computed(() =>
    isCurrentUserWorkspaceAdmin.value ? t('您已经是空间管理员') : t('您不具备管理权限'),
  );
  const quickPermissionButtonText = computed(() =>
    isCurrentUserWorkspaceAdmin.value ? t('退出空间') : t('成为管理员'),
  );
  const quickPermissionButtonTheme = computed(() => (isCurrentUserWorkspaceAdmin.value ? 'danger' : 'primary'));
  const isWorkspaceDisabled = computed(() => workspaceDetail.value?.state === 'Disabled');
  const workspaceTitle = computed(() => workspaceDetail.value?.displayName || workspaceID.value || '--');
  // 空间状态颜色映射
  const workspaceStatusColorMap = {
    Ready: 'green',
    Processing: 'orange',
    Disabled: 'gray',
  };
  const workspaceStatusTextMap = computed(() => ({
    Ready: t('启用中'),
    Processing: t('初始化中'),
    Disabled: t('已停用'),
  }));
  const imageRegistryTypeText = computed(() =>
    imageRegistry.value?.type === 'external' ? t('外部镜像仓库') : t('平台镜像仓库'),
  );
  /** 空间名称首字母，用于头像展示 */
  const workspaceInitial = computed(() => {
    const name = (workspaceDetail.value?.displayName || workspaceDetail.value?.id || workspaceID.value).trim();
    return Array.from(name)[0] || '--';
  });

  /** 拉取镜像仓库。失败时返回 failed，避免和「确实未配置」共用同一个空值 */
  async function fetchImageRegistry(id: string) {
    try {
      const registry = await PlatmgtService.getPlatWorkspaceImageRegistry(
        { workspaceID: id },
        { interceptorErr: false, validateCode: false },
      );
      return { registry, failed: false };
    } catch {
      return { registry: null, failed: true };
    }
  }

  /** 查询当前用户空间管理员状态，驱动快捷操作按钮的展示状态 */
  async function fetchWorkspaceAdminStatus(id: string) {
    if (!currentUsername.value) {
      isCurrentUserWorkspaceAdmin.value = false;
      return;
    }

    const roleStatus = await PlatmgtService.getWorkspaceRoleStatus(
      {
        workspaceID: id,
        roleCode: 'admin',
        username: currentUsername.value,
      },
      { interceptorErr: false, validateCode: false },
    ).catch(() => ({ hasRole: false }));
    isCurrentUserWorkspaceAdmin.value = !!roleStatus.hasRole;
  }

  async function fetchWorkspaceDetail() {
    if (!workspaceID.value) return;

    const currentSequence = ++requestSequence.value;
    isLoading.value = true;
    isError.value = false;

    try {
      const [detail, registryState] = await Promise.all([
        PlatmgtService.getPlatWorkspace({ workspaceID: workspaceID.value }),
        // 镜像仓库加载失败只影响这张卡片，不让整个详情页进入失败态
        fetchImageRegistry(workspaceID.value),
        fetchWorkspaceAdminStatus(workspaceID.value),
      ]);
      if (currentSequence !== requestSequence.value) return; // 丢弃过期请求
      workspaceDetail.value = detail;
      imageRegistry.value = registryState.registry;
      imageRegistryLoadFailed.value = registryState.failed;
    } catch {
      if (currentSequence !== requestSequence.value) return;
      workspaceDetail.value = null;
      imageRegistry.value = null;
      imageRegistryLoadFailed.value = false;
      isCurrentUserWorkspaceAdmin.value = false;
      isError.value = true;
    } finally {
      if (currentSequence === requestSequence.value) {
        isLoading.value = false;
      }
    }
  }

  function handleBack() {
    router.push({
      name: 'platformItem',
      params: {
        menuName: 'workspace',
      },
    });
  }

  /** 仓库状态未知时不打开弹窗，弹窗会把空配置默认成平台仓库 */
  function handleEditImageRegistry() {
    if (imageRegistryLoadFailed.value) return;

    isImageRegistryDialogShow.value = true;
  }

  /** 授予当前用户空间管理员身份，isTemporary=true 表示临时管理员 */
  async function handleGrantWorkspaceAdmin(isTemporary: boolean) {
    if (!validateQuickPermissionContext()) return;

    await submitPermissionRequest(
      PlatmgtService.grantWorkspaceAdmin({ workspaceID: workspaceID.value, isTemporary }, { validateCode: false }),
    );
  }

  /** 主按钮操作：管理员退出空间，非管理员成为永久管理员 */
  async function handleQuickPermissionAction() {
    if (!validateQuickPermissionContext()) return;

    await submitPermissionRequest(
      isCurrentUserWorkspaceAdmin.value
        ? PlatmgtService.revokeWorkspaceAdmin({ workspaceID: workspaceID.value }, { validateCode: false })
        : PlatmgtService.grantWorkspaceAdmin(
            {
              workspaceID: workspaceID.value,
              isTemporary: false,
            },
            { validateCode: false },
          ),
    );
  }

  /** 跳转至空间内应用列表 */
  function handleVisitWorkspace() {
    if (!workspaceID.value || isWorkspaceDisabled.value) return;

    router.push({
      name: 'app',
      params: {
        space: workspaceID.value,
      },
    });
  }

  /** 统一处理权限变更请求，成功后刷新当前用户管理员状态 */
  async function submitPermissionRequest(permissionRequest: Promise<unknown>) {
    if (isPermissionSubmitting.value) return;

    isPermissionSubmitting.value = true;
    try {
      const isSuccess = await permissionRequest.then(() => true).catch(() => false);
      if (!isSuccess) return;

      await spaceStore.handleGetWorkspaceList();
      await fetchWorkspaceAdminStatus(workspaceID.value);
      Message({
        message: t('操作成功'),
        theme: 'success',
      });
    } finally {
      isPermissionSubmitting.value = false;
    }
  }

  /** 校验快捷权限操作所需的空间 ID 和当前用户名 */
  function validateQuickPermissionContext() {
    if (!workspaceID.value || !currentUsername.value) {
      Message({
        message: t('当前用户信息获取失败，请刷新后重试'),
        theme: 'warning',
      });
      return false;
    }

    return true;
  }

  watch(activeTab, tab => {
    if (tab === 'features') hasOpenedFeatures.value = true;
  });
  watch(workspaceID, fetchWorkspaceDetail);

  onMounted(async () => {
    if (!userStore.currentUsername) {
      await userStore.getRoleInfo();
    }
    fetchWorkspaceDetail();
  });
</script>

<style lang="postcss" scoped>
  /* 折叠面板标题背景 */
  :deep(.bkms-content-title) {
    background-color: var(--bkms-bg-title);
  }
</style>
