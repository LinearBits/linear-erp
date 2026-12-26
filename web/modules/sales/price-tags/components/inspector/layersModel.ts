import type { ElementType, LabelElement, ShapeKind } from '../../lib/types';
import { moveToIndex, sameOrder } from '../../lib/layerOrder';
import { elementDisplayName } from './inspectorMath';

export interface LayerRow {
  id: string;
  name: string;
  type: ElementType;
  shape?: ShapeKind | undefined;
  locked: boolean;
  hidden: boolean;
  /** Position in the design's element array; 0 is the back of the stack. */
  index: number;
}

/** One row per element, front of the stack first. */
export function layerRows(elements: readonly LabelElement[]): LayerRow[] {
  const rows: LayerRow[] = [];
  for (let index = elements.length - 1; index >= 0; index -= 1) {
    const element = elements[index];
    rows.push({
      id: element!.id,
      name: elementDisplayName(element!),
      type: element!.type,
      shape: element!.type === 'shape' ? element!.shape : undefined,
      locked: element!.locked === true,
      hidden: element!.hidden === true,
      index,
    });
  }
  return rows;
}

export function selectionInRowOrder(
  rows: readonly LayerRow[],
  selectedIds: readonly string[],
): string[] {
  const selected = new Set(selectedIds);
  return rows.filter((row) => selected.has(row.id)).map((row) => row.id);
}

/** Ids from one row to another inclusive, in list order. */
export function rowRange(rows: readonly LayerRow[], fromId: string, toId: string): string[] {
  const from = rows.findIndex((row) => row.id === fromId);
  const to = rows.findIndex((row) => row.id === toId);
  if (to < 0) return [];
  if (from < 0) return [toId];
  const [start, end] = from <= to ? [from, to] : [to, from];
  return rows.slice(start, end + 1).map((row) => row.id);
}

export interface RowSelectModifiers {
  /** Shift: select the range from the anchor row. */
  range?: boolean | undefined;
  /** Cmd or Ctrl: add or remove just this row. */
  toggle?: boolean | undefined;
}

/**
 * Row a Shift range grows from: the last plainly clicked row while it is still
 * selected, else the first selected row (e.g. picked on the canvas), else the target.
 */
export function rangeAnchor(
  rows: readonly LayerRow[],
  selectedIds: readonly string[],
  anchorId: string | null,
  targetId: string,
): string {
  if (anchorId !== null && selectedIds.includes(anchorId)) return anchorId;
  return selectionInRowOrder(rows, selectedIds)[0] ?? targetId;
}

export function selectionAfterRowSelect(
  rows: readonly LayerRow[],
  selectedIds: readonly string[],
  anchorId: string | null,
  targetId: string,
  { range = false, toggle = false }: RowSelectModifiers = {},
): string[] {
  if (range) return rowRange(rows, rangeAnchor(rows, selectedIds, anchorId, targetId), targetId);
  if (toggle) {
    const next = selectedIds.includes(targetId)
      ? selectedIds.filter((id) => id !== targetId)
      : [...selectedIds, targetId];
    return selectionInRowOrder(rows, next);
  }
  return [targetId];
}

/**
 * Gap a pointer at `pointerY` drops into: 0 is above the first row, rows.length
 * below the last. A row's upper half drops above it, its lower half below.
 */
export function dropGapFor(
  pointerY: number,
  rowBoxes: ReadonlyArray<{ top: number; height: number }>,
): number {
  let gap = 0;
  for (const box of rowBoxes) {
    if (pointerY >= box.top + box.height / 2) gap += 1;
    else break;
  }
  return gap;
}

/** Index for moveToIndex that places the moving elements at a row gap. */
export function insertionIndexForGap(
  elements: readonly { id: string }[],
  movingIds: readonly string[],
  gap: number,
): number {
  const moving = new Set(movingIds);
  const clamped = Math.min(Math.max(gap, 0), elements.length);
  return elements.slice(0, elements.length - clamped).filter((element) => !moving.has(element.id))
    .length;
}

export function dropChangesOrder(
  elements: readonly { id: string }[],
  movingIds: readonly string[],
  gap: number,
): boolean {
  const index = insertionIndexForGap(elements, movingIds, gap);
  return !sameOrder(moveToIndex(elements, movingIds, index), elements);
}

export interface PendingRowDrag {
  pointerId: number;
  startY: number;
  moving: readonly string[] | null;
}

export type RowDragStep = 'ignore' | 'reset' | 'wait' | 'drag';

/**
 * What a pointer move over the rows does to a pressed row. A release outside
 * the list never reaches the rows, so a move with the primary button up ends
 * that stale press instead of starting a drag.
 */
export function rowDragStep(
  pending: PendingRowDrag | null,
  move: { pointerId: number; buttons: number; clientY: number },
  thresholdPx: number,
): RowDragStep {
  if (!pending || pending.pointerId !== move.pointerId) return 'ignore';
  if ((move.buttons & 1) === 0) return 'reset';
  if (pending.moving === null && Math.abs(move.clientY - pending.startY) < thresholdPx)
    return 'wait';
  return 'drag';
}

/**
 * Tab-order selection over the visible elements in list order (front first):
 * forward goes down the list from the lowest selected row, backward goes up
 * from the highest one, wrapping at either end.
 */
export function cycleSelection(
  elements: readonly LabelElement[],
  selectedIds: readonly string[],
  direction: 1 | -1,
): string[] {
  const visible = layerRows(elements).filter((row) => !row.hidden);
  if (visible.length === 0) return [];
  const selected = new Set(selectedIds);
  const positions = visible
    .map((row, position) => (selected.has(row.id) ? position : -1))
    .filter((position) => position >= 0);
  if (positions.length === 0) return [visible[direction === 1 ? 0 : visible.length - 1]!.id];
  const from = direction === 1 ? Math.max(...positions) : Math.min(...positions);
  const next = (from + direction + visible.length) % visible.length;
  return [visible[next]!.id];
}
