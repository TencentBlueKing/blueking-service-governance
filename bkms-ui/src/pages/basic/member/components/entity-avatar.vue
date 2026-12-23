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
  <!-- 默认态和选中态都是白色人物，只换底色：浅灰底配灰人物对比太弱，人物显得比选中态小 -->
  <span
    class="inline-flex shrink-0 items-center justify-center rounded-bkms-full bkms-text-inverse"
    :class="active ? 'bg-bkms-brand-2' : 'bg-bkms-neutral-3'"
    :style="{ width: `${size}px`, height: `${size}px`, fontSize: `${iconSize}px` }"
  >
    <i :class="['bkms-icon', type === 'user' ? 'bkms-icon-user' : 'bkms-icon-usergroup']"></i>
  </span>
</template>

<script setup lang="ts">
  import { computed } from 'vue';

  const props = withDefaults(
    defineProps<{
      /** 所在行被选中时反白：蓝底白图标 */
      active?: boolean;
      /** 圆底直径 */
      size?: number;
      type: 'role' | 'user';
    }>(),
    {
      active: false,
      size: 20,
    },
  );

  /** 图标画板占圆底 75%；人物在画板内本身有留白，实际可见约占圆底一半 */
  const iconSize = computed(() => Math.round(props.size * 0.75));
</script>
