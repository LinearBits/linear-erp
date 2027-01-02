import { useMemo } from 'react';
import { Link } from 'react-router-dom';
import {
  LayoutGridIcon,
  PackageSearchIcon,
  ReceiptTextIcon,
  ShoppingCartIcon,
  StoreIcon,
  WalletIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { KpiRow } from '@erp/components/HubParts';
import { StatTile } from '@erp/components/charts/StatParts';
import { TrendChart } from '@erp/components/charts/TrendChart';
import { dayLongLabel } from '@erp/kit/days';
import { countOf, formatChange, formatCount, formatMoney } from '@erp/kit/format';
import { ErpStack } from '@erp/components/PageKit';
import { useErpPrefsSlice } from '@erp/hooks/useErpPrefs';
import { useErpCan } from '@erp/hooks/useErpSession';
import {
  dashboardPeriod,
  longerPeriod,
  type DashboardPeriod,
  type DashboardView,
  type PeriodCompare,
} from '../lib/dashboardData';
import type { WidgetSpan } from '../lib/dashboardLayout';
import { peakPoint, salesReportLink } from '../lib/dashboardWidgets';
import { useModuleOn } from '../hooks/useModuleOn';
import { SPAN_CLASS, WidgetFrame } from '@erp/components/customWidgets/WidgetFrame';
import { WIDGET_ICONS } from './widgetIcons';

/** What every sales widget reads: the shaped period and the viewer's display choices. */
export interface SalesContext {
  readonly view: DashboardView;
  readonly period: DashboardPeriod;
  readonly currency: string | undefined;
  readonly windowLabel: string;
  readonly reportLink: string | undefined;
  readonly posSalesLink: string | undefined;
  readonly charts: boolean;
  readonly comparisons: boolean;
  /** Switches the dashboard to another period (the empty states offer a longer one). */
  readonly setPeriod: (period: DashboardPeriod) => void;
}

/** The previous period's read behind the changes on the figures. */
export interface CompareRead {
  /** Kept while a retry runs, so the failure line (and its focused retry) stays put. */
  readonly lastError?: string | null | undefined;
  readonly reload: () => void;
}

export interface SalesWidgetProps {
  readonly ctx: SalesContext;
  readonly span: WidgetSpan;
  readonly offerLonger?: boolean;
}

const HEADLINE = 'text-xl leading-tight font-semibold tracking-tight tabular-nums wrap-anywhere';

/** "No sales in this period", offering the next longer period when there is one. */
function QuietPeriod({ ctx, offerLonger }: Pick<SalesWidgetProps, 'ctx' | 'offerLonger'>) {
  const next = offerLonger ? longerPeriod(ctx.period) : null;
  return (
    <div className={cn(chromeText.sm, 'flex flex-wrap items-center gap-x-2 gap-y-1 text-ink3')}>
      <span>
        No sales<span className="@max-[20rem]/widget:sr-only"> in this period</span>
      </span>
      {next && (
        <Btn size="sm" variant="ghost" onClick={() => ctx.setPeriod(next)}>
          Show {dashboardPeriod(next).label}
        </Btn>
      )}
    </div>
  );
}

/** Stands in for the sales widgets until the workspace books its first sale. */
export function NoSalesYet() {
  const on = useModuleOn();
  const can = useErpCan();
  const pos = on(['pos']) && on(['sales']) && can('sale:create');
  const sales = on(['sales']) && can('quotations:view');
  return (
    <div
      className={cn(
        'rounded-[var(--radius)] border border-border-default bg-surface-100',
        SPAN_CLASS.full,
      )}
    >
      <EmptyState
        className="py-4"
        icon={<ShoppingCartIcon />}
        title="No sales yet"
        hint="Your first sale will populate revenue, best sellers and payments."
        action={
          (pos || sales) && (
            <div className="flex flex-wrap justify-center gap-2">
              {pos && (
                <ButtonLink
                  to={erpModulePath('pos', 'sell')}
                  icon={<StoreIcon aria-hidden="true" className="size-3.5" />}
                >
                  Open the till
                </ButtonLink>
              )}
              {sales && (
                <ButtonLink
                  to={erpModulePath('sales')}
                  icon={<ReceiptTextIcon aria-hidden="true" className="size-3.5" />}
                >
                  Go to Sales
                </ButtonLink>
              )}
            </div>
          )
        }
      />
    </div>
  );
}

export function KpiWidget({
  ctx,
  compare,
  compareRead,
}: {
  readonly ctx: SalesContext;
  readonly compare: PeriodCompare | null;
  readonly compareRead: CompareRead;
}) {
  const { view, period, currency, windowLabel, reportLink, charts, comparisons } = ctx;
  const showKpis = useErpPrefsSlice((p) => p.showKpis);
  const on = useModuleOn();
  const can = useErpCan();
  const meta = dashboardPeriod(period);
  const money = (value: number) => formatMoney(value, currency);
  const sparks = charts && view.trendVisible && meta.days > 1;
  const changeNote = `vs ${meta.previous}`;
  return (
    <ErpStack tight className={cn('min-w-0', SPAN_CLASS.full)}>
      {(view.salesVisible || view.customersVisible || view.ordersVisible || view.stockVisible) && (
        <KpiRow label="Headline figures" className="erp-dashboard-figures">
          {view.salesVisible && (
            <StatTile
              label={view.netRevenueAvailable ? 'Net revenue' : 'Sales revenue'}
              icon={WalletIcon}
              hue="emerald"
              value={money(view.revenue)}
              change={comparisons ? view.growth : undefined}
              changeNote={changeNote}
              hint={view.netRevenueAvailable ? 'After returns' : windowLabel}
              spark={sparks ? view.trend.map((p) => p.value) : undefined}
              to={reportLink}
            />
          )}
          {view.salesStatsVisible && (
            <>
              <StatTile
                label="Sales"
                icon={ShoppingCartIcon}
                hue="sky"
                value={formatCount(view.salesCount)}
                hint={windowLabel}
                change={comparisons ? compare?.countChange : undefined}
                changeNote={changeNote}
                spark={sparks ? view.trend.map((p) => p.count) : undefined}
                to={reportLink ?? ctx.posSalesLink}
              />
              <StatTile
                label="Average sale"
                icon={ReceiptTextIcon}
                hue="violet"
                value={money(view.averageSale)}
                hint="Per sale, before returns"
                change={comparisons ? compare?.averageChange : undefined}
                changeNote={changeNote}
              />
            </>
          )}
          {view.customersVisible && (
            <StatTile
              label="Customers"
              icon={StoreIcon}
              hue="rose"
              value={formatCount(view.customers)}
              hint="On file"
              to={
                on(['customers']) && can('customers:view')
                  ? erpModulePath('customers', 'directory')
                  : undefined
              }
            />
          )}
          {view.ordersVisible && (
            <StatTile
              label="Open orders"
              icon={LayoutGridIcon}
              hue="orange"
              value={formatCount(view.pendingOrders)}
              hint="Awaiting fulfillment"
              to={
                on(['sales']) && can('sales_orders:view')
                  ? erpModulePath('sales', 'orders')
                  : undefined
              }
            />
          )}
          {view.stockVisible && (
            <StatTile
              label="Low stock"
              icon={PackageSearchIcon}
              hue={view.lowStock > 0 ? 'amber' : 'teal'}
              value={formatCount(view.lowStock)}
              hint={view.lowStock > 0 ? 'At or below reorder level' : 'Nothing to reorder'}
              tone={view.lowStock > 0 ? 'warn' : 'neutral'}
              to={
                on(['inventory']) && can('stocklevel:view')
                  ? erpModulePath('inventory', 'low-stock')
                  : undefined
              }
            />
          )}
        </KpiRow>
      )}
      {comparisons && view.salesVisible && showKpis && compareRead.lastError && (
        <LoadFailed
          quiet
          what={`the figures for ${meta.previous}`}
          error={compareRead.lastError}
          onRetry={compareRead.reload}
        />
      )}
      {!view.salesVisible && (
        <div className="flex items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2">
          <WalletIcon aria-hidden="true" className="size-4 shrink-0 text-ink3" />
          <p className={cn(chromeText.sm, 'text-ink2')}>
            Sales figures are unavailable for this workspace.
          </p>
        </div>
      )}
    </ErpStack>
  );
}

export function RevenueWidget({ ctx, span, offerLonger = true }: SalesWidgetProps) {
  const { view, period, currency, windowLabel, reportLink, charts, comparisons } = ctx;
  const meta = dashboardPeriod(period);
  const money = (value: number) => formatMoney(value, currency);
  const peak = peakPoint(view.trend);
  return (
    <WidgetFrame
      icon={WIDGET_ICONS.revenue}
      hue="emerald"
      title={view.netRevenueAvailable ? 'Net revenue' : 'Sales revenue'}
      span={span}
      meta={windowLabel}
      more={reportLink ? { label: 'Sales report', to: reportLink } : undefined}
    >
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 pb-1">
        <span className={cn(HEADLINE, 'text-[var(--eh-ink)]')}>{money(view.revenue)}</span>
        {comparisons && view.growth !== null && (
          <Chip tone={view.growth >= 0 ? 'good' : 'bad'}>
            {`${formatChange(view.growth)} vs ${meta.previous}`}
          </Chip>
        )}
        {peak && meta.days > 1 && (
          <span className={cn(chromeText.xs, 'text-ink3')}>
            Best day {dayLongLabel(peak.date)} · {money(peak.value)}
          </span>
        )}
      </div>
      {charts && !view.trendVisible ? (
        <p className={cn(chromeText.sm, 'text-ink3')}>Daily revenue is unavailable.</p>
      ) : meta.days === 1 && view.salesStatsVisible ? (
        <p className={cn(chromeText.sm, 'text-ink3')}>
          {countOf(view.salesCount, 'sale')} so far today.
          {charts && ' Select 7 days or more for a trend.'}
        </p>
      ) : view.trendVisible && !view.periodActive ? (
        <QuietPeriod ctx={ctx} offerLonger={offerLonger} />
      ) : (
        charts &&
        view.trendVisible && (
          <TrendChart
            points={view.trend}
            title={`Net revenue per day, ${windowLabel}`}
            description={`Daily net revenue (sales less returns) over ${meta.days} days, totalling ${money(view.revenue)}.`}
            valueLabel="Net revenue"
            formatValue={money}
            formatAxis={(value) => formatMoney(value, currency, true)}
          />
        )
      )}
      {view.trendVisible && view.periodActive && meta.days > 1 && (
        <details className={cn(chromeText.sm, 'mt-1 border-t border-border-muted pt-1 text-ink2')}>
          <summary className="cursor-pointer font-medium hover:text-ink">Daily details</summary>
          <div className="mt-1 max-h-64 overflow-auto">
            <table aria-label="Daily sales details" className="w-full tabular-nums">
              <thead>
                <tr>
                  <th scope="col" className="text-start">
                    Day
                  </th>
                  <th scope="col" className="text-end">
                    Sales
                  </th>
                  <th scope="col" className="text-end">
                    Net revenue
                  </th>
                </tr>
              </thead>
              <tbody>
                {[...view.trend].reverse().map((day) => (
                  <tr key={day.date} className="border-t border-edge">
                    <th scope="row" className="py-1 text-start font-normal">
                      {reportLink ? (
                        <Link
                          className="text-accent-text hover:underline"
                          to={salesReportLink(period, day.date, day.date, true)}
                        >
                          {dayLongLabel(day.date)}
                        </Link>
                      ) : (
                        dayLongLabel(day.date)
                      )}
                    </th>
                    <td className="text-end">{formatCount(day.count)}</td>
                    <td className="text-end">{money(day.value)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      )}
    </WidgetFrame>
  );
}

export function SalesCountWidget({ ctx, span, offerLonger = true }: SalesWidgetProps) {
  const { view, period, windowLabel, charts } = ctx;
  const meta = dashboardPeriod(period);
  const points = useMemo(() => view.trend.map((p) => ({ ...p, value: p.count })), [view.trend]);
  const busiest = peakPoint(points);
  return (
    <WidgetFrame
      icon={WIDGET_ICONS['sales-count']}
      title="Sales per day"
      hue="orange"
      span={span}
      meta={windowLabel}
      more={ctx.reportLink ? { label: 'Sales report', to: ctx.reportLink } : undefined}
    >
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 pb-1">
        <span className={cn(HEADLINE, 'text-[var(--eh-ink)]')}>{formatCount(view.salesCount)}</span>
        {busiest && meta.days > 1 && (
          <span className={cn(chromeText.xs, 'text-ink3')}>
            Busiest {dayLongLabel(busiest.date)} · {formatCount(busiest.value)}
          </span>
        )}
      </div>
      {meta.days === 1 ? (
        charts && (
          <p className={cn(chromeText.sm, 'text-ink3')}>Select 7 days or more for a trend.</p>
        )
      ) : !view.periodActive ? (
        <QuietPeriod ctx={ctx} offerLonger={offerLonger} />
      ) : (
        charts && (
          <TrendChart
            points={points}
            title={`Sales per day, ${windowLabel}`}
            description={`The number of sales each day over ${meta.days} days, ${formatCount(view.salesCount)} in all.`}
            valueLabel="Sales"
            formatValue={formatCount}
            formatAxis={formatCount}
          />
        )
      )}
    </WidgetFrame>
  );
}
