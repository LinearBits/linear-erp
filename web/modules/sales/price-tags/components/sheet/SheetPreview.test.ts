import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import type { ProjectState } from '../../store/projectStore';
import type { LabelData, LabelNodeShape, SheetConfig } from '../../lib/types';
import { getSheetPreset } from '../../catalog/sheetPresets';
import { computeGrid, planSheet, slotRect } from '../../lib/sheetMath';
import { useProjectStore } from '../../store/projectStore';
import {
  SHEET_SPACING_FIELD,
  canPickStartSlot,
  emptySlots,
  fitZoom,
  formatMm,
  liveNumberDraft,
  needsProductBinding,
  nextSlot,
  occupiedSlots,
  pickStartBlockedReason,
  previewPageCount,
  settleNumberDraft,
  sheetBlockedReason,
  sheetNotices,
  sheetPresetPatch,
  sheetScopeOptions,
  skippedSlots,
  stepZoom,
  unboundItemCount,
} from './sheetPreviewModel';
import { resolveLabel } from '../../lib/labelRender';
import { DEFAULT_SETTINGS } from '../../store/defaults';
import { SheetPage, SheetPreview } from './SheetPreview';

// renderToStaticMarkup reads zustand's server snapshot (the initial state), so
// the sheet view is fed its project state directly.
const hoisted = vi.hoisted(() => ({
  state: null as unknown as ProjectState,
}));

vi.mock('../../store/projectStore', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../store/projectStore')>();
  const hook = (selector: (state: ProjectState) => unknown) => selector(hoisted.state);
  Object.assign(hook, actual.useProjectStore);
  return { ...actual, useProjectStore: hook };
});

const SHEET: SheetConfig = {
  pageSizeId: 'A4',
  orientation: 'portrait',
  presetId: null,
  marginMm: { top: 10, right: 10, bottom: 10, left: 10 },
  gutterMm: { x: 2, y: 2 },
  cropMarks: false,
  cutLines: false,
  bleedMm: 0,
  centerOnPage: false,
  copiesPerProduct: 1,
};

function notices(
  sheet: SheetConfig,
  widthMm: number,
  heightMm: number,
  extra: Partial<Parameters<typeof sheetNotices>[0]> = {},
) {
  const preset = getSheetPreset(sheet.presetId);
  return sheetNotices({
    sheet,
    plan: planSheet(sheet, widthMm, heightMm, 4, preset),
    preset,
    labelWidthMm: widthMm,
    labelHeightMm: heightMm,
    itemCount: 4,
    mixedSizes: false,
    unboundCount: 0,
    ...extra,
  });
}

function design(elements: unknown[]): LabelData {
  return {
    name: 'Tag',
    templateId: null,
    size: { widthMm: 60, heightMm: 30, sizeId: null },
    productId: null,
    background: { fill: '#ffffff' },
    elements: elements as LabelData['elements'],
  };
}

describe('formatMm', () => {
  it('keeps one decimal and drops a trailing zero', () => {
    expect(formatMm(63.5)).toBe('63.5');
    expect(formatMm(210)).toBe('210');
    expect(formatMm(38.14)).toBe('38.1');
  });
});

describe('number drafts', () => {
  const page = { min: 10, max: 2000 };

  it('commits only in-range values while typing, so 80 mm can be typed', () => {
    expect(liveNumberDraft('8', page)).toBeNull();
    expect(liveNumberDraft('80', page)).toBe(80);
    expect(liveNumberDraft('2500', page)).toBeNull();
    expect(liveNumberDraft('', page)).toBeNull();
    expect(liveNumberDraft('12.5', page)).toBe(12.5);
  });

  it('pulls a finished value into range and ignores blanks', () => {
    expect(settleNumberDraft('8', page)).toBe(10);
    expect(settleNumberDraft('2500', page)).toBe(2000);
    expect(settleNumberDraft('', page)).toBeNull();
    expect(settleNumberDraft('abc', page)).toBeNull();
  });

  it('rounds whole-number fields', () => {
    const copies = { min: 1, max: 999, integer: true };
    expect(liveNumberDraft('2.4', copies)).toBe(2);
    expect(liveNumberDraft('0', copies)).toBeNull();
    expect(settleNumberDraft('5000', copies)).toBe(999);
    expect(settleNumberDraft('0.2', copies)).toBe(1);
  });
});

describe('zoom helpers', () => {
  it('steps through the preset zoom levels', () => {
    expect(stepZoom(1, 1)).toBe(1.25);
    expect(stepZoom(1, -1)).toBe(0.75);
    expect(stepZoom(0.8, 1)).toBe(1);
    expect(stepZoom(0.8, -1)).toBe(0.75);
    expect(stepZoom(4, 1)).toBe(4);
    expect(stepZoom(0.1, -1)).toBe(0.1);
  });

  it('fits content inside the box and respects the cap', () => {
    expect(fitZoom(100, 200, 400, 400, 5)).toBe(2);
    expect(fitZoom(100, 100, 1000, 1000, 1.5)).toBe(1.5);
    expect(fitZoom(10_000, 10_000, 10, 10, 1)).toBe(0.1);
  });

  it("drops below the zoom control's lowest step when asked for no floor", () => {
    expect(fitZoom(10_000, 10_000, 10, 10, 1, 0)).toBe(0.001);
    expect(fitZoom(10_000, 10_000, 10, 10, 1, 0.5)).toBe(0.5);
    // A floored fit is what crops a thumbnail: 1000 x 0.1 overflows the box.
    expect(fitZoom(1000, 1000, 50, 50, 1)).toBe(0.1);
    expect(fitZoom(1000, 1000, 50, 50, 1, 0)).toBe(0.05);
  });

  it('falls back to 1 before the box has been measured', () => {
    expect(fitZoom(100, 100, 0, 0, 2)).toBe(1);
    expect(fitZoom(0, 100, 300, 300, 2)).toBe(1);
  });
});

describe('emptySlots', () => {
  const grid = computeGrid(SHEET, 60, 30);
  const firstSlots = (count: number) => new Set(Array.from({ length: count }, (_, slot) => slot));

  it('places free slots exactly where planSheet would put the next designs', () => {
    const full = planSheet(SHEET, 60, 30, grid.perPage).cells;
    const slots = emptySlots(grid, firstSlots(5));
    expect(slots).toHaveLength(grid.perPage - 5);
    expect(slots[0]).toEqual({
      xMm: full[5]!.xMm,
      yMm: full[5]!.yMm,
      widthMm: full[5]!.widthMm,
      heightMm: full[5]!.heightMm,
    });
    expect(emptySlots(grid, new Set())).toHaveLength(grid.perPage);
  });

  it('returns nothing for a full page or a page over the cap', () => {
    expect(emptySlots(grid, firstSlots(grid.perPage))).toEqual([]);
    expect(emptySlots(grid, new Set(), grid.perPage - 1)).toEqual([]);
    expect(emptySlots(grid, new Set([0]), grid.perPage - 1)).toEqual([]);
  });

  it('leaves out exactly the occupied slots of a set', () => {
    const slots = emptySlots(grid, new Set([0, 2, 3]));
    expect(slots).toHaveLength(grid.perPage - 3);
    const { row, column, ...box } = slotRect(grid, 1);
    expect([row, column]).toEqual([0, 1]);
    expect(slots[0]).toEqual(box);
    expect(slots[1]!.yMm).toBeGreaterThan(slots[0]!.yMm);
  });
});

describe('start slot on the preview', () => {
  const preset = getSheetPreset('a4-3x7-63x38');
  const sheet: SheetConfig = {
    ...SHEET,
    presetId: 'a4-3x7-63x38',
    startSlot: 4,
  };

  it("marks page one's leading slots as skipped and the rest as free", () => {
    const plan = planSheet(sheet, 63.5, 38.1, 3, preset);
    const one = occupiedSlots(plan, 0);
    expect([...one].sort((a, b) => a - b)).toEqual([0, 1, 2, 3, 4, 5, 6]);
    expect(emptySlots(plan.grid, one)).toHaveLength(14);

    const skipped = skippedSlots(plan, 0);
    expect(skipped.map((slot) => slot.slot)).toEqual([0, 1, 2, 3]);
    const { xMm, yMm } = slotRect(plan.grid, 3);
    expect(skipped[3]).toMatchObject({ xMm, yMm });
  });

  it('only skips slots on the first page', () => {
    const plan = planSheet(sheet, 63.5, 38.1, 30, preset);
    expect(plan.pageCount).toBe(2);
    const two = occupiedSlots(plan, 1);
    expect([...two]).toEqual(Array.from({ length: 13 }, (_, slot) => slot));
    expect(skippedSlots(plan, 1)).toEqual([]);
    expect(skippedSlots(plan, 0, 20)).toEqual([]);
  });

  it('only offers slot picking on a grid that fits and is under the cap', () => {
    const plan = planSheet(sheet, 63.5, 38.1, 3, preset);
    expect(canPickStartSlot(plan.grid)).toBe(true);
    expect(canPickStartSlot(plan.grid, 20)).toBe(false);
    expect(canPickStartSlot(computeGrid(SHEET, 400, 400))).toBe(false);
  });

  it("says why the first label can't be picked", () => {
    const plan = planSheet(sheet, 63.5, 38.1, 3, preset);
    expect(pickStartBlockedReason(plan.grid, 3)).toBeNull();
    expect(pickStartBlockedReason(plan.grid, 0)).toBe('Add a design to print first');
    expect(pickStartBlockedReason(computeGrid(SHEET, 400, 400), 3)).toBe(
      'The design doesn’t fit on the page yet — fix that first',
    );
    expect(pickStartBlockedReason(plan.grid, 3, 20)).toBe(
      'Too many labels on this page to pick from — type the label number instead',
    );
    // Blocked exactly when the picker can't open.
    for (const [grid, cap] of [
      [plan.grid, undefined],
      [plan.grid, 20],
      [computeGrid(SHEET, 400, 400), undefined],
    ] as const)
      expect(pickStartBlockedReason(grid, 3, cap) === null).toBe(canPickStartSlot(grid, cap));
  });

  it("blocks printing a sheet whose designs don't fit, and previews one page", () => {
    const plan = planSheet(sheet, 63.5, 38.1, 30, preset);
    expect(sheetBlockedReason(plan.grid, 30)).toBeNull();
    expect(previewPageCount(plan)).toBe(plan.pageCount);
    expect(plan.pageCount).toBe(2);

    const tall = { ...SHEET, marginMm: { ...SHEET.marginMm, top: 280 } };
    const spilled = planSheet(tall, 60, 30, 11);
    expect(spilled.grid.fits).toBe(false);
    // The maths still spreads the designs over pages, but none of them fit.
    expect(spilled.pageCount).toBeGreaterThan(1);
    expect(previewPageCount(spilled)).toBe(1);
    expect(sheetBlockedReason(spilled.grid, 11)).toBe(
      'The design doesn’t fit on the page yet — fix that first',
    );
    expect(sheetBlockedReason(spilled.grid, 0)).toBe('Add a design to print first');
    expect(pickStartBlockedReason(spilled.grid, 11)).toBe(sheetBlockedReason(spilled.grid, 11));
  });

  it('moves slot focus in reading order without leaving the page', () => {
    const grid = { columns: 3, perPage: 21 };
    expect(nextSlot(grid, 4, 'ArrowRight')).toBe(5);
    expect(nextSlot(grid, 4, 'ArrowLeft')).toBe(3);
    expect(nextSlot(grid, 4, 'ArrowDown')).toBe(7);
    expect(nextSlot(grid, 4, 'ArrowUp')).toBe(1);
    expect(nextSlot(grid, 1, 'ArrowUp')).toBe(1);
    expect(nextSlot(grid, 19, 'ArrowDown')).toBe(19);
    expect(nextSlot(grid, 20, 'ArrowRight')).toBe(20);
    expect(nextSlot(grid, 0, 'ArrowLeft')).toBe(0);
    expect(nextSlot(grid, 9, 'Home')).toBe(0);
    expect(nextSlot(grid, 9, 'End')).toBe(20);
    expect(nextSlot(grid, 9, 'Enter')).toBeNull();
  });
});

describe('needsProductBinding', () => {
  it('flags prices, product tokens and data-driven codes', () => {
    expect(needsProductBinding(design([{ type: 'price' }]))).toBe(true);
    expect(needsProductBinding(design([{ type: 'text', content: '{name}' }]))).toBe(true);
    expect(needsProductBinding(design([{ type: 'barcode', source: 'sku' }]))).toBe(true);
  });

  it('ignores literal content and hidden elements', () => {
    expect(needsProductBinding(design([{ type: 'text', content: 'SALE' }]))).toBe(false);
    expect(needsProductBinding(design([{ type: 'qrcode', source: 'literal' }]))).toBe(false);
    expect(needsProductBinding(design([{ type: 'price', hidden: true }]))).toBe(false);
  });

  it('counts only unbound items whose design needs a product', () => {
    const priced = design([{ type: 'price' }]);
    const decorative = design([{ type: 'text', content: 'Welcome' }]);
    expect(
      unboundItemCount([
        { data: priced, product: null },
        { data: decorative, product: null },
        { data: priced, product: null },
      ]),
    ).toBe(2);
  });
});

describe('sheetNotices', () => {
  it('is silent for an empty sheet', () => {
    expect(notices(SHEET, 600, 600, { itemCount: 0 })).toEqual([]);
  });

  it('offers orientation and page-size fixes when a design is too wide', () => {
    const [fit] = notices(SHEET, 250, 100);
    expect(fit!.id).toBe('fit');
    expect(fit!.tone).toBe('warning');
    expect(fit!.detail).toContain('190 × 277 mm printable area');
    expect(fit!.actions.map((action) => action.label)).toEqual([
      'Switch to landscape',
      'Use US Legal landscape',
    ]);
    expect(fit!.actions[1]!.patch).toEqual({
      pageSizeId: 'LEGAL',
      orientation: 'landscape',
    });
  });

  it('points to a custom size when no preset page is big enough', () => {
    const [fit] = notices(SHEET, 400, 300);
    expect(fit!.actions).toEqual([]);
    expect(fit!.detail).toContain('Choose a larger or custom page size');
  });

  it('warns when crop marks would land on neighboring designs', () => {
    const crop = notices({ ...SHEET, cropMarks: true }, 60, 30).find(
      (notice) => notice.id === 'crop-overlap',
    );
    expect(crop).toBeDefined();
    expect(crop!.actions).toEqual([
      {
        label: 'Use cut lines instead',
        patch: { cropMarks: false, cutLines: true },
      },
      { label: 'Widen gap to 4 mm', patch: { gutterMm: { x: 4, y: 4 } } },
    ]);
    expect(notices({ ...SHEET, cropMarks: true, gutterMm: { x: 5, y: 5 } }, 60, 30)).toEqual([]);
  });

  it("compares the design with a preset's label size", () => {
    const preset = { ...SHEET, presetId: 'a4-3x7-63x38' };
    const overflow = notices(preset, 70, 40)[0];
    expect(overflow!.id).toBe('preset-overflow');
    expect(overflow!.actions[0]!.patch).toEqual({ presetId: null });
    expect(notices(preset, 60, 30)[0]!.id).toBe('preset-underfill');
    expect(notices(preset, 63.5, 38.1)).toEqual([]);
  });

  it('only offers cut lines for crowded crop marks on a preset', () => {
    const crop = notices({ ...SHEET, presetId: 'a4-3x7-63x38', cropMarks: true }, 63.5, 38.1).find(
      (notice) => notice.id === 'crop-overlap',
    );
    expect(crop!.actions.map((action) => action.label)).toEqual(['Use cut lines instead']);
  });

  it('only counts bleed against the page while crop marks are on', () => {
    const bleed: SheetConfig = {
      ...SHEET,
      marginMm: { top: 5, right: 5, bottom: 5, left: 5 },
      bleedMm: 3,
    };
    expect(notices(bleed, 196, 283)).toEqual([]);
    expect(notices(bleed, 250, 100)[0]!.detail).not.toContain('bleed');

    const [on] = notices({ ...bleed, cropMarks: true }, 196, 283);
    expect(on!.id).toBe('fit');
    expect(on!.detail).toContain('plus 3 mm bleed');
    expect(on!.actions.map((action) => action.label)).toContain('Remove bleed');
  });

  it('says where printing starts and offers to start at the first label', () => {
    const start = notices({ ...SHEET, startSlot: 3 }, 60, 30).find(
      (notice) => notice.id === 'start-slot',
    );
    expect(start).toMatchObject({
      tone: 'info',
      title: 'Printing starts at label 4',
      detail: 'The first 3 labels on page 1 stay blank for a partly used sheet.',
      actions: [{ label: 'Start at label 1', patch: { startSlot: 0 } }],
    });
    expect(
      notices({ ...SHEET, startSlot: 1 }, 60, 30).find((notice) => notice.id === 'start-slot')
        ?.detail,
    ).toBe('The first label on page 1 stays blank for a partly used sheet.');
  });

  it('warns when the printer nudge pushes designs off the paper', () => {
    const tight: SheetConfig = {
      ...SHEET,
      marginMm: { top: 2, right: 2, bottom: 2, left: 2 },
    };
    const [clip] = notices({ ...tight, printOffsetMm: { x: -4, y: 0 } }, 60, 30);
    expect(clip!.id).toBe('offset-clip');
    expect(clip!.tone).toBe('warning');
    expect(clip!.detail).toContain('4 mm left');
    expect(clip!.actions).toEqual([
      { label: 'Remove nudge', patch: { printOffsetMm: { x: 0, y: 0 } } },
    ]);
    expect(notices({ ...tight, printOffsetMm: { x: 1.5, y: -1.5 } }, 60, 30)).toEqual([]);
  });

  it('reports mixed sizes and unbound products', () => {
    const ids = notices(SHEET, 60, 30, {
      mixedSizes: true,
      unboundCount: 2,
    }).map((notice) => notice.id);
    expect(ids).toEqual(['mixed', 'unbound']);
    const unbound = notices(SHEET, 60, 30, { unboundCount: 1 })[0];
    expect(unbound!.title).toBe('1 design has no product');
    expect(unbound!.tone).toBe('info');
  });
});

describe('SheetPage start slot picker', () => {
  const preset = getSheetPreset('a4-3x7-63x38');
  const sheet: SheetConfig = {
    ...SHEET,
    presetId: 'a4-3x7-63x38',
    cutLines: true,
    startSlot: 2,
    printOffsetMm: { x: 1, y: 0 },
  };
  const item = { data: design([]), product: null };
  const items = Array.from({ length: 3 }, () => item);
  const plan = planSheet(sheet, 60, 30, items.length, preset);
  const render = (page: number, onPickSlot?: (slot: number) => void) =>
    renderToStaticMarkup(
      createElement(SheetPage, {
        plan,
        sheet,
        items,
        page,
        zoom: 0.5,
        resolveItem: (entry) =>
          resolveLabel(entry.data, entry.product, {
            settings: DEFAULT_SETTINGS,
          }),
        onPickSlot,
      }),
    );

  it('hatches the skipped slots and offers every slot of page one as a start', () => {
    const html = render(0, () => {});
    expect(html.match(/class="sheet-page__skip"/g)).toHaveLength(2);
    expect(html.match(/class="sheet-page__pick"/g)).toHaveLength(21);
    expect(html).toContain('role="group"');
    expect(html).toMatch(/tabindex="0"[^>]*aria-label="Start at label 3"[^>]*aria-pressed="true"/);
    expect(html.match(/tabindex="0"/g)).toHaveLength(1);
  });

  it('stays a static picture without a picker or on later pages', () => {
    const still = render(0);
    expect(still).toContain('role="img"');
    expect(still).not.toContain('sheet-page__pick');
    expect(still.match(/class="sheet-page__skip"/g)).toHaveLength(2);
    expect(render(1, () => {})).not.toContain('sheet-page__pick');
  });

  it('puts nothing clickable over the placed designs outside pick mode', () => {
    const still = render(0);
    expect(still.match(/class="sheet-page__cell"/g)).toHaveLength(3);
    expect(still).not.toContain('<button');
    expect(still).not.toContain('sheet-page__picker');
  });
});

describe('SheetPreview toolbar', () => {
  function labelNode(id: string, selected = false): LabelNodeShape {
    return {
      id,
      type: 'label',
      position: { x: 0, y: 0 },
      selected,
      data: { ...design([]), name: `Design ${id}` },
    };
  }

  function renderPreview(
    sheet: Partial<SheetConfig>,
    nodes: LabelNodeShape[] = [labelNode('a'), labelNode('b')],
  ): string {
    const base = useProjectStore.getState();
    hoisted.state = {
      ...base,
      nodes,
      products: {},
      productOrder: [],
      sheet: { ...SHEET, ...sheet },
    };
    return renderToStaticMarkup(createElement(SheetPreview));
  }

  /** The `<input …>` tag carrying an aria-label. */
  const input = (html: string, label: string): string => {
    const match = new RegExp(`<input[^>]*aria-label="${label}"[^>]*>`).exec(html);
    expect(match, `no input labelled “${label}”`).not.toBeNull();
    return match![0];
  };

  const bounds = `min="${SHEET_SPACING_FIELD.min}" max="${SHEET_SPACING_FIELD.max}"`;

  it("edits all four margins of the auto grid with the dialog's bounds", () => {
    const html = renderPreview({
      marginMm: { top: 12, right: 7, bottom: 14, left: 9 },
    });
    expect(html).toContain('aria-label="Page margins in millimeters"');
    const values = { Top: 12, Right: 7, Bottom: 14, Left: 9 };
    for (const [side, value] of Object.entries(values)) {
      const field = input(html, `${side} margin in millimeters`);
      expect(field).toContain(bounds);
      expect(field).toContain('step="0.5"');
      expect(field).toContain(`value="${value}"`);
    }
  });

  it('types gaps into draft fields with the same bounds', () => {
    const html = renderPreview({ gutterMm: { x: 4, y: 6 } });
    const across = input(html, 'Horizontal gutter');
    expect(across).toContain(bounds);
    expect(across).toContain('value="4"');
    expect(input(html, 'Vertical gutter')).toContain('value="6"');
  });

  it('leaves margins and gaps to the label sheet while one is chosen', () => {
    const html = renderPreview({ presetId: 'a4-3x7-63x38' });
    expect(html).not.toContain('Page margins in millimeters');
    expect(html).not.toContain('Horizontal gutter');
  });

  it("gives the status bar's icon buttons the shared tooltip and keys", () => {
    const html = renderPreview({});
    const button = (label: string) => {
      const match = new RegExp(`<button[^>]*(?:aria-label|data-tip)="${label}"[^>]*>`).exec(html);
      expect(match, `no button “${label}”`).not.toBeNull();
      expect(match![0]).not.toContain('title=');
      return match![0];
    };
    expect(button('Previous page')).toContain(
      'data-tip="Previous page" data-tip-shortcut="Page Up" aria-keyshortcuts="PageUp"',
    );
    expect(button('Next page')).toContain(
      'data-tip="Next page" data-tip-shortcut="Page Down" aria-keyshortcuts="PageDown"',
    );
    expect(button('Zoom out')).toContain(
      'data-tip="Zoom out" data-tip-shortcut="−" aria-keyshortcuts="-"',
    );
    expect(button('Zoom in')).toContain(
      'data-tip="Zoom in" data-tip-shortcut="+" aria-keyshortcuts="Plus"',
    );
    expect(button('Fit page')).toContain('data-tip-shortcut="0"');
    expect(button('Actual size')).toContain('data-tip-shortcut="1"');
    expect(button('Portrait')).toContain('data-tip="Portrait"');
  });

  it('keeps Bleed beside the Crop marks toggle it belongs to', () => {
    const marks = (html: string) => {
      const start = html.indexOf('aria-label="Print marks"');
      return html.slice(start, html.indexOf('</div>', start));
    };
    const on = marks(renderPreview({ cropMarks: true, bleedMm: 2 }));
    expect(on.indexOf('Crop marks</button>')).toBeGreaterThan(-1);
    expect(on.indexOf('aria-label="Bleed in millimeters"')).toBeGreaterThan(
      on.indexOf('Crop marks</button>'),
    );
    expect(on.indexOf('aria-label="Bleed in millimeters"')).toBeLessThan(
      on.indexOf('Cut lines</button>'),
    );
    expect(input(on, 'Bleed in millimeters')).toContain('value="2"');
    const off = renderPreview({ cropMarks: false });
    expect(off).not.toContain('Bleed in millimeters');
    expect(off).not.toContain('<span>Bleed</span>');
  });

  it('says why a label sheet locks the orientation, once', () => {
    const html = renderPreview({ presetId: 'a4-3x7-63x38' });
    expect(html).toMatch(
      /<button[^>]*aria-label="Landscape"(?: tabindex="(?:0|-1)")? data-tip="Landscape — fixed by the label sheet"[^>]*disabled=""/,
    );
    const segment = /<div class="sheet-toolbar__segment"[^>]*>/.exec(html);
    expect(segment?.[0]).toContain('aria-label="Page orientation"');
    expect(segment?.[0]).not.toContain('title=');
  });
});

describe('SheetPreview caption and status bar', () => {
  const node = (id: string): LabelNodeShape => ({
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    data: { ...design([]), name: `Design ${id}` },
  });
  const render = (sheet: Partial<SheetConfig>) => {
    hoisted.state = {
      ...useProjectStore.getState(),
      nodes: [node('a'), node('b')],
      products: {},
      productOrder: [],
      sheet: { ...SHEET, copiesPerProduct: 20, ...sheet },
    };
    const html = renderToStaticMarkup(createElement(SheetPreview));
    return html.slice(html.indexOf('class="sheet-preview__caption"'));
  };

  it('gives the layout and page count of a sheet that fits', () => {
    const bar = render({});
    // Two designs, twenty copies of each.
    expect(bar).toContain('<strong>2 designs</strong><span>40 labels</span>');
    expect(bar).toContain('per page</span>');
    expect(bar).toContain('<span>2 pages</span>');
    expect(bar).toContain('aria-label="Go to page"');
    expect(bar).toContain('slots used');
    expect(bar).not.toContain('Doesn’t fit');
  });

  it('offers fit-width zoom, first and last pages and numeric jumps for large print runs', () => {
    const bar = render({
      copiesPerProduct: 999,
      marginMm: { top: 90, right: 60, bottom: 90, left: 60 },
    });
    expect(bar).toContain('data-tip="Fit width"');
    expect(bar).toContain('aria-label="First page"');
    expect(bar).toContain('aria-label="Last page"');
    expect(bar).toMatch(/<input[^>]+aria-label="Go to page"[^>]+type="number"/);
    expect(bar).not.toContain('<option');
  });

  it("claims neither for a sheet whose designs don't fit", () => {
    const bar = render({
      marginMm: { ...SHEET.marginMm, top: 280 },
    });
    expect(bar).toContain('<span class="sheet-statusbar__nofit">Doesn’t fit the page</span>');
    expect(bar).not.toContain('per page');
    expect(bar).not.toContain('slots used');
    expect(bar).not.toMatch(/\d pages?</);
    expect(bar).not.toContain('aria-label="Go to page"');
    expect(bar).toContain('<span class="sheet-statusbar__page-label">Page 1 of 1</span>');
  });
});

describe('sheet scope options', () => {
  it('names the choices like the export dialog and counts the selection', () => {
    expect(sheetScopeOptions(3)).toEqual([
      { value: 'all', label: 'Everything on canvas', disabled: false },
      {
        value: 'selected',
        label: 'Selected designs (3)',
        disabled: false,
        title: undefined,
      },
      { value: 'run', label: 'One design × every product', disabled: false },
    ]);
  });

  it('disables “Selected” with a reason while nothing is selected', () => {
    expect(sheetScopeOptions(0)[1]).toEqual({
      value: 'selected',
      label: 'Selected designs',
      disabled: true,
      title: 'Select designs on the canvas first',
    });
  });
});

describe('SheetPreview scope picker', () => {
  const node = (id: string, selected: boolean): LabelNodeShape => ({
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    selected,
    data: { ...design([]), name: `Design ${id}` },
  });
  const render = (nodes: LabelNodeShape[]) => {
    hoisted.state = {
      ...useProjectStore.getState(),
      nodes,
      products: {},
      productOrder: [],
      sheet: SHEET,
    };
    return renderToStaticMarkup(createElement(SheetPreview));
  };

  it("offers the dialog's choices with the selected count", () => {
    const html = render([node('a', true), node('b', true), node('c', false)]);
    expect(html).toContain('<option value="all" selected="">Everything on canvas</option>');
    expect(html).toContain('<option value="selected">Selected designs (2)</option>');
    expect(html).toContain('<option value="run">One design × every product</option>');
  });

  it('disables “Selected” while nothing is selected', () => {
    const html = render([node('a', false)]);
    expect(html).toContain(
      '<option value="selected" disabled="" title="Select designs on the canvas first">Selected designs</option>',
    );
  });
});

describe('SheetPreview choose label button', () => {
  const button = (html: string): string => {
    const match = /<button[^>]*>(?:(?!<\/button>).)*Choose label<\/button>/.exec(html);
    expect(match, 'no Choose label button').not.toBeNull();
    return match![0];
  };
  const render = (sheet: SheetConfig, widthMm = 60) => {
    hoisted.state = {
      ...useProjectStore.getState(),
      nodes: [
        {
          id: 'a',
          type: 'label',
          position: { x: 0, y: 0 },
          data: {
            ...design([]),
            size: { widthMm, heightMm: 30, sizeId: null },
          },
        },
      ],
      products: {},
      productOrder: [],
      sheet,
    };
    return renderToStaticMarkup(createElement(SheetPreview));
  };

  it('describes the pick while it is available', () => {
    const pick = button(render(SHEET));
    expect(pick).not.toContain('disabled');
    expect(pick).toContain('title="Click a label on page 1 to start printing there"');
  });

  it('says why it is unavailable', () => {
    const pick = button(render(SHEET, 400));
    expect(pick).toContain('disabled');
    expect(pick).toContain('title="The design doesn’t fit on the page yet — fix that first"');
  });
});

describe('sheetPresetPatch', () => {
  it("brings a preset's orientation along, as the export dialog does", () => {
    const landscape = getSheetPreset('a4-3x2-a7');
    expect(landscape?.orientation).toBe('landscape');
    expect(sheetPresetPatch('a4-3x2-a7')).toEqual({
      presetId: 'a4-3x2-a7',
      orientation: 'landscape',
    });
    expect(sheetPresetPatch('a4-3x7-63x38')).toEqual({
      presetId: 'a4-3x7-63x38',
      orientation: 'portrait',
    });
  });

  it('returns to the auto grid and ignores an unknown sheet', () => {
    expect(sheetPresetPatch('')).toEqual({ presetId: null });
    expect(sheetPresetPatch('no-such-sheet')).toBeNull();
  });
});
