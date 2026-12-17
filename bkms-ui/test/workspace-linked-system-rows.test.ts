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
 * 空间启停关联资源：blocked 对象相关判定的逻辑单测。
 * 直接覆盖 workspace-state-dialog/linked-system.ts 的真实实现。
 */
import { describe, expect, it } from 'vitest';
import {
  type LinkedSystemResource,
  buildLinkedSystemRows,
  getDefaultSelectedLinkedSystems,
  getInUseHint,
  hasStoppableLinkedSystemResource,
  listLinkedSystemResourcesForDisplay,
  mapWithConcurrency,
  normalizeLinkedSystemResources,
  preserveSelectedLinkedSystems,
  shouldRefreshLinkedResourcesAfterDisableError,
} from '~/components/workspace-state-dialog/linked-system';

import type { LinkedSystemResOutputObj } from '~/@types/v1/workspace';

const t = (key: string, values: unknown[] = []) =>
  key.replace(/\{(\d+)\}/g, (placeholder, index: string) => String(values[Number(index)] ?? placeholder));

const UNKNOWN_HINT = '平台返回错误，请到对应平台查看';

function resource(overrides: Partial<LinkedSystemResource> = {}): LinkedSystemResource {
  return {
    system: 'bkci',
    id: 'game-ops',
    name: '游戏运营',
    origin: 'created',
    state: 'Ready',
    blocked: null,
    ...overrides,
  };
}

/**
 * 被测函数签名用生成类型 Pick（blocked 不含 null），但领域类型 LinkedSystemResource
 * 特意兼容 null（接口用 null 表示可启停），实现也用 !blocked 判断。此处收窄一次以对齐。
 */
const canStop = (resources: LinkedSystemResource[]) =>
  hasStoppableLinkedSystemResource(resources as Array<Pick<LinkedSystemResOutputObj, 'blocked' | 'state' | 'system'>>);

function rowsOf(
  resources: LinkedSystemResource[],
  isDisable: boolean,
  selected: LinkedSystemResource['system'][] = [],
) {
  return buildLinkedSystemRows(resources, {
    isDisable,
    selected,
    t,
    unknownStateHint: UNKNOWN_HINT,
  });
}

describe('关联资源行状态：blocked 可勾选判定', () => {
  it('当 blocked 为 null 且状态可操作时，停用模式应可勾选', () => {
    const [row] = rowsOf([resource({ blocked: null })], true);
    expect(row.selectable).toBe(true);
    expect(row.isBlocked).toBe(false);
    expect(row.hint).toBe('');
  });

  it('当 blocked.reason 为 unsupported 时，应不可勾选并提示不支持停用', () => {
    const [row] = rowsOf([resource({ blocked: { reason: 'unsupported', usedByWorkspaces: [] } })], true);
    expect(row.selectable).toBe(false);
    expect(row.isBlocked).toBe(false);
    expect(row.hint).toBe('不支持停用，空间停用后保持原状');
  });

  it('当系统为 bcs 时，即使 blocked 为空也应视为不支持停用', () => {
    const [row] = rowsOf([resource({ system: 'bcs', blocked: undefined })], true);
    expect(row.selectable).toBe(false);
    expect(row.hint).toBe('不支持停用，空间停用后保持原状');
  });

  it('当 blocked.reason 为 inUse 时，停用模式应不可勾选并展示占用空间', () => {
    const [row] = rowsOf(
      [
        resource({
          blocked: {
            reason: 'inUse',
            usedByWorkspaces: [{ id: 'mobile-ops', displayName: '移动端运营' }],
          },
        }),
      ],
      true,
    );
    expect(row.selectable).toBe(false);
    expect(row.isBlocked).toBe(true);
    expect(row.hint).toBe('空间「移动端运营」（mobile-ops）还在使用这个项目，不能随本空间停用');
  });

  it('当资源已停用时，即使 blocked 为空也不应可勾选', () => {
    const [row] = rowsOf([resource({ state: 'Disabled', blocked: undefined })], true);
    expect(row.selectable).toBe(false);
    expect(row.isBlocked).toBe(false);
  });

  it('当绑定的已有项目可勾选时，应提示停用会影响其他团队', () => {
    const [row] = rowsOf([resource({ origin: 'bound', blocked: undefined })], true);
    expect(row.selectable).toBe(true);
    expect(row.hint).toBe('新建空间前已存在，停用后其他使用它的团队也会受影响');
  });
});

describe('关联资源行状态：启用模式对 inUse / unsupported', () => {
  it('当启用且资源为 inUse 时，应纳入列表且可操作，不展示占用提示', () => {
    const [row] = rowsOf(
      [
        resource({
          state: 'Disabled',
          blocked: {
            reason: 'inUse',
            usedByWorkspaces: [{ id: 'mobile-ops', displayName: '移动端运营' }],
          },
        }),
      ],
      false,
    );
    expect(row.selectable).toBe(true);
    expect(row.isBlocked).toBe(false);
    expect(row.hint).toBe('');
  });

  it('当启用时，Ready 与 unsupported 资源应被排除，Unknown 与 inUse 保留', () => {
    const listed = listLinkedSystemResourcesForDisplay(
      [
        resource({ system: 'bkci', state: 'Ready', blocked: undefined }),
        resource({
          system: 'bkmonitor',
          id: '-100001',
          state: 'Disabled',
          blocked: { reason: 'inUse', usedByWorkspaces: [] },
        }),
        resource({
          system: 'bcs',
          state: 'Disabled',
          blocked: { reason: 'unsupported', usedByWorkspaces: [] },
        }),
        resource({ system: 'bkci', id: 'unknown-proj', state: 'Unknown', blocked: undefined }),
      ],
      false,
    );
    expect(listed.map(item => `${item.system}:${item.id}`)).toEqual(['bkmonitor:-100001', 'bkci:unknown-proj']);
  });

  it('当启用 Unknown 资源时，应展示平台错误提示', () => {
    const [row] = rowsOf([resource({ state: 'Unknown', blocked: undefined })], false);
    expect(row.selectable).toBe(true);
    expect(row.hint).toBe(UNKNOWN_HINT);
  });
});

describe('关联资源行状态：默认勾选、保留勾选与排序', () => {
  it('当停用时，应默认勾选随空间创建且当前可勾选的资源，跳过 inUse 与绑定项目', () => {
    const built = rowsOf(
      [
        resource({ system: 'bkci', origin: 'created', blocked: null }),
        resource({
          system: 'bkmonitor',
          id: '-100001',
          origin: 'created',
          blocked: { reason: 'inUse', usedByWorkspaces: [{ id: 'other', displayName: '其他' }] },
        }),
      ],
      true,
    );
    expect(getDefaultSelectedLinkedSystems(built, true)).toEqual(['bkci']);

    const boundOnly = rowsOf([resource({ system: 'bkci', origin: 'bound', blocked: null })], true);
    expect(getDefaultSelectedLinkedSystems(boundOnly, true)).toEqual([]);
  });

  it('当启用时，默认勾选应为空', () => {
    const built = rowsOf([resource({ state: 'Disabled', blocked: undefined })], false);
    expect(getDefaultSelectedLinkedSystems(built, false)).toEqual([]);
  });

  it('当重载后应保留仍可选的已勾选项，并丢弃不可选项', () => {
    const built = rowsOf(
      [
        resource({ system: 'bkci', origin: 'bound', blocked: null }),
        resource({
          system: 'bkmonitor',
          id: '-1',
          origin: 'created',
          blocked: { reason: 'inUse', usedByWorkspaces: [] },
        }),
      ],
      true,
      ['bkci', 'bkmonitor'],
    );
    expect(preserveSelectedLinkedSystems(built, ['bkci', 'bkmonitor'])).toEqual(['bkci']);
  });

  it('当同时存在蓝盾与容器资源时，容器应排在最后', () => {
    const listed = listLinkedSystemResourcesForDisplay(
      [
        resource({ system: 'bcs', blocked: { reason: 'unsupported', usedByWorkspaces: [] } }),
        resource({ system: 'bkci', blocked: undefined }),
        resource({ system: 'bkmonitor', id: '-1', blocked: undefined }),
      ],
      true,
    );
    expect(listed.map(item => item.system)).toEqual(['bkci', 'bkmonitor', 'bcs']);
  });

  it('当蓝盾可勾选且已被选中时，应展示清理告警', () => {
    const [row] = rowsOf([resource({ system: 'bkci', blocked: undefined })], true, ['bkci']);
    expect(row.cleanupWarning).toBe(true);
  });
});

describe('关联资源行状态：normalize 与 inUse 文案', () => {
  it('当资源含未知 system 时，应过滤掉', () => {
    const normalized = normalizeLinkedSystemResources([
      { system: 'bkci', id: 'a' },
      { system: 'unknown', id: 'b' },
      { system: 'bkmonitor', id: 'c' },
    ] as LinkedSystemResOutputObj[]);
    expect(normalized.map(item => item.system)).toEqual(['bkci', 'bkmonitor']);
  });

  it('当 inUse 占用空间缺少 displayName 时，应用 id 回退', () => {
    expect(getInUseHint([{ id: 'ws-1' }], t)).toBe('空间「ws-1」（ws-1）还在使用这个项目，不能随本空间停用');
  });

  it('当多个空间占用时，应用顿号拼接', () => {
    expect(
      getInUseHint(
        [
          { id: 'a', displayName: '甲' },
          { id: 'b', displayName: '乙' },
        ],
        t,
      ),
    ).toBe('空间「甲」（a）、空间「乙」（b）还在使用这个项目，不能随本空间停用');
  });
});

describe('关联资源行状态：停用失败后刷新判定', () => {
  it('当错误码为 INVALID_REQUEST 时，应刷新关联资源列表', () => {
    expect(shouldRefreshLinkedResourcesAfterDisableError({ error: { code: 'INVALID_REQUEST' } })).toBe(true);
  });

  it('当错误码不是 INVALID_REQUEST 或结构异常时，不应刷新', () => {
    expect(shouldRefreshLinkedResourcesAfterDisableError({ error: { code: 'INTERNAL' } })).toBe(false);
    expect(shouldRefreshLinkedResourcesAfterDisableError(null)).toBe(false);
    expect(shouldRefreshLinkedResourcesAfterDisableError(undefined)).toBe(false);
  });
});

describe('已停用空间补停入口', () => {
  it('当存在 Ready 且 blocked 为空的非 bcs 资源时，应展示补停入口', () => {
    expect(
      canStop([
        resource({ system: 'bkci', state: 'Ready', blocked: null }),
        resource({ system: 'bcs', state: 'Ready', blocked: { reason: 'unsupported', usedByWorkspaces: [] } }),
      ]),
    ).toBe(true);
    expect(canStop([resource({ system: 'bkmonitor', state: 'Ready', blocked: undefined })])).toBe(true);
  });

  it('当资源仅为 bcs、已停用、unsupported 或 inUse 时，不应展示补停入口', () => {
    expect(
      canStop([resource({ system: 'bcs', state: 'Ready', blocked: { reason: 'unsupported', usedByWorkspaces: [] } })]),
    ).toBe(false);
    expect(canStop([resource({ system: 'bkci', state: 'Disabled', blocked: null })])).toBe(false);
    expect(
      canStop([resource({ system: 'bkci', state: 'Ready', blocked: { reason: 'unsupported', usedByWorkspaces: [] } })]),
    ).toBe(false);
    expect(
      canStop([
        resource({
          system: 'bkci',
          state: 'Ready',
          blocked: { reason: 'inUse', usedByWorkspaces: [{ id: 'other', displayName: '其他' }] },
        }),
      ]),
    ).toBe(false);
  });

  it('当资源列表为空或缺失时，不应展示补停入口', () => {
    expect(hasStoppableLinkedSystemResource([])).toBe(false);
    expect(hasStoppableLinkedSystemResource(undefined)).toBe(false);
    expect(hasStoppableLinkedSystemResource(null)).toBe(false);
  });
});

describe('mapWithConcurrency', () => {
  it('应按并发上限执行并保持结果顺序', async () => {
    let running = 0;
    let maxRunning = 0;
    const result = await mapWithConcurrency([1, 2, 3, 4, 5], 2, async (item, index) => {
      running += 1;
      maxRunning = Math.max(maxRunning, running);
      await Promise.resolve();
      running -= 1;
      return item * 10 + index;
    });
    expect(result).toEqual([10, 21, 32, 43, 54]);
    expect(maxRunning).toBeLessThanOrEqual(2);
  });
});
