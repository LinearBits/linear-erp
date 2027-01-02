/**
 * Opening balances: the draft a company prepares before it switches (the old
 * trial balance and the unpaid documents behind it), as typed on screen or
 * read from a CSV. The server matches names, checks the figures and posts
 * them (`saveOpeningBalances`, `postOpeningBalances`).
 */
import { parseCsvRows, readStatementAmount, readStatementDate } from './bankStatement';
import { parseAmount, type AccountRef } from './journalDraft';

export type OpeningSide = 'receivable' | 'payable';
export type OpeningKind = 'invoice' | 'credit';

export interface OpeningLine {
  readonly account_id?: string | undefined;
  readonly label?: string | undefined;
  readonly account_code?: string | undefined;
  readonly account_name?: string | undefined;
  readonly debit: number;
  readonly credit: number;
}

export interface OpeningDocument {
  readonly side: OpeningSide;
  readonly kind: OpeningKind;
  readonly party_id?: string | undefined;
  readonly label?: string | undefined;
  readonly party_name?: string | undefined;
  readonly number: string;
  readonly date: string;
  readonly due_date?: string | undefined;
  readonly currency?: string | undefined;
  readonly rate?: number | undefined;
  readonly amount: number;
}

export interface OpeningProblem {
  readonly section: 'date' | 'lines' | 'documents' | 'totals';
  readonly row?: number | undefined;
  readonly message: string;
}

export interface OpeningControl {
  readonly entered: number | null;
  readonly documents: number;
  readonly difference: number;
}

export interface OpeningCheck {
  readonly ready: boolean;
  readonly problems: readonly OpeningProblem[];
  readonly notes: readonly string[];
  readonly debit: number;
  readonly credit: number;
  readonly difference: number;
  readonly receivable: OpeningControl;
  readonly payable: OpeningControl;
}

export interface OpeningBalances {
  readonly id: string;
  readonly status: 'none' | 'draft' | 'posted';
  readonly cutover_date: string;
  readonly revision: number;
  readonly lines: readonly OpeningLine[] | null;
  readonly documents: readonly OpeningDocument[] | null;
  readonly check?: OpeningCheck | undefined;
  readonly journal_id?: string | undefined;
  readonly posted_at?: string | undefined;
  readonly currency: string;
  readonly reversed?:
    | { readonly cutover_date: string; readonly reversed_at: string; readonly reason: string }
    | undefined;
}

/** The most rows a set holds of each kind, as the server takes them. */
export const OPENING_MAX_ROWS = 2000;

/** An account of the trial balance as typed. */
export interface LineDraft {
  readonly key: string;
  readonly account_id: string;
  readonly label: string;
  readonly debit: string;
  readonly credit: string;
}

/** An unpaid document as typed. */
export interface DocumentDraft {
  readonly key: string;
  readonly side: OpeningSide;
  readonly kind: OpeningKind;
  readonly party_id: string;
  readonly party_name: string;
  readonly label: string;
  readonly number: string;
  readonly date: string;
  readonly due_date: string;
  readonly currency: string;
  readonly rate: string;
  readonly amount: string;
}

export interface OpeningDraft {
  readonly cutoverDate: string;
  readonly lines: readonly LineDraft[];
  readonly documents: readonly DocumentDraft[];
}

const freshKey = () => `opening-${crypto.randomUUID()}`;

export const emptyOpeningLine = (): LineDraft => ({
  key: freshKey(),
  account_id: '',
  label: '',
  debit: '',
  credit: '',
});

export const emptyOpeningDocument = (side: OpeningSide): DocumentDraft => ({
  key: freshKey(),
  side,
  kind: 'invoice',
  party_id: '',
  party_name: '',
  label: '',
  number: '',
  date: '',
  due_date: '',
  currency: '',
  rate: '',
  amount: '',
});

const asTyped = (value: number | undefined) => (value ? String(value) : '');

/** What the server holds, as an editable draft. */
export function openingDraft(set: OpeningBalances): OpeningDraft {
  return {
    cutoverDate: set.cutover_date.slice(0, 10),
    lines: (set.lines ?? []).map((l) => ({
      key: freshKey(),
      account_id: l.account_id ?? '',
      label: l.label ?? '',
      debit: asTyped(l.debit),
      credit: asTyped(l.credit),
    })),
    documents: (set.documents ?? []).map((d) => ({
      key: freshKey(),
      side: d.side,
      kind: d.kind,
      party_id: d.party_id ?? '',
      party_name: d.party_name ?? '',
      label: d.label ?? '',
      number: d.number,
      date: (d.date ?? '').slice(0, 10),
      due_date: (d.due_date ?? '').slice(0, 10),
      currency: d.currency ?? '',
      rate: asTyped(d.rate),
      amount: asTyped(d.amount),
    })),
  };
}

const isBlankLine = (l: LineDraft) =>
  !(l.account_id || l.label || l.debit.trim() || l.credit.trim());
const isBlankDocument = (d: DocumentDraft) =>
  !(d.party_id || d.label || d.number.trim() || d.date || d.due_date || d.amount.trim());

/** Two drafts that say the same have the same signature (unsaved-changes check). */
export function openingSignature(draft: OpeningDraft): string {
  return JSON.stringify([
    draft.cutoverDate,
    draft.lines.filter((l) => !isBlankLine(l)).map(({ key: _key, ...rest }) => rest),
    draft.documents
      .filter((d) => !isBlankDocument(d))
      .map(({ key: _key, party_name: _name, ...rest }) => rest),
  ]);
}

export function openingDraftRows(
  draft: OpeningDraft,
  accounts: readonly AccountRef[],
  base: string,
): string[][] {
  const names = new Map(accounts.map((a) => [a.id, a.name]));
  return [
    ...draft.lines
      .filter((line) => !isBlankLine(line))
      .map((line) => [
        draft.cutoverDate,
        'Trial balance',
        names.get(line.account_id) ?? line.label,
        '',
        '',
        '',
        base,
        '',
        line.debit,
        line.credit,
        '',
      ]),
    ...draft.documents
      .filter((doc) => !isBlankDocument(doc))
      .map((doc) => {
        const cur = doc.currency.trim().toUpperCase();
        const isForeign = Boolean(cur) && cur !== base.trim().toUpperCase();
        return [
          draft.cutoverDate,
          doc.side + ' ' + doc.kind,
          doc.party_name || doc.label,
          doc.number,
          doc.date,
          doc.due_date,
          cur || base,
          isForeign ? doc.rate : '',
          '',
          '',
          doc.amount,
        ];
      }),
  ];
}

export interface OpeningPayload {
  readonly cutover_date: string;
  readonly lines: readonly OpeningLine[];
  readonly documents: readonly OpeningDocument[];
  /** The rows sent, in order: the server names a problem's row by its position. */
  readonly lineKeys: readonly string[];
  readonly documentKeys: readonly string[];
}

/** What is typed, as the server takes it; `problems` by row when a figure is not one. */
export function openingPayload(
  draft: OpeningDraft,
  base = '',
): { readonly payload: OpeningPayload } | { readonly problems: ReadonlyMap<string, string> } {
  const problems = new Map<string, string>();
  const lines: OpeningLine[] = [];
  const documents: OpeningDocument[] = [];
  const lineKeys: string[] = [];
  const documentKeys: string[] = [];
  const baseCurrency = base.trim().toUpperCase();
  for (const l of draft.lines) {
    if (isBlankLine(l)) continue;
    const debit = parseAmount(l.debit);
    const credit = parseAmount(l.credit);
    if (debit === null || credit === null) {
      problems.set(l.key, 'Enter the amount as a number of 0 or more.');
      continue;
    }
    lineKeys.push(l.key);
    lines.push({ account_id: l.account_id, label: l.label, debit, credit });
  }
  for (const d of draft.documents) {
    if (isBlankDocument(d)) continue;
    const currency = d.currency.trim().toUpperCase();
    const isForeign = Boolean(currency) && (!baseCurrency || currency !== baseCurrency);
    const amount = parseAmount(d.amount);
    const rate = isForeign ? parseAmount(d.rate) : 0;
    if (amount === null || rate === null) {
      problems.set(
        d.key,
        amount === null
          ? 'Enter the open amount as a number of 0 or more.'
          : 'Enter the exchange rate as a number.',
      );
      continue;
    }
    documentKeys.push(d.key);
    documents.push({
      side: d.side,
      kind: d.kind,
      party_id: d.party_id,
      label: d.label,
      number: d.number.trim(),
      date: d.date,
      due_date: d.due_date,
      currency,
      rate,
      amount,
    });
  }
  if (problems.size > 0) return { problems };
  return {
    payload: { cutover_date: draft.cutoverDate, lines, documents, lineKeys, documentKeys },
  };
}

/** The server's problems by the row they are of, and the ones of no row. */
export function problemsByRow(
  problems: readonly OpeningProblem[],
  lineKeys: readonly string[],
  documentKeys: readonly string[],
): { readonly rows: ReadonlyMap<string, string>; readonly general: readonly OpeningProblem[] } {
  const rows = new Map<string, string>();
  const general: OpeningProblem[] = [];
  for (const p of problems) {
    const keys = p.section === 'lines' ? lineKeys : p.section === 'documents' ? documentKeys : [];
    const key = p.row === undefined ? undefined : keys[p.row];
    if (key === undefined) general.push(p);
    else if (!rows.has(key)) rows.set(key, p.message);
  }
  return { rows, general };
}

const headerName = (h: string) =>
  h
    .replace(/([a-z])([A-Z])/g, '$1 $2')
    .replace(/[_.#-]+/g, ' ')
    .replace(/\s+/g, ' ')
    .toLowerCase()
    .trim();

/** The first of `names` that heads a column; the names are tried in order. */
function columnOf(headers: readonly string[], names: readonly string[]): number {
  for (const name of names) {
    const i = headers.indexOf(name);
    if (i !== -1) return i;
  }
  return -1;
}

const TOTAL_ROW = /^(?:grand |sub ?)?totals?\b/i;
const nameKey = (value: string) => value.trim().replace(/\s+/g, ' ').toLowerCase();

function readRows(text: string): { headers: string[]; body: string[][] } {
  const [header, ...body] = parseCsvRows(text);
  if (!header) throw new Error('The file is empty.');
  if (body.length > OPENING_MAX_ROWS + 1) {
    throw new Error(`The file has more than ${OPENING_MAX_ROWS} rows.`);
  }
  return { headers: header.map(headerName), body };
}

export interface ParsedRows<T> {
  readonly rows: readonly T[];
  /** Rows without a balance, and totals. */
  readonly skipped: number;
}

/**
 * A trial balance CSV: an account number, name or both, and a debit and a
 * credit column or one balance (credits negative). An account is found by its
 * name first: charts number their accounts differently, so where the file has
 * names, a number alone is not taken as a match.
 */
export function parseTrialBalance(
  text: string,
  accounts: readonly AccountRef[],
  decimals = 2,
): ParsedRows<LineDraft> {
  const { headers, body } = readRows(text);
  const codeCol = columnOf(headers, [
    'account code',
    'account number',
    'account no',
    'code',
    'number',
    'no',
  ]);
  const nameCol = columnOf(headers, ['account name', 'account', 'name', 'description']);
  const debitCol = columnOf(headers, ['debit', 'debits', 'dr', 'debit balance']);
  const creditCol = columnOf(headers, ['credit', 'credits', 'cr', 'credit balance']);
  const balanceCol = columnOf(headers, ['balance', 'amount', 'closing balance', 'net']);
  if (codeCol === -1 && nameCol === -1) {
    throw new Error('No account column: name one "Account" or "Account code".');
  }
  if (debitCol === -1 && creditCol === -1 && balanceCol === -1) {
    throw new Error('No amount column: name them "Debit" and "Credit", or one "Balance".');
  }
  const byName = new Map<string, string | null>();
  const byCode = new Map<string, AccountRef>();
  for (const a of accounts) {
    const name = nameKey(a.name);
    byName.set(name, byName.has(name) ? null : a.id);
    byCode.set(nameKey(a.code), a);
  }
  const rows: LineDraft[] = [];
  let skipped = 0;
  body.forEach((cells, index) => {
    const cell = (col: number) => (col === -1 ? '' : (cells[col] ?? '').trim());
    const read = (col: number) => {
      const raw = cell(col);
      const value = raw === '' || raw === '-' ? 0 : readStatementAmount(raw, decimals);
      if (value === null)
        throw new Error(`Row ${index + 2}: "${raw}" cannot be read as an amount.`);
      return value;
    };
    const code = cell(codeCol);
    const name = cell(nameCol);
    if (TOTAL_ROW.test(name || code)) {
      skipped += 1;
      return;
    }
    const net =
      debitCol === -1 && creditCol === -1 ? read(balanceCol) : read(debitCol) - read(creditCol);
    const amount = Math.round(net * 10 ** decimals) / 10 ** decimals;
    if (amount === 0) {
      skipped += 1;
      return;
    }
    if (!code && !name) throw new Error(`Row ${index + 2} has an amount but no account.`);
    const known = name ? byName.get(nameKey(name)) : byCode.get(nameKey(code))?.id;
    rows.push({
      key: freshKey(),
      account_id: known ?? byNumberedName(name, byCode) ?? '',
      label: [code, name].filter(Boolean).join(' '),
      debit: amount > 0 ? String(amount) : '',
      credit: amount < 0 ? String(-amount) : '',
    });
  });
  if (rows.length === 0) throw new Error('The file has no account with a balance.');
  return { rows, skipped };
}

/** "1010 · Bank Account" in one cell: the number and the name of the same account. */
function byNumberedName(
  value: string,
  byCode: ReadonlyMap<string, AccountRef>,
): string | undefined {
  const match = /^(\S+)\s*(?:[·:|-]\s*)?(.+)$/.exec(value);
  const account = match?.[1] ? byCode.get(nameKey(match[1])) : undefined;
  return account && nameKey(account.name) === nameKey(match?.[2] ?? '') ? account.id : undefined;
}

/**
 * How a file writes 03/04/2026: `day` or `month` first when one of its dates
 * settles it, else null.
 */
function dateOrder(values: readonly string[]): 'day' | 'month' | null {
  let order: 'day' | 'month' | null = null;
  for (const value of values) {
    const m = /^(\d{1,2})[-/.](\d{1,2})[-/.]\d{4}$/.exec(value.trim());
    if (!m) continue;
    const first = Number(m[1]);
    const second = Number(m[2]);
    const seen = first > 12 ? 'day' : second > 12 ? 'month' : null;
    if (seen && order && seen !== order) return null;
    order = seen ?? order;
  }
  return order;
}

function readDate(raw: string, order: 'day' | 'month' | null): string | null {
  const m = order && /^(\d{1,2})[-/.](\d{1,2})[-/.](\d{4})$/.exec(raw.trim());
  if (!m) return readStatementDate(raw);
  const [day, month] = order === 'day' ? [m[1], m[2]] : [m[2], m[1]];
  return readStatementDate(`${m[3]}-${month}-${day}`);
}

/**
 * A CSV of unpaid documents: who, the number, the dates and the amount still
 * open. A negative amount, or a type that says so, is a credit.
 */
export function parseOpenDocuments(
  text: string,
  side: OpeningSide,
  decimalsOf: (currency: string) => number,
): ParsedRows<DocumentDraft> {
  const { headers, body } = readRows(text);
  const partyCol = columnOf(headers, [
    ...(side === 'receivable'
      ? ['customer', 'customer name', 'customer code', 'client', 'client name', 'bill to']
      : ['supplier', 'supplier name', 'supplier code', 'vendor', 'vendor name', 'payee']),
    'name',
    'contact',
  ]);
  const numberCol = columnOf(headers, [
    'invoice number',
    'invoice no',
    'invoice',
    'bill number',
    'bill no',
    'bill',
    'document number',
    'number',
    'no',
    'num',
    'reference',
  ]);
  const dateCol = columnOf(headers, [
    'invoice date',
    'bill date',
    'document date',
    'issue date',
    'date',
  ]);
  const dueCol = columnOf(headers, ['due date', 'due']);
  const amountCol = columnOf(headers, [
    'amount due',
    'balance due',
    'open balance',
    'open amount',
    'outstanding',
    'balance',
    'amount',
    'total',
  ]);
  const currencyCol = columnOf(headers, ['currency', 'currency code']);
  const rateCol = columnOf(headers, ['exchange rate', 'rate']);
  const typeCol = columnOf(headers, ['type', 'document type', 'transaction type']);
  const missing = [
    [partyCol, side === 'receivable' ? 'Customer' : 'Supplier'],
    [numberCol, 'Number'],
    [dateCol, 'Date'],
    [amountCol, 'Amount due'],
  ].find(([col]) => col === -1);
  if (missing)
    throw new Error(`No ${String(missing[1]).toLowerCase()} column: name one "${missing[1]}".`);
  const order = dateOrder(body.flatMap((cells) => [cells[dateCol] ?? '', cells[dueCol] ?? '']));

  const rows: DocumentDraft[] = [];
  let skipped = 0;
  body.forEach((cells, index) => {
    const line = index + 2;
    const cell = (col: number) => (col === -1 ? '' : (cells[col] ?? '').trim());
    const party = cell(partyCol);
    const number = cell(numberCol);
    // A total has no date: "Total" can also start a supplier's name.
    if ((TOTAL_ROW.test(party || number) && !cell(dateCol)) || !cell(amountCol)) {
      skipped += 1;
      return;
    }
    const currency = cell(currencyCol).toUpperCase();
    const amount = readStatementAmount(cell(amountCol), decimalsOf(currency));
    if (amount === null) {
      throw new Error(`Row ${line}: "${cell(amountCol)}" cannot be read as an amount.`);
    }
    if (amount === 0) {
      skipped += 1;
      return;
    }
    const readCell = (col: number) => {
      const raw = cell(col);
      if (!raw) return '';
      const day = readDate(raw, order);
      if (!day) throw new Error(`Row ${line}: "${raw}" is not a clear date. Use YYYY-MM-DD.`);
      return day;
    };
    const rate = cell(rateCol);
    if (rate && !(Number(rate) > 0)) {
      throw new Error(`Row ${line}: "${rate}" cannot be read as an exchange rate.`);
    }
    rows.push({
      key: freshKey(),
      side,
      kind: amount < 0 || /credit/i.test(cell(typeCol)) ? 'credit' : 'invoice',
      party_id: '',
      party_name: '',
      label: party,
      number,
      date: readCell(dateCol),
      due_date: readCell(dueCol),
      currency,
      rate,
      amount: String(Math.abs(amount)),
    });
  });
  if (rows.length === 0) throw new Error('The file has no document with an open amount.');
  return { rows, skipped };
}

export interface OpeningTotals {
  readonly debit: number;
  readonly credit: number;
}

export function lineTotals(lines: readonly LineDraft[], decimals: number): OpeningTotals {
  const scale = 10 ** decimals;
  const sum = (field: 'debit' | 'credit') =>
    lines.reduce((s, l) => s + Math.round((parseAmount(l[field]) ?? 0) * scale), 0) / scale;
  return { debit: sum('debit'), credit: sum('credit') };
}

/** What the documents of a side in the company's currency add up to; credits take off. */
export function documentTotal(
  documents: readonly DocumentDraft[],
  base: string,
  decimals: number,
): { readonly total: number; readonly foreign: number } {
  const scale = 10 ** decimals;
  let total = 0;
  let foreign = 0;
  for (const d of documents) {
    if (d.currency && d.currency.toUpperCase() !== base) {
      foreign += 1;
      continue;
    }
    const amount = Math.round((parseAmount(d.amount) ?? 0) * scale);
    total += d.kind === 'credit' ? -amount : amount;
  }
  return { total: total / scale, foreign };
}
