import { afterEach, describe, expect, it, vi } from 'vitest';
import { buildMatrixRows } from './matrix';
import { stockLevelsOf } from './stockReads';

const listEntities = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ listEntities }));
afterEach(() => listEntities.mockReset());

const products = [{ id: 'a' }, { id: 'b' }, { id: 'c' }];
const levels = [
  { id: '1', product_id: 'a', warehouse_id: 'w', product_variant_id: 'v1', quantity_on_hand: 2 },
  { id: '2', product_id: 'a', warehouse_id: 'w', product_variant_id: 'v2', quantity_on_hand: 1 },
  { id: '3', product_id: 'b', warehouse_id: 'w', quantity_on_hand: 0 },
];

async function readRows() {
  const signal = new AbortController().signal;
  const read = await stockLevelsOf(
    products.map((p) => p.id),
    signal,
  );
  expect(listEntities).toHaveBeenCalledWith(
    'StockLevel',
    expect.objectContaining({
      signal,
      sort: 'product_id',
      fields: expect.arrayContaining(['warehouse_id', 'product_variant_id']),
    }),
  );
  return buildMatrixRows(products, read.items, read.covered);
}

describe('inventory matrix coverage', () => {
  it('sums variants and distinguishes a complete zero from an absent product', async () => {
    listEntities.mockResolvedValueOnce({ items: levels, hasMore: false });
    const rows = await readRows();
    expect(rows.map((r) => [r.complete, r.total])).toEqual([
      [true, 3],
      [true, 0],
      [true, 0],
    ]);
    expect(rows[1]?.cells.get('w')).toBe(0);
    expect(rows[2]?.cells.has('w')).toBe(false);
  });
  it('keeps the final product and missing products unknown on a split page', async () => {
    listEntities
      .mockResolvedValueOnce({ items: levels, hasMore: true })
      .mockResolvedValue({ items: [levels[2]], hasMore: true });
    const rows = await readRows();
    expect(listEntities).toHaveBeenCalledTimes(5);
    expect(rows.map((r) => r.complete)).toEqual([true, false, false]);
  });
  it('does not turn an empty page with further results into zero stock', async () => {
    listEntities.mockResolvedValueOnce({ items: [], hasMore: true });
    const rows = await readRows();
    expect(rows.every((r) => !r.complete)).toBe(true);
    expect(listEntities).toHaveBeenCalledTimes(1);
  });
});
