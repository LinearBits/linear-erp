import { expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ listEntities: vi.fn() }));
vi.mock('@erp-platform/api/client', () => mocks);

import { loadBins } from './useBins';

it('names a variant’s own bin first, then its product’s', async () => {
  mocks.listEntities.mockResolvedValue({
    items: [
      { id: '1', product_id: 'p1', bin_location: 'A-3' },
      { id: '2', product_id: 'p1', product_variant_id: 'v1', bin_location: 'B-1' },
      { id: '3', product_id: 'p1', product_variant_id: 'v2', bin_location: null },
    ],
    hasMore: false,
  });
  const binOf = await loadBins('main', ['p1', 'p1', 'p2'], new AbortController().signal);
  expect(mocks.listEntities).toHaveBeenCalledTimes(1);
  expect(mocks.listEntities.mock.calls[0]?.[1]).toMatchObject({
    filter: { warehouse_id: 'main', product_id: { $in: ['p1', 'p2'] } },
  });
  expect(binOf('p1')).toBe('A-3');
  expect(binOf('p1', 'v1')).toBe('B-1');
  expect(binOf('p1', 'v2')).toBe('A-3');
  expect(binOf('p2')).toBe('');
});
