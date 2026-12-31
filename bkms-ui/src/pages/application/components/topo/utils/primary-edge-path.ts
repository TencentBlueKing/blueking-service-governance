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

import type { PathArray } from '@antv/g6';

interface LineInterval {
  axis: 0 | 1;
  high: number;
  low: number;
  priority: boolean;
  segment: PathSegment;
}
interface PathSegment {
  command: PathArray[number];
  end: Point;
  start: Point;
  visible: boolean;
}
type Point = [number, number];

/**
 * 同源主边的 M/L/A 路径：直线区间求并集，完全重合的圆角保留一份，不修改逻辑路径。
 * 当提供 priorityIds（普通实线主边）时，公共线段优先归属实线边，避免虚线桥接边把直连主干画成虚线。
 */
export function deduplicatePrimaryEdgePaths(
  paths: Map<string, PathArray>,
  priorityIds?: Set<string>,
): Map<string, PathArray> {
  const segments = new Map<string, PathSegment[]>();
  const lines = new Map<string, LineInterval[]>();
  const curves = new Set<string>();

  // 实线边先扫描，保证重合的圆角（A）也优先归属实线边
  const ordered = priorityIds
    ? [...paths.entries()].sort(([a], [b]) => Number(priorityIds.has(b)) - Number(priorityIds.has(a)))
    : [...paths.entries()];

  for (const [id, path] of ordered) {
    const priority = priorityIds ? priorityIds.has(id) : true;
    const parts: PathSegment[] = [];
    let cursor: Point = [0, 0];
    for (const command of path) {
      const end = command.slice(-2) as Point;
      if (command[0] === 'M') {
        cursor = end;
        continue;
      }
      const segment: PathSegment = {
        command: [...command] as PathArray[number],
        start: [...cursor],
        end,
        visible: true,
      };
      parts.push(segment);
      const axis = cursor[1] === end[1] ? 0 : cursor[0] === end[0] ? 1 : undefined;
      if (command[0] === 'L' && axis !== undefined) {
        const key = `${axis}:${cursor[1 - axis]}`;
        const intervals = lines.get(key) ?? [];
        intervals.push({
          axis,
          low: Math.min(cursor[axis], end[axis]),
          high: Math.max(cursor[axis], end[axis]),
          priority,
          segment,
        });
        lines.set(key, intervals);
      } else if (command[0] === 'A') {
        const key = JSON.stringify([cursor, command]);
        segment.visible = !curves.has(key);
        curves.add(key);
      }
      cursor = end;
    }
    segments.set(id, parts);
  }

  for (const intervals of lines.values()) {
    // 实线区间先占满并集，再对虚线区间扣除已被实线覆盖的部分
    intervals.sort((a, b) => Number(b.priority) - Number(a.priority) || a.low - b.low || b.high - a.high);
    const covered: Array<[number, number]> = [];
    for (const { axis, low, high, segment } of intervals) {
      let start = low;
      let end = high;
      for (const [cLow, cHigh] of covered) {
        if (cHigh <= start || cLow >= end) continue;
        if (cLow <= start && cHigh >= end) {
          start = end;
          break;
        }
        if (cLow <= start) start = cHigh;
        else if (cHigh >= end) end = cLow;
      }
      segment.visible = end > start;
      if (segment.visible) {
        const forward = segment.end[axis] > segment.start[axis];
        segment.start[axis] = forward ? start : end;
        segment.end[axis] = forward ? end : start;
        segment.command = ['L', ...segment.end];
        covered.push([start, end]);
        covered.sort((a, b) => a[0] - b[0]);
      }
    }
  }

  const result = new Map<string, PathArray>();
  for (const [id, parts] of segments) {
    let cursor = paths.get(id)![0].slice(-2) as Point;
    const path: PathArray = [['M', ...cursor]];
    for (const { start, end, command, visible } of parts) {
      if (!visible) continue;
      if (cursor[0] !== start[0] || cursor[1] !== start[1]) path.push(['M', ...start]);
      path.push(command);
      cursor = end;
    }
    result.set(id, path);
  }
  return result;
}
