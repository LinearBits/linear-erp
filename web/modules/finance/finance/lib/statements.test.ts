import { describe, expect, it } from 'vitest';
import { balanceFromTrialBalance, normalSide, runningLedger } from './ledger';
import { balanceSheetLines, cashFlowLines, profitLossLines, statementCsv } from './statementLines';
import {
  currentRatio,
  groupAccounts,
  percentChange,
  revenueExpensePoint,
  type BalanceSheet,
  type CashFlow,
  type ProfitLoss,
  type StatementAccount,
} from './statements';

function profitLoss(overrides: Partial<ProfitLoss> = {}): ProfitLoss {
  return {
    revenue: { sales: 1000, service_income: 0, other_income: 50 },
    expenses: { salaries: 200, rent: 100, utilities: 0, marketing: 0, depreciation: 0, other: 30 },
    total_revenue: 1050,
    total_cogs: 400,
    gross_profit: 650,
    total_expenses: 330,
    net_profit: 320,
    gross_margin: 61.9,
    net_margin: 30.5,
    accounts: null,
    date_from: '2026-11-01',
    date_to: '2026-11-28',
    ...overrides,
  };
}

function account(partial: Partial<StatementAccount>): StatementAccount {
  return {
    account_id: 'a',
    account_code: '1000',
    account_name: 'Cash',
    account_type: 'asset',
    account_subtype: 'cash',
    debit: 0,
    credit: 0,
    balance: 0,
    ...partial,
  };
}

describe('statements', () => {
  it('computes percent change and refuses a zero base', () => {
    expect(percentChange(150, 100)).toBe(50);
    expect(percentChange(-50, -100)).toBe(50);
    expect(percentChange(10, 0)).toBeNull();
    expect(percentChange(10, null)).toBeNull();
  });

  it('retains small account balances and comparison bases at three decimals', () => {
    expect(percentChange(0.002, 0.001, 3)).toBe(100);
    expect(groupAccounts([account({ balance: 0.001 })], 3)[0]?.total).toBe(0.001);
    expect(
      currentRatio(
        { total_current_assets: 0.005, total_current_liabilities: 0.001 } as BalanceSheet,
        3,
      ),
    ).toBe(5);
  });

  it('shows sub-cent revenue and the change at three-decimal precision', () => {
    const current = profitLoss({ revenue: { sales: 1, service_income: 0.002, other_income: 0 } });
    const previous = profitLoss({ revenue: { sales: 1, service_income: 0.001, other_income: 0 } });
    expect(
      profitLossLines(current, previous, 3).find((line) => line.key === 'service'),
    ).toMatchObject({
      current: 0.002,
      previous: 0.001,
      change: 100,
    });
  });

  it('exports the monetary change even when a percentage is undefined', () => {
    const lines = profitLossLines(profitLoss(), profitLoss({ total_revenue: 0 }));
    const csv = statementCsv(lines, { current: 'Nov', previous: 'Oct', showAmountChange: true });
    expect(csv.header).toEqual(['Line', 'Nov', 'Oct', 'Change amount']);
    expect(csv.rows.find((row) => row[0] === 'Total revenue')).toEqual([
      'Total revenue',
      '1050.00',
      '0.00',
      '1050.00',
    ]);
  });

  it('lays out profit and loss, hiding empty optional lines', () => {
    const lines = profitLossLines(
      profitLoss(),
      profitLoss({ total_revenue: 700, net_profit: 400 }),
    );
    const keys = lines.map((l) => l.key);
    expect(keys).toContain('other-income');
    expect(keys).not.toContain('service');
    expect(keys).not.toContain('utilities');
    expect(keys[0]).toBe('revenue');
    expect(keys[keys.length - 1]).toBe('net-profit');
    const revenue = lines.find((l) => l.key === 'total-revenue');
    expect(revenue).toMatchObject({ current: 1050, previous: 700, change: 50 });
    expect(lines.find((l) => l.key === 'net-profit')?.change).toBe(-20);
    expect(lines.find((l) => l.key === 'cogs')?.costly).toBe(true);
    expect(lines.find((l) => l.key === 'revenue')).toMatchObject({
      kind: 'heading',
      current: null,
    });
    expect(profitLossLines(profitLoss())[1]?.previous).toBeNull();
  });

  it('lays out the balance sheet and cash flow', () => {
    const sheet = {
      assets: {
        current: { cash: 500, receivables: 200, inventory: 0, prepaid: 0, other: 0 },
        fixed: { property: 0, accumulated_depreciation: 0 },
      },
      liabilities: {
        current: { payables: 150, accrued: 0, other: 0 },
        long_term: { long_term_debt: 0 },
      },
      equity: { capital: 400, retained_earnings: 0, other: 0, current_year_profit: 150 },
      total_current_assets: 700,
      total_fixed_assets: 0,
      total_assets: 700,
      total_current_liabilities: 150,
      total_long_term_liabilities: 0,
      total_liabilities: 150,
      total_equity: 550,
      total_liabilities_and_equity: 700,
      difference: 0,
      is_balanced: true,
      unclassified: null,
      accounts: null,
      fiscal_year_start: '2026-01-01',
      date_to: '2026-11-28',
    } satisfies BalanceSheet;
    const keys = balanceSheetLines(sheet).map((l) => l.key);
    expect(keys).toEqual([
      'assets',
      'cash',
      'receivables',
      'current-assets',
      'total-assets',
      'liabilities',
      'payables',
      'current-liabilities',
      'total-liabilities',
      'equity',
      'capital',
      'retained',
      'year-profit',
      'total-equity',
      'total-le',
    ]);
    expect(currentRatio(sheet)).toBeCloseTo(4.667, 2);
    expect(currentRatio({ ...sheet, total_current_liabilities: 0 })).toBeNull();

    const flow: CashFlow = {
      operating: {
        net_income: 100,
        depreciation: 0,
        receivables: -20,
        inventory: 0,
        payables: 10,
        other_working_capital: 0,
        total: 90,
      },
      investing: { fixed_assets: -40, total: -40 },
      financing: { debt: 0, equity: 0, total: 0 },
      net_cash_change: 50,
      opening_cash: 200,
      closing_cash: 250,
      date_from: '2026-11-01',
      date_to: '2026-11-28',
    };
    const flowLines = cashFlowLines(flow);
    expect(flowLines.find((l) => l.key === 'closing')?.current).toBe(250);
    expect(flowLines.some((l) => l.key === 'depreciation')).toBe(false);
  });

  it('exports statement lines as CSV rows', () => {
    const lines = profitLossLines(profitLoss(), profitLoss({ total_revenue: 700 }));
    const csv = statementCsv(lines, { current: 'Nov 2026', previous: 'Oct 2026' });
    expect(csv.header).toEqual(['Line', 'Nov 2026', 'Oct 2026', 'Change %']);
    expect(csv.rows[0]).toEqual(['REVENUE', '', '', '']);
    expect(csv.rows.find((r) => r[0] === 'Total revenue')).toEqual([
      'Total revenue',
      '1050.00',
      '700.00',
      '50.0',
    ]);
    expect(statementCsv(lines, { current: 'Nov' }).header).toEqual(['Line', 'Nov']);
  });

  it('writes CSV amounts with the currency’s own decimals (fils are not dropped)', () => {
    const lines = profitLossLines(profitLoss({ total_revenue: 1050.125 }));
    const kwd = statementCsv(lines, { current: 'Nov' }, 3);
    expect(kwd.rows.find((r) => r[0] === 'Total revenue')).toEqual(['Total revenue', '1050.125']);
  });

  it('groups accounts by type in statement order', () => {
    const groups = groupAccounts([
      account({ account_id: 'r', account_type: 'revenue', account_code: '4000', balance: 900 }),
      account({ account_id: 'c2', account_code: '1010', balance: 50 }),
      account({ account_id: 'c1', account_code: '1000', balance: 100 }),
      account({ account_id: 'z', account_type: 'expense', balance: 0, debit: 10, credit: 10 }),
    ]);
    expect(groups.map((g) => g.type)).toEqual(['asset', 'revenue']);
    expect(groups[0]?.accounts.map((a) => a.account_id)).toEqual(['c1', 'c2']);
    expect(groups[0]?.total).toBe(150);
  });

  it('builds a revenue and expenses point', () => {
    const point = revenueExpensePoint(
      { key: 'k', label: 'Nov', from: '2026-11-01', to: '2026-11-28' },
      profitLoss(),
    );
    expect(point).toMatchObject({ revenue: 1050, expenses: 730, net: 320 });
    expect(revenueExpensePoint({ key: 'k', label: 'Nov', from: '', to: '' }, null).net).toBe(0);
  });
});

describe('account ledger', () => {
  it('keeps balances on the normal side', () => {
    expect(normalSide('asset')).toBe('debit');
    expect(normalSide('Expense')).toBe('debit');
    expect(normalSide('revenue')).toBe('credit');
    expect(normalSide(undefined)).toBe('credit');
    expect(balanceFromTrialBalance({ debit_balance: 0, credit_balance: 120 }, 'credit')).toBe(120);
    expect(balanceFromTrialBalance({ debit_balance: 0, credit_balance: 120 }, 'debit')).toBe(-120);
    expect(balanceFromTrialBalance(undefined, 'debit')).toBe(0);
  });

  it('runs a balance through the period', () => {
    const ledger = runningLedger(
      [
        { id: '1', transaction_date: '2026-11-02', debit: 100, credit: 0, notes: 'Sale' },
        { id: '2', transaction_date: '2026-11-03T00:00:00Z', debit: '0', credit: '30' },
        { id: '3', transaction_date: '2026-11-04', debit: 5, credit: 0, description: 'Memo' },
      ],
      50,
      'debit',
    );
    expect(ledger.rows.map((r) => r.balance)).toEqual([150, 120, 125]);
    expect(ledger.rows[1]?.date).toBe('2026-11-03');
    expect(ledger.rows[2]?.memo).toBe('Memo');
    expect(ledger).toMatchObject({ opening: 50, totalDebit: 105, totalCredit: 30, closing: 125 });
    expect(runningLedger([], 10, 'credit').closing).toBe(10);
  });
});
