import { describe, expect, it } from 'vitest';
import { toReviewLine, varianceTotals, weightOf, type ReviewLine } from './countReview';

const line = (patch: Partial<ReviewLine>): ReviewLine => ({
  id: 'l1',
  name: 'Widget',
  variant: '',
  sku: '',
  expected: 10,
  counted: 10,
  variance: 0,
  cost: 0,
  ...patch,
});

describe('count review lines', () => {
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
