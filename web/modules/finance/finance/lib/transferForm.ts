/** The "Transfer money" form: what it asks for and the `transferFunds` request it makes. */
import { currencyMinorUnits, countOf } from '@erp/kit/format';
import { amountMinor } from '@erp/kit/refundCredit';

export interface TransferDraft {
  readonly from: string;
  readonly to: string;
  readonly amount: string;
  readonly received: string;
  readonly fee: string;
  readonly date: string;
  readonly reference: string;
  readonly notes: string;
}

export type TransferField = keyof TransferDraft;

export interface TransferCurrencies {
  readonly from: string;
  readonly to: string;
}

export interface TransferPayload {
  readonly from_account_id: string;
  readonly to_account_id: string;
  readonly amount: number;
  readonly currency: string;
  readonly received_currency: string;
  readonly received_amount?: number;
  readonly fee_amount?: number;
  readonly date: string;
  readonly reference?: string;
  readonly notes?: string;
}

export type TransferProblem = { readonly field: TransferField; readonly error: string };

function amountOf(text: string, currency: string): number | null {
  const decimals = currencyMinorUnits(currency);
  const minor = amountMinor(text, decimals);
  return minor === null ? null : minor / 10 ** decimals;
}

const wholeAmount = (currency: string) => {
  const decimals = currencyMinorUnits(currency);
  return decimals > 0
    ? `Enter an amount above zero with at most ${countOf(decimals, 'decimal place')}.`
    : 'Enter a whole amount above zero.';
};

/** The transfer the form asks for, or the first field to fix. */
export function buildTransfer(
  draft: TransferDraft,
  currencies: TransferCurrencies,
  today: string,
): { readonly payload: TransferPayload } | TransferProblem {
  if (!draft.from) return { field: 'from', error: 'Choose the account the money leaves.' };
  if (!draft.to) return { field: 'to', error: 'Choose the account the money goes into.' };
  if (draft.from === draft.to) return { field: 'to', error: 'Choose two different accounts.' };
  const amount = amountOf(draft.amount, currencies.from);
  if (!amount) return { field: 'amount', error: wholeAmount(currencies.from) };
  const converts = currencies.from !== currencies.to;
  const received = converts ? amountOf(draft.received, currencies.to) : null;
  if (converts && !received) return { field: 'received', error: wholeAmount(currencies.to) };
  const fee = draft.fee.trim() ? amountOf(draft.fee, currencies.from) : 0;
  if (fee === null) {
    return { field: 'fee', error: 'Enter the fee as an amount, or leave it blank.' };
  }
  if (!/^\d{4}-\d{2}-\d{2}$/.test(draft.date)) {
    return { field: 'date', error: 'Enter the day the money moved.' };
  }
  if (draft.date > today) return { field: 'date', error: 'The date is in the future.' };
  return {
    payload: {
      from_account_id: draft.from,
      to_account_id: draft.to,
      amount,
      currency: currencies.from,
      received_currency: currencies.to,
      ...(received ? { received_amount: received } : {}),
      ...(fee ? { fee_amount: fee } : {}),
      date: draft.date,
      ...(draft.reference.trim() ? { reference: draft.reference.trim() } : {}),
      ...(draft.notes.trim() ? { notes: draft.notes.trim() } : {}),
    },
  };
}

/** What leaves one account and what arrives in the other, once both can be read. */
export function transferTotals(
  draft: TransferDraft,
  currencies: TransferCurrencies,
): { readonly leaves: number; readonly arrives: number } | null {
  const amount = amountOf(draft.amount, currencies.from);
  const fee = draft.fee.trim() ? amountOf(draft.fee, currencies.from) : 0;
  const arrives =
    currencies.from === currencies.to ? amount : amountOf(draft.received, currencies.to);
  if (!amount || fee === null || !arrives) return null;
  const scale = 10 ** currencyMinorUnits(currencies.from);
  return { leaves: Math.round((amount + fee) * scale) / scale, arrives };
}
