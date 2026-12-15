import { afterEach, describe, expect, it } from 'vitest';
import { setCompanyTimeZone } from '@erp/kit/days';
import { monthLabel } from '@erp/kit/format';
import {
  funnelSteps,
  grainFor,
  invoiceDay,
  invoicedTrend,
  latestDocuments,
  overdueAging,
  overdueInvoices,
  topCustomers,
  winRate,
} from './overview';

describe('invoice days', () => {
  afterEach(() => setCompanyTimeZone(undefined));

  it("counts a till sale on the company's day, in the trend as in the total", () => {
    setCompanyTimeZone('America/Bogota');
    const evening = { invoice_date: '2026-12-08T01:00:00Z', total: 50 };
    expect(invoiceDay(evening)).toBe('2026-12-07');
    const trend = invoicedTrend([evening], '2026-12-01', '2026-12-07', 'day');
    expect(trend.at(-1)).toMatchObject({ date: '2026-12-07', value: 50, count: 1 });

    setCompanyTimeZone('Europe/Istanbul');
    const earlyHours = { invoice_date: '2026-11-30T22:30:00Z', total: 20 };
    expect(invoiceDay(earlyHours)).toBe('2026-12-01');
    expect(invoicedTrend([earlyHours], '2026-12-01', '2026-12-07', 'day')[0]).toMatchObject({
      date: '2026-12-01',
      value: 20,
      count: 1,
    });
  });

  it('keeps a typed invoice on the day it is dated, whatever the company zone', () => {
    for (const zone of ['America/Bogota', 'Europe/Istanbul']) {
      setCompanyTimeZone(zone);
      expect(invoiceDay({ invoice_date: '2026-12-07' })).toBe('2026-12-07');
      expect(invoiceDay({ invoice_date: '2026-12-07T00:00:00Z' })).toBe('2026-12-07');
      expect(invoiceDay({ invoice_date: '2026-12-07T00:00:00.000+00:00' })).toBe('2026-12-07');
      const trend = invoicedTrend(
        [
          { invoice_date: '2026-12-07', total: 10 },
          { invoice_date: '2026-12-07T00:00:00Z', total: 5 },
        ],
        '2026-12-01',
        '2026-12-07',
        'day',
      );
      expect(trend.at(-1)).toMatchObject({ date: '2026-12-07', value: 15, count: 2 });
    }
  });

  it('falls back to the day an undated invoice was made', () => {
    setCompanyTimeZone('America/Bogota');
    expect(invoiceDay({ created_at: '2026-12-08T01:00:00Z' })).toBe('2026-12-07');
    expect(invoiceDay({})).toBeNull();
  });
});

describe('sales overview', () => {
  it('builds funnel steps with step-on-step rates', () => {
    const steps = funnelSteps({ quoted: 10, won: 4, ordered: 6, invoiced: 5, paid: 0 });
    expect(steps.map((s) => s.count)).toEqual([10, 4, 6, 5, 0]);
    expect(steps[0]!.rate).toBeNull();
    expect(steps[1]!.rate).toBeCloseTo(0.4);
    expect(steps[2]!.rate).toBeCloseTo(1.5);
    expect(steps[0]!.width).toBe(1);
    expect(
      funnelSteps({ quoted: 0, won: 0, ordered: 0, invoiced: 0, paid: 0 })[1]!.rate,
    ).toBeNull();
  });

  it('computes a win rate only when something was decided', () => {
    expect(winRate(3, 1)).toBeCloseTo(0.75);
    expect(winRate(0, 0)).toBeNull();
  });

  it('chooses a grain per window and buckets invoices', () => {
    expect(grainFor(30)).toBe('day');
    expect(grainFor(90)).toBe('week');
    expect(grainFor(365)).toBe('month');
    const rows = [
      { invoice_date: '2026-11-02T10:00:00Z', total: 100 },
      { invoice_date: '2026-11-03', total: 50 },
      { invoice_date: '2026-10-01', total: 999 },
    ];
    const daily = invoicedTrend(rows, '2026-11-01', '2026-11-07', 'day');
    expect(daily).toHaveLength(7);
    expect(daily[1]).toMatchObject({ date: '2026-11-02', value: 100, count: 1 });
    const weekly = invoicedTrend(rows, '2026-11-01', '2026-11-14', 'week');
    expect(weekly).toHaveLength(2);
    expect(weekly[0]!.value).toBe(150);
    const monthly = invoicedTrend(rows, '2026-10-01', '2026-11-28', 'month');
    expect(monthly.map((p) => p.date)).toEqual(['2026-10-01', '2026-11-01']);
    expect(monthly.map((p) => p.label)).toEqual([
      monthLabel('2026-10', 'axis'),
      monthLabel('2026-11', 'axis'),
    ]);
    expect(monthly[1]!.label).not.toContain('2026');
    expect(monthly[0]!.value).toBe(999);
  });

  it('names the year on a month axis that spans two years', () => {
    const twelveMonths = invoicedTrend([], '2025-12-03', '2026-12-02', 'month');
    expect(twelveMonths).toHaveLength(13);
    expect(twelveMonths[0]!.label).toBe(monthLabel('2025-12', 'axisYear'));
    expect(twelveMonths[12]!.label).toBe(monthLabel('2026-12', 'axisYear'));
    expect(twelveMonths[0]!.label).not.toBe(twelveMonths[12]!.label);
  });

  it('ranks customers by billed revenue', () => {
    const ranked = topCustomers([
      { customer_id: 'a', customer_name: 'Ana', total: 10, balance_due: 5 },
      { customer_id: 'b', customer_name: 'Ben', total: 30 },
      { customer_id: 'a', total: 25 },
      { total: 1000 },
    ]);
    expect(ranked.map((r) => r.id)).toEqual(['a', 'b']);
    expect(ranked[0]).toMatchObject({ revenue: 35, invoices: 2, owed: 5, name: 'Ana' });
  });

  it('ages overdue balances', () => {
    const aging = overdueAging(
      [
        { due_at: '2026-11-20', balance_due: 10 },
        { due_at: '2026-09-01', balance_due: 40 },
        { due_at: '2026-12-01', balance_due: 99 },
        { due_at: '2026-11-01', balance_due: 0 },
      ],
      '2026-11-28',
    );
    expect(aging.find((b) => b.key === '1-30')).toMatchObject({ amount: 10, count: 1 });
    expect(aging.find((b) => b.key === '61-90')).toMatchObject({ amount: 40, count: 1 });
  });

  it('keeps only invoices past due that still owe money', () => {
    const rows = [
      { id: 'late', due_at: '2026-11-20T00:00:00Z', balance_due: 40 },
      { id: 'settled', due_at: '2026-11-20', balance_due: 0 },
      { id: 'today', due_at: '2026-11-28', balance_due: 10 },
      { id: 'undated', balance_due: 10 },
    ];
    expect(overdueInvoices(rows, '2026-11-28').map((row) => row.id)).toEqual(['late']);
  });

  it('merges the newest documents of each kind, newest first', () => {
    const latest = latestDocuments(
      [
        { kind: 'quotation', rows: [{ id: 'q', created_at: '2026-11-02' }], dateKey: 'created_at' },
        {
          kind: 'order',
          rows: [
            { id: 'o', created_at: '2026-11-04' },
            { id: 'o2', order_date: '2026-11-01' },
          ],
          dateKey: 'order_date',
        },
        {
          kind: 'invoice',
          rows: [{ id: 'i', invoice_date: '2026-11-03' }],
          dateKey: 'invoice_date',
        },
      ],
      3,
    );
    expect(latest.map((doc) => `${doc.kind}:${String(doc.row.id)}`)).toEqual([
      'order:o',
      'invoice:i',
      'quotation:q',
    ]);
    expect(latest[0]?.at).toBe('2026-11-04');
  });

  it('orders documents of one day by when each was made, however each kind is dated', () => {
    const latest = latestDocuments([
      {
        kind: 'quotation',
        rows: [{ id: 'q', created_at: '2026-11-28T15:00:00Z' }],
        dateKey: 'created_at',
      },
      {
        kind: 'order',
        rows: [{ id: 'o', order_date: '2026-11-28', created_at: '2026-11-28T09:00:00Z' }],
        dateKey: 'order_date',
      },
      {
        kind: 'invoice',
        rows: [
          { id: 'i', invoice_date: '2026-11-28T00:00:00Z', created_at: '2026-11-28T16:00:00Z' },
          { id: 'old', invoice_date: '2026-11-27T00:00:00Z', created_at: '2026-11-28T17:00:00Z' },
        ],
        dateKey: 'invoice_date',
      },
    ]);
    expect(latest.map((doc) => String(doc.row.id))).toEqual(['i', 'q', 'o', 'old']);
  });
});
