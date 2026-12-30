import {
  addDays,
  isIsoDay,
  localDayStart,
  localHourOf,
  localIsoDay,
  weekStartOf,
} from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { NO_SHOW_GRACE_MS, OPEN_APPOINTMENT } from './statuses';

/**
 * The bookings calendar on the company's calendar days (the viewer's own
 * outside a workspace): a day or a week (Sunday to Saturday, as the linear-erp
 * scheduling presets count it). An anchor is the instant its day starts, and
 * every step is taken on the day itself, never on the clock.
 */
export type CalendarView = 'day' | 'week';

export interface CalendarRange {
  /** Inclusive start (the instant the first day starts). */
  readonly from: Date;
  /** Exclusive end (the instant the day after the last one starts). */
  readonly to: Date;
  /** `YYYY-MM-DD` of every day shown. */
  readonly days: readonly string[];
}

function dayStart(day: string): Date {
  return new Date(localDayStart(day));
}

/** The start of the Sunday on or before the day `date` falls on. */
export function startOfWeek(date: Date): Date {
  return dayStart(weekStartOf(localIsoDay(date)));
}

export function calendarRange(anchor: Date, view: CalendarView): CalendarRange {
  const day = localIsoDay(anchor);
  const first = view === 'week' ? weekStartOf(day) : day;
  const count = view === 'week' ? 7 : 1;
  const days = Array.from({ length: count }, (_, i) => addDays(first, i));
  return { from: dayStart(first), to: dayStart(addDays(first, count)), days };
}

/** The start of a `?date=YYYY-MM-DD` param's day, else of today. */
export function anchorFrom(param: string | null, now: Date = new Date()): Date {
  return dayStart(param && isIsoDay(param) ? param : localIsoDay(now));
}

/** The anchor one day or one week earlier (`-1`) or later (`1`). */
export function shiftAnchor(anchor: Date, view: CalendarView, step: number): Date {
  return dayStart(addDays(localIsoDay(anchor), step * (view === 'week' ? 7 : 1)));
}

function parseInstant(value: unknown): Date | null {
  if (typeof value !== 'string' || !value.trim()) return null;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? null : date;
}

/** The local day a record starts on, from its `startKey` timestamp. */
function recordDay(record: ErpRecord, startKey: string): string | null {
  const start = parseInstant(record[startKey]);
  return start ? localIsoDay(start) : null;
}

/** Records grouped by the local day they start on, each day sorted by start. */
export function bucketByDay(
  records: readonly ErpRecord[],
  startKey: string,
): ReadonlyMap<string, readonly ErpRecord[]> {
  const out = new Map<string, ErpRecord[]>();
  for (const record of records) {
    const day = recordDay(record, startKey);
    if (!day) continue;
    const list = out.get(day);
    if (list) list.push(record);
    else out.set(day, [record]);
  }
  const at = (r: ErpRecord) => parseInstant(r[startKey])?.getTime() ?? 0;
  for (const list of out.values()) list.sort((a, b) => at(a) - at(b));
  return out;
}

/** Records grouped by the hour of the company's day they start in (0–23). */
export function bucketByHour(
  records: readonly ErpRecord[],
  startKey: string,
): ReadonlyMap<number, readonly ErpRecord[]> {
  const out = new Map<number, ErpRecord[]>();
  for (const record of records) {
    const start = parseInstant(record[startKey]);
    if (!start) continue;
    const { hour } = localHourOf(start);
    const list = out.get(hour);
    if (list) list.push(record);
    else out.set(hour, [record]);
  }
  return out;
}

/** Hours the day view lists: the working day, widened to fit every booking. */
export function dayHours(
  records: readonly ErpRecord[],
  startKey: string,
  workday: readonly [number, number] = [8, 18],
): number[] {
  let first = workday[0];
  let last = workday[1];
  for (const record of records) {
    const start = parseInstant(record[startKey]);
    if (!start) continue;
    const { hour } = localHourOf(start);
    first = Math.min(first, hour);
    last = Math.max(last, hour);
  }
  return Array.from({ length: last - first + 1 }, (_, i) => first + i);
}

/** "45 min", "1 h", "1 h 30 min"; empty when either end is missing or out of order. */
export function durationLabel(start: unknown, end: unknown): string {
  const from = parseInstant(start);
  const to = parseInstant(end);
  if (!from || !to) return '';
  const minutes = Math.round((to.getTime() - from.getTime()) / 60_000);
  if (minutes <= 0) return '';
  const hours = Math.floor(minutes / 60);
  const rest = minutes % 60;
  if (!hours) return `${rest} min`;
  return rest ? `${hours} h ${rest} min` : `${hours} h`;
}

function statusOf(record: ErpRecord): string {
  return String(record['status'] ?? '').toLowerCase();
}

/** Which appointments the calendar lists: all, the open ones, or the settled ones. */
export type StatusView = 'all' | 'open' | 'done' | 'unconfirmed' | 'no_show';

export function inStatusView(record: ErpRecord, view: StatusView): boolean {
  if (view === 'all') return true;
  const status = statusOf(record);
  if (view === 'unconfirmed') return status === 'scheduled' || status === 'draft';
  if (view === 'no_show') return status === 'no_show';
  const open = OPEN_APPOINTMENT.includes(status);
  return view === 'open' ? open : !open;
}

/**
 * Whether the server would accept `markNoShow` now: scheduled or confirmed,
 * and the start plus the grace has passed.
 */
export function canMarkNoShow(
  record: ErpRecord,
  now: Date = new Date(),
  graceMs: number = NO_SHOW_GRACE_MS,
): boolean {
  const status = statusOf(record);
  if (status !== 'scheduled' && status !== 'confirmed') return false;
  const start = parseInstant(record['appointment_start']);
  return start !== null && now.getTime() >= start.getTime() + graceMs;
}

export interface BookingStats {
  readonly total: number;
  readonly confirmed: number;
  /** Draft or scheduled: still to confirm. */
  readonly unconfirmed: number;
  readonly completed: number;
  readonly cancelled: number;
  readonly noShow: number;
  /** Still to happen (open and starting after `now`). */
  readonly upcoming: number;
  /** No-shows among the bookings that reached their time (0–1), or null. */
  readonly noShowRate: number | null;
}

export function bookingStats(records: readonly ErpRecord[], now: Date = new Date()): BookingStats {
  let confirmed = 0;
  let unconfirmed = 0;
  let completed = 0;
  let cancelled = 0;
  let noShow = 0;
  let upcoming = 0;
  for (const record of records) {
    const status = statusOf(record);
    if (status === 'confirmed') confirmed++;
    else if (status === 'draft' || status === 'scheduled') unconfirmed++;
    else if (status === 'completed') completed++;
    else if (status === 'cancelled') cancelled++;
    else if (status === 'no_show') noShow++;
    const start = parseInstant(record['appointment_start']);
    const open = status === 'draft' || status === 'scheduled' || status === 'confirmed';
    if (open && start && start.getTime() > now.getTime()) upcoming++;
  }
  const attended = completed + noShow;
  return {
    total: records.length,
    confirmed,
    unconfirmed,
    completed,
    cancelled,
    noShow,
    upcoming,
    noShowRate: attended > 0 ? noShow / attended : null,
  };
}
