/**
 * Matching one bank statement line by hand: the ledger lines it can be, what
 * they leave to explain, and which card sales a processor's payout covers.
 */
import type { BankLedgerLine, BankReconciliation, BankStatementLine } from './bankStatement';

const dayOf = (value: string) => value.slice(0, 10);

const daysApart = (a: string, b: string) =>
  Math.abs(Date.parse(dayOf(a)) - Date.parse(dayOf(b))) / 86_400_000;

/** Every unmatched ledger line of the account, this period's and earlier ones. */
export function openLedgerLines(
  data: Pick<BankReconciliation, 'ledger_lines' | 'earlier_lines'> | null | undefined,
): BankLedgerLine[] {
  return [...(data?.earlier_lines ?? []), ...(data?.ledger_lines ?? [])].filter(
    (l) => !l.matched_line_id,
  );
}

/**
 * The open lines as a person looks for them: money moving the same way first,
 * then nearest in date; lines that cancel out come last.
 */
export function linesForMatch(
  open: readonly BankLedgerLine[],
  line: Pick<BankStatementLine, 'amount' | 'statement_date'>,
  search = '',
): BankLedgerLine[] {
  const wanted = search.trim().toLowerCase();
  const rank = (l: BankLedgerLine) =>
    (l.offset ? 2 : 0) + (Math.sign(l.amount) === Math.sign(line.amount) ? 0 : 1);
  return open
    .filter(
      (l) =>
        !wanted ||
        [l.journal_number, l.description, l.reference, String(Math.abs(l.amount))].some((part) =>
          part.toLowerCase().includes(wanted),
        ),
    )
    .sort(
      (a, b) =>
        rank(a) - rank(b) ||
        daysApart(a.date, line.statement_date) - daysApart(b.date, line.statement_date),
    );
}

export interface MatchTotals {
  readonly chosen: number;
  /** The statement line less the chosen lines: what is left to post. */
  readonly difference: number;
}

const minor = (value: number, decimals: number) => Math.round(value * 10 ** decimals);

export function matchTotals(
  amount: number,
  chosen: readonly Pick<BankLedgerLine, 'amount'>[],
  decimals: number,
): MatchTotals {
  const scale = 10 ** decimals;
  const total = chosen.reduce((sum, l) => sum + minor(l.amount, decimals), 0);
  return { chosen: total / scale, difference: (minor(amount, decimals) - total) / scale };
}

export interface CardDay {
  readonly day: string;
  readonly lines: readonly BankLedgerLine[];
  readonly total: number;
}

/** Card sales by the day they were taken, oldest first. */
export function cardDays(lines: readonly BankLedgerLine[], decimals: number): CardDay[] {
  const days = new Map<string, BankLedgerLine[]>();
  for (const line of lines) {
    const day = dayOf(line.date);
    const list = days.get(day);
    if (list) list.push(line);
    else days.set(day, [line]);
  }
  return [...days]
    .sort(([a], [b]) => (a < b ? -1 : 1))
    .map(([day, list]) => ({
      day,
      lines: list,
      total: list.reduce((sum, l) => sum + minor(l.amount, decimals), 0) / 10 ** decimals,
    }));
}

/** A processor keeps a few percent; a larger gap means these are not the sales it paid for. */
const MAX_FEE_SHARE = 0.1;

/**
 * The days a payout most likely covers: the oldest run of whole days whose
 * sales come to the payout plus a plausible fee. Empty when no run does.
 */
export function payoutDays(days: readonly CardDay[], payout: number, decimals: number): CardDay[] {
  const net = minor(payout, decimals);
  if (net <= 0) return [];
  for (let start = 0; start < days.length; start += 1) {
    let gross = 0;
    for (let end = start; end < days.length; end += 1) {
      gross += minor(days[end]?.total ?? 0, decimals);
      if (gross >= net && gross - net <= gross * MAX_FEE_SHARE) return days.slice(start, end + 1);
    }
  }
  return [];
}
