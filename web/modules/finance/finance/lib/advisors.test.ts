import { describe, expect, it } from 'vitest';
import { financeAdvisors } from './advisors';

const money = (value: number) => `$${value.toFixed(2)}`;
const CLEAR = { overdueCount: 0, overdueAmount: 0, dueSoonAmount: 0 };

describe('financeAdvisors', () => {
  it('says nothing while no source has loaded', () => {
    expect(
      financeAdvisors({ metrics: undefined, payables: null, balanceSheet: undefined, money }),
    ).toEqual([]);
  });

  it('says nothing when the books are clean', () => {
    expect(
      financeAdvisors({
        metrics: { overdueCount: 0, pendingPaymentsCount: 0 },
        payables: CLEAR,
        balanceSheet: { is_balanced: true, difference: 0 },
        money,
      }),
    ).toEqual([]);
  });

  it('lists every problem in order, with singular and plural titles', () => {
    const advisors = financeAdvisors({
      metrics: {
        overdueCount: 1,
        overdueAmount: 50,
        pendingPaymentsCount: 3,
        pendingPaymentsAmount: 30,
      },
      payables: { overdueCount: 2, overdueAmount: 200, dueSoonAmount: 75 },
      balanceSheet: { is_balanced: false, difference: -12.5 },
      money,
    });
    expect(advisors.map((a) => a.key)).toEqual([
      'ar-overdue',
      'ap-overdue',
      'ap-soon',
      'pending',
      'unbalanced',
    ]);
    expect(advisors[0]?.title).toBe('1 overdue invoice');
    expect(advisors[1]?.title).toBe('2 overdue bills');
    expect(advisors[3]?.title).toBe('3 pending payments');
    expect(advisors[4]?.detail).toBe('Out by $12.50');
    expect(advisors[2]?.to).toContain('due=soon');
  });

  it('skips the payables advisors until the open bills are known', () => {
    const advisors = financeAdvisors({
      metrics: undefined,
      payables: null,
      balanceSheet: { is_balanced: false, difference: 1 },
      money,
    });
    expect(advisors.map((a) => a.key)).toEqual(['unbalanced']);
  });
});
