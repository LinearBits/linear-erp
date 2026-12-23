import { describe, expect, it, vi } from 'vitest';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));

import { blankPart, partDrafts, partProblem, supplyText, type ProductSupply } from './productParts';

const part = (productId: string, quantity = '1', variantId = '') => ({
  ...blankPart(),
  productId,
  quantity,
  variantId,
});
const inSizes = (id: string) => id === 'shirt';

describe('partProblem', () => {
  it('asks for the item, its size, one line per item, and an amount', () => {
    expect(partProblem([part('')], inSizes)?.field).toBe('item');
    expect(partProblem([part('shirt')], inSizes)?.message).toMatch(/size or colour/);
    expect(partProblem([part('tea'), part('tea', '2')], inSizes)?.message).toMatch(/already/);
    expect(partProblem([part('tea', '0')], inSizes)?.field).toBe('quantity');
    expect(partProblem([part('tea', 'x')], inSizes)?.field).toBe('quantity');
  });

  it('takes two sizes of one item and a part of a unit', () => {
    const parts = [part('shirt', '1', 's'), part('shirt', '1', 'l'), part('honey', '0.25')];
    expect(partProblem(parts, inSizes)).toBeNull();
  });
});

it('edits the saved parts under keys of their own', () => {
  const saved = {
    product_id: 'tea',
    variant_id: '',
    name: 'Tea',
    sku: '',
    unit_of_measure: '',
    quantity: 2.5,
    tracks_batches: false,
    tracks_serials: false,
    problem: '',
  };
  const [first, second] = partDrafts({ variant_id: '', components: [saved, saved] });
  expect(first).toMatchObject({ productId: 'tea', quantity: '2.5' });
  expect(first?.key).not.toBe(second?.key);
});

it('says how many the parts are enough for, and what runs out', () => {
  const supply: ProductSupply = {
    product_id: 'box',
    variant_id: '',
    warehouse_id: 'w',
    warehouse_name: 'Shop',
    available: 5,
    limited_by: 'Tea',
    problem: '',
  };
  expect(supplyText(supply, true)).toBe('5 can be sold, then Tea runs out');
  expect(supplyText({ ...supply, available: 17.5 }, true)).toBe(
    '17 can be sold, then Tea runs out',
  );
  expect(supplyText({ ...supply, available: 17.5 }, false)).toBe(
    '17.5 can be made, then Tea runs out',
  );
  expect(supplyText({ ...supply, available: 0 }, false)).toBe('None: there is not enough Tea');
  expect(supplyText({ ...supply, available: 0, problem: 'Tea is archived' }, true)).toBe(
    'None: Tea is archived',
  );
  expect(
    supplyText({ ...supply, available: 0, limited_by: '', problem: 'has no parts yet' }, true),
  ).toBe('None: it has no parts yet');
});
