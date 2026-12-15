import { CheckCircle2, MinusCircle, PlusCircle } from 'lucide-react';
import { countOf, formatCount, formatPercent } from '@erp/kit/format';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip } from '@erp/components/CommerceBlocks';
import { READ_PAGE, READ_PAGES } from '../lib/loadPages';
import { matchRate, type ReconSummary } from '../lib/reconciliation';

/** The window's till closes: how many balanced, and the shortfalls and overages. */
export function ReconciliationFigures({
  summary,
  capped,
  busy,
  money,
}: {
  readonly summary: ReconSummary;
  /** The window held more closes than one read takes. */
  readonly capped: boolean;
  readonly busy: boolean;
  readonly money: (n: number) => string;
}) {
  const rate = matchRate(summary);
  return (
    <KpiStrip label="Reconciliation figures" busy={busy}>
      <StatTile
        label="Closes"
        value={formatCount(summary.closes)}
        hint={
          capped
            ? `Latest ${formatCount(READ_PAGE * READ_PAGES)}`
            : `${money(summary.sales)} in sales`
        }
      />
      <StatTile
        label="Balanced"
        value={rate === null ? '—' : formatPercent(rate * 100, 0)}
        hint={`${formatCount(summary.matched)} of the counted closes`}
        icon={CheckCircle2}
        tone="good"
      />
      <StatTile
        label="Short"
        value={money(summary.shortTotal)}
        hint={countOf(summary.short, 'close')}
        icon={MinusCircle}
        tone={summary.short > 0 ? 'bad' : 'neutral'}
      />
      <StatTile
        label="Over"
        value={money(summary.overTotal)}
        hint={countOf(summary.over, 'close')}
        icon={PlusCircle}
        tone={summary.over > 0 ? 'warn' : 'neutral'}
      />
      <StatTile
        label="Not counted"
        value={formatCount(summary.uncounted)}
        hint="Force closed or closed blind"
        tone={summary.uncounted > 0 ? 'warn' : 'neutral'}
      />
    </KpiStrip>
  );
}
