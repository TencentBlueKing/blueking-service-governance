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
    :width="sliderWidth"
    @closed="handleClose"
  >
    <template #header>
      <FlexRow class="w-full pr-[12px]">
        <template #left>
          <DividerHeader
            :show-divider="isEditMode"
            :title="isEditMode ? $t('编辑北极星') : $t('添加北极星')"
            :title-size="16"
          >
            <span>{{ formModel.polarisName }}</span>
          </DividerHeader>
        </template>
        <template
          v-if="!showRedeployTip"
          #right
        >
          <IconTextButton
            :active="!isCollaspeAside"
            class="text-[12px] p-[10px]"
            icon="bkms-icon bkms-icon-variable"
            :text="$t('环境变量')"
            @click="handleToggleisCollaspeAside"
          />
        </template>
      </FlexRow>
    </template>
    <CollapsibleAsideLayout
      v-if="!showRedeployTip"
      v-model:is-collapsed="isCollaspeAside"
      :layout-config="{
        viewportOffset: 100,
      }"
      @after-resize="handleRefreshEnvVar"
    >
      <template #main>
        <div
          v-test="'polaris-config-editor'"
          class="p-[24px] pb-0"
          :inert="confirmLoading"
        >
          <Form
            ref="formRef"
            form-type="vertical"
            :model="formModel"
            :rules="rules"
          >
            <ToggleCard
              class="mb-[24px]"
              :name="$t('基本信息')"
              type="normal"
            >
              <!-- 实例名称 -->
              <Form.FormItem
                class="!bkms-text-body"
                :label="$t('实例名称')"
                property="instanceKey"
                required
              >
                <Input
                  v-model.trim="formModel.instanceKey"
                  :placeholder="$t('请输入实例名称，需以字母开头，只能包含字母、数字、下划线')"
                />
              </Form.FormItem>

              <!-- 服务端口 -->
              <Form.FormItem
                :label="$t('服务端口')"
                property="servicePort"
                required
              >
                <Input
                  v-model.trim="formModel.servicePort"
                  :min="1"
                  :precision="0"
                  type="number"
                />
                <div class="mt-[4px] text-[12px] leading-[20px] bkms-text-secondary">
                  {{ servicePortHint }}
                </div>
                <Alert
                  v-if="showServicePortChangeAlert"
                  class="mt-[12px]"
                  closable
                  theme="warning"
                  :title="$t('{0}已修改，保存后需重新部署才会生效。', [$t('服务端口')])"
                />
              </Form.FormItem>
            </ToggleCard>

            <ToggleCard
              class="mb-[24px]"
              content-class="!p-0 !mt-[12px]"
              :name="$t('可用环境')"
              type="normal"
            >
              <Alert
                v-if="isSpaceMode && !customAccessPoints.length"
                class="!mb-[12px]"
                theme="warning"
              >
                <template #title>
                  {{ $t('当前空间还没有北极星接入点。空间管理员新建接入点并勾选环境后，才能添加北极星配置。') }}
                  <a
                    class="ml-[4px] bkms-text-brand"
                    :href="accessPointRegisterHref"
                    rel="noopener noreferrer"
                    target="_blank"
                  >
                    {{ $t('去登记') }}
                  </a>
                </template>
              </Alert>
              <EnvGroupSelector
                v-if="scopeEnvSections.length < 2"
                v-model="formModel.scopeEnvNames"
                :env-list="envList"
                :get-env-disabled-reason="getScopeEnvDisabledReason"
              />
              <div
                v-else
                v-test="'polaris-config-access-point-field'"
              >
                <!-- 多个接入点时按接入点分区，标题是接入点全名，可折叠 -->
                <div
                  v-for="section in scopeEnvSections"
                  :key="section.key"
                  class="mb-[12px] overflow-hidden rounded-bkms-base border border-solid border-bkms-line-light"
                >
                  <div
                    class="flex h-[40px] cursor-pointer items-center gap-[8px] px-[12px] bkms-bg-head"
                    @click="toggleScopeSection(section.key)"
                  >
                    <i
                      class="bkms-icon text-[16px] bkms-text-body"
                      :class="isScopeSectionExpanded(section.key) ? 'bkms-icon-down-shape' : 'bkms-icon-right-shape'"
                    ></i>
                    <span class="text-[12px] font-bold bkms-text-title">{{ section.title }}</span>
                    <span
                      v-if="section.selectedCount"
                      class="text-[12px] bkms-text-secondary"
                    >
                      {{ $t('已选 {0} 个', [section.selectedCount]) }}
                    </span>
                  </div>
                  <div
                    v-show="isScopeSectionExpanded(section.key)"
                    class="p-[12px]"
                  >
                    <EnvGroupSelector
                      v-model="formModel.scopeEnvNames"
                      :env-list="section.envs"
                      :get-env-disabled-reason="getScopeEnvDisabledReason"
                    />
                  </div>
                </div>
                <div
                  v-for="item in unselectableScopeEnvs"
                  :key="item.reason"
                  class="mt-[12px] text-[12px] leading-[20px] bkms-text-secondary"
                >
                  {{ $t('{0} 不能选：{1}', [item.names.join('、'), item.reason]) }}
                </div>
              </div>
            </ToggleCard>

            <ToggleCard
              :name="$t('北极星信息')"
              type="normal"
            >
              <!-- 类型 -->
              <Form.FormItem
                v-test="'polaris-config-type-options'"
                :label="$t('类型')"
                property="createNewService"
                required
              >
                <Radio.Group
                  v-model="formModel.createNewService"
                  class="polaris-type-radio flex w-full"
                  :disabled="isEditMode"
                >
                  <Radio.Button
                    class="flex-1"
                    :label="true"
                  >
                    {{ $t('平台自动生成') }}
                  </Radio.Button>
                  <Radio.Button
                    class="flex-1"
                    :label="false"
                  >
                    {{ $t('从现有引入') }}
                  </Radio.Button>
                </Radio.Group>
              </Form.FormItem>

              <!-- 连接信息与连通测试 -->
              <div
                ref="connectionBlockRef"
                class="mb-[24px] rounded-bkms-base bkms-bg-page p-[16px]"
              >
                <Form.FormItem
                  v-test="'polaris-config-namespace-options'"
                  :label="$t('北极星环境类型')"
                  property="polarisNamespace"
                  required
                >
                  <div
                    v-if="isSpaceMode && namespacesLoading"
                    class="h-[32px] leading-[32px] text-[12px] bkms-text-secondary"
                  >
                    {{ $t('正在读取北极星上的命名空间…') }}
                  </div>
                  <div
                    v-else-if="isSpaceMode && !polarisEnvTypes.length"
                    class="h-[32px] leading-[32px] text-[12px] bkms-text-secondary"
                  >
                    {{
                      formModel.polarisAccessPointID
                        ? $t('没有读到命名空间，请在空间设置里检查该接入点的连通状态')
                        : $t('先选择可用环境')
                    }}
                  </div>
                  <Radio.Group
                    v-else
                    v-model="formModel.polarisNamespace"
                    class="w-full flex-wrap gap-x-[24px]"
                    :disabled="isEditMode"
                  >
                    <Radio
                      v-for="env in polarisEnvTypes"
                      :key="env"
                      class="!ml-0 max-w-full !whitespace-normal [overflow-wrap:anywhere] [&_.bk-radio-input]:shrink-0"
                      :label="env"
                    />
                  </Radio.Group>
                </Form.FormItem>

                <div class="flex items-start gap-[16px]">
                  <Form.FormItem
                    v-test="'polaris-config-service-name-field'"
                    class="polaris-connection-item min-w-0 flex-1 !mb-0"
                    :label="$t('北极星服务名')"
                    property="polarisName"
                    required
                  >
                    <Input
                      v-model.trim="formModel.polarisName"
                      :placeholder="$t('请输入数字、英文字母、.、-、_，长度不超过128个字符')"
                      :readonly="isEditMode"
                    />
                  </Form.FormItem>
                  <Form.FormItem
                    v-if="isImportedService && tokenRequired"
                    v-test="'polaris-config-import-token-field'"
                    class="polaris-connection-item min-w-0 flex-1 !mb-0"
                    :label="$t('北极星Token')"
                    property="polarisToken"
                    required
                  >
                    <Input
                      v-model.trim="formModel.polarisToken"
                      :placeholder="$t('请输入北极星Token')"
                    />
                    <Alert
                      v-if="showPolarisTokenChangeAlert"
                      class="mt-[12px]"
                      closable
                      theme="warning"
                      :title="$t('{0}已修改，保存后需重新部署才会生效。', [$t('北极星Token')])"
                    />
                  </Form.FormItem>
                </div>
                <template v-if="isImportedService">
                  <Button
                    class="mt-[8px]"
                    :loading="connectionStatus === 'loading'"
                    text
                    theme="primary"
                    @click="handleConnectivityTest"
                  >
                    {{ $t('连通测试') }}
                  </Button>
                  <p
                    v-if="connectionRequired && !connected"
                    class="mt-[4px] text-[12px] text-bkms-danger-2"
                  >
                    {{ $t('请先完成连通测试并通过后再提交') }}
                  </p>
                  <Alert
                    v-if="connected || connectionStatus === 'error'"
                    class="mt-[8px]"
                    :theme="connected ? 'success' : 'error'"
                  >
                    <template #title>
                      <span v-if="connected">
                        {{ $t('连接成功') }}，
                        <i18n-t
                          keypath="已成功连接到北极星服务 {0}"
                          tag="span"
                        >
                          <strong>{{ formModel.polarisNamespace }}/{{ formModel.polarisName }}</strong>
                        </i18n-t>
                      </span>
                      <span v-else>{{ $t('连接失败') }}，{{ connectionError }}</span>
                    </template>
                  </Alert>
                </template>
              </div>

              <Form.FormItem
                v-if="formModel.createNewService"
                v-test="'polaris-config-auto-owner-field'"
                :label="$t('北极星负责人')"
                property="operator"
                required
              >
                <UserSelector
                  v-model="formModel.operator"
                  class="w-[552px]"
                  :clearable="!isEditMode"
                  multiple
                />
                <template v-if="!isEditMode">
                  <span class="bkms-text-secondary">{{ $t('可快捷填入') }}: </span>
                  <Button
                    text
                    theme="primary"
                    @click="handleFillOperator('admin')"
                  >
                    <i class="bkms-icon bkms-icon-usergroup text-[14px]"></i>
                    <span class="ml-[4px]">{{ $t('所有管理员') }}</span>
                  </Button>
                  <Button
                    class="ml-[12px]"
                    text
                    theme="primary"
                    @click="handleFillOperator('sre')"
                  >
                    <i class="bkms-icon bkms-icon-usergroup text-[14px]"></i>
                    <span class="ml-[4px]">{{ $t('所有SRE') }}</span>
                  </Button>
                  <Button
                    class="ml-[12px]"
                    text
                    theme="primary"
                    @click="handleFillOperator('developer')"
                  >
                    <i class="bkms-icon bkms-icon-usergroup text-[14px]"></i>
                    <span class="ml-[4px]">{{ $t('所有开发者') }}</span>
                  </Button>
                </template>
              </Form.FormItem>

              <!-- 生效方式 -->
              <Form.FormItem
                :label="$t('生效方式')"
                property="registerMode"
                required
              >
                <Radio.Group
                  v-model="formModel.registerMode"
                  v-bk-tooltips="{
                    content: $t('生效方式创建后不可修改。切换后环境变量会突然出现或消失，可能影响已运行的实例。'),
                    disabled: !isEditMode,
                  }"
                  class="flex w-full flex-col gap-[8px]"
                  :disabled="isEditMode"
                >
                  <div
                    class="w-full border border-solid rounded-bkms-base px-[16px] py-[8px] transition-colors duration-200"
                    :class="[
                      formModel.registerMode === 'immediate'
                        ? 'bkms-line-active bkms-bg-brand-soft'
                        : 'bkms-line-default bkms-bg-card',
                      isEditMode ? 'cursor-not-allowed' : 'cursor-pointer hover:bkms-line-active',
                    ]"
                    @click="handleSelectRegisterMode('immediate')"
                  >
                    <Radio
                      class="!m-0 !h-auto !flex items-center whitespace-normal"
                      :disabled="isEditMode"
                      label="immediate"
                    >
                      {{ $t('立即生效') }}
                    </Radio>
                  </div>
                  <div
                    class="w-full border border-solid rounded-bkms-base px-[16px] py-[8px] transition-colors duration-200"
                    :class="[
                      formModel.registerMode === 'on_deploy'
                        ? 'bkms-line-active bkms-bg-brand-soft'
                        : 'bkms-line-default bkms-bg-card',
                      isEditMode ? 'cursor-not-allowed' : 'cursor-pointer hover:bkms-line-active',
                    ]"
                    @click="handleSelectRegisterMode('on_deploy')"
                  >
                    <Radio
                      class="!m-0 !h-auto !flex items-center whitespace-normal"
                      :disabled="isEditMode"
                      label="on_deploy"
                    >
                      <span class="inline-flex flex-wrap items-center gap-x-[8px] leading-[20px]">
                        <span class="shrink-0 bkms-text-body">{{ $t('下次部署生效') }}</span>
                        <span class="text-[12px] leading-[20px] bkms-text-secondary">
                          {{ $t('部署后才将实例注册到北极星，同时注入北极星 Token、服务端口等内容到应用环境变量中') }}
                        </span>
                      </span>
                    </Radio>
                  </div>
                </Radio.Group>
                <div class="mt-[4px] text-[12px] leading-[20px] bkms-text-secondary">
                  <span>{{ $t('实例何时注册、摘除北极星，还受生命周期和健康探针影响') }}</span>
                  <a
                    class="ml-[8px] bkms-text-brand"
                    :href="instanceLifecycleDocUrl"
                    rel="noopener noreferrer"
                    target="_blank"
                  >
                    {{ $t('参考文档') }}
                    <Share class="ml-[2px] align-[-2px]" />
                  </a>
                </div>
              </Form.FormItem>

              <!-- 健康检查 -->
              <Form.FormItem
                :label="$t('健康检查')"
                property="enableHealthCheck"
              >
                <div class="flex items-center gap-[10px]">
                  <Switcher
                    v-model="formModel.enableHealthCheck"
                    class="shrink-0"
                    theme="primary"
                  />
                  <div
                    v-if="showHealthCheckTip"
                    class="text-[12px] leading-[20px] bkms-text-secondary"
                  >
                    <i18n-t
                      v-if="isImmediateRegister(formModel)"
                      keypath="需要业务主动完成心跳上报 {0}"
                      tag="span"
                    >
                      <a
                        class="bkms-text-brand"
                        :href="heartbeatDocUrl"
                        rel="noopener noreferrer"
                        target="_blank"
                      >
                        {{ $t('参考文档') }}
                        <Share class="ml-[2px] align-[-2px]" />
                      </a>
                    </i18n-t>
                    <span v-else>
                      {{ $t('平台会自动在框架配置文件追加服务注册信息，由 tRPC 框架自动完成心跳上报') }}
                    </span>
                  </div>
                </div>
              </Form.FormItem>

              <!-- 权重因子：开启后关联环境才可配置动态权重；空间自建接入点没有服务端插件 -->
              <Form.FormItem
                v-if="supportsWeightFactor"
                v-test="'polaris-config-auto-weight-factor-field'"
                :label="$t('权重因子')"
              >
                <div class="flex items-center gap-[10px]">
                  <span
                    v-bk-tooltips="{
                      content: $t('请先完成连通测试后再修改权重因子'),
                      disabled:
                        !isImportedService || (!connectionTestRequired && connectionStatus !== 'loading') || connected,
                    }"
                    class="inline-flex shrink-0"
                  >
                    <Switcher
                      v-model="formModel.enableWeightFactor"
                      :disabled="
                        isImportedService && ((connectionTestRequired && !connected) || connectionStatus === 'loading')
                      "
                      theme="primary"
                    />
                  </span>
                  <div class="text-[12px] leading-[20px] bkms-text-secondary">
                    <span>{{ $t('按实例机型动态分配流量。开启后，可在关联环境中打开「动态权重」') }}</span>
                    <a
                      class="ml-[8px] bkms-text-brand"
                      :href="weightFactorDocUrl"
                      rel="noopener noreferrer"
                      target="_blank"
                    >
                      {{ $t('参考文档') }}
                      <Share class="ml-[2px] align-[-2px]" />
                    </a>
                  </div>
                </div>
                <div ref="mismatchBlockRef">
                  <Alert
                    v-if="weightFactorMismatch"
                    class="mt-[8px]"
                    theme="warning"
                  >
                    <template #title>
                      {{ $t('权重因子与北极星线上配置不一致') }}
                      <Button
                        class="ml-[8px]"
                        text
                        theme="primary"
                        @click="openWeightFactorDialog"
                      >
                        {{ $t('立即处理') }}
                      </Button>
                    </template>
                  </Alert>
                  <Alert
                    v-else-if="isImportedService && weightFactorResolution"
                    class="mt-[8px]"
                    theme="success"
                  >
                    <template #title>
                      {{ $t('处理方式') }}：{{
                        weightFactorResolution === 'keep' ? $t('使用北极星配置') : $t('使用平台配置，并覆盖北极星')
                      }}
                      <Button
                        class="ml-[8px]"
                        text
                        theme="primary"
                        @click="openWeightFactorDialog"
                      >
                        {{ $t('更改') }}
                      </Button>
                    </template>
                  </Alert>
                  <p
                    v-if="resolutionRequired && weightFactorRequiresResolution"
                    class="mt-[4px] text-[12px] text-bkms-danger-2"
                  >
                    {{ $t('请先处理权重因子与北极星线上配置的不一致') }}
                  </p>
                </div>
              </Form.FormItem>

              <!-- 服务标签 -->
              <Form.FormItem
                :label="$t('服务标签')"
                property="serviceLabels"
              >
                <template #label>
                  <span>{{ $t('服务标签') }}</span>
                  <i class="bkms-icon bkms-icon-warning-circle text-[14px] bkms-text-secondary ml-[4px]"></i>
                  <span class="bkms-text-secondary text-[12px] ml-[4px]">
                    {{ $t('服务标签支持通过表达式 {0} 引用环境变量', [expressTemplate]) }}
                  </span>
                </template>
                <FlexRow
                  class="mb-[12px]"
                  rclass="flex items-center"
                >
                  <template #left>
                    <Radio.Group
                      v-model="inputMode"
                      type="capsule"
                    >
                      <Radio.Button label="keyvalue">
                        <span class="flex items-center">
                          <i class="bkms-icon bkms-icon-single-column mr-[2px]"></i>
                          <span>{{ $t('表格模式') }}</span>
                        </span>
                      </Radio.Button>
                      <Radio.Button label="text">
                        <span class="flex items-center">
                          <span class="mr-[4px] h-[12px] leading-[12px] underline underline-offset-1">A</span>
                          <span>{{ $t('文本模式') }}</span>
                        </span>
                      </Radio.Button>
                    </Radio.Group>
                  </template>
                  <template #right>
                    <Copy
                      v-show="inputMode === 'text'"
                      class="cursor-pointer !hover:bkms-text-brand"
                      height="16"
                      :title="$t('复制')"
                      width="16"
                      @click.stop="handleCopyLabels"
                    />
                  </template>
                </FlexRow>
                <div v-show="inputMode === 'keyvalue'">
                  <KeyValue
                    v-model="formModel.serviceLabels"
                    @init:model-value="handleInitKeyValue"
                  />
                </div>
                <Input
                  v-show="inputMode === 'text'"
                  v-model="textContent"
                  :placeholder="$t('请输入参数名和参数值，如 {0}，多个参数换行分隔', ['key=value'])"
                  :rows="10"
                  type="textarea"
                />
              </Form.FormItem>
            </ToggleCard>
          </Form>
          <Alert
            v-if="saveError"
            class="mb-[16px]"
            theme="error"
            :title="saveError"
          />
        </div>
      </template>
      <template #aside>
        <ViewDefaultEnvVars
          ref="envVarRef"
          :border="false"
          :custom-request-fn="handleGetVarEnv"
          :env-list="envList"
        />
      </template>
    </CollapsibleAsideLayout>
    <!-- 端口，北极星Token变更，部署提示 -->
    <PolarisRedeployTip
      v-else
      :config="redeployConfig"
      :env-list="envList"
      :loading="redeployChecking"
      @close="handleClose"
      @go-deploy="envName => emit('go-deploy', envName)"
      @no-redeploy="emit('no-redeploy')"
    />
    <template
      v-if="!showRedeployTip"
      #footer
    >
      <div class="flex items-center">
        <Button
          class="min-w-[88px]"
          :loading="confirmLoading"
          theme="primary"
          @click="handleSave"
        >
          {{ $t('确定') }}
        </Button>
        <Button
          class="min-w-[88px] ml-[8px]"
          :disabled="confirmLoading"
          @click="handleClose"
        >
          {{ $t('取消') }}
        </Button>
      </div>
    </template>
  </Sideslider>
  <PolarisWeightFactorDialog
    v-if="weightFactorRemote"
    v-model:is-show="weightFactorDialogVisible"
    :enabled="!!formModel.enableWeightFactor"
    :mode="weightFactorDialogMode"
    :namespace="formModel.polarisNamespace"
    :remote="weightFactorRemote"
    :resolution="weightFactorResolution"
    :service-name="formModel.polarisName"
    @cancel="handleWeightFactorDialogCancel"
    @confirm="handleWeightFactorDialogConfirm"
  />
</template>

<script setup lang="ts">
  import { computed, nextTick, onScopeDispose, ref, watch } from 'vue';

  import { Alert, Button, Form, Input, Message, Radio, Sideslider, Switcher } from 'bkui-vue';
  import { Copy, Share } from 'bkui-vue/lib/icon';
  import { useI18n } from 'vue-i18n';
  import { useRouter } from 'vue-router';
  import { EnvOutput } from '~/@types/v1/env';
  import {
    CreateAppPolarisConfigInput,
    CreateAppPolarisConfigRequest,
    PatchAppPolarisConfigRequest,
    PolarisConfigOutputObj,
  } from '~/@types/v1/polaris-config';
  import { PolarisAccessPointService } from '~/api/modules/polaris-access-point';
  import { EnvvarsService, PolarisConfigService } from '~/api/modules/v1';
  import { WorkspaceService } from '~/api/modules/v1/workspace';
  import { BKMS_REGEX, DOC_LINKS } from '~/common/const';
  import { POLARIS_MENU_NAME, POLARIS_SYSTEM_NAMESPACE } from '~/common/polaris-operator';
  import { copyText } from '~/common/util';
  import EnvGroupSelector from '~/components/env-group-selector.vue';
  import KeyValue from '~/components/key-value.vue';
  import { useFocusOnErrorField } from '~/composables/use-focus-on-error-field';
  import { isFederationEnv } from '~/composables/use-is-federation-env';
  import useLeaveConfirm from '~/composables/use-leave-confirm';
  import usePolarisAccessPoints, {
    DEFAULT_POLARIS_NAMESPACES,
    getConfigAccessPointID,
    getEnvAccessPointID,
    PLATFORM_DEFAULT_SELECT_VALUE,
  } from '~/composables/use-polaris-access-points';
  import { useAppDetail } from '~/stores/app-detail';
  import { useUserStore } from '~/stores/user';

  import PolarisRedeployTip from './polaris-redeploy-tip.vue';
  import PolarisWeightFactorDialog from './polaris-weight-factor-dialog.vue';
  import { isImmediateRegister } from './redeploy-utils';
  import { useImportedPolaris } from './use-imported-polaris';

  import type { WeightFactorResolution } from './use-imported-polaris';
  import type { ListWorkspaceRolesOutput, ListWorkspaceRolesRequest } from '~/@types/v1/workspace';

  const expressTemplate = '${{ env.<Key> }}';

  /** 为搭配UserSelector使用，operator类型在前端应为string[]，接口需要转换为string */

  type FormModelType = Partial<
    Omit<CreateAppPolarisConfigRequest, 'operator'> & { operator: string[]; polarisAccessPointID: string }
  >;

  const isShow = defineModel<boolean>('isShow');
  const props = withDefaults(
    defineProps<{
      editData?: PolarisConfigOutputObj; // 编辑时传入的数据
      envList: EnvOutput[];
      redeployChecking?: boolean;
      redeployConfig?: PolarisConfigOutputObj;
    }>(),
    {
      redeployChecking: false,
    },
  );
  const emit = defineEmits<{
    (e: 'confirm', payload: { configName?: string; mode: 'create' | 'edit'; needsRedeployTip?: boolean }): void;
    (e: 'go-deploy', envName?: string): void;
    (e: 'no-redeploy'): void;
  }>();

  const { t } = useI18n();
  const appDetailStore = useAppDetail();
  const userStore = useUserStore();
  const { focusOnErrorField } = useFocusOnErrorField();

  // 角色成员映射表 { admin: [...], developer: [...], sre: [...], operator: [...] }
  const memberRoleMap = ref<Record<string, string[]>>({});

  // 获取工作空间下角色成员组列表
  async function fetchRoleMemberGroups() {
    const workspaceID = appDetailStore.appDetail?.workspaceID;
    if (!workspaceID) return;
    try {
      const res = await WorkspaceService.listWorkspaceRoles<ListWorkspaceRolesRequest, ListWorkspaceRolesOutput>(
        { workspaceID },
        { needRes: true },
      );
      const map: Record<string, string[]> = {};
      (res.data ?? []).forEach(role => {
        if (role.roleCode) map[role.roleCode] = role.members ?? [];
      });
      memberRoleMap.value = map;
    } catch (error) {
      console.error(error);
    }
  }
  function handleFillOperator(roleCode: string) {
    const members = memberRoleMap.value[roleCode] || [];
    if (members.length === 0) {
      Message({
        message: t('该角色下暂无成员'),
        theme: 'warning',
      });
      return;
    }
    formModel.value.operator = [...members];
  }
  const formRef = ref();
  const validating = ref(false);
  const isEditMode = computed(() => !!props.editData);
  const isEditSaved = ref(false);
  const needsRedeployTipAfterSave = ref(false);
  const isCollaspeAside = ref(true);
  const envVarRef = ref();
  const showRedeployTip = computed(
    () => needsRedeployTipAfterSave.value && isEditSaved.value && (props.redeployChecking || !!props.redeployConfig),
  );
  // 侧栏宽度
  const sliderWidth = computed(() => (showRedeployTip.value || isCollaspeAside.value ? 960 : 1400));
  const heartbeatDocUrl = `${window.BK_DOC_URL}${DOC_LINKS.POLARIS_HEARTBEAT}`;
  const weightFactorDocUrl = `${window.BK_DOC_URL}${DOC_LINKS.POLARIS_DYNAMIC_WEIGHT}`;
  const instanceLifecycleDocUrl = `${window.BK_DOC_URL}${DOC_LINKS.POLARIS_INSTANCE_LIFECYCLE}`;

  const router = useRouter();
  const { customAccessPoints, getAccessPoint, getAccessPointName, accessPointEnabled, isSpaceMode } =
    usePolarisAccessPoints(() => appDetailStore.appDetail?.workspaceID);
  const accessPointRegisterHref = computed(
    () =>
      router.resolve({
        name: 'basicItem',
        params: { space: appDetailStore.appDetail?.workspaceID, menuName: POLARIS_MENU_NAME },
      }).href,
  );
  const currentAccessPoint = computed(() => getAccessPoint(formModel.value.polarisAccessPointID));
  /** 空间接入点的命名空间实时从北极星读取，平台不保存 */
  const liveNamespaces = ref<string[]>([]);
  const namespacesLoading = ref(false);
  // 北极星环境类型选项：平台北极星固定几个命名空间，空间接入点用北极星上已有的
  const polarisEnvTypes = computed(() => {
    if (!isSpaceMode.value) return DEFAULT_POLARIS_NAMESPACES;
    const current = formModel.value.polarisNamespace;
    return current && !liveNamespaces.value.includes(current)
      ? [current, ...liveNamespaces.value]
      : liveNamespaces.value;
  });
  // 空间自建接入点由平台统一持有访问凭证，添加和编辑都不再要求填写 Token；平台北极星仅在开启客户端鉴权时需要
  const tokenRequired = computed(() => !isSpaceMode.value && (currentAccessPoint.value?.enableClientAuth ?? true));
  /** 权重因子依赖平台北极星的服务端插件，空间接入点没有 */
  const supportsWeightFactor = computed(() => !isSpaceMode.value);

  const defaultFormValue = ref<FormModelType>({
    instanceKey: '',
    servicePort: undefined,
    scopeEnvNames: [],
    createNewService: false,
    registerMode: undefined,
    enableHealthCheck: false,
    enableWeightFactor: false,
    polarisToken: '',
    polarisName: '',
    polarisNamespace: '' as CreateAppPolarisConfigInput['polarisNamespace'],
    serviceLabels: {},
    operator: userStore.userInfo.user_id ? [userStore.userInfo.user_id] : [],
    polarisAccessPointID: '',
  });
  const formModel = ref<FormModelType>({ ...defaultFormValue.value });

  const showHealthCheckTip = computed(
    () => formModel.value.registerMode !== undefined && !!formModel.value.enableHealthCheck,
  );
  const isImportedService = computed(() => !formModel.value.createNewService);
  // 与连通测试校验、useImportedPolaris 的失效字段保持一致，避免漏判连接目标变化。
  const connectionFieldsChanged = computed(
    () =>
      isEditMode.value &&
      (formModel.value.polarisName !== props.editData?.polarisName ||
        formModel.value.polarisNamespace !== props.editData?.polarisNamespace ||
        formModel.value.polarisToken !== props.editData?.polarisToken),
  );
  const connectionTestRequired = computed(() => !isEditMode.value || connectionFieldsChanged.value);
  // 开关比对基线：表单初始化与连通测试回填都会同步，使 weightFactorChanged 只反映用户手动调整。
  const weightFactorBaseline = ref(false);
  const weightFactorChanged = computed(
    () => isEditMode.value && formModel.value.enableWeightFactor !== weightFactorBaseline.value,
  );

  const servicePortHint = computed(() =>
    isImmediateRegister(formModel.value)
      ? t('立即生效时，服务端口不会写入环境变量')
      : t('服务端口会写入到应用的环境变量 {0}_serviceport 中', [formModel.value.instanceKey || t('实例名称')]),
  );

  // 立即生效模式不依赖环境变量，端口与 Token 变更均无需重新部署。
  const showServicePortChangeAlert = computed(() => {
    if (!isEditMode.value || isImmediateRegister(formModel.value)) return false;
    const currentPort = formModel.value.servicePort ? Number(formModel.value.servicePort) : '';
    const originalPort = props.editData?.servicePort ? Number(props.editData.servicePort) : '';
    return currentPort !== originalPort;
  });

  // 编辑模式下，北极星 Token 与原始值不一致时提示需重新部署
  const showPolarisTokenChangeAlert = computed(() => {
    if (!isEditMode.value || formModel.value.createNewService || isImmediateRegister(formModel.value)) return false;
    return String(formModel.value.polarisToken || '') !== String(props.editData?.polarisToken || '');
  });

  const hasRedeployFieldChanged = computed(() => showServicePortChangeAlert.value || showPolarisTokenChangeAlert.value);

  const importedPolaris = useImportedPolaris({
    active: () => !!isShow.value,
    editMode: () => isEditMode.value,
    imported: () => isImportedService.value,
    enabled: computed({
      get: () => formModel.value.enableWeightFactor,
      set: value => {
        formModel.value.enableWeightFactor = value;
      },
    }),
    // 回填线上状态不计入用户修改；基线同步回填值，避免后续把回填当成用户调整。
    hydrate: enabled =>
      withPausedWatch(() => {
        formModel.value.enableWeightFactor = enabled;
        weightFactorBaseline.value = enabled;
      }),
    target: () => ({
      appID: appDetailStore.appID,
      polarisName: formModel.value.polarisName || '',
      polarisNamespace: formModel.value.polarisNamespace!,
      polarisToken: formModel.value.polarisToken || '',
      // 引入服务按接入点查询，后端未就绪时该字段会被忽略
      accessPointID: formModel.value.polarisAccessPointID || undefined,
    }),
    tokenRequired: () => tokenRequired.value,
  });
  // 覆盖公式时开关可能不变，覆盖意图也须纳入未保存检测。
  const overwriteWeightFactor = computed(() => importedPolaris.resolution.value === 'overwrite');
  const { confirmBox, forceCleanDirtyTag, withPausedWatch } = useLeaveConfirm(
    computed(() => ({
      ...formModel.value,
      overwriteWeightFactor: overwriteWeightFactor.value,
    })),
  );
  const {
    connected,
    connectionError,
    mismatch: weightFactorMismatch,
    remote: weightFactorRemote,
    requiresResolution: weightFactorRequiresResolution,
    resolution: weightFactorResolution,
    saveError,
    status: connectionStatus,
  } = importedPolaris;
  const confirmLoading = computed(() => validating.value || importedPolaris.submitting.value);
  const connectionRequired = ref(false);
  const resolutionRequired = ref(false);
  const connectionBlockRef = ref<HTMLElement>();
  const mismatchBlockRef = ref<HTMLElement>();
  const weightFactorDialogVisible = ref(false);
  const weightFactorDialogMode = ref<'change' | 'conflict'>('conflict');
  let resolveWeightFactorChange: ((confirmed: boolean) => void) | undefined;

  // 用 Promise 将弹窗接入保存流程；取消时中止本次保存。
  function confirmWeightFactorChange() {
    weightFactorDialogMode.value = 'change';
    weightFactorDialogVisible.value = true;
    return new Promise<boolean>(resolve => {
      resolveWeightFactorChange = resolve;
    });
  }

  function handleWeightFactorDialogCancel() {
    resolveWeightFactorChange?.(false);
    resolveWeightFactorChange = undefined;
    weightFactorDialogVisible.value = false;
  }

  onScopeDispose(handleWeightFactorDialogCancel);

  // 差异处理只记录选择，修改确认只放行当前保存。
  function handleWeightFactorDialogConfirm(action: WeightFactorResolution) {
    if (weightFactorDialogMode.value === 'change') resolveWeightFactorChange?.(true);
    else importedPolaris.resolve(action);
    resolveWeightFactorChange = undefined;
    weightFactorDialogVisible.value = false;
  }

  function openWeightFactorDialog() {
    weightFactorDialogMode.value = 'conflict';
    weightFactorDialogVisible.value = true;
  }

  // 连接目标失效时同时关闭弹窗，防止旧确认用于另一个服务或 Token。
  watch(connectionStatus, status => {
    if (status !== 'success') handleWeightFactorDialogCancel();
  });

  async function handleConnectivityTest() {
    if (confirmLoading.value || connectionStatus.value === 'loading') return;
    // 测试只校验连接字段，保存时再校验完整表单。
    const fields = ['polarisNamespace', 'polarisName', ...(tokenRequired.value ? ['polarisToken'] : [])];
    const valid = await formRef.value.validate(fields).catch(() => false);
    if (!valid) {
      focusOnErrorField();
      return;
    }
    await importedPolaris.testConnection({
      preserveEnabled: weightFactorChanged.value && !connectionFieldsChanged.value,
    });
  }

  // 表单验证规则
  const rules = {
    polarisNamespace: [{ required: true, message: t('请先选择北极星环境类型'), trigger: 'change' }],
    instanceKey: [
      {
        validator: (value: string) => BKMS_REGEX.instanceKeyNoLimitRegex.test(value),
        message: t('实例名称格式不正确，需以字母开头，只能包含字母、数字、下划线'),
        trigger: 'blur',
      },
    ],
    servicePort: [
      {
        validator: (value: number | string) => {
          const num = Number(value);
          return num >= 1 && num <= 65535;
        },
        message: t('请输入1-65535之间的端口号'),
        trigger: 'blur',
      },
    ],
    registerMode: [
      {
        required: true,
        validator: (value?: CreateAppPolarisConfigInput['registerMode']) =>
          isEditMode.value || value === 'immediate' || value === 'on_deploy',
        message: t('请选择生效方式'),
        trigger: 'change',
      },
    ],
    polarisToken: [
      {
        validator: (value: string) => {
          if (!formModel.value.createNewService && tokenRequired.value) {
            return !!value?.trim();
          }
          return true;
        },
        message: t('北极星Token不能为空'),
        trigger: 'blur',
      },
    ],
    polarisName: [
      {
        validator: (value: string) => BKMS_REGEX.polarisServiceNameRegex.test(value),
        message: t('请输入数字、英文字母、.、-、_，长度不超过128个字符'),
        trigger: 'blur',
      },
    ],
    operator: [
      {
        required: true,
        message: t('北极星负责人不能为空'),
        trigger: 'blur',
      },
    ],
  };

  /** 多个接入点时分区的折叠状态，未记录的默认展开 */
  const collapsedScopeSections = ref<Record<string, boolean>>({});

  function isScopeSectionExpanded(key: string) {
    return !collapsedScopeSections.value[key];
  }

  /**
   * 未绑定接入点、联邦集群的环境选不了，不进筛选和环境网格，原因列在下面。
   */
  function isUnselectableScopeEnv(env: EnvOutput) {
    return isFederationEnv(env) || (isSpaceMode.value && !getEnvAccessPointID(env));
  }

  function toggleScopeSection(key: string) {
    collapsedScopeSections.value[key] = !isScopeSectionExpanded(key);
  }

  const scopeEnvSections = computed(() => {
    if (!accessPointEnabled.value) return [];
    const selected = new Set(formModel.value.scopeEnvNames || []);
    const byAccessPoint = new Map<string, EnvOutput[]>();
    props.envList
      .filter(env => !isUnselectableScopeEnv(env))
      .forEach(env => {
        const id = getEnvAccessPointID(env);
        byAccessPoint.set(id, [...(byAccessPoint.get(id) || []), env]);
      });
    if (byAccessPoint.size < 2) return [];
    return [...byAccessPoint].map(([id, envs]) => ({
      envs,
      key: id || PLATFORM_DEFAULT_SELECT_VALUE,
      selectedCount: envs.filter(env => !!env.name && selected.has(env.name)).length,
      title: getAccessPointName(id),
    }));
  });

  const unselectableScopeEnvs = computed(() => {
    const byReason = new Map<string, string[]>();
    props.envList.filter(isUnselectableScopeEnv).forEach(env => {
      const reason = isFederationEnv(env)
        ? t('暂不支持绑定联邦集群的环境')
        : t('还没有绑定北极星接入点，请联系空间管理员在空间设置里绑定');
      byReason.set(reason, [...(byReason.get(reason) || []), env.displayName || env.name || '']);
    });
    return [...byReason].map(([reason, names]) => ({ names, reason }));
  });

  /** 北极星暂不支持选择绑定联邦集群的环境。 */
  function getScopeEnvDisabledReason(env: EnvOutput) {
    if (isFederationEnv(env)) return t('暂不支持选择绑定联邦集群的环境');
    const envAccessPointID = getEnvAccessPointID(env);
    if (isSpaceMode.value && !envAccessPointID) {
      return t('该环境还没有绑定北极星接入点，请联系空间管理员在空间设置里绑定');
    }
    if (scopeAccessPointLock.value.locked && envAccessPointID !== scopeAccessPointLock.value.id) {
      return t(
        isEditMode.value
          ? '这条配置登记在「{0}」。这个环境连的是「{1}」，不能放进同一条。'
          : '已选的环境连着「{0}」。这个环境连的是「{1}」，一条配置只能选同一套北极星下的环境。',
        [getAccessPointName(scopeAccessPointLock.value.id), getAccessPointName(envAccessPointID)],
      );
    }
    return undefined;
  }

  /** 编辑时锁定已注册的实例；新建时锁定最先勾选的那个实例 */
  const scopeAccessPointLock = computed(() => {
    if (isEditMode.value) return { id: formModel.value.polarisAccessPointID || '', locked: true };
    const firstName = formModel.value.scopeEnvNames?.[0];
    const env = props.envList.find(item => item.name === firstName);
    if (!firstName || !env) return { id: '', locked: false };
    return { id: getEnvAccessPointID(env), locked: true };
  });

  /** 新建时只保留同一个实例下的环境，全选也不会把别的实例带上 */
  watch(
    () => formModel.value.scopeEnvNames,
    names => {
      if (isEditMode.value) return;
      const selected = names || [];
      if (!selected.length) {
        formModel.value.polarisAccessPointID = '';
        return;
      }
      const firstEnv = props.envList.find(item => item.name === selected[0]);
      const accessPointID = firstEnv ? getEnvAccessPointID(firstEnv) : '';
      formModel.value.polarisAccessPointID = accessPointID;
      const allowed = selected.filter(name => {
        const env = props.envList.find(item => item.name === name);
        return !!env && getEnvAccessPointID(env) === accessPointID;
      });
      if (allowed.length !== selected.length) formModel.value.scopeEnvNames = allowed;
    },
  );

  watch(
    () => formModel.value.polarisAccessPointID,
    () => {
      if (!supportsWeightFactor.value) formModel.value.enableWeightFactor = false;
    },
  );

  watch(
    [isSpaceMode, () => formModel.value.polarisAccessPointID] as const,
    async ([spaceMode, accessPointID], _oldValue, onCleanup) => {
      let stale = false;
      onCleanup(() => {
        stale = true;
      });
      liveNamespaces.value = [];
      if (!spaceMode || !accessPointID) return;
      namespacesLoading.value = true;
      try {
        const namespaces = await PolarisAccessPointService.listNamespaces(
          {
            workspaceID: appDetailStore.appDetail?.workspaceID || '',
            accessPointID,
          },
          { interceptorErr: false },
        );
        if (stale) return;
        // 北极星自身服务所在的系统命名空间不作为可选环境
        liveNamespaces.value = namespaces.filter(ns => ns !== POLARIS_SYSTEM_NAMESPACE);
      } catch {
        if (!stale) liveNamespaces.value = [];
      } finally {
        if (!stale) namespacesLoading.value = false;
      }
      if (
        stale ||
        !isEditMode.value ||
        !formModel.value.polarisNamespace ||
        liveNamespaces.value.includes(formModel.value.polarisNamespace)
      ) {
        return;
      }
      formModel.value.polarisNamespace = '' as CreateAppPolarisConfigInput['polarisNamespace'];
    },
    { immediate: true },
  );

  function handleBeforeClose() {
    if (confirmLoading.value) return false;
    return confirmBox();
  }

  async function handleClose() {
    if (await handleBeforeClose()) {
      isShow.value = false;
      isEditSaved.value = false;
      needsRedeployTipAfterSave.value = false;
      formRef.value?.clearValidate?.();
      inputMode.value = 'keyvalue';
      textContent.value = '';
      handleWeightFactorDialogCancel();
    }
  }

  // 获取环境变量
  function handleGetVarEnv(env: string) {
    return EnvvarsService.listAppEnvVars({
      appID: appDetailStore.appID,
      envName: env,
    });
  }

  /**
   * @description 初始化会update两次,这里的formData.selector不好用watch + once清除DirtyTag
   * 故选择让KeyValue抛出init方法，作为初始化成功的钩子，从而清除formChange的dirtyTag
   */
  function handleInitKeyValue() {
    forceCleanDirtyTag();
  }

  let refreshed = false;
  function handleRefreshEnvVar() {
    envVarRef.value?.reRefreshTable();
  }

  // 选择生效方式
  function handleSelectRegisterMode(registerMode: NonNullable<CreateAppPolarisConfigInput['registerMode']>) {
    if (isEditMode.value) return;
    formModel.value.registerMode = registerMode;
  }

  async function handleToggleisCollaspeAside() {
    isCollaspeAside.value = !isCollaspeAside.value;
    if (!isCollaspeAside.value && !refreshed) {
      setTimeout(() => {
        handleRefreshEnvVar();
        refreshed = true;
      }, 300);
    }
  }

  // 初始化表单数据
  function initFormData() {
    collapsedScopeSections.value = {};
    if (props.editData) {
      // 编辑模式：填充现有数据
      formModel.value = {
        instanceKey: props.editData?.instanceKey,
        servicePort: props.editData?.servicePort,
        scopeEnvNames: props.editData?.scopeEnvNames || [],
        createNewService: Boolean(props.editData?.depSvcInstID),
        registerMode: props.editData?.registerMode === 'immediate' ? 'immediate' : 'on_deploy',
        enableHealthCheck: props.editData?.enableHealthCheck ?? false,
        enableWeightFactor: props.editData?.enableWeightFactor ?? false,
        polarisToken: props.editData?.polarisToken,
        polarisName: props.editData?.polarisName,
        polarisNamespace: props.editData?.polarisNamespace as CreateAppPolarisConfigInput['polarisNamespace'],
        serviceLabels: props.editData?.serviceLabels,
        operator: props.editData?.operator?.split(',') || [],
        polarisAccessPointID: getConfigAccessPointID(props.editData, props.envList),
      };
    } else {
      formModel.value = { ...defaultFormValue.value };
    }
    // 基线随表单初始化同步，保证 weightFactorChanged 只表示用户手动调整过开关。
    weightFactorBaseline.value = formModel.value.enableWeightFactor ?? false;
  }

  // 服务标签输入模式
  const inputMode = ref<'keyvalue' | 'text'>('keyvalue');
  const textContent = ref('');

  /** 将服务端口从字符串转为数字类型并回写表单，确保提交时端口值为 Number */
  function normalizeServicePort() {
    const servicePort = Number(formModel.value.servicePort);
    formModel.value.servicePort = servicePort;
    return servicePort;
  }

  // Record<string, string> 转文本
  function recordToText(data: Record<string, string>): string {
    return Object.entries(data)
      .filter(([key]) => key) // 只保留有 key 的行
      .map(([key, value]) => `${key}=${value}`)
      .join('\n');
  }

  // 文本转 Record<string, string>
  function textToRecord(text: string): Record<string, string> {
    if (!text.trim()) {
      return {};
    }

    const lines = text.split('\n');
    const result: Record<string, string> = {};

    for (const line of lines) {
      const trimmedLine = line.trim();

      // 跳过空行
      if (!trimmedLine) continue;

      // 查找等号分隔符
      const delimiterIndex = trimmedLine.indexOf('=');

      // 如果没有等号，或者等号在开头，忽略该行
      if (delimiterIndex <= 0) continue;

      const key = trimmedLine.substring(0, delimiterIndex).trim();
      const value = trimmedLine.substring(delimiterIndex + 1).trim();

      // 只添加有 key 的行（key 不为空）
      if (key) {
        result[key] = value;
      }
    }

    return result;
  }
  // 监听模式切换，进行数据同步
  watch(inputMode, async (newType, oldType) => {
    if (oldType === 'keyvalue' && newType === 'text') {
      // 从 keyvalue 切换到文本：同步 Record 数据到文本
      textContent.value = recordToText(formModel.value.serviceLabels || {});
    } else if (oldType === 'text' && newType === 'keyvalue') {
      // 从文本切换到 keyvalue：同步文本数据到 Record
      formModel.value.serviceLabels = textToRecord(textContent.value);
    }
  });

  /**
   * @description 复制服务标签
   */
  function handleCopyLabels() {
    copyText(textContent.value);
  }

  // 创建平台配置；引入服务省略权重因子，避免重复写入北极星。
  async function handleCreate() {
    const createNewService = !!formModel.value.createNewService;
    // 创建配置不需要传接入点，后端按生效环境所在集群的绑定推导
    const {
      enableWeightFactor,
      operator,
      polarisToken,
      polarisAccessPointID: _polarisAccessPointID,
      ...formData
    } = formModel.value;
    const requestParams: CreateAppPolarisConfigRequest = {
      appID: appDetailStore.appID,
      ...(formData as FormModelType),
      ...(createNewService ? { enableWeightFactor, operator: operator?.join(',') } : { polarisToken }),
      servicePort: normalizeServicePort(),
    } as CreateAppPolarisConfigRequest;
    await PolarisConfigService.createAppPolarisConfig(requestParams, { interceptorErr: false, needStatus: true });
  }

  // 校验失败时优先定位表单错误，其次定位连通或差异提示。
  async function handleSave() {
    if (confirmLoading.value || connectionStatus.value === 'loading') return;
    validating.value = true;
    let valid = false;
    try {
      valid = !!(await formRef.value.validate().catch(() => false));
      // 自动连通测试属于本次保存，测试期间保持表单锁定，避免提交混入后续编辑。
      if (valid && isImportedService.value && isEditMode.value && !connectionTestRequired.value && !connected.value) {
        await importedPolaris.testConnection({ preserveEnabled: weightFactorChanged.value });
      }
    } finally {
      validating.value = false;
    }
    connectionRequired.value = isImportedService.value && !connected.value;
    resolutionRequired.value = weightFactorRequiresResolution.value;
    if (!valid || connectionRequired.value || resolutionRequired.value) {
      await nextTick();
      if (!valid) focusOnErrorField();
      else
        (connectionRequired.value ? connectionBlockRef.value : mismatchBlockRef.value)?.scrollIntoView({
          block: 'center',
          behavior: 'smooth',
        });
      return;
    }
    if (inputMode.value === 'text') {
      formModel.value.serviceLabels = textToRecord(textContent.value);
    }
    const needsRedeployTip = isEditMode.value && hasRedeployFieldChanged.value;
    // 需要修改远端时先写北极星，平台保存成功后才进入完成流程。
    const result = await importedPolaris.save(
      isEditMode.value ? handleUpdate : handleCreate,
      confirmWeightFactorChange,
    );
    if (result === 'remote-changed' && weightFactorRequiresResolution.value) openWeightFactorDialog();
    if (result !== 'saved') return;
    forceCleanDirtyTag(() => {
      if (isEditMode.value) {
        needsRedeployTipAfterSave.value = needsRedeployTip;
        isEditSaved.value = needsRedeployTip;
        emit('confirm', { mode: 'edit', configName: props.editData?.name || '', needsRedeployTip });
        if (needsRedeployTip) return;
      } else {
        emit('confirm', { mode: 'create' });
      }
      Message({ message: t('操作成功'), theme: 'success' });
      void handleClose();
    });
  }

  // 更新平台配置；引入服务的权重因子由独立接口处理。
  async function handleUpdate() {
    const operator = formModel.value.operator?.join(',');
    const createNewService = !!formModel.value.createNewService;
    const params: PatchAppPolarisConfigRequest = {
      appID: appDetailStore.appID,
      configName: props.editData?.name || '',
      servicePort: normalizeServicePort(),
      enableHealthCheck: formModel.value.enableHealthCheck,
      ...(createNewService ? { enableWeightFactor: formModel.value.enableWeightFactor } : {}),
      serviceLabels: formModel.value.serviceLabels,
      instanceKey: formModel.value.instanceKey || '',
      polarisToken: formModel.value.polarisToken,
      scopeEnvNames: formModel.value.scopeEnvNames as string[],
      ...(createNewService && operator !== props.editData?.operator ? { operator } : {}),
    };
    await PolarisConfigService.patchAppPolarisConfig(params, { interceptorErr: false, needStatus: true });
  }

  // 侧栏打开或关闭时清理测试结果和待确认选择，打开时重新初始化表单。
  watch(
    () => isShow.value,
    newVal => {
      connectionRequired.value = false;
      resolutionRequired.value = false;
      handleWeightFactorDialogCancel();
      if (newVal) {
        isEditSaved.value = false;
        needsRedeployTipAfterSave.value = false;
        withPausedWatch(() => {
          initFormData();
        });
        // 非编辑模式下预加载角色成员组数据
        if (!isEditMode.value) {
          fetchRoleMemberGroups();
        }
      } else {
        // 关闭时处理意图会重置，清除由此触发的 dirty 标记。
        forceCleanDirtyTag();
      }
    },
    { immediate: true },
  );
</script>

<style lang="postcss" scoped>
  .polaris-type-radio :deep(.bk-radio-button) {
    justify-content: center;
    text-align: center;
  }

  .polaris-type-radio :deep(.bk-radio-button.is-checked .bk-radio-button-label) {
    color: var(--bkms-brand-2);
    background: var(--bkms-brand-6);
    border-color: var(--bkms-brand-2);
  }

  .polaris-connection-item :deep(.bk-form-error) {
    position: static;
  }

  :deep(.bk-form-label) {
    color: var(--bkms-neutral-2);
  }

  :deep(.bk-checkbox-group) {
    .bk-checkbox {
      margin-left: 0;
    }
  }

  :deep(.bk-alert-content) {
    padding-right: 22px;
  }
</style>
