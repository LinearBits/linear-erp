import { isoDayOf } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { renewedCompletions } from '@erp/kit/trainingRenewals';
import { list, num, numOrNull, obj, text } from './raw';

/**
 * The self-service reads (`getMy*` functions, each answering only for the
 * signed-in member's own employee record) and the figures an employee
 * profile shows, parsed from the server's answers. Pure and tested.
 */

/* ── Profile ─────────────────────────────────────────────────────────── */

export interface MyProfile {
  readonly id: string;
  readonly name: string;
  readonly email: string;
  readonly phone: string;
  readonly jobTitle: string;
  readonly employeeNumber: string;
  readonly emergencyName: string;
  readonly emergencyPhone: string;
}

/** `getMyEmployeeProfile`: null when the member has no employee record in this company. */
export function readMyProfile(payload: unknown): MyProfile | null {
  const row = obj(obj(payload)?.['employee']);
  const id = text(row?.['id']);
  if (!row || !id) return null;
  return {
    id,
    name: text(row['full_name']) || 'Me',
    email: text(row['email']),
    phone: text(row['phone']),
    jobTitle: text(row['job_title']),
    employeeNumber: text(row['employee_number']),
    emergencyName: text(row['emergency_contact_name']),
    emergencyPhone: text(row['emergency_contact_phone']),
  };
}

/* ── Time clock ──────────────────────────────────────────────────────── */

export interface MyClock {
  readonly clockedIn: boolean;
  readonly day: string | null;
  readonly clockIn: string | null;
  readonly clockOut: string | null;
  readonly status: string;
  /** The day's timesheet was sent or approved without these hours. */
  readonly notOnTimesheet: boolean;
}

/** `getMyAttendance` (or a `clockAttendance` answer): today's record, or an overnight one still open. */
export function readMyClock(payload: unknown): MyClock {
  const root = obj(payload);
  // clockAttendance answers with the attendance itself; getMyAttendance wraps it.
  const row = obj(root?.['attendance']) ?? (root && 'work_date' in root ? root : null);
  const clockIn = text(row?.['clock_in']) || null;
  const clockOut = text(row?.['clock_out']) || null;
  return {
    clockedIn:
      typeof root?.['clocked_in'] === 'boolean'
        ? root['clocked_in']
        : Boolean(clockIn && !clockOut),
    day: isoDayOf(row?.['work_date']),
    clockIn,
    clockOut,
    status: text(row?.['status']),
    notOnTimesheet: text(row?.['timesheet_locked_id']) !== '',
  };
}

/* ── Leave ───────────────────────────────────────────────────────────── */

interface MyLeaveBalance {
  readonly typeId: string;
  readonly typeName: string;
  readonly paid: boolean;
  /** The year's whole entitlement left. */
  readonly balance: number;
  /** What is earned by today (less than `balance` for a monthly-accruing type). */
  readonly available: number;
  readonly used: number;
}

export interface MyLeaveRequest {
  readonly id: string;
  readonly typeId: string;
  readonly typeName: string;
  readonly start: string;
  readonly end: string;
  readonly days: number;
  readonly status: string;
  readonly reason: string;
  readonly rejection: string;
}

export interface MyLeaveType {
  readonly id: string;
  readonly name: string;
  readonly paid: boolean;
}

export interface MyLeave {
  readonly year: number;
  /** The company's active leave types, by name. */
  readonly leaveTypes: readonly MyLeaveType[];
  readonly balances: readonly MyLeaveBalance[];
  readonly requests: readonly MyLeaveRequest[];
}

export function readMyLeave(payload: unknown): MyLeave {
  const root = obj(payload);
  const leaveTypes = list(root?.['leave_types']).flatMap((t) => {
    const id = text(t['id']);
    return id ? [{ id, name: text(t['name']) || 'Leave', paid: t['is_paid'] === true }] : [];
  });
  const types = new Map(leaveTypes.map((t) => [t.id, t]));
  const balances = list(root?.['balances'])
    .map((b) => {
      const typeId = text(b['leave_type_id']);
      const type = types.get(typeId);
      return {
        typeId,
        typeName: type?.name ?? 'Leave',
        paid: type?.paid ?? false,
        balance: num(b['balance']),
        available: num(b['available']),
        used: num(b['used_days']),
      };
    })
    .sort((a, b) => a.typeName.localeCompare(b.typeName));
  const requests = list(root?.['requests']).flatMap((r) => {
    const start = isoDayOf(r['start_date']);
    const end = isoDayOf(r['end_date']) ?? start;
    const id = text(r['id']);
    if (!id || !start || !end) return [];
    const typeId = text(r['leave_type_id']);
    return [
      {
        id,
        typeId,
        typeName: types.get(typeId)?.name ?? 'Leave',
        start,
        end,
        days: num(r['days']),
        status: text(r['status']),
        reason: text(r['reason']),
        rejection: text(r['rejection_reason']),
      },
    ];
  });
  return { year: num(root?.['year']), leaveTypes, balances, requests };
}

/** A pending request, or approved leave not started yet, can still be withdrawn. */
export function canWithdraw(request: Pick<MyLeaveRequest, 'status' | 'start'>, today: string) {
  return request.status === 'pending' || (request.status === 'approved' && request.start > today);
}

/* ── Shifts, reviews, training ───────────────────────────────────────── */

export interface MyShift {
  readonly id: string;
  readonly start: string;
  readonly end: string;
  readonly role: string;
  readonly location: string;
}

export function readMyShifts(payload: unknown): MyShift[] {
  const rows = Array.isArray(payload) ? payload : (obj(payload)?.['shifts'] ?? []);
  return list(rows)
    .map((s) => ({
      id: text(s['id']),
      start: text(s['shift_start']),
      end: text(s['shift_end']),
      role: text(s['role']),
      location: text(s['location']),
    }))
    .filter((s) => s.id && s.start)
    .sort((a, b) => a.start.localeCompare(b.start));
}

export function shiftHours(shift: Pick<MyShift, 'start' | 'end'>): number {
  const span = Date.parse(shift.end) - Date.parse(shift.start);
  return Number.isFinite(span) && span > 0 ? span / 3_600_000 : 0;
}

export interface MyReview {
  readonly id: string;
  readonly name: string;
  readonly status: string;
  readonly reviewer: string;
  readonly start: string;
  readonly end: string;
  readonly score: number | null;
  readonly summary: string;
}

export function readMyReviews(payload: unknown): MyReview[] {
  return list(obj(payload)?.['reviews']).flatMap((r) => {
    const id = text(r['id']);
    if (!id) return [];
    return [
      {
        id,
        name: text(r['name']),
        status: text(r['status']),
        reviewer: text(r['reviewer_name']),
        start: isoDayOf(r['review_period_start']) ?? '',
        end: isoDayOf(r['review_period_end']) ?? '',
        score: numOrNull(r['overall_score']),
        summary: text(r['description']),
      },
    ];
  });
}

export interface MyEnrollment {
  readonly id: string;
  readonly course: string;
  readonly code: string;
  readonly status: string;
  readonly canStart: boolean;
  readonly due: string;
  readonly completed: string;
  readonly expires: string;
  readonly score: number | null;
}

export function readMyTraining(payload: unknown): {
  readonly today: string;
  readonly enrollments: readonly MyEnrollment[];
} {
  const root = obj(payload);
  const enrollments = list(root?.['enrollments']).flatMap((e) => {
    const id = text(e['id']);
    if (!id || e['archived'] === true) return [];
    return [
      {
        id,
        course: text(e['course_name']) || 'Course',
        code: text(e['course_code']),
        status: text(e['status']),
        canStart: e['can_start'] === true,
        due: isoDayOf(e['due_date']) ?? '',
        completed: isoDayOf(e['completed_at']) ?? '',
        expires: isoDayOf(e['expires_at']) ?? '',
        score: numOrNull(e['score']),
      },
    ];
  });
  return { today: isoDayOf(root?.['today']) ?? '', enrollments };
}

/** Training that needs attention: overdue, or a completion not renewed yet lapsing within `days`. */
export function trainingAlerts(
  enrollments: readonly MyEnrollment[],
  today: string,
  days = 30,
): { overdue: number; expiring: number } {
  const horizon = new Date(Date.parse(`${today}T00:00:00Z`) + days * 86_400_000)
    .toISOString()
    .slice(0, 10);
  const renewed = renewedCompletions(
    enrollments.filter((e) => e.status === 'completed'),
    (e) => e.code || e.course,
    (e) => e.completed,
  );
  let overdue = 0;
  let expiring = 0;
  for (const e of enrollments) {
    if ((e.status === 'assigned' || e.status === 'in_progress') && e.due && e.due < today)
      overdue += 1;
    if (
      e.status === 'completed' &&
      e.expires &&
      e.expires >= today &&
      e.expires <= horizon &&
      !renewed(e)
    )
      expiring += 1;
  }
  return { overdue, expiring };
}

/* ── Profile figures ─────────────────────────────────────────────────── */

/** "3 yr 2 mo", "5 mo", "under a month", or null before the start date. */
export function tenureLabel(hireDate: string | null, today: string): string | null {
  if (!hireDate || hireDate > today) return null;
  const [hy, hm, hd] = hireDate.split('-').map(Number) as [number, number, number];
  const [ty, tm, td] = today.split('-').map(Number) as [number, number, number];
  let months = (ty - hy) * 12 + (tm - hm);
  if (td < hd) months -= 1;
  if (months <= 0) return 'Under a month';
  const years = Math.floor(months / 12);
  const rest = months % 12;
  if (years === 0) return `${rest} mo`;
  return rest ? `${years} yr ${rest} mo` : `${years} yr`;
}

export interface BalanceRow {
  readonly id: string;
  readonly typeId: string;
  readonly year: number;
  readonly left: number;
  readonly used: number;
  /** Used share of used + left, 0–1. */
  readonly share: number;
}

export function toBalanceRow(record: ErpRecord): BalanceRow | null {
  const id = text(record.id);
  if (!id) return null;
  const left = num(record['balance']);
  const used = num(record['used_days']);
  const whole = left + used;
  return {
    id,
    typeId: text(record['leave_type_id']),
    year: num(record['year']),
    left,
    used,
    share: whole > 0 ? Math.min(1, Math.max(0, used / whole)) : 0,
  };
}

/** The mean of the scored reviews, to one decimal; null without any. */
export function averageScore(scores: readonly (number | null)[]): number | null {
  const scored = scores.filter((s): s is number => s !== null && Number.isFinite(s));
  if (!scored.length) return null;
  return Math.round((scored.reduce((a, b) => a + b, 0) / scored.length) * 10) / 10;
}
