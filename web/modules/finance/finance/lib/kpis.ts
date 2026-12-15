/**
 * Finance KPIs from the posted books: how long customers take to pay (DSO),
 * how long the company takes to pay suppliers (DPO), the monthly cash burn,
 * and how many months the cash lasts at that burn (runway).
 */
import { countOf, formatQuantity } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { bucketIndex, daysPastDue, isDueWithin, type OpenItem } from './aging';

const finite = (value: number) => (Number.isFinite(value) ? value : 0);

/**
 * Days sales outstanding: receivables over the window's revenue, times its
 * days. Null without revenue in the window.
 */
export function daysSalesOutstanding(
  receivables: number,
  revenue: number,
  days: number,
): number | null {
  if (!(revenue > 0) || !(days > 0)) return null;
  return (Math.max(0, finite(receivables)) / revenue) * days;
}

/**
 * Days payables outstanding: payables over the window's costs (cost of sales
 * plus operating expenses, so a service business without stock has a figure),
 * times its days. Null without costs.
 */
export function daysPayablesOutstanding(
  payables: number,
  costs: number,
  days: number,
): number | null {
  if (!(costs > 0) || !(days > 0)) return null;
  return (Math.max(0, finite(payables)) / costs) * days;
}

/** Average cash spent a month: the net fall in cash over `months`; zero when cash grew. */
export function monthlyBurn(netCashChange: number, months: number): number {
  if (!(months > 0)) return 0;
  const change = finite(netCashChange);
  return change < 0 ? -change / months : 0;
}

/** Months the cash lasts at `burn` a month; null when the company is not burning cash. */
export function runwayMonths(cash: number, burn: number): number | null {
  if (!(burn > 0)) return null;
  return Math.max(0, finite(cash)) / burn;
}

type KpiTone = 'neutral' | 'good' | 'warn' | 'bad';

/** DSO against the usual 30/60-day terms. */
export function dsoTone(dso: number | null): KpiTone {
  if (dso === null) return 'neutral';
  if (dso > 60) return 'bad';
  if (dso > 45) return 'warn';
  return 'good';
}

/** Runway under six months is a warning, under three a problem. */
export function runwayTone(months: number | null): KpiTone {
  if (months === null) return 'good';
  if (months < 3) return 'bad';
  if (months < 6) return 'warn';
  return 'neutral';
}

/** "42 days", "—". */
export function formatDays(days: number | null): string {
  return days === null ? '—' : countOf(Math.round(days), 'day');
}

/** "8.5 months", "No burn". */
export function formatRunway(months: number | null): string {
  if (months === null) return 'No burn';
  if (months >= 120) return '10+ years';
  const rounded = months < 10 ? Math.round(months * 10) / 10 : Math.round(months);
  return `${formatQuantity(rounded)} ${plural(rounded, 'month')}`;
}

/** What a side's open items add up to in each aging column (Current, 1–30, …, 90+). */
export function agingBuckets(
  items: readonly OpenItem[],
  asOf: string,
  limits: readonly number[],
): number[] {
  const buckets = new Array<number>(limits.length + 2).fill(0);
  for (const item of items) {
    const index = bucketIndex(limits, daysPastDue(item, asOf));
    buckets[index] = (buckets[index] ?? 0) + finite(item.amount);
  }
  return buckets;
}

/** Open invoices or bills falling due from `asOf` through the next `days` days, soonest first. */
export function dueWithin(items: readonly OpenItem[], asOf: string, days: number): OpenItem[] {
  return items
    .filter((item) => isDueWithin(item, asOf, days))
    .sort((a, b) => a.due_date.localeCompare(b.due_date) || b.amount - a.amount);
}
