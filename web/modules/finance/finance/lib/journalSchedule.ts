import { dayMediumLabel, isIsoDay } from '@erp/kit/days';
import type { ErpFieldOption } from '@erp/kit/entity';
import { countOf } from '@erp/kit/format';

/**
 * What a manual journal does by itself: the server's daily job writes copies
 * of a repeating journal (drafts, or posted ones) and reverses a journal on
 * the day set for it. The dates here follow the server's rule
 * (`recurring_journals.go`): a schedule keeps its day of the month, a month
 * end stays a month end, and a shorter month takes its last day.
 */

export type Frequency = 'monthly' | 'quarterly' | 'yearly';

export const FREQUENCIES: readonly (ErpFieldOption & { readonly value: Frequency })[] = [
  { value: 'monthly', label: 'Monthly' },
  { value: 'quarterly', label: 'Quarterly' },
  { value: 'yearly', label: 'Yearly' },
];

const MONTHS: Readonly<Record<Frequency, number>> = { monthly: 1, quarterly: 3, yearly: 12 };

/** A journal as `getJournalSchedules` and the schedule functions answer it. */
export interface ScheduledJournal {
  readonly journal_id: string;
  readonly journal_number?: string;
  readonly description?: string;
  readonly status: string;
  readonly journal_date: string;
  readonly amount: number;
  readonly source_id?: string;
  readonly frequency?: Frequency;
  readonly next_date?: string;
  readonly end_date?: string;
  readonly upcoming?: readonly string[];
  readonly finished?: boolean;
  readonly auto_post?: boolean;
  readonly last_amount?: number;
  readonly last_written?: string;
  readonly reverse_on?: string;
  readonly problem?: string;
}

export interface JournalSchedules {
  readonly today: string;
  readonly repeating: readonly ScheduledJournal[];
  readonly unposted: readonly ScheduledJournal[];
  readonly reversals: readonly ScheduledJournal[];
  readonly truncated?: boolean;
}

/** A journal's schedule as edited. An empty `frequency` does not repeat, an empty day is not set. */
export interface ScheduleDraft {
  readonly frequency: Frequency | '';
  readonly nextDate: string;
  readonly endDate: string;
  readonly autoPost: boolean;
  /** What the last copy posts when a spread cost leaves a remainder, for parts of `partAmount`. */
  readonly lastAmount: number;
  readonly partAmount: number;
  readonly reverseOn: string;
}

export const NO_SCHEDULE: ScheduleDraft = {
  frequency: '',
  nextDate: '',
  endDate: '',
  autoPost: false,
  lastAmount: 0,
  partAmount: 0,
  reverseOn: '',
};

const day = (value: unknown): string => (typeof value === 'string' ? value.slice(0, 10) : '');

/** The schedule stored on a journal. */
export function scheduleOf(record: Readonly<Record<string, unknown>> | undefined): ScheduleDraft {
  if (!record) return NO_SCHEDULE;
  const reverseOn = day(record['auto_reverse_on']);
  const frequency = FREQUENCIES.find((f) => f.value === record['recurring_frequency'])?.value;
  if (record['is_recurring'] !== true || !frequency) return { ...NO_SCHEDULE, reverseOn };
  return {
    frequency,
    nextDate: day(record['recurring_next_date']),
    endDate: day(record['recurring_end_date']),
    autoPost: record['recurring_auto_post'] === true,
    lastAmount: Number(record['recurring_last_amount'] ?? 0) || 0,
    partAmount: Number(record['total_debit'] ?? 0) || 0,
    reverseOn,
  };
}

export function sameRepeat(a: ScheduleDraft, b: ScheduleDraft): boolean {
  return (
    a.frequency === b.frequency &&
    (a.frequency === '' ||
      (a.nextDate === b.nextDate &&
        a.endDate === b.endDate &&
        a.autoPost === b.autoPost &&
        a.lastAmount === b.lastAmount))
  );
}

export const sameSchedule = (a: ScheduleDraft, b: ScheduleDraft): boolean =>
  sameRepeat(a, b) && a.reverseOn === b.reverseOn;

const pad = (n: number, width = 2) => String(n).padStart(width, '0');
const daysIn = (year: number, month: number) => new Date(Date.UTC(year, month, 0)).getUTCDate();

const parts = (iso: string) => ({
  year: Number(iso.slice(0, 4)),
  month: Number(iso.slice(5, 7)),
  date: Number(iso.slice(8, 10)),
});

function anchorOf(iso: string, kept = 0): number {
  const { year, month, date } = parts(iso);
  const last = daysIn(year, month);
  if (kept > 0 && date === Math.min(kept, last)) return kept;
  return date === last ? 31 : date;
}

function monthsLater(iso: string, months: number, anchor: number): string {
  const { year, month } = parts(iso);
  const index = year * 12 + (month - 1) + months;
  const y = Math.floor(index / 12);
  const m = (index % 12) + 1;
  return `${pad(y, 4)}-${pad(m)}-${pad(Math.min(anchor, daysIn(y, m)))}`;
}

/** The first copy's date when none is picked: one period after the journal's own. */
export function defaultNextDate(journalDate: string, frequency: Frequency): string {
  return isIsoDay(journalDate)
    ? monthsLater(journalDate, MONTHS[frequency], anchorOf(journalDate))
    : '';
}

/** The first of the month after the journal's: when a month-end accrual is usually reversed. */
export function firstOfNextMonth(journalDate: string): string {
  return isIsoDay(journalDate) ? monthsLater(journalDate, 1, 1) : '';
}

/** The dates of the first `limit` copies. */
export function copyDates(
  schedule: Pick<ScheduleDraft, 'frequency' | 'nextDate' | 'endDate'>,
  journalDate: string,
  limit: number,
): string[] {
  const { frequency, nextDate, endDate } = schedule;
  if (!frequency || !isIsoDay(nextDate)) return [];
  const anchor = anchorOf(nextDate, isIsoDay(journalDate) ? anchorOf(journalDate) : 0);
  const out: string[] = [];
  for (let next = nextDate; out.length < limit && (!endDate || next <= endDate);) {
    out.push(next);
    next = monthsLater(next, MONTHS[frequency], anchor);
  }
  return out;
}

/** What the server would refuse about a schedule. */
export function scheduleProblems(
  schedule: ScheduleDraft,
  journalDate: string,
): { readonly nextDate?: string; readonly endDate?: string; readonly reverseOn?: string } {
  const out: { nextDate?: string; endDate?: string; reverseOn?: string } = {};
  if (schedule.frequency) {
    if (!isIsoDay(schedule.nextDate)) out.nextDate = 'Pick the date of the next copy.';
    else if (schedule.nextDate <= journalDate)
      out.nextDate = 'The next copy is dated after this journal.';
    if (schedule.endDate && schedule.endDate < schedule.nextDate)
      out.endDate = 'The last date is before the next copy.';
  }
  if (schedule.reverseOn && schedule.reverseOn <= journalDate)
    out.reverseOn = 'It reverses on a day after its own date.';
  return out;
}

/** The copies a schedule will write, in words. */
export function copiesText(schedule: ScheduleDraft, journalDate: string, today: string): string {
  const shown = 3;
  const dates = copyDates(schedule, journalDate, 600);
  const first = dates.slice(0, shown).map(dayMediumLabel);
  if (first.length === 0) return 'No copy falls on or before the last date.';
  const copies = schedule.endDate ? countOf(dates.length, 'copy', 'copies') : 'Copies';
  const list = `${copies} dated ${first.join(', ')}${dates.length > shown ? (schedule.endDate ? `, up to ${dayMediumLabel(dates.at(-1) ?? '')}` : ' and so on') : ''}.`;
  const past = dates.filter((d) => d <= today).length;
  return past > 0
    ? `${list} ${past === 1 ? 'One of these dates has' : `${past} of these dates have`} already come, so ${past === 1 ? 'that copy is' : 'those copies are'} written within a day.`
    : list;
}

/** A stored schedule in one sentence each for its repeat and its reversal. */
export function scheduleSummary(schedule: ScheduleDraft, status: string): string[] {
  const out: string[] = [];
  if (schedule.frequency) {
    const label = FREQUENCIES.find((f) => f.value === schedule.frequency)?.label.toLowerCase();
    if (schedule.endDate && schedule.nextDate > schedule.endDate) {
      out.push(`It repeated ${label} until ${dayMediumLabel(schedule.endDate)}. That is finished.`);
    } else {
      out.push(
        `Repeats ${label}, next on ${dayMediumLabel(schedule.nextDate)}${schedule.endDate ? `, until ${dayMediumLabel(schedule.endDate)}` : ''}. ${
          schedule.autoPost
            ? 'Copies are posted by themselves.'
            : 'Copies wait as drafts for you to post.'
        }`,
      );
    }
  }
  if (schedule.reverseOn && status !== 'reversed') {
    out.push(
      `Reverses by itself on ${dayMediumLabel(schedule.reverseOn)}${status === 'posted' ? '' : ' once it is posted'}.`,
    );
  }
  return out;
}

export interface SpreadPlan {
  /** What this journal and each copy post. */
  readonly part: number;
  /** What the last one posts, when the parts do not add up; 0 when they do. */
  readonly last: number;
  readonly schedule: ScheduleDraft;
}

/**
 * A cost spread evenly over `months`: this journal posts the first part and a
 * monthly copy each of the others, the last carrying what rounding left over.
 */
export function spreadPlan(
  total: number,
  months: number,
  journalDate: string,
  decimals: number,
): SpreadPlan | null {
  const scale = 10 ** decimals;
  const minor = Math.round(total * scale);
  if (!isIsoDay(journalDate) || !Number.isInteger(months) || months < 2 || months > 600)
    return null;
  const partMinor = Math.floor(minor / months);
  if (partMinor < 1) return null;
  const lastMinor = minor - partMinor * (months - 1);
  const nextDate = defaultNextDate(journalDate, 'monthly');
  const dates = copyDates({ frequency: 'monthly', nextDate, endDate: '' }, journalDate, months - 1);
  const part = partMinor / scale;
  const last = lastMinor === partMinor ? 0 : lastMinor / scale;
  return {
    part,
    last,
    schedule: {
      ...NO_SCHEDULE,
      frequency: 'monthly',
      nextDate,
      endDate: dates.at(-1) ?? '',
      lastAmount: last,
      partAmount: part,
    },
  };
}

export interface ScheduleReview {
  /** Copies dated in the period that are still drafts or waiting for approval. */
  readonly unposted: number;
  /** Copies the job has yet to write that are dated in the period. */
  readonly unwritten: number;
  /** Journals that should have reversed by the period end and have not. */
  readonly unreversed: number;
}

/** What is open in a fiscal period among the journals that act by themselves. */
export function reviewSchedules(
  schedules: JournalSchedules,
  period: { readonly start: string; readonly end: string },
): ScheduleReview {
  const until = period.end < schedules.today ? period.end : schedules.today;
  return {
    unposted: schedules.unposted.filter(
      (j) => j.journal_date >= period.start && j.journal_date <= period.end,
    ).length,
    unwritten: schedules.repeating.filter((j) => j.next_date && j.next_date <= until).length,
    unreversed: schedules.reversals.filter((j) => j.reverse_on && j.reverse_on <= until).length,
  };
}
