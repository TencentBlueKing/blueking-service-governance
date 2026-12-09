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
import { describe, expect, it } from 'vitest';

import {
  comparePolarisValues,
  formatPolarisSDKAddresses,
  getPolarisOpenAPIURL,
  getPolarisOperatorState,
  mergePolarisOperatorValues,
} from '~/common/polaris-operator';

import type { PolarisClusterOperator } from '~/@types/polaris-access-point';

const expectedValues = {
  args: [{ name: 'polaris_api_type', value: 'tencent' }],
  authProxy: { bcsPolarisPlatformID: 'bkms' },
  env: { BK_BCS_polaris_api_path: '10.0.0.1:8091', BK_BCS_POLARIS_CLUSTER: 'default' },
};

function makeOperator(overrides: Partial<PolarisClusterOperator> = {}): PolarisClusterOperator {
  return {
    accessPointID: 'ap-1',
    availableVersions: [],
    clusterID: 'cluster-1',
    configMatches: true,
    defaultChartVersion: '1.0.0',
    installed: true,
    namespace: 'bcs-system',
    ...overrides,
  };
}

describe('comparePolarisValues', () => {
  it('按服务端真实契约比对 args / env / authProxy', () => {
    expect(
      comparePolarisValues(expectedValues, {
        args: [{ name: 'polaris_api_type', value: 'tencent' }],
        authProxy: { bcsPolarisPlatformID: 'bkms' },
        env: { BK_BCS_polaris_api_path: '10.0.0.1:8091', BK_BCS_POLARIS_CLUSTER: 'default' },
      }),
    ).toEqual({ comparable: true, matched: true });
  });

  it('实际配置缺失或为空时不得判定一致', () => {
    expect(comparePolarisValues(expectedValues, undefined)).toEqual({ comparable: true, matched: false });
    expect(comparePolarisValues(expectedValues, {})).toEqual({ comparable: true, matched: false });
    expect(
      comparePolarisValues(expectedValues, {
        args: [{ name: 'polaris_api_type', value: 'tencent' }],
        authProxy: {},
        env: { BK_BCS_polaris_api_path: '10.0.0.1:8091' },
      }),
    ).toEqual({ comparable: true, matched: false });
  });

  it('期望配置为空时无法比较', () => {
    expect(comparePolarisValues(undefined, expectedValues)).toEqual({ comparable: false, matched: false });
    expect(comparePolarisValues({}, expectedValues)).toEqual({ comparable: false, matched: false });
  });

  it('实际配置多出非北极星参数不影响判断', () => {
    expect(
      comparePolarisValues(expectedValues, {
        ...expectedValues,
        env: { ...expectedValues.env, OTHER_ENV: 'keep' },
        extra: 'keep',
      }),
    ).toEqual({ comparable: true, matched: true });
  });
});

describe('getPolarisOperatorState', () => {
  it('期望绑定与实际 release 一致时为已安装', () => {
    expect(getPolarisOperatorState(makeOperator(), 'ap-1')).toBe('ready');
  });

  it('实际配置无法识别时判定待更新', () => {
    expect(getPolarisOperatorState(makeOperator({ configMatches: false }), 'ap-1')).toBe('outdated');
  });

  it('期望绑定换到别的接入点时判定待更新', () => {
    expect(getPolarisOperatorState(makeOperator(), 'ap-2')).toBe('outdated');
  });

  it('未安装的安装中/失败状态仍归属期望接入点', () => {
    expect(getPolarisOperatorState(makeOperator({ installed: false, status: 'installing' }), 'ap-1')).toBe(
      'installing',
    );
    expect(getPolarisOperatorState(makeOperator({ configMatches: false, status: 'failed' }), 'ap-1')).toBe('failed');
    expect(getPolarisOperatorState(makeOperator({ installed: false }), 'ap-1')).toBe('notInstalled');
  });

  it('集群不可达时判定为查询失败，不误报为待更新', () => {
    const operator = makeOperator({
      installed: true,
      configMatches: false,
      status: 'queryFailed',
    });
    expect(getPolarisOperatorState(operator, 'ap-1')).toBe('queryFailed');
    expect(getPolarisOperatorState(makeOperator({ installed: false, status: 'queryFailed' }), 'ap-1')).toBe(
      'queryFailed',
    );
  });
});

describe('地址展示 helper', () => {
  it('只在展示层拼端口，不改写原始 clientHosts', () => {
    const hosts = ['10.0.0.1', '2001:db8::1'];
    expect(formatPolarisSDKAddresses(hosts)).toEqual(['10.0.0.1:8091', '2001:db8::1:8091']);
    expect(getPolarisOpenAPIURL(hosts)).toBe('http://10.0.0.1:8090');
    expect(hosts).toEqual(['10.0.0.1', '2001:db8::1']);
  });
});

describe('mergePolarisOperatorValues', () => {
  it('递归合并对象，保留已有的非北极星参数', () => {
    const base = {
      args: [
        { name: 'other', value: 'keep' },
        { name: 'polaris_api_type', value: 'old' },
      ],
      authProxy: { bcsPolarisPlatformID: 'old', extra: 'keep' },
      env: { BK_BCS_polaris_api_path: 'old', OTHER_ENV: 'keep' },
    };
    expect(
      mergePolarisOperatorValues(base, {
        args: [{ name: 'polaris_api_type', value: 'new' }],
        authProxy: { bcsPolarisPlatformID: 'new' },
        env: { BK_BCS_polaris_api_path: 'new' },
      }),
    ).toEqual({
      args: [
        { name: 'other', value: 'keep' },
        { name: 'polaris_api_type', value: 'new' },
      ],
      authProxy: { bcsPolarisPlatformID: 'new', extra: 'keep' },
      env: { BK_BCS_polaris_api_path: 'new', OTHER_ENV: 'keep' },
    });
    expect(base.env.OTHER_ENV).toBe('keep');
  });

  it('显式空字符串仍覆盖原值', () => {
    expect(
      mergePolarisOperatorValues({ env: { TOKEN: 'old', OTHER: 'keep' } }, { env: { TOKEN: '' } }),
    ).toEqual({ env: { TOKEN: '', OTHER: 'keep' } });
  });
});
