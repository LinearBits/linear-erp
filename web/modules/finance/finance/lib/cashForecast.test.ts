import { describe, expect, it } from 'vitest';
import {
  forecastPayload,
  forecastTone,
  forecastTotals,
  shortfallNote,
  weekLabel,
  type CashForecast,
  type CashWeek,
} from './cashForecast';

const week = (start: string, receipts: number, payments: number, opening: number): CashWeek => ({
  start,
  end: start,
  opening,
  receipts,
  payments,
  net: receipts - payments,
  closing: opening + receipts - payments,
  receipt_docs: receipts ? 1 : 0,
  payment_docs: payments ? 1 : 0,
});

const forecast = (patch: Partial<CashForecast>): CashForecast => ({
  as_of: '2026-09-02',
  assumptions: { weeks: 3, collection_slip_days: 0, overdue_collection_percent: 100 },
  opening_cash: 1000,
  weeks: [
    week('2026-08-31', 500, 200, 1000),
    week('2026-09-07', 0, 900, 1300),
    week('2026-09-14', 100.1, 0.2, 400),
  ],
  closing_cash: 499.9,
  lowest_cash: 400,
  lowest_week: '2026-09-07',
  shortfall_week: '',
  overdue_receivables: 0,
  overdue_counted: 0,
  overdue_payables: 0,
  later_receipts: 0,
  later_payments: 0,
  customer_credits: 0,
  supplier_credits: 0,
  largest: [],
  ...patch,
});

describe('assumptions', () => {
  it('sends a custom horizon and keeps the default 13-week request unchanged', () => {
    expect(forecastPayload('0', '100', '26')).toEqual({ weeks: 26 });
    expect(forecastPayload('0', '100', '13')).toEqual({});
  });

  it('sends only what differs from on time and in full', () => {
    expect(forecastPayload('0', '100')).toEqual({});
    expect(forecastPayload('14', '100')).toEqual({ collection_slip_days: 14 });
    expect(forecastPayload('30', '0')).toEqual({
      collection_slip_days: 30,
      overdue_collection_percent: 0,
    });
  });
});

describe('reading the forecast', () => {
  it('retains three-decimal currency totals', () => {
    const data = forecast({ weeks: [week('2026-08-31', 5.001, 2.002, 1000)] });
    expect(forecastTotals(data, 3)).toMatchObject({ receipts: 5.001, payments: 2.002 });
  });

  it('totals what comes in and goes out over the weeks', () => {
    expect(forecastTotals(forecast({}))).toEqual({
      receipts: 600.1,
      payments: 1100.2,
      weeksToShortfall: null,
    });
  });

  it('is good while cash holds, a warning when it runs thin, bad when it runs out', () => {
    expect(forecastTone(forecast({}))).toBe('good');
    expect(forecastTone(forecast({ lowest_cash: 249 }))).toBe('warn');
    expect(forecastTone(forecast({ lowest_cash: 250 }))).toBe('good');
    expect(forecastTone(forecast({ shortfall_week: '2026-09-07', lowest_cash: -50 }))).toBe('bad');
    // No cash to start with is not "thin": there is nothing to compare with.
    expect(forecastTone(forecast({ opening_cash: 0, lowest_cash: 0 }))).toBe('good');
  });

  it('says when cash runs short, counting from this week', () => {
    expect(shortfallNote(forecast({}))).toBe(`Lowest in the week of ${weekLabel('2026-09-07')}`);
    expect(shortfallNote(forecast({ shortfall_week: '2026-08-31' }))).toBe(
      'Short of cash this week',
    );
    expect(shortfallNote(forecast({ shortfall_week: '2026-09-07' }))).toBe(
      `Short of cash in 1 week, the week of ${weekLabel('2026-09-07')}`,
    );
    expect(shortfallNote(forecast({ shortfall_week: '2026-09-14' }))).toMatch(
      /^Short of cash in 2 weeks/,
    );
  });

  it('labels a week by its Monday and leaves an unreadable day alone', () => {
    expect(weekLabel('2026-08-31')).toMatch(/31/);
    expect(weekLabel('not-a-day')).toBe('not-a-day');
  });
});
