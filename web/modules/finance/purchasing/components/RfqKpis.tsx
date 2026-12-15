import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow } from '@erp/components/HubParts';
import type { Comparison } from '../lib/quoteCompare';

/**
 * An RFQ's headline figures: replies against invitations, the lowest complete
 * quote, what it saves, and the fastest delivery. Figures from quotes that did
 * not load show a dash.
 */
export function RfqKpis({
  state,
  busy,
  comparison,
  quoted,
  invited,
  waiting,
  currency,
  supplierName,
}: {
  readonly state: 'loading' | 'failed' | 'ready';
  readonly busy: boolean;
  readonly comparison: Comparison;
  readonly quoted: number;
  readonly invited: number;
  readonly waiting: number;
  readonly currency: string | undefined;
  readonly supplierName: (quote: ErpRecord) => string;
}) {
  if (state === 'loading') return <KpiStripSkeleton count={4} />;
  const failed = state === 'failed';
  const nobodyAsked = invited === 0 && waiting === 0;
  const cheapest = comparison.columns.find((c) => c.id === comparison.cheapestId);
  const fastest = comparison.columns.find((c) => c.id === comparison.fastestId);
  return (
    <KpiRow label="Quotes" busy={busy} className="sm:grid-cols-2 lg:grid-cols-4">
      <StatTile
        label="Quotes"
        value={failed ? '—' : `${formatCount(quoted)} / ${formatCount(invited)}`}
        hint={
          failed
            ? undefined
            : waiting
              ? `${formatCount(waiting)} still to reply`
              : nobodyAsked
                ? 'No supplier asked yet'
                : 'Everyone replied'
        }
        tone={failed || nobodyAsked ? 'neutral' : waiting ? 'warn' : 'good'}
      />
      <StatTile
        label="Lowest total"
        value={cheapest ? formatMoney(cheapest.total, currency) : '—'}
        hint={
          cheapest ? supplierName(cheapest.quote) : failed ? undefined : 'No complete quote yet'
        }
        tone={cheapest ? 'good' : 'neutral'}
      />
      <StatTile
        label="Saving"
        value={comparison.saving > 0 ? formatMoney(comparison.saving, currency) : '—'}
        hint="Lowest against highest quote"
      />
      <StatTile
        label="Fastest"
        value={fastest && fastest.leadTime !== null ? countOf(fastest.leadTime, 'day') : '—'}
        hint={fastest ? supplierName(fastest.quote) : failed ? undefined : 'Lead times compared'}
      />
    </KpiRow>
  );
}
