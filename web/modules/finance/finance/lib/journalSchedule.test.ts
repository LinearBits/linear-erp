import { describe, expect, it } from 'vitest';
import {
  copiesText,
  copyDates,
  defaultNextDate,
  firstOfNextMonth,
  NO_SCHEDULE,
  reviewSchedules,
  scheduleOf,
  scheduleProblems,
  scheduleSummary,
  spreadPlan,
  type ScheduledJournal,
} from './journalSchedule';

const monthly = (nextDate: string, endDate = '') => ({
  ...NO_SCHEDULE,
  frequency: 'monthly' as const,
  nextDate,
  endDate,
});

describe('the dates of a repeating journal', () => {
  it('keep the journal’s day of the month through a short February', () => {
    expect(defaultNextDate('2026-01-30', 'monthly')).toBe('2026-02-28');
    expect(copyDates(monthly('2026-02-28'), '2026-01-30', 3)).toEqual([
      '2026-02-28',
      '2026-03-30',
      '2026-04-30',
    ]);
  });

  it('stay on month ends, and start afresh from another day', () => {
    expect(copyDates(monthly('2026-02-28'), '2026-01-31', 3)).toEqual([
      '2026-02-28',
      '2026-03-31',
      '2026-04-30',
    ]);
    expect(copyDates(monthly('2026-02-15'), '2026-01-31', 2)).toEqual(['2026-02-15', '2026-03-15']);
  });

  it('cross the year by quarters and years, and end on the last date', () => {
    expect(defaultNextDate('2026-11-30', 'quarterly')).toBe('2027-02-28');
    expect(defaultNextDate('2028-02-29', 'yearly')).toBe('2029-02-28');
    expect(copyDates(monthly('2026-02-01', '2026-03-01'), '2026-01-01', 10)).toHaveLength(2);
    expect(firstOfNextMonth('2026-12-31')).toBe('2027-01-01');
  });

  it('have none without a date', () => {
    expect(defaultNextDate('', 'monthly')).toBe('');
    expect(copyDates(monthly(''), '2026-01-01', 3)).toEqual([]);
  });
});

describe('spreading a cost', () => {
  it('gives the last copy what rounding left over', () => {
    const plan = spreadPlan(1000, 3, '2026-01-31', 2);
    expect(plan).toMatchObject({
      part: 333.33,
      last: 333.34,
      schedule: { nextDate: '2026-02-28', endDate: '2026-03-31', lastAmount: 333.34 },
    });
    expect(plan!.part * 2 + plan!.last).toBeCloseTo(1000, 10);
  });

  it('has no odd last copy when the parts come out even, whatever the decimals', () => {
    expect(spreadPlan(1200, 12, '2026-01-01', 2)).toMatchObject({ part: 100, last: 0 });
    expect(spreadPlan(1000, 3, '2026-01-01', 0)).toMatchObject({ part: 333, last: 334 });
    expect(spreadPlan(10, 3, '2026-01-01', 3)).toMatchObject({ part: 3.333, last: 3.334 });
  });

  it('refuses one month, no cost, or parts under a cent', () => {
    expect(spreadPlan(1000, 1, '2026-01-01', 2)).toBeNull();
    expect(spreadPlan(0, 12, '2026-01-01', 2)).toBeNull();
    expect(spreadPlan(0.05, 12, '2026-01-01', 2)).toBeNull();
    expect(spreadPlan(1000, Number.NaN, '2026-01-01', 2)).toBeNull();
  });
});

describe('a journal’s schedule', () => {
  it('is read from the record, and is none once it stopped', () => {
    const record = {
      is_recurring: true,
      recurring_frequency: 'monthly',
      recurring_next_date: '2026-02-28T00:00:00Z',
      recurring_end_date: null,
      recurring_auto_post: true,
      recurring_last_amount: null,
      total_debit: 100,
      auto_reverse_on: '2026-02-01',
    };
    expect(scheduleOf(record)).toMatchObject({
      frequency: 'monthly',
      nextDate: '2026-02-28',
      endDate: '',
      autoPost: true,
      reverseOn: '2026-02-01',
    });
    expect(scheduleOf({ ...record, is_recurring: false })).toEqual({
      ...NO_SCHEDULE,
      reverseOn: '2026-02-01',
    });
  });

  it('names what the server would refuse', () => {
    expect(scheduleProblems(monthly('2026-01-31'), '2026-01-31').nextDate).toMatch(/after this/);
    expect(scheduleProblems(monthly('2026-02-28', '2026-02-01'), '2026-01-31').endDate).toMatch(
      /before/,
    );
    expect(
      scheduleProblems({ ...NO_SCHEDULE, reverseOn: '2026-01-31' }, '2026-01-31').reverseOn,
    ).toMatch(/after its own date/);
    expect(scheduleProblems(NO_SCHEDULE, '2026-01-31')).toEqual({});
  });

  it('says what will be written, and that late copies come at once', () => {
    expect(copiesText(monthly('2026-02-28', '2026-06-30'), '2026-01-31', '2026-01-31')).toMatch(
      /^5 copies dated .*, up to /,
    );
    expect(copiesText(monthly('2026-02-28'), '2026-01-31', '2026-04-02')).toMatch(
      /2 of these dates have already come/,
    );
  });

  it('is summed up in words', () => {
    expect(scheduleSummary(monthly('2026-02-28'), 'posted')[0]).toMatch(/wait as drafts/);
    expect(scheduleSummary(monthly('2027-01-31', '2026-12-31'), 'posted')[0]).toMatch(/finished/);
    expect(scheduleSummary({ ...NO_SCHEDULE, reverseOn: '2026-02-01' }, 'draft')[0]).toMatch(
      /once it is posted/,
    );
    expect(scheduleSummary({ ...NO_SCHEDULE, reverseOn: '2026-02-01' }, 'reversed')).toEqual([]);
  });
});

describe('a period’s review', () => {
  const journal = (patch: Partial<ScheduledJournal>): ScheduledJournal => ({
    journal_id: 'j',
    status: 'draft',
    journal_date: '2026-02-28',
    amount: 1,
    ...patch,
  });

  it('counts what is due by the period end, and nothing after today', () => {
    const review = reviewSchedules(
      {
        today: '2026-03-10',
        unposted: [journal({}), journal({ journal_date: '2026-03-31' })],
        repeating: [
          journal({ next_date: '2026-02-20' }),
          journal({ next_date: '2026-03-31' }),
          journal({ finished: true }),
        ],
        reversals: [journal({ reverse_on: '2026-02-01' }), journal({ reverse_on: '2026-03-01' })],
      },
      { start: '2026-02-01', end: '2026-02-28' },
    );
    expect(review).toEqual({ unposted: 1, unwritten: 1, unreversed: 1 });
  });
});
