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

import { Path, Rect, Text } from '@antv/g';
import { type PathArray, BaseBehavior, ExtensionCategory, Polyline, register } from '@antv/g6';

import { EDGE_LENGTH } from './constants';
import { getTopoViz } from './topo-theme';
import { type NodeRect, computeAuxiliaryEdgePath } from './utils/auxiliary-edge-path';
import { deduplicatePrimaryEdgePaths } from './utils/primary-edge-path';

import type { Group } from '@antv/g';
import type {
  BaseBehaviorOptions,
  EdgeData,
  Graph,
  IElementEvent,
  IPointerEvent,
  PolylineStyleProps,
  RuntimeContext,
} from '@antv/g6';
interface ShowAuxiliaryEdgesOptions extends BaseBehaviorOptions {
  auxiliaryEdges?: EdgeData[];
  onEdgeHover?: (event: IElementEvent | null) => void;
}

const HOVER_LEAVE_DELAY = 500;

/**
 * 辅助边 — 虚线外绕避障折线，用于非主要依赖关系（hover / 选中节点时显示）
 * 路径形状：扫描垂直跨越区间内所有可见节点的最大右边界，统一从右侧空闲通道外绕，避免穿透或被节点遮挡
 */
class AuxiliaryEdge extends Polyline {
  protected getKeyPath(): PathArray {
    const { sourceNode, targetNode, context } = this;
    if (!sourceNode || !targetNode) return [['M', 0, 0]];
    const sourceBBox = sourceNode.getBBox();
    const targetBBox = targetNode.getBBox();
    const [x1, y1] = sourceNode.getPosition();
    const [x2, y2] = targetNode.getPosition();

    const sourceRect: NodeRect = {
      id: sourceNode.id,
      x: x1,
      y: y1,
      width: sourceBBox.width,
      height: sourceBBox.height,
    };
    const targetRect: NodeRect = {
      id: targetNode.id,
      x: x2,
      y: y2,
      width: targetBBox.width,
      height: targetBBox.height,
    };

    const allVisibleNodes: NodeRect[] = [];
    const { graph, element } = context ?? {};
    if (graph && element) {
      for (const nodeDatum of graph.getNodeData()) {
        if (!nodeDatum.id || graph.getElementVisibility(nodeDatum.id) === 'hidden') continue;
        const el = element.getElement(nodeDatum.id) as
          undefined | { getBBox?: () => { height: number; width: number }; getPosition?: () => [number, number] };
        if (!el?.getBBox || !el?.getPosition) continue;
        const bbox = el.getBBox();
        const [nx, ny] = el.getPosition();
        allVisibleNodes.push({ id: nodeDatum.id, x: nx, y: ny, width: bbox.width, height: bbox.height });
      }
    }

    // 优先使用 addAuxiliaryEdges 阶段预计算的 laneIndex，避免在渲染热路径重复遍历边列表
    const edgeData = graph?.getEdgeData(this.id);
    const precomputedLane = (edgeData?.data as undefined | { laneIndex?: number })?.laneIndex;
    const laneIndex = typeof precomputedLane === 'number' ? precomputedLane : 0;

    return computeAuxiliaryEdgePath(sourceRect, targetRect, allVisibleNodes, { laneIndex });
  }

  protected getKeyStyle(attributes: Required<PolylineStyleProps>) {
    // G6 v5 边的 attributes 不含 states 字段，需从 graph 实例读取真实状态
    const states = this.context?.graph?.getElementState(this.id) ?? [];
    const isActive = states.includes('active');
    return {
      ...super.getKeyStyle(attributes),
      // 只放宽指针命中范围（小于通道间距 16，避免相邻辅助边互相遮挡），保持虚线视觉宽度。
      increasedLineWidthForHitTesting: 14,
      lineWidth: isActive ? 1.5 : 1,
      // G 中 undefined 不会清除已有 lineDash，需显式传空数组才能在悬停时切回实线。
      lineDash: isActive ? [] : [4, 3],
    };
  }

  render(attributes: Required<PolylineStyleProps>, container: Group) {
    super.render(attributes, container);
    const opacity = Number(attributes.endArrowStrokeOpacity ?? attributes.strokeOpacity ?? 1);
    this.drawTargetArrow({
      ...attributes,
      endArrow: true,
      endArrowFill: attributes.stroke,
      endArrowFillOpacity: opacity,
      endArrowLineWidth: 0,
      endArrowSize: 6,
      endArrowStroke: attributes.stroke,
      endArrowStrokeOpacity: opacity,
      endArrowType: 'triangle',
    });
  }
}

class DeduplicatePrimaryEdges extends BaseBehavior {
  private onAfterDraw = () => {
    const { graph, element } = this.context;
    if (!element) return;
    const groups = new Map<string, { paths: Map<string, PathArray>; priorityIds: Set<string> }>();
    const edges = new Map<string, PrimaryEdge>();
    for (const data of graph.getEdgeData()) {
      if (!data.data?.isPrimary || !data.id || graph.getElementVisibility(data.id) === 'hidden') continue;
      const edge = element.getElement<PrimaryEdge>(data.id);
      if (!(edge instanceof PrimaryEdge)) continue;
      const source = data.source as string;
      const group = groups.get(source) ?? { paths: new Map<string, PathArray>(), priorityIds: new Set<string>() };
      group.paths.set(data.id, edge.getShape<Path>('key').attributes.d as PathArray);
      // 普通实线主边优先占有公共主干，避免虚线桥接边把直连分支的前半段染成虚线
      if (!data.data?.isFilteredBridge) group.priorityIds.add(data.id);
      groups.set(source, group);
      edges.set(data.id, edge);
    }
    for (const { paths, priorityIds } of groups.values()) {
      for (const [id, path] of deduplicatePrimaryEdgePaths(paths, priorityIds)) edges.get(id)?.setVisiblePath(path);
    }
  };

  constructor(context: RuntimeContext, options: BaseBehaviorOptions) {
    super(context, options);
    context.graph.on('afterdraw', this.onAfterDraw);
    context.graph.on('afterlayout', this.onAfterDraw);
    this.onAfterDraw();
  }

  destroy(): void {
    this.context.graph.off('afterdraw', this.onAfterDraw);
    this.context.graph.off('afterlayout', this.onAfterDraw);
    super.destroy();
  }
}

/**
 * 主边 — 用于树形结构主关系
 * 路径形状：源节点右侧 → 水平 → 圆弧转角 → 竖直 → 圆弧转角 → 水平 → 目标节点左侧
 */
class PrimaryEdge extends Polyline {
  static edgeOffset = 0;
  static lineWidth = 1;
  /** 转角圆弧半径 */
  static radius = 8;

  private isFilteredBridge(): boolean {
    const data = this.context?.graph?.getEdgeData(this.id)?.data as undefined | { isFilteredBridge?: boolean };
    return Boolean(data?.isFilteredBridge);
  }

  protected drawKeyShape(attributes: Required<PolylineStyleProps>, container: Group) {
    const key = super.drawKeyShape(attributes, container);
    const isBridge = this.isFilteredBridge();
    const isActive = (this.context?.graph?.getElementState(this.id) ?? []).includes('active');
    this.upsert(
      'visible-path',
      Path,
      {
        ...this.getKeyStyle(attributes),
        lineDash: isBridge ? [4, 3] : undefined,
        lineWidth: isBridge && isActive ? 1.5 : PrimaryEdge.lineWidth,
        strokeOpacity: Number(attributes.strokeOpacity ?? 1),
        pointerEvents: 'none',
      },
      container,
    );
    if (isBridge && this.sourceNode && this.targetNode) {
      const { width } = this.sourceNode.getBBox();
      const { height: targetHeight } = this.targetNode.getBBox();
      const [x1] = this.sourceNode.getPosition();
      const [x2, y2] = this.targetNode.getPosition();
      const midX = x1 + width + EDGE_LENGTH / 2;
      // 居中放在分支圆角与目标小三角箭头之间的水平虚线段上，避开折叠按钮和箭头
      const badgeX = (midX + PrimaryEdge.radius + (x2 - 6)) / 2;
      const badgeY = y2 + targetHeight / 2 - PrimaryEdge.edgeOffset;
      this.upsert(
        'bridge-badge',
        Rect,
        {
          x: badgeX - 11,
          y: badgeY - 7,
          width: 22,
          height: 14,
          radius: 7,
          fill: getTopoViz().nodePlate,
          stroke: attributes.stroke,
          lineWidth: 1,
          // G 中 undefined 不会清除已有 lineDash，需显式传空数组才能在悬停时切回实线
          lineDash: isActive ? [] : [3, 2],
          cursor: 'pointer',
        },
        container,
      );
      this.upsert(
        'bridge-text',
        Text,
        {
          x: badgeX,
          y: badgeY,
          text: '⋯',
          fontSize: 12,
          textAlign: 'center',
          textBaseline: 'middle',
          fill: attributes.stroke,
          pointerEvents: 'none',
        },
        container,
      );
    } else {
      this.upsert('bridge-badge', Rect, false, container);
      this.upsert('bridge-text', Text, false, container);
    }
    return key;
  }

  protected drawTargetArrow(attributes: Required<PolylineStyleProps>) {
    // key path 本身 strokeOpacity=0（由 visible-path 渲染），必须显式保留箭头不透明度
    const opacity = Number(attributes.endArrowStrokeOpacity ?? attributes.strokeOpacity ?? 1);
    super.drawTargetArrow({
      ...attributes,
      endArrow: true,
      endArrowFill: attributes.stroke,
      endArrowFillOpacity: opacity,
      endArrowLineWidth: 0,
      endArrowSize: 6,
      endArrowStroke: attributes.stroke,
      endArrowStrokeOpacity: opacity,
      endArrowType: 'triangle',
    });
  }

  protected getKeyPath(): PathArray {
    const { sourceNode, targetNode } = this;
    if (!sourceNode || !targetNode) return [['M', 0, 0]];
    const { width, height } = sourceNode.getBBox();
    const [x1, y1] = sourceNode.getPosition();
    const [x2, y2] = targetNode.getPosition();

    const offset = PrimaryEdge.edgeOffset;
    const r = PrimaryEdge.radius;

    // 起点：源节点右侧中心
    const startX = x1 + width;
    const startY = y1 + height / 2 - offset;
    // 终点：目标节点左侧中心
    const endX = x2;
    const endY = y2 + height / 2 - offset;
    // 竖直主干固定对齐父节点右侧 EDGE_LENGTH / 2（与折叠圆环中心重合），不随桥接边拉宽而漂移
    const midX = x1 + width + EDGE_LENGTH / 2;

    // 如果 Y 坐标相同（水平直线），无需转角
    if (Math.abs(startY - endY) < 1) {
      return [
        ['M', startX, startY],
        ['L', endX, endY],
      ];
    }

    const dy = endY - startY;
    const dirY = dy > 0 ? 1 : -1;
    const absDy = Math.abs(dy);
    // 如果垂直距离不足两倍圆弧半径，缩小半径以适应
    const effectiveR = Math.min(r, absDy / 2, Math.abs(midX - startX), Math.abs(endX - midX));

    const path: PathArray = [
      // 起点
      ['M', startX, startY],
      // 水平线到第一个转角前
      ['L', midX - effectiveR, startY],
      // 第一个圆弧转角（水平 → 竖直）
      ['A', effectiveR, effectiveR, 0, 0, dirY > 0 ? 1 : 0, midX, startY + dirY * effectiveR],
      // 竖直线到第二个转角前
      ['L', midX, endY - dirY * effectiveR],
      // 第二个圆弧转角（竖直 → 水平）
      ['A', effectiveR, effectiveR, 0, 0, dirY > 0 ? 0 : 1, midX + effectiveR, endY],
      // 水平线到终点
      ['L', endX, endY],
    ];

    return path;
  }

  protected getKeyStyle(attributes: Required<PolylineStyleProps>) {
    const isBridge = this.isFilteredBridge();
    return {
      ...super.getKeyStyle(attributes),
      lineWidth: PrimaryEdge.lineWidth,
      strokeOpacity: 0,
      ...(isBridge ? { increasedLineWidthForHitTesting: 10, cursor: 'pointer' as const } : {}),
    };
  }

  setVisiblePath(path: PathArray) {
    this.getShape<Path>('visible-path')?.attr({ d: path });
  }
}

/**
 * 自定义 Behavior：hover / 点击节点时动态绘制或移除辅助边。
 * 辅助边不参与布局计算，所有交互状态收敛在实例内部并通过 requestSeq 防止异步竞态。
 */
class ShowAuxiliaryEdgesOnHover extends BaseBehavior<ShowAuxiliaryEdgesOptions> {
  private activeEdgeIds: string[] = [];
  private activeSourceNodeId: null | string = null;
  private cancelHide = () => {
    clearTimeout(this.hideTimer);
    this.hideTimer = undefined;
  };
  private endHover = () => {
    // 只要指针仍在节点、边或浮窗任一区域内，就跳过本次过期计时器。
    if (this.isPointerOnNode || this.isPointerOnEdge || this.isPointerInTooltip) {
      this.cancelHide();
      return;
    }

    this.cancelHide();
    this.clearEdgeHover();
    // 只有单击锁定的节点保留辅助边；滑过永久桥接边后移出空白处仍需清理临时辅助边。
    if (!this.selectedNodeId && this.activeEdgeIds.length > 0) {
      void this.removeActiveAuxiliaryEdges();
    }
  };
  private hideTimer?: ReturnType<typeof setTimeout>;
  private hoveredEdgeId?: string;
  private isDestroying = false;
  private isDragging = false;
  private isPointerInTooltip = false;
  private isPointerOnEdge = false;
  private isPointerOnNode = false;

  private onCanvasClick = () => {
    this.resetPointerState();
    this.selectedNodeId = null;
    void this.removeActiveAuxiliaryEdges();
  };

  private onCollapseChanged = () => {
    const { graph } = this.context;
    const selectedHidden = this.selectedNodeId !== null && !isNodeRendered(graph, this.selectedNodeId);
    const sourceHidden = this.activeSourceNodeId !== null && !isNodeRendered(graph, this.activeSourceNodeId);
    const anyEdgeInvalid = this.activeEdgeIds.some(id => {
      if (!graph.hasEdge(id)) return true;
      const edge = graph.getEdgeData(id);
      return !isNodeRendered(graph, edge.source as string) || !isNodeRendered(graph, edge.target as string);
    });
    if (selectedHidden || sourceHidden || anyEdgeInvalid) {
      this.resetPointerState();
      if (selectedHidden) this.selectedNodeId = null;
      void this.removeActiveAuxiliaryEdges();
    }
  };

  private onContainerPointerLeave = () => {
    // 移出画布容器时可能直接进入兄弟 DOM 浮窗，这里只清空画布内的节点/边标记。
    this.isPointerOnNode = false;
    this.isPointerOnEdge = false;
    this.scheduleHide();
  };

  private onDragend = () => {
    this.isDragging = false;
  };

  private onDragstart = () => {
    this.isDragging = true;
    this.resetPointerState();
    // 拖拽会改变边的位置，旧浮窗不能继续停在原来的坐标。
    this.endHover();
  };

  private onEdgeClick = (event: IElementEvent) => {
    const edgeId = event.target?.id;
    // 点击动态辅助边本身不解锁；点击主边则视为切出节点选中态
    if (edgeId && this.activeEdgeIds.includes(edgeId)) return;
    if (this.selectedNodeId) {
      this.selectedNodeId = null;
      void this.removeActiveAuxiliaryEdges();
    }
  };

  private onEdgeHover = (event: IElementEvent) => {
    const edgeId = event.target?.id;
    if (!edgeId || this.isDragging) return;
    const { graph } = this.context;
    // G6 v5 getEdgeData 对已删边直接抛错，必须先检查 hasEdge
    if (!graph.hasEdge(edgeId)) return;

    // 浮窗在画布外，直接移回原边时 G6 可能只有 pointermove，没有新的 pointerenter。
    if (this.hoveredEdgeId === edgeId) {
      this.isPointerOnEdge = true;
      this.isPointerInTooltip = false;
      this.cancelHide();
      return;
    }

    const isBridge = Boolean(graph.getEdgeData(edgeId)?.data?.isFilteredBridge);
    if (!this.activeEdgeIds.includes(edgeId) && !isBridge) return;

    // 从一条边直接移到另一条时，立即切换详情，不重建节点的整组辅助边。
    this.cancelHide();
    this.clearEdgeHover();
    this.isPointerOnEdge = true;
    this.isPointerInTooltip = false;
    this.hoveredEdgeId = edgeId;
    const nextStates = graph.getElementState(edgeId);
    if (!nextStates.includes('active')) {
      graph.setElementState(edgeId, [...nextStates, 'active'], false);
    }
    this.options.onEdgeHover?.(event);
  };

  private onEdgePointerLeave = (event: IElementEvent) => {
    if (this.hoveredEdgeId !== event.target?.id) return;
    this.isPointerOnEdge = false;
    this.scheduleHide();
  };

  private onNodeClick = (event: IElementEvent) => {
    const nodeId = (event.target as unknown as { id?: string })?.id;
    if (!nodeId) return;
    const { graph } = this.context;
    // 点击根节点不锁定辅助边，但如果之前锁定了其他节点，同步解除锁定并清理
    if (graph?.getNodeData(nodeId)?.data?.kind === 'App') {
      if (this.selectedNodeId) {
        this.selectedNodeId = null;
        void this.removeActiveAuxiliaryEdges();
      }
      return;
    }

    if (this.selectedNodeId === nodeId) {
      this.selectedNodeId = null;
      void this.removeActiveAuxiliaryEdges();
      return;
    }

    this.selectedNodeId = nodeId;
    void this.addAuxiliaryEdges(nodeId);
  };

  private onNodePointerEnter = (event: IPointerEvent) => {
    // 画布拖拽时, 不触发节点相关事件
    if (this.isDragging) return;
    const nodeId = (event.target as unknown as { id?: string })?.id;
    const domTarget = (event as IPointerEvent & { originalEvent?: PointerEvent }).originalEvent
      ?.srcElement as unknown as HTMLElement | undefined;

    // 防止点击折叠按钮或已有选中节点时触发 hover 切换
    if (domTarget?.classList?.contains('custom-collapse') || !nodeId || this.selectedNodeId) return;
    this.isPointerOnNode = true;
    this.cancelHide();
    // 回到当前已展开辅助边的源节点时直接保留现有关系和浮窗，避免闪断重建。
    if (this.activeSourceNodeId === nodeId && this.activeEdgeIds.length > 0) return;
    void this.addAuxiliaryEdges(nodeId);
  };

  private onNodePointerLeave = () => {
    this.isPointerOnNode = false;
    if (this.selectedNodeId) return;
    this.scheduleHide();
  };

  private onTooltipPointerEnter = () => {
    this.isPointerInTooltip = true;
    this.cancelHide();
  };

  private onTooltipPointerLeave = () => {
    this.isPointerInTooltip = false;
    this.scheduleHide();
  };

  private onViewportChange = () => {
    if (!this.hoveredEdgeId) return;
    this.isPointerOnEdge = false;
    this.isPointerInTooltip = false;
    this.clearEdgeHover();
  };

  private requestSeq = 0;

  private resetPointerState = () => {
    this.isPointerOnNode = false;
    this.isPointerOnEdge = false;
    this.isPointerInTooltip = false;
  };

  private scheduleHide = () => {
    if (this.isPointerOnNode || this.isPointerOnEdge || this.isPointerInTooltip) return;
    // 节点、辅助边和浮窗共用一个计时器，留出跨越间隙的时间。
    this.cancelHide();
    this.hideTimer = setTimeout(this.endHover, HOVER_LEAVE_DELAY);
  };

  private selectedNodeId: null | string = null;

  static defaultOptions: Partial<ShowAuxiliaryEdgesOptions> = {
    auxiliaryEdges: [],
  };

  /**
   * 添加辅助边
   * @param nodeId 节点ID
   */
  private async addAuxiliaryEdges(nodeId: string) {
    const seq = ++this.requestSeq;
    await this.clearActiveAuxiliaryEdges();
    if (seq !== this.requestSeq || this.isDestroying || this.destroyed) return;

    const { graph } = this.context;
    if (!isNodeRendered(graph, nodeId)) return;

    const related = this.getRelatedAuxiliaryEdges(nodeId);
    if (!related.length) return;

    this.activeSourceNodeId = nodeId;
    this.activeEdgeIds = related.map(e => e.id!);
    graph.addEdgeData(related);
    if (!this.isDestroying && !this.destroyed) {
      await graph.draw();
    }
  }

  private bindEvents() {
    const { graph } = this.context;
    graph.on('canvas:click', this.onCanvasClick);
    graph.on('edge:click', this.onEdgeClick);
    graph.on('node:click', this.onNodeClick);
    graph.on('node:pointerenter', this.onNodePointerEnter);
    graph.on('node:pointerleave', this.onNodePointerLeave);
    graph.on('edge:pointerenter', this.onEdgeHover);
    graph.on('edge:pointermove', this.onEdgeHover);
    graph.on('edge:pointerleave', this.onEdgePointerLeave);
    graph.on('edge-tooltip:pointerenter', this.onTooltipPointerEnter);
    graph.on('edge-tooltip:pointerleave', this.onTooltipPointerLeave);
    graph.on('auxiliary:pointerleave', this.onContainerPointerLeave);
    graph.on('collapse:changed', this.onCollapseChanged);
    // 监听通用 dragstart/dragend（含从节点起拖），与 G6 内置 DragCanvas 保持一致
    graph.on('dragstart', this.onDragstart);
    graph.on('dragend', this.onDragend);
    graph.on('wheel', this.onViewportChange);
    graph.on('aftertransform', this.onViewportChange);
  }

  /** 内部清理：移除当前辅助边，不递增 requestSeq */
  private async clearActiveAuxiliaryEdges() {
    this.cancelHide();
    const removingSet = new Set(this.activeEdgeIds);
    // 只有即将被删除的动态辅助边跳过取消 active；永久桥接边必须显式清除高亮态
    this.clearEdgeHover(removingSet);
    this.activeSourceNodeId = null;
    if (!this.activeEdgeIds.length) return;

    const { graph } = this.context;
    const toRemove = this.activeEdgeIds.filter(id => graph.hasEdge(id));
    this.activeEdgeIds = [];
    if (!toRemove.length) return;

    graph.removeEdgeData(toRemove);
    if (!this.isDestroying && !this.destroyed) {
      await graph.draw();
    }
  }

  private clearEdgeHover(removingIds?: Set<string>) {
    const edgeId = this.hoveredEdgeId;
    if (removingIds?.size) this.isPointerInTooltip = false;
    this.isPointerOnEdge = false;
    if (!edgeId) return;

    this.hoveredEdgeId = undefined;
    this.options.onEdgeHover?.(null);

    const { graph } = this.context;
    if (!removingIds?.has(edgeId) && graph.hasEdge(edgeId)) {
      graph.setElementState(
        edgeId,
        graph.getElementState(edgeId).filter(state => state !== 'active'),
        false,
      );
    }
  }

  private getRelatedAuxiliaryEdges(nodeId: string): EdgeData[] {
    const { graph } = this.context;
    const allAuxEdges = this.options.auxiliaryEdges ?? [];
    // 两端节点必须真实处于渲染态，避免给已折叠销毁的后代节点画辅助边触发 getBBox 异常
    return allAuxEdges
      .filter(e => {
        const src = e.source as string;
        const tgt = e.target as string;
        if (src !== nodeId && tgt !== nodeId) return false;
        return isNodeRendered(graph, src) && isNodeRendered(graph, tgt);
      })
      .map((edge, idx) => ({
        ...edge,
        data: { ...edge.data, laneIndex: idx },
      }));
  }

  /**
   * 外部事件触发的移除辅助边并恢复状态（取消在途 addAuxiliaryEdges 任务）
   */
  private async removeActiveAuxiliaryEdges() {
    this.requestSeq += 1;
    await this.clearActiveAuxiliaryEdges();
  }

  private unbindEvents() {
    const { graph } = this.context;
    graph.off('canvas:click', this.onCanvasClick);
    graph.off('edge:click', this.onEdgeClick);
    graph.off('node:click', this.onNodeClick);
    graph.off('node:pointerenter', this.onNodePointerEnter);
    graph.off('node:pointerleave', this.onNodePointerLeave);
    graph.off('edge:pointerenter', this.onEdgeHover);
    graph.off('edge:pointermove', this.onEdgeHover);
    graph.off('edge:pointerleave', this.onEdgePointerLeave);
    graph.off('edge-tooltip:pointerenter', this.onTooltipPointerEnter);
    graph.off('edge-tooltip:pointerleave', this.onTooltipPointerLeave);
    graph.off('auxiliary:pointerleave', this.onContainerPointerLeave);
    graph.off('collapse:changed', this.onCollapseChanged);
    graph.off('dragstart', this.onDragstart);
    graph.off('dragend', this.onDragend);
    graph.off('wheel', this.onViewportChange);
    graph.off('aftertransform', this.onViewportChange);
  }

  constructor(context: RuntimeContext, options: Partial<ShowAuxiliaryEdgesOptions>) {
    super(context, Object.assign({}, ShowAuxiliaryEdgesOnHover.defaultOptions, options));
    this.bindEvents();
  }

  destroy(): void {
    // 销毁阶段只清理计时器与监听器，不再触发异步 graph.draw()，避免销毁后 unhandledRejection
    this.isDestroying = true;
    this.requestSeq += 1;
    this.cancelHide();
    this.resetPointerState();
    this.hoveredEdgeId = undefined;
    this.options.onEdgeHover?.(null);
    this.selectedNodeId = null;
    this.activeSourceNodeId = null;
    this.activeEdgeIds = [];
    this.isDragging = false;
    this.unbindEvents();
    super.destroy();
  }

  update(options: Partial<ShowAuxiliaryEdgesOptions>) {
    this.options.auxiliaryEdges = options.auxiliaryEdges ?? this.options.auxiliaryEdges;
    const { graph } = this.context;

    // 浮窗停留在桥接边或辅助边上时，若该边因筛选/轮询被删，先重置指针状态避免死锁
    if (this.hoveredEdgeId && !graph.hasEdge(this.hoveredEdgeId)) {
      this.resetPointerState();
      this.clearEdgeHover(new Set([this.hoveredEdgeId]));
    }

    const selectedGone = this.selectedNodeId !== null && !isNodeRendered(graph, this.selectedNodeId);
    if (selectedGone) {
      this.selectedNodeId = null;
      void this.removeActiveAuxiliaryEdges();
      return;
    }

    const sourceId = this.selectedNodeId ?? this.activeSourceNodeId;
    if (!sourceId) return;

    const nextRelated = this.getRelatedAuxiliaryEdges(sourceId);
    const nextSignature = JSON.stringify(nextRelated.map(edge => [edge.id, edge.data]));
    const currentSignature = JSON.stringify(
      this.activeEdgeIds.map(id => (graph.hasEdge(id) ? [id, graph.getEdgeData(id)?.data] : null)),
    );
    if (nextSignature !== currentSignature) {
      if (nextRelated.length > 0) void this.addAuxiliaryEdges(sourceId);
      else void this.removeActiveAuxiliaryEdges();
    }
  }
}

/**
 * 判断节点在 G6 画布中是否真实处于渲染态。
 * G6 折叠分支会销毁后代图形但保留节点数据，且 getElementVisibility 对已销毁元素仍返回 'visible'，
 * 因此必须检查 element controller 中是否仍持有图形实例。
 */
export function isNodeRendered(graph: Graph, id: string): boolean {
  if (!id || !graph.hasNode(id) || graph.getElementVisibility(id) === 'hidden') return false;
  const elementCtrl = (graph as unknown as { context?: { element?: { getElement?: (key: string) => unknown } } })
    .context?.element;
  return elementCtrl?.getElement ? Boolean(elementCtrl.getElement(id)) : true;
}

export function registerCustomExtensions() {
  register(ExtensionCategory.EDGE, 'primary-edge', PrimaryEdge);
  register(ExtensionCategory.EDGE, 'auxiliary-edge', AuxiliaryEdge);
  register(ExtensionCategory.BEHAVIOR, 'deduplicate-primary-edges', DeduplicatePrimaryEdges);
  register(ExtensionCategory.BEHAVIOR, 'show-auxiliary-edges', ShowAuxiliaryEdgesOnHover);
}
