/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *  http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

import { ref } from 'vue';

import { cloneDeep } from 'lodash-es';
import { AppService } from '~/api/modules/v1/app';
import { APP_FRAMEWORKS, BLANK_LANGUAGES } from '~/common/app-types';
import { isPlatformBuilderImageRequired, isRuntimeModSupported } from '~/composables/use-app-runtime';
import { createPlatformBuildConfig } from '~/composables/use-platform-build';
import { createImageBuildConfig, serializeImageBuildConfig } from '~/pages/application/image-build-config';

import type {
  AppRuntimeDefinitionsOutputObj,
  BKMSAppModelSpecInput,
  BuildConfigInput,
  CreateBKMSAppRequest,
  FrameworkConfigFileInput,
  ImageBuildConfigInput,
  PipelineBuildConfigInput,
  PublicView,
  RepoBuildConfigInput,
} from '~/@types/v1/app';

export { createPlatformBuildConfig };

export interface BKMSAppForm {
  appModelSpec: BKMSAppModelSpecInput & { args: string[]; command: string[]; shCommand: string };
  framework: string;
  frameworkConfigFile: FrameworkConfigFileInput & { content: string };
  id: string;
  language: string;
  name: string;
  workspaceID: string;
  buildConfig: BuildConfigInput & {
    imageBuildConfig: ImageBuildConfigInput;
    pipelineBuildConfig: PipelineBuildConfigInput;
    repoBuildConfig: RepoBuildConfigInput & {
      dockerBuildArgs: Record<string, string>;
      imageBuildMode: 'platform' | 'repositoryDockerfile';
      platformBuildConfig: ReturnType<typeof createPlatformBuildConfig>;
    };
  };
}

/** 仅提交当前构建方式和技术栈使用的字段，清除表单中的残留配置。 */
export function buildBKMSAppPayload(form: BKMSAppForm, runtime: PublicView): CreateBKMSAppRequest {
  const appModelSpec = cloneDeep(form.appModelSpec);
  if (form.framework === APP_FRAMEWORKS.BLANK) {
    // 两种启动模式互斥；脚本保留原文，环境变量仍在创建后配置。
    appModelSpec.envVars = [];
    if (appModelSpec.shCommand) {
      appModelSpec.command = [];
      appModelSpec.args = [];
    } else {
      appModelSpec.command = appModelSpec.command?.map(value => value.trim()).filter(Boolean);
      appModelSpec.args = appModelSpec.args?.map(value => value.trim()).filter(Boolean);
    }
  }
  return {
    workspaceID: form.workspaceID,
    name: form.name,
    id: form.id,
    framework: form.framework,
    language: form.language,
    buildConfig: buildSourceConfig(form.buildConfig, runtime),
    appModelSpec,
    // blank 不接受框架文件字段，必须省略，不能传空对象。
    ...(isRuntimeModSupported(runtime, 'frameworkFile')
      ? { frameworkConfigFile: cloneDeep(form.frameworkConfigFile) }
      : {}),
  };
}

export function createBKMSAppForm(workspaceID: string, framework: string, language: string): BKMSAppForm {
  return {
    workspaceID,
    framework,
    language,
    name: '',
    id: '',
    buildConfig: {
      sourceType: 'codeRepository',
      imageBuildConfig: createImageBuildConfig(),
      repoBuildConfig: {
        type: 'TGit',
        defaultBranch: 'master',
        repoAlias: '',
        repoURL: '',
        sourceDir: '',
        dockerfile: './Dockerfile',
        dockerBuildArgs: {},
        imageBuildMode: 'repositoryDockerfile',
        platformBuildConfig: createPlatformBuildConfig(),
      },
      pipelineBuildConfig: { pipelineID: '', params: {} },
    },
    appModelSpec: { command: [], args: [], shCommand: '', envVars: [] },
    frameworkConfigFile: {
      name: framework === APP_FRAMEWORKS.TAF ? 'config.conf' : `trpc_${language}.yaml`,
      mountDir: framework === APP_FRAMEWORKS.TAF ? '/usr/local/taf/conf' : '/usr/local/trpc/bin/',
      content: '',
    },
  };
}

export function findRuntime(definitions: AppRuntimeDefinitionsOutputObj | null, framework: string, language: string) {
  if (framework === APP_FRAMEWORKS.BLANK && !BLANK_LANGUAGES.some(item => item === language)) return undefined;
  const definition = definitions?.frameworks?.find(item => item.name === framework);
  if (!definition?.supportedLanguages?.includes(language)) return undefined;
  return definitions?.matrix?.find(item => item.framework === framework && item.language === language);
}

export function useRuntimeDefinitions() {
  const definitions = ref<AppRuntimeDefinitionsOutputObj | null>(null);
  const loading = ref(false);
  const error = ref(false);
  async function load() {
    loading.value = true;
    error.value = false;
    try {
      definitions.value = await AppService.getAppRuntimeDefinitions({}, { interceptorErr: false });
    } catch {
      definitions.value = null;
      error.value = true;
    } finally {
      loading.value = false;
    }
  }
  return { definitions, loading, error, load };
}

/** 表单保留各来源草稿，提交时只复制所选来源的配置 */
function buildSourceConfig(config: BKMSAppForm['buildConfig'], runtime: PublicView): BuildConfigInput {
  const { sourceType } = config;
  if (sourceType === 'imageRegistry') {
    return { sourceType, imageBuildConfig: serializeImageBuildConfig(config.imageBuildConfig) };
  }

  if (sourceType === 'pipeline') {
    return { sourceType, pipelineBuildConfig: cloneDeep(config.pipelineBuildConfig) };
  }

  const repo: RepoBuildConfigInput = cloneDeep(config.repoBuildConfig);
  if (!isRuntimeModSupported(runtime, 'platformBuild')) repo.imageBuildMode = 'repositoryDockerfile';
  if (repo.imageBuildMode !== 'platform') {
    delete repo.platformBuildConfig;
  } else {
    repo.dockerfile = '';
    if (!isPlatformBuilderImageRequired(runtime) && repo.platformBuildConfig) {
      repo.platformBuildConfig.builderImage = '';
      repo.platformBuildConfig.extraFiles = [];
    }
  }
  return { sourceType, repoBuildConfig: repo };
}
