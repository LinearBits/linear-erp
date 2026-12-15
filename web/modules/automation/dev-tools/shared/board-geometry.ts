import type { Board, BoardNode, PuzzleConnection } from './board';
import { BLEED } from './puzzle';

type Point = { x: number; y: number };
type NodesById = ReadonlyMap<string, BoardNode>;

/** Which joints are flush: each child sits exactly where its anchor's tab puts it. */
export function dockedJoints(
  board: Board,
  connections: readonly PuzzleConnection[],
  nodeById: NodesById,
  compact: boolean,
): Record<string, boolean> {
  const result: Record<string, boolean> = {};
  for (const connection of connections) {
    const anchor = nodeById.get(connection.source);
    const child = nodeById.get(connection.target);
    if (!anchor || !child) {
      result[connection.id] = false;
      continue;
    }
    const { dx, dy } = board.dockDelta(connection, compact, anchor.measured?.height);
    result[connection.id] =
      Math.abs(child.position.x - (anchor.position.x + dx)) < 1.5 &&
      Math.abs(child.position.y - (anchor.position.y + dy)) < 1.5;
  }
  return result;
}

/** The phone strip's height once every piece is stacked, measured or guessed. */
export function compactStripHeight(board: Board, nodeById: NodesById): number {
  let total = 20;
  for (const id of board.order) {
    total +=
      (nodeById.get(id)?.measured?.height ?? (board.heights[id] ?? 0) + BLEED * 2) - BLEED * 2;
  }
  return Math.max(720, Math.round((total + BLEED * 2 + 40) * 0.92));
}

/** The joint a dragged piece is closest to completing, and where it would sit to dock. */
export function nearestJoint(
  board: Board,
  connections: readonly PuzzleConnection[],
  nodeById: NodesById,
  compact: boolean,
  node: BoardNode,
): { connection: PuzzleConnection; target: Point; dist: number } | null {
  let best: { connection: PuzzleConnection; target: Point; dist: number } | null = null;
  for (const connection of connections) {
    let target: Point | null = null;
    if (connection.target === node.id) {
      const anchor = nodeById.get(connection.source);
      if (anchor) {
        const { dx, dy } = board.dockDelta(connection, compact, anchor.measured?.height);
        target = { x: anchor.position.x + dx, y: anchor.position.y + dy };
      }
    } else if (connection.source === node.id) {
      const child = nodeById.get(connection.target);
      if (child) {
        const { dx, dy } = board.dockDelta(connection, compact, node.measured?.height);
        target = { x: child.position.x - dx, y: child.position.y - dy };
      }
    }
    if (!target) continue;
    const dist = Math.hypot(node.position.x - target.x, node.position.y - target.y);
    if (!best || dist < best.dist) best = { connection, target, dist };
  }
  return best;
}

/**
 * Moves every child that was docked back flush against its anchor (an anchor
 * that grew or shrank pushes its joint away). Returns `nodes` itself when
 * nothing moved.
 */
export function reseatDocked(
  board: Board,
  connections: readonly PuzzleConnection[],
  nodes: BoardNode[],
  wasDocked: Readonly<Record<string, boolean>>,
  compact: boolean,
): BoardNode[] {
  const byId = new Map(nodes.map((entry) => [entry.id, entry]));
  let changed = false;
  for (const connection of connections) {
    if (!wasDocked[connection.id]) continue;
    const anchor = byId.get(connection.source);
    const child = byId.get(connection.target);
    if (!anchor || !child) continue;
    const { dx, dy } = board.dockDelta(connection, compact, anchor.measured?.height);
    const target = { x: anchor.position.x + dx, y: anchor.position.y + dy };
    if (
      Math.abs(child.position.x - target.x) > 0.5 ||
      Math.abs(child.position.y - target.y) > 0.5
    ) {
      byId.set(connection.target, { ...child, position: target });
      changed = true;
    }
  }
  return changed ? nodes.map((entry) => byId.get(entry.id) ?? entry) : nodes;
}

/** Where every piece sits when the whole board is assembled, the anchor at (20, 20). */
export function assembledLayout(
  board: Board,
  connections: readonly PuzzleConnection[],
  nodeById: NodesById,
  compact: boolean,
): Record<string, Point> {
  const layout: Record<string, Point> = { [board.order[0]]: { x: 20, y: 20 } };
  for (const connection of connections) {
    const anchorPosition = layout[connection.source];
    if (!anchorPosition) continue;
    const { dx, dy } = board.dockDelta(
      connection,
      compact,
      nodeById.get(connection.source)?.measured?.height,
    );
    layout[connection.target] = { x: anchorPosition.x + dx, y: anchorPosition.y + dy };
  }
  return layout;
}

/**
 * The viewport that fits the board's width beside the sidebar rail and pins
 * its top near the canvas top (fitView would centre it vertically instead).
 */
export function topAnchoredViewport(
  bounds: { x: number; y: number; width: number },
  containerWidth: number,
  railSpace: number,
  compact: boolean,
): { x: number; y: number; zoom: number } {
  const topGap = compact ? 16 : 28;
  const usableWidth = containerWidth - railSpace;
  const fillFraction = compact ? 0.94 : 0.9;
  const zoom = Math.min(2.5, Math.max(0.3, (usableWidth * fillFraction) / bounds.width));
  return {
    x: railSpace + (usableWidth - bounds.width * zoom) / 2 - bounds.x * zoom,
    y: topGap - bounds.y * zoom,
    zoom,
  };
}

/** The viewport that centres one card in the space beside the sidebar rail. */
export function cardViewport(
  card: { x: number; y: number; width: number; height: number },
  container: { width: number; height: number },
  railSpace: number,
): { x: number; y: number; zoom: number } {
  const usableWidth = container.width - railSpace;
  const zoom = Math.min(
    2.5,
    Math.max(
      0.3,
      Math.min((usableWidth * 0.82) / card.width, (container.height * 0.82) / card.height),
    ),
  );
  return {
    x: railSpace + (usableWidth - card.width * zoom) / 2 - card.x * zoom,
    y: (container.height - card.height * zoom) / 2 - card.y * zoom,
    zoom,
  };
}
