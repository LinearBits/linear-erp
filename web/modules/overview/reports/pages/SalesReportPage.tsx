import { useMemo, useState, type ReactNode } from 'react';
import { BarChart3, PackageSearch } from 'lucide-react';
import { chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';
import { DataTable, type DataTableColumn, type SortValue } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpColumns, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { BreakdownList, StatTile } from '@erp/components/charts/StatParts';
import { TrendChart } from '@erp/components/charts/TrendChart';
import { shareOfMax, type TopProduct } from '@erp/kit/salesAnalytics';
import { dayRangeLabel } from '@erp/kit/days';
import { formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { sortRowsBy } from '@erp/kit/sort';
import {
  shapeSalesReport,
  type CashierRow,
  type RawSalesAnalytics,
  type SalesReportView,
} from '../lib/salesReport';
import { EmptyPanel, ReportLoading } from '../ui/ReportParts';
import { ReportRangeBar } from '../ui/ReportRangeBar';
import { useReportRange } from '../useReportParams';

const PRODUCT_LIMIT = 20;

const figure = (value: string) => <span className="erp-num">{value}</span>;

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

function ReportBody({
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
  const reset = [view.from, view.to];

  return (
    <>
      <KpiRow label="Sales totals">
        <StatTile label="Net revenue" value={money(view.net)} hint="Sales less returns" />
        <StatTile label="Sales" value={money(view.sales)} hint="Before returns" />
        <StatTile
          label="Returns"
          value={money(view.returns)}
          hint="On the day they were made"
          tone={view.returns > 0 ? 'warn' : 'neutral'}
        />
        <StatTile label="Transactions" value={formatCount(view.transactions)} hint={windowLabel} />
        <StatTile label="Average sale" value={money(view.averageSale)} hint="Per transaction" />
      </KpiRow>

      {!view.active ? (
        <EmptyPanel
          icon={<BarChart3 />}
          title={`No sales between ${windowLabel}`}
          hint="Pick another range. Sales and returns booked at the till or in Sales are counted here."
        />
      ) : (
        <>
          {view.days > 1 && (
            <ErpSection
              title="Net revenue per day"
              description={windowLabel}
              landmark
              padded
              resetKeys={reset}
            >
              <TrendChart
                points={view.trend}
                title={`Net revenue per day, ${windowLabel}`}
                description={`Daily net revenue over ${view.days} days, totalling ${money(view.net)}.`}
                valueLabel="Net revenue"
                formatValue={money}
                formatAxis={(value) => formatMoney(value, currency, true)}
              />
            </ErpSection>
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
            description={`Top ${PRODUCT_LIMIT} products by net revenue`}
            count={view.products.length}
            landmark
            resetKeys={reset}
          >
            <DataTable
              label={`Top ${PRODUCT_LIMIT} products by net revenue`}
              columns={productColumns}
              rows={products}
              rowKey={(p, i) => p.id || `${p.name}-${i}`}
              sort={productSort}
              onSort={setProductSort}
              empty={{ icon: <PackageSearch />, title: 'No products sold' }}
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

/** `/erp/reports/sales`: sales, returns and takings over company days, broken down. */
export default function SalesReportPage() {
  const rangeState = useReportRange();
  const { reportWindow } = rangeState;
  const currency = useErpCurrency();
  const resource = useErpResource(
    reportWindow ? `reports:sales:${reportWindow.from}:${reportWindow.to}` : null,
    (signal) =>
      callErpFunction<RawSalesAnalytics>(
        'getSalesAnalytics',
        { date_from: reportWindow?.from, date_to: reportWindow?.to, product_limit: PRODUCT_LIMIT },
        signal,
      ),
  );
  const view = useMemo(
    () => (resource.data && reportWindow ? shapeSalesReport(resource.data, reportWindow) : null),
    [resource.data, reportWindow],
  );

  let body: ReactNode;
  if (!reportWindow) {
    body = (
      <EmptyPanel
        icon={<BarChart3 />}
        title="Pick a range to run the report"
        hint="Choose a preset above, or enter both days of a custom range and run it."
      />
    );
  } else if (view) {
    body = <ReportBody view={view} currency={currency} />;
  } else if (resource.error) {
    body = (
      <LoadFailed
        title="The report could not run"
        error={resource.error}
        onRetry={resource.reload}
      />
    );
  } else {
    body = <ReportLoading label="Loading the report" tiles={5} />;
  }

  return (
    <ErpPage
      icon={BarChart3}
      eyebrow="Reports"
      title="Sales report"
      description="Sales, returns and takings over whole company days, by day, category, payment method, product and cashier."
      actions={
        <RefreshButton
          loading={resource.loading}
          onClick={resource.reload}
          disabled={!reportWindow}
          updatedAt={resource.updatedAt}
        />
      }
    >
      <ErpStack>
        <ReportRangeBar
          state={rangeState}
          end={
            view && (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                {dayRangeLabel(view.from, view.to)}
                {view.timezone && ` · company days in ${view.timezone}`}
              </p>
            )
          }
        />
        {body}
      </ErpStack>
    </ErpPage>
  );
}
