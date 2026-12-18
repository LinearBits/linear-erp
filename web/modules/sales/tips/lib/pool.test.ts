import { describe, expect, it } from 'vitest';
import { dayMediumLabel } from '@erp/kit/days';
import {
  companyDay,
  countExcludedCurrencies,
  decimalMark,
  decimalsOf,
  owedByEmployee,
  owedSummary,
  POOL_CSV_HEADER,
  poolCsvRows,
  poolShares,
  poolTotals,
  splitMinor,
  typedNumber,
} from './pool';

describe('typed numbers', () => {
  it('reads a comma as the decimal mark only where the locale writes decimals with one', () => {
    expect(decimalMark('de-DE')).toBe(',');
    expect(decimalMark('en-US')).toBe('.');
    expect(typedNumber('7,5', ',')).toBe(7.5);
    expect(typedNumber('1,000', ',')).toBe(1);
    expect(typedNumber('1.000,5', ',')).toBe(1000.5);
    expect(typedNumber('7.5', ',')).toBe(7.5);
    expect(typedNumber('1,000', '.')).toBe(1000);
    expect(typedNumber('1,234.5', '.')).toBe(1234.5);
    expect(typedNumber('7.5', '.')).toBe(7.5);
    expect(typedNumber(' 1 000 ', '.')).toBe(1000);
    expect(typedNumber('', '.')).toBeNaN();
    expect(typedNumber('lots', '.')).toBeNaN();
  });
});

describe('tips owed and pooled', () => {
  it('sums unpaid tips per employee up to a day, skipping paid and voided ones', () => {
    const owed = owedByEmployee(
      [
        { employee_id: 'a', amount: 1.1, status: 'unpaid', tip_date: '2026-11-20' },
        { employee_id: 'a', amount: 2.2, status: 'unpaid', tip_date: '2026-11-18' },
        { employee_id: 'b', amount: 5, status: 'unpaid', tip_date: '2026-11-21' },
        { employee_id: 'b', amount: 9, status: 'unpaid', tip_date: '2026-11-29' },
        { employee_id: 'c', amount: 7, status: 'paid', tip_date: '2026-11-20' },
        { employee_id: 'c', amount: 7, status: 'unpaid', voided: true },
      ],
      '2026-11-28',
      2,
    );
    expect(owed).toEqual([
      { employeeId: 'b', count: 1, total: 5, oldest: '2026-11-21' },
      { employeeId: 'a', count: 2, total: 3.3, oldest: '2026-11-18' },
    ]);
  });

  it('excludes unpaid tips recorded in a different currency so pools never mix currencies', () => {
    const entries = [
      { employee_id: 'a', amount: 10, currency: 'USD', status: 'unpaid', tip_date: '2026-11-20' },
      { employee_id: 'a', amount: 100, currency: 'EGP', status: 'unpaid', tip_date: '2026-11-20' },
      { employee_id: 'b', amount: 5, status: 'unpaid', tip_date: '2026-11-20' },
      { employee_id: 'b', amount: 50, currency: 'EUR', status: 'unpaid', tip_date: '2026-11-29' },
    ];
    expect(owedByEmployee(entries, '2026-11-28', 2, 'USD')).toEqual([
      { employeeId: 'a', count: 1, total: 10, oldest: '2026-11-20' },
      { employeeId: 'b', count: 1, total: 5, oldest: '2026-11-20' },
    ]);
    expect(countExcludedCurrencies(entries, '2026-11-28', 'USD')).toBe(1);
    expect(countExcludedCurrencies(entries, '', 'USD')).toBe(2);
  });

  it('splits whole minor units, the remainder to the largest fractions', () => {
    expect(splitMinor(100, [1, 1, 1])).toEqual([34, 33, 33]);
    expect(splitMinor(1000, [8, 0, 2])).toEqual([800, 0, 200]);
    expect(splitMinor(10, [0, 0])).toEqual([0, 0]);
  });

  it('shares a pool by hours, points, or equally, and shows what moves', () => {
    const members = [
      { id: 'a', hours: 6, points: 1, own: 40 },
      { id: 'b', hours: 2, points: 3, own: 0 },
    ];
    expect(poolShares(40, members, 'hours', 2).map((s) => [s.share, s.difference])).toEqual([
      [30, -10],
      [10, 10],
    ]);
    expect(poolShares(40, members, 'points', 2).map((s) => s.share)).toEqual([10, 30]);
    const equal = poolShares(10.01, members, 'equal', 2);
    expect(equal.map((s) => s.share)).toEqual([5.01, 5]);
    expect(equal[0]?.percent).toBe(50);
  });

  it('sums what everyone is owed without float drift, with the oldest tip', () => {
    expect(
      owedSummary(
        [
          { employeeId: 'a', count: 2, total: 0.1, oldest: '2026-11-20' },
          { employeeId: 'b', count: 1, total: 0.2, oldest: '' },
          { employeeId: 'c', count: 3, total: 1, oldest: '2026-11-02' },
        ],
        2,
      ),
    ).toEqual({ total: 1.3, people: 3, tips: 6, oldest: '2026-11-02' });
    expect(owedSummary([], 2)).toEqual({ total: 0, people: 0, tips: 0, oldest: '' });
  });

  it('reads today in the company’s zone, where checkout dates each tip', () => {
    const now = new Date('2026-12-02T10:30:00Z');
    expect(companyDay('Pacific/Kiritimati', now)).toBe('2026-12-03');
    expect(companyDay('America/Los_Angeles', now)).toBe('2026-12-02');
    expect(companyDay('Pacific/Pago_Pago', new Date('2026-12-02T05:00:00Z'))).toBe('2026-12-01');
  });

  it('falls back to the UTC day, as checkout does, when the company has no zone or an unknown one', () => {
    for (const instant of [
      '2026-12-02T00:30:00Z',
      '2026-12-02T10:30:00Z',
      '2026-12-02T23:30:00Z',
    ]) {
      const now = new Date(instant);
      expect(companyDay(undefined, now)).toBe('2026-12-02');
      expect(companyDay('', now)).toBe('2026-12-02');
      expect(companyDay('Not/AZone', now)).toBe('2026-12-02');
    }
  });

  it('reads a currency’s minor-unit digits, falling back to two', () => {
    expect(decimalsOf('USD')).toBe(2);
    expect(decimalsOf('JPY')).toBe(0);
    expect(decimalsOf(undefined)).toBe(2);
    expect(decimalsOf('not-a-currency')).toBe(2);
    expect(decimalsOf('IQD')).toBe(3);
    expect(decimalsOf('LBP')).toBe(2);
  });

  it('exports the pool as CSV rows matching the header, in roster order', () => {
    const members = [
      { id: 'a', hours: 6, points: 1, own: 40 },
      { id: 'b', hours: 2, points: 3, own: 0 },
    ];
    const rows = poolCsvRows(poolShares(40, members, 'hours', 2), members, (id) => `Emp ${id}`);
    expect(rows).toEqual([
      ['Emp a', 6, 1, 75, 30, 40, -10],
      ['Emp b', 2, 3, 25, 10, 0, 10],
    ]);
    expect(rows[0]).toHaveLength(POOL_CSV_HEADER.length);
  });

  it('labels a day in the viewer’s locale and ignores anything that is not a day', () => {
    const expected = new Intl.DateTimeFormat(undefined, {
      dateStyle: 'medium',
      timeZone: 'UTC',
    }).format(new Date('2026-11-18T00:00:00Z'));
    expect(dayMediumLabel('2026-11-18')).toBe(expected);
    expect(dayMediumLabel('')).toBe('');
    expect(dayMediumLabel('2026-11-18T10:00:00Z')).toBe('');
  });

  it('totals the pool columns back to the pool, to the minor unit', () => {
    const members = [
      { id: 'a', hours: 1, points: 0, own: 0.1 },
      { id: 'b', hours: 1, points: 0, own: 0.2 },
      { id: 'c', hours: 1, points: 0, own: 0 },
    ];
    const shares = poolShares(0.1, members, 'hours', 2);
    expect(poolTotals(shares, members, 2)).toEqual({
      weight: 3,
      share: 0.1,
      own: 0.3,
      difference: -0.2,
    });
  });
});
