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
        v-if="role?.members?.length"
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
            :clean-on-scope-change="false"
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
  import { ref, watch } from 'vue';

  import { Alert, Button, Form, Sideslider } from 'bkui-vue';

  import { useRoleDraft } from '../composables/use-role-draft';
  import {
    type EditableRole,
    type UpdateRoleConfigParams,
    useSpaceRoleUpdate,
  } from '../composables/use-space-role-update';
  import PermissionPicker from './role-permission-picker.vue';
  import ScopeForm from './role-scope-form.vue';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type { RoleOutputObj } from '~/@types/v1/workspace';

  const props = defineProps<{
    appList: AppInfoOutputObj[];
    envList: EnvOutput[];
    isShow: boolean;
    role: null | RoleOutputObj;
  }>();

  const emits = defineEmits<{
    (e: 'update:isShow', value: boolean): void;
    (e: 'saved'): void;
  }>();

  const { updateRoleConfig } = useSpaceRoleUpdate();
  const {
    buildScopeInputs,
    confirmBox,
    draft,
    forceCleanDirtyTag,
    permissionError,
    permissionScope,
    resetEditDraft,
    resolveSubmitPermissions,
  } = useRoleDraft({ envList: () => props.envList });

  /** 保存中状态，防止重复提交 */
  const saving = ref(false);
  /** 生效范围表单引用 */
  const scopeRef = ref<InstanceType<typeof ScopeForm>>();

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
    const allowed = resolveSubmitPermissions(role);
    if (!scopeValid || allowed.length === 0) return;

    saving.value = true;
    try {
      const { appScope, envScope } = buildScopeInputs();
      const params: UpdateRoleConfigParams = {
        role: role as EditableRole,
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
      resetEditDraft(role);
      scopeRef.value?.clearValidate();
    },
  );
</script>
