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

import { cloneDeep } from 'lodash-es';
import { normalizeTagConfig } from '~/composables/use-tag-config';

import type { BuildConfigOutputObj, TagConfigOutputObj } from '~/@types/v1/app';
import type { ImageBuildConfigInput, UpdateBuildConfigRequest } from '~/@types/v1/builds';
import type { GitRepositoryConfig } from '~/composables/use-git-repository-credentials';

export interface BuilderData {
  imageBuildConfig?: ImageBuildConfigInput;
  pipelineBuildConfig?: BuildConfigOutputObj['pipelineBuildConfig'] | null;
  repoBuildConfig?: (GitRepositoryConfig & NonNullable<BuildConfigOutputObj['repoBuildConfig']>) | null;
  sourceType?: string;
  tagConfig?: null | TagConfigOutputObj;
}
export type BuilderType = UpdateBuildConfigRequest['sourceType'];

/** 只从已保存的来源初始化草稿，镜像密码不回显 */
export function createBuilderData(config?: BuildConfigOutputObj): BuilderData {
  const sourceType = getBuilderType(config);
  if (sourceType === 'imageRegistry') {
    const { name = '', username = '' } = config?.imageBuildConfig ?? {};
    return { sourceType, imageBuildConfig: { name, username, password: '' } };
  }

  const tagConfig = cloneDeep(config?.tagConfig);
  return sourceType === 'pipeline'
    ? { sourceType, tagConfig, pipelineBuildConfig: cloneDeep(config?.pipelineBuildConfig ?? { pipelineID: '' }) }
    : { sourceType, tagConfig, repoBuildConfig: cloneDeep(config?.repoBuildConfig ?? {}) };
}

/** 两个编辑入口共用请求格式，避免切换来源时把其他来源的配置一并提交 */
export function formatUpdateBuildConfig(
  appID: string,
  data: BuilderData,
  originalUsername?: string,
): UpdateBuildConfigRequest {
  const sourceType = data.sourceType;
  // 更新接口以 null 清空未开启的版本策略和互斥的构建配置，生成类型只声明了可选字段
  const params = {
    appID,
    sourceType,
    tagConfig: normalizeTagConfig(sourceType === 'imageRegistry' ? null : data.tagConfig),
  };
  if (sourceType === 'imageRegistry') {
    const { name, username = '', password } = data.imageBuildConfig!;
    const image: ImageBuildConfigInput = { name, username };
    // 保留账号时省略空密码以沿用原凭证；主动清除账号时同时清除密码
    if (password || (originalUsername && !username)) image.password = password || '';

    const request = { ...params, image };
    return request as UpdateBuildConfigRequest;
  }

  const request = {
    ...params,
    codeRepo: sourceType === 'codeRepository' ? data.repoBuildConfig : null,
    pipeline: sourceType === 'pipeline' ? data.pipelineBuildConfig : null,
  };
  return request as UpdateBuildConfigRequest;
}

export function getBuilderType(config?: BuildConfigOutputObj): BuilderType {
  const source = config?.sourceType;
  return source === 'pipeline' || source === 'imageRegistry' ? source : 'codeRepository';
}
