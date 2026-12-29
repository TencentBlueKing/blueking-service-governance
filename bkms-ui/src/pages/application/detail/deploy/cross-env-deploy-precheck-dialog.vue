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
    :width="problemRows.length > 1 ? 1000 : 700"
  >
    <template #header>
      <div class="flex min-w-0 flex-wrap items-baseline gap-x-[12px] gap-y-[4px] pr-[24px]">
        <!-- 重新预检会清空上轮结果，等待期间不能将暂时为空的问题列表展示为通过。 -->
        <span class="text-[20px] leading-[28px] bkms-text-title">{{
          busy
            ? $t('预检中...')
            : problemRows.length > 1
              ? $t('部署预检发现 {0} 个环境存在问题', [problemRows.length])
              : $t('部署预检发现 {0} 类问题', [problemCount])
        }}</span>
        <span
          v-if="targetCount > 1 && !busy"
          class="text-[12px] font-normal leading-[20px] bkms-text-secondary"
        >
          {{ $t('共检查 {0} 个环境', [targetCount]) }}
          <template v-if="blockedRows.length">
            ·
            <i18n-t
              keypath="阻断 {0} 个"
              tag="span"
            >
              <span class="text-bkms-danger-2">{{ blockedRows.length }}</span>
            </i18n-t>
          </template>
          <template v-if="warningRows.length">
            ·
            <i18n-t
              keypath="警告 {0} 个"
              tag="span"
            >
              <span class="text-bkms-warning-2">{{ warningRows.length }}</span>
            </i18n-t>
          </template>
          <template v-if="targetCount > problemRows.length">
            ·
            <i18n-t
              keypath="通过 {0} 个"
              tag="span"
            >
              <span class="text-bkms-success-2">{{ targetCount - problemRows.length }}</span>
            </i18n-t>
          </template>
        </span>
      </div>
    </template>
    <div
      class="precheck-panel flex overflow-hidden"
      :class="{ 'is-multi rounded-bkms-overlay border bkms-line-default': problemRows.length > 1 }"
    >
      <div
        v-if="problemRows.length > 1"
        class="min-h-0 w-[232px] shrink-0 overflow-y-auto border-r bkms-line-default bkms-bg-page"
      >
        <template
          v-for="group in groups"
          :key="group.label"
        >
          <div
            v-if="group.rows.length"
            class="px-[12px] py-[8px] text-[12px] leading-[20px] bkms-text-secondary"
            :class="{ 'mt-[8px]': !group.blocked && blockedRows.length }"
          >
            {{ group.label }}
          </div>
          <button
            v-for="row in group.rows"
            :key="row.env.name"
            class="precheck-env-row mx-[8px] box-border flex h-[40px] w-[calc(100%-16px)] cursor-pointer items-center gap-[8px] rounded-bkms-menu px-[8px] text-left text-[12px] leading-[20px]"
            :class="
              activeName === row.env.name
                ? 'is-active bkms-text-brand font-bold'
                : 'bkms-text-body hover:bg-bkms-neutral-6'
            "
            @click="activeName = row.env.name || ''"
          >
            <i
              class="bkms-icon shrink-0 text-[14px]"
              :class="
                group.blocked
                  ? 'bkms-icon-close-circle-shape text-bkms-danger-2'
                  : 'bkms-icon-triangle-warning text-bkms-warning-2'
              "
            />
            <span class="flex min-w-0 flex-1 items-center gap-[6px]">
              <span class="truncate">{{ row.env.displayName || row.env.name }}</span>
              <!-- bkui Tag 默认阻止点击冒泡，让点击直接落到外层按钮 -->
              <Tag
                :class="['pointer-events-none shrink-0', envTypeTagClassMap[row.env.type || '']]"
                size="small"
                >{{ envTypeMap[row.env.type || '']?.name }}</Tag
              >
            </span>
            <span
              class="shrink-0 rounded-bkms-tag px-[6px] font-normal leading-[18px]"
              :class="group.blocked ? 'bkms-bg-danger text-bkms-danger-2' : 'bkms-bg-warning-soft text-bkms-warning-2'"
              >{{ rowProblemCount(row) }}</span
            >
          </button>
        </template>
      </div>
      <div
        class="min-h-0 min-w-0 flex-1 overflow-y-auto"
        :class="{ 'p-[16px]': problemRows.length > 1 }"
      >
        <template v-if="activeRow">
          <div
            class="mb-[16px] flex items-center justify-between gap-[8px]"
            :class="{ 'bkms-bg-page px-[12px] py-[8px]': problemRows.length === 1 }"
          >
            <div class="flex min-w-0 items-center gap-[6px] text-[12px]">
              <span
                v-if="problemRows.length === 1"
                class="bkms-text-secondary"
                >{{ $t('目标环境') }}：</span
              >
              <i
                class="bkms-icon shrink-0 text-[14px]"
                :class="
                  activeIsBlocked
                    ? 'bkms-icon-close-circle-shape text-bkms-danger-2'
                    : 'bkms-icon-triangle-warning text-bkms-warning-2'
                "
              />
              <span class="truncate text-[14px] font-bold leading-[22px] bkms-text-title">{{
                activeRow.env.displayName || activeRow.env.name
              }}</span>
              <Tag
                :class="['shrink-0', envTypeTagClassMap[activeRow.env.type || '']]"
                size="small"
              >
                {{ envTypeMap[activeRow.env.type || '']?.name }}
              </Tag>
              <Tag
                v-if="activeRow.env.kind === 'feature'"
                class="shrink-0"
                size="small"
                >{{ $t('特性') }}</Tag
              >
            </div>
            <Button
              v-if="activeIsBlocked"
              class="precheck-remove-env shrink-0"
              :disabled="busy"
              text
              theme="primary"
              @click="emit('remove', [activeName])"
            >
              {{ $t('从本次部署移除') }}
            </Button>
          </div>
          <Alert
            v-if="activeRow.error || activeRow.check?.error?.message"
            class="mb-[16px]"
            :closable="false"
            theme="danger"
          >
            {{ activeRow.error || activeRow.check?.error?.message }}
          </Alert>
          <section
            v-for="mismatch in activeRow.mismatches"
            :key="mismatch.key"
            class="mb-[16px] rounded-bkms-overlay border border-bkms-danger-4"
          >
            <button
              :aria-expanded="!collapsed[mismatch.key]"
              class="flex w-full items-center justify-between gap-[8px] bkms-bg-danger px-[12px] py-[8px] text-left text-[12px] font-bold leading-[20px] text-bkms-danger-2"
              :class="collapsed[mismatch.key] ? 'rounded-bkms-overlay' : 'rounded-t-bkms-overlay'"
              @click="toggle(mismatch.key)"
            >
              <span class="flex items-center gap-[8px]">
                <i class="bkms-icon bkms-icon-close-circle-shape shrink-0" />
                <span>{{ $t('联邦集群资源规格不一致') }} · {{ mismatch.key === 'cpu' ? 'CPU' : $t('内存') }}</span>
              </span>
              <AngleDown
                class="precheck-card-arrow shrink-0 text-[22px] transition-transform duration-200"
                :class="{ '-rotate-90': collapsed[mismatch.key] }"
              />
            </button>
            <div
              v-show="!collapsed[mismatch.key]"
              class="rounded-b-bkms-overlay border-t border-bkms-danger-4 bkms-bg-danger-soft px-[12px] py-[8px] text-[12px] leading-[20px] bkms-text-body"
            >
              <p>
                {{ $t('当前环境已绑定联邦集群。联邦集群要求 CPU、内存的 Requests 与 Limits 必须一致，否则无法部署。') }}
              </p>
              <p class="my-[8px]">
                <Button
                  text
                  theme="primary"
                  @click="goResourceConfig"
                  >{{ $t('应用配置') }} / {{ $t('部署配置') }}</Button
                >
              </p>
              <Table
                class="precheck-table"
                :data="[mismatch]"
              >
                <TableColumn
                  field="requests"
                  label="Requests"
                />
                <TableColumn
                  field="limits"
                  label="Limits"
                />
              </Table>
            </div>
          </section>
          <section
            v-if="activeRow.config.missingRequiredClusterAddons?.length"
            class="mb-[16px] rounded-bkms-overlay border border-bkms-danger-4"
          >
            <button
              :aria-expanded="!collapsed.addons"
              class="flex w-full items-center justify-between gap-[8px] bkms-bg-danger px-[12px] py-[8px] text-left text-[12px] leading-[20px] text-bkms-danger-2"
              :class="collapsed.addons ? 'rounded-bkms-overlay' : 'rounded-t-bkms-overlay'"
              @click="toggle('addons')"
            >
              <span class="flex items-center gap-[8px]">
                <i class="bkms-icon bkms-icon-close-circle-shape" />
                <strong>{{ $t('缺少必选集群组件') }}</strong>
                <Tag
                  class="pointer-events-none shrink-0"
                  size="small"
                  theme="danger"
                  type="filled"
                  >{{ $t('{0} 个组件', [activeRow.config.missingRequiredClusterAddons.length]) }}</Tag
                >
              </span>
              <AngleDown
                class="precheck-card-arrow shrink-0 text-[22px] transition-transform duration-200"
                :class="{ '-rotate-90': collapsed.addons }"
              />
            </button>
            <div
              v-show="!collapsed.addons"
              class="rounded-b-bkms-overlay border-t border-bkms-danger-4 bkms-bg-danger-soft px-[12px] py-[8px] text-[12px] leading-[20px] bkms-text-body"
            >
              <p>{{ $t('以下必选集群组件在目标环境所在集群中尚未安装，缺失时应用无法正常部署。') }}</p>
              <i18n-t
                class="mb-[8px]"
                keypath="建议前往 {0} 安装组件后再部署。"
                tag="p"
              >
                <span
                  class="cursor-pointer bkms-text-brand"
                  @click="goEnvironment('basicInfo')"
                  >「{{ $t('环境管理') }} / {{ $t('集群组件') }}」</span
                >
              </i18n-t>
              <div class="flex flex-wrap gap-[8px]">
                <span
                  v-for="addon in activeRow.config.missingRequiredClusterAddons"
                  :key="addon.name"
                  class="inline-flex h-[22px] items-center rounded-bkms-tag bg-bkms-neutral-6 px-[12px] text-[12px] leading-[20px] bkms-text-body"
                  >{{ addon.displayName || addon.name }}</span
                >
              </div>
            </div>
          </section>
          <section
            v-if="activeRow.config.unsupportedComponents?.length"
            class="mb-[16px] rounded-bkms-overlay border border-bkms-danger-4"
          >
            <button
              :aria-expanded="!collapsed.components"
              class="flex w-full items-center justify-between gap-[8px] bkms-bg-danger px-[12px] py-[8px] text-left text-[12px] leading-[20px] text-bkms-danger-2"
              :class="collapsed.components ? 'rounded-bkms-overlay' : 'rounded-t-bkms-overlay'"
              @click="toggle('components')"
            >
              <span class="flex items-center gap-[8px]">
                <i class="bkms-icon bkms-icon-close-circle-shape" />
                <strong>{{ $t('沿用来源环境不支持组件') }}</strong>
                <Tag
                  class="pointer-events-none shrink-0"
                  size="small"
                  theme="danger"
                  type="filled"
                  >{{ $t('{0} 个组件', [activeRow.config.unsupportedComponents.length]) }}</Tag
                >
              </span>
              <AngleDown
                class="precheck-card-arrow shrink-0 text-[22px] transition-transform duration-200"
                :class="{ '-rotate-90': collapsed.components }"
              />
            </button>
            <div
              v-show="!collapsed.components"
              class="rounded-b-bkms-overlay border-t border-bkms-danger-4 bkms-bg-danger-soft px-[12px] py-[8px] text-[12px] leading-[20px] bkms-text-body"
            >
              <p>{{ $t('这些组件会部署到来源环境的命名空间，影响来源环境。') }}</p>
              <i18n-t
                class="mb-[8px]"
                keypath="建议前往 {0} 确认是否都需要；仍要使用时，前往 {1} 选择「独立创建」。"
                tag="p"
              >
                <span
                  class="cursor-pointer bkms-text-brand"
                  @click="goComponentConfig"
                  >「{{ $t('组件配置') }}」</span
                >
                <span
                  class="cursor-pointer bkms-text-brand"
                  @click="goFeatureEnvs"
                  >「{{ $t('部署管理') }} / {{ $t('特性环境') }}」</span
                >
              </i18n-t>
              <div class="flex flex-wrap gap-[8px]">
                <span
                  v-for="name in activeRow.config.unsupportedComponents"
                  :key="name"
                  class="inline-flex h-[22px] items-center rounded-bkms-tag bg-bkms-neutral-6 px-[12px] text-[12px] leading-[20px] bkms-text-body"
                  >{{ name }}</span
                >
              </div>
            </div>
          </section>
          <section
            v-if="activeRow.config.undefinedVars?.length"
            class="rounded-bkms-overlay border border-bkms-warning-4 bkms-bg-warning-soft px-[12px]"
          >
            <button
              :aria-expanded="!collapsed.variables"
              class="flex w-full items-center justify-between gap-[8px] py-[8px] text-left text-[12px] leading-[20px] text-bkms-warning-2"
              @click="toggle('variables')"
            >
              <span class="flex items-center gap-[8px]">
                <i class="bkms-icon bkms-icon-triangle-warning" />
                <strong>{{ $t('环境变量未定义') }}</strong>
                <Tag
                  class="pointer-events-none shrink-0"
                  size="small"
                  theme="warning"
                  type="filled"
                  >{{ $t('{0} 个变量', [activeRow.config.undefinedVars.length]) }}</Tag
                >
              </span>
              <AngleDown
                class="precheck-card-arrow shrink-0 text-[22px] transition-transform duration-200"
                :class="{ '-rotate-90': collapsed.variables }"
              />
            </button>
            <div
              v-show="!collapsed.variables"
              class="border-t border-bkms-warning-4 py-[8px] text-[12px] leading-[20px] bkms-text-body"
            >
              <i18n-t
                keypath="以下环境变量在当前配置中被引用，但在目标部署环境中未定义，部署后将被渲染为空值，{0}"
                tag="p"
              >
                <strong>{{ $t('可能导致服务异常！') }}</strong>
              </i18n-t>
              <i18n-t
                class="mb-[8px]"
                keypath="建议前往 {0} 补充配置后再部署，避免服务注册异常或配置错误。"
                tag="p"
              >
                <span
                  class="cursor-pointer bkms-text-brand"
                  @click="goEnvironment('setting')"
                  >「{{ $t('环境管理') }} / {{ $t('环境变量') }}」</span
                >
              </i18n-t>
              <Table
                class="precheck-table"
                :data="envVarRows"
                :pagination="envVarRows.length > 10 ? pagination : undefined"
                @page-limit-change="handlePageLimitChange"
                @page-value-change="currentPage = $event"
              >
                <TableColumn
                  field="key"
                  :label="$t('变量名')"
                  :min-width="180"
                  show-overflow="tooltip"
                />
                <TableColumn
                  :label="$t('来源')"
                  :min-width="220"
                >
                  <template #default="{ row }: { row: DisplayRow }">
                    <MoreTag
                      :data="row.sources"
                      :more-tag-width="40"
                      overflow-mode="popover"
                    >
                      <template #default="{ item }: { item: DisplaySource }">
                        <span
                          class="max-w-full break-all rounded-bkms-tag px-[6px] py-[2px] text-[12px] leading-[18px]"
                          :class="item.className"
                          >{{ item.text }}</span
                        >
                      </template>
                      <template #more-content="{ items }: { items: DisplaySource[] }">
                        <div class="flex max-w-[320px] flex-col items-start gap-[4px]">
                          <span
                            v-for="source in items"
                            :key="source.id"
                            class="break-all rounded-bkms-tag px-[6px] py-[2px] text-[12px] leading-[18px]"
                            :class="source.className"
                            >{{ source.text }}</span
                          >
                        </div>
                      </template>
                    </MoreTag>
                  </template>
                </TableColumn>
              </Table>
            </div>
          </section>
        </template>
        <div
          v-else
          class="py-[24px] bkms-text-secondary"
        >
          {{ busy ? $t('预检中...') : $t('预检通过') }}
        </div>
      </div>
    </div>
    <template #footer>
      <div class="flex items-center justify-between gap-[16px]">
        <span
          class="text-[12px]"
          :class="blockedRows.length ? 'text-bkms-danger-2' : 'text-bkms-warning-2'"
        >
          {{
            blockedRows.length
              ? $t('存在阻断问题的环境无法部署，可先处理配置或从本次部署中移除')
              : warningRows.length
                ? $t('{0} 个环境存在未定义环境变量，部署后将被渲染为空值', [warningRows.length])
                : ''
          }}
        </span>
        <div class="flex shrink-0 gap-[8px]">
          <Button
            :loading="busy"
            @click="emit('recheck')"
            >{{ $t('重新预检') }}</Button
          >
          <Button
            v-if="blockedRows.length"
            :disabled="busy"
            theme="primary"
            @click="
              emit(
                'remove',
                blockedRows.map(row => row.env.name!),
              )
            "
          >
            {{ $t('一键移除阻断环境 ({0})', [blockedRows.length]) }}
          </Button>
          <Button
            v-else-if="allowContinue"
            :disabled="busy"
            theme="primary"
            @click="emit('continue')"
          >
            {{ $t('仍然部署 ({0})', [targetCount]) }}
          </Button>
          <Button
            :disabled="busy"
            @click="isShow = false"
            >{{ $t('关闭') }}</Button
          >
        </div>
      </div>
    </template>
  </Dialog>
</template>

<script setup lang="ts">
  import { computed, reactive, ref, watch } from 'vue';

  import { Table, TableColumn } from '@blueking/table';
  import { Alert, Button, Dialog, Tag } from 'bkui-vue';
  import { AngleDown } from 'bkui-vue/lib/icon';
  import { useRoute, useRouter } from 'vue-router';
  import MoreTag from '~/components/more-tag.vue';
  import { envDetailLocation, envTypeMap, envTypeTagClassMap } from '~/composables/use-env-manager';

  import type { CrossEnvDeployRow } from './use-cross-env-deploy';
  import type { UndefinedEnvVarOutput } from '~/@types/v1/deploy';

  interface DisplayRow {
    key: string;
    sources: DisplaySource[];
  }

  interface DisplaySource {
    className: string;
    id: string;
    text: string;
  }

  const props = defineProps<{
    blockedRows: CrossEnvDeployRow[];
    busy: boolean;
    confirm: boolean;
    initialEnvName?: string;
    targetCount: number;
    warningRows: CrossEnvDeployRow[];
  }>();
  const emit = defineEmits<{ continue: []; recheck: []; remove: [envNames: string[]] }>();
  const isShow = defineModel<boolean>('isShow', { default: false });
  const route = useRoute();
  const router = useRouter();
  const activeName = ref('');
  const openedWithBlocker = ref(false);
  const collapsed = reactive<Record<string, boolean>>({});
  const currentPage = ref(1);
  const pageLimit = ref(10);
  const problemRows = computed(() => [...props.blockedRows, ...props.warningRows]);
  const activeRow = computed(() => problemRows.value.find(row => row.env.name === activeName.value));
  const activeIsBlocked = computed(() => props.blockedRows.some(row => row.env.name === activeName.value));
  const groups = computed(() => [
    { label: window.i18n.t('阻断环境 ({0})', [props.blockedRows.length]), rows: props.blockedRows, blocked: true },
    { label: window.i18n.t('警告环境 ({0})', [props.warningRows.length]), rows: props.warningRows, blocked: false },
  ]);
  const allowContinue = computed(() => props.confirm && !openedWithBlocker.value && props.warningRows.length > 0);
  // 弹窗标题统计问题类型，跨环境出现的同类问题只计一次。
  const problemCount = computed(() => {
    const kinds = new Set<string>();
    for (const row of problemRows.value) {
      if (row.error || row.check?.error) kinds.add('qualification');
      if (row.mismatches.length) kinds.add('resources');
      if (row.config.missingRequiredClusterAddons?.length) kinds.add('addons');
      if (row.config.unsupportedComponents?.length) kinds.add('components');
      if (row.config.undefinedVars?.length) kinds.add('variables');
    }
    return kinds.size;
  });

  const sourceTypeMap: Record<string, { className: string; label: string }> = {
    appConfigFile: { className: 'bg-bkms-neutral-6 bkms-text-body', label: '框架配置文件' },
    component: { className: 'bkms-bg-success-soft text-bkms-success-1', label: '组件配置' },
    polaris: { className: 'bkms-bg-active bkms-text-brand', label: '北极星' },
  };

  function formatSources(variable: UndefinedEnvVarOutput): DisplaySource[] {
    const sources = variable.sources ?? [];
    if (!sources.length) return [{ className: 'bg-bkms-neutral-6 bkms-text-body', id: 'unknown', text: '--' }];
    const sourceMap = new Map<string, DisplaySource>();
    sources.forEach((source, index) => {
      const config = sourceTypeMap[source.type ?? ''];
      const label = window.i18n.t(config?.label ?? '未知来源');
      const text = source.name ? `${label}：${source.name}` : label;
      sourceMap.set(text, {
        className: config?.className ?? 'bg-bkms-neutral-6 bkms-text-body',
        id: `${source.type ?? 'unknown'}:${source.name ?? index}`,
        text,
      });
    });
    return [...sourceMap.values()];
  }

  const envVarRows = computed<DisplayRow[]>(() =>
    (activeRow.value?.config.undefinedVars ?? []).map(variable => ({
      key: variable.key || '--',
      sources: formatSources(variable),
    })),
  );
  const pagination = computed(() => ({
    current: currentPage.value,
    limit: pageLimit.value,
    count: envVarRows.value.length,
    limitList: [10, 20, 50],
  }));

  function goComponentConfig() {
    openLocation({ name: 'detail', params: { ...route.params, menuName: 'module' } });
  }

  function goEnvironment(tab: 'basicInfo' | 'setting') {
    const env = activeRow.value?.env;
    openLocation(
      env?.id
        ? envDetailLocation(env.id, tab)
        : {
            name: 'env',
            params: { space: route.params.space },
            query: { active: activeName.value, activeTab: tab },
          },
    );
  }
  function goFeatureEnvs() {
    openLocation({
      name: 'detail',
      params: { ...route.params, menuName: 'deployment' },
      query: { view: 'feature-envs' },
    });
  }
  function goResourceConfig() {
    openLocation({
      name: 'detail',
      params: { ...route.params, menuName: 'appConfig' },
      query: { ...route.query, activeTab: 'deploy-config', envName: activeName.value },
    });
  }
  function handlePageLimitChange(limit: number) {
    pageLimit.value = limit;
    currentPage.value = 1;
  }
  function openLocation(location: Parameters<typeof router.resolve>[0]) {
    window.open(router.resolve(location).href, '_blank');
  }
  function rowProblemCount(row: CrossEnvDeployRow) {
    // 阻断组统计阻断明细，警告组统计未定义变量；同一环境不重复计入两组。
    return props.blockedRows.includes(row)
      ? Number(!!(row.error || row.check?.error)) +
          row.mismatches.length +
          (row.config.missingRequiredClusterAddons?.length ?? 0) +
          (row.config.unsupportedComponents?.length ?? 0)
      : (row.config.undefinedVars?.length ?? 0);
  }
  function toggle(key: string) {
    collapsed[key] = !collapsed[key];
  }

  watch(isShow, show => {
    if (!show) return;
    // 本轮出现过阻断问题时，移除或修复后需回到表单重新发起部署，避免跳过表单校验。
    openedWithBlocker.value = props.blockedRows.length > 0;
    activeName.value = props.initialEnvName || problemRows.value[0]?.env.name || '';
    currentPage.value = 1;
    pageLimit.value = 10;
    Object.keys(collapsed).forEach(key => delete collapsed[key]);
  });
  watch(problemRows, rows => {
    if (props.blockedRows.length) openedWithBlocker.value = true;
    if (!rows.some(row => row.env.name === activeName.value)) activeName.value = rows[0]?.env.name || '';
  });
  watch(envVarRows, () => {
    currentPage.value = 1;
  });
</script>

<style scoped lang="postcss">
  :deep(.bk-modal-wrapper) {
    max-width: calc(100vw - 48px);
  }

  /* 内容高度随问题列表自适应，最小 480px，整体不超过视口 80% */
  :deep(.bk-dialog-content) {
    max-height: calc(80vh - 135px);
  }

  .precheck-panel {
    max-height: calc(80vh - 135px);
  }

  .precheck-panel.is-multi {
    min-height: min(480px, calc(80vh - 135px));
  }

  .precheck-env-row.is-active {
    background-color: var(--bkms-deploy-precheck-active);
  }

  .precheck-card-arrow {
    color: var(--bkms-deploy-precheck-arrow);
  }

  :deep(.bk-dialog-footer) {
    border-top-color: var(--bkms-neutral-6);
  }

  :deep(.precheck-remove-env.bk-button) {
    font-size: 12px;
    line-height: 20px;
  }

  :deep(.precheck-table) {
    --vxe-ui-table-border-color: var(--bkms-neutral-5);
    --vxe-ui-table-header-font-weight: 400;
    --vxe-ui-table-header-font-color: var(--bkms-neutral-2);
    --vxe-ui-table-header-background-color: var(--bkms-neutral-8);
    --vxe-ui-font-color: var(--bkms-neutral-2);
  }
</style>
