import { describe, expect, it } from 'vitest';
import { defineBoard, type BoardNode } from './board';
import {
  assembledLayout,
  cardViewport,
  compactStripHeight,
  dockedJoints,
  nearestJoint,
  reseatDocked,
  topAnchoredViewport,
} from './board-geometry';
import { BLEED } from './puzzle';

const board = defineBoard({
  order: ['a', 'b', 'c', 'd', 'e'],
  labels: {},
  accents: {},
  heights: { a: 300, b: 200, c: 200, d: 200, e: 200 },
});
const desktop = board.connections(false);

function node(id: string, x: number, y: number, height?: number): BoardNode {
  return {
    id,
    type: 'panel',
    position: { x, y },
    data: { label: id, accent: '#000' },
    ...(height === undefined ? {} : { measured: { width: 400, height } }),
  };
}

function byId(nodes: readonly BoardNode[]): Map<string, BoardNode> {
  return new Map(nodes.map((entry) => [entry.id, entry]));
}

describe('board geometry', () => {
  it('assembles every piece from the anchor and reads the result as fully docked', () => {
    const layout = assembledLayout(board, desktop, new Map(), false);
    expect(layout).toEqual({
      a: { x: 20, y: 20 },
      b: { x: 840, y: 20 },
      c: { x: 20, y: 320 },
      d: { x: 430, y: 320 },
      e: { x: 840, y: 320 },
    });
    const nodes = Object.entries(layout).map(([id, point]) => node(id, point.x, point.y));
    expect(Object.values(dockedJoints(board, desktop, byId(nodes), false))).toEqual([
      true,
      true,
      true,
      true,
    ]);
  });

  it('marks a joint open once its child drifts or goes missing', () => {
    const nodes = [node('a', 20, 20), node('b', 845, 20)];
    expect(dockedJoints(board, desktop, byId(nodes), false)).toMatchObject({ b: false, c: false });
  });

  it('finds the nearest joint a dragged piece can complete', () => {
    const anchor = node('a', 20, 20);
    const dragged = node('b', 860, 50);
    const best = nearestJoint(board, desktop, byId([anchor, dragged]), false, dragged);
    expect(best?.connection.id).toBe('b');
    expect(best?.target).toEqual({ x: 840, y: 20 });
    expect(best?.dist).toBeCloseTo(Math.hypot(20, 30));
    expect(nearestJoint(board, desktop, new Map(), false, dragged)).toBeNull();
  });

  it('re-seats a docked child after its anchor grows, and leaves the rest alone', () => {
    const grown = node('a', 20, 20, 400 + BLEED * 2);
    const nodes = [grown, node('c', 20, 320)];
    const moved = reseatDocked(board, desktop, nodes, { c: true }, false);
    expect(moved.find((entry) => entry.id === 'c')?.position).toEqual({ x: 20, y: 420 });
    expect(reseatDocked(board, desktop, nodes, {}, false)).toBe(nodes);
  });

  it('sizes the phone strip from measured heights, never below 720', () => {
    expect(compactStripHeight(board, new Map())).toBe(
      Math.round((20 + 1100 + BLEED * 2 + 40) * 0.92),
    );
    const short = defineBoard({
      order: ['a', 'b', 'c', 'd', 'e'],
      labels: {},
      accents: {},
      heights: {},
    });
    expect(compactStripHeight(short, new Map())).toBe(720);
  });

  it('fits the board width beside the rail with its top near the canvas top', () => {
    const view = topAnchoredViewport({ x: 0, y: 0, width: 1000 }, 1084, 84, false);
    expect(view).toEqual({ x: 84 + 50, y: 28, zoom: 0.9 });
    expect(topAnchoredViewport({ x: 0, y: 10, width: 100 }, 400, 0, true).zoom).toBe(2.5);
  });

  it('centres a focused card in the space beside the rail', () => {
    const view = cardViewport(
      { x: 0, y: 0, width: 410, height: 300 },
      { width: 1084, height: 600 },
      84,
    );
    expect(view.zoom).toBeCloseTo(1.64);
    expect(view.x).toBeCloseTo(84 + (1000 - 410 * 1.64) / 2);
    expect(view.y).toBeCloseTo((600 - 300 * 1.64) / 2);
  });
});
