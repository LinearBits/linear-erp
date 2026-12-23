import { ClipboardCheckIcon, FlagIcon, GaugeIcon, HourglassIcon, StarIcon } from 'lucide-react';
import { countOf, formatCount, formatDecimal, formatPercent } from '@erp/kit/format';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { KpiRow } from '@erp/components/HubParts';
import type { GoalSummary, ScoreSummary } from '../lib/performanceHub';
import { goalsPath, reviewsPath } from '../lib/paths';

/**
 * The hub's headline figures: goal tiles once goals are read, review tiles
 * once reviews are. A set that could not load is left out; its own section
 * says so and offers a retry.
 */
export function PerformanceFigures({
  goals,
  goalsFailed,
  reviews,
  showReviews,
  year,
  busy,
}: {
  /** Null until the goals are read. */
  readonly goals: GoalSummary | null;
  readonly goalsFailed: boolean;
  /** Null until the reviews are read. */
  readonly reviews: { readonly awaiting: number; readonly scores: ScoreSummary } | null;
  readonly showReviews: boolean;
  readonly year: number | null;
  readonly busy: boolean;
}) {
  if (!goals && !goalsFailed && (!showReviews || !reviews)) {
    return <KpiStripSkeleton count={showReviews ? 6 : 4} />;
  }
  if (!goals && !showReviews) return null;
  return (
    <KpiRow label="Performance at a glance" busy={busy}>
      {goals ? (
        <>
          <StatTile
            label="Active goals"
            value={formatCount(goals.byStatus.active)}
            hint={`${formatCount(goals.byStatus.draft)} in draft`}
            icon={FlagIcon}
            to={`${goalsPath}?status=active`}
          />
          <StatTile
            label="Overdue goals"
            value={formatCount(goals.overdue)}
            hint="Active past their due date"
            tone={goals.overdue > 0 ? 'bad' : 'neutral'}
            icon={HourglassIcon}
            to={`${goalsPath}?status=active&sort=due_date`}
          />
          <StatTile
            label="Due in 30 days"
            value={formatCount(goals.dueSoon)}
            hint="Active goals"
            tone={goals.dueSoon > 0 ? 'warn' : 'neutral'}
          />
          <StatTile
            label="Completion"
            value={
              goals.completionRate === null ? '—' : formatPercent(goals.completionRate * 100, 0)
            }
            hint={`${formatCount(goals.byStatus.completed)} completed of live goals`}
            tone={goals.completionRate !== null ? 'good' : 'neutral'}
            icon={GaugeIcon}
            to={`${goalsPath}?status=completed`}
          />
        </>
      ) : (
        !goalsFailed && [0, 1, 2, 3].map((n) => <StatTileSkeleton key={n} />)
      )}
      {showReviews &&
        (reviews ? (
          <>
            <StatTile
              label="Awaiting approval"
              value={formatCount(reviews.awaiting)}
              hint={year ? `Reviews ending ${year}` : 'Submitted reviews'}
              tone={reviews.awaiting > 0 ? 'warn' : 'neutral'}
              icon={ClipboardCheckIcon}
              to={`${reviewsPath}?status=submitted`}
            />
            <StatTile
              label="Average score"
              value={
                reviews.scores.average === null ? '—' : formatDecimal(reviews.scores.average, 1)
              }
              hint={`Out of 5, from ${countOf(reviews.scores.scored, 'scored review')}`}
              icon={StarIcon}
            />
          </>
        ) : (
          [0, 1].map((n) => <StatTileSkeleton key={`r${n}`} />)
        ))}
    </KpiRow>
  );
}
