/**
 * @vitest-environment happy-dom
 */
import { cleanup, renderHook, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineEntitySurface } from '@linearbits/sdk';
import { listEntities, type EntityListParams, type EntityPage } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { useSurfaceCounts } from './entityCounts';

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(),
}));

const TABS = ['pending', 'confirmed', 'processing', 'invoiced'];
const orders = defineEntitySurface({
  id: 'orders',
  entity: 'SalesOrder',
  title: 'Orders',
  noun: 'Order',
  resource: 'sales_orders',
  statusTabs: TABS,
  searchFields: ['order_number'],
  fields: [
    { key: 'order_number', label: 'Number', type: 'text', column: true },
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      options: TABS.map((value) => ({ value, label: value })),
    },
  ],
});

/** What the server holds: rows per stored status value. */
let stored: Record<string, number> = {};
let grouped: 'served' | 'forbidden' | 'partial' = 'served';

const page = (total: number, extra: Partial<EntityPage> = {}): EntityPage => ({
  items: [],
  total,
  page: 1,
  size: 1,
  hasMore: false,
  ...extra,
});

function serve(_entity: string, params: EntityListParams = {}): Promise<EntityPage> {
  const all = Object.values(stored).reduce((sum, n) => sum + n, 0);
  if (params.groupBy) {
    if (grouped === 'forbidden') {
      return Promise.reject(new ErpApiError('group_by field is not available', 403));
    }
    return Promise.resolve(page(all, grouped === 'partial' ? {} : { groupCounts: stored }));
  }
  const status = params.filter?.['status'];
  return Promise.resolve(page(typeof status === 'string' ? (stored[status] ?? 0) : all));
}

const read = async (filters?: Record<string, unknown>) => {
  const { result } = renderHook(() => useSurfaceCounts(orders, { q: 'so-1', filters }));
  await waitFor(() => expect(result.current.data ?? result.current.error).toBeTruthy());
  return {
    total: result.current.data?.total,
    counts: result.current.data?.statuses.map((s) => s.count),
    error: result.current.error,
    requests: vi.mocked(listEntities).mock.calls.length,
  };
};

beforeEach(() => {
  resetErpResourcesForTests();
  stored = { pending: 3, confirmed: 2, invoiced: 1, voided: 7, Ungrouped: 4 };
  grouped = 'served';
  vi.mocked(listEntities).mockReset().mockImplementation(serve);
});
afterEach(cleanup);

describe('useSurfaceCounts', () => {
  it('reads the total and every tab in one grouped request', async () => {
    await expect(read({ customer_id: 'c1' })).resolves.toMatchObject({
      total: 17,
      counts: [3, 2, 0, 1],
      requests: 1,
    });
    expect(listEntities).toHaveBeenCalledWith(
      'SalesOrder',
      expect.objectContaining({
        groupBy: 'status',
        filter: { customer_id: 'c1' },
        q: 'so-1',
        searchFields: ['order_number'],
      }),
    );
  });

  it.each(['forbidden', 'partial'] as const)(
    'counts each tab on its own when the grouped answer is %s',
    async (answer) => {
      grouped = answer;
      await expect(read()).resolves.toMatchObject({
        total: 17,
        counts: [3, 2, 0, 1],
        requests: 6,
      });
    },
  );

  it('counts each tab on its own when a stored value differs from a tab by letter case', async () => {
    stored = { pending: 3, Confirmed: 5 };
    await expect(read()).resolves.toMatchObject({ total: 8, counts: [3, 0, 0, 0], requests: 6 });
  });

  it('asks for the total alone when the list is already on one status', async () => {
    await expect(read({ status: 'confirmed' })).resolves.toMatchObject({
      total: 2,
      counts: [0, 2, 0, 0],
      requests: 1,
    });
  });

  it('reports a failed count instead of asking again per tab', async () => {
    vi.mocked(listEntities).mockRejectedValue(new ErpApiError('down', 500));
    const answer = await read();
    expect(answer.error).toBeTruthy();
    expect(answer.requests).toBe(1);
  });
});
