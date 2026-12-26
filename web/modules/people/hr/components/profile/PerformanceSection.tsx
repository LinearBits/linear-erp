import { useMemo } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { StarIcon, TargetIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { dayRangeLabel, isoDayOf, localIsoDay } from '@erp/kit/days';
import { countOf, formatQuantity } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { DataTable } from '@erp/components/DataTable';
import { ErpColumns, ErpSection } from '@erp/components/PageKit';
import { StatusMix } from '@erp/components/charts/StatusMix';
import { SeeAll, StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { employeeListLink, recordLink } from '../../lib/links';
import { num, text } from '../../lib/raw';
import { averageScore } from '../../lib/selfService';
import { GOAL_STATUS, optionOf, REVIEW_STATUS } from '../../lib/statuses';
import { useEmployeeRecords, useNames } from '../../lib/profileData';
import { dayText } from '../format';
import { SectionLoading } from './SectionLoading';
import { ShowingNote } from './ShowingNote';

const REVIEW_FIELDS = [
  'id',
  'reviewer_id',
  'review_period_start',
  'review_period_end',
  'overall_score',
  'status',
];
const GOAL_FIELDS = ['id', 'name', 'metric', 'target_value', 'due_date', 'status'];

export function useReviews(employeeId: string, enabled: boolean) {
  return useEmployeeRecords(
    'PerformanceReview',
    employeeId,
    REVIEW_FIELDS,
    '-review_period_end',
    enabled,
    20,
  );
}

function Stars({ score }: { readonly score: number | null }) {
  if (score === null) return <span className={cn(chromeText.xs, 'text-ink3')}>Not scored</span>;
  return (
    <span
      role="img"
      className="inline-flex items-center gap-0.5"
      aria-label={`${formatQuantity(score)} of 5`}
    >
      {[1, 2, 3, 4, 5].map((n) => (
        <StarIcon
          key={n}
          aria-hidden="true"
          className={cn(
            'size-3',
            n <= Math.round(score) ? 'fill-[var(--eh)] text-[var(--eh)]' : 'text-edge2',
          )}
        />
      ))}
      <span
        aria-hidden="true"
        className={cn(chromeText.xs, 'ms-1 font-medium text-ink2 tabular-nums')}
      >
        {formatQuantity(score)}
      </span>
    </span>
  );
}

/** The profile's Performance tab: reviews with their scores, and goals by status. */
export function PerformanceSection({
  employeeId,
  showReviews,
  showGoals,
}: {
  readonly employeeId: string;
  readonly showReviews: boolean;
  readonly showGoals: boolean;
}) {
  const navigate = useNavigate();
  const today = localIsoDay();
  const reviews = useReviews(employeeId, showReviews);
  const goals = useEmployeeRecords(
    'PerformanceGoal',
    employeeId,
    GOAL_FIELDS,
    'due_date',
    showGoals,
    50,
  );
  const reviewRows = useMemo(() => reviews.data?.items ?? [], [reviews.data]);
  const reviewers = useNames(
    'Employee',
    reviewRows.map((r) => text(r['reviewer_id'])),
    showReviews,
  );
  const goalRows = useMemo(() => goals.data?.items ?? [], [goals.data]);
  const scores = useMemo(
    () =>
      reviewRows.map((r) =>
        r['overall_score'] === null || r['overall_score'] === undefined
          ? null
          : num(r['overall_score']),
      ),
    [reviewRows],
  );
  const average = averageScore(scores);
  const averageText = average === null ? '—' : formatQuantity(average);
  const scored = scores.filter((score) => score !== null).length;
  const overdue = goalRows.filter(
    (g) => g['status'] === 'active' && (isoDayOf(g['due_date']) ?? '9999') < today,
  ).length;
  const goalMix = useMemo(
    () =>
      GOAL_STATUS.map((o) => ({
        key: o.value,
        label: o.label,
        tone: o.tone ?? 'neutral',
        count: goalRows.filter((g) => g['status'] === o.value).length,
      })),
    [goalRows],
  );

  return (
    <ErpColumns template={showReviews && showGoals ? undefined : 'minmax(0, 1fr)'}>
      {showReviews && (
        <ErpSection
          title="Reviews"
          description="Performance reviews, newest first, with their overall score."
          count={reviews.data ? reviewRows.length : undefined}
          padded
          actions={
            <SeeAll to={employeeListLink('performance', 'reviews', employeeId, '&status=all')}>
              All reviews
            </SeeAll>
          }
        >
          {reviews.error && !reviews.data ? (
            <LoadFailed
              title="Could not load reviews."
              error={reviews.error}
              onRetry={reviews.reload}
              bare
            />
          ) : !reviews.data ? (
            <SectionLoading />
          ) : reviewRows.length === 0 ? (
            <EmptyState
              className="py-4"
              icon={<StarIcon />}
              title="No reviews yet"
              hint="Reviews of this employee show here once they are written."
            />
          ) : (
            <>
              <p className={cn(chromeText.xs, 'mb-2 text-ink3')}>
                {`Average score ${averageText} across ${countOf(scored, 'scored review')}`}
              </p>
              <ul className="flex flex-col divide-y divide-edge">
                {reviewRows.map((r, i) => (
                  <li key={String(r.id ?? i)}>
                    <Link
                      to={recordLink('reviews', r.id, 'performance')}
                      className={cn(
                        focusRing,
                        '-mx-1 flex items-center gap-2 rounded px-1 py-1.5 hover:bg-panel2',
                      )}
                    >
                      <span className="min-w-0 flex-1">
                        <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                          {dayRangeLabel(
                            isoDayOf(r['review_period_start']) ?? '',
                            isoDayOf(r['review_period_end']) ?? '',
                          ) || 'Review'}
                        </span>
                        <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                          {`By ${reviewers.data?.get(text(r['reviewer_id']))?.['full_name'] ?? 'reviewer'}`}
                        </span>
                      </span>
                      <Stars score={scores[i] ?? null} />
                      <StatusChip option={optionOf(REVIEW_STATUS, r['status'])} />
                    </Link>
                  </li>
                ))}
              </ul>
              <ShowingNote
                shown={reviewRows.length}
                total={reviews.data.total}
                one="review"
                className="mt-2"
              />
            </>
          )}
        </ErpSection>
      )}
      {showGoals && (
        <ErpSection
          title="Goals"
          description="Goals by status, soonest due first."
          count={goals.data ? goalRows.length : undefined}
          padded
          bodyClassName="flex flex-col gap-2"
          actions={
            <SeeAll to={employeeListLink('performance', 'goals', employeeId, '&status=all')}>
              All goals
            </SeeAll>
          }
        >
          {goals.error && !goals.data ? (
            <LoadFailed
              title="Could not load goals."
              error={goals.error}
              onRetry={goals.reload}
              bare
            />
          ) : !goals.data ? (
            <SectionLoading />
          ) : goalRows.length === 0 ? (
            <EmptyState
              className="py-4"
              icon={<TargetIcon />}
              title="No goals set"
              hint="Goals set for this employee in Performance show here."
            />
          ) : (
            <>
              <StatusMix parts={goalMix} label="Goals by status" />
              {overdue > 0 && (
                <p className={cn(chromeText.xs, 'font-medium text-bad')}>
                  {`${countOf(overdue, 'active goal')} ${plural(overdue, 'is', 'are')} past due`}
                </p>
              )}
              <DataTable
                label="Goals"
                rows={goalRows}
                rowKey={(g, i) => String(g.id ?? i)}
                onRowActivate={(g) => void navigate(recordLink('goals', g.id, 'performance'))}
                empty={{ title: 'No goals' }}
                columns={[
                  { key: 'name', header: 'Goal', render: (g) => text(g['name']) || '—' },
                  {
                    key: 'target',
                    header: 'Target',
                    render: (g) =>
                      [
                        text(g['metric']),
                        g['target_value'] != null ? formatQuantity(num(g['target_value'])) : '',
                      ]
                        .filter(Boolean)
                        .join(' · ') || '—',
                  },
                  {
                    key: 'due',
                    header: 'Due',
                    render: (g) => {
                      const due = isoDayOf(g['due_date']);
                      const late = g['status'] === 'active' && due !== null && due < today;
                      return (
                        <span className={late ? 'font-medium text-bad' : undefined}>
                          {dayText(due)}
                        </span>
                      );
                    },
                  },
                  {
                    key: 'status',
                    header: 'Status',
                    render: (g) => <StatusChip option={optionOf(GOAL_STATUS, g['status'])} />,
                  },
                ]}
              />
              <ShowingNote shown={goalRows.length} total={goals.data.total} one="goal" />
            </>
          )}
        </ErpSection>
      )}
    </ErpColumns>
  );
}
