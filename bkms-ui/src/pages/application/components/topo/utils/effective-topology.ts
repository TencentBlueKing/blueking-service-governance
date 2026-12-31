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

import type { TopologyEdge, TopologyNode } from '~/@types/topology';

export interface EffectiveTopology {
  keptNodeIds: Set<string>;
  nodes: TopologyNode[];
  primaryEdges: EffectiveTopologyEdge[];
}

export interface EffectiveTopologyEdge extends TopologyEdge {
  /** 因中间层被筛选隐藏而跳过的节点列表（按从上到下的父子顺序） */
  hiddenNodes?: HiddenAncestor[];
  /** 是否为筛选隐藏中间层后重挂的虚线桥接边 */
  isFilteredBridge?: boolean;
}

export interface HiddenAncestor {
  id?: string;
  kind?: string;
  name?: string;
}

/**
 * 根据左侧筛选集计算当前生效的（节点 + 单根连通主边）子图。
 * - 未筛选（visibleIds 为 null）：原样返回全量节点与主边。
 * - 启用筛选：保留命中节点与 App 根节点，并将被筛掉中间层的节点重挂到最近可见祖先（或 App 根），
 *   同时标记 `isFilteredBridge` 和 `hiddenNodes`，供前端渲染虚线 `⋯` 提示及 hover 详情。
 */
export function buildEffectiveTopology(
  allNodes: TopologyNode[],
  allEdges: TopologyEdge[],
  visibleIds: null | Set<string>,
): EffectiveTopology {
  const allPrimaryEdges = allEdges.filter(edge => edge.isPrimary);

  if (!visibleIds) {
    return {
      keptNodeIds: new Set(allNodes.map(n => n.id!).filter(Boolean)),
      nodes: allNodes,
      primaryEdges: allPrimaryEdges,
    };
  }

  const rootNode = allNodes.find(n => n.kind === 'App');
  const matchedNodes = allNodes.filter(n => n.id && visibleIds.has(n.id));
  if (matchedNodes.length === 0) {
    return {
      keptNodeIds: new Set<string>(),
      nodes: [],
      primaryEdges: [],
    };
  }

  const keptNodeIds = new Set<string>(matchedNodes.map(n => n.id!));
  if (rootNode?.id) keptNodeIds.add(rootNode.id);

  const nodeById = new Map<string, TopologyNode>();
  for (const node of allNodes) {
    if (node.id) nodeById.set(node.id, node);
  }

  const edgesByTarget = new Map<string, TopologyEdge[]>();
  for (const edge of allPrimaryEdges) {
    if (!edge.sourceID || !edge.targetID) continue;
    const list = edgesByTarget.get(edge.targetID) ?? [];
    list.push(edge);
    edgesByTarget.set(edge.targetID, list);
  }

  const filteredNodes = allNodes.filter(n => n.id && keptNodeIds.has(n.id));
  const filteredEdges: EffectiveTopologyEdge[] = [];
  const seenEdgeIds = new Set<string>();

  const pushUnique = (edge: EffectiveTopologyEdge) => {
    if (!edge.id || seenEdgeIds.has(edge.id)) return;
    seenEdgeIds.add(edge.id);
    filteredEdges.push(edge);
  };

  for (const node of filteredNodes) {
    if (!node.id || node.id === rootNode?.id) continue;

    const incoming = edgesByTarget.get(node.id) ?? [];
    // 多 owner 场景下，先保留全部直连可见父边，避免静默丢弃可见主关系
    const directVisible = incoming.filter(edge => edge.sourceID && keptNodeIds.has(edge.sourceID));
    if (directVisible.length > 0) {
      for (const edge of directVisible) pushUnique(edge);
      continue;
    }

    // 所有直接父节点均被隐藏时，沿第一条主父链向上寻找最近可见祖先
    let ancestor = incoming[0]?.sourceID;
    const visited = new Set<string>([node.id]);
    const skipped: HiddenAncestor[] = [];
    while (ancestor && !keptNodeIds.has(ancestor) && !visited.has(ancestor)) {
      visited.add(ancestor);
      const hiddenNode = nodeById.get(ancestor);
      if (hiddenNode) {
        skipped.push({ id: hiddenNode.id, kind: hiddenNode.kind, name: hiddenNode.name });
      }
      ancestor = edgesByTarget.get(ancestor)?.[0]?.sourceID;
    }

    const sourceID = ancestor && keptNodeIds.has(ancestor) ? ancestor : rootNode?.id;
    if (!sourceID || sourceID === node.id) continue;

    // 孤立节点兜底挂接 App 时 skipped 为空，不标记为虚线桥接边，避免 hover 弹出空白浮窗
    const isBridge = skipped.length > 0;
    pushUnique({
      ...(isBridge ? { hiddenNodes: skipped.reverse(), isFilteredBridge: true } : {}),
      id: `filtered:${sourceID}->${node.id}`,
      isPrimary: true,
      relation: 'MANAGES',
      sourceID,
      targetID: node.id,
    });
  }

  return {
    keptNodeIds,
    nodes: filteredNodes,
    primaryEdges: filteredEdges,
  };
}
