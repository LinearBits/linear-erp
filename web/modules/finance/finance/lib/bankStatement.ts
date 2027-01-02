/**
 * Bank reconciliation: reading a bank's statement CSV into the lines
 * `importBankStatement` takes, and the reconciliation `getBankReconciliation`
 * returns. Banks name their columns differently, so columns are found by
 * header; a row whose date or amount cannot be read without guessing fails
 * the whole file rather than importing part of a statement.
 */

/** One statement line for `importBankStatement`: money in positive. */
export interface StatementLineInput {
  readonly date: string;
  readonly description: string;
  readonly reference: string;
  readonly amount: number;
}

export interface BankStatementLine {
  readonly id: string;
  readonly account_id: string;
  readonly statement_date: string;
  readonly description: string;
  readonly reference: string;
  readonly amount: number;
  /** The first ledger line it is matched to; `matches` has them all. */
  readonly ledger_id?: string | undefined;
  readonly matched_at?: string | undefined;
  readonly matches?: readonly BankStatementMatch[] | undefined;
}

/** One ledger line a statement line is matched to; `difference` marks the one the match posted. */
export interface BankStatementMatch {
  readonly ledger_id: string;
  readonly journal_id: string;
  readonly journal_number: string;
  readonly amount: number;
  readonly difference?: boolean | undefined;
}

/** A posted ledger line on the bank account: debit less credit, money in positive. */
export interface BankLedgerLine {
  readonly ledger_id: string;
  readonly account_id: string;
  readonly journal_id: string;
  readonly journal_number: string;
  readonly date: string;
  readonly description: string;
  readonly reference: string;
  readonly amount: number;
  readonly matched_line_id?: string | undefined;
  /** Cancelled out by another line of its document (a payment and its void): not awaited. */
  readonly offset?: boolean | undefined;
}

export interface BankRuleMatch {
  readonly statement_line_id: string;
  readonly rule_id: string;
  readonly rule_name: string;
  readonly account_id: string;
  readonly account_label: string;
  readonly note?: string | undefined;
}

export interface BankReviewPage {
  readonly size: number;
  readonly statements: number;
  readonly matched: number;
  readonly ledger: number;
  readonly unmatched_ledger: number;
  readonly suggestions: number;
  readonly rules: number;
  readonly filtered_statements: number;
  readonly filtered_ledger: number;
}

export interface BankReconciliation {
  readonly page?: BankReviewPage | undefined;
  readonly candidate_lines?: readonly BankLedgerLine[] | undefined;
  readonly account_id: string;
  readonly from: string;
  readonly to: string;
  readonly statement_lines: readonly BankStatementLine[] | null;
  readonly ledger_lines: readonly BankLedgerLine[] | null;
  /** Ledger lines of the days before `from` that are on no statement yet. */
  readonly earlier_lines?: readonly BankLedgerLine[] | null | undefined;
  /** Unmatched lines a bank rule says how to post. */
  readonly rule_matches?: readonly BankRuleMatch[] | null | undefined;
  readonly suggestions:
    | readonly { readonly statement_line_id: string; readonly ledger_id: string }[]
    | null;
  readonly book_balance: number;
  readonly statement_total: number;
  readonly unmatched_statement: number;
  readonly unmatched_ledger: number;
  /** The day the account's statements are signed off to; lines up to it cannot change. */
  readonly signed_off_to?: string | undefined;
}

/** The line belongs to a statement that is signed off. */
export function isSignedOff(
  data: Pick<BankReconciliation, 'signed_off_to'> | null | undefined,
  line: Pick<BankStatementLine, 'statement_date'>,
): boolean {
  return Boolean(data?.signed_off_to && line.statement_date.slice(0, 10) <= data.signed_off_to);
}

/** Splits CSV text (comma or semicolon, quoted cells, CRLF) into rows of cells. */
export function parseCsvRows(source: string): string[][] {
  const text = source.replace(/^\uFEFF/, '');
  const firstLine = text.split(/\r?\n/, 1)[0] ?? '';
  const delimiter =
    (firstLine.match(/;/g)?.length ?? 0) > (firstLine.match(/,/g)?.length ?? 0) ? ';' : ',';
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = '';
  let quoted = false;
  for (let i = 0; i < text.length; i += 1) {
    const ch = text[i];
    if (quoted) {
      if (ch === '"' && text[i + 1] === '"') {
        cell += '"';
        i += 1;
      } else if (ch === '"') {
        quoted = false;
      } else {
        cell += ch;
      }
    } else if (ch === '"' && cell.trim() === '') {
      quoted = true;
      cell = '';
    } else if (ch === delimiter) {
      row.push(cell);
      cell = '';
    } else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && text[i + 1] === '\n') i += 1;
      row.push(cell);
      if (row.some((c) => c.trim() !== '')) rows.push(row);
      row = [];
      cell = '';
    } else {
      cell += ch;
    }
  }
  if (quoted) throw new Error('The file has a quoted cell that never closes.');
  row.push(cell);
  if (row.some((c) => c.trim() !== '')) rows.push(row);
  return rows;
}

const headerName = (h: string) =>
  h
    .replace(/([a-z])([A-Z])/g, '$1 $2')
    .replace(/[_-]+/g, ' ')
    .toLowerCase()
    .trim();

function findColumn(
  headers: readonly string[],
  names: readonly string[],
  skip: ReadonlySet<number>,
): number {
  const exact = headers.findIndex((h, i) => !skip.has(i) && names.includes(h));
  if (exact !== -1) return exact;
  return headers.findIndex((h, i) => !skip.has(i) && names.some((n) => h.includes(n)));
}

/** A statement date as `YYYY-MM-DD`; day-first or month-first only when unambiguous. */
export function readStatementDate(raw: string): string | null {
  const value = raw.trim();
  const iso = /^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})(?:[T ].*)?$/.exec(value);
  let y: number;
  let m: number;
  let d: number;
  if (iso) {
    y = Number(iso[1]);
    m = Number(iso[2]);
    d = Number(iso[3]);
  } else {
    const yearLast = /^(\d{1,2})[-/.](\d{1,2})[-/.](\d{4})$/.exec(value);
    if (!yearLast) return null;
    const a = Number(yearLast[1]);
    const b = Number(yearLast[2]);
    y = Number(yearLast[3]);
    if (a <= 12 && b <= 12 && a !== b) return null;
    m = a > 12 ? b : a;
    d = a > 12 ? a : b;
  }
  const date = new Date(Date.UTC(y, m - 1, d));
  if (date.getUTCFullYear() !== y || date.getUTCMonth() !== m - 1 || date.getUTCDate() !== d) {
    return null;
  }
  return date.toISOString().slice(0, 10);
}

/**
 * A statement amount: `1,234.50`, `1.234,50`, `(12.00)`, `-12`, `12-`,
 * `EGP 12.00`, `$12`. Null when it cannot be read without guessing.
 */
export function readStatementAmount(raw: string, decimals = 2): number | null {
  let value = raw.trim();
  if (!value) return null;
  let negative = false;
  if (/^\(.*\)$/.test(value)) {
    negative = true;
    value = value.slice(1, -1).trim();
  }
  value = value
    .replace(/^[A-Z]{3}\s*/i, '')
    .replace(/\s*[A-Z]{3}$/i, '')
    .replace(/^\p{Sc}\s*/u, '')
    .replace(/\s*\p{Sc}$/u, '')
    .trim();
  if (/^[+-]/.test(value)) {
    if (value.startsWith('-')) negative = !negative;
    value = value.slice(1).trim();
  } else if (/[+-]$/.test(value)) {
    if (value.endsWith('-')) negative = !negative;
    value = value.slice(0, -1).trim();
  }
  value = value.replace(/^\p{Sc}\s*/u, '').replace(/[\s\u00a0']/g, '');
  // "1.234" is a thousand or a number with three decimals; only a
  // three-decimal currency settles it.
  if (decimals < 3 && /^\d{1,3}\.\d{3}$/.test(value)) return null;
  if (/^\d{1,3}(,\d{3})+(\.\d+)?$/.test(value)) value = value.replace(/,/g, '');
  else if (/^\d{1,3}(\.\d{3})+,\d+$/.test(value))
    value = value.replace(/\./g, '').replace(',', '.');
  else if (/^\d+,\d{1,3}$/.test(value) && !/^\d{1,3},\d{3}$/.test(value))
    value = value.replace(',', '.');
  else if (!/^\d+(\.\d+)?$/.test(value)) return null;
  const n = Number(value);
  if (!Number.isFinite(n)) return null;
  const scale = 10 ** decimals;
  const rounded = Math.round(n * scale) / scale;
  return negative ? -rounded : rounded;
}

const SUMMARY_ROW =
  /^(?:(?:opening|closing|starting|ending) balance|balance (?:brought|carried) forward|total)$/i;

export interface ParsedStatement {
  readonly lines: readonly StatementLineInput[];
  readonly skipped: number;
}

/**
 * Statement CSV text → lines. The amount is one signed column (optionally
 * with a debit/credit direction column) or separate money-out and money-in
 * columns. Running balance columns are ignored.
 */
export function parseBankStatement(text: string, decimals = 2): ParsedStatement {
  const rows = parseCsvRows(text);
  const [rawHeader, ...body] = rows;
  if (!rawHeader) throw new Error('The file is empty.');
  const headers = rawHeader.map(headerName);
  const balance = new Set(headers.flatMap((h, i) => (h.includes('balance') ? [i] : [])));
  const dateCol = (() => {
    for (const name of ['transaction date', 'posting date', 'date', 'value date']) {
      const i = headers.indexOf(name);
      if (i !== -1) return i;
    }
    return headers.findIndex((h) => /\bdate\b/.test(h));
  })();
  if (dateCol === -1) throw new Error('No date column: name one "Date".');
  const taken = new Set([...balance, dateCol]);
  const directionCol = headers.findIndex(
    (h, i) => !taken.has(i) && ['direction', 'dr/cr', 'dr cr', 'debit/credit', 'type'].includes(h),
  );
  if (directionCol !== -1) taken.add(directionCol);
  const outCol = findColumn(
    headers,
    ['withdrawal', 'withdrawals', 'debit', 'money out', 'paid out'],
    taken,
  );
  if (outCol !== -1) taken.add(outCol);
  const inCol = findColumn(
    headers,
    ['deposit', 'deposits', 'credit', 'money in', 'paid in'],
    taken,
  );
  if (inCol !== -1) taken.add(inCol);
  // "Value date" beside "Date" is a second date, never the amount.
  const dated = headers.flatMap((h, i) => (/\bdate\b/.test(h) ? [i] : []));
  const amountCol = findColumn(headers, ['amount', 'value'], new Set([...taken, ...dated]));
  if (outCol === -1 && inCol === -1 && amountCol === -1) {
    throw new Error('No amount column: name one "Amount", or "Debit" and "Credit".');
  }
  if (amountCol !== -1) taken.add(amountCol);
  const descCol = findColumn(
    headers,
    ['description', 'narration', 'details', 'memo', 'payee'],
    taken,
  );
  if (descCol !== -1) taken.add(descCol);
  const refCol = findColumn(headers, ['reference', 'ref', 'cheque', 'check'], taken);

  const lines: StatementLineInput[] = [];
  let skipped = 0;
  body.forEach((row, index) => {
    const line = index + 2;
    const cell = (col: number) => (col === -1 ? '' : (row[col] ?? '').trim());
    const rawDate = cell(dateCol);
    const date = readStatementDate(rawDate);
    const rawOut = cell(outCol);
    const rawIn = cell(inCol);
    const rawAmount = cell(amountCol);
    const hasAmount = Boolean(rawOut || rawIn || rawAmount);
    if (!date) {
      if (!hasAmount || SUMMARY_ROW.test(rawDate) || SUMMARY_ROW.test(cell(descCol))) {
        skipped += 1;
        return;
      }
      throw new Error(
        rawDate
          ? `Row ${line}: "${rawDate}" is not a clear date. Use YYYY-MM-DD.`
          : `Row ${line} has an amount but no date.`,
      );
    }
    let amount: number | null;
    if (rawOut || rawIn) {
      const out = rawOut ? readStatementAmount(rawOut, decimals) : 0;
      const into = rawIn ? readStatementAmount(rawIn, decimals) : 0;
      if (out === null || into === null)
        throw new Error(`Row ${line} has an amount that cannot be read.`);
      if (out !== 0 && into !== 0) throw new Error(`Row ${line} has both money in and money out.`);
      amount = into !== 0 ? Math.abs(into) : -Math.abs(out);
    } else {
      amount = readStatementAmount(rawAmount, decimals);
      if (rawAmount && amount === null)
        throw new Error(`Row ${line} has an amount that cannot be read.`);
      const direction = cell(directionCol).toLowerCase();
      if (amount !== null && direction) {
        if (['debit', 'dr', 'd', 'withdrawal', 'out'].includes(direction))
          amount = -Math.abs(amount);
        else if (['credit', 'cr', 'c', 'deposit', 'in'].includes(direction))
          amount = Math.abs(amount);
        else if (directionCol !== -1 && headers[directionCol] !== 'type') {
          throw new Error(`Row ${line} has an unknown direction "${direction}".`);
        }
      }
    }
    if (amount === null || amount === 0) {
      skipped += 1;
      return;
    }
    const description = cell(descCol);
    lines.push({
      date,
      description,
      reference: refCol === descCol ? '' : cell(refCol),
      amount,
    });
  });
  return { lines, skipped };
}

/** Minor units of a currency (2 for most, 0 for JPY, 3 for KWD). */
export function currencyDecimals(currency: string | undefined): number {
  if (!currency || !/^[A-Z]{3}$/.test(currency)) return 2;
  try {
    return (
      new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions()
        .maximumFractionDigits ?? 2
    );
  } catch {
    return 2;
  }
}

export interface ReconciliationSummary {
  readonly statementLines: number;
  readonly matched: number;
  readonly matchedAmount: number;
  readonly unmatchedStatementLines: number;
  readonly unmatchedLedgerLines: number;
  readonly suggested: number;
}

export function reconciliationSummary(
  data: BankReconciliation | null | undefined,
): ReconciliationSummary {
  if (data?.page) {
    const { statements, matched, unmatched_ledger, suggestions } = data.page;
    return {
      statementLines: statements,
      matched,
      matchedAmount: data.statement_total - data.unmatched_statement,
      unmatchedStatementLines: statements - matched,
      unmatchedLedgerLines: unmatched_ledger,
      suggested: suggestions,
    };
  }
  const statement = data?.statement_lines ?? [];
  const ledger = data?.ledger_lines ?? [];
  const matched = statement.filter((l) => Boolean(l.ledger_id));
  return {
    statementLines: statement.length,
    matched: matched.length,
    matchedAmount: matched.reduce((sum, l) => sum + (Number(l.amount) || 0), 0),
    unmatchedStatementLines: statement.length - matched.length,
    unmatchedLedgerLines: ledger.filter((l) => !l.matched_line_id && !l.offset).length,
    suggested: data?.suggestions?.length ?? 0,
  };
}

type CandidateLine = Pick<BankStatementLine, 'amount' | 'statement_date'>;

interface LedgerBucket {
  readonly entries: { readonly line: BankLedgerLine; readonly day: number }[];
  nearest?: { readonly date: string; readonly lines: BankLedgerLine[] };
}

/** Index one account snapshot and reuse the most recent date ordering per amount. */
export function indexLedgerCandidates(
  ledger: readonly BankLedgerLine[] | null | undefined,
  decimals = 2,
) {
  const scale = 10 ** decimals;
  const amounts = new Map<number, LedgerBucket>();
  for (const line of ledger ?? []) {
    if (line.matched_line_id || line.offset) continue;
    const amount = Math.round(line.amount * scale);
    if (!Number.isFinite(amount)) continue;
    let bucket = amounts.get(amount);
    if (!bucket) {
      bucket = { entries: [] };
      amounts.set(amount, bucket);
    }
    bucket.entries.push({ line, day: Date.parse(line.date.slice(0, 10)) });
  }
  return (line: CandidateLine): readonly BankLedgerLine[] => {
    const bucket = amounts.get(Math.round(line.amount * scale));
    if (!bucket) return [];
    const date = line.statement_date.slice(0, 10);
    if (bucket.nearest?.date === date) return bucket.nearest.lines;
    const day = Date.parse(date);
    const lines = bucket.entries
      .slice()
      .sort((a, b) => Math.abs(a.day - day) - Math.abs(b.day - day))
      .map((entry) => entry.line);
    bucket.nearest = { date, lines };
    return lines;
  };
}

/** Unmatched ledger lines of the same amount (to the currency's minor unit), nearest date first. */
export function ledgerCandidates(
  ledger: readonly BankLedgerLine[] | null | undefined,
  line: CandidateLine,
  decimals = 2,
): BankLedgerLine[] {
  return [...indexLedgerCandidates(ledger, decimals)(line)];
}

export interface ReconciliationProgress {
  /** Matched statement lines over all statement lines (0–1). */
  readonly matchedShare: number;
  /** Unmatched statement amount less unmatched ledger amount: what is left to explain. */
  readonly difference: number;
  /** Every statement line and every ledger line on the account is matched. */
  readonly reconciled: boolean;
}

/** How far a reconciliation has come and the difference still to explain, to the minor unit. */
export function reconciliationProgress(
  data: BankReconciliation | null | undefined,
  decimals = 2,
  summary = reconciliationSummary(data),
): ReconciliationProgress {
  const scale = 10 ** decimals;
  const difference =
    (Math.round((Number(data?.unmatched_statement) || 0) * scale) -
      Math.round((Number(data?.unmatched_ledger) || 0) * scale)) /
    scale;
  return {
    matchedShare: summary.statementLines > 0 ? summary.matched / summary.statementLines : 0,
    difference,
    reconciled:
      summary.statementLines > 0 &&
      summary.unmatchedStatementLines === 0 &&
      summary.unmatchedLedgerLines === 0,
  };
}
