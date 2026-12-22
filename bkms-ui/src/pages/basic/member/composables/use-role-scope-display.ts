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

import { useI18n } from 'vue-i18n';
import { envTypeMap } from '~/composables/use-env-manager';

import type { AppInfoOutputObj } from '~/@types/v1/app';
import type { EnvOutput } from '~/@types/v1/env';
import type {
  RoleAppScopeOutputObj,
  RoleEnvScopeOutputObj,
  RoleOutputObj,
  RoleResourceOutputObj,
} from '~/@types/v1/workspace';
import type { MergedAppScope, MergedEnvScope } from '~/pages/basic/member/core/member-effective';

/** 应用/环境/环境类型的展示名解析函数集合 */
type ScopeLabels = {
  appName: (appID: string) => string;
  envName: (env: RoleResourceOutputObj) => string;
  envType: (type: string) => string;
};

/** 角色/成员范围摘要的文案解析：各处 label 来源相同，统一在这一层注入 */
export function useRoleScopeDisplay(appList: () => AppInfoOutputObj[], envList: () => EnvOutput[]) {
  const { t } = useI18n();

  const labels: ScopeLabels = {
    appName: appID => appList().find(app => app.id === appID)?.displayName || appID,
    /* 角色返回的 envs[].name 不保证是环境真实 name，优先按 id 反查 */
    envName: env => {
      const matched = envList().find(item => item.id === env.id) || envList().find(item => item.name === env.name);
      return matched?.displayName || matched?.name || env.name || env.id || '';
    },
    envType: type => envTypeMap[type]?.name || type,
  };

  const joined = (names: string[]) => names.join(t('、'));

  /** 将应用列表格式化为「应用 A、应用 B」形式的展示文本 */
  function appsText(apps: RoleResourceOutputObj[], emptyText: string) {
    const names = apps.map(app => labels.appName(app.id || ''));
    return names.length ? joined(names) : emptyText;
  }

  /** 将环境类型与指定环境格式化为范围摘要文本 */
  function envsText(envTypes: string[], envs: RoleResourceOutputObj[], emptyText: string) {
    const parts = [
      envTypes.length ? t('按环境类型：{names}', { names: joined(envTypes.map(labels.envType)) }) : '',
      envs.length ? t('指定环境：{names}', { names: joined(envs.map(env => labels.envName(env))) }) : '',
    ].filter(Boolean);
    return parts.length ? parts.join(t('；')) : emptyText;
  }

  /** 单个角色：按自己的生效模式摘要，空值给出模式对应的提示 */
  function roleScopeText(role: RoleOutputObj) {
    const appScope = role.appScope;
    const envScope = role.envScope;
    const apps = appScope?.mode === 'all' ? t('全部应用') : appsText(appScope?.apps ?? [], t('未选择应用'));
    const envs =
      envScope?.mode === 'all'
        ? t('全部环境')
        : envScope?.mode === 'types'
          ? envsText(envScope.envTypes ?? [], [], t('未选择环境类型'))
          : envsText([], envScope?.envs ?? [], t('未选择环境'));
    return { apps, envs };
  }

  /** 成员视角先按所属角色取并集，再统一摘要；空值用 -- 表示没有配置 */
  function memberScopeText(roles: RoleOutputObj[]) {
    const allApps = roles.some(role => role.appScope?.mode === 'all');
    const allEnvs = roles.some(role => role.envScope?.mode === 'all');
    const apps = uniqueBy(
      roles.filter(role => role.appScope?.mode === 'apps').flatMap(role => role.appScope?.apps ?? []),
      app => app.id ?? '',
    );
    const envTypes = [
      ...new Set(roles.filter(role => role.envScope?.mode === 'types').flatMap(role => role.envScope?.envTypes ?? [])),
    ];
    const envs = uniqueBy(
      roles.filter(role => role.envScope?.mode === 'envs').flatMap(role => role.envScope?.envs ?? []),
      env => `${env.id}:${env.name}`,
    );

    return {
      apps: allApps ? t('全部应用') : appsText(apps, '--'),
      envs: allEnvs ? t('全部环境') : envsText(envTypes, envs, '--'),
    };
  }

  /** 直接对一份 appScope/envScope 做摘要（成员视角接口返回的合并结构可直接用） */
  function scopeText(appScope: RoleAppScopeOutputObj, envScope: RoleEnvScopeOutputObj, emptyText = '--') {
    const apps = appScope.mode === 'all' ? t('全部应用') : appsText(appScope.apps ?? [], emptyText);
    /** 成员并集可能同时带环境类型和指定环境，两段都要展示 */
    const envs =
      envScope.mode === 'all' ? t('全部环境') : envsText(envScope.envTypes ?? [], envScope.envs ?? [], emptyText);
    return { apps, envs };
  }

  /** 聚合视角：合并范围内的应用展示名列表 */
  function mergedAppScopeNames(appScope: MergedAppScope) {
    return appScope.apps.map(app => labels.appName(app.id || ''));
  }

  /** 聚合视角：按环境类型生效的类型名列表 */
  function mergedEnvTypeNames(envScope: MergedEnvScope) {
    return envScope.envTypes.map(labels.envType);
  }

  /** 聚合视角：指定环境展示名列表（优先按环境 id 反查真实名称） */
  function mergedEnvNames(envScope: MergedEnvScope) {
    return envScope.envs.map(env => labels.envName(env));
  }

  return {
    memberScopeText,
    mergedAppScopeNames,
    mergedEnvNames,
    mergedEnvTypeNames,
    roleScopeText,
    scopeText,
  };
}

/** 按 key 提取函数去重并保持首次出现顺序 */
function uniqueBy<T>(list: T[], getKey: (item: T) => string) {
  return [...new Map(list.map(item => [getKey(item), item])).values()];
}
