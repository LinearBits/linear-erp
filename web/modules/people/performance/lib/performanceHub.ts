import { addDays, dayOfInstant, isoDayOf } from '@erp/kit/days';
import type { ErpRecord, ErpTone } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';

/**
 * The performance hub's reading of goals and reviews. A goal carries a metric
 * and a target but no current value, so its progress is its status and how
 * much of its time has run, never a measured share of the target.
 */

export const GOAL_FIELDS = [
  'id',
  'employee_id',
  'name',
  'metric',
  'target_value',
  'due_date',
  'status',
  'created_at',
] as const;

export const REVIEW_FIELDS = [
  'id',
  'employee_id',
  'reviewer_id',
  'name',
  'review_period_start',
  'review_period_end',
  'overall_score',
  'status',
  'updated_at',
] as const;

type GoalStatus = 'draft' | 'active' | 'completed' | 'cancelled';
export type ReviewStage = 'draft' | 'submitted' | 'approved' | 'acknowledged';

export const GOAL_STATUSES: readonly { id: GoalStatus; label: string; tone: ErpTone }[] = [
  { id: 'draft', label: 'Draft', tone: 'neutral' },
  { id: 'active', label: 'Active', tone: 'accent' },
  { id: 'completed', label: 'Completed', tone: 'good' },
  { id: 'cancelled', label: 'Cancelled', tone: 'bad' },
];

export const REVIEW_STAGES: readonly { id: ReviewStage; title: string; tone: ErpTone }[] = [
  { id: 'draft', title: 'Draft', tone: 'neutral' },
  { id: 'submitted', title: 'Submitted', tone: 'warn' },
  { id: 'approved', title: 'Approved', tone: 'good' },
  { id: 'acknowledged', title: 'Acknowledged', tone: 'good' },
];

export interface Goal {
  readonly id: string;
  readonly employeeId: string;
  readonly name: string;
  readonly metric: string;
  readonly target: number | null;
  readonly due: string | null;
  readonly created: string | null;
  readonly status: GoalStatus;
}

export interface Review {
  readonly id: string;
  readonly employeeId: string;
  readonly reviewerId: string;
  readonly name: string;
  readonly start: string | null;
  readonly end: string | null;
  readonly score: number | null;
  readonly stage: ReviewStage;
  readonly updatedAt: string;
}

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

function numberOrNull(value: unknown): number | null {
  if (value === null || value === undefined || value === '') return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
}

function oneOf<T extends string>(value: string, allowed: readonly T[], fallback: T): T {
  return (allowed as readonly string[]).includes(value) ? (value as T) : fallback;
}

export function toGoal(record: ErpRecord): Goal | null {
  const id = text(record.id);
  if (!id) return null;
  return {
    id,
    employeeId: text(record['employee_id']),
    name: text(record['name']) || 'Untitled goal',
    metric: text(record['metric']),
    target: numberOrNull(record['target_value']),
    due: isoDayOf(record['due_date']),
    created: dayOfInstant(record['created_at']),
    status: oneOf(
      text(record['status']),
      GOAL_STATUSES.map((s) => s.id),
      'draft',
    ),
  };
}

export function toReview(record: ErpRecord): Review | null {
  const id = text(record.id);
  if (!id) return null;
  return {
    id,
    employeeId: text(record['employee_id']),
    reviewerId: text(record['reviewer_id']),
    name: text(record['name']),
    start: isoDayOf(record['review_period_start']),
    end: isoDayOf(record['review_period_end']),
    score: numberOrNull(record['overall_score']),
    stage: oneOf(
      text(record['status']),
      REVIEW_STAGES.map((s) => s.id),
      'draft',
    ),
    updatedAt: text(record['updated_at']),
  };
}

/** How far an active goal is through its time, and whether it is late. */
export type GoalHealth = 'overdue' | 'closing' | 'on_track' | 'no_due';

/** Share of the time from creation to the due date that has run by `today` (0–1); null without both dates. */
export function timeElapsed(goal: Goal, today: string): number | null {
  if (!goal.due || !goal.created) return null;
  const from = Date.parse(`${goal.created}T00:00:00Z`);
  const to = Date.parse(`${goal.due}T00:00:00Z`);
  const now = Date.parse(`${today}T00:00:00Z`);
  if (to <= from) return now >= to ? 1 : 0;
  return Math.min(1, Math.max(0, (now - from) / (to - from)));
}

/** An active goal closing in is one with at least 80% of its time gone. */
export function goalHealth(goal: Goal, today: string): GoalHealth {
  if (!goal.due) return 'no_due';
  if (goal.due < today) return 'overdue';
  return (timeElapsed(goal, today) ?? 0) >= 0.8 ? 'closing' : 'on_track';
}

export interface GoalSummary {
  readonly byStatus: Readonly<Record<GoalStatus, number>>;
  readonly total: number;
  readonly overdue: number;
  /** Active goals due from today through `horizon` days ahead. */
  readonly dueSoon: number;
  /** Completed out of the goals that went live and were not cancelled (0–1); null with none. */
  readonly completionRate: number | null;
}

export function summarizeGoals(goals: readonly Goal[], today: string, horizon = 30): GoalSummary {
  const byStatus: Record<GoalStatus, number> = { draft: 0, active: 0, completed: 0, cancelled: 0 };
  const until = addDays(today, horizon);
  let overdue = 0;
  let dueSoon = 0;
  for (const goal of goals) {
    byStatus[goal.status] += 1;
    if (goal.status !== 'active' || !goal.due) continue;
    if (goal.due < today) overdue += 1;
    else if (goal.due <= until) dueSoon += 1;
  }
  const live = byStatus.active + byStatus.completed;
  return {
    byStatus,
    total: goals.length,
    overdue,
    dueSoon,
    completionRate: live > 0 ? byStatus.completed / live : null,
  };
}

export interface GoalWatch {
  readonly goal: Goal;
  readonly health: GoalHealth;
  readonly elapsed: number | null;
}

/** How many goals the hub lists to watch unless the viewer asks for all of them. */
export const WATCH_LIMIT = 8;

/** Active goals that need a look: overdue first, then by due date; undated last. */
export function goalsToWatch(
  goals: readonly Goal[],
  today: string,
  limit = WATCH_LIMIT,
): GoalWatch[] {
  const rank: Record<GoalHealth, number> = { overdue: 0, closing: 1, on_track: 2, no_due: 3 };
  return goals
    .filter((g) => g.status === 'active')
    .map((goal) => ({ goal, health: goalHealth(goal, today), elapsed: timeElapsed(goal, today) }))
    .sort(
      (a, b) =>
        rank[a.health] - rank[b.health] ||
        (a.goal.due ?? '9999').localeCompare(b.goal.due ?? '9999') ||
        a.goal.name.localeCompare(b.goal.name),
    )
    .slice(0, limit);
}

/** The review steps a board move may take, each through its own review function. */
const REVIEW_MOVES: Readonly<
  Record<string, { readonly fn: string; readonly needsReason: boolean }>
> = {
  'draft>submitted': { fn: 'submitPerformanceReview', needsReason: false },
  'submitted>approved': { fn: 'approvePerformanceReview', needsReason: false },
  'submitted>draft': { fn: 'rejectPerformanceReview', needsReason: true },
};

/** The function that moves a review from one stage to another, or null when no step does. */
export function reviewMove(
  from: ReviewStage,
  to: ReviewStage,
): { readonly fn: string; readonly needsReason: boolean } | null {
  return REVIEW_MOVES[`${from}>${to}`] ?? null;
}

/**
 * Whether the viewer may make a board move, as the server decides it: nobody
 * moves a review of themselves; a draft is submitted by its reviewer or an
 * approver; an approver other than the review's reviewer approves or sends it
 * back. `me` is the viewer's employee id ('' when they have none).
 */
export function canMoveReview(
  review: Pick<Review, 'employeeId' | 'reviewerId' | 'score'>,
  from: ReviewStage,
  to: ReviewStage,
  me: string,
  can: { readonly edit: boolean; readonly approve: boolean },
): boolean {
  if (me && review.employeeId === me) return false;
  const move = reviewMove(from, to);
  if (!move) return false;
  if (move.fn === 'submitPerformanceReview') {
    return (
      review.score !== null && can.edit && (can.approve || (me !== '' && review.reviewerId === me))
    );
  }
  if (move.fn === 'approvePerformanceReview' && me && review.reviewerId === me) return false;
  return can.approve;
}

/** Reviews whose period ends in `year`; all of them for `null`. */
export function reviewsInYear(reviews: readonly Review[], year: number | null): Review[] {
  if (year === null) return [...reviews];
  const prefix = String(year);
  return reviews.filter((r) => (r.end ?? r.start ?? '').startsWith(prefix));
}

/** The review period choices: every review, then each year with its own count. */
export function reviewPeriods(
  reviews: readonly Review[],
  years: readonly number[],
): { readonly value: string; readonly label: string; readonly count: number }[] {
  return [
    { value: 'all', label: 'All', count: reviews.length },
    ...years.map((year) => ({
      value: String(year),
      label: String(year),
      count: reviewsInYear(reviews, year).length,
    })),
  ];
}

/** A score on the 1–5 scale in the viewer's locale ("4 of 5", "3.5 of 5"). */
export function scoreOutOf5(score: number): string {
  return `${formatQuantity(score)} of 5`;
}

/** Years review periods end in, newest first. */
export function reviewYears(reviews: readonly Review[]): number[] {
  const years = new Set<number>();
  for (const r of reviews) {
    const day = r.end ?? r.start;
    if (day) years.add(Number(day.slice(0, 4)));
  }
  return [...years].sort((a, b) => b - a);
}

export interface ScoreSummary {
  /** Reviews per whole score 1–5 (index 0 is a 1). */
  readonly buckets: readonly number[];
  readonly scored: number;
  readonly average: number | null;
}

/** Scored reviews per rounded score, and their average. Drafts count: a reviewer's score is a score. */
export function scoreDistribution(reviews: readonly Review[]): ScoreSummary {
  const buckets = [0, 0, 0, 0, 0];
  let sum = 0;
  let scored = 0;
  for (const review of reviews) {
    if (review.score === null) continue;
    const bucket = Math.min(5, Math.max(1, Math.round(review.score))) - 1;
    buckets[bucket]! += 1;
    sum += review.score;
    scored += 1;
  }
  return { buckets, scored, average: scored > 0 ? sum / scored : null };
}

/** A failed call's message for a toast or form error, or `fallback` when it has none. */
export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

const REVIEW_SORT_KEYS = ['employee', 'period', 'reviewer', 'score', 'stage', 'updated'] as const;
type ReviewSortKey = (typeof REVIEW_SORT_KEYS)[number];

/** The review list's sort choices: a column key, `-` first for descending. */
export const REVIEW_SORTS: readonly string[] = REVIEW_SORT_KEYS.flatMap((key) => [key, `-${key}`]);

/** Latest period first: the order the hub reads reviews in. */
export const DEFAULT_REVIEW_SORT = '-period';

const STAGE_RANK = new Map(REVIEW_STAGES.map((stage, index) => [stage.id, index]));

/**
 * How the review list reads each column for `sortRowsBy`: names as shown, the
 * period by its end, the stage in cycle order, and the last change as a time.
 * A blank (no score, no period, no readable time) sorts last either way.
 */
export function reviewSortReaders(
  nameOf: (employeeId: string) => string,
  stageOf: (review: Review) => ReviewStage,
): Readonly<Record<ReviewSortKey, (review: Review) => number | string | null>> {
  return {
    employee: (review) => nameOf(review.employeeId),
    reviewer: (review) => nameOf(review.reviewerId),
    period: (review) => review.end ?? review.start,
    score: (review) => review.score,
    stage: (review) => STAGE_RANK.get(stageOf(review)) ?? 0,
    updated: (review) => Date.parse(review.updatedAt),
  };
}
