import { describe, expect, it } from 'vitest';
import {
  branchIds,
  buildAccountTree,
  normalBalance,
  visibleRows,
  type AccountLike,
} from './accountTree';

const ACCOUNTS: AccountLike[] = [
  { id: 'cash', account_code: '1000', account_name: 'Cash and bank', account_type: 'asset' },
  {
    id: 'bank',
    account_code: '1010',
    account_name: 'Main bank',
    account_type: 'asset',
    parent_id: 'cash',
  },
  {
    id: 'till',
    account_code: '1020',
    account_name: 'Till float',
    account_type: 'asset',
    parent_id: 'cash',
    is_active: false,
  },
  { id: 'ar', account_code: '1100', account_name: 'Receivables', account_type: 'asset' },
  { id: 'ap', account_code: '2000', account_name: 'Payables', account_type: 'liability' },
  // A parent of another type is ignored: the account is a root of its own type.
  {
    id: 'sales',
    account_code: '4000',
    account_name: 'Sales',
    account_type: 'revenue',
    parent_id: 'cash',
  },
  { id: 'rent', account_code: '6100', account_name: 'Rent', account_type: 'expense' },
  {
    id: 'loop-a',
    account_code: '6900',
    account_name: 'Loop A',
    account_type: 'expense',
    parent_id: 'loop-b',
  },
  {
    id: 'loop-b',
    account_code: '6910',
    account_name: 'Loop B',
    account_type: 'expense',
    parent_id: 'loop-a',
  },
];

const BALANCES = new Map([
  ['cash', 10],
  ['bank', 900],
  ['till', 0],
  ['ar', 250],
  ['ap', 300],
  ['sales', 1200],
  ['rent', 400],
]);

describe('chart of accounts tree', () => {
  it('groups by type in statement order and rolls balances up to parents', () => {
    const groups = buildAccountTree(ACCOUNTS, BALANCES);
    expect(groups.map((g) => g.type)).toEqual(['asset', 'liability', 'revenue', 'expense']);
    const assets = groups[0]!;
    expect(assets.roots.map((n) => n.id)).toEqual(['cash', 'ar']);
    expect(assets.roots[0]!.children.map((n) => n.id)).toEqual(['bank', 'till']);
    expect(assets.roots[0]!.total).toBe(910);
    expect(assets.total).toBe(1160);
    expect(assets.count).toBe(4);
    expect(groups[2]!.roots.map((n) => n.id)).toEqual(['sales']);
  });

  it('breaks parent cycles instead of looping', () => {
    const expenses = buildAccountTree(ACCOUNTS, BALANCES).find((g) => g.type === 'expense')!;
    expect(expenses.roots.map((n) => n.id)).toEqual(['rent', 'loop-a', 'loop-b']);
  });

  it('draws rows depth first and honors collapsed branches and groups', () => {
    const groups = buildAccountTree(ACCOUNTS, BALANCES);
    const open = visibleRows(groups, { collapsed: new Set() });
    expect(
      open.map((r) => (r.kind === 'group' ? `#${r.group.type}` : `${r.depth}:${r.node.id}`)),
    ).toEqual([
      '#asset',
      '0:cash',
      '1:bank',
      '1:till',
      '0:ar',
      '#liability',
      '0:ap',
      '#revenue',
      '0:sales',
      '#expense',
      '0:rent',
      '0:loop-a',
      '0:loop-b',
    ]);
    const folded = visibleRows(groups, { collapsed: new Set(['cash', 'type:expense']) });
    expect(folded.filter((r) => r.kind === 'account').map((r) => r.node.id)).toEqual([
      'cash',
      'ar',
      'ap',
      'sales',
    ]);
  });

  it('opens the branches that hold a search match and marks their ancestors as context', () => {
    const groups = buildAccountTree(ACCOUNTS, BALANCES);
    const rows = visibleRows(groups, { collapsed: new Set(['cash']), query: 'main' });
    expect(rows.map((r) => (r.kind === 'group' ? `#${r.group.type}` : r.node.id))).toEqual([
      '#asset',
      'cash',
      'bank',
    ]);
    const cash = rows[1];
    expect(cash?.kind === 'account' && cash.context).toBe(true);
  });

  it('hides inactive and zero-balance accounts on request', () => {
    const groups = buildAccountTree(ACCOUNTS, BALANCES);
    const ids = (rows: ReturnType<typeof visibleRows>) =>
      rows.filter((r) => r.kind === 'account').map((r) => r.node.id);
    expect(ids(visibleRows(groups, { collapsed: new Set(), hideInactive: true }))).not.toContain(
      'till',
    );
    expect(ids(visibleRows(groups, { collapsed: new Set(), hideZero: true }))).toEqual([
      'cash',
      'bank',
      'ar',
      'ap',
      'sales',
      'rent',
    ]);
  });

  it('keeps offsetting child balances visible at three-decimal currency precision', () => {
    const groups = buildAccountTree(
      [
        { id: 'root', account_type: 'asset' },
        { id: 'a', account_type: 'asset', parent_id: 'root' },
        { id: 'b', account_type: 'asset', parent_id: 'root' },
      ],
      new Map([
        ['a', 0.001],
        ['b', -0.001],
      ]),
    );
    const visible = visibleRows(groups, { collapsed: new Set(), decimals: 3, hideZero: true });
    expect(visible.filter((r) => r.kind === 'account')).toHaveLength(3);
    const negative = visibleRows(groups, {
      collapsed: new Set(['root']),
      decimals: 3,
      side: 'negative',
    });
    expect(negative.flatMap((r) => (r.kind === 'account' ? [r.node.id] : []))).toEqual([
      'root',
      'b',
    ]);
  });

  it('lists the branches collapse-all folds and signs balances by normal side', () => {
    expect(branchIds(buildAccountTree(ACCOUNTS, BALANCES))).toEqual(['cash']);
    expect(normalBalance('asset', 50)).toBe(50);
    expect(normalBalance('revenue', -50)).toBe(50);
  });
});
