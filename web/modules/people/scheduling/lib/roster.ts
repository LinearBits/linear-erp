/**
 * A schedule held against the labor rules (`checkSchedule`) and the ranking
 * of who could take a shift (`findShiftCover`).
 */

interface LaborRules {
  readonly min_rest_hours: number;
  readonly max_daily_hours: number;
  readonly max_weekly_hours: number;
  readonly max_consecutive_days: number;
}

type RuleId = 'rest' | 'daily_hours' | 'weekly_hours' | 'consecutive_days' | 'leave';

export interface Violation {
  readonly rule: RuleId;
  readonly employee_id: string;
  /** The shifts that together breach the rule, earliest first. */
  readonly shift_ids: readonly string[];
  /** The working day, or the Monday of the week, the breach falls on. */
  readonly day: string;
  readonly measured: number;
  readonly limit: number;
  readonly message: string;
  /** The checked schedule's own shift to hand over; a breach may also name a neighbouring schedule's. */
  readonly cover_shift_id?: string;
}

export interface EmployeeLoad {
  readonly employee_id: string;
  readonly name: string;
  readonly shifts: number;
  readonly hours: number;
  readonly breaches: number;
}

export interface RosterCheck {
  readonly schedule: Readonly<Record<string, unknown>> & { readonly id?: string };
  readonly rules: LaborRules;
  readonly violations: readonly Violation[];
  readonly employees: readonly EmployeeLoad[];
  readonly shifts: number;
  readonly hours: number;
  /** False when the caller may not read leave requests: leave was not checked. */
  readonly leave_checked: boolean;
}

export interface CoverCandidate {
  readonly employee_id: string;
  readonly name: string;
  readonly job_title: string;
  /** Free, not on leave, and the shift breaks no rule. */
  readonly eligible: boolean;
  readonly busy: boolean;
  readonly on_leave: boolean;
  readonly breaches: readonly Violation[];
  readonly week_hours_before: number;
  readonly week_hours_after: number;
  readonly rest_before_hours: number | null;
  readonly rest_after_hours: number | null;
  readonly same_role_shifts: number;
}

export interface ShiftCover {
  readonly shift_start: string;
  readonly shift_end: string;
  readonly role: string;
  readonly rules: LaborRules;
  readonly candidates: readonly CoverCandidate[];
  readonly eligible: number;
  readonly considered: number;
  /** False when the caller may not read leave requests: someone on leave may be listed as free. */
  readonly leave_checked: boolean;
}

const RULE_LABELS: Readonly<Record<RuleId, string>> = {
  rest: 'Rest between days',
  daily_hours: 'Hours in a day',
  weekly_hours: 'Hours in a week',
  consecutive_days: 'Days in a row',
  leave: 'On approved leave',
};

export function ruleLabel(rule: string): string {
  return RULE_LABELS[rule as RuleId] ?? rule;
}

/** Rest between days and the weekly limit of one check: the roster rule's, or hours a planner tries. */
export const REST_CHOICES = ['rule', '8', '10', '12'] as const;
export const WEEK_CHOICES = ['rule', '40', '44', '56'] as const;
export type RestChoice = (typeof REST_CHOICES)[number];
export type WeekChoice = (typeof WEEK_CHOICES)[number];

/** The limits to send in place of the roster rule's. */
export function rulesPayload(rest: RestChoice, week: WeekChoice): Record<string, number> {
  return {
    ...(rest === 'rule' ? {} : { min_rest_hours: Number(rest) }),
    ...(week === 'rule' ? {} : { max_weekly_hours: Number(week) }),
  };
}

interface CheckTotals {
  readonly breaches: number;
  /** People with at least one breach. */
  readonly affected: number;
  readonly people: number;
  readonly byRule: readonly { readonly rule: RuleId; readonly count: number }[];
}

export const RULE_ORDER: readonly RuleId[] = [
  'leave',
  'rest',
  'daily_hours',
  'weekly_hours',
  'consecutive_days',
];

export function checkTotals(check: RosterCheck | null | undefined): CheckTotals {
  const violations = check?.violations ?? [];
  const counts = new Map<string, number>();
  for (const v of violations) counts.set(v.rule, (counts.get(v.rule) ?? 0) + 1);
  return {
    breaches: violations.length,
    affected: new Set(violations.map((v) => v.employee_id)).size,
    people: check?.employees.length ?? 0,
    byRule: RULE_ORDER.filter((rule) => counts.has(rule)).map((rule) => ({
      rule,
      count: counts.get(rule) ?? 0,
    })),
  };
}

/**
 * The shift to hand to someone else to clear a breach: the last one involved
 * that belongs to the schedule being checked. A neighbouring schedule's shift
 * is not offered: it is not this schedule's to reassign.
 */
export function shiftToCover(violation: Violation): string | null {
  return violation.cover_shift_id || null;
}

export type CandidateState = 'free' | 'breach' | 'busy' | 'leave';

export function candidateState(candidate: CoverCandidate): CandidateState {
  if (candidate.eligible) return 'free';
  if (candidate.busy) return 'busy';
  if (candidate.on_leave) return 'leave';
  return 'breach';
}

export const CANDIDATE_STATE: Readonly<
  Record<CandidateState, { readonly label: string; readonly tone: 'good' | 'warn' | 'muted' }>
> = {
  free: { label: 'Can take it', tone: 'good' },
  breach: { label: 'Would break a rule', tone: 'warn' },
  busy: { label: 'Already on a shift', tone: 'muted' },
  leave: { label: 'On leave', tone: 'muted' },
};

/** Why a candidate cannot take the shift, or what taking it does to their week. */
export function candidateNote(candidate: CoverCandidate): string {
  const state = candidateState(candidate);
  if (state === 'busy') return 'Works an overlapping shift.';
  if (state === 'leave') return 'On approved leave that day.';
  if (state === 'breach') return candidate.breaches.map((b) => b.message).join('; ');
  const rest =
    candidate.rest_before_hours === null
      ? ''
      : ` · ${hoursText(candidate.rest_before_hours)} of rest before`;
  const after =
    candidate.rest_after_hours === null
      ? ''
      : ` · ${hoursText(candidate.rest_after_hours)} of rest after`;
  return `${hoursText(candidate.week_hours_before)} this week, ${hoursText(candidate.week_hours_after)} with it${rest}${after}`;
}

/** "8 h", "7.5 h". */
export function hoursText(hours: number): string {
  const rounded = Math.round(hours * 10) / 10;
  return `${Number.isInteger(rounded) ? rounded : rounded.toFixed(1)} h`;
}

const timeFormat = new Intl.DateTimeFormat(undefined, {
  weekday: 'short',
  day: 'numeric',
  month: 'short',
  hour: '2-digit',
  minute: '2-digit',
});

/** A shift's start in the viewer's own time, e.g. "Thu 4 Jun, 09:00". */
export function shiftStartLabel(iso: string): string {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? iso : timeFormat.format(date);
}

export function matchesShift(
  shift: Readonly<Record<string, unknown>>,
  cover: ShiftCover,
  scheduleId: string,
  holder: string,
): boolean {
  if (shift['employee_id'] !== holder || shift['status'] === 'cancelled') return false;
  if (shift['schedule_id'] && shift['schedule_id'] !== scheduleId) return false;
  if (typeof shift['role'] === 'string' && shift['role'].trim() !== cover.role) return false;
  return (['shift_start', 'shift_end'] as const).every((key) => {
    const value = shift[key];
    return (
      value === undefined ||
      (typeof value === 'string' && Date.parse(value) === Date.parse(cover[key]))
    );
  });
}
