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

import { type Path } from '@antv/g';
import { type Polyline, ExtensionCategory, getExtension, Graph } from '@antv/g6';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { registerCustomExtensions } from '~/pages/application/components/topo/custom-edge';

import type { EdgeData, PathArray, RuntimeContext } from '@antv/g6';

type Point = [number, number];
type Segment = { command: PathArray[number]; end: Point; start: Point };

function expectSingleStroke(edges: Polyline[]) {
  const originals = edges.flatMap(edge => segments(edge.getShape<Path>('key').attributes.d as PathArray));
  const visible = edges.flatMap(edge => {
    const shape = edge.getShape<Path>('visible-path');
    expect(shape, '普通描边应与完整命中路径分离').toBeDefined();
    return segments(shape.attributes.d as PathArray);
  });
  const lines = new Map<string, Array<[number, number]>>();
  for (const { start, end, command } of originals) {
    if (command[0] !== 'L') continue;
    const horizontal = start[1] === end[1];
    const key = horizontal ? `h:${start[1]}` : `v:${start[0]}`;
    const axis = horizontal ? 0 : 1;
    const intervals = lines.get(key) ?? [];
    intervals.push([Math.min(start[axis], end[axis]), Math.max(start[axis], end[axis])]);
    lines.set(key, intervals);
  }
  for (const [key, intervals] of lines) {
    intervals.sort((a, b) => a[0] - b[0]);
    let end = -Infinity;
    let unionLength = 0;
    for (const [low, high] of intervals) {
      unionLength += Math.max(0, high - Math.max(low, end));
      end = Math.max(end, high);
    }
    const visibleLength = visible.reduce((total, segment) => {
      if (segment.command[0] !== 'L') return total;
      const horizontal = segment.start[1] === segment.end[1];
      const segmentKey = horizontal ? `h:${segment.start[1]}` : `v:${segment.start[0]}`;
      const axis = horizontal ? 0 : 1;
      return total + (segmentKey === key ? Math.abs(segment.end[axis] - segment.start[axis]) : 0);
    }, 0);
    expect(visibleLength, `${key} 应完整覆盖且只描边一次`).toBeCloseTo(unionLength);
  }
  const arcKey = (segment: Segment) => JSON.stringify([segment.start, segment.command]);
  expect(
    visible
      .filter(segment => segment.command[0] === 'A')
      .map(arcKey)
      .sort(),
  ).toEqual([...new Set(originals.filter(segment => segment.command[0] === 'A').map(arcKey))].sort());
}

function segments(path: PathArray): Segment[] {
  const result: Segment[] = [];
  let cursor: Point = [0, 0];
  for (const command of path) {
    const end = command.slice(-2) as Point;
    if (command[0] !== 'M') result.push({ command, end, start: cursor });
    cursor = end;
  }
  return result;
}

const fixtures: Array<{ destroy: () => void }> = [];
registerCustomExtensions();

function createTopology(targetYs: number[], targetXs = targetYs.map(() => 340)) {
  const data: EdgeData[] = targetYs.map((_, index) => ({
    id: `edge-${index}`,
    source: 'source',
    target: `target-${index}`,
    data: { isPrimary: true },
  }));
  const graph = new Graph({
    data: { nodes: [{ id: 'source' }, ...targetYs.map((_, index) => ({ id: `target-${index}` }))], edges: data },
    animation: false,
  });
  const hidden = new Set<string>();
  vi.spyOn(graph, 'getElementVisibility').mockImplementation(id => (hidden.has(id) ? 'hidden' : 'visible'));
  const node = (x: number, y: number) => ({
    getBBox: () => ({ width: 240, height: 48 }),
    getPosition: () => [x, y],
  });
  const elements = new Map<string, unknown>([
    ['source', node(0, 0)],
    ...targetYs.map((y, index) => [`target-${index}`, node(targetXs[index], y)] as [string, unknown]),
  ]);
  const context = { graph, element: { getElement: (id: string) => elements.get(id) } } as unknown as RuntimeContext;
  const edgeClass = getExtension(ExtensionCategory.EDGE, 'primary-edge')!;
  const edges = data.map(datum => {
    const edge = new edgeClass({
      id: datum.id,
      context,
      style: {
        sourceNode: datum.source,
        targetNode: datum.target,
        stroke: '#C4CAD6',
        lineWidth: 1,
        halo: false,
      },
    }) as Polyline;
    elements.set(datum.id!, edge);
    return edge;
  });
  const behaviorClass = getExtension(ExtensionCategory.BEHAVIOR, 'deduplicate-primary-edges');
  const behavior = behaviorClass ? new behaviorClass(context, {}) : undefined;
  const redraw = () => graph.emit('afterdraw');
  redraw();
  fixtures.push({
    destroy: () => {
      if (behavior && !behavior.destroyed) behavior.destroy();
      edges.forEach(edge => edge.destroy());
      graph.destroy();
    },
  });
  return { behavior, data, edges, elements, graph, hidden, redraw };
}

afterEach(() => {
  fixtures.splice(0).forEach(fixture => fixture.destroy());
  vi.restoreAllMocks();
});

describe('主边普通描边去重与完整交互路径', () => {
  it.each([
    [0, 48, 96, 144],
    [-144, -96, -48, 0, 48, 96, 144],
    [144, 48, 96, 0],
    [2, 8, 48, 96],
    [48, 48, 96],
  ])('分支坐标 %j：公共水平段、竖直段及圆角只描边一次', (...ys) => {
    const { edges } = createTopology(ys);
    expectSingleStroke(edges);
  });

  it('保留每条完整命中路径、原线宽和不透明的目标箭头', () => {
    const { edges } = createTopology([0, 48, 96]);
    for (const edge of edges) {
      const key = edge.getShape<Path>('key');
      const visible = edge.getShape<Path>('visible-path');
      expect(key.attributes.strokeOpacity).toBe(0);
      expect(key.attributes.lineWidth).toBe(1);
      expect(key.attributes.pointerEvents).not.toBe('none');
      expect(visible?.attributes.pointerEvents).toBe('none');
      expect(visible?.attributes.strokeOpacity).toBe(1);
      const path = key.attributes.d as PathArray;
      expect(path[0]).toEqual(['M', 240, 24]);
      expect(path.at(-1)?.slice(-2)).toEqual([340, Number(edge.id.slice(-1)) * 48 + 24]);
      const arrow = key.parsedStyle.markerEnd as Path;
      expect(arrow).toBeDefined();
      expect(arrow.attributes.strokeOpacity).toBe(1);
    }
  });

  it('选中只增加该关系完整光晕，取消后公共段仍只描边一次', () => {
    const { edges, redraw } = createTopology([0, 48, 96]);
    const selected = edges[1];
    const fullPath = selected.getShape<Path>('key').attributes.d;
    selected.update({ halo: true, haloLineWidth: 12, haloStrokeOpacity: 0.25, haloPointerEvents: 'none' });
    redraw();
    const halo = selected.getShape<Path>('halo');
    expect(halo.attributes.d).toEqual(fullPath);
    expect(halo.attributes.strokeOpacity).toBe(0.25);
    expect(edges[0].getShape('halo')).toBeUndefined();
    expect(edges[2].getShape('halo')).toBeUndefined();
    expectSingleStroke(edges);
    selected.update({ halo: false });
    redraw();
    expect(selected.getShape('halo')).toBeUndefined();
    expectSingleStroke(edges);
  });

  it('隐藏拥有公共段的分支后，其余可见分支补齐主干；恢复后重新去重', () => {
    const { edges, hidden, redraw } = createTopology([144, 48, 96]);
    hidden.add(edges[0].id);
    redraw();
    expectSingleStroke(edges.slice(1));
    hidden.clear();
    redraw();
    expectSingleStroke(edges);
  });

  it('删除拥有公共段的分支后，剩余分支仍完整显示', () => {
    const { edges, elements, graph, redraw } = createTopology([144, 48, 96]);
    graph.removeEdgeData([edges[0].id]);
    elements.delete(edges[0].id);
    redraw();
    expectSingleStroke(edges.slice(1));
  });

  it('重布局更新终点坐标后使用新路径去重，不复用旧主干', () => {
    const { edges, elements, redraw } = createTopology([48, 96, 144]);
    for (const [index, edge] of edges.entries()) {
      elements.set(`target-${index}`, {
        getBBox: () => ({ width: 240, height: 48 }),
        getPosition: () => [340, -48 * (index + 1)],
      });
      edge.update({});
    }
    redraw();
    expectSingleStroke(edges);
    expect(edges[2].getShape<Path>('key').attributes.d?.at(-1)).toEqual(['L', 340, -120]);
  });

  it('布局的静默重绘后通过 afterlayout 恢复公共段去重', () => {
    const { edges, graph } = createTopology([48, 96, 144]);
    edges.forEach(edge => edge.update({}));
    graph.emit('afterlayout');
    expectSingleStroke(edges);
  });

  it('终点不在同列时，仅合并真正重合的线段，不截断不同位置的分支', () => {
    const { edges } = createTopology([48, 96, 144], [340, 400, 340]);
    expectSingleStroke(edges);
  });

  it('行为销毁解除监听，重新启用会恢复去重；多图互不影响', () => {
    const first = createTopology([48, 96]);
    const second = createTopology([48, 96]);
    expect(first.behavior).toBeDefined();
    const off = vi.spyOn(first.graph, 'off');
    first.behavior?.destroy();
    expect(off).toHaveBeenCalledWith('afterdraw', expect.any(Function));
    expect(off).toHaveBeenCalledWith('afterlayout', expect.any(Function));
    first.hidden.add(first.edges[0].id);
    first.redraw();
    second.redraw();
    expectSingleStroke(second.edges);
    const behaviorClass = getExtension(ExtensionCategory.BEHAVIOR, 'deduplicate-primary-edges')!;
    const context = {
      graph: first.graph,
      element: { getElement: (id: string) => first.elements.get(id) },
    } as unknown as RuntimeContext;
    const restored = new behaviorClass(context, {});
    expectSingleStroke(first.edges.slice(1));
    restored.destroy();
  });

  it('同源混有实线直连边与虚线桥接边时，公共主干优先归属实线边', () => {
    const { edges, graph, redraw } = createTopology([48, 144]);
    graph.updateEdgeData([{ id: edges[1].id, data: { isFilteredBridge: true, isPrimary: true } }]);
    redraw();
    expectSingleStroke(edges);
    const directSegments = segments(edges[0].getShape<Path>('visible-path').attributes.d as PathArray);
    const bridgeSegments = segments(edges[1].getShape<Path>('visible-path').attributes.d as PathArray);
    // 实线直连边独占水平出线段（y=24）与公共竖直段；虚线桥接边不重画 y=24 的公共出线段
    expect(directSegments.some(s => s.command[0] === 'L' && s.start[1] === 24 && s.end[1] === 24)).toBe(true);
    expect(bridgeSegments.some(s => s.command[0] === 'L' && s.start[1] === 24 && s.end[1] === 24)).toBe(false);
    // 公共竖直段 y=32..64 属于实线边，虚线桥接边只从 y=64 往下画独享段
    const bridgeVertical = bridgeSegments.find(s => s.command[0] === 'L' && s.start[0] === s.end[0]);
    expect(bridgeVertical?.start[1]).toBeGreaterThanOrEqual(64);
  });
});
