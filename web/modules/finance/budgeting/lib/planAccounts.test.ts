import { describe, expect, it } from 'vitest';
import { buildBudgetGrid } from './budgetGrid';
import { accountLabelOf, addableAccounts, planRows, readAccounts } from './planAccounts';

const ACCOUNTS = readAccounts([
  { id: 'rent', account_code: '6100', account_name: 'Rent', account_type: 'Expense' },
  { id: 'ads', account_code: '6020', account_name: 'Ads', account_type: 'expense' },
  { id: 'sales', account_code: '4000', account_name: 'Sales', account_type: 'revenue' },
  { id: 'cash', account_code: '1000', account_name: 'Cash', account_type: 'asset' },
  {
    id: 'old',
    account_code: '6900',
    account_name: 'Old',
    account_type: 'expense',
    is_active: false,
  },
  { account_code: '9999', account_name: 'No id' },
]);

const GRID = buildBudgetGrid([], 'b', 2026, ['rent', 'sales', 'cash', 'ghost']);

describe('planner accounts', () => {
  it('reads accounts with a label and a lower-case type', () => {
    expect(ACCOUNTS.size).toBe(5);
    expect(ACCOUNTS.get('rent')).toEqual({
      id: 'rent',
      label: '6100 Rent',
      type: 'expense',
      active: true,
    });
    expect(accountLabelOf(ACCOUNTS, 'ghost')).toBe('Unknown account');
  });

  it('keeps the rows of the chosen kind, by account code', () => {
    const ids = (kind: 'expense' | 'revenue' | 'all') =>
      planRows(GRID.rows, ACCOUNTS, kind).map((r) => r.accountId);
    expect(ids('expense')).toEqual(['rent']);
    expect(ids('revenue')).toEqual(['sales']);
    expect(ids('all')).toEqual(['cash', 'sales', 'rent', 'ghost']);
  });

  it('narrows the rows to accounts whose label holds the search', () => {
    const ids = (query: string) =>
      planRows(GRID.rows, ACCOUNTS, 'all', query).map((r) => r.accountId);
    expect(ids('rent')).toEqual(['rent']);
    expect(ids('4000')).toEqual(['sales']);
    expect(ids('unknown')).toEqual(['ghost']);
    expect(ids('  ')).toEqual(['cash', 'sales', 'rent', 'ghost']);
    expect(ids('nothing')).toEqual([]);
  });

  it('offers active accounts of the kind that are not planned yet', () => {
    const ids = (kind: 'expense' | 'revenue' | 'all') =>
      addableAccounts(ACCOUNTS, GRID.rows, kind).map((a) => a.id);
    expect(ids('expense')).toEqual(['ads']);
    expect(ids('revenue')).toEqual([]);
    expect(ids('all')).toEqual(['ads']);
  });
});
