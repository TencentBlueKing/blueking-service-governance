/*
 * TencentBlueKing is pleased to support the open source community by making
 * 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 * Copyright (C) Tencent. All rights reserved.
 * Licensed under the MIT License (the "License"); you may not use this file except
 * in compliance with the License. You may obtain a copy of the License at
 *
 *  http://opensource.org/licenses/MIT
 *
 * Unless required by applicable law or agreed to in writing, software distributed under
 * the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 * either express or implied. See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * We undertake not to change the open source license (MIT license) applicable
 * to the current version of the project delivered to anyone in the future.
 */

import { computed, ref } from 'vue';

import { useI18n } from 'vue-i18n';
import { ApiServerService } from '~/api/modules/bkmsserver';

import type { ClusterOutput } from '~/@types/v1/bkintegrations-bcs';

export type ClusterGroupType = 'independent' | 'managed' | 'shared' | 'virtual';

export type ClusterSelectorGroup = {
  list: ClusterSelectorItem[];
  title: string;
  type: ClusterGroupType;
};

export type ClusterSelectorItem = ClusterOutput & {
  id: string;
  name: string;
  type?: ClusterGroupType;
};

export type ClusterType = 'all' | ClusterGroupType;

type CompatibleClusterOutput = ClusterOutput & {
  clusterID?: string;
  clusterName?: string;
};

type LoadClusters = (id: string) => Promise<CompatibleClusterOutput[]>;

const loadProjectClusters: LoadClusters = projectID =>
  ApiServerService.ListClustersByProject({ projectID }, { validateCode: false });

export function groupClusterOptions(items: ClusterSelectorItem[], t: (key: string) => string, keyword = '') {
  const groups: Record<ClusterGroupType, ClusterSelectorGroup> = {
    virtual: { type: 'virtual', title: 'vCluster', list: [] },
    managed: { type: 'managed', title: t('托管集群'), list: [] },
    independent: { type: 'independent', title: t('自建集群'), list: [] },
    shared: { type: 'shared', title: t('共享集群'), list: [] },
  };
  const searchKey = keyword.toLocaleLowerCase();

  for (const item of items) {
    if (!item.id.toLocaleLowerCase().includes(searchKey) && !item.name.toLocaleLowerCase().includes(searchKey))
      continue;

    if (item.type === 'virtual') {
      groups.virtual.list.push(item);
    } else if (item.isShared) {
      groups.shared.list.push(item);
    } else {
      groups.independent.list.push(item);
    }
  }

  return Object.values(groups).filter(group => group.list.length);
}

export function toClusterSelectorItem(item: CompatibleClusterOutput): ClusterSelectorItem {
  return {
    ...item,
    id: item.id || item.clusterID || '',
    name: item.name || item.clusterName || item.id || item.clusterID || '',
    type: item.type as ClusterGroupType | undefined,
  };
}

export default function useClusterSelector(
  // emits: any,
  projectId: string,
  clusterType: ClusterGroupType[] | ClusterType = ['independent', 'managed'],
) {
  const loading = ref(false);
  const clusterList = ref<ClusterSelectorItem[]>([]);
  // 获取集群列表
  getClusterList(projectId);
  const keyword = ref('');
  const { t } = useI18n();

  const collapseList = ref<Array<ClusterGroupType>>([]);
  const handleToggleCollapse = (type: ClusterGroupType) => {
    const index = collapseList.value.findIndex(item => item === type);
    if (index > -1) {
      collapseList.value.splice(index, 1);
    } else {
      collapseList.value.push(type);
    }
  };
  // 集群分类数据
  const clusterListByType = computed(() => groupClusterOptions(clusterList.value, t, keyword.value));
  // 当前场景的集群分类数据
  const clusterData = computed<ClusterSelectorGroup[]>(() => {
    if (Array.isArray(clusterType)) {
      return clusterListByType.value.filter(item => clusterType.includes(item.type));
    }
    return clusterType === 'all'
      ? clusterListByType.value
      : clusterListByType.value.filter(item => item.type === clusterType);
  });
  const isClusterDataEmpty = computed(() => clusterData.value.every(item => !item.list.length));

  async function getClusterList(id: string, loadClusters = loadProjectClusters) {
    if (!id) return;
    loading.value = true;
    const res = await loadClusters(id).catch(() => []);
    clusterList.value = (res || []).map(toClusterSelectorItem);
    loading.value = false;
  }

  return {
    keyword,
    collapseList,
    isClusterDataEmpty,
    clusterData,
    loading,
    clusterList,
    handleToggleCollapse,
    getClusterList,
  };
}
