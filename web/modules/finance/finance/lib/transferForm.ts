/** The "Transfer money" form: what it asks for and the `transferFunds` request it makes. */
import { currencyMinorUnits, countOf } from '@erp/kit/format';
import { amountMinor } from '@erp/kit/refundCredit';
import { isIsoDay } from '@erp/kit/days';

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

const wholeAmount = (currency: string) => {
  const decimals = currencyMinorUnits(currency);
  return decimals > 0
    ? `Enter an amount above zero with at most ${countOf(decimals, 'decimal place')}.`
    : 'Enter a whole amount above zero.';
};

function transferAmounts(
  draft: TransferDraft,
  currencies: TransferCurrencies,
  includesFee: boolean,
): { amount: number; fee: number; leaves: number; received: number } | TransferProblem {
  const digits = currencyMinorUnits(currencies.from);
  const scale = 10 ** digits;
  const entered = amountMinor(draft.amount, digits);
  if (!entered) return { field: 'amount', error: wholeAmount(currencies.from) };
  const fee = draft.fee.trim() ? amountMinor(draft.fee, digits) : 0;
  if (fee === null) {
    return { field: 'fee', error: 'Enter the fee as an amount, or leave it blank.' };
  }
  const principal = includesFee ? entered - fee : entered;
  if (principal <= 0) return { field: 'fee', error: 'The fee must be less than the total debit.' };
  if (!Number.isSafeInteger(principal + fee))
    return { field: 'amount', error: 'The total debit is too large.' };
  const arrivalDigits = currencyMinorUnits(currencies.to);
  const arrival =
    currencies.from === currencies.to ? principal : amountMinor(draft.received, arrivalDigits);
  if (!arrival) return { field: 'received', error: wholeAmount(currencies.to) };
  return {
    amount: principal / scale,
    fee: fee / scale,
    leaves: (principal + fee) / scale,
    received: arrival / 10 ** arrivalDigits,
  };
}

/** The transfer the form asks for, or the first field to fix. */
export function buildTransfer(
  draft: TransferDraft,
  currencies: TransferCurrencies,
  today: string,
  includesFee = false,
): { readonly payload: TransferPayload } | TransferProblem {
  if (!draft.from) return { field: 'from', error: 'Choose the account the money leaves.' };
  if (!draft.to) return { field: 'to', error: 'Choose the account the money goes into.' };
  if (draft.from === draft.to) return { field: 'to', error: 'Choose two different accounts.' };
  const amounts = transferAmounts(draft, currencies, includesFee);
  if ('error' in amounts) return amounts;
  const { amount, fee, received } = amounts;
  if (!isIsoDay(draft.date)) {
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
      ...(currencies.from !== currencies.to ? { received_amount: received } : {}),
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
  includesFee = false,
): { readonly leaves: number; readonly arrives: number; readonly rate?: number } | null {
  const amounts = transferAmounts(draft, currencies, includesFee);
  if ('error' in amounts) return null;
  return {
    leaves: amounts.leaves,
    arrives: amounts.received,
    ...(currencies.from !== currencies.to ? { rate: amounts.received / amounts.amount } : {}),
  };
}
