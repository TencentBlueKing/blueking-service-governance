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
  <Dialog
    :is-show="isShow"
    :width="480"
    @shown="focusInput"
    @update:is-show="emits('update:isShow', $event)"
  >
    <template #header>
      <DividerHeader
        :title="$t('重命名角色')"
        :title-size="20"
      >
        <span class="font-normal">{{ $t('角色') }}：{{ role?.name || '--' }}</span>
      </DividerHeader>
    </template>
    <Form
      ref="formRef"
      form-type="vertical"
      :model="draft"
    >
      <Form.FormItem
        class="mb-0"
        property="name"
        :rules="nameRules"
      >
        <Input
          ref="inputRef"
          v-model.trim="draft.name"
          :placeholder="$t('角色名称')"
        />
      </Form.FormItem>
    </Form>
    <template #footer>
      <Button
        :loading="saving"
        theme="primary"
        @click="handleSubmit"
      >
        {{ $t('确定') }}
      </Button>
      <Button
        class="ml-[8px]"
        @click="emits('update:isShow', false)"
      >
        {{ $t('取消') }}
      </Button>
    </template>
  </Dialog>
</template>

<script setup lang="ts">
  import { nextTick, reactive, ref, watch } from 'vue';

  import { Button, Dialog, Form, Input } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { useSpaceRolesStore } from '~/stores/space-roles';

  import { type RenameRoleParams, useSpaceRoleUpdate } from '../composables/use-space-role-update';

  import type { SpaceRoleOutputObj } from '~/api/modules-temp/v1/space-roles.d';

  const props = defineProps<{
    isShow: boolean;
    role: null | SpaceRoleOutputObj;
  }>();

  const emits = defineEmits<{
    (e: 'update:isShow', value: boolean): void;
    (e: 'saved'): void;
  }>();

  const spaceRolesStore = useSpaceRolesStore();
  const { t } = useI18n();
  const { renameRole } = useSpaceRoleUpdate();

  /** 重命名提交中状态 */
  const saving = ref(false);
  /** 名称表单引用 */
  const formRef = ref<InstanceType<typeof Form>>();
  /** 名称输入框引用，用于打开弹窗时聚焦 */
  const inputRef = ref<{ focus: () => void }>();
  /** 重命名弹窗表单草稿 */
  const draft = reactive({ name: '' });

  const nameRules = [
    { required: true, message: t('角色名称不能为空'), trigger: 'blur' },
    { validator: (value: string) => !nameTaken(value), message: t('角色名称已存在'), trigger: 'blur' },
  ];

  /** 弹窗打开后聚焦名称输入框 */
  function focusInput() {
    void nextTick(() => inputRef.value?.focus());
  }

  async function handleSubmit() {
    const role = props.role;
    if (!role || saving.value) return;
    const valid = await formRef.value?.validate().catch(() => false);
    if (!valid) return;
    saving.value = true;
    try {
      const params: RenameRoleParams = {
        role,
        name: draft.name,
      };
      await renameRole(params);
      emits('saved');
      emits('update:isShow', false);
    } finally {
      saving.value = false;
    }
  }

  /** 判断新名称是否与已有角色重名（排除当前角色自身） */
  function nameTaken(value: string) {
    const name = String(value || '').trim();
    return spaceRolesStore.roles.some(role => role.roleCode !== props.role?.roleCode && role.name.trim() === name);
  }

  watch(
    () => props.isShow,
    show => {
      if (!show || !props.role) return;
      draft.name = props.role.name;
      formRef.value?.clearValidate();
    },
  );
</script>
