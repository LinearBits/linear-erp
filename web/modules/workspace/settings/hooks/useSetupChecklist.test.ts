import { afterEach, expect, it, vi } from 'vitest';
import { listEntities } from '@erp-platform/api/client';
import { hasPostedOpeningStock } from './useSetupChecklist';
vi.mock('@erp-platform/api/client', async (original) => ({
  ...(await original<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(),
}));
afterEach(() => vi.resetAllMocks());
it('finds an opening adjustment on a later posted page without querying its unindexed type', async () => {
  const list = vi.mocked(listEntities);
  const page = {
    page: 1,
    size: 1,
    total: 2,
    hasMore: true,
    items: [{ id: 'a', adjustment_type: 'count' }],
  };
  list
    .mockResolvedValueOnce(page)
    .mockResolvedValueOnce({
      ...page,
      page: 2,
      hasMore: false,
      items: [{ id: 'b', adjustment_type: 'opening' }],
    });
  expect(await hasPostedOpeningStock(new AbortController().signal)).toBe(1);
  expect(list.mock.calls.map(([, args]) => [args?.page, args?.filter])).toEqual([
    [1, { status: 'posted' }],
    [2, { status: 'posted' }],
  ]);
  list.mockResolvedValueOnce({ ...page, hasMore: false });
  await expect(hasPostedOpeningStock(new AbortController().signal)).rejects.toThrow('completely');
});
