import { describe, expect, it } from 'vitest';
import type { OpenItem } from './aging';
import {
  agingBuckets,
  daysPayablesOutstanding,
  daysSalesOutstanding,
  dsoTone,
  dueWithin,
  formatDays,
  formatRunway,
  monthlyBurn,
  runwayMonths,
  runwayTone,
} from './kpis';

const AS_OF = '2026-11-28';

function item(overrides: Partial<OpenItem>): OpenItem {
  return {
    kind: 'invoice',
    id: 'i',
    type: 'sales',
    number: 'INV-1',
    party_id: 'p',
    party_name: 'Party',
    date: '2026-11-01',
    due_date: '2026-11-30',
    amount: 100,
    currency: 'USD',
    foreign_amount: 100,
    ...overrides,
  };
}

describe('finance KPIs', () => {
  it('computes DSO and DPO over a window, null without activity', () => {
    expect(daysSalesOutstanding(30_000, 90_000, 90)).toBe(30);
    expect(daysSalesOutstanding(-50, 90_000, 90)).toBe(0);
    expect(daysSalesOutstanding(1_000, 0, 90)).toBeNull();
    expect(daysPayablesOutstanding(20_000, 60_000, 90)).toBe(30);
    expect(daysPayablesOutstanding(20_000, 0, 90)).toBeNull();
    expect(daysPayablesOutstanding(20_000, 60_000, 0)).toBeNull();
  });

  it('burns only when cash fell, and runs out of runway at that pace', () => {
    expect(monthlyBurn(-30_000, 3)).toBe(10_000);
    expect(monthlyBurn(12_000, 3)).toBe(0);
    expect(monthlyBurn(-30_000, 0)).toBe(0);
    expect(runwayMonths(50_000, 10_000)).toBe(5);
    expect(runwayMonths(-5, 10_000)).toBe(0);
    expect(runwayMonths(50_000, 0)).toBeNull();
  });

  it('tones and formats the figures', () => {
    expect(dsoTone(null)).toBe('neutral');
    expect(dsoTone(30)).toBe('good');
    expect(dsoTone(50)).toBe('warn');
    expect(dsoTone(75)).toBe('bad');
    expect(runwayTone(null)).toBe('good');
    expect(runwayTone(2)).toBe('bad');
    expect(runwayTone(4)).toBe('warn');
    expect(runwayTone(12)).toBe('neutral');
    expect(formatDays(null)).toBe('—');
    expect(formatDays(1.2)).toBe('1 day');
    expect(formatDays(41.6)).toBe('42 days');
    expect(formatRunway(null)).toBe('No burn');
    expect(formatRunway(4.26)).toBe('4.3 months');
    expect(formatRunway(1)).toBe('1 month');
    expect(formatRunway(18.4)).toBe('18 months');
    expect(formatRunway(200)).toBe('10+ years');
  });

  it('ages open items into the aging columns, credits included', () => {
    const items = [
      item({ id: 'a', due_date: '2026-12-10', amount: 100 }),
      item({ id: 'b', due_date: '2026-11-10', amount: 50 }),
      item({ id: 'c', due_date: '2026-07-01', amount: 25 }),
      item({ id: 'd', kind: 'payment', type: 'receipt', date: '2026-11-27', amount: -10 }),
    ];
    expect(agingBuckets(items, AS_OF, [30, 60, 90])).toEqual([100, 40, 0, 0, 25]);
  });

  it('lists what falls due this week, soonest first', () => {
    const items = [
      item({ id: 'later', due_date: '2026-12-20' }),
      item({ id: 'friday', due_date: '2026-12-04', amount: 40 }),
      item({ id: 'today', due_date: AS_OF, amount: 10 }),
      item({ id: 'late', due_date: '2026-11-20' }),
      item({ id: 'credit', due_date: '2026-11-29', amount: -5 }),
    ];
    expect(dueWithin(items, AS_OF, 7).map((i) => i.id)).toEqual(['today', 'friday']);
  });
});
