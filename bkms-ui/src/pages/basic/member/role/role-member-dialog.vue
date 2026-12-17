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
    quick-close
    render-directive="if"
    :width="560"
    @shown="focusInput"
    @update:is-show="emits('update:isShow', $event)"
  >
    <template #header>
      <DividerHeader
        :title="$t('新增成员')"
        :title-size="20"
      >
        <span class="font-normal">{{ $t('角色') }}：{{ role?.name || '--' }}</span>
      </DividerHeader>
    </template>
    <Form form-type="vertical">
      <Form.FormItem
        class="mb-0"
        :label="$t('成员')"
      >
        <UserSelector
          ref="selectorRef"
          v-model="draft.members"
          auto-focus
          :current-user-id="currentUsername"
          multiple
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
  import { computed, reactive, ref, watch } from 'vue';

  import { Button, Dialog, Form } from 'bkui-vue';
  import { useUserStore } from '~/stores/user';

  import { type UpdateMembersParams, useSpaceRoleUpdate } from '../composables/use-space-role-update';

  import type { SpaceRoleOutputObj } from '~/api/modules-temp/v1/space-roles.d';

  const props = defineProps<{
    isShow: boolean;
    role: null | SpaceRoleOutputObj;
  }>();

  const emits = defineEmits<{
    (e: 'update:isShow', value: boolean): void;
    (e: 'saved'): void;
  }>();

  const { updateMembers } = useSpaceRoleUpdate();
  const userStore = useUserStore();

  /** 成员更新提交中状态 */
  const saving = ref(false);
  /** 成员选择器引用，用于打开时聚焦输入框 */
  const selectorRef = ref<{ focus: () => void }>();
  /** 成员管理弹窗表单草稿（仅成员列表） */
  const draft = reactive({ members: [] as string[] });

  /** 当前登录用户名 */
  const currentUsername = computed(() => userStore.currentUsername);

  /** 抽屉打开后将焦点移到成员选择器 */
  function focusInput() {
    selectorRef.value?.focus();
  }

  async function handleSubmit() {
    const role = props.role;
    if (!role) return;
    saving.value = true;
    try {
      const params: UpdateMembersParams = {
        role,
        members: draft.members,
      };
      await updateMembers(params);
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
      draft.members = [...props.role.members];
    },
  );
</script>
