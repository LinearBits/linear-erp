import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => {
  const calls: Record<string, unknown>[] = [];
  const list: { next: (params: Record<string, unknown>) => unknown } = {
    next: () => ({ items: [], total: 0, hasMore: false }),
  };
  return { calls, list };
});

vi.mock('@erp-platform/api/client', () => ({
  listEntities: async (entity: string, params: Record<string, unknown>) => {
    mocks.calls.push({ entity, ...params });
    return mocks.list.next(params);
  },
}));

import { countPeriodExpenses, expenseDateFilter } from './expenseReads';

const NOVEMBER = { $gte: '2026-11-01T00:00:00.000Z', $lt: '2026-12-01T00:00:00.000Z' };

afterEach(() => {
  mocks.calls.length = 0;
  mocks.list.next = () => ({ items: [], total: 0, hasMore: false });
});

describe('expense period reads', () => {
  it('bounds a period by the UTC midnights around its days, across a year end too', () => {
    expect(expenseDateFilter('2026-11-01', '2026-11-30')).toEqual(NOVEMBER);
    expect(expenseDateFilter('2026-12-31', '2026-12-31')).toEqual({
      $gte: '2026-12-31T00:00:00.000Z',
      $lt: '2027-01-01T00:00:00.000Z',
    });
  });

  it('counts a status in the period on the server, however many expenses are newer', async () => {
    mocks.list.next = () => ({ items: [{ id: 'e1' }], total: 742, hasMore: true });
    expect(await countPeriodExpenses('pending', '2026-11-01', '2026-11-30')).toBe(742);
    expect(mocks.calls).toEqual([
      {
        entity: 'Expense',
        filter: { status: 'pending', expense_date: NOVEMBER },
        size: 1,
        fields: ['status'],
        signal: undefined,
      },
    ]);
  });
});
