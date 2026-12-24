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
  <Skeleton
    class="bkms-bg-card p-[24px] rounded-bkms-card"
    :loading="isLoading"
  >
    <template #loading>
      <div class="flex">
        <Layout.shape
          :height="80"
          :width="80"
        />
        <div class="ml-[16px]">
          <Layout.shape
            class="mt-[10px] !block"
            :height="18"
            :width="200"
          />
          <Layout.shape
            class="mt-[24px] mb-[24px] !block"
            :height="18"
            :width="400"
          />
          <Layout.shape class="mr-[8px]" />
          <Layout.shape class="mr-[8px]" />
        </div>
      </div>
      <Layout.shape
        class="mt-[60px]"
        :height="28"
        width="100%"
      />
      <div class="grid grid-cols-2 gap-4 text-[12px] mt-[16px] pl-[80px]">
        <Layout.formItem
          :item-height="18"
          :label-height="18"
        />
        <Layout.formItem
          :item-height="18"
          :label-height="18"
        />
        <Layout.formItem
          :item-height="18"
          :label-height="18"
        />
      </div>
      <Layout.shape
        class="mt-[24px]"
        :height="28"
        width="100%"
      />
      <div class="grid grid-cols-2 gap-4 text-[12px] mt-[16px] pl-[80px]">
        <Layout.formItem
          :item-height="18"
          :label-height="18"
        />
        <Layout.formItem
          :item-height="18"
          :label-height="18"
        />
      </div>
      <Layout.shape
        class="mt-[24px]"
        :height="28"
        width="100%"
      />
      <FlexRow
        average
        class="mt-[16px] px-[40px]"
        lclass="flex items-center"
        rclass="flex justify-end ml-[8px]"
      >
        <template #left>
          <Layout.shape
            :height="32"
            :width="100"
          />
          <Layout.shape
            class="ml-[16px] flex-1 max-w-[490px]"
            :height="32"
          />
          <Layout.shape
            class="ml-[8px]"
            :height="32"
            :width="72"
          />
        </template>
        <template #right>
          <Layout.shape
            class="flex-1 max-w-[400px]"
            :height="32"
          />
        </template>
      </FlexRow>
      <Layout.table class="mt-[16px] px-[40px]" />
    </template>
    <!-- 基本信息 -->
    <div
      class="w-[clac(100% - 80px)] min-h-[172px] bkms-bg-card p-[24px] flex shadow-[0_2px_4px_0_var(--bkms-shadow-card)] rounded-bkms-card"
    >
      <div class="w-[80px]">
        <div class="w-[100%] h-[80px] bkms-bg-brand-soft rounded-bkms-card flex items-center justify-center">
          <span class="bkms-icon bkms-icon-space-basic text-[38px] bkms-text-brand"></span>
        </div>
      </div>
      <div class="w-full">
        <div class="mx-[16px] mt-[10px]">
          <EditBlock
            class="h-[30px]"
            :disabled="curSpace?.state !== spaceStore.spaceState.Ready"
            :loading="isLoading"
            @cancel="() => handleCancel('displayName')"
            @confirm="handleConfirm"
          >
            <template #text>
              <span class="font-bold mr-[5px]">{{ curSpace?.displayName || '--' }}</span>
              <span class="ml-[5px] mr-[5px] text-[12px] bkms-text-secondary">
                {{ curSpace?.id ? `( ${curSpace?.id} )` : '' }}
              </span>
            </template>
            <template #edit="{ focus }">
              <Input
                :ref="(el: InputType) => focus(el, 'input')"
                v-model="formData.displayName"
                class="mr-[8px] w-[300px]"
                :maxlength="24"
                :minlength="2"
                :placeholder="$t('请输入')"
              />
            </template>
          </EditBlock>
          <div class="flex mt-[10px]">
            <span class="text-[12px]">{{ $t('空间描述') }}：</span>
            <EditBlock
              :disabled="curSpace?.state !== spaceStore.spaceState.Ready"
              :loading="isLoading"
              @cancel="() => handleCancel('description')"
              @confirm="handleConfirm"
            >
              <template #text>
                <span class="text-[12px] mr-[5px]">{{ curSpace?.description || '--' }}</span>
              </template>
              <template #edit="{ focus }">
                <Input
                  :ref="(el: InputType) => focus(el, 'input')"
                  v-model="formData.description"
                  class="mr-[8px] w-[300px]"
                  :placeholder="$t('请输入')"
                  type="textarea"
                />
              </template>
            </EditBlock>
          </div>
        </div>
        <div class="ml-[16px] mt-[24px]">
          <Button
            v-if="frontendFeaturesStore.enableLinkedSystemResStateChange"
            class="w-[88px]"
            :disabled="curSpace?.state !== spaceStore.spaceState.Ready"
            @click="isShowStateDialog = true"
          >
            {{ $t('停用') }}
          </Button>
          <PopConfirm
            v-else
            :content="$t('停用后将无法使用，请谨慎操作！')"
            :disabled="curSpace?.state !== spaceStore.spaceState.Ready"
            placement="top"
            :title="$t('确定停用该空间？')"
            trigger="click"
            width="280"
            @confirm="handleChangeStatusLegacy"
          >
            <Button class="w-[88px]">
              {{ $t('停用') }}
            </Button>
          </PopConfirm>
        </div>
      </div>
    </div>

    <div
      class="w-[clac(100% - 80px)] bkms-bg-card p-[24px] mt-[16px] shadow-[0_2px_4px_0_var(--bkms-shadow-card)] rounded-bkms-card"
    >
      <!-- 空间仓库 -->
      <BkmsContent :title="$t('镜像仓库')">
        <div class="grid grid-cols-4 gap-4 mt-[16px] text-[12px] w-full pl-[80px] place-items-center">
          <FieldItem
            :field-value="$t('类型')"
            :value="spaceStore.getRepositoryTypeName(curSpace?.imageRegistryType)"
          />
          <FieldItem
            class="col-span-3"
            :field-value="$t('仓库地址')"
            :value="curSpace?.imageRegistry?.registry"
            value-max-width="100%"
          />
          <FieldItem
            class="col-span-4"
            :field-value="$t('仓库凭证')"
          >
            <template #value>
              <SecretToggle
                v-if="curSpace?.imageRegistry"
                :before-show="handleCredentialReveal"
                :disabled="!canViewCredential"
                :disabled-tip="credentialDisabledTip"
                :value="imageRegistryInfo.display"
              />
              <span
                v-if="curSpace?.imageRegistry"
                v-bk-tooltips="credentialCopyTip"
              >
                <Copy
                  class="ml-[6px]"
                  :class="canViewCredential ? 'cursor-pointer hover:bkms-text-brand' : 'cursor-not-allowed opacity-40'"
                  fill="var(--bkms-neutral-4)"
                  :title="$t('复制')"
                  @click="handleCopyCredential"
                >
                </Copy>
              </span>
            </template>
          </FieldItem>
        </div>
      </BkmsContent>
      <!-- 关联项目 -->
      <BkmsContent
        class="mt-[24px]"
        :title="$t('关联项目')"
      >
        <div class="grid grid-cols-4 gap-4 mt-[16px] text-[12px] w-full pl-[80px] place-items-center">
          <FieldItem
            :field-value="$t('项目 ID')"
            :value="curSpace?.bkSystems?.bkCIProjectID"
          />
          <FieldItem
            class="col-span-3"
            :field-value="$t('涉及的平台项目')"
          >
            <template #value>
              <div class="flex">
                <div>{{ $t('蓝盾') }}</div>
                <Share
                  class="bkms-text-brand mx-[5px] cursor-pointer"
                  @click="() => handleToLink('devops', curSpace?.bkSystems?.bkCIProjectID)"
                >
                </Share>
                <span>，</span>
              </div>
              <div class="flex">
                <div>{{ $t('容器项目') }}</div>
                <Share
                  class="bkms-text-brand mx-[5px] cursor-pointer"
                  @click="() => handleToLink('bcs', curSpace?.bkSystems?.bkBCSProjectCode)"
                >
                </Share>
                <span>，</span>
              </div>
              <div class="flex">
                <div>{{ $t('监控') }}</div>
                <Share
                  class="bkms-text-brand mx-[5px] cursor-pointer"
                  @click="() => handleToLink('monitor', curSpace?.bkSystems?.bkMonitorProjectID)"
                >
                </Share>
              </div>
            </template>
          </FieldItem>
        </div>
      </BkmsContent>
    </div>
  </Skeleton>
  <WorkspaceStateDialog
    v-if="frontendFeaturesStore.enableLinkedSystemResStateChange"
    v-model:is-show="isShowStateDialog"
    :workspace="curSpace"
    @done="handleStateChanged"
  />
</template>

<script setup lang="ts">
  import { computed, onMounted, reactive, ref } from 'vue';

  import { Button, Input, Message, PopConfirm } from 'bkui-vue';
  import { Copy, Share } from 'bkui-vue/lib/icon';
  import { cloneDeep } from 'lodash-es';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { UpdateWorkspaceInfoRequest, WorkspaceDetailOutputObj } from '~/@types/v1/workspace';
  import { WorkspaceService } from '~/api/modules/v1';
  import { BUILTIN_ROLE } from '~/common/permissions';
  import BkmsContent from '~/components/bkms-content.vue';
  import EditBlock from '~/components/edit-block.vue';
  import FieldItem from '~/components/field-item.vue';
  import FlexRow from '~/components/flex-row.vue';
  import SecretToggle from '~/components/secret-toggle.vue';
  import Layout from '~/components/skeleton/skeleton-layout';
  import WorkspaceStateDialog from '~/components/workspace-state-dialog/workspace-state-dialog.vue';
  import { useCopy } from '~/composables/use-copy';
  import { useImageRegistryCredential } from '~/composables/use-image-registry-credential';
  import useToLink from '~/composables/use-to-link';
  import { useFrontendFeaturesStore } from '~/stores/frontend-features';
  import { useSpaceStore } from '~/stores/space';
  import { useSpaceRolesStore } from '~/stores/space-roles';
  import { useUserStore } from '~/stores/user';

  import type { InputType } from 'bkui-vue/lib/input/input';

  const router = useRouter();
  const spaceStore = useSpaceStore();
  const spaceRolesStore = useSpaceRolesStore();
  const userStore = useUserStore();
  const { t } = useI18n();
  const frontendFeaturesStore = useFrontendFeaturesStore();
  const { handleToLink } = useToLink();
  const { copyText } = useCopy();

  const defaultData: Partial<WorkspaceDetailOutputObj> = {
    id: '',
    displayName: '',
    description: '',
  };
  const formData = reactive(cloneDeep(defaultData));

  // 取消修改
  async function handleCancel(properties: keyof Pick<WorkspaceDetailOutputObj, 'description' | 'displayName'>) {
    if (curSpace.value) {
      formData[properties] = curSpace.value[properties];
    }
  }

  // 停用（新版走关联资源弹窗；旧版 PopConfirm 确认后直接停用空间）
  const isShowStateDialog = ref(false);
  async function handleChangeStatusLegacy() {
    await WorkspaceService.setWorkspaceState({
      workspaceID: spaceStore.currentSpace,
      state: 'Disabled',
    });
    // 返回类型为 EmptyResponse，停用后直接跳转至首页
    router.replace({ name: 'home' });
  }
  // 基本信息修改
  async function handleConfirm() {
    try {
      isLoading.value = true;
      const params: UpdateWorkspaceInfoRequest = {
        workspaceID: spaceStore.currentSpace,
        displayName: formData.displayName || '',
        description: formData.description || '',
      };
      await spaceStore.handleUpdateWorkspace(params);
      await spaceStore.handleGetWorkspaceList();
      getWorkspaceDetail();
    } catch (err) {
      console.error(err);
    } finally {
      isLoading.value = false;
    }
  }

  function handleStateChanged() {
    // 停用后空间不可访问，直接回到首页
    router.replace({ name: 'home' });
  }

  const isLoading = ref(false);
  const curSpace = ref<WorkspaceDetailOutputObj>();

  // 详情接口不再返回密码，只有用户查看/复制时才按需请求凭据接口
  const { credential, loadCredential } = useImageRegistryCredential();
  const imageRegistryInfo = computed(() => {
    const { username = '', password = '' } = credential.value || {};
    if (!password) {
      return { display: '', copy: '' };
    }
    return {
      display: `${username}：${password}`,
      copy: `${username} ${password}`,
    };
  });

  // 获取空间详情
  async function getWorkspaceDetail() {
    try {
      isLoading.value = true;
      const curRowData = await WorkspaceService.getWorkspace(
        {
          workspaceID: spaceStore.currentSpace,
        },
        { validateCode: false },
      );
      curSpace.value = curRowData;
      Object.assign(formData, curRowData);
    } catch (err) {
      console.error(err);
    } finally {
      isLoading.value = false;
    }
  }

  const credentialDisabledTip = t('没有查看权限，请联系空间管理员');
  // credentialViewable 由后端给出，是权限判断的依据；旧环境未返回时回退到角色列表里的管理员成员
  const canViewCredential = computed(() => {
    const viewable = curSpace.value?.imageRegistry?.credentialViewable;
    if (typeof viewable === 'boolean') return viewable;
    if (userStore.roleInfo?.platRoleCode === 'admin') return true;
    const username = userStore.currentUsername;
    const adminRole = spaceRolesStore.roles.find(role => role.roleCode === BUILTIN_ROLE.ADMIN);
    return !!username && !!adminRole?.members?.includes(username);
  });
  const credentialCopyTip = computed(() => (canViewCredential.value ? t('复制凭据信息') : credentialDisabledTip));

  async function handleCopyCredential() {
    if (!canViewCredential.value) return;
    if (!(await loadCredentialForUser())) return;
    const { copy } = imageRegistryInfo.value;
    if (copy) copyText(copy);
  }

  async function handleCredentialReveal() {
    return loadCredentialForUser();
  }

  async function loadCredentialForUser() {
    try {
      await loadCredential(spaceStore.currentSpace);
      return true;
    } catch (err) {
      console.error(err);
      Message({ theme: 'error', message: t('获取凭证失败，请稍后重试') });
      return false;
    }
  }

  onMounted(() => {
    getWorkspaceDetail();
  });
</script>
