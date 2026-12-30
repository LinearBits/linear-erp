import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import { Btn } from '@linearbits/sdk/ui';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip, KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import type { LoyaltyBalance } from '../lib/customer360';
import { formatMoneyMix, moneyAboveZero } from '../lib/money';
import type { knownFigures, portalSummary } from '../lib/portal';

const COULD_NOT_LOAD = 'Could not load';

/** "From the latest 50 sales and 12 invoices": what a capped spend adds up. */
function spentFrom(summary: ReturnType<typeof portalSummary>): string {
  const parts = [
    summary.spentSales > 0 ? countOf(summary.spentSales, 'sale') : '',
    summary.spentInvoices > 0 ? countOf(summary.spentInvoices, 'invoice') : '',
  ].filter(Boolean);
  return parts.length ? `From the latest ${parts.join(' and ')}` : '';
}

/** The portal's headline figures: spend, purchases, open balance, and loyalty points. */
export function PortalSummaryStrip({
  loading,
  busy,
  summary,
  known,
  invoiceCount,
  loyaltyOn,
  loyalty,
  currency,
  onShowUnpaid,
}: {
  readonly loading: boolean;
  readonly busy: boolean;
  readonly summary: ReturnType<typeof portalSummary>;
  readonly known: ReturnType<typeof knownFigures>;
  readonly invoiceCount: number;
  readonly loyaltyOn: boolean;
  readonly loyalty: ErpResource<LoyaltyBalance | null>;
  /** The company currency the figures are in. */
  readonly currency: string | undefined;
  readonly onShowUnpaid?: (() => void) | undefined;
}) {
  if (loading) return <KpiStripSkeleton count={loyaltyOn ? 5 : 4} />;
  const loyaltyFailed = loyalty.error !== null && loyalty.data === undefined;
  return (
    <KpiStrip label="Customer summary" busy={busy}>
      <StatTile
        label="Total spent"
        value={known.spent ? formatMoneyMix(summary.spent, currency) : '—'}
        hint={!known.spent ? COULD_NOT_LOAD : summary.spentCapped ? spentFrom(summary) : undefined}
        tone={known.spent ? 'good' : 'neutral'}
      />
      <StatTile
        label="Orders & sales"
        value={known.purchases ? formatCount(summary.purchases) : '—'}
        hint={known.purchases ? undefined : COULD_NOT_LOAD}
      />
      <StatTile
        label="Average order"
        value={known.spent ? formatMoney(summary.average, currency) : '—'}
        hint={known.spent ? undefined : COULD_NOT_LOAD}
      />
      <StatTile
        label="Open balance"
        value={known.balance ? formatMoneyMix(summary.openBalance, currency) : '—'}
        hint={
          !known.balance
            ? COULD_NOT_LOAD
            : summary.balanceCapped
              ? `From the latest ${countOf(invoiceCount, 'invoice')}`
              : undefined
        }
        tone={known.balance && moneyAboveZero(summary.openBalance) ? 'warn' : 'neutral'}
        footer={
          onShowUnpaid &&
          known.balance &&
          moneyAboveZero(summary.openBalance) && (
            <Btn variant="quiet" size="xs" onClick={onShowUnpaid}>
              View unpaid invoices
            </Btn>
          )
        }
      />
      {loyaltyOn && (
        <StatTile
          label="Loyalty points"
          value={
            loyaltyFailed
              ? '—'
              : loyalty.data === undefined
                ? '…'
                : formatCount(loyalty.data?.points ?? 0)
          }
          hint={
            loyaltyFailed
              ? COULD_NOT_LOAD
              : loyalty.data === undefined
                ? undefined
                : loyalty.data?.tier || 'Bronze tier'
          }
        />
      )}
    </KpiStrip>
  );
}
