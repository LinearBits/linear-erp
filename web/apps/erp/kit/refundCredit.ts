/**
 * Refunds of a credit balance (finance `getRefundableCredit`, `refundCredit`):
 * a customer's credit paid back to them, or what a supplier owes paid back by
 * them. The credit is issued credit notes not yet used and payments not yet
 * applied; a refund uses them oldest first.
 */
import { countOf } from './format';

/** `receivable`: a customer's credit. `payable`: what a supplier owes back. */
export type RefundSide = 'receivable' | 'payable';

/** One open credit: a credit note, or the unapplied part of a payment. */
export interface RefundableSource {
  readonly kind: 'credit_note' | 'payment' | string;
  readonly id: string;
  readonly number?: string;
  readonly date?: string;
  readonly available: number;
}

/** The credit open in one currency, its sources oldest first. */
export interface RefundableCurrency {
  readonly currency: string;
  readonly available: number;
  readonly sources?: readonly RefundableSource[];
  /** What the party's refunds waiting for approval add up to; approving them uses this credit. */
  readonly awaiting_approval?: number;
}

/** A party's refundable credit by currency, the company currency first. */
export interface RefundableCredit {
  readonly side?: RefundSide;
  readonly party_id?: string;
  readonly base_currency?: string;
  readonly currencies?: readonly RefundableCurrency[];
}

/** The currencies with credit left to refund. */
export function refundableCurrencies(
  credit: RefundableCredit | null | undefined,
): RefundableCurrency[] {
  const list = Array.isArray(credit?.currencies) ? credit.currencies : [];
  return list.filter((c) => typeof c?.currency === 'string' && Number(c.available) > 0);
}

/** Whether the party has any credit to refund. */
export function hasRefundableCredit(credit: RefundableCredit | null | undefined): boolean {
  return refundableCurrencies(credit).length > 0;
}

export type RefundField = 'amount' | 'accountId' | 'date';

export interface RefundForm {
  readonly amount: string;
  readonly accountId: string;
  readonly date: string;
  readonly reference: string;
  readonly notes: string;
}

export interface RefundPayload {
  readonly side: RefundSide;
  readonly party_id: string;
  readonly amount: number;
  readonly currency: string;
  readonly payment_account_id: string;
  readonly date: string;
  readonly reference?: string;
  readonly notes?: string;
}

/** An amount typed in a currency as whole minor units; null when it is not one. */
export function amountMinor(value: string, decimals: number): number | null {
  const match = /^(\d+)(?:\.(\d+))?$/.exec(value.trim().replace(/,/g, ''));
  if (!match || (match[2] ?? '').length > decimals) return null;
  const minor =
    Number(match[1]) * 10 ** decimals + Number((match[2] ?? '').padEnd(decimals, '0') || 0);
  return Number.isSafeInteger(minor) ? minor : null;
}

/**
 * The credit of `credit` that existed on `day`: a refund pays back only
 * credits dated on or before it (the server refuses the rest).
 */
export function creditOn(credit: RefundableCurrency, day: string): RefundableCurrency {
  if (!credit.sources) return credit;
  const sources = credit.sources.filter((source) => !source.date || source.date <= day);
  const available = sources.reduce((sum, source) => sum + Number(source.available || 0), 0);
  return { ...credit, sources, available };
}

/** The day the earliest of `credit`'s sources dates from, if they say. */
function firstCreditDay(credit: RefundableCurrency): string | null {
  const days = (credit.sources ?? []).map((source) => source.date ?? '').filter(Boolean);
  return days.length ? days.reduce((a, b) => (a < b ? a : b)) : null;
}

/**
 * The refund the form asks for, or the first field to fix. The amount is in
 * the credit's currency and at most what is open in it; the date is not
 * after today, nor before the credit it pays back.
 */
export function buildRefundPayload(
  side: RefundSide,
  partyId: string,
  credit: RefundableCurrency,
  form: RefundForm,
  today: string,
  decimals: number,
): { readonly payload: RefundPayload } | { readonly error: string; readonly field: RefundField } {
  const minor = amountMinor(form.amount, decimals);
  if (minor === null || minor <= 0)
    return {
      field: 'amount',
      error:
        decimals > 0
          ? `Enter an amount above zero with at most ${countOf(decimals, 'decimal place')}.`
          : 'Enter a whole amount above zero.',
    };
  const available = Math.round(credit.available * 10 ** decimals);
  if (minor > available)
    return {
      field: 'amount',
      error:
        side === 'payable'
          ? 'The amount is more than the supplier owes back. Lower it.'
          : 'The amount is more than the customer’s credit. Lower it.',
    };
  if (!form.accountId.trim())
    return {
      field: 'accountId',
      error:
        side === 'payable'
          ? 'Choose the cash or bank account the money came into.'
          : 'Choose the cash or bank account the money is paid from.',
    };
  if (!/^\d{4}-\d{2}-\d{2}$/.test(form.date) || Number.isNaN(Date.parse(form.date)))
    return { field: 'date', error: 'Enter the refund date.' };
  if (form.date > today)
    return { field: 'date', error: 'The refund date is after today. Use today or an earlier day.' };
  const first = firstCreditDay(credit);
  if (first && form.date < first)
    return {
      field: 'date',
      error: `The credit dates from ${first}. Date the refund on or after it.`,
    };
  if (minor > Math.round(creditOn(credit, form.date).available * 10 ** decimals))
    return {
      field: 'date',
      error:
        'Part of this credit dates from after the refund date. Date the refund later or lower the amount.',
    };
  const reference = form.reference.trim();
  const notes = form.notes.trim();
  return {
    payload: {
      side,
      party_id: partyId,
      amount: minor / 10 ** decimals,
      currency: credit.currency,
      payment_account_id: form.accountId.trim(),
      date: form.date,
      ...(reference ? { reference } : {}),
      ...(notes ? { notes } : {}),
    },
  };
}

/** What a refund of `amount` takes from each credit, oldest first. */
export function refundPlan(
  sources: readonly RefundableSource[] | undefined,
  amount: number,
  decimals: number,
): { readonly source: RefundableSource; readonly take: number }[] {
  const scale = 10 ** decimals;
  let left = Math.max(0, Math.round(amount * scale));
  const out: { source: RefundableSource; take: number }[] = [];
  for (const source of sources ?? []) {
    if (left <= 0) break;
    const open = Math.round(Number(source.available) * scale);
    if (!(open > 0)) continue;
    const take = Math.min(left, open);
    out.push({ source, take: take / scale });
    left -= take;
  }
  return out;
}
