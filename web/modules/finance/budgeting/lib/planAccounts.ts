import type { GridRow } from './budgetGrid';
import { matchesQuery, textOf } from './fields';

/** Which accounts the planner shows: costs, revenue, or every account. */
export type PlanKind = 'expense' | 'revenue' | 'all';

export interface AccountInfo {
  readonly id: string;
  /** "code name". */
  readonly label: string;
  /** Lower-case account type (`expense`, `revenue`, …). */
  readonly type: string;
  readonly active: boolean;
}

const UNKNOWN = 'Unknown account';

/** Accounts by id from listed `Account` records. */
export function readAccounts(
  items: readonly Readonly<Record<string, unknown>>[] | undefined,
): ReadonlyMap<string, AccountInfo> {
  const out = new Map<string, AccountInfo>();
  for (const a of items ?? []) {
    if (typeof a['id'] !== 'string') continue;
    out.set(a['id'], {
      id: a['id'],
      label: `${textOf(a['account_code'])} ${textOf(a['account_name'])}`.trim(),
      type: textOf(a['account_type']).toLowerCase(),
      active: a['is_active'] !== false,
    });
  }
  return out;
}

export function accountLabelOf(accounts: ReadonlyMap<string, AccountInfo>, id: string): string {
  return accounts.get(id)?.label || UNKNOWN;
}

/** The grid rows on accounts of `kind` whose label holds `query`, by account code and name. */
export function planRows(
  rows: readonly GridRow[],
  accounts: ReadonlyMap<string, AccountInfo>,
  kind: PlanKind,
  query = '',
): GridRow[] {
  const label = (id: string) => accountLabelOf(accounts, id);
  return rows
    .filter((r) => kind === 'all' || accounts.get(r.accountId)?.type === kind)
    .filter((r) => matchesQuery(query, label(r.accountId)))
    .sort((a, b) =>
      label(a.accountId).localeCompare(label(b.accountId), undefined, { numeric: true }),
    );
}

/** Active accounts of `kind` not yet in the grid; "all" offers costs and revenue. */
export function addableAccounts(
  accounts: ReadonlyMap<string, AccountInfo>,
  rows: readonly GridRow[],
  kind: PlanKind,
): AccountInfo[] {
  const planned = new Set(rows.map((r) => r.accountId));
  return [...accounts.values()].filter(
    (a) =>
      a.active &&
      !planned.has(a.id) &&
      (kind === 'all' ? a.type === 'expense' || a.type === 'revenue' : a.type === kind),
  );
}
