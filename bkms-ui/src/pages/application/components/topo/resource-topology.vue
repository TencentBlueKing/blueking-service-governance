<!--
 - TencentBlueKing is pleased to support the open source community by making
 - 蓝鲸智云 - 服务治理 (BlueKing Service Governance) available.
 - Copyright (C) Tencent. All rights reserved.
 - Licensed under the MIT License (the "License"); you may not use this file except
 - in compliance with the License. You may obtain a copy of the License at
 -
 -  http://opensource.org/licenses/MIT
 -
 - Unless required by applicable law or agreed to in writing, software distributed under
 - the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND,
 - either express or implied. See the License for the specific language governing permissions and
 - limitations under the License.
 -
 - We undertake not to change the open source license (MIT license) applicable
 - to the current version of the project delivered to anyone in the future.
-->

<template>
  <div
    class="relative rounded-bkms-card bkms-bg-page bg-[radial-gradient(circle,color-mix(in_srgb,var(--bkms-neutral-4)_30%,transparent)_1px,transparent_1px)] bg-[length:16px_16px] shadow-[0_2px_4px_0_var(--bkms-shadow-card)]"
    @pointerleave="graphInstance?.emit('auxiliary:pointerleave')"
  >
    <div
      id="topology-graph"
      ref="graphContainerRef"
      class="w-full h-full custom-graph"
    ></div>
    <TopologyToolbar
      class="absolute top-[16px] left-[16px]"
      :graph="graphInstance"
      :minimap-disabled="minimapDisabled"
    />
    <TopologyContextMenu
      :menu-items="contextMenuList"
      :node-id="contextMenu.nodeId"
      :visible="contextMenu.visible"
      :x="contextMenu.x"
      :y="contextMenu.y"
      @close="contextMenu.visible = false"
      @menu-click="handleContextMenuClick"
    />
    <!-- 辅助边 tooltip -->
    <EdgeTooltip
      :hidden-nodes="edgeTooltip.hiddenNodes"
      :reason="edgeTooltip.reason"
      :relation="edgeTooltip.relation"
      :visible="edgeTooltip.visible"
      :x="edgeTooltip.x"
      :y="edgeTooltip.y"
      @pointerenter="graphInstance?.emit('edge-tooltip:pointerenter')"
      @pointerleave="graphInstance?.emit('edge-tooltip:pointerleave')"
    />
  </div>
</template>

<script lang="ts" setup>
  import { computed, h, nextTick, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from 'vue';

  import { DisplayObject, Group, Rect } from '@antv/g';
  import { ExtensionCategory, Graph, register } from '@antv/g6';
  import { VueNode } from 'g6-extension-vue';
  import { useI18n } from 'vue-i18n';
  import { diffArrayFast } from '~/common/util';

  import {
    BRIDGE_EXTRA_LENGTH,
    CUSTOM_NODE_TYPE,
    DAGRE_LAYOUT_OPTIONS,
    EDGE_LENGTH,
    LOG_ALLOWED_STATUSES,
    MINIMAP_NODE_LIMIT,
    MINIMAP_NODE_MAX,
    NODE_HEIGHT,
    NODE_WIDTH,
    normalizeStatus,
  } from './constants';
  import { registerCustomExtensions } from './custom-edge';
  import EdgeTooltip from './edge-tooltip.vue';
  import { getTopoViz } from './topo-theme';
  import TopologyContextMenu from './topology-context-menu.vue';
  import TopoNodeComponent from './topology-node.vue';
  import TopologyToolbar from './topology-toolbar.vue';
  import { buildEffectiveTopology } from './utils/effective-topology';

  import type { TopoNodeData } from './types';
  import type { EffectiveTopology, EffectiveTopologyEdge, HiddenAncestor } from './utils/effective-topology';
  import type { EdgeData, IElementEvent, State } from '@antv/g6';
  import type { EdgeReason, TopologyEdge, TopologyNode } from '~/@types/topology';

  const props = withDefaults(
    defineProps<{
      edges?: TopologyEdge[];
      /** 环境默认命名空间（用于标识跨命名空间节点） */
      envNamespace?: string;
      focusedNodeId?: string;
      /** 递增的聚焦序号，允许重复点击定位同一节点时再次居中 */
      focusSeq?: number;
      nodes?: TopologyNode[];
      rootId?: string;
      selectedNodeIds?: string | string[];
      showOnlyNodeIds?: string[];
    }>(),
    {
      nodes: () => [],
      edges: () => [],
      envNamespace: '',
      rootId: '',
      focusedNodeId: '',
      focusSeq: 0,
      // 只展示指定节点
      showOnlyNodeIds: () => [],
      selectedNodeIds: () => [],
    },
  );

  const emit = defineEmits<{
    'clear-focus': [];
    'menu-click': [action: string, nodeData: TopoNodeData];
    'node-click': [nodeData: TopoNodeData];
  }>();

  const { t } = useI18n();

  const graphContainerRef = ref<HTMLDivElement>();
  const graphInstance = shallowRef<Graph | null>(null);
  // 记录已折叠的节点 ID 集合（避免 computed 重置 collapsed 状态）
  const collapsedNodeIds = ref(new Set<string>());

  const contextMenu = reactive({
    visible: false,
    x: 0,
    y: 0,
    nodeId: '',
    nodeData: null as null | TopoNodeData,
  });

  /** 根据当前右键节点的 kind 动态计算菜单项（非 Pod 不显示日志） */
  const contextMenuList = computed(() => {
    const isPod = contextMenu.nodeData?.kind === 'Pod';
    const items = [
      { id: 'overview', label: t('概览') },
      { id: 'events', label: t('事件') },
      ...(isPod
        ? [
            {
              id: 'log',
              label: t('日志'),
              disabled: !LOG_ALLOWED_STATUSES.some(k => k === contextMenu.nodeData?.status?.toLowerCase()),
              tip: t('实例尚未创建成功或宿主机异常，暂无法获取日志'),
            },
          ]
        : []),
      { id: 'YAML', label: 'YAML' },
    ];
    return items;
  });

  // 辅助边 / 桥接边 tooltip 状态
  const edgeTooltip = reactive({
    visible: false,
    x: 0,
    y: 0,
    relation: '',
    reason: undefined as EdgeReason | undefined,
    hiddenNodes: undefined as HiddenAncestor[] | undefined,
  });

  function handleEdgeHover(event: IElementEvent | null) {
    if (!event || !graphContainerRef.value) {
      edgeTooltip.visible = false;
      return;
    }

    // 只在切换边时定位，浮窗不跟随鼠标移动，方便移入查看。
    const rect = graphContainerRef.value.getBoundingClientRect();
    const data = graphInstance.value?.getEdgeData(event.target.id).data as EffectiveTopologyEdge | undefined;
    edgeTooltip.x = event.client.x - rect.left;
    edgeTooltip.y = event.client.y - rect.top;
    if (data?.isFilteredBridge) {
      edgeTooltip.hiddenNodes = data.hiddenNodes;
      edgeTooltip.relation = '';
      edgeTooltip.reason = undefined;
    } else {
      edgeTooltip.hiddenNodes = undefined;
      edgeTooltip.relation = data?.relation ?? '';
      edgeTooltip.reason = data?.reason;
    }
    edgeTooltip.visible = true;
  }

  let extensionsRegistered = false;
  let topoViz = getTopoViz();
  // 节点数量超过 MINIMAP_NODE_MAX 时，禁用 minimap（性能考虑）
  const minimapDisabled = computed(() => props.nodes.length > MINIMAP_NODE_MAX);

  // 合并高亮/聚焦状态，统一为 {highlighted: [], focused: []} 格式
  const nodeStates = computed(() => {
    const highlighted = typeof props.selectedNodeIds === 'string' ? [props.selectedNodeIds] : props.selectedNodeIds;
    return {
      highlighted,
      focused: props.focusedNodeId ? [props.focusedNodeId] : [],
    };
  });
  // 去重后的可见节点 ID 集合
  const visibleNodeIds = computed(() => {
    const ids = props.showOnlyNodeIds;
    return ids.length > 0 ? new Set(ids) : null;
  });

  /** 当前生效的（节点 + 单根连通主边）子图 */
  const effectiveTopology = computed<EffectiveTopology>(() =>
    buildEffectiveTopology(props.nodes, props.edges, visibleNodeIds.value),
  );

  // 构建图主边数据（与当前有效子图同步，包含筛选产生的虚线桥接边）
  function buildGraphEdgeData(primaryEdges?: EffectiveTopologyEdge[]) {
    const list = primaryEdges ?? effectiveTopology.value.primaryEdges;
    return list.map(edge => ({
      id: edge.id!,
      source: edge.sourceID!,
      target: edge.targetID!,
      data: { ...edge },
    }));
  }

  // 构建图节点数据（与当前有效子图同步）
  function buildGraphNodeData(effective?: EffectiveTopology) {
    const { nodes: targetNodes, primaryEdges } = effective ?? effectiveTopology.value;
    const childrenMap = new Map<string, string[]>();
    for (const edge of primaryEdges) {
      if (!edge.sourceID || !edge.targetID) continue;
      const list = childrenMap.get(edge.sourceID);
      if (list) list.push(edge.targetID);
      else childrenMap.set(edge.sourceID, [edge.targetID]);
    }
    const collapsedIds = collapsedNodeIds.value;
    return targetNodes.map(node => {
      const children = childrenMap.get(node.id!) ?? [];
      // G6 按 style 决定是否绘制子树，节点卡片按 data 显示折叠按钮。
      const collapsed = collapsedIds.has(node.id!);
      return {
        id: node.id!,
        style: { collapsed },
        data: {
          ...node,
          nodeStatus: normalizeStatus(node.status ?? 'Unknown'),
          collapsed,
          hasChildren: children.length > 0,
        },
        children,
      };
    });
  }

  // 辅助边数据：仅保留两端都在当前有效子图内的辅助边，避免筛选后 hover 尝试添加断头边抛错
  const auxiliaryEdges = computed(() => {
    const kept = effectiveTopology.value.keptNodeIds;
    return props.edges
      .filter(
        edge => !edge.isPrimary && edge.sourceID && edge.targetID && kept.has(edge.sourceID) && kept.has(edge.targetID),
      )
      .map(edge => ({
        id: edge.id!,
        source: edge.sourceID!,
        target: edge.targetID!,
        data: { ...edge },
      }));
  });

  // 初始渲染用（initGraph 中使用），后续更新走 watcher 直接监听 props
  const graphData = computed(() => {
    const effective = effectiveTopology.value;
    return {
      nodes: buildGraphNodeData(effective),
      edges: buildGraphEdgeData(effective.primaryEdges),
    };
  });

  function extractNodeData(nodeId: string): null | TopoNodeData {
    const data = graphInstance.value?.getNodeData(nodeId);
    return (data?.data as unknown as TopoNodeData) ?? null;
  }

  function handleContextMenuClick(action: string, nodeId: string) {
    const nodeData = extractNodeData(nodeId);
    if (nodeData) {
      emit('menu-click', action, nodeData);
    }
  }

  // 初始化图表
  async function initGraph() {
    if (!graphContainerRef.value) return;

    registerExtensions();
    topoViz = getTopoViz();

    const graph = new Graph({
      container: graphContainerRef.value,
      autoFit: 'center',
      padding: [60, 40, 40, 40],
      data: graphData.value,
      // 限制缩放范围
      zoomRange: [0.25, 1.5],
      node: {
        type: CUSTOM_NODE_TYPE,
        style: {
          component: (data: Record<string, unknown>) =>
            h(TopoNodeComponent, {
              data: Object.assign({}, data) as InstanceType<typeof TopoNodeComponent>['$props']['data'],
              envNamespace: props.envNamespace,
              nodeCount: props.nodes.length,
              onToggleCollapse: togglePrimaryCollapse,
            }),
          size: [NODE_WIDTH, NODE_HEIGHT],
          ports: [
            { key: 'left', placement: [0, 0.5] },
            { key: 'right', placement: [1, 0.5] },
            { key: 'top', placement: [0.5, 0] },
            { key: 'bottom', placement: [0.5, 1] },
          ],
        },
      },
      edge: {
        type: (data: EdgeData) => (data.data?.isPrimary ? 'primary-edge' : 'auxiliary-edge'),
        style: {
          stroke: topoViz.edgeStroke,
          router: {
            type: 'orth',
          },
        },
      },
      layout: DAGRE_LAYOUT_OPTIONS,
      behaviors: [
        {
          type: 'drag-canvas',
          key: 'drag-canvas',
          enable: true,
        },
        'zoom-canvas',
        'deduplicate-primary-edges',
        // 点击选中节点
        {
          type: 'click-select',
          key: 'click-select',
          state: 'selected',
        },
        {
          type: 'show-auxiliary-edges',
          key: 'show-auxiliary-edges',
          auxiliaryEdges: auxiliaryEdges.value,
          onEdgeHover: handleEdgeHover,
        },
      ],
      plugins: [
        // 节点数量超过 MINIMAP_NODE_MAX 时，禁用 minimap（性能考虑）
        ...(minimapDisabled.value
          ? []
          : [
              {
                key: 'minimap',
                type: 'minimap',
                size: [300, 180],
                // 缩略图挂载到toolbar中的custom-minimap上
                container: document.querySelector('.custom-minimap'),
                containerStyle: {
                  background: topoViz.minimapBackground,
                },
                maskStyle: {
                  background: 'transparent',
                  // G6 配置项里的色值统一用实色，避免 var() 被误用到 canvas 渲染路径
                  boxShadow: `0 0 10000px 10000px ${topoViz.minimapMask}`,
                },
                filter: (id: string, elementType: string) => {
                  if (elementType !== 'node') return true;
                  return effectiveTopology.value.keptNodeIds.has(id);
                },
                shape: (id: string, elementType: string, element: DisplayObject) => {
                  if (elementType === 'node') {
                    const nodeData = graphInstance.value?.getNodeData(id);
                    const status = (nodeData?.data as unknown as TopoNodeData)?.nodeStatus ?? 'unknown';
                    const fill = topoViz.statusColors[status] ?? topoViz.statusColors.unknown;

                    const group = new Group();

                    // 白色圆角底板
                    group.appendChild(
                      new Rect({
                        style: {
                          x: 0,
                          y: 0,
                          width: NODE_WIDTH,
                          height: NODE_HEIGHT,
                          fill: topoViz.nodePlate,
                          radius: 10,
                        },
                      }),
                    );

                    // 节点数量大于 MINIMAP_NODE_LIMIT 时，不绘制内嵌左侧状态色块（minimap 性能优化）
                    if (props.nodes.length <= MINIMAP_NODE_LIMIT) {
                      const padding = 6;
                      const iconSize = NODE_HEIGHT - padding * 2;

                      // 内嵌左侧状态色块
                      group.appendChild(
                        new Rect({
                          style: {
                            x: padding,
                            y: padding,
                            width: iconSize,
                            height: iconSize,
                            fill,
                            radius: 6,
                          },
                        }),
                      );
                    }

                    return group;
                  }
                  if (elementType === 'edge') {
                    const group = new Group();
                    for (const child of element.children) group.appendChild(child.cloneNode(true));
                    return group;
                  }
                  return element;
                },
              },
            ]),
      ],
      // 禁用动画
      animation: false,
    });

    graph.on('canvas:click', () => {
      emit('clear-focus');
    });

    graph.on('node:click', (event: IElementEvent) => {
      const nodeData = extractNodeData(event.target.id);
      emit('clear-focus');
      if (nodeData && !isRootNode(nodeData)) emit('node-click', nodeData);
    });

    graph.on('node:contextmenu', (event: IElementEvent) => {
      event.preventDefault?.();
      const nodeId = event.target.id;
      const nodeData = extractNodeData(nodeId);
      if (!nodeData || isRootNode(nodeData)) return;

      contextMenu.visible = true;
      contextMenu.x = event.client.x;
      contextMenu.y = event.client.y;
      contextMenu.nodeId = nodeId;
      contextMenu.nodeData = nodeData;
    });

    graphInstance.value = graph;
    // 记录首次渲染的数据指纹：后续轮询若内容一致则跳过增量更新（见 updateGraph）
    lastFingerprint = JSON.stringify([buildGraphNodeData(), buildGraphEdgeData()]);
    await graph.render();
    if (graphInstance.value !== graph) return;
    await applyBridgeOffsets(graph);

    // 首次渲染完成后补应用当前高亮/聚焦状态（防止切回拓扑或初始带选中时丢失）
    if (nodeStates.value.focused.length > 0 || nodeStates.value.highlighted.length > 0) {
      await applyNodeStatesAndFocus(nodeStates.value.focused.length > 0);
    }

    // 修复：鼠标拖拽画布移出区域后，drag-canvas 拖拽状态无法正常终止
    // 仅开关 drag-canvas 的 enable，不整包 setBehaviors，避免重建 show-auxiliary-edges 丢失最新边集
    graphContainerRef.value!.addEventListener('pointerleave', () => {
      graph.updateBehavior({ key: 'drag-canvas', enable: false });
    });
    graphContainerRef.value!.addEventListener('pointerenter', () => {
      graph.updateBehavior({ key: 'drag-canvas', enable: true });
    });
  }

  /** 根节点（App）没有详情接口，不展示右键菜单和双击详情 */
  function isRootNode(nodeData: TopoNodeData): boolean {
    return nodeData.kind === 'App';
  }

  // 注册自定义节点，自定义边，自定义行为
  function registerExtensions() {
    if (extensionsRegistered) return;
    register(ExtensionCategory.NODE, CUSTOM_NODE_TYPE, VueNode);
    registerCustomExtensions();
    extensionsRegistered = true;
  }

  // 切换主边折叠状态
  async function togglePrimaryCollapse(nodeId: string) {
    const graph = graphInstance.value;
    if (!graph) return;
    const nodeData = graph.getNodeData(nodeId);
    if (!nodeData?.data) return;
    const collapsed = !nodeData.data.collapsed;
    // 更新折叠状态集合
    if (collapsed) {
      collapsedNodeIds.value.add(nodeId);
      await graph.collapseElement(nodeId);
    } else {
      collapsedNodeIds.value.delete(nodeId);
      await graph.expandElement(nodeId);
    }
    graph.updateNodeData([{ id: nodeId, data: { collapsed } }]);
    // 更新节点数据后，需要重新绘制
    await graph.draw();
  }

  // 监听图表容器大小变化
  let resizeObserver: null | ResizeObserver = null;
  function initResizeObserver() {
    if (!graphContainerRef.value) return;
    resizeObserver = new ResizeObserver(() => {
      if (!graphInstance.value || !graphContainerRef.value) return;
      const { clientWidth, clientHeight } = graphContainerRef.value;
      if (clientWidth > 0 && clientHeight > 0) {
        graphInstance.value.resize(clientWidth, clientHeight);
      }
    });
    resizeObserver.observe(graphContainerRef.value);
  }

  // 增量更新序号：快速连续切换环境时，过期的更新任务不得在 await 之后继续提交绘制/布局
  let updateSeq = 0;
  // 上一次成功更新的数据指纹：内容未变化时（30s 轮询返回同内容的新对象）跳过绘制
  let lastFingerprint = '';

  /** 应用当前的高亮与聚焦节点状态；仅在显式触发聚焦时移动视口，避免轮询同步高亮把用户画布拉回 */
  /** 布局后按主边拓扑顺序为虚线桥接节点及其子树留出额外水平长度（幂等） */
  async function applyBridgeOffsets(graph: Graph) {
    const primaryEdges = graph.getEdgeData().filter(e => (e.data as EffectiveTopologyEdge | undefined)?.isPrimary);
    if (!primaryEdges.some(e => (e.data as EffectiveTopologyEdge | undefined)?.isFilteredBridge)) return;

    const nodesById = new Map<string, ReturnType<Graph['getNodeData']>[number]>();
    const posX = new Map<string, number>();
    for (const node of graph.getNodeData()) {
      if (!node.id || typeof node.style?.x !== 'number') continue;
      nodesById.set(node.id, node);
      posX.set(node.id, node.style.x);
    }
    if (posX.size === 0) return;

    const children = new Map<string, Array<{ id: string; isBridge: boolean }>>();
    const hasParent = new Set<string>();
    for (const edge of primaryEdges) {
      const source = edge.source as string;
      const target = edge.target as string;
      if (!posX.has(source) || !posX.has(target)) continue;
      const list = children.get(source) ?? [];
      list.push({
        id: target,
        isBridge: Boolean((edge.data as EffectiveTopologyEdge | undefined)?.isFilteredBridge),
      });
      children.set(source, list);
      hasParent.add(target);
    }

    const updates: Array<{ id: string; style: Record<string, unknown> }> = [];
    const queue = [...posX.keys()].filter(id => !hasParent.has(id));
    while (queue.length > 0) {
      const parentId = queue.shift()!;
      const parentX = posX.get(parentId) ?? 0;
      for (const child of children.get(parentId) ?? []) {
        const minX = parentX + NODE_WIDTH + EDGE_LENGTH + (child.isBridge ? BRIDGE_EXTRA_LENGTH : 0);
        const currentX = posX.get(child.id) ?? minX;
        if (currentX < minX - 0.5) {
          posX.set(child.id, minX);
          updates.push({ id: child.id, style: { ...nodesById.get(child.id)?.style, x: minX } });
        }
        queue.push(child.id);
      }
    }

    if (updates.length > 0) {
      graph.updateNodeData(updates);
      await graph.draw();
    }
  }

  async function applyNodeStatesAndFocus(shouldFocus: boolean) {
    const graph = graphInstance.value;
    if (!graph) return;

    const { focused, highlighted } = nodeStates.value;
    const { nodes } = graph.getData();
    const stateMap: Record<string, State[]> = {};

    for (const n of nodes) {
      stateMap[n.id] = graph.getElementState(n.id).filter(s => s !== 'focused' && s !== 'highlighted');
    }

    const states: Record<string, string[]> = { highlighted, focused };
    for (const [state, ids] of Object.entries(states)) {
      for (const id of ids) {
        stateMap[id]?.push(state as State);
      }
    }

    await graph.setElementState(stateMap, false);

    if (shouldFocus && focused.length > 0 && stateMap[focused[0]]) {
      const targetId = focused[0];
      // 已折叠分支的后代节点无渲染元素，跳过 focusElement 避免 G6 getRenderBounds 报错
      if (graph.getElementVisibility(targetId) !== 'hidden') {
        try {
          await graph.focusElement(targetId, { duration: 300 });
        } catch {
          // 忽略刚折叠/卸载瞬间的视口聚焦异常
        }
      }
    }
  }

  /**
   * 统一的增量更新：节点/边同批 diff → 一次 draw → 必要时一次 layout。
   *
   * 顺序是修复的关键（--story=138007525）：G6 的 removeNodeData 会**级联删除关联边**，
   * 若节点增删后立刻提交绘制/布局，图会停在「有节点、无新边」的中间态；而布局是
   * indented（缩进树），完全依赖边建立父子层次 → 所有节点被当成 N 个独立的根 →
   * 全部堆到同一列/原点，表现为切换环境后拓扑图崩坏。因此必须等边补齐后再提交。
   */
  async function updateGraph(fitAfterLayout = false) {
    const graph = graphInstance.value;
    if (!graph) return;

    // 折叠时 G6 只销毁了后代的图形。筛选前移除这些旧数据，让 diff 重新创建仍命中的后代。
    const resetCollapsed = fitAfterLayout && collapsedNodeIds.value.size > 0;
    if (resetCollapsed) {
      const hiddenIds = new Set([...collapsedNodeIds.value].flatMap(id => graph.getDescendantsData(id).map(n => n.id)));
      graph.removeNodeData([...hiddenIds]);
      collapsedNodeIds.value.clear();
    }

    const effective = effectiveTopology.value;
    const nextNodes = buildGraphNodeData(effective);
    const nextEdges = buildGraphEdgeData(effective.primaryEdges);

    // 只 diff 主边：hover 动态添加的辅助边不在 graphEdges 里，否则会误判为 removed 并删掉
    const currentNodes = graph.getNodeData();
    const currentEdges = graph.getEdgeData().filter(e => (e.data as TopologyEdge | undefined)?.isPrimary);
    const nodeDiff = diffArrayFast(currentNodes, nextNodes, 'id');
    const edgeDiff = diffArrayFast(currentEdges, nextEdges, 'id');

    const structChanged =
      resetCollapsed ||
      nodeDiff.added.length + nodeDiff.removed.length + edgeDiff.added.length + edgeDiff.removed.length > 0;
    const fingerprint = JSON.stringify([nextNodes, nextEdges]);
    // 结构未变且内容一致 → 无需任何绘制（注意在短路之后才递增 updateSeq，避免打断进行中的重排）
    if (!structChanged && fingerprint === lastFingerprint) return;
    lastFingerprint = fingerprint;
    const seq = ++updateSeq;

    // 1) 结构变化前先清理残留动态辅助边与旧浮窗（避免辅助边参与树布局或已移除边残留浮窗）
    if (structChanged) {
      edgeTooltip.visible = false;
      const auxIds = graph
        .getEdgeData()
        .filter(e => !(e.data as TopologyEdge | undefined)?.isPrimary && e.id)
        .map(e => e.id!);
      if (auxIds.length > 0) {
        graph.removeEdgeData(auxIds);
      }

      // 轮询只移除已消失节点的折叠记录。
      for (const id of collapsedNodeIds.value) {
        if (!effective.keptNodeIds.has(id)) collapsedNodeIds.value.delete(id);
      }
    }

    // 2) 先删除废弃主边，再删除节点（G6 removeNodeData 会级联删边，若后删 edgeDiff.removed 会对已删边抛 TypeError）
    if (edgeDiff.removed.length > 0) {
      graph.removeEdgeData(edgeDiff.removed.map(edge => edge.id!) as string[]);
    }
    if (nodeDiff.removed.length > 0) {
      graph.removeNodeData(nodeDiff.removed.map(node => node.id!));
    }

    // 3) 添加/更新节点，再添加/更新新主边，保证提交绘制前节点与边同时完备
    if (nodeDiff.added.length > 0) {
      graph.addNodeData(nodeDiff.added);
    }
    if (nodeDiff.common.length > 0) {
      graph.updateNodeData(nodeDiff.common);
    }
    if (edgeDiff.added.length > 0) {
      graph.addEdgeData(edgeDiff.added);
    }
    if (edgeDiff.common.length > 0) {
      graph.updateEdgeData(edgeDiff.common);
    }

    // 4) 一次绘制
    await graph.draw();
    if (seq !== updateSeq) return;

    // 5) 仅在结构变化且图非空时重新布局（空图布局无意义，且可能污染图状态）
    if (structChanged && graph.getNodeData().length > 0) {
      await graph.layout();
      if (seq !== updateSeq) return;
      await applyBridgeOffsets(graph);
      if (fitAfterLayout && seq === updateSeq && typeof graph.fitCenter === 'function') {
        await graph.fitCenter({ duration: 200 });
      }
    }
  }

  // 路径 1: 外部拓扑数据变化 → 节点/边同批 diff + 一次 draw + 必要时一次 layout
  watch(
    () => [props.nodes, props.edges],
    () => updateGraph(),
    { deep: true },
  );
  watch(
    auxiliaryEdges,
    () => {
      if (!graphInstance.value) return;
      graphInstance.value.updateBehavior({
        key: 'show-auxiliary-edges',
        auxiliaryEdges: auxiliaryEdges.value,
      });
    },
    // 等筛选和数据更新先移除旧边，行为才能识别失效的悬停或选中状态并关闭浮窗。
    { deep: true, flush: 'post' },
  );

  // 筛选条件变化时自动收紧重排并居中，用虚线桥接边提示被隐藏的中间层
  watch(visibleNodeIds, () => {
    updateGraph(true);
  });

  // 监听搜索/异常定位命中节点变化：仅在 focused 或 focusSeq 变化时移动视口，轮询同步 highlighted 不拉动画布
  watch(
    () => [nodeStates.value, props.focusSeq] as const,
    ([nextStates, nextSeq], prev) => {
      const prevFocused = prev?.[0]?.focused[0] ?? '';
      const nextFocused = nextStates.focused[0] ?? '';
      const prevSeq = prev?.[1];
      const shouldFocus = Boolean(nextFocused && (nextFocused !== prevFocused || nextSeq !== prevSeq));
      applyNodeStatesAndFocus(shouldFocus);
    },
  );

  onMounted(() => {
    initResizeObserver();
    nextTick(() => initGraph());
  });

  onBeforeUnmount(() => {
    resizeObserver?.disconnect();
    resizeObserver = null;
    graphInstance.value?.destroy();
    graphInstance.value = null;
  });
</script>

<style scoped>
  :deep(.custom-graph) {
    canvas {
      image-rendering: -webkit-optimize-contrast;
      image-rendering: crisp-edges;
    }
  }
</style>
