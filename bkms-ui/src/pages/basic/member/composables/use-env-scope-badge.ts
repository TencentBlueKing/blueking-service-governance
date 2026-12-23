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

import { computed } from 'vue';

import { useI18n } from 'vue-i18n';
import { envTypeMap } from '~/composables/use-env-manager';

import type { EnvOutput } from '~/@types/v1/env';
import type { EnvScopeSelection } from '~/pages/basic/member/core/scope-rules';

/** 环境范围徽标输入的参数：环境列表、范围模式、已选环境/环境类型 */
export type EnvScopeBadgeInput = {
  envList?: EnvLookup[];
  /** 角色详情返回的指定环境；优先按 id 反查展示名 */
  envRefs?: Array<{ id: string; name: string }>;
} & Partial<Pick<EnvScopeSelection, 'envIDs' | 'envMode' | 'envTypes'>>;

/** 环境范围徽标状态：empty 表示未选范围需弱化，suffix 为徽标后缀文案 */
export interface EnvScopeBadgeState {
  empty: boolean;
  suffix: string;
}

/** 反查环境展示名所需的最小环境字段 */
type EnvLookup = Pick<EnvOutput, 'displayName' | 'id' | 'name'>;

/** 部署与观测 / 环境管理旁的范围 Tag 后缀，创建与查看共用同一套「：开发、测试」写法 */
export function useEnvScopeBadge(input: () => EnvScopeBadgeInput) {
  const { t } = useI18n();

  /** 按环境范围模式生成徽标状态：全部环境 / 按环境类型 / 指定环境 */
  function buildEnvScopeBadgeState(params: EnvScopeBadgeInput): EnvScopeBadgeState {
    const envMode = params.envMode ?? 'all';
    const envTypes = params.envTypes ?? [];
    const envList = params.envList ?? [];
    const envTokens = params.envRefs?.length ? params.envRefs : (params.envIDs ?? []);

    if (envMode === 'all') {
      return { empty: false, suffix: t('：{names}', { names: t('全部环境') }) };
    }

    if (envMode === 'types') {
      if (!envTypes.length) {
        return { empty: true, suffix: t('：{names}', { names: t('请先选择环境类型') }) };
      }
      const names = envTypes.map(type => envTypeMap[type]?.name || type).join(t('、'));
      return { empty: false, suffix: t('：{names}', { names }) };
    }

    if (!envTokens.length) {
      return { empty: true, suffix: t('：{names}', { names: t('请先选择环境') }) };
    }

    const resolved = envTokens.map(token => resolveEnvLabel(token, envList));
    if (resolved.length > 3) {
      return {
        empty: false,
        suffix: t('：{names}等 {count} 个环境', {
          count: resolved.length,
          names: resolved.slice(0, 3).join(t('、')),
        }),
      };
    }
    return { empty: false, suffix: t('：{names}', { names: resolved.join(t('、')) }) };
  }

  /** 根据范围输入实时计算徽标状态 */
  const state = computed<EnvScopeBadgeState>(() => buildEnvScopeBadgeState(input()));

  /** 未选择环境类型 / 环境时为 true，用于弱化后缀文案 */
  const empty = computed(() => state.value.empty);
  /** 是否全部环境生效，用于切换为中性「所有环境生效」徽标 */
  const isAll = computed(() => (input().envMode ?? 'all') === 'all');
  /** 徽标后缀文案，例如「：全部环境」「：开发、测试」 */
  const suffix = computed(() => state.value.suffix);

  return { empty, isAll, suffix };
}

/** 把环境 id/name 解析成环境展示名，优先使用 displayName */
function resolveEnvLabel(token: string | { id: string; name: string }, envList: EnvLookup[]): string {
  if (typeof token === 'string') {
    const matched = envList.find(item => item.name === token || item.id === token);
    return matched?.displayName || matched?.name || token;
  }
  const matched = envList.find(item => item.id === token.id) || envList.find(item => item.name === token.name);
  return matched?.displayName || matched?.name || token.name;
}
