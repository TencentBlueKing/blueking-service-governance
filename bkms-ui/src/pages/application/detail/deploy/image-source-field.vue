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
    :label="$t('镜像来源')"
    required
  >
    <Button.ButtonGroup class="flex items-center">
      <Button
        class="flex-1"
        :selected="source === 'image'"
        @click="source = 'image'"
      >
        {{ $t('已构建镜像') }}
      </Button>
      <Button
        v-bk-tooltips="{ content: buildDisabledReason, disabled: !buildDisabledReason }"
        class="flex-1"
        :disabled="!!buildDisabledReason"
        :selected="source === 'code'"
        @click="source = 'code'"
      >
        {{ $t('从源码构建') }}
      </Button>
    </Button.ButtonGroup>
  </Form.FormItem>
</template>

<script lang="ts" setup>
  import { computed, watch } from 'vue';

  import { Button, Form } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { useAppDetail } from '~/stores/app-detail';

  const props = defineProps<{ isProdEnv?: boolean }>();
  const source = defineModel<'code' | 'image'>({ required: true });
  const appDetailStore = useAppDetail();
  const { t } = useI18n();

  const buildDisabledReason = computed(() => {
    if (appDetailStore.appDetail?.buildConfig?.sourceType === 'imageRegistry') {
      return t('应用的镜像来源为镜像仓库，无需执行构建');
    }
    return props.isProdEnv ? t('生产类型环境只能部署已经晋级的镜像 Tag') : '';
  });

  // 快速部署切换环境或全量更新切回「镜像+配置」时，通知父表单一并清空不可用的修订和推荐版本号
  watch(
    buildDisabledReason,
    reason => {
      if (reason && source.value === 'code') source.value = 'image';
    },
    { immediate: true },
  );
</script>
