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
    v-model:is-show="visible"
    :before-close="handleBeforeClose"
    quick-close
    render-directive="if"
    :width="960"
    @closed="handleClosed"
  >
    <template #header>
      <div
        class="flex items-center"
        data-testid="strategy-sideslider-header"
      >
        <span>{{ title }}</span>
        <template v-if="headerName">
          <span class="mx-[12px] h-[12px] w-px shrink-0 bg-bkms-neutral-5"></span>
          <span class="text-[14px] leading-[22px] text-bkms-neutral-3">{{ headerName }}</span>
          <Tag
            v-if="showBuiltinTag"
            class="ml-[8px]"
            size="small"
          >
            {{ t('平台内置') }}
          </Tag>
        </template>
      </div>
    </template>

    <div
      ref="contentRef"
      class="flex h-full flex-col gap-[24px] overflow-y-auto px-[24px] pb-[16px] pt-[20px]"
    >
      <Alert
        class="shrink-0"
        theme="info"
        :title="
          showBuiltinTag
            ? t('平台内置策略不可编辑。如需调整，请克隆为空间策略后修改。')
            : t('策略在空间内共享，供 tRPC、TAF 等平台托管应用分批灰度发布时选用；保存后仅对后续新部署生效。')
        "
      />

      <ToggleCard
        v-model="basicExpanded"
        :name="t('基本信息')"
        type="normal"
      >
        <Form
          ref="basicFormRef"
          class="basic-info-form"
          form-type="vertical"
          :model="formModel"
          :rules="basicFormRules"
        >
          <Form.FormItem
            class="basic-info-form-item"
            :label="t('策略名称')"
            property="name"
            required
          >
            <Input
              ref="nameInputRef"
              v-model.trim="formModel.name"
              clearable
              :disabled="isView"
              :maxlength="NAME_MAX_LENGTH"
              :placeholder="t('请输入策略名称，1 ~ 32 个字符')"
              show-clear-only-hover
              @blur="handleNameBlur"
            />
          </Form.FormItem>

          <Form.FormItem
            class="basic-info-form-item"
            :label="t('策略说明')"
            property="description"
          >
            <Input
              ref="descriptionInputRef"
              v-model.trim="formModel.description"
              :disabled="isView"
              :maxlength="DESCRIPTION_MAX_LENGTH"
              :placeholder="t('例如：生产环境先放 1 个实例观察，再按 25% / 50% / 全量放量')"
              show-word-limit
              type="textarea"
            />
          </Form.FormItem>
        </Form>
      </ToggleCard>

      <ToggleCard
        v-model="batchExpanded"
        :name="t('发布批次')"
        type="normal"
      >
        <div class="batch-section flex flex-col gap-[8px]">
          <div class="flex items-center gap-[4px] text-[12px] leading-[20px]">
            <span class="font-700 text-bkms-neutral-1">{{ t('发布批次') }}</span>
            <span class="text-bkms-danger-2">*</span>
            <!-- <span class="bkms-text-secondary"> （{{ t('更新实例会换镜像；调整流量只改已更新实例的北极星权重') }}） </span> -->
          </div>

          <div class="batch-layout flex items-start gap-[16px]">
            <StrategyBatchList
              :active-key="activeBatchKey"
              :batches="formModel.batches"
              :errors="batchErrors"
              :readonly="isView"
              @add="addBatch"
              @remove="removeBatch"
              @select="handleSelectBatch"
            />
            <StrategyBatchDetail
              v-if="activeBatch"
              ref="batchDetailRef"
              v-model="activeBatchModel"
              :error="batchErrorDetails[activeBatch.key] ?? batchErrors[activeBatch.key]"
              :index="activeBatchIndex"
              :readonly="isView"
            />
          </div>

          <div
            v-if="batchesEmptyError"
            class="text-[12px] leading-[20px] text-bkms-danger-2"
          >
            {{ batchesEmptyError }}
          </div>
        </div>
      </ToggleCard>
    </div>

    <template #footer>
      <div class="flex gap-[8px]">
        <template v-if="isView">
          <template v-if="!readonly">
            <Button
              theme="primary"
              @click="handleClone"
            >
              {{ t('克隆为空间策略') }}
            </Button>
            <Button @click="handlePreview">
              {{ t('预览策略') }}
            </Button>
          </template>
          <Button @click="handleCancel">{{ t('关闭') }}</Button>
        </template>
        <template v-else>
          <Button
            :loading="saving"
            theme="primary"
            @click="handleSubmit"
          >
            {{ t('提交') }}
          </Button>
          <Button @click="handlePreview">
            {{ t('预览策略') }}
          </Button>
          <Button @click="handleCancel">{{ t('取消') }}</Button>
        </template>
      </div>
    </template>
  </Sideslider>

  <StrategyPreviewDialog
    v-model:is-show="previewVisible"
    :batches="formModel.batches"
    :name="formModel.name"
  />
</template>

<script setup lang="ts">
  import { computed, nextTick, reactive, ref, watch } from 'vue';

  import { Alert, Button, Form, Input, Message, Sideslider, Tag } from 'bkui-vue';
  import { useI18n } from 'vue-i18n';
  import { ReleaseStrategiesService } from '~/api/modules/v1/release-strategies';
  import ToggleCard from '~/components/toggle-card.vue';
  import { useSpaceStore } from '~/stores/space';

  import useStrategyFormDirty from '../use-strategy-form-dirty';
  import {
    createEmptyBatch,
    DESCRIPTION_MAX_LENGTH,
    generateCloneName,
    NAME_MAX_LENGTH,
    omitPendingTargetErrors,
    STRATEGY_NAME_CONFLICT_PATTERN,
    toBatchForms,
    toBatchInputs,
    translate,
    validateStrategyForm,
    validateStrategyName,
  } from '../utils';
  import StrategyBatchDetail from './strategy-batch-detail.vue';
  import StrategyBatchList from './strategy-batch-list.vue';
  import StrategyPreviewDialog from './strategy-preview-dialog.vue';

  import type {
    BatchErrorDetail,
    StrategyBatchForm,
    StrategyFormData,
    StrategyFormValidateOptions,
    StrategyFormValidation,
  } from '../utils';
  import type { ReleaseStrategyOutputObj } from '~/@types/v1/release-strategies';

  interface Props {
    /** 当前空间已有策略名称：用于克隆时生成不重名的默认名称，以及名称重名的前端同步校验 */
    existingNames?: string[];
    /** 打开场景：新建 / 编辑 / 查看 / 克隆 */
    mode: 'clone' | 'create' | 'edit' | 'view';
    /** 是否只读 */
    readonly?: boolean;
    /** 编辑/查看/克隆时传入的策略行数据，新建为空 */
    strategy?: ReleaseStrategyOutputObj;
  }

  const props = withDefaults(defineProps<Props>(), {
    existingNames: () => [],
    readonly: false,
    strategy: undefined,
  });

  const emit = defineEmits<{
    /** 携带保存后的策略，供调用方（如部署抽屉）直接选中新建的策略 */
    success: [strategy?: ReleaseStrategyOutputObj];
  }>();

  const visible = defineModel<boolean>('isShow', { default: false });

  const { t } = useI18n();
  const spaceStore = useSpaceStore();

  const formModel = reactive<StrategyFormData>({
    name: '',
    description: '',
    batches: [],
  });

  const saving = ref(false);
  const batchesEmptyError = ref('');
  /** 批次行级错误（卡片简短文案） */
  const batchErrors = ref<Record<string, string>>({});
  /** 批次行级错误详情（详情面板文案，可携带上一批累计值） */
  const batchErrorDetails = ref<Record<string, string>>({});
  /**
   * 批次暂停时长错误：只用于定位（提交后选中出错批次并触发详情面板校验），
   * 不参与批次卡片渲染——卡片宽度有限，长文案会挤压左侧列表。
   */
  const batchPauseErrors = ref<Record<string, string>>({});
  const activeBatchKey = ref('');
  /** 详情面板实例：暂停时长错误由面板内的 Form 渲染，需要在提交校验后主动触发一次 */
  const batchDetailRef = ref<InstanceType<typeof StrategyBatchDetail> | null>(null);
  /** 抽屉内容容器：定位错误时在其内部按批次 key 查找卡片 */
  const contentRef = ref<HTMLElement | null>(null);
  const basicFormRef = ref<InstanceType<typeof Form> | null>(null);
  /** 后端返回的名称类错误（如重名）：接口信息优先于前端同步校验，回填后立即展示 */
  const apiNameError = ref('');
  const nameInputRef = ref<InstanceType<typeof Input> | null>(null);
  const descriptionInputRef = ref<InstanceType<typeof Input> | null>(null);
  /** 分组展开态（ToggleCard 的 v-model 表示展开，与原先 collapsed 语义相反） */
  const basicExpanded = ref(true);
  const batchExpanded = ref(true);
  const previewVisible = ref(false);
  /** 查看态点击「克隆为空间策略」进入克隆态时置 true：提交成功后提示「已克隆为空间策略」而非「策略已创建」 */
  const clonedFromView = ref(false);

  /**
   * 当前场景：打开时取 props.mode，查看态点击「克隆为空间策略」会在抽屉内切到克隆态，
   * 因此独立于 props 维护，避免为了切换表单反向修改父组件的打开场景。
   */
  const mode = ref<Props['mode']>(props.mode);

  const isView = computed(() => mode.value === 'view');
  const isEdit = computed(() => mode.value === 'edit');

  /**
   * 名称唯一性校验上下文：列表数据在前端同步校验，后端仍会保底校验。
   * 编辑态排除策略自身名称（未改名不算重复）；克隆必须使用新名称，故不排除。
   */
  const nameValidateOptions = computed<StrategyFormValidateOptions>(() => ({
    existingNames: props.existingNames,
    selfName: isEdit.value ? (props.strategy?.name ?? '') : '',
  }));

  /**
   * bkui 的 validator 声明类型只有 boolean，但运行时支持返回字符串作为错误文案
   * （内部 `typeof data === 'string'` 即 reject）。注意空串同样会被判定为失败并标红，
   * 因此这里统一把「无错误（空串）」转成 true，只在有文案时返回字符串。
   */
  function toFormValidator(validate: (value: string) => string): (value: unknown) => boolean | Promise<boolean> {
    return (value => validate(value == null ? '' : String(value)) || true) as (
      value: unknown,
    ) => boolean | Promise<boolean>;
  }

  /**
   * 基本信息表单校验规则：复用 utils 中的纯函数，保证「失焦即时校验」与「提交校验」口径一致。
   * required 由规则自身声明，覆盖 FormItem 内置的空值规则，保证空值文案与 utils 一致。
   */
  const basicFormRules = computed(() => ({
    name: [
      {
        required: true,
        trigger: 'blur',
        validator: toFormValidator((value: string) => {
          if (apiNameError.value) return apiNameError.value;
          const error = validateStrategyName(value, nameValidateOptions.value);
          return error ? translate(t, error.key, error.params) : '';
        }),
      },
    ],
    description: [
      {
        trigger: 'blur',
        validator: toFormValidator((value: string) =>
          (value ?? '').length > DESCRIPTION_MAX_LENGTH
            ? translate(t, '策略说明不能超过 {0} 个字符', [DESCRIPTION_MAX_LENGTH])
            : '',
        ),
      },
    ],
  }));

  /** 表单一有改动，取消 / 关闭（含右上角 ×、遮罩、ESC）前先确认是否离开 */
  const { confirmBox, resetDirty } = useStrategyFormDirty(formModel);

  const title = computed(() => {
    const titleMap: Record<Props['mode'], string> = {
      create: t('新建策略'),
      edit: t('编辑策略'),
      view: t('查看策略'),
      clone: t('克隆策略'),
    };
    return titleMap[mode.value];
  });

  /** 标题副标题：查看/编辑/克隆时展示策略名称，新建时无名称不展示 */
  const headerName = computed(() => {
    if (mode.value === 'create') return '';
    return props.strategy?.name?.trim() ?? '';
  });

  /** 平台内置策略只读，标题后追加标签便于识别来源 */
  const showBuiltinTag = computed(() => Boolean(props.strategy?.isBuiltin));

  const activeBatchIndex = computed(() => formModel.batches.findIndex(batch => batch.key === activeBatchKey.value));

  const activeBatch = computed<StrategyBatchForm | undefined>(() => formModel.batches[activeBatchIndex.value]);

  /** 详情面板的双向绑定：批次对象本身来自 formModel.batches，写回时定位替换保持引用一致 */
  const activeBatchModel = computed<StrategyBatchForm>({
    get: () => formModel.batches[activeBatchIndex.value] as StrategyBatchForm,
    set: value => {
      const index = formModel.batches.findIndex(batch => batch.key === value.key);
      if (index > -1) formModel.batches[index] = value;
    },
  });

  function addBatch() {
    const batch = createEmptyBatch();
    formModel.batches.push(batch);
    activeBatchKey.value = batch.key;
  }

  /**
   * 把一次校验结果回填到视图层（字段错误仍由 Form 自己渲染）。
   *
   * @param pendingAware 是否隐去「尚未填写」的批次提示：实时刷新用 true（不打扰输入），
   *   提交 / 预览用 false（用户点按钮时应当看到完整的未填提示）
   */
  function applyValidation(validation: StrategyFormValidation, pendingAware = false) {
    batchesEmptyError.value = validation.batchesEmptyError
      ? translate(t, validation.batchesEmptyError.key, validation.batchesEmptyError.params)
      : '';
    batchErrors.value = translateBatchErrors(resolveBatchErrors(validation.batchErrors, pendingAware));
    batchErrorDetails.value = translateBatchErrors(resolveBatchErrors(validation.batchErrorDetails, pendingAware));
    batchPauseErrors.value = translateBatchErrors(validation.batchPauseErrors);
  }

  /**
   * 重置/回填表单：克隆时按「原名_克隆NN」预填名称，便于直接提交且不与已有策略重名。
   * resetDirty 放在末尾，等回填产生的深层变更全部触发后再清除离开确认标记，避免误弹确认。
   */
  function fillForm(targetMode: Props['mode'] = props.mode) {
    mode.value = targetMode;
    basicFormRef.value?.clearValidate();
    batchesEmptyError.value = '';
    batchErrors.value = {};
    batchErrorDetails.value = {};
    batchPauseErrors.value = {};
    // 后端名称错误只针对本次提交的策略，回填另一条策略时必须清掉，否则合法名称也会被旧错误挡住
    apiNameError.value = '';
    basicExpanded.value = true;
    batchExpanded.value = true;
    previewVisible.value = false;

    const strategy = props.strategy;
    if (!strategy) {
      formModel.name = '';
      formModel.description = '';
      formModel.batches = [createEmptyBatch()];
      activeBatchKey.value = formModel.batches[0]?.key ?? '';
      resetDirty();
      return;
    }

    formModel.name =
      targetMode === 'clone' ? generateCloneName(strategy.name, props.existingNames) : (strategy.name ?? '');
    formModel.description = strategy.description ?? '';
    const batches = toBatchForms(strategy.batches);
    formModel.batches = batches.length > 0 ? batches : [createEmptyBatch()];
    activeBatchKey.value = formModel.batches[0]?.key ?? '';
    resetDirty();
  }

  /**
   * 关闭前确认：取消按钮、右上角 ×、遮罩/ESC 关闭统一走这里，
   * 表单有改动时先弹「确认离开」；查看态只读，无需确认。
   */
  async function handleBeforeClose(): Promise<boolean> {
    if (isView.value) return true;
    const confirmed = await confirmBox();
    // 关闭被取消时一并收起预览弹窗，避免「表单还在、预览已关」的状态残留
    if (!confirmed) previewVisible.value = false;
    return confirmed;
  }

  async function handleCancel() {
    if (!(await handleBeforeClose())) return;
    visible.value = false;
  }

  /**
   * 查看态 → 克隆为空间策略：复用原策略的全部配置切到克隆表单，原策略不受影响；
   * 后续提交走新建（create），取消则直接关闭抽屉，不产生新策略。
   */
  function handleClone() {
    if (!props.strategy) return;
    clonedFromView.value = true;
    fillForm('clone');
  }

  function handleClosed() {
    batchErrors.value = {};
    batchErrorDetails.value = {};
    batchPauseErrors.value = {};
    // 抽屉跨策略复用，关闭时清掉后端名称错误，避免残留到下一次打开
    apiNameError.value = '';
    batchesEmptyError.value = '';
    clonedFromView.value = false;
  }

  /** 名称失焦：先清掉后端返回的重名文案，再交给 Form 重新校验，避免旧错误一直挂着 */
  function handleNameBlur() {
    apiNameError.value = '';
    // 校验失败会 reject，错误已渲染到 FormItem，这里吞掉避免未捕获的 Promise
    void basicFormRef.value?.validate('name')?.catch(() => {});
  }

  async function handlePreview() {
    // 查看态数据来自接口且不可编辑，无需前置校验拦截
    if (!isView.value && !(await validateAndFocus())) return;
    previewVisible.value = true;
  }

  function handleSelectBatch(key: string) {
    activeBatchKey.value = key;
  }

  async function handleSubmit() {
    if (!(await validateAndFocus())) return;
    if (!spaceStore.currentSpace) return;

    saving.value = true;
    try {
      const payload = {
        name: formModel.name.trim(),
        description: formModel.description,
        batches: toBatchInputs(formModel.batches),
      };
      // 关闭默认错误弹窗，名称重复等 400 错误在表单内联提示
      const config = { interceptorErr: false };
      let saved: ReleaseStrategyOutputObj | undefined;
      if (isEdit.value && props.strategy?.id) {
        saved = await ReleaseStrategiesService.updateReleaseStrategy(
          { workspaceID: spaceStore.currentSpace, strategyID: props.strategy.id, ...payload },
          config,
        );
        Message({ theme: 'success', message: t('策略已更新') });
      } else {
        saved = await ReleaseStrategiesService.createReleaseStrategy(
          { workspaceID: spaceStore.currentSpace, ...payload },
          config,
        );
        Message({
          theme: 'success',
          message: clonedFromView.value ? t('已克隆为空间策略「{0}」', [saved?.name]) : t('策略已创建'),
        });
      }
      visible.value = false;
      emit('success', saved);
    } catch (error) {
      console.error(error);
      const apiError = error as { error?: { message?: string } };
      const message = apiError?.error?.message || t('请求异常');
      // 仅精确匹配名称冲突（后端文案为 "release strategy name already exists" 等已存在表述），
      // 不能宽松匹配 name，否则 envName invalid 等其他含 name 的报错会被误挂到「策略名称」项下
      if (STRATEGY_NAME_CONFLICT_PATTERN.test(message)) {
        // 后端重名文案内联展示在名称项下，与前端校验一致
        apiNameError.value = message;
        await nextTick();
        void basicFormRef.value?.validate('name')?.catch(() => {});
      } else {
        Message({ theme: 'error', message });
      }
    } finally {
      saving.value = false;
    }
  }

  /**
   * 定位第一个错误：按表单视觉顺序（策略名称 → 策略说明 → 首个出错批次）展开分组并滚动到可视区。
   * 字段级错误优先聚焦输入框；批次错误则选中该批次，由详情面板展示具体错误。
   */
  async function locateFirstError(validation: StrategyFormValidation, hasBasicError: boolean) {
    // 暂停时长错误不渲染在批次卡片上，但同样要定位到出错批次，由详情面板的 Form 展示
    const firstErrorBatchKey = formModel.batches.find(
      batch => validation.batchErrors[batch.key] || validation.batchPauseErrors[batch.key],
    )?.key;

    if (hasBasicError && validation.nameError) {
      basicExpanded.value = true;
      await nextTick();
      nameInputRef.value?.focus();
      scrollToElement(nameInputRef.value?.$el);
      return;
    }

    if (hasBasicError && validation.descriptionError) {
      basicExpanded.value = true;
      await nextTick();
      descriptionInputRef.value?.focus();
      scrollToElement(descriptionInputRef.value?.$el);
      return;
    }

    if (firstErrorBatchKey) {
      batchExpanded.value = true;
      activeBatchKey.value = firstErrorBatchKey;
      await nextTick();
      // 批次列表自身是滚动容器，按 key 精确定位到出错卡片
      const card = contentRef.value?.querySelector<HTMLElement>(`[data-batch-key="${firstErrorBatchKey}"]`);
      scrollToElement(card);
      return;
    }

    if (validation.batchesEmptyError) batchExpanded.value = true;
  }

  /**
   * 批次配置变更后就地重算批次校验结果。
   *
   * 批次错误是用户看到的第一层反馈（卡片第二行 / 详情面板内联文案），若只在提交与预览时校验，
   * 用户按提示改完累计值、错误文案仍会挂在那里，看起来像「改完还是错的」（bug 1070165342166709715）。
   * 这里只重算批次错误，不回填字段错误：否则尚未失焦的名称项会提前标红。
   *
   * 「未填写」不作为错误提示：新建策略时批次累计值天然为空，用户还没开始填就标红属于打扰；
   * 该提示交给提交 / 预览时的校验兜住，用户一旦填过再清空也按「未填写」保持安静。
   */
  function refreshBatchValidation() {
    applyValidation(validateStrategyForm(formModel, nameValidateOptions.value), true);
  }

  /** 删除指定批次：至少保留一批；删的是当前选中项时优先选中后一个，末位时回退到前一个 */
  function removeBatch(key: string) {
    // 至少保留一个批次：全量由系统在末批确认后自动补齐，无需用户单独配置
    if (formModel.batches.length <= 1) return;
    const index = formModel.batches.findIndex(batch => batch.key === key);
    if (index < 0) return;
    const target = formModel.batches[index] as StrategyBatchForm;

    formModel.batches.splice(index, 1);
    delete batchErrors.value[target.key];
    delete batchErrorDetails.value[target.key];
    delete batchPauseErrors.value[target.key];
    if (activeBatchKey.value !== key) return;

    const next = formModel.batches[index] ?? formModel.batches[index - 1];
    activeBatchKey.value = next?.key ?? '';
  }

  /** 实时刷新时隐去「尚未填写」的批次错误，其余错误原样保留 */
  function resolveBatchErrors(errors: Record<string, BatchErrorDetail>, pendingAware: boolean) {
    return pendingAware ? omitPendingTargetErrors(errors, formModel.batches) : errors;
  }

  /** jsdom 未实现 scrollIntoView，需先判断可调用性，避免单测环境抛错 */
  function scrollToElement(element: HTMLElement | null | undefined) {
    if (typeof element?.scrollIntoView === 'function') {
      element.scrollIntoView({ block: 'center', behavior: 'smooth' });
    }
  }

  /** 批次错误的「i18n 模板 + 插值参数」→ 可直接渲染的文案（卡片与详情面板共用） */
  function translateBatchErrors(errors: Record<string, BatchErrorDetail>): Record<string, string> {
    return Object.fromEntries(
      Object.entries(errors).map(([key, { key: text, params }]) => [key, translate(t, text, params)]),
    );
  }

  /**
   * 批次校验的唯一调度入口：任何批次的累计值 / 单位 / 暂停配置变化都走这里。
   *
   * 详情面板只负责写回数据，不再单独 emit 校验请求——两处同时触发会让同一次输入校验两遍，
   * 且面板侧的「未校验过不打扰」门槛会绕过 omitPendingTargetErrors，导致未失焦的新批次提前标红。
   *
   * 编辑 / 克隆回填会整体替换 formModel.batches，同样会触发一次：
   * 由于回填值来自接口（合法），结果为空错误集，不会出现「打开即见红」。
   */
  watch(
    () =>
      formModel.batches.map(batch => [
        batch.key,
        batch.targetUnit,
        batch.targetValue,
        batch.pauseMode,
        batch.pauseSeconds,
      ]),
    refreshBatchValidation,
  );

  /**
   * 提交与预览共用的唯一校验入口：
   * 基本信息走 Form 校验（错误展示在 FormItem 下）→ 批次错误回填 → 展开分组 → 定位到第一个错误。
   */
  async function validateAndFocus(): Promise<boolean> {
    // 统一从 utils 取一次结果：批次错误仍由抽屉内联展示，字段错误交给 Form 渲染
    const validation = validateStrategyForm(formModel, nameValidateOptions.value);
    applyValidation(validation);

    // Form 校验会同步渲染字段错误，用 try/catch 兜住 reject，避免未捕获的 Promise
    let basicValid = true;
    try {
      await basicFormRef.value?.validate();
    } catch {
      basicValid = false;
    }

    if (basicValid && validation.valid) return true;

    await nextTick();
    await locateFirstError(validation, !basicValid);

    // 暂停时长错误由详情面板内的 Form 渲染：定位到出错批次后主动触发校验，等它完成再返回，
    // 保证调用方拿到 false 时错误文案已经渲染出来
    if (validation.batchPauseErrors[activeBatchKey.value]) {
      await nextTick();
      await batchDetailRef.value?.validatePause();
    }
    return false;
  }

  watch(visible, isShow => {
    if (isShow) fillForm();
  });
</script>

<style lang="postcss" scoped>
  /**
   * 抽屉宽度写死 960，但视口断点（lg = 1024）在窗口 960 ~ 1024 时就判成窄屏、把两栏堆叠，
   * 而那时抽屉内还有 912px 可用。改成按容器宽度判断：
   * 只有窄到放不下 324px 的目标资源输入组时才转单列。
   */
  @container (max-width: 700px) {
    .batch-layout {
      flex-direction: column;
      align-items: stretch;
    }

    /* 单列时两栏都铺满：列表根节点写死 280px、详情面板是 flex-1，不覆盖会左右错位
       （详情在纵向 flex 里 flex-1 只影响高度，宽度仍由内容决定） */
    .batch-layout > :first-child,
    .batch-layout > :last-child {
      flex: none;
      width: 100%;
    }
  }

  .batch-section {
    container-type: inline-size;
  }

  /* 基本信息：名称与说明上下排列，标签在输入框上方；与「发布批次」区块保持 24px 间距 */
  .basic-info-form :deep(.bk-form-item) {
    margin-bottom: 0;
  }

  .basic-info-form :deep(.bk-form-item + .bk-form-item) {
    margin-top: 16px;
  }

  .basic-info-form :deep(.bk-form-label) {
    align-items: flex-end;
    line-height: 20px;
  }

  /* 错误文案改为文档流内展示，避免绝对定位浮在该项与下一项之间 */
  .basic-info-form :deep(.bk-form-error) {
    position: static;
    padding-top: 2px;
    font-size: 12px;
    line-height: 20px;
  }
</style>
