import { GaugeIcon, TargetIcon, TrendingUpIcon, WalletIcon } from 'lucide-react';
import { countOf } from '@erp/kit/format';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { KpiRow } from '@erp/components/HubParts';
import { StatTile } from '@erp/components/charts/StatParts';
import type { PlanSeries } from '../lib/budgetGrid';

/**
 * The planner's headline figures: what the shown accounts budget, what was
 * posted so far, the year at the recent pace, and the projected gap. Posted
 * figures read "—" until they load (or when they cannot be read).
 */
export function PlanSummary({
  loading,
  busy,
  budgeted,
  accounts,
  lines,
  series,
  actualsReady,
  reachedLabel,
  overIsBad,
  money,
}: {
  readonly loading: boolean;
  readonly busy: boolean;
  readonly budgeted: number;
  readonly accounts: number;
  readonly lines: number;
  readonly series: PlanSeries;
  readonly actualsReady: boolean;
  /** The last month with postings ("Mar"), or null before the year starts. */
  readonly reachedLabel: string | null;
  /** Spending more than planned is bad (costs); for revenue, falling short is. */
  readonly overIsBad: boolean;
  readonly money: (value: number) => string;
}) {
  if (loading) return <KpiStripSkeleton count={4} />;
  const gap = series.budget - series.projected;
  const onBudget = Math.abs(gap) < 0.005;
  return (
    <KpiRow label="Budget summary" busy={busy}>
      <StatTile
        icon={WalletIcon}
        label="Budgeted"
        value={money(budgeted)}
        hint={`${countOf(accounts, 'account')} · ${countOf(lines, 'line')}`}
      />
      <StatTile
        icon={TrendingUpIcon}
        label="Actual to date"
        value={actualsReady ? money(series.actualToDate) : '—'}
        hint={reachedLabel !== null ? `Through ${reachedLabel}` : 'The year has not started'}
        spark={series.points.filter((p) => p.actual !== null).map((p) => p.actual ?? 0)}
      />
      <StatTile
        icon={GaugeIcon}
        label="Projected year"
        value={actualsReady ? money(series.projected) : '—'}
        hint={actualsReady ? `At ${money(series.runRate)} a month` : undefined}
      />
      <StatTile
        icon={TargetIcon}
        label={
          onBudget
            ? 'Projected on budget'
            : gap > 0
              ? 'Projected under budget'
              : 'Projected over budget'
        }
        value={actualsReady ? money(Math.abs(gap)) : '—'}
        tone={!actualsReady ? 'neutral' : onBudget || gap > 0 === overIsBad ? 'good' : 'bad'}
      />
    </KpiRow>
  );
}
