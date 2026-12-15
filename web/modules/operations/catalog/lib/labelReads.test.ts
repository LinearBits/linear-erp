import { afterEach, describe, expect, it, vi } from 'vitest';

const listEntities = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ listEntities }));

import { loadLabelItems } from './labelReads';

afterEach(() => listEntities.mockReset());

describe('label rows', () => {
  it('reads every variant of the styles picked, past the first page', async () => {
    const variant = (i: number) => ({ id: `v${i}`, product_id: 'p1', name: `Shirt - ${i}` });
    listEntities
      .mockResolvedValueOnce({ items: [{ id: 'p1', name: 'Shirt', product_type: 'variant' }] })
      .mockResolvedValueOnce({
        items: Array.from({ length: 200 }, (_, i) => variant(i)),
        total: 201,
      })
      .mockResolvedValueOnce({ items: [variant(200)], total: 201 });
    const items = await loadLabelItems(['p1'], []);
    expect(items).toHaveLength(201);
    expect(items.at(-1)?.key).toBe('variant:v200');
    expect(listEntities).toHaveBeenLastCalledWith(
      'ProductVariant',
      expect.objectContaining({
        page: 2,
        filter: { product_id: { $in: ['p1'] }, is_active: true },
      }),
    );
  });

  it('gives a product with variants a label per variant whatever its type, and one label when it has none', async () => {
    listEntities
      .mockResolvedValueOnce({
        items: [
          { id: 'p-std', name: 'Mug', product_type: 'standard', price: 8 },
          { id: 'p-plain', name: 'Spoon', product_type: 'standard', price: 2 },
        ],
      })
      .mockResolvedValueOnce({
        items: [
          { id: 'v-red', product_id: 'p-std', name: 'Mug - Red', pricing_mode: '' },
          {
            id: 'v-big',
            product_id: 'p-std',
            name: 'Mug - Big',
            pricing_mode: 'extra',
            price_extra: 3,
          },
        ],
        total: 2,
      });
    const items = await loadLabelItems(['p-std', 'p-plain'], []);
    expect(items.map((i) => [i.key, i.price])).toEqual([
      ['variant:v-red', 8],
      ['variant:v-big', 11],
      ['product:p-plain', 2],
    ]);
    expect(listEntities).toHaveBeenNthCalledWith(
      2,
      'ProductVariant',
      expect.objectContaining({
        filter: { product_id: { $in: ['p-std', 'p-plain'] }, is_active: true },
      }),
    );
  });
});
