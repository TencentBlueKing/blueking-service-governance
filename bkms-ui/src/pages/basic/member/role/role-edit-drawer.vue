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
        :title="$t('编辑角色')"
        title-size="16"
      >
        <span class="font-normal">{{ $t('角色') }}：{{ role?.name || '--' }}</span>
      </DividerHeader>
    </template>
    <div class="px-[24px] pt-[18px] pb-[32px]">
      <Alert
        v-if="role?.members.length"
        class="bkms-alert-icon-top mb-[16px]"
        theme="warning"
      >
        {{ $t('修改后会同时影响这个角色下的 {0} 位成员。', [role.members.length]) }}
      </Alert>
      <Form form-type="vertical">
        <ScopeForm
          ref="scopeRef"
          v-model="draft"
          :app-list="appList"
          :env-list="envList"
        />

        <Form.FormItem
          class="label-error-item mb-0"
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
            :scope="permissionScope"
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

  import { Alert, Button, Form, Sideslider } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import useLeaveConfirm from '~/composables/use-leave-confirm';
  import { filterAllowedPermissions } from '~/pages/basic/member/core/scope-rules';

  import {
    type UpdateRoleConfigParams,
    toAppScopeInput,
    toEnvScopeInput,
    useSpaceRoleUpdate,
  } from '../composables/use-space-role-update';
  import PermissionPicker from './role-permission-picker.vue';
  import ScopeForm from './role-scope-form.vue';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type { SpaceRoleOutputObj } from '~/api/modules-temp/v1/space-roles.d';

  const props = defineProps<{
    appList: AppInfoOutputObj[];
    envList: EnvOutput[];
    isShow: boolean;
    role: null | SpaceRoleOutputObj;
  }>();

  const emits = defineEmits<{
    (e: 'update:isShow', value: boolean): void;
    (e: 'saved'): void;
  }>();

  const { t } = useI18n();
  const { updateRoleConfig } = useSpaceRoleUpdate();

  /** 保存中状态，防止重复提交 */
  const saving = ref(false);
  /** 生效范围表单引用 */
  const scopeRef = ref<InstanceType<typeof ScopeForm>>();
  /** 是否已触发过权限校验，用于展示权限错误提示 */
  const permissionChecked = ref(false);
  /** 编辑角色表单草稿 */
  const draft = ref({
    appIDs: [] as string[],
    appMode: 'all' as 'all' | 'apps',
    envMode: 'all' as 'all' | 'envs' | 'types',
    envNames: [] as string[],
    envTypes: [] as string[],
    permissions: [] as string[],
  });
  const { confirmBox, forceCleanDirtyTag, withPausedWatch } = useLeaveConfirm(draft);

  /** 传给权限选择器的范围上下文 */
  const permissionScope = computed(() => ({
    appIds: draft.value.appIDs,
    appMode: draft.value.appMode,
    envList: props.envList,
    envMode: draft.value.envMode,
    envNames: draft.value.envNames,
    envTypes: draft.value.envTypes,
  }));
  /** 权限为空且已提交校验时的错误提示文案 */
  const permissionError = computed(() =>
    permissionChecked.value && draft.value.permissions.length === 0 ? t('权限不能为空，请选择') : '',
  );

  /** 关闭前触发离开确认，返回是否允许关闭 */
  function handleBeforeClose() {
    return confirmBox();
  }

  async function handleCancel() {
    if (await handleBeforeClose()) emits('update:isShow', false);
  }

  async function handleSubmit() {
    const role = props.role;
    if (!role || role.builtin) return;
    const scopeValid = scopeRef.value?.validate() ?? true;
    const allowed = filterAllowedPermissions(draft.value.permissions, draft.value.appMode, draft.value.envMode);
    permissionChecked.value = true;
    if (!scopeValid || allowed.length === 0) return;

    saving.value = true;
    try {
      const appScope = toAppScopeInput(draft.value.appMode, draft.value.appIDs);
      const envIDs = props.envList.filter(env => draft.value.envNames.includes(env.name || '')).map(env => env.id!);
      const envScope = toEnvScopeInput(draft.value.envMode, envIDs, draft.value.envTypes);
      const params: UpdateRoleConfigParams = {
        role,
        appScope,
        envScope,
        permissions: allowed,
      };
      await updateRoleConfig(params);
      forceCleanDirtyTag();
      emits('saved');
      emits('update:isShow', false);
    } finally {
      saving.value = false;
    }
  }

  watch(
    () => props.isShow,
    show => {
      const role = props.role;
      if (!show || !role) return;
      withPausedWatch(() => {
        Object.assign(draft.value, {
          appMode: role.appScope.mode,
          appIDs: role.appScope.apps.map(app => app.id),
          envMode: role.envScope.mode,
          envTypes: [...role.envScope.envTypes],
          envNames: role.envScope.envs.map(env => props.envList.find(item => item.id === env.id)?.name || env.name),
          permissions: filterAllowedPermissions(role.permissions, role.appScope.mode, role.envScope.mode),
        });
      });
      permissionChecked.value = false;
      scopeRef.value?.clearValidate();
    },
  );
</script>
