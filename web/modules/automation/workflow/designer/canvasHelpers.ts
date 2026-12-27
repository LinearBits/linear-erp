import { getViewportForBounds, type Viewport } from '@xyflow/react';
import { formatCount } from '@erp/kit/format';
import { createWorkflowNode, KIND_TITLES } from '../lib/graph';
import { exitsOf } from '../lib/stepKinds';
import type { WorkflowEdge, WorkflowNode } from '../lib/types';

/** The designer's pure helpers: ids, the stored viewport, pruning, and toast wording. */

export function nextEdgeId(): string {
  return `e_${crypto.randomUUID()}`;
}

/** The size of a step nobody has measured yet. */
export const STEP_SIZE = { width: 240, height: 96 } as const;
export const MIN_ZOOM = 0.2;

type Size = { readonly width: number; readonly height: number };
/** What was in sight when a workflow was saved, and on how large a canvas. */
export interface SavedView {
  readonly viewport: Viewport;
  readonly canvas: Size;
}

function numbers<Key extends string>(
  value: unknown,
  ...keys: readonly Key[]
): Record<Key, number> | undefined {
  if (!value || typeof value !== 'object') return undefined;
  const given = value as Record<string, unknown>;
  return keys.every((key) => typeof given[key] === 'number')
    ? (given as Record<Key, number>)
    : undefined;
}

/** The view kept with a workflow; none for one saved before the size of the canvas was kept with it. */
export function savedView(view: Record<string, unknown> | undefined): SavedView | undefined {
  const viewport = numbers(view?.['viewport'], 'x', 'y', 'zoom');
  const canvas = numbers(view?.['canvas'], 'width', 'height');
  return viewport && canvas && viewport.zoom > 0 && canvas.width > 0 && canvas.height > 0
    ? { viewport, canvas }
    : undefined;
}

/** The viewport that shows the same part of the workflow on a canvas of another size. */
export function viewportOn(size: Size, { viewport: { x, y, zoom }, canvas }: SavedView): Viewport {
  const part = {
    x: -x / zoom,
    y: -y / zoom,
    width: canvas.width / zoom,
    height: canvas.height / zoom,
  };
  return getViewportForBounds(part, size.width, size.height, MIN_ZOOM, Math.max(1, zoom), 0);
}

/** Edges whose named exit is gone (a removed case, an action that no longer asks for approval). */
export function prunedEdges(edges: readonly WorkflowEdge[], node: WorkflowNode): WorkflowEdge[] {
  if (!node.type) return [...edges];
  const exits = exitsOf(node.type, node.data);
  const ports = new Set(exits.ports.map((p) => p.id));
  return edges.filter(
    (e) => e.source !== node.id || (e.sourceHandle ? ports.has(e.sourceHandle) : exits.plain),
  );
}

/**
 * The graph with an action in the place of a step: the same spot, name and
 * connections. Exits only the old step had are gone with it.
 */
export function replacedByAction(
  nodes: readonly WorkflowNode[],
  edges: readonly WorkflowEdge[],
  id: string,
): { readonly nodes: WorkflowNode[]; readonly edges: WorkflowEdge[] } {
  const old = nodes.find((node) => node.id === id);
  if (!old) return { nodes: [...nodes], edges: [...edges] };
  const action = createWorkflowNode('action', old.position, { title: old.data.title });
  const node: WorkflowNode = { ...old, type: 'action', data: action.data };
  return {
    nodes: nodes.map((other) => (other.id === id ? node : other)),
    edges: prunedEdges(
      edges.map((edge) =>
        edge.source === id && edge.data?.sourceOutput
          ? { ...edge, data: { ...edge.data, sourceOutput: undefined } }
          : edge,
      ),
      node,
    ),
  };
}

export const stepTitle = (node: WorkflowNode) =>
  node.data.title.trim() || KIND_TITLES[node.type ?? 'logic'];

export const issueCount = (n: number) =>
  n === 1 ? 'One issue needs' : `${formatCount(n)} issues need`;

/** What a Delete took away, kept for the Undo toast; several changes in one tick add up. */
export interface Removal {
  readonly nodes: readonly WorkflowNode[];
  readonly edges: readonly WorkflowEdge[];
  steps: number;
  notes: number;
  links: number;
}

export function removalMessage(removal: Pick<Removal, 'steps' | 'notes' | 'links'>): string {
  if (removal.steps > 0)
    return removal.steps === 1 ? 'Step deleted.' : `${formatCount(removal.steps)} steps deleted.`;
  if (removal.notes > 0)
    return removal.notes === 1 ? 'Note deleted.' : `${formatCount(removal.notes)} notes deleted.`;
  return removal.links === 1
    ? 'Connection deleted.'
    : `${formatCount(removal.links)} connections deleted.`;
}

/** What the header says about saving: read only, overtaken by another save, unsaved, saved but not what runs, or saved. */
type SaveState = 'view-only' | 'conflict' | 'dirty' | 'unpublished' | 'saved';

export function saveState(state: {
  readonly editable: boolean;
  readonly conflict: boolean;
  readonly dirty: boolean;
  readonly unpublished: boolean;
}): SaveState {
  if (!state.editable) return 'view-only';
  if (state.conflict) return 'conflict';
  if (state.dirty) return 'dirty';
  return state.unpublished ? 'unpublished' : 'saved';
}

/**
 * The empty canvas's how-to: drag from the side palette when it is on screen,
 * otherwise use the Add step button.
 */
export function canvasHintBody(hasTrigger: boolean, via: 'palette' | 'button'): string {
  if (!hasTrigger) {
    return via === 'palette'
      ? 'The start says when the workflow runs. Add it from the palette, then the steps it runs.'
      : 'The start says when the workflow runs. Add it with Add step, then the steps it runs.';
  }
  return via === 'palette'
    ? 'Click a step in the palette to put it after the start. A step you drag onto the canvas is connected by hand: draw a line from the right side of one step to the left side of the next.'
    : 'Add step puts the step you pick after the start.';
}

interface Box {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

/** The first spot at or below `at` where a step of `size` overlaps none of `boxes`. */
export function freeSpot(
  at: { readonly x: number; readonly y: number },
  size: { readonly width: number; readonly height: number },
  boxes: readonly Box[],
  gap = 32,
): { x: number; y: number } {
  const spot = { x: at.x, y: at.y };
  const hits = () =>
    boxes.find(
      (b) =>
        spot.x < b.x + b.width + gap &&
        spot.x + size.width + gap > b.x &&
        spot.y < b.y + b.height + gap &&
        spot.y + size.height + gap > b.y,
    );
  for (let hit = hits(), tries = 0; hit && tries < 200; hit = hits(), tries += 1) {
    spot.y = hit.y + hit.height + gap;
  }
  return spot;
}
