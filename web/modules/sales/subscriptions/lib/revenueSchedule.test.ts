import { describe, expect, it, vi } from 'vitest';
import subscriptions from '../module';
import {
  hasDeferredRevenue,
  loadRevenueSchedule,
  upcomingRecognition,
  type RevenueScheduleLine,
} from './revenueSchedule';

const callErpFunction = vi.hoisted(() => vi.fn());
vi.mock('@erp-platform/api/client', () => ({ callErpFunction }));

const line = (
  day: string,
  amount: number,
  status: RevenueScheduleLine['status'] = 'pending',
): RevenueScheduleLine => ({
  id: `${day}-${amount}`,
  invoice_id: 'inv-1',
  source_type: amount < 0 ? 'credit_note' : 'invoice',
  period_start: `${day.slice(0, 8)}01`,
  period_end: day,
  recognition_date: `${day}T00:00:00Z`,
  amount,
  status,
});

describe('revenue schedule', () => {
  it('offers plans a revenue recognition choice that defaults to the invoice date', () => {
    const plans = subscriptions.entities?.find((s) => s.id === 'plans');
    const field = plans?.fields.find((f) => f.key === 'revenue_recognition');
    expect(field?.type).toBe('enum');
    expect(field?.defaultValue).toBe('immediate');
    expect(field?.options?.map((o) => [o.value, o.label])).toEqual([
      ['immediate', 'Immediately on the invoice date'],
      ['deferred', 'Spread over the billing period'],
    ]);
    expect(field?.hint).toMatch(/deferred revenue/);
  });

  it('reads the company schedule, or one subscription’s', async () => {
    callErpFunction.mockResolvedValue({
      currency: 'USD',
      deferred: 0,
      recognized: 0,
      cancelled: 0,
      lines: [],
    });
    const signal = new AbortController().signal;
    await loadRevenueSchedule(signal);
    await loadRevenueSchedule(signal, { subscriptionId: 'sub-1' });
    expect(callErpFunction).toHaveBeenNthCalledWith(1, 'getRevenueSchedule', {}, signal);
    expect(callErpFunction).toHaveBeenNthCalledWith(
      2,
      'getRevenueSchedule',
      { subscription_id: 'sub-1' },
      signal,
    );
  });

  it('nets each month end’s pending revenue, credit notes included, soonest first', () => {
    const months = upcomingRecognition([
      line('2027-03-31', 83.33),
      line('2027-01-31', 83.33, 'recognized'),
      line('2027-02-28', 83.33),
      line('2027-02-28', -41.67),
      line('2027-04-30', 83.33, 'cancelled'),
      line('2027-05-31', 10),
      line('2027-05-31', -10),
    ]);
    expect(months).toEqual([
      { day: '2027-02-28', amount: 41.66 },
      { day: '2027-03-31', amount: 83.33 },
    ]);
    expect(upcomingRecognition([line('2027-02-28', 1), line('2027-03-31', 1)], 1)).toHaveLength(1);
    expect(upcomingRecognition([line('2027-02-28', 0.002)], 6, 3)).toEqual([
      { day: '2027-02-28', amount: 0.002 },
    ]);
    expect(upcomingRecognition([line('2027-02-28', 0.4)], 6, 0)).toEqual([]);
  });

  it('shows the schedule only when there is spread revenue', () => {
    expect(hasDeferredRevenue(null)).toBe(false);
    expect(hasDeferredRevenue({ billing: [] })).toBe(false);
    expect(
      hasDeferredRevenue({ currency: 'USD', deferred: 0, recognized: 0, cancelled: 0, lines: [] }),
    ).toBe(false);
    expect(
      hasDeferredRevenue({
        currency: 'USD',
        deferred: 1000,
        recognized: 200,
        cancelled: 0,
        lines: [],
      }),
    ).toBe(true);
  });
});
