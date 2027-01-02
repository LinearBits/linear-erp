import { layoutIdeaGraph } from '@erp/components/workflowCanvas/graphLayout';
import type { DecisionGraph, GraphNode } from './graph';
import { stepsInOrder } from './graphEdit';

const CARD_WIDTH = 272;

/** Estimates card height so dagre separates tall switches from neighboring steps. */
export function estimateStepHeight(node: GraphNode): number {
  if (node.kind === 'switch') return 112 + Math.max(node.branches.length, 1) * 30;
  if (node.kind === 'table') return 128;
  return 104;
}

/**
 * True when any two step cards overlap or any edge runs backwards/vertically
 * (Left/Right handles look tangled unless arranged left-to-right).
 */
export function needsAutoLayout(graph: DecisionGraph): boolean {
  if (graph.nodes.length < 2) return false;
  for (let i = 0; i < graph.nodes.length; i += 1) {
    const a = graph.nodes[i]!;
    for (let j = i + 1; j < graph.nodes.length; j += 1) {
      const b = graph.nodes[j]!;
      if (
        Math.abs(a.position.x - b.position.x) < 120 &&
        Math.abs(a.position.y - b.position.y) < 72
      ) {
        return true;
      }
    }
  }
  const byId = new Map(graph.nodes.map((n) => [n.id, n]));
  return graph.edges.some((edge) => {
    const source = byId.get(edge.source);
    const target = byId.get(edge.target);
    return (
      source !== undefined && target !== undefined && target.position.x <= source.position.x + 120
    );
  });
}

/**
 * Computes a clean left-to-right layered DAG layout for any `DecisionGraph`
 * using the shared dagre wrapper (`layoutIdeaGraph`), anchored at a comfortable
 * origin margin.
 */
export async function layoutDecisionGraph(graph: DecisionGraph): Promise<DecisionGraph> {
  if (graph.nodes.length < 2) return graph;
  const items = graph.nodes.map((node) => ({
    id: node.id,
    rect: {
      x: node.position.x,
      y: node.position.y,
      width: CARD_WIDTH,
      height: estimateStepHeight(node),
    },
  }));
  const links = graph.edges.map((edge) => ({ source: edge.source, target: edge.target }));
  const placed = await layoutIdeaGraph(items, links, 'LR');
  if (placed.size === 0) return graph;
  const minX = Math.min(...[...placed.values()].map((p) => p.x));
  const minY = Math.min(...[...placed.values()].map((p) => p.y));
  const offsetX = 40 - minX;
  const offsetY = 48 - minY;
  return {
    ...graph,
    nodes: graph.nodes.map((node) => {
      const pos = placed.get(node.id);
      if (!pos) return node;
      return {
        ...node,
        position: { x: Math.round(pos.x + offsetX), y: Math.round(pos.y + offsetY) },
      };
    }),
  };
}

/**
 * Fast synchronous layered left-to-right layout used immediately on open so
 * overlapping graphs never pile onto a single column before the user clicks
 * Auto-layout.
 */
export function quickFlowPositions(graph: DecisionGraph): DecisionGraph {
  const ordered = stepsInOrder(graph);
  const depthById = new Map<string, number>();
  for (const node of ordered) {
    if (node.kind === 'request') {
      depthById.set(node.id, 0);
      continue;
    }
    const parents = graph.edges
      .filter((edge) => edge.target === node.id)
      .map((edge) => depthById.get(edge.source) ?? 0);
    depthById.set(node.id, parents.length > 0 ? Math.max(...parents) + 1 : 0);
  }
  const byDepth = new Map<number, GraphNode[]>();
  for (const node of ordered) {
    const depth = depthById.get(node.id) ?? 0;
    const lane = byDepth.get(depth);
    if (lane) lane.push(node);
    else byDepth.set(depth, [node]);
  }
  const posById = new Map<string, { x: number; y: number }>();
  for (const [depth, lane] of byDepth.entries()) {
    let y = 48;
    for (const node of lane) {
      posById.set(node.id, { x: 40 + depth * 320, y });
      y += estimateStepHeight(node) + 40;
    }
  }
  return {
    ...graph,
    nodes: graph.nodes.map((node) => ({
      ...node,
      position: posById.get(node.id) ?? node.position,
    })),
  };
}
