import { beforeEach, expect, it, vi } from 'vitest';
import { listEntities } from '@erp-platform/api/client';
import { loadStageCounts } from './data';

vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn() }));
const read = vi.mocked(listEntities);
const page = { page: 1, size: 100, items: [], hasMore: false };

beforeEach(() => {
  read.mockReset();
});

it('counts all stages in one request and leaves absent stages at zero', async () => {
  const signal = new AbortController().signal;
  read.mockResolvedValueOnce({
    ...page,
    total: 10,
    groupCounts: { applied: 7, hired: 1, other: 2 },
  });
  expect(await loadStageCounts(signal)).toEqual({
    applied: 7,
    hired: 1,
    screening: 0,
    interview: 0,
    offer: 0,
    rejected: 0,
  });
  expect(read).toHaveBeenCalledTimes(1);
  expect(read).toHaveBeenCalledWith(
    'JobApplication',
    expect.objectContaining({ groupBy: 'status', signal }),
  );
});

it('uses exact filters when the grouped answer is incomplete', async () => {
  read.mockImplementation(async (_, params) =>
    params?.groupBy
      ? { ...page, total: 18, groupCounts: { applied: 8 } }
      : { ...page, total: params?.filter?.['status'] === 'applied' ? 8 : 2 },
  );
  expect(await loadStageCounts(new AbortController().signal)).toMatchObject({
    applied: 8,
    hired: 2,
  });
  expect(read).toHaveBeenCalledTimes(7);
});
