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
  <div
    ref="rootRef"
    class="git-repository-form"
    :class="`layout-${layout}`"
    data-testid="git-repository-form"
  >
    <FormItem
      v-if="sourceProviders.providers.length > 1"
      :label="$t('代码仓库')"
      :label-width="labelWidth"
      required
    >
      <Select
        data-testid="git-repo-provider"
        :model-value="provider?.name"
        @change="controller.selectProvider"
      >
        <Select.Option
          v-for="source in sourceProviders.providers"
          :key="source.name"
          :name="source.displayName"
          :value="source.name"
        />
      </Select>
    </FormItem>
    <div
      v-if="featuresLoading"
      class="bkms-text-secondary text-[12px]"
    >
      {{ $t('正在加载代码仓库配置') }}
    </div>
    <div
      v-else-if="featuresError"
      class="text-bkms-danger-2 text-[12px]"
    >
      {{ $t('代码仓库配置加载失败') }}
      <Button
        text
        theme="primary"
        @click="controller.retryFeatures"
        >{{ $t('重试') }}</Button
      >
    </div>
    <div
      v-else-if="showPassword"
      class="git-credentials-panel p-[16px] mb-[20px] bkms-bg-subtle rounded-bkms-tag"
      data-testid="git-repo-credentials"
      :style="layout === 'horizontal' ? { marginLeft: `${labelWidth}px` } : undefined"
    >
      <div
        class="mb-[24px]"
        :class="{ 'is-error': fieldErrors.repoURL }"
      >
        <label class="required block mb-[6px] text-[14px] leading-[20px] bkms-text-body">{{ $t('代码库') }}</label>
        <div class="flex-1 min-w-0">
          <Input
            ref="urlRef"
            v-model.trim="formConfig.repoURL"
            data-testid="git-repo-url"
            :placeholder="$t('请输入 HTTP(S) 仓库地址，如 https://git.example.com/group/app.git')"
          />
          <div
            v-if="fieldErrors.repoURL"
            class="git-field-error mt-[4px] text-[12px] text-bkms-danger-2"
          >
            {{ fieldErrors.repoURL }}
          </div>
        </div>
      </div>
      <div
        class="mb-[24px]"
        :class="{ 'is-error': fieldErrors.username }"
      >
        <label class="block mb-[6px] text-[14px] leading-[20px] bkms-text-body">{{ $t('仓库账号') }}</label>
        <div class="flex-1 min-w-0">
          <Input
            ref="usernameRef"
            v-model.trim="username"
            data-testid="git-repo-username"
            :placeholder="$t('请输入仓库账号')"
          />
          <div
            v-if="fieldErrors.username"
            class="git-field-error mt-[4px] text-[12px] text-bkms-danger-2"
          >
            {{ fieldErrors.username }}
          </div>
        </div>
      </div>
      <div class="git-repository-password mb-[8px]">
        <label class="block mb-[6px] text-[14px] leading-[20px] bkms-text-body">{{ $t('仓库密码') }}</label>
        <div class="flex-1 min-w-0">
          <PasswordInput
            v-model="formConfig.password"
            credential-mode
            data-testid="git-repo-password"
            :has-credential="hasSavedCredential"
            :is-edit-mode="isEditMode"
          />
          <div class="git-repository-hint mt-[4px] text-[12px] leading-[20px] bkms-text-secondary">
            {{ $t('用于拉取私有仓库，保存后不再显示。修改账号时需要重新填写密码') }}
          </div>
          <div
            v-if="isEditMode && !!formConfig.password"
            class="git-repository-hint mt-[4px] text-[12px] leading-[20px] text-bkms-warning-2"
          >
            {{ $t('密码已修改，保存后生效') }}
          </div>
        </div>
      </div>
      <Button
        data-testid="git-repo-check"
        :loading="status === 'checking'"
        text
        theme="primary"
        @click="controller.testConnectivity"
      >
        {{ $t('连通测试') }}
      </Button>
      <Alert
        v-if="status === 'success' || status === 'error'"
        class="git-connectivity-result mt-[8px]"
        data-testid="git-repo-result"
        :theme="status === 'success' ? 'success' : 'danger'"
      >
        <template #title>
          <span v-if="status === 'success'">
            {{ $t('连接成功') }}，
            <i18n-t
              keypath="已成功连接到代码仓库 {0}"
              tag="span"
            >
              <strong>{{ formConfig.repoURL }}</strong>
            </i18n-t>
          </span>
          <span v-else>{{ message }}</span>
        </template>
      </Alert>
    </div>
    <FormItem
      v-else-if="provider?.spec === 'bkci_git'"
      :label="$t('代码库')"
      :label-width="labelWidth"
      required
    >
      <GitSelector
        v-model="formConfig.repoURL"
        :workspace="workspace"
        @change="handleProjectChange"
        @init="handleProjectInit"
      />
      <div
        v-if="fieldErrors.repoURL"
        class="git-field-error mt-[4px] text-[12px] text-bkms-danger-2"
      >
        {{ fieldErrors.repoURL }}
      </div>
    </FormItem>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue';

  import { Alert, Button, Form, Input, Select } from 'bkui-vue';
  import GitSelector from '~/components/git-selector.vue';
  import PasswordInput from '~/components/password-input.vue';
  import { useGitRepositoryCredentials } from '~/composables/use-git-repository-credentials';
  import { useSourceProvidersStore } from '~/stores/source-providers';

  import type { BkCIOAuthGitProjectOutput } from '~/@types/v1/bkintegrations-bkci';
  import type { GitRepositoryConfig, GitRepositoryController } from '~/composables/use-git-repository-credentials';

  const props = withDefaults(
    defineProps<{
      baseline?: GitRepositoryConfig;
      config: GitRepositoryConfig;
      controller?: GitRepositoryController;
      isEditMode?: boolean;
      labelWidth?: number;
      layout?: 'horizontal' | 'vertical';
      workspace: string;
    }>(),
    { isEditMode: false, layout: 'vertical', labelWidth: 120, baseline: undefined, controller: undefined },
  );
  const emit = defineEmits<{ change: [project: BkCIOAuthGitProjectOutput] }>();
  // 与同类表单一致，直接编辑父组件持有的表单数据。
  const formConfig = computed(() => props.config);
  const sourceProviders = useSourceProvidersStore();
  const controller =
    props.controller ??
    useGitRepositoryCredentials({
      getConfig: () => props.config,
      workspace: () => props.workspace,
      isEditMode: props.isEditMode,
      getBaseline: () => props.baseline,
    });
  const {
    provider,
    showPassword,
    hasSavedCredential,
    username,
    fieldErrors,
    status,
    message,
    featuresLoading,
    featuresError,
  } = controller;
  const rootRef = ref<HTMLElement>();
  const urlRef = ref<InstanceType<typeof Input>>();
  const usernameRef = ref<InstanceType<typeof Input>>();
  const FormItem = Form.FormItem;

  async function ensureReady() {
    const ready = await controller.ensureReady();
    if (!ready) focus();
    return ready;
  }
  function focus() {
    rootRef.value?.scrollIntoView?.({ behavior: 'smooth', block: 'center' });
    const field = fieldErrors.value.username ? usernameRef : urlRef;
    field.value?.focus();
  }
  function handleProjectChange(project: BkCIOAuthGitProjectOutput) {
    handleProjectInit(project);
    emit('change', project);
  }
  function handleProjectInit(project: BkCIOAuthGitProjectOutput) {
    formConfig.value.repoAlias = project.alias;
  }
  defineExpose({ ensureReady, invalidate: controller.invalidate, focus, username });
</script>

<style lang="postcss" scoped>
  /* 错误态描红需穿透 bkui 输入框内部结构，官方未暴露可用的状态类 */
  .is-error :deep(.bk-input) {
    border-color: var(--bkms-danger-2);
    box-shadow: none;
  }

  .git-connectivity-result.bk-alert-success {
    border: 1px solid var(--bkms-success-4);
  }

  .git-connectivity-result.bk-alert-danger {
    border: 1px solid var(--bkms-danger-5);
  }

  label.required::after {
    margin-left: 4px;
    color: var(--bkms-danger-2);
    content: '*';
  }
</style>
