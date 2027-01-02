import { expect, it, vi } from 'vitest';
import type { EntityListParams } from '@erp-platform/api/client';
import { loadSubscriptions } from './subscriptionsData';

const listEntities = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ listEntities }));

it('loads beyond the first page and filters cancellations by their cancellation date', async () => {
  listEntities.mockImplementation(async (_entity: string, params: EntityListParams) => {
    if (params.groupBy === 'status')
      return { items: [], total: 202, groupCounts: { active: 200, overdue: 1, paused: 1 } };
    const { page = 1, size = 1, filter } = params;
    const status = filter?.['status'];
    const hasWindow = Boolean(filter?.['cancelled_at']);
    const total = size === 1 ? 1 : hasWindow || typeof status === 'object' ? 201 : 0;
    const count = Math.min(size, Math.max(0, total - (page - 1) * size));
    const items = Array.from({ length: count }, (_, i) => ({ id: `${page}-${i}` }));
    return { items, total, page, size };
  });
  const signal = new AbortController().signal;
  const result = await loadSubscriptions(signal, '2026-11-03');
  expect(result.counts).toEqual({ active: 200, overdue: 1, paused: 1, cancelled: 0, pending: 0 });
  expect(listEntities).toHaveBeenCalledTimes(6);
  expect(result.billing).toHaveLength(201);
  expect(result.cancelled).toHaveLength(201);
  expect(listEntities).toHaveBeenCalledWith(
    'CustomerSubscription',
    expect.objectContaining({
      filter: { status: 'cancelled', cancelled_at: { $gte: '2026-11-03' } },
      page: 2,
      countMode: 'pending',
      signal,
    }),
  );
});
