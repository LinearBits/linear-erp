/**
 * Books between the companies of one workspace (`getSisterCompanies` and the
 * functions beside it): which customer and supplier another company is, the
 * invoices whose two sides differ, and what one paid for the other.
 */
import type { SisterDocumentState, SisterPaper } from '@erp/components/SisterDocument';
import { isIsoDay } from '@erp/kit/days';
import { amountMinor } from '@erp/kit/refundCredit';
import { countOf, currencyMinorUnits } from '@erp/kit/format';
import { LEDGER_CACHES } from './ledgerCaches';

export interface SisterBalance {
  readonly currency: string;
  readonly amount: number;
}

export interface SisterCompany {
  /** False: the viewer has no role in it, and only sees the customer or supplier it is here. */
  readonly known: boolean;
  readonly company_id?: string | undefined;
  readonly name?: string | undefined;
  readonly currency?: string | undefined;
  readonly customer_id: string;
  readonly customer_name: string;
  readonly supplier_id: string;
  readonly supplier_name: string;
  readonly customer_there: boolean;
  readonly supplier_there: boolean;
  readonly can_pay: boolean;
  readonly owed_to_us: readonly SisterBalance[];
  readonly owed_by_us: readonly SisterBalance[];
}

export interface SisterDocumentRow {
  readonly state: SisterDocumentState;
  /** `out` for an invoice this company issued, `in` for one issued to it. */
  readonly direction: 'out' | 'in';
  readonly company_id: string;
  readonly name: string;
  readonly invoice: SisterPaper | null;
  readonly bill: SisterPaper | null;
}

export interface SisterDocuments {
  readonly rows: readonly SisterDocumentRow[];
  readonly more: boolean;
  readonly unreadable: number;
}

export type SisterPaymentKind = 'bill' | 'expense' | 'advance' | 'repayment';

export interface SisterPayment {
  readonly id: string;
  readonly number: string;
  readonly paid: boolean;
  readonly kind: SisterPaymentKind;
  readonly status: 'posted' | 'voided';
  readonly date: string;
  readonly amount: number;
  readonly currency: string;
  readonly journal_id: string;
  readonly account: string;
  readonly bill_id?: string | undefined;
  readonly bill_number?: string | undefined;
  readonly known: boolean;
  readonly name?: string | undefined;
  readonly reference?: string | undefined;
  readonly notes?: string | undefined;
  readonly void_reason?: string | undefined;
  readonly can_void: boolean;
}

export interface SisterPayments {
  readonly items: readonly SisterPayment[];
  readonly more: boolean;
}

export interface SisterAccountChoice {
  readonly id: string;
  readonly code: string;
  readonly name: string;
}

export interface SisterPaymentChoices {
  readonly currency: string;
  readonly bills: readonly {
    readonly id: string;
    readonly number: string;
    readonly supplier: string;
    readonly due_on: string;
    readonly currency: string;
    readonly balance: number;
  }[];
  readonly expenses: readonly SisterAccountChoice[];
  readonly money_accounts: readonly SisterAccountChoice[];
  readonly owed_by_us: readonly SisterBalance[];
}

export const SISTER_COMPANIES_KEY = 'fn:getSisterCompanies:all';

/** What a payment between companies, or taking it back, changes. */
export const SISTER_PAYMENT_CACHES = [
  'fn:getSister',
  'fn:getConsolidatedStatements:',
  'entity:Payment:',
  'entity:Invoice:',
  ...LEDGER_CACHES,
] as const;

export const PAYMENT_KINDS: readonly {
  readonly value: SisterPaymentKind;
  readonly label: string;
}[] = [
  { value: 'bill', label: 'Paid a bill of theirs' },
  { value: 'expense', label: 'Paid an expense of theirs' },
  { value: 'advance', label: 'Sent them money' },
  { value: 'repayment', label: 'Paid them back' },
];

/** What a recorded payment was, as the open company sees it. */
export function paymentWords(payment: SisterPayment): string {
  const other = payment.known && payment.name ? payment.name : 'another company';
  switch (payment.kind) {
    case 'bill':
      return payment.paid ? `Paid a bill of ${other}` : `${sentence(other)} paid your bill`;
    case 'expense':
      return payment.paid ? `Paid an expense of ${other}` : `${sentence(other)} paid your expense`;
    case 'advance':
      return payment.paid ? `Sent money to ${other}` : `${sentence(other)} sent you money`;
    default:
      return payment.paid ? `Paid ${other} back` : `${sentence(other)} paid you back`;
  }
}

const sentence = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

export interface SisterPaymentDraft {
  readonly company: string;
  readonly kind: SisterPaymentKind;
  readonly account: string;
  readonly bill: string;
  readonly partnerAccount: string;
  readonly currency: string;
  readonly amount: string;
  readonly date: string;
  readonly reference: string;
  readonly notes: string;
}

export type SisterPaymentField = keyof SisterPaymentDraft;
export type SisterPaymentProblem = {
  readonly field: SisterPaymentField;
  readonly error: string;
};

/** The payment the form asks for, or the first field to fix. */
export function buildSisterPayment(
  draft: SisterPaymentDraft,
  choices: SisterPaymentChoices | undefined,
  base: string,
  today: string,
): { readonly payload: Record<string, unknown> } | SisterPaymentProblem {
  if (!draft.company) return { field: 'company', error: 'Choose the company.' };
  const bill = choices?.bills.find((b) => b.id === draft.bill);
  if (draft.kind === 'bill' && !bill) return { field: 'bill', error: 'Choose the bill you paid.' };
  const destinations = draft.kind === 'expense' ? choices?.expenses : choices?.money_accounts;
  if (
    draft.kind !== 'bill' &&
    !destinations?.some((account) => account.id === draft.partnerAccount)
  ) {
    return {
      field: 'partnerAccount',
      error:
        draft.kind === 'expense'
          ? 'Choose what the expense was for.'
          : 'Choose the account the money arrives in.',
    };
  }
  if (!draft.account) return { field: 'account', error: 'Choose the account the money leaves.' };
  const currency = draft.kind === 'bill' && bill ? bill.currency : draft.currency || base;
  const decimals = currencyMinorUnits(currency);
  const minor = amountMinor(draft.amount, decimals);
  if (!minor) {
    return {
      field: 'amount',
      error:
        decimals > 0
          ? `Enter an amount above zero with at most ${countOf(decimals, 'decimal place')}.`
          : 'Enter a whole amount above zero.',
    };
  }
  const amount = minor / 10 ** decimals;
  if (bill && draft.kind === 'bill' && amount > bill.balance) {
    return { field: 'amount', error: 'That is more than is open on the bill.' };
  }
  if (draft.kind === 'repayment') {
    const owed = choices?.owed_by_us.find((b) => b.currency === currency)?.amount ?? 0;
    if (amount > owed) return { field: 'amount', error: 'That is more than you owe them.' };
  }
  if (!isIsoDay(draft.date)) {
    return { field: 'date', error: 'Enter the day the money was paid.' };
  }
  if (draft.date > today) return { field: 'date', error: 'The date is in the future.' };
  return {
    payload: {
      company_id: draft.company,
      kind: draft.kind,
      account_id: draft.account,
      amount,
      currency,
      date: draft.date,
      ...(draft.kind === 'bill'
        ? { bill_id: draft.bill }
        : { partner_account_id: draft.partnerAccount }),
      ...(draft.reference.trim() ? { reference: draft.reference.trim() } : {}),
      ...(draft.notes.trim() ? { notes: draft.notes.trim() } : {}),
    },
  };
}
