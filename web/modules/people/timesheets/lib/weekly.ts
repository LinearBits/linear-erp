import { addDays, dayAxisLabel, isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { countedEntries, mondayOf } from './approvals';

/**
 * The weekly grid: the Monday-to-Sunday week being logged, the hours typed
 * per day, and the entries already logged on the chosen timesheet.
 */

export interface WeekDay {
  readonly date: string;
  readonly label: string;
  readonly weekend: boolean;
}

const WEEKDAY_NAMES = [
  'sunday',
  'monday',
  'tuesday',
  'wednesday',
  'thursday',
  'friday',
  'saturday',
];
// What the server counts as the weekend for a company that has set none.
const DEFAULT_WEEKEND: ReadonlySet<number> = new Set([5, 6]);

/** The company's weekend day names as weekday indexes (0 is Sunday); the server's default, Fri and Sat, when unread. */
export function weekendDays(names: readonly string[] | undefined): ReadonlySet<number> {
  if (!names) return DEFAULT_WEEKEND;
  return new Set(
    names.map((name) => WEEKDAY_NAMES.indexOf(name.toLowerCase())).filter((index) => index >= 0),
  );
}

/**
 * The Monday-to-Sunday week `day` falls in, each day named in the viewer's
 * language; `weekend` holds the weekday indexes (0 is Sunday) the company has off.
 */
export function weekOf(day: string, weekend: ReadonlySet<number> = DEFAULT_WEEKEND): WeekDay[] {
  const monday = mondayOf(day);
  return Array.from({ length: 7 }, (_, i) => {
    const date = addDays(monday, i);
    return { date, label: dayAxisLabel(date, 7), weekend: weekend.has((i + 1) % 7) };
  });
}

export function sheetWeek(
  sheet: ErpRecord | undefined,
  preferred: string,
  weekend: ReadonlySet<number>,
) {
  const start = isoDayOf(sheet?.['period_start']);
  const end = isoDayOf(sheet?.['period_end']);
  const day = start && preferred < start ? start : end && preferred > end ? end : preferred;
  const days = weekOf(day, weekend);
  const first = days[0]!.date;
  const last = days[6]!.date;
  return {
    first,
    last,
    days: days.filter(({ date }) => (!start || date >= start) && (!end || date <= end)),
    previous: !!start && start < first,
    next: !!end && end > last,
  };
}

export interface DayHours {
  readonly date: string;
  readonly hours: number;
}

/** The positive hours typed for `days`, in day order; blanks, zeros and junk are left out. */
export function hoursToLog(
  typed: Readonly<Record<string, string>>,
  days: readonly WeekDay[],
): DayHours[] {
  const out: DayHours[] = [];
  for (const day of days) {
    const hours = Number(typed[day.date]);
    if (Number.isFinite(hours) && hours > 0) out.push({ date: day.date, hours });
  }
  return out;
}

export const MAX_DAY_HOURS = 24;

/** Why a day's typed hours cannot be logged; null when blank or 0 to 24. */
export function dayHoursError(typed: string | undefined): string | null {
  if (typed === undefined || typed.trim() === '') return null;
  const hours = Number(typed);
  return Number.isFinite(hours) && hours >= 0 && hours <= MAX_DAY_HOURS
    ? null
    : `Enter 0–${MAX_DAY_HOURS} hours.`;
}

/** The typed hours with `dates` cleared (the days just logged). */
export function withoutDays(
  typed: Readonly<Record<string, string>>,
  dates: Iterable<string>,
): Record<string, string> {
  const kept = { ...typed };
  for (const date of dates) delete kept[date];
  return kept;
}

/** Hours across `rows`, leaving voided and superseded ones out. */
export function totalHours(
  rows: readonly {
    readonly hours: number;
    readonly voided?: boolean;
    readonly superseded?: boolean;
  }[],
): number {
  return rows.reduce((sum, row) => (row.voided || row.superseded ? sum : sum + row.hours), 0);
}

const SHEET_STATUS_LABELS: Readonly<Record<string, string>> = {
  draft: 'Draft',
  submitted: 'Awaiting approval',
  approved: 'Approved',
  rejected: 'Sent back',
  archived: 'Archived',
};

/** A timesheet's status, `draft` when the record has none. */
export function sheetStatus(record: ErpRecord | undefined): string {
  const status = record?.['status'];
  return typeof status === 'string' && status ? status : 'draft';
}

/** Only a draft or sent-back timesheet can be submitted. */
export function isSheetOpen(status: string): boolean {
  return status === 'draft' || status === 'rejected';
}

/** The server refuses new entries on a timesheet under review or approved. */
export function takesHours(status: string): boolean {
  return status !== 'submitted' && status !== 'approved';
}

/** "Awaiting approval" for `submitted`; an unknown status reads as itself. */
export function sheetStatusLabel(status: string): string {
  return SHEET_STATUS_LABELS[status] ?? status;
}

/** "Nadia Hassan · Week 12 (Awaiting approval)" for the timesheet picker, by whose it is. */
export function sheetOptionLabel(record: ErpRecord, employee = ''): string {
  const name = record['name'];
  const title = typeof name === 'string' && name ? name : String(record.id);
  const label = `${title} (${sheetStatusLabel(sheetStatus(record))})`;
  return employee ? `${employee} · ${label}` : label;
}

export interface LoggedEntry {
  readonly id: string;
  readonly day: string | null;
  readonly hours: number;
  /** A voided entry is listed but no longer counts. */
  readonly voided: boolean;
  /** An attendance entry on a day with a manual one: listed, but payroll pays the manual one. */
  readonly superseded: boolean;
}

/** Entries as the grid lists them: latest work day first, undated last. */
export function loggedEntries(records: readonly ErpRecord[]): LoggedEntry[] {
  const counted = new Set(countedEntries(records));
  return records
    .map((record) => {
      const hours = Number(record['hours'] ?? 0);
      const voided = record['status'] === 'voided';
      return {
        id: String(record.id),
        day: isoDayOf(record['work_date']),
        hours: Number.isFinite(hours) ? hours : 0,
        voided,
        superseded: !voided && !counted.has(record),
      };
    })
    .sort((a, b) => (b.day ?? '').localeCompare(a.day ?? ''));
}
