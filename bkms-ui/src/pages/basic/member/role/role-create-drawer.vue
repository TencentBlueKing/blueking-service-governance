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
    <div class="px-[24px] pt-[18px]">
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
          :label="$t('权限')"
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
            :app-limited="draft.appMode === 'apps'"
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
  import { computed, reactive, ref, watch } from 'vue';

  import { Alert, Button, Form, Input, Message, Sideslider } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { SpaceRoleService } from '~/api/modules-temp/space-roles';
  import { BASE_PERMISSION_KEYS } from '~/common/permissions';
  import useLeaveConfirm from '~/composables/use-leave-confirm';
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

  const saving = ref(false);
  const formRef = ref<InstanceType<typeof Form>>();
  const scopeRef = ref<InstanceType<typeof ScopeForm>>();
  const permissionChecked = ref(false);
  const draft = reactive({
    appIDs: [] as string[],
    appMode: 'all' as 'all' | 'apps',
    envMode: 'all' as 'all' | 'envs' | 'types',
    envNames: [] as string[],
    envTypes: [] as string[],
    members: [] as string[],
    name: '',
    permissions: [] as string[],
  });
  const { confirmBox, forceCleanDirtyTag, withPausedWatch } = useLeaveConfirm(draft);

  const currentUsername = computed(() => userStore.currentUsername);
  const permissionError = computed(() =>
    permissionChecked.value && draft.permissions.length === 0 ? t('权限不能为空，请选择') : '',
  );
  const nameRules = [
    { required: true, message: t('角色名称不能为空'), trigger: 'blur' },
    { validator: (value: string) => !nameTaken(value), message: t('角色名称已存在'), trigger: 'blur' },
  ];

  function handleBeforeClose() {
    return confirmBox();
  }

  async function handleCancel() {
    if (await handleBeforeClose()) emits('update:isShow', false);
  }

  async function handleSubmit() {
    const nameValid = await formRef.value?.validate('name').catch(() => false);
    const scopeValid = scopeRef.value?.validate() ?? true;
    permissionChecked.value = true;
    if (!nameValid || !scopeValid || draft.permissions.length === 0) return;

    saving.value = true;
    try {
      const envIDs = props.envList.filter(env => draft.envNames.includes(env.name || '')).map(env => env.id!);
      await SpaceRoleService.createSpaceRole({
        appScope: toAppScopeInput(draft.appMode, draft.appIDs),
        envScope: toEnvScopeInput(draft.envMode, envIDs, draft.envTypes),
        members: draft.members,
        name: draft.name,
        permissions: draft.permissions,
        workspaceID: spaceStore.currentSpace,
      });
      await spaceRolesStore.fetchRolesList(spaceStore.currentSpace, true);
      const created = spaceRolesStore.roles.find(role => role.name === draft.name);
      emits('created', created?.roleCode || '');
      forceCleanDirtyTag();
      emits('update:isShow', false);
      Message({ theme: 'success', message: t('新增成功') });
    } finally {
      saving.value = false;
    }
  }

  function nameTaken(value: string) {
    const name = String(value || '').trim();
    return spaceRolesStore.roles.some(role => role.name.trim() === name);
  }
  function reset() {
    const source = props.source;
    withPausedWatch(() => {
      Object.assign(draft, {
        name: source ? `${source.name}${t(' 副本')}` : '',
        appMode: source?.appScope.mode || 'all',
        appIDs: source?.appScope.apps.map(app => app.id) || [],
        envMode: source?.envScope.mode || 'all',
        envTypes: [...(source?.envScope.envTypes || [])],
        envNames: (source?.envScope.envs || []).map(
          env => props.envList.find(item => item.id === env.id)?.name || env.name,
        ),
        permissions: [...new Set([...BASE_PERMISSION_KEYS, ...(source?.permissions || [])])],
        members: [],
      });
    });
    permissionChecked.value = false;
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
