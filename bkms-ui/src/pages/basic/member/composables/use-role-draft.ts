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

import { computed, ref } from 'vue';

import { useI18n } from 'vue-i18n';
import { BASE_PERMISSION_KEYS } from '~/common/permissions';
import useLeaveConfirm from '~/composables/use-leave-confirm';
import { filterAllowedPermissions, normalizeSubmittedPermissions } from '~/pages/basic/member/core/scope-rules';

import { toAppScopeInput, toEnvScopeInput } from './use-space-role-update';

import type { EnvOutput } from '~/@types/v1/env';
import type { RoleOutputObj } from '~/@types/v1/workspace';

interface RoleDraft {
  appIDs: string[];
  appMode: 'all' | 'apps';
  envIDs: string[];
  envMode: 'all' | 'envs' | 'types';
  envTypes: string[];
  members: string[];
  name: string;
  permissions: string[];
  unresolvedEnvNames: string[];
}

/** 角色新建/克隆与编辑抽屉共用的表单草稿、范围解析与提交权限计算 */
export function useRoleDraft(options: { envList: () => EnvOutput[] }) {
  const { t } = useI18n();
  const draft = ref<RoleDraft>({
    appIDs: [],
    appMode: 'all',
    envIDs: [],
    envMode: 'all',
    envTypes: [],
    members: [],
    name: '',
    permissions: [],
    unresolvedEnvNames: [],
  });
  const permissionChecked = ref(false);
  const { confirmBox, forceCleanDirtyTag, withPausedWatch } = useLeaveConfirm(draft);

  const permissionScope = computed(() => ({
    appIds: draft.value.appIDs,
    appMode: draft.value.appMode,
    envList: options.envList(),
    envMode: draft.value.envMode,
    envIDs: draft.value.envIDs,
    envTypes: draft.value.envTypes,
  }));
  const permissionError = computed(() =>
    permissionChecked.value && draft.value.permissions.length === 0 ? t('权限不能为空，请选择') : '',
  );

  /** 解析历史角色的环境引用：优先 id，缺 id 时按 name 查 envList；都失败则记录待提示 */
  function resolveRoleEnvRefs(envRefs: Array<{ id?: string; name?: string }>) {
    const envIDs: string[] = [];
    const unresolvedEnvNames: string[] = [];
    for (const env of envRefs) {
      const id = env.id || options.envList().find(item => item.name === env.name)?.id;
      if (id) {
        envIDs.push(id);
      } else {
        unresolvedEnvNames.push(env.name || t('未知环境'));
      }
    }
    return { envIDs, unresolvedEnvNames };
  }

  /** 按新建或克隆来源重置表单草稿与校验状态 */
  function resetCreateDraft(source?: null | RoleOutputObj) {
    const resolvedEnv = resolveRoleEnvRefs(source?.envScope?.envs ?? []);
    withPausedWatch(() => {
      Object.assign(draft.value, {
        name: source ? `${source.name ?? ''}${t(' 副本')}` : '',
        appMode: source?.appScope?.mode || 'all',
        appIDs: (source?.appScope?.apps ?? []).map(app => app.id!),
        envMode: source?.envScope?.mode || 'all',
        envTypes: [...(source?.envScope?.envTypes || [])],
        envIDs: resolvedEnv.envIDs,
        unresolvedEnvNames: resolvedEnv.unresolvedEnvNames,
        permissions: source ? normalizeSubmittedPermissions(source.permissions ?? []) : [...BASE_PERMISSION_KEYS],
        members: [],
      });
    });
    permissionChecked.value = false;
  }

  /** 按编辑目标重置表单草稿与校验状态 */
  function resetEditDraft(role: RoleOutputObj) {
    const resolvedEnv = resolveRoleEnvRefs(role.envScope?.envs ?? []);
    withPausedWatch(() => {
      Object.assign(draft.value, {
        appMode: role.appScope?.mode || 'all',
        appIDs: (role.appScope?.apps ?? []).map(app => app.id!),
        envMode: role.envScope?.mode || 'all',
        envTypes: [...(role.envScope?.envTypes ?? [])],
        envIDs: resolvedEnv.envIDs,
        unresolvedEnvNames: resolvedEnv.unresolvedEnvNames,
        permissions: normalizeSubmittedPermissions(role.permissions ?? []),
      });
    });
    permissionChecked.value = false;
  }

  /** 按提交参考角色判断范围是否变化，并返回最终允许提交的权限 */
  function resolveSubmitPermissions(reference?: null | RoleOutputObj) {
    const scopeChanged =
      draft.value.appMode !== (reference?.appScope?.mode ?? 'all') ||
      draft.value.envMode !== (reference?.envScope?.mode ?? 'all');
    const allowed = scopeChanged
      ? filterAllowedPermissions(draft.value.permissions, draft.value.appMode, draft.value.envMode)
      : normalizeSubmittedPermissions(draft.value.permissions);
    permissionChecked.value = true;
    return allowed;
  }

  /** 生成提交接口所需的应用/环境范围入参 */
  function buildScopeInputs() {
    return {
      appScope: toAppScopeInput(draft.value.appMode, draft.value.appIDs),
      envScope: toEnvScopeInput(draft.value.envMode, [...draft.value.envIDs], draft.value.envTypes),
    };
  }

  return {
    buildScopeInputs,
    confirmBox,
    draft,
    forceCleanDirtyTag,
    permissionError,
    permissionScope,
    resetCreateDraft,
    resetEditDraft,
    resolveSubmitPermissions,
  };
}
