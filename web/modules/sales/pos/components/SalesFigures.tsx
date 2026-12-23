import { BanIcon, ShoppingCartIcon, WalletIcon } from 'lucide-react';
import { EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatCount, formatMoney } from '@erp/kit/format';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { KpiStrip, KpiStripSkeleton, LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpColumns, ErpSection } from '@erp/components/PageKit';
import { READ_PAGE, READ_PAGES } from '../lib/loadPages';
import type { SalesPeriod, SalesSummary } from '../lib/salesLedger';
import { tenderLabel } from './ReceiptSheet';

/**
 * The window's takings on top of the sales ledger: the KPI row and the split
 * by payment method. A failed read is a quiet line, spoken once without taking
 * focus from the page; a failed refresh keeps the last figures under it.
 */
export function SalesFigures({
  figures,
  currency,
  period,
}: {
  readonly figures: ErpResource<{
    readonly summary: SalesSummary;
    readonly capped: boolean;
    readonly voided: number;
  }>;
  readonly currency: string | undefined;
  readonly period: SalesPeriod;
}) {
  const f = figures.data;
  const tenderMax = Math.max(0, ...(f?.summary.tenders.map((t) => t.amount) ?? []));
  const failed = figures.error ? (
    <LoadFailed quiet what="the takings" error={figures.error} onRetry={figures.reload} />
  ) : null;
  if (failed && !f) return failed;
  return (
    <>
      {failed}
      <ErpColumns template="minmax(0,1fr) minmax(16rem,22rem)">
        {!f ? (
          <KpiStripSkeleton count={4} />
        ) : (
          <KpiStrip
            label="Takings"
            busy={figures.loading}
            className="xl:grid-cols-2 2xl:grid-cols-4"
          >
            <StatTile
              label="Takings"
              value={formatMoney(f.summary.takings, currency)}
              hint={f.capped ? `Latest ${countOf(READ_PAGE * READ_PAGES, 'sale')}` : 'Less refunds'}
              icon={WalletIcon}
              tone="good"
            />
            <StatTile label="Sales" value={formatCount(f.summary.sales)} icon={ShoppingCartIcon} />
            <StatTile label="Average sale" value={formatMoney(f.summary.average, currency)} />
            <StatTile
              label="Voided"
              value={formatCount(f.voided)}
              icon={BanIcon}
              tone={f.voided > 0 ? 'warn' : 'neutral'}
              to={`${erpModulePath('pos', 'sales')}?period=${period}&status=voided`}
            />
          </KpiStrip>
        )}
        <ErpSection id="paid-by" title="Paid by" icon={WalletIcon} padded resetKeys={[period]}>
          {!f ? (
            <Skeleton className="h-16 w-full" ariaLabel="Loading the payment split" />
          ) : f.summary.tenders.length === 0 ? (
            <EmptyState
              className="py-3"
              icon={<WalletIcon />}
              title="No sales in this period"
              hint="The split by payment method shows once a sale completes."
            />
          ) : (
            <BreakdownList
              label="Takings by payment method"
              tone="good"
              rows={f.summary.tenders.map((t) => ({
                key: t.method,
                name: tenderLabel(t.method),
                detail: countOf(t.count, 'sale'),
                value: formatMoney(t.amount, currency),
                share: tenderMax > 0 ? t.amount / tenderMax : 0,
              }))}
            />
          )}
        </ErpSection>
      </ErpColumns>
    </>
  );
}
