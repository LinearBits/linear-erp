// @vitest-environment happy-dom
import { cleanup, renderHook } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

type Loader = (signal: AbortSignal) => Promise<unknown>;

const mocks = vi.hoisted(() => {
  const loaders = new Map<string, (signal: AbortSignal) => Promise<unknown>>();
  const lists: Record<string, unknown>[] = [];
  return { loaders, lists };
});

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null, load: Loader) => {
    if (key) mocks.loaders.set(key, load);
    return {
      data: undefined,
      error: null,
      errorStatus: null,
      loading: false,
      reload: () => undefined,
      updatedAt: null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: async () => ({}),
  listEntities: async (entity: string, params: Record<string, unknown>) => {
    mocks.lists.push({ entity, ...params });
    const status = (params['filter'] as Record<string, unknown>)['status'];
    return { items: [], total: status === 'pending' ? 742 : 3, hasMore: false };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
  useErpBootstrap: () => ({ data: { enabledModules: new Set<string>() } }),
}));

import { useCloseChecks } from './useCloseChecks';

afterEach(() => {
  cleanup();
  mocks.loaders.clear();
  mocks.lists.length = 0;
});

describe('useCloseChecks', () => {
  it('counts the open expenses dated in the period on the server, not among the newest 500', async () => {
    const period = {
      id: 'p1',
      name: 'March 2026',
      start: '2026-03-01',
      end: '2026-03-31',
      status: 'open',
    };
    renderHook(() => useCloseChecks(period, '2026-12-07'));
    const load = mocks.loaders.get('entity:Expense:close:2026-03-01:2026-03-31');
    expect(load).toBeDefined();
    expect(await load?.(new AbortController().signal)).toEqual({ pending: 742, approved: 3 });
    const dated = { $gte: '2026-03-01T00:00:00.000Z', $lt: '2026-04-01T00:00:00.000Z' };
    expect(mocks.lists.map((c) => c['filter'])).toEqual([
      { status: 'pending', expense_date: dated },
      { status: 'approved', expense_date: dated },
    ]);
  });
});
