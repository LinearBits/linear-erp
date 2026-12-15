// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const mocks = vi.hoisted(() => {
  const answers: Record<string, unknown> = {};
  const failing = new Set<string>();
  const resource = (key: string | null) => {
    const name =
      key === null
        ? undefined
        : Object.keys(answers)
            .filter((prefix) => key.startsWith(prefix))
            .sort((a, b) => b.length - a.length)[0];
    const failed = name !== undefined && failing.has(name);
    return {
      data: name && !failed ? answers[name] : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      reload: () => undefined,
      updatedAt: name && !failed ? Date.now() - 60_000 : null,
    };
  };
  return { answers, failing, resource };
});

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: () => undefined,
  useErpResource: (key: string | null) => mocks.resource(key),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: async () => ({}),
  listEntities: async () => ({ items: [], total: 0, hasMore: false }),
  getEntity: async () => ({}),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
  useErpBootstrap: () => ({ data: { enabledModules: new Set<string>() } }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import AccountLedgerPage from './AccountLedgerPage';
import BalanceSheetPage from './BalanceSheetPage';
import CashFlowPage from './CashFlowPage';
import CostCenterSpendPage from './CostCenterSpendPage';
import ProfitLossPage from './ProfitLossPage';
import StatementsHubPage from './StatementsHubPage';
import { rangeTitle } from '../lib/periods';

const ACCOUNTS = [
  {
    account_id: 'a1',
    account_code: '1000',
    account_name: 'Cash',
    account_type: 'asset',
    account_subtype: 'cash',
    debit: 900,
    credit: 100,
    balance: 800,
  },
  {
    account_id: 'a2',
    account_code: '4000',
    account_name: 'Sales',
    account_type: 'revenue',
    account_subtype: 'sales_revenue',
    debit: 0,
    credit: 1200,
    balance: 1200,
  },
];

const PROFIT_LOSS = {
  revenue: { sales: 1200, service_income: 0, other_income: 0 },
  expenses: { salaries: 300, rent: 100, utilities: 0, marketing: 0, depreciation: 0, other: 0 },
  total_revenue: 1200,
  total_cogs: 200,
  gross_profit: 1000,
  total_expenses: 400,
  net_profit: 600,
  gross_margin: 83.3,
  net_margin: 50,
  accounts: ACCOUNTS,
  date_from: '2026-11-01',
  date_to: '2026-11-30',
};

const BALANCE_SHEET = {
  assets: {
    current: { cash: 800, receivables: 200, inventory: 0, prepaid: 0, other: 0 },
    fixed: { property: 0, accumulated_depreciation: 0 },
  },
  liabilities: {
    current: { payables: 100, accrued: 0, other: 0 },
    long_term: { long_term_debt: 0 },
  },
  equity: { capital: 300, retained_earnings: 0, other: 0, current_year_profit: 600 },
  total_current_assets: 1000,
  total_fixed_assets: 0,
  total_assets: 1000,
  total_current_liabilities: 100,
  total_long_term_liabilities: 0,
  total_liabilities: 100,
  total_equity: 900,
  total_liabilities_and_equity: 1000,
  difference: 0,
  is_balanced: true,
  unclassified: [],
  accounts: ACCOUNTS,
  fiscal_year_start: '2026-01-01',
  date_to: '2026-11-30',
};

const CASH_FLOW = {
  operating: {
    net_income: 600,
    depreciation: 0,
    receivables: -200,
    inventory: 0,
    payables: 100,
    other_working_capital: 0,
    total: 500,
  },
  investing: { fixed_assets: 0, total: 0 },
  financing: { debt: 0, equity: 300, total: 300 },
  net_cash_change: 800,
  opening_cash: 0,
  closing_cash: 800,
  date_from: '2026-11-01',
  date_to: '2026-11-30',
};

const TRIAL_BALANCE = {
  rows: ACCOUNTS.map((a) => ({
    ...a,
    debit_balance: a.debit > a.credit ? a.debit - a.credit : 0,
    credit_balance: a.credit > a.debit ? a.credit - a.debit : 0,
  })),
  total_debit: 800,
  total_credit: 1200,
  difference: -400,
  is_balanced: false,
};

function seed() {
  mocks.answers['fn:getProfitLoss:'] = PROFIT_LOSS;
  mocks.answers['fn:getBalanceSheet:'] = BALANCE_SHEET;
  mocks.answers['fn:getCashFlow:'] = CASH_FLOW;
  mocks.answers['fn:getTrialBalance:'] = TRIAL_BALANCE;
  mocks.answers['entity:Account:finance-ledger-picker'] = {
    items: [
      { id: 'a1', account_code: '1000', account_name: 'Cash', account_type: 'asset' },
      { id: 'a2', account_code: '4000', account_name: 'Sales', account_type: 'revenue' },
    ],
    total: 2,
    hasMore: false,
  };
  mocks.answers['entity:CostCenter:finance-spend'] = {
    items: [{ id: 'cc1', code: 'CC-1', name: 'Head office', status: 'active' }],
    total: 1,
    hasMore: false,
  };
  mocks.answers['entity:Expense:finance-cost-centers'] = { items: [], total: 0, hasMore: false };
}

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{location.search}</output>;
}

function renderAt(page: ReactNode, url = '/') {
  seed();
  render(
    <MemoryRouter initialEntries={[url]}>
      {page}
      <Where />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  for (const key of Object.keys(mocks.answers)) delete mocks.answers[key];
  mocks.failing.clear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('Financial statements', () => {
  it('profit and loss shows its figures, statement, and freshness', () => {
    renderAt(<ProfitLossPage />, '/?from=2026-11-01&to=2026-11-30');
    expect(screen.getByRole('table', { name: 'Profit and loss' })).toBeTruthy();
    expect(screen.getAllByText('Net profit').length).toBeGreaterThan(0);
    expect(screen.getByText(/Updated/)).toBeTruthy();
  });

  it('profit and loss says nothing is loading while the period is invalid', () => {
    renderAt(<ProfitLossPage />, '/?from=2026-11-30&to=2026-11-01');
    expect(screen.getByRole('alert').textContent).toContain('The start is after the end.');
    expect(screen.queryByRole('status', { name: 'Loading figures' })).toBeNull();
  });

  it('balance sheet shows both sides and that they balance', () => {
    renderAt(<BalanceSheetPage />, '/?as_of=2026-11-30');
    expect(screen.getByRole('table', { name: 'Balance sheet' })).toBeTruthy();
    expect(screen.getByText('Balanced')).toBeTruthy();
  });

  it('balance sheet opens an account ledger for the year to its day', () => {
    renderAt(<BalanceSheetPage />, '/?as_of=2026-11-30');
    fireEvent.click(screen.getByRole('button', { name: /Accounts behind the figures/ }));
    const link = screen.getAllByRole('link').find((l) => l.textContent?.includes('Sales'));
    const href = new URL(link?.getAttribute('href') ?? '', 'http://x');
    expect(href.searchParams.get('from')).toBe(BALANCE_SHEET.fiscal_year_start);
    expect(href.searchParams.get('to')).toBe('2026-11-30');
  });

  it('balance sheet failure offers a retry', () => {
    seed();
    mocks.failing.add('fn:getBalanceSheet:');
    render(
      <MemoryRouter>
        <BalanceSheetPage />
      </MemoryRouter>,
    );
    expect(screen.getAllByRole('alert')[0]?.textContent).toContain(
      'Could not load the balance sheet',
    );
  });

  it('cash flow shows the statement and the split by activity', () => {
    renderAt(<CashFlowPage />, '/?from=2026-11-01&to=2026-11-30');
    expect(screen.getByRole('table', { name: 'Cash flow' })).toBeTruthy();
    expect(screen.getAllByText('Operations').length).toBeGreaterThan(0);
  });

  it('the statements hub shows each report with its figure and the period for print', () => {
    renderAt(<StatementsHubPage />, '/?from=2026-11-01&to=2026-11-30');
    const list = screen.getByRole('list', { name: 'Finance reports' });
    expect(within(list).getByText('Profit and loss')).toBeTruthy();
    expect(within(list).getByText('Trial balance')).toBeTruthy();
    const params = screen.getByRole('group', { name: 'Period controls' });
    expect(params.getAttribute('data-print')).toBe('params');
    expect(within(params).getByText(rangeTitle('2026-11-01', '2026-11-30'))).toBeTruthy();
  });
});

describe('Account ledger', () => {
  it('lists every account’s movement, sortable, and opens one', () => {
    renderAt(<AccountLedgerPage />, '/?from=2026-11-01&to=2026-11-30');
    const table = screen.getByRole('table', { name: 'Movement per account' });
    fireEvent.click(within(table).getByRole('button', { name: /Net/ }));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toContain('sort=net');
    fireEvent.click(within(table).getByText('Sales'));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toContain('account=a2');
    fireEvent.click(screen.getByRole('button', { name: 'All accounts' }));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toContain('sort=net');
  });
});

describe('Spend by cost center', () => {
  it('lists the cost centers and offers them all back when the filter hides every one', () => {
    renderAt(<CostCenterSpendPage />, '/?from=2026-01-01&to=2026-11-30');
    expect(screen.getByRole('table', { name: 'Spend by cost center' })).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Only with spend or budget' }));
    expect(screen.getByText('No cost center has spend or a budget')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show every cost center' }));
    expect(screen.getByRole('table', { name: 'Spend by cost center' })).toBeTruthy();
  });

  it('reads the expenses of its own period and says when it could not read them all', () => {
    seed();
    mocks.answers['entity:Expense:finance-cost-centers:2025-01-01:2025-03-31'] = {
      items: [
        {
          id: 'e1',
          paid_by: 'x',
          amount: 70,
          expense_date: '2025-02-03T00:00:00Z',
          status: 'paid',
        },
      ],
      total: 30_000,
    };
    render(
      <MemoryRouter initialEntries={['/?from=2025-01-01&to=2025-03-31']}>
        <CostCenterSpendPage />
      </MemoryRouter>,
    );
    const figures = screen.getByLabelText('Cost center spend');
    expect(within(figures).getByText('$70.00')).toBeTruthy();
    expect(screen.getByText(/Showing 1 of 30,000 expenses, the newest first\./)).toBeTruthy();
  });
});
