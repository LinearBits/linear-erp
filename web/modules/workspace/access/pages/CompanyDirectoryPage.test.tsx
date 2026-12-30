import { expect, it, vi } from 'vitest';
import { listEntities } from '@erp-platform/api/client';
import { loadCompanies } from './CompanyDirectoryPage';

vi.mock('@erp-platform/api/client', async (original) => ({
  ...(await original<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(),
}));

it('loads companies on subsequent pages and marks an interrupted read as partial', async () => {
  const first = Array.from({ length: 200 }, (_, i) => ({ id: `c-${i}` }));
  const signal = new AbortController().signal;
  vi.mocked(listEntities)
    .mockResolvedValueOnce({ items: first, total: 201, hasMore: true })
    .mockResolvedValueOnce({ items: [{ id: 'c-200' }], total: 201, hasMore: false });
  const complete = await loadCompanies(signal);
  expect(complete.items).toHaveLength(201);
  expect(complete.truncated).toBe(false);
  expect(listEntities).toHaveBeenLastCalledWith(
    'Company',
    expect.objectContaining({ page: 2, size: 200, signal }),
  );
  vi.mocked(listEntities)
    .mockResolvedValueOnce({ items: first, total: 201, hasMore: true })
    .mockResolvedValueOnce({ items: [], total: 201, hasMore: false });
  const partial = await loadCompanies(signal);
  expect(partial.items).toHaveLength(200);
  expect(partial.truncated).toBe(true);
});
