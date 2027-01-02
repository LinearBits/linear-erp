// @vitest-environment happy-dom
import { renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { listEntities } from '@erp-platform/api/client';
import { loadOrders, loadQuotations } from '../lib/overviewLoad';
import { useOverviewLoads } from './useOverviewLoads';

const mocks = vi.hoisted(() => ({
  granted: new Set<string>(),
  keys: [] as (string | null)[],
  readAt: new Map<string, number>(),
  refused: new Set<string>(),
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    mocks.keys.push(key);
    const refused = key !== null && mocks.refused.has(key);
    const updatedAt = key === null ? null : (mocks.readAt.get(key) ?? null);
    return {
      data: undefined,
      error: refused ? 'Forbidden' : null,
      errorStatus: refused ? 403 : null,
      loading: key !== null && updatedAt === null && !refused,
      reload: mocks.reload,
      updatedAt,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (permission: string) => mocks.granted.has(permission),
}));

beforeEach(() => {
  mocks.refused = new Set();
});

describe('useOverviewLoads', () => {
  it('reads only what the viewer may open, keyed by the window start', () => {
    mocks.granted = new Set(['quotations:view', 'invoices:view']);
    mocks.keys = [];
    const { result } = renderHook(() => useOverviewLoads('2026-09-04'));
    expect(result.current).toMatchObject({ quotesOn: true, ordersOn: false, invoicesOn: true });
    expect(mocks.keys).toEqual([
      'entity:Quotation:sales-overview:2026-09-04',
      null,
      'entity:Invoice:sales-overview:2026-09-04',
      null,
      'entity:Invoice:sales-overview-unpaid',
      null,
      'fn:getQuotationMetrics:sales-overview',
      null,
    ]);
  });

  it('requests the comparison only when it is enabled for an authorized viewer', () => {
    mocks.granted = new Set(['invoices:view']);
    mocks.keys = [];
    renderHook(() => useOverviewLoads('2026-09-04', 30));
    expect(mocks.keys).toContain('entity:Invoice:sales-overview-previous:2026-08-05:2026-09-04');
    mocks.granted.clear();
    mocks.keys = [];
    renderHook(() => useOverviewLoads('2026-09-04', 30));
    expect(mocks.keys).not.toContain(
      'entity:Invoice:sales-overview-previous:2026-08-05:2026-09-04',
    );
  });

  it('refreshes every read at once', () => {
    mocks.reload.mockClear();
    const { result } = renderHook(() => useOverviewLoads('2026-09-04'));
    result.current.refresh();
    expect(mocks.reload).toHaveBeenCalledTimes(7);
  });

  it('dates the page by the oldest document read the viewer sees, once all of them landed', () => {
    mocks.granted = new Set(['quotations:view', 'invoices:view']);
    mocks.readAt = new Map([
      ['entity:Quotation:sales-overview:2026-09-04', 300],
      ['entity:Invoice:sales-overview:2026-09-04', 200],
    ]);
    const { result, rerender } = renderHook(() => useOverviewLoads('2026-09-04'));
    expect(result.current.updatedAt).toBeNull();
    mocks.readAt.set('entity:Invoice:sales-overview-unpaid', 400);
    rerender();
    expect(result.current.updatedAt).toBe(200);
  });

  it.each([
    { grouped: true, requests: 2 },
    { grouped: false, requests: 5 },
  ])(
    "counts quotes and orders from the viewer's midnight on the first day (grouped: $grouped)",
    async ({ grouped, requests }) => {
      const read = vi.mocked(listEntities);
      read.mockReset();
      read.mockImplementation(async (_, params) => ({
        items: [],
        total: 0,
        page: 1,
        size: 1,
        hasMore: false,
        ...(params?.groupBy && grouped ? { groupCounts: {} } : {}),
      }));
      const signal = new AbortController().signal;
      await loadQuotations('2026-09-04', signal);
      await loadOrders('2026-09-04', signal);
      const bounds = read.mock.calls
        .map(([, params]) => params?.filter?.['created_at'])
        .filter((bound) => bound !== undefined);
      expect(bounds).toHaveLength(requests);
      expect(read.mock.calls.filter(([, params]) => params?.groupBy === 'status')).toHaveLength(1);
      expect(
        read.mock.calls.filter(
          ([entity, params]) =>
            entity === 'Quotation' && params?.filter?.['created_at'] && !params.groupBy,
        ),
      ).toHaveLength(grouped ? 0 : 3);
      for (const bound of bounds) {
        expect(bound).toEqual({ $gte: new Date(2026, 8, 4).toISOString() });
      }
    },
  );

  it('leaves a refused document read out of the page date', () => {
    mocks.granted = new Set(['quotations:view', 'invoices:view']);
    mocks.readAt = new Map([
      ['entity:Invoice:sales-overview:2026-09-04', 200],
      ['entity:Invoice:sales-overview-unpaid', 400],
    ]);
    mocks.refused = new Set(['entity:Quotation:sales-overview:2026-09-04']);
    const { result } = renderHook(() => useOverviewLoads('2026-09-04'));
    expect(result.current.updatedAt).toBe(200);
  });
});
