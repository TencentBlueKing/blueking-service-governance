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
  <Sideslider
    v-model:is-show="isShow"
    :before-close="handleBeforeClose"
    :title="$t('编辑构建配置')"
    :width="960"
    @closed="handleClose"
  >
    <div
      class="py-[16px] px-[24px]"
      :inert="saving"
    >
      <Form
        ref="formRef"
        form-type="vertical"
        :model="builderData"
        :rules="rules"
      >
        <Form.FormItem
          class="inline-block"
          :label="$t('来源')"
          required
        >
          <Button.ButtonGroup class="flex items-center w-[420px]">
            <Button
              v-if="!frontendFeatures.sourceProvidersUnavailable"
              class="flex-1"
              :selected="currentBuilderType === 'codeRepository'"
              @click="toggleBuilderType('codeRepository')"
              >{{ $t('源码仓库') }}</Button
            >
            <Button
              class="flex-1"
              :selected="currentBuilderType === 'pipeline'"
              @click="toggleBuilderType('pipeline')"
              >{{ $t('流水线') }}</Button
            >
          </Button.ButtonGroup>
        </Form.FormItem>
        <div v-if="currentBuilderType === 'codeRepository' && !frontendFeatures.sourceProvidersUnavailable">
          <GitRepositoryForm
            v-if="builderData.repoBuildConfig"
            ref="gitRepositoryRef"
            :baseline="initialGitRepository"
            :config="builderData.repoBuildConfig"
            is-edit-mode
            :workspace="spaceStore.currentSpace"
            @change="handleProjectChange"
          />
          <Form.FormItem
            class="flex-none"
            :label="$t('默认分支')"
            property="repoBuildConfig.defaultBranch"
            required
          >
            <Input v-model.trim="builderData!.repoBuildConfig!.defaultBranch" />
          </Form.FormItem>
          <Form.FormItem
            :label="$t('构建目录')"
            property="repoBuildConfig.sourceDir"
          >
            <Input v-model.trim="builderData!.repoBuildConfig!.sourceDir" />
          </Form.FormItem>
          <!-- 构建方式 -->
          <Form.FormItem
            :label="$t('构建方式')"
            property="repoBuildConfig.imageBuildMode"
            required
          >
            <CardRadio
              v-model="builderData!.repoBuildConfig!.imageBuildMode"
              :options="buildTypeOptions"
            />
          </Form.FormItem>
          <!-- 使用仓库 Dockerfile -->
          <template v-if="builderData!.repoBuildConfig!.imageBuildMode === 'repositoryDockerfile'">
            <Form.FormItem
              :label="$t('Dockerfile 路径')"
              property="repoBuildConfig.dockerfile"
            >
              <Input v-model.trim="builderData!.repoBuildConfig!.dockerfile" />
            </Form.FormItem>
          </template>
          <!-- 平台通用构建 -->
          <template v-else-if="platformBuildSupported && builderData!.repoBuildConfig!.imageBuildMode === 'platform'">
            <Form.FormItem
              v-if="requiresBuilderImage"
              :label="$t('构建镜像')"
              required
            >
              <div v-bkloading="{ loading: repoInfoLoading, size: 'small' }">
                <ImageModeSelect
                  v-model="builderData!.repoBuildConfig!.platformBuildConfig!.builderImage"
                  :language="effectiveLanguage"
                  :repo-info="workspaceRepoInfo"
                  :repo-info-loading="repoInfoLoading"
                  type="builder"
                  validate-prefix="repoBuildConfig"
                  @init-complete="forceCleanDirtyTag"
                />
              </div>
            </Form.FormItem>
            <Form.FormItem
              :label="$t('运行镜像')"
              required
            >
              <div v-bkloading="{ loading: repoInfoLoading, size: 'small' }">
                <ImageModeSelect
                  v-model="builderData!.repoBuildConfig!.platformBuildConfig!.runnerImage"
                  :language="effectiveLanguage"
                  :peer-image-value="
                    requiresBuilderImage ? builderData!.repoBuildConfig!.platformBuildConfig!.builderImage : ''
                  "
                  :repo-info="workspaceRepoInfo"
                  :repo-info-loading="repoInfoLoading"
                  type="runner"
                  validate-prefix="repoBuildConfig"
                  @init-complete="forceCleanDirtyTag"
                />
              </div>
            </Form.FormItem>
            <Form.FormItem
              :label="$t('产物目录')"
              property="repoBuildConfig.platformBuildConfig.artifactDir"
            >
              <Input
                v-model="builderData!.repoBuildConfig!.platformBuildConfig!.artifactDir"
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
                    <span class="text-[14px] bkms-text-title">{{ $t('编译前置命令') }}</span>
                    <Tag :theme="requiresBuilderImage ? 'info' : 'success'">{{
                      requiresBuilderImage ? $t('builder 阶段') : $t('runner 阶段')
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
                    <span class="text-[14px] bkms-text-title">{{ $t('编译命令') }}</span>
                    <Tag :theme="requiresBuilderImage ? 'info' : 'success'">{{
                      requiresBuilderImage ? $t('builder 阶段') : $t('runner 阶段')
                    }}</Tag>
                  </div>
                  <Input
                    v-model="buildText"
                    :placeholder="buildPlaceholder"
                    :rows="4"
                    type="textarea"
                  />
                  <BuildOutputHint
                    :app-name="props.appName"
                    class="mt-[16px]"
                    :requires-builder-image="requiresBuilderImage"
                  />
                </div>
                <div
                  v-if="requiresBuilderImage"
                  class="mb-[24px] last:mb-0"
                >
                  <div class="flex items-center gap-[8px] mb-[8px]">
                    <span class="text-[14px] bkms-text-title">{{ $t('打包额外文件') }}</span>
                    <Tag theme="success">{{ $t('runner 阶段') }}</Tag>
                  </div>
                  <Input
                    v-model="extraFilesText"
                    :placeholder="extraFilesPlaceholder"
                    :rows="4"
                    type="textarea"
                  />
                  <p class="mt-[4px] leading-[20px] text-bkms-navy-5">
                    {{
                      $t(
                        '文件会按相对路径打包到运行镜像的 /app 目录，例如 data/privatekey.pem 打包后为 /app/data/privatekey.pem。',
                      )
                    }}
                  </p>
                </div>
                <div class="mb-[24px] last:mb-0">
                  <div class="flex items-center gap-[8px] mb-[8px]">
                    <span class="text-[14px] bkms-text-title">{{ $t('运行环境命令') }}</span>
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
                    <span class="text-[14px] bkms-text-title">{{ $t('镜像入口命令') }}</span>
                    <Tag theme="success">{{ $t('runner 阶段') }}</Tag>
                  </div>
                  <Input
                    v-model.trim="builderData!.repoBuildConfig!.platformBuildConfig!.commands!.start"
                    :placeholder="startPlaceholder"
                    :rows="4"
                    type="textarea"
                  />
                  <p class="mt-[4px] leading-[20px] text-bkms-navy-5">
                    {{ $t('写入镜像的默认启动方式（ENTRYPOINT），构建时固化到镜像中。部署时可被「运行命令」覆盖') }}
                  </p>
                </div>
              </ToggleCard>
            </Form.FormItem>
          </template>
          <Form.FormItem
            :label="$t('构建参数')"
            property="repoBuildConfig.dockerBuildArgs"
          >
            <GoBuildArgs
              v-model="builderData!.repoBuildConfig!.dockerBuildArgs"
              :language="props.language"
            />
          </Form.FormItem>
          <TagConfigForm
            v-model="tagConfig"
            :label="$t('推荐版本号')"
            property="repoBuildConfig.tagConfig"
          />
        </div>
        <template v-else-if="currentBuilderType === 'pipeline'">
          <Form.FormItem
            :label="$t('流水线')"
            property="pipelineBuildConfig.pipelineID"
            required
          >
            <!-- 流水线下拉组件 -->
            <PipelineSelector
              v-model="builderData.pipelineBuildConfig!.pipelineID"
              :workspace="spaceStore.currentSpace"
              @update:model-value="getParamsData"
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

          <Form.FormItem
            v-if="isPipelineIdValid && params.length"
            :label="$t('流水线参数配置')"
          >
            <div
              v-bkloading="{ loading: paramsLoading }"
              class="bkms-bg-page rounded-bkms-card px-[24px] pt-[16px]"
            >
              <PipelineParamsForm
                ref="pipelineParamsRef"
                :params="validParams"
              />
            </div>
          </Form.FormItem>
          <BkmsException
            v-else
            :description="builderData.pipelineBuildConfig?.pipelineID ? $t('流水线无参数配置') : $t('请先选择流水线')"
            scene="part"
            type="empty"
          >
          </BkmsException>
          <!-- 流水线-推荐版本号 -->
          <TagConfigForm
            v-model="tagConfig"
            :label="$t('推荐版本号')"
            property="pipelineBuildConfig.tagConfig"
          />
        </template>
      </Form>
    </div>
    <template #footer>
      <div class="flex items-center">
        <Button
          class="min-w-[88px]"
          :disabled="
            currentBuilderType === 'codeRepository' &&
            builderData.repoBuildConfig?.imageBuildMode === 'platform' &&
            !platformBuildSupported
          "
          :loading="validating || saving"
          theme="primary"
          @click="handleSave"
        >
          {{ $t('保存') }}
        </Button>
        <Button
          class="min-w-[88px] ml-[8px]"
          @click="handleClose"
        >
          {{ $t('取消') }}
        </Button>
      </div>
    </template>
  </Sideslider>
</template>

<script lang="ts" setup>
  import { computed, nextTick, ref, watch } from 'vue';

  import { Button, Form, Input, Sideslider, Tag } from 'bkui-vue';
  import { Share } from 'bkui-vue/lib/icon';
  import { cloneDeep } from 'lodash-es';
  import { useI18n } from 'vue-i18n';
  import { BuildConfigOutputObj, TagConfigOutputObj } from '~/@types/v1/app';
  import { BkCIPipelineVariableOutput } from '~/@types/v1/bkintegrations-bkci';
  import { BkintegrationsBkciService } from '~/api/modules/v1';
  import { WorkspaceService } from '~/api/modules/v1/workspace';
  import { DOC_LINKS } from '~/common/const';
  import CardRadio, { type CardRadioOption } from '~/components/card-radio.vue';
  import TagConfigForm from '~/components/tag-config-form.vue';
  import ToggleCard from '~/components/toggle-card.vue';
  import { isPlatformBuilderImageRequired, isRuntimeModSupported } from '~/composables/use-app-runtime';
  import { type GitRepositoryConfig, serializeGitRepository } from '~/composables/use-git-repository-credentials';
  import useLeaveConfirm from '~/composables/use-leave-confirm';
  import {
    createArtifactDirRules,
    createPlatformBuildConfig,
    getBuildCommandPlaceholder,
    getDefaultArtifactDir,
    getPreBuildCommandPlaceholder,
    getStartCommandPlaceholder,
  } from '~/composables/use-platform-build';
  import BuildOutputHint from '~/pages/application/components/build-output-hint.vue';
  import GitRepositoryForm from '~/pages/application/components/git-repository-form.vue';
  import GoBuildArgs from '~/pages/application/components/go-build-args.vue';
  import ImageModeSelect from '~/pages/application/components/image-mode-select.vue';
  import PipelineParamsForm from '~/pages/application/components/pipeline-params-form.vue';
  import { useAppDetail } from '~/stores/app-detail';
  import { useFrontendFeaturesStore } from '~/stores/frontend-features';
  import { useSpaceStore } from '~/stores/space';

  // BuildConfigOutputObj 已包含 tagConfig 字段，使用 Partial 使其可选
  // 同时使 repoBuildConfig 和 pipelineBuildConfig 可以为 null
  type BuilderData = Omit<BuildConfigOutputObj, 'pipelineBuildConfig' | 'repoBuildConfig' | 'tagConfig'> & {
    pipelineBuildConfig?: BuildConfigOutputObj['pipelineBuildConfig'] | null;
    repoBuildConfig?: (GitRepositoryConfig & NonNullable<BuildConfigOutputObj['repoBuildConfig']>) | null;
    tagConfig?: null | TagConfigOutputObj;
  };

  type BuilderType = 'codeRepository' | 'pipeline';
  interface IProps {
    appName?: string;
    language?: string;
    saving?: boolean;
    type: BuilderType;
  }

  const isShow = defineModel<boolean>('isShow');
  const builderData = defineModel<BuilderData>('builderData', { required: true });
  const props = defineProps<IProps>();
  const emit = defineEmits(['confirm']);
  const spaceStore = useSpaceStore();
  const appDetailStore = useAppDetail();
  const frontendFeatures = useFrontendFeaturesStore();
  const platformBuildSupported = computed(() => isRuntimeModSupported(appDetailStore.runtime, 'platformBuild'));
  const requiresBuilderImage = computed(() => isPlatformBuilderImageRequired(appDetailStore.runtime));
  const effectiveLanguage = computed(() => props.language || appDetailStore.runtime?.language || '');

  /** 空间镜像仓库信息（供 ImageModeSelect 复用，避免 builder/runner 两个实例重复请求 getWorkspace） */
  const workspaceRepoInfo = ref<null | { password: string; repositoryAddress: string; username: string }>(null);
  /** 仓库信息加载状态：加载期间 ImageModeSelect 显示 loading 并等待就绪后再初始化 */
  const repoInfoLoading = ref(false);
  // 使用 useLeaveConfirm hook 管理表单变化检测
  const { confirmBox, forceCleanDirtyTag } = useLeaveConfirm(builderData);
  /** 当前选中的来源 */
  const currentBuilderType = ref();
  const gitRepositoryRef = ref<InstanceType<typeof GitRepositoryForm> | null>(null);
  const initialGitRepository = ref<GitRepositoryConfig>();
  const validating = ref(false);

  /** 缓存各来源的表单数据，切换时不丢失已填写内容 */
  const repoBuildConfigCache = ref<BuilderData['repoBuildConfig']>(null);
  const pipelineBuildConfigCache = ref<BuildConfigOutputObj['pipelineBuildConfig'] | null>(null);
  const tagConfigCache = ref<Record<BuilderType, null | TagConfigOutputObj>>({
    codeRepository: null,
    pipeline: null,
  });
  /** 缓存流水线参数列表 */
  const pipelineParamsCache_list = ref<BkCIPipelineVariableOutput[]>([]);

  const DEFAULT_REPO_CONFIG: BuildConfigOutputObj['repoBuildConfig'] = {
    type: '',
    defaultBranch: '',
    repoAlias: '',
    repoURL: '',
    sourceDir: '',
    dockerfile: '',
    dockerBuildArgs: {},
    imageBuildMode: 'repositoryDockerfile',
    platformBuildConfig: createPlatformBuildConfig(),
  };
  const DEFAULT_PIPELINE_CONFIG: BuildConfigOutputObj['pipelineBuildConfig'] = {
    pipelineID: '',
    params: {},
  };

  const { t } = useI18n();
  const artifactDirPlaceholder = computed(() => getDefaultArtifactDir(effectiveLanguage.value));
  const preBuildPlaceholder = computed(() => getPreBuildCommandPlaceholder(t, requiresBuilderImage.value));
  const buildPlaceholder = computed(() => getBuildCommandPlaceholder(t, effectiveLanguage.value, props.appName));
  const startPlaceholder = computed(() => getStartCommandPlaceholder(t, requiresBuilderImage.value));
  const extraFilesPlaceholder = computed(
    () => `${t('每行一个，可填写文件路径或目录，相对构建目录，例如：')}\ndata/privatekey.pem\ncerts/`,
  );

  // 镜像字段校验已迁移至 ImageModeSelect 组件内 FormItem 级 rules，
  // 父级 formRef.validate() 经跨组件注册机制生效
  const rules = ref({
    'repoBuildConfig.sourceDir': [
      {
        message: t('构建目录不能以 / 开头'),
        trigger: 'blur',
        validator: (value: string) => !value || !value.startsWith('/'),
      },
    ],
    'repoBuildConfig.platformBuildConfig.artifactDir': createArtifactDirRules(t),
  });

  // 能力不支持时禁用选项并保留已有配置，避免打开侧栏就改写表单。
  const buildTypeOptions = computed<CardRadioOption[]>(() => [
    {
      value: 'platform',
      label: t('平台通用构建'),
      description: t('无需编写和维护 Dockerfile，平台按标准框架自动完成构建。可按需在「高级命令」补充构建步骤。'),
      disabled: !platformBuildSupported.value,
      disabledTip: t('当前应用不支持平台通用构建'),
    },
    {
      value: 'repositoryDockerfile',
      label: t('使用仓库 Dockerfile'),
      description: t(
        '完全使用代码仓库中你自己维护的 Dockerfile 构建，平台不介入生成，构建过程以仓库内的 Dockerfile 为准。',
      ),
    },
  ]);

  // ========== 构建方式互斥 ==========
  // 切到 platform → 清空 dockerfile（镜像列表由 ImageModeSelect 组件挂载后自行拉取）
  // 切到 repositoryDockerfile → 重置 platformBuildConfig（组件随 v-if 卸载，状态自然清空）
  watch(
    () => builderData.value?.repoBuildConfig?.imageBuildMode,
    newVal => {
      if (!builderData.value?.repoBuildConfig) return;
      if (newVal === 'platform') {
        builderData.value.repoBuildConfig.dockerfile = '';
      } else if (newVal === 'repositoryDockerfile') {
        builderData.value.repoBuildConfig.platformBuildConfig = createPlatformBuildConfig();
      }
    },
  );

  // ========== 数组命令 ↔ textarea 文本转换（写入时每行自动去除首尾空格并过滤空行）==========
  const preBuildText = computed({
    get: () => builderData.value?.repoBuildConfig?.platformBuildConfig?.commands?.preBuild?.join('\n') ?? '',
    set: val => {
      if (builderData.value?.repoBuildConfig?.platformBuildConfig?.commands) {
        builderData.value.repoBuildConfig.platformBuildConfig.commands.preBuild = val
          ? val
              .split('\n')
              .map(s => s.trim())
              .filter(Boolean)
          : [];
      }
    },
  });

  const buildText = computed({
    get: () => builderData.value?.repoBuildConfig?.platformBuildConfig?.commands?.build?.join('\n') ?? '',
    set: val => {
      if (builderData.value?.repoBuildConfig?.platformBuildConfig?.commands) {
        builderData.value.repoBuildConfig.platformBuildConfig.commands.build = val
          ? val
              .split('\n')
              .map(s => s.trim())
              .filter(Boolean)
          : [];
      }
    },
  });

  const runtimeEnvText = computed({
    get: () => builderData.value?.repoBuildConfig?.platformBuildConfig?.commands?.runtimeEnv?.join('\n') ?? '',
    set: val => {
      if (builderData.value?.repoBuildConfig?.platformBuildConfig?.commands) {
        builderData.value.repoBuildConfig.platformBuildConfig.commands.runtimeEnv = val
          ? val
              .split('\n')
              .map(s => s.trim())
              .filter(Boolean)
          : [];
      }
    },
  });

  const extraFilesText = computed({
    get: () => builderData.value?.repoBuildConfig?.platformBuildConfig?.extraFiles?.join('\n') ?? '',
    set: val => {
      if (builderData.value?.repoBuildConfig?.platformBuildConfig) {
        builderData.value.repoBuildConfig.platformBuildConfig.extraFiles = val
          ? val
              .split('\n')
              .map(s => s.trim())
              .filter(Boolean)
          : [];
      }
    },
  });

  /** 缓存当前来源的表单数据 */
  const cacheCurrentTypeData = (type: BuilderType) => {
    if (type === 'codeRepository') {
      if (builderData.value.repoBuildConfig) delete builderData.value.repoBuildConfig.password;
      repoBuildConfigCache.value = cloneDeep(builderData.value.repoBuildConfig);
    } else {
      pipelineBuildConfigCache.value = cloneDeep(builderData.value.pipelineBuildConfig);
      pipelineParamsCache_list.value = cloneDeep(params.value);
    }
    tagConfigCache.value[type] = cloneDeep(tagConfig.value);
  };

  /** 恢复目标来源的表单数据 */
  const restoreTargetTypeData = (type: BuilderType) => {
    if (type === 'pipeline') {
      builderData.value.pipelineBuildConfig = pipelineBuildConfigCache.value
        ? cloneDeep(pipelineBuildConfigCache.value)
        : cloneDeep(DEFAULT_PIPELINE_CONFIG);
      builderData.value.repoBuildConfig = null;
      params.value = pipelineBuildConfigCache.value ? cloneDeep(pipelineParamsCache_list.value) : params.value;
    } else {
      builderData.value.repoBuildConfig = repoBuildConfigCache.value
        ? cloneDeep(repoBuildConfigCache.value)
        : cloneDeep(DEFAULT_REPO_CONFIG);
      builderData.value.pipelineBuildConfig = null;
      if (!pipelineBuildConfigCache.value) params.value = [];
    }
    tagConfig.value = tagConfigCache.value[type] ?? null;
  };

  /** 切换来源，保留之前填写的表单数据 */
  const toggleBuilderType = (type: BuilderType) => {
    if (type === currentBuilderType.value) return;
    cacheCurrentTypeData(currentBuilderType.value as BuilderType);
    restoreTargetTypeData(type);
    currentBuilderType.value = type;
  };

  // 推荐版本号配置（使用 TagConfigForm 组件的 v-model）
  const tagConfig = ref<null | TagConfigOutputObj>(null);

  /** 保存 tagConfig 到 builderData */
  const saveTagConfig = () => {
    builderData.value.tagConfig = tagConfig.value;
  };

  /** 从 builderData 回显 tagConfig */
  const restoreTagConfig = () => {
    const existingTagConfig = builderData.value?.tagConfig;
    tagConfig.value = existingTagConfig || null;
  };

  /** 切换代码库时清空旧默认分支。 */
  const handleProjectChange = () => {
    if (!builderData.value?.repoBuildConfig) return;
    builderData.value.repoBuildConfig.defaultBranch = '';
  };
  /** 流水线动态表单字段 */
  const params = ref<BkCIPipelineVariableOutput[]>([]);
  const validParams = computed(() =>
    params.value.filter((item): item is BkCIPipelineVariableOutput & { id: string } => !!item.id),
  );
  /** 请求动态表单字段时loading */
  const paramsLoading = ref(false);
  /** 请求的流水线ID是否能够有效查找到字段 */
  const isPipelineIdValid = ref(true);

  /** 使用上一次的参数，作为动态表单的props传入 */
  const lastParamsValue = ref<Record<string, number | string | undefined>>({});
  /** 记录初始化时pipelineId和它的上一次使用的参数 */
  const pipelineParamsCache: Map<string, Record<string, number | string>> = new Map();

  /** 切换 使用上一次的参数/默认参数 */
  const handleFeedbackParamsValue = () => {
    /** 获取pipelineId缓存的数据（上一次的参数） */
    const pipelineID = builderData.value.pipelineBuildConfig?.pipelineID;
    if (!pipelineID) return;

    const cacheValue = pipelineParamsCache.get(pipelineID);
    if (cacheValue) {
      // 触发使用上一次的参数
      for (const item of params.value) {
        lastParamsValue.value[item.id!] = cacheValue[item.id!];
      }
    } else {
      for (const item of params.value) {
        lastParamsValue.value[item.id!] = item.defaultValue;
      }
    }
    // 更新动态表单内的input value
    pipelineParamsRef.value?.setData(lastParamsValue.value);
  };

  /** 获取动态表单，维护loading状态及pipeline有效状态 */
  const getParamsData = async (pipelineId: string) => {
    try {
      paramsLoading.value = true;
      const res = await BkintegrationsBkciService.getBkCIPipelineVariables({
        workspaceID: spaceStore.currentSpace,
        pipelineID: pipelineId,
      });
      params.value = res || [];
      isPipelineIdValid.value = true;
      // 回显pipelineId对应的cacheValue
      nextTick(() => handleFeedbackParamsValue());
    } catch (err) {
      console.error(err);
      isPipelineIdValid.value = false;
    } finally {
      paramsLoading.value = false;
    }
  };

  const formRef = ref();
  const pipelineParamsRef = ref();
  function handleArtifactDirBlur() {
    const platformCfg = builderData.value?.repoBuildConfig?.platformBuildConfig;
    if (platformCfg?.artifactDir) {
      platformCfg.artifactDir = platformCfg.artifactDir.trim();
    }
  }

  function handleArtifactDirClear() {
    formRef.value?.clearValidate?.('repoBuildConfig.platformBuildConfig.artifactDir');
  }

  /** 保存编辑 */
  const handleSave = async () => {
    if (validating.value || props.saving) return;
    if (
      currentBuilderType.value === 'codeRepository' &&
      builderData.value.repoBuildConfig?.imageBuildMode === 'platform' &&
      !platformBuildSupported.value
    )
      return;
    validating.value = true;
    try {
      handleArtifactDirBlur();
      const formValid = await formRef.value.validate().catch(() => false);
      if (!formValid || !isShow.value) return;
      if (currentBuilderType.value === 'codeRepository' && !(await gitRepositoryRef.value?.ensureReady())) return;
      if (!isShow.value) return;

      if (currentBuilderType.value === 'pipeline') {
        // 获取并验证流水线参数
        let params = {};
        if (pipelineParamsRef.value) {
          const { valid, data } = await pipelineParamsRef.value.save();
          if (!valid) return;
          params = data;
        }
        forceCleanDirtyTag(() => {
          builderData.value.sourceType = 'pipeline';
          if (builderData.value.pipelineBuildConfig) builderData.value.pipelineBuildConfig.params = params;
          builderData.value.repoBuildConfig = null;
          saveTagConfig();
          emit('confirm');
        });
      } else {
        forceCleanDirtyTag(() => {
          builderData.value.sourceType = 'codeRepository';
          builderData.value.pipelineBuildConfig = null;
          // 根据构建方式清理不相关字段
          const repo = serializeGitRepository(
            builderData.value.repoBuildConfig!,
            frontendFeatures.sourceProviders,
            gitRepositoryRef.value?.username,
          );
          if (repo.imageBuildMode === 'platform') {
            // platform 模式下清空 dockerfile；单阶段模板清空构建镜像与打包额外文件
            repo.dockerfile = '';
            if (!requiresBuilderImage.value && repo.platformBuildConfig) {
              repo.platformBuildConfig.builderImage = '';
              repo.platformBuildConfig.extraFiles = [];
            }
          } else {
            repo.platformBuildConfig = undefined;
          }
          builderData.value.repoBuildConfig = repo;
          saveTagConfig();
          emit('confirm');
        });
      }
      await nextTick();
    } finally {
      validating.value = false;
    }
  };

  /** 初始化侧栏数据 */
  const init = async () => {
    initialGitRepository.value =
      props.type === 'codeRepository' && builderData.value.repoBuildConfig?.repoURL
        ? cloneDeep(builderData.value.repoBuildConfig)
        : undefined;
    // 回显来源
    currentBuilderType.value = props.type;

    // 拉取空间镜像仓库信息（供 ImageModeSelect 复用）
    fetchWorkspaceRepoInfo();

    // 重置缓存（每次打开侧边栏时重新开始）
    repoBuildConfigCache.value = null;
    pipelineBuildConfigCache.value = null;
    pipelineParamsCache_list.value = [];
    tagConfigCache.value = { codeRepository: null, pipeline: null };

    // 将当前来源的初始数据存入缓存，以便切换回来时恢复
    if (props.type === 'pipeline' && builderData.value.pipelineBuildConfig) {
      pipelineBuildConfigCache.value = cloneDeep(builderData.value.pipelineBuildConfig);
      // 初始化时便将上一次使用的参数存入Map
      const pipelineID = builderData.value.pipelineBuildConfig.pipelineID ?? '';
      pipelineParamsCache.set(pipelineID, cloneDeep(builderData.value.pipelineBuildConfig.params ?? {}));

      if (pipelineID) {
        getParamsData(pipelineID);
      }
    } else if (props.type === 'codeRepository') {
      repoBuildConfigCache.value = cloneDeep(builderData.value?.repoBuildConfig);
      // 初始化构建方式默认值
      if (!builderData.value?.repoBuildConfig?.imageBuildMode) {
        if (builderData.value.repoBuildConfig) {
          builderData.value.repoBuildConfig.imageBuildMode = 'repositoryDockerfile';
        }
      }
      // 初始化 platformBuildConfig
      if (!builderData.value?.repoBuildConfig?.platformBuildConfig) {
        if (builderData.value.repoBuildConfig) {
          builderData.value.repoBuildConfig.platformBuildConfig = createPlatformBuildConfig();
        }
      }
      if (
        builderData.value.repoBuildConfig?.platformBuildConfig &&
        !builderData.value.repoBuildConfig.platformBuildConfig.extraFiles
      ) {
        builderData.value.repoBuildConfig.platformBuildConfig.extraFiles = [];
      }
      // 镜像列表由 ImageModeSelect 组件挂载后自行拉取与模式识别
    }
    // 回显 tagConfig 配置
    restoreTagConfig();
    // 将初始 tagConfig 存入对应来源的缓存
    tagConfigCache.value[props.type] = cloneDeep(tagConfig.value);
  };

  /** 拉取空间镜像仓库信息，供 ImageModeSelect 复用（避免 builder/runner 两个实例重复请求） */
  async function fetchWorkspaceRepoInfo() {
    repoInfoLoading.value = true;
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
      // dirty 清理改由 ImageModeSelect 初始化完成事件（init-complete）统一处理：
      // 回填 emit 发生在 repoInfoLoading 结束后，晚于此处的 nextTick 竞争时机
    } catch (err) {
      console.error('Failed to fetch workspace image registry:', err);
    } finally {
      // 所有出口（成功 / 未绑定 / 失败）统一结束加载，ImageModeSelect 收到后开始初始化
      repoInfoLoading.value = false;
    }
  }

  function handleBeforeClose() {
    if (validating.value || props.saving) return false;
    return confirmBox();
  }

  async function handleClose() {
    if (await handleBeforeClose()) {
      isShow.value = false;
    }
  }

  /**
   * 查看流水线构建操作指引
   */
  function handleViewGuide() {
    const docUrl = `${import.meta.env.BK_DOC_URL}${DOC_LINKS.PIPELINE_BUILD_GUIDE}`;
    window.open(docUrl, '_blank');
  }

  watch(isShow, val => {
    if (val) {
      init();
    } else {
      if (builderData.value.repoBuildConfig) delete builderData.value.repoBuildConfig.password;
      repoBuildConfigCache.value = null;
      gitRepositoryRef.value?.invalidate();
    }
    forceCleanDirtyTag();
  });
</script>
