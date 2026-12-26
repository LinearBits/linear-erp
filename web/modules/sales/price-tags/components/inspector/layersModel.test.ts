import { describe, expect, it } from 'vitest';
import type { LabelElement } from '../../lib/types';
import { createElement } from '../../lib/elementFactory';
import { moveToIndex } from '../../lib/layerOrder';
import {
  cycleSelection,
  dropChangesOrder,
  dropGapFor,
  insertionIndexForGap,
  layerRows,
  rangeAnchor,
  rowDragStep,
  rowRange,
  selectionAfterRowSelect,
  selectionInRowOrder,
} from './layersModel';

const SIZE = { labelWidthMm: 60, labelHeightMm: 30 };

function element(
  id: string,
  type: 'text' | 'shape' | 'price' = 'shape',
  patch: Partial<LabelElement> = {},
): LabelElement {
  return { ...createElement(type, SIZE), id, ...patch } as LabelElement;
}

/** Stack a (back) … e (front); rows list e first. */
const stack = ['a', 'b', 'c', 'd', 'e'].map((id) => element(id));
const rows = layerRows(stack);
const order = (items: ReadonlyArray<{ id: string }>) => items.map((item) => item.id);

describe('layerRows', () => {
  it('lists the front of the stack first with its array index', () => {
    expect(rows.map((row) => row.id)).toEqual(['e', 'd', 'c', 'b', 'a']);
    expect(rows.map((row) => row.index)).toEqual([4, 3, 2, 1, 0]);
  });

  it('carries display names, type, shape and lock and visibility flags', () => {
    const text = element('t', 'text', { name: 'hero-title' } as never);
    const shape = element('s', 'shape', { locked: true, hidden: true });
    const [top, bottom] = layerRows([shape, text]);
    expect(top).toMatchObject({
      id: 't',
      name: 'Hero title',
      type: 'text',
      locked: false,
      hidden: false,
    });
    expect(top!.shape).toBeUndefined();
    expect(bottom).toMatchObject({ id: 's', locked: true, hidden: true });
    expect(bottom!.shape).toBe((shape as { shape: string }).shape);
    expect(layerRows([])).toEqual([]);
  });
});

describe('row selection', () => {
  it('replaces the selection on a plain click', () => {
    expect(selectionAfterRowSelect(rows, ['a', 'b'], 'a', 'c')).toEqual(['c']);
  });

  it('toggles one row with Cmd or Ctrl and keeps list order', () => {
    expect(selectionAfterRowSelect(rows, ['a'], 'a', 'd', { toggle: true })).toEqual(['d', 'a']);
    expect(selectionAfterRowSelect(rows, ['d', 'a'], 'd', 'd', { toggle: true })).toEqual(['a']);
  });

  it('selects a Shift range from the anchor in either direction', () => {
    expect(selectionAfterRowSelect(rows, ['d'], 'd', 'b', { range: true })).toEqual([
      'd',
      'c',
      'b',
    ]);
    expect(selectionAfterRowSelect(rows, ['b'], 'b', 'e', { range: true })).toEqual([
      'e',
      'd',
      'c',
      'b',
    ]);
  });

  it('anchors a range on the canvas selection when the anchor is stale', () => {
    expect(rangeAnchor(rows, ['c', 'a'], 'e', 'b')).toBe('c');
    expect(rangeAnchor(rows, [], 'e', 'b')).toBe('b');
    expect(rangeAnchor(rows, ['e'], 'e', 'b')).toBe('e');
    expect(selectionAfterRowSelect(rows, ['b'], null, 'd', { range: true })).toEqual([
      'd',
      'c',
      'b',
    ]);
  });

  it('builds ranges only from rows that exist', () => {
    expect(rowRange(rows, 'missing', 'c')).toEqual(['c']);
    expect(rowRange(rows, 'c', 'missing')).toEqual([]);
    expect(selectionInRowOrder(rows, ['a', 'gone', 'e'])).toEqual(['e', 'a']);
  });
});

describe('drag reorder math', () => {
  const boxes = [0, 30, 60, 90, 120].map((top) => ({ top, height: 30 }));

  it('maps a pointer to the gap between rows by row midpoints', () => {
    expect(dropGapFor(-10, boxes)).toBe(0);
    expect(dropGapFor(14, boxes)).toBe(0);
    expect(dropGapFor(15, boxes)).toBe(1);
    expect(dropGapFor(74, boxes)).toBe(2);
    expect(dropGapFor(76, boxes)).toBe(3);
    expect(dropGapFor(500, boxes)).toBe(5);
    expect(dropGapFor(10, [])).toBe(0);
  });

  it('turns a gap into the stack position the rows show', () => {
    const drop = (moving: string[], gap: number) =>
      order(moveToIndex(stack, moving, insertionIndexForGap(stack, moving, gap)));
    expect(drop(['b'], 0)).toEqual(['a', 'c', 'd', 'e', 'b']);
    expect(drop(['e'], 5)).toEqual(['e', 'a', 'b', 'c', 'd']);
    expect(drop(['e'], 3)).toEqual(['a', 'b', 'e', 'c', 'd']);
    expect(drop(['a'], 1)).toEqual(['b', 'c', 'd', 'a', 'e']);
    expect(drop(['d', 'b'], 5)).toEqual(['b', 'd', 'a', 'c', 'e']);
    expect(drop(['d', 'b'], 99)).toEqual(['b', 'd', 'a', 'c', 'e']);
    expect(drop(['d', 'b'], -1)).toEqual(['a', 'c', 'e', 'b', 'd']);
  });

  it('flags drops that would leave the stack unchanged', () => {
    expect(dropChangesOrder(stack, ['c'], 2)).toBe(false);
    expect(dropChangesOrder(stack, ['c'], 3)).toBe(false);
    expect(dropChangesOrder(stack, ['c'], 1)).toBe(true);
    expect(dropChangesOrder(stack, ['d', 'c'], 1)).toBe(false);
    expect(dropChangesOrder(stack, ['d', 'c'], 3)).toBe(false);
    expect(dropChangesOrder(stack, ['e', 'c'], 1)).toBe(true);
    expect(dropChangesOrder(stack, ['missing'], 0)).toBe(false);
  });
});

describe('rowDragStep', () => {
  const pressed = { pointerId: 1, startY: 100, moving: null };
  const move = (clientY: number, buttons = 1, pointerId = 1) => ({
    pointerId,
    buttons,
    clientY,
  });

  it('waits for the threshold, then drags', () => {
    expect(rowDragStep(pressed, move(102), 4)).toBe('wait');
    expect(rowDragStep(pressed, move(96), 4)).toBe('drag');
    expect(rowDragStep({ ...pressed, moving: ['a'] }, move(101), 4)).toBe('drag');
  });

  it('ends a press whose release happened outside the list', () => {
    expect(rowDragStep(pressed, move(160, 0), 4)).toBe('reset');
    expect(rowDragStep(pressed, move(101, 0), 4)).toBe('reset');
    expect(rowDragStep({ ...pressed, moving: ['a'] }, move(160, 2), 4)).toBe('reset');
  });

  it('ignores moves without a press or from another pointer', () => {
    expect(rowDragStep(null, move(160), 4)).toBe('ignore');
    expect(rowDragStep(pressed, move(160, 1, 2), 4)).toBe('ignore');
  });
});

describe('cycleSelection', () => {
  it('starts at the front going forward and at the back going backward', () => {
    expect(cycleSelection(stack, [], 1)).toEqual(['e']);
    expect(cycleSelection(stack, [], -1)).toEqual(['a']);
    expect(cycleSelection(stack, ['gone'], 1)).toEqual(['e']);
  });

  it('steps down the list and wraps at either end', () => {
    expect(cycleSelection(stack, ['e'], 1)).toEqual(['d']);
    expect(cycleSelection(stack, ['a'], 1)).toEqual(['e']);
    expect(cycleSelection(stack, ['e'], -1)).toEqual(['a']);
    expect(cycleSelection(stack, ['c'], -1)).toEqual(['d']);
  });

  it('leaves a multi-selection from its outermost row', () => {
    expect(cycleSelection(stack, ['d', 'b'], 1)).toEqual(['a']);
    expect(cycleSelection(stack, ['d', 'b'], -1)).toEqual(['e']);
  });

  it('skips hidden elements and returns nothing when all are hidden', () => {
    const withHidden = stack.map((item) =>
      item.id === 'd' || item.id === 'a' ? { ...item, hidden: true } : item,
    );
    expect(cycleSelection(withHidden, ['e'], 1)).toEqual(['c']);
    expect(cycleSelection(withHidden, ['b'], 1)).toEqual(['e']);
    expect(cycleSelection(withHidden, ['d'], 1)).toEqual(['e']);
    expect(
      cycleSelection(
        stack.map((item) => ({ ...item, hidden: true })),
        [],
        1,
      ),
    ).toEqual([]);
    expect(cycleSelection([], [], -1)).toEqual([]);
  });
});
