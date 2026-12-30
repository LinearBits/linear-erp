import { useMemo } from 'react';
import { BoxesIcon, HandCoinsIcon, ShoppingCartIcon, UsersIcon } from 'lucide-react';
import { erpModulePath } from '@erp/erpPaths';
import { dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { countOf, formatCount, formatMoney, formatPercent } from '@erp/kit/format';
import { shapeReceivables, type RawFinanceMetrics } from '@erp/kit/insightsMetrics';
import { callErpFunction } from '@erp-platform/api/client';
import { StatTile } from '@erp/components/charts/StatParts';
import { type ErpResource } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { loadFinanceMetrics, loadInventoryStats, loadPayrollYear } from '../lib/data';
import {
  pivotPath,
  salesReportPath,
  shapeInventoryStats,
  shapePayrollYear,
  type HubRange,
  type RawInventoryStats,
  type RawPayrollYear,
} from '../lib/reportsHub';
import { presetWindow, shapeSalesReport, type RawSalesAnalytics } from '../lib/salesReport';
import { Area, Figures, ShareMeter, Tiles } from '../components/OverviewArea';

const INVOICES_BY_DUE = `${erpModulePath('sales', 'invoices')}?sort=due_at`;
const LOW_STOCK = erpModulePath('inventory', 'low-stock');

/**
 * Each area's headline read, held by the page so its Refresh button spins
 * while any of them reads; an area the role cannot see (`shown` false) reads nothing.
 */
export function useHubReads(
  range: HubRange,
  shown: {
    readonly sales: boolean;
    readonly finance: boolean;
    readonly inventory: boolean;
    readonly people: boolean;
  },
) {
  const today = localIsoDay();
  const { from, to } = presetWindow(range, today);
  const year = Number(today.slice(0, 4));
  const sales = useReviewResource(
    shown.sales ? `reports:hub:sales:${from}:${to}` : null,
    (signal) =>
      callErpFunction<RawSalesAnalytics>(
        'getSalesAnalytics',
        { date_from: from, date_to: to, product_limit: 5 },
        signal,
      ),
  );
  const finance = useReviewResource(
    shown.finance ? 'reports:hub:finance' : null,
    loadFinanceMetrics,
  );
  const inventory = useReviewResource(
    shown.inventory ? 'reports:hub:inventory' : null,
    loadInventoryStats,
  );
  const payroll = useReviewResource(shown.people ? `reports:hub:payroll:${year}` : null, (signal) =>
    loadPayrollYear(year, signal),
  );
  return { sales, finance, inventory, payroll, salesWindow: { from, to }, year };
}

type HubReads = ReturnType<typeof useHubReads>;

export function SalesArea({
  range,
  reads,
}: {
  readonly range: HubRange;
  readonly reads: Pick<HubReads, 'sales' | 'salesWindow'>;
}) {
  const currency = useErpCurrency();
  const resource = reads.sales;
  const { from, to } = reads.salesWindow;
  const view = useMemo(
    () => (resource.data ? shapeSalesReport(resource.data, { from, to }) : null),
    [resource.data, from, to],
  );
  const money = (value: number) => formatMoney(value, currency);
  return (
    <Area
      category="Sales"
      icon={ShoppingCartIcon}
      title="Sales"
      meta={view ? `${dayRangeLabel(view.from, view.to)} · net of returns` : undefined}
      more={{ label: 'Sales report', to: salesReportPath(range) }}
      resetKeys={[range]}
      pivots={[
        { label: 'By cashier', to: pivotPath('sales', 'cashier_name', 'sum:total') },
        {
          label: 'By payment method × month',
          to: pivotPath('sales', 'payment_method', 'sum:total', 'sale_date:month'),
        },
        {
          label: 'Invoices by status',
          to: pivotPath('invoices', 'status', 'sum:total', 'invoice_type'),
        },
      ]}
    >
      <Figures view={view} resource={resource}>
        {(v) => {
          const top = v.products[0];
          return (
            <Tiles>
              <StatTile
                label="Net revenue"
                value={money(v.net)}
                hint={countOf(v.transactions, 'sale')}
                spark={v.days > 1 ? v.trend.map((p) => p.value) : undefined}
                to={salesReportPath(range)}
              />
              <StatTile label="Average sale" value={money(v.averageSale)} hint="Per transaction" />
              <StatTile
                label="Returns"
                value={money(v.returns)}
                hint={
                  v.sales > 0 ? `${formatPercent((v.returns / v.sales) * 100, 0)} of sales` : 'None'
                }
                tone={v.returns > 0 ? 'warn' : 'neutral'}
              />
              <StatTile
                label="Best seller"
                value={top ? top.name : '—'}
                hint={top ? money(top.revenue) : 'No sales in this window'}
              />
            </Tiles>
          );
        }}
      </Figures>
    </Area>
  );
}

export function FinanceArea({ resource }: { readonly resource: ErpResource<RawFinanceMetrics> }) {
  const currency = useErpCurrency();
  const invoicesOn = useErpCan()('invoices:view');
  const view = useMemo(
    () => (resource.data ? shapeReceivables(resource.data) : null),
    [resource.data],
  );
  const money = (value: number) => formatMoney(value, view?.currency ?? currency);
  return (
    <Area
      category="Finance"
      icon={HandCoinsIcon}
      title="Money owed"
      meta="Open sales invoices, as of today"
      more={invoicesOn ? { label: 'Invoices', to: INVOICES_BY_DUE } : undefined}
      pivots={[
        {
          label: 'Payments by method',
          to: pivotPath('payments', 'payment_method', 'sum:amount', 'direction'),
        },
        {
          label: 'Balance by customer',
          to: pivotPath('invoices', 'customer_name', 'sum:balance_due', 'invoice_type'),
        },
        { label: 'Expenses by category', to: pivotPath('expenses', 'category', 'sum:amount') },
      ]}
    >
      <Figures view={view} resource={resource}>
        {(v) => (
          <>
            <Tiles>
              <StatTile label="Invoiced" value={money(v.invoiced)} hint="All time" />
              <StatTile
                label="Unpaid"
                value={money(v.unpaid)}
                hint={countOf(v.unpaidCount, 'invoice')}
                tone={v.unpaid > 0 ? 'warn' : 'neutral'}
              />
              <StatTile
                label="Overdue"
                value={money(v.overdue)}
                hint={`${formatCount(v.overdueCount)} past due`}
                tone={v.overdue > 0 ? 'bad' : 'good'}
                to={invoicesOn ? INVOICES_BY_DUE : undefined}
              />
              <StatTile label="Received" value={money(v.received)} hint="Payments in" tone="good" />
            </Tiles>
            <ShareMeter
              caption="Collected of what was billed"
              percent={v.collectionRate}
              good={80}
              fair={50}
              labelSuffix="collected"
            />
          </>
        )}
      </Figures>
    </Area>
  );
}

export function InventoryArea({ resource }: { readonly resource: ErpResource<RawInventoryStats> }) {
  const currency = useErpCurrency();
  const view = useMemo(
    () => (resource.data ? shapeInventoryStats(resource.data) : null),
    [resource.data],
  );
  return (
    <Area
      category="Operations"
      icon={BoxesIcon}
      title="Stock"
      meta={
        view?.incomplete
          ? 'Some counts could not be read; refresh to try again'
          : 'Across every warehouse'
      }
      more={{ label: 'Low stock', to: LOW_STOCK }}
      pivots={[
        {
          label: 'Movements by type',
          to: pivotPath('stock-movements', 'movement_type', 'sum:quantity'),
        },
        { label: 'Products by type', to: pivotPath('products', 'product_type') },
      ]}
    >
      <Figures view={view} resource={resource}>
        {(v) => (
          <>
            <Tiles>
              <StatTile
                label="Products"
                value={v.incomplete ? '—' : formatCount(v.products)}
                hint="Tracked in stock"
              />
              <StatTile
                label="Stock value"
                value={v.value === null ? '—' : formatMoney(v.value, v.currency ?? currency)}
                hint={v.value === null ? 'Could not be valued' : 'At cost'}
              />
              <StatTile
                label="Low stock"
                value={v.incomplete ? '—' : formatCount(v.low)}
                hint="Products at or below reorder level"
                tone={v.low > 0 ? 'warn' : 'good'}
                to={LOW_STOCK}
              />
              <StatTile
                label="Out of stock"
                value={v.incomplete ? '—' : formatCount(v.out)}
                hint="Nothing on hand"
                tone={v.out > 0 ? 'bad' : 'good'}
              />
            </Tiles>
            {!v.incomplete && v.products > 0 && (
              <ShareMeter
                caption={
                  v.low > 0 && v.out > 0
                    ? 'At most this share is above reorder level'
                    : 'Products above their reorder level'
                }
                percent={v.healthyShare * 100}
                good={90}
                fair={70}
                labelSuffix="of products above their reorder level"
              />
            )}
          </>
        )}
      </Figures>
    </Area>
  );
}

export function PeopleArea({
  resource,
  year,
}: {
  readonly resource: ErpResource<RawPayrollYear>;
  readonly year: number;
}) {
  const currency = useErpCurrency();
  const view = useMemo(
    () => (resource.data ? shapePayrollYear(resource.data, year) : null),
    [resource.data, year],
  );
  const money = (value: number) => formatMoney(value, currency);
  return (
    <Area
      category="People"
      icon={UsersIcon}
      title="Payroll"
      meta={`${year} to date · issued payslips`}
      more={{ label: 'Payroll runs', to: erpModulePath('payroll', 'runs') }}
      pivots={[
        {
          label: 'Net pay by month',
          to: pivotPath('payroll-runs', 'period_start:month', 'sum:total_net'),
        },
        { label: 'Leave by status', to: pivotPath('leave', 'status', 'sum:days') },
        { label: 'Headcount by type', to: pivotPath('employees', 'employment_type') },
      ]}
    >
      <Figures view={view} resource={resource}>
        {(v) => (
          <Tiles>
            <StatTile label="Gross pay" value={money(v.gross)} hint={`${v.year} so far`} />
            <StatTile label="Net pay" value={money(v.net)} hint="Paid to employees" tone="good" />
            <StatTile label="Income tax" value={money(v.tax)} hint="Withheld" />
            <StatTile
              label="Employees paid"
              value={formatCount(v.employees)}
              hint={v.employees > 0 ? `${money(v.costPerEmployee)} cost each` : 'No payslips yet'}
            />
          </Tiles>
        )}
      </Figures>
    </Area>
  );
}
