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
  <div class="flex items-center gap-[8px]">
    <Select
      v-model="selectedId"
      :class="variant === 'text' ? 'framework-template-text-select !w-auto' : 'w-[280px]'"
      :clearable="false"
      :disabled="loading || switching || !templates.length"
      filterable
      :loading="loading"
      :popover-min-width="360"
      :search-placeholder="$t('搜索模板名称')"
      @change="handleChange"
      @toggle="popoverShow = $event"
    >
      <template
        v-if="variant === 'text'"
        #trigger
      >
        <span class="inline-flex cursor-pointer items-center text-[12px] font-normal leading-[20px] bkms-text-brand">
          <span>{{ $t('配置模板') }}：{{ currentLabel || $t('请选择') }}</span>
          <Loading
            v-if="loading"
            class="ml-[5px] shrink-0 animate-spin text-[16px]"
          />
          <AngleDown
            v-else
            class="ml-[4px] shrink-0 transition-transform duration-200"
            :class="{ 'rotate-180': popoverShow }"
            :height="20"
            :width="20"
          />
        </span>
      </template>
      <Select.Option
        v-for="item in templates"
        :key="item.id"
        :label="item.name"
        :value="item.id"
      />
      <template #extension>
        <div class="relative cursor-pointer w-full h-full flex items-center px-[12px] bkms-text-secondary">
          <div
            class="w-full h-full flex items-center justify-center"
            role="button"
            tabindex="0"
            @click.stop="openTemplateManager"
            @keydown.enter.stop="openTemplateManager"
          >
            <i class="bkms-icon bkms-icon-plus-circle text-[14px] mr-[5px]"></i>
            <span class="text-[12px] bkms-text-body">{{ $t('新建模板') }}</span>
          </div>
          <div class="absolute right-[0px] top-1/2 flex -translate-y-1/2 items-center">
            <div class="h-[14px] w-px bg-bkms-neutral-5"></div>
            <div
              :aria-label="$t('刷新')"
              class="flex h-[40px] items-center px-[14px] text-[16px]"
              role="button"
              tabindex="0"
              @click.stop="refreshTemplates"
              @keydown.enter.stop="refreshTemplates"
            >
              <Loading
                v-if="loading"
                class="animate-spin bkms-text-brand"
              />
              <RightTurnLine v-else />
            </div>
          </div>
        </div>
      </template>
    </Select>
  </div>
</template>

<script setup lang="ts">
  import { computed, h, nextTick, onBeforeUnmount, ref, watch } from 'vue';

  import { InfoBox, Message, Select } from 'bkui-vue';
  import { AngleDown, Loading, RightTurnLine } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { FrameworkConfigTemplatesService } from '~/api/modules/v1';
  import { cancelRequest } from '~/api/request-queue';

  import type { TemplateOutputObj } from '~/@types/v1/framework-config-templates';
  import type { FrameworkAppType } from '~/pages/basic/framework-templates/types';

  type TemplateDetail = TemplateOption & { content: string };
  type TemplateOption = TemplateOutputObj & { fileName: string; id: string; name: string };

  function hasTemplateOption(template: TemplateOutputObj): template is TemplateOption {
    return (
      typeof template.fileName === 'string' &&
      template.fileName.length > 0 &&
      typeof template.id === 'string' &&
      template.id.length > 0 &&
      typeof template.name === 'string'
    );
  }

  function isAbortError(error: unknown): boolean {
    return error instanceof DOMException && error.name === 'AbortError';
  }

  const props = withDefaults(
    defineProps<{
      appType: FrameworkAppType;
      language: string;
      selectedTemplateId?: string;
      variant?: 'field' | 'text';
      workspaceId: string;
    }>(),
    {
      selectedTemplateId: '',
      variant: 'field',
    },
  );

  const emit = defineEmits<{
    availability: [available: boolean];
    loading: [loading: boolean];
    select: [template: TemplateDetail];
  }>();

  const { t } = useI18n();
  const router = useRouter();
  const templates = ref<TemplateOption[]>([]);
  const selectedId = ref('');
  const previousId = ref('');
  const loading = ref(false);
  const switching = ref(false);
  const popoverShow = ref(false);
  let loadSeq = 0;
  let isUnmounted = false;

  // 模板详情缓存：避免同一模板重复请求详情接口
  const detailCache = new Map<string, TemplateDetail>();

  // 请求标识：用于通过 cancelRequest 中断上一轮未完成的请求
  let requestTag = '';

  const currentLabel = computed(() => {
    const selected = templates.value.find(item => item.id === selectedId.value);
    return selected ? selected.name : '';
  });

  function confirmSwitch() {
    return new Promise<boolean>(resolve => {
      let settled = false;
      const finish = (value: boolean) => {
        if (settled) return;
        settled = true;
        resolve(value);
      };
      InfoBox({
        title: t('确认切换配置模板？'),
        content: h('div', { class: 'py-[12px] text-center leading-[22px]' }, [
          t('切换后，之前填写的框架配置内容将不会保留。'),
        ]),
        headerAlign: 'center',
        footerAlign: 'center',
        confirmText: t('切换'),
        cancelText: t('取消'),
        onCancel: () => finish(false),
        onClose: () => finish(false),
        onConfirm: () => finish(true),
      });
    });
  }

  async function handleChange(value: number | string) {
    const seq = loadSeq;
    const nextId = String(value);
    if (switching.value || !nextId || nextId === previousId.value) return;

    const selected = templates.value.find(item => item.id === nextId);
    if (!selected) {
      rollbackSelection();
      return;
    }

    switching.value = true;
    emit('loading', true);
    try {
      if (!(await confirmSwitch())) {
        if (seq === loadSeq) rollbackSelection();
        return;
      }
      if (seq !== loadSeq) return;

      const detail = await loadTemplateDetail(selected);
      if (seq !== loadSeq) return;
      if (!detail) {
        rollbackSelection();
        return;
      }

      selectedId.value = nextId;
      previousId.value = nextId;
      emit('select', detail);
    } finally {
      if (seq === loadSeq) {
        switching.value = false;
        emit('loading', false);
      }
    }
  }

  async function load(refresh = false) {
    const seq = ++loadSeq;

    // 中断上一轮未完成的请求
    if (requestTag) cancelRequest(requestTag);
    requestTag = `fw-template-${seq}`;

    // 参数变化或手动刷新后都需要重新获取模板详情，避免使用旧缓存
    detailCache.clear();
    if (!refresh) {
      emit('availability', false);
      selectedId.value = '';
      previousId.value = '';
      templates.value = [];
    }
    emit('loading', true);
    if (!props.workspaceId) {
      loading.value = false;
      switching.value = false;
      emit('loading', false);
      return;
    }

    loading.value = true;
    switching.value = true;
    try {
      const result = await FrameworkConfigTemplatesService.listWorkspaceFrameworkConfigTemplates(
        {
          workspaceID: props.workspaceId,
          framework: props.appType,
          ...(props.language ? { language: props.language } : {}),
        },
        { id: requestTag },
      );
      if (seq !== loadSeq) return;

      const nextTemplates = (Array.isArray(result) ? result : [])
        .filter(hasTemplateOption)
        .sort((left, right) => Number(Boolean(right.builtin)) - Number(Boolean(left.builtin)));
      templates.value = nextTemplates;
      emit('availability', nextTemplates.length > 0);

      // 恢复场景（如向导返回上一步后重新进入配置步骤）：宿主已持有模板选择与表单内容，
      // 仅回显选中项、不再 emit，避免默认模板静默覆盖用户已编辑的配置内容
      if (!refresh && props.selectedTemplateId) {
        const restored = nextTemplates.find(template => template.id === props.selectedTemplateId);
        if (restored) {
          selectedId.value = restored.id;
          previousId.value = restored.id;
          return;
        }
        // 已保存的模板不存在（如已被删除）时回退为默认模板并套用其内容
      }

      const initial = nextTemplates.find(template => template.isDefault) || nextTemplates[0];

      // 刷新模式下：当前选中项仍存在于新列表中时，仅更新列表、保留选中项与已编辑内容，
      // 不静默切换到默认模板——避免绕过切换确认（confirmSwitch）覆盖用户已编辑的配置。
      // 仅当当前选中模板已被删除（或本无选中项）时才回退到默认模板。
      if (refresh && selectedId.value && nextTemplates.some(template => template.id === selectedId.value)) {
        previousId.value = selectedId.value;
        return;
      }

      selectedId.value = '';
      previousId.value = '';
      if (!initial) return;

      const detail = await loadTemplateDetail(initial);
      if (seq !== loadSeq) return;
      if (!detail) return;

      selectedId.value = initial.id;
      previousId.value = selectedId.value;
      emit('select', detail);
    } catch (error) {
      if (seq === loadSeq && !isAbortError(error)) {
        console.error('加载框架配置模板列表失败', error);
        if (!refresh) {
          templates.value = [];
          emit('availability', false);
        }
        Message({ theme: 'warning', message: t('框架配置模板加载失败') });
      }
    } finally {
      if (seq === loadSeq) {
        loading.value = false;
        switching.value = false;
        emit('loading', false);
      }
    }
  }

  async function loadTemplateDetail(template: TemplateOption): Promise<TemplateDetail | undefined> {
    if (!props.workspaceId) return undefined;

    // 命中缓存直接返回
    const cached = detailCache.get(template.id);
    if (cached) return cached;

    try {
      const detail = await FrameworkConfigTemplatesService.getWorkspaceFrameworkConfigTemplate(
        {
          workspaceID: props.workspaceId,
          templateID: template.id,
        },
        { id: requestTag },
      );
      if (typeof detail?.content !== 'string') {
        console.error('框架配置模板内容为空', template.id);
        return undefined;
      }
      const result = { ...template, ...detail, id: template.id, content: detail.content };
      detailCache.set(template.id, result);
      return result;
    } catch (error) {
      if (isAbortError(error)) return undefined;
      console.error('加载框架配置模板详情失败', error);
      Message({ theme: 'warning', message: t('模板详情加载失败，请重试') });
      return undefined;
    }
  }

  function openTemplateManager() {
    const { href } = router.resolve({
      name: 'basicItem',
      params: {
        menuName: 'frameworkTemplates',
        space: props.workspaceId,
      },
    });
    window.open(href, '_blank', 'noopener,noreferrer');
  }

  function refreshTemplates() {
    void load(true);
  }

  function rollbackSelection() {
    switching.value = true;
    selectedId.value = previousId.value;
    void nextTick(() => {
      if (!isUnmounted) switching.value = false;
    });
  }

  onBeforeUnmount(() => {
    isUnmounted = true;
    loadSeq += 1;
    if (requestTag) cancelRequest(requestTag);
  });

  watch(
    () => [props.workspaceId, props.appType, props.language] as const,
    () => {
      void load();
    },
    { immediate: true },
  );
</script>

<style lang="postcss" scoped>
  .framework-template-text-select:deep(.bk-select-trigger) {
    height: auto;
    min-height: 0;
    background: transparent;
    border: none;
    box-shadow: none;
  }
</style>
