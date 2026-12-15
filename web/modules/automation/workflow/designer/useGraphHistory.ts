import { useCallback, useRef, useState, type RefObject } from 'react';
import type { WorkflowEdge, WorkflowNode } from '../lib/types';

/** The canvas at one moment, for undo and redo. */
interface GraphSnapshot {
  readonly nodes: WorkflowNode[];
  readonly edges: WorkflowEdge[];
}

/** Snapshots to go back to (`undo`, newest last) and forward to again (`redo`). */
interface HistoryStacks<T> {
  readonly undo: readonly T[];
  readonly redo: readonly T[];
}

const HISTORY_LIMIT = 25;
const EMPTY: HistoryStacks<never> = { undo: [], redo: [] };

/** `stack` with `snapshot` on top, keeping the newest `HISTORY_LIMIT`. */
export function withSnapshot<T>(stack: readonly T[], snapshot: T): readonly T[] {
  return [...stack.slice(-(HISTORY_LIMIT - 1)), snapshot];
}

/**
 * One undo or redo: the snapshot to restore and the stacks after it, with
 * `current` kept on the other stack; null when there is nothing to step to.
 */
export function stepHistory<T>(
  stacks: HistoryStacks<T>,
  direction: 'undo' | 'redo',
  current: T,
): { readonly target: T; readonly stacks: HistoryStacks<T> } | null {
  const from = direction === 'undo' ? stacks.undo : stacks.redo;
  const target = from[from.length - 1];
  if (target === undefined) return null;
  const rest = from.slice(0, -1);
  return direction === 'undo'
    ? { target, stacks: { undo: rest, redo: withSnapshot(stacks.redo, current) } }
    : { target, stacks: { undo: withSnapshot(stacks.undo, current), redo: rest } };
}

/**
 * Undo and redo over whole-canvas snapshots. `graphRef` holds the canvas as it
 * is now; `restore` puts a snapshot back (and marks the canvas changed).
 */
export function useGraphHistory(
  graphRef: RefObject<GraphSnapshot>,
  restore: (snapshot: GraphSnapshot) => void,
) {
  const stacksRef = useRef<HistoryStacks<GraphSnapshot>>(EMPTY);
  const [stacks, setStacks] = useState<HistoryStacks<GraphSnapshot>>(EMPTY);

  const commit = useCallback((next: HistoryStacks<GraphSnapshot>) => {
    stacksRef.current = next;
    setStacks(next);
  }, []);

  const push = useCallback(() => {
    const { nodes, edges } = graphRef.current;
    commit({ undo: withSnapshot(stacksRef.current.undo, { nodes, edges }), redo: [] });
  }, [commit, graphRef]);

  const step = useCallback(
    (direction: 'undo' | 'redo') => {
      const { nodes, edges } = graphRef.current;
      const result = stepHistory(stacksRef.current, direction, { nodes, edges });
      if (!result) return;
      commit(result.stacks);
      restore(result.target);
    },
    [commit, graphRef, restore],
  );

  const undo = useCallback(() => step('undo'), [step]);
  const redo = useCallback(() => step('redo'), [step]);

  /** Whether the next undo goes back to exactly this canvas. */
  const undoes = useCallback(
    (snapshot: Readonly<Record<keyof GraphSnapshot, readonly unknown[]>>) => {
      const top = stacksRef.current.undo.at(-1);
      return top !== undefined && top.nodes === snapshot.nodes && top.edges === snapshot.edges;
    },
    [],
  );

  return {
    canUndo: stacks.undo.length > 0,
    canRedo: stacks.redo.length > 0,
    push,
    undo,
    redo,
    undoes,
  } as const;
}
