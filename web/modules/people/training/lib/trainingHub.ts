import { addDays, isoDayOf } from '@erp/kit/days';
import { humanize, type ErpRecord, type ErpTone } from '@erp/kit/entity';
import { formatCount, formatPercent, formatQuantity } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import { renewedCompletions } from '@erp/kit/trainingRenewals';

/**
 * The training hub's reading of courses and enrollments: each course's
 * enrollments by status, and the enrollments past due or about to expire.
 */

export const COURSE_FIELDS = [
  'id',
  'course_code',
  'name',
  'course_type',
  'duration_hours',
  'renewal_months',
  'owner_employee_id',
  'status',
] as const;

export const ENROLLMENT_FIELDS = [
  'id',
  'course_id',
  'employee_id',
  'status',
  'enrolled_at',
  'due_date',
  'completed_at',
  'expires_at',
] as const;

export type EnrollmentStatus = 'assigned' | 'in_progress' | 'completed' | 'cancelled';

export const ENROLLMENT_STATUSES: readonly {
  readonly id: EnrollmentStatus;
  readonly label: string;
  readonly tone: ErpTone;
}[] = [
  { id: 'assigned', label: 'Assigned', tone: 'neutral' },
  { id: 'in_progress', label: 'In progress', tone: 'accent' },
  { id: 'completed', label: 'Completed', tone: 'good' },
  { id: 'cancelled', label: 'Cancelled', tone: 'bad' },
];

export function enrollmentStatusLabel(status: EnrollmentStatus): string {
  return ENROLLMENT_STATUSES.find((s) => s.id === status)?.label ?? humanize(status);
}

/** "42%" for a 0–1 share, in the viewer's locale; "—" with none. */
export function percent(share: number | null): string {
  return share === null ? '—' : formatPercent(share * 100, 0);
}

/** "4.5 h" — course hours in the viewer's locale. */
export function hoursText(hours: number): string {
  return `${formatQuantity(hours)} h`;
}

export interface Course {
  readonly id: string;
  readonly code: string;
  readonly name: string;
  readonly type: string;
  readonly hours: number | null;
  readonly renewalMonths: number | null;
  readonly ownerId: string;
  readonly status: string;
}

export interface Enrollment {
  readonly id: string;
  readonly courseId: string;
  readonly employeeId: string;
  readonly status: EnrollmentStatus;
  readonly due: string | null;
  readonly expires: string | null;
  readonly completed: string | null;
}

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

function positive(value: unknown): number | null {
  if (value === null || value === undefined || value === '') return null;
  const n = Number(value);
  return Number.isFinite(n) && n > 0 ? n : null;
}

export function toCourse(record: ErpRecord): Course | null {
  const id = text(record.id);
  if (!id) return null;
  return {
    id,
    code: text(record['course_code']),
    name: text(record['name']) || 'Untitled course',
    type: text(record['course_type']),
    hours: positive(record['duration_hours']),
    renewalMonths: positive(record['renewal_months']),
    ownerId: text(record['owner_employee_id']),
    status: text(record['status']) || 'draft',
  };
}

export function toEnrollment(record: ErpRecord): Enrollment | null {
  const id = text(record.id);
  const status = text(record['status']);
  if (!id || !ENROLLMENT_STATUSES.some((s) => s.id === status)) return null;
  return {
    id,
    courseId: text(record['course_id']),
    employeeId: text(record['employee_id']),
    status: status as EnrollmentStatus,
    due: isoDayOf(record['due_date']),
    expires: isoDayOf(record['expires_at']),
    completed: isoDayOf(record['completed_at']),
  };
}

/** "ONB-1 · Onboarding · 4 h · renew every 12 mo" */
export function courseMeta(course: Course): string {
  return [
    course.code,
    course.type && humanize(course.type),
    course.hours !== null && hoursText(course.hours),
    course.renewalMonths !== null
      ? `renew every ${formatCount(course.renewalMonths)} mo`
      : 'no renewal',
  ]
    .filter(Boolean)
    .join(' · ');
}

/** A course whose name, code or type contains `query` (any case); a blank query matches all. */
export function matchesCourse(course: Course, query: string): boolean {
  const q = query.trim().toLowerCase();
  return (
    !q ||
    course.name.toLowerCase().includes(q) ||
    course.code.toLowerCase().includes(q) ||
    humanize(course.type).toLowerCase().includes(q)
  );
}

const isOpen = (e: Enrollment) => e.status === 'assigned' || e.status === 'in_progress';

export function isOverdue(enrollment: Enrollment, today: string): boolean {
  return isOpen(enrollment) && enrollment.due !== null && enrollment.due < today;
}

/** A completion that lapses from today through `horizon` days ahead. */
export function isExpiring(enrollment: Enrollment, today: string, horizon = 30): boolean {
  return (
    enrollment.status === 'completed' &&
    enrollment.expires !== null &&
    enrollment.expires >= today &&
    enrollment.expires <= addDays(today, horizon)
  );
}

export function isExpired(enrollment: Enrollment, today: string): boolean {
  return (
    enrollment.status === 'completed' && enrollment.expires !== null && enrollment.expires < today
  );
}

export type StatusCounts = Readonly<Record<EnrollmentStatus, number>>;

function emptyCounts(): Record<EnrollmentStatus, number> {
  return { assigned: 0, in_progress: 0, completed: 0, cancelled: 0 };
}

/** Completed out of enrollments not cancelled (0–1); null with none. */
export function completionRate(counts: StatusCounts): number | null {
  const live = counts.assigned + counts.in_progress + counts.completed;
  return live > 0 ? counts.completed / live : null;
}

export interface CourseCard {
  readonly course: Course;
  readonly counts: StatusCounts;
  readonly enrolled: number;
  readonly completion: number | null;
  readonly overdue: number;
}

/** One card per course in `statuses` (active by default), busiest first. */
export function courseCards(
  courses: readonly Course[],
  enrollments: readonly Enrollment[],
  today: string,
  statuses: readonly string[] = ['active'],
): CourseCard[] {
  const counts = new Map<string, Record<EnrollmentStatus, number>>();
  const overdue = new Map<string, number>();
  for (const e of enrollments) {
    const c = counts.get(e.courseId) ?? emptyCounts();
    c[e.status] += 1;
    counts.set(e.courseId, c);
    if (isOverdue(e, today)) overdue.set(e.courseId, (overdue.get(e.courseId) ?? 0) + 1);
  }
  return courses
    .filter((course) => statuses.includes(course.status))
    .map((course) => {
      const c = counts.get(course.id) ?? emptyCounts();
      return {
        course,
        counts: c,
        enrolled: c.assigned + c.in_progress + c.completed,
        completion: completionRate(c),
        overdue: overdue.get(course.id) ?? 0,
      };
    })
    .sort((a, b) => b.enrolled - a.enrolled || a.course.name.localeCompare(b.course.name));
}

export interface TrainingSummary {
  readonly counts: StatusCounts;
  readonly enrolled: number;
  readonly completion: number | null;
  readonly overdue: readonly Enrollment[];
  readonly expiring: readonly Enrollment[];
  readonly expired: number;
  readonly expiredRows: readonly Enrollment[];
}

/** Overdue soonest-due first; expiring soonest first. A renewed completion no longer expires. */
export function summarizeTraining(
  enrollments: readonly Enrollment[],
  today: string,
  horizon = 30,
): TrainingSummary {
  const counts = emptyCounts();
  for (const e of enrollments) counts[e.status] += 1;
  const completions = enrollments.filter((e) => e.status === 'completed');
  const renewed = renewedCompletions(
    completions,
    (e) => `${e.employeeId}:${e.courseId}`,
    (e) => e.completed,
  );
  const current = completions.filter((e) => !renewed(e));
  const expiredRows = current
    .filter((e) => isExpired(e, today))
    .sort((a, b) => (b.expires ?? '').localeCompare(a.expires ?? ''));
  return {
    counts,
    enrolled: counts.assigned + counts.in_progress + counts.completed,
    completion: completionRate(counts),
    overdue: enrollments
      .filter((e) => isOverdue(e, today))
      .sort((a, b) => (a.due ?? '').localeCompare(b.due ?? '')),
    expiring: current
      .filter((e) => isExpiring(e, today, horizon))
      .sort((a, b) => (a.expires ?? '').localeCompare(b.expires ?? '')),
    expired: expiredRows.length,
    expiredRows,
  };
}

export interface LearnEnrollment {
  readonly enrollment: Enrollment;
  readonly course: Course;
  readonly learnCourseId: string;
}

const LEARN_ORDER: Readonly<Record<EnrollmentStatus, number>> = {
  in_progress: 0,
  assigned: 1,
  completed: 2,
  cancelled: 3,
};

/**
 * Enrollments of Linear Learn courses (`LEARN:<courseId>`), which move with
 * the employee's Learn progress: in progress first, then not started, then
 * completed; cancelled ones are left out.
 */
export function learnEnrollments(
  courses: readonly Course[],
  enrollments: readonly Enrollment[],
  learnCourseId: (code: string) => string | null,
): LearnEnrollment[] {
  const learn = new Map<string, { course: Course; id: string }>();
  for (const course of courses) {
    const id = learnCourseId(course.code);
    if (id) learn.set(course.id, { course, id });
  }
  const out: LearnEnrollment[] = [];
  for (const enrollment of enrollments) {
    const hit = learn.get(enrollment.courseId);
    if (hit && enrollment.status !== 'cancelled') {
      out.push({ enrollment, course: hit.course, learnCourseId: hit.id });
    }
  }
  return out.sort(
    (a, b) =>
      LEARN_ORDER[a.enrollment.status] - LEARN_ORDER[b.enrollment.status] ||
      a.course.name.localeCompare(b.course.name),
  );
}

export const COURSE_SORTS = [
  '-enrolled',
  'enrolled',
  'course',
  '-course',
  'type',
  '-type',
  'hours',
  '-hours',
  'renewal',
  '-renewal',
  'completion',
  '-completion',
  'overdue',
  '-overdue',
] as const;

export type CourseSort = (typeof COURSE_SORTS)[number];

/**
 * The catalog in `sort` order (`-` descending). Ties keep the given order, so
 * `-enrolled` is the catalog as `courseCards` reads it: busiest first. A
 * course without a figure sorts below every course with one, either way round.
 */
export function sortCourseCards(
  cards: readonly CourseCard[],
  sort: CourseSort,
): readonly CourseCard[] {
  return sortRowsBy(cards, sort, {
    enrolled: (card) => card.enrolled,
    course: (card) => card.course.name,
    type: (card) => humanize(card.course.type),
    hours: (card) => card.course.hours,
    renewal: (card) => card.course.renewalMonths,
    completion: (card) => card.completion,
    overdue: (card) => card.overdue,
  });
}
