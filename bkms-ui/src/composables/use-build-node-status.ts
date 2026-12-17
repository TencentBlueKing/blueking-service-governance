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

/** 在线以外都提示：离线、节点已从蓝盾删除、状态查不回来 */
const PROBLEMATIC_BUILD_NODE_STATES = new Set(['offline', 'notFound', 'unknown']);

/** 蓝盾环境管理里的节点列表，和私有构建机页的跳转地址一致 */
export function buildBkciNodeListUrl(projectCode: string): string {
  return `${import.meta.env.BK_DEVOPS}/console/environment/${projectCode}/pipeline/node/allNode`;
}

/** 已绑定且状态异常、同时能拼出蓝盾节点列表链接时才展示告警 */
export function shouldShowBuildNodeStatusWarning(
  bindingState?: null | {
    binding?: null | { state?: string };
    projectCode?: string;
  },
): boolean {
  if (!bindingState?.projectCode) return false;

  return isBuildNodeStatusProblematic(bindingState.binding?.state);
}

/** 绑定构建机的状态是否需要在构建页提示 */
function isBuildNodeStatusProblematic(state?: string): boolean {
  return !!state && PROBLEMATIC_BUILD_NODE_STATES.has(state);
}
