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
  <ScrollLayout
    class="bkms-bg-page"
    content-class="w-full relative !flex-1"
  >
    <Alert
      v-if="error"
      class="m-[24px]"
      theme="warning"
    >
      <template #title>
        {{ $t('应用运行时目录加载失败，请重试') }}
        <Button
          text
          theme="primary"
          @click="load"
          >{{ $t('重试') }}</Button
        >
      </template>
    </Alert>
    <div
      v-else-if="loading"
      class="flex justify-center p-[40px]"
    >
      <Loading
        mode="spin"
        theme="primary"
      />
    </div>
    <template v-else-if="runtime && form">
      <div
        v-if="step === 2"
        class="w-full max-w-[1400px] p-[20px]"
      >
        <ToggleCard
          class="bkms-bg-card rounded-bkms-card shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
          :name="$t('应用模板')"
          type="normal"
        >
          <!-- 与下方 ParamConfig 的表单项对齐：左侧让出 label 宽度（label-width 135），右侧与输入框右边缘齐平 -->
          <div
            class="pb-[20px]"
            style="
              padding-right: clamp(24px, calc((100vw - 910px) / 2), 245px);
              padding-left: calc(clamp(24px, calc((100vw - 910px) / 2), 245px) + 135px);
            "
          >
            <div class="flex items-center rounded-bkms-base bkms-bg-page px-[16px] py-[12px]">
              <span class="template-summary-icon">
                <TypeIcon
                  :framework="framework"
                  :language="language"
                  :show-label="false"
                  :size="32"
                  :type="APP_TYPES.BKMS_APP"
                />
              </span>
              <div class="ml-[12px] min-w-0 flex-1">
                <div class="text-[14px] font-bold leading-[22px] bkms-text-title">{{ selectedLabel }}</div>
                <div class="mt-[2px] text-[12px] leading-[18px] bkms-text-secondary">
                  {{ $t(selectedDescription) }}
                </div>
              </div>
              <Button
                class="ml-[16px] shrink-0"
                text
                theme="primary"
                @click="changeTemplate"
                >{{ $t('更换') }}</Button
              >
            </div>
          </div>
        </ToggleCard>
        <ParamConfig
          :key="`${framework}:${language}`"
          ref="paramRef"
          class="mt-[16px]"
          :form="form"
          :git-controller="gitController"
          :platform-build-supported="isRuntimeModSupported(runtime, 'platformBuild')"
          :requires-builder-image="isPlatformBuilderImageRequired(runtime)"
        />
      </div>
      <TrpcAppConfig
        v-else-if="step === 3 && form.framework === APP_FRAMEWORKS.TRPC"
        :key="`trpc:${framework}:${language}`"
        ref="trpcRef"
        :content="form.frameworkConfigFile.content"
        :editor-lang="editorLang"
        :editor-title="form.frameworkConfigFile.name"
        :language="language"
        :selected-template-id="frameworkTemplateId"
        :value="{ appModelSpec: form.appModelSpec }"
        :workspace-id="workspaceID"
        @template-loading="appConfigTemplateLoading = $event"
      />
      <TafAppConfig
        v-else-if="step === 3 && form.framework === APP_FRAMEWORKS.TAF"
        :key="`taf:${framework}:${language}`"
        ref="tafRef"
        :editor-lang="editorLang"
        :language="language"
        :selected-template-id="frameworkTemplateId"
        :value="tafValue"
        :workspace-id="workspaceID"
        @template-loading="appConfigTemplateLoading = $event"
      />
      <Result
        v-else-if="step === 4"
        :app-type="createdType"
        :data="result"
        @recreate="recreate"
      />
    </template>
    <template #footer>
      <div
        v-if="runtime && form && step !== 4"
        class="flex justify-center gap-[8px] bkms-bg-card py-[10px] shadow-[0_-3px_4px_0_var(--bkms-shadow-header)]"
      >
        <Button
          class="min-w-[88px]"
          :disabled="submitting"
          @click="previous"
          >{{ $t('上一步') }}</Button
        >
        <Button
          v-if="step === 2 && hasFrameworkFile"
          class="min-w-[88px]"
          :loading="submitting"
          theme="primary"
          @click="next"
          >{{ $t('下一步') }}</Button
        >
        <Button
          v-else
          class="min-w-[88px]"
          :disabled="step === 3 && appConfigTemplateLoading"
          :loading="submitting"
          theme="primary"
          @click="createApp"
          >{{ $t('创建') }}</Button
        >
        <Button
          class="min-w-[88px]"
          :disabled="submitting"
          @click="cancel"
          >{{ $t('取消') }}</Button
        >
      </div>
    </template>
  </ScrollLayout>
</template>
<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';

  import { Alert, Button, Loading } from 'bkui-vue';
  import { useRoute, useRouter } from 'vue-router';
  import { AppService } from '~/api/modules/v1/app';
  import { APP_FRAMEWORKS, APP_LANGUAGES, APP_TEMPLATES, APP_TYPES } from '~/common/app-types';
  import { type IAppType, getAppDisplayLabel } from '~/composables/app-type';
  import {
    getFrameworkFileFormat,
    isPlatformBuilderImageRequired,
    isRuntimeModSupported,
  } from '~/composables/use-app-runtime';
  import { useFocusOnErrorField } from '~/composables/use-focus-on-error-field';
  import { serializeGitRepository, useGitRepositoryCredentials } from '~/composables/use-git-repository-credentials';
  import useLeaveConfirm from '~/composables/use-leave-confirm';
  import TypeIcon from '~/pages/application/components/type-icon.vue';
  import { useAppDetail } from '~/stores/app-detail';
  import { useSourceProvidersStore } from '~/stores/source-providers';

  import Result, { type IResultData } from '../../result.vue';
  import TafAppConfig from '../taf/app-config.vue';
  import TrpcAppConfig from '../trpc/app-config.vue';
  import trpcTemplate from '../trpc/trpc-go-template.yaml?raw';
  import ParamConfig from './param-config.vue';
  import {
    type BKMSAppForm,
    buildBKMSAppPayload,
    createBKMSAppForm,
    findRuntime,
    useRuntimeDefinitions,
  } from './use-create-app';

  const props = defineProps({ step: { type: Number, default: 2 } });
  const emit = defineEmits(['update-step', 'update-text', 'next', 'pre']);
  const route = useRoute();
  const router = useRouter();
  const appDetailStore = useAppDetail();
  const sourceProviders = useSourceProvidersStore();
  const { focusOnErrorField } = useFocusOnErrorField();
  const { definitions, loading, error, load } = useRuntimeDefinitions();
  const form = ref<BKMSAppForm | null>(null);
  const { confirmBox, forceCleanDirtyTag } = useLeaveConfirm(computed(() => form.value || {}));
  const paramRef = ref<InstanceType<typeof ParamConfig> | null>(null);
  const trpcRef = ref<InstanceType<typeof TrpcAppConfig> | null>(null);
  const tafRef = ref<InstanceType<typeof TafAppConfig> | null>(null);
  const submitting = ref(false);
  // 当前套用的框架配置模板 ID：父组件跨步骤常驻，保存后重新进入配置步骤时传回选择器，
  // 使其仅回显选中项而不重新套用默认模板，避免覆盖已编辑的框架配置内容
  const frameworkTemplateId = ref('');
  // 第 3 步框架配置模板切换/初始化未完成时禁用「创建」：窗口期内收集到的是旧模板内容
  const appConfigTemplateLoading = ref(false);
  const createdType = ref<IAppType>(APP_TYPES.BKMS_APP);
  const result = ref<IResultData>({ status: 'CREATING', name: '', msg: '' });
  const workspaceID = computed(() => String(route.params.space || ''));
  const gitController = useGitRepositoryCredentials({
    getConfig: () => form.value?.buildConfig.repoBuildConfig,
    workspace: () => workspaceID.value,
    active: () => form.value?.buildConfig.sourceType === 'codeRepository',
  });
  const framework = computed(() => (typeof route.query.framework === 'string' ? route.query.framework : ''));
  const language = computed(() => (typeof route.query.language === 'string' ? route.query.language : ''));
  function clearBuildPasswords() {
    if (!form.value) return;
    delete form.value.buildConfig.repoBuildConfig.password;
    delete form.value.buildConfig.imageBuildConfig.password;
  }

  // 离开页面后，迟到的校验和创建响应不再推进步骤或写入全局应用上下文。
  let disposed = false;
  onBeforeUnmount(() => {
    disposed = true;
    clearBuildPasswords();
  });
  const runtime = computed(() => findRuntime(definitions.value, framework.value, language.value));
  const hasFrameworkFile = computed(() => isRuntimeModSupported(runtime.value, 'frameworkFile'));
  const editorLang = computed(() =>
    getFrameworkFileFormat(runtime.value) === 'taf' ? 'xml' : getFrameworkFileFormat(runtime.value),
  );
  const selectedLabel = computed(() => {
    const name = getAppDisplayLabel(language.value);
    return framework.value === APP_FRAMEWORKS.BLANK ? name : `${getAppDisplayLabel(framework.value)} · ${name}`;
  });
  const selectedDescription = computed(
    () =>
      (framework.value === APP_FRAMEWORKS.BLANK
        ? APP_LANGUAGES.find(item => item.id === language.value)?.description
        : APP_TEMPLATES.find(item => item.id === framework.value)?.description) || '',
  );
  // 适配已有 TAF 编辑器的数据结构，提交时仍转换为新创建接口的字段。
  const tafValue = computed(() => ({
    command: form.value?.appModelSpec.command || [],
    args: form.value?.appModelSpec.args || [],
    shCommand: form.value?.appModelSpec.shCommand || '',
    envVars: (form.value?.appModelSpec.envVars || []).map(item => ({
      key: item.key,
      value: item.value ?? '',
      description: item.description || '',
    })),
    tafSpec: {
      fileName: form.value?.frameworkConfigFile.name || '',
      filePath: form.value?.frameworkConfigFile.mountDir || '',
      fileContent: form.value?.frameworkConfigFile.content || '',
    },
  }));
  function createCurrentAppForm() {
    const currentForm = createBKMSAppForm(workspaceID.value, framework.value, language.value);
    currentForm.buildConfig.repoBuildConfig.type = '';
    if (framework.value === APP_FRAMEWORKS.TRPC) currentForm.frameworkConfigFile.content = trpcTemplate;
    if (sourceProviders.unavailable) currentForm.buildConfig.sourceType = 'pipeline';
    return currentForm;
  }

  watch(
    () => sourceProviders.unavailable,
    unavailable => {
      // 代码源列表可能晚于用户选择返回，只回退已失效的代码仓库来源
      if (unavailable && form.value?.buildConfig.sourceType === 'codeRepository') {
        delete form.value.buildConfig.repoBuildConfig.password;
        form.value.buildConfig.sourceType = 'pipeline';
      }
    },
  );

  watch([definitions, framework, language], () => {
    if (!definitions.value) return;
    if (!runtime.value) {
      router.replace({ name: 'createApplication' });
      return;
    }
    if (form.value?.framework === framework.value && form.value.language === language.value) return;
    form.value = createCurrentAppForm();
    frameworkTemplateId.value = '';
    emit('update-text', {
      type: framework.value === APP_FRAMEWORKS.BLANK ? APP_FRAMEWORKS.BLANK : APP_TYPES.BKMS_APP,
    });
    emit('update-step', 2);
    forceCleanDirtyTag();
  });

  async function cancel() {
    if (await confirmBox()) router.push({ name: 'app' });
  }
  async function changeTemplate() {
    if (await confirmBox()) router.push({ name: 'createApplication' });
  }
  function collectAppConfig() {
    if (!form.value) return;
    if (trpcRef.value) {
      const data = trpcRef.value.getValue();
      form.value.appModelSpec = {
        command: data.command,
        args: data.args,
        shCommand: data.shCommand,
        envVars: data.env,
      };
      form.value.frameworkConfigFile.content = data.content;
      frameworkTemplateId.value = data.templateId || '';
    } else if (tafRef.value) {
      const data = tafRef.value.getValue();
      frameworkTemplateId.value = data.templateId || '';
      form.value.appModelSpec = {
        command: data.command,
        args: data.args,
        shCommand: data.shCommand || '',
        envVars: data.envVars.map(item => {
          const original = form.value?.appModelSpec.envVars?.find(variable => variable.key === item.key);
          return {
            key: item.key,
            value: item.value ?? '',
            description: original?.description ?? item.description ?? '',
            isSensitive: original?.isSensitive ?? false,
          };
        }),
      };
      form.value.frameworkConfigFile = {
        name: data.tafSpec.fileName,
        mountDir: data.tafSpec.filePath,
        content: data.tafSpec.fileContent || '',
      };
    }
  }
  async function collectParameters() {
    if (!paramRef.value) return false;
    const valid = await paramRef.value.validate().catch(() => false);
    if (disposed || !paramRef.value) return false;
    if (!valid) {
      focusOnErrorField();
      return false;
    }
    form.value = paramRef.value.getValue();
    return true;
  }
  async function createApp() {
    if (submitting.value || !form.value || !runtime.value) return;
    // 校验阶段即加锁，避免异步校验期间重复点击发出多次创建请求
    submitting.value = true;
    try {
      if (!(await validateCurrentStep()) || !form.value || !runtime.value) return;
      if (
        props.step === 3 &&
        form.value.buildConfig.sourceType === 'codeRepository' &&
        !(await gitController.ensureReady())
      ) {
        if (disposed) return;
        emit('update-step', 2);
        await nextTick();
        paramRef.value?.focusGitRepository();
        return;
      }
      if (disposed) return;
      await submit(buildBKMSAppPayload(form.value, runtime.value));
    } finally {
      if (!disposed) submitting.value = false;
    }
  }
  async function next() {
    if (submitting.value) return;
    submitting.value = true;
    try {
      if (await collectParameters()) emit('update-step', 3);
    } finally {
      submitting.value = false;
    }
  }
  async function previous() {
    if (props.step === 3) {
      collectAppConfig();
      emit('update-step', 2);
    } else {
      await changeTemplate();
    }
  }
  function recreate() {
    if (result.value.status === 'SUCCESS') {
      form.value = createCurrentAppForm();
      frameworkTemplateId.value = '';
      forceCleanDirtyTag();
    }
    emit('update-step', 2);
  }
  async function submit(params: ReturnType<typeof buildBKMSAppPayload>) {
    const { buildConfig } = params;
    if (buildConfig.repoBuildConfig) {
      buildConfig.repoBuildConfig = serializeGitRepository(buildConfig.repoBuildConfig, sourceProviders.providers);
    }
    result.value = { status: 'CREATING', name: params.name, msg: '' };
    clearBuildPasswords();
    emit('update-step', 4);
    try {
      const app = await AppService.createBKMSApp(params, { interceptorErr: false });
      if (disposed) return;
      appDetailStore.reset();
      appDetailStore.updateAppID(app.id || params.id);
      appDetailStore.updateAppName(app.name || params.name);
      createdType.value = (app.type || APP_TYPES.BKMS_APP) as IAppType;
      appDetailStore.updateAppType(createdType.value);
      result.value = { status: 'SUCCESS', name: app.name || params.name, msg: '' };
      forceCleanDirtyTag();
    } catch (error) {
      if (disposed) return;
      const failure = error as { error?: { message?: string }; message?: string; msg?: string };
      result.value = {
        status: 'FAILED',
        name: params.name,
        msg: failure.msg || failure.message || failure.error?.message || '',
      };
    }
  }
  async function validateCurrentStep() {
    if (props.step === 2) return collectParameters();
    const appConfig = form.value?.framework === APP_FRAMEWORKS.TRPC ? trpcRef.value : tafRef.value;
    const valid = await appConfig?.validate().catch(() => false);
    if (disposed || !valid) return false;
    collectAppConfig();
    return true;
  }
  onMounted(() => {
    emit('update-step', 2);
    load();
  });
</script>

<style lang="postcss" scoped>
  .template-summary-icon {
    @apply inline-flex size-[40px] shrink-0 items-center justify-center overflow-hidden leading-none;
  }
</style>
