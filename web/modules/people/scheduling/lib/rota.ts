import { addDays, localDayStart, localHourOf, localIsoDay, weekStartOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';

/**
 * The week rota: shifts laid out per employee per day, on the company's
 * calendar days and hours (the viewer's own outside a workspace), Sunday to
 * Saturday (as linear-erp's schedule presets count a week).
 */

/** The start of the Sunday on or before the day the instant `date` falls on. */
export function weekStart(date: Date): Date {
  return new Date(localDayStart(weekStartOf(localIsoDay(date))));
}

/** The seven days from the day the instant `start` falls on. */
export function weekDays(start: Date): string[] {
  const first = localIsoDay(start);
  return Array.from({ length: 7 }, (_, i) => addDays(first, i));
}

function text(record: ErpRecord, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value.trim() : '';
}

function instant(record: ErpRecord, key: string): number | null {
  const at = Date.parse(text(record, key));
  return Number.isFinite(at) ? at : null;
}

/** Hours a shift lasts; 0 when its times are missing or out of order. */
export function shiftHours(shift: ErpRecord): number {
  const start = instant(shift, 'shift_start');
  const end = instant(shift, 'shift_end');
  if (start === null || end === null || end <= start) return 0;
  return (end - start) / 3_600_000;
}

/** The local day a shift starts on. */
function shiftDay(shift: ErpRecord): string | null {
  const start = instant(shift, 'shift_start');
  return start === null ? null : localIsoDay(new Date(start));
}

/** How many of the shifts start on one of `days` (cancelled ones too). */
export function shiftsStartingIn(shifts: readonly ErpRecord[], days: readonly string[]): number {
  const inWeek = new Set(days);
  let count = 0;
  for (const shift of shifts) {
    const day = shiftDay(shift);
    if (day && inWeek.has(day)) count++;
  }
  return count;
}

/** Ids of shifts that overlap another live shift of the same employee. */
export function overlappingShifts(shifts: readonly ErpRecord[]): ReadonlySet<string> {
  const byEmployee = new Map<string, ErpRecord[]>();
  for (const shift of shifts) {
    if (text(shift, 'status').toLowerCase() === 'cancelled') continue;
    const employee = text(shift, 'employee_id');
    if (!employee || instant(shift, 'shift_start') === null) continue;
    const list = byEmployee.get(employee);
    if (list) list.push(shift);
    else byEmployee.set(employee, [shift]);
  }
  const out = new Set<string>();
  for (const list of byEmployee.values()) {
    list.sort((a, b) => (instant(a, 'shift_start') ?? 0) - (instant(b, 'shift_start') ?? 0));
    let latestEnd = -Infinity;
    let latestId = '';
    for (const shift of list) {
      const start = instant(shift, 'shift_start') ?? 0;
      const end = instant(shift, 'shift_end') ?? start;
      if (start < latestEnd) {
        out.add(text(shift, 'id'));
        if (latestId) out.add(latestId);
      }
      if (end > latestEnd) {
        latestEnd = end;
        latestId = text(shift, 'id');
      }
    }
  }
  return out;
}

export interface RotaRow {
  readonly employeeId: string;
  /** Shifts per local day, earliest first. */
  readonly days: ReadonlyMap<string, readonly ErpRecord[]>;
  readonly hours: number;
  readonly shifts: number;
}

/** One row per employee with a shift starting in `days`. */
export function buildRota(shifts: readonly ErpRecord[], days: readonly string[]): RotaRow[] {
  const inWeek = new Set(days);
  const rows = new Map<string, { days: Map<string, ErpRecord[]>; hours: number; shifts: number }>();
  for (const shift of shifts) {
    const day = shiftDay(shift);
    if (!day || !inWeek.has(day)) continue;
    const employee = text(shift, 'employee_id') || '—';
    let row = rows.get(employee);
    if (!row) rows.set(employee, (row = { days: new Map(), hours: 0, shifts: 0 }));
    const list = row.days.get(day);
    if (list) list.push(shift);
    else row.days.set(day, [shift]);
    if (text(shift, 'status').toLowerCase() !== 'cancelled') {
      row.hours += shiftHours(shift);
      row.shifts++;
    }
  }
  for (const row of rows.values()) {
    for (const list of row.days.values()) {
      list.sort((a, b) => (instant(a, 'shift_start') ?? 0) - (instant(b, 'shift_start') ?? 0));
    }
  }
  return [...rows.entries()].map(([employeeId, row]) => ({ employeeId, ...row }));
}

export type RotaOrder = 'name' | 'hours';

/** Rota rows by employee name, or busiest first (most hours, then by name). */
export function sortRota(
  rows: readonly RotaRow[],
  nameOf: (employeeId: string) => string,
  order: RotaOrder = 'name',
): RotaRow[] {
  const byName = (a: RotaRow, b: RotaRow) =>
    nameOf(a.employeeId).localeCompare(nameOf(b.employeeId));
  return [...rows].sort(order === 'hours' ? (a, b) => b.hours - a.hours || byName(a, b) : byName);
}

export interface DayCover {
  readonly day: string;
  readonly people: number;
  readonly hours: number;
}

/** People and hours on shift each day (cancelled shifts left out). */
export function dayCoverage(rows: readonly RotaRow[], days: readonly string[]): DayCover[] {
  return days.map((day) => {
    let people = 0;
    let hours = 0;
    for (const row of rows) {
      const live = (row.days.get(day) ?? []).filter(
        (s) => text(s, 'status').toLowerCase() !== 'cancelled',
      );
      if (live.length) people++;
      hours += live.reduce((sum, s) => sum + shiftHours(s), 0);
    }
    return { day, people, hours };
  });
}

export interface HourCover {
  readonly day: string;
  /** People on shift during each local hour, index 0 being 00:00–01:00. */
  readonly hours: readonly number[];
}

/** Longest walk one shift may take, in hour slots (a shift is never this long). */
const MAX_SHIFT_SLOTS = 24 * 14;

/**
 * Distinct people on a live shift during each local hour of each day; a shift
 * crossing midnight counts on both days. A shift without an employee counts
 * as one person.
 */
export function hourlyCoverage(shifts: readonly ErpRecord[], days: readonly string[]): HourCover[] {
  const index = new Map(days.map((day, i) => [day, i]));
  const people = days.map(() => Array.from({ length: 24 }, () => new Set<string>()));
  for (const shift of shifts) {
    if (text(shift, 'status').toLowerCase() === 'cancelled') continue;
    const start = instant(shift, 'shift_start');
    const end = instant(shift, 'shift_end');
    if (start === null || end === null || end <= start) continue;
    const who = text(shift, 'employee_id') || `shift:${text(shift, 'id')}`;
    let slot = localHourOf(new Date(start));
    for (let n = 0; slot.start.getTime() < end && n < MAX_SHIFT_SLOTS; n++) {
      const i = index.get(localIsoDay(slot.start));
      if (i !== undefined) people[i]![slot.hour]!.add(who);
      slot = localHourOf(new Date(slot.start.getTime() + 3_600_000));
    }
  }
  return days.map((day, i) => ({ day, hours: people[i]!.map((set) => set.size) }));
}

/** The busiest hour of the week (earliest on a tie), or null when nobody is on shift. */
export function peakHour(
  cover: readonly HourCover[],
): { readonly day: string; readonly hour: number; readonly people: number } | null {
  let best = { day: '', hour: 0, people: 0 };
  for (const { day, hours } of cover) {
    for (let hour = 0; hour < hours.length; hour++) {
      const count = hours[hour] ?? 0;
      if (count > best.people) best = { day, hour, people: count };
    }
  }
  return best.people > 0 ? best : null;
}

/** Schedules whose date range touches the week (`from`/`to` are local days). */
export function schedulesInWeek(
  schedules: readonly ErpRecord[],
  from: string,
  to: string,
): ErpRecord[] {
  return schedules.filter((schedule) => {
    const start = text(schedule, 'start_date').slice(0, 10);
    const end = text(schedule, 'end_date').slice(0, 10) || start;
    return Boolean(start) && start <= to && end >= from;
  });
}

const HOURS = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 });

export function hoursLabel(hours: number): string {
  return `${HOURS.format(hours)} h`;
}
