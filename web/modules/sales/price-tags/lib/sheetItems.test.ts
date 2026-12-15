import { describe, expect, it } from 'vitest';
import type { LabelNodeShape, Product, SheetConfig } from '../types';
import { getSheetPreset } from '../catalog/sheetPresets';
import { DEFAULT_SHEET } from '../store/defaults';
import {
  sheetConfigForFormat,
  sheetItemsOptionsForFormat,
} from '../components/export/exportDialogModel';
import { cellSlot, planSheet } from './sheetMath';
import { collectSheetItems, copiesFor, effectiveSheetScope, runBaseNode } from './sheetItems';

function node(id: string, productId: string | null, selected = false): LabelNodeShape {
  return {
    id,
    type: 'label',
    position: { x: 0, y: 0 },
    selected,
    data: {
      name: `Design ${id}`,
      templateId: null,
      size: { widthMm: 60, heightMm: 30, sizeId: null },
      productId,
      background: { fill: '#ffffff' },
      elements: [],
    },
  };
}

const PRODUCTS: Record<string, Product> = {
  milk: { id: 'milk', name: 'Milk', price: 3850, copies: 3 },
  salt: { id: 'salt', name: 'Salt', price: 900 },
  oil: { id: 'oil', name: 'Oil', price: 16499, copies: 1 },
};

function state(
  nodes: LabelNodeShape[],
  sheet: Partial<SheetConfig> = {},
  products: Record<string, Product> = PRODUCTS,
) {
  return {
    nodes,
    products,
    productOrder: Object.keys(products),
    sheet: { ...DEFAULT_SHEET, ...sheet },
  };
}

const names = (items: ReturnType<typeof collectSheetItems>['items']) =>
  items.map((item) => item.product?.name ?? item.data.name);

describe('collectSheetItems with print copies', () => {
  it("repeats each design by its product's own copies, in place", () => {
    const result = collectSheetItems(
      state([node('a', 'milk'), node('b', 'salt'), node('c', 'oil')]),
    );
    expect(names(result.items)).toEqual(['Milk', 'Milk', 'Milk', 'Salt', 'Oil']);
    expect(result.productsWithCopies).toBe(2);
    expect(result.designCount).toBe(3);
  });

  it('counts the designs apart from the copies that repeat them', () => {
    const all = state([node('a', 'milk'), node('b', 'salt')], {
      copiesPerProduct: 3,
    });
    expect(collectSheetItems(all)).toMatchObject({ designCount: 2 });
    expect(collectSheetItems(all).items).toHaveLength(6);
    // A run tiles one design per product.
    expect(collectSheetItems(all, 'run', 'a').designCount).toBe(3);
    const picked = state([node('a', 'milk', true), node('b', 'salt')], {
      copiesPerProduct: 3,
    });
    expect(collectSheetItems(picked, 'selected').designCount).toBe(1);
    expect(collectSheetItems(state([])).designCount).toBe(0);
  });

  it('replaces the sheet default rather than multiplying it', () => {
    const result = collectSheetItems(
      state([node('a', 'milk'), node('b', 'salt'), node('c', 'oil')], {
        copiesPerProduct: 4,
      }),
    );
    expect(names(result.items)).toEqual([
      ...Array(3).fill('Milk'),
      ...Array(4).fill('Salt'),
      'Oil',
    ]);
  });

  it('uses the default for designs without a product', () => {
    const result = collectSheetItems(
      state([node('a', null), node('b', 'milk')], { copiesPerProduct: 2 }),
    );
    expect(names(result.items)).toEqual(['Design a', 'Design a', 'Milk', 'Milk', 'Milk']);
  });

  it('honours copies for every product of a one-design run', () => {
    const result = collectSheetItems(
      state([node('base', null)], { copiesPerProduct: 2 }),
      'run',
      'base',
    );
    expect(names(result.items)).toEqual(['Milk', 'Milk', 'Milk', 'Salt', 'Salt', 'Oil']);
    expect(result.items.every((item) => item.data.name === 'Design base')).toBe(true);
  });

  it('honours copies for only the selected designs', () => {
    const result = collectSheetItems(
      state([node('a', 'milk', true), node('b', 'salt'), node('c', 'oil')]),
      'selected',
    );
    expect(names(result.items)).toEqual(['Milk', 'Milk', 'Milk']);
    expect(result.productsWithCopies).toBe(1);
  });

  it('counts a product bound to two designs once', () => {
    const result = collectSheetItems(state([node('a', 'milk'), node('b', 'milk')]));
    expect(result.items).toHaveLength(6);
    expect(result.productsWithCopies).toBe(1);
  });

  it('falls back to the default when a stored count is unusable', () => {
    const products: Record<string, Product> = {
      zero: { id: 'zero', name: 'Zero', price: 1, copies: 0 },
      half: { id: 'half', name: 'Half', price: 1, copies: 2.5 },
    };
    const result = collectSheetItems(
      state([node('a', 'zero'), node('b', 'half')], { copiesPerProduct: 2 }, products),
    );
    expect(names(result.items)).toEqual(['Zero', 'Zero', 'Half', 'Half']);
    expect(result.productsWithCopies).toBe(0);
  });

  it('ignores product copies when asked to, as a ZIP does', () => {
    const doc = state([node('a', 'milk'), node('b', 'salt')], {
      copiesPerProduct: 3,
    });
    const result = collectSheetItems(doc, 'all', null, {
      productCopies: false,
    });
    expect(names(result.items)).toEqual([...Array(3).fill('Milk'), ...Array(3).fill('Salt')]);
    expect(result.productsWithCopies).toBe(0);
  });
});

describe('export formats and print copies', () => {
  const doc = state([node('a', 'milk'), node('b', 'salt'), node('c', 'oil')], {
    copiesPerProduct: 2,
  });
  const collect = (format: 'sheet' | 'tags' | 'zip') =>
    collectSheetItems(
      { ...doc, sheet: sheetConfigForFormat(format, doc.sheet) },
      'all',
      null,
      sheetItemsOptionsForFormat(format),
    );

  it('tiles product copies on the sheet and the print-ready pages', () => {
    expect(collect('sheet').items).toHaveLength(3 + 2 + 1);
    expect(collect('tags').items).toHaveLength(3 + 2 + 1);
  });

  it('keeps one ZIP file per design', () => {
    expect(names(collect('zip').items)).toEqual(['Milk', 'Salt', 'Oil']);
  });

  it('counts sheet pages from the expanded tags', () => {
    const products: Record<string, Product> = {
      milk: { id: 'milk', name: 'Milk', price: 3850, copies: 40 },
    };
    const big = collectSheetItems(state([node('a', 'milk'), node('b', null)], {}, products));
    const plan = planSheet(DEFAULT_SHEET, big.labelWidthMm, big.labelHeightMm, big.items.length);
    expect(big.items).toHaveLength(41);
    expect(plan.pageCount).toBe(Math.ceil(41 / plan.grid.perPage));
    expect(plan.pageCount).toBeGreaterThan(1);
  });
});

describe('copiesFor', () => {
  it("prefers the product's own copies, else the clamped default", () => {
    expect(copiesFor(PRODUCTS.milk, 5)).toBe(3);
    expect(copiesFor(PRODUCTS.salt, 5)).toBe(5);
    expect(copiesFor(null, 0)).toBe(1);
    expect(copiesFor(undefined, 2.8)).toBe(2);
    expect(copiesFor({ copies: 5000 }, 2)).toBe(2);
  });
});

describe('effectiveSheetScope', () => {
  it('reads “Selected” as everything while nothing is selected', () => {
    const none = [node('a', 'milk'), node('b', 'salt')];
    const some = [node('a', 'milk'), node('b', 'salt', true)];
    expect(effectiveSheetScope('selected', none)).toBe('all');
    expect(effectiveSheetScope('selected', [])).toBe('all');
    expect(effectiveSheetScope('selected', some)).toBe('selected');
    expect(effectiveSheetScope('run', none)).toBe('run');
    expect(effectiveSheetScope('all', some)).toBe('all');
    // It is exactly what the sheet lays out.
    expect(names(collectSheetItems(state(none), 'selected').items)).toEqual(
      names(collectSheetItems(state(none), 'all').items),
    );
  });
});

describe('runBaseNode', () => {
  const nodes = [node('a', null), node('b', null, true), node('c', null)];
  const sheet: SheetConfig = { ...DEFAULT_SHEET };

  it('uses the chosen design while it is still on the canvas', () => {
    expect(runBaseNode(nodes, 'c')?.id).toBe('c');
  });

  it('falls back to the selection, then the first design, for a deleted choice', () => {
    expect(runBaseNode(nodes, 'deleted')?.id).toBe('b');
    expect(runBaseNode([node('a', null), node('c', null)], 'deleted')?.id).toBe('a');
    expect(runBaseNode([], 'deleted')).toBeUndefined();
  });

  it('is the design a run sheet tiles', () => {
    const { items } = collectSheetItems(
      { nodes, products: {}, productOrder: [], sheet },
      'run',
      'deleted',
    );
    expect(items.map((item) => item.data.name)).toEqual([runBaseNode(nodes, 'deleted')?.data.name]);
  });
});

describe('a run on a partly used label sheet', () => {
  const products: Record<string, Product> = Object.fromEntries(
    ['milk', 'rice', 'oil'].map((id) => [id, { id, name: id, price: 999 } as Product]),
  );
  const preset = getSheetPreset('a4-3x7-63x38');
  const sheet: SheetConfig = {
    ...DEFAULT_SHEET,
    presetId: 'a4-3x7-63x38',
    copiesPerProduct: 8,
    startSlot: 19,
    printOffsetMm: { x: 1, y: -0.5 },
  };
  const { items, labelWidthMm, labelHeightMm } = collectSheetItems(
    {
      nodes: [node('tag', null)],
      products,
      productOrder: ['milk', 'rice', 'oil'],
      sheet,
    },
    'run',
  );
  const plan = planSheet(sheet, labelWidthMm, labelHeightMm, items.length, preset);

  it('prints the first two copies in the last free slots of page one', () => {
    expect(items).toHaveLength(24);
    const pageOne = plan.cells.filter((cell) => cell.page === 0);
    expect(pageOne.map((cell) => cellSlot(plan.grid, cell))).toEqual([19, 20]);
    expect(pageOne.map((cell) => items[cell.index]!.product?.id)).toEqual(['milk', 'milk']);
  });

  it('carries the rest of the run across the following pages in order', () => {
    expect(plan.pageCount).toBe(3);
    const pageTwo = plan.cells.filter((cell) => cell.page === 1);
    expect(pageTwo).toHaveLength(21);
    expect(pageTwo[0]!.index).toBe(2);
    expect(items[pageTwo[6]!.index]!.product?.id).toBe('rice');
    expect(plan.cells).toHaveLength(24);
    expect(plan.cells[23]).toMatchObject({ page: 2, row: 0, column: 0 });
  });

  it('nudges every run cell by the printer offset', () => {
    const plain = planSheet(
      { ...sheet, printOffsetMm: { x: 0, y: 0 } },
      labelWidthMm,
      labelHeightMm,
      items.length,
      preset,
    );
    plan.cells.forEach((cell, index) => {
      expect(cell.xMm - plain.cells[index]!.xMm).toBeCloseTo(1, 9);
      expect(cell.yMm - plain.cells[index]!.yMm).toBeCloseTo(-0.5, 9);
    });
  });
});
