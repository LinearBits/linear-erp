import { inputValueOf, type ErpEntityField } from '@erp/kit/entity';
import { isIsoDay } from '@erp/kit/days';
import { currencyMinorUnits } from '@erp/kit/format';
import { amountMinor } from '@erp/kit/refundCredit';
import { PAYMENT_METHODS } from './paymentOptions';

export type Mode = 'record' | 'deposit' | 'allocate' | 'credit-note';
export type Kind = 'receipt' | 'disbursement';

export const MODE_VALUES: readonly Mode[] = ['record', 'deposit', 'allocate', 'credit-note'];

export const MODES: readonly { readonly value: Mode; readonly label: string }[] = [
  { value: 'record', label: 'Record payment' },
  { value: 'deposit', label: 'Deposit on an order' },
  { value: 'allocate', label: 'Allocate existing payment' },
  { value: 'credit-note', label: 'Apply credit note' },
];

export const PAYMENT_REF: ErpEntityField = {
  key: 'payment_id',
  label: 'Payment',
  type: 'ref',
  refEntity: 'Payment',
  required: true,
};
export const INVOICE_REF: ErpEntityField = {
  key: 'invoice_id',
  label: 'Invoice',
  type: 'ref',
  refEntity: 'Invoice',
  required: true,
};
export const CREDIT_NOTE_REF: ErpEntityField = {
  key: 'credit_note_id',
  label: 'Credit note',
  type: 'ref',
  refEntity: 'Invoice',
  required: true,
};
export const ALLOC_AMOUNT: ErpEntityField = {
  key: 'alloc_amount',
  label: 'Amount',
  type: 'money',
  hint: 'Leave it blank to apply everything still open.',
};

export const KINDS: readonly { readonly value: Kind; readonly label: string }[] = [
  { value: 'receipt', label: 'Money in from a customer' },
  { value: 'disbursement', label: 'Money out to a supplier' },
];

export const PAID_AT: ErpEntityField = {
  key: 'paid_at',
  label: 'Date',
  type: 'datetime',
  required: true,
};
export const AMOUNT: ErpEntityField = {
  key: 'amount',
  label: 'Amount',
  type: 'money',
  required: true,
};
export const METHOD: ErpEntityField = {
  key: 'payment_method',
  label: 'Method',
  type: 'enum',
  required: true,
  options: PAYMENT_METHODS,
};
/** The cheque or transfer number, kept as the payment's own reference. */
export const REFERENCE: ErpEntityField = {
  key: 'reference_number',
  label: 'Check or transfer number',
  type: 'text',
  hint: 'Optional. Helps find the payment on the bank statement.',
};
export const STATUS: ErpEntityField = {
  key: 'status',
  label: 'Status',
  type: 'enum',
  required: true,
  options: [
    { value: 'completed', label: 'Completed: post it now' },
    { value: 'pending', label: 'Pending: post it when marked completed' },
  ],
};

export function partyField(kind: Kind): ErpEntityField {
  return kind === 'receipt'
    ? { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer' }
    : { key: 'supplier_id', label: 'Supplier', type: 'ref', refEntity: 'Vendor' };
}

/** The money account a payment moves; without one it is the usual account of its method. */
export function accountField(kind: Kind): ErpEntityField {
  return {
    key: 'payment_account_id',
    label: kind === 'receipt' ? 'Paid into' : 'Paid from',
    type: 'ref',
    refEntity: 'Account',
    hint: 'Choose one when you have more than one bank account, safe or card.',
  };
}

export function documentField(kind: Kind): ErpEntityField {
  return {
    key: 'reference_id',
    label: kind === 'receipt' ? 'Invoice it pays' : 'Bill it pays',
    type: 'ref',
    refEntity: 'Invoice',
    hint:
      kind === 'receipt'
        ? 'Optional. The rest settles the customer’s other open invoices, oldest first.'
        : 'Optional. Without a bill the payment stays on the supplier’s account.',
  };
}

export type Draft = Readonly<Record<string, string>>;

export function initialPaymentDrafts(params: URLSearchParams): {
  readonly record: Draft;
  readonly alloc: Draft;
} {
  const linkedKind = params.get('kind') === 'disbursement' ? 'disbursement' : 'receipt';
  const party = params.get('party') ?? '';
  const amount = Number(params.get('amount'));
  const day = params.get('date');
  return {
    record: {
      paid_at: day
        ? isIsoDay(day)
          ? `${day}T12:00`
          : ''
        : inputValueOf(PAID_AT, new Date().toISOString()),
      amount: Number.isFinite(amount) && amount > 0 ? String(amount) : '',
      payment_method: params.get('method') || 'cash',
      payment_account_id: params.get('account') ?? '',
      reference_number: params.get('reference') ?? '',
      status: 'completed',
      customer_id: linkedKind === 'receipt' ? party : '',
      supplier_id: linkedKind === 'disbursement' ? party : '',
      reference_id: params.get('invoice') ?? '',
    },
    alloc: {
      payment_id: params.get('payment') ?? '',
      credit_note_id: params.get('creditNote') ?? '',
      invoice_id: params.get('invoice') ?? '',
      alloc_amount: '',
    },
  };
}

export function paymentAmount(text: string, currency: string | undefined): number | null {
  const value = text.trim();
  if (!/^\d+(?:\.\d+)?$/.test(value)) return null;
  if (!currency) return Number.isFinite(Number(value)) && Number(value) > 0 ? Number(value) : null;
  const digits = currencyMinorUnits(currency);
  const minor = amountMinor(value.replace(/(\.\d*?)0+$/, '$1').replace(/\.$/, ''), digits);
  return minor ? minor / 10 ** digits : null;
}

export function sameDraft(a: Draft, b: Draft): boolean {
  const keys = new Set([...Object.keys(a), ...Object.keys(b)]);
  return [...keys].every((key) => (a[key] ?? '').trim() === (b[key] ?? '').trim());
}
