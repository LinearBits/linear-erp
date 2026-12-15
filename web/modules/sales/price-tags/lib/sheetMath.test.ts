import { describe, it, expect } from 'vitest';
import type { SheetConfig } from '../types';
import { SHEET_PRESETS, getSheetPreset } from '../catalog/sheetPresets';
import {
  cellOrigin,
  cellSlot,
  computeGrid,
  describePrintOffset,
  gridBounds,
  mergeSheetPatch,
  planSheet,
  cropMarksForCell,
  cutLinesForCells,
  clampPrintCopies,
  expandRunItems,
  isPrintCopies,
  MAX_PRINT_COPIES,
  sheetPrintOffsetMm,
  sheetStartSlot,
  slotRect,
  type SheetCell,
} from './sheetMath';

const makeConfig = (overrides: Partial<SheetConfig> = {}): SheetConfig => ({
  pageSizeId: 'A4',
  orientation: 'portrait',
  presetId: null,
  marginMm: { top: 10, right: 8, bottom: 10, left: 8 },
  gutterMm: { x: 3, y: 3 },
  cropMarks: false,
  cutLines: false,
  bleedMm: 0,
  centerOnPage: false,
  copiesPerProduct: 1,
  ...overrides,
});

describe('computeGrid auto-fit (presetId null)', () => {
  it('fits a 63.5 x 38.1 label on A4 with margins 10/8/10/8 and 3 mm gutters', () => {
    const grid = computeGrid(makeConfig(), 63.5, 38.1);

    expect(grid.pageWidthMm).toBe(210);
    expect(grid.pageHeightMm).toBe(297);
    expect(grid.fits).toBe(true);
    expect(grid.warning).toBeUndefined();
    expect(grid.columns).toBe(2);
    expect(grid.rows).toBe(6);
    expect(grid.perPage).toBe(12);
    expect(grid.cellWidthMm).toBe(63.5);
    expect(grid.cellHeightMm).toBe(38.1);
    expect(grid.originXMm).toBe(8);
    expect(grid.originYMm).toBe(10);
  });

  it('fits 3 columns once the side margins allow 196.5 mm of usable width', () => {
    const grid = computeGrid(
      makeConfig({ marginMm: { top: 10, right: 6, bottom: 10, left: 6 } }),
      63.5,
      38.1,
    );
    expect(grid.columns).toBe(3);
    expect(grid.fits).toBe(true);
  });

  it('keeps every cell inside the printable area', () => {
    const config = makeConfig();
    const plan = planSheet(config, 63.5, 38.1, computeGrid(config, 63.5, 38.1).perPage);

    for (const cell of plan.cells) {
      expect(cell.xMm).toBeGreaterThanOrEqual(config.marginMm.left);
      expect(cell.yMm).toBeGreaterThanOrEqual(config.marginMm.top);
      expect(cell.xMm + cell.widthMm).toBeLessThanOrEqual(210 - config.marginMm.right + 1e-6);
      expect(cell.yMm + cell.heightMm).toBeLessThanOrEqual(297 - config.marginMm.bottom + 1e-6);
    }
  });
});

describe('bleed', () => {
  it('spaces the grid by the bleed while crop marks are on', () => {
    const grid = computeGrid(makeConfig({ cropMarks: true, bleedMm: 3 }), 63.5, 38.1);
    expect(grid.perPage).toBe(10);
    expect(grid.originXMm).toBe(11);
    expect(grid.gutterXMm).toBe(9);
  });

  it('ignores a stored bleed once crop marks are off', () => {
    const withoutMarks = makeConfig({ cropMarks: false, bleedMm: 3 });
    expect(computeGrid(withoutMarks, 63.5, 38.1)).toEqual(computeGrid(makeConfig(), 63.5, 38.1));
    expect(planSheet(withoutMarks, 63.5, 38.1, 12).pageCount).toBe(1);
  });
});

describe('centerOnPage', () => {
  it('shifts the first cell right of the left margin and splits the leftover evenly', () => {
    const config = makeConfig({ centerOnPage: true });
    const grid = computeGrid(config, 63.5, 38.1);
    const plan = planSheet(config, 63.5, 38.1, grid.perPage);

    const first = plan.cells[0];
    expect(first!.xMm).toBeGreaterThan(config.marginMm.left);
    expect(first!.yMm).toBeGreaterThan(config.marginMm.top);

    const lastColumn = plan.cells.filter((cell) => cell.column === grid.columns - 1)[0];
    const leftGap = first!.xMm - config.marginMm.left;
    const rightGap = 210 - config.marginMm.right - (lastColumn!.xMm + lastColumn!.widthMm);
    expect(Math.abs(leftGap - rightGap)).toBeLessThan(0.01);

    const lastRow = plan.cells.filter((cell) => cell.row === grid.rows - 1)[0];
    const topGap = first!.yMm - config.marginMm.top;
    const bottomGap = 297 - config.marginMm.bottom - (lastRow!.yMm + lastRow!.heightMm);
    expect(Math.abs(topGap - bottomGap)).toBeLessThan(0.01);
  });
});

describe('oversized labels', () => {
  it('flags a 300 mm wide label on A4 portrait but keeps a usable 1x grid', () => {
    const grid = computeGrid(makeConfig(), 300, 38.1);

    expect(grid.fits).toBe(false);
    expect(grid.warning).toBe('Label is wider than the printable area');
    expect(grid.columns).toBeGreaterThanOrEqual(1);
    expect(grid.rows).toBeGreaterThanOrEqual(1);
    expect(grid.columns).toBe(1);
  });

  it('reports a label oversized in both dimensions', () => {
    const grid = computeGrid(makeConfig(), 300, 300);
    expect(grid.fits).toBe(false);
    expect(grid.warning).toBe('Label is larger than the printable area');
    expect(grid.columns).toBe(1);
    expect(grid.rows).toBe(1);
  });
});

describe('preset path', () => {
  const preset = getSheetPreset('a4-3x7-63x38');

  it('exists in SHEET_PRESETS', () => {
    expect(preset).not.toBeNull();
    expect(SHEET_PRESETS.some((entry) => entry.id === 'a4-3x7-63x38')).toBe(true);
  });

  it('uses the preset geometry exactly and ignores config margins and label size', () => {
    const config = makeConfig({
      presetId: 'a4-3x7-63x38',
      marginMm: { top: 25, right: 25, bottom: 25, left: 25 },
      gutterMm: { x: 9, y: 9 },
    });
    const grid = computeGrid(config, 50, 30, preset);

    expect(grid.columns).toBe(3);
    expect(grid.rows).toBe(7);
    expect(grid.perPage).toBe(21);
    expect(grid.cellWidthMm).toBe(63.5);
    expect(grid.cellHeightMm).toBe(38.1);
    expect(grid.originXMm).toBe(7.2);
    expect(grid.originYMm).toBe(15.1);
    expect(grid.gutterXMm).toBe(2.5);
    expect(grid.gutterYMm).toBe(0);
    expect(grid.pageWidthMm).toBe(210);
    expect(grid.pageHeightMm).toBe(297);
    expect(grid.fits).toBe(true);
    expect(grid.warning).toBeUndefined();
  });

  it('falls back to auto-fit when config.presetId does not match the preset', () => {
    const grid = computeGrid(makeConfig({ presetId: 'something-else' }), 63.5, 38.1, preset);
    expect(grid.originXMm).toBe(8);
    expect(grid.columns).toBe(2);
  });
});

describe('planSheet pagination', () => {
  const config = makeConfig({ presetId: 'a4-3x7-63x38' });
  const preset = getSheetPreset('a4-3x7-63x38');

  it('splits 25 items over a 21-per-page grid into 2 pages', () => {
    const plan = planSheet(config, 63.5, 38.1, 25, preset);

    expect(plan.grid.perPage).toBe(21);
    expect(plan.pageCount).toBe(2);
    expect(plan.cells).toHaveLength(25);

    const overflow = plan.cells[21];
    expect(overflow!.page).toBe(1);
    expect(overflow!.row).toBe(0);
    expect(overflow!.column).toBe(0);
    expect(overflow!.index).toBe(21);
  });

  it('repeats cell positions page-to-page', () => {
    const plan = planSheet(config, 63.5, 38.1, 25, preset);
    for (let i = 0; i < 4; i += 1) {
      expect(plan.cells[21 + i]!.xMm).toBeCloseTo(plan.cells[i]!.xMm, 9);
      expect(plan.cells[21 + i]!.yMm).toBeCloseTo(plan.cells[i]!.yMm, 9);
    }
  });

  it('returns pageCount 1 and no cells for zero items', () => {
    const plan = planSheet(config, 63.5, 38.1, 0, preset);
    expect(plan.pageCount).toBe(1);
    expect(plan.cells).toHaveLength(0);
  });
});

describe('expandRunItems', () => {
  it('repeats each item in place', () => {
    expect(expandRunItems(['a', 'b'], 3)).toEqual(['a', 'a', 'a', 'b', 'b', 'b']);
  });

  it('clamps copies below 1 up to 1', () => {
    expect(expandRunItems(['a', 'b'], 0)).toEqual(['a', 'b']);
    expect(expandRunItems(['a', 'b'], -5)).toEqual(['a', 'b']);
    expect(expandRunItems(['a', 'b'], 0.4)).toEqual(['a', 'b']);
    expect(expandRunItems(['a', 'b'], Number.NaN)).toEqual(['a', 'b']);
  });

  it('floors fractional copy counts', () => {
    expect(expandRunItems(['x'], 2.9)).toEqual(['x', 'x']);
  });

  it('caps the sheet-wide count at the copies limit', () => {
    expect(expandRunItems(['x'], 5000)).toHaveLength(MAX_PRINT_COPIES);
  });

  it("lets an item's own count replace the sheet-wide one", () => {
    const own: Record<string, number | undefined> = { a: 1, c: 3 };
    expect(expandRunItems(['a', 'b', 'c'], 2, (item) => own[item])).toEqual([
      'a',
      'b',
      'b',
      'c',
      'c',
      'c',
    ]);
  });

  it("clamps an item's own count like the sheet-wide one", () => {
    const counts: Record<string, number> = {
      a: 0,
      b: 2.7,
      c: Number.NaN,
      d: 4000,
    };
    const expanded = expandRunItems(['a', 'b', 'c', 'd'], 5, (item) => counts[item]);
    expect(expanded.filter((item) => item === 'a')).toHaveLength(1);
    expect(expanded.filter((item) => item === 'b')).toHaveLength(2);
    expect(expanded.filter((item) => item === 'c')).toHaveLength(1);
    expect(expanded.filter((item) => item === 'd')).toHaveLength(MAX_PRINT_COPIES);
  });
});

describe('print copies', () => {
  it('accepts whole numbers from 1 to the limit only', () => {
    for (const value of [1, 2, 999]) expect(isPrintCopies(value)).toBe(true);
    for (const value of [0, -1, 1.5, 1000, Number.NaN, Infinity, '3', null, undefined]) {
      expect(isPrintCopies(value)).toBe(false);
    }
  });

  it('clamps any number into range', () => {
    expect(clampPrintCopies(0)).toBe(1);
    expect(clampPrintCopies(3.9)).toBe(3);
    expect(clampPrintCopies(1e6)).toBe(999);
    expect(clampPrintCopies(Number.NaN)).toBe(1);
  });
});

describe('cropMarksForCell', () => {
  const cell: SheetCell = {
    index: 0,
    page: 0,
    row: 0,
    column: 0,
    xMm: 20,
    yMm: 30,
    widthMm: 63.5,
    heightMm: 38.1,
  };

  it('returns 8 axis-aligned segments', () => {
    const marks = cropMarksForCell(cell, 2);
    expect(marks).toHaveLength(8);
    for (const mark of marks) {
      expect(mark.x1Mm === mark.x2Mm || mark.y1Mm === mark.y2Mm).toBe(true);
    }
  });

  it('keeps every endpoint outside the trim box', () => {
    const left = cell.xMm;
    const right = cell.xMm + cell.widthMm;
    const top = cell.yMm;
    const bottom = cell.yMm + cell.heightMm;
    const outside = (x: number, y: number): boolean =>
      x < left || x > right || y < top || y > bottom;

    for (const mark of cropMarksForCell(cell, 2)) {
      expect(outside(mark.x1Mm, mark.y1Mm)).toBe(true);
      expect(outside(mark.x2Mm, mark.y2Mm)).toBe(true);
    }
  });

  it('offsets marks by bleed plus offset from the trim edge', () => {
    const marks = cropMarksForCell(cell, 2, 3, 1);
    expect(marks[0]).toEqual({ x1Mm: 14, y1Mm: 30, x2Mm: 17, y2Mm: 30 });
    expect(marks[1]).toEqual({ x1Mm: 20, y1Mm: 24, x2Mm: 20, y2Mm: 27 });
  });
});

describe('cutLinesForCells on leading slots', () => {
  const config = makeConfig({ presetId: 'a4-3x7-63x38' });
  const preset = getSheetPreset('a4-3x7-63x38');
  const grid = computeGrid(config, 63.5, 38.1, preset);
  const leading = (count: number) =>
    cutLinesForCells(
      grid,
      Array.from({ length: count }, (_, slot) => slotRect(grid, slot)),
    );

  it('deduplicates shared edges on a full 3x7 page with zero row gutter', () => {
    const segments = leading(21);
    const verticals = segments.filter((seg) => seg.x1Mm === seg.x2Mm);
    const horizontals = segments.filter((seg) => seg.y1Mm === seg.y2Mm);

    expect(segments).toHaveLength(14);
    expect(verticals).toHaveLength(6);
    expect(horizontals).toHaveLength(8);
  });

  it('spans the used extent of the grid', () => {
    const segments = leading(21);
    const minX = 7.2;
    const maxX = 7.2 + 3 * 63.5 + 2 * 2.5;
    const minY = 15.1;
    const maxY = 15.1 + 7 * 38.1;

    for (const seg of segments) {
      if (seg.x1Mm === seg.x2Mm) {
        expect(seg.y1Mm).toBeCloseTo(minY, 6);
        expect(seg.y2Mm).toBeCloseTo(maxY, 6);
      } else {
        expect(seg.x1Mm).toBeCloseTo(minX, 6);
        expect(seg.x2Mm).toBeCloseTo(maxX, 6);
      }
    }
  });

  it('limits lines to the rows and columns actually used', () => {
    const segments = leading(2);
    const verticals = segments.filter((seg) => seg.x1Mm === seg.x2Mm);
    const horizontals = segments.filter((seg) => seg.y1Mm === seg.y2Mm);

    expect(verticals).toHaveLength(4);
    expect(horizontals).toHaveLength(2);
    for (const seg of horizontals) {
      expect(seg.x2Mm).toBeCloseTo(7.2 + 2 * 63.5 + 2.5, 6);
    }
    for (const seg of verticals) {
      expect(seg.y2Mm).toBeCloseTo(15.1 + 38.1, 6);
    }
  });

  it('returns no segments for an empty page', () => {
    expect(leading(0)).toHaveLength(0);
  });
});

describe('cellOrigin', () => {
  const cell = { xMm: 7.2, yMm: 15.1, widthMm: 63.5, heightMm: 38.1 };

  it('centres a smaller label inside its cell', () => {
    expect(cellOrigin(cell, 60, 30)).toEqual({ xMm: 8.95, yMm: 19.15 });
  });

  it('is the cell origin when the label fills the cell', () => {
    expect(cellOrigin(cell, 63.5, 38.1)).toEqual({ xMm: 7.2, yMm: 15.1 });
  });

  it('overhangs symmetrically when the label is larger than the cell', () => {
    const origin = cellOrigin(cell, 73.5, 38.1);
    expect(origin.xMm).toBeCloseTo(2.2, 6);
    expect(origin.yMm).toBeCloseTo(15.1, 6);
  });
});

describe('start slot', () => {
  const preset = getSheetPreset('a4-3x7-63x38');
  const config = makeConfig({ presetId: 'a4-3x7-63x38' });
  const skipping = (startSlot: number) => ({ ...config, startSlot });

  it('startSlot 5 on a 3×7 sheet puts the first design in row 1 column 2', () => {
    const plan = planSheet(skipping(5), 63.5, 38.1, 3, preset);
    expect(plan.startSlot).toBe(5);
    expect(plan.cells[0]).toMatchObject({
      index: 0,
      page: 0,
      row: 1,
      column: 2,
    });
    expect(plan.cells[0]!.xMm).toBeCloseTo(7.2 + 2 * (63.5 + 2.5), 9);
    expect(plan.cells[0]!.yMm).toBeCloseTo(15.1 + 38.1, 9);
    expect(plan.cells.map((cell) => cellSlot(plan.grid, cell))).toEqual([5, 6, 7]);
  });

  it('page count grows when the skip pushes items to page two', () => {
    expect(planSheet(config, 63.5, 38.1, 21, preset).pageCount).toBe(1);
    const plan = planSheet(skipping(5), 63.5, 38.1, 21, preset);
    expect(plan.pageCount).toBe(2);
    expect(plan.cells.filter((cell) => cell.page === 0)).toHaveLength(16);
    expect(plan.cells[16]).toMatchObject({
      index: 16,
      page: 1,
      row: 0,
      column: 0,
    });
  });

  it('fills every later page from its first slot', () => {
    const plan = planSheet(skipping(20), 63.5, 38.1, 43, preset);
    expect(plan.pageCount).toBe(3);
    expect(plan.cells[0]).toMatchObject({ page: 0, row: 6, column: 2 });
    const pageTwo = plan.cells.filter((cell) => cell.page === 1);
    expect(pageTwo).toHaveLength(21);
    expect(pageTwo.map((cell) => cellSlot(plan.grid, cell))).toEqual(
      Array.from({ length: 21 }, (_, slot) => slot),
    );
    expect(plan.cells[42]).toMatchObject({ page: 2, row: 6, column: 2 });
  });

  it('startSlot ≥ perPage clamps to the last slot', () => {
    const plan = planSheet(skipping(50), 63.5, 38.1, 2, preset);
    expect(plan.startSlot).toBe(20);
    expect(plan.cells[0]).toMatchObject({ page: 0, row: 6, column: 2 });
    expect(plan.cells[1]).toMatchObject({ page: 1, row: 0, column: 0 });
    expect(plan.pageCount).toBe(2);
  });

  it('ignores negative, fractional and missing start slots', () => {
    expect(sheetStartSlot({ startSlot: -3 }, 21)).toBe(0);
    expect(sheetStartSlot({ startSlot: Number.NaN }, 21)).toBe(0);
    expect(sheetStartSlot({ startSlot: 4.8 }, 21)).toBe(4);
    expect(sheetStartSlot({}, 21)).toBe(0);
    expect(sheetStartSlot({ startSlot: 3 }, 0)).toBe(0);
  });

  it('keeps a single page and no cells when nothing prints', () => {
    const plan = planSheet(skipping(12), 63.5, 38.1, 0, preset);
    expect(plan.pageCount).toBe(1);
    expect(plan.cells).toEqual([]);
  });

  it('applies to the auto grid too', () => {
    const auto = makeConfig({ startSlot: 3 });
    const plan = planSheet(auto, 63.5, 38.1, 10);
    expect(plan.grid.perPage).toBe(12);
    expect(plan.cells[0]).toMatchObject({ row: 1, column: 1 });
    expect(plan.pageCount).toBe(2);
  });
});

describe('cutLinesForCells', () => {
  const preset = getSheetPreset('a4-3x7-63x38');
  const config = makeConfig({ presetId: 'a4-3x7-63x38', startSlot: 5 });

  it('cut lines cover only occupied rows and columns', () => {
    const plan = planSheet(config, 63.5, 38.1, 1, preset);
    const segments = cutLinesForCells(plan.grid, plan.cells);
    const verticals = segments.filter((seg) => seg.x1Mm === seg.x2Mm);
    const horizontals = segments.filter((seg) => seg.y1Mm === seg.y2Mm);
    const left = 7.2 + 2 * 66;
    expect(verticals).toHaveLength(2);
    expect(verticals[0]!.x1Mm).toBeCloseTo(left, 9);
    expect(verticals[1]!.x1Mm).toBeCloseTo(left + 63.5, 9);
    expect(horizontals).toHaveLength(2);
    expect(horizontals[0]!.y1Mm).toBeCloseTo(15.1 + 38.1, 9);
    expect(horizontals[1]!.y1Mm).toBeCloseTo(15.1 + 2 * 38.1, 9);
    for (const seg of horizontals) {
      expect(seg.x1Mm).toBeCloseTo(left, 9);
      expect(seg.x2Mm).toBeCloseTo(left + 63.5, 9);
    }
  });

  it('matches the leading slots for a page filled from its first slot', () => {
    const plan = planSheet({ ...config, startSlot: 0 }, 63.5, 38.1, 5, preset);
    expect(cutLinesForCells(plan.grid, plan.cells)).toEqual(
      cutLinesForCells(
        plan.grid,
        Array.from({ length: 5 }, (_, slot) => slotRect(plan.grid, slot)),
      ),
    );
    expect(cutLinesForCells(plan.grid, [])).toEqual([]);
  });
});

describe('print offset', () => {
  const preset = getSheetPreset('a4-3x7-63x38');

  it('shifts every cell of the auto grid after centring', () => {
    const base = makeConfig({ centerOnPage: true });
    const nudged = { ...base, printOffsetMm: { x: 1.5, y: -2 } };
    const plain = planSheet(base, 63.5, 38.1, 12);
    const shifted = planSheet(nudged, 63.5, 38.1, 12);
    expect(shifted.grid.fits).toBe(plain.grid.fits);
    expect(shifted.grid.perPage).toBe(plain.grid.perPage);
    shifted.cells.forEach((cell, index) => {
      expect(cell.xMm - plain.cells[index]!.xMm).toBeCloseTo(1.5, 9);
      expect(cell.yMm - plain.cells[index]!.yMm).toBeCloseTo(-2, 9);
    });
  });

  it("shifts a preset's cells, crop marks and cut lines together", () => {
    const base = makeConfig({ presetId: 'a4-3x7-63x38' });
    const nudged = { ...base, printOffsetMm: { x: -1, y: 0.5 } };
    const plain = planSheet(base, 63.5, 38.1, 4, preset);
    const shifted = planSheet(nudged, 63.5, 38.1, 4, preset);
    expect(shifted.grid.originXMm).toBeCloseTo(6.2, 9);
    expect(shifted.grid.originYMm).toBeCloseTo(15.6, 9);

    const marks = cropMarksForCell(shifted.cells[0]!, 0);
    cropMarksForCell(plain.cells[0]!, 0).forEach((mark, index) => {
      expect(marks[index]!.x1Mm - mark.x1Mm).toBeCloseTo(-1, 9);
      expect(marks[index]!.y2Mm - mark.y2Mm).toBeCloseTo(0.5, 9);
    });

    const cuts = cutLinesForCells(shifted.grid, shifted.cells);
    cutLinesForCells(plain.grid, plain.cells).forEach((cut, index) => {
      expect(cuts[index]!.x1Mm - cut.x1Mm).toBeCloseTo(-1, 9);
      expect(cuts[index]!.y1Mm - cut.y1Mm).toBeCloseTo(0.5, 9);
      expect(cuts[index]!.x2Mm - cut.x2Mm).toBeCloseTo(-1, 9);
      expect(cuts[index]!.y2Mm - cut.y2Mm).toBeCloseTo(0.5, 9);
    });
  });

  it('clamps the nudge to ±10 mm and drops invalid values', () => {
    expect(sheetPrintOffsetMm({ printOffsetMm: { x: 25, y: -40 } })).toEqual({
      x: 10,
      y: -10,
    });
    expect(sheetPrintOffsetMm({ printOffsetMm: { x: Number.NaN, y: -0 } })).toEqual({ x: 0, y: 0 });
    expect(Object.is(sheetPrintOffsetMm({}).y, 0)).toBe(true);
    const grid = computeGrid(makeConfig({ printOffsetMm: { x: 99, y: 0 } }), 63.5, 38.1);
    expect(grid.originXMm).toBe(18);
  });

  it('describes the nudge in plain directions', () => {
    expect(describePrintOffset({ x: 1.5, y: -0.5 })).toBe('1.5 mm right, 0.5 mm up');
    expect(describePrintOffset({ x: -2, y: 0 })).toBe('2 mm left');
    expect(describePrintOffset({ x: 0, y: 0.25 })).toBe('0.25 mm down');
    expect(describePrintOffset({ x: 0, y: 0 })).toBeNull();
  });

  it('reports the slot bounds with the nudge applied', () => {
    const grid = computeGrid(
      makeConfig({
        presetId: 'a4-3x7-63x38',
        printOffsetMm: { x: 3, y: -1 },
      }),
      63.5,
      38.1,
      preset,
    );
    const bounds = gridBounds(grid);
    expect(bounds.left).toBeCloseTo(10.2, 9);
    expect(bounds.top).toBeCloseTo(14.1, 9);
    expect(bounds.right).toBeCloseTo(10.2 + 3 * 63.5 + 2 * 2.5, 9);
    expect(bounds.bottom).toBeCloseTo(14.1 + 7 * 38.1, 9);
    expect(slotRect(grid, 20)).toMatchObject({ row: 6, column: 2 });
  });
});

describe('mergeSheetPatch', () => {
  const current = makeConfig({ startSlot: 6 });

  it('keeps the start slot through layout tweaks', () => {
    expect(mergeSheetPatch(current, { gutterMm: { x: 1, y: 1 } }).startSlot).toBe(6);
    expect(mergeSheetPatch(current, { cropMarks: true }).startSlot).toBe(6);
    expect(mergeSheetPatch(current, { orientation: 'portrait' }).startSlot).toBe(6);
  });

  it('starts a different paper or label sheet from its first label', () => {
    expect(mergeSheetPatch(current, { presetId: 'a4-3x7-63x38' }).startSlot).toBe(0);
    expect(mergeSheetPatch(current, { pageSizeId: 'LETTER' }).startSlot).toBe(0);
    expect(mergeSheetPatch(current, { orientation: 'landscape' }).startSlot).toBe(0);
  });

  it('lets a patch choose the start slot explicitly', () => {
    expect(mergeSheetPatch(current, { presetId: 'a4-3x7-63x38', startSlot: 2 })).toMatchObject({
      presetId: 'a4-3x7-63x38',
      startSlot: 2,
    });
  });
});
