import {
  mapTenders,
  mapTopProducts,
  num,
  type TenderShare,
  type TopProduct,
} from '@erp/kit/salesAnalytics';
import { addDays, dayAxisLabel, daysBetween, isIsoDay, isoDayOf } from '@erp/kit/days';
import type { TrendPoint } from '@erp/kit/trendChart';

/**
 * The sales report (linear-erp `/reports/dashboard`): `getSalesAnalytics
 * {date_from, date_to, product_limit}` over whole company calendar days.
 * The server caps a window at 366 days.
 */

const MAX_REPORT_DAYS = 366;

export const REPORT_RANGES = [
  { value: 'today', label: 'Today' },
  { value: '7d', label: 'Last 7 days' },
  { value: '30d', label: 'Last 30 days' },
  { value: 'this_month', label: 'This month' },
  { value: 'last_month', label: 'Last month' },
  { value: 'this_year', label: 'This year' },
  { value: 'custom', label: 'Custom' },
] as const;

export type ReportRange = (typeof REPORT_RANGES)[number]['value'];

export const DEFAULT_REPORT_RANGE: ReportRange = '30d';

export function isReportRange(value: unknown): value is ReportRange {
  return REPORT_RANGES.some((r) => r.value === value);
}

export interface ReportWindow {
  readonly from: string;
  readonly to: string;
}

/** The days a preset covers, counted from `today`; "This …" runs to today. */
export function presetWindow(range: Exclude<ReportRange, 'custom'>, today: string): ReportWindow {
  const month = today.slice(0, 7);
  switch (range) {
    case 'today':
      return { from: today, to: today };
    case '7d':
      return { from: addDays(today, -6), to: today };
    case 'this_month':
      return { from: `${month}-01`, to: today };
    case 'last_month': {
      const lastDay = addDays(`${month}-01`, -1);
      return { from: `${lastDay.slice(0, 7)}-01`, to: lastDay };
    }
    case 'this_year':
      return { from: `${today.slice(0, 4)}-01-01`, to: today };
    case '30d':
    default:
      return { from: addDays(today, -29), to: today };
  }
}

/** Why a custom window cannot be run, or null when it can. */
export function customWindowProblem(from: string, to: string): string | null {
  if (!isIsoDay(from) || !isIsoDay(to)) return 'Pick a start and an end day.';
  if (from > to) return 'The start day is after the end day.';
  if (daysBetween(from, to, MAX_REPORT_DAYS + 1).length > MAX_REPORT_DAYS)
    return `A report covers at most ${MAX_REPORT_DAYS} days.`;
  return null;
}

type Row = Readonly<Record<string, unknown>>;

export interface RawSalesAnalytics {
  readonly date_from?: unknown;
  readonly date_to?: unknown;
  readonly timezone?: unknown;
  readonly sales?: unknown;
  readonly returns?: unknown;
  readonly net?: unknown;
  readonly transactions?: unknown;
  readonly average_sale?: unknown;
  readonly daily?: readonly Row[] | null | undefined;
  readonly by_tender?: readonly Row[] | null | undefined;
  readonly by_cashier?: readonly Row[] | null | undefined;
  readonly by_product?: readonly Row[] | null | undefined;
  readonly by_category?: readonly Row[] | null | undefined;
}

export interface CashierRow {
  readonly id: string;
  readonly name: string;
  readonly transactions: number;
  readonly sales: number;
  readonly returns: number;
  readonly net: number;
}

interface CategoryRow {
  readonly id: string;
  readonly name: string;
  readonly quantity: number;
  readonly revenue: number;
}

export interface SalesReportView {
  readonly from: string;
  readonly to: string;
  readonly days: number;
  readonly timezone: string;
  readonly sales: number;
  readonly returns: number;
  readonly net: number;
  readonly transactions: number;
  readonly averageSale: number;
  readonly trend: readonly TrendPoint[];
  readonly products: readonly TopProduct[];
  readonly categories: readonly CategoryRow[];
  readonly tenders: readonly TenderShare[];
  readonly cashiers: readonly CashierRow[];
  readonly active: boolean;
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

/** Every day of the window, quiet days at zero (the server lists only busy ones). */
export function fillDaily(rows: readonly Row[], from: string, to: string): TrendPoint[] {
  const days = daysBetween(from, to, MAX_REPORT_DAYS);
  const points = days.map((date) => ({
    date,
    label: dayAxisLabel(date, days.length),
    value: 0,
    count: 0,
  }));
  const byDate = new Map(points.map((p) => [p.date, p]));
  for (const row of rows) {
    const point = byDate.get(isoDayOf(row['date']) ?? '');
    if (!point) continue;
    point.value += num(row['net']);
    point.count += num(row['transactions']);
  }
  return points;
}

export function shapeSalesReport(raw: RawSalesAnalytics, requested: ReportWindow): SalesReportView {
  const from = isoDayOf(raw.date_from) ?? requested.from;
  const to = isoDayOf(raw.date_to) ?? requested.to;
  const trend = fillDaily(raw.daily ?? [], from, to);
  const cashiers = (raw.by_cashier ?? [])
    .map((row) => ({
      id: text(row['cashier_id']),
      name: text(row['cashier_name']) || 'Unknown cashier',
      transactions: num(row['transactions']),
      sales: num(row['sales']),
      returns: num(row['returns']),
      net: num(row['net']),
    }))
    .sort((a, b) => b.net - a.net);
  const categories = (raw.by_category ?? [])
    .map((row) => ({
      id: text(row['category_id']),
      name: text(row['name']) || 'Uncategorised',
      quantity: num(row['quantity']),
      revenue: num(row['revenue']),
    }))
    .sort((a, b) => b.revenue - a.revenue);
  const sales = num(raw.sales);
  const returns = num(raw.returns);
  const transactions = num(raw.transactions);
  return {
    from,
    to,
    days: trend.length,
    timezone: text(raw.timezone),
    sales,
    returns,
    net: raw.net === undefined ? sales - returns : num(raw.net),
    transactions,
    averageSale: num(raw.average_sale),
    trend,
    products: mapTopProducts(raw.by_product),
    categories,
    tenders: mapTenders(raw.by_tender),
    cashiers,
    active: sales !== 0 || returns !== 0 || transactions > 0,
  };
}
