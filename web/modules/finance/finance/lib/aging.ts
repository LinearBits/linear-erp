/**
 * Receivables and payables open items (`getOpenItems`) aged per party into the
 * company's aging columns, the same way the server ages them for
 * `getARAgingReport` / `getAPAgingReport`: invoices and bills by due date,
 * credit notes and unapplied payments (negative) by their own date.
 */
import { addDays, isIsoDay } from '@erp/kit/days';

export type OpenItemSide = 'receivable' | 'payable';

/** One open document or unapplied payment, in the company's base currency. */
export interface OpenItem {
  /** `invoice` (invoices, bills, credit notes) or `payment` (an unapplied payment). */
  readonly kind: string;
  readonly id: string;
  readonly type: string;
  readonly number: string;
  readonly party_id: string;
  readonly party_name: string;
  /** `YYYY-MM-DD`. */
  readonly date: string;
  /** `YYYY-MM-DD`; a year-1 date when the document has none. */
  readonly due_date: string;
  /** Positive what the party owes (or is owed on a bill); negative its credits. */
  readonly amount: number;
  readonly currency: string;
  readonly foreign_amount: number;
}

export interface OpenItemsResponse {
  readonly as_of?: string | undefined;
  readonly items?: readonly OpenItem[] | null | undefined;
  /** Net balance in the company currency. */
  readonly total?: number | undefined;
}

/** `getARAgingReport` / `getAPAgingReport`. */
export interface AgingReportResponse {
  readonly buckets?: Readonly<Record<string, number>> | null | undefined;
  readonly bucket_order?: readonly string[] | null | undefined;
  readonly total_outstanding?: number | undefined;
  readonly incomplete?: boolean | undefined;
}

/** The server's aging day limits before a company sets its own. */
const DEFAULT_AGING_LIMITS: readonly number[] = [30, 60, 90];

const num = (value: unknown): number => {
  const n = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(n) ? n : 0;
};

/**
 * The day limits behind the server's bucket labels (`current`, `1-30`,
 * `31-60`, `61-90`, `90+`), so the per-party columns match the report.
 */
export function limitsFromBucketOrder(order: readonly string[] | null | undefined): number[] {
  const limits: number[] = [];
  for (const label of order ?? []) {
    const match = /^(\d+)-(\d+)$/.exec(label.trim());
    if (match) limits.push(Number(match[2]));
  }
  const ascending = limits.every((limit, i) => i === 0 || limit > (limits[i - 1] ?? 0));
  return limits.length > 0 && ascending ? limits : [...DEFAULT_AGING_LIMITS];
}

/** Column headings: "Current", "1–30", …, "90+". */
export function bucketLabels(limits: readonly number[]): string[] {
  const labels = ['Current'];
  let from = 1;
  for (const limit of limits) {
    labels.push(`${from}–${limit}`);
    from = limit + 1;
  }
  labels.push(`${limits[limits.length - 1] ?? 0}+`);
  return labels;
}

/** The column of an item `days` past due; zero or less is not yet due. */
export function bucketIndex(limits: readonly number[], days: number): number {
  if (days <= 0) return 0;
  const index = limits.findIndex((limit) => days <= limit);
  return index === -1 ? limits.length + 1 : index + 1;
}

function realDay(value: string | undefined): string | null {
  const day = value?.slice(0, 10) ?? '';
  return isIsoDay(day) && !day.startsWith('0001') ? day : null;
}

/** Only a positive invoice or bill with a real due date can be late. */
export function openItemDueDay(item: OpenItem): string | null {
  return item.kind === 'invoice' && item.amount > 0 ? realDay(item.due_date) : null;
}

const DAY_MS = 86_400_000;

export function daysPastDue(item: OpenItem, asOf: string): number {
  const day = openItemDueDay(item) ?? realDay(item.date);
  if (!day || !isIsoDay(asOf)) return 0;
  return Math.round((Date.parse(`${asOf}T00:00:00Z`) - Date.parse(`${day}T00:00:00Z`)) / DAY_MS);
}

/** An open invoice or bill past its due date (never a credit). */
export function isOverdue(item: OpenItem, asOf: string): boolean {
  const dueDate = openItemDueDay(item);
  return dueDate !== null && isIsoDay(asOf) && dueDate < asOf;
}

export function isDueWithin(item: OpenItem, asOf: string, days: number): boolean {
  const dueDate = openItemDueDay(item);
  return dueDate !== null && isIsoDay(asOf) && dueDate >= asOf && dueDate < addDays(asOf, days);
}

/** What narrows a side's open items: one party, one aging column, a search on party or number. */
interface OpenItemFilter {
  readonly partyId: string;
  /** Aging column index, or null for any age. */
  readonly bucket: number | null;
  readonly query: string;
  readonly limits: readonly number[];
  readonly asOf: string;
}

/** The open items the filter keeps, in their order. */
export function filterOpenItems(items: readonly OpenItem[], filter: OpenItemFilter): OpenItem[] {
  const needle = filter.query.trim().toLowerCase();
  return items.filter(
    (item) =>
      (!filter.partyId || item.party_id === filter.partyId) &&
      (filter.bucket === null ||
        bucketIndex(filter.limits, daysPastDue(item, filter.asOf)) === filter.bucket) &&
      (!needle ||
        item.party_name.toLowerCase().includes(needle) ||
        item.number.toLowerCase().includes(needle)),
  );
}

/** How many open items fall in each aging column (`limits.length + 2` columns). */
export function bucketCounts(
  items: readonly OpenItem[],
  limits: readonly number[],
  asOf: string,
): number[] {
  const counts = new Array<number>(limits.length + 2).fill(0);
  for (const item of items) {
    const i = bucketIndex(limits, daysPastDue(item, asOf));
    counts[i] = (counts[i] ?? 0) + 1;
  }
  return counts;
}

export interface PartyAging {
  readonly partyId: string;
  readonly partyName: string;
  /** One amount per column of `bucketLabels(limits)`. */
  readonly buckets: readonly number[];
  readonly total: number;
  /** What is past due (every column after Current). */
  readonly overdue: number;
  /** Open invoices or bills (credits not counted). */
  readonly documents: number;
  /** Days the oldest overdue document is late; 0 when none is. */
  readonly oldestDays: number;
}

export function halfMinorUnit(decimals: number): number {
  return 0.5 * 10 ** -decimals;
}

/** Each party's open balance split into the aging columns, largest balance first. */
export function partyAging(
  items: readonly OpenItem[],
  asOf: string,
  limits: readonly number[],
  decimals = 2,
  balanceBasis: 'net' | 'buckets' = 'net',
): PartyAging[] {
  const width = limits.length + 2;
  const settled = halfMinorUnit(decimals);
  const byParty = new Map<
    string,
    { name: string; buckets: number[]; documents: number; oldestDays: number }
  >();
  for (const item of items) {
    const key = item.party_id || '';
    let row = byParty.get(key);
    if (!row) {
      row = {
        name: item.party_name || (key ? 'Unnamed party' : 'No party'),
        buckets: new Array<number>(width).fill(0),
        documents: 0,
        oldestDays: 0,
      };
      byParty.set(key, row);
    }
    const days = daysPastDue(item, asOf);
    const index = bucketIndex(limits, days);
    row.buckets[index] = (row.buckets[index] ?? 0) + num(item.amount);
    if (item.kind === 'invoice' && item.amount > 0) {
      row.documents += 1;
      if (isOverdue(item, asOf) && days > row.oldestDays) row.oldestDays = days;
    }
  }
  return [...byParty.entries()]
    .map(([partyId, row]) => {
      const total = row.buckets.reduce((sum, v) => sum + v, 0);
      const overdue = row.buckets.slice(1).reduce((sum, v) => sum + v, 0);
      return {
        partyId,
        partyName: row.name,
        buckets: row.buckets,
        total,
        overdue,
        documents: row.documents,
        oldestDays: row.oldestDays,
      };
    })
    .filter(
      (row) =>
        Math.abs(row.total) >= settled ||
        (balanceBasis === 'buckets' && row.buckets.some((amount) => Math.abs(amount) >= settled)),
    )
    .sort((a, b) => b.total - a.total || a.partyName.localeCompare(b.partyName));
}

interface AgingTotals {
  readonly buckets: readonly number[];
  readonly total: number;
  readonly overdue: number;
}

export function agingTotals(rows: readonly PartyAging[], width: number): AgingTotals {
  const buckets = new Array<number>(width).fill(0);
  let total = 0;
  for (const row of rows) {
    row.buckets.forEach((value, i) => {
      buckets[i] = (buckets[i] ?? 0) + value;
    });
    total += row.total;
  }
  return { buckets, total, overdue: buckets.slice(1).reduce((sum, v) => sum + v, 0) };
}

export interface OpenItemsSummary {
  /** Documents less credits. */
  readonly outstanding: number;
  /** Parties with a balance they owe (or are owed). */
  readonly parties: number;
  /** Open invoices or bills. */
  readonly documents: number;
  readonly overdueCount: number;
  readonly overdueAmount: number;
  /** Credit notes and unapplied payments, as a positive amount. */
  readonly credits: number;
  /** Due within the next seven days and not yet late. */
  readonly dueSoonAmount: number;
}

export function openItemsSummary(
  items: readonly OpenItem[],
  asOf: string,
  decimals = 2,
): OpenItemsSummary {
  const byParty = new Map<string, number>();
  const settled = halfMinorUnit(decimals);
  let outstanding = 0;
  let documents = 0;
  let overdueCount = 0;
  let overdueAmount = 0;
  let credits = 0;
  let dueSoonAmount = 0;
  for (const item of items) {
    const amount = num(item.amount);
    outstanding += amount;
    byParty.set(item.party_id, (byParty.get(item.party_id) ?? 0) + amount);
    if (amount < 0) credits -= amount;
    if (item.kind !== 'invoice' || amount <= 0) continue;
    documents += 1;
    if (isOverdue(item, asOf)) {
      overdueCount += 1;
      overdueAmount += amount;
    } else if (isDueWithin(item, asOf, 7)) {
      dueSoonAmount += amount;
    }
  }
  return {
    outstanding,
    parties: [...byParty.values()].filter((v) => v >= settled).length,
    documents,
    overdueCount,
    overdueAmount,
    credits,
    dueSoonAmount,
  };
}

const TYPE_LABELS: Readonly<Record<string, string>> = {
  sales: 'Invoice',
  credit_note: 'Credit note',
  receipt: 'Unapplied payment',
  customer_settlement: 'Unapplied settlement',
  purchase: 'Bill',
  purchase_credit_note: 'Supplier credit note',
  disbursement: 'Unapplied payment',
};

export function openItemTypeLabel(item: OpenItem): string {
  return (
    TYPE_LABELS[item.type] ??
    (item.kind === 'payment' ? 'Unapplied payment' : item.type ? item.type : 'Document')
  );
}

export function openItemsIncomplete(
  response: OpenItemsResponse | undefined,
  items: readonly OpenItem[],
  decimals: number,
): boolean {
  if (!response) return false;
  if (items.length !== (response.items?.length ?? 0)) return true;
  if (new Set(items.map((item) => `${item.kind}:${item.id}`)).size !== items.length) return true;
  if (response.total === undefined) return false;
  const balance = items.reduce((sum, item) => sum + item.amount, 0);
  return (
    !Number.isFinite(response.total) ||
    Math.abs(balance - response.total) >= halfMinorUnit(decimals)
  );
}

/** Open items read from the server, with numbers coerced and unusable rows dropped. */
export function readOpenItems(response: OpenItemsResponse | null | undefined): OpenItem[] {
  return (response?.items ?? [])
    .filter((item): item is OpenItem => Boolean(item && typeof item.id === 'string'))
    .map((item) => ({
      ...item,
      party_id: item.party_id ?? '',
      party_name: item.party_name ?? '',
      amount: num(item.amount),
      foreign_amount: num(item.foreign_amount),
    }));
}
