/**
 * What a filed tax return owes: filing moves its tax to the account of tax
 * due (`submitTaxReport`), and payments or a refund clear it
 * (`payTaxReturn`). The return keeps its filing status; whether it is paid is
 * read from its amounts.
 */
import type { TaxReturn } from './taxFiling';

/** A return with `amount_due`: output less input tax it declares, below zero a refund; empty on one filed before payments were tracked. */
export type TaxDueReturn = TaxReturn;

export const TAX_DUE_FIELDS = [
  'id',
  'report_code',
  'report_type',
  'period_start',
  'period_end',
  'net_tax',
  'status',
  'amount_due',
  'amount_paid',
  'due_date',
  'submitted_at',
] as const;

export type TaxDueState =
  | 'due'
  | 'overdue'
  | 'part-paid'
  | 'paid'
  | 'refund-due'
  | 'refunded'
  | 'nothing';

export const TAX_DUE_LABELS: Readonly<Record<TaxDueState, string>> = {
  due: 'To pay',
  overdue: 'Overdue',
  'part-paid': 'Part paid',
  paid: 'Paid',
  'refund-due': 'Refund due',
  refunded: 'Refunded',
  nothing: 'Nothing due',
};

export const TAX_DUE_TONES: Readonly<
  Record<TaxDueState, 'default' | 'good' | 'warn' | 'bad' | 'accent'>
> = {
  due: 'warn',
  overdue: 'bad',
  'part-paid': 'warn',
  paid: 'good',
  'refund-due': 'accent',
  refunded: 'good',
  nothing: 'default',
};

export interface TaxDue {
  readonly state: TaxDueState;
  /** What is left to pay, or to be refunded; never below zero. */
  readonly outstanding: number;
  /** The tax authority owes the company, not the other way round. */
  readonly refund: boolean;
}

const amount = (value: unknown): number => {
  const n = Number(value ?? 0);
  return Number.isFinite(n) ? n : 0;
};

/** What a return owes on `today`, or null for one with nothing booked: a draft, or one filed before payments were tracked. */
export function taxDue(r: TaxDueReturn, today: string): TaxDue | null {
  if (!r.submitted_at || r.amount_due === null || r.amount_due === undefined) return null;
  const due = amount(r.amount_due);
  const paid = amount(r.amount_paid);
  const refund = due < 0;
  const outstanding = Math.max(0, Math.round((Math.abs(due) - paid) * 10_000) / 10_000);
  const dueDate = (r.due_date ?? '').slice(0, 10);
  const state: TaxDueState =
    due === 0
      ? 'nothing'
      : outstanding === 0
        ? refund
          ? 'refunded'
          : 'paid'
        : refund
          ? 'refund-due'
          : dueDate !== '' && dueDate < today
            ? 'overdue'
            : paid > 0
              ? 'part-paid'
              : 'due';
  return { state, outstanding, refund };
}

export interface TaxDueRow {
  readonly taxReturn: TaxDueReturn;
  readonly due: TaxDue;
}

/** The filed returns with money still to move, the earliest due date first, then the oldest period. */
export function taxDueRows(returns: readonly TaxDueReturn[], today: string): TaxDueRow[] {
  const rows: TaxDueRow[] = [];
  for (const taxReturn of returns) {
    const due = taxDue(taxReturn, today);
    if (due && due.outstanding > 0) rows.push({ taxReturn, due });
  }
  const order = (row: TaxDueRow) =>
    `${row.taxReturn.due_date?.slice(0, 10) || '9999-12-31'} ${row.taxReturn.period_end ?? ''}`;
  return rows.sort((a, b) => order(a).localeCompare(order(b)));
}

/** Tax still to pay over the rows, and how many are past their due date. */
export function taxDueTotals(rows: readonly TaxDueRow[]): {
  readonly toPay: number;
  readonly toReceive: number;
  readonly overdue: number;
} {
  let toPay = 0;
  let toReceive = 0;
  let overdue = 0;
  for (const { due } of rows) {
    if (due.refund) toReceive += due.outstanding;
    else toPay += due.outstanding;
    if (due.state === 'overdue') overdue += 1;
  }
  return { toPay, toReceive, overdue };
}

export interface TaxPaymentDraft {
  readonly amount: string;
  readonly accountId: string;
  readonly date: string;
  readonly reference: string;
}

export type TaxPaymentField = keyof TaxPaymentDraft;

/** The `payTaxReturn` payload of a typed payment, or the first field to fix. */
export function buildTaxPayment(
  id: string,
  due: TaxDue,
  draft: TaxPaymentDraft,
  today: string,
  decimals: number,
):
  | { readonly payload: Readonly<Record<string, string | number>> }
  | { readonly field: TaxPaymentField; readonly error: string } {
  const typed = draft.amount.trim();
  const value = Number(typed);
  if (!/^\d+(\.\d+)?$/.test(typed) || !(value > 0)) {
    return { field: 'amount', error: 'Enter an amount above zero.' };
  }
  if ((typed.split('.')[1] ?? '').replace(/0+$/, '').length > decimals) {
    return {
      field: 'amount',
      error:
        decimals === 0
          ? 'Enter a whole amount.'
          : `Use at most ${decimals} digits after the point.`,
    };
  }
  if (value > due.outstanding) {
    return { field: 'amount', error: 'This is more than is left on the return.' };
  }
  if (!draft.accountId) return { field: 'accountId', error: 'Choose the account.' };
  if (!/^\d{4}-\d{2}-\d{2}$/.test(draft.date)) return { field: 'date', error: 'Enter the date.' };
  if (draft.date > today) return { field: 'date', error: 'The date is in the future.' };
  if (!draft.reference.trim()) {
    return { field: 'reference', error: 'Enter the payment reference.' };
  }
  return {
    payload: {
      id,
      amount: value,
      payment_account_id: draft.accountId,
      payment_date: draft.date,
      reference: draft.reference.trim(),
    },
  };
}
