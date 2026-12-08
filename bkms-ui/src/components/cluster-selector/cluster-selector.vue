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
  <Select
    ref="selectRef"
    :clearable="false"
    filterable
    :input-search="false"
    :loading="loading"
    :model-value="selectedValue"
    :multiple="multiple"
    :popover-min-width="400"
    :popover-options="{
      zIndex: 999999,
    }"
    @update:model-value="handleSelectionChange"
  >
    <template
      v-if="trigger"
      #trigger="{ selected }"
    >
      <slot
        name="trigger"
        :selected="selected"
      ></slot>
    </template>
    <Select.Group
      v-for="group in list"
      :key="group.type"
      collapsible
      :label="group.title"
    >
      <Select.Option
        v-for="item in group.list"
        :id="item.id"
        :key="item.id"
        :disabled="diabledList?.includes(item.id || '') && item.id !== selectedValue"
        :name="item.name"
      >
        <template
          v-if="$slots.option"
          #default
        >
          <slot
            :item="item"
            name="option"
          ></slot>
        </template>
      </Select.Option>
    </Select.Group>
    <template #extension>
      <slot name="extension">
        <!-- 捕获阶段收起：无权限时指令会换掉节点并拦下 click，goCreateCluster 不会执行 -->
        <div
          class="h-full w-full"
          @click.capture="hideClusterPopover"
        >
          <SelectBottomAction>
            <SelectBottomActionItem
              v-bk-authority="{
                disablePerms: false,
                actionId: 'cluster_create',
                resourceName: projectName,
                permCtx: {
                  resource_type: 'project',
                  project_id: projectID,
                },
              }"
              v-bk-tooltips="{
                disabled: projectCode,
                content: $t('请先选择容器项目'),
              }"
              :class="{ 'cursor-not-allowed': !projectCode }"
              @click="goCreateCluster"
            >
              <template #create>{{ $t('新增集群') }}</template>
            </SelectBottomActionItem>
          </SelectBottomAction>
        </div>
      </slot>
    </template>
  </Select>
</template>
<script setup lang="ts">
  import { ref, watch } from 'vue';

  import { Select } from 'bkui-vue';

  import type { ClusterSelectorGroup, ClusterType } from './use-cluster-selector';
  // import useClusterSelector from './use-cluster-selector';

  interface IProps {
    clusterType?: ClusterType;
    diabledList?: string[];
    list: ClusterSelectorGroup[];
    loading?: boolean;
    multiple?: boolean;
    projectCode?: string;
    projectID?: string;
    projectName?: string;
    trigger?: boolean;
    value: string | string[];
  }

  const props = defineProps<IProps>();
  const emits = defineEmits(['update:value', 'update:clusterType']);

  const selectedValue = ref(props.value);

  // ref
  const selectRef = ref();

  // const {
  //   loading,
  //   clusterData,
  //   getClusterList,
  // } = useClusterSelector(emits, props.projectID, props.clusterType);

  // watch(() => props.projectID, async () => {
  //   // 项目改变，重新获取集群列表
  //   await getClusterList(props.projectID);
  // });

  // 下拉 z-index 高于权限申请弹窗。不先收起，弹窗会被面板挡住。
  // 收起时鼠标离开不会触发，无权限提示的锁图标要在这里清掉，避免下次点击叠多个。
  function hideClusterPopover() {
    selectRef.value?.hidePopover?.();
    document.querySelectorAll('#directive-ele').forEach(node => node.remove());
  }

  function goCreateCluster() {
    if (!props.projectCode) return;
    hideClusterPopover();
    // const url = new URL(``, window.location.origin);
    window.open(`${window.BK_BCS}/bcs/projects/${props.projectCode}/clusters/create`, '_blank');
  }

  // 禁用项挡不住回车，已接入集群不能被新选进来。
  function handleSelectionChange(value: string | string[]) {
    const nextIDs = Array.isArray(value) ? value : [value];
    const currentIDs = Array.isArray(selectedValue.value) ? selectedValue.value : [selectedValue.value];
    if (nextIDs.some(id => props.diabledList?.includes(id) && !currentIDs.includes(id))) return;

    selectedValue.value = value;
  }

  watch(
    () => props.value,
    () => {
      selectedValue.value = props.value;
    },
  );

  // 查找所选集群对应的 type
  function findClusterType(clusterId: string): ClusterType | undefined {
    for (const group of props.list) {
      if (group.list.find(item => item.id === clusterId)) {
        return group.type;
      }
    }
    return undefined;
  }

  watch(
    selectedValue,
    () => {
      emits('update:value', selectedValue.value);
      const clusterType = findClusterType(selectedValue.value as string);
      if (clusterType) {
        emits('update:clusterType', clusterType);
      }
    },
    { immediate: true },
  );
</script>
