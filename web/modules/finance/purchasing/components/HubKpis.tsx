import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { num } from '@erp/kit/supplyStock';
import { KpiStripSkeleton, LoadFailed } from '@erp/components/CommerceBlocks';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow } from '@erp/components/HubParts';
import { preferredTotal } from '../lib/procurement';

/** `getPurchaseOrderMetrics`. */
export interface PurchaseMetrics {
  readonly total_count?: number;
  readonly approved_count?: number;
  readonly pending_count?: number;
  readonly total_amount?: number;
  readonly amounts_by_currency?: Record<string, number>;
}

/**
 * The hub's headline figures: committed spend (in the company currency when
 * orders use it), order counts, approvals waiting and goods to receive. The
 * stage figures stand even when the spend figures fail to load; that failure
 * is a quiet status line: spoken once, while focus stays where the viewer is.
 */
export function HubKpis({
  metrics,
  error,
  loading,
  onRetry,
  currency,
  waiting,
  drafts,
  toReceive,
  late,
}: {
  readonly metrics: PurchaseMetrics | undefined;
  readonly error: string | null;
  readonly loading: boolean;
  readonly onRetry: () => void;
  readonly currency: string | undefined;
  readonly waiting: number;
  readonly drafts: number;
  readonly toReceive: number;
  readonly late: number;
}) {
  if (!metrics && !error) return <KpiStripSkeleton count={4} />;
  // The server lists every currency an order is in; drafts alone commit nothing.
  const committed = preferredTotal(
    new Map(
      Object.entries(metrics?.amounts_by_currency ?? {}).filter(([, amount]) => num(amount) !== 0),
    ),
    currency,
    num(metrics?.total_amount),
  );
  return (
    <>
      {error && <LoadFailed quiet what="purchasing figures" error={error} onRetry={onRetry} />}
      <KpiRow label="Purchasing summary" busy={loading} className="sm:grid-cols-2 lg:grid-cols-4">
        <StatTile
          label="Committed spend"
          value={metrics ? formatMoney(committed.amount, committed.code || currency) : '—'}
          hint={
            committed.others > 0
              ? `Plus orders in ${countOf(committed.others, 'other currency', 'other currencies')}`
              : 'Approved orders, received or not'
          }
        />
        <StatTile
          label="Orders"
          value={metrics ? formatCount(num(metrics.total_count)) : '—'}
          hint={
            metrics ? `${formatCount(num(metrics.approved_count))} approved or further` : undefined
          }
        />
        <StatTile
          label="Waiting for approval"
          value={formatCount(waiting)}
          hint={`${countOf(drafts, 'draft')} not submitted yet`}
          tone={waiting > 0 ? 'warn' : 'neutral'}
        />
        <StatTile
          label="Goods to receive"
          value={formatCount(toReceive)}
          hint={late > 0 ? `${formatCount(late)} late` : 'On open orders'}
          tone={late > 0 ? 'bad' : 'neutral'}
        />
      </KpiRow>
    </>
  );
}
