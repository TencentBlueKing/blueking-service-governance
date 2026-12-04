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
import { beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  listPolarisOperatorValues: vi.fn(),
  listPolarisClusters: vi.fn(),
  listClusterAddons: vi.fn(),
}));

vi.mock('~/api/modules/v1/polaris-access-points', () => ({
  PolarisAccessPointsService: {
    listPolarisOperatorValues: mocks.listPolarisOperatorValues,
    listPolarisClusters: mocks.listPolarisClusters,
  },
}));
vi.mock('~/api/modules/v1/cluster-addon', () => ({
  ClusterAddonService: {
    listClusterAddons: mocks.listClusterAddons,
  },
}));

import { PolarisAccessPointService } from '~/api/modules/polaris-access-point';

describe('listClusterOperators 查询范围', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    // 绑定关系里有两个集群，但 operator-values 只为 BCS-K8S-40018 返回期望值
    mocks.listPolarisClusters.mockResolvedValue([
      { clusterID: 'BCS-K8S-00000', accessPointID: 'ap-1' },
      { clusterID: 'BCS-K8S-40018', accessPointID: 'ap-1' },
    ]);
    mocks.listPolarisOperatorValues.mockResolvedValue({
      addonName: 'bcs-polaris-operator',
      clusters: [{ clusterID: 'BCS-K8S-40018', accessPointID: 'ap-1', values: { env: { A: '1' } } }],
    });
    mocks.listClusterAddons.mockResolvedValue({
      addons: [
        {
          name: 'bcs-polaris-operator',
          installInfo: { status: 'deployed', currentValues: 'env:\n  A: "1"' },
        },
      ],
    });
  });

  it('只对 operator-values 返回的集群发起 cluster-addons 请求', async () => {
    const result = await PolarisAccessPointService.listClusterOperators({ workspaceID: 'ws-1' });

    expect(mocks.listClusterAddons).toHaveBeenCalledTimes(1);
    expect(mocks.listClusterAddons).toHaveBeenCalledWith(
      { clusterID: 'BCS-K8S-40018', workspaceID: 'ws-1' },
      expect.objectContaining({ needRes: true }),
    );
    expect(result.map(item => item.clusterID)).toEqual(['BCS-K8S-40018']);
  });

  it('不再查询 polaris-clusters 绑定关系', async () => {
    await PolarisAccessPointService.listClusterOperators({ workspaceID: 'ws-1' });

    expect(mocks.listPolarisClusters).not.toHaveBeenCalled();
  });
});
