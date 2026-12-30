import { useState } from 'react';
import { Link } from 'react-router-dom';
import { CheckCircle2Icon } from 'lucide-react';
import {
  Chip,
  Btn,
  INPUT_CLS,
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
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { Timestamp } from '@erp/components/Timestamp';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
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
  readonly kind: 'overdue' | 'expiring' | 'expired';
}

const ATTENTION_STEP = 12;
const KINDS = { overdue: 'Overdue', expiring: 'Expiring soon', expired: 'Expired' } as const;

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

/** Open assignments past due and the latest completions due for renewal. */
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
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('');
  const [limit, setLimit] = useState(ATTENTION_STEP);
  const needle = query.trim().toLowerCase();
  const matching = items.filter(({ e, kind }) => {
    if (filter && filter !== kind) return false;
    const course = courseById.get(e.courseId);
    return (
      !needle ||
      [nameOf(e.employeeId), course?.name, course?.code].some((value) =>
        value?.toLowerCase().includes(needle),
      )
    );
  });
  const changeQuery = (value: string) => {
    setQuery(value);
    setLimit(ATTENTION_STEP);
  };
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
          hint="Overdue assignments, expired completions, and those expiring in 30 days show here."
        />
      ) : (
        <>
          <div className="mb-2 flex flex-wrap items-center gap-2">
            <SearchField
              label="Find training follow-up"
              placeholder="Employee or course"
              className="min-w-40 flex-1"
              value={query}
              onChange={changeQuery}
              onClear={() => changeQuery('')}
              clearLabel="Clear follow-up search"
            />
            <select
              className={cn(INPUT_CLS, 'w-auto')}
              aria-label="Follow-up status"
              value={filter}
              onChange={(event) => {
                setFilter(event.target.value);
                setLimit(ATTENTION_STEP);
              }}
            >
              <option value="">All follow-ups</option>
              {Object.entries(KINDS).map(([key, label]) => (
                <option key={key} value={key}>
                  {label}
                </option>
              ))}
            </select>
            <ReportCsvButton
              title="Training follow-up"
              label="Download list"
              csvOnly
              disabled={matching.length === 0}
              header={['Employee', 'Course', 'Reason', 'Date']}
              rows={() =>
                matching.map(({ e, kind }) => [
                  nameOf(e.employeeId),
                  courseById.get(e.courseId)?.name ?? '',
                  KINDS[kind],
                  kind === 'overdue' ? e.due : e.expires,
                ])
              }
            />
          </div>
          {matching.length === 0 ? (
            <NoMatches
              bare
              title="No matching follow-ups"
              onClear={() => {
                setFilter('');
                changeQuery('');
              }}
            />
          ) : (
            <ul aria-label="Training follow-up" className="m-0 flex list-none flex-col p-0">
              {matching.slice(0, limit).map(({ e, kind }) => {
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
                      <Chip
                        tone={kind === 'expiring' ? 'warn' : 'bad'}
                        icon={null}
                        className="shrink-0"
                      >
                        {kind === 'overdue' ? 'Due' : kind === 'expired' ? 'Expired' : 'Expires'}{' '}
                        {day && <Timestamp value={day} show="short" />}
                      </Chip>
                    </Link>
                  </li>
                );
              })}
            </ul>
          )}
          {matching.length > limit && (
            <Btn
              size="sm"
              variant="quiet"
              onClick={() => setLimit((count) => count + ATTENTION_STEP)}
            >
              Show more ({formatCount(matching.length - limit)} remaining)
            </Btn>
          )}
        </>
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
