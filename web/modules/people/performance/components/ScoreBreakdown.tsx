import { StarIcon } from 'lucide-react';
import { EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { shareOfMax } from '@erp/kit/salesAnalytics';
import { ButtonLink } from '@erp/components/ButtonLink';
import { BreakdownList } from '@erp/components/charts/StatParts';
import { ErpSection } from '@erp/components/PageKit';
import { scoreOutOf5, type ScoreSummary } from '../lib/performanceHub';
import { reviewsPath } from '../lib/paths';

const SCORES = [5, 4, 3, 2, 1] as const;

/** Reviews of the chosen period per score, highest first. */
export function ScoreBreakdown({
  scores,
  year,
  loaded,
}: {
  readonly scores: ScoreSummary;
  readonly year: number | null;
  readonly loaded: boolean;
}) {
  return (
    <ErpSection
      id="scores"
      title={year ? `Scores, reviews ending ${year}` : 'Scores'}
      icon={StarIcon}
      count={loaded ? scores.scored : undefined}
      resetKeys={[year, scores]}
      padded
    >
      {!loaded ? (
        <Skeleton className="h-32 w-full" ariaLabel="Loading scores" />
      ) : scores.scored === 0 ? (
        <EmptyState
          icon={<StarIcon />}
          title="No scores yet"
          hint="A reviewer scores a review from 1 to 5 before submitting it."
          action={
            <ButtonLink to={`${reviewsPath}?status=draft`} variant="ghost">
              Open draft reviews
            </ButtonLink>
          }
        />
      ) : (
        <BreakdownList
          label="Reviews per score"
          tone="good"
          rows={SCORES.map((score) => {
            const count = scores.buckets[score - 1] ?? 0;
            return {
              key: String(score),
              name: scoreOutOf5(score),
              value: formatCount(count),
              share: shareOfMax(count, scores.buckets),
            };
          })}
        />
      )}
    </ErpSection>
  );
}
