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
import { PERMISSION_KEY, PERMISSION_LIST } from '~/common/permissions';
import { canUseRolePermission, canViewApm } from '~/common/permissions/rules';
import { buildStandardEnvMap, getFeatureSourceEnv } from '~/composables/use-env-manager';
import { useAppDetail } from '~/stores/app-detail';
import { useAppEnvPermissionStore } from '~/stores/app-env-permission';
import { useSpaceStore } from '~/stores/space';
import { useSpaceRolesStore } from '~/stores/space-roles';
import { useUserStore } from '~/stores/user';

import type { PermissionRole, RoleTarget } from '~/common/permissions/rules';

export type EnvOperateTarget = EnvOperateTargetObj | null | string | undefined;

export interface PermissionResult {
  allowed: boolean;
  loading: boolean;
  message: string;
}

interface EnvOperateTargetObj {
  displayName?: string;
  kind?: string;
  name?: string;
  type?: string;
}

/** 无权限提示里的动作短名，比权限表的全名更口语（如「部署」而非「部署到环境」） */
const PERMISSION_ACTION: Record<string, string> = {
  [PERMISSION_KEY.ENV_DEPLOY]: '部署',
  [PERMISSION_KEY.APP_OBSERVATION_VIEW]: '查看观测数据',
};

/** 部署/回滚/下架/观测页共用的空间角色权限入口 */
export function useSpaceRolePermission() {
  const { t } = useI18n();
  const appDetailStore = useAppDetail();
  const appEnvStore = useAppEnvPermissionStore();
  const spaceRolesStore = useSpaceRolesStore();
  const spaceStore = useSpaceStore();
  const userStore = useUserStore();
  const standardEnvMap = computed(() => buildStandardEnvMap(appEnvStore.envList));

  /** 角色数据是否仍在加载；失败由 rolesError 表达，不再一直停留在加载中 */
  const rolesLoading = computed(() => !spaceRolesStore.hasLoaded && !spaceRolesStore.error);
  /** 角色列表加载失败状态 */
  const rolesError = computed(() => spaceRolesStore.error);
  /** 可部署环境权限加载中（每次加载都会重新拉取，期间不沿用旧权限结果） */
  const deployLoading = computed(() => appEnvStore.deployableEnvsLoading);

  /** 特性环境换成来源环境的名字和类型再判定 */
  function toTarget(env: EnvOperateTarget): RoleTarget {
    const name = typeof env === 'string' ? env : env?.name || '';
    const declaredType = typeof env === 'string' ? '' : env?.type || '';
    const envObj = appEnvStore.envList.find(item => item.name === name);
    if (envObj?.kind === 'feature') {
      const sourceEnv = getFeatureSourceEnv(envObj, standardEnvMap.value);
      return { appID: appDetailStore.appID, envName: sourceEnv?.name || '', envType: sourceEnv?.type || '' };
    }
    return { appID: appDetailStore.appID, envName: name, envType: declaredType || envObj?.type || '' };
  }

  function envLabel(env: EnvOperateTarget) {
    if (env && typeof env !== 'string' && env.displayName) return env.displayName;
    const name = typeof env === 'string' ? env : env?.name || '';
    const envObj = appEnvStore.envList.find(item => item.name === name);
    return envObj?.displayName || name || t('该环境');
  }

  /**
   * 部署权限：按后端 perm=deploy 返回的可部署环境集合判断。
   * 后端特性环境鉴权走来源标准环境，且 perm=deploy 会按来源环境权限返回特性环境，
   * 因此命中来源环境或特性环境自身都视为可部署，与后端判定保持一致。
   */
  function canDeployEnv(env: EnvOperateTarget) {
    const target = toTarget(env);
    const directName = typeof env === 'string' ? env : env?.name || '';
    const deployableEnvNames = appEnvStore.deployableEnvNames;
    const canDeploySourceEnv = Boolean(target.envName && deployableEnvNames.has(target.envName));
    const canDeployDirectEnv = Boolean(directName && deployableEnvNames.has(directName));
    return canDeploySourceEnv || canDeployDirectEnv;
  }

  /** 角色权限：按当前用户角色并集及 envScope 判断（观测等） */
  function canUseRolePermissionByEnv(permission: string, env: EnvOperateTarget) {
    const username = userStore.currentUsername;
    const target = toTarget(env);
    const roles = spaceRolesStore.roles as PermissionRole[];
    return permission === PERMISSION_KEY.APP_OBSERVATION_VIEW
      ? canViewApm(roles, username, target)
      : canUseRolePermission(roles, username, permission, target);
  }

  /** 部署权限：可部署环境集合可能正在刷新，刷新期间保留旧结果仅用于稳定展示，由 loading 标记阻止操作 */
  function getDeployPermission(env: EnvOperateTarget): PermissionResult {
    const loading = appEnvStore.deployableEnvsLoading;
    const hasResult = appEnvStore.hasDeployResult;
    if (loading) {
      const allowed = hasResult ? canDeployEnv(env) : false;
      return {
        allowed,
        loading: true,
        message: allowed || !hasResult ? '' : deniedMessage(PERMISSION_KEY.ENV_DEPLOY, env),
      };
    }
    if (!appEnvStore.deployableEnvsLoaded) return { allowed: false, loading: true, message: '' };
    if (appEnvStore.deployableEnvsError) {
      return { allowed: false, loading: false, message: t('权限加载失败，请重试') };
    }
    const allowed = canDeployEnv(env);
    return {
      allowed,
      loading: false,
      message: allowed ? '' : deniedMessage(PERMISSION_KEY.ENV_DEPLOY, env),
    };
  }

  /** 判定某个环境上的权限：部署走可部署环境集合，其余走角色权限 */
  function getPermission(permission: string, env: EnvOperateTarget): PermissionResult {
    if (permission === PERMISSION_KEY.ENV_DEPLOY) return getDeployPermission(env);
    if (!spaceRolesStore.hasLoaded) {
      return {
        allowed: false,
        loading: !spaceRolesStore.error,
        message: spaceRolesStore.error ? t('权限加载失败，请重试') : '',
      };
    }
    const allowed = canUseRolePermissionByEnv(permission, env);
    return { allowed, loading: false, message: allowed ? '' : deniedMessage(permission, env) };
  }

  function deniedMessage(permission: string, env: EnvOperateTarget) {
    const actionKey =
      PERMISSION_ACTION[permission] || PERMISSION_LIST.find(item => item.key === permission)?.operation || permission;
    return t('暂无 {env} 环境的{action}权限，请联系空间管理员申请。', {
      action: t(actionKey),
      env: envLabel(env),
    });
  }

  /** 角色列表加载失败后重试 */
  function retryRoles() {
    const workspaceID = spaceStore.currentSpace || spaceRolesStore.workspaceID;
    if (workspaceID) void spaceRolesStore.fetchRolesList(workspaceID);
  }

  watch(
    () => appDetailStore.appID,
    appID => {
      void appEnvStore.loadAppEnvPermission(appID);
    },
    { immediate: true },
  );

  return { deployLoading, getPermission, retryRoles, rolesError, rolesLoading };
}
