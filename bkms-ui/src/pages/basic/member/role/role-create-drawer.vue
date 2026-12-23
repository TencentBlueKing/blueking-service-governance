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
        <i18n-t keypath="将克隆 {name} 角色的生效范围和权限，不克隆成员。">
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
  import { WorkspaceService } from '~/api/modules/v1/workspace';
  import { useSpaceStore } from '~/stores/space';
  import { useSpaceRolesStore } from '~/stores/space-roles';
  import { useUserStore } from '~/stores/user';

  import { useRoleDraft } from '../composables/use-role-draft';
  import PermissionPicker from './role-permission-picker.vue';
  import ScopeForm from './role-scope-form.vue';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';
  import type { RoleOutputObj } from '~/@types/v1/workspace';

  const props = defineProps<{
    appList: AppInfoOutputObj[];
    envList: EnvOutput[];
    isShow: boolean;
    source?: null | RoleOutputObj;
  }>();

  const emits = defineEmits<{
    (e: 'update:isShow', value: boolean): void;
    (e: 'created', roleName: string): void;
  }>();

  const { t } = useI18n();
  const spaceStore = useSpaceStore();
  const spaceRolesStore = useSpaceRolesStore();
  const userStore = useUserStore();
  const {
    buildScopeInputs,
    confirmBox,
    draft,
    forceCleanDirtyTag,
    permissionError,
    permissionScope,
    resetCreateDraft,
    resolveSubmitPermissions,
  } = useRoleDraft({ envList: () => props.envList });

  /** 创建提交中状态，防止重复提交 */
  const saving = ref(false);
  /** 角色名称表单引用 */
  const formRef = ref<InstanceType<typeof Form>>();
  /** 生效范围表单引用 */
  const scopeRef = ref<InstanceType<typeof ScopeForm>>();

  /** 当前登录用户名 */
  const currentUsername = computed(() => userStore.currentUsername);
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
    const allowed = resolveSubmitPermissions(props.source);
    if (!nameValid || !scopeValid || allowed.length === 0) return;

    saving.value = true;
    try {
      const { appScope, envScope } = buildScopeInputs();
      await WorkspaceService.createWorkspaceRole({
        appScope,
        envScope,
        members: draft.value.members,
        name: draft.value.name,
        permissions: allowed,
        workspaceID: spaceStore.currentSpace,
      });
      emits('created', draft.value.name);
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
    return spaceRolesStore.roles.some(role => (role.name ?? '').trim() === name);
  }

  /** 按新建或克隆来源重置表单与校验状态 */
  function reset() {
    resetCreateDraft(props.source);
    formRef.value?.clearValidate();
    scopeRef.value?.clearValidate();
  }

  watch(
    () => props.isShow,
    show => {
      if (show) reset();
    },
  );
</script>
