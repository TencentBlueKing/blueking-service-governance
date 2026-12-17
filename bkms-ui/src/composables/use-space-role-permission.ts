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

import { computed, watch } from 'vue';

import { useI18n } from 'vue-i18n';
import { DEPLOY_PERMISSION_KEY, OBSERVATION_PERMISSION_KEY, PERMISSION_LIST } from '~/common/permissions';
import { canUseRolePermission, canViewApm } from '~/common/permissions/rules';
import useEnvManager, { buildStandardEnvMap, getFeatureSourceEnv } from '~/composables/use-env-manager';
import { useAppDetail } from '~/stores/app-detail';
import { useSpaceRolesStore } from '~/stores/space-roles';
import { useUserStore } from '~/stores/user';

import type { RoleTarget } from '~/common/permissions/rules';

export type EnvOperateTarget = EnvOperateTargetObj | null | string | undefined;

interface EnvOperateTargetObj {
  displayName?: string;
  kind?: string;
  name?: string;
  type?: string;
}

/** 无权限提示里的动作短名，比权限表的全名更口语（如「部署」而非「部署到环境」） */
const PERMISSION_ACTION: Record<string, string> = {
  [DEPLOY_PERMISSION_KEY]: '部署',
  [OBSERVATION_PERMISSION_KEY]: '查看观测数据',
};

/** 部署/回滚/下架/观测页共用的空间角色权限入口 */
export function useSpaceRolePermission() {
  const { t } = useI18n();
  const appDetailStore = useAppDetail();
  const spaceRolesStore = useSpaceRolesStore();
  const userStore = useUserStore();
  const { getAppEnvList, envList } = useEnvManager();

  watch(
    () => appDetailStore.appID,
    appID => {
      if (appID) void getAppEnvList(appID);
    },
    { immediate: true },
  );

  /** 特性环境换成来源环境的名字和类型再判定 */
  function toTarget(env: EnvOperateTarget): RoleTarget {
    const name = typeof env === 'string' ? env : env?.name || '';
    const declaredType = typeof env === 'string' ? '' : env?.type || '';
    const envObj = envList.value.find(item => item.name === name);
    if (envObj?.kind === 'feature') {
      const sourceEnv = getFeatureSourceEnv(envObj, buildStandardEnvMap(envList.value));
      return { appID: appDetailStore.appID, envName: sourceEnv?.name || '', envType: sourceEnv?.type || '' };
    }
    return { appID: appDetailStore.appID, envName: name, envType: declaredType || envObj?.type || '' };
  }

  function envLabel(env: EnvOperateTarget) {
    if (env && typeof env !== 'string' && env.displayName) return env.displayName;
    const name = typeof env === 'string' ? env : env?.name || '';
    const envObj = envList.value.find(item => item.name === name);
    return envObj?.displayName || name || t('该环境');
  }

  /** 角色数据是否仍在加载；失败提示由全局拦截器给出，页面上只认「就绪」与「未就绪」 */
  const rolesLoading = computed(() => !spaceRolesStore.loaded);

  /** 判定某个环境上的权限；角色数据未就绪时按不可用处理，失败文案交给全局拦截器 */
  function getPermission(permission: string, env: EnvOperateTarget) {
    if (!spaceRolesStore.loaded) return { allowed: false, message: '' };
    const username = userStore.currentUsername;
    const target = toTarget(env);

    const allowed =
      permission === OBSERVATION_PERMISSION_KEY
        ? canViewApm(spaceRolesStore.roles, username, target)
        : canUseRolePermission(spaceRolesStore.roles, username, permission, target);

    if (allowed) return { allowed: true, message: '' };
    const actionKey =
      PERMISSION_ACTION[permission] || PERMISSION_LIST.find(item => item.key === permission)?.operation || permission;
    return {
      allowed: false,
      message: t('你没有{action}权限：{env}。你的角色都没有覆盖这个环境，请联系空间管理员。', {
        action: t(actionKey),
        env: envLabel(env),
      }),
    };
  }

  return { getPermission, rolesLoading };
}
