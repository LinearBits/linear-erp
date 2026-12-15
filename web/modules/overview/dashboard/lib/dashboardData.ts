import {
  mapTenders,
  mapTopProducts,
  num,
  type TenderShare,
  type TopProduct,
} from '@erp/kit/salesAnalytics';
import { addDays, dayAxisLabel, isIsoDay, isoDayOf } from '@erp/kit/days';
import type { TrendPoint } from '@erp/kit/trendChart';

/**
 * The home dashboard's figures, shaped from three ERP functions
 * (`backend/erp/internal/modules/dashboard`):
 *  - `getDashboardData {period}`: company counts, the latest sales, the
 *    period's best sellers and takings per payment method;
 *  - `getDashboardSales {period}`: net revenue per company day, the period's
 *    total and the previous period's;
 *  - `getKPIMetrics {period}`: sales count and average sale.
 * The two sales functions refuse callers without `sale:view`; their figures
 * are then left out rather than drawn as zero.
 */

export const DASHBOARD_PERIODS = [
  { value: 'today', label: 'Today', days: 1, previous: 'yesterday' },
  { value: '7d', label: '7 days', days: 7, previous: 'the 7 days before' },
  { value: '30d', label: '30 days', days: 30, previous: 'the 30 days before' },
  { value: '90d', label: '90 days', days: 90, previous: 'the 90 days before' },
] as const;

export type DashboardPeriod = (typeof DASHBOARD_PERIODS)[number]['value'];

export const DEFAULT_DASHBOARD_PERIOD: DashboardPeriod = '30d';

export function isDashboardPeriod(value: unknown): value is DashboardPeriod {
  return DASHBOARD_PERIODS.some((p) => p.value === value);
}

export function dashboardPeriod(value: DashboardPeriod) {
  return DASHBOARD_PERIODS.find((p) => p.value === value) ?? DASHBOARD_PERIODS[2];
}

/** The next longer period the dashboard offers, or null after the longest. */
export function longerPeriod(value: DashboardPeriod): DashboardPeriod | null {
  const index = DASHBOARD_PERIODS.findIndex((p) => p.value === value);
  return DASHBOARD_PERIODS[index + 1]?.value ?? null;
}

type Row = Readonly<Record<string, unknown>>;

interface SalesWindow {
  readonly from: string;
  readonly to: string;
  readonly timezone: string;
}

export interface RawDashboardData {
  readonly window?: SalesWindow;
  readonly availability?: {
    readonly customers: boolean;
    readonly open_orders: boolean;
    readonly low_stock: boolean;
    readonly recent_sales: boolean;
    readonly sales_breakdown: boolean;
  };
  readonly metrics?: Row | null | undefined;
  readonly recent_sales?: readonly Row[] | null | undefined;
  readonly top_products?: readonly Row[] | null | undefined;
  readonly sales_by_tender?: readonly Row[] | null | undefined;
}

export interface RawDashboardSales {
  readonly window?: SalesWindow;
  readonly series_available?: boolean;
  readonly comparison_failed?: boolean;
  readonly comparison?: {
    readonly gross_sales: number;
    readonly prior_gross_sales: number;
    readonly transactions: number;
    readonly prior_transactions: number;
  };
  readonly daily_sales?: readonly Row[] | null | undefined;
  readonly total_sales?: unknown;
  readonly prior_total_sales?: unknown;
}

export interface RawKpiMetrics {
  readonly window?: SalesWindow;
  readonly revenue?: unknown;
  readonly orders_count?: unknown;
  readonly average_order?: unknown;
}

/** Each function's answer; `null` when it was refused or failed. */
export interface DashboardSources {
  readonly data: RawDashboardData | null;
  readonly sales: RawDashboardSales | null;
  readonly kpi: RawKpiMetrics | null;
}

export interface RecentSale {
  readonly id: string;
  readonly number: string;
  readonly customer: string;
  readonly total: number;
  readonly currency: string | undefined;
  readonly at: string | null;
  readonly status: string;
}

export interface DashboardView {
  /** The sales functions answered (the caller may view sales). */
  readonly salesVisible: boolean;
  /** `getDashboardData` answered. */
  readonly countsVisible: boolean;
  readonly trendVisible: boolean;
  readonly netRevenueAvailable: boolean;
  readonly salesStatsVisible: boolean;
  readonly customersVisible: boolean;
  readonly ordersVisible: boolean;
  readonly stockVisible: boolean;
  readonly recentSalesVisible: boolean;
  readonly salesBreakdownVisible: boolean;
  readonly window: SalesWindow;
  readonly exactWindow: boolean;
  readonly revenue: number;
  readonly priorRevenue: number;
  /** Percent change against the previous period; null when it had nothing to compare with. */
  readonly growth: number | null;
  readonly salesCount: number;
  readonly averageSale: number;
  readonly customers: number;
  readonly pendingOrders: number;
  readonly lowStock: number;
  readonly trend: readonly TrendPoint[];
  readonly topProducts: readonly TopProduct[];
  readonly tenders: readonly TenderShare[];
  readonly recentSales: readonly RecentSale[];
  /** The period had any sale, return or best seller. */
  readonly periodActive: boolean;
  /** The workspace has never recorded a sale (a new company). */
  readonly neverSold: boolean;
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

/**
 * One point per company day ending on `today`; days without sales are zero
 * (the server lists only days with activity). Rows outside the window are dropped.
 */
export function buildTrend(rows: readonly Row[], days: number, today: string): TrendPoint[] {
  const window = Math.max(1, Math.floor(days));
  const points = Array.from({ length: window }, (_, i) => {
    const date = addDays(today, i - window + 1);
    return { date, label: dayAxisLabel(date, window), value: 0, count: 0 };
  });
  const byDate = new Map(points.map((p) => [p.date, p]));
  for (const row of rows) {
    const point = byDate.get(isoDayOf(row['date']) ?? '');
    if (!point) continue;
    point.value += num(row['net']);
    point.count += num(row['transactions']);
  }
  return points;
}

/**
 * The trend's last day: the browser's day, or a later day the server already
 * booked sales on (a company east of the browser is a day ahead).
 */
export function trendAnchor(rows: readonly Row[], browserToday: string): string {
  let anchor = browserToday;
  for (const row of rows) {
    const day = isoDayOf(row['date']);
    if (day && day > anchor) anchor = day;
  }
  return anchor;
}

export function growthPercent(current: number, prior: number): number | null {
  if (!(prior > 0)) return null;
  return ((current - prior) / prior) * 100;
}

export function mapRecentSales(rows: readonly Row[] | null | undefined): RecentSale[] {
  return (rows ?? []).map((row) => {
    const id = text(row['id']);
    return {
      id,
      number: text(row['sale_number']) || text(row['invoice_number']) || id.slice(0, 8),
      customer: text(row['customer_name']) || 'Walk-in customer',
      total: num(row['total']),
      currency: text(row['currency']) || undefined,
      at: text(row['created_at']) || text(row['sale_date']) || null,
      status: text(row['status']),
    };
  });
}

export function shapeDashboard(
  sources: DashboardSources,
  period: DashboardPeriod,
  browserToday: string,
): DashboardView {
  const { data, sales, kpi } = sources;
  const daily = sales?.daily_sales ?? [];
  const days = dashboardPeriod(period).days;
  const serverWindow = [sales?.window, data?.window, kpi?.window].find(
    (window) => window && isIsoDay(window.from) && isIsoDay(window.to),
  );
  const anchor = serverWindow?.to ?? trendAnchor(daily, browserToday);
  const window = serverWindow ?? { from: addDays(anchor, 1 - days), to: anchor, timezone: '' };
  const trendVisible = sales !== null && sales.series_available !== false;
  const trend = trendVisible ? buildTrend(daily, days, anchor) : [];
  const dailyCount = trend.reduce((sum, point) => sum + point.count, 0);
  const dailyGross = daily.reduce((sum, row) => {
    const day = isoDayOf(row['date']);
    return day && day >= window.from && day <= window.to
      ? sum + num(row['sales'] ?? row['net'])
      : sum;
  }, 0);
  const revenue = sales ? num(sales.total_sales) : num(kpi?.revenue);
  const priorRevenue = num(sales?.prior_total_sales);
  const matchingKpi = !kpi?.window || kpi.window.to === anchor ? kpi : null;
  const summaryKpi = sales?.window && trendVisible ? null : matchingKpi;
  const salesCount = summaryKpi ? num(summaryKpi.orders_count) : dailyCount;
  const averageSale = summaryKpi
    ? num(summaryKpi.average_order)
    : salesCount > 0
      ? dailyGross / salesCount
      : 0;
  const topProducts = mapTopProducts(data?.top_products);
  const tenders = mapTenders(data?.sales_by_tender);
  const recentSales = mapRecentSales(data?.recent_sales);
  const metrics = data?.metrics ?? {};
  const periodActive =
    revenue !== 0 ||
    salesCount > 0 ||
    trend.some((p) => p.value !== 0 || p.count > 0) ||
    topProducts.length > 0;
  const salesVisible = sales !== null || kpi !== null;
  const availability = data?.availability;
  const recentSalesVisible = availability?.recent_sales ?? data !== null;
  return {
    salesVisible,
    countsVisible: data !== null,
    trendVisible,
    netRevenueAvailable: sales?.series_available !== false,
    salesStatsVisible: matchingKpi !== null || trendVisible,
    customersVisible: availability?.customers ?? data !== null,
    ordersVisible: availability?.open_orders ?? data !== null,
    stockVisible: availability?.low_stock ?? data !== null,
    recentSalesVisible,
    salesBreakdownVisible: availability?.sales_breakdown ?? (data !== null && salesVisible),
    window,
    exactWindow: Boolean(serverWindow),
    revenue,
    priorRevenue,
    growth: sales && !sales.comparison_failed ? growthPercent(revenue, priorRevenue) : null,
    salesCount,
    averageSale,
    customers: num(metrics['total_customers']),
    pendingOrders: num(metrics['pending_orders']),
    lowStock: num(metrics['low_stock_count']),
    trend,
    topProducts,
    tenders,
    recentSales,
    periodActive,
    neverSold:
      salesVisible &&
      recentSalesVisible &&
      !periodActive &&
      metrics['total_sales'] != null &&
      num(metrics['total_sales']) === 0 &&
      recentSales.length === 0,
  };
}

/* ── Period compare for the sales count and the average sale ───────────── */

/**
 * The longer period whose daily rows cover the dashboard period and the one
 * before it. "Today" has none: a whole yesterday against part of today
 * would mislead, and the server's own revenue compare already covers it.
 */
export const COVER_PERIOD: Readonly<Record<DashboardPeriod, string | null>> = {
  today: null,
  '7d': '30d',
  '30d': '90d',
  '90d': '1y',
};

interface WindowFigures {
  readonly count: number;
  /** Gross sales (before returns), for the average sale. */
  readonly sales: number;
}

export interface PeriodCompare {
  readonly current: WindowFigures;
  readonly prior: WindowFigures;
  /** Percent change of the number of sales; null without a prior period to compare. */
  readonly countChange: number | null;
  /** Percent change of the average sale. */
  readonly averageChange: number | null;
}

function compareFigures(current: WindowFigures, prior: WindowFigures): PeriodCompare {
  const average = (w: WindowFigures) => (w.count > 0 ? w.sales / w.count : 0);
  return {
    current,
    prior,
    countChange: growthPercent(current.count, prior.count),
    averageChange: growthPercent(average(current), average(prior)),
  };
}

export function serverComparison(
  sales: RawDashboardSales | null | undefined,
): PeriodCompare | null {
  const figures = sales?.comparison;
  return figures
    ? compareFigures(
        { count: figures.transactions, sales: figures.gross_sales },
        { count: figures.prior_transactions, sales: figures.prior_gross_sales },
      )
    : null;
}

/**
 * Sales count and average sale for the `days` company days ending on the
 * anchor day against the `days` before them, from a longer period's daily
 * rows (`getDashboardSales` for {@link COVER_PERIOD}). Both windows are whole
 * company days, so they compare like with like.
 */
export function comparePeriods(
  rows: readonly Row[],
  days: number,
  browserToday: string,
): PeriodCompare {
  const span = Math.max(1, Math.floor(days));
  const anchor = trendAnchor(rows, browserToday);
  const currentFrom = addDays(anchor, -(span - 1));
  const priorFrom = addDays(anchor, -(2 * span - 1));
  const current = { count: 0, sales: 0 };
  const prior = { count: 0, sales: 0 };
  for (const row of rows) {
    const day = isoDayOf(row['date']);
    if (!day || day > anchor || day < priorFrom) continue;
    const bucket = day >= currentFrom ? current : prior;
    bucket.count += num(row['transactions']);
    bucket.sales += num(row['sales']);
  }
  return compareFigures(current, prior);
}
