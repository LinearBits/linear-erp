import { currencyMinorUnits } from '@erp/kit/format';
import type { Deposit, OrderDeposits } from '@erp/kit/deposits';
import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { num, text } from './documents';

/** What a sales order's customer has paid of it, deposits included (`sales_orders.payment_status`). */
export const ORDER_PAYMENT_STATUSES: readonly ErpFieldOption[] = [
  { value: 'unpaid', label: 'Not paid', tone: 'neutral', selectable: false },
  { value: 'partially_paid', label: 'Partly paid', tone: 'warn', selectable: false },
  { value: 'paid', label: 'Paid', tone: 'good', selectable: false },
];

/** The deposit a quotation or an order asks for, never more than its total. */
export function askedDeposit(record: ErpRecord, currency: string | undefined): number {
  const digits = 10 ** currencyMinorUnits(text(record['currency']) || currency);
  const total = num(record['total']);
  const percent = num(record['deposit_percent']);
  const asked =
    percent > 0
      ? Math.round((total * percent * digits) / 100 + 1e-7) / digits
      : num(record['deposit_amount']);
  return Math.max(0, Math.min(asked, total));
}

export type AskKind = 'none' | 'percent' | 'amount';

export function askOf(record: ErpRecord): { readonly kind: AskKind; readonly value: string } {
  const percent = num(record['deposit_percent']);
  const amount = num(record['deposit_amount']);
  if (percent > 0) return { kind: 'percent', value: String(percent) };
  return amount > 0 ? { kind: 'amount', value: String(amount) } : { kind: 'none', value: '' };
}

/** The columns to save for what the form asks, or what is wrong with it. */
export function askPatch(
  kind: AskKind,
  value: string,
): Readonly<Record<string, number | null>> | string {
  if (kind === 'none') return { deposit_percent: null, deposit_amount: null };
  const typed = Number(value.trim());
  if (!value.trim() || !Number.isFinite(typed) || typed <= 0) return 'Enter more than zero.';
  if (kind === 'percent' && typed > 100) return 'At most 100 percent.';
  return kind === 'percent'
    ? { deposit_percent: typed, deposit_amount: null }
    : { deposit_percent: null, deposit_amount: typed };
}

/** The deposits that still count, newest last. */
export const liveDeposits = (order: OrderDeposits): readonly Deposit[] =>
  order.deposits.filter((deposit) => deposit.status !== 'voided');

/** What may be refunded or kept now: held, less refunds waiting for approval. */
export function releasable(order: OrderDeposits): number {
  const digits = 10 ** currencyMinorUnits(order.currency);
  return Math.max(0, Math.round((order.held - order.awaiting_refund) * digits) / digits);
}

/** Whether the document has anything to say about deposits. */
export const hasDeposits = (order: OrderDeposits): boolean =>
  order.can_take || order.asked > 0 || liveDeposits(order).length > 0;
