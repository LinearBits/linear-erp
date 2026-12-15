import { isoDayOf, localDayOf } from '@erp/kit/days';
import type { ErpRecord, ErpTone } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { num, str } from '@erp/kit/supplyStock';

export type OrderStep = 'submit' | 'approve' | 'reject' | 'send' | 'cancel' | 'close';

/** Open purchase order stages, as board columns, in flow order. */
export const OPEN_STAGES: readonly { id: string; title: string; tone: ErpTone }[] = [
  { id: 'draft', title: 'Draft', tone: 'neutral' },
  { id: 'submitted', title: 'Waiting for approval', tone: 'warn' },
  { id: 'approved', title: 'Approved', tone: 'accent' },
  { id: 'sent', title: 'Sent to supplier', tone: 'accent' },
  { id: 'partially_received', title: 'Partly received', tone: 'warn' },
];

export const OPEN_STATUSES = OPEN_STAGES.map((s) => s.id);

const ORDER_STATUS: Readonly<Record<string, { label: string; tone: ErpTone }>> = {
  draft: { label: 'Draft', tone: 'neutral' },
  submitted: { label: 'Waiting for approval', tone: 'warn' },
  approved: { label: 'Approved', tone: 'accent' },
  rejected: { label: 'Rejected', tone: 'bad' },
  sent: { label: 'Sent', tone: 'accent' },
  partially_received: { label: 'Partly received', tone: 'warn' },
  received: { label: 'Received', tone: 'good' },
  closed: { label: 'Closed', tone: 'neutral' },
  cancelled: { label: 'Cancelled', tone: 'bad' },
};

export function orderStatus(status: unknown): { label: string; tone: ErpTone } {
  return ORDER_STATUS[str(status)] ?? { label: str(status) || 'Draft', tone: 'neutral' };
}

/**
 * The lifecycle step a board move stands for (`approvePurchaseOrder`'s
 * `action`), or null when the move is not a step: receiving happens on the
 * receive page, not by dragging.
 */
export function stepForMove(from: string, to: string): OrderStep | null {
  if (to === 'submitted' && (from === 'draft' || from === 'rejected')) return 'submit';
  if (to === 'approved' && (from === 'draft' || from === 'submitted')) return 'approve';
  if (to === 'sent' && from === 'approved') return 'send';
  return null;
}

/** Steps that need the approve grant rather than edit. */
export function stepPermission(step: OrderStep): string {
  return step === 'approve' || step === 'reject' || step === 'close' || step === 'cancel'
    ? 'purchaseorder:approve'
    : 'purchaseorder:edit';
}

const SPENDING = (status: string) => status !== 'cancelled' && status !== 'rejected';

/** Order totals per currency (cancelled and rejected orders left out). */
export function totalsByCurrency(
  orders: readonly ErpRecord[],
  fallback: string | undefined,
): Map<string, number> {
  const out = new Map<string, number>();
  for (const order of orders) {
    if (!SPENDING(str(order['status']))) continue;
    const currency = str(order['currency']).toUpperCase() || fallback || '';
    out.set(currency, (out.get(currency) ?? 0) + num(order['total']));
  }
  return out;
}

/** A per-currency total to headline, and how many other currencies there are. */
interface LeadTotal {
  readonly code: string;
  readonly amount: number;
  readonly others: number;
}

/** The total in `preferred` when there is one, else the first; `fallback` in `preferred` without any. */
export function preferredTotal(
  totals: ReadonlyMap<string, number>,
  preferred: string | undefined,
  fallback = 0,
): LeadTotal {
  const entries = [...totals.entries()];
  const [code, amount] = entries.find(([c]) => c === preferred) ??
    entries[0] ?? [preferred ?? '', fallback];
  return { code, amount: num(amount), others: Math.max(0, entries.length - 1) };
}

/** The largest of the per-currency totals; zero in `fallback` without any. */
export function largestTotal(
  totals: ReadonlyMap<string, number>,
  fallback: string | undefined,
): LeadTotal {
  const [code, amount] = [...totals.entries()].sort((a, b) => b[1] - a[1])[0] ?? [
    fallback ?? '',
    0,
  ];
  return { code, amount, others: Math.max(0, totals.size - 1) };
}

/** Per-currency totals as one line ("$1,200.00 · €300.00"); empty without any. */
export function formatTotals(
  totals: ReadonlyMap<string, number>,
  fallback: string | undefined,
): string {
  return [...totals.entries()]
    .map(([code, total]) => formatMoney(total, code || fallback))
    .join(' · ');
}

/** What approving a draft or submitted order would do for the viewer (`getPurchaseOrderApproveOutcomes`). */
export function approvalHint(outcome: string): string {
  if (outcome === 'approve') return 'You can approve directly';
  if (outcome === 'submit') return 'Requires approval chain';
  return 'Waiting on approver';
}

/** The currency an order's figures are shown in, and the company's. */
export interface SpendCurrency {
  readonly currency: string;
  readonly company: string;
}

/**
 * An order's total in `in.currency`: as stored when the order is in it,
 * converted at the order's approval rate when that is the company currency,
 * else null: an order in another currency is not added to the others.
 */
export function orderTotalIn(order: ErpRecord, spend: SpendCurrency | undefined): number | null {
  if (!spend) return num(order['total']);
  const company = spend.company.trim().toUpperCase();
  const want = spend.currency.trim().toUpperCase() || company;
  const own = str(order['currency']).trim().toUpperCase() || company;
  if (own === want) return num(order['total']);
  const rate = num(order['exchange_rate']);
  return want === company && rate > 0 ? num(order['total']) * rate : null;
}

export interface SupplierSpend {
  readonly supplierId: string;
  readonly total: number;
  readonly orders: number;
  readonly lastOrdered: string;
}

/**
 * Suppliers ranked by what was ordered from them in the sample, in
 * `spend.currency` (orders that cannot be put in it are left out).
 */
export function spendBySupplier(
  orders: readonly ErpRecord[],
  limit = 5,
  spend?: SpendCurrency,
): SupplierSpend[] {
  const map = new Map<string, { total: number; orders: number; lastOrdered: string }>();
  for (const order of orders) {
    const supplierId = str(order['supplier_id']);
    if (!supplierId || !SPENDING(str(order['status']))) continue;
    const total = orderTotalIn(order, spend);
    if (total === null) continue;
    const entry = map.get(supplierId) ?? { total: 0, orders: 0, lastOrdered: '' };
    entry.total += total;
    entry.orders += 1;
    const issued = str(order['issued_at']) || str(order['created_at']);
    if (issued > entry.lastOrdered) entry.lastOrdered = issued;
    map.set(supplierId, entry);
  }
  return [...map.entries()]
    .map(([supplierId, e]) => ({ supplierId, ...e }))
    .sort((a, b) => b.total - a.total || b.orders - a.orders)
    .slice(0, limit);
}

/** Whether `query` (case-insensitive) is in the order's number or its supplier's name; a blank query matches all. */
export function orderMatches(
  order: ErpRecord,
  query: string,
  supplierName: string | undefined,
): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  return [str(order['order_number']), supplierName ?? ''].some((text) =>
    text.toLowerCase().includes(q),
  );
}

export const AWAITING_GOODS = new Set(['approved', 'sent', 'partially_received']);

/** An order still waiting for goods after its expected day. */
export function isLate(order: ErpRecord, today: string): boolean {
  const expected = isoDayOf(order['expected_at']);
  return expected !== null && expected < today && AWAITING_GOODS.has(str(order['status']));
}

/**
 * Received orders that arrived by their expected day, as a share of the
 * received orders that had one; null without any.
 */
export function onTimeRate(orders: readonly ErpRecord[]): number | null {
  let due = 0;
  let onTime = 0;
  for (const order of orders) {
    const status = str(order['status']);
    if (status !== 'received' && status !== 'closed') continue;
    const expected = str(order['expected_at']).slice(0, 10);
    // received_at is an instant: its day is the company's, not UTC's.
    const received = localDayOf(order['received_at']) ?? '';
    if (!expected || !received) continue;
    due += 1;
    if (received <= expected) onTime += 1;
  }
  return due === 0 ? null : onTime / due;
}

/** The tile tone for an on-time share: good from 90%, warn from 70%, bad below. */
export function onTimeTone(rate: number | null): 'neutral' | 'good' | 'warn' | 'bad' {
  if (rate === null) return 'neutral';
  return rate >= 0.9 ? 'good' : rate >= 0.7 ? 'warn' : 'bad';
}

/** A supplier's order record: on-time share, open and late orders, and average delivery days. */
export function orderSummary(
  orders: readonly ErpRecord[],
  today: string,
): {
  readonly rate: number | null;
  readonly open: number;
  readonly late: number;
  readonly delivery: number | null;
} {
  const open = orders.filter((o) => OPEN_STATUSES.includes(str(o['status'])));
  return {
    rate: onTimeRate(orders),
    open: open.length,
    late: open.filter((o) => isLate(o, today)).length,
    delivery: averageDeliveryDays(orders),
  };
}

export interface MonthSpend {
  /** `YYYY-MM`. */
  readonly month: string;
  readonly total: number;
  readonly orders: number;
}

/**
 * Ordered value per month for the `count` months ending with `today`'s,
 * oldest first, in `spend.currency` (orders that cannot be put in it are left out).
 */
export function spendByMonth(
  orders: readonly ErpRecord[],
  today: string,
  count = 6,
  spend?: SpendCurrency,
): MonthSpend[] {
  const year = Number(today.slice(0, 4));
  const month = Number(today.slice(5, 7)) - 1;
  const months: string[] = [];
  for (let i = count - 1; i >= 0; i -= 1) {
    const d = new Date(Date.UTC(year, month - i, 1));
    months.push(`${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, '0')}`);
  }
  const index = new Map(months.map((m, i) => [m, i]));
  const rows = months.map((m) => ({ month: m, total: 0, orders: 0 }));
  for (const order of orders) {
    if (!SPENDING(str(order['status']))) continue;
    const key = (str(order['issued_at']) || str(order['created_at'])).slice(0, 7);
    const i = index.get(key);
    const total = orderTotalIn(order, spend);
    if (i === undefined || total === null) continue;
    rows[i]!.total += total;
    rows[i]!.orders += 1;
  }
  return rows;
}

export interface QuoteGroup {
  readonly rfqId: string;
  readonly quotes: readonly ErpRecord[];
  /** Id of the lowest total among the group's quotes. */
  readonly cheapestId: string;
}

/** Received quotations grouped by RFQ, cheapest first within a group. */
export function groupQuotes(quotes: readonly ErpRecord[], today?: string): QuoteGroup[] {
  const map = new Map<string, ErpRecord[]>();
  for (const quote of quotes) {
    const rfq = str(quote['rfq_id']);
    if (!rfq) continue;
    // A quote past its validity can no longer be taken up.
    const validUntil = isoDayOf(quote['valid_until']);
    if (today && validUntil && validUntil < today) continue;
    const list = map.get(rfq) ?? [];
    list.push(quote);
    map.set(rfq, list);
  }
  return [...map.entries()].map(([rfqId, list]) => {
    const sorted = [...list].sort((a, b) => num(a['total_amount']) - num(b['total_amount']));
    return { rfqId, quotes: sorted, cheapestId: str(sorted[0]?.id) };
  });
}

export type ContractState = 'draft' | 'upcoming' | 'active' | 'ending' | 'expired' | 'terminated';

/**
 * Where a supplier contract stands on `today`: an active contract within 60
 * days of its end is ending; past its end it has expired, whatever its stored
 * status says. `daysLeft` counts to the end date (negative once past).
 */
export function contractState(
  contract: ErpRecord,
  today: string,
): { state: ContractState; daysLeft: number | null } {
  const status = str(contract['status']);
  const end = str(contract['end_date']).slice(0, 10);
  const start = str(contract['start_date']).slice(0, 10);
  const daysLeft = end
    ? Math.round((Date.parse(`${end}T00:00:00Z`) - Date.parse(`${today}T00:00:00Z`)) / 86_400_000)
    : null;
  if (status === 'terminated') return { state: 'terminated', daysLeft };
  if (status === 'draft') return { state: 'draft', daysLeft };
  if (status === 'expired' || (daysLeft !== null && daysLeft < 0))
    return { state: 'expired', daysLeft };
  if (start && start > today) return { state: 'upcoming', daysLeft };
  if (daysLeft !== null && daysLeft <= 60) return { state: 'ending', daysLeft };
  return { state: 'active', daysLeft };
}

/** Contracts in force (active or ending) and the days until the soonest of them ends. */
export function contractSummary(
  states: readonly { readonly state: ContractState; readonly daysLeft: number | null }[],
): { readonly live: number; readonly nextEnd: number | undefined } {
  const live = states.filter((c) => c.state === 'active' || c.state === 'ending');
  const ends = live.map((c) => c.daysLeft).filter((d): d is number => d !== null);
  return { live: live.length, nextEnd: ends.length ? Math.min(...ends) : undefined };
}

/** Average days from issue to receipt over received orders that have both; null without any. */
export function averageDeliveryDays(orders: readonly ErpRecord[]): number | null {
  let sum = 0;
  let n = 0;
  for (const order of orders) {
    const issued = str(order['issued_at']).slice(0, 10);
    const received = localDayOf(order['received_at']) ?? '';
    if (!issued || !received) continue;
    const days =
      (Date.parse(`${received}T00:00:00Z`) - Date.parse(`${issued}T00:00:00Z`)) / 86_400_000;
    if (!Number.isFinite(days) || days < 0) continue;
    sum += days;
    n += 1;
  }
  return n === 0 ? null : sum / n;
}
