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
 * - 跨行（包含同列上下与跨列斜向）：走跨越区间最右节点外侧的竖直通道；
 *   若源或目标所在行的右侧还有同行子节点（dropCap: false 场景），先经行间空隙绕出再汇入右侧通道，
 *   确保水平段与竖直段均不穿透中间节点卡片。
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
    return buildRoundedOrthogonalPath(
      [
        [sourceCenterX, source.y],
        [sourceCenterX, topY],
        [targetCenterX, topY],
        [targetCenterX, target.y],
      ],
      radius,
    );
  }

  // 情况 2：跨行节点 -> 走跨越区间内最右节点外侧的竖直通道
  const startRightX = source.x + source.width;
  const endRightX = target.x + target.width;
  const spanTop = Math.min(source.y, target.y) - Y_INTERSECT_PADDING;
  const spanBottom = Math.max(source.y + source.height, target.y + target.height) + Y_INTERSECT_PADDING;

  let maxRight = Math.max(startRightX, endRightX);
  for (const node of allVisibleNodes) {
    const nodeBottom = node.y + node.height;
    if (nodeBottom >= spanTop && node.y <= spanBottom) {
      maxRight = Math.max(maxRight, node.x + node.width);
    }
  }

  const channelX = maxRight + channelPadding + laneIndex * laneGap;
  const goingDown = targetCenterY > sourceCenterY;

  const points: Array<[number, number]> = [];

  // 源端出线：若同行右侧存在节点（如 Deploy 右侧紧挨 RS），走面向目标一侧的行间空隙绕出
  if (hasRightBlockerInRow(source, channelX, allVisibleNodes)) {
    const exitEdgeY = goingDown ? source.y + source.height : source.y;
    const gapY = goingDown ? exitEdgeY + rowGapOffset : exitEdgeY - rowGapOffset;
    points.push([sourceCenterX, exitEdgeY], [sourceCenterX, gapY], [channelX, gapY]);
  } else {
    points.push([startRightX, sourceCenterY], [channelX, sourceCenterY]);
  }

  // 目标端入线：若同行右侧存在节点，经行间空隙折入目标上下边中点
  if (hasRightBlockerInRow(target, channelX, allVisibleNodes)) {
    const enterEdgeY = goingDown ? target.y : target.y + target.height;
    const gapY = goingDown ? enterEdgeY - rowGapOffset : enterEdgeY + rowGapOffset;
    points.push([channelX, gapY], [targetCenterX, gapY], [targetCenterX, enterEdgeY]);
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
