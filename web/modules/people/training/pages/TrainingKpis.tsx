import {
  AlarmClockIcon,
  BookOpenIcon,
  CalendarClockIcon,
  CheckCircle2Icon,
  PlayCircleIcon,
  UsersIcon,
} from 'lucide-react';
import { formatCount } from '@erp/kit/format';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { KpiRow } from '@erp/components/HubParts';
import { coursesPath, enrollmentsPath } from '../lib/links';
import { percent, type TrainingSummary } from '../lib/trainingHub';

const ENROLLMENT_TILES = 5;

/** The hub's summary tiles: the catalog, then enrollments for viewers who may read them. */
export function TrainingKpis({
  courses,
  summary,
  busy,
}: {
  /** Null while the catalog loads; undefined when it could not load. */
  readonly courses: { readonly active: number; readonly total: number } | null | undefined;
  /** Undefined when enrollments cannot be read (no permission, or the read failed); null while they load. */
  readonly summary: TrainingSummary | null | undefined;
  /** The figures are being read again. */
  readonly busy: boolean;
}) {
  if (courses === undefined && summary === undefined) return null;
  if (courses === null && !summary) {
    return <KpiStripSkeleton count={summary === null ? ENROLLMENT_TILES + 1 : 1} />;
  }
  return (
    <KpiRow label="Training at a glance" busy={busy}>
      {courses === undefined ? null : courses ? (
        <StatTile
          label="Active courses"
          value={formatCount(courses.active)}
          hint={`${formatCount(courses.total)} in the catalog`}
          icon={BookOpenIcon}
          to={`${coursesPath()}?status=active`}
        />
      ) : (
        <StatTileSkeleton />
      )}
      {summary === undefined ? null : summary ? (
        <>
          <StatTile
            label="Enrolled"
            value={formatCount(summary.enrolled)}
            hint={`${formatCount(summary.counts.assigned)} not started`}
            icon={UsersIcon}
            to={`${enrollmentsPath()}?status=assigned`}
          />
          <StatTile
            label="In progress"
            value={formatCount(summary.counts.in_progress)}
            icon={PlayCircleIcon}
            to={`${enrollmentsPath()}?status=in_progress`}
          />
          <StatTile
            label="Completion"
            value={percent(summary.completion)}
            hint={`${formatCount(summary.counts.completed)} completed`}
            tone={summary.completion !== null ? 'good' : 'neutral'}
            icon={CheckCircle2Icon}
            to={`${enrollmentsPath()}?status=completed`}
          />
          <StatTile
            label="Overdue"
            value={formatCount(summary.overdue.length)}
            hint="Not finished by the due date"
            tone={summary.overdue.length > 0 ? 'bad' : 'neutral'}
            icon={AlarmClockIcon}
          />
          <StatTile
            label="Expiring in 30 days"
            value={formatCount(summary.expiring.length)}
            hint={
              summary.expired > 0
                ? `${formatCount(summary.expired)} already lapsed`
                : 'Completions to renew'
            }
            tone={summary.expiring.length > 0 ? 'warn' : 'neutral'}
            icon={CalendarClockIcon}
          />
        </>
      ) : (
        Array.from({ length: ENROLLMENT_TILES }, (_, n) => <StatTileSkeleton key={n} />)
      )}
    </KpiRow>
  );
}
