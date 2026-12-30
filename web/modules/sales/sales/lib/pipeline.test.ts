import { describe, expect, it } from 'vitest';
import {
  daysUntil,
  deadlineFor,
  invoicedRate,
  moveAction,
  parseDocumentMetrics,
  PIPELINES,
  sumAmounts,
  stageAmounts,
  visibleStages,
  winRate,
} from './pipeline';

const quotes = PIPELINES.quotations;
const orders = PIPELINES.orders;

describe('sales pipeline moves', () => {
  it('moves a quotation only along a lifecycle step the server allows', () => {
    expect(moveAction(quotes, { status: 'draft' }, 'sent')?.id).toBe('send');
    expect(moveAction(quotes, { status: 'sent' }, 'accepted')?.id).toBe('accept');
    expect(moveAction(quotes, { status: 'accepted' }, 'converted')?.id).toBe('convert');
    expect(moveAction(quotes, { status: 'draft' }, 'accepted')).toBeNull();
    expect(moveAction(quotes, { status: 'converted' }, 'cancelled')).toBeNull();
    expect(moveAction(quotes, { status: 'sent' }, 'draft')).toBeNull();
    expect(moveAction(quotes, { status: 'sent' }, 'sent')).toBeNull();
  });

  it('moves an order to invoiced through the invoice step, and never out of a closed stage', () => {
    expect(moveAction(orders, { status: 'confirmed' }, 'invoiced')?.id).toBe('invoice');
    expect(moveAction(orders, { status: 'processing' }, 'invoiced')?.id).toBe('invoice');
    expect(moveAction(orders, { status: 'pending' }, 'processing')).toBeNull();
    expect(moveAction(orders, { status: 'pending_approval' }, 'cancelled')?.id).toBe('cancel');
    expect(moveAction(orders, { status: 'pending_approval' }, 'confirmed')).toBeNull();
    expect(moveAction(orders, { status: 'invoiced' }, 'cancelled')).toBeNull();
  });

  it('reads statuses case-insensitively', () => {
    expect(moveAction(quotes, { status: 'DRAFT' }, 'sent')?.id).toBe('send');
  });

  it('hides lost and cancelled stages unless asked', () => {
    expect(visibleStages(quotes, false).map((s) => s.id)).toEqual([
      'draft',
      'sent',
      'accepted',
      'converted',
    ]);
    expect(visibleStages(quotes, true)).toHaveLength(quotes.stages.length);
    expect(visibleStages(orders, false).some((s) => s.id === 'cancelled')).toBe(false);
  });
});

describe('pipeline figures', () => {
  it('keeps stage amounts in separate currencies and uses the company fallback', () => {
    expect(
      stageAmounts(
        [{ total: 1, currency: 'usd' }, { total: 3 }, { total: 2, currency: 'EUR' }],
        'USD',
      ),
    ).toBe('$4.00 · €2.00');
  });

  it('flags live deadlines only, including their three-day boundary', () => {
    expect(deadlineFor(quotes, { status: 'sent', valid_until: '2026-12-01' }, '2026-12-02')).toBe(
      'overdue',
    );
    expect(
      deadlineFor(quotes, { status: 'accepted', valid_until: '2026-12-01' }, '2026-12-02'),
    ).toBe('all');
    expect(
      deadlineFor(orders, { status: 'processing', delivery_date: '2026-12-05' }, '2026-12-02'),
    ).toBe('soon');
    expect(
      deadlineFor(orders, { status: 'invoiced', delivery_date: '2026-12-03' }, '2026-12-02'),
    ).toBe('all');
  });
  it('sums card amounts, skipping non-numbers', () => {
    expect(sumAmounts([{ total: 10.5 }, { total: '4.5' }, { total: null }, {}])).toBe(15);
  });

  it('computes the win rate over decided quotations only', () => {
    expect(winRate({ draft: 4, sent: 3 })).toBeNull();
    expect(winRate({ accepted: 2, converted: 1, rejected: 1, expired: 2, cancelled: 5 })).toBe(0.5);
  });

  it('computes the invoiced share of orders that were not cancelled', () => {
    expect(invoicedRate({})).toBeNull();
    expect(invoicedRate({ pending: 1, confirmed: 1, invoiced: 2, cancelled: 4 })).toBe(0.5);
  });

  it('counts whole days to a date', () => {
    expect(daysUntil('2026-12-01', '2026-11-28')).toBe(3);
    expect(daysUntil('2026-11-27T10:00:00Z', '2026-11-28')).toBe(-1);
    expect(daysUntil(null, '2026-11-28')).toBeNull();
  });

  it('reads both metrics functions into one shape', () => {
    expect(
      parseDocumentMetrics({
        total_count: 9,
        accepted_count: 3,
        pending_count: 4,
        total_amount: 1200.5,
        amounts_by_currency: { USD: 1000, EGP: 200.5 },
      }),
    ).toEqual({
      total: 9,
      positive: 3,
      pending: 4,
      amount: 1200.5,
      currencies: ['EGP', 'USD'],
      amounts: { USD: 1000, EGP: 200.5 },
    });
    expect(parseDocumentMetrics({ total_count: 2, confirmed_count: 1 }).positive).toBe(1);
    expect(parseDocumentMetrics(null)).toEqual({
      total: 0,
      positive: 0,
      pending: 0,
      amount: 0,
      currencies: [],
    });
  });
});
