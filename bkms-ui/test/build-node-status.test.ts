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

import { describe, expect, it, vi } from 'vitest';

import { buildBkciNodeListUrl, shouldShowBuildNodeStatusWarning } from '~/composables/use-build-node-status';

describe('构建机状态告警', () => {
  it('只在已绑定且状态不是在线、并能跳到蓝盾项目时提示', () => {
    expect(shouldShowBuildNodeStatusWarning(null)).toBe(false);
    expect(shouldShowBuildNodeStatusWarning({ projectCode: 'bkms-bkms' })).toBe(false);
    expect(shouldShowBuildNodeStatusWarning({ projectCode: 'bkms-bkms', binding: { state: 'online' } })).toBe(false);
    expect(shouldShowBuildNodeStatusWarning({ projectCode: '', binding: { state: 'offline' } })).toBe(false);

    for (const state of ['offline', 'notFound', 'unknown'] as const) {
      expect(shouldShowBuildNodeStatusWarning({ projectCode: 'bkms-bkms', binding: { state } })).toBe(true);
    }
  });

  it('跳转地址与私有构建机页的蓝盾节点列表一致', () => {
    vi.stubEnv('BK_DEVOPS', 'https://devops.example.com');
    expect(buildBkciNodeListUrl('bkms-bkms')).toBe(
      'https://devops.example.com/console/environment/bkms-bkms/pipeline/node/allNode',
    );
  });
});
