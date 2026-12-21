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

import type { ImageBuildConfigInput, ImageBuildConfigOutputObj } from '~/@types/v1/app';

/** 仅新建草稿默认用空间凭证，旧配置未标明凭证类型时仍按自定义处理。 */
export function createImageBuildConfig(saved?: ImageBuildConfigOutputObj): ImageBuildConfigInput {
  const useWorkspaceCredential = saved === undefined || !!saved.useWorkspaceCredential;
  const name = saved?.name ?? '';
  if (useWorkspaceCredential) return { name, useWorkspaceCredential };

  return { name, useWorkspaceCredential, username: saved?.username ?? '', password: '' };
}

/** 详情页仅展示应用自己配置的账号，空间账号由空间设置维护。 */
export function getImageRegistryDisplay(image: ImageBuildConfigOutputObj | undefined, t: (key: string) => string) {
  return {
    name: image?.name,
    credential: image?.useWorkspaceCredential ? t('空间仓库凭证') : t('自定义凭证'),
    username: image?.useWorkspaceCredential ? undefined : image?.username,
  };
}

/** 只提交所选模式的字段，编辑时省略空密码以复用已保存的凭证。 */
export function serializeImageBuildConfig(
  { name, useWorkspaceCredential = false, username = '', password }: ImageBuildConfigInput,
  originalUsername?: string,
): ImageBuildConfigInput {
  if (useWorkspaceCredential) return { name, useWorkspaceCredential };

  const image: ImageBuildConfigInput = { name, useWorkspaceCredential, username };
  // 清除已有账号时，必须显式传空密码才能同时清除旧凭证。
  if (password || (originalUsername && !username)) image.password = password || '';

  return image;
}
