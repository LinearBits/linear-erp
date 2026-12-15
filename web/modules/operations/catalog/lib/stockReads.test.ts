import { afterEach, describe, expect, it, vi } from 'vitest';

const listEntities = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ listEntities }));

import { onHandOfRead, stockLevelsOf } from './stockReads';

afterEach(() => listEntities.mockReset());

const level = (product: string, quantity = 1) => ({
  product_id: product,
  quantity_on_hand: quantity,
});

describe('catalog stock reads', () => {
  it('counts every product when the rows run out', async () => {
    listEntities.mockResolvedValueOnce({ items: [level('a', 3), level('a', 2)], hasMore: false });
    const read = await stockLevelsOf(['a', 'b'], new AbortController().signal);
    expect(read.complete).toBe(true);
    expect(onHandOfRead(['a', 'b'], read)).toEqual(
      new Map([
        ['a', 5],
        ['b', 0],
      ]),
    );
    expect(listEntities).toHaveBeenCalledWith(
      'StockLevel',
      expect.objectContaining({ sort: 'product_id' }),
    );
  });

  it('leaves products the capped read did not wholly reach unknown, not out of stock', async () => {
    const page = (product: string) => ({
      items: Array.from({ length: 200 }, () => level(product)),
      hasMore: true,
    });
    listEntities
      .mockResolvedValueOnce(page('a'))
      .mockResolvedValueOnce(page('b'))
      .mockResolvedValueOnce(page('b'))
      .mockResolvedValueOnce(page('c'))
      .mockResolvedValueOnce(page('c'));
    const read = await stockLevelsOf(['a', 'b', 'c', 'd'], new AbortController().signal);
    expect(read.complete).toBe(false);
    expect(listEntities).toHaveBeenCalledTimes(5);
    expect(onHandOfRead(['a', 'b', 'c', 'd'], read)).toEqual(
      new Map<string, number | null>([
        ['a', 200],
        ['b', 400],
        ['c', null],
        ['d', null],
      ]),
    );
  });
});
