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
    <div class="bkms-text-secondary text-[12px] leading-[20px]">{{ $t('镜像仓库地址不能包含 Tag 或摘要') }}</div>
  </Form.FormItem>
  <Form.FormItem
    :label="$t('镜像凭证')"
    :property="`${prefix}.username`"
    :rules="credentialRules"
  >
    <div class="flex items-center gap-[8px]">
      <Input
        v-model.trim="username"
        class="flex-1"
        clearable
        :placeholder="$t('请输入账号')"
      />
      <PasswordInput
        v-model.trim="password"
        class="flex-1"
        :credential-mode="!editing"
        :has-credential="canReusePassword && !password"
        :is-edit-mode="editing"
      />
    </div>
    <div class="bkms-text-secondary text-[12px] leading-[20px]">
      {{ $t('私有镜像需要填写镜像凭证才能拉取镜像') }}
    </div>
  </Form.FormItem>
</template>

<script lang="ts" setup>
  import { computed } from 'vue';

  import { Form, Input } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { BKMS_REGEX } from '~/common/const';

  import type { ImageBuildConfigInput } from '~/@types/v1/app';

  const props = defineProps<{ editing?: boolean; originalName?: string; originalUsername?: string; prefix: string }>();
  const image = defineModel<ImageBuildConfigInput>({ required: true });
  const { t } = useI18n();

  function bindField(key: keyof ImageBuildConfigInput) {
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

  // 仓库地址允许端口，只有最后一段中的冒号才表示 Tag
  const nameRules = [
    {
      message: t('镜像仓库地址不能包含 Tag 或摘要'),
      trigger: 'blur',
      validator: () => !name.value.includes('@') && !name.value.slice(name.value.lastIndexOf('/') + 1).includes(':'),
    },
    {
      message: t('镜像路径只能包含小写字母、数字、点、下划线和连字符'),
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
      message: t('请输入镜像凭证'),
      trigger: 'blur',
      validator: () => canReusePassword.value || !!username.value === !!password.value,
    },
  ];
</script>
