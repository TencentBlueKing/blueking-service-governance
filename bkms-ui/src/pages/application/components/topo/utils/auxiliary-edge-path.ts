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

export interface AuxiliaryEdgePathOptions {
  /** 外侧通道相对最右节点边界的留白（像素） */
  channelPadding?: number;
  /** 多条并发辅助边的通道间隔（像素） */
  laneGap?: number;
  /** 当前辅助边所在通道编号（从 0 开始，避免多条边重合） */
  laneIndex?: number;
  /** 同行判定阈值（像素） */
  parallelThreshold?: number;
  /** 转角圆弧半径（像素） */
  radius?: number;
  /** 同行右侧有节点阻挡时，进入行间空隙的竖直偏移（像素） */
  rowGapOffset?: number;
  /** 同行上方 U 型绕行偏移（像素） */
  uShapeOffset?: number;
}

export interface NodeRect {
  height: number;
  id?: string;
  width: number;
  x: number;
  y: number;
}

const DEFAULT_PARALLEL_THRESHOLD = 10;
const DEFAULT_RADIUS = 8;
const DEFAULT_CHANNEL_PADDING = 28;
const DEFAULT_LANE_GAP = 16;
const DEFAULT_ROW_GAP_OFFSET = 10;
const DEFAULT_U_OFFSET = 22;
const Y_INTERSECT_PADDING = 4;

/**
 * 计算避开所有可见节点的辅助边路径（面向 LR 缩进树布局）。
 *
 * - 同行（Y 差值小于阈值）：走上方 U 型避障通道（按底边降序扫描障碍避免顺序依赖）。
 * - 同列且上下之间没有其他节点：直接竖直接到对端，不再绕到右侧。
 * - 其余跨行：走竖直通道。源或目标右侧被挡住时，先进入行间空隙再转向；
 *   通道宽度只按这段竖直行程上真正挡路的节点计算，避免把已经离开的同行节点继续算进去。
 */
export function computeAuxiliaryEdgePath(
  source: NodeRect,
  target: NodeRect,
  allVisibleNodes: NodeRect[],
  options: AuxiliaryEdgePathOptions = {},
): PathArray {
  const parallelThreshold = options.parallelThreshold ?? DEFAULT_PARALLEL_THRESHOLD;
  const radius = options.radius ?? DEFAULT_RADIUS;
  const channelPadding = options.channelPadding ?? DEFAULT_CHANNEL_PADDING;
  const laneGap = options.laneGap ?? DEFAULT_LANE_GAP;
  const laneIndex = options.laneIndex ?? 0;
  const rowGapOffset = options.rowGapOffset ?? DEFAULT_ROW_GAP_OFFSET;
  const uShapeOffset = options.uShapeOffset ?? DEFAULT_U_OFFSET;

  const sourceCenterX = source.x + source.width / 2;
  const sourceCenterY = source.y + source.height / 2;
  const targetCenterX = target.x + target.width / 2;
  const targetCenterY = target.y + target.height / 2;
  const dy = targetCenterY - sourceCenterY;

  // 情况 1：同行左右节点 -> 上方避障圆角 U 型通道
  if (Math.abs(dy) < parallelThreshold) {
    const minX = Math.min(source.x, target.x);
    const maxX = Math.max(source.x + source.width, target.x + target.width);
    const maxBottom = Math.max(source.y + source.height, target.y + target.height);
    const topOffset = uShapeOffset + laneIndex * laneGap;
    let minTop = Math.min(source.y, target.y);

    // 按底边从低到高（y+h 降序）扫描，障碍检测与最终 topY 共用 topOffset，避免多通道偏移撞上上方节点
    const sorted = [...allVisibleNodes].sort((a, b) => b.y + b.height - (a.y + a.height));
    for (const node of sorted) {
      const nodeRight = node.x + node.width;
      const nodeBottom = node.y + node.height;
      if (nodeRight > minX && node.x < maxX && nodeBottom > minTop - topOffset && node.y < maxBottom) {
        minTop = Math.min(minTop, node.y);
      }
    }

    const topY = minTop - topOffset;
    // 抬高横线后，端点正上方可能还有卡片。仅被挡的一端先从行间隙拐入不碰任何障碍的竖直通道。
    const buildTopLeg = (from: NodeRect, to: NodeRect): Array<[number, number]> => {
      const x = from.x + from.width / 2;
      const blocked = allVisibleNodes.some(n => n.y < from.y && n.y + n.height > topY && n.x < x && x < n.x + n.width);
      if (!blocked)
        return [
          [x, from.y],
          [x, topY],
        ];

      const dir: -1 | 1 = from.x < to.x ? 1 : -1;
      const laneShift = laneIndex * (laneGap / 2);
      const preferredX =
        dir > 0 ? from.x + from.width + channelPadding + laneShift : from.x - channelPadding - laneShift;
      // 通道多时偏移会超过行距。按底边降序找到上一行，给换道的圆角留出空间。
      const above = sorted.find(n => n.y + n.height < from.y);
      const aboveBottom = above ? above.y + above.height : topY;
      const minGapY = aboveBottom + Math.min(radius, (from.y - aboveBottom) / 2);
      const gapY = Math.max(minGapY, from.y - rowGapOffset - laneIndex * 4);
      const gapX = findClearVerticalX(preferredX, dir, topY, gapY, allVisibleNodes);
      return [
        [x, from.y],
        [x, gapY],
        [gapX, gapY],
        [gapX, topY],
      ];
    };

    return buildRoundedOrthogonalPath(
      [...buildTopLeg(source, target), ...buildTopLeg(target, source).reverse()],
      radius,
    );
  }

  const goingDown = targetCenterY > sourceCenterY;

  // 同列且中间没有挡路节点时，竖线比绕到右侧更短，也避免多条边在右侧叠成平行折线；多条同列边按 lane 水平错开
  const verticalX = findVerticalCorridorX(source, target, allVisibleNodes, laneIndex, laneGap);
  if (verticalX !== null) {
    const exitY = goingDown ? source.y + source.height : source.y;
    const enterY = goingDown ? target.y : target.y + target.height;
    return buildRoundedOrthogonalPath(
      [
        [verticalX, exitY],
        [verticalX, enterY],
      ],
      radius,
    );
  }

  // 情况 2：跨行节点 -> 走竖直通道。通道宽度按实际竖直行程上挡路的节点计算。
  const startRightX = source.x + source.width;
  const endRightX = target.x + target.width;

  const sourceBlocked = hasRightBlockerInRow(source, Number.POSITIVE_INFINITY, allVisibleNodes);
  const targetBlocked = hasRightBlockerInRow(target, Number.POSITIVE_INFINITY, allVisibleNodes);
  const sourceGapY = goingDown ? source.y + source.height + rowGapOffset : source.y - rowGapOffset;
  const targetGapY = goingDown ? target.y - rowGapOffset : target.y + target.height + rowGapOffset;
  const verticalTop = sourceBlocked ? sourceGapY : sourceCenterY;
  const verticalBottom = targetBlocked ? targetGapY : targetCenterY;

  let maxRight = Math.max(startRightX, endRightX);
  const runTop = Math.min(verticalTop, verticalBottom) - Y_INTERSECT_PADDING;
  const runBottom = Math.max(verticalTop, verticalBottom) + Y_INTERSECT_PADDING;
  for (const node of allVisibleNodes) {
    if (isEndpoint(node, source) || isEndpoint(node, target)) continue;
    const nodeBottom = node.y + node.height;
    if (nodeBottom >= runTop && node.y <= runBottom) {
      maxRight = Math.max(maxRight, node.x + node.width);
    }
  }
  const channelX = maxRight + channelPadding + laneIndex * laneGap;

  const points: Array<[number, number]> = [];

  // 源端出线：若同行右侧存在节点（如 Deploy 右侧紧挨 RS），走面向目标一侧的行间空隙绕出
  if (sourceBlocked) {
    const exitEdgeY = goingDown ? source.y + source.height : source.y;
    points.push([sourceCenterX, exitEdgeY], [sourceCenterX, sourceGapY], [channelX, sourceGapY]);
  } else {
    points.push([startRightX, sourceCenterY], [channelX, sourceCenterY]);
  }

  // 目标端入线：若同行右侧存在节点，经行间空隙折入目标上下边中点
  if (targetBlocked) {
    const enterEdgeY = goingDown ? target.y : target.y + target.height;
    points.push([channelX, targetGapY], [targetCenterX, targetGapY], [targetCenterX, enterEdgeY]);
  } else {
    points.push([channelX, targetCenterY], [endRightX, targetCenterY]);
  }

  return buildRoundedOrthogonalPath(points, radius);
}

/**
 * 将正交折线顶点序列转换为带圆弧转角的 SVG PathArray。
 * 相邻共线或重合顶点自动跳过，保证圆弧半径不超过半段长度。
 */
function buildRoundedOrthogonalPath(points: Array<[number, number]>, radius: number): PathArray {
  const cleaned: Array<[number, number]> = [];
  for (const pt of points) {
    const prev = cleaned.at(-1);
    if (!prev || Math.abs(prev[0] - pt[0]) > 0.01 || Math.abs(prev[1] - pt[1]) > 0.01) {
      cleaned.push(pt);
    }
  }
  if (cleaned.length === 0) return [['M', 0, 0]];
  if (cleaned.length === 1) return [['M', cleaned[0][0], cleaned[0][1]]];

  const path: PathArray = [['M', cleaned[0][0], cleaned[0][1]]];
  for (let i = 1; i < cleaned.length - 1; i += 1) {
    const [x0, y0] = cleaned[i - 1];
    const [x1, y1] = cleaned[i];
    const [x2, y2] = cleaned[i + 1];

    const dx1 = x1 - x0;
    const dy1 = y1 - y0;
    const dx2 = x2 - x1;
    const dy2 = y2 - y1;
    const len1 = Math.hypot(dx1, dy1);
    const len2 = Math.hypot(dx2, dy2);
    const r = Math.min(radius, len1 / 2, len2 / 2);

    // 叉积为 0 表示共线，无需圆角
    const cross = dx1 * dy2 - dy1 * dx2;
    if (r < 1 || Math.abs(cross) < 0.01) {
      path.push(['L', x1, y1]);
      continue;
    }

    const beforeX = x1 - (dx1 / len1) * r;
    const beforeY = y1 - (dy1 / len1) * r;
    const afterX = x1 + (dx2 / len2) * r;
    const afterY = y1 + (dy2 / len2) * r;
    const sweep = cross > 0 ? 1 : 0;

    path.push(['L', beforeX, beforeY]);
    path.push(['A', r, r, 0, 0, sweep, afterX, afterY]);
  }
  const last = cleaned.at(-1)!;
  path.push(['L', last[0], last[1]]);
  return path;
}

/** 沿指定方向平移竖直线 X 坐标，避开纵向区间 (topY, bottomY) 内的任意节点卡片 */
function findClearVerticalX(
  preferredX: number,
  dir: -1 | 1,
  topY: number,
  bottomY: number,
  allVisibleNodes: NodeRect[],
): number {
  const padding = 8;
  let x = preferredX;
  let steps = 0;
  while (steps < allVisibleNodes.length) {
    steps += 1;
    const hit = allVisibleNodes.find(
      n => n.y < bottomY && n.y + n.height > topY && x > n.x - padding && x < n.x + n.width + padding,
    );
    if (!hit) return x;
    x = dir > 0 ? hit.x + hit.width + padding : hit.x - padding;
  }
  return x;
}

/** 同列且中心对齐，并且两端之间的竖向走廊无阻挡时返回错开后的 X 坐标；否则返回 null */
function findVerticalCorridorX(
  source: NodeRect,
  target: NodeRect,
  allVisibleNodes: NodeRect[],
  laneIndex: number,
  laneGap: number,
): null | number {
  const sourceCenterX = source.x + source.width / 2;
  const targetCenterX = target.x + target.width / 2;
  if (Math.abs(sourceCenterX - targetCenterX) > DEFAULT_PARALLEL_THRESHOLD) return null;

  const goingDown = target.y + target.height / 2 > source.y + source.height / 2;
  const top = goingDown ? source.y + source.height : target.y + target.height;
  const bottom = goingDown ? target.y : source.y;
  if (bottom - top <= 0) return null;

  const overlapLeft = Math.max(source.x, target.x) + 16;
  const overlapRight = Math.min(source.x + source.width, target.x + target.width) - 16;
  const step = Math.ceil(laneIndex / 2) * laneGap;
  const x = sourceCenterX + (laneIndex === 0 ? 0 : laneIndex % 2 === 1 ? step : -step);
  if (x < overlapLeft || x > overlapRight) return null;

  for (const node of allVisibleNodes) {
    if (isEndpoint(node, source) || isEndpoint(node, target)) continue;
    if (x > node.x && x < node.x + node.width && bottom > node.y && top < node.y + node.height) return null;
  }
  return x;
}

/** 检查指定节点的同行右侧（到 channelX 之前）是否存在其他节点阻挡水平连线 */
function hasRightBlockerInRow(endpoint: NodeRect, channelX: number, allVisibleNodes: NodeRect[]): boolean {
  const rightEdge = endpoint.x + endpoint.width;
  const centerY = endpoint.y + endpoint.height / 2;
  for (const node of allVisibleNodes) {
    if (endpoint.id && node.id === endpoint.id) continue;
    if (node.x === endpoint.x && node.y === endpoint.y) continue;
    const blocksX = node.x + node.width > rightEdge && node.x < channelX;
    const blocksY = centerY >= node.y - 1 && centerY <= node.y + node.height + 1;
    if (blocksX && blocksY) return true;
  }
  return false;
}

function isEndpoint(node: NodeRect, endpoint: NodeRect): boolean {
  if (endpoint.id && node.id === endpoint.id) return true;
  return node.x === endpoint.x && node.y === endpoint.y;
}
