import { erpModulePath } from '@erp/erpPaths';
import { recordLink } from '../links';

/** `getAttendanceNotOnTimesheet`: a day whose hours changed after its timesheet was sent or approved. */
export interface DayNotOnTimesheet {
  readonly attendanceId: string;
  readonly employeeId: string;
  readonly employeeName: string;
  readonly day: string;
  readonly attendanceHours: number;
  /** What the timesheet and later pay corrections count for the day. */
  readonly paidHours: number;
  readonly timesheetId: string;
  readonly timesheetStatus: string;
  readonly paid: boolean;
  readonly hourly: boolean;
}

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

function num(value: unknown): number {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
}

export function readDaysNotOnTimesheet(payload: unknown): readonly DayNotOnTimesheet[] {
  const items = (payload as { items?: unknown } | null)?.items;
  if (!Array.isArray(items)) return [];
  return items.flatMap((raw: unknown) => {
    const row = (raw ?? {}) as Record<string, unknown>;
    const day = text(row['work_date']);
    const timesheetId = text(row['timesheet_id']);
    if (!day || !timesheetId) return [];
    return [
      {
        attendanceId: text(row['attendance_id']),
        employeeId: text(row['employee_id']),
        employeeName: text(row['employee_name']) || 'Unknown employee',
        day,
        attendanceHours: num(row['attendance_hours']),
        paidHours: num(row['timesheet_hours']) + num(row['corrected_hours']),
        timesheetId,
        timesheetStatus: text(row['timesheet_status']),
        paid: row['paid'] === true,
        hourly: row['hourly'] === true,
      },
    ];
  });
}

export interface NextStep {
  readonly label: string;
  readonly hint: string;
  readonly to: string;
}

/**
 * How the day is put right: the timesheet is sent back or reopened while
 * nothing on it is paid; once payroll paid it, the paid hours are corrected.
 */
export function nextStep(
  day: DayNotOnTimesheet,
  can: (permission: string) => boolean,
): NextStep | null {
  if (day.paid) {
    if (!day.hourly || !can('payroll_runs:create')) return null;
    const query = new URLSearchParams({
      timesheet: day.timesheetId,
      day: day.day,
      hours: String(day.attendanceHours),
    });
    return {
      label: 'Correct the pay',
      hint: 'Already paid',
      to: `${erpModulePath('payroll', 'correct-hours')}?${query.toString()}`,
    };
  }
  if (!can('timesheets:view')) return null;
  const sent = day.timesheetStatus === 'submitted';
  return {
    label: sent ? 'Send it back' : 'Reopen it',
    hint: sent ? 'Waiting for approval' : 'Approved',
    to: recordLink('timesheets', day.timesheetId, 'timesheets'),
  };
}
