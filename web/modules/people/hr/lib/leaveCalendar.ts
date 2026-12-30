import { addDays, daysBetween, isIsoDay, isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { coversDay, type LeaveRow } from './people';

/** The leave calendar's window (a Monday-to-Sunday week or a calendar month) and its rows. */

export type CalendarSpan = 'week' | 'month';

export const CALENDAR_SPANS: readonly { readonly value: CalendarSpan; readonly label: string }[] = [
  { value: 'week', label: 'Week' },
  { value: 'month', label: 'Month' },
];

export interface CalendarWindow {
  readonly span: CalendarSpan;
  readonly from: string;
  readonly to: string;
  readonly days: readonly string[];
}

const asDate = (day: string) => new Date(`${day}T00:00:00Z`);

function monthStart(day: string): string {
  return `${day.slice(0, 7)}-01`;
}

function addMonths(day: string, delta: number): string {
  const date = asDate(monthStart(day));
  date.setUTCMonth(date.getUTCMonth() + delta);
  return date.toISOString().slice(0, 10);
}

export function calendarWindow(anchor: string, span: CalendarSpan): CalendarWindow {
  if (span === 'month') {
    const from = monthStart(anchor);
    const to = addDays(addMonths(from, 1), -1);
    return { span, from, to, days: daysBetween(from, to) };
  }
  const weekday = asDate(anchor).getUTCDay(); // 0 = Sunday
  const from = addDays(anchor, -((weekday + 6) % 7));
  const to = addDays(from, 6);
  return { span, from, to, days: daysBetween(from, to) };
}

/** The anchor `delta` weeks or months away. */
export function shiftAnchor(anchor: string, span: CalendarSpan, delta: number): string {
  return span === 'month' ? addMonths(anchor, delta) : addDays(anchor, delta * 7);
}

interface CalendarCell {
  readonly day: string;
  readonly leave: LeaveRow | null;
}

export interface CalendarRow {
  readonly employeeId: string;
  readonly name: string;
  readonly cells: readonly CalendarCell[];
  /** Working days of this window the person is off, as a request's days are counted. */
  readonly daysOff: number;
}

const everyDayWorks = () => false;

/**
 * One row per person with leave in the window, by name; each day shows the
 * leave covering it (approved wins over pending when they overlap). `dayOff`
 * names the company's weekend days and holidays, which leave does not use up.
 */
export function calendarRows(
  leaves: readonly LeaveRow[],
  window: CalendarWindow,
  nameOf: (employeeId: string) => string,
  dayOff: (day: string) => boolean = everyDayWorks,
): CalendarRow[] {
  const byEmployee = new Map<string, LeaveRow[]>();
  for (const leave of leaves) {
    if (!leave.employeeId || leave.end < window.from || leave.start > window.to) continue;
    const list = byEmployee.get(leave.employeeId) ?? [];
    list.push(leave);
    byEmployee.set(leave.employeeId, list);
  }
  const rank = (leave: LeaveRow) => (leave.status === 'approved' ? 0 : 1);
  return [...byEmployee.entries()]
    .map(([employeeId, own]) => {
      const ordered = [...own].sort((a, b) => rank(a) - rank(b) || a.start.localeCompare(b.start));
      const cells = window.days.map((day) => ({
        day,
        leave: ordered.find((leave) => coversDay(leave, day)) ?? null,
      }));
      return {
        employeeId,
        name: nameOf(employeeId),
        cells,
        daysOff: cells.filter((cell) => cell.leave && !dayOff(cell.day)).length,
      };
    })
    .sort((a, b) => a.name.localeCompare(b.name));
}

/** People on leave each day of the window; none on a day the company has off anyway. */
export function offPerDay(
  rows: readonly CalendarRow[],
  window: CalendarWindow,
  dayOff: (day: string) => boolean = everyDayWorks,
): number[] {
  return window.days.map((day, i) =>
    dayOff(day) ? 0 : rows.filter((row) => row.cells[i]?.leave).length,
  );
}

export function leaveDaysExport(
  rows: readonly CalendarRow[],
  typeOf: (leave: LeaveRow) => string,
  dayOff: (day: string) => boolean,
  holidays: ReadonlyMap<string, string>,
) {
  return rows.flatMap((row) =>
    row.cells.flatMap(({ day, leave }) =>
      leave
        ? [
            [
              row.name,
              day,
              typeOf(leave),
              leave.status,
              dayOff(day) ? 'No' : 'Yes',
              holidays.get(day) ?? '',
            ],
          ]
        : [],
    ),
  );
}

export interface HolidayRow {
  readonly date: string;
  readonly name: string;
  readonly repeatsYearly: boolean;
}

export function toHoliday(record: ErpRecord): HolidayRow | null {
  const date = isoDayOf(record['holiday_date']);
  if (!date) return null;
  const name = typeof record['name'] === 'string' ? record['name'].trim() : '';
  return { date, name: name || 'Holiday', repeatsYearly: record['repeats_yearly'] === true };
}

/** Holidays falling in the window; a yearly one repeats on its month and day from its date on. */
export function holidaysInWindow(
  holidays: readonly HolidayRow[],
  window: CalendarWindow,
): Map<string, string> {
  const out = new Map<string, string>();
  const years = new Set(window.days.map((day) => day.slice(0, 4)));
  const add = (day: string, name: string) => {
    if (day < window.from || day > window.to) return;
    out.set(day, out.has(day) ? `${out.get(day)} · ${name}` : name);
  };
  for (const holiday of holidays) {
    if (!holiday.repeatsYearly) {
      add(holiday.date, holiday.name);
      continue;
    }
    for (const year of years) {
      const day = `${year}${holiday.date.slice(4)}`;
      // 29 February exists only in leap years (Date rolls it over to 1 March).
      const real = isIsoDay(day) && asDate(day).toISOString().slice(0, 10) === day;
      if (real && day >= holiday.date) add(day, holiday.name);
    }
  }
  return out;
}
