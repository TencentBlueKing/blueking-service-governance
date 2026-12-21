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
    v-model:is-show="isShow"
    :before-close="handleBeforeClose"
    :title="$t('新增成员')"
    :width="960"
  >
    <div class="px-[24px] pt-[18px]">
      <Form
        ref="formRef"
        form-type="vertical"
        :model="formModel"
      >
        <Form.FormItem
          :label="$t('角色')"
          property="roleID"
          required
        >
          <Select
            v-model="formModel.roleID"
            class="w-[400px]"
            :clearable="false"
            filterable
            :scroll-height="320"
            :search-placeholder="createPlaceholder({ type: 'searchSelect', labels: ['角色名称'] })"
          >
            <Select.Option
              v-for="role in roles"
              :id="role.roleCode"
              :key="role.roleCode"
              :name="role.name"
            >
              <span class="inline-flex items-center">
                <span>{{ role.name }}</span>
                <Tag
                  v-if="role.builtin"
                  class="ml-[8px] pointer-events-none"
                  size="small"
                >
                  {{ $t('内置') }}
                </Tag>
              </span>
            </Select.Option>
          </Select>
        </Form.FormItem>
        <Form.FormItem
          class="mb-[16px]"
          :label="$t('用户名')"
          property="username"
          required
        >
          <UserSelector
            v-model="formModel.username"
            :current-user-id="currentUsername"
            :disabled="!selectedRole"
            multiple
          />
        </Form.FormItem>
      </Form>
      <template v-if="selectedRole">
        <p class="mb-[8px] text-[12px] bkms-text-title font-bold">{{ $t('生效范围') }}</p>
        <RoleScopeView
          :apps="memberScopeText([selectedRole]).apps"
          :envs="memberScopeText([selectedRole]).envs"
        />
        <p class="mt-[20px] mb-[8px] text-[12px] bkms-text-title font-bold">{{ $t('权限') }}</p>
        <RolePermissionView
          :env-list="envList"
          :env-scope="selectedRole.envScope"
          :is-admin="selectedRole.builtin && selectedRole.roleCode === 'admin'"
          :permissions="selectedRole.permissions"
        />
      </template>
    </div>
    <template #footer>
      <Button
        v-bk-tooltips="{ content: $t('仅空间管理员可以修改'), disabled: canManage }"
        :disabled="!canManage"
        :loading="saving"
        theme="primary"
        @click="handleSubmit"
        >{{ $t('确定') }}</Button
      >
      <Button
        class="ml-[8px]"
        :loading="saving"
        @click="handleCancel"
        >{{ $t('取消') }}</Button
      >
    </template>
  </Sideslider>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { Button, Form, Message, Select, Sideslider, Tag } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { SpaceRoleService } from '~/api/modules-temp/space-roles';
  import useLeaveConfirm from '~/composables/use-leave-confirm';
  import { useSearchPlaceholder } from '~/composables/use-search-placeholder';
  import { useSpaceStore } from '~/stores/space';
  import { useSpaceRolesStore } from '~/stores/space-roles';
  import { useUserStore } from '~/stores/user';

  import { useRoleScopeDisplay } from '../composables/use-role-scope-display';
  import RolePermissionView from '../role/role-permission-view.vue';
  import RoleScopeView from '../role/role-scope-view.vue';

  import type { AppInfoOutputObj } from '~/@types/v1/app';
  import type { EnvOutput } from '~/@types/v1/env';

  const props = defineProps<{
    appList: AppInfoOutputObj[];
    canManage: boolean;
    envList: EnvOutput[];
  }>();

  /** 组件对外事件定义 */
  const emit = defineEmits<{
    (e: 'added', usernames: string[]): void;
  }>();

  /** 新增成员抽屉显隐状态（双向绑定） */
  const isShow = defineModel<boolean>('isShow', { default: false });

  const { t } = useI18n();
  const { createPlaceholder } = useSearchPlaceholder();
  const { memberScopeText } = useRoleScopeDisplay(
    () => props.appList,
    () => props.envList,
  );
  const spaceStore = useSpaceStore();
  const spaceRolesStore = useSpaceRolesStore();
  const userStore = useUserStore();

  /** 当前登录用户名 */
  const currentUsername = computed(() => userStore.currentUsername);

  /** 添加成员提交中状态 */
  const saving = ref(false);
  /** 表单引用 */
  const formRef = ref<InstanceType<typeof Form>>();
  /** 新增成员表单模型（成员与角色） */
  const formModel = ref<{ roleID: string; username: string[] }>({ username: [], roleID: '' });
  const { confirmBox, forceCleanDirtyTag, withPausedWatch } = useLeaveConfirm(formModel);

  /** 可分配的空间角色列表 */
  const roles = computed(() => spaceRolesStore.roles);
  /** 当前选中的角色，用于只读展示该角色的范围与权限 */
  const selectedRole = computed(() => roles.value.find(role => role.roleCode === formModel.value.roleID));

  /** 关闭前触发离开确认，返回是否允许关闭 */
  function handleBeforeClose() {
    return confirmBox();
  }

  async function handleCancel() {
    if (await handleBeforeClose()) isShow.value = false;
  }

  async function handleSubmit() {
    if (!props.canManage) return;
    const valid = await formRef.value?.validate().catch(() => false);
    if (!valid) return;
    saving.value = true;
    try {
      const usernames = formModel.value.username;
      await SpaceRoleService.addWorkspaceRoleUser({
        roleCode: formModel.value.roleID,
        userIDs: usernames,
        workspaceID: spaceStore.currentSpace,
      });
      await spaceRolesStore.fetchRolesList(spaceStore.currentSpace, true);
      spaceRolesStore.notifyRolesChanged();
      Message({ theme: 'success', message: t('新增成功') });
      forceCleanDirtyTag();
      isShow.value = false;
      emit('added', usernames);
    } finally {
      saving.value = false;
    }
  }

  watch(isShow, value => {
    if (!value) return;
    withPausedWatch(() => {
      formModel.value = { username: [], roleID: '' };
    });
    formRef.value?.clearValidate();
  });
</script>
