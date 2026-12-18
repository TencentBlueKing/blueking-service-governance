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
  <div class="w-full">
    <Form
      ref="formRef"
      class="w-full"
      :label-width="135"
      :model="formData"
      :rules="rules"
    >
      <ToggleCard
        class="bkms-bg-card rounded-bkms-card shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
        :name="$t('基础信息')"
        type="normal"
      >
        <div class="config-fields">
          <Form.FormItem
            class="row-start-2"
            :label="$t('应用名称')"
            property="name"
            required
          >
            <Input
              v-model.trim="formData.name"
              :placeholder="$t('请输入 1-20 个字符的小写字母、数字、中划线，以小写字母开头，提交后不可修改')"
            />
          </Form.FormItem>
          <Form.FormItem
            :label="$t('应用 ID')"
            property="id"
            required
          >
            <Input
              v-model="formData.id"
              disabled
              :placeholder="$t('自动生成')"
            />
          </Form.FormItem>
        </div>
      </ToggleCard>
      <!-- 构建配置 -->
      <ToggleCard
        class="mt-[16px] bkms-bg-card rounded-bkms-card shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
        :name="$t('构建配置')"
        type="normal"
      >
        <div class="config-fields">
          <Form.FormItem
            :label="$t('来源')"
            required
          >
            <Button.ButtonGroup class="flex items-center">
              <Button
                v-if="!sourceProviders.unavailable"
                class="flex-1"
                :selected="builderType === 'codeRepository'"
                @click="handleChangeBuilderType('codeRepository')"
                >{{ $t('代码仓库') }}</Button
              >
              <Button
                class="flex-1"
                :selected="builderType === 'pipeline'"
                @click="handleChangeBuilderType('pipeline')"
                >{{ $t('流水线') }}</Button
              >
              <Button
                class="flex-1"
                :selected="builderType === 'imageRegistry'"
                @click="handleChangeBuilderType('imageRegistry')"
                >{{ $t('镜像仓库') }}</Button
              >
            </Button.ButtonGroup>
          </Form.FormItem>
          <template v-if="builderType === 'codeRepository' && !sourceProviders.unavailable">
            <GitRepositoryForm
              ref="gitRepositoryRef"
              :config="formData.buildConfig.repoBuildConfig"
              :controller="gitController"
              :label-width="135"
              layout="horizontal"
              :workspace="formData.workspaceID"
            />
            <Form.FormItem
              class="flex-none"
              :label="$t('默认分支')"
              property="buildConfig.repoBuildConfig.defaultBranch"
              required
            >
              <Input v-model.trim="formData.buildConfig.repoBuildConfig.defaultBranch" />
            </Form.FormItem>
            <Form.FormItem
              :label="$t('构建目录')"
              property="buildConfig.repoBuildConfig.sourceDir"
            >
              <Input
                v-model.trim="formData.buildConfig.repoBuildConfig.sourceDir"
                clearable
                :placeholder="$t('请输入应用所在子目录，不填则默认为根目录')"
              />
            </Form.FormItem>
            <!-- 构建方式 -->
            <Form.FormItem
              :label="$t('构建方式')"
              property="buildConfig.repoBuildConfig.imageBuildMode"
              required
            >
              <CardRadio
                v-model="formData.buildConfig.repoBuildConfig.imageBuildMode"
                :options="buildTypeOptions"
              />
            </Form.FormItem>
            <Form.FormItem
              v-if="formData.buildConfig.repoBuildConfig.imageBuildMode === 'repositoryDockerfile'"
              :label="$t('Dockerfile 路径')"
              property="buildConfig.repoBuildConfig.dockerfile"
            >
              <Input
                v-model.trim="formData.buildConfig.repoBuildConfig.dockerfile"
                :placeholder="$t('相对于构建目录的路径，若留空，默认为构建目录下名为 “Dockerfile” 的文件')"
              />
            </Form.FormItem>
            <template v-else-if="formData.buildConfig.repoBuildConfig.imageBuildMode === 'platform'">
              <Form.FormItem
                v-if="props.requiresBuilderImage"
                :label="$t('构建镜像')"
                required
              >
                <div v-bkloading="{ loading: repoInfoLoading }">
                  <ImageModeSelect
                    v-model="formData.buildConfig.repoBuildConfig.platformBuildConfig.builderImage"
                    :language="formData.language"
                    :repo-info="workspaceRepoInfo"
                    :repo-info-loading="repoInfoLoading"
                    type="builder"
                    validate-prefix="buildConfig.repoBuildConfig"
                  />
                </div>
              </Form.FormItem>
              <Form.FormItem
                :label="$t('运行镜像')"
                required
              >
                <div v-bkloading="{ loading: repoInfoLoading }">
                  <ImageModeSelect
                    v-model="formData.buildConfig.repoBuildConfig.platformBuildConfig.runnerImage"
                    :language="formData.language"
                    :peer-image-value="
                      props.requiresBuilderImage
                        ? formData.buildConfig.repoBuildConfig.platformBuildConfig.builderImage
                        : ''
                    "
                    :repo-info="workspaceRepoInfo"
                    :repo-info-loading="repoInfoLoading"
                    type="runner"
                    validate-prefix="buildConfig.repoBuildConfig"
                  />
                </div>
              </Form.FormItem>
              <Form.FormItem
                :label="$t('产物目录')"
                property="buildConfig.repoBuildConfig.platformBuildConfig.artifactDir"
              >
                <Input
                  v-model="formData.buildConfig.repoBuildConfig.platformBuildConfig.artifactDir"
                  clearable
                  :placeholder="artifactDirPlaceholder"
                  @blur="handleArtifactDirBlur"
                  @clear="handleArtifactDirClear"
                />
              </Form.FormItem>
              <!-- 高级命令 -->
              <Form.FormItem
                class="!block"
                :label="$t('高级命令')"
              >
                <ToggleCard
                  class="bkms-bg-card rounded-bkms-card border-[1px] bkms-line-light"
                  content-class="p-[16px]"
                  :model-value="false"
                  type="normal"
                >
                  <template #title>
                    <span class="font-bold mx-[8px]">{{ $t('高级构建命令') }}</span>
                    <span>{{ $t('可选，补充或覆盖平台默认的构建步骤') }}</span>
                  </template>
                  <div class="mb-[24px] last:mb-0">
                    <div class="flex items-center gap-[8px] mb-[8px]">
                      <span class="text-[14px]">{{ $t('编译前置命令') }}</span>
                      <Tag :theme="props.requiresBuilderImage ? 'info' : 'success'">{{
                        props.requiresBuilderImage ? $t('builder 阶段') : $t('runner 阶段')
                      }}</Tag>
                    </div>
                    <Input
                      v-model="preBuildText"
                      :placeholder="preBuildPlaceholder"
                      :rows="4"
                      type="textarea"
                    />
                  </div>
                  <div class="mb-[24px] last:mb-0">
                    <div class="flex items-center gap-[8px] mb-[8px]">
                      <span class="text-[14px]">{{ $t('编译命令') }}</span>
                      <Tag :theme="props.requiresBuilderImage ? 'info' : 'success'">{{
                        props.requiresBuilderImage ? $t('builder 阶段') : $t('runner 阶段')
                      }}</Tag>
                    </div>
                    <Input
                      v-model="buildText"
                      :placeholder="buildPlaceholder"
                      :rows="4"
                      type="textarea"
                    />
                    <BuildOutputHint
                      :app-name="formData.name"
                      class="mt-[16px]"
                      :requires-builder-image="props.requiresBuilderImage"
                    />
                  </div>
                  <div
                    v-if="props.requiresBuilderImage"
                    class="mb-[24px] last:mb-0"
                  >
                    <div class="flex items-center gap-[8px] mb-[8px]">
                      <span class="text-[14px]">{{ $t('打包额外文件') }}</span>
                      <Tag theme="success">{{ $t('runner 阶段') }}</Tag>
                    </div>
                    <Input
                      v-model="extraFilesText"
                      :placeholder="extraFilesPlaceholder"
                      :rows="4"
                      type="textarea"
                    />
                    <span class="text-bkms-navy-5">{{
                      $t(
                        '文件会按相对路径打包到运行镜像的 /app 目录，例如 data/privatekey.pem 打包后为 /app/data/privatekey.pem。',
                      )
                    }}</span>
                  </div>
                  <div class="mb-[24px] last:mb-0">
                    <div class="flex items-center gap-[8px] mb-[8px]">
                      <span class="text-[14px]">{{ $t('运行环境命令') }}</span>
                      <Tag theme="success">{{ $t('runner 阶段') }}</Tag>
                    </div>
                    <Input
                      v-model="runtimeEnvText"
                      :placeholder="$t('配置运行镜像环境，如 apk add --no-cache ca-certificates')"
                      :rows="4"
                      type="textarea"
                    />
                  </div>
                  <div class="mb-[24px] last:mb-0">
                    <div class="flex items-center gap-[8px] mb-[8px]">
                      <span class="text-[14px]">{{ $t('镜像入口命令') }}</span>
                      <Tag theme="success">{{ $t('runner 阶段') }}</Tag>
                    </div>
                    <Input
                      v-model.trim="formData.buildConfig.repoBuildConfig.platformBuildConfig.commands.start"
                      :placeholder="startPlaceholder"
                      :rows="4"
                      type="textarea"
                    />
                    <span class="text-bkms-navy-5">{{
                      $t('写入镜像的默认启动方式（ENTRYPOINT），构建时固化到镜像中。部署时可被「运行命令」覆盖')
                    }}</span>
                  </div>
                </ToggleCard>
              </Form.FormItem>
            </template>
            <!-- 构建参数 -->
            <Form.FormItem
              :label="$t('构建参数')"
              property="buildConfig.repoBuildConfig.dockerBuildArgs"
            >
              <GoBuildArgs
                :language="formData.language"
                :model-value="formData.buildConfig.repoBuildConfig.dockerBuildArgs"
                @update:model-value="handleDockerBuildArgsChange"
              />
              <!-- 等价构建命令（示意） -->
              <div class="mb-[24px]">
                <span class="inline-block mb-[2px] mt-[10px] font-bold">{{ $t('等价构建命令（示意）') }}</span>
                <div
                  class="equivalent-build-command bkms-bg-page rounded-bkms-card p-[16px] leading-[20px] bkms-text-body overflow-x-auto"
                >
                  <pre
                    v-bk-xss-html="highlightedBuildCommand"
                    class="m-0 whitespace-pre-wrap break-all bg-transparent!"
                  ></pre>
                </div>
              </div>
            </Form.FormItem>
          </template>
          <div v-else-if="builderType === 'pipeline'">
            <Form.FormItem
              :label="$t('流水线')"
              property="buildConfig.pipelineBuildConfig.pipelineID"
              required
            >
              <PipelineSelector
                v-model="formData.buildConfig.pipelineBuildConfig.pipelineID"
                :workspace="formData.workspaceID"
              />
              <div class="text-[12px] bkms-text-secondary">
                {{ $t('需要保证流水线会将构建的镜像推送到当前空间的镜像仓库下') }}
                <Button
                  text
                  theme="primary"
                  @click="handleViewGuide"
                >
                  {{ $t('查看操作指引') }}
                  <Share class="ml-[6px]" />
                </Button>
              </div>
            </Form.FormItem>

            <PipelineConfig
              ref="pipelineConfigRef"
              :pipeline-id="formData.buildConfig.pipelineBuildConfig.pipelineID"
              @save="handleSavePipelineParams"
              @validate="val => (isPipelineEnabled = val)"
            />
          </div>
          <ImageRegistryFields
            v-else-if="builderType === 'imageRegistry'"
            v-model="formData.buildConfig.imageBuildConfig"
            prefix="buildConfig.imageBuildConfig"
          />
        </div>
      </ToggleCard>
      <ToggleCard
        v-if="formData.framework === 'blank'"
        class="mt-[16px] bkms-bg-card rounded-bkms-card shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
        :name="$t('启动配置')"
        type="normal"
      >
        <div class="config-fields">
          <Form.FormItem :label="$t('启动命令')">
            <StartupCommandInput
              ref="startupCommandRef"
              exec-background
              :value="formData.appModelSpec"
            />
          </Form.FormItem>
        </div>
      </ToggleCard>
    </Form>
  </div>
</template>
<script lang="ts" setup>
  import { computed, onBeforeMount, ref, watch } from 'vue';

  import { Button, Form, Input, Tag } from 'bkui-vue';
  import { Share } from 'bkui-vue/lib/icon';
  import { cloneDeep } from 'lodash-es';
  import { useI18n } from 'vue-i18n';
  import { AppService } from '~/api/modules/v1/app';
  import { WorkspaceService } from '~/api/modules/v1/workspace';
  import { DOC_LINKS } from '~/common/const';
  import { BKMS_REGEX } from '~/common/const';
  import CardRadio, { type CardRadioOption } from '~/components/card-radio.vue';
  import StartupCommandInput from '~/components/startup-command-input.vue';
  import {
    createArtifactDirRules,
    getBuildCommandPlaceholder,
    getDefaultArtifactDir,
    getPreBuildCommandPlaceholder,
    getStartCommandPlaceholder,
  } from '~/composables/use-platform-build';
  import BuildOutputHint from '~/pages/application/components/build-output-hint.vue';
  import GitRepositoryForm from '~/pages/application/components/git-repository-form.vue';
  import GoBuildArgs from '~/pages/application/components/go-build-args.vue';
  import ImageModeSelect from '~/pages/application/components/image-mode-select.vue';
  import ImageRegistryFields from '~/pages/application/components/image-registry-fields.vue';
  import { useSourceProvidersStore } from '~/stores/source-providers';
  import { useSpaceStore } from '~/stores/space';

  import PipelineConfig from '../components/pipeline-config.vue';
  import { type BKMSAppForm, createPlatformBuildConfig } from './use-create-app';

  import type { GitRepositoryController } from '~/composables/use-git-repository-credentials';

  const props = withDefaults(
    defineProps<{
      form: BKMSAppForm;
      gitController?: GitRepositoryController;
      platformBuildSupported: boolean;
      requiresBuilderImage?: boolean;
    }>(),
    {
      requiresBuilderImage: true,
    },
  );

  const { t } = useI18n();

  const spaceStore = useSpaceStore();
  const sourceProviders = useSourceProvidersStore();

  /** 空间镜像仓库信息（供 ImageModeSelect 复用，避免 builder/runner 两个实例重复请求 getWorkspace） */
  const workspaceRepoInfo = ref<null | { password: string; repositoryAddress: string; username: string }>(null);
  /** 仓库信息加载状态：加载期间 ImageModeSelect 显示 loading 并等待就绪后再初始化 */
  const repoInfoLoading = ref(true);

  const formData = ref<BKMSAppForm>(props.form);
  const artifactDirPlaceholder = computed(() => getDefaultArtifactDir(formData.value.language));
  const preBuildPlaceholder = computed(() => getPreBuildCommandPlaceholder(t, props.requiresBuilderImage));
  const buildPlaceholder = computed(() => getBuildCommandPlaceholder(t, formData.value.language, formData.value.name));
  const startPlaceholder = computed(() => getStartCommandPlaceholder(t, props.requiresBuilderImage));
  const extraFilesPlaceholder = computed(
    () => `${t('每行一个，可填写文件路径或目录，相对构建目录，例如：')}\ndata/privatekey.pem\ncerts/`,
  );
  const formRef = ref<InstanceType<typeof Form> | null>(null);
  const startupCommandRef = ref<InstanceType<typeof StartupCommandInput> | null>(null);
  const gitRepositoryRef = ref<InstanceType<typeof GitRepositoryForm> | null>(null);
  async function validate() {
    try {
      if (builderType.value === 'codeRepository') handleArtifactDirBlur();
      // 校验基本表单
      const formValid = await formRef.value?.validate();
      const startupValid = formData.value.framework !== 'blank' || (await startupCommandRef.value?.validate());
      // 流水线类型，还需要校验 PipelineConfig 组件
      if (builderType.value === 'pipeline' && pipelineConfigRef.value) {
        const pipelineValid = await pipelineConfigRef.value.validate();
        const configValid = await pipelineConfigRef.value.configValidate();
        return formValid && startupValid && pipelineValid && configValid.valid;
      }
      if (!formValid || !startupValid) return false;
      return builderType.value !== 'codeRepository' || Boolean(await gitRepositoryRef.value?.ensureReady());
    } catch {
      return false;
    }
  }
  const rules = ref({
    name: [
      {
        required: true,
        message: t('必填项'),
        trigger: 'blur',
      },
      {
        message: t('不能以中划线结尾'),
        trigger: 'blur',
        validator: () => !(formData.value.name || '').endsWith('-'),
      },
      {
        message: t('请输入 1-20 个字符的小写字母、数字、中划线，以小写字母开头'),
        trigger: 'blur',
        validator: () => BKMS_REGEX.appNameRegex.test(formData.value.name),
      },
    ],
    'builder.pipeline': [
      {
        message: t('无该流水线信息'),
        validator: () => !!isPipelineEnabled.value,
      },
    ],
    // 镜像字段校验已迁移至 ImageModeSelect 组件内 FormItem 级 rules
    'buildConfig.repoBuildConfig.sourceDir': [
      {
        message: t('构建目录不能以 / 开头'),
        trigger: 'blur',
        validator: (value: string) => !value || !value.startsWith('/'),
      },
    ],
    'buildConfig.repoBuildConfig.platformBuildConfig.artifactDir': createArtifactDirRules(t),
  });

  const buildTypeOptions = computed<CardRadioOption[]>(() => [
    {
      value: 'platform',
      label: t('平台通用构建'),
      description: t('无需编写和维护 Dockerfile，平台按标准框架自动完成构建。可按需在「高级命令」补充构建步骤。'),
      disabled: !props.platformBuildSupported,
      disabledTip: t('暂不支持'),
    },
    {
      value: 'repositoryDockerfile',
      label: t('使用仓库 Dockerfile'),
      description: t(
        '完全使用代码仓库中你自己维护的 Dockerfile 构建，平台不介入生成，构建过程以仓库内的 Dockerfile 为准。',
      ),
    },
  ]);

  watch(
    () => props.platformBuildSupported,
    supported => {
      if (!supported) formData.value.buildConfig.repoBuildConfig.imageBuildMode = 'repositoryDockerfile';
    },
    { immediate: true },
  );

  // ========== 构建方式互斥 ==========
  // 切到 platform → 清空 dockerfile（镜像列表由 ImageModeSelect 组件挂载后自行拉取）
  // 切到 repositoryDockerfile → 重置 platformBuildConfig（组件随 v-if 卸载，状态自然清空）
  watch(
    () => formData.value.buildConfig.repoBuildConfig.imageBuildMode,
    newVal => {
      if (newVal === 'platform') {
        formData.value.buildConfig.repoBuildConfig.dockerfile = '';
      } else if (newVal === 'repositoryDockerfile') {
        formData.value.buildConfig.repoBuildConfig.platformBuildConfig = createPlatformBuildConfig();
      }
    },
  );

  // ========== 数组命令 ↔ textarea 文本转换（写入时每行自动去除首尾空格并过滤空行）==========
  const preBuildText = computed({
    get: () => formData.value.buildConfig.repoBuildConfig.platformBuildConfig?.commands?.preBuild?.join('\n') ?? '',
    set: val => {
      formData.value.buildConfig.repoBuildConfig.platformBuildConfig.commands.preBuild = val
        ? val
            .split('\n')
            .map(s => s.trim())
            .filter(Boolean)
        : [];
    },
  });

  const buildText = computed({
    get: () => formData.value.buildConfig.repoBuildConfig.platformBuildConfig?.commands?.build?.join('\n') ?? '',
    set: val => {
      formData.value.buildConfig.repoBuildConfig.platformBuildConfig.commands.build = val
        ? val
            .split('\n')
            .map(s => s.trim())
            .filter(Boolean)
        : [];
    },
  });

  const runtimeEnvText = computed({
    get: () => formData.value.buildConfig.repoBuildConfig.platformBuildConfig?.commands?.runtimeEnv?.join('\n') ?? '',
    set: val => {
      formData.value.buildConfig.repoBuildConfig.platformBuildConfig.commands.runtimeEnv = val
        ? val
            .split('\n')
            .map(s => s.trim())
            .filter(Boolean)
        : [];
    },
  });

  const extraFilesText = computed({
    get: () => formData.value.buildConfig.repoBuildConfig.platformBuildConfig?.extraFiles?.join('\n') ?? '',
    set: val => {
      formData.value.buildConfig.repoBuildConfig.platformBuildConfig.extraFiles = val
        ? val
            .split('\n')
            .map(s => s.trim())
            .filter(Boolean)
        : [];
    },
  });

  function getValue() {
    if (builderType.value === 'codeRepository') sanitizePlatformBuildConfig();
    const data = cloneDeep(formData.value);
    if (data.framework === 'blank') {
      Object.assign(data.appModelSpec, startupCommandRef.value?.getValue());
    }
    if (data.buildConfig.sourceType !== 'codeRepository') return data;

    // platform 模式下强制清空 dockerfile；单阶段模板不提交构建镜像与打包额外文件
    if (data.buildConfig.repoBuildConfig.imageBuildMode === 'platform') {
      data.buildConfig.repoBuildConfig.dockerfile = '';
      if (!props.requiresBuilderImage) {
        data.buildConfig.repoBuildConfig.platformBuildConfig.builderImage = '';
        data.buildConfig.repoBuildConfig.platformBuildConfig.extraFiles = [];
      }
    }
    // repositoryDockerfile 模式下移除 platformBuildConfig
    if (data.buildConfig.repoBuildConfig.imageBuildMode === 'repositoryDockerfile') {
      data.buildConfig.repoBuildConfig.platformBuildConfig = createPlatformBuildConfig();
    }
    return data;
  }

  function handleArtifactDirBlur() {
    const platformCfg = formData.value.buildConfig.repoBuildConfig.platformBuildConfig;
    if (platformCfg?.artifactDir !== undefined) {
      platformCfg.artifactDir = platformCfg.artifactDir.trim();
    }
  }

  function handleArtifactDirClear() {
    formRef.value?.clearValidate('buildConfig.repoBuildConfig.platformBuildConfig.artifactDir');
  }

  function sanitizePlatformBuildConfig() {
    const platformCfg = formData.value.buildConfig.repoBuildConfig.platformBuildConfig;
    if (!platformCfg) return;
    platformCfg.artifactDir = (platformCfg.artifactDir ?? '').trim();
    // extraFiles 只做 trim / 去空行，非法项交给后端 400，避免创建页静默丢行
    platformCfg.extraFiles = (platformCfg.extraFiles ?? []).map(s => s.trim()).filter(Boolean);

    const commands = platformCfg.commands;
    if (!commands) return;
    // 过滤空行、trim、限制每行长度不超过 4096
    const sanitizeArray = (arr: string[]): string[] => {
      return arr
        .map(s => s.trim())
        .filter(s => s.length > 0 && !s.includes('\n') && s.length <= 4096)
        .slice(0, 32);
    };
    commands.preBuild = sanitizeArray(commands.preBuild);
    commands.build = sanitizeArray(commands.build);
    commands.runtimeEnv = sanitizeArray(commands.runtimeEnv);
    // start 校验：非空且不含换行符，长度不超过 4096
    if (commands.start) {
      commands.start = commands.start.trim().replace(/\n/g, '').slice(0, 4096);
    }
  }

  // 构建配置
  const builderType = computed(() => formData.value.buildConfig.sourceType);
  function handleChangeBuilderType(type: typeof builderType.value) {
    // 来源切换可保留普通字段，但不保留已隐藏的仓库密码
    if (type !== 'codeRepository') delete formData.value.buildConfig.repoBuildConfig.password;
    if (type !== 'imageRegistry') delete formData.value.buildConfig.imageBuildConfig.password;
    formData.value.buildConfig.sourceType = type;
  }

  const isPipelineEnabled = ref(false);

  const pipelineConfigRef = ref<InstanceType<typeof PipelineConfig> | null>(null);
  const handleSavePipelineParams = (params: Record<string, string>) => {
    formData.value.buildConfig.pipelineBuildConfig.params = params;
    pipelineConfigRef.value?.validate();
  };

  const appIdSuffix = ref(
    formData.value.id.startsWith(formData.value.name) ? formData.value.id.slice(formData.value.name.length) : '',
  );
  // 获取应用 ID 后缀
  async function getAppIDAutoSuffix() {
    const ret = await AppService.getAppIDAutoSuffix({}, { needRes: true }).catch(() => ({
      suffix: '',
    }));
    appIdSuffix.value = ret.suffix ?? '';
  }

  // 等价构建命令按片段着色，避免通用语法高亮规则影响参数和镜像标签的展示。
  const highlightedBuildCommand = computed(() => {
    const sourceDir = formData.value.buildConfig.repoBuildConfig.sourceDir?.trim();
    const buildArgs = formData.value.buildConfig.repoBuildConfig.dockerBuildArgs;
    const appName = formData.value.id || formData.value.name || `&lt;${t('应用名')}&gt;`;
    const lines = [
      `<span class="build-command-comment">${
        sourceDir
          ? t('# 进入 {0} 目录执行构建，仅该目录下的文件参与镜像构建', [sourceDir])
          : t('# 进入仓库根目录执行构建，仅该目录下的文件参与镜像构建')
      }</span>`,
    ];
    if (formData.value.buildConfig.repoBuildConfig.imageBuildMode === 'platform') {
      lines.push(`<span class="build-command-comment">${t('# Dockerfile 由平台根据标准框架自动生成')}</span>`);
    }
    lines.push('docker build \\');

    Object.entries(buildArgs || {}).forEach(([key, value]) => {
      lines.push(
        `  <span class="build-command-option">--build-arg</span> <span class="build-command-arg-key">${key}</span>=${value} \\`,
      );
    });
    lines.push('  <span class="build-command-option">-f</span> Dockerfile \\');
    lines.push(
      `  <span class="build-command-option">-t</span> <span class="build-command-image">${appName}:&lt;tag&gt;</span> .`,
    );
    return lines.join('\n');
  });

  // 构建参数变化
  function handleDockerBuildArgsChange(newArgs: Record<string, string> | undefined) {
    formData.value.buildConfig.repoBuildConfig.dockerBuildArgs = newArgs ?? {};
  }

  // 查看流水线构建操作指引
  function handleViewGuide() {
    const docUrl = `${import.meta.env.BK_DOC_URL}${DOC_LINKS.PIPELINE_BUILD_GUIDE}`;
    window.open(docUrl, '_blank');
  }

  watch(isPipelineEnabled, () => {
    // 校验流水线是否可用
    pipelineConfigRef.value?.validate();
  });

  watch(
    [() => formData.value.name, appIdSuffix],
    ([newVal]) => {
      if (!newVal) {
        formData.value.id = '';
        return;
      }
      formData.value.id = `${newVal}${appIdSuffix.value}`;
    },
    { immediate: true },
  );

  onBeforeMount(() => {
    if (!formData.value.id) getAppIDAutoSuffix();
    // 初始化构建方式默认值：空值按 repositoryDockerfile 兼容
    if (!formData.value.buildConfig.repoBuildConfig.imageBuildMode) {
      formData.value.buildConfig.repoBuildConfig.imageBuildMode = 'repositoryDockerfile';
    }
    // 初始化 platformBuildConfig
    if (!formData.value.buildConfig.repoBuildConfig.platformBuildConfig) {
      formData.value.buildConfig.repoBuildConfig.platformBuildConfig = createPlatformBuildConfig();
    }
    if (formData.value.buildConfig.repoBuildConfig.platformBuildConfig.artifactDir === undefined) {
      formData.value.buildConfig.repoBuildConfig.platformBuildConfig.artifactDir = '';
    }
    if (!formData.value.buildConfig.repoBuildConfig.platformBuildConfig.extraFiles) {
      formData.value.buildConfig.repoBuildConfig.platformBuildConfig.extraFiles = [];
    }
    // 镜像列表由 ImageModeSelect 组件挂载后自行拉取与模式识别，language 变化时组件内部自动重新拉取
    fetchWorkspaceRepoInfo();
  });

  /** 拉取空间镜像仓库信息，供 ImageModeSelect 复用（避免 builder/runner 两个实例重复请求） */
  async function fetchWorkspaceRepoInfo() {
    const workspaceID = spaceStore.currentSpace;
    if (!workspaceID) {
      // 无空间 ID：无仓库信息可拉，视作加载结束（避免 ImageModeSelect 一直等待）
      repoInfoLoading.value = false;
      return;
    }
    try {
      const res = await WorkspaceService.getWorkspace({ workspaceID });
      const registry = res?.imageRegistry;
      if (!registry?.registry) {
        // 空间未绑定镜像仓库：repoInfo 保持 null，同样结束加载
        return;
      }
      workspaceRepoInfo.value = {
        repositoryAddress: registry.registry,
        username: registry.username ?? '',
        // 详情接口不再返回密码，推送指引会在用户查看/复制时按需请求
        password: '',
      };
    } catch (err) {
      console.error('Failed to fetch workspace image registry:', err);
    } finally {
      // 所有出口（成功 / 未绑定 / 失败）统一结束加载，ImageModeSelect 收到后开始初始化
      repoInfoLoading.value = false;
    }
  }

  defineExpose({
    validate,
    getValue,
    getAppIDAutoSuffix,
    focusGitRepository: () => gitRepositoryRef.value?.focus(),
  });
</script>

<style scoped>
  .config-fields {
    padding-inline: clamp(24px, calc((100vw - 910px) / 2), 245px);
  }

  .equivalent-build-command {
    font-family: Consolas, 'Courier New', monospace;
  }

  .equivalent-build-command :deep(.build-command-comment) {
    color: var(--bkms-navy-5);
  }

  .equivalent-build-command :deep(.build-command-option) {
    color: var(--bkms-brand-3);
  }

  .equivalent-build-command :deep(.build-command-arg-key) {
    color: var(--bkms-accent-warm);
  }

  .equivalent-build-command :deep(.build-command-image) {
    color: var(--bkms-purple-2);
  }
</style>
