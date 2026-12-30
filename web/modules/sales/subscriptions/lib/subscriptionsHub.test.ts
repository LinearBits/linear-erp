import { describe, expect, it } from 'vitest';
import {
  billingProblem,
  cancelledSince,
  churnRate,
  cycleLabel,
  dunningNote,
  monthlyAmount,
  planMix,
  quickActions,
  recurringRevenue,
  renewalsDue,
  subscriptionTotals,
} from './subscriptionsHub';

const subs = [
  {
    id: 'a',
    status: 'active',
    amount: 30,
    billing_cycle: 'monthly',
    plan_name: 'Basic',
    next_billing_date: '2026-12-01',
  },
  {
    id: 'b',
    status: 'overdue',
    amount: 300,
    billing_cycle: 'quarterly',
    plan_name: 'Pro',
    currency: 'EGP',
    next_billing_date: '2026-11-29',
  },
  { id: 'c', status: 'paused', amount: 1200, billing_cycle: 'annually', plan_name: 'Pro' },
  { id: 'd', status: 'cancelled', amount: 30, cancelled_at: '2026-11-20T10:00:00Z' },
  { id: 'e', status: 'cancelled', amount: 30, cancelled_at: '2026-09-01T10:00:00Z' },
];

describe('subscriptions hub', () => {
  it('normalises each cycle and keeps recurring, renewal and lost totals in their currencies', () => {
    expect(monthlyAmount(subs[1]!)).toBe(100);
    expect(monthlyAmount(subs[2]!)).toBe(100);
    expect(recurringRevenue(subs, 'USD')).toEqual(
      new Map([
        ['USD', 30],
        ['EGP', 100],
      ]),
    );
    expect(subscriptionTotals(subs.slice(0, 2), 'USD')).toEqual(
      new Map([
        ['USD', 30],
        ['EGP', 300],
      ]),
    );
    expect(subscriptionTotals(subs.slice(0, 2), 'USD', monthlyAmount)).toEqual(
      new Map([
        ['USD', 30],
        ['EGP', 100],
      ]),
    );
  });

  it('lists renewals in the horizon, soonest first', () => {
    expect(renewalsDue(subs, '2026-12-05').map((s) => s.id)).toEqual(['a']);
    const missed = { ...subs[0], id: 'missed', next_billing_date: '2026-11-22' };
    const undated = { ...missed, id: 'unknown', next_billing_date: '' };
    expect(renewalsDue([...subs, missed, undated], '2026-12-05').map((s) => s.id)).toEqual([
      'missed',
      'a',
    ]);
  });

  it('counts cancellations in the window and the churn rate', () => {
    expect(cancelledSince(subs, '2026-10-29').map((s) => s.id)).toEqual(['d']);
    expect(churnRate(1, 3)).toBeCloseTo(0.25);
    expect(churnRate(0, 0)).toBeNull();
  });

  it('splits recurring revenue by plan', () => {
    expect(planMix([...subs, { ...subs[1]!, currency: 'USD', status: 'active' }], 'USD')).toEqual([
      { plan: 'Pro', currency: 'EGP', mrr: 100, count: 1 },
      { plan: 'Pro', currency: 'USD', mrr: 100, count: 1 },
      { plan: 'Basic', currency: 'USD', mrr: 30, count: 1 },
    ]);
  });

  it('offers only the steps a status allows and the viewer may take', () => {
    const all = () => true;
    expect(
      quickActions({ status: 'Active' }, ['pause', 'resume', 'cancel'], all).map((a) => a.id),
    ).toEqual(['pause', 'cancel']);
    expect(quickActions({ status: 'paused' }, ['resume', 'cancel'], all).map((a) => a.id)).toEqual([
      'resume',
      'cancel',
    ]);
    expect(quickActions({ status: 'cancelled' }, ['resume', 'cancel'], all)).toEqual([]);
    const asked: string[] = [];
    expect(
      quickActions({ status: 'active' }, ['pause'], (permission) => {
        asked.push(permission);
        return false;
      }),
    ).toEqual([]);
    expect(asked).toEqual(['customer_subscriptions:edit']);
  });

  it('words a billing cycle and keeps an unknown one as stored', () => {
    expect(cycleLabel('quarterly')).toBe('Quarterly');
    expect(cycleLabel('ANNUALLY')).toBe('Annually');
    expect(cycleLabel('weekly')).toBe('weekly');
    expect(cycleLabel(undefined)).toBe('');
  });

  it('says why a subscription that is due was not billed, until it is no longer due', () => {
    const due = (extra: Record<string, unknown>) => ({
      id: 'x',
      status: 'active',
      next_billing_date: '2026-11-20',
      raw_payload: { billing_problem: 'This customer is blocked.' },
      ...extra,
    });
    const words = 'Not billed. This customer is blocked.';
    expect(billingProblem(due({}), '2026-11-28')).toBe(words);
    expect(billingProblem(due({ status: 'overdue' }), '2026-11-28')).toBe(words);
    expect(billingProblem(due({ next_billing_date: '2026-12-20' }), '2026-11-28')).toBe('');
    expect(billingProblem(due({ status: 'paused' }), '2026-11-28')).toBe('');
    expect(billingProblem(due({ raw_payload: {} }), '2026-11-28')).toBe('');
    const waiting = { ...subs[0]!, ...due({}) };
    expect(renewalsDue([...subs, waiting], '2026-12-05').map((s) => s.id)).toEqual(['x', 'a']);
  });

  it('says why the dunning rule left a subscription as it is, and nothing about older answers', () => {
    const paused = (dunning: unknown) => ({ id: 'x', status: 'paused', raw_payload: { dunning } });
    expect(dunningNote(paused({ status: 'paused', reason: 'Unpaid for two weeks' }))).toBe(
      'Unpaid for two weeks.',
    );
    expect(
      dunningNote(
        paused({ status: 'paused', reason: 'max_retries_reached', problem: 'Nobody was told.' }),
      ),
    ).toBe('Max retries reached. Nobody was told.');
    expect(dunningNote(paused({ status: 'paused', reason: 'We waited two weeks.' }))).toBe(
      'We waited two weeks.',
    );
    expect(
      dunningNote(
        paused({ status: 'paused', reason: 'We waited two weeks.', resume_when_paid: true }),
      ),
    ).toBe('We waited two weeks. It starts again once the customer has paid.');
    expect(dunningNote(paused({ status: 'active', reason: 'Unpaid for two weeks' }))).toBe('');
    expect(dunningNote(paused(null))).toBe('');
    expect(dunningNote({ id: 'y', status: 'paused' })).toBe('');
  });
});
