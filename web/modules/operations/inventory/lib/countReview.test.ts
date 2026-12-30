import { describe, expect, it } from 'vitest';
import {
  reviewRows,
  toReviewLine,
  unitWords,
  varianceTotals,
  weightOf,
  type ReviewLine,
} from './countReview';

const line = (patch: Partial<ReviewLine>): ReviewLine => ({
  id: 'l1',
  name: 'Widget',
  variant: '',
  sku: '',
  expected: 10,
  counted: 10,
  variance: 0,
  cost: 0,
  added: false,
  units: [],
  ...patch,
});

describe('count review lines', () => {
  it('isolates shortages, surpluses, uncounted items and serial changes even with zero net variance', () => {
    const rows = [
      line({ id: 's', variance: -1, sku: 'A-01' }),
      line({ id: 'o', variance: 2 }),
      line({ id: 'u', counted: null, variance: null }),
      line({ id: 't', units: ['Missing: S-12', 'Found: S-14'] }),
    ];
    expect(reviewRows(rows, 'short', '', undefined, false).map((row) => row.id)).toEqual(['s']);
    expect(reviewRows(rows, 'over', '', undefined, false).map((row) => row.id)).toEqual(['o']);
    expect(reviewRows(rows, 'uncounted', '', undefined, false).map((row) => row.id)).toEqual(['u']);
    expect(reviewRows(rows, 'differences', 's-14', undefined, false).map((row) => row.id)).toEqual([
      't',
    ]);
    expect(reviewRows(rows, 'units', '', undefined, false).map((row) => row.id)).toEqual(['t']);
  });

  it('redacts book values, costs, added status and serial differences in blind views', () => {
    const rows = [
      line({ sku: 'A-01', cost: 99, added: true, variance: 2, units: ['Missing: S-12'] }),
    ];
    expect(reviewRows(rows, '', 'S-12', undefined, true)).toEqual([]);
    expect(reviewRows(rows, '', 'A-01', undefined, true)[0]).toMatchObject({
      expected: null,
      variance: null,
      counted: 10,
      cost: 0,
      added: false,
      units: [],
    });
  });

  it('preserves a variant cost of zero and does not infer a variance on an uncounted line', () => {
    const r = toReviewLine(
      { id: 'i1', expected_quantity: 5, counted_quantity: null, variance: 0 },
      { id: 'p1', cost_price: 4 },
      { id: 'v1', cost_price: 0 },
    );
    expect(r).toMatchObject({ cost: 0, variance: null, expected: 5, counted: null });
  });

  it('names a line from its product and variant, preferring the variant SKU and cost', () => {
    const row = { id: 'i1', expected_quantity: 5, counted_quantity: 3, variance: -2 };
    const product = { id: 'p1', name: 'Widget', sku: 'W', cost_price: 4 };
    const variant = { id: 'v1', name: 'Widget - Blue', sku: 'W-B', cost_price: 6 };
    expect(toReviewLine(row, product, variant)).toEqual({
      id: 'i1',
      name: 'Widget',
      variant: 'Blue',
      sku: 'W-B',
      expected: 5,
      counted: 3,
      variance: -2,
      cost: 6,
      added: false,
      units: [],
    });
  });

  it('falls back to the product and reads a line without books as blind', () => {
    const row = { id: 'i2', counted_quantity: 7 };
    const result = toReviewLine(
      row,
      { id: 'p1', name: 'Gadget', sku: 'G', cost_price: 2 },
      undefined,
    );
    expect(result).toMatchObject({
      variant: '',
      sku: 'G',
      cost: 2,
      expected: null,
      variance: null,
    });
    expect(toReviewLine(row, undefined, undefined).name).toBe('Product unavailable');
  });

  it('keeps a variant name that does not repeat the product', () => {
    const row = { id: 'i3', expected_quantity: 1, counted_quantity: 1, variance: 0 };
    expect(toReviewLine(row, { id: 'p', name: 'Mug' }, { id: 'v', name: 'Large' }).variant).toBe(
      'Large',
    );
  });

  it('tells a line nobody counted from one counted as none', () => {
    const none = { id: 'i4', expected_quantity: 3, counted_quantity: 0, variance: -3 };
    expect(toReviewLine(none, undefined, undefined).counted).toBe(0);
    expect(
      toReviewLine({ id: 'i5', counted_quantity: null, added: false }, undefined, undefined)
        .counted,
    ).toBeNull();
  });

  it('says which serial numbers and batches make a difference', () => {
    expect(
      unitWords({
        serials_missing: ['S1', 'S2'],
        serials_found: ['S9'],
        batches: [
          { batch_number: 'B1', quantity: -2 },
          { batch_number: 'B2', quantity: 1.5 },
        ],
      }),
    ).toEqual(['Missing: S1, S2', 'Found: S9', 'Batch B1: −2', 'Batch B2: +1.5']);
    expect(unitWords(null)).toEqual([]);
  });

  it('weighs a difference by its cost, or by units without one', () => {
    expect(weightOf(line({ variance: -3, cost: 5 }))).toBe(15);
    expect(weightOf(line({ variance: 4, cost: 0 }))).toBe(4);
    expect(weightOf(line({ variance: null }))).toBe(0);
  });

  it('totals units over and short and the net value at cost', () => {
    expect(
      varianceTotals([
        line({ variance: 2, cost: 3 }),
        line({ variance: -5, cost: 1 }),
        line({ variance: null }),
      ]),
    ).toEqual({ over: 2, short: 5, value: 1 });
  });
});
