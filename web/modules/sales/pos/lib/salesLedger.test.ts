import { describe, expect, it } from 'vitest';
import { businessDay } from './endOfDay';
import {
  companyDateRange,
  ledgerScope,
  keptTotal,
  periodWindow,
  receiptLines,
  saleDateFilter,
  saleTip,
  summarizeSales,
  zonedDayStart,
} from './salesLedger';

describe('zonedDayStart', () => {
  it('finds when a company day begins', () => {
    expect(zonedDayStart('2026-11-28', undefined).toISOString()).toBe('2026-11-28T00:00:00.000Z');
    expect(zonedDayStart('2026-11-28', 'Africa/Cairo').toISOString()).toBe(
      '2026-11-27T22:00:00.000Z',
    );
    expect(zonedDayStart('2026-11-28', 'America/New_York').toISOString()).toBe(
      '2026-11-28T05:00:00.000Z',
    );
    expect(zonedDayStart('2026-07-01', 'America/New_York').toISOString()).toBe(
      '2026-07-01T04:00:00.000Z',
    );
  });

  it('handles a day that starts on a clock change', () => {
    // New York springs forward at 02:00 on 2026-03-08; the day still starts at 05:00Z.
    expect(zonedDayStart('2026-03-08', 'America/New_York').toISOString()).toBe(
      '2026-03-08T05:00:00.000Z',
    );
    expect(zonedDayStart('2026-03-09', 'America/New_York').toISOString()).toBe(
      '2026-03-09T04:00:00.000Z',
    );
  });
});

describe('periodWindow', () => {
  const now = new Date('2026-11-28T21:30:00Z');

  it('covers whole company days ending today', () => {
    // 21:30Z is already the 28th's evening in UTC, but the 28th 23:30 in Cairo.
    expect(periodWindow('today', businessDay(now, 'Africa/Cairo'), 'Africa/Cairo')).toEqual({
      fromDay: '2026-11-28',
      toDay: '2026-11-28',
      from: '2026-11-27T22:00:00.000Z',
      to: '2026-11-28T22:00:00.000Z',
    });
    expect(periodWindow('7d', businessDay(now, undefined), undefined)?.fromDay).toBe('2026-11-22');
    expect(periodWindow('all', '2026-11-28', undefined)).toBeNull();
  });

  it('becomes a half-open sale_date filter', () => {
    const span = periodWindow('today', '2026-11-28', undefined);
    expect(saleDateFilter(span)).toEqual({
      sale_date: { $gte: '2026-11-28T00:00:00.000Z', $lt: '2026-11-29T00:00:00.000Z' },
    });
    expect(saleDateFilter(null)).toEqual({});
  });
});

describe('custom sales dates', () => {
  it('covers the entire company day on both sides of a clock change', () => {
    expect(companyDateRange('2026-03-08', '2026-03-08', 'America/New_York')).toMatchObject({
      from: '2026-03-08T05:00:00.000Z',
      to: '2026-03-09T04:00:00.000Z',
    });
    expect(companyDateRange('2026-11-01', '2026-11-01', 'America/New_York')).toMatchObject({
      from: '2026-11-01T04:00:00.000Z',
      to: '2026-11-02T05:00:00.000Z',
    });
    expect(companyDateRange('2026-04-24', '2026-04-24', 'Africa/Cairo')).toMatchObject({
      from: '2026-04-23T22:00:00.000Z',
      to: '2026-04-24T21:00:00.000Z',
    });
  });

  it('rejects missing, impossible and reversed calendar dates', () => {
    expect(companyDateRange('', '2026-11-01', 'UTC')).toBeNull();
    expect(companyDateRange('2026-02-29', '2026-03-01', 'UTC')).toBeNull();
    expect(companyDateRange('2026-11-20', '2026-11-01', 'UTC')).toBeNull();
  });

  it('uses supported IDs and an exclusive next-day boundary', () => {
    const span = companyDateRange('2026-11-02', '2026-11-05', 'UTC');
    expect(ledgerScope(span, 'reg-1', 'emp-1')).toEqual({
      register_id: 'reg-1',
      cashier_id: 'emp-1',
      sale_date: { $gte: '2026-11-02T00:00:00.000Z', $lt: '2026-11-06T00:00:00.000Z' },
    });
    expect(ledgerScope(null, '', '')).toEqual({});
  });
});

describe('sales figures', () => {
  it('sums standing sales less refunds, split by payment method', () => {
    const summary = summarizeSales([
      { status: 'completed', total: 100, payment_method: 'cash' },
      { status: 'completed', total: 50, payment_method: 'card' },
      {
        status: 'partially_refunded',
        total: 80,
        payment_method: 'cash',
        raw_payload: { refund_amount: 30 },
      },
      { status: 'voided', total: 999, payment_method: 'cash' },
    ]);
    expect(summary.takings).toBe(200);
    expect(summary.sales).toBe(3);
    expect(summary.average).toBeCloseTo(66.67, 2);
    expect(summary.tenders).toEqual([
      { method: 'cash', amount: 150, count: 2 },
      { method: 'card', amount: 50, count: 1 },
    ]);
  });

  it('never keeps less than nothing', () => {
    expect(keptTotal({ total: 10, raw_payload: { refund_amount: 25 } })).toBe(0);
  });

  it('reads receipt lines from the items snapshot', () => {
    expect(
      receiptLines([
        { product_name: 'Latte', quantity: 2, unit_price: 3.5, line_total: 7 },
        { product_name: 'T-shirt', variant_name: 'T-shirt - M', quantity: 1, unit_price: 20 },
        { item_name: 'Mug', variant_name: 'Blue', quantity: 1, unit_price: 9, discount_total: 1 },
        null,
      ]),
    ).toEqual([
      { name: 'Latte', quantity: 2, unitPrice: 3.5, amount: 7, discount: 0 },
      { name: 'T-shirt - M', quantity: 1, unitPrice: 20, amount: 20, discount: 0 },
      { name: 'Mug · Blue', quantity: 1, unitPrice: 9, amount: 9, discount: 1 },
    ]);
    expect(receiptLines('[{"name":"Bag","quantity":1,"unit_price":2}]')[0]?.name).toBe('Bag');
    expect(receiptLines('not json')).toEqual([]);
    const weighed = { name: 'Cumin', quantity: 0.25, unit_price: 300, unit_of_measure: 'Kilogram' };
    expect(receiptLines([weighed])[0]?.unit).toBe('kg');
    expect(receiptLines([{ ...weighed, unit_of_measure: 'pcs' }])[0]?.unit).toBeUndefined();
  });

  it('lists shelf prices, so the lines add up to the subtotal', () => {
    const stored = [
      {
        name: 'Foil',
        quantity: 1,
        unit_price: '17.54',
        line_total: '17.54',
        tax_total: '2.46',
        discount_total: '0',
      },
      {
        name: 'Herbs',
        quantity: 0.25,
        unit_price: '263.16',
        line_total: '65.79',
        tax_total: '9.21',
        discount_total: '75',
      },
    ];
    expect(receiptLines(stored, true).map((l) => [l.unitPrice, l.amount])).toEqual([
      [20, 20],
      [600, 150],
    ]);
    expect(receiptLines(stored)[1]?.amount).toBeCloseTo(140.79);
  });

  it('reads the tip from the payment details', () => {
    expect(saleTip({ raw_payload: { payment_details: { tip_amount: 4 } } })).toBe(4);
    expect(saleTip({})).toBe(0);
  });
});
