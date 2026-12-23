import { Link } from 'react-router-dom';
import { CheckCircle2Icon } from 'lucide-react';
import {
  Chip,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  RADIUS_CTRL,
  Skeleton,
  type UiTone,
} from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { learnCourseHref, learnProgressLabel } from '@erp/kit/learnTraining';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import { enrollmentLink } from '../lib/links';
import {
  enrollmentStatusLabel,
  type Course,
  type Enrollment,
  type EnrollmentStatus,
  type LearnEnrollment,
} from '../lib/trainingHub';
import { LearnLink } from './LearnLink';

export interface AttentionItem {
  readonly e: Enrollment;
  readonly kind: 'overdue' | 'expiring';
}

function EmployeeAndCourse({
  employee,
  detail,
}: {
  readonly employee: string;
  readonly detail: string;
}) {
  return (
    <>
      <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
        {employee || 'Employee'}
      </span>
      <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{detail}</span>
    </>
  );
}

/** Training past its due date, then completions about to lapse. */
export function AttentionList({
  items,
  loading,
  error,
  onRetry,
  nameOf,
  courseById,
}: {
  readonly items: readonly AttentionItem[];
  readonly loading: boolean;
  /** The page raises the same failure, so this one is a quiet status. */
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly nameOf: (id: string) => string;
  readonly courseById: ReadonlyMap<string, Course>;
}) {
  return (
    <div className="p-[var(--erp-panel-pad,0.75rem)]">
      {error ? (
        <LoadFailed title="Enrollments could not load" error={error} onRetry={onRetry} bare quiet />
      ) : loading ? (
        <div role="status" aria-label="Loading enrollments">
          <Skeleton className="h-40 w-full" />
        </div>
      ) : items.length === 0 ? (
        <EmptyState
          icon={<CheckCircle2Icon />}
          title="Nothing late or lapsing"
          hint="Training past its due date, and completions expiring in 30 days, show here."
        />
      ) : (
        <ul aria-label="Overdue and expiring training" className="m-0 flex list-none flex-col p-0">
          {items.map(({ e, kind }) => {
            const day = kind === 'overdue' ? e.due : e.expires;
            return (
              <li key={e.id}>
                <Link
                  to={enrollmentLink(e.id)}
                  className={cn(
                    focusRing,
                    RADIUS_CTRL,
                    '-mx-1.5 flex min-w-0 items-center gap-2 px-1.5 py-1.5 hover:bg-panel2',
                  )}
                >
                  <span className="min-w-0 flex-1">
                    <EmployeeAndCourse
                      employee={nameOf(e.employeeId)}
                      detail={courseById.get(e.courseId)?.name ?? 'Course'}
                    />
                  </span>
                  <Chip tone={kind === 'overdue' ? 'bad' : 'warn'} icon={null} className="shrink-0">
                    {kind === 'overdue' ? 'Due' : 'Expires'}{' '}
                    {day && <Timestamp value={day} show="short" />}
                  </Chip>
                </Link>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

const LEARN_TONE: Readonly<Record<EnrollmentStatus, UiTone>> = {
  completed: 'good',
  in_progress: 'accent',
  assigned: 'muted',
  cancelled: 'muted',
};

/** Enrollments in Linear Learn courses, which move with the employee's Learn progress. */
export function LearnProgressSection({
  rows,
  limit,
  nameOf,
}: {
  readonly rows: readonly LearnEnrollment[];
  readonly limit: number;
  readonly nameOf: (id: string) => string;
}) {
  const shown = rows.slice(0, limit);
  return (
    <ErpSection
      id="learn-progress"
      title="Linear Learn progress"
      count={rows.length}
      description="Enrollments in Linear Learn courses start and complete as the employee works through the course in Linear Learn."
      padded
    >
      <ul
        aria-label="Linear Learn enrollments"
        className="m-0 flex list-none flex-col divide-y divide-edge p-0"
      >
        {shown.map(({ enrollment, course, learnCourseId }) => (
          <li key={enrollment.id} className="flex min-w-0 items-center gap-2 py-1.5">
            <Link
              to={enrollmentLink(enrollment.id)}
              className={cn(focusRing, 'min-w-0 flex-1 hover:underline')}
            >
              <EmployeeAndCourse
                employee={nameOf(enrollment.employeeId)}
                detail={`${course.name} · ${learnProgressLabel(enrollment.status)}`}
              />
            </Link>
            <Chip tone={LEARN_TONE[enrollment.status]} icon={null} className="shrink-0">
              {enrollmentStatusLabel(enrollment.status)}
            </Chip>
            <span className={cn(chromeText.xs, 'shrink-0')}>
              <LearnLink href={learnCourseHref(learnCourseId)}>Continue in Linear Learn</LearnLink>
            </span>
          </li>
        ))}
      </ul>
      {rows.length > shown.length && (
        <p className={cn(chromeText.xs, 'mb-0 mt-2 text-ink3')}>
          {`${formatCount(rows.length - shown.length)} more under Enrollments.`}
        </p>
      )}
    </ErpSection>
  );
}
