import { useMemo, useState } from 'react';
import { BarChart3Icon, PackageSearchIcon } from 'lucide-react';
import { EmptyState } from '@linearbits/sdk/ui';
import { DataTable, type DataTableColumn, type SortValue } from '@erp/components/DataTable';
import { KpiRow } from '@erp/components/HubParts';
import { ErpColumns, ErpSection } from '@erp/components/PageKit';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { TrendChart } from '@erp/components/charts/TrendChart';
import { shareOfMax, type TopProduct } from '@erp/kit/salesAnalytics';
import { dayRangeLabel } from '@erp/kit/days';
import { countOf, formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import type { CashierRow, ReportGranularity, SalesReportView } from '../lib/salesReport';
import { EmptyPanel } from './ReportParts';

export const SALES_REPORT_PRODUCT_LIMIT = 20;

const figure = (value: string) => <span className="erp-num">{value}</span>;

function formatDeltaHint(pct: number | null | undefined, fallback: string): string {
  if (pct === null || pct === undefined || !Number.isFinite(pct)) return fallback;
  const sign = pct > 0 ? '+' : '';
  return `${sign}${pct.toFixed(1)}% vs prior period`;
}

function trendHeading(granularity: ReportGranularity): string {
  if (granularity === 'hourly') return 'Net revenue by hour';
  if (granularity === 'weekly') return 'Net revenue per week';
  return 'Net revenue per day';
}

const PRODUCT_SORT = {
  name: (p: TopProduct) => p.name,
  quantity: (p: TopProduct) => p.quantity,
  revenue: (p: TopProduct) => p.revenue,
};

const CASHIER_SORT = {
  name: (c: CashierRow) => c.name,
  transactions: (c: CashierRow) => c.transactions,
  sales: (c: CashierRow) => c.sales,
  returns: (c: CashierRow) => c.returns,
  net: (c: CashierRow) => c.net,
};

export function SalesReportBody({
  view,
  currency,
}: {
  readonly view: SalesReportView;
  readonly currency: string | undefined;
}) {
  const [productSort, setProductSort] = useState<SortValue>('-revenue');
  const [cashierSort, setCashierSort] = useState<SortValue>('-net');
  const products = useMemo(
    () => sortRowsBy(view.products, productSort, PRODUCT_SORT),
    [view.products, productSort],
  );
  const cashiers = useMemo(
    () => sortRowsBy(view.cashiers, cashierSort, CASHIER_SORT),
    [view.cashiers, cashierSort],
  );
  const cashierTotals = useMemo(() => {
    const sum = { transactions: 0, sales: 0, returns: 0, net: 0 };
    for (const c of view.cashiers) {
      sum.transactions += c.transactions;
      sum.sales += c.sales;
      sum.returns += c.returns;
      sum.net += c.net;
    }
    return sum;
  }, [view.cashiers]);
  const money = (value: number) => formatMoney(value, currency);
  const windowLabel = dayRangeLabel(view.from, view.to);

  const productColumns: DataTableColumn<TopProduct>[] = [
    {
      key: 'name',
      header: 'Product',
      sortable: true,
      render: (p) => <span className="text-ink">{p.name}</span>,
    },
    { key: 'sku', header: 'SKU', render: (p) => p.sku || '—' },
    {
      key: 'quantity',
      header: 'Sold',
      align: 'right',
      sortable: true,
      render: (p) => figure(formatQuantity(p.quantity)),
    },
    {
      key: 'revenue',
      header: 'Net revenue',
      align: 'right',
      sortable: true,
      render: (p) => figure(money(p.revenue)),
    },
  ];
  const cashierColumns: DataTableColumn<CashierRow>[] = [
    {
      key: 'name',
      header: 'Cashier',
      sortable: true,
      render: (c) => <span className="text-ink">{c.name}</span>,
    },
    {
      key: 'transactions',
      header: 'Sales',
      align: 'right',
      sortable: true,
      render: (c) => figure(formatCount(c.transactions)),
    },
    {
      key: 'sales',
      header: 'Rang up',
      align: 'right',
      sortable: true,
      render: (c) => figure(money(c.sales)),
    },
    {
      key: 'returns',
      header: 'Returns',
      align: 'right',
      sortable: true,
      render: (c) => figure(money(c.returns)),
    },
    {
      key: 'net',
      header: 'Net',
      align: 'right',
      sortable: true,
      render: (c) => figure(money(c.net)),
    },
  ];
  const categoryValues = view.categories.map((c) => c.revenue);
  const tenderValues = view.tenders.map((t) => t.net);
  const locationValues = view.locations.map((l) => l.net);
  const registerValues = view.registers.map((r) => r.net);
  const reset = [view.from, view.to, view.granularity];
  const heading = trendHeading(view.granularity);

  return (
    <>
      <KpiRow label="Sales totals">
        <StatTile
          label="Net revenue"
          value={money(view.net)}
          hint={formatDeltaHint(view.previous?.netDeltaPct, 'Sales less returns')}
        />
        <StatTile
          label="Sales"
          value={money(view.sales)}
          hint={formatDeltaHint(view.previous?.salesDeltaPct, 'Before returns')}
        />
        <StatTile
          label="Returns"
          value={money(view.returns)}
          hint="On the day they were made"
          tone={view.returns > 0 ? 'warn' : 'neutral'}
        />
        <StatTile
          label="Transactions"
          value={formatCount(view.transactions)}
          hint={formatDeltaHint(view.previous?.transactionsDeltaPct, windowLabel)}
        />
        <StatTile label="Average sale" value={money(view.averageSale)} hint="Per transaction" />
      </KpiRow>

      {!view.active ? (
        <EmptyPanel
          icon={<BarChart3Icon />}
          title={`No sales between ${windowLabel}`}
          hint="Pick another range. Sales and returns booked at the till or in Sales are counted here."
        />
      ) : (
        <>
          {view.trend.length > 1 && (
            <ErpSection title={heading} description={windowLabel} landmark padded resetKeys={reset}>
              <TrendChart
                points={view.trend}
                title={`${heading}, ${windowLabel}`}
                description={`${heading} over ${view.trend.length} ${view.granularity === 'hourly' ? 'hours' : view.granularity === 'weekly' ? 'weeks' : 'days'}, totalling ${money(view.net)}.`}
                valueLabel="Net revenue"
                formatValue={money}
                formatAxis={(value) => formatMoney(value, currency, true)}
                periodLabel={
                  view.granularity === 'hourly'
                    ? 'hour'
                    : view.granularity === 'weekly'
                      ? 'week'
                      : 'day'
                }
              />
            </ErpSection>
          )}

          {(view.locations.length > 0 || view.registers.length > 0) && (
            <ErpColumns cols={2}>
              <ErpSection
                title="By location"
                count={view.locations.length}
                padded
                resetKeys={reset}
              >
                {view.locations.length > 0 ? (
                  <BreakdownList
                    label="Net revenue by location"
                    rows={view.locations.map((loc, i) => ({
                      key: loc.id || `${loc.name}-${i}`,
                      name: loc.name,
                      detail: countOf(loc.transactions, 'sale'),
                      value: money(loc.net),
                      share: shareOfMax(loc.net, locationValues),
                    }))}
                  />
                ) : (
                  <EmptyState title="No location breakdown" />
                )}
              </ErpSection>
              <ErpSection
                title="By register"
                count={view.registers.length}
                padded
                resetKeys={reset}
              >
                {view.registers.length > 0 ? (
                  <BreakdownList
                    label="Net revenue by register"
                    rows={view.registers.map((reg, i) => ({
                      key: reg.id || `${reg.name}-${i}`,
                      name: reg.name,
                      detail: reg.warehouseName
                        ? `${reg.warehouseName} · ${countOf(reg.transactions, 'sale')}`
                        : countOf(reg.transactions, 'sale'),
                      value: money(reg.net),
                      share: shareOfMax(reg.net, registerValues),
                    }))}
                  />
                ) : (
                  <EmptyState title="No register breakdown" />
                )}
              </ErpSection>
            </ErpColumns>
          )}

          <ErpColumns cols={2}>
            <ErpSection title="By category" count={view.categories.length} padded resetKeys={reset}>
              {view.categories.length > 0 ? (
                <BreakdownList
                  label="Net revenue by category"
                  rows={view.categories.map((c, i) => ({
                    key: c.id || `${c.name}-${i}`,
                    name: c.name,
                    detail: `${formatQuantity(c.quantity)} sold`,
                    value: money(c.revenue),
                    share: shareOfMax(c.revenue, categoryValues),
                  }))}
                />
              ) : (
                <EmptyState
                  title="No categories"
                  hint="Products without a category are left out."
                />
              )}
            </ErpSection>
            <ErpSection
              title="By payment method"
              description="Net of refunds"
              count={view.tenders.length}
              padded
              resetKeys={reset}
            >
              {view.tenders.length > 0 ? (
                <BreakdownList
                  label="Net takings by payment method"
                  tone="good"
                  rows={view.tenders.map((t) => ({
                    key: t.method,
                    name: t.label,
                    value: money(t.net),
                    share: shareOfMax(t.net, tenderValues),
                  }))}
                />
              ) : (
                <EmptyState title="No payments taken" />
              )}
            </ErpSection>
          </ErpColumns>

          <ErpSection
            title="Best sellers"
            description={`Top ${SALES_REPORT_PRODUCT_LIMIT} products by net revenue`}
            count={view.products.length}
            landmark
            resetKeys={reset}
          >
            <DataTable
              label={`Top ${SALES_REPORT_PRODUCT_LIMIT} products by net revenue`}
              columns={productColumns}
              rows={products}
              rowKey={(p, i) => p.id || `${p.name}-${i}`}
              sort={productSort}
              onSort={setProductSort}
              empty={{ icon: <PackageSearchIcon />, title: 'No products sold' }}
            />
          </ErpSection>

          <ErpSection
            title="By cashier"
            description="What each cashier rang up and took back"
            count={view.cashiers.length}
            landmark
            resetKeys={reset}
          >
            <DataTable
              label="Sales and returns by cashier"
              columns={cashierColumns}
              rows={cashiers}
              rowKey={(c, i) => c.id || `${c.name}-${i}`}
              sort={cashierSort}
              onSort={setCashierSort}
              empty={{ title: 'No cashier activity' }}
              footer={
                cashiers.length > 1 ? (
                  <tr>
                    <th scope="row" className="text-start font-medium">
                      Total
                    </th>
                    <td className="erp-num">{formatCount(cashierTotals.transactions)}</td>
                    <td className="erp-num">{money(cashierTotals.sales)}</td>
                    <td className="erp-num">{money(cashierTotals.returns)}</td>
                    <td className="erp-num">{money(cashierTotals.net)}</td>
                  </tr>
                ) : undefined
              }
            />
          </ErpSection>
        </>
      )}
    </>
  );
}
