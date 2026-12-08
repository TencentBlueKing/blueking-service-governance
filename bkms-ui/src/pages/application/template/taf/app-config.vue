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
  <Form
    ref="formRef"
    class="flex flex-col p-[20px] max-w-[1400px] min-w-0 w-full"
    :label-width="135"
    :model="formData"
  >
    <ToggleCard
      class="bkms-bg-card rounded-bkms-card shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
      :name="$t('启动配置')"
      type="normal"
    >
      <div class="config-fields pb-[24px]">
        <Form.FormItem :label="$t('启动命令')">
          <StartupCommandInput
            ref="startupCommandRef"
            default-mode="shell"
            exec-background
            :value="formData"
          />
        </Form.FormItem>
        <Form.FormItem
          class="!mb-0"
          :label="$t('环境变量')"
        >
          <KeyValue
            v-model="formData.envVars"
            :key-placeholder="$t('请输入变量名')"
            textarea
            :value-placeholder="$t('请输入变量值')"
          />
        </Form.FormItem>
      </div>
    </ToggleCard>
    <ToggleCard
      :class="[
        'bkms-bg-card rounded-bkms-card overflow-hidden shadow-[0_2px_4px_0_var(--bkms-shadow-card)] mt-[16px] min-h-0',
        { 'flex-1 h-full': isYamlCardExpanded },
      ]"
      content-class="h-full px-[24px] pb-[24px] flex flex-col"
      :name="$t('框架配置')"
      type="normal"
      @change="handleYamlCardChange"
    >
      <template #header-right>
        <IconTextButton
          v-show="isYamlCardExpanded"
          :active="showEnvVar"
          class="text-[12px] !pr-0"
          icon="bkms-icon bkms-icon-variable"
          :text="$t('环境变量')"
          @click="toggleEnvVarShow()"
        />
      </template>
      <Form.FormItem
        class="mb-[16px]"
        :label="$t('配置文件路径')"
        :label-width="110"
        property="tafSpec.filePath"
        required
      >
        <Input
          v-model.trim="formData.tafSpec.filePath"
          class="max-w-[600px]"
        />
      </Form.FormItem>
      <Form.FormItem
        v-show="showTemplateSelect"
        class="mb-[16px]"
        :label="$t('配置模板')"
        :label-width="110"
      >
        <FrameworkTemplateSelect
          app-type="taf"
          :language="language"
          :selected-template-id="selectedTemplateId"
          :workspace-id="workspaceId"
          @availability="handleTemplateAvailability"
          @loading="handleTemplateLoading"
          @select="handleTemplateSelect"
        />
      </Form.FormItem>
      <ResizeLayout
        ref="resizeLayoutRef"
        :border="false"
        class="h-[60vh] min-h-0 yaml-sideslider-layout"
        initial-divide="50%"
        placement="right"
      >
        <template #aside>
          <!-- 默认环境变量 -->
          <ViewDefaultEnvVars
            app-type="taf"
            class="h-full ml-[16px]"
            :custom-request-fn="handleGetVarEnv"
            :env-list="envList"
          />
        </template>
        <template #main>
          <!-- 代码编辑器 -->
          <ResizeLayout
            ref="errorRef"
            :auto-minimize="true"
            :border="false"
            class="h-full"
            :disabled="!editorErr.message?.length"
            :max="300"
            :min="100"
            placement="bottom"
          >
            <template #aside>
              <EditorStatus
                v-show="!!editorErr.message?.length"
                :message="editorErr.message"
              />
            </template>
            <template #main>
              <MsEditor
                ref="msEditorRef"
                v-model="formData.tafSpec.fileContent"
                class="h-full"
                :lang="editorLang || 'xml'"
                :readonly="templateLoading"
                @error="handleEditorErr"
              >
                <template #title>
                  <div class="flex items-center">
                    <span class="text-[14px] text-bkms-navy-5">{{ formData.tafSpec.fileName }}</span>
                    <Popover
                      v-model:is-show="isPopoverShow"
                      :padding="16"
                      placement="bottom"
                      theme="light"
                      trigger="manual"
                      :width="320"
                      @after-hidden="handlePopoverHidden"
                    >
                      <EditLine
                        class="ml-[8px] bkms-text-secondary cursor-pointer hover:bkms-text-brand"
                        @click="handleEdit"
                      />
                      <template #content>
                        <Form
                          ref="popoverFormRef"
                          class="mt-[16px]"
                          form-type="vertical"
                          :model="popoverFormData"
                          :rules="popoverFormRules"
                        >
                          <Form.FormItem
                            :label="$t('配置文件名称')"
                            :label-width="110"
                            property="fileName"
                            required
                          >
                            <Input
                              v-model.trim="popoverFormData.fileName"
                              :maxlength="100"
                              :placeholder="$t('请输入')"
                              @enter="handleConfirmEnter"
                            />
                          </Form.FormItem>
                        </Form>
                        <div class="mt-[8px] flex justify-end gap-[8px]">
                          <Button
                            size="small"
                            @click="handleCancel"
                          >
                            {{ $t('取消') }}
                          </Button>
                          <Button
                            size="small"
                            theme="primary"
                            @click="handleConfirm"
                          >
                            {{ $t('确定') }}
                          </Button>
                        </div>
                      </template>
                    </Popover>
                  </div>
                </template>
              </MsEditor>
            </template>
          </ResizeLayout>
        </template>
      </ResizeLayout>
      <p
        v-show="isShowContentTip"
        class="text-bkms-danger-2"
      >
        {{ $t('必填项') }}
      </p>
    </ToggleCard>
  </Form>
</template>
<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Button, Form, Input, Popover, ResizeLayout } from 'bkui-vue';
  import { EditLine } from 'bkui-vue/lib/icon';
  import { cloneDeep } from 'lodash-es';
  import { useI18n } from 'vue-i18n';
  import KeyValue from '~/components/key-value.vue';
  import MsEditor from '~/components/monaco-editor/ms-editor.vue';
  import StartupCommandInput from '~/components/startup-command-input.vue';
  import useImeEnterGuard from '~/composables/use-ime-enter';

  import FrameworkTemplateSelect from '../components/framework-template-select.vue';
  import { useAppConfigCommon } from '../composables/use-app-config-common';

  import type { AppModelSpecOutputObj } from '~/@types/v1/app';
  import type { TemplateOutputObj } from '~/@types/v1/framework-config-templates';

  interface IProps {
    editorLang?: string;
    language: string;
    selectedTemplateId?: string;
    value: TafAppModelSpecForm;
    workspaceId: string;
  }

  /** 表单场景下，tafSpec/command/args/envVars 是确定存在的，需要声明为必需 */
  type TafAppModelSpecForm = Omit<AppModelSpecOutputObj, 'args' | 'command' | 'envVars' | 'tafSpec' | 'trpcSpec'> & {
    args: string[];
    command: string[];
    envVars: Record<string, string>[];
    tafSpec: Omit<NonNullable<AppModelSpecOutputObj['tafSpec']>, 'fileName' | 'filePath'> & {
      fileName: string;
      filePath: string;
    };
  };

  const props = defineProps<IProps>();

  const emit = defineEmits<{
    'template-loading': [loading: boolean];
  }>();

  const { t } = useI18n();

  const {
    editorErr,
    ensureTemplateReady,
    errorRef,
    envList,
    handleEditorErr,
    handleGetVarEnv,
    handleTemplateAvailability,
    handleTemplateLoading,
    handleYamlCardChange,
    isYamlCardExpanded,
    resetStatus,
    resizeLayoutRef,
    showEnvVar,
    showTemplateSelect,
    templateLoading,
    toggleEnvVarShow,
  } = useAppConfigCommon();

  // 模板加载状态上抛父级：切换/初始化未完成时禁用「创建」按钮，避免提交旧模板内容
  watch(templateLoading, loading => emit('template-loading', loading), { immediate: true });

  const formData = ref<TafAppModelSpecForm>(cloneDeep(props.value));

  // 当前套用的框架配置模板 ID：随 getValue() 回传给父级保存，
  // 重新进入配置步骤时经 props 传回，避免默认模板覆盖已编辑内容
  const currentTemplateId = ref(props.selectedTemplateId || '');

  // Popover 相关状态
  const isPopoverShow = ref(false);
  const popoverFormRef = ref<InstanceType<typeof Form> | null>(null);
  const popoverFormData = ref({
    fileName: '',
  });
  const popoverFormRules = {
    fileName: [
      {
        required: true,
        message: t('请输入配置文件名称'),
        trigger: 'blur',
      },
    ],
  };

  // 监听 Popover 显示状态，打开时初始化数据
  watch(isPopoverShow, newVal => {
    if (newVal) {
      popoverFormData.value.fileName = formData.value.tafSpec.fileName;
    }
  });

  function getValue() {
    formData.value.envVars = formData.value.envVars.map(item => ({
      key: item.key,
      value: item.value,
      description: '',
    }));
    return {
      ...formData.value,
      ...startupCommandRef.value?.getValue(),
      templateId: currentTemplateId.value,
    };
  }

  function handleCancel() {
    isPopoverShow.value = false;
    popoverFormData.value.fileName = '';
    popoverFormRef.value?.clearValidate();
  }

  async function handleConfirm() {
    if (await popoverFormRef.value?.validate()) {
      formData.value.tafSpec.fileName = popoverFormData.value.fileName.trim();
      isPopoverShow.value = false;
      popoverFormData.value.fileName = '';
      popoverFormRef.value?.clearValidate();
    }
  }
  const handleConfirmEnter = useImeEnterGuard(handleConfirm);

  function handleEdit() {
    isPopoverShow.value = true;
  }

  function handlePopoverHidden() {
    popoverFormData.value.fileName = '';
    popoverFormRef.value?.clearValidate();
  }

  function handleTemplateSelect(template: TemplateOutputObj) {
    if (template.content === undefined) return;
    formData.value.tafSpec.fileContent = template.content;
    currentTemplateId.value = template.id || '';
    resetStatus();
  }

  const firstTrigger = ref(false);
  const isShowContentTip = computed(() => !formData.value.tafSpec.fileContent && firstTrigger.value);
  const formRef = ref<InstanceType<typeof Form> | null>(null);
  const startupCommandRef = ref<InstanceType<typeof StartupCommandInput> | null>(null);
  const msEditorRef = ref<InstanceType<typeof MsEditor> | null>(null);
  async function validate() {
    // 模板切换/初始化未完成时禁止提交：此时编辑器内容仍是旧模板的
    if (!ensureTemplateReady()) return false;
    firstTrigger.value = true;
    const [valid, commandValid] = await Promise.all([formRef.value?.validate(), startupCommandRef.value?.validate()]);

    if (!valid || !commandValid || editorErr.value?.message?.length || !formData.value.tafSpec.fileContent)
      return false;
    return true;
  }

  defineExpose({
    getValue,
    validate,
    resetStatus,
  });
</script>

<style scoped>
  .config-fields {
    padding-inline: clamp(24px, calc((100vw - 910px) / 2), 245px);
  }
</style>
