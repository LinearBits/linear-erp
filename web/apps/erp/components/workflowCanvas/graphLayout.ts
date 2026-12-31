export interface WorkflowLayoutPoint {
  readonly x: number;
  readonly y: number;
}

export interface WorkflowLayoutRect {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

export type WorkflowLayoutDirection = 'LR' | 'TB';

/**
 * Computes layered DAG positions for workflow steps while preserving the
 * selection bounding box's top-left anchor. Dynamically loads `@dagrejs/dagre`.
 */
export async function layoutIdeaGraph(
  items: readonly { id: string; rect: WorkflowLayoutRect }[],
  links: readonly { source: string; target: string }[],
  direction: WorkflowLayoutDirection,
): Promise<Map<string, WorkflowLayoutPoint>> {
  const out = new Map<string, WorkflowLayoutPoint>();
  if (items.length < 2) return out;

  const { default: dagre } = await import('@dagrejs/dagre');
  const graph = new dagre.graphlib.Graph();
  graph.setGraph({ rankdir: direction, nodesep: 36, ranksep: 72, marginx: 0, marginy: 0 });
  graph.setDefaultEdgeLabel(() => ({}));

  const nodeIds = new Set(items.map((item) => item.id));
  for (const item of items) {
    graph.setNode(item.id, { width: item.rect.width, height: item.rect.height });
  }
  for (const link of links) {
    if (nodeIds.has(link.source) && nodeIds.has(link.target)) {
      graph.setEdge(link.source, link.target);
    }
  }
  dagre.layout(graph);

  const anchorX = Math.min(...items.map((item) => item.rect.x));
  const anchorY = Math.min(...items.map((item) => item.rect.y));
  const laidOut = items.map((item) => {
    const pos = graph.node(item.id);
    return {
      id: item.id,
      x: (pos?.x ?? 0) - item.rect.width / 2,
      y: (pos?.y ?? 0) - item.rect.height / 2,
    };
  });
  const minX = Math.min(...laidOut.map((p) => p.x));
  const minY = Math.min(...laidOut.map((p) => p.y));
  for (const pt of laidOut) {
    out.set(pt.id, { x: Math.round(anchorX + pt.x - minX), y: Math.round(anchorY + pt.y - minY) });
  }
  return out;
}
