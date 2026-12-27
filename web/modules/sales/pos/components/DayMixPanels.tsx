import { CoinsIcon, PackageIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { countOf, formatCount, formatQuantity } from '@erp/kit/format';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection } from '@erp/components/PageKit';
import { BreakdownList } from '@erp/components/charts/StatParts';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import type { DaySalesMix } from '../lib/endOfDay';
import { tenderLabel } from './ReceiptSheet';

/** The day's sales mix: its best-selling items and its sales by payment method. */
export function DayMixPanels({
  sales,
  mix,
  money,
  waiting,
  resetKeys,
}: {
  readonly sales: ErpResource<{ readonly rows: readonly unknown[]; readonly capped: boolean }>;
  readonly mix: DaySalesMix;
  readonly money: (n: number) => string;
  /** The day's tills are still loading, so their sales are not read yet. */
  readonly waiting: boolean;
  /** The day and register the panels show: a new pick retries a panel that failed. */
  readonly resetKeys: readonly unknown[];
}) {
  const topLargest = Math.max(...mix.topItems.map((i) => i.amount), 0);
  const pending = waiting || (sales.loading && !sales.data);
  return (
    <>
      <ErpSection
        id="top-items"
        title="Top items"
        icon={PackageIcon}
        count={mix.topItems.length > 0 ? mix.topItems.length : undefined}
        padded
        resetKeys={resetKeys}
      >
        {sales.data && sales.lastError && (
          <RefreshFailed
            quiet
            what="the latest sales"
            error={sales.lastError}
            onRetry={sales.reload}
          />
        )}
        {sales.error && !sales.data ? (
          <LoadFailed
            bare
            title="Could not load the day’s sales."
            error={sales.error}
            onRetry={sales.reload}
          />
        ) : pending ? (
          <Skeleton className="h-24 w-full" ariaLabel="Reading the day’s sales" />
        ) : mix.topItems.length === 0 ? (
          <EmptyState
            className="py-3"
            icon={<PackageIcon />}
            title="No item sold on these tills"
            hint="Pick another day or register."
          />
        ) : (
          <BreakdownList
            label="Top items"
            tone="good"
            rows={mix.topItems.map((item) => ({
              key: item.key,
              name: item.name,
              detail: `${formatQuantity(item.quantity)} sold`,
              value: money(item.amount),
              share: topLargest > 0 ? item.amount / topLargest : 0,
            }))}
          />
        )}
        {sales.data?.capped && (
          <p className={cn(chromeText.xs, 'mt-2 text-warn')}>
            Covers the latest {formatCount(sales.data.rows.length)} sales only.
          </p>
        )}
      </ErpSection>
      <ErpSection
        id="sales-by-payment-method"
        title="Sales by payment method"
        icon={CoinsIcon}
        padded
        resetKeys={resetKeys}
      >
        {sales.error && !sales.data ? (
          <LoadFailed
            bare
            quiet
            title="Could not load sales by payment method."
            hint="Try again under Top items, or refresh the page’s figures."
          />
        ) : pending ? (
          <Skeleton className="h-24 w-full" ariaLabel="Loading sales by payment method" />
        ) : mix.byMethod.length === 0 ? (
          <EmptyState
            className="py-3"
            icon={<CoinsIcon />}
            title="No sale yet"
            hint="Each payment method’s sales show here once a till closes with sales."
          />
        ) : (
          <BreakdownList
            label="Sales by payment method"
            rows={mix.byMethod.map((m) => ({
              key: m.method,
              name: tenderLabel(m.method),
              detail: countOf(m.count, 'sale'),
              value: money(m.amount),
              share:
                (mix.byMethod[0]?.amount ?? 0) > 0 ? m.amount / (mix.byMethod[0]?.amount ?? 1) : 0,
            }))}
          />
        )}
      </ErpSection>
    </>
  );
}
