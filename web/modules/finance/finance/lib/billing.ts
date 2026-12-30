/**
 * The workspace's own LinearBits plan billing (`/api/v1/billing/*`): the
 * subscription and the invoices synced from the payment provider. Amounts
 * arrive in the currency's minor units (cents).
 */
import { currencyDecimals } from './bankStatement';

export interface BillingSubscription {
  readonly id?: string | undefined;
  readonly plan_code?: string | undefined;
  readonly status?: string | undefined;
  readonly quantity?: number | undefined;
  readonly cancel_at_period_end?: boolean | undefined;
  readonly current_period_start?: string | null | undefined;
  readonly current_period_end?: string | null | undefined;
  readonly canceled_at?: string | null | undefined;
  readonly trial_end?: string | null | undefined;
}

export interface BillingInvoice {
  readonly id: string;
  readonly created_at?: string | undefined;
  readonly stripe_invoice_id?: string | undefined;
  readonly status?: string | undefined;
  readonly currency?: string | undefined;
  readonly amount_due?: number | undefined;
  readonly amount_paid?: number | undefined;
  readonly amount_remaining?: number | undefined;
  readonly total?: number | undefined;
  readonly tax?: number | undefined;
  readonly hosted_invoice_url?: string | undefined;
  readonly invoice_pdf?: string | undefined;
  readonly period_start?: string | null | undefined;
  readonly period_end?: string | null | undefined;
  readonly due_date?: string | null | undefined;
  readonly paid_at?: string | null | undefined;
}

export interface BillingPlan {
  readonly code: string;
  readonly name: string;
  readonly currency?: string | undefined;
  readonly price_monthly_cents?: number | undefined;
  readonly price_yearly_cents?: number | undefined;
}

export interface BillingPaymentMethod {
  readonly type?: string | undefined;
  readonly card_brand?: string | undefined;
  readonly card_last4?: string | undefined;
  readonly card_exp_month?: number | undefined;
  readonly card_exp_year?: number | undefined;
  readonly is_default?: boolean | undefined;
}

/** A provider amount in minor units as a money value. */
export function fromMinor(amount: number | undefined, currency: string | undefined): number {
  const n = Number(amount);
  if (!Number.isFinite(n)) return 0;
  return n / 10 ** currencyDecimals(currency?.toUpperCase());
}

export function invoiceBalance(invoice: BillingInvoice): number | undefined {
  if (invoice.status !== 'open') return 0;
  if (invoice.amount_remaining !== undefined) return Math.max(0, invoice.amount_remaining);
  if (invoice.amount_due === undefined || invoice.amount_paid === undefined) return undefined;
  return Math.max(0, invoice.amount_due - invoice.amount_paid);
}

export interface BillingTotals {
  /** Per currency: what was paid. */
  readonly paid: ReadonlyMap<string, number>;
  /** Per currency: what is still due on open invoices. */
  readonly due: ReadonlyMap<string, number>;
  readonly paidCount: number;
  readonly openCount: number;
  readonly incomplete: boolean;
}

export function billingTotals(invoices: readonly BillingInvoice[]): BillingTotals {
  const paid = new Map<string, number>();
  const due = new Map<string, number>();
  let paidCount = 0;
  let openCount = 0;
  let incomplete = false;
  for (const invoice of invoices) {
    const currency = (invoice.currency ?? '').toUpperCase();
    const amountPaid = invoice.amount_paid ?? 0;
    if (amountPaid > 0) {
      paid.set(currency, (paid.get(currency) ?? 0) + amountPaid);
      paidCount += 1;
    }
    if (invoice.status === 'open') {
      openCount += 1;
      const remaining = invoiceBalance(invoice);
      if (remaining === undefined) incomplete = true;
      else due.set(currency, (due.get(currency) ?? 0) + remaining);
    }
  }
  for (const amounts of [paid, due]) {
    for (const [code, total] of amounts) amounts.set(code, fromMinor(total, code));
  }
  return { paid, due, paidCount, openCount, incomplete };
}

export type BillingTone = 'good' | 'warn' | 'bad' | 'default' | 'accent';

export function invoiceTone(status: string | undefined): BillingTone {
  switch (status) {
    case 'paid':
      return 'good';
    case 'open':
      return 'warn';
    case 'uncollectible':
    case 'void':
      return 'bad';
    default:
      return 'default';
  }
}

export function subscriptionTone(status: string | undefined): BillingTone {
  switch (status) {
    case 'active':
      return 'good';
    case 'trialing':
      return 'accent';
    case 'past_due':
    case 'unpaid':
    case 'incomplete':
      return 'warn';
    case 'canceled':
    case 'incomplete_expired':
      return 'bad';
    default:
      return 'default';
  }
}

/** An address the provider gave for an invoice, only when it is https. */
export function safeExternalUrl(url: string | undefined): string | null {
  if (!url) return null;
  try {
    const parsed = new URL(url);
    return parsed.protocol === 'https:' ? parsed.toString() : null;
  } catch {
    return null;
  }
}
