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

import { ExtensionCategory, getExtension, Graph } from '@antv/g6';
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest';
import { normalizeStatus } from '~/pages/application/components/topo/constants';
import { registerCustomExtensions } from '~/pages/application/components/topo/custom-edge';
import { type NodeRect, computeAuxiliaryEdgePath } from '~/pages/application/components/topo/utils/auxiliary-edge-path';

import type { BaseBehavior, PathArray } from '@antv/g6';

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

  it.each([0, 680])('同行辅助边绕开端点正上方的卡片（x=%i）', x => {
    const source = rect('source', 0, 72);
    const target = rect('target', 680, 72);
    const upper = rect('upper', x, 0);
    const path = computeAuxiliaryEdgePath(source, target, [source, upper, target], { laneIndex: 1 });
    expectNoCollision(path, [upper]);
  });

  it('normalizeStatus 识别 NotFound 为 error、Suspended 为 warning', () => {
    expect(normalizeStatus('NotFound')).toBe('error');
    expect(normalizeStatus('Suspended')).toBe('warning');
  });
});

describe('辅助边悬停交接', () => {
  let graph: Graph;
  let behavior: Pick<BaseBehavior, 'destroy' | 'update'>;
  const onEdgeHover = vi.fn();

  beforeAll(registerCustomExtensions);
  beforeEach(() => {
    vi.useFakeTimers();
    onEdgeHover.mockClear();
    graph = new Graph({
      data: {
        nodes: ['deploy', 'config', 'secret', 'svc'].map(id => ({ id })),
        edges: [{ id: 'primary', source: 'svc', target: 'deploy', data: { isPrimary: true } }],
      },
    });

    // jsdom 没有画布，只替换绘制层，保留 G6 真实的事件分发、边增删和状态管理。
    vi.spyOn(graph, 'draw').mockResolvedValue();
    const context = Reflect.get(graph, 'context');
    Object.assign(context, { element: { getElement: vi.fn(), draw: vi.fn(), destroy: vi.fn() } });
    const behaviorCtor = getExtension(ExtensionCategory.BEHAVIOR, 'show-auxiliary-edges')!;
    behavior = new behaviorCtor(context, {
      auxiliaryEdges: [
        { id: 'mount', source: 'deploy', target: 'config' },
        { id: 'ref', source: 'deploy', target: 'secret' },
        { id: 'link', source: 'svc', target: 'secret' },
      ],
      onEdgeHover,
    });
  });

  afterEach(() => {
    behavior.destroy();
    graph.destroy();
    vi.useRealTimers();
  });

  async function hoverNode(id: string) {
    graph.emit('node:pointerenter', { target: { id } });
    await vi.advanceTimersByTimeAsync(0);
    graph.emit('node:pointerleave', { target: { id } });
  }

  it('从节点经辅助边移入浮窗、再返回原边均保留详情，离开 500ms 后移除辅助边且不淡化其他节点', async () => {
    await hoverNode('deploy');
    await vi.advanceTimersByTimeAsync(499);
    expect(graph.hasEdge('mount')).toBe(true);
    expect(graph.getElementState('svc')).not.toContain('dimmed');

    const edge = { target: { id: 'mount' } };
    graph.emit('edge:pointerenter', edge);
    await vi.advanceTimersByTimeAsync(600);
    expect(graph.getElementState('mount')).toContain('active');
    graph.emit('edge:pointerleave', edge);
    await vi.advanceTimersByTimeAsync(200);
    graph.emit('edge-tooltip:pointerenter');
    await vi.advanceTimersByTimeAsync(600);
    expect(onEdgeHover).toHaveBeenLastCalledWith(edge);

    // 直接从浮窗返回同一条边时，G6 不一定重新派发 pointerenter。
    graph.emit('auxiliary:pointerleave');
    graph.emit('edge:pointermove', edge);
    await vi.advanceTimersByTimeAsync(600);
    expect(onEdgeHover).toHaveBeenCalledTimes(1);
    graph.emit('edge:pointerleave', edge);
    await vi.advanceTimersByTimeAsync(500);
    expect(onEdgeHover).toHaveBeenLastCalledWith(null);
    expect(graph.hasEdge('mount')).toBe(false);
    expect(graph.getElementState('svc')).not.toContain('dimmed');
  });

  it('切换边时只高亮当前边，切换节点时旧计时器不会清掉新关系', async () => {
    await hoverNode('deploy');
    graph.emit('edge:pointerenter', { target: { id: 'mount' } });
    graph.emit('edge:pointerleave', { target: { id: 'mount' } });
    await vi.advanceTimersByTimeAsync(300);
    graph.emit('edge:pointerenter', { target: { id: 'ref' } });
    expect(graph.getElementState('mount')).not.toContain('active');
    expect(graph.getElementState('ref')).toContain('active');
    graph.emit('edge:pointerleave', { target: { id: 'ref' } });
    graph.emit('node:pointerenter', { target: { id: 'svc' } });
    await vi.advanceTimersByTimeAsync(600);
    expect(graph.hasEdge('ref')).toBe(false);
    expect(graph.hasEdge('link')).toBe(true);
    expect(onEdgeHover).toHaveBeenLastCalledWith(null);
  });

  it('主边不接管悬停；单击固定后只隐藏浮窗，点空白处立即解除固定', async () => {
    await hoverNode('deploy');
    graph.emit('edge:pointerenter', { target: { id: 'primary' } });
    await vi.advanceTimersByTimeAsync(500);
    expect(graph.hasEdge('mount')).toBe(false);
    expect(onEdgeHover).not.toHaveBeenCalled();

    graph.emit('node:click', { target: { id: 'deploy' } });
    await vi.advanceTimersByTimeAsync(0);
    const edge = { target: { id: 'mount' } };
    graph.emit('edge:pointerenter', edge);
    graph.emit('edge:pointerleave', edge);
    await vi.advanceTimersByTimeAsync(500);
    expect(graph.hasEdge('mount')).toBe(true);
    expect(graph.getElementState('mount')).not.toContain('active');
    expect(onEdgeHover).toHaveBeenLastCalledWith(null);
    graph.emit('edge:pointerenter', edge);
    graph.emit('canvas:click');
    expect(graph.hasEdge('mount')).toBe(false);
    expect(onEdgeHover).toHaveBeenLastCalledWith(null);
  });

  it('浮窗内停留时关系被移除，立即清理浮窗', async () => {
    await hoverNode('deploy');
    graph.emit('edge:pointerenter', { target: { id: 'mount' } });
    graph.emit('edge-tooltip:pointerenter');
    behavior.update({ auxiliaryEdges: [] });
    expect(onEdgeHover).toHaveBeenLastCalledWith(null);
    expect(graph.hasEdge('mount')).toBe(false);
  });

  it('浮窗 enter 先于边 leave 到达时仍保留详情，回到同一源节点不销毁重建', async () => {
    await hoverNode('deploy');
    const edge = { target: { id: 'mount' } };
    graph.emit('edge:pointerenter', edge);
    graph.emit('edge-tooltip:pointerenter');
    graph.emit('edge:pointerleave', edge);
    await vi.advanceTimersByTimeAsync(1000);
    expect(graph.hasEdge('mount')).toBe(true);
    expect(graph.getElementState('mount')).toContain('active');

    // 从浮窗滑过同一源节点不应闪断或清空已展开的浮窗
    graph.emit('edge-tooltip:pointerleave');
    graph.emit('node:pointerenter', { target: { id: 'deploy' } });
    await vi.advanceTimersByTimeAsync(1000);
    expect(graph.hasEdge('mount')).toBe(true);
    expect(graph.getElementState('mount')).toContain('active');

    graph.emit('node:pointerleave', { target: { id: 'deploy' } });
    await vi.advanceTimersByTimeAsync(500);
    expect(graph.hasEdge('mount')).toBe(false);
    expect(onEdgeHover).toHaveBeenLastCalledWith(null);
  });
});
