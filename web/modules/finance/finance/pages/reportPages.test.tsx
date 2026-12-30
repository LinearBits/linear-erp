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
import ConsolidatedPage from './ConsolidatedPage';
import CostCenterProfitPage from './CostCenterProfitPage';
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
  it('shows margin changes in percentage points and allows monetary comparisons in profit and loss', () => {
    mocks.answers['fn:getProfitLoss:2026-10-01:2026-10-31'] = {
      ...PROFIT_LOSS,
      net_margin: 45,
      gross_margin: 80,
      total_revenue: 1000,
    };
    renderAt(<ProfitLossPage />, '/?from=2026-11-01&to=2026-11-30');
    expect(screen.getByText(/\+5\.0 percentage points/)).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Show amount changes' }));
    const table = within(screen.getByRole('table', { name: 'Profit and loss' }));
    expect(table.getByRole('columnheader', { name: 'Change amount' })).toBeTruthy();
    expect(table.getByRole('row', { name: /^Total revenue/ }).textContent).toContain('$200.00');
    fireEvent.click(screen.getByRole('button', { name: /Accounts behind the figures/ }));
    expect(screen.getByRole('searchbox', { name: 'Find accounts' })).toBeTruthy();
  });

  it('does not claim a zero margin on a period with no revenue', () => {
    mocks.answers['fn:getProfitLoss:2026-11-01:2026-11-30'] = {
      ...PROFIT_LOSS,
      total_revenue: 0,
      gross_margin: 0,
      net_margin: 0,
    };
    renderAt(<ProfitLossPage />, '/?from=2026-11-01&to=2026-11-30');
    expect(screen.getByText('No revenue for a margin')).toBeTruthy();
  });

  it('shows previous activity totals and amount changes in cash flow', () => {
    mocks.answers['fn:getCashFlow:2026-10-01:2026-10-31'] = {
      ...CASH_FLOW,
      operating: { ...CASH_FLOW.operating, total: 100 },
    };
    renderAt(<CashFlowPage />, '/?from=2026-11-01&to=2026-11-30');
    expect(screen.getByText('Previously $100.00')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Show amount changes' }));
    const table = within(screen.getByRole('table', { name: 'Cash flow' }));
    expect(table.getByRole('row', { name: /^Cash from operations/ }).textContent).toContain(
      '$400.00',
    );
    expect(screen.getByText('Cash movement reconciles')).toBeTruthy();
  });

  it('flags an inconsistent closing balance without replacing server figures', () => {
    mocks.answers['fn:getCashFlow:2026-11-01:2026-11-30'] = { ...CASH_FLOW, closing_cash: 799 };
    renderAt(<CashFlowPage />, '/?from=2026-11-01&to=2026-11-30&compare=off');
    expect(screen.getByText(/Closing cash differs by \$1\.00/)).toBeTruthy();
    expect(screen.getByRole('table').textContent).toContain('$799.00');
  });

  it('recognizes no cash movement without calling it an increase', () => {
    mocks.answers['fn:getCashFlow:2026-11-01:2026-11-30'] = {
      ...CASH_FLOW,
      closing_cash: 0,
      net_cash_change: 0,
      operating: { ...CASH_FLOW.operating, total: 0 },
      financing: { ...CASH_FLOW.financing, total: 0 },
    };
    renderAt(<CashFlowPage />, '/?from=2026-11-01&to=2026-11-30&compare=off');
    expect(screen.getByText('No net change')).toBeTruthy();
    expect(screen.queryByText('Up $0.00')).toBeNull();
  });

  it('compares a chosen date and shows the money change from a zero base', () => {
    mocks.answers['fn:getBalanceSheet::2026-05-15'] = {
      ...BALANCE_SHEET,
      assets: { ...BALANCE_SHEET.assets, current: { ...BALANCE_SHEET.assets.current, cash: 0 } },
    };
    renderAt(<BalanceSheetPage />, '/?as_of=2026-11-30&compare=custom&against=2026-05-15');
    expect(screen.getByLabelText('Comparison date')).toHaveProperty('value', '2026-05-15');
    fireEvent.click(screen.getByRole('switch', { name: 'Show amount changes' }));
    const cash = within(screen.getByRole('table', { name: 'Balance sheet' })).getByRole('row', {
      name: /Cash & bank/,
    });
    expect(cash.textContent).toContain('$0.00');
    expect(cash.textContent?.match(/\$800\.00/g)).toHaveLength(2);
    fireEvent.change(screen.getByLabelText('Comparison date'), { target: { value: '2026-12-31' } });
    expect(screen.getByText('Choose a date before the balance sheet date.')).toBeTruthy();
    expect(screen.queryByRole('columnheader', { name: 'Change amount' })).toBeNull();
  });

  it('searches account names and codes without changing the statement', () => {
    renderAt(<BalanceSheetPage />, '/?as_of=2026-11-30');
    fireEvent.click(screen.getByRole('button', { name: /Accounts behind the figures/ }));
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find accounts' }), {
      target: { value: '4000' },
    });
    expect(screen.queryByRole('link', { name: /1000 Cash/ })).toBeNull();
    expect(screen.getByRole('link', { name: /4000 Sales/ })).toBeTruthy();
    expect(screen.getByText('Balanced')).toBeTruthy();
  });

  it('does not report a zero difference as an imbalance amount when accounts are unclassified', () => {
    mocks.answers['fn:getBalanceSheet::2026-11-30'] = {
      ...BALANCE_SHEET,
      is_balanced: false,
      unclassified: [ACCOUNTS[0]],
    };
    renderAt(<BalanceSheetPage />, '/?as_of=2026-11-30');
    expect(screen.getByText('Out of balance')).toBeTruthy();
    expect(screen.queryByText('Out by $0.00')).toBeNull();
  });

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

  it('filters statements by issues and keeps individual reports on the selected dates', () => {
    renderAt(<StatementsHubPage />, '/?from=2026-11-01&to=2026-11-30');
    fireEvent.click(screen.getByRole('button', { name: 'Needs attention' }));
    expect(screen.getByText('Trial balance')).toBeTruthy();
    expect(screen.queryByText('Profit and loss')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    fireEvent.change(screen.getByLabelText('To'), { target: { value: '2026-11-29' } });
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find finance reports' }), {
      target: { value: 'assets' },
    });
    expect(screen.getByText('No matching reports')).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find finance reports' }), {
      target: { value: 'balance sheet' },
    });
    expect(screen.getByRole('link', { name: /Balance sheet/ }).getAttribute('href')).toContain(
      'as_of=2026-11-29',
    );
  });

  it('disables the snapshot export when a headline could not be loaded', () => {
    mocks.failing.add('fn:getTrialBalance:');
    renderAt(<StatementsHubPage />, '/?from=2026-11-01&to=2026-11-30');
    expect(
      screen.getByRole('button', { name: /Download Financial statements .* as CSV/ }),
    ).toHaveProperty('disabled', true);
    const trial = screen.getByRole('link', { name: /Trial balance/ });
    expect(within(trial).getByText('Figures unavailable')).toBeTruthy();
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
  const ledgerUrl = '/?account=a1&from=2026-11-01&to=2026-11-30';
  const seedLedger = () => {
    mocks.answers['entity:TransactionLedger:account:a1:'] = {
      lines: [
        {
          id: 'a',
          transaction_date: '2026-11-05',
          reference_number: 'J-1',
          debit: 30,
          notes: 'Deposit',
        },
        {
          id: 'b',
          transaction_date: '2026-11-06',
          reference_number: 'J-2',
          credit: 10,
          notes: 'Refund',
        },
      ],
      total: 2,
      truncated: false,
    };
  };

  it('keeps the original running balance when filtering to one side and one journal', () => {
    seedLedger();
    renderAt(<AccountLedgerPage />, ledgerUrl);
    const table = screen.getByRole('table', { name: /^Ledger of/ });
    fireEvent.change(screen.getByLabelText('Posting side'), { target: { value: 'credit' } });
    expect(within(table).queryByText('J-1')).toBeNull();
    expect(within(table).getByText('J-2').closest('tr')?.textContent).toContain('$820.00');
    expect(within(table).getByText('Total shown').closest('tr')?.textContent).toContain('$10.00');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search ledger lines' }), {
      target: { value: 'deposit' },
    });
    expect(within(table).queryByText('J-2')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear line filters' }));
    expect(within(table).getByText('Opening balance')).toBeTruthy();
    expect(within(table).getByText('J-1')).toBeTruthy();
  });

  it('does not display or export a zero opening balance when the trial balance fails', () => {
    seedLedger();
    mocks.failing.add('fn:getTrialBalance:');
    renderAt(<AccountLedgerPage />, ledgerUrl);
    expect(screen.getByText("Could not load this account's ledger")).toBeTruthy();
    expect(screen.queryByRole('table', { name: /^Ledger of/ })).toBeNull();
    expect(screen.getByRole('button', { name: /CSV/ })).toHaveProperty('disabled', true);
  });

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

const part = (sales: number, rent: number) => ({
  ...PROFIT_LOSS,
  revenue: { sales, service_income: 0, other_income: 0 },
  expenses: { ...PROFIT_LOSS.expenses, salaries: 0, rent },
  total_revenue: sales,
  total_cogs: 0,
  gross_profit: sales,
  total_expenses: rent,
  net_profit: sales - rent,
});

describe('Profit by cost center', () => {
  const center = (id: string, name: string, statement: object) => ({
    cost_center_id: id,
    code: id.toUpperCase(),
    name,
    kind: 'branch',
    active: true,
    statement,
  });

  it('shows direct postings and filters losses while retaining the company total', () => {
    mocks.answers['fn:getProfitLossByCostCenter:'] = {
      columns: [
        center('city', 'City', part(900, 300)),
        { ...center('kiosk', 'Kiosk', part(0, 100)), parent_id: 'city' },
        center('north', 'North', part(50, 0)),
      ],
      unassigned: part(0, 0),
      total: part(950, 400),
    };
    renderAt(<CostCenterProfitPage />, '/?from=2026-01-01&to=2026-11-30');
    const table = screen.getByRole('table', { name: 'Profit by cost center' });
    expect(within(table).getByRole('row', { name: /City/ }).textContent).toContain('$500.00');
    fireEvent.click(screen.getByRole('switch', { name: 'Direct postings only' }));
    expect(within(table).getByRole('row', { name: /City/ }).textContent).toContain('$600.00');
    fireEvent.change(screen.getByLabelText('Financial result'), { target: { value: 'loss' } });
    expect(within(table).queryByText('North')).toBeNull();
    expect(within(table).getByText('Kiosk')).toBeTruthy();
    expect(within(table).getByRole('row', { name: /Company/ }).textContent).toContain('$550.00');
    expect(
      within(screen.getByRole('table', { name: 'Statement by cost center' })).queryByText('North'),
    ).toBeNull();
  });

  it('splits the statement and adds up to the company', () => {
    mocks.answers['fn:getProfitLossByCostCenter:'] = {
      columns: [center('city', 'City', part(900, 300)), center('idle', 'Idle', part(0, 0))],
      unassigned: part(300, 100),
      total: part(1200, 400),
    };
    renderAt(<CostCenterProfitPage />, '/?from=2026-01-01&to=2026-11-30');
    const table = screen.getByRole('table', { name: 'Profit by cost center' });
    const row = (name: RegExp) => within(table).getByRole('row', { name });
    expect(within(row(/City/)).getByText('$600.00')).toBeTruthy();
    expect(within(row(/^Unassigned/)).getByText('$200.00')).toBeTruthy();
    expect(within(row(/^Company/)).getByText('$800.00')).toBeTruthy();
    const statement = screen.getByRole('table', { name: 'Statement by cost center' });
    expect(
      within(statement)
        .getAllByRole('columnheader')
        .map((h) => h.textContent),
    ).toEqual(['Line', 'City', 'Unassigned', 'Company']);
    fireEvent.click(screen.getByRole('switch', { name: 'Only with postings or a budget' }));
    expect(within(table).queryByText('Idle')).toBeNull();
  });

  it('offers them all back when the filter hides every one', () => {
    mocks.answers['fn:getProfitLossByCostCenter:'] = {
      columns: [center('idle', 'Idle', part(0, 0))],
      unassigned: part(300, 100),
      total: part(300, 100),
    };
    renderAt(<CostCenterProfitPage />, '/?from=2026-01-01&to=2026-11-30');
    if (!screen.queryByText('No cost center has postings or a budget')) {
      fireEvent.click(screen.getByRole('switch', { name: 'Only with postings or a budget' }));
    }
    expect(screen.getByText('No cost center has postings or a budget')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show every cost center' }));
    expect(screen.getByRole('table', { name: 'Profit by cost center' })).toBeTruthy();
  });
});

describe('ConsolidatedPage', () => {
  const company = (id: string, name: string, more: object = {}) => ({
    id,
    name,
    currency: 'USD',
    included: true,
    rate: 1,
    ...more,
  });
  const report = {
    currency: 'USD',
    companies: [
      company('c1', 'Main Co'),
      company('c2', 'Europe Co', { currency: 'EUR', rate: 1.2, rate_day: '2026-01-31' }),
    ],
    unreadable: 1,
    missing_rates: [],
    trial_balance: [
      {
        code: '1000',
        name: 'Cash',
        type: 'asset',
        amounts: [900, -100],
        elimination: 0,
        total: 800,
      },
      {
        code: '4000',
        name: 'Sales',
        type: 'revenue',
        amounts: [-900, 100],
        elimination: 0,
        total: -800,
      },
    ],
    total_debit: 800,
    total_credit: 800,
    profit_loss: [part(900, 300), part(300, 100)],
    total_profit_loss: part(1200, 400),
    elimination_profit_loss: part(0, 0),
    mismatches: [],
    outside_links: 0,
  };
  const show = (answer: object) => {
    mocks.answers['fn:getConsolidatedStatements:'] = answer;
    renderAt(<ConsolidatedPage />, '/?from=2026-01-01&to=2026-11-30');
  };

  it('adds the companies up and says when nothing between them is taken out', () => {
    show(report);
    expect(screen.getByText(/^Nothing is taken out for what these companies owe/)).toBeTruthy();
    expect(screen.getByText(/1 more company is left out/)).toBeTruthy();
    const statement = screen.getByRole('table', { name: 'Profit and loss of the companies' });
    expect(
      within(statement)
        .getAllByRole('columnheader')
        .map((h) => h.textContent),
    ).toEqual(['Line', 'Main Co', 'Europe Co', 'Total']);
    const balance = screen.getByRole('table', { name: 'Trial balance of the companies' });
    const total = within(balance).getByRole('row', { name: /^Total/ });
    expect(within(total).getAllByText('$800.00')).toHaveLength(2);
    expect(screen.getByLabelText('1 EUR in USD').getAttribute('placeholder')).toBe('1.2');
  });

  it('shows what is taken out between the companies and what does not match', () => {
    show({
      ...report,
      trial_balance: [
        {
          code: '1100',
          name: 'Receivable',
          type: 'asset',
          amounts: [500, 0],
          elimination: -300,
          total: 200,
        },
      ],
      elimination_profit_loss: part(-300, -300),
      mismatches: [
        {
          kind: 'invoices',
          company_id: 'c1',
          other_company_id: 'c2',
          currency: 'EUR',
          amount: 500,
          other_amount: 300,
          difference: 200,
        },
      ],
      outside_links: 1,
    });
    expect(screen.getByText(/taken out where both say the same/).textContent).toMatch(
      /still in stock is not.*left out here are still in the totals/,
    );
    const statement = screen.getByRole('table', { name: 'Profit and loss of the companies' });
    expect(
      within(statement)
        .getAllByRole('columnheader')
        .map((h) => h.textContent),
    ).toEqual(['Line', 'Main Co', 'Europe Co', 'Between them', 'Total']);
    const balance = screen.getByRole('table', { name: 'Trial balance of the companies' });
    expect(within(balance).getByText('-$300.00')).toBeTruthy();
    const mismatch = within(
      screen.getByRole('table', { name: 'Amounts that do not match' }),
    ).getByRole('row', { name: /Main Co/ });
    expect(mismatch.textContent).toBe(
      'Main CoUnpaid invoices€500.00Europe CoUnpaid bills€300.00€200.00',
    );
  });

  it('selects companies by currency and restores all companies', () => {
    show(report);
    fireEvent.click(screen.getByRole('button', { name: 'Only USD companies' }));
    expect(screen.getByRole('checkbox', { name: /Europe Co/ })).toHaveProperty('checked', false);
    fireEvent.click(screen.getByRole('button', { name: 'All companies' }));
    expect(screen.getByRole('checkbox', { name: /Europe Co/ })).toHaveProperty('checked', true);
  });

  it('filters eliminations and totals only the visible accounts', () => {
    show({
      ...report,
      trial_balance: [
        { ...report.trial_balance[0], elimination: -100, total: 700 },
        report.trial_balance[1],
      ],
    });
    fireEvent.click(screen.getByRole('switch', { name: 'Intercompany eliminations only' }));
    const balance = screen.getByRole('table', { name: 'Trial balance of the companies' });
    expect(within(balance).getByRole('row', { name: /^Filtered total/ }).textContent).toBe(
      'Filtered total$700.00$0.00',
    );
    fireEvent.change(screen.getByLabelText('Find consolidated accounts'), {
      target: { value: '4000' },
    });
    expect(screen.getByText('No matching accounts')).toBeTruthy();
    expect(screen.getByRole('button', { name: /trial balance .*CSV/ })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(
      within(screen.getByRole('table', { name: 'Trial balance of the companies' })).getByText(
        'Sales',
      ),
    ).toBeTruthy();
  });

  it('blocks both downloads for an unapplied rate and restores stored rates', () => {
    show(report);
    const field = screen.getByLabelText('1 EUR in USD');
    fireEvent.change(field, { target: { value: '0' } });
    fireEvent.blur(field);
    for (const button of screen.getAllByRole('button', { name: /CSV/ })) {
      expect(button).toHaveProperty('disabled', true);
    }
    fireEvent.click(screen.getByRole('button', { name: 'Reset rates' }));
    expect(field).toHaveProperty('value', '');
    expect(screen.getByRole('button', { name: /trial balance .*CSV/ })).toHaveProperty(
      'disabled',
      false,
    );
  });

  it('keeps at least one company ticked', () => {
    show(report);
    fireEvent.click(screen.getByRole('checkbox', { name: /Europe Co/ }));
    expect(screen.getByRole('checkbox', { name: /Europe Co/ })).toHaveProperty('checked', false);
    expect(screen.getByRole('checkbox', { name: /Main Co/ })).toHaveProperty('disabled', true);
  });

  it('asks for a rate before it adds another currency up', () => {
    show({
      ...report,
      companies: [report.companies[0], company('c2', 'Europe Co', { currency: 'EUR', rate: 0 })],
      missing_rates: ['EUR'],
      trial_balance: [],
      profit_loss: [],
    });
    expect(screen.getByText('Enter a rate for EUR to add these companies up.')).toBeTruthy();
    expect(screen.queryByRole('table')).toBeNull();
    const field = screen.getByLabelText('1 EUR in USD');
    fireEvent.change(field, { target: { value: '0' } });
    expect(screen.getByText('Enter a rate above zero.')).toBeTruthy();
    fireEvent.change(field, { target: { value: '1.3' } });
    fireEvent.blur(field);
    expect(screen.getByText('Your own rate')).toBeTruthy();
  });

  it('says when there is only one company to show', () => {
    show({ ...report, companies: [report.companies[0]], unreadable: 0 });
    expect(screen.getByText('Only one company to show')).toBeTruthy();
  });
});
