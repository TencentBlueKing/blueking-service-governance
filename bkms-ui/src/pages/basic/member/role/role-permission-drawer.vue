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
    :width="800"
    @update:is-show="emits('update:isShow', $event)"
  >
    <template #header>
      <DividerHeader
        :title="$t('编辑权限')"
        title-size="16"
      >
        <span class="font-normal">{{ $t('角色') }}：{{ role?.name || '--' }}</span>
      </DividerHeader>
    </template>
    <div class="px-[24px] pt-[18px] text-[12px]">
      <PermissionPicker
        v-model="draft.permissions"
        :app-limited="role?.appScope.mode === 'apps'"
        :error="permissionError"
      />
    </div>
    <template #footer>
      <Button
        :loading="saving"
        theme="primary"
        @click="handleSubmit"
        >{{ $t('确定') }}</Button
      >
      <Button
        class="ml-[8px]"
        @click="handleCancel"
        >{{ $t('取消') }}</Button
      >
    </template>
  </Sideslider>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';

  import { Button, Sideslider } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import useLeaveConfirm from '~/composables/use-leave-confirm';

  import { type UpdatePermissionsParams, useSpaceRoleUpdate } from '../composables/use-space-role-update';
  import PermissionPicker from './role-permission-picker.vue';

  import type { SpaceRoleOutputObj } from '~/api/modules-temp/v1/space-roles.d';

  const props = defineProps<{
    isShow: boolean;
    role: null | SpaceRoleOutputObj;
  }>();

  const emits = defineEmits<{
    (e: 'update:isShow', value: boolean): void;
    (e: 'saved'): void;
  }>();

  const { t } = useI18n();
  const { updatePermissions } = useSpaceRoleUpdate();

  const saving = ref(false);
  const permissionChecked = ref(false);
  const draft = reactive({ permissions: [] as string[] });
  const { confirmBox, forceCleanDirtyTag, withPausedWatch } = useLeaveConfirm(draft);

  const permissionError = computed(() =>
    permissionChecked.value && draft.permissions.length === 0 ? t('权限不能为空，请选择') : '',
  );

  function handleBeforeClose() {
    return confirmBox();
  }

  async function handleCancel() {
    if (await handleBeforeClose()) emits('update:isShow', false);
  }

  async function handleSubmit() {
    const role = props.role;
    if (!role) return;
    permissionChecked.value = true;
    if (!draft.permissions.length) return;
    saving.value = true;
    try {
      const params: UpdatePermissionsParams = {
        role,
        permissions: draft.permissions,
      };
      await updatePermissions(params);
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
      if (!show || !props.role) return;
      const permissions = [...props.role.permissions];
      withPausedWatch(() => {
        draft.permissions = permissions;
      });
      permissionChecked.value = false;
    },
  );
</script>
