import { isIsoDay } from '@erp/kit/days';

/**
 * A manual journal being written: its lines as typed, the live debit/credit
 * check, and the `entries` the server reads (`journalLinesFromEntries`: an
 * account and either a debit or a credit on each line). Posting needs the
 * lines to balance to the minor unit of the company currency.
 */

export interface JournalLineDraft {
  /** A stable key for the row while it is edited. */
  readonly key: string;
  readonly account_id: string;
  readonly description: string;
  /** The branch, department or project the line belongs to; empty for none. */
  readonly cost_center_id: string;
  /** As typed; empty is zero. */
  readonly debit: string;
  readonly credit: string;
  /** The side a template puts the amount on, shown while it is still to be typed. */
  readonly side?: 'debit' | 'credit';
}

export interface JournalHeaderDraft {
  readonly journal_date: string;
  readonly description: string;
  readonly reference_number: string;
}

/** One read-only line of a journal as posted. */
export interface JournalViewRow {
  readonly key: string;
  readonly accountId: string;
  readonly costCenterId: string;
  readonly memo: string;
  readonly debit: number;
  readonly credit: number;
}

export interface AccountRef {
  readonly id: string;
  readonly code: string;
  readonly name: string;
  readonly type: string;
}

/** The order account types are listed in, as on the statements. */
const TYPE_ORDER = ['asset', 'liability', 'equity', 'revenue', 'expense'];

const str = (value: unknown): string => (typeof value === 'string' ? value : '');
const finite = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

/** The chart of accounts as pickable refs, with the ids of the inactive ones (kept for old lines). */
export function accountRefs(items: readonly Readonly<Record<string, unknown>>[]): {
  readonly list: readonly AccountRef[];
  readonly inactive: ReadonlySet<string>;
} {
  const list: AccountRef[] = [];
  const inactive = new Set<string>();
  for (const a of items) {
    const id = a['id'];
    if (typeof id !== 'string') continue;
    list.push({
      id,
      code: str(a['account_code']),
      name: str(a['account_name']),
      type: str(a['account_type']).toLowerCase(),
    });
    if (a['is_active'] === false) inactive.add(id);
  }
  return { list, inactive };
}

/** Active accounts grouped by type, the types in statement order and any others after them by name. */
export function groupAccountRefs(
  list: readonly AccountRef[],
  inactive: ReadonlySet<string>,
): [string, AccountRef[]][] {
  const groups = new Map<string, AccountRef[]>();
  for (const account of list) {
    if (inactive.has(account.id)) continue;
    const group = groups.get(account.type) ?? [];
    group.push(account);
    groups.set(account.type, group);
  }
  const rank = (type: string) => TYPE_ORDER.indexOf(type) + 1 || 99;
  return [...groups.entries()].sort(([a], [b]) => rank(a) - rank(b) || a.localeCompare(b));
}

export function emptyLine(): JournalLineDraft {
  return {
    key: `line-${crypto.randomUUID()}`,
    account_id: '',
    description: '',
    cost_center_id: '',
    debit: '',
    credit: '',
  };
}

/** An amount as typed: empty is 0, anything else must be a finite number of at least 0. */
export function parseAmount(raw: string): number | null {
  const text = raw.trim();
  if (text.includes(',') && !/^\d{1,3}(?:,\d{3})+(?:\.\d*)?$/.test(text)) return null;
  const cleaned = text.replace(/,/g, '');
  if (cleaned === '') return 0;
  if (!/^\d*\.?\d*$/.test(cleaned) || cleaned === '.') return null;
  const n = Number(cleaned);
  return Number.isFinite(n) && n >= 0 ? n : null;
}

function isBlankLine(line: JournalLineDraft): boolean {
  return (
    !line.account_id &&
    !line.description.trim() &&
    (parseAmount(line.debit) ?? 1) === 0 &&
    (parseAmount(line.credit) ?? 1) === 0
  );
}

/**
 * What a journal being written says, without line keys or blank lines: two
 * drafts with the same signature hold the same journal (unsaved-changes check).
 */
export function journalSignature(
  header: JournalHeaderDraft & { readonly type?: string | undefined },
  lines: readonly JournalLineDraft[],
): string {
  return JSON.stringify([
    header.journal_date,
    header.description.trim(),
    header.reference_number.trim(),
    header.type ?? '',
    lines
      .filter((line) => !isBlankLine(line))
      .map((line) => [
        line.account_id,
        line.cost_center_id,
        line.description.trim(),
        line.debit.trim(),
        line.credit.trim(),
      ]),
  ]);
}

const minor = (amount: number, decimals: number) => Math.round(amount * 10 ** decimals);

/**
 * What a journal holds once saved: its signature with amounts in minor units,
 * so "10.50" as typed and 10.5 as stored are the same journal.
 */
export function journalContent(
  header: JournalHeaderDraft & { readonly type?: string | undefined },
  lines: readonly JournalLineDraft[],
  decimals = 2,
): string {
  return JSON.stringify([
    header.journal_date,
    header.description.trim(),
    header.reference_number.trim(),
    header.type ?? '',
    lines
      .filter((line) => !isBlankLine(line))
      .map((line) => [
        line.account_id,
        line.cost_center_id,
        line.description.trim(),
        minor(parseAmount(line.debit) ?? 0, decimals),
        minor(parseAmount(line.credit) ?? 0, decimals),
      ]),
  ]);
}

export interface JournalTotals {
  readonly debit: number;
  readonly credit: number;
  /** Debit less credit, rounded to the minor unit. */
  readonly difference: number;
  readonly balanced: boolean;
  /** Lines with an account or an amount. */
  readonly lines: number;
}

export function journalTotals(lines: readonly JournalLineDraft[], decimals = 2): JournalTotals {
  let debit = 0;
  let credit = 0;
  let used = 0;
  for (const line of lines) {
    if (isBlankLine(line)) continue;
    used += 1;
    debit += minor(parseAmount(line.debit) ?? 0, decimals);
    credit += minor(parseAmount(line.credit) ?? 0, decimals);
  }
  const scale = 10 ** decimals;
  return {
    debit: debit / scale,
    credit: credit / scale,
    difference: (debit - credit) / scale,
    balanced: debit === credit && debit > 0 && Number.isSafeInteger(debit),
    lines: used,
  };
}

interface LineProblem {
  readonly key: string;
  readonly message: string;
}

/** What is wrong with each non-blank line, as the server would refuse it. */
export function lineProblems(
  lines: readonly JournalLineDraft[],
  decimals = 2,
  inactive?: ReadonlySet<string>,
): LineProblem[] {
  const out: LineProblem[] = [];
  for (const line of lines) {
    if (isBlankLine(line)) continue;
    const debit = parseAmount(line.debit);
    const credit = parseAmount(line.credit);
    if (debit === null || credit === null) {
      out.push({ key: line.key, message: 'Amounts are numbers of zero or more.' });
    } else if (debit > 0 && credit > 0) {
      out.push({ key: line.key, message: 'A line is a debit or a credit, not both.' });
    } else if (debit === 0 && credit === 0) {
      out.push({ key: line.key, message: 'Enter a debit or a credit.' });
    } else if (!Number.isSafeInteger(minor(debit + credit, decimals))) {
      out.push({ key: line.key, message: 'This amount is too large.' });
    } else if (minor(debit + credit, decimals) / 10 ** decimals !== debit + credit) {
      out.push({
        key: line.key,
        message: `Amounts have at most ${decimals} decimal ${decimals === 1 ? 'place' : 'places'}.`,
      });
    } else if (!line.account_id) {
      out.push({ key: line.key, message: 'Choose the account.' });
    } else if (inactive?.has(line.account_id)) {
      out.push({ key: line.key, message: 'Choose an active account.' });
    }
  }
  return out;
}

/** Why the journal cannot be saved as a draft (an empty list: it can). */
export function draftProblems(
  header: JournalHeaderDraft,
  lines: readonly JournalLineDraft[],
  decimals = 2,
  inactive?: ReadonlySet<string>,
): string[] {
  const out: string[] = [];
  if (!isIsoDay(header.journal_date)) out.push('Pick the journal date.');
  if (lineProblems(lines, decimals, inactive).length > 0) out.push('Fix the lines marked below.');
  const totals = journalTotals(lines, decimals);
  if (
    !Number.isSafeInteger(minor(totals.debit, decimals)) ||
    !Number.isSafeInteger(minor(totals.credit, decimals))
  )
    out.push('The journal totals are too large.');
  return out;
}

/** Why the journal cannot be posted (an empty list: it can). */
export function postProblems(
  header: JournalHeaderDraft,
  lines: readonly JournalLineDraft[],
  decimals = 2,
  inactive?: ReadonlySet<string>,
): string[] {
  const out = draftProblems(header, lines, decimals, inactive);
  const totals = journalTotals(lines, decimals);
  if (totals.lines < 2) out.push('A journal needs at least two lines.');
  else if (!totals.balanced) {
    out.push(
      totals.debit === 0 || totals.credit === 0
        ? 'A journal needs both debits and credits.'
        : 'Debits and credits must be equal.',
    );
  }
  return out;
}

/**
 * The amount that balances the journal on `key`'s line: the other lines'
 * difference, on the side that closes it.
 */
export function balancingLine(
  lines: readonly JournalLineDraft[],
  key: string,
  decimals = 2,
): JournalLineDraft | null {
  const target = lines.find((l) => l.key === key);
  if (!target) return null;
  const others = journalTotals(
    lines.filter((l) => l.key !== key),
    decimals,
  );
  const gap = others.difference;
  if (gap === 0) return null;
  const amount = Math.abs(gap).toFixed(decimals);
  return gap > 0
    ? { ...target, debit: '', credit: amount }
    : { ...target, debit: amount, credit: '' };
}

/** The `entries` a journal is saved with: blank lines dropped, amounts as numbers. */
export function entriesPayload(
  lines: readonly JournalLineDraft[],
  accounts: ReadonlyMap<string, AccountRef>,
  decimals = 2,
): Record<string, unknown>[] {
  return lines
    .filter((line) => !isBlankLine(line))
    .map((line) => {
      const account = accounts.get(line.account_id);
      const debit = minor(parseAmount(line.debit) ?? 0, decimals) / 10 ** decimals;
      const credit = minor(parseAmount(line.credit) ?? 0, decimals) / 10 ** decimals;
      return {
        account_id: line.account_id,
        ...(account ? { account_name: account.name, account_type: account.type } : {}),
        debit,
        credit,
        ...(line.cost_center_id ? { cost_center_id: line.cost_center_id } : {}),
        ...(line.description.trim() ? { description: line.description.trim() } : {}),
      };
    });
}

const text = (value: unknown): string =>
  typeof value === 'string' ? value : typeof value === 'number' ? String(value) : '';

/** A stored journal's `entries` (array or JSON text) as editable lines. */
export function linesFromEntries(entries: unknown): JournalLineDraft[] {
  let items: unknown = entries;
  if (typeof entries === 'string') {
    try {
      items = JSON.parse(entries);
    } catch {
      return [];
    }
  }
  if (!Array.isArray(items)) return [];
  return items
    .filter((raw): raw is Record<string, unknown> => Boolean(raw) && typeof raw === 'object')
    .map((raw) => {
      const debit = Number(raw['debit']) || 0;
      const credit = Number(raw['credit']) || 0;
      return {
        ...emptyLine(),
        account_id: text(raw['account_id']).trim(),
        cost_center_id: text(raw['cost_center_id']).trim(),
        description: text(raw['description']) || text(raw['notes']),
        debit: debit > 0 ? String(debit) : '',
        credit: credit > 0 ? String(credit) : '',
      };
    });
}

/**
 * A saved journal's lines to show: its posted ledger lines when there are
 * any, else the lines stored on the journal itself.
 */
export function journalViewRows(
  posted: readonly Readonly<Record<string, unknown>>[],
  entries: unknown,
): JournalViewRow[] {
  if (posted.length > 0) {
    // Lines posted together share a timestamp, so their order is arbitrary: debits lead.
    return posted
      .map((l, i) => ({
        key: typeof l['id'] === 'string' ? l['id'] : String(i),
        accountId: str(l['account_id']),
        costCenterId: str(l['cost_center_id']),
        memo: str(l['notes']) || str(l['description']),
        debit: finite(l['debit']),
        credit: finite(l['credit']),
      }))
      .sort((a, b) => Number(b.debit > 0) - Number(a.debit > 0));
  }
  return linesFromEntries(entries).map((l) => ({
    key: l.key,
    accountId: l.account_id,
    costCenterId: l.cost_center_id,
    memo: l.description,
    debit: Number(l.debit) || 0,
    credit: Number(l.credit) || 0,
  }));
}
