/**
 * The chart of accounts as a tree: accounts grouped by type in statement
 * order, each under its parent account, with its own balance and the balance
 * of everything beneath it rolled up.
 */
import { normalSide } from './ledger';

export interface AccountLike {
  readonly id?: string | undefined;
  readonly account_code?: unknown;
  readonly account_name?: unknown;
  readonly account_type?: unknown;
  readonly account_subtype?: unknown;
  readonly parent_id?: unknown;
  readonly is_active?: unknown;
  readonly is_system?: unknown;
  readonly is_system_account?: unknown;
}

export interface AccountNode {
  readonly id: string;
  readonly code: string;
  readonly name: string;
  readonly type: string;
  readonly subtype: string;
  readonly parentId: string;
  readonly active: boolean;
  readonly system: boolean;
  /** Posted balance on the account's normal side. */
  readonly balance: number;
  /** Its balance plus every descendant's. */
  readonly total: number;
  readonly children: readonly AccountNode[];
}

export interface AccountTypeGroup {
  readonly type: string;
  readonly label: string;
  readonly roots: readonly AccountNode[];
  readonly total: number;
  readonly count: number;
}

const ACCOUNT_TYPE_ORDER = ['asset', 'liability', 'equity', 'revenue', 'expense'] as const;

const TYPE_LABELS: Readonly<Record<string, string>> = {
  asset: 'Assets',
  liability: 'Liabilities',
  equity: 'Equity',
  revenue: 'Revenue',
  expense: 'Expenses',
};

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

const byCode = (a: AccountNode, b: AccountNode) =>
  (a.code || a.name).localeCompare(b.code || b.name, undefined, { numeric: true });

/** The sign a debit-less-credit balance takes on an account's normal side. */
export function normalBalance(type: string, debitLessCredit: number): number {
  return normalSide(type) === 'debit' ? debitLessCredit : -debitLessCredit;
}

/**
 * Builds the tree. `balances` maps account id to its balance on its normal
 * side. A parent of another type, a missing parent, or a parent cycle makes an
 * account a root of its own type.
 */
export function buildAccountTree(
  accounts: readonly AccountLike[],
  balances: ReadonlyMap<string, number>,
): AccountTypeGroup[] {
  const rows = accounts
    .filter((a): a is AccountLike & { id: string } => typeof a.id === 'string' && a.id !== '')
    .map((a) => ({
      id: a.id,
      code: text(a.account_code),
      name: text(a.account_name) || text(a.account_code) || 'Unnamed account',
      type: text(a.account_type).toLowerCase() || 'other',
      subtype: text(a.account_subtype),
      parentId: text(a.parent_id),
      active: a.is_active !== false,
      system: a.is_system_account === true || a.is_system === true,
      balance: balances.get(a.id) ?? 0,
    }));
  const byId = new Map(rows.map((r) => [r.id, r]));

  /** A parent link that stays inside the type and never loops back. */
  const parentOf = (id: string): string => {
    const row = byId.get(id);
    if (!row?.parentId) return '';
    const parent = byId.get(row.parentId);
    if (!parent || parent.type !== row.type) return '';
    let cursor: string = parent.id;
    for (let hops = 0; cursor && hops <= rows.length; hops += 1) {
      if (cursor === id) return '';
      cursor = byId.get(cursor)?.parentId ?? '';
    }
    return parent.id;
  };

  const childIds = new Map<string, string[]>();
  for (const row of rows) {
    const parent = parentOf(row.id);
    const list = childIds.get(parent ? parent : `type:${row.type}`) ?? [];
    list.push(row.id);
    childIds.set(parent ? parent : `type:${row.type}`, list);
  }

  const build = (id: string): AccountNode => {
    const row = byId.get(id);
    if (!row) throw new Error(`unknown account ${id}`);
    const children = (childIds.get(id) ?? []).map(build).sort(byCode);
    return {
      ...row,
      total: row.balance + children.reduce((sum, child) => sum + child.total, 0),
      children,
    };
  };

  const types = [...new Set(rows.map((r) => r.type))];
  const rank = (type: string) => {
    const i = (ACCOUNT_TYPE_ORDER as readonly string[]).indexOf(type);
    return i === -1 ? ACCOUNT_TYPE_ORDER.length : i;
  };
  return types
    .sort((a, b) => rank(a) - rank(b) || a.localeCompare(b))
    .map((type) => {
      const roots = (childIds.get(`type:${type}`) ?? []).map(build).sort(byCode);
      return {
        type,
        label: TYPE_LABELS[type] ?? 'Other',
        roots,
        total: roots.reduce((sum, r) => sum + r.total, 0),
        count: rows.filter((r) => r.type === type).length,
      };
    });
}

export type TreeRow =
  | { readonly kind: 'group'; readonly group: AccountTypeGroup; readonly expanded: boolean }
  | {
      readonly kind: 'account';
      readonly node: AccountNode;
      readonly depth: number;
      readonly expanded: boolean;
      /** Shown only because a descendant matches the search. */
      readonly context: boolean;
    };

export interface TreeView {
  /** Collapsed account ids and `type:<type>` group keys. */
  readonly collapsed: ReadonlySet<string>;
  readonly query?: string | undefined;
  readonly hideInactive?: boolean | undefined;
  /** Hide accounts whose rolled-up balance is zero. */
  readonly hideZero?: boolean | undefined;
  readonly decimals?: number | undefined;
  readonly side?: string | undefined;
}

function matches(node: AccountNode, query: string): boolean {
  return `${node.code} ${node.name}`.toLowerCase().includes(query);
}

/** The rows to draw, depth first. A search opens every branch that holds a match. */
export function visibleRows(groups: readonly AccountTypeGroup[], view: TreeView): TreeRow[] {
  const query = (view.query ?? '').trim().toLowerCase();
  const out: TreeRow[] = [];
  const halfUnit = 0.5 / 10 ** (view.decimals ?? 2);
  const match = (node: AccountNode) =>
    (!view.hideInactive || node.active) &&
    (!view.hideZero || Math.abs(node.total) >= halfUnit) &&
    (!view.side ||
      (view.side === 'negative' ? node.balance <= -halfUnit : node.balance >= halfUnit)) &&
    matches(node, query);
  const kept = new Set<string>();
  const visit = (node: AccountNode): boolean => {
    const hasMatch = node.children.map(visit).some(Boolean);
    if (!hasMatch && !match(node)) return false;
    kept.add(node.id);
    return true;
  };
  for (const group of groups) group.roots.forEach(visit);
  const keep = (node: AccountNode) => kept.has(node.id);
  const autoExpand = query !== '' || Boolean(view.side);
  const walk = (node: AccountNode, depth: number) => {
    if (!keep(node)) return;
    const expanded = autoExpand || !view.collapsed.has(node.id);
    out.push({
      kind: 'account',
      node,
      depth,
      expanded,
      context: !match(node),
    });
    if (expanded) for (const child of node.children) walk(child, depth + 1);
  };
  for (const group of groups) {
    const roots = group.roots.filter(keep);
    if (roots.length === 0 && (autoExpand || view.hideZero || view.hideInactive)) continue;
    const expanded = autoExpand || !view.collapsed.has(`type:${group.type}`);
    out.push({ kind: 'group', group, expanded });
    if (expanded) for (const root of roots) walk(root, 0);
  }
  return out;
}

/** Every account id with children: what "collapse all" folds. */
export function branchIds(groups: readonly AccountTypeGroup[]): string[] {
  const out: string[] = [];
  const walk = (node: AccountNode) => {
    if (node.children.length > 0) out.push(node.id);
    node.children.forEach(walk);
  };
  for (const group of groups) group.roots.forEach(walk);
  return out;
}
