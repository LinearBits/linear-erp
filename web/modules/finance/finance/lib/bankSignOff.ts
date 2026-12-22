/**
 * Signing a bank statement off: the server reads the statement and the books
 * (`getBankSignOff`); what the person types and ticks is added here, so the
 * figures follow along, and checked again by `completeBankSignOff`.
 */
import type { BankLedgerLine } from './bankStatement';

export interface OutstandingBankLine {
  readonly ledger_id: string;
  readonly journal_id: string;
  readonly journal_number: string;
  readonly date: string;
  readonly description: string;
  readonly reference: string;
  readonly amount: number;
  /** Booked after the statement ended, while the bank already had it; `amount` is turned round. */
  readonly later?: boolean | undefined;
}

export interface BankSignOffPreview {
  readonly account_id: string;
  readonly period_start: string;
  readonly statement_date: string;
  readonly opening_balance: number;
  readonly statement_total: number;
  readonly statement_lines: number;
  readonly unmatched_lines: number;
  readonly book_balance: number;
  readonly outstanding_total: number;
  readonly outstanding: readonly OutstandingBankLine[] | null;
  /** Unmatched lines dated before a first sign-off starts. */
  readonly earlier: readonly BankLedgerLine[] | null;
  readonly previous?:
    | {
        readonly id: string;
        readonly statement_date: string;
        readonly closing_balance: number;
      }
    | null
    | undefined;
}

export interface SignOffFigures {
  readonly opening: number;
  /** The opening balance and the statement's lines. */
  readonly expected: number;
  readonly closing: number | null;
  readonly outstanding: number;
  /** The book balance less what is outstanding less the expected closing balance. */
  readonly difference: number;
  readonly matched: boolean;
  /** The typed closing balance is the expected one. */
  readonly addsUp: boolean;
  readonly booksAgree: boolean;
  readonly ready: boolean;
}

/** A typed balance in minor units; it may be below zero. Null when it cannot be read. */
export function balanceMinor(text: string, decimals: number): number | null {
  const match = /^([-−]?)(\d+)(?:\.(\d+))?$/.exec(text.trim().replace(/[,\s]/g, ''));
  if (!match || (match[3] ?? '').length > decimals) return null;
  const minor =
    Number(match[2]) * 10 ** decimals + Number((match[3] ?? '').padEnd(decimals, '0') || 0);
  if (!Number.isSafeInteger(minor)) return null;
  return match[1] && minor !== 0 ? -minor : minor;
}

/**
 * The sign-off's figures. `opening` and `closing` are minor units as the
 * server counts them (what is owed on a card is negative); an opening balance
 * only counts for a first sign-off, and neither agrees while it is missing.
 */
export function signOffFigures(
  preview: BankSignOffPreview,
  typed: { readonly opening: number | null; readonly closing: number | null },
  earlier: ReadonlySet<string>,
  decimals: number,
): SignOffFigures {
  const scale = 10 ** decimals;
  const minor = (value: number) => Math.round(value * scale);
  const opening = preview.previous ? minor(preview.opening_balance) : (typed.opening ?? 0);
  const expected = opening + minor(preview.statement_total);
  const outstanding =
    minor(preview.outstanding_total) +
    (preview.earlier ?? [])
      .filter((l) => earlier.has(l.ledger_id))
      .reduce((sum, l) => sum + minor(l.amount), 0);
  const difference = minor(preview.book_balance) - outstanding - expected;
  const matched = preview.unmatched_lines === 0;
  const known = Boolean(preview.previous) || typed.opening !== null;
  const addsUp = known && typed.closing === expected;
  return {
    opening: opening / scale,
    expected: expected / scale,
    closing: typed.closing === null ? null : typed.closing / scale,
    outstanding: outstanding / scale,
    difference: difference / scale,
    matched,
    addsUp,
    booksAgree: known && difference === 0,
    ready: matched && addsUp && difference === 0,
  };
}
