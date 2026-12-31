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
    :before-close="beforeClose"
    :ext-cls="
      result
        ? `cross-env-deploy-slider has-result${resultScrollable ? ' result-scrollable' : ''}`
        : 'cross-env-deploy-slider'
    "
    width="1100"
    @closed="handleClosed"
  >
    <template #header>
      <DividerHeader
        :title="$t('部署应用')"
        :title-size="16"
      >
        <span>{{ appDetailStore.app }}</span>
        <span class="bkms-text-secondary">{{ $t('已选 {0} 个环境', [form.envNames.length]) }}</span>
      </DividerHeader>
    </template>
    <div
      ref="contentRef"
      class="px-[24px] pt-[18px]"
      :class="{ 'pb-[16px]': !result }"
    >
      <template v-if="result">
        <div class="flex flex-col items-center pt-[22px] pb-[16px] text-center">
          <span
            v-if="successfulResults.length"
            aria-hidden="true"
            class="result-warning-icon flex items-center justify-center"
          >
            <svg
              fill="currentColor"
              height="32"
              viewBox="0 0 32 32"
              width="32"
            >
              <rect
                height="16"
                rx="2"
                width="4"
                x="14"
                y="4"
              />
              <circle
                cx="16"
                cy="26"
                r="3"
              />
            </svg>
          </span>
          <Close
            v-else
            aria-hidden="true"
            class="text-bkms-danger-2"
            height="72px"
            width="72px"
          />
          <h3 class="mt-[40px] text-[24px] leading-[32px] font-normal bkms-text-title">
            {{
              successfulResults.length
                ? $t('{0} 个环境已发起部署，{1} 个环境发起失败', [successfulResults.length, failedResults.length])
                : $t('共 {0} 个环境发起失败，请检查原因后重试', [failedResults.length])
            }}
          </h3>
        </div>
        <section
          v-if="failedResults.length"
          class="mb-[12px] last:mb-0"
        >
          <button
            :aria-expanded="failedSectionOpen"
            class="flex h-[32px] w-full cursor-pointer items-center gap-[6px] rounded-bkms-field border border-bkms-danger-4 bkms-bg-danger-soft px-[12px] text-[14px] font-bold leading-[24px] bkms-text-title"
            @click="failedSectionOpen = !failedSectionOpen"
          >
            <Close
              class="shrink-0 text-bkms-danger-2"
              height="16px"
              width="16px"
            />
            <i18n-t keypath="失败 {0} 个">
              <span class="text-bkms-danger-2">{{ failedResults.length }}</span>
            </i18n-t>
            <AngleDown
              class="ml-auto shrink-0 bkms-text-secondary text-[18px]"
              :class="{ 'rotate-180': failedSectionOpen }"
            />
          </button>
          <div v-show="failedSectionOpen">
            <div
              v-for="item in failedResults"
              :key="item.envName"
              class="mt-[10px] flex items-start bkms-bg-page px-[10px] pb-[8px] text-[12px]"
            >
              <span
                class="mr-[10px] flex h-[32px] w-[16px] shrink-0 items-center justify-center text-[16px] bkms-text-body"
                >•</span
              >
              <div class="min-w-0 flex-1">
                <div class="flex h-[32px] items-center gap-[8px] border-b bkms-line-light">
                  <span class="truncate font-bold bkms-text-title">{{
                    resultEnv(item.envName)?.displayName || item.envName
                  }}</span>
                  <Tag
                    class="shrink-0"
                    :class="envTypeTagClassMap[resultEnv(item.envName)?.type || '']"
                    size="small"
                  >
                    {{ envTypeMap[resultEnv(item.envName)?.type || '']?.name }}
                  </Tag>
                  <Tag
                    v-if="resultEnv(item.envName)?.kind === 'feature'"
                    class="shrink-0"
                    size="small"
                    >{{ $t('特性') }}</Tag
                  >
                </div>
                <div
                  class="relative mt-[8px] rounded-bkms-field bkms-bg-card px-[12px] py-[8px] pr-[36px] leading-[20px]"
                >
                  <Button
                    :aria-label="$t('复制')"
                    class="!absolute right-[12px] top-[12px] bkms-text-secondary"
                    text
                    @click="copyText([item.error?.message, errorDetails(item.error)].filter(Boolean).join('\n'))"
                    ><Copy
                  /></Button>
                  <div class="whitespace-pre-wrap break-words leading-[24px] text-bkms-danger-2">
                    {{ item.error?.message }}
                  </div>
                  <pre
                    v-if="item.error?.details?.length"
                    class="mt-[4px] max-h-[120px] overflow-y-auto whitespace-pre-wrap break-all font-sans bkms-text-body"
                    >{{ errorDetails(item.error) }}</pre>
                </div>
              </div>
            </div>
          </div>
        </section>
        <section v-if="successfulResults.length">
          <button
            :aria-expanded="succeededSectionOpen"
            class="flex h-[32px] w-full cursor-pointer items-center gap-[6px] rounded-bkms-field border border-bkms-success-4 bkms-bg-success-soft px-[12px] text-[14px] font-bold leading-[24px] bkms-text-title"
            @click="succeededSectionOpen = !succeededSectionOpen"
          >
            <Success
              class="shrink-0 text-bkms-success-2"
              height="16px"
              width="16px"
            />
            <i18n-t keypath="成功 {0} 个">
              <span class="text-bkms-success-2">{{ successfulResults.length }}</span>
            </i18n-t>
            <AngleDown
              class="ml-auto shrink-0 bkms-text-secondary text-[18px]"
              :class="{ 'rotate-180': succeededSectionOpen }"
            />
          </button>
          <div v-show="succeededSectionOpen">
            <div
              v-for="item in successfulResults"
              :key="item.envName"
              class="mt-[10px] flex h-[32px] items-center gap-[8px] bkms-bg-page px-[10px] text-[12px]"
            >
              <span class="mr-[2px] text-[16px] bkms-text-body">•</span>
              <span class="truncate font-bold bkms-text-title">{{
                resultEnv(item.envName)?.displayName || item.envName
              }}</span>
              <Tag
                class="shrink-0"
                :class="envTypeTagClassMap[resultEnv(item.envName)?.type || '']"
                size="small"
              >
                {{ envTypeMap[resultEnv(item.envName)?.type || '']?.name }}
              </Tag>
              <Tag
                v-if="resultEnv(item.envName)?.kind === 'feature'"
                class="shrink-0"
                size="small"
                >{{ $t('特性') }}</Tag
              >
            </div>
          </div>
        </section>
      </template>
      <Form
        v-else
        ref="formRef"
        form-type="vertical"
        :model="form"
        :rules="rules"
      >
        <Form.FormItem
          :label="$t('更新内容')"
          property="updateContent"
          required
        >
          <Radio.Group
            v-model="form.updateContent"
            class="flex"
            :disabled="submitting"
          >
            <Radio label="full">{{ $t('镜像+配置') }}</Radio>
            <Radio label="config">{{ $t('仅配置') }}</Radio>
            <Radio label="image">{{ $t('仅镜像（原地重启）') }}</Radio>
          </Radio.Group>
          <Alert
            v-if="form.updateContent !== 'full'"
            class="mt-[8px] !leading-[20px]"
            :closable="false"
            theme="info"
          >
            {{
              form.updateContent === 'config'
                ? $t('本次更新仅变更应用的配置信息（包括环境变量等），各环境镜像 Tag 保持不变')
                : $t(
                    '本次更新仅变更镜像 Tag，应用的配置信息（包括环境变量等）保持不变。仅更新容器镜像，不重建 Pod，更新速度更快',
                  )
            }}
          </Alert>
        </Form.FormItem>
        <Form.FormItem
          v-show="form.updateContent !== 'config'"
          :label="$t('镜像 Tag')"
          property="imageTag"
          :required="form.updateContent !== 'config'"
        >
          <ImageSelect
            v-if="isShow"
            v-model:value="form.imageTag"
            :disabled="submitting || !rows.length"
            :env-name="imageEnv?.name || ''"
            :env-type="imageEnv?.type"
          />
        </Form.FormItem>
        <Form.FormItem
          class="!mb-0"
          :label="$t('目标环境')"
          property="envNames"
          required
        >
          <div class="mb-[16px] flex min-h-[28px] items-center justify-between gap-[12px] pt-[8px] leading-[20px]">
            <EnvSelectPanel
              v-if="isShow"
              ref="envSelectPanelRef"
              v-model:model-values="form.envNames"
              :class="{ 'pointer-events-none opacity-60': submitting }"
              :columns="2"
              filter-visible-envs
              mode="multi"
              multi-selectable
              :sync-env-store="false"
              @update:env-list="availableEnvs = $event"
              @visibility-change="isEnvPanelOpen = $event"
            >
              <template #trigger>
                <Button
                  :disabled="submitting"
                  text
                  theme="primary"
                >
                  <i class="bkms-icon bkms-icon-plus-circle-shape cursor-pointer mr-[4px]"></i>
                  {{ $t('添加环境') }}
                </Button>
              </template>
            </EnvSelectPanel>
          </div>
          <Alert
            v-if="blockedRows.length || warningRows.length"
            class="mb-[16px] !leading-[20px]"
            :closable="false"
            :theme="blockedRows.length ? 'danger' : 'warning'"
          >
            <template #title>
              <div class="flex items-center justify-between gap-[12px] text-[12px] leading-[20px]">
                <span class="bkms-text-body">
                  <i18n-t
                    v-if="blockedRows.length"
                    keypath="{0} 个环境无法部署"
                    tag="span"
                  >
                    <span class="font-bold text-bkms-danger-2">{{ blockedRows.length }}</span>
                  </i18n-t>
                  <span v-if="blockedRows.length && warningRows.length">{{ $t('，') }}</span>
                  <i18n-t
                    v-if="warningRows.length"
                    keypath="{0} 个环境存在未定义环境变量"
                    tag="span"
                  >
                    <span class="font-bold text-bkms-warning-2">{{ warningRows.length }}</span>
                  </i18n-t>
                </span>
                <div class="flex shrink-0 items-center gap-[12px]">
                  <Button
                    text
                    theme="primary"
                    @click="showPrecheck(false)"
                    >{{ $t('查看详情') }}</Button
                  >
                  <Button
                    v-if="blockedRows.length"
                    :disabled="submitting"
                    text
                    theme="primary"
                    @click="removeBlocked"
                    >{{ $t('一键移除') }}</Button
                  >
                </div>
              </div>
            </template>
          </Alert>
          <Table
            :data="rows"
            :show-overflow="false"
          >
            <TableColumn
              :label="$t('环境')"
              :min-width="300"
            >
              <template #default="{ row }">
                <div class="flex min-h-[36px] items-center gap-[6px] whitespace-nowrap">
                  <span
                    v-bk-tooltips="{ content: row.env.displayName || row.env.name, placement: 'top' }"
                    class="max-w-[35%] shrink-0 truncate"
                    :class="{ 'bkms-text-disabled': blockingReasons(row).length }"
                    >{{ row.env.displayName || row.env.name }}</span
                  >
                  <Tag
                    class="shrink-0"
                    :class="envTypeTagClassMap[row.env.type || '']"
                    size="small"
                    >{{ envTypeMap[row.env.type || '']?.name }}</Tag
                  >
                  <Tag
                    v-if="row.env.kind === 'feature'"
                    class="shrink-0"
                    size="small"
                    >{{ $t('特性') }}</Tag
                  >
                  <span
                    v-if="row.loading"
                    class="bkms-text-secondary"
                    >{{ $t('预检中...') }}</span
                  >
                  <MoreTag
                    v-else-if="precheckIssues(row).length"
                    class="min-w-0 flex-1"
                    :data="precheckIssues(row)"
                  >
                    <template #default="{ item }">
                      <Button
                        class="!h-auto min-w-0"
                        :class="item.blocked ? '!text-bkms-danger-2' : '!text-bkms-warning-2'"
                        text
                        @click="showPrecheck(false, row.env.name)"
                      >
                        <span class="flex min-w-0 items-center gap-[4px]">
                          <i
                            class="bkms-icon shrink-0"
                            :class="item.blocked ? 'bkms-icon-close-circle-shape' : 'bkms-icon-triangle-warning'"
                          />
                          <span class="truncate">{{ item.text }}</span>
                        </span>
                      </Button>
                    </template>
                    <template #more-content>
                      <div class="flex max-w-[420px] flex-col items-start gap-[8px] text-[12px] leading-[20px]">
                        <Button
                          v-for="item in precheckIssues(row)"
                          :key="item.text"
                          class="!h-auto max-w-full"
                          :class="item.blocked ? '!text-bkms-danger-2' : '!text-bkms-warning-2'"
                          text
                          @click="showPrecheck(false, row.env.name)"
                        >
                          <span class="flex items-start gap-[4px] leading-[20px]">
                            <i
                              class="bkms-icon inline-flex h-[20px] shrink-0 items-center"
                              :class="item.blocked ? 'bkms-icon-close-circle-shape' : 'bkms-icon-triangle-warning'"
                            />
                            <span class="whitespace-normal break-words text-left leading-[20px]">{{ item.text }}</span>
                          </span>
                        </Button>
                      </div>
                    </template>
                  </MoreTag>
                </div>
              </template>
            </TableColumn>
            <TableColumn
              v-if="form.updateContent !== 'image'"
              :width="120"
            >
              <template #header>
                <span class="inline-flex items-center gap-[4px]">
                  {{ $t('实例数') }}
                  <Popover
                    ref="batchReplicasPopoverRef"
                    :disabled="checking || submitting || !rows.some(row => !row.scaler?.enabled)"
                    placement="top"
                    theme="light"
                    trigger="click"
                    @after-show="handleBatchReplicasShown"
                  >
                    <Button
                      :aria-label="$t('批量设置实例数量')"
                      :disabled="checking || submitting || !rows.some(row => !row.scaler?.enabled)"
                      text
                      theme="primary"
                    >
                      <i class="bkms-icon bkms-icon-bulk-edit"></i>
                    </Button>
                    <template #content>
                      <div class="w-[296px] p-[4px]">
                        <div class="mb-[16px] text-[16px] bkms-text-title">{{ $t('批量设置实例数量') }}</div>
                        <Form
                          ref="replicasFormRef"
                          form-type="vertical"
                          :model="batchModel"
                          :rules="batchRules"
                        >
                          <Form.FormItem
                            :label="$t('实例数')"
                            property="replicas"
                            required
                          >
                            <Input
                              ref="batchReplicasInputRef"
                              v-model.number="batchModel.replicas"
                              :min="1"
                              :precision="0"
                              type="number"
                            />
                          </Form.FormItem>
                        </Form>
                        <div class="flex justify-end gap-[8px]">
                          <Button
                            theme="primary"
                            @click="confirmBatchReplicas"
                            >{{ $t('确定') }}</Button
                          >
                          <Button @click="batchReplicasPopoverRef?.hide()">{{ $t('取消') }}</Button>
                        </div>
                      </div>
                    </template>
                  </Popover>
                </span>
              </template>
              <template #default="{ row }">
                <div
                  v-if="row.scaler?.enabled"
                  class="flex flex-wrap items-center gap-[4px]"
                >
                  <span>{{ row.scaler.minReplicas }} ～ {{ row.scaler.maxReplicas }}</span>
                  <AutoScaleTag
                    :enabled="true"
                    size="small"
                    :status="row.scaler.status"
                  />
                </div>
                <template v-else>
                  <div
                    v-if="editingEnvName === row.env.name"
                    class="w-[64px]"
                    @mousedown="handleReplicasMouseDown"
                  >
                    <Input
                      :aria-label="$t('实例数')"
                      autofocus
                      behavior="simplicity"
                      class="w-full"
                      :min="1"
                      :model-value="getReplicas(row)"
                      :precision="0"
                      type="number"
                      @blur="editingEnvName = ''"
                      @update:model-value="setReplicas(row.env.name, $event)"
                    />
                  </div>
                  <Button
                    v-else
                    :aria-label="$t('设置环境 {0} 的实例数', [row.env.displayName || row.env.name])"
                    :disabled="row.loading || submitting"
                    text
                    @click="editingEnvName = row.env.name"
                  >
                    {{ getReplicas(row) ?? '--' }}<EditLine class="ml-[4px]" />
                  </Button>
                  <!-- 新增目标的实例数尚未回填时，不显示提交校验错误。 -->
                  <div
                    v-if="replicasTouched && !row.loading && !isValidReplicas(getReplicas(row))"
                    class="text-[12px] text-bkms-danger-2"
                  >
                    {{ $t('请输入大于或等于 1 的整数') }}
                  </div>
                </template>
              </template>
            </TableColumn>
            <TableColumn
              :label="$t('操作')"
              :width="80"
            >
              <template #default="{ row }">
                <Button
                  :disabled="submitting"
                  text
                  theme="primary"
                  @click="removeTargets([row.env.name])"
                  >{{ $t('移除') }}</Button
                >
              </template>
            </TableColumn>
            <template #empty>
              <i18n-t keypath="暂未选择目标环境，请点击{0}选择">
                <span
                  :aria-disabled="submitting"
                  class="cursor-pointer bkms-text-brand"
                  :class="{ 'pointer-events-none': submitting }"
                  role="button"
                  tabindex="0"
                  @click.stop="openEnvSelectPanel"
                  @keydown.enter.prevent="openEnvSelectPanel"
                  @keydown.space.prevent="openEnvSelectPanel"
                  >「{{ $t('添加环境') }}」</span
                >
              </i18n-t>
            </template>
          </Table>
        </Form.FormItem>
      </Form>
    </div>
    <template #footer>
      <div class="flex gap-[10px]">
        <template v-if="result">
          <Button
            v-if="failedResults.length"
            theme="primary"
            @click="retryFailed"
            >{{ $t('重试失败环境') }}</Button
          >
          <Button @click="isShow = false">{{ $t('关闭') }}</Button>
        </template>
        <template v-else>
          <Button
            :disabled="checking || submitting || !rows.length || validatingImage || !!blockedRows.length"
            :loading="checking || submitting || validatingImage"
            theme="primary"
            @click="handleSubmit"
            >{{ $t('部署') }}</Button
          >
          <Button
            :disabled="submitting"
            @click="handleClose"
            >{{ $t('取消') }}</Button
          >
        </template>
      </div>
    </template>
  </Sideslider>
  <CrossEnvDeployPrecheckDialog
    v-model:is-show="isShowPrecheck"
    :blocked-rows="blockedRows"
    :busy="checking || submitting"
    :confirm="isConfirmPrecheck"
    :initial-env-name="precheckEnvName"
    :target-count="rows.length"
    :warning-rows="warningRows"
    @continue="confirmSubmit"
    @recheck="refreshPrecheck"
    @remove="removeTargets"
  />
</template>

<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { until } from '@vueuse/core';
  import { Alert, Button, Form, Input, Message, Popover, Radio, Sideslider, Tag } from 'bkui-vue';
  import { AngleDown, Close, Copy, EditLine, Success } from 'bkui-vue/lib/icon';
  import { copyText } from '~/common/util';
  import EnvSelectPanel from '~/components/env-select-panel/env-select-panel.vue';
  import MoreTag from '~/components/more-tag.vue';
  import { envTypeMap, envTypeTagClassMap } from '~/composables/use-env-manager';
  import useLeaveConfirm from '~/composables/use-leave-confirm';
  import ImageSelect from '~/pages/application/components/image-select.vue';
  import AutoScaleTag from '~/pages/application/detail/components/auto-scale-tag.vue';
  import { useAppDetail } from '~/stores/app-detail';

  import CrossEnvDeployPrecheckDialog from './cross-env-deploy-precheck-dialog.vue';
  import { useCrossEnvDeploy } from './use-cross-env-deploy';

  import type { CrossEnvDeployRow } from './use-cross-env-deploy';
  import type { GinError } from '~/@types/v1/deploy';
  import type { EnvOutput } from '~/@types/v1/env';

  const props = defineProps<{ envList: EnvOutput[]; initialEnvNames: string[] }>();
  const emit = defineEmits<{ deployed: [envNames: string[]] }>();
  const isShow = defineModel<boolean>('isShow', { default: false });
  const appDetailStore = useAppDetail();
  const availableEnvs = ref<EnvOutput[]>([]);
  const isEnvPanelOpen = ref(false);
  const {
    applyReplicas,
    blockedRows,
    blockingReasons,
    checking,
    form,
    getReplicas,
    hasSuccessfulSubmission,
    imageEnv,
    refreshPrecheck,
    removeTargets,
    reset,
    result,
    retryFailed,
    rows,
    submit,
    submittedEnvNames,
    submitting,
    validatingImage,
    warningRows,
  } = useCrossEnvDeploy({
    active: () => isShow.value,
    getEnvs: () => availableEnvs.value,
    selectingEnvs: () => isEnvPanelOpen.value,
  });
  const { confirmBox, forceCleanDirtyTag, withPausedWatch } = useLeaveConfirm(form);
  const formRef = ref<InstanceType<typeof Form>>();
  const envSelectPanelRef = ref<null | { show?: () => void }>(null);
  const replicasFormRef = ref<InstanceType<typeof Form>>();
  const replicasTouched = ref(false);
  const isShowPrecheck = ref(false);
  // 只有从“部署”发起的警告确认可以继续提交，“查看详情”仅展示预检信息。
  const isConfirmPrecheck = ref(false);
  const precheckEnvName = ref('');
  const batchReplicasPopoverRef = ref<InstanceType<typeof Popover>>();
  const batchReplicasInputRef = ref<InstanceType<typeof Input>>();
  const failedSectionOpen = ref(true);
  const succeededSectionOpen = ref(true);
  const editingEnvName = ref('');
  const batchModel = reactive<{ replicas?: number }>({});
  const successfulResults = computed(() => result.value?.results?.filter(item => item.success) || []);
  const failedResults = computed(() => result.value?.results?.filter(item => !item.success) || []);
  const contentRef = ref<HTMLElement>();
  const resultScrollable = ref(false);
  let resultResizeObserver: ResizeObserver | undefined;
  const isValidReplicas = (value: unknown) => typeof value === 'number' && Number.isInteger(value) && value >= 1;
  const batchRules = {
    replicas: [{ validator: isValidReplicas, message: window.i18n.t('请输入大于或等于 1 的整数'), trigger: 'blur' }],
  };
  const rules = {
    envNames: [
      { validator: (value: string[]) => value.length > 0, message: window.i18n.t('请选择环境'), trigger: 'change' },
    ],
    imageTag: [
      {
        validator: (value: string) => form.updateContent === 'config' || !!value,
        message: window.i18n.t('请选择镜像 Tag'),
        trigger: 'change',
      },
    ],
  };

  function beforeClose() {
    if (submitting.value) return Promise.resolve(false);
    return result.value ? Promise.resolve(true) : confirmBox();
  }
  async function confirmBatchReplicas() {
    if (!(await replicasFormRef.value?.validate().catch(() => false))) return;
    applyReplicas(batchModel.replicas!);
    batchReplicasPopoverRef.value?.hide();
  }
  async function confirmSubmit() {
    isShowPrecheck.value = false;
    try {
      const response = await submit();
      if (!response) return;
      failedSectionOpen.value = true;
      succeededSectionOpen.value = true;
      forceCleanDirtyTag();
      // 当前提交（含重试）全部成功时直接关闭，仍由关闭逻辑统一同步本次完整目标。
      if (!failedResults.value.length) {
        Message({ theme: 'success', message: window.i18n.t('操作成功') });
        isShow.value = false;
      }
    } catch (error) {
      console.warn(error);
    }
  }
  function errorDetails(error?: GinError) {
    return (error?.details || [])
      .map(detail => (typeof detail.message === 'string' ? detail.message : JSON.stringify(detail, null, 2)))
      .join('\n');
  }
  function handleBatchReplicasShown() {
    nextTick(() => batchReplicasInputRef.value?.focus());
  }
  async function handleClose() {
    if (await beforeClose()) isShow.value = false;
  }
  function handleClosed() {
    isShowPrecheck.value = false;
    batchReplicasPopoverRef.value?.hide();
  }
  function handleReplicasMouseDown(event: MouseEvent) {
    // 箭头按下时保留输入焦点，输入区仍允许原生光标定位和文本选择。
    if (!(event.target instanceof HTMLInputElement)) event.preventDefault();
  }
  async function handleSubmit() {
    if (isEnvPanelOpen.value) {
      // 从选择面板直接点击部署时，等待面板关闭；选中变化则复用关闭后的预检，不另发请求。
      await until(() => !isShow.value || (!isEnvPanelOpen.value && !checking.value && !validatingImage.value)).toBe(
        true,
        { flush: 'post' },
      );
    }
    if (!isShow.value || checking.value || submitting.value || validatingImage.value) return;
    if (!(await formRef.value?.validate().catch(() => false))) return;
    // 环境或更新内容变化时已自动预检，提交时直接复用结果。
    if (blockedRows.value.length) {
      showPrecheck(false);
      return;
    }
    replicasTouched.value = true;
    if (
      form.updateContent !== 'image' &&
      rows.value.some(row => !row.scaler?.enabled && !isValidReplicas(getReplicas(row)))
    )
      return;
    if (warningRows.value.length) {
      // 预检警告需要用户明确确认后，再执行实际部署。
      showPrecheck(true);
      return;
    }
    await confirmSubmit();
  }
  function openEnvSelectPanel() {
    if (submitting.value) return;
    // 等当前点击结束再打开，避免 Popover 把这次点击当成外部点击立刻关掉。
    nextTick(() => envSelectPanelRef.value?.show?.());
  }
  function precheckIssues(row: CrossEnvDeployRow) {
    // 阻断提示排在变量警告前，空间不足时优先展示阻断原因。
    const issues = blockingReasons(row).map(text => ({ blocked: true, text }));
    if (row.config.undefinedVars?.length) {
      issues.push({
        blocked: false,
        text: window.i18n.t('环境变量未定义 ({0})', [row.config.undefinedVars.length]),
      });
    }
    return issues;
  }
  function removeBlocked() {
    removeTargets(blockedRows.value.map(row => row.env.name!));
  }
  function resultEnv(name?: string) {
    return rows.value.find(row => row.env.name === name)?.env;
  }
  function setReplicas(name: string, value: number | string) {
    form.replicas[name] = value === '' ? undefined : Number(value);
  }
  function showPrecheck(confirm: boolean, envName = '') {
    isConfirmPrecheck.value = confirm;
    precheckEnvName.value = envName;
    isShowPrecheck.value = true;
  }
  function updateResultScroll() {
    if (!contentRef.value || !result.value) return;
    // 普通底栏包括 24px 间距和 32px 按钮，抽屉头部为 52px。
    resultScrollable.value = contentRef.value.getBoundingClientRect().height + 52 + 24 + 32 > window.innerHeight;
  }
  watch(
    [result, contentRef],
    ([response, content]) => {
      resultResizeObserver?.disconnect();
      if (!response || !content) return;
      resultResizeObserver = new ResizeObserver(updateResultScroll);
      resultResizeObserver.observe(content);
      updateResultScroll();
    },
    { flush: 'post' },
  );
  onMounted(() => window.addEventListener('resize', updateResultScroll));
  onBeforeUnmount(() => {
    resultResizeObserver?.disconnect();
    window.removeEventListener('resize', updateResultScroll);
  });
  watch(
    isShow,
    show => {
      if (!show) {
        // 本次操作（含重试）只要有成功发起的部署，关闭时统一同步实际提交过的目标。
        if (hasSuccessfulSubmission.value) emit('deployed', [...submittedEnvNames.value]);
        return;
      }
      isEnvPanelOpen.value = false;
      availableEnvs.value = [...props.envList];
      // 打开时初始化不算用户修改，后续编辑仍沿用现有离开确认。
      withPausedWatch(() => reset(props.initialEnvNames));
      replicasTouched.value = false;
      editingEnvName.value = '';
      forceCleanDirtyTag();
    },
    { immediate: true },
  );
</script>

<style scoped>
  .cross-env-deploy-slider :deep(.bk-modal-wrapper) {
    max-width: 100vw;
  }

  .cross-env-deploy-slider.has-result :deep(.bk-modal-content) {
    height: auto !important;
    overflow: visible !important;
  }

  .cross-env-deploy-slider.has-result :deep(.bk-modal-footer .bk-sideslider-footer) {
    height: 32px;
    margin-top: 24px;
    background: transparent;
    border-top: none;
  }

  .cross-env-deploy-slider.has-result.result-scrollable :deep(.bk-modal-content) {
    height: calc(100vh - 100px) !important;
    overflow: auto !important;
  }

  .cross-env-deploy-slider.has-result.result-scrollable :deep(.bk-sideslider-content) {
    /* 普通底栏占 24 + 32px，吸底占 48px，保留这 8px 差值以准确切换滚动。 */
    padding-bottom: 8px;
  }

  .cross-env-deploy-slider.has-result.result-scrollable :deep(.bk-modal-footer .bk-sideslider-footer) {
    height: 48px;
    margin-top: 0;
    background: var(--bkms-bg-head);
    border-top: 1px solid var(--bkms-line-default);
  }

  .result-warning-icon {
    width: 72px;
    height: 72px;
    color: var(--bkms-deploy-warning-icon);
    background-color: var(--bkms-deploy-warning-icon-bg);
    border-radius: var(--bkms-radius-full);
  }
</style>
