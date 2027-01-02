import { erpModulePath } from '@erp/erpPaths';
import { addDays, isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { sortRowsBy } from '@erp/kit/sort';

/**
 * The timesheet approval queue: submitted timesheets grouped by the week
 * their period starts (Monday weeks, as the weekly grid counts them), with
 * the hours their counted entries add up to.
 */

export const SHEET_FIELDS = [
  'id',
  'name',
  'employee_id',
  'created_by_id',
  'period_start',
  'period_end',
  'status',
  'submitted_at',
] as const;

export const ENTRY_FIELDS = [
  'id',
  'timesheet_id',
  'employee_id',
  'work_date',
  'hours',
  'status',
  'source',
] as const;

export interface QueuedSheet {
  readonly id: string;
  readonly name: string;
  readonly employeeId: string;
  readonly createdById: string;
  readonly start: string | null;
  readonly end: string | null;
  readonly submittedAt: string;
}

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

/** The timesheet's record sheet on the Timesheets list. */
export function timesheetLink(id: string): string {
  return `${erpModulePath('timesheets', 'timesheets')}?record=${encodeURIComponent(id)}`;
}

export function toQueuedSheet(record: ErpRecord): QueuedSheet | null {
  const id = text(record.id);
  if (!id) return null;
  return {
    id,
    name: text(record['name']),
    employeeId: text(record['employee_id']),
    createdById: text(record['created_by_id']),
    start: isoDayOf(record['period_start']),
    end: isoDayOf(record['period_end']),
    submittedAt: text(record['submitted_at']),
  };
}

/** The Monday of the week `day` falls in. */
export function mondayOf(day: string): string {
  const weekday = new Date(`${day}T00:00:00Z`).getUTCDay();
  return addDays(day, weekday === 0 ? -6 : 1 - weekday);
}

function isAttendanceEntry(entry: ErpRecord): boolean {
  return text(entry['source']).toLowerCase() === 'attendance';
}

function entryDayKey(entry: ErpRecord): string {
  const day = isoDayOf(entry['work_date']) ?? text(entry['work_date']);
  return `${text(entry['timesheet_id'])}|${text(entry['employee_id'])}|${day}`;
}

/**
 * The entries that count toward pay, as payroll counts them: voided ones do
 * not, and on a day with a manual entry (even of 0 hours) the
 * attendance-created entry is superseded.
 */
export function countedEntries<T extends ErpRecord>(entries: readonly T[]): T[] {
  const live = entries.filter((entry) => text(entry['status']) !== 'voided');
  const manualDays = new Set(live.filter((e) => !isAttendanceEntry(e)).map(entryDayKey));
  return live.filter((entry) => !isAttendanceEntry(entry) || !manualDays.has(entryDayKey(entry)));
}

/** Hours per timesheet from the entries that count (`countedEntries`). */
export function hoursBySheet(entries: readonly ErpRecord[]): ReadonlyMap<string, number> {
  const out = new Map<string, number>();
  for (const entry of countedEntries(entries)) {
    const sheet = text(entry['timesheet_id']);
    if (!sheet) continue;
    const hours = Number(entry['hours']);
    if (!Number.isFinite(hours)) continue;
    out.set(sheet, (out.get(sheet) ?? 0) + hours);
  }
  return out;
}

export interface WeekGroup {
  /** Monday of the week, or `''` for timesheets without a period. */
  readonly week: string;
  readonly count: number;
}

/** Weeks with submitted timesheets, newest first. */
export function weekGroups(sheets: readonly QueuedSheet[]): WeekGroup[] {
  const counts = new Map<string, number>();
  for (const sheet of sheets) {
    const week = sheet.start ? mondayOf(sheet.start) : '';
    counts.set(week, (counts.get(week) ?? 0) + 1);
  }
  return [...counts.entries()]
    .map(([week, count]) => ({ week, count }))
    .sort((a, b) => b.week.localeCompare(a.week));
}

export function inWeek(sheet: QueuedSheet, week: string | null): boolean {
  if (week === null) return true;
  return (sheet.start ? mondayOf(sheet.start) : '') === week;
}

/** A timesheet whose employee or name contains `query` (any case); a blank query matches all. */
export function matchesSheet(sheet: QueuedSheet, employee: string, query: string): boolean {
  const q = query.trim().toLowerCase();
  return !q || employee.toLowerCase().includes(q) || sheet.name.toLowerCase().includes(q);
}

/** Hours the given timesheets hold, from `hoursBySheet`. */
export function sumHours(
  sheets: readonly QueuedSheet[],
  hours: ReadonlyMap<string, number>,
): number {
  return sheets.reduce((sum, sheet) => sum + (hours.get(sheet.id) ?? 0), 0);
}

/** Whole days since the earliest submission (0 for today); null with none. */
export function oldestWaitDays(sheets: readonly QueuedSheet[], now: Date): number | null {
  let oldest = Infinity;
  for (const sheet of sheets) {
    const at = Date.parse(sheet.submittedAt);
    if (Number.isFinite(at)) oldest = Math.min(oldest, at);
  }
  if (!Number.isFinite(oldest)) return null;
  return Math.max(0, Math.floor((now.getTime() - oldest) / 86_400_000));
}

export const QUEUE_SORTS = [
  '-period',
  'period',
  'employee',
  '-employee',
  'hours',
  '-hours',
  'submitted',
  '-submitted',
] as const;

export type QueueSort = (typeof QUEUE_SORTS)[number];

/**
 * The queue in `sort` order (`-` descending), each column read as the table
 * shows it (an unresolved employee as its "Employee" label). Ties keep the
 * queue's own order, so `-period` is the queue as read: newest period first,
 * longest waiting first. A timesheet without the figure sorts last.
 */
export function sortQueue(
  sheets: readonly QueuedSheet[],
  sort: QueueSort,
  nameOf: (employeeId: string) => string,
  hours: ReadonlyMap<string, number> | null,
): readonly QueuedSheet[] {
  return sortRowsBy(sheets, sort, {
    period: (sheet) => sheet.start,
    employee: (sheet) => nameOf(sheet.employeeId),
    hours: (sheet) => (hours ? (hours.get(sheet.id) ?? 0) : null),
    submitted: (sheet) => Date.parse(sheet.submittedAt),
  });
}
