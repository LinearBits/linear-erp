import { isIsoDay, isoDayOf } from '@erp/kit/days';
import type { ErpRecord, ErpTone } from '@erp/kit/entity';
import { coversDay, type LeaveRow } from './people';

export const ATTENDANCE_FIELDS = [
  'id',
  'employee_id',
  'work_date',
  'status',
  'clock_in',
  'clock_out',
] as const;

type AttendanceStatus = 'present' | 'late' | 'half_day' | 'on_leave' | 'absent';

export const ATTENDANCE_STATUSES: readonly {
  readonly id: AttendanceStatus;
  readonly label: string;
  readonly tone: ErpTone;
}[] = [
  { id: 'present', label: 'Present', tone: 'good' },
  { id: 'late', label: 'Late', tone: 'warn' },
  { id: 'half_day', label: 'Half day', tone: 'accent' },
  { id: 'on_leave', label: 'On leave', tone: 'accent' },
  { id: 'absent', label: 'Absent', tone: 'bad' },
];

export interface AttendanceRow {
  readonly id: string;
  readonly employeeId: string;
  readonly day: string;
  readonly status: AttendanceStatus;
  readonly clockIn: string | null;
  readonly clockOut: string | null;
}

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

function isStatus(value: string): value is AttendanceStatus {
  return ATTENDANCE_STATUSES.some((s) => s.id === value);
}

export function toAttendance(record: ErpRecord): AttendanceRow | null {
  const id = text(record.id);
  const day = isoDayOf(record['work_date']);
  if (!id || !day) return null;
  const status = text(record['status']).toLowerCase();
  return {
    id,
    employeeId: text(record['employee_id']),
    day,
    status: isStatus(status) ? status : 'present',
    clockIn: text(record['clock_in']) || null,
    clockOut: text(record['clock_out']) || null,
  };
}

/** Hours between clock-in and clock-out; 0 while the day is open or the times are unusable. */
export function workedHours(row: Pick<AttendanceRow, 'clockIn' | 'clockOut'>): number {
  if (!row.clockIn || !row.clockOut) return 0;
  const span = Date.parse(row.clockOut) - Date.parse(row.clockIn);
  return Number.isFinite(span) && span > 0 ? span / 3_600_000 : 0;
}

/** The server's longest shift: an open record older than this is a missed clock-out. */
const MAX_SHIFT_MS = 24 * 3_600_000;

/**
 * People clocked in at `now` (ms): an open record clocked in no later than
 * `now` and within the longest shift, as the server's own time clock reads it.
 */
export function clockedInAt(records: readonly AttendanceRow[], now: number): number {
  const people = new Set<string>();
  for (const row of records) {
    if (!row.clockIn || row.clockOut) continue;
    const running = now - Date.parse(row.clockIn);
    if (running >= 0 && running <= MAX_SHIFT_MS) people.add(row.employeeId);
  }
  return people.size;
}

/** `YYYY-MM` of a param, or of `today` when it is missing or malformed. */
export function monthOf(param: string | null | undefined, today: string): string {
  if (param && /^\d{4}-\d{2}$/.test(param) && isIsoDay(`${param}-01`)) return param;
  return today.slice(0, 7);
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

/** The company's weekend day names as weekday indexes (0 is Sunday); the server's default, Fri and Sat, until read. */
export function weekendDays(names: readonly string[] | undefined): ReadonlySet<number> {
  if (!names) return DEFAULT_WEEKEND;
  return new Set(
    names.map((name) => WEEKDAY_NAMES.indexOf(name.toLowerCase())).filter((index) => index >= 0),
  );
}

export function isWeekend(day: string, weekend: ReadonlySet<number> = DEFAULT_WEEKEND): boolean {
  return weekend.has(new Date(`${day}T00:00:00Z`).getUTCDay());
}

/** What one grid cell shows: a clocked day, leave, a holiday, a weekend, or nothing yet. */
export type CellKind =
  | AttendanceStatus
  | 'leave'
  | 'holiday'
  | 'weekend'
  | 'none'
  | 'future'
  | 'before_hire';

export interface AttendanceCell {
  readonly day: string;
  readonly kind: CellKind;
  readonly records?: readonly AttendanceRow[];
  readonly hours: number;
}

interface PersonMonth {
  readonly employeeId: string;
  readonly cells: readonly AttendanceCell[];
  readonly present: number;
  readonly late: number;
  readonly absent: number;
  readonly leave: number;
  readonly hours: number;
  /** Working days already past with no attendance and no leave. */
  readonly unrecorded: number;
}

export interface MonthGrid {
  readonly rows: readonly PersonMonth[];
  /** People clocked in (present, late or half day) each day. */
  readonly inByDay: ReadonlyMap<string, number>;
  readonly totals: {
    readonly present: number;
    readonly late: number;
    readonly absent: number;
    readonly leave: number;
    readonly hours: number;
    readonly unrecorded: number;
  };
}

const WORKED: ReadonlySet<CellKind> = new Set(['present', 'late', 'half_day']);

/** The visible rows alone contribute to the daily headcount. */
export function attendanceByDay(rows: MonthGrid['rows'], days: readonly string[]) {
  const counts = new Map(days.map((day) => [day, 0]));
  for (const row of rows) {
    for (const cell of row.cells) {
      if (WORKED.has(cell.kind)) counts.set(cell.day, (counts.get(cell.day) ?? 0) + 1);
    }
  }
  return counts;
}

/** A record's hours as payroll counts them: none for an absent or on-leave record. */
export function countedHours(row: Pick<AttendanceRow, 'status' | 'clockIn' | 'clockOut'>): number {
  return WORKED.has(row.status) ? workedHours(row) : 0;
}

/**
 * One row per employee across `days`: their attendance record when there is
 * one, else approved leave, a holiday, a weekend, a future day, a day before
 * they were hired (`hired`, by employee), or an unrecorded working day.
 */
export function attendanceGrid(input: {
  readonly employeeIds: readonly string[];
  readonly days: readonly string[];
  readonly records: readonly AttendanceRow[];
  readonly leave: readonly LeaveRow[];
  readonly holidays: ReadonlySet<string>;
  readonly today: string;
  readonly weekend?: ReadonlySet<number> | undefined;
  readonly hired?: ReadonlyMap<string, string> | undefined;
}): MonthGrid {
  const byKey = new Map<string, AttendanceRow[]>();
  for (const row of input.records) {
    const key = `${row.employeeId}|${row.day}`;
    const shifts = byKey.get(key) ?? [];
    shifts.push(row);
    byKey.set(key, shifts);
  }
  for (const shifts of byKey.values()) {
    shifts.sort((a, b) => Date.parse(a.clockIn ?? a.day) - Date.parse(b.clockIn ?? b.day));
  }
  const leaveBy = new Map<string, LeaveRow[]>();
  for (const leave of input.leave) {
    const list = leaveBy.get(leave.employeeId) ?? [];
    list.push(leave);
    leaveBy.set(leave.employeeId, list);
  }
  const totals = { present: 0, late: 0, absent: 0, leave: 0, hours: 0, unrecorded: 0 };
  const rows = input.employeeIds.map((employeeId) => {
    let present = 0;
    let late = 0;
    let absent = 0;
    let leaveDays = 0;
    let hours = 0;
    let unrecorded = 0;
    const own = leaveBy.get(employeeId) ?? [];
    const hired = input.hired?.get(employeeId);
    const cells = input.days.map((day): AttendanceCell => {
      const records = byKey.get(`${employeeId}|${day}`);
      const record = records?.find((shift) => WORKED.has(shift.status)) ?? records?.[0];
      if (record && records) {
        const worked = records.reduce((sum, shift) => sum + countedHours(shift), 0);
        hours += worked;
        if (record.status === 'late') late += 1;
        if (record.status === 'absent') absent += 1;
        if (record.status === 'on_leave') leaveDays += 1;
        if (WORKED.has(record.status)) {
          present += 1;
        }
        return { day, kind: record.status, records, hours: worked };
      }
      if (own.some((l) => coversDay(l, day))) {
        leaveDays += 1;
        return { day, kind: 'leave', hours: 0 };
      }
      if (hired && day < hired) return { day, kind: 'before_hire', hours: 0 };
      if (input.holidays.has(day)) return { day, kind: 'holiday', hours: 0 };
      if (isWeekend(day, input.weekend)) return { day, kind: 'weekend', hours: 0 };
      if (day > input.today) return { day, kind: 'future', hours: 0 };
      if (day < input.today) unrecorded += 1;
      return { day, kind: 'none', hours: 0 };
    });
    totals.present += present;
    totals.late += late;
    totals.absent += absent;
    totals.leave += leaveDays;
    totals.hours += hours;
    totals.unrecorded += unrecorded;
    return { employeeId, cells, present, late, absent, leave: leaveDays, hours, unrecorded };
  });
  return { rows, inByDay: attendanceByDay(rows, input.days), totals };
}

/**
 * The grid's day columns: every day, or, with weekends hidden, every working
 * day plus any weekend someone in `rows` has a clock record on.
 */
export function visibleDays(
  days: readonly string[],
  rows: MonthGrid['rows'],
  showWeekends: boolean,
  weekend?: ReadonlySet<number>,
): readonly string[] {
  if (showWeekends) return days;
  const recorded = new Set<string>();
  for (const row of rows)
    for (const cell of row.cells) if (cell.records?.length) recorded.add(cell.day);
  return days.filter((day) => !isWeekend(day, weekend) || recorded.has(day));
}

const HOURS = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 });

export function hoursText(hours: number): string {
  return `${HOURS.format(hours)} h`;
}
