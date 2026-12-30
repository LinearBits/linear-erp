import { erpModulePath } from '@erp/erpPaths';
import { humanize } from '@erp/kit/entity';
import { currencyMinorUnits } from '@erp/kit/format';
import { dayAxisLabel, dayOfInstant, daysBetween, isoDayOf } from '@erp/kit/days';
import { num } from '@erp/kit/salesAnalytics';
import { sortRowsBy } from '@erp/kit/sort';
import type { TrendPoint } from '@erp/kit/trendChart';

/**
 * The transactions report (linear-erp Reports hub "Transactions" tab, the
 * general ledger): `getTransactionReport {date_from, date_to}` answers every
 * ledger line of the journals posted (or reversed) in the window, capped by
 * the server (`incomplete` when it stopped early). Lines are grouped here.
 */

type Row = Readonly<Record<string, unknown>>;

export interface RawTransactionReport {
  readonly rows?: readonly Row[] | null | undefined;
  readonly total?: unknown;
  readonly incomplete?: unknown;
  readonly date_from?: unknown;
  readonly date_to?: unknown;
}

export interface LedgerLine {
  readonly id: string;
  /** `YYYY-MM-DD`, or '' when the line has no date. */
  readonly date: string;
  readonly reference: string;
  readonly accountId: string;
  readonly journalId: string;
  /** What posted it (`sale`, `payroll`, …); '' when unknown. */
  readonly type: string;
  readonly description: string;
  readonly debit: number;
  readonly credit: number;
}

interface TypeTotal {
  readonly type: string;
  readonly label: string;
  readonly lines: number;
  readonly debit: number;
}

interface AccountTotal {
  readonly accountId: string;
  readonly lines: number;
  readonly debit: number;
  readonly credit: number;
  /** Debit less credit. */
  readonly net: number;
}

export interface TransactionsView {
  readonly from: string;
  readonly to: string;
  readonly lines: readonly LedgerLine[];
  readonly journals: number;
  readonly debit: number;
  readonly credit: number;
  /** Debits less credits in the company currency. */
  readonly difference: number;
  readonly differences: ReadonlyMap<string, number>;
  readonly byType: readonly TypeTotal[];
  readonly byAccount: readonly AccountTotal[];
  /** Debits posted per day across the window (count = lines). */
  readonly daily: readonly TrendPoint[];
  /** The server stopped before every line was read. */
  readonly incomplete: boolean;
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

/** What posted the line; a line's own debit/credit side says nothing about that. */
function postingType(row: Row): string {
  const type = (text(row['journal_type']) || text(row['transaction_type'])).toLowerCase();
  return type === 'debit' || type === 'credit' ? '' : type;
}

export function mapLedgerLine(row: Row, index: number): LedgerLine {
  return {
    id: text(row['id']) || `line-${index}`,
    date: isoDayOf(row['transaction_date']) ?? dayOfInstant(row['created_at']) ?? '',
    reference: text(row['reference_number']),
    accountId: text(row['account_id']),
    journalId: text(row['journal_id']),
    type: postingType(row),
    description: text(row['notes']) || text(row['description']),
    debit: num(row['debit']),
    credit: num(row['credit']),
  };
}

/** "Sale", "Supplier payment"; "Manual entry" for a general journal or when nothing says what posted it. */
export function typeLabel(type: string): string {
  return type && type !== 'general' ? humanize(type) : 'Manual entry';
}

/**
 * Newest day first; on one day, a journal's lines together, debits before
 * credits (the general ledger's order).
 */
export function compareLines(a: LedgerLine, b: LedgerLine): number {
  if (a.date !== b.date) return a.date < b.date ? 1 : -1;
  if (a.journalId !== b.journalId) return a.journalId.localeCompare(b.journalId);
  return b.debit - a.debit || a.credit - b.credit;
}

export function shapeTransactions(
  raw: RawTransactionReport,
  window: { readonly from: string; readonly to: string },
  currency?: string,
): TransactionsView {
  const scale = 10 ** currencyMinorUnits(currency);
  const round = (value: number) => Math.round(value * scale) / scale;
  const lines = (raw.rows ?? []).map(mapLedgerLine).sort(compareLines);
  const journals = new Map<string, number>();
  const types = new Map<string, { lines: number; debit: number }>();
  const accounts = new Map<string, { lines: number; debit: number; credit: number }>();
  const days = daysBetween(window.from, window.to);
  const span = days.length;
  const daily = new Map<string, TrendPoint & { value: number; count: number }>(
    days.map((date) => [date, { date, label: dayAxisLabel(date, span), value: 0, count: 0 }]),
  );
  let debit = 0;
  let credit = 0;
  for (const line of lines) {
    if (line.journalId) {
      const previous = journals.get(line.journalId) ?? 0;
      journals.set(line.journalId, previous + (line.debit - line.credit));
    }
    debit += line.debit;
    credit += line.credit;
    const t = types.get(line.type) ?? { lines: 0, debit: 0 };
    t.lines++;
    t.debit += line.debit;
    types.set(line.type, t);
    if (line.accountId) {
      const a = accounts.get(line.accountId) ?? { lines: 0, debit: 0, credit: 0 };
      a.lines++;
      a.debit += line.debit;
      a.credit += line.credit;
      accounts.set(line.accountId, a);
    }
    const point = daily.get(line.date);
    if (point) {
      point.value += line.debit;
      point.count++;
    }
  }
  const differences = new Map<string, number>();
  if (!raw.incomplete) {
    for (const [id, net] of journals) {
      const difference = round(net);
      if (difference) differences.set(id, difference);
    }
  }
  return {
    from: window.from,
    to: window.to,
    lines,
    journals: journals.size,
    debit: round(debit),
    credit: round(credit),
    difference: round(debit - credit),
    differences,
    byType: [...types.entries()]
      .map(([type, t]) => ({ type, label: typeLabel(type), ...t, debit: round(t.debit) }))
      .sort((a, b) => b.debit - a.debit || b.lines - a.lines || a.label.localeCompare(b.label)),
    byAccount: [...accounts.entries()]
      .map(([accountId, a]) => ({
        accountId,
        lines: a.lines,
        debit: round(a.debit),
        credit: round(a.credit),
        net: round(a.debit - a.credit),
      }))
      .sort((a, b) => b.debit + b.credit - (a.debit + a.credit)),
    daily: [...daily.values()],
    incomplete: raw.incomplete === true,
  };
}

export interface LineFilter {
  readonly account: string;
  readonly type: string;
  readonly q: string;
  readonly side?: 'debit' | 'credit' | '';
  readonly journal?: string;
  readonly differencesOnly?: boolean;
}

/** `type` matches exactly ('' = any); `q` searches the reference and description. */
export function filterLines(
  lines: readonly LedgerLine[],
  filter: LineFilter,
  differences?: ReadonlyMap<string, number>,
): LedgerLine[] {
  const needle = filter.q.trim().toLowerCase();
  const anyType = filter.type === '';
  return lines.filter(
    (line) =>
      (!filter.account || line.accountId === filter.account) &&
      (!filter.journal || line.journalId === filter.journal) &&
      (!filter.side || line[filter.side] !== 0) &&
      (!filter.differencesOnly || differences?.has(line.journalId)) &&
      (anyType || line.type === filter.type || (filter.type === '-' && line.type === '')) &&
      (!needle ||
        line.reference.toLowerCase().includes(needle) ||
        line.description.toLowerCase().includes(needle)),
  );
}

const LINE_SORT_KEYS = {
  date: (line: LedgerLine) => line.date,
  debit: (line: LedgerLine) => line.debit,
  credit: (line: LedgerLine) => line.credit,
};

/** The ledger's own order: newest day first (`compareLines`). */
export const DEFAULT_LINE_SORT = '-date';

/** A `?sort=` the ledger table offers (date, debit or credit, either way); the default otherwise. */
export function lineSortOf(raw: string | null): string {
  return raw !== null && /^-?(date|debit|credit)$/.test(raw) ? raw : DEFAULT_LINE_SORT;
}

/**
 * Lines in the table's order. A day's lines keep the ledger's order (a
 * journal together, debits first), so the default changes nothing.
 */
export function sortLines(lines: readonly LedgerLine[], sort: string): readonly LedgerLine[] {
  return sort === DEFAULT_LINE_SORT ? lines : sortRowsBy(lines, sort, LINE_SORT_KEYS);
}

/* ── Accounts and links ────────────────────────────────────────────────── */

export interface AccountName {
  readonly code: string;
  readonly name: string;
}

/** Account codes and names by id, from chart-of-accounts rows. */
export function accountNamesFrom(rows: readonly Row[]): ReadonlyMap<string, AccountName> {
  const names = new Map<string, AccountName>();
  for (const row of rows) {
    const id = text(row['id']);
    if (!id) continue;
    names.set(id, { code: text(row['account_code']), name: text(row['account_name']) });
  }
  return names;
}

/** "1000 · Cash"; a short id when the account is not in the chart. */
export function accountText(names: ReadonlyMap<string, AccountName>, id: string): string {
  const account = names.get(id);
  if (!account) return id ? `Account ${id.slice(0, 8)}` : 'No account';
  return [account.code, account.name].filter(Boolean).join(' · ') || id.slice(0, 8);
}

export function journalLink(id: string): string {
  return `${erpModulePath('finance', 'journals')}?record=${encodeURIComponent(id)}`;
}

/** The account's ledger over the same days. */
export function accountLedgerLink(
  accountId: string,
  window: { readonly from: string; readonly to: string },
): string {
  return `${erpModulePath('finance', 'account-ledger')}?${new URLSearchParams({
    account: accountId,
    from: window.from,
    to: window.to,
  }).toString()}`;
}
