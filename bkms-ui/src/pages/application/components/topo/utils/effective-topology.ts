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

  const parentMap = new Map<string, string>();
  const edgeByTarget = new Map<string, TopologyEdge>();
  for (const edge of allPrimaryEdges) {
    if (edge.sourceID && edge.targetID) {
      parentMap.set(edge.targetID, edge.sourceID);
      edgeByTarget.set(edge.targetID, edge);
    }
  }

  const filteredNodes = allNodes.filter(n => n.id && keptNodeIds.has(n.id));
  const filteredEdges: EffectiveTopologyEdge[] = [];
  const seenEdgeIds = new Set<string>();

  for (const node of filteredNodes) {
    if (!node.id || node.id === rootNode?.id) continue;

    let ancestor = parentMap.get(node.id);
    const visited = new Set<string>([node.id]);
    const skipped: HiddenAncestor[] = [];
    while (ancestor && !keptNodeIds.has(ancestor) && !visited.has(ancestor)) {
      visited.add(ancestor);
      const hiddenNode = nodeById.get(ancestor);
      if (hiddenNode) {
        skipped.push({ id: hiddenNode.id, kind: hiddenNode.kind, name: hiddenNode.name });
      }
      ancestor = parentMap.get(ancestor);
    }

    const sourceID = ancestor && keptNodeIds.has(ancestor) ? ancestor : rootNode?.id;
    if (!sourceID || sourceID === node.id) continue;

    const directEdge = edgeByTarget.get(node.id);
    if (directEdge?.sourceID === sourceID && directEdge.id) {
      if (!seenEdgeIds.has(directEdge.id)) {
        seenEdgeIds.add(directEdge.id);
        filteredEdges.push(directEdge);
      }
    } else {
      const syntheticId = `filtered:${sourceID}->${node.id}`;
      if (!seenEdgeIds.has(syntheticId)) {
        seenEdgeIds.add(syntheticId);
        // 反转顺序，hover 展示时从最接近父端到最接近子端，符合阅读习惯
        filteredEdges.push({
          hiddenNodes: skipped.reverse(),
          id: syntheticId,
          isFilteredBridge: true,
          isPrimary: true,
          relation: 'MANAGES',
          sourceID,
          targetID: node.id,
        });
      }
    }
  }

  return {
    keptNodeIds,
    nodes: filteredNodes,
    primaryEdges: filteredEdges,
  };
}
