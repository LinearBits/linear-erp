import { useId } from 'react';
import { LayersIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { shareOfMax } from '@erp/kit/salesAnalytics';
import { ButtonLink } from '@erp/components/ButtonLink';
import { BreakdownList } from '@erp/components/charts/StatParts';
import { ErpStack } from '@erp/components/PageKit';
import { COVERAGE_LABELS, type BenefitsSummary } from '../lib/benefitsHub';
import { enrollmentsPath } from '../lib/paths';

type Tally = BenefitsSummary['byType'];

function MixBlock({
  title,
  label,
  tally,
  nameOf,
  tone,
  ready,
}: {
  readonly title: string;
  readonly label: string;
  readonly tally: Tally;
  readonly nameOf: (key: string) => string;
  readonly tone: 'accent' | 'good';
  readonly ready: boolean;
}) {
  const headingId = useId();
  const counts = tally.map((t) => t.count);
  return (
    <ErpStack as="section" tight aria-labelledby={headingId}>
      <h3 id={headingId} className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
        {title}
      </h3>
      {!ready ? (
        <Skeleton className="h-24 w-full" />
      ) : (
        <BreakdownList
          label={label}
          tone={tone}
          rows={tally.map((t) => ({
            key: t.key,
            name: nameOf(t.key),
            value: formatCount(t.count),
            share: shareOfMax(t.count, counts),
          }))}
        />
      )}
    </ErpStack>
  );
}

/** Active enrollments per plan type and per coverage level, for the hub's inspector. */
export function EnrollmentMix({
  summary,
  ready,
  canEnroll,
}: {
  readonly summary: BenefitsSummary;
  readonly ready: boolean;
  readonly canEnroll: boolean;
}) {
  if (ready && summary.activeEnrollments === 0) {
    return (
      <EmptyState
        icon={<LayersIcon />}
        title="No active enrollments"
        hint="Enroll employees in an active plan to see the mix by plan type and coverage level."
        action={
          canEnroll ? (
            <ButtonLink to={`${enrollmentsPath}?new=1`} variant="ghost">
              New enrollment
            </ButtonLink>
          ) : undefined
        }
      />
    );
  }
  return (
    <ErpStack className="p-[var(--erp-panel-pad,0.75rem)]">
      <MixBlock
        title="Enrollments by plan type"
        label="Active enrollments per plan type"
        tally={summary.byType}
        nameOf={humanize}
        tone="accent"
        ready={ready}
      />
      <MixBlock
        title="Coverage levels"
        label="Active enrollments per coverage level"
        tally={summary.byCoverage}
        nameOf={(key) => COVERAGE_LABELS[key] ?? humanize(key)}
        tone="good"
        ready={ready}
      />
    </ErpStack>
  );
}
