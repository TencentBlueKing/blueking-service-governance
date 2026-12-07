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
    :quick-close="false"
    render-directive="if"
    :title="copy.title"
    :width="640"
    @shown="handleShown"
  >
    <div class="text-[14px] bkms-text-body">
      {{ $t('空间：{0}', [workspaceName || workspaceId || '--'])
      }}<span
        v-if="workspaceName && workspaceId"
        class="bkms-text-secondary"
        >（{{ workspaceId }}）</span
      >
    </div>
    <Alert
      class="mt-[12px]"
      :theme="copy.alertTheme"
      :title="copy.notice"
    />

    <div class="mt-[20px]">
      <div class="text-[14px] bkms-text-title font-bold">
        {{ copy.section }}
      </div>
      <div
        v-if="rows.length"
        class="mt-[4px] text-[12px] bkms-text-secondary"
      >
        {{ copy.sectionTip }}
      </div>

      <Loading
        class="mt-[12px] min-h-[72px]"
        :loading="loading"
      >
        <div
          v-if="loadFailed"
          :class="EMPTY_STATE_CLASS"
        >
          {{ $t('关联项目加载失败') }}
          <Button
            class="ml-[8px]"
            text
            theme="primary"
            @click="() => loadProjects()"
          >
            {{ $t('重试') }}
          </Button>
        </div>
        <div
          v-else-if="!loading && !rows.length && !readyNote"
          :class="EMPTY_STATE_CLASS"
        >
          {{ copy.empty }}
        </div>
        <ul
          v-else-if="rows.length"
          class="mt-[12px] border border-solid bkms-line-default rounded-bkms-control"
        >
          <li
            v-for="row in rows"
            :key="row.system"
            class="flex items-start px-[16px] py-[12px] transition-colors [&:not(:last-child)]:border-b [&:not(:last-child)]:border-solid [&:not(:last-child)]:border-b-bkms-neutral-6"
            :class="
              isDisableAction
                ? [row.selectable ? 'cursor-pointer' : 'cursor-not-allowed', row.selectable && 'hover:bkms-bg-hover']
                : ''
            "
            @click="isDisableAction && row.selectable && handleToggle(row.system, !row.checked)"
          >
            <span
              v-if="isDisableAction"
              class="mr-[12px] h-[22px] flex items-center"
              @click.stop
            >
              <Checkbox
                :disabled="!row.selectable"
                :model-value="row.checked"
                @change="(checked: boolean) => handleToggle(row.system, checked)"
              />
            </span>
            <div class="flex-1 min-w-0">
              <div class="flex items-center leading-[22px]">
                <span
                  class="shrink-0 text-[14px]"
                  :class="!isDisableAction || row.selectable ? 'bkms-text-title' : 'bkms-text-secondary'"
                >
                  {{ systemLabels[row.system] }}
                </span>
                <Tag
                  class="ml-[8px] shrink-0"
                  size="small"
                  :theme="row.origin === 'created' ? 'info' : undefined"
                >
                  {{ row.origin === 'created' ? $t('随空间创建') : $t('绑定的已有项目') }}
                </Tag>
                <span
                  v-if="row.state === 'Disabled'"
                  class="ml-[12px] shrink-0 inline-flex items-center text-[12px] bkms-text-secondary"
                >
                  <i class="mr-[4px] w-[6px] h-[6px] rounded-bkms-full bg-bkms-navy-5"></i>
                  {{ $t('已停用') }}
                </span>
              </div>
              <div class="mt-[2px] flex min-w-0 leading-[20px]">
                <span
                  class="inline-flex items-center max-w-full min-w-0 text-[12px]"
                  :class="
                    row.state === 'Disabled'
                      ? 'bkms-text-secondary'
                      : 'bkms-text-body hover:bkms-text-brand cursor-pointer'
                  "
                  @click.stop="row.state !== 'Disabled' && row.id && handleToLink(SYSTEM_LINK[row.system], row.id)"
                >
                  <span class="truncate">{{ row.name || row.id }}</span>
                  <Share
                    v-if="row.state !== 'Disabled'"
                    class="ml-[4px] shrink-0 bkms-text-brand"
                  />
                </span>
              </div>
              <div
                v-if="row.hint"
                class="mt-[2px] text-[12px] leading-[20px]"
                :class="row.isBlocked ? 'text-bkms-warning-1' : 'bkms-text-secondary'"
              >
                {{ row.hint }}
              </div>
              <div
                v-if="row.cleanupWarning"
                class="mt-[4px] flex items-start rounded-bkms-control bkms-bg-page px-[12px] py-[8px] text-[12px] leading-[20px]"
              >
                <Warn
                  class="mr-[4px] mt-[3px] shrink-0"
                  fill="var(--bkms-warning-1)"
                  height="14px"
                  width="14px"
                />
                <i18n-t
                  keypath="停用项目后，系统将定期清理已停用项目下{0}。请备份{1}数据后再停用！"
                  tag="span"
                >
                  <span class="font-bold text-bkms-danger-2">{{ $t('流水线产生的构建日志、制品、报告') }}</span>
                  <span class="font-bold text-bkms-danger-2">{{ $t('需要的') }}</span>
                </i18n-t>
              </div>
            </div>
          </li>
        </ul>
        <div
          v-if="!loading && !loadFailed && readyNote"
          class="mt-[8px] text-[12px] leading-[20px] bkms-text-secondary"
        >
          {{ readyNote }}
        </div>
      </Loading>
    </div>

    <template #footer>
      <Button
        :disabled="loading || loadFailed || (action === 'disableLinked' && !selected.length)"
        :loading="submitting"
        :theme="isDisableAction ? 'danger' : 'primary'"
        @click="handleSubmit"
      >
        {{ confirmText }}
      </Button>
      <Button
        class="ml-[8px]"
        :disabled="submitting"
        @click="isShow = false"
      >
        {{ $t('取消') }}
      </Button>
    </template>
  </Dialog>
</template>

<script setup lang="ts">
  import { computed, h, ref } from 'vue';

  import { Alert, Button, Checkbox, Dialog, InfoBox, Loading, Message, Tag } from 'bkui-vue';
  import { Share, Warn } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { WorkspaceService } from '~/api/modules/v1/workspace';
  import { showApiErrorMessage } from '~/common/util';
  import useToLink from '~/composables/use-to-link';

  import {
    type LinkedSystem,
    type LinkedSystemResource,
    type LinkedSystemResultItem,
    buildLinkedSystemRows,
    getDefaultSelectedLinkedSystems,
    getFailReasonTexts,
    getSystemLabels,
    isLinkedSystem,
    isLinkedSystemFailReason,
    normalizeLinkedSystemResources,
    preserveSelectedLinkedSystems,
    shouldRefreshLinkedResourcesAfterDisableError,
    SYSTEM_LINK,
  } from './linked-system';
  import WorkspaceLinkedSystemResult from './workspace-linked-system-result.vue';

  import type { LinkedSystemResResultOutputObj } from '~/@types/v1/workspace';

  interface Emits {
    (e: 'done', state: 'Disabled' | 'Ready'): void;
  }

  type EnableError = { error?: { code?: string; details?: EnableErrorDetail[] } };
  type EnableErrorDetail = {
    code?: string;
    extras?: Record<string, string>;
    message?: string;
    module?: string;
  };
  type LinkedSystemResult = LinkedSystemResultItem;
  interface Props {
    /** state：切换空间状态；stopLinked：空间已停用，只补停关联项目 */
    mode?: 'state' | 'stopLinked';
    workspace?: { displayName?: string; id?: string; state?: string };
  }

  type WorkspaceStateAction = 'disableLinked' | 'disableWorkspace' | 'enableWorkspace';

  const props = withDefaults(defineProps<Props>(), { mode: 'state', workspace: undefined });
  const emit = defineEmits<Emits>();
  const isShow = defineModel<boolean>('isShow', { default: false });

  const { t } = useI18n();
  const { handleToLink } = useToLink();

  const systemLabels = computed(() => getSystemLabels(t));
  const unknownHint = computed(() => getFailReasonTexts(t).unknown);
  const EMPTY_STATE_CLASS =
    'mt-[12px] flex items-center justify-center h-[72px] text-[12px] bkms-text-secondary bkms-bg-subtle';

  const action = computed<WorkspaceStateAction>(() => {
    if (props.mode === 'stopLinked') return 'disableLinked';
    return props.workspace?.state === 'Disabled' ? 'enableWorkspace' : 'disableWorkspace';
  });
  const isDisableAction = computed(() => action.value !== 'enableWorkspace');
  const workspaceName = computed(() => props.workspace?.displayName || '');
  const workspaceId = computed(() => props.workspace?.id || '');

  const copy = computed(() => {
    const copies: Record<
      WorkspaceStateAction,
      {
        alertTheme: 'info' | 'warning';
        empty: string;
        notice: string;
        section: string;
        sectionTip: string;
        title: string;
      }
    > = {
      disableLinked: {
        title: t('停用关联项目'),
        alertTheme: 'info',
        notice: t('空间已停用。关联已停用的项目不可用，启用空间时一并启用。'),
        section: t('关联项目'),
        sectionTip: t('随空间创建的项目已默认勾选，绑定的已有项目请确认没有其他团队在用。'),
        empty: t('该空间没有关联项目'),
      },
      disableWorkspace: {
        title: t('确认停用空间？'),
        alertTheme: 'warning',
        notice: t('停用后将无法使用，请谨慎操作！'),
        section: t('同时停用关联项目'),
        sectionTip: t('随空间创建的已默认勾选。绑定的已有项目请确认没有其他团队在用，未勾选的保持启用。'),
        empty: t('该空间没有关联项目，只停用空间'),
      },
      enableWorkspace: {
        title: t('确认启用空间？'),
        alertTheme: 'info',
        notice: t('启用后将恢复该空间的所有功能'),
        section: t('将同时启用以下关联项目'),
        sectionTip: t('空间依赖这些项目，全部启用成功后空间才会启用。'),
        empty: t('该空间没有关联项目，只启用空间'),
      },
    };
    return copies[action.value];
  });

  const loading = ref(false);
  const loadFailed = ref(false);
  const submitting = ref(false);
  const projects = ref<LinkedSystemResource[]>([]);
  const selected = ref<LinkedSystem[]>([]);

  const rows = computed(() =>
    buildLinkedSystemRows(projects.value, {
      isDisable: isDisableAction.value,
      selected: selected.value,
      t,
      unknownStateHint: unknownHint.value,
    }),
  );

  // 启用时不逐行列出已启用项目，只用一句话交代。
  const readyNote = computed(() => {
    if (isDisableAction.value) return '';
    const names = projects.value.filter(item => item.state === 'Ready').map(item => systemLabels.value[item.system]);
    return names.length ? t('{0}已在启用中，无需处理', [names.join('、')]) : '';
  });

  // 启用必须带上全部待启用关联项目；停用只提交勾选。
  const submitSystems = computed(() =>
    action.value === 'enableWorkspace' ? rows.value.map(row => row.system) : selected.value,
  );

  const confirmText = computed(() => {
    const count = submitSystems.value.length;
    if (action.value === 'disableLinked') return count ? t('停用 {0} 个项目', [count]) : t('停用');
    if (action.value === 'disableWorkspace') {
      return count ? t('停用空间和 {0} 个项目', [count]) : t('只停用空间');
    }
    return count ? t('启用空间和 {0} 个项目', [count]) : t('只启用空间');
  });

  // 启用失败详情只含失败项；结果弹窗按 failuresOnly 展示，避免「启用成功：0」失真。
  function getEnableFailureResults(error: unknown): LinkedSystemResult[] {
    const details = (error as EnableError)?.error?.details || [];
    return details.flatMap(detail => {
      const system = isLinkedSystem(detail.module) ? detail.module : undefined;
      if (!system) return [];
      const extras = detail.extras || {};
      return [
        {
          system,
          id: extras.id,
          name: extras.name,
          success: false,
          reason: isLinkedSystemFailReason(extras.reason) ? extras.reason : 'unknown',
          detail: detail.message,
          requestID: extras.requestID,
        },
      ];
    });
  }

  function getSuccessMessage(current: WorkspaceStateAction, count: number): string {
    if (current === 'disableLinked') return t('{0} 个关联项目已停用', [count]);
    if (current === 'disableWorkspace') {
      return count ? t('空间已停用，{0} 个关联项目已一起停用', [count]) : t('空间已停用');
    }
    return count ? t('空间已启用，{0} 个关联项目已一起启用', [count]) : t('空间已启用');
  }

  function handleShown() {
    projects.value = [];
    selected.value = [];
    loadProjects();
  }

  async function handleSubmit() {
    if (!props.workspace?.id || loadFailed.value) return;
    const current = action.value;
    const targetState = current === 'enableWorkspace' ? 'Ready' : 'Disabled';
    const systems = submitSystems.value;
    const count = systems.length;
    submitting.value = true;
    try {
      // 停用接口即使单个平台失败也返回 200；启用接口任一资源失败则直接返回错误。
      let results: LinkedSystemResult[] = [];
      if (current === 'disableLinked') {
        const res = await WorkspaceService.disableWorkspaceLinkedSystemRes({
          workspaceID: props.workspace.id,
          linkedSystemResources: systems,
        });
        results = normalizeResults(res?.linkedSystemResources);
      } else {
        const res = await WorkspaceService.setWorkspaceState(
          {
            workspaceID: props.workspace.id,
            state: targetState,
            ...(targetState === 'Disabled' ? { linkedSystemResources: systems } : {}),
          },
          { interceptorErr: targetState !== 'Ready', needStatus: true },
        );
        results = normalizeResults(res?.linkedSystemResources);
      }

      isShow.value = false;
      if (results.some(item => !item.success)) {
        showResults(results, targetState);
      } else {
        Message({ theme: 'success', message: getSuccessMessage(current, count) });
      }
      emit('done', targetState);
    } catch (error) {
      if (targetState === 'Ready') {
        const results = getEnableFailureResults(error);
        // 平台权限、不存在、不可用等启用失败都通过 error.details 返回，HTTP 状态可能是 400 或 500。
        if (results.length) {
          isShow.value = false;
          showResults(results, targetState, { summaryMode: 'failuresOnly' });
        } else {
          showApiErrorMessage(error);
        }
      } else if (shouldRefreshLinkedResourcesAfterDisableError(error)) {
        // 占用检查以服务端为准；拦截器已提示，这里刷新列表同步 inUse，并保留仍可选的勾选。
        await loadProjects({ preserveSelection: true });
      } else {
        console.error(error);
      }
    } finally {
      submitting.value = false;
    }
  }

  function handleToggle(system: LinkedSystem, checked: boolean) {
    selected.value = checked ? [...selected.value, system] : selected.value.filter(item => item !== system);
  }

  async function loadProjects(options: { preserveSelection?: boolean } = {}) {
    if (!props.workspace?.id) return;
    loading.value = true;
    loadFailed.value = false;
    const previousSelected = selected.value;
    try {
      const resources = await WorkspaceService.listWorkspaceLinkedSystemRes(
        { workspaceID: props.workspace.id },
        { interceptorErr: false },
      );
      projects.value = normalizeLinkedSystemResources(resources);
      selected.value = options.preserveSelection
        ? preserveSelectedLinkedSystems(rows.value, previousSelected)
        : getDefaultSelectedLinkedSystems(rows.value, isDisableAction.value);
    } catch (error) {
      console.error(error);
      projects.value = [];
      selected.value = [];
      loadFailed.value = true;
    } finally {
      loading.value = false;
    }
  }

  function normalizeResults(results: LinkedSystemResResultOutputObj[] = []): LinkedSystemResult[] {
    return results.flatMap(item => {
      if (!isLinkedSystem(item.system)) return [];
      return [
        {
          ...item,
          reason: isLinkedSystemFailReason(item.reason) ? item.reason : undefined,
          system: item.system,
        },
      ];
    });
  }

  function showResults(
    results: LinkedSystemResult[],
    targetState: 'Disabled' | 'Ready',
    options: { summaryMode?: 'failuresOnly' | 'full' } = {},
  ) {
    // 启用时任一项目失败，空间保持停用；停用时空间照常停用，失败项目保持启用
    const enableFailed = targetState === 'Ready';
    const failedCount = results.filter(item => !item.success).length;
    // 停用空间或补停时，标题统一说明未停用成功的关联项目数量。
    const title = enableFailed
      ? t('空间启用失败')
      : failedCount
        ? t('{0} 个关联项目没有停用', [failedCount])
        : t('空间停用成功');
    const box = InfoBox({
      type: enableFailed ? 'danger' : 'warning',
      title,
      width: 480,
      headerAlign: 'center',
      contentAlign: 'left',
      footerAlign: 'center',
      content: () =>
        h(WorkspaceLinkedSystemResult, {
          results,
          isEnableAction: enableFailed,
          summaryMode: options.summaryMode || 'full',
          translate: t,
          onOpenLink: (system: LinkedSystem, id: string) => handleToLink(SYSTEM_LINK[system], id),
        }),
      footer: () => h(Button, { theme: 'primary', onClick: () => box.hide() }, () => t('知道了')),
    });
  }
</script>
