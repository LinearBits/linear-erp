import { describe, expect, it } from 'vitest';
import { isVoidedTip, summarizeTips, tipsByEmployee } from './tipsReport';

const entries = [
  { employee_id: 'e1', amount: 10, currency: 'EGP', status: 'unpaid' },
  { employee_id: 'e1', amount: 5, currency: 'EGP', status: 'paid' },
  { employee_id: 'e2', amount: '7.5', status: 'unpaid' },
  { employee_id: 'e2', amount: 100, currency: 'EGP', status: 'voided' },
  { employee_id: 'e3', amount: 3, currency: 'usd', status: 'unpaid', voided: false },
  { employee_id: 'e3', amount: 50, currency: 'USD', voided: true },
];

describe('tips report', () => {
  it('sums in minor units and normalizes fallback currencies', () => {
    const rows = [
      { employee_id: 'e1', amount: 0.1, currency: ' usd ', status: 'unpaid' },
      { employee_id: 'e1', amount: 0.2, status: 'unpaid' },
      { employee_id: 'e2', amount: 0.001, currency: 'KWD', status: 'paid' },
    ];
    expect(summarizeTips(rows, 'usd').currencies).toEqual([
      { currency: 'USD', total: 0.3, unpaid: 0.3, paid: 0, perEmployee: 0.3 },
      { currency: 'KWD', total: 0.001, unpaid: 0, paid: 0.001, perEmployee: 0.001 },
    ]);
    expect(tipsByEmployee(rows, 'USD', 'usd')[0]?.total).toBe(0.3);
  });

  it('leaves voided tips out', () => {
    expect(isVoidedTip({ status: 'voided' })).toBe(true);
    expect(isVoidedTip({ voided: true })).toBe(true);
    expect(isVoidedTip({ status: 'paid' })).toBe(false);
  });

  it('totals tips per currency, split into paid and owed', () => {
    const summary = summarizeTips(entries, 'EGP');
    expect(summary.entries).toBe(4);
    expect(summary.employees).toBe(3);
    expect(summary.currencies).toEqual([
      { currency: 'EGP', total: 22.5, unpaid: 17.5, paid: 5, perEmployee: 11.25 },
      { currency: 'USD', total: 3, unpaid: 3, paid: 0, perEmployee: 3 },
    ]);
  });

  it('ranks employees within a currency', () => {
    expect(tipsByEmployee(entries, 'EGP', 'EGP')).toEqual([
      { employeeId: 'e1', total: 15, unpaid: 10, count: 2 },
      { employeeId: 'e2', total: 7.5, unpaid: 7.5, count: 1 },
    ]);
    expect(tipsByEmployee(entries, 'USD', 'EGP')).toEqual([
      { employeeId: 'e3', total: 3, unpaid: 3, count: 1 },
    ]);
  });
});
