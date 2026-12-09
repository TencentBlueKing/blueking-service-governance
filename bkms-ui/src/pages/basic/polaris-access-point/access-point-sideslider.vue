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
    :before-close="handleBeforeClose"
    render-directive="if"
    :width="780"
  >
    <template #header>
      <DividerHeader
        :show-divider="!!editData"
        :title="editData ? $t('编辑北极星接入点') : $t('新建北极星接入点')"
        :title-size="16"
      >
        <span>{{ basePoint?.name }}</span>
      </DividerHeader>
    </template>
    <div
      class="flex h-full flex-col"
      :inert="saving"
    >
      <Steps
        class="mx-auto w-full max-w-[420px]"
        controllable
        :cur-step="step"
        line-type="solid"
        :steps="stepList"
        @click="handleStepClick"
      />
      <div class="p-[24px]">
        <Alert
          v-show="step === 1"
          class="mb-[16px]"
          theme="info"
        >
          <template #title>
            {{ $t('接入前需要在腾讯云准备好北极星实例的访问地址，并放通网络。') }}
            <!-- <a
              class="ml-[4px] inline-flex items-center bkms-text-brand"
              :href="accessDocURL"
              rel="noopener noreferrer"
              target="_blank"
            >
              {{ $t('查看接入文档') }}
              <Share class="ml-[2px]" />
            </a> -->
          </template>
        </Alert>
        <Form
          ref="formRef"
          form-type="vertical"
          :model="formModel"
          :rules="rules"
        >
          <div v-show="step === 1">
            <ToggleCard
              class="mb-[24px]"
              :name="$t('基本信息')"
              type="normal"
            >
              <Form.FormItem
                :label="$t('名称')"
                property="name"
                required
              >
                <Input
                  v-model.trim="formModel.name"
                  :maxlength="32"
                  :placeholder="$t('如：腾讯云北极星-广州，空间内唯一')"
                />
              </Form.FormItem>
              <Form.FormItem
                class="!mb-0"
                :label="$t('控制台访问地址')"
                property="consoleURL"
                required
              >
                <Input
                  v-model.trim="formModel.consoleURL"
                  clearable
                  :placeholder="$t('如：186.10.10.10')"
                />
                <div class="mt-[4px] text-[12px] leading-[20px] bkms-text-secondary">
                  {{ $t('可在腾讯云-北极星-实例信息页面查看。') }}
                  <a
                    class="ml-[4px] inline-flex items-center gap-[4px] bkms-text-brand"
                    :href="instanceInfoDocURL"
                    rel="noopener noreferrer"
                    target="_blank"
                    @click.stop
                  >
                    <Share />
                    {{ $t('查看文档') }}
                  </a>
                </div>
              </Form.FormItem>
            </ToggleCard>

            <ToggleCard
              class="mb-[24px]"
              :name="$t('连接信息')"
              type="normal"
            >
              <div ref="connectionBlockRef">
                <Form.FormItem
                  :label="$t('客户端访问地址')"
                  property="serverHosts"
                  required
                >
                  <RepeatableTagInput
                    v-model="formModel.serverHosts"
                    :create-tag-validator="acceptClientHost"
                    :placeholder="$t('输入 IP 或域名，不带端口，回车添加')"
                    :tag-tpl="renderClientHostTag"
                    with-validate
                  />
                  <div class="mt-[4px] text-[12px] leading-[20px] bkms-text-secondary">
                    {{ $t('可在腾讯云-北极星-实例信息页面查看，建议填写内网地址。') }}
                    <a
                      class="ml-[4px] inline-flex items-center gap-[4px] bkms-text-brand"
                      :href="instanceInfoDocURL"
                      rel="noopener noreferrer"
                      target="_blank"
                      @click.stop
                    >
                      <Share />
                      {{ $t('查看文档') }}
                    </a>
                  </div>
                </Form.FormItem>
                <Form.FormItem
                  v-if="!hideToken"
                  class="!mb-[16px] !has-[.bk-form-error]:mb-[32px]"
                  :label="$t('Token')"
                  property="accessToken"
                >
                  <Input
                    v-model.trim="formModel.accessToken"
                    :class="{ 'token-changed': tokenChanged }"
                    :placeholder="$t('北极星控制台「用户」或「用户组」的 Token，需有所用命名空间的读写权限')"
                    type="password"
                    @focus="handleTokenFocus"
                  >
                    <template
                      v-if="tokenChanged"
                      #suffix
                    >
                      <div class="flex items-center pr-[8px]">
                        <i
                          v-bk-tooltips="$t('恢复')"
                          class="bkms-icon bkms-icon-redo cursor-pointer text-[16px] bkms-text-secondary hover:bkms-text-brand"
                          @click.stop.prevent="restoreToken"
                          @mousedown.stop.prevent
                        />
                      </div>
                    </template>
                  </Input>
                  <!-- 允许无鉴权接入点：留空即不传 Token；有内容才提示已修改 -->
                  <div
                    v-if="tokenChanged && formModel.accessToken"
                    class="mt-[4px] text-[12px] leading-[20px] text-bkms-warning-2"
                  >
                    {{ $t('Token 已修改，保存后生效') }}
                  </div>
                </Form.FormItem>
                <Button
                  :loading="testStatus === 'loading'"
                  outline
                  theme="primary"
                  @click="handleTest"
                >
                  {{ $t('连通测试') }}
                </Button>
                <p
                  v-if="testRequired && testStatus !== 'success'"
                  class="mt-[4px] text-[12px] text-bkms-danger-2"
                >
                  {{ $t('连通测试通过后才能进入下一步') }}
                </p>
                <Alert
                  v-if="testStatus === 'success' || testStatus === 'error'"
                  class="mt-[8px]"
                  :class="{ 'connectivity-result': testStatus === 'success' }"
                  :theme="testStatus === 'success' ? 'success' : 'error'"
                >
                  <template #title>
                    <div
                      v-if="testStatus === 'success'"
                      class="leading-[22px]"
                    >
                      <div class="font-bold">{{ $t('连接成功，北极星版本 {0}', [testResult?.version || '--']) }}</div>
                      <div class="bkms-text-body">
                        {{ $t('命名空间') }}：{{ testResult?.namespaces.join('、') || '--' }}
                      </div>
                      <div class="bkms-text-body">
                        <ClientAuthHint :enabled="clientAuthEnabled" />
                      </div>
                    </div>
                    <template v-else>
                      <div>{{ $t('连接失败') }}：{{ testResult?.message || $t('请求异常') }}</div>
                      <div
                        v-if="failureHint"
                        class="mt-[4px] bkms-text-body"
                      >
                        {{ failureHint }}
                      </div>
                    </template>
                  </template>
                </Alert>
              </div>
            </ToggleCard>
            <ToggleCard
              :name="$t('绑定集群')"
              type="normal"
            >
              <Alert
                class="mb-[12px]"
                theme="warning"
                :title="$t('绑定后，该集群现有和新建的环境都会连到这一套北极星，且一个集群只能绑定一个接入点。')"
              />
              <div
                v-bkloading="{ loading: clusterLoading, size: 'small' }"
                class="text-[12px] leading-[20px]"
              >
                <Popover
                  v-if="clusters.length"
                  ext-cls="!p-0"
                  placement="bottom-start"
                  theme="light"
                  trigger="click"
                  :width="520"
                >
                  <button
                    class="inline-flex cursor-pointer items-center border-0 bg-transparent p-0 text-[12px] bkms-text-brand hover:text-bkms-brand-3"
                    type="button"
                  >
                    <i class="bkms-icon bkms-icon-plus-circle-shape mr-[4px] text-[14px]"></i>
                    {{ $t('添加集群') }}
                  </button>
                  <template #content>
                    <div
                      class="flex max-h-[360px] flex-col text-[12px] leading-[20px]"
                      @click.stop
                    >
                      <div class="shrink-0 border-b border-solid border-bkms-line-light px-[12px] py-[8px]">
                        <Input
                          v-model.trim="pickerKeyword"
                          clearable
                          :placeholder="$t('搜索集群 ID、集群名称、环境')"
                          type="search"
                        />
                      </div>
                      <div class="min-h-0 flex-1 overflow-auto">
                        <div
                          v-if="!clusters.length"
                          class="px-[12px] py-[10px] bkms-text-secondary"
                        >
                          {{ $t('没有可添加的集群') }}
                        </div>
                        <TableException
                          v-else-if="!pickerClusters.length && pickerKeyword"
                          type="search"
                          @clear="pickerKeyword = ''"
                        />
                        <div
                          v-else-if="!pickerClusters.length"
                          class="px-[12px] py-[10px] bkms-text-secondary"
                        >
                          {{ $t('没有符合条件的集群') }}
                        </div>
                        <div
                          v-for="cluster in pickerClusters"
                          :key="cluster.clusterID"
                          v-bk-tooltips="{
                            content: getClusterDisabledReason(cluster),
                            disabled: !isPickerDisabled(cluster),
                            placement: 'right',
                            width: 360,
                          }"
                          class="flex items-start px-[12px] py-[10px]"
                          :class="
                            isPickerDisabled(cluster) ? 'cursor-not-allowed' : 'cursor-pointer hover:bg-bkms-neutral-7'
                          "
                          @click="handleTogglePickerCluster(cluster)"
                        >
                          <Checkbox
                            class="pointer-events-none mr-[8px] mt-[2px] shrink-0"
                            :disabled="isPickerDisabled(cluster)"
                            :model-value="formModel.clusterIDs.includes(cluster.clusterID)"
                          />
                          <div class="min-w-0 flex-1">
                            <div class="flex items-center">
                              <span
                                class="min-w-0 truncate"
                                :class="isPickerDisabled(cluster) ? 'bkms-text-disabled' : 'bkms-text-title'"
                              >
                                {{ cluster.clusterID }}
                              </span>
                              <span
                                v-if="isPickerDisabled(cluster)"
                                class="ml-auto shrink-0 truncate pl-[12px] bkms-text-disabled"
                              >
                                {{ getAccessPointName(cluster.accessPointID) }}
                              </span>
                            </div>
                            <div
                              v-if="cluster.clusterName"
                              class="truncate"
                              :class="isPickerDisabled(cluster) ? 'bkms-text-disabled' : 'bkms-text-secondary'"
                            >
                              {{ cluster.clusterName }}
                            </div>
                          </div>
                        </div>
                      </div>
                    </div>
                  </template>
                </Popover>
                <div
                  v-if="selectedClusters.length"
                  class="mt-[12px] rounded-bkms-base border border-solid border-bkms-line-default"
                >
                  <div
                    v-for="(cluster, index) in selectedClusters"
                    :key="cluster.clusterID"
                    class="group flex items-center px-[16px] py-[10px] hover:bg-bkms-neutral-7"
                    :class="index ? 'border-t border-solid border-bkms-line-light' : ''"
                  >
                    <div class="min-w-0 flex-1">
                      <div class="flex min-w-0 items-center">
                        <span
                          class="min-w-0 truncate bkms-text-title"
                          :title="cluster.clusterID"
                        >
                          {{ cluster.clusterID }}
                        </span>
                        <Tag
                          v-if="isNewlyAdded(cluster)"
                          class="ml-[8px] shrink-0"
                          size="small"
                          theme="success"
                        >
                          {{ $t('新增') }}
                        </Tag>
                      </div>
                      <div
                        v-if="cluster.clusterName"
                        class="truncate bkms-text-secondary"
                        :title="cluster.clusterName"
                      >
                        {{ cluster.clusterName }}
                      </div>
                    </div>
                    <span
                      v-bk-tooltips="getDeleteTooltip(cluster)"
                      class="ml-[12px] inline-flex shrink-0"
                      :class="isRemoveBlocked(cluster) ? '' : 'opacity-0 group-hover:opacity-100'"
                    >
                      <button
                        class="inline-flex items-center border-0 bg-transparent p-0"
                        :class="
                          isRemoveBlocked(cluster)
                            ? 'cursor-not-allowed bkms-text-disabled'
                            : 'cursor-pointer bkms-text-secondary hover:text-bkms-danger-2'
                        "
                        :disabled="isRemoveBlocked(cluster)"
                        type="button"
                        @click="handleRemoveCluster(cluster)"
                      >
                        <Del class="text-[14px]" />
                      </button>
                    </span>
                  </div>
                </div>
                <Exception
                  v-else-if="!clusterLoading && clusters.length"
                  class="py-[24px]"
                  scene="part"
                  type="empty"
                >
                  <div class="text-[14px] bkms-text-body">{{ $t('还没有绑定集群') }}</div>
                </Exception>
                <Exception
                  v-if="!clusterLoading && !clusters.length"
                  class="py-[24px]"
                  scene="part"
                  type="empty"
                >
                  <div class="text-[14px] bkms-text-body">{{ $t('当前空间的容器项目下还没有集群') }}</div>
                </Exception>
              </div>
            </ToggleCard>
          </div>
          <div v-show="step === 2">
            <OperatorInstallPanel
              v-if="step === 2 && basePoint"
              ref="installPanelRef"
              :access-point="basePoint"
              :workspace-i-d="spaceStore.currentSpace"
              @operators-change="emit('operators-change', $event)"
              @update:installing="installing = $event"
            />
          </div>
        </Form>
      </div>
    </div>
    <template #footer>
      <div class="flex items-center">
        <template v-if="step === 1">
          <Button
            class="min-w-[88px]"
            :loading="saving || testStatus === 'loading'"
            theme="primary"
            @click="handleSaveAndNext"
          >
            {{ $t('保存并下一步') }}
          </Button>
          <Button
            class="min-w-[88px] ml-[8px]"
            :disabled="saving"
            @click="handleClose"
          >
            {{ $t('取消') }}
          </Button>
        </template>
        <template v-else>
          <Button
            class="min-w-[88px]"
            @click="step = 1"
          >
            {{ $t('上一步') }}
          </Button>
          <span
            v-bk-tooltips="{
              content: installPanelRef?.installAllDisabled
                ? $t('已全部安装，无需重复点击')
                : $t('包含需安装、重试、可更新的集群'),
              disabled: !!installPanelRef?.loading,
            }"
            class="inline-flex"
          >
            <Button
              class="ml-[8px]"
              :disabled="installPanelRef?.installAllDisabled"
              :loading="!!installPanelRef?.loading"
              theme="primary"
              @click="installPanelRef?.installAll()"
            >
              {{ $t('全部安装 {0}', [installPanelRef?.pendingCount || 0]) }}
            </Button>
          </span>
        </template>
      </div>
    </template>
  </Sideslider>
</template>

<script setup lang="ts">
  import { computed, h, nextTick, ref, watch } from 'vue';

  import {
    Alert,
    Button,
    Checkbox,
    Exception,
    Form,
    InfoBox,
    Input,
    Message,
    Popover,
    Sideslider,
    Steps,
    Tag,
  } from 'bkui-vue';
  import { Del, Share } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { PolarisAccessPointService } from '~/api/modules/polaris-access-point';
  // import { DOC_LINKS } from '~/common/const';
  import { getPolarisOpenAPIURL, POLARIS_TOKEN_MASK, PolarisServiceError } from '~/common/polaris-operator';
  import RepeatableTagInput from '~/components/repeatable-tag-input.vue';
  import TableException from '~/components/table-exception.vue';
  import useLeaveConfirm from '~/composables/use-leave-confirm';
  import usePolarisAccessPoints from '~/composables/use-polaris-access-points';
  import { useFrontendFeaturesStore } from '~/stores/frontend-features';
  import { useSpaceStore } from '~/stores/space';

  import ClientAuthHint from './client-auth-hint.vue';
  import OperatorInstallPanel from './operator-install-panel.vue';

  import type {
    CreatePolarisAccessPointInput,
    PolarisAccessPoint,
    PolarisClusterOperator,
    PolarisSpaceCluster,
    TestPolarisAccessPointOutput,
  } from '~/@types/polaris-access-point';

  type FormModel = {
    /** 客户端访问地址，只含 IP 或域名；端口是腾讯云北极星固定的 */
    serverHosts: string[];
  } & Omit<CreatePolarisAccessPointInput, 'clientHosts'>;

  const isShow = defineModel<boolean>('isShow');
  const props = defineProps<{
    editData?: PolarisAccessPoint;
    /** 空间内已占用的名称，含平台默认北极星 */
    existingNames: string[];
    /** 打开时停在哪一步，从列表查看安装进度时直接到第二步 */
    initialStep?: number;
  }>();
  const emit = defineEmits<{
    (e: 'confirm', point: PolarisAccessPoint): void;
    (e: 'operators-change', operators: PolarisClusterOperator[]): void;
  }>();

  const { t } = useI18n();
  const spaceStore = useSpaceStore();
  const featuresStore = useFrontendFeaturesStore();
  /** 开启空间自建接入点后，平台统一托管北极星，接入点不再需要 Token */
  const hideToken = computed(() => featuresStore.polarisWorkspaceAccessPoint);

  /** 四段 IPv4，每段 0–255 */
  const IPV4_REGEX = /^(?:(?:25[0-5]|2[0-4]\d|1\d{2}|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d{2}|[1-9]?\d)$/;
  /** 至少两段的域名，末段以字母开头，排除 1.2.3 这种残缺 IP */
  const DOMAIN_REGEX =
    /^(?=.{1,253}$)(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$/;

  const createEmptyForm = (): FormModel => ({
    name: '',
    consoleURL: '',
    serverHosts: [],
    accessToken: '',
    clusterIDs: [],
  });

  const formRef = ref();
  const installPanelRef = ref<{
    busy: boolean;
    installAll: () => void;
    installAllDisabled: boolean;
    loading: boolean;
    pendingCount: number;
    showInstallAll: boolean;
  }>();
  const connectionBlockRef = ref<HTMLElement>();
  const formModel = ref<FormModel>(createEmptyForm());
  /** 第一步填写接入信息并绑定集群，第二步为这些集群安装组件 */
  const step = ref(1);
  const stepList = computed(() => [{ title: t('填写接入信息') }, { title: t('安装组件') }]);
  // const accessDocURL = `${window.BK_DOC_URL}${DOC_LINKS.POLARIS_ACCESS_POINT}`;
  /** 腾讯云北极星实例信息说明，控制台/客户端地址提示共用 */
  const instanceInfoDocURL = 'https://cloud.tencent.com/document/product/1364/65866';
  /** 平台访问北极星的出口 IP，网络不通时提示加入白名单 */
  const egressIPs = ref<string[]>([]);
  /** 服务端的客户端鉴权开关，连通测试时读取 */
  const clientAuthEnabled = ref(false);
  /** 第一步保存后的接入点；新建时保存过就按编辑处理，避免重复创建 */
  const savedPoint = ref<PolarisAccessPoint>();
  const basePoint = computed(() => savedPoint.value || props.editData);
  const installing = ref(false);
  const saving = ref(false);
  const testStatus = ref<'error' | 'idle' | 'loading' | 'success'>('idle');
  const testResult = ref<TestPolarisAccessPointOutput>();
  const testedKey = ref('');
  const testRequired = ref(false);
  /** 回车添加了不合法的客户端地址时，表单规则读这个标记 */
  const { confirmBox, forceCleanDirtyTag, withPausedWatch } = useLeaveConfirm(formModel);
  /** 最近一次保存或打开时的表单，用来判断第一步有没有未保存的改动 */
  const formSnapshot = ref('');
  const formChanged = computed(() => JSON.stringify(formModel.value) !== formSnapshot.value);

  const isEditMode = computed(() => !!basePoint.value);
  /** 编辑打开时回显进密码框的值。接口没有明文，空则用圆点 */
  const echoedToken = ref('');
  /** 和回显值不同，说明用户改了 Token；不展示 Token 时不存在修改 */
  const tokenChanged = computed(
    () => !hideToken.value && isEditMode.value && formModel.value.accessToken !== echoedToken.value,
  );
  const openAPIURL = computed(() => getPolarisOpenAPIURL(formModel.value.serverHosts));

  const failureHint = computed(() => {
    switch (testResult.value?.failedStep) {
      case 'network':
        return egressIPs.value.length
          ? t(
              '请确认北极星实例已放通 8090 端口：bkms 与北极星不在同一 VPC 时，需要开启客户端公网访问，并把平台出口 IP（{0}）加入白名单。',
              [egressIPs.value.join('、')],
            )
          : t(
              '请确认北极星实例已放通 8090 端口：bkms 与北极星不在同一 VPC 时，需要开启客户端公网访问，并把平台出口 IP 加入白名单。',
            );
      case 'token':
        return hideToken.value
          ? t('平台访问北极星的凭证无效，请联系平台管理员处理。')
          : t('请到北极星控制台「用户」或「用户组」重新复制 Token。');
      case 'permission':
        return hideToken.value
          ? t('平台访问北极星的凭证没有读取命名空间的权限，请联系平台管理员处理。')
          : t('Token 没有读取命名空间的权限，请在北极星控制台「策略」里给该用户或用户组授权。');
      default:
        return '';
    }
  });

  /** 连接目标变化后清掉上次结果。编辑时未改 Token，保存不要求重新连通测试 */
  const connectionKey = computed(() => `${openAPIURL.value}|${tokenChanged.value ? formModel.value.accessToken : ''}`);

  watch(connectionKey, key => {
    if (testStatus.value !== 'loading' && key !== testedKey.value && testStatus.value !== 'idle') {
      testStatus.value = 'idle';
      testResult.value = undefined;
    }
  });

  /** 回车后保留输入。格式不对时不删内容，由表单提示例子 */
  function acceptClientHost(value: string) {
    const raw = String(value ?? '').trim();
    if (!raw) return false;
    return true;
  }

  function isClientHost(value: string) {
    return IPV4_REGEX.test(value) || DOMAIN_REGEX.test(value);
  }

  /**
   * 控制台地址：IP 或域名，可带协议、端口、路径。
   * `1.2.3.4:8080的房东` 这类夹杂中文必须判失败。
   */
  function isConsoleAddress(value: string) {
    const raw = String(value ?? '').trim();
    if (!raw) return true;
    const withoutProtocol = raw.replace(/^https?:\/\//i, '');
    const matched = withoutProtocol.match(/^([^/:]+)(?::(\d{1,5}))?(?:\/\S*)?$/);
    if (!matched) return false;
    const [, host, port] = matched;
    if (port) {
      const portNum = Number(port);
      if (portNum < 1 || portNum > 65535) return false;
    }
    return isClientHost(host);
  }

  /** 去掉协议和端口，只保留 IP 或域名 */
  function normalizeClientHost(value: string) {
    return value
      .trim()
      .replace(/^https?:\/\//i, '')
      .replace(/[/:].*$/, '');
  }

  function renderClientHostTag(node: { label?: string }) {
    const label = node?.label || '';
    const invalid = !isClientHost(normalizeClientHost(label));
    return h('div', { class: ['tag', invalid ? 'client-host-tag--invalid' : ''] }, [
      h('span', { class: 'text' }, label),
    ]);
  }

  /** 从控制台复制的地址常带协议或端口，统一去掉 */
  watch(
    () => formModel.value.serverHosts,
    hosts => {
      let stripped = false;
      const normalized = Array.from(
        new Set(
          hosts
            .map(host => {
              const next = normalizeClientHost(host);
              if (next !== host) stripped = true;
              return next;
            })
            .filter(Boolean),
        ),
      );
      if (normalized.join() !== hosts.join()) {
        formModel.value.serverHosts = normalized;
        if (stripped) Message({ theme: 'info', message: t('已去掉地址里的协议和端口') });
        return;
      }
      if (hosts.some(host => !isClientHost(host))) {
        void nextTick(() => formRef.value?.validate(['serverHosts']).catch(() => false));
      }
    },
    { immediate: true },
  );

  const rules = {
    name: [
      { required: true, message: t('名称不能为空'), trigger: 'blur' },
      {
        validator: (value: string) => !props.existingNames.includes(value) || value === basePoint.value?.name,
        message: t('名称已存在，同一空间内接入点名称不能重复'),
        trigger: 'blur',
      },
    ],
    consoleURL: [
      {
        required: true,
        message: t('控制台访问地址不能为空'),
        trigger: 'blur',
      },
      {
        validator: (value: string) => isConsoleAddress(value),
        message: t('格式不正确，如 186.10.10.10 或 polaris.example.com'),
        trigger: 'blur',
      },
    ],
    serverHosts: [
      {
        validator: (value: string[]) => value.every(host => isClientHost(normalizeClientHost(host))),
        message: t('格式不正确，如 10.0.0.1 或 polaris.example.com'),
        trigger: 'change',
      },
      {
        validator: (value: string[]) => value.length > 0,
        message: t('至少添加一个客户端访问地址'),
        trigger: 'change',
      },
    ],
  };

  const { getAccessPointName } = usePolarisAccessPoints(() => spaceStore.currentSpace);
  const clusters = ref<PolarisSpaceCluster[]>([]);
  const clusterLoading = ref(false);

  function getClusterDisabledReason(cluster: PolarisSpaceCluster) {
    if (cluster.accessPointID && cluster.accessPointID !== basePoint.value?.id) {
      return t('已被 “{0}” 绑定，如需绑定请先解绑', [getAccessPointName(cluster.accessPointID)]);
    }
    if (isRemoveBlocked(cluster)) {
      return h('div', { class: 'max-w-[320px] text-left leading-[20px]' }, [
        h('div', t('集群上的环境正被北极星配置使用，不能取消绑定')),
        h('div', { class: 'mt-[4px]' }, t('请先在应用里把这些环境从北极星配置的可用环境中移除')),
      ]);
    }
    return undefined;
  }

  /** 可删时悬停出「删除」；禁用时只在删除图标上说明原因，文案拆两行 */
  function getDeleteTooltip(cluster: PolarisSpaceCluster) {
    if (isRemoveBlocked(cluster)) {
      return {
        content: getClusterDisabledReason(cluster),
        placement: 'top' as const,
      };
    }
    return { content: t('删除'), placement: 'top' as const };
  }

  /** 当前表单里已经选上的集群；顺序跟 clusterIDs 一致，最新勾选的在最前 */
  const selectedClusters = computed(() => {
    const byID = new Map(clusters.value.map(cluster => [cluster.clusterID, cluster]));
    return formModel.value.clusterIDs
      .map(id => byID.get(id))
      .filter((cluster): cluster is PolarisSpaceCluster => !!cluster);
  });
  /** 已被其他接入点占用，或已选且环境占用不能解绑：下拉里禁用，避免勾着点不了 */
  function isPickerDisabled(cluster: PolarisSpaceCluster) {
    if (cluster.accessPointID && cluster.accessPointID !== basePoint.value?.id) return true;
    if (formModel.value.clusterIDs.includes(cluster.clusterID) && isRemoveBlocked(cluster)) return true;
    return false;
  }

  /** 添加集群下拉里的关键字，和集群绑定页同一套字段 */
  const pickerKeyword = ref('');

  /**
   * 添加集群下拉：勾选后仍留在列表里并保持勾选，未保存前状态一致。
   * 能勾的保持原顺序在前，禁用项在最后。勾选不改变顺序、不关掉弹层。
   */
  const pickerClusters = computed(() => {
    const search = pickerKeyword.value.toLowerCase();
    return [...clusters.value]
      .filter(cluster => {
        if (!search) return true;
        return [cluster.clusterID, cluster.clusterName, ...cluster.envs.map(env => env.displayName || env.name)]
          .filter(Boolean)
          .some(text => text!.toLowerCase().includes(search));
      })
      .sort((left, right) => Number(isPickerDisabled(left)) - Number(isPickerDisabled(right)));
  });

  /** 编辑时集群有增删，保存前列出变更并确认 */
  function confirmClusterBindingChange() {
    if (!basePoint.value) return Promise.resolve(true);
    const savedIDs = basePoint.value.boundClusters.map(item => item.clusterID);
    const currentIDs = formModel.value.clusterIDs;
    const added = currentIDs.filter(id => !savedIDs.includes(id));
    const removed = savedIDs.filter(id => !currentIDs.includes(id));
    if (!added.length && !removed.length) return Promise.resolve(true);

    const clusterLabel = (id: string) => {
      const cluster = clusters.value.find(item => item.clusterID === id);
      return { id, name: cluster?.clusterName || '' };
    };
    const changes = [
      ...removed.map(id => ({ id, kind: 'remove' as const })),
      ...added.map(id => ({ id, kind: 'add' as const })),
    ];
    const summary = t('将变更以下 {0} 个集群', ['@@COUNT@@']);
    const [summaryBefore, summaryAfter] = summary.split('@@COUNT@@');

    return new Promise<boolean>(resolve => {
      let settled = false;
      const finish = (confirmed: boolean) => {
        if (settled) return;
        settled = true;
        resolve(confirmed);
      };
      InfoBox({
        type: 'warning',
        width: 480,
        extCls: 'cluster-binding-confirm',
        title: t('确认保存集群绑定的变更？'),
        content: h('div', { class: 'text-[12px] leading-[20px] bkms-text-body' }, [
          h(
            'div',
            {
              class:
                'rounded-t-[2px] border border-solid border-bkms-line-light border-b-0 bg-bkms-neutral-7 px-[16px] leading-[32px]',
            },
            [summaryBefore, h('span', { class: 'font-bold bkms-text-title' }, String(changes.length)), summaryAfter],
          ),
          h(
            'div',
            { class: 'max-h-[160px] overflow-auto rounded-b-[2px] border border-solid border-bkms-line-light' },
            changes.map(item => {
              const label = clusterLabel(item.id);
              return h('div', { class: 'flex min-h-[32px] items-center px-[16px] py-[6px]' }, [
                h('div', { class: 'min-w-0 flex-1 leading-[18px]' }, [
                  h('div', { class: 'truncate' }, label.id),
                  label.name ? h('div', { class: 'truncate bkms-text-secondary' }, label.name) : null,
                ]),
                h(
                  Tag,
                  { class: 'ml-[8px] shrink-0', size: 'small', theme: item.kind === 'add' ? 'success' : 'danger' },
                  () => t(item.kind === 'add' ? '新增' : '删除'),
                ),
              ]);
            }),
          ),
        ]),
        headerAlign: 'center',
        footerAlign: 'center',
        contentAlign: 'left',
        confirmText: t('保存并下一步'),
        cancelText: t('取消'),
        onConfirm: () => finish(true),
        onCancel: () => finish(false),
      });
    });
  }

  function handleBeforeClose() {
    if (saving.value) return false;
    if (installing.value) {
      Message({
        theme: 'warning',
        message: t('正在安装或更新，请勿关闭侧栏。若关闭，安装不会中断，可在列表里查看进度'),
      });
    }
    return confirmBox();
  }

  async function handleClose() {
    if (await handleBeforeClose()) isShow.value = false;
  }

  function handleRemoveCluster(cluster: PolarisSpaceCluster) {
    if (isRemoveBlocked(cluster)) return;
    formModel.value.clusterIDs = formModel.value.clusterIDs.filter(id => id !== cluster.clusterID);
  }

  /** 校验并确认能连上北极星后保存接入点和绑定集群，再到第二步安装组件 */
  async function handleSaveAndNext() {
    if (saving.value) return;
    const valid = await formRef.value?.validate().catch(() => false);
    if (!valid) return;
    const needsTest =
      (!isEditMode.value || tokenChanged.value) &&
      !(testStatus.value === 'success' && testedKey.value === connectionKey.value);
    if (needsTest && !(await handleTest())) {
      testRequired.value = true;
      await nextTick();
      connectionBlockRef.value?.scrollIntoView({ block: 'center', behavior: 'smooth' });
      return;
    }
    if (!(await confirmClusterBindingChange())) return;

    saving.value = true;
    try {
      const workspaceID = spaceStore.currentSpace;
      const { accessToken, name, consoleURL, clusterIDs } = formModel.value;
      const payload = {
        name,
        consoleURL: /^https?:\/\//.test(consoleURL) ? consoleURL : `http://${consoleURL}`,
        clientHosts: [...formModel.value.serverHosts],
        clusterIDs,
      };
      const created = !isEditMode.value;
      let saved: PolarisAccessPoint;
      try {
        saved = created
          ? await PolarisAccessPointService.createAccessPoint({ workspaceID, ...payload, accessToken })
          : await PolarisAccessPointService.patchAccessPoint({
              workspaceID,
              accessPointID: basePoint.value!.id,
              ...payload,
              ...(tokenChanged.value ? { accessToken } : {}),
            });
      } catch (error) {
        if (!(error instanceof PolarisServiceError) || error.code !== 'SAVE_FOLLOW_UP_FAILED' || !error.accessPointID) {
          throw error;
        }
        // 主体已落库：切到编辑态保留 ID，下次保存走 PATCH 重试绑定
        const previous = basePoint.value;
        savedPoint.value = {
          ...(previous || {}),
          boundClusters: previous?.boundClusters || [],
          clientHosts: payload.clientHosts,
          consoleURL: payload.consoleURL,
          enableClientAuth: clientAuthEnabled.value,
          id: error.accessPointID,
          name: payload.name,
        };
        echoedToken.value = error.created ? (accessToken ? POLARIS_TOKEN_MASK : '') : echoedToken.value;
        formModel.value.accessToken = echoedToken.value;
        formSnapshot.value = JSON.stringify(formModel.value);
        forceCleanDirtyTag();
        Message({ theme: 'error', message: t('接入点已创建，但绑定或刷新失败，请重试保存绑定') });
        return;
      }
      const nextPoint = toSavedPoint(saved, payload);
      if (!nextPoint) {
        Message({ theme: 'error', message: t('保存结果异常') });
        return;
      }
      savedPoint.value = nextPoint;
      formSnapshot.value = JSON.stringify(formModel.value);
      forceCleanDirtyTag();
      Message({ theme: 'success', message: created ? t('接入点已创建') : t('保存成功') });
      emit('confirm', nextPoint);
      step.value = 2;
    } finally {
      saving.value = false;
    }
  }

  function handleStepClick(index: number) {
    if (index === step.value) return;
    if (index < step.value) {
      step.value = index;
      return;
    }
    // 已保存且没有改动时直接看安装进度，否则先保存
    if (basePoint.value && !formChanged.value) step.value = index;
    else handleSaveAndNext();
  }

  async function handleTest() {
    if (testStatus.value === 'loading') return false;
    const useSavedToken = isEditMode.value && !tokenChanged.value;
    // Token 为空表示无鉴权接入点，由连通测试返回的结果决定能否继续
    const valid = await formRef.value?.validate(['serverHosts']).catch(() => false);
    if (!valid) return false;
    testStatus.value = 'loading';
    const key = connectionKey.value;
    try {
      const result = await PolarisAccessPointService.testAccessPoint({
        clientHosts: formModel.value.serverHosts,
        consoleURL: formModel.value.consoleURL,
        workspaceID: spaceStore.currentSpace,
        ...(useSavedToken ? { accessPointID: basePoint.value!.id } : { accessToken: formModel.value.accessToken }),
      });
      testResult.value = result;
      testedKey.value = key;
      testStatus.value = result.success ? 'success' : 'error';
      if (result.success) {
        testRequired.value = false;
        if (result.clientAuthEnabled !== undefined) clientAuthEnabled.value = result.clientAuthEnabled;
      }
      return result.success;
    } catch {
      testStatus.value = 'error';
      testResult.value = undefined;
      return false;
    }
  }

  function handleTogglePickerCluster(cluster: PolarisSpaceCluster) {
    if (isPickerDisabled(cluster)) return;
    if (formModel.value.clusterIDs.includes(cluster.clusterID)) {
      handleRemoveCluster(cluster);
      return;
    }
    formModel.value.clusterIDs = [cluster.clusterID, ...formModel.value.clusterIDs];
  }

  /** 回显的是占位圆点，聚焦后全选，直接输入就会换成新 Token */
  function handleTokenFocus(event: FocusEvent) {
    if (!echoedToken.value || formModel.value.accessToken !== echoedToken.value) return;
    const input = event.target instanceof HTMLInputElement ? event.target : null;
    input?.select();
  }

  /** 相对最近一次打开或保存，这次新勾上、还没保存的集群。新建时勾上的都算新增 */
  function isNewlyAdded(cluster: PolarisSpaceCluster) {
    try {
      const saved = JSON.parse(formSnapshot.value) as Partial<FormModel>;
      return !(saved.clusterIDs || []).includes(cluster.clusterID);
    } catch {
      return true;
    }
  }

  /** 已保存且环境正被北极星配置使用时不能删，否则这些服务会连不上 */
  function isRemoveBlocked(cluster: PolarisSpaceCluster) {
    return cluster.accessPointID === basePoint.value?.id && !!cluster.inUse;
  }

  async function loadClusters() {
    clusterLoading.value = true;
    try {
      clusters.value = await PolarisAccessPointService.listSpaceClusters({
        workspaceID: spaceStore.currentSpace,
      }).catch(() => []);
    } finally {
      clusterLoading.value = false;
    }
  }

  /** 编辑时改过 Token 可一键恢复回显值，交互对齐敏感环境变量 */
  function restoreToken() {
    if (!isEditMode.value || !tokenChanged.value) return;
    formModel.value.accessToken = echoedToken.value;
    void nextTick(() => formRef.value?.clearValidate?.(['accessToken']));
  }

  function toFormModel(data: PolarisAccessPoint): FormModel {
    return {
      name: data.name,
      consoleURL: data.consoleURL.replace(/^http:\/\//, ''),
      serverHosts: Array.from(new Set(data.clientHosts)),
      accessToken: echoedToken.value,
      clusterIDs: data.boundClusters.map(cluster => cluster.clusterID),
    };
  }

  /** 保存接口若没带回接入点，沿用当前这一份，避免安装步骤拿不到集群 */
  function toSavedPoint(
    saved: PolarisAccessPoint,
    payload: { clientHosts: string[]; consoleURL: string; name: string },
  ) {
    const previous = basePoint.value;
    const returned = saved && !Array.isArray(saved) && saved.id ? saved : undefined;
    const source = returned || previous;
    if (!source?.id) return undefined;
    const boundClusters = formModel.value.clusterIDs.map(id => {
      const found =
        source.boundClusters?.find(item => item.clusterID === id) ||
        previous?.boundClusters?.find(item => item.clusterID === id) ||
        clusters.value.find(item => item.clusterID === id);
      return (
        found || {
          accessPointID: source.id,
          clusterID: id,
          clusterName: '',
          envs: [],
        }
      );
    });
    return {
      ...source,
      name: payload.name || source.name,
      consoleURL: payload.consoleURL || source.consoleURL,
      clientHosts: payload.clientHosts.length ? payload.clientHosts : source.clientHosts || [],
      boundClusters,
      enableClientAuth: !!source.enableClientAuth,
    };
  }

  watch(
    isShow,
    visible => {
      if (!visible) return;
      pickerKeyword.value = '';
      testStatus.value = 'idle';
      testResult.value = undefined;
      testedKey.value = '';
      testRequired.value = false;
      savedPoint.value = undefined;
      step.value = props.editData ? props.initialStep || 1 : 1;
      installing.value = false;
      clientAuthEnabled.value = !!props.editData?.enableClientAuth;
      loadClusters();
      PolarisAccessPointService.getNetworkInfo({ workspaceID: spaceStore.currentSpace })
        .then(info => (egressIPs.value = info.egressIPs || []))
        .catch(() => (egressIPs.value = []));
      withPausedWatch(() => {
        const data = props.editData;
        echoedToken.value = data && !hideToken.value ? data.accessToken || POLARIS_TOKEN_MASK : '';
        formModel.value = data ? toFormModel(data) : createEmptyForm();
      });
      formSnapshot.value = JSON.stringify(formModel.value);
      forceCleanDirtyTag();
    },
    { immediate: true },
  );
</script>

<style lang="postcss" scoped>
  :deep(.bk-form-label) {
    color: var(--bkms-text-body);
  }

  /* 内容超出、底栏吸底时才要边框和底色，挡住滚上来的内容 */
  :deep(.bk-modal-footer.is-fixed .bk-sideslider-footer) {
    width: 100%;
    margin-top: 0;
    background: var(--bkms-bg-head);
    border-top: 1px solid var(--bkms-line-default);
  }

  /* Steps 完成态勾选按图标字体留了下边距，SVG 会被顶偏 */
  :deep(.bk-step.done .bk-steps-icon) {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 16px;
    height: 16px;
    margin: 0;
    font-size: 16px;
    line-height: 0;
  }

  /* 编辑时改过 Token：浅黄底 + 黄边，聚焦和悬停也保持，不回到蓝色 */
  :deep(.bk-input.token-changed),
  :deep(.bk-input.token-changed:hover),
  :deep(.bk-input.token-changed.is-focused) {
    background-color: var(--bkms-bg-warning-soft);
    border-color: var(--bkms-warning-2);
    box-shadow: none;
  }

  :deep(.bk-input.token-changed .bk-input--text),
  :deep(.bk-input.token-changed .bk-input--suffix-icon) {
    background-color: var(--bkms-bg-warning-soft);
  }

  /* 非法客户端地址：无底色，红字 + 红色关闭图标 */
  :deep(.tag-list > li.tag-item:has(.client-host-tag--invalid)) {
    background: transparent !important;
    border-color: transparent;
  }

  :deep(.client-host-tag--invalid),
  :deep(.client-host-tag--invalid .text),
  :deep(.tag-list > li.tag-item:has(.client-host-tag--invalid) .text) {
    color: var(--bkms-danger-2) !important;
    background: transparent !important;
  }

  :deep(.client-host-tag--invalid .text:hover) {
    background: transparent !important;
  }

  :deep(.tag-list > li.tag-item:has(.client-host-tag--invalid) .remove-tag) {
    color: var(--bkms-danger-2) !important;
  }

  /* 图标 16px，首行行高 22px，下移 3px 后和「连接成功」这一行垂直居中 */
  .connectivity-result :deep(.bk-alert-wraper) {
    align-items: flex-start;
  }

  .connectivity-result :deep(.bk-alert-icon-info) {
    margin-top: 3px;
  }
</style>
