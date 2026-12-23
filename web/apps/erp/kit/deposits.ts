/**
 * Money a customer pays ahead for a sales order or an accepted quotation
 * (sales `getOrderDeposits`, `takeOrderDeposit`): held for that document and no
 * other, used by its invoices as they are issued, refunded or kept otherwise.
 */
import { formatMoney } from './format';
import { amountMinor } from './refundCredit';

export type DepositDocument = 'order' | 'quotation';

export interface DepositUse {
  readonly id: string;
  readonly kind: 'applied' | 'refunded' | 'kept' | string;
  readonly amount: number;
  readonly day: string;
  readonly invoice_id?: string;
  readonly invoice_number?: string;
  readonly refund_id?: string;
  readonly refund_number?: string;
  readonly account_name?: string;
  readonly reason?: string;
}

export interface Deposit {
  readonly id: string;
  readonly number: string;
  readonly status: 'held' | 'used' | 'voided' | string;
  readonly paid_on: string;
  readonly payment_method: string;
  readonly reference?: string;
  readonly amount: number;
  readonly held: number;
  readonly uses: readonly DepositUse[];
}

/** What a sales order or a quotation asks for and holds ahead of its invoices. */
export interface OrderDeposits {
  readonly sales_order_id?: string;
  readonly quotation_id?: string;
  readonly number: string;
  readonly status: string;
  readonly customer_id: string;
  readonly customer_name: string;
  readonly currency: string;
  readonly total: number;
  readonly invoiced: number;
  readonly paid: number;
  readonly held: number;
  readonly awaiting_refund: number;
  readonly left_to_pay: number;
  readonly asked: number;
  readonly asked_percent?: number;
  readonly asked_left: number;
  readonly can_take: boolean;
  readonly take_refusal?: string;
  readonly deposits: readonly Deposit[];
  /** What was agreed when the goods were set aside at a till; absent for an ordinary order. */
  readonly layaway?: Layaway;
}

/** Goods set aside at a till until they are paid for (`createLayaway`). */
export interface Layaway {
  readonly state: 'open' | 'collected' | 'cancelled' | string;
  /** The last day to pay and collect (YYYY-MM-DD). */
  readonly collect_by: string;
  readonly late: boolean;
  /** The share of what was paid that stays with the shop if it is cancelled. */
  readonly keep_percent: number;
  readonly cancel_reason?: string;
}

/** The part of a deposit call that names its document. */
export function depositDocument(document: DepositDocument, id: string): Record<string, string> {
  return document === 'order' ? { sales_order_id: id } : { quotation_id: id };
}

export const depositsKey = (document: DepositDocument, id: string) =>
  `sales:deposits:${document}:${id}`;

/** What taking, returning or keeping a deposit changes. */
export const DEPOSIT_INVALIDATES = [
  'sales:',
  'pos:',
  'finance:',
  'customers:',
  'fn:',
  'entity:SalesOrder:',
  'entity:Quotation:',
  'entity:Payment:',
  'entity:Invoice:',
  'entity:Customer:',
  'entity:ApprovalWorkflow:',
  'entity:JournalEntry:',
  'entity:TransactionLedger:',
] as const;

/** The ways money for a deposit comes in at the office. */
export const DEPOSIT_METHODS = [
  { value: 'bank_transfer', label: 'Bank transfer' },
  { value: 'cash', label: 'Cash' },
  { value: 'card', label: 'Card' },
  { value: 'check', label: 'Check' },
  { value: 'mobile_payment', label: 'Mobile payment' },
] as const;

export function depositMethodLabel(method: string): string {
  return (
    DEPOSIT_METHODS.find((option) => option.value === method)?.label ??
    (method.charAt(0).toUpperCase() + method.slice(1)).replace(/_/g, ' ')
  );
}

export interface DepositForm {
  readonly amount: string;
  readonly method: string;
  readonly accountId: string;
  readonly date: string;
  readonly reference: string;
}

export type DepositField = 'amount' | 'date';

/** What to put in the amount first: the rest of what was asked, else nothing. */
export function startingDeposit(order: OrderDeposits, decimals: number): string {
  return order.asked_left > 0 ? order.asked_left.toFixed(decimals) : '';
}

/** The amount typed, or what is wrong with it. `most` is the most it may be. */
export function depositAmount(
  typed: string,
  most: number,
  currency: string,
  decimals: number,
): { readonly amount: number } | { readonly error: string } {
  const minor = amountMinor(typed, decimals);
  if (minor === null || minor <= 0)
    return {
      error:
        decimals > 0
          ? `Enter an amount above zero with at most ${decimals} decimal places.`
          : 'Enter a whole amount above zero.',
    };
  if (minor > Math.round(most * 10 ** decimals))
    return { error: `At most ${formatMoney(most, currency)}.` };
  return { amount: minor / 10 ** decimals };
}

/** The deposit the form describes, or the first field to fix. */
export function buildDeposit(
  document: DepositDocument,
  id: string,
  order: OrderDeposits,
  form: DepositForm,
  today: string,
  decimals: number,
):
  | { readonly payload: Readonly<Record<string, unknown>> & { readonly amount: number } }
  | { readonly field: DepositField; readonly error: string } {
  const amount = depositAmount(form.amount, order.left_to_pay, order.currency, decimals);
  if ('error' in amount) return { field: 'amount', error: amount.error };
  if (!/^\d{4}-\d{2}-\d{2}$/.test(form.date) || Number.isNaN(Date.parse(form.date)))
    return { field: 'date', error: 'Enter the day the money came in.' };
  if (form.date > today)
    return { field: 'date', error: 'That day is after today. Use today or an earlier day.' };
  const reference = form.reference.trim();
  return {
    payload: {
      ...depositDocument(document, id),
      amount: amount.amount,
      payment_method: form.method,
      paid_on: form.date,
      ...(form.accountId ? { payment_account_id: form.accountId } : {}),
      ...(reference ? { reference } : {}),
    },
  };
}

/** What became of a deposit, in a few words each. */
export function depositUseText(use: DepositUse, currency: string): string {
  const amount = formatMoney(use.amount, currency);
  if (use.kind === 'applied')
    return `${amount} used on ${use.invoice_number ? `invoice ${use.invoice_number}` : 'an invoice'}`;
  if (use.kind === 'refunded') return `${amount} refunded`;
  return [`${amount} kept`, use.reason].filter(Boolean).join(': ');
}
