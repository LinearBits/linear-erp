import type { ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { SUBSCRIPTION_ACTIONS } from './actions';
import { BILLING_CYCLES } from './statuses';

/**
 * Subscription figures (linear-erp `domains/subscriptions` dashboard):
 * recurring revenue per month, renewals coming up, cancellations, and the
 * plans the money comes from. Contracted revenue includes overdue accounts;
 * the billing job holds their renewals while invoices remain overdue.
 */

const num = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

const day = (value: unknown): string =>
  typeof value === 'string' && /^\d{4}-\d{2}-\d{2}/.test(value) ? value.slice(0, 10) : '';

const CYCLE_MONTHS: Readonly<Record<string, number>> = { monthly: 1, quarterly: 3, annually: 12 };

/** A billing cycle in words ("Quarterly"); an unknown one shows as stored. */
export function cycleLabel(value: unknown): string {
  const cycle = String(value ?? '').trim();
  return BILLING_CYCLES.find((option) => option.value === cycle.toLowerCase())?.label ?? cycle;
}

/** What one subscription brings in per month. */
export function monthlyAmount(sub: ErpRecord): number {
  const months = CYCLE_MONTHS[String(sub['billing_cycle'] ?? 'monthly').toLowerCase()] ?? 1;
  return num(sub['amount']) / months;
}

const BILLING = new Set(['active', 'overdue']);

export function subscriptionCurrency(sub: ErpRecord, fallback: string | undefined) {
  return (
    String(sub['currency'] ?? '')
      .trim()
      .toUpperCase() || fallback
  );
}

export function subscriptionTotals(
  subs: readonly ErpRecord[],
  fallbackCurrency: string | undefined,
  amountOf: (sub: ErpRecord) => number = (sub) => num(sub['amount']),
): ReadonlyMap<string | undefined, number> {
  const totals = new Map<string | undefined, number>();
  for (const sub of subs) {
    const currency = subscriptionCurrency(sub, fallbackCurrency);
    totals.set(currency, (totals.get(currency) ?? 0) + amountOf(sub));
  }
  return totals;
}

export function recurringRevenue(subs: readonly ErpRecord[], fallbackCurrency: string | undefined) {
  return subscriptionTotals(
    subs.filter((sub) => BILLING.has(String(sub['status'] ?? '').toLowerCase())),
    fallbackCurrency,
    monthlyAmount,
  );
}

/**
 * Billing subscriptions whose next bill falls from `today` to `horizon`, and
 * those that could not be billed when they were due, soonest first.
 */
export function renewalsDue(
  subs: readonly ErpRecord[],
  today: string,
  horizon: string,
): readonly ErpRecord[] {
  return subs
    .filter((sub) => {
      const next = day(sub['next_billing_date']);
      return (
        String(sub['status'] ?? '').toLowerCase() === 'active' &&
        next <= horizon &&
        (next >= today || billingProblem(sub, today) !== '')
      );
    })
    .sort((a, b) => day(a['next_billing_date']).localeCompare(day(b['next_billing_date'])));
}

/** Cancelled from `from` on, by their cancellation date. */
export function cancelledSince(subs: readonly ErpRecord[], from: string): readonly ErpRecord[] {
  return subs.filter(
    (sub) =>
      String(sub['status'] ?? '').toLowerCase() === 'cancelled' && day(sub['cancelled_at']) >= from,
  );
}

/**
 * Cancellations over the window as a share of what could cancel: those that
 * still run plus those that left. Null with nothing either way.
 */
export function churnRate(cancelled: number, running: number): number | null {
  const base = cancelled + running;
  return base > 0 ? cancelled / base : null;
}

/** Recurring revenue and count per plan and currency. */
export function planMix(
  subs: readonly ErpRecord[],
  fallbackCurrency: string | undefined,
): readonly {
  readonly plan: string;
  readonly currency: string | undefined;
  readonly mrr: number;
  readonly count: number;
}[] {
  const out = new Map<
    string,
    { plan: string; currency: string | undefined; mrr: number; count: number }
  >();
  for (const sub of subs) {
    if (!BILLING.has(String(sub['status'] ?? '').toLowerCase())) continue;
    const plan = String(sub['plan_name'] ?? '').trim() || 'No plan';
    const currency = subscriptionCurrency(sub, fallbackCurrency);
    const key = JSON.stringify([plan, currency]);
    const entry = out.get(key) ?? { plan, currency, mrr: 0, count: 0 };
    entry.mrr += monthlyAmount(sub);
    entry.count += 1;
    out.set(key, entry);
  }
  return [...out.values()].sort(
    (a, b) => (a.currency ?? '').localeCompare(b.currency ?? '') || b.mrr - a.mrr,
  );
}

/**
 * The lifecycle steps among `ids` that a subscription's status allows and the
 * viewer may take (edit permission unless the step names its own).
 */
export function quickActions(
  row: ErpRecord,
  ids: readonly string[],
  can: (permission: string) => boolean,
): readonly ErpEntityAction[] {
  const status = String(row['status'] ?? '').toLowerCase();
  return SUBSCRIPTION_ACTIONS.filter(
    (action) =>
      ids.includes(action.id) &&
      (!action.from || action.from.includes(status)) &&
      can(action.permission ?? 'customer_subscriptions:edit'),
  );
}

const objectOf = (value: unknown): Record<string, unknown> =>
  value && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};

/**
 * Why the company's own dunning rule left a subscription as it is, whether it
 * starts again by itself, and what kept the customer from hearing about it.
 * Blank when no such rule did.
 */
export function dunningNote(sub: ErpRecord): string {
  const record = objectOf(objectOf(sub['raw_payload'])['dunning']);
  if (!record['status'] || record['status'] !== sub['status']) return '';
  const reason = String(record['reason'] ?? '')
    .replaceAll('_', ' ')
    .trim();
  return [
    reason && `${reason[0]!.toUpperCase()}${reason.slice(1)}${/[.!?]$/.test(reason) ? '' : '.'}`,
    record['resume_when_paid'] === true && 'It starts again once the customer has paid.',
    String(record['problem'] ?? '').trim(),
  ]
    .filter(Boolean)
    .join(' ');
}

/**
 * Why a subscription that is due was not billed. The nightly run keeps the
 * reason until it is billed; one paused by hand meanwhile is not due.
 */
export function billingProblem(sub: ErpRecord, today: string): string {
  const payload = objectOf(sub['raw_payload']);
  const problem = String(payload['billing_problem'] ?? '').trim();
  const status = String(sub['status'] ?? '').toLowerCase();
  const waits = BILLING.has(status) || objectOf(payload['dunning'])['status'] === status;
  return problem && waits && day(sub['next_billing_date']) <= today ? `Not billed. ${problem}` : '';
}

/** What there is to say about a subscription in a list. */
export function subscriptionNote(sub: ErpRecord, today: string): string {
  return [billingProblem(sub, today), dunningNote(sub)].filter(Boolean).join(' ');
}
