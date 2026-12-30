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
const MAX_HOURLY_REPORT_DAYS = 31;
const MAX_WEEKLY_REPORT_DAYS = 1826;

export const REPORT_GRANULARITIES = [
  { value: 'hourly', label: 'Hourly' },
  { value: 'daily', label: 'Daily' },
  { value: 'weekly', label: 'Weekly' },
] as const;

export type ReportGranularity = (typeof REPORT_GRANULARITIES)[number]['value'];

export const DEFAULT_REPORT_GRANULARITY: ReportGranularity = 'daily';

export function isReportGranularity(value: unknown): value is ReportGranularity {
  return REPORT_GRANULARITIES.some((g) => g.value === value);
}

export const REPORT_RANGES = [
  { value: 'today', label: 'Today' },
  { value: '7d', label: 'Last 7 days' },
  { value: '30d', label: 'Last 30 days' },
  { value: '12w', label: 'Last 12 weeks' },
  { value: 'this_month', label: 'This month' },
  { value: 'last_month', label: 'Last month' },
  { value: 'this_year', label: 'This year' },
  { value: 'last_year', label: 'Last year' },
  { value: '3y', label: 'Last 3 years' },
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
    case '12w':
      return { from: addDays(today, -83), to: today };
    case 'this_month':
      return { from: `${month}-01`, to: today };
    case 'last_month': {
      const lastDay = addDays(`${month}-01`, -1);
      return { from: `${lastDay.slice(0, 7)}-01`, to: lastDay };
    }
    case 'this_year':
      return { from: `${today.slice(0, 4)}-01-01`, to: today };
    case 'last_year': {
      const prevYear = Number(today.slice(0, 4)) - 1;
      return { from: `${prevYear}-01-01`, to: `${prevYear}-12-31` };
    }
    case '3y':
      return { from: addDays(today, -1094), to: today };
    case '30d':
    default:
      return { from: addDays(today, -29), to: today };
  }
}

/** Maximum inclusive calendar days allowed for a given report granularity. */
export function maxDaysForGranularity(granularity: ReportGranularity): number {
  if (granularity === 'hourly') return MAX_HOURLY_REPORT_DAYS;
  if (granularity === 'weekly') return MAX_WEEKLY_REPORT_DAYS;
  return MAX_REPORT_DAYS;
}

/** True when a preset window fits within the server's cap for `granularity`. */
export function rangeFitsGranularity(
  range: Exclude<ReportRange, 'custom'>,
  granularity: ReportGranularity,
  today: string,
): boolean {
  const win = presetWindow(range, today);
  const maxDays = maxDaysForGranularity(granularity);
  return daysBetween(win.from, win.to, maxDays + 1).length <= maxDays;
}

/** Smallest granularity whose server cap fits `range` (never below `requested`). */
export function granularityForRange(
  range: Exclude<ReportRange, 'custom'>,
  requested: ReportGranularity,
  today: string,
): ReportGranularity {
  if (rangeFitsGranularity(range, requested, today)) return requested;
  if (rangeFitsGranularity(range, 'daily', today)) return 'daily';
  return 'weekly';
}

/** Default preset window to fall back to when switching granularity narrows the max span. */
export function fallbackRangeForGranularity(
  granularity: ReportGranularity,
): Exclude<ReportRange, 'custom'> {
  if (granularity === 'hourly') return '30d';
  if (granularity === 'daily') return 'this_year';
  return '12w';
}

/** Why a custom window cannot be run, or null when it can. */
export function customWindowProblem(
  from: string,
  to: string,
  granularity: ReportGranularity = 'daily',
): string | null {
  if (!isIsoDay(from) || !isIsoDay(to)) return 'Pick a start and an end day.';
  if (from > to) return 'The start day is after the end day.';
  const maxDays = maxDaysForGranularity(granularity);
  if (daysBetween(from, to, maxDays + 1).length > maxDays)
    return `A report covers at most ${maxDays} days.`;
  return null;
}

type Row = Readonly<Record<string, unknown>>;

export interface RawSalesAnalytics {
  readonly date_from?: unknown;
  readonly date_to?: unknown;
  readonly timezone?: unknown;
  readonly granularity?: unknown;
  readonly warehouse_id?: unknown;
  readonly register_id?: unknown;
  readonly sales?: unknown;
  readonly returns?: unknown;
  readonly net?: unknown;
  readonly transactions?: unknown;
  readonly average_sale?: unknown;
  readonly hourly?: readonly Row[] | null | undefined;
  readonly daily?: readonly Row[] | null | undefined;
  readonly weekly?: readonly Row[] | null | undefined;
  readonly by_location?: readonly Row[] | null | undefined;
  readonly by_register?: readonly Row[] | null | undefined;
  readonly by_tender?: readonly Row[] | null | undefined;
  readonly by_cashier?: readonly Row[] | null | undefined;
  readonly by_product?: readonly Row[] | null | undefined;
  readonly by_category?: readonly Row[] | null | undefined;
  readonly previous_period?: Row | null | undefined;
}

export interface CashierRow {
  readonly id: string;
  readonly name: string;
  readonly transactions: number;
  readonly sales: number;
  readonly returns: number;
  readonly net: number;
}

export interface LocationRow {
  readonly id: string;
  readonly name: string;
  readonly transactions: number;
  readonly sales: number;
  readonly returns: number;
  readonly net: number;
}

export interface RegisterRow {
  readonly id: string;
  readonly name: string;
  readonly warehouseName: string;
  readonly transactions: number;
  readonly sales: number;
  readonly returns: number;
  readonly net: number;
}

export interface PeriodComparisonView {
  readonly from: string;
  readonly to: string;
  readonly sales: number;
  readonly returns: number;
  readonly net: number;
  readonly transactions: number;
  readonly averageSale: number;
  readonly netDeltaPct: number | null;
  readonly salesDeltaPct: number | null;
  readonly transactionsDeltaPct: number | null;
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
  readonly granularity: ReportGranularity;
  readonly sales: number;
  readonly returns: number;
  readonly net: number;
  readonly transactions: number;
  readonly averageSale: number;
  readonly trend: readonly TrendPoint[];
  readonly locations: readonly LocationRow[];
  readonly registers: readonly RegisterRow[];
  readonly products: readonly TopProduct[];
  readonly categories: readonly CategoryRow[];
  readonly tenders: readonly TenderShare[];
  readonly cashiers: readonly CashierRow[];
  readonly previous: PeriodComparisonView | null;
  readonly active: boolean;
}

/** Changes are calculated in minor units so a CSV and the on-screen totals agree. */
export function salesComparison(view: SalesReportView, decimals: number) {
  const previous = view.previous;
  if (!previous) return [];
  const metrics = [
    ['Net revenue', 'net'],
    ['Sales', 'sales'],
    ['Returns', 'returns'],
    ['Transactions', 'transactions'],
    ['Average sale', 'averageSale'],
  ] as const;
  return metrics.map(([name, key]) => {
    const count = key === 'transactions';
    const scale = count ? 1 : 10 ** decimals;
    const before = Math.round(previous[key] * scale);
    const current = Math.round(view[key] * scale);
    return {
      name,
      count,
      before: before / scale,
      current: current / scale,
      change: (current - before) / scale,
      percent: before > 0 ? ((current - before) * 100) / before : null,
    };
  });
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');
const optionalNum = (value: unknown): number | null =>
  typeof value === 'number' && Number.isFinite(value) ? value : null;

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

/** Hourly series: 24 hours for a single day, or each hour across multi-day windows. */
export function fillHourly(rows: readonly Row[], from: string, to: string): TrendPoint[] {
  const days = daysBetween(from, to, MAX_HOURLY_REPORT_DAYS);
  const singleDay = days.length <= 1;
  const points: Array<{ date: string; label: string; value: number; count: number }> = [];
  for (const day of days) {
    for (let h = 0; h < 24; h++) {
      const hh = String(h).padStart(2, '0');
      const key = `${day} ${hh}:00`;
      points.push({
        date: key,
        label: singleDay ? `${hh}:00` : `${day.slice(5)} ${hh}h`,
        value: 0,
        count: 0,
      });
    }
  }
  const byHour = new Map(points.map((p) => [p.date, p]));
  for (const row of rows) {
    const key = text(row['hour']);
    const point = byHour.get(key);
    if (!point) continue;
    point.value += num(row['net']);
    point.count += num(row['transactions']);
  }
  return points;
}

/** Monday-aligned ISO weekly series across multi-week or multi-year historical windows. */
export function fillWeekly(rows: readonly Row[], from: string, to: string): TrendPoint[] {
  const startDate = new Date(`${from}T00:00:00Z`);
  const endDate = new Date(`${to}T00:00:00Z`);
  if (Number.isNaN(startDate.getTime()) || Number.isNaN(endDate.getTime())) return [];
  const dayOfWeek = (startDate.getUTCDay() + 6) % 7;
  startDate.setUTCDate(startDate.getUTCDate() - dayOfWeek);

  const points: Array<{ date: string; label: string; value: number; count: number }> = [];
  const cur = new Date(startDate.getTime());
  for (let i = 0; i < 300 && cur <= endDate; i++) {
    const iso = cur.toISOString().slice(0, 10);
    points.push({
      date: iso,
      label: `Wk ${iso.slice(5)}`,
      value: 0,
      count: 0,
    });
    cur.setUTCDate(cur.getUTCDate() + 7);
  }
  const byWeek = new Map(points.map((p) => [p.date, p]));
  for (const row of rows) {
    const wk = isoDayOf(row['week_start']) ?? '';
    const point = byWeek.get(wk);
    if (!point) continue;
    point.value += num(row['net']);
    point.count += num(row['transactions']);
  }
  return points;
}

export function shapeSalesReport(
  raw: RawSalesAnalytics,
  requested: ReportWindow,
  requestedGranularity: ReportGranularity = 'daily',
): SalesReportView {
  const from = isoDayOf(raw.date_from) ?? requested.from;
  const to = isoDayOf(raw.date_to) ?? requested.to;
  const granularity: ReportGranularity = isReportGranularity(raw.granularity)
    ? raw.granularity
    : requestedGranularity;
  const trend =
    granularity === 'hourly'
      ? fillHourly(raw.hourly ?? [], from, to)
      : granularity === 'weekly'
        ? fillWeekly(raw.weekly ?? [], from, to)
        : fillDaily(raw.daily ?? [], from, to);
  const locations = (raw.by_location ?? [])
    .map((row) => ({
      id: text(row['warehouse_id']),
      name: text(row['warehouse_name']) || 'Back office / Direct',
      transactions: num(row['transactions']),
      sales: num(row['sales']),
      returns: num(row['returns']),
      net: num(row['net']),
    }))
    .sort((a, b) => b.net - a.net);
  const registers = (raw.by_register ?? [])
    .map((row) => ({
      id: text(row['register_id']),
      name: text(row['register_name']) || 'Back office / Direct',
      warehouseName: text(row['warehouse_name']),
      transactions: num(row['transactions']),
      sales: num(row['sales']),
      returns: num(row['returns']),
      net: num(row['net']),
    }))
    .sort((a, b) => b.net - a.net);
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
  const prevRaw = raw.previous_period;
  const previous: PeriodComparisonView | null = prevRaw
    ? {
        from: isoDayOf(prevRaw['date_from']) ?? '',
        to: isoDayOf(prevRaw['date_to']) ?? '',
        sales: num(prevRaw['sales']),
        returns: num(prevRaw['returns']),
        net: num(prevRaw['net']),
        transactions: num(prevRaw['transactions']),
        averageSale: num(prevRaw['average_sale']),
        netDeltaPct: optionalNum(prevRaw['net_delta_pct']),
        salesDeltaPct: optionalNum(prevRaw['sales_delta_pct']),
        transactionsDeltaPct: optionalNum(prevRaw['transactions_delta_pct']),
      }
    : null;
  const sales = num(raw.sales);
  const returns = num(raw.returns);
  const transactions = num(raw.transactions);
  return {
    from,
    to,
    days: daysBetween(from, to, maxDaysForGranularity(granularity)).length,
    timezone: text(raw.timezone),
    granularity,
    sales,
    returns,
    net: raw.net === undefined ? sales - returns : num(raw.net),
    transactions,
    averageSale: num(raw.average_sale),
    trend,
    locations,
    registers,
    products: mapTopProducts(raw.by_product),
    categories,
    tenders: mapTenders(raw.by_tender),
    cashiers,
    previous,
    active: sales !== 0 || returns !== 0 || transactions > 0,
  };
}
