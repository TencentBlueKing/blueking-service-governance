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

<!--
  设计理念：把权限结果的“展示形态”从业务中解耦出来。
  - 视觉解耦：hook 只算权限结果，页面按需拼装 permission；组件统一收敛
    disabled / loading / tooltip / 点击拦截，不依赖 store/hook。
  - 权限从属：业务条件与权限状态取或，权限只能收紧不能解除业务限制；
    外部业务 tooltip 优先，permission.tooltip 仅作兜底。
  - 空目标忽略：permission 省略或 ignorePermission 为 true 表示尚未选择目标应用/环境，
    hook 对空目标的“无权限”不是真正拒绝，跳过权限状态只保留页面自身禁用逻辑。
-->
<template>
  <Button
    v-bk-tooltips="tooltipConfig"
    v-bind="$attrs"
    :disabled="mergedDisabled"
    :loading="mergedLoading"
    @click="handleClick"
  >
    <slot />
  </Button>
</template>

<script lang="ts">
  export interface PermissionButtonState {
    /** 权限是否禁用按钮 */
    disabled?: boolean;
    /**
     * 忽略权限校验：没有目标应用/环境时 hook 会判成无权限，不能当成权限拒绝；
     * 例如尚未选择环境、环境名尚为空时，组件跳过权限的 disabled/loading/tooltip，
     * 只保留页面自身条件（如 !curEnv）。
     */
    ignorePermission?: boolean;
    /** 权限是否加载中 */
    loading?: boolean;
    /** 权限兜底提示 */
    tooltip?: string;
  }
</script>

<script lang="ts" setup>
  import { computed } from 'vue';

  import { Button } from 'bkui-vue';

  interface BkTooltipsConfig extends Record<string, unknown> {
    content?: string;
    disabled?: boolean;
  }

  interface Props {
    /** 透传给按钮的 tooltip 配置，未禁用时优先于权限提示 */
    bkTooltips?: BkTooltipsConfig | string;
    /** 页面自身的业务禁用条件，与权限禁用取或 */
    disabled?: boolean;
    /** 页面自身 loading，与权限 loading 取或 */
    loading?: boolean;
    /** 按钮权限状态：disabled/loading/tooltip/ignorePermission 由消费者拼装后传入 */
    permission?: PermissionButtonState;
  }

  defineOptions({ inheritAttrs: false });

  const props = withDefaults(defineProps<Props>(), {
    disabled: false,
    loading: false,
  });

  const emit = defineEmits<{
    click: [event: MouseEvent];
  }>();

  const permissionActive = computed(() => Boolean(props.permission && !props.permission.ignorePermission));
  /** 页面禁用条件优先，其次才是权限；两者任一命中都禁用 */
  const mergedDisabled = computed(
    () => props.disabled || (permissionActive.value && Boolean(props.permission?.disabled)),
  );
  const mergedLoading = computed(() => props.loading || (permissionActive.value && Boolean(props.permission?.loading)));
  const tooltipConfig = computed<BkTooltipsConfig>(() => {
    const externalConfig = typeof props.bkTooltips === 'string' ? { content: props.bkTooltips } : props.bkTooltips;
    if (externalConfig && !externalConfig.disabled) return externalConfig;

    const content = permissionActive.value && props.permission?.disabled ? props.permission.tooltip || '' : '';
    return {
      ...externalConfig,
      content,
      disabled: !content,
    };
  });

  function handleClick(event: MouseEvent) {
    /** 防止禁用/加载期间由事件冒泡或异步状态切换绕过原生 disabled 拦截，确保不触发业务动作 */
    if (mergedDisabled.value || mergedLoading.value) return;
    emit('click', event);
  }
</script>
