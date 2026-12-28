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
import { normalizeStatus } from '~/pages/application/components/topo/constants';
import { type NodeRect, computeAuxiliaryEdgePath } from '~/pages/application/components/topo/utils/auxiliary-edge-path';

import type { PathArray } from '@antv/g6';

const rect = (id: string, x: number, y: number): NodeRect => ({ id, x, y, width: 240, height: 48 });

/** 断言路径全部水平与竖直线段均不穿透任意非端点节点卡片内部 */
function expectNoCollision(path: PathArray, obstacles: NodeRect[]) {
  let [cx, cy] = [0, 0];
  for (const cmd of path) {
    const [x, y] = [Number(cmd.at(-2)), Number(cmd.at(-1))];
    if (cmd[0] === 'L' && (Math.abs(x - cx) > 0.01 || Math.abs(y - cy) > 0.01)) {
      const [minX, maxX, minY, maxY] = [Math.min(cx, x), Math.max(cx, x), Math.min(cy, y), Math.max(cy, y)];
      for (const n of obstacles) {
        expect(maxX > n.x && minX < n.x + n.width && maxY > n.y && minY < n.y + n.height).toBe(false);
      }
    }
    [cx, cy] = [x, y];
  }
}

describe('辅助边避障路径与状态归一化', () => {
  it('跨行与 dropCap:false 同行右侧阻挡均走无碰撞外绕通道，且多条边按 lane 错开', () => {
    const [deploy, rs, pod, svc, cm] = [
      rect('deploy', 340, 0),
      rect('rs', 680, 0),
      rect('pod', 1020, 0),
      rect('svc', 340, 72),
      rect('cm', 340, 144),
    ];
    const all = [deploy, rs, pod, svc, cm];

    expectNoCollision(computeAuxiliaryEdgePath(deploy, cm, all), [rs, pod, svc]);

    const p0 = computeAuxiliaryEdgePath(svc, pod, all, { laneIndex: 0 });
    const p1 = computeAuxiliaryEdgePath(cm, pod, all, { laneIndex: 1 });
    const maxX = (p: PathArray) => Math.max(...p.map(c => Number(c.at(-2))));
    expect(maxX(p0)).toBeGreaterThan(pod.x + pod.width);
    expect(maxX(p1)).toBeGreaterThan(maxX(p0));
  });

  it('同列且中间无节点时竖直接入，下方还有同列节点时通道不再绕过右侧 Pod', () => {
    const [deploy, pod, cm, extra] = [
      rect('deploy', 340, 0),
      rect('pod', 680, 0),
      rect('cm', 340, 72),
      rect('extra', 340, 144),
    ];
    const all = [deploy, pod, cm, extra];
    const maxX = (p: PathArray) => Math.max(...p.map(c => Number(c.at(-2))));

    const direct = computeAuxiliaryEdgePath(deploy, cm, all);
    expectNoCollision(direct, [pod]);
    expect(maxX(direct)).toBeLessThan(pod.x);

    const around = computeAuxiliaryEdgePath(deploy, extra, all);
    expectNoCollision(around, [pod, cm]);
    expect(maxX(around)).toBeLessThan(pod.x);
  });

  it('同行 U 型避障不依赖障碍顺序，且多通道 laneIndex=1 不穿透上一行卡片', () => {
    const [upper, left, mid, right] = [rect('u', 340, 0), rect('a', 0, 84), rect('m', 340, 76), rect('b', 680, 84)];
    const p = computeAuxiliaryEdgePath(left, right, [upper, left, mid, right], { laneIndex: 1 });
    expectNoCollision(p, [upper, mid]);
  });

  it('normalizeStatus 识别 NotFound 为 error、Suspended 为 warning', () => {
    expect(normalizeStatus('NotFound')).toBe('error');
    expect(normalizeStatus('Suspended')).toBe('warning');
  });
});
