<!--
 - TencentBlueKing is pleased to support the open source community by making
 - 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 - Copyright (C) Tencent. All rights reserved.
 - Licensed under the MIT License (the "License"); you may not use this file except
 - in compliance with the License. You may obtain a copy of the License at
 -
 -  http://opensource.org/licenses/MIT
 -
 - Unless required by applicable law or agreed to in writing, software distributed under
 - the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 - either express or implied. See the License for the specific language governing permissions and
 - limitations under the License.
 -
 - We undertake not to change the open source license (MIT license) applicable
 - to the current version of the project delivered to anyone in the future.
-->

<template>
  <Sideslider
    :before-close="handleBeforeClose"
    :is-show="isShow"
    quick-close
    :width="800"
    @update:is-show="emits('update:isShow', $event)"
  >
    <template #header>
      <DividerHeader
        :show-divider="Boolean(source)"
        :title="source ? $t('克隆角色') : $t('新建角色')"
        title-size="16"
      >
        <span
          v-if="source"
          class="font-normal"
          >{{ $t('克隆自') }}：{{ source.name }}</span
        >
      </DividerHeader>
    </template>
    <div class="px-[24px] pt-[18px] pb-[32px]">
      <Alert
        v-if="source"
        class="mb-[16px]"
        theme="info"
      >
        <i18n-t keypath="克隆自 {name}，带上了生效范围和权限，但不会带成员。">
          <template #name>{{ source.name }}</template>
        </i18n-t>
      </Alert>
      <Form
        ref="formRef"
        form-type="vertical"
        :model="draft"
      >
        <Form.FormItem
          :label="$t('角色名称')"
          property="name"
          required
          :rules="nameRules"
        >
          <Input
            v-model.trim="draft.name"
            :placeholder="$t('例如：生产环境发布')"
          />
        </Form.FormItem>

        <ScopeForm
          ref="scopeRef"
          v-model="draft"
          :app-list="appList"
          :env-list="envList"
        />

        <Form.FormItem
          class="label-error-item"
          :label="$t('权限配置')"
          required
        >
          <template #labelAppend>
            <span
              v-if="permissionError"
              class="label-error"
              >{{ permissionError }}</span
            >
          </template>
          <PermissionPicker
            v-model="draft.permissions"
            :clean-on-scope-change="false"
            :scope="permissionScope"
          />
        </Form.FormItem>

        <Form.FormItem
          class="mb-0"
          :label="$t('成员')"
        >
          <UserSelector
            v-model="draft.members"
            :current-user-id="currentUsername"
            multiple
          />
        </Form.FormItem>
      </Form>
    </div>
    <template #footer>
      <div class="flex items-center">
        <Button
          class="mr-[8px] min-w-[60px] w-[60px]"
          :loading="saving"
          theme="primary"
          @click="handleSubmit"
        >
          {{ $t('确定') }}
        </Button>
        <Button
          class="min-w-[60px] w-[60px]"
          @click="handleCancel"
        >
          {{ $t('取消') }}
        </Button>
      </div>
    </template>
  </Sideslider>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Alert, Button, Form, Input, Message, Sideslider } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { SpaceRoleService } from '~/api/modules-temp/space-roles';
  import { BASE_PERMISSION_KEYS } from '~/common/permissions';
  import useLeaveConfirm from '~/composables/use-leave-confirm';
  import { filterAllowedPermissions, normalizeSubmittedPermissions } from '~/pages/basic/member/core/scope-rules';
  import { useSpaceStore } from '~/stores/space';
  import { useSpaceRolesStore } from '~/stores/space-roles';
  import { useUserStore } from '~/stores/user';

  import { toAppScopeInput, toEnvScopeInput } from '../composables/use-space-role-update';
  import PermissionPicker from './role-permission-picker.vue';
  import ScopeForm from './role-scope-form.vue';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type { SpaceRoleOutputObj } from '~/api/modules-temp/v1/space-roles.d';

  const props = defineProps<{
    appList: AppInfoOutputObj[];
    envList: EnvOutput[];
    isShow: boolean;
    source?: null | SpaceRoleOutputObj;
  }>();

  const emits = defineEmits<{
    (e: 'update:isShow', value: boolean): void;
    (e: 'created', roleID: string): void;
  }>();

  const { t } = useI18n();
  const spaceStore = useSpaceStore();
  const spaceRolesStore = useSpaceRolesStore();
  const userStore = useUserStore();

  /** 创建提交中状态，防止重复提交 */
  const saving = ref(false);
  /** 角色名称表单引用 */
  const formRef = ref<InstanceType<typeof Form>>();
  /** 生效范围表单引用 */
  const scopeRef = ref<InstanceType<typeof ScopeForm>>();
  /** 是否已触发过权限校验，用于展示权限错误提示 */
  const permissionChecked = ref(false);
  /** 新建/克隆角色表单草稿 */
  const draft = ref({
    appIDs: [] as string[],
    appMode: 'all' as 'all' | 'apps',
    envMode: 'all' as 'all' | 'envs' | 'types',
    envIDs: [] as string[],
    envTypes: [] as string[],
    unresolvedEnvNames: [] as string[],
    members: [] as string[],
    name: '',
    permissions: [] as string[],
  });
  const { confirmBox, forceCleanDirtyTag, withPausedWatch } = useLeaveConfirm(draft);

  /** 当前登录用户名 */
  const currentUsername = computed(() => userStore.currentUsername);
  /** 传给权限选择器的范围上下文 */
  const permissionScope = computed(() => ({
    appIds: draft.value.appIDs,
    appMode: draft.value.appMode,
    envList: props.envList,
    envMode: draft.value.envMode,
    envIDs: draft.value.envIDs,
    envTypes: draft.value.envTypes,
  }));
  /** 权限为空且已提交校验时的错误提示文案 */
  const permissionError = computed(() =>
    permissionChecked.value && draft.value.permissions.length === 0 ? t('权限不能为空，请选择') : '',
  );
  const nameRules = [
    { required: true, message: t('角色名称不能为空'), trigger: 'blur' },
    { validator: (value: string) => !nameTaken(value), message: t('角色名称已存在'), trigger: 'blur' },
  ];

  /** 关闭前触发离开确认，返回是否允许关闭 */
  function handleBeforeClose() {
    return confirmBox();
  }

  async function handleCancel() {
    if (await handleBeforeClose()) emits('update:isShow', false);
  }

  async function handleSubmit() {
    const nameValid = await formRef.value?.validate('name').catch(() => false);
    const scopeValid = scopeRef.value?.validate() ?? true;
    const source = props.source;
    const scopeChanged =
      draft.value.appMode !== (source?.appScope.mode ?? 'all') ||
      draft.value.envMode !== (source?.envScope.mode ?? 'all');
    const allowed = scopeChanged
      ? filterAllowedPermissions(draft.value.permissions, draft.value.appMode, draft.value.envMode)
      : normalizeSubmittedPermissions(draft.value.permissions);
    permissionChecked.value = true;
    if (!nameValid || !scopeValid || allowed.length === 0) return;

    saving.value = true;
    try {
      const appScope = toAppScopeInput(draft.value.appMode, draft.value.appIDs);
      const envScope = toEnvScopeInput(draft.value.envMode, [...draft.value.envIDs], draft.value.envTypes);
      await SpaceRoleService.createSpaceRole({
        appScope,
        envScope,
        members: draft.value.members,
        name: draft.value.name,
        permissions: allowed,
        workspaceID: spaceStore.currentSpace,
      });
      await spaceRolesStore.fetchRolesList(spaceStore.currentSpace, true);
      const created = spaceRolesStore.roles.find(role => role.name === draft.value.name);
      emits('created', created?.roleCode || '');
      forceCleanDirtyTag();
      emits('update:isShow', false);
      Message({ theme: 'success', message: t('新增成功') });
    } finally {
      saving.value = false;
    }
  }

  /** 判断角色名称是否已被当前空间已有角色占用 */
  function nameTaken(value: string) {
    const name = String(value || '').trim();
    return spaceRolesStore.roles.some(role => role.name.trim() === name);
  }

  /** 按新建或克隆来源重置表单与校验状态 */
  function reset() {
    const source = props.source;
    const nextAppMode = source?.appScope.mode || 'all';
    const nextEnvMode = source?.envScope.mode || 'all';
    withPausedWatch(() => {
      const resolvedEnv = resolveRoleEnvRefs(source?.envScope.envs || []);
      Object.assign(draft.value, {
        name: source ? `${source.name}${t(' 副本')}` : '',
        appMode: nextAppMode,
        appIDs: source?.appScope.apps.map(app => app.id) || [],
        envMode: nextEnvMode,
        envTypes: [...(source?.envScope.envTypes || [])],
        envIDs: resolvedEnv.envIDs,
        unresolvedEnvNames: resolvedEnv.unresolvedEnvNames,
        permissions: source ? normalizeSubmittedPermissions(source.permissions) : [...BASE_PERMISSION_KEYS],
        members: [],
      });
    });
    permissionChecked.value = false;
    formRef.value?.clearValidate();
    scopeRef.value?.clearValidate();
  }

  /** 解析历史角色的环境引用：优先 id，缺 id 时按 name 查 envList；都失败则记录待提示 */
  function resolveRoleEnvRefs(envRefs: Array<{ id?: string; name?: string }>) {
    const envIDs: string[] = [];
    const unresolvedEnvNames: string[] = [];
    for (const env of envRefs) {
      const id = env.id || props.envList.find(item => item.name === env.name)?.id;
      if (id) {
        envIDs.push(id);
      } else {
        unresolvedEnvNames.push(env.name || t('未知环境'));
      }
    }
    return { envIDs, unresolvedEnvNames };
  }

  watch(
    () => props.isShow,
    show => {
      if (show) reset();
    },
  );
</script>
