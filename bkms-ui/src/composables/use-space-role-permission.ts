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

import { computed, ref, watch } from 'vue';

import { useI18n } from 'vue-i18n';
import { EnvService } from '~/api/modules/v1/env';
import { DEPLOY_PERMISSION_KEY, ENV_LIST, OBSERVATION_PERMISSION_KEY, PERMISSION_LIST } from '~/common/permissions';
import { canUseRolePermission, canViewApm } from '~/common/permissions/rules';
import useEnvManager, { buildStandardEnvMap, getFeatureSourceEnv } from '~/composables/use-env-manager';
import { useAppDetail } from '~/stores/app-detail';
import { useSpaceRolesStore } from '~/stores/space-roles';
import { useUserStore } from '~/stores/user';

import type { ListAppEnvsRequestWithPerm } from '~/api/modules-temp/v1/env.d';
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
  const deployableEnvNames = ref<Set<string>>(new Set());
  const deployableEnvsLoaded = ref(false);
  let deployableEnvsRequest = 0;

  async function fetchDeployableEnvs(appID: string) {
    const request = ++deployableEnvsRequest;
    deployableEnvsLoaded.value = false;
    try {
      const list = await EnvService.listAppEnvs<ListAppEnvsRequestWithPerm>({
        appID,
        perm: ENV_LIST.PERM_DEPLOY,
      }).catch(() => []);
      if (request !== deployableEnvsRequest || appID !== appDetailStore.appID) return;
      deployableEnvNames.value = new Set(list.map(env => env.name).filter((name): name is string => !!name));
    } finally {
      if (request === deployableEnvsRequest && appID === appDetailStore.appID) {
        deployableEnvsLoaded.value = true;
      }
    }
  }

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

  /** 部署权限：按后端 perm=deploy 返回的可部署环境集合判断 */
  function canDeployEnv(env: EnvOperateTarget) {
    const target = toTarget(env);
    const directName = typeof env === 'string' ? env : env?.name || '';
    return (
      (!!target.envName && deployableEnvNames.value.has(target.envName)) ||
      (!!directName && deployableEnvNames.value.has(directName))
    );
  }

  /** 角色权限：按当前用户角色并集及 envScope 判断（观测等） */
  function canUseRolePermissionByEnv(permission: string, env: EnvOperateTarget) {
    const username = userStore.currentUsername;
    const target = toTarget(env);
    return permission === OBSERVATION_PERMISSION_KEY
      ? canViewApm(spaceRolesStore.roles, username, target)
      : canUseRolePermission(spaceRolesStore.roles, username, permission, target);
  }

  /** 判定某个环境上的权限：部署走可部署环境集合，其余走角色权限 */
  function getPermission(permission: string, env: EnvOperateTarget) {
    const isDeploy = permission === DEPLOY_PERMISSION_KEY;
    const loaded = isDeploy ? deployableEnvsLoaded.value : spaceRolesStore.loaded;
    if (!loaded) return { allowed: false, message: '' };

    const allowed = isDeploy ? canDeployEnv(env) : canUseRolePermissionByEnv(permission, env);
    return { allowed, message: allowed ? '' : deniedMessage(permission, env) };
  }

  function deniedMessage(permission: string, env: EnvOperateTarget) {
    const actionKey =
      PERMISSION_ACTION[permission] || PERMISSION_LIST.find(item => item.key === permission)?.operation || permission;
    return t('暂无 {env} 环境的{action}权限，请联系空间管理员申请。', {
      action: t(actionKey),
      env: envLabel(env),
    });
  }

  watch(
    () => appDetailStore.appID,
    appID => {
      if (!appID) {
        deployableEnvNames.value = new Set();
        deployableEnvsLoaded.value = false;
        return;
      }
      void getAppEnvList(appID);
      void fetchDeployableEnvs(appID);
    },
    { immediate: true },
  );

  return { getPermission, rolesLoading };
}
