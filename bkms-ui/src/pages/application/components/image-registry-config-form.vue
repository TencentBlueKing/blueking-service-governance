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
  <Form.FormItem
    class="col-span-2"
    :label="$t('镜像仓库')"
    :property="`${prefix}.name`"
    required
    :rules="nameRules"
  >
    <Input
      v-model.trim="name"
      clearable
      :placeholder="$t('请输入镜像仓库，如：{0}', ['mirrors.tencent.com/blueking/helloworld'])"
    />
    <div class="flex flex-wrap items-center justify-between gap-x-[8px] bkms-text-secondary text-[12px] leading-[20px]">
      <span>{{ $t('镜像仓库地址不能包含 Tag 或摘要') }}</span>
      <Button
        v-if="!name && registryAddress"
        class="ml-auto min-h-[22px]"
        text
        theme="primary"
        @click="name = `${registryAddress}/`"
      >
        {{ $t('填入空间仓库前缀') }}
      </Button>
    </div>
  </Form.FormItem>
  <Form.FormItem
    ref="credentialItem"
    class="col-span-2 min-w-0"
    :label="$t('镜像凭证')"
    :property="`${prefix}.username`"
    :rules="credentialRules"
  >
    <Radio.Group
      v-model="useWorkspaceCredential"
      class="flex-wrap"
    >
      <Radio :label="true">{{ $t('使用空间仓库凭证') }}</Radio>
      <Radio :label="false">{{ $t('自定义凭证') }}</Radio>
    </Radio.Group>
    <template v-if="useWorkspaceCredential">
      <div
        class="mt-[8px] px-[12px] py-[8px] rounded-bkms-card bkms-bg-subtle bkms-text-body text-[12px] leading-[20px]"
      >
        <WorkspaceRegistryStatus
          v-if="registryState.failed || registryState.loading"
          :failed="registryState.failed"
          :loading="registryState.loading"
          @retry="registryState.retry"
        />
        <template v-else-if="registryAddress">
          <div class="flex flex-wrap gap-x-[24px] break-all leading-[20px]">
            <span>
              <span class="bkms-text-secondary">{{ $t('空间镜像仓库：') }}</span>
              <span class="bkms-text-title">{{ registryAddress }}</span>
            </span>
            <span>
              <span class="bkms-text-secondary">{{ $t('账号：') }}</span>
              <span class="bkms-text-title">{{ registryState.data?.username || '--' }}</span>
            </span>
          </div>
          <div class="bkms-text-secondary leading-[20px]">
            {{ $t('默认复用当前空间的仓库凭证拉取和同步镜像，无需重复填写') }}
          </div>
        </template>
        <i18n-t
          v-else
          keypath="当前空间未配置镜像仓库，请前往{0}配置。公开镜像可直接提交。"
          tag="span"
        >
          <RouterLink
            v-if="currentSpace"
            class="bkms-text-brand"
            rel="noopener noreferrer"
            target="_blank"
            :to="{ name: 'basicItem', params: { space: currentSpace, menuName: 'info' } }"
          >
            {{ $t('空间设置') }}
          </RouterLink>
          <span v-else>{{ $t('空间设置') }}</span>
        </i18n-t>
      </div>
      <Alert
        v-if="registryAddress && registryMismatch"
        class="mt-[8px]"
        theme="warning"
      >
        <template #title>
          <span>{{ $t('与空间仓库前缀不匹配，空间凭证可能无法拉取（公开镜像可忽略）。') }}</span>
          <Button
            class="ml-[8px] min-h-[22px]"
            text
            theme="primary"
            @click="useWorkspaceCredential = false"
          >
            {{ $t('切换为自定义凭证') }}
          </Button>
        </template>
      </Alert>
    </template>
    <template v-else>
      <div class="flex items-center gap-[8px] mt-[8px]">
        <Input
          v-model.trim="username"
          class="flex-1 min-w-0"
          clearable
          :placeholder="$t('请输入账号')"
        />
        <PasswordInput
          v-model.trim="password"
          class="flex-1 min-w-0"
          :credential-mode="!editing"
          :has-credential="canReusePassword && !password"
          :is-edit-mode="editing"
        />
      </div>
      <div class="bkms-text-secondary text-[12px] leading-[20px]">
        {{ $t('请同时填写镜像仓库账号和密码，或均留空') }}
      </div>
    </template>
  </Form.FormItem>
</template>

<script lang="ts" setup>
  import { computed, ref } from 'vue';

  import { Alert, Button, Form, Input, Radio } from 'bkui-vue';
  import { storeToRefs } from 'pinia';
  import { useI18n } from 'vue-i18n';
  import { BKMS_REGEX } from '~/common/const';
  import { type WorkspaceRegistryState, useWorkspaceRegistry } from '~/composables/use-workspace-registry';
  import WorkspaceRegistryStatus from '~/pages/application/components/workspace-registry-status.vue';
  import { useSpaceStore } from '~/stores/space';

  import type { ImageBuildConfigInput } from '~/@types/v1/app';

  const props = defineProps<{
    editing?: boolean;
    originalName?: string;
    originalUsername?: string;
    prefix: string;
    registryState?: WorkspaceRegistryState;
  }>();
  const image = defineModel<ImageBuildConfigInput>({ required: true });
  const { t } = useI18n();
  const { currentSpace } = storeToRefs(useSpaceStore());
  // tRPC 与构建、运行镜像共用父表单的查询；Helm 挂载镜像字段时才需要查询。
  const registryState = props.registryState ?? useWorkspaceRegistry(currentSpace).registryState;

  const credentialItem = ref<InstanceType<typeof Form.FormItem>>();
  const useWorkspaceCredential = computed({
    get: () => image.value.useWorkspaceCredential === true,
    set: (useWorkspaceCredential: boolean) => {
      // 隐藏自定义输入时一并清空草稿，空间账号只用于展示，不写入镜像配置。
      credentialItem.value?.clearValidate();
      image.value = { ...image.value, useWorkspaceCredential, username: '', password: '' };
    },
  });

  function bindField(key: 'name' | 'password' | 'username') {
    return computed({
      get: () => image.value[key] ?? '',
      set: (value: string) => {
        const next = { ...image.value, [key]: value };
        // 编辑中切回原账号或仓库时，不能把为另一组账号填写的密码藏在占位符后提交
        const accountChanged = key === 'username' && image.value.username && value !== image.value.username;
        const hostChanged = key === 'name' && getRegistryHost(value) !== getRegistryHost(image.value.name);
        if (props.editing && (accountChanged || hostChanged)) {
          next.password = '';
        }
        image.value = next;
      },
    });
  }

  // 主机包含端口；没有显式主机的短名按默认仓库处理
  function getRegistryHost(repo = '') {
    const [host] = repo.split('/');
    return repo.includes('/') && (host === 'localhost' || host.includes('.') || host.includes(':'))
      ? host
      : 'docker.io';
  }
  const name = bindField('name');
  const username = bindField('username');
  const password = bindField('password');

  // 镜像名不带协议。保留主机端口和完整命名空间，用斜线区分相邻的路径段。
  const registryAddress = computed(() =>
    (registryState.data?.registry ?? '')
      .trim()
      .toLowerCase()
      .replace(/^https?:\/\//, '')
      .replace(/\/+$/, ''),
  );
  const registryMismatch = computed(
    () => !!name.value && !name.value.toLowerCase().startsWith(`${registryAddress.value}/`),
  );

  // 仓库地址允许端口，只有最后一段中的冒号才表示 Tag
  const nameRules = [
    {
      message: t('镜像仓库地址不能包含 Tag 或摘要'),
      trigger: 'blur',
      validator: () => !name.value.includes('@') && !name.value.slice(name.value.lastIndexOf('/') + 1).includes(':'),
    },
    {
      message: t('镜像路径只能包含字母、数字、点、下划线和连字符'),
      trigger: 'blur',
      validator: () => {
        // 只检查路径，带端口的主机和 IPv6 地址由后端解析
        const path = name.value.split('/');
        if (path.length > 1 && getRegistryHost(name.value) === path[0]) {
          path.shift();
        }
        return path.every(part => BKMS_REGEX.imagePathSegmentRegex.test(part));
      },
    },
  ];
  const canReusePassword = computed(
    () =>
      props.editing &&
      !!props.originalUsername &&
      username.value === props.originalUsername &&
      getRegistryHost(name.value) === getRegistryHost(props.originalName),
  );
  const credentialRules = [
    {
      message: t('请同时填写镜像仓库账号和密码，或均留空'),
      trigger: 'blur',
      validator: () => useWorkspaceCredential.value || canReusePassword.value || !!username.value === !!password.value,
    },
  ];
</script>
