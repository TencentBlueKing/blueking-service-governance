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
import { buildPolarisServiceURL, normalizePolarisConsoleURL } from '~/composables/use-polaris-access-points';

describe('buildPolarisServiceURL', () => {
  it('打开北极星接入点开关时使用接入点控制台的 query 路由', () => {
    expect(
      buildPolarisServiceURL({
        consoleURL: 'http://21.210.193.194',
        namespace: 'Development',
        serviceName: 'porterlin_1208',
        useAccessPointConsole: true,
      }),
    ).toBe('http://21.210.193.194/#/service-detail?name=porterlin_1208&namespace=Development');
  });

  it('未打开开关时沿用平台北极星控制台的路径路由', () => {
    expect(
      buildPolarisServiceURL({
        consoleURL: 'https://polaris.example.com',
        namespace: 'Development',
        serviceName: 'porterlin_1208',
        useAccessPointConsole: false,
      }),
    ).toBe('https://polaris.example.com/#/services/info/detail/Development/porterlin_1208');
    expect(
      buildPolarisServiceURL({
        consoleURL: 'https://polaris.example.com',
        legacyPage: 'instance',
        namespace: 'Development',
        serviceName: 'porterlin_1208',
        useAccessPointConsole: false,
      }),
    ).toBe('https://polaris.example.com/#/services/info/instance/Development/porterlin_1208');
  });

  it('控制台地址缺省协议时补 http://，末尾斜杠不重复拼接', () => {
    expect(
      buildPolarisServiceURL({
        consoleURL: '21.210.193.194:8080/',
        namespace: 'Development',
        serviceName: 'porterlin_1208',
        useAccessPointConsole: true,
      }),
    ).toBe('http://21.210.193.194:8080/#/service-detail?name=porterlin_1208&namespace=Development');
  });

  it('控制台地址为空时返回空串', () => {
    expect(
      buildPolarisServiceURL({
        namespace: 'Development',
        serviceName: 'porterlin_1208',
        useAccessPointConsole: true,
      }),
    ).toBe('');
  });
});

describe('normalizePolarisConsoleURL', () => {
  it('保留已有协议并去掉末尾斜杠', () => {
    expect(normalizePolarisConsoleURL(' https://polaris.example.com/ ')).toBe('https://polaris.example.com');
    expect(normalizePolarisConsoleURL('')).toBe('');
    expect(normalizePolarisConsoleURL(undefined)).toBe('');
  });
});
