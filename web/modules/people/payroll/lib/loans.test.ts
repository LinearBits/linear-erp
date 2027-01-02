import { describe, expect, it } from 'vitest';
import { monthsToRepay, onUnapprovedRuns, subtractMoney, undoableEntries } from './loans';

describe('monthsToRepay', () => {
  it('counts the last, smaller part as a month', () => {
    expect(monthsToRepay(1000, 300)).toBe('4 months');
    expect(monthsToRepay(900, 300)).toBe('3 months');
    expect(monthsToRepay(500, 500)).toBe('1 month');
    expect(monthsToRepay(0.3, 0.1)).toBe('3 months');
  });

  it('says nothing without both amounts', () => {
    expect(monthsToRepay(1000, 0)).toBe('');
    expect(monthsToRepay(Number.NaN, 5)).toBe('');
  });
});

describe('undoableEntries', () => {
  it('offers repayments and write-offs once, and nothing payroll or the payout wrote', () => {
    expect([
      ...undoableEntries([
        { id: 'paid', entry_type: 'paid_out' },
        { id: 'run', entry_type: 'payroll' },
        { id: 'cash', entry_type: 'repayment' },
        { id: 'cheque', entry_type: 'repayment' },
        { id: 'back', entry_type: 'reversal', reverses_entry_id: 'cheque' },
        { id: 'gone', entry_type: 'write_off' },
      ]),
    ]).toEqual(['cash', 'gone']);
  });
});

describe('onUnapprovedRuns', () => {
  it('is what is owed and no longer planned', () => {
    expect(onUnapprovedRuns('900', [{ amount: '300' }, { amount: 300 }])).toBe(300);
    expect(onUnapprovedRuns(0.3, [{ amount: 0.1 }, { amount: 0.2 }])).toBe(0);
    expect(onUnapprovedRuns(100.3, [{ amount: 33.1 }])).toBe(67.2);
    expect(subtractMoney(100.3, 33.1, 2)).toBe(67.2);
  });
});
