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
    v-model:is-show="isShow"
    render-directive="if"
    :title="isAttach ? $t('接入集群') : $t('更换集群的 Token')"
    :width="isAttach ? 640 : 600"
  >
    <Form form-type="vertical">
      <Form.FormItem
        v-if="isAttach"
        :label="$t('集群')"
        required
      >
        <ClusterSelector
          class="w-full"
          :diabled-list="registeredIDs"
          :list="candidateGroups"
          :loading="candidatesLoading"
          multiple
          multiple-mode="tag"
          :placeholder="$t('请选择')"
          :project-code="projectCode"
          :project-i-d="projectId"
          :project-name="projectName"
          :value="clusterIDs"
          @update:value="clusterIDs = $event"
        >
          <template #option="{ item }">
            <span class="flex min-w-0 flex-1 items-center justify-between gap-[6px]">
              <span class="truncate">{{ item.name }}</span>
              <Tag
                v-if="registeredIDs.includes(item.id)"
                size="small"
              >
                {{ $t('已接入') }}
              </Tag>
            </span>
          </template>
        </ClusterSelector>
        <div class="mt-[4px] text-[12px] leading-[20px] bkms-text-secondary">
          {{ $t('从容器项目 {0} 的集群中选择，可以多选', [projectName || projectCode]) }}
        </div>
      </Form.FormItem>
      <div
        v-else
        class="mb-[16px] flex items-center gap-[8px] text-[14px] bkms-text-body"
      >
        <span>{{ $t('集群') }}：</span>
        <span>{{ cluster?.clusterName }}</span>
        <span class="text-[12px] bkms-text-secondary">{{ cluster?.clusterID }}</span>
      </div>
      <Form.FormItem
        :label="isAttach ? $t('集群 Token') : undefined"
        :required="isAttach"
      >
        <Input
          v-if="!tokens.length"
          v-model="newToken"
          :placeholder="$t('请输入')"
        />
        <Select
          v-else
          ref="tokenSelect"
          v-model="selectedTokenID"
          class="w-full"
          :clearable="false"
          display-key="masked"
          :filterable="false"
          id-key="id"
          :list="tokenOptions"
          @toggle="handleTokenSelectToggle"
        >
          <template #trigger>
            <button
              :aria-expanded="tokenSelectOpen"
              :aria-label="$t('集群 Token')"
              class="flex h-[32px] w-full cursor-pointer items-center gap-[4px] border border-solid rounded-bkms-field bkms-bg-card bkms-text-body px-[10px] text-left text-[14px] hover:bkms-line-hover"
              :class="tokenSelectOpen ? 'bkms-line-active' : 'bkms-line-input'"
              type="button"
            >
              <span
                v-if="selectedToken"
                class="truncate"
                >{{ selectedToken.masked }}</span
              >
              <span
                v-else
                class="bkms-text-disabled"
                >{{ $t('请选择 Token') }}</span
              >
              <Tag
                v-if="selectedToken?.isDefault"
                size="small"
                theme="info"
              >
                {{ $t('默认') }}
              </Tag>
              <AngleDown
                class="ml-auto shrink-0 text-[16px] bkms-text-secondary"
                :class="{ 'rotate-180': tokenSelectOpen }"
              />
            </button>
          </template>
          <template #optionRender="{ item }">
            <span class="flex items-center gap-[4px]">
              <span class="truncate">{{ item.masked }}</span>
              <Tag
                v-if="item.isDefault"
                size="small"
                theme="info"
              >
                {{ $t('默认') }}
              </Tag>
            </span>
          </template>
          <template #extension>
            <SelectBottomAction>
              <SelectBottomActionItem
                v-if="draftToken === null"
                @click="openTokenDraft"
              >
                <template #create>{{ $t('新建 Token') }}</template>
              </SelectBottomActionItem>
              <div
                v-else
                class="flex w-full items-center gap-[4px] px-[12px]"
                @keydown.esc.prevent="draftToken = null"
                @keydown.stop
              >
                <Form
                  ref="draftForm"
                  class="token-draft-form min-w-0 flex-1"
                  :model="draftModel"
                >
                  <Form.FormItem
                    error-display-type="tooltips"
                    property="token"
                    :rules="draftRules"
                  >
                    <Input
                      ref="draftInput"
                      :model-value="draftToken ?? ''"
                      :placeholder="$t('请输入')"
                      @enter="useTokenDraftEnter"
                      @update:model-value="draftToken = $event"
                    />
                  </Form.FormItem>
                </Form>
                <button
                  :aria-label="$t('确定')"
                  class="flex h-[24px] w-[24px] shrink-0 cursor-pointer items-center justify-center text-bkms-success-2 hover:text-bkms-success-1"
                  type="button"
                  @click="useTokenDraft"
                >
                  <Done
                    fill="currentColor"
                    :height="24"
                    :width="24"
                  />
                </button>
                <button
                  :aria-label="$t('取消')"
                  class="flex h-[24px] w-[24px] shrink-0 cursor-pointer items-center justify-center text-bkms-neutral-3 hover:text-bkms-neutral-2"
                  type="button"
                  @click="draftToken = null"
                >
                  <Error
                    fill="currentColor"
                    :height="18"
                    :width="18"
                  />
                </button>
              </div>
            </SelectBottomAction>
          </template>
        </Select>
      </Form.FormItem>
    </Form>
    <template #footer>
      <Button
        :disabled="!canSubmit"
        :loading="loading"
        theme="primary"
        @click="submit"
      >
        {{ isAttach ? $t('接入') : $t('保存') }}
      </Button>
      <Button
        class="ml-[8px]"
        @click="isShow = false"
      >
        {{ $t('取消') }}
      </Button>
    </template>
  </Dialog>
</template>

<script setup lang="ts">
  import { computed, nextTick, ref, watch } from 'vue';

  import { Button, Dialog, Form, Input, Select, Tag } from 'bkui-vue';
  import { AngleDown, Done, Error } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import ClusterSelector from '~/components/cluster-selector/cluster-selector.vue';
  import { groupClusterOptions, toClusterSelectorItem } from '~/components/cluster-selector/use-cluster-selector';
  import useImeEnterGuard from '~/composables/use-ime-enter';

  import type { ClusterTokenOutput } from '~/@types/v1/cluster-tokens';
  import type {
    ClusterCandidateOutput,
    TokenRefInput,
    WorkspaceClusterCreateInput,
    WorkspaceClusterOutput,
  } from '~/@types/v1/workspace-clusters';

  const props = defineProps<{
    candidates: ClusterCandidateOutput[];
    candidatesLoading?: boolean;
    cluster?: WorkspaceClusterOutput;
    loading?: boolean;
    mode: 'attach' | 'switch';
    projectCode?: string;
    projectId?: string;
    projectName?: string;
    tokens: ClusterTokenOutput[];
  }>();

  const emit = defineEmits<{
    attach: [payload: WorkspaceClusterCreateInput];
    switch: [payload: TokenRefInput];
  }>();

  const { t } = useI18n();
  const isShow = defineModel<boolean>('isShow', { required: true });
  const isAttach = computed(() => props.mode === 'attach');
  const clusterIDs = ref<string[]>([]);
  const newToken = ref('');
  const draftToken = ref<null | string>(null);
  const draftForm = ref<InstanceType<typeof Form>>();
  const draftInput = ref<InstanceType<typeof Input>>();
  const draftModel = computed(() => ({ token: draftToken.value ?? '' }));
  const draftRules = computed(() => [
    {
      message: t('必填项'),
      trigger: 'change',
      validator: (value: string) => value.trim() !== '',
    },
  ]);
  const tokenSelect = ref<InstanceType<typeof Select>>();
  const tokenSelectOpen = ref(false);
  // 尚未提交的新 Token 在下拉列表中只用这个本地标识和脱敏值表示。
  const NEW_TOKEN_ID = 'new-token';
  const chosenTokenID = ref<string>();

  const candidateItems = computed(() =>
    props.candidates.map(candidate => ({
      ...toClusterSelectorItem(candidate),
      name: `${candidate.clusterName} (${candidate.clusterID})`,
      registered: candidate.registered,
    })),
  );
  const candidateGroups = computed(() => groupClusterOptions(candidateItems.value, t));
  const registeredIDs = computed(() => candidateItems.value.filter(item => item.registered).map(item => item.id));

  const currentTokenID = computed(() => props.cluster?.token?.id);
  const selectedTokenID = computed({
    get: () =>
      chosenTokenID.value ?? (isAttach.value ? props.tokens.find(token => token.isDefault)?.id : currentTokenID.value),
    set: (value: string | undefined) => {
      chosenTokenID.value = value;
    },
  });
  const tokenOptions = computed(() =>
    newToken.value ? [...props.tokens, { id: NEW_TOKEN_ID, masked: maskNewToken(newToken.value) }] : props.tokens,
  );
  const selectedToken = computed(() => tokenOptions.value.find(token => token.id === selectedTokenID.value));
  const tokenReference = computed<TokenRefInput | undefined>(() => {
    if (!props.tokens.length || selectedTokenID.value === NEW_TOKEN_ID) {
      return newToken.value ? { token: newToken.value } : undefined;
    }
    return selectedTokenID.value ? { tokenID: selectedTokenID.value } : undefined;
  });
  // 更换时 Token 没有变化不能保存。
  const canSubmit = computed(() => {
    if (!tokenReference.value) return false;
    return isAttach.value
      ? !!clusterIDs.value.length
      : Boolean(tokenReference.value.token || tokenReference.value.tokenID !== currentTokenID.value);
  });

  // 弹窗组件不销毁，关闭时清掉上一次的选择。
  watch(isShow, visible => {
    if (visible) return;
    clusterIDs.value = [];
    chosenTokenID.value = undefined;
    newToken.value = '';
    draftToken.value = null;
    tokenSelectOpen.value = false;
  });

  function handleTokenSelectToggle(open: boolean) {
    tokenSelectOpen.value = open;
    // 收起下拉时放弃未确认的新 Token。
    if (!open) draftToken.value = null;
  }

  function maskNewToken(token: string) {
    const suffix = token.length > 4 ? token.slice(-4) : '';
    const prefix = token.length >= 12 ? token.slice(0, 4) : '';
    return `${prefix}****${suffix}`;
  }

  function openTokenDraft() {
    draftToken.value = '';
    nextTick(() => draftInput.value?.focus());
  }

  function submit() {
    const token = tokenReference.value;
    if (!canSubmit.value || !token) return;
    if (isAttach.value) {
      emit('attach', { clusterIDs: clusterIDs.value, ...token });
    } else {
      emit('switch', token);
    }
  }

  async function useTokenDraft() {
    try {
      await draftForm.value?.validate();
    } catch {
      return;
    }
    const token = draftToken.value?.trim();
    if (!token) return;
    newToken.value = token;
    selectedTokenID.value = NEW_TOKEN_ID;
    draftToken.value = null;
    tokenSelect.value?.hidePopover();
  }
  const useTokenDraftEnter = useImeEnterGuard(useTokenDraft);
</script>

<style scoped>
  .token-draft-form :deep(.bk-form-item) {
    margin-bottom: 0;
  }
</style>
