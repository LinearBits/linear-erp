import { describe, expect, it } from 'vitest';
import { starterGraph } from './graphEdit';
import {
  estimateStepHeight,
  layoutDecisionGraph,
  needsAutoLayout,
  quickFlowPositions,
} from './flowLayout';

describe('flowLayout', () => {
  it('detects overlapping node coordinates', () => {
    const graph = starterGraph();
    expect(needsAutoLayout(graph)).toBe(false);

    const collapsed = {
      ...graph,
      nodes: graph.nodes.map((node) => ({ ...node, position: { x: 100, y: 100 } })),
    };
    expect(needsAutoLayout(collapsed)).toBe(true);

    const vertical = {
      ...graph,
      nodes: graph.nodes.map((node, index) => ({ ...node, position: { x: 200, y: index * 200 } })),
    };
    expect(needsAutoLayout(vertical)).toBe(true);
    expect(needsAutoLayout(quickFlowPositions(vertical))).toBe(false);
  });

  it('estimates taller heights for switches with multiple branches', () => {
    const graph = starterGraph();
    const sw = graph.nodes.find((n) => n.kind === 'switch')!;
    const req = graph.nodes.find((n) => n.kind === 'request')!;
    expect(estimateStepHeight(sw)).toBeGreaterThan(estimateStepHeight(req));
  });

  it('computes non-overlapping layered positions synchronously with quickFlowPositions', () => {
    const graph = starterGraph();
    const collapsed = {
      ...graph,
      nodes: graph.nodes.map((node) => ({ ...node, position: { x: 0, y: 0 } })),
    };
    const laidOut = quickFlowPositions(collapsed);
    expect(needsAutoLayout(laidOut)).toBe(false);

    const byName = new Map(laidOut.nodes.map((n) => [n.name, n.position]));
    expect(byName.get('Start')!.x).toBeLessThan(byName.get('Order size')!.x);
    expect(byName.get('Order size')!.x).toBeLessThan(byName.get('Large order discount')!.x);
    expect(byName.get('Large order discount')!.x).toBeLessThan(byName.get('Answer')!.x);
  });

  it('lays out a decision tree cleanly with dagre', async () => {
    const graph = starterGraph();
    const collapsed = {
      ...graph,
      nodes: graph.nodes.map((node) => ({ ...node, position: { x: 0, y: 0 } })),
    };
    const laidOut = await layoutDecisionGraph(collapsed);
    expect(needsAutoLayout(laidOut)).toBe(false);
    const req = laidOut.nodes.find((n) => n.kind === 'request')!;
    const res = laidOut.nodes.find((n) => n.kind === 'response')!;
    expect(req.position.x).toBeLessThan(res.position.x);
  });
});
