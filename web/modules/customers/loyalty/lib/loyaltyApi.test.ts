// @vitest-environment happy-dom
import { renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  listEntities: vi.fn(),
  callErpFunction: vi.fn(),
  loads: new Map<string, (signal: AbortSignal) => Promise<unknown>>(),
}));

vi.mock('@erp-platform/api/client', () => ({
  erpRequest: vi.fn(),
  listEntities: mocks.listEntities,
  callErpFunction: mocks.callErpFunction,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null, load: (signal: AbortSignal) => Promise<unknown>) => {
    if (key) mocks.loads.set(key, load);
    return { data: undefined, error: null, errorStatus: null, loading: false, reload: vi.fn() };
  },
}));

import { ErpApiError } from '@erp-platform/api/http';
import { useCustomerLedger, useHubAccounts, useHubLedger, useHubPrograms } from './loyaltyApi';

describe('useCustomerLedger', () => {
  it('filters by customer, entry type and local day before pagination', async () => {
    mocks.listEntities.mockResolvedValue({ items: [], total: 0 });
    renderHook(() => useCustomerLedger('c1', 2, { type: 'REDEEM', from: '2026-11-01' }));
    const signal = new AbortController().signal;
    await mocks.loads.get('entity:LoyaltyLedger:customer:c1:REDEEM:2026-11-01:2')?.(signal);
    expect(mocks.listEntities).toHaveBeenCalledWith(
      'LoyaltyLedger',
      expect.objectContaining({
        filter: {
          customer_id: 'c1',
          transaction_type: 'REDEEM',
          created_at: { $gte: new Date(2026, 10, 1).toISOString() },
        },
        page: 3,
        size: 15,
        signal,
      }),
    );
  });
});

describe('useHubLedger', () => {
  it('reads the ledger from the start of the viewer’s own day', async () => {
    mocks.listEntities.mockResolvedValue({ items: [], total: 0 });
    renderHook(() => useHubLedger('2026-11-01', true));
    await mocks.loads.get('entity:LoyaltyLedger:hub:2026-11-01')?.(new AbortController().signal);
    expect(mocks.listEntities).toHaveBeenCalledWith(
      'LoyaltyLedger',
      expect.objectContaining({
        filter: { created_at: { $gte: new Date(2026, 10, 1).toISOString() } },
      }),
    );
  });
});

describe('useHubAccounts', () => {
  it('reads the id of the tier each account holds, which the ladder matches before its name', async () => {
    mocks.listEntities.mockResolvedValue({ items: [], total: 0 });
    mocks.callErpFunction.mockResolvedValue({ points: 0 });
    renderHook(() => useHubAccounts());
    await mocks.loads.get('entity:LoyaltyAccount:hub')?.(new AbortController().signal);
    expect(mocks.listEntities).toHaveBeenCalledWith(
      'LoyaltyAccount',
      expect.objectContaining({ fields: expect.arrayContaining(['tier', 'tier_id']) }),
    );
  });
});

describe('useHubAccounts over more accounts than one page', () => {
  const answer = (hidden: boolean) => {
    mocks.listEntities.mockImplementation(
      (_entity: string, query: { sort?: string; groupBy?: string }) => {
        if (query.groupBy) {
          return hidden
            ? Promise.reject(new ErpApiError('Not shown', 403, 'forbidden'))
            : Promise.resolve({
                items: [],
                total: 5000,
                groupCounts: { Gold: 40, Ungrouped: 4960 },
              });
        }
        return Promise.resolve(
          query.sort === '-total_points'
            ? { items: [{ id: 'oldest', total_points: 90_000 }], total: 4900 }
            : { items: [{ id: 'newest', total_points: 5 }], total: 5000 },
        );
      },
    );
    if (hidden) {
      mocks.callErpFunction.mockRejectedValue(new ErpApiError('Not shown', 403, 'forbidden'));
    } else mocks.callErpFunction.mockResolvedValue({ points: 123_456 });
    renderHook(() => useHubAccounts());
    return mocks.loads.get('entity:LoyaltyAccount:hub')?.(new AbortController().signal);
  };

  it('ranks, splits, and totals every account, not only the newest', async () => {
    expect(await answer(false)).toMatchObject({
      total: 5000,
      active: 4900,
      leaders: [{ id: 'oldest' }],
      tiers: [
        { tier: 'No tier', count: 4960 },
        { tier: 'Gold', count: 40 },
      ],
      outstanding: 123_456,
    });
    expect(mocks.callErpFunction.mock.calls[0]?.[0]).toBe('getLoyaltyPointsOutstanding');
  });

  it('leaves out the figures the viewer’s role hides', async () => {
    expect(await answer(true)).toMatchObject({ total: 5000, tiers: null, outstanding: null });
  });
});

describe('useHubPrograms', () => {
  it('prices a point by the oldest active program with a value, and at nothing without one', async () => {
    mocks.listEntities.mockImplementation((_entity: string, query: { filter?: unknown }) =>
      Promise.resolve(
        query.filter
          ? {
              items: [
                { id: 'old', status: 'active', redemption_rate: 0 },
                { id: 'mid', status: 'active', redemption_rate: 0.02 },
                { id: 'new', status: 'active', redemption_rate: 0.05 },
              ],
              total: 3,
            }
          : { items: [{ id: 'p1', name: 'Rewards' }], total: 1 },
      ),
    );
    renderHook(() => useHubPrograms(true));
    const load = mocks.loads.get('entity:LoyaltyProgram:hub');
    expect(await load?.(new AbortController().signal)).toEqual({
      items: [{ id: 'p1', name: 'Rewards' }],
      total: 1,
      pointValue: 0.02,
    });
    expect(mocks.listEntities).toHaveBeenCalledWith(
      'LoyaltyProgram',
      expect.objectContaining({ filter: { status: 'active' }, sort: 'created_at' }),
    );

    mocks.listEntities.mockResolvedValue({
      items: [{ id: 'p1', status: 'active', redemption_rate: 0 }],
      total: 1,
    });
    expect(await load?.(new AbortController().signal)).toMatchObject({ pointValue: 0 });
  });
});
