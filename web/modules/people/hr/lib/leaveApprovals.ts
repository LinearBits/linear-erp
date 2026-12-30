import { addDays } from '@erp/kit/days';
import type { LeaveRow } from './people';

/**
 * Deciding leave: who may decide each pending request and how
 * (`getLeaveReviewDetails`), what it leaves of the employee's balance, and
 * who else is away on the same days.
 */

/** `direct`: the leave functions decide it; `workflow`: its approval request does; `none`: not the viewer's. */
type LeaveDecision = 'direct' | 'workflow' | 'none';

interface ReviewYear {
  readonly year: number;
  /** Working days the request books in this year. */
  readonly days: number;
  /** Days the employee has available that year; null when the type has no balance. */
  readonly available: number | null;
}

export interface ReviewDetails {
  readonly id: string;
  readonly decision: LeaveDecision;
  readonly approvalId: string;
  /** Who decides it instead, when it is not the viewer's. */
  readonly note: string;
  readonly years: readonly ReviewYear[];
}

function num(value: unknown): number | null {
  const n =
    typeof value === 'number'
      ? value
      : typeof value === 'string' && value.trim()
        ? Number(value)
        : NaN;
  return Number.isFinite(n) ? n : null;
}

/** The `getLeaveReviewDetails` answer, by request id. */
export function readReviewDetails(payload: unknown): Map<string, ReviewDetails> {
  const out = new Map<string, ReviewDetails>();
  if (!Array.isArray(payload)) return out;
  for (const raw of payload as unknown[]) {
    if (!raw || typeof raw !== 'object') continue;
    const row = raw as Record<string, unknown>;
    const id = typeof row['id'] === 'string' ? row['id'] : '';
    if (!id) continue;
    const decision =
      row['decision'] === 'direct'
        ? 'direct'
        : row['decision'] === 'workflow'
          ? 'workflow'
          : 'none';
    const years = Array.isArray(row['years'])
      ? (row['years'] as Record<string, unknown>[])
          .map((y) => ({
            year: num(y?.['year']) ?? 0,
            days: num(y?.['days']) ?? 0,
            available: num(y?.['available_days']),
          }))
          .filter((y) => y.year > 0)
      : [];
    out.set(id, {
      id,
      decision,
      approvalId: typeof row['approval_id'] === 'string' ? row['approval_id'] : '',
      note: typeof row['note'] === 'string' ? row['note'] : '',
      years,
    });
  }
  return out;
}

export interface BalanceFit {
  readonly available: number;
  readonly requested: number;
  /** What is left once the request is approved (negative: it overdraws). */
  readonly after: number;
  readonly short: boolean;
  /** Share of the available days the request takes, 0–1 (1 when it overdraws). */
  readonly share: number;
}

/** How a request sits against the available balance of one year. */
export function balanceFit(requested: number, available: number): BalanceFit {
  const after = Math.round((available - requested) * 100) / 100;
  return {
    available,
    requested,
    after,
    short: after < 0,
    share: available > 0 ? Math.min(1, Math.max(0, requested / available)) : requested > 0 ? 1 : 0,
  };
}

/** Other people on approved leave on any day of `request`, by employee id. */
export function awayAlongside(request: LeaveRow, approved: readonly LeaveRow[]): Set<string> {
  const out = new Set<string>();
  for (const leave of approved) {
    if (leave.employeeId === request.employeeId || leave.status !== 'approved') continue;
    if (leave.end < request.start || leave.start > request.end) continue;
    out.add(leave.employeeId);
  }
  return out;
}

/** The busiest day of `request`: how many others are away on it. */
export function peakAway(request: LeaveRow, approved: readonly LeaveRow[]): number {
  const changes: { day: string; employee: string; delta: number }[] = [];
  for (const leave of approved) {
    if (leave.employeeId === request.employeeId || leave.status !== 'approved') continue;
    if (leave.end < request.start || leave.start > request.end) continue;
    changes.push({
      day: leave.start < request.start ? request.start : leave.start,
      employee: leave.employeeId,
      delta: 1,
    });
    changes.push({
      day: addDays(leave.end > request.end ? request.end : leave.end, 1),
      employee: leave.employeeId,
      delta: -1,
    });
  }
  const active = new Map<string, number>();
  let peak = 0;
  for (const { employee, delta } of changes.sort(
    (a, b) => a.day.localeCompare(b.day) || a.delta - b.delta,
  )) {
    const count = (active.get(employee) ?? 0) + delta;
    if (count === 0) active.delete(employee);
    else active.set(employee, count);
    peak = Math.max(peak, active.size);
  }
  return peak;
}

/** When a request starts relative to `today`: the board groups pending leave by it. */
export type StartWindow = 'started' | 'week' | 'month' | 'later';

/** The start windows, soonest first. */
export const START_WINDOWS: readonly StartWindow[] = ['started', 'week', 'month', 'later'];

/** A `?when=` value as a start window, or `all` for anything else. */
export function startWindowParam(raw: string | null): StartWindow | 'all' {
  return START_WINDOWS.find((window) => window === raw) ?? 'all';
}

export function startWindow(start: string, today: string): StartWindow {
  if (start <= today) return 'started';
  const days = (Date.parse(`${start}T00:00:00Z`) - Date.parse(`${today}T00:00:00Z`)) / 86_400_000;
  if (days <= 7) return 'week';
  if (days <= 31) return 'month';
  return 'later';
}

interface PendingSummary {
  /** Pending requests per start window. */
  readonly windows: Readonly<Record<StartWindow, number>>;
  /** Requests that take more days than a year's balance has. */
  readonly short: number;
  /** Requests decided through their approval request. */
  readonly chained: number;
}

export function exceedsBalance(details: ReviewDetails | undefined): boolean {
  return Boolean(
    details?.years.some((y) => y.available !== null && balanceFit(y.days, y.available).short),
  );
}

/** What the pending requests add up to: how soon they start, which overdraw, which wait on a chain. */
export function pendingSummary(
  rows: readonly LeaveRow[],
  reviews: ReadonlyMap<string, ReviewDetails> | undefined,
  today: string,
): PendingSummary {
  const windows: Record<StartWindow, number> = { started: 0, week: 0, month: 0, later: 0 };
  let short = 0;
  let chained = 0;
  for (const row of rows) {
    windows[startWindow(row.start, today)] += 1;
    const details = reviews?.get(row.id);
    if (details?.decision === 'workflow') chained += 1;
    if (exceedsBalance(details)) short += 1;
  }
  return { windows, short, chained };
}
