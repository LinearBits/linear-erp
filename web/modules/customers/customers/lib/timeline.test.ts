import { describe, expect, it } from 'vitest';
import {
  activityFilterCounts,
  filterActivity,
  groupActivityByMonth,
  lifetimeValue,
  mergeActivity,
  parseStatement,
  toActivityEvent,
  type ActivityEvent,
  type ActivityKind,
} from './timeline';

const event = (kind: ActivityKind, key: string, at: string): ActivityEvent => ({
  key,
  kind,
  at,
  title: key,
  detail: '',
  amount: null,
  currency: '',
  points: null,
  status: null,
  to: '/',
});

describe('customer activity', () => {
  it('maps each source to an event with a link and a signed amount', () => {
    const payment = toActivityEvent('payment', {
      id: 'p1',
      payment_number: 'PAY-1',
      amount: 40,
      paid_at: '2026-11-02T10:00:00Z',
      status: 'completed',
      payment_method: 'bank_transfer',
    });
    expect(payment).toMatchObject({
      title: 'Payment PAY-1',
      amount: -40,
      detail: 'bank transfer',
      to: '/erp/finance/payments?record=p1',
    });
    const credit = toActivityEvent('credit_note', {
      id: 'c1',
      invoice_number: 'CN-1',
      total: 10,
      invoice_date: '2026-11-01',
    });
    expect(credit).toMatchObject({ amount: -10, to: '/erp/sales/credit-note?id=c1' });
    const points = toActivityEvent('loyalty', {
      id: 'l1',
      transaction_type: 'redeem',
      reference_type: 'GOODWILL',
      points: -50,
      created_at: '2026-11-03',
    });
    expect(points).toMatchObject({ title: 'Redeemed 50 points', detail: 'Goodwill', points: -50 });
    expect(toActivityEvent('ticket', { id: 't1' })).toBeNull();
  });

  it('shows money paid back to the customer (`out`) as a refund', () => {
    const paid = { id: 'p2', payment_number: 'PAY-2', amount: 25, paid_at: '2026-11-04' };
    expect(toActivityEvent('payment', { ...paid, direction: 'out' })).toMatchObject({
      title: 'Refund PAY-2',
      amount: 25,
    });
    expect(toActivityEvent('payment', { ...paid, direction: 'in' })).toMatchObject({
      title: 'Payment PAY-2',
      amount: -25,
    });
  });

  it('keeps a document’s own currency for its amount', () => {
    const invoice = toActivityEvent('invoice', {
      id: 'i1',
      total: 300,
      currency: 'USD',
      invoice_date: '2026-11-01',
    });
    expect(invoice).toMatchObject({ amount: 300, currency: 'USD' });
    expect(toActivityEvent('sale', { id: 's1', total: 5, sale_date: '2026-11-01' })?.currency).toBe(
      '',
    );
  });

  it('merges sources newest first and caps the list', () => {
    const merged = mergeActivity(
      [
        {
          kind: 'order',
          rows: [
            { id: 'o1', order_date: '2026-11-01' },
            { id: 'o2', order_date: '2026-11-05' },
          ],
        },
        {
          kind: 'ticket',
          rows: [{ id: 't1', created_at: '2026-11-03T09:00:00Z', subject: 'Broken lid' }],
        },
      ],
      2,
    );
    expect(merged.map((e) => e.key)).toEqual(['order:o2', 'ticket:t1']);
  });

  it('counts till invoices once and nets refunds', () => {
    const value = lifetimeValue({
      invoices: [
        { total: 100, invoice_date: '2026-01-10' },
        { total: 30, sale_id: 's1', invoice_date: '2026-02-01' },
      ],
      sales: [{ total: 30, sale_date: '2026-02-01T12:00:00Z' }],
      creditNotes: [{ total: 10 }],
      returns: [{ total: 5 }, { total: 99, voided: true }],
    });
    expect(value).toMatchObject({
      gross: 130,
      refunds: 15,
      net: 115,
      purchases: 2,
      first: '2026-01-10',
      last: '2026-02-01',
    });
    expect(value.average).toBe(65);
    expect(value.unconverted).toEqual([]);
  });

  it('values foreign invoices at their booked rate and keeps ones without a rate apart', () => {
    const value = lifetimeValue(
      {
        invoices: [
          { total: 100, currency: 'KWD', invoice_date: '2026-01-10' },
          { total: 1000, currency: 'USD', exchange_rate: 0.307, invoice_date: '2026-02-10' },
          { total: 200, currency: 'EUR', invoice_date: '2026-03-10' },
        ],
        sales: [{ total: 50, sale_date: '2026-04-01' }],
        creditNotes: [
          { total: 100, currency: 'USD', exchange_rate: 0.307 },
          { total: 20, currency: 'EUR' },
        ],
        returns: [],
      },
      'KWD',
    );
    expect(value).toMatchObject({
      gross: 457,
      unconverted: [{ currency: 'EUR', amount: 180 }],
      purchases: 4,
      last: '2026-04-01',
    });
    expect(value.refunds).toBeCloseTo(30.7);
    expect(value.net).toBeCloseTo(426.3);
    // The average is over the purchases the company figure adds up.
    expect(value.average).toBeCloseTo(457 / 3);
  });

  it('reads a statement’s balance and aging', () => {
    const st = parseStatement({
      closing_balance: 70,
      currency: 'USD',
      aging: { current: 20, over_90: 50 },
    });
    expect(st?.balance).toBe(70);
    expect(st?.buckets.find((b) => b.key === 'over_90')?.amount).toBe(50);
    expect(parseStatement({})).toBeNull();
  });

  it('filters the feed by family and counts every tab', () => {
    const feed = [
      event('invoice', 'i1', '2026-11-05'),
      event('payment', 'p1', '2026-11-04'),
      event('ticket', 't1', '2026-11-03'),
      event('order', 'o1', '2026-11-02'),
    ];
    expect(filterActivity(feed, 'money').map((e) => e.key)).toEqual(['i1', 'p1']);
    expect(filterActivity(feed, 'all')).toBe(feed);
    expect(activityFilterCounts(feed)).toEqual({
      all: 4,
      documents: 2,
      money: 2,
      service: 1,
      loyalty: 0,
    });
  });

  it('groups the feed by month in feed order, undated last as written', () => {
    const local = new Date(2026, 9, 15, 12);
    const groups = groupActivityByMonth([
      event('order', 'o2', '2026-11-30'),
      event('order', 'o1', '2026-11-01'),
      event('ticket', 't1', local.toISOString()),
      event('order', 'o0', 'someday'),
    ]);
    expect(groups.map((g) => [g.key, g.events.map((e) => e.key)])).toEqual([
      ['2026-11', ['o2', 'o1']],
      ['2026-10', ['t1']],
      ['', ['o0']],
    ]);
  });
});
