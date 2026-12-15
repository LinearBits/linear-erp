/**
 * One account's ledger over a period with a running balance. Balances are on
 * the account's normal side: debit less credit for assets and expenses,
 * credit less debit for liabilities, equity, and revenue, as the statements
 * report them.
 */
import { num, type TrialBalanceRow } from './statements';

export type NormalSide = 'debit' | 'credit';

export function normalSide(accountType: string | null | undefined): NormalSide {
  const type = (accountType ?? '').toLowerCase();
  return type === 'asset' || type === 'expense' ? 'debit' : 'credit';
}

/** A debit and credit as a movement on the account's normal side. */
function signedMovement(debit: number, credit: number, side: NormalSide): number {
  return side === 'debit' ? debit - credit : credit - debit;
}

/** The account's balance on its normal side from its trial balance row (none: zero). */
export function balanceFromTrialBalance(
  row: Pick<TrialBalanceRow, 'debit_balance' | 'credit_balance'> | null | undefined,
  side: NormalSide,
): number {
  if (!row) return 0;
  return signedMovement(num(row.debit_balance), num(row.credit_balance), side);
}

export interface LedgerLine {
  readonly id: string;
  readonly transaction_date?: string | undefined;
  readonly reference_number?: string | undefined;
  readonly notes?: string | undefined;
  readonly description?: string | undefined;
  readonly debit?: number | string | undefined;
  readonly credit?: number | string | undefined;
  readonly journal_id?: string | undefined;
  readonly transaction_type?: string | undefined;
  /** The document that posted the line (`invoice`, `sale`, `expense`…). */
  readonly reference_type?: string | undefined;
  readonly reference_id?: string | undefined;
}

export interface LedgerRow {
  readonly id: string;
  readonly date: string;
  readonly reference: string;
  readonly memo: string;
  readonly journalId: string;
  readonly postedBy: string;
  readonly sourceType: string;
  readonly sourceId: string;
  readonly debit: number;
  readonly credit: number;
  /** Balance after this line, on the normal side. */
  readonly balance: number;
}

export interface RunningLedger {
  readonly rows: readonly LedgerRow[];
  readonly opening: number;
  readonly totalDebit: number;
  readonly totalCredit: number;
  /** Opening plus the period's movement, on the normal side. */
  readonly closing: number;
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

/** Lines in posting order (as listed) with the balance after each. */
export function runningLedger(
  lines: readonly LedgerLine[],
  opening: number,
  side: NormalSide,
): RunningLedger {
  let balance = opening;
  let totalDebit = 0;
  let totalCredit = 0;
  const rows = lines.map((line) => {
    const debit = num(line.debit);
    const credit = num(line.credit);
    totalDebit += debit;
    totalCredit += credit;
    balance += signedMovement(debit, credit, side);
    return {
      id: line.id,
      date: text(line.transaction_date).slice(0, 10),
      reference: text(line.reference_number),
      memo: text(line.notes) || text(line.description),
      journalId: text(line.journal_id),
      postedBy: text(line.transaction_type),
      sourceType: text(line.reference_type),
      sourceId: text(line.reference_id),
      debit,
      credit,
      balance,
    };
  });
  return { rows, opening, totalDebit, totalCredit, closing: balance };
}
