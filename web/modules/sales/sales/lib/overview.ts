import { addDays, dayAxisLabel, daysBetween, isoDayOf, localDayOf } from '@erp/kit/days';
import { monthLabel } from '@erp/kit/format';
import type { ErpRecord } from '@erp/kit/entity';
import type { TrendPoint } from '@erp/kit/trendChart';
import { dayDiff, dueDayOf, num, text, type DocumentKind } from './documents';

/**
 * Sales overview figures: the quote → order → invoice funnel from status
 * counts, invoiced revenue over a window, the customers it came from, and the
 * invoices past due by age.
 */

/** Quotation statuses that reached the customer. */
export const QUOTED_STATUSES = ['sent', 'accepted', 'rejected', 'expired', 'converted'] as const;
export const WON_QUOTE_STATUSES = ['accepted', 'converted'] as const;
export const LOST_QUOTE_STATUSES = ['rejected', 'expired'] as const;
export const OPEN_QUOTE_STATUSES = ['sent', 'accepted'] as const;
export const OPEN_ORDER_STATUSES = [
  'pending',
  'pending_approval',
  'confirmed',
  'processing',
] as const;
export const LIVE_ORDER_STATUSES = [...OPEN_ORDER_STATUSES, 'invoiced'] as const;
/** Issued sales invoices: what the customer was billed. */
export const BILLED_INVOICE_STATUSES = ['sent', 'partially_paid', 'paid', 'overdue'] as const;
export const UNPAID_INVOICE_STATUSES = ['sent', 'partially_paid', 'overdue'] as const;

interface FunnelCounts {
  readonly quoted: number;
  readonly won: number;
  readonly ordered: number;
  readonly invoiced: number;
  readonly paid: number;
}

export interface FunnelStep {
  readonly key: keyof FunnelCounts;
  readonly label: string;
  readonly count: number;
  /** Share of the step before (null for the first, or when the step before is empty). */
  readonly rate: number | null;
  /** Share of the widest step, for the bar. */
  readonly width: number;
}

const FUNNEL_LABELS: readonly [keyof FunnelCounts, string][] = [
  ['quoted', 'Quotes sent'],
  ['won', 'Quotes won'],
  ['ordered', 'Orders'],
  ['invoiced', 'Invoices issued'],
  ['paid', 'Invoices paid'],
];

/**
 * The funnel's steps. Orders and invoices are counted on their own (an order
 * may be raised without a quote), so a step can be wider than the one before;
 * its rate is then over 100%, and the screen says so rather than hiding it.
 */
export function funnelSteps(counts: FunnelCounts): readonly FunnelStep[] {
  const widest = Math.max(1, ...FUNNEL_LABELS.map(([key]) => counts[key]));
  return FUNNEL_LABELS.map(([key, label], index) => {
    const previous = index > 0 ? counts[FUNNEL_LABELS[index - 1]![0]] : 0;
    return {
      key,
      label,
      count: counts[key],
      rate: index === 0 || previous <= 0 ? null : counts[key] / previous,
      width: counts[key] / widest,
    };
  });
}

/** Won over decided (won + rejected + expired); null with nothing decided. */
export function winRate(won: number, lost: number): number | null {
  const decided = won + lost;
  return decided > 0 ? won / decided : null;
}

type Grain = 'day' | 'week' | 'month';

/** The bucket a window is drawn in: days up to a month, weeks to a quarter, then months. */
export function grainFor(windowDays: number): Grain {
  if (windowDays <= 31) return 'day';
  if (windowDays <= 120) return 'week';
  return 'month';
}

const DAY_MS = 86_400_000;

/**
 * The calendar day an invoice counts on. `invoice_date` is mixed: a typed
 * invoice carries a bare day or that day at midnight UTC, kept as written; a
 * till sale carries the instant it was rung up, which falls on the company's
 * day. An invoice with neither counts on the day it was made.
 */
export function invoiceDay(row: ErpRecord): string | null {
  const dated = row['invoice_date'];
  if (typeof dated !== 'string') return localDayOf(row['created_at']);
  const time = Date.parse(dated);
  if (dated.length <= 10 || Number.isNaN(time)) {
    return isoDayOf(dated) ?? localDayOf(row['created_at']);
  }
  return time % DAY_MS === 0 ? new Date(time).toISOString().slice(0, 10) : localDayOf(dated);
}

function bucketStart(day: string, grain: Grain, from: string): string {
  if (grain === 'day') return day;
  if (grain === 'month') return `${day.slice(0, 7)}-01`;
  const offset = Math.floor(dayDiff(from, day) / 7) * 7;
  return addDays(from, offset);
}

/**
 * Invoiced totals per bucket from `from` to `to`, oldest first, zero where
 * nothing was billed. Rows are invoices with `invoice_date` and `total`.
 */
export function invoicedTrend(
  rows: readonly ErpRecord[],
  from: string,
  to: string,
  grain: Grain,
): readonly TrendPoint[] {
  const days = daysBetween(from, to, 400);
  const buckets = new Map<string, { value: number; count: number }>();
  for (const day of days) {
    const start = bucketStart(day, grain, from);
    if (!buckets.has(start)) buckets.set(start, { value: 0, count: 0 });
  }
  for (const row of rows) {
    const day = invoiceDay(row);
    if (!day || day < from || day > to) continue;
    const bucket = buckets.get(bucketStart(day, grain, from));
    if (!bucket) continue;
    bucket.value += num(row['total']);
    bucket.count += 1;
  }
  const starts = [...buckets.keys()];
  const monthStyle = from.slice(0, 4) === to.slice(0, 4) ? 'axis' : 'axisYear';
  return starts.map((start) => ({
    date: start,
    label:
      grain === 'month'
        ? monthLabel(start, monthStyle)
        : dayAxisLabel(start, grain === 'day' ? starts.length : 30),
    value: buckets.get(start)?.value ?? 0,
    count: buckets.get(start)?.count ?? 0,
  }));
}

export interface TopCustomer {
  readonly id: string;
  readonly name: string;
  readonly revenue: number;
  readonly invoices: number;
  readonly owed: number;
}

/** Billed totals per customer, largest first; invoices without a customer are walk-ins. */
export function topCustomers(invoices: readonly ErpRecord[], limit = 6): readonly TopCustomer[] {
  const totals = new Map<
    string,
    { name: string; revenue: number; invoices: number; owed: number }
  >();
  for (const row of invoices) {
    const id = text(row['customer_id']);
    if (!id) continue;
    const current = totals.get(id) ?? { name: '', revenue: 0, invoices: 0, owed: 0 };
    current.revenue += num(row['total']);
    current.owed += num(row['balance_due']);
    current.invoices += 1;
    current.name ||= text(row['customer_name']);
    totals.set(id, current);
  }
  return [...totals.entries()]
    .map(([id, row]) => ({ ...row, id, name: row.name || 'Customer' }))
    .filter((row) => row.revenue > 0)
    .sort((a, b) => b.revenue - a.revenue || a.name.localeCompare(b.name))
    .slice(0, limit);
}

export interface AgingBucket {
  readonly key: string;
  readonly label: string;
  readonly amount: number;
  readonly count: number;
}

const AGING: readonly { key: string; label: string; max: number }[] = [
  { key: '1-30', label: '1–30 days', max: 30 },
  { key: '31-60', label: '31–60 days', max: 60 },
  { key: '61-90', label: '61–90 days', max: 90 },
  { key: '90+', label: 'Over 90 days', max: Number.POSITIVE_INFINITY },
];

export function agingKey(invoice: ErpRecord, today: string): string | undefined {
  const due = dueDayOf(invoice['due_at']);
  if (!due || due >= today || num(invoice['balance_due']) <= 0) return undefined;
  const late = dayDiff(due, today);
  return AGING.find((bucket) => late <= bucket.max)?.key;
}

/** Unpaid balances of invoices past due on `today`, by how late they are. */
export function overdueAging(
  invoices: readonly ErpRecord[],
  today: string,
): readonly AgingBucket[] {
  const buckets = AGING.map((bucket) => ({ ...bucket, amount: 0, count: 0 }));
  for (const row of invoices) {
    const key = agingKey(row, today);
    const bucket = buckets.find((b) => b.key === key);
    if (!bucket) continue;
    bucket.amount += num(row['balance_due']);
    bucket.count += 1;
  }
  return buckets.map(({ key, label, amount, count }) => ({ key, label, amount, count }));
}

/** Sums `total` (or another amount key) across rows. */
export function sumOf(rows: readonly ErpRecord[], key = 'total'): number {
  return rows.reduce((sum, row) => sum + num(row[key]), 0);
}

/** Unpaid invoices due before `today` that still owe money. */
export function overdueInvoices(rows: readonly ErpRecord[], today: string): readonly ErpRecord[] {
  return rows.filter((row) => agingKey(row, today));
}

export function documentCurrency(row: ErpRecord, base: string | undefined): string {
  return (text(row['currency']) || base || '').toUpperCase();
}

export function inCurrency(rows: readonly ErpRecord[], code: string, base: string | undefined) {
  return rows.filter((row) => documentCurrency(row, base) === code);
}

export interface LatestDocument {
  readonly kind: DocumentKind;
  readonly row: ErpRecord;
  readonly at: string;
}

const madeAt = (row: ErpRecord) => Date.parse(text(row['created_at'])) || 0;

/**
 * The newest documents of every kind in one list, newest first; `dateKey`
 * falls back to `created_at`. Kinds are dated differently (a bare day, a day
 * at midnight, an instant), so the order is by the day shown, then by when
 * each was made.
 */
export function latestDocuments(
  sources: readonly {
    readonly kind: DocumentKind;
    readonly rows: readonly ErpRecord[];
    readonly dateKey: string;
  }[],
  limit = 8,
): readonly LatestDocument[] {
  return sources
    .flatMap(({ kind, rows, dateKey }) =>
      rows.map((row) => ({ kind, row, at: text(row[dateKey]) || text(row['created_at']) })),
    )
    .sort(
      (a, b) =>
        (isoDayOf(b.at) ?? '').localeCompare(isoDayOf(a.at) ?? '') || madeAt(b.row) - madeAt(a.row),
    )
    .slice(0, limit);
}
