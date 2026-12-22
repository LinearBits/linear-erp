import { describe, expect, it } from 'vitest';
import {
  closeChecklist,
  closeSummary,
  defaultClosePeriod,
  latestSignOffs,
  periodActions,
  readPeriods,
  type CloseInputs,
} from './periodClose';
import { rangeTitle } from './periods';

const TODAY = '2026-11-28';

const PERIODS = readPeriods([
  {
    id: 'nov',
    name: 'November 2026',
    start_date: '2026-11-01',
    end_date: '2026-11-30',
    status: 'open',
  },
  {
    id: 'oct',
    name: 'October 2026',
    start_date: '2026-10-01',
    end_date: '2026-10-31T00:00:00Z',
    status: 'open',
  },
  {
    id: 'sep',
    name: 'September 2026',
    start_date: '2026-09-01',
    end_date: '2026-09-30',
    status: 'closed',
  },
  { id: 'aug', start_date: '2026-08-01', end_date: '2026-08-31', status: 'locked' },
]);

const LINKS: CloseInputs['links'] = {
  schedules: '/erp/finance/recurring-journals',
  journals: '/j',
  saleJournals: '/s',
  expenses: '/e',
  supplierCredits: '/c',
  trialBalance: '/t',
  subledger: '/r',
  depreciation: '/d',
  tax: '/x',
  bank: '/b',
};

describe('fiscal period close', () => {
  it('reads periods newest first and names unnamed ones by their dates', () => {
    expect(PERIODS.map((p) => p.id)).toEqual(['nov', 'oct', 'sep', 'aug']);
    expect(PERIODS[1]?.end).toBe('2026-10-31');
    expect(PERIODS[3]?.name).toBe(rangeTitle('2026-08-01', '2026-08-31'));
    expect(PERIODS[3]?.name).not.toContain('2026-08-01');
  });

  it('reviews the oldest ended open period first, else the current one', () => {
    expect(defaultClosePeriod(PERIODS, TODAY)?.id).toBe('oct');
    expect(
      defaultClosePeriod(
        PERIODS.filter((p) => p.id !== 'oct'),
        TODAY,
      )?.id,
    ).toBe('nov');
    expect(defaultClosePeriod([], TODAY)).toBeNull();
  });

  it('lists every loose end of an ended period', () => {
    const checks = closeChecklist({
      period: PERIODS[1]!,
      today: TODAY,
      unpostedJournals: 2,
      pendingSaleJournals: 1,
      pendingExpenses: 1,
      unpaidExpenses: 3,
      draftSupplierCredits: 2,
      trialBalanced: false,
      trialDifference: -12.5,
      subledgerBalanced: false,
      activeSchedules: 4,
      lastDepreciationMonth: '2026-09',
      links: LINKS,
    });
    expect(checks.map((c) => [c.key, c.state])).toEqual([
      ['journals', 'warn'],
      ['sale-journals', 'bad'],
      ['expenses', 'warn'],
      ['supplier-credits', 'warn'],
      ['trial', 'bad'],
      ['subledger', 'warn'],
      ['depreciation', 'warn'],
      ['bank', 'unknown'],
    ]);
    expect(checks.find((c) => c.key === 'trial')?.detail).toContain('12.50');
    expect(checks.find((c) => c.key === 'depreciation')?.detail).toContain(
      'Run depreciation for 2026-10',
    );
    expect(closeSummary(checks)).toEqual({ done: 0, total: 8, blockers: 2, warnings: 5 });
  });

  it('passes a clean period and leaves out what it could not read', () => {
    const checks = closeChecklist({
      period: PERIODS[1]!,
      today: TODAY,
      unpostedJournals: 0,
      trialBalanced: true,
      activeSchedules: 2,
      lastDepreciationMonth: '2026-10',
      links: LINKS,
    });
    expect(checks.map((c) => [c.key, c.state])).toEqual([
      ['journals', 'ok'],
      ['trial', 'ok'],
      ['depreciation', 'ok'],
      ['bank', 'unknown'],
    ]);
    const unread = closeChecklist({ period: PERIODS[1]!, today: TODAY, links: LINKS });
    expect(unread.filter((c) => c.state === 'unknown').map((c) => c.key)).toEqual([
      'journals',
      'trial',
      'bank',
    ]);
  });

  it('reads the bank statements signed off to the period end', () => {
    const bank = (signedOffTo?: readonly string[]) =>
      closeChecklist({ period: PERIODS[1]!, today: TODAY, links: LINKS, signedOffTo }).find(
        (c) => c.key === 'bank',
      );
    expect(bank([])?.state).toBe('unknown');
    expect(bank(['2026-10-31', '2026-11-05'])?.state).toBe('ok');
    const behind = bank(['2026-10-31', '2026-09-30', '2026-10-15']);
    expect(behind).toMatchObject({ state: 'warn', count: 2 });
    expect(behind?.detail).toContain('2026-09-30');
    expect(
      latestSignOffs([
        { account_id: 'a', statement_date: '2026-10-31T00:00:00Z' },
        { account_id: 'b', statement_date: '2026-09-30' },
        { account_id: 'a', statement_date: '2026-09-30' },
      ]),
    ).toEqual(['2026-10-31', '2026-09-30']);
  });

  it('lists the copies and reversals a period still waits for', () => {
    const review = (schedules: NonNullable<CloseInputs['schedules']>) =>
      closeChecklist({ period: PERIODS[1]!, today: TODAY, links: LINKS, schedules }).find(
        (c) => c.key === 'schedules',
      );
    expect(review({ unposted: 2, unwritten: 0, unreversed: 1 })).toMatchObject({
      state: 'warn',
      count: 3,
      detail: 'The period still waits for 2 copies to post, 1 accrual not reversed.',
      to: LINKS.schedules,
    });
    expect(review({ unposted: 0, unwritten: 0, unreversed: 0 })?.state).toBe('ok');
  });

  it('warns before closing a period that has not ended', () => {
    const checks = closeChecklist({
      period: PERIODS[0]!,
      today: TODAY,
      unpostedJournals: 0,
      trialBalanced: true,
      links: LINKS,
    });
    expect(checks[0]).toMatchObject({ key: 'ended', state: 'warn' });
  });

  it('offers the lifecycle step each status allows', () => {
    expect(periodActions('open')).toEqual(['close']);
    expect(periodActions('closed')).toEqual(['reopen', 'lock']);
    expect(periodActions('locked')).toEqual([]);
  });
});
