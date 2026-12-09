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

/**
 * 北极星 operator 的 values 比对与状态推导。
 *
 * 服务端 `polaris-operator-values` 返回的 values 是「期望配置」（args / env / authProxy 等），
 * 集群插件的 currentValues 才是「实际配置」。接入点 ID 只是期望绑定关系，不能当作实际指向。
 * 这里只按期望配置中明确出现的键比对实际 release，无法识别时一律判定为需要更新。
 */

import type { PolarisClusterOperator } from '~/@types/polaris-access-point';

export type PolarisOperatorState = 'failed' | 'installing' | 'notInstalled' | 'outdated' | 'queryFailed' | 'ready';

/** 服务端只存客户端地址（IP/域名），端口是北极星固定的；拼接只在展示层做 */
export const POLARIS_OPENAPI_PORT = 8090;
export const POLARIS_SDK_PORT = 8091;
/** 接口只回是否设置 Token，编辑时用等长圆点回显 */
export const POLARIS_TOKEN_MASK = '•'.repeat(32);
export const POLARIS_ADDON_NAME = 'bcs-polaris-operator';
export const POLARIS_SYSTEM_NAMESPACE = 'Polaris';
export const POLARIS_MENU_NAME = 'polarisAccessPoint';

export function getPolarisOpenAPIURL(clientHosts: string[] = []): string {
  return clientHosts[0] ? `http://${clientHosts[0]}:${POLARIS_OPENAPI_PORT}` : '';
}

export function formatPolarisSDKAddresses(clientHosts: string[] = []): string[] {
  return clientHosts.map(host => `${host}:${POLARIS_SDK_PORT}`);
}

export type PolarisServiceErrorCode = 'PRECHECK_FAILED' | 'SAVE_FOLLOW_UP_FAILED';

/** 门面写操作失败；accessPointID 用于创建成功但后续步骤失败时让页面安全重试 */
export class PolarisServiceError extends Error {
  constructor(
    public code: PolarisServiceErrorCode,
    message: string,
    public accessPointID?: string,
    public created?: boolean,
  ) {
    super(message);
    this.name = 'PolarisServiceError';
  }
}

type ValuesRecord = Record<string, unknown>;

function isPlainObject(value: unknown): value is ValuesRecord {
  return !!value && typeof value === 'object' && !Array.isArray(value);
}

/** args 按 name 合并，避免覆盖插件原有的其他参数 */
function mergeNamedArray(base: unknown[], override: unknown[]): unknown[] {
  const merged = new Map<string, unknown>();
  for (const item of [...base, ...override]) {
    if (isPlainObject(item) && 'name' in item) {
      merged.set(String(item.name), item);
    }
  }
  return [...merged.values()];
}

/**
 * 以 currentValues 为基础覆盖期望配置：对象递归合并，args 按 name 合并，
 * 显式空字符串等标量仍以期望配置为准。
 */
export function mergePolarisOperatorValues(base: ValuesRecord, override: ValuesRecord): ValuesRecord {
  const result: ValuesRecord = { ...base };
  for (const [key, value] of Object.entries(override)) {
    const baseValue = result[key];
    if (key === 'args' && Array.isArray(value) && Array.isArray(baseValue)) {
      result.args = mergeNamedArray(baseValue, value);
    } else if (isPlainObject(value) && isPlainObject(baseValue)) {
      result[key] = mergePolarisOperatorValues(baseValue, value);
    } else {
      result[key] = value;
    }
  }
  return result;
}

/** args 数组按 name 对应，对象递归到叶子；只比较期望配置里明确给出的键 */
function isSubsetEqual(expected: unknown, actual: unknown): boolean {
  if (isPlainObject(expected)) {
    if (!isPlainObject(actual)) return false;
    return Object.entries(expected).every(
      ([key, value]) => Object.prototype.hasOwnProperty.call(actual, key) && isSubsetEqual(value, actual[key]),
    );
  }
  if (Array.isArray(expected)) {
    if (!Array.isArray(actual)) return false;
    const byName = expected.every(item => isPlainObject(item) && typeof item.name === 'string');
    if (byName) {
      return expected.every(item => {
        const name = (item as ValuesRecord).name;
        const actualItem = actual.find(candidate => isPlainObject(candidate) && candidate.name === name);
        return !!actualItem && isSubsetEqual(item, actualItem);
      });
    }
    return expected.length === actual.length && expected.every((item, index) => isSubsetEqual(item, actual[index]));
  }
  return expected === actual;
}

export interface PolarisValuesComparison {
  /** 期望配置非空且实际配置可读，才能做出判断 */
  comparable: boolean;
  /** 实际 release 配置与期望配置一致 */
  matched: boolean;
}

/** 按服务端真实契约（期望 values 的键）比对集群插件 currentValues */
export function comparePolarisValues(expected?: ValuesRecord, actual?: ValuesRecord): PolarisValuesComparison {
  if (!isPlainObject(expected) || !Object.keys(expected).length) return { comparable: false, matched: false };
  if (!isPlainObject(actual) || !Object.keys(actual).length) return { comparable: true, matched: false };
  return { comparable: true, matched: isSubsetEqual(expected, actual) };
}

/**
 * 列表与安装面板共用的状态推导：
 * - 安装中/失败只归属期望绑定关系，避免换绑后继承别的接入点的进度
 * - 已安装但期望 values 与实际 release 不一致（含无法识别）时必须更新
 */
export function getPolarisOperatorState(
  operator: PolarisClusterOperator | undefined,
  accessPointID: string,
): PolarisOperatorState {
  // 集群不可达时连装没装都不知道，不能误报为已安装/待更新
  if (operator?.status === 'queryFailed') return 'queryFailed';
  if (operator?.status === 'installing' && operator.accessPointID === accessPointID) return 'installing';
  if (operator?.status === 'failed' && operator.accessPointID === accessPointID) return 'failed';
  if (!operator?.installed) return 'notInstalled';
  if (operator.accessPointID !== accessPointID || !operator.configMatches) return 'outdated';
  return 'ready';
}
