/**
 * The financial statements the reports functions compute from the posted
 * ledger (`getProfitLoss`, `getBalanceSheet`, `getCashFlow`,
 * `getTrialBalance`), and the figures read from them. Their statement lines
 * are in `statementLines.ts`.
 */

/** One account's posted totals; `balance` is on the account's normal side. */
export interface StatementAccount {
  readonly account_id: string;
  readonly account_code: string;
  readonly account_name: string;
  readonly account_type: string;
  readonly account_subtype: string;
  readonly debit: number;
  readonly credit: number;
  readonly balance: number;
}

export interface ProfitLoss {
  readonly revenue: {
    readonly sales: number;
    readonly service_income: number;
    readonly other_income: number;
  };
  readonly expenses: {
    readonly salaries: number;
    readonly rent: number;
    readonly utilities: number;
    readonly marketing: number;
    readonly depreciation: number;
    readonly other: number;
  };
  readonly total_revenue: number;
  readonly total_cogs: number;
  readonly gross_profit: number;
  /** Operating expenses, cost of sales excluded. */
  readonly total_expenses: number;
  readonly net_profit: number;
  /** Percent of revenue. */
  readonly gross_margin: number;
  readonly net_margin: number;
  readonly accounts: readonly StatementAccount[] | null;
  readonly date_from: string;
  readonly date_to: string;
}

export interface BalanceSheet {
  readonly assets: {
    readonly current: {
      readonly cash: number;
      readonly receivables: number;
      readonly inventory: number;
      readonly prepaid: number;
      readonly other: number;
    };
    readonly fixed: { readonly property: number; readonly accumulated_depreciation: number };
  };
  readonly liabilities: {
    readonly current: {
      readonly payables: number;
      readonly accrued: number;
      readonly other: number;
    };
    readonly long_term: { readonly long_term_debt: number };
  };
  readonly equity: {
    readonly capital: number;
    readonly retained_earnings: number;
    readonly other: number;
    readonly current_year_profit: number;
  };
  readonly total_current_assets: number;
  readonly total_fixed_assets: number;
  readonly total_assets: number;
  readonly total_current_liabilities: number;
  readonly total_long_term_liabilities: number;
  readonly total_liabilities: number;
  readonly total_equity: number;
  readonly total_liabilities_and_equity: number;
  /** Assets less liabilities and equity; zero for a balanced ledger. */
  readonly difference: number;
  readonly is_balanced: boolean;
  /** Accounts with postings whose type no section takes. */
  readonly unclassified: readonly StatementAccount[] | null;
  readonly accounts: readonly StatementAccount[] | null;
  readonly fiscal_year_start: string;
  readonly date_to: string;
}

export interface CashFlow {
  readonly operating: {
    readonly net_income: number;
    readonly depreciation: number;
    readonly receivables: number;
    readonly inventory: number;
    readonly payables: number;
    readonly other_working_capital: number;
    readonly total: number;
  };
  readonly investing: { readonly fixed_assets: number; readonly total: number };
  readonly financing: { readonly debt: number; readonly equity: number; readonly total: number };
  readonly net_cash_change: number;
  readonly opening_cash: number;
  readonly closing_cash: number;
  readonly date_from: string;
  readonly date_to: string;
}

/** Check the displayed amounts in minor units, keeping the reported cash figures intact. */
export function cashMovementDifferences(flow: CashFlow, decimals: number) {
  const scale = 10 ** decimals;
  const minor = (value: number | undefined) => Math.round(num(value) * scale);
  const net = minor(flow.net_cash_change);
  const activities =
    minor(flow.operating?.total) + minor(flow.investing?.total) + minor(flow.financing?.total);
  return {
    activities: Math.abs(activities - net) / scale,
    closing: Math.abs(minor(flow.opening_cash) + net - minor(flow.closing_cash)) / scale,
  };
}

/** One account's balance on its debit or credit side (`getTrialBalance`). */
export interface TrialBalanceRow extends StatementAccount {
  readonly debit_balance: number;
  readonly credit_balance: number;
}

export interface TrialBalance {
  readonly rows: readonly TrialBalanceRow[] | null;
  readonly total_debit: number;
  readonly total_credit: number;
  readonly difference: number;
  readonly is_balanced: boolean;
}

/** A number from a loosely typed server value; anything else is 0. */
export function num(value: unknown): number {
  const n = typeof value === 'number' ? value : Number(value);
  return Number.isFinite(n) ? n : 0;
}

/** Percent change from `previous` to `current`; null when there is nothing to compare with. */
export function percentChange(
  current: number,
  previous: number | null | undefined,
  decimals = 2,
): number | null {
  if (previous === null || previous === undefined || !Number.isFinite(previous)) return null;
  if (Math.abs(previous) < 0.5 / 10 ** decimals) return null;
  return ((current - previous) / Math.abs(previous)) * 100;
}

const TYPE_ORDER = ['asset', 'liability', 'equity', 'revenue', 'expense'];
const TYPE_LABELS: Readonly<Record<string, string>> = {
  asset: 'Assets',
  liability: 'Liabilities',
  equity: 'Equity',
  revenue: 'Revenue',
  expense: 'Expenses',
};

export interface AccountGroup {
  readonly type: string;
  readonly label: string;
  readonly accounts: readonly StatementAccount[];
  readonly total: number;
}

/** Accounts with a balance, grouped by type in statement order, by code inside a group. */
export function groupAccounts(
  accounts: readonly StatementAccount[] | null | undefined,
  decimals = 2,
): AccountGroup[] {
  const groups = new Map<string, StatementAccount[]>();
  const threshold = 0.5 / 10 ** decimals;
  for (const account of accounts ?? []) {
    if (
      Math.abs(num(account.balance)) < threshold &&
      Math.abs(num(account.debit) - num(account.credit)) < threshold
    ) {
      continue;
    }
    const type = (account.account_type || 'other').toLowerCase();
    const list = groups.get(type) ?? [];
    list.push(account);
    groups.set(type, list);
  }
  const rank = (type: string) => {
    const i = TYPE_ORDER.indexOf(type);
    return i === -1 ? TYPE_ORDER.length : i;
  };
  return [...groups.entries()]
    .sort(([a], [b]) => rank(a) - rank(b) || a.localeCompare(b))
    .map(([type, list]) => ({
      type,
      label: TYPE_LABELS[type] ?? 'Other',
      accounts: [...list].sort((a, b) =>
        (a.account_code || a.account_name).localeCompare(
          b.account_code || b.account_name,
          undefined,
          {
            numeric: true,
          },
        ),
      ),
      total: list.reduce((sum, a) => sum + num(a.balance), 0),
    }));
}

export interface RevenueExpensePoint {
  readonly key: string;
  readonly label: string;
  readonly from: string;
  readonly to: string;
  readonly revenue: number;
  /** Cost of sales plus operating expenses. */
  readonly expenses: number;
  readonly net: number;
}

/** A trend point from one window's profit and loss. */
export function revenueExpensePoint(
  window: {
    readonly key: string;
    readonly label: string;
    readonly from: string;
    readonly to: string;
  },
  statement: ProfitLoss | null | undefined,
): RevenueExpensePoint {
  const revenue = num(statement?.total_revenue);
  const expenses = num(statement?.total_cogs) + num(statement?.total_expenses);
  return {
    key: window.key,
    label: window.label,
    from: window.from,
    to: window.to,
    revenue,
    expenses,
    net: statement ? num(statement.net_profit) : revenue - expenses,
  };
}

/** Current assets over current liabilities; null with no current liabilities. */
export function currentRatio(sheet: BalanceSheet | null | undefined, decimals = 2): number | null {
  const liabilities = num(sheet?.total_current_liabilities);
  return Math.abs(liabilities) < 0.5 / 10 ** decimals
    ? null
    : num(sheet?.total_current_assets) / liabilities;
}
