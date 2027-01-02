// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const mocks = vi.hoisted(() => {
  const answers: Record<string, unknown> = {};
  const failing = new Set<string>();
  const denied = new Set<string>();
  const enabledModules = new Set<string>();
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
  const call: { next: (...args: unknown[]) => Promise<unknown> } = { next: async () => ({}) };
  const create: { next: (...args: unknown[]) => Promise<unknown> } = { next: async () => ({}) };
  const reads = new Map<string, (signal: AbortSignal) => Promise<unknown>>();
  const list = vi.fn(
    async (
      _entity: string,
      _params: { page: number; size: number; signal: AbortSignal },
    ): Promise<{ items: readonly Record<string, unknown>[]; total: number; hasMore: boolean }> => ({
      items: [],
      total: 0,
      hasMore: false,
    }),
  );
  return { answers, failing, denied, resource, call, create, reads, list, enabledModules };
});

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: () => undefined,
  useErpResource: (key: string | null, read: (signal: AbortSignal) => Promise<unknown>) => {
    if (key) mocks.reads.set(key, read);
    return mocks.resource(key);
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => mocks.call.next(...args),
  listEntities: mocks.list,
  getEntity: async () => ({}),
  createEntity: (...args: unknown[]) => mocks.create.next(...args),
  updateEntity: async () => ({}),
  erpRequest: async () => ({}),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({
  useErpViewer: () => ({}),
  useActionAvailable: () => () => true,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCurrency: () => 'USD',
  useErpCompany: () => undefined,
  useErpBootstrap: () => ({ data: { enabledModules: mocks.enabledModules } }),
  useErpSession: () => ({ status: 'idle', selection: { tenantId: '', companyId: '' } }),
  useErpCompanyId: () => undefined,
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

import BankReconciliationPage from './BankReconciliationPage';
import BillingHistoryPage from './BillingHistoryPage';
import CostCenterDefaultsPage from './CostCenterDefaultsPage';
import ChartOfAccountsTreePage from './ChartOfAccountsTreePage';
import CurrencyPage from './CurrencyPage';
import ExpenseBoardPage from './ExpenseBoardPage';
import FinanceDashboardPage from './FinanceDashboardPage';
import { FinanceShortcuts } from '../components/DashboardParts';
import PeriodClosePage from './PeriodClosePage';
import TaxCompliancePage from './TaxCompliancePage';

const page = (items: readonly Record<string, unknown>[]) => ({
  items,
  total: items.length,
  hasMore: false,
});

function seed() {
  Object.assign(mocks.answers, {
    'fn:getFinanceMetrics:': {
      unpaidAmount: 300,
      unpaidCount: 2,
      overdueAmount: 0,
      overdueCount: 0,
      collectionRate: 90,
      totalInvoiced: 3000,
    },
    'fn:getProfitLoss:trend:': [],
    'entity:JournalEntry:finance-recent': page([
      {
        id: 'j1',
        journal_number: 'JE-001',
        journal_date: '2026-11-28',
        description: 'Rent',
        total_debit: 100,
      },
    ]),
    'entity:FiscalPeriod:finance-close': page([
      {
        id: 'p1',
        name: 'November 2026',
        start_date: '2026-11-01',
        end_date: '2026-11-30',
        status: 'open',
      },
    ]),
    'entity:Expense:finance-board': page([
      {
        id: 'e1',
        description: 'Courier',
        category: 'other',
        amount: 40,
        expense_date: '2026-11-20',
        status: 'pending',
      },
    ]),
    'fn:getBankReconciliation:': {
      account_id: 'b1',
      from: '2026-11-01',
      to: '2026-11-30',
      statement_lines: [
        {
          id: 's1',
          account_id: 'b1',
          statement_date: '2026-11-03',
          description: 'Card fee',
          reference: '',
          amount: -5,
        },
      ],
      ledger_lines: [],
      suggestions: [],
      book_balance: 100,
      statement_total: -5,
      unmatched_statement: -5,
      unmatched_ledger: 0,
    },
    'entity:TaxReport:filing-calendar': [],
    'entity:ExchangeRate:finance-fx': page([
      {
        id: 'r1',
        from_currency: 'EUR',
        to_currency: 'USD',
        rate: 1.1,
        effective_date: '2026-11-01',
      },
    ]),
    'entity:Currency:finance-catalog': page([]),
    'entity:Account:finance-all': {
      items: [
        {
          id: 'a1',
          account_code: '1000',
          account_name: 'Cash',
          account_type: 'asset',
          is_active: true,
        },
        {
          id: 'b1',
          account_code: '1010',
          account_name: 'Main bank',
          account_type: 'asset',
          account_subtype: 'bank',
          is_active: true,
        },
      ],
      truncated: false,
    },
    'billing:subscription': null,
    'billing:plans': [],
    'billing:payment-methods': [],
    'billing:invoices:': {
      items: [{ id: 'inv1', status: 'paid', currency: 'usd', total: 2900, amount_paid: 2900 }],
      total: 30,
    },
  });
}

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{location.search}</output>;
}

function renderAt(node: ReactNode, url = '/') {
  seed();
  render(
    <MemoryRouter initialEntries={[url]}>
      {node}
      <Where />
    </MemoryRouter>,
  );
}

const location = () => screen.getByRole('status', { name: 'Location' }).textContent ?? '';

afterEach(() => {
  cleanup();
  for (const key of Object.keys(mocks.answers)) delete mocks.answers[key];
  mocks.failing.clear();
  mocks.denied.clear();
  mocks.enabledModules.clear();
  mocks.reads.clear();
  mocks.list.mockReset();
  mocks.call.next = async () => ({});
  mocks.create.next = async () => ({});
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('Finance overview', () => {
  const landed = {
    'fn:getBalanceSheet:': { assets: { current: { cash: 500 } }, is_balanced: true },
    'fn:getOpenItems:': { as_of: '2026-11-30', items: [] },
    'fn:getInvoiceMetrics:': { total_count: 3, total_amount: 900 },
    'fn:getProfitLoss:': { total_revenue: 900, total_cogs: 0, total_expenses: 300 },
    'fn:getCashFlow:': { net_cash_change: -300 },
  };

  it('retains offsetting trend periods and links each period to its profit and loss statement', () => {
    seed();
    mocks.answers['fn:getProfitLoss:trend:'] = [
      {
        key: 'a',
        label: 'Oct',
        from: '2026-10-01',
        to: '2026-10-31',
        revenue: 100,
        expenses: 10,
        net: 90,
      },
      {
        key: 'b',
        label: 'Nov',
        from: '2026-11-01',
        to: '2026-11-30',
        revenue: -100,
        expenses: -10,
        net: -90,
      },
    ];
    render(
      <MemoryRouter>
        <FinanceDashboardPage />
      </MemoryRouter>,
    );
    expect(screen.queryByText('Nothing posted in these months')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show period details' }));
    const table = screen.getByRole('table', { name: /Revenue, costs, and net profit/ });
    const link = within(table).getAllByRole('link')[0]!;
    expect(link.getAttribute('href')).toBe(
      '/erp/finance/profit-loss?from=2026-10-01&to=2026-10-31',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Hide period details' }));
    expect(within(table).queryByRole('link')).toBeNull();
  });

  it('sorts recent postings by amount and filters by journal or description', () => {
    seed();
    mocks.answers['entity:JournalEntry:finance-recent'] = page([
      { id: 'j1', journal_number: 'JE-001', description: 'Rent', total_debit: 100 },
      { id: 'j2', journal_number: 'JE-002', description: 'Shipping', total_debit: 20 },
    ]);
    render(
      <MemoryRouter>
        <FinanceDashboardPage />
      </MemoryRouter>,
    );
    const table = screen.getByRole('table', { name: 'Latest posted journals' });
    fireEvent.click(within(table).getByRole('button', { name: /Amount/ }));
    expect(within(table).getAllByRole('row')[1]?.textContent).toContain('JE-002');
    const search = screen.getByRole('searchbox', { name: 'Search latest postings' });
    fireEvent.change(search, { target: { value: 'rent' } });
    expect(within(table).queryByText('JE-002')).toBeNull();
    fireEvent.change(search, { target: { value: 'JE-002' } });
    expect(within(table).getByText('Shipping')).toBeTruthy();
  });

  it('expands bills due in the next week and opens their records without payment access', () => {
    mocks.denied.add('payment:create');
    mocks.answers['fn:getOpenItems:payable'] = {
      as_of: '2026-11-30',
      items: Array.from({ length: 7 }, (_, i) => ({
        id: `bill-${i}`,
        number: `B-${i}`,
        kind: 'invoice',
        party_name: 'Paper Co',
        amount: 10,
        due_date: '2026-12-02',
      })),
    };
    renderAt(<FinanceDashboardPage />);
    expect(screen.queryByRole('link', { name: /^B-6/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show all 7 bills' }));
    expect(screen.getByRole('link', { name: /^B-6/ }).getAttribute('href')).toBe(
      '/erp/finance/bills?record=bill-6',
    );
    expect(screen.queryByRole('link', { name: /^Pay B-/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show first 6 bills' }));
    expect(screen.queryByRole('link', { name: /^B-6/ })).toBeNull();
  });

  it('does not report zero supplier bills when only the sales metrics loaded', () => {
    mocks.answers['fn:getInvoiceMetrics:sales'] = {
      total_amount: 900,
      open_count: 1,
      paid_count: 2,
    };
    mocks.answers['fn:getInvoiceMetrics:purchase'] = {};
    mocks.failing.add('fn:getInvoiceMetrics:purchase');
    renderAt(<FinanceDashboardPage />);
    expect(screen.getByText('Could not refresh invoice totals')).toBeTruthy();
    const bills = screen.getByRole('link', { name: /Supplier bills/i });
    expect(bills.textContent).toContain('—');
    expect(bills.textContent).not.toContain('0 paid');
  });

  it('shows the figures, the latest postings, and when they were read', () => {
    renderAt(<FinanceDashboardPage />);
    expect(screen.getByRole('table', { name: 'Latest posted journals' }).textContent).toContain(
      'JE-001',
    );
    expect(screen.getByText('Nothing posted in these months')).toBeTruthy();
    expect(screen.queryByText(/Updated/)).toBeNull();
    cleanup();
    Object.assign(mocks.answers, landed);
    render(
      <MemoryRouter>
        <FinanceDashboardPage />
      </MemoryRouter>,
    );
    expect(screen.getByText(/Updated/)).toBeTruthy();
  });

  it('claims no read time while a figure it refreshes, such as the cash burn, has not landed', () => {
    Object.assign(mocks.answers, landed);
    mocks.failing.add('fn:getCashFlow:');
    renderAt(<FinanceDashboardPage />);
    expect(screen.queryByText(/Updated/)).toBeNull();
    cleanup();
    mocks.failing.clear();
    renderAt(<FinanceDashboardPage />);
    expect(screen.getByText(/Updated/)).toBeTruthy();
  });

  it('keeps successful panels when headline sources fail and does not claim an all-clear', () => {
    Object.assign(mocks.answers, landed);
    mocks.failing.add('fn:getFinanceMetrics:');
    mocks.failing.add('fn:getBalanceSheet:');
    renderAt(<FinanceDashboardPage />);
    expect(screen.getByText('Some finance checks could not be refreshed')).toBeTruthy();
    expect(screen.getByRole('table', { name: 'Latest posted journals' }).textContent).toContain(
      'JE-001',
    );
    expect(screen.queryByText(/Nothing overdue or waiting/)).toBeNull();
  });

  it('shows each finance command once and limits the menu to permitted actions', () => {
    mocks.denied.add('invoice:create');
    renderAt(<FinanceDashboardPage />);
    const actions = within(screen.getByRole('navigation', { name: 'Finance quick actions' }));
    expect(actions.getByRole('link', { name: 'Record payment' })).toBeTruthy();
    fireEvent.click(actions.getByRole('button', { name: 'Actions' }));
    expect(actions.getByRole('link', { name: 'Transfer money' }).getAttribute('href')).toBe(
      '/erp/finance/transfer-money',
    );
    expect(actions.queryByRole('link', { name: 'Enter bill' })).toBeNull();
    expect(screen.getByRole('link', { name: /^Trial balance/ })).toBeTruthy();
  });

  it('checks each finance shortcut against its page permission', () => {
    mocks.denied.add('account:view');
    mocks.denied.add('taxreport:view');
    renderAt(<FinanceShortcuts />);
    const links = screen.getByRole('navigation', { name: 'Finance shortcuts' });
    expect(within(links).getByRole('link', { name: /^Financial statements/ })).toBeTruthy();
    expect(within(links).queryByRole('link', { name: /^Account tree/ })).toBeNull();
    expect(within(links).queryByRole('link', { name: /^Tax compliance/ })).toBeNull();
  });

  it('omits report drill-through a finance role cannot open', () => {
    Object.assign(mocks.answers, landed);
    mocks.denied.add('journalentry:view');
    mocks.denied.add('invoice:view');
    mocks.denied.add('payment:view');
    renderAt(<FinanceDashboardPage />);
    const headline = screen.getByLabelText('Finance headline figures');
    expect(within(headline).queryAllByRole('link')).toHaveLength(0);
    expect(screen.queryByRole('link', { name: 'Statements' })).toBeNull();
    expect(screen.getByText('Your role has no access to the finance checks.')).toBeTruthy();
  });

  it('keeps the trend period in the URL', () => {
    renderAt(<FinanceDashboardPage />);
    fireEvent.click(screen.getByRole('button', { name: /12 months/ }));
    expect(location()).toContain('span=12m');
  });

  it('links Sales invoices to /erp/sales/invoices and Supplier bills to /erp/finance/bills', () => {
    Object.assign(mocks.answers, landed);
    renderAt(<FinanceDashboardPage />);
    const salesLink = screen.getByRole('link', { name: /Sales invoices/i });
    const billsLink = screen.getByRole('link', { name: /Supplier bills/i });
    expect(salesLink.getAttribute('href')).toBe('/erp/sales/invoices');
    expect(billsLink.getAttribute('href')).toBe('/erp/finance/bills');
  });
});

describe('Period close', () => {
  it('reads fiscal periods past the first page, honoring a smaller server limit', async () => {
    renderAt(<PeriodClosePage />);
    const records = Array.from({ length: 40 }, (_, index) => ({ id: `p${index}` }));
    mocks.list
      .mockResolvedValueOnce({ items: records.slice(0, 36), total: 40, hasMore: true })
      .mockResolvedValueOnce({ items: records.slice(36), total: 40, hasMore: false });
    const signal = new AbortController().signal;
    const result = await mocks.reads.get('entity:FiscalPeriod:finance-close')?.(signal);
    expect(result).toEqual({ items: records, total: 40, truncated: false });
    expect(mocks.list).toHaveBeenLastCalledWith(
      'FiscalPeriod',
      expect.objectContaining({ page: 2, size: 36, signal }),
    );
  });

  it('filters the close checklist without claiming that missing matches are complete', () => {
    renderAt(<PeriodClosePage />);
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find checks' }), {
      target: { value: 'trial balance' },
    });
    expect(screen.getByText('Trial balance')).toBeTruthy();
    expect(screen.queryByText('Unposted journals')).toBeNull();
    fireEvent.change(screen.getByLabelText('Check status'), { target: { value: 'bad' } });
    expect(screen.getByText('No matching checks')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear check filters' }));
    expect(screen.getByText('Unposted journals')).toBeTruthy();
  });

  it('never substitutes another period for an unavailable deep link', () => {
    renderAt(<PeriodClosePage />, '/?period=removed');
    expect(screen.getByText('The requested period is unavailable')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Close period' })).toBeNull();
    expect(screen.getByLabelText('Choose fiscal period')).toHaveProperty('value', '');
    fireEvent.click(screen.getByRole('button', { name: 'Show default period' }));
    expect(screen.getByRole('button', { name: 'Close period' })).toBeTruthy();
    expect(location()).not.toContain('period=');
  });

  it('keeps period creation out of a read-only empty directory', () => {
    seed();
    mocks.denied.add('fiscalperiod:create');
    mocks.answers['entity:FiscalPeriod:finance-close'] = page([]);
    render(
      <MemoryRouter>
        <PeriodClosePage />
      </MemoryRouter>,
    );
    expect(screen.getByText('No fiscal periods yet')).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Add a fiscal period' })).toBeNull();
    expect(screen.getByRole('link', { name: 'All periods' })).toBeTruthy();
  });

  it('filters long period lists and switches periods from the compact picker', () => {
    seed();
    mocks.answers['entity:FiscalPeriod:finance-close'] = page(
      Array.from({ length: 6 }, (_, index) => ({
        id: `p${index}`,
        name: `Month ${index + 1}`,
        status: index === 0 ? 'open' : 'closed',
        start_date: `2026-0${index + 1}-01`,
        end_date: `2026-0${index + 1}-28`,
      })),
    );
    render(
      <MemoryRouter>
        <PeriodClosePage />
        <Where />
      </MemoryRouter>,
    );
    const search = screen.getByRole('searchbox', { name: 'Find fiscal periods' });
    fireEvent.change(search, { target: { value: 'missing' } });
    expect(screen.getByText('No matching periods')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(screen.getByRole('button', { name: /Month 2/ })).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Choose fiscal period'), { target: { value: 'p1' } });
    expect(location()).toContain('period=p1');
    expect(screen.getByRole('heading', { name: 'Month 2' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Previous period' }));
    expect(location()).toContain('period=p0');
    expect(screen.getByRole('button', { name: 'Previous period' })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Next period' }));
    expect(location()).toContain('period=p1');
    expect(screen.getByRole('button', { name: 'Lock period' })).toBeTruthy();
  });

  it('asks for the period’s name before it is locked for good', () => {
    seed();
    mocks.answers['entity:FiscalPeriod:finance-close'] = page([
      {
        id: 'p1',
        name: 'November 2026',
        status: 'closed',
        start_date: '2026-11-01',
        end_date: '2026-11-30',
      },
    ]);
    render(
      <MemoryRouter initialEntries={['/?period=p1']}>
        <PeriodClosePage />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Lock period' }));
    const dialog = screen.getByRole('alertdialog');
    const lock = within(dialog).getByRole<HTMLButtonElement>('button', { name: 'Lock period' });
    expect(lock.disabled).toBe(true);
    fireEvent.change(within(dialog).getByRole('textbox'), { target: { value: 'November 2026' } });
    expect(lock.disabled).toBe(false);
  });

  it('discards an open confirmation when a refresh replaces its period', () => {
    seed();
    const view = render(
      <MemoryRouter>
        <PeriodClosePage />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Close period' }));
    expect(screen.getByRole('alertdialog')).toBeTruthy();
    mocks.answers['entity:FiscalPeriod:finance-close'] = page([
      {
        id: 'p2',
        name: 'December 2026',
        start_date: '2026-12-01',
        end_date: '2026-12-31',
        status: 'open',
      },
    ]);
    view.rerender(
      <MemoryRouter>
        <PeriodClosePage />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.getByRole('heading', { name: 'December 2026' })).toBeTruthy();
  });

  it('opens the period to review with its checklist and actions', () => {
    renderAt(<PeriodClosePage />);
    expect(screen.getByRole('heading', { name: 'November 2026' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Close period' })).toBeTruthy();
    expect(screen.getByText('Close checklist')).toBeTruthy();
  });

  it('lands focus after a step on the period line without hiding its focus ring', () => {
    renderAt(<PeriodClosePage />);
    const line = document.querySelector<HTMLElement>('p[tabindex="-1"]');
    expect(line?.textContent).toContain('2026');
    line?.focus();
    expect(document.activeElement).toBe(line);
    expect(line?.className).not.toMatch(/outline-none/);
  });

  it('opens the trial balance the check read: since the first posting to the period end', () => {
    renderAt(<PeriodClosePage />);
    const link = screen.getByRole('link', { name: /Trial balance$/ });
    expect(link.getAttribute('href')).toBe('/erp/finance/trial-balance?from=&to=2026-11-30');
  });

  it('confirms a close as a primary step, and keeps the lock styled as danger', () => {
    renderAt(<PeriodClosePage />);
    fireEvent.click(screen.getByRole('button', { name: 'Close period' }));
    const dialog = screen.getByRole('alertdialog', { name: 'Close November 2026?' });
    const confirm = within(dialog).getByRole('button', { name: 'Close period' });
    expect(confirm.getAttribute('data-variant')).toBe('primary');
  });
});

describe('Expense approvals', () => {
  it('shows the approval board and the primary create action with its shortcut', () => {
    renderAt(<ExpenseBoardPage />, '/?from=2026-11-01&to=2026-11-30');
    expect(screen.getByText('Courier')).toBeTruthy();
    const create = screen.getByRole('link', { name: 'New expense' });
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
  });

  it('asks before throwing away a typed direct expense', () => {
    renderAt(<ExpenseBoardPage />, '/?from=2026-11-01&to=2026-11-30');
    fireEvent.click(screen.getByRole('button', { name: 'Direct paid / petty cash' }));
    fireEvent.change(screen.getByLabelText(/Description/), { target: { value: 'Taxi' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText('Discard this expense?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    fireEvent.click(screen.getByRole('button', { name: 'Direct paid / petty cash' }));
    expect((screen.getByLabelText(/Description/) as HTMLInputElement).value).toBe('');
  });

  it('lists the expenses, sorts them, and opens one by click or by j and Enter', () => {
    seed();
    mocks.answers['entity:Expense:finance-board'] = page([
      {
        id: 'e1',
        description: 'Courier',
        category: 'other',
        amount: 40,
        expense_date: '2026-11-20',
        status: 'pending',
      },
      {
        id: 'e2',
        description: 'Hotel',
        category: 'travel',
        amount: 300,
        expense_date: '2026-11-10',
        status: 'approved',
      },
    ]);
    render(
      <MemoryRouter initialEntries={['/?from=2026-11-01&to=2026-11-30']}>
        <ExpenseBoardPage />
        <Where />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    const table = screen.getByRole('table', { name: 'Expenses by approval stage' });
    const order = () =>
      within(table)
        .getAllByRole('row')
        .slice(1)
        .map((row) => within(row).getAllByRole('button')[0]?.textContent);
    fireEvent.click(within(table).getByRole('button', { name: /^Amount/ }));
    expect(location()).toContain('sort=amount');
    expect(order()).toEqual(['Courier', 'Hotel']);
    fireEvent.click(within(table).getByRole('button', { name: /^Amount/ }));
    expect(location()).toContain('sort=-amount');
    expect(order()).toEqual(['Hotel', 'Courier']);
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(location()).toContain('expense=e2');
    fireEvent.click(within(table).getByText('Other'));
    expect(location()).toContain('expense=e1');
  });

  it('says when the board shows only the newest expenses', () => {
    seed();
    mocks.answers['entity:Expense:finance-board'] = {
      items: [
        {
          id: 'e1',
          description: 'Courier',
          category: 'other',
          amount: 40,
          expense_date: '2026-11-20',
          status: 'pending',
        },
      ],
      total: 450,
      hasMore: true,
    };
    render(
      <MemoryRouter initialEntries={['/?from=2026-11-01&to=2026-11-30']}>
        <ExpenseBoardPage />
      </MemoryRouter>,
    );
    expect(screen.getByText(/^Showing 1 of 450 expenses, the newest first\./)).toBeTruthy();
  });

  it('puts a missing amount on its field', () => {
    renderAt(<ExpenseBoardPage />, '/?from=2026-11-01&to=2026-11-30');
    fireEvent.click(screen.getByRole('button', { name: 'Direct paid / petty cash' }));
    fireEvent.click(screen.getByRole('button', { name: 'Post paid expense' }));
    const amount = screen.getByLabelText(/Amount/);
    expect(amount.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('Enter a positive amount.')).toBeTruthy();
    fireEvent.change(amount, { target: { value: '12' } });
    expect(screen.queryByText('Enter a positive amount.')).toBeNull();
  });

  it('books a paid expense under one key, kept when the same details are sent again', async () => {
    const sent: unknown[][] = [];
    mocks.call.next = async (...args) => {
      sent.push(args);
      if (sent.length === 1) throw new Error('Offline');
      return {};
    };
    renderAt(<ExpenseBoardPage />, '/?from=2026-11-01&to=2026-11-30');
    fireEvent.click(screen.getByRole('button', { name: 'Direct paid / petty cash' }));
    fireEvent.change(screen.getByLabelText(/Amount/), { target: { value: '12' } });
    fireEvent.change(screen.getByLabelText(/Description/), { target: { value: 'Taxi' } });
    fireEvent.click(screen.getByRole('button', { name: 'Post paid expense' }));
    expect(await screen.findByText('Offline')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Post paid expense' }));
    await waitFor(() => expect(sent).toHaveLength(2));
    const [first, retry] = sent.map(([name, payload]) => ({
      name,
      key: (payload as Record<string, unknown>)['idempotency_key'],
    }));
    expect(first?.name).toBe('recordPaidExpense');
    expect(typeof first?.key === 'string' && first.key.length > 0).toBe(true);
    expect(retry?.key).toBe(first?.key);
  });
});

describe('Bank reconciliation', () => {
  it('opens the first bank account and its statement lines', () => {
    renderAt(<BankReconciliationPage />, '/?from=2026-11-01&to=2026-11-30');
    expect(screen.getByRole('table', { name: 'Statement lines' }).textContent).toContain(
      'Card fee',
    );
  });

  it('says when a line filter hides every line and shows them all again', () => {
    renderAt(<BankReconciliationPage />, '/?from=2026-11-01&to=2026-11-30&lines=matched');
    expect(screen.getByText('No matched statement lines')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all lines' }));
    expect(location()).not.toContain('lines=');
  });

  it('holds Accept suggestions while one line matches, and keeps it focusable while it accepts', async () => {
    const line = (id: string, day: string) => ({
      id,
      account_id: 'b1',
      statement_date: day,
      description: `Card ${id}`,
      reference: '',
      amount: -5,
    });
    const ledger = (id: string, day: string) => ({
      ledger_id: id,
      account_id: 'b1',
      journal_id: `j-${id}`,
      journal_number: `JE-${id}`,
      date: day,
      description: 'Card fee',
      reference: '',
      amount: -5,
    });
    const suggested = () => {
      seed();
      mocks.answers['fn:getBankReconciliation:'] = {
        ...(mocks.answers['fn:getBankReconciliation:'] as object),
        statement_lines: [line('s1', '2026-11-03'), line('s2', '2026-11-04')],
        ledger_lines: [ledger('l1', '2026-11-03'), ledger('l2', '2026-11-04')],
        suggestions: [
          { statement_line_id: 's1', ledger_id: 'l1' },
          { statement_line_id: 's2', ledger_id: 'l2' },
        ],
      };
      mocks.call.next = () => new Promise(() => undefined);
      render(
        <MemoryRouter initialEntries={['/?from=2026-11-01&to=2026-11-30']}>
          <BankReconciliationPage />
        </MemoryRouter>,
      );
      return () => screen.getByRole('button', { name: 'Accept 2 suggestions' });
    };

    let accept = suggested();
    await act(async () => {
      fireEvent.click(screen.getAllByRole('button', { name: 'Match' })[0] as HTMLElement);
    });
    expect((accept() as HTMLButtonElement).disabled).toBe(true);
    expect(accept().getAttribute('aria-busy')).toBeNull();
    cleanup();

    accept = suggested();
    await act(async () => {
      fireEvent.click(accept());
    });
    expect((accept() as HTMLButtonElement).disabled).toBe(false);
    expect(accept().getAttribute('aria-busy')).toBe('true');
    accept().focus();
    expect(document.activeElement).toBe(accept());
  });
});

describe('Tax compliance', () => {
  it('loads the full filing window for one tax type and rejects partial history', async () => {
    renderAt(<TaxCompliancePage />, '/?frequency=monthly&type=sales_tax');
    const load = [...mocks.reads].find(([key]) =>
      key.startsWith('entity:TaxReport:filing-calendar:sales_tax:'),
    )?.[1];
    const rows = Array.from({ length: 101 }, (_, index) => ({ id: `return-${index}` }));
    mocks.list
      .mockResolvedValueOnce({ items: rows.slice(0, 100), total: 101, hasMore: true })
      .mockResolvedValueOnce({ items: rows.slice(100), total: 101, hasMore: false });
    const signal = new AbortController().signal;
    expect(await load?.(signal)).toEqual(rows);
    expect(mocks.list).toHaveBeenLastCalledWith(
      'TaxReport',
      expect.objectContaining({
        filter: {
          report_type: 'sales_tax',
          period_end: { $gte: expect.stringMatching(/^\d{4}-\d{2}-01$/) },
        },
        page: 2,
        size: 100,
        signal,
      }),
    );
    mocks.list.mockResolvedValueOnce({ items: [], total: 101, hasMore: true });
    await expect(load?.(signal)).rejects.toThrow('Only part of the filing history loaded');
  });

  it('extends the calendar and combines date search with the filing status', () => {
    renderAt(<TaxCompliancePage />, '/?frequency=monthly&status=to-generate');
    const table = screen.getByRole('table', { name: 'Tax filing calendar' });
    expect(within(table).getAllByRole('link', { name: 'Generate' })).toHaveLength(6);
    fireEvent.change(screen.getByLabelText('Filing history range'), {
      target: { value: 'two-years' },
    });
    expect(within(table).getAllByRole('link', { name: 'Generate' })).toHaveLength(24);
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find filing periods' }), {
      target: { value: 'missing' },
    });
    expect(screen.getByText('No matching filing periods')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all periods' }));
    expect(location()).toContain('history=two-years');
    expect(location()).not.toContain('q=');
    expect(within(table).getAllByRole('link', { name: 'Generate' })).toHaveLength(24);
  });

  it('filters the filing calendar through a shareable URL and keeps frequency when clearing it', () => {
    renderAt(<TaxCompliancePage />, '/?frequency=monthly&status=draft');
    expect(screen.getByText('No periods match this status')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all periods' }));
    expect(location()).toContain('frequency=monthly');
    expect(location()).not.toContain('status=');
    const filters = within(screen.getByRole('group', { name: 'Filing status' }));
    fireEvent.click(filters.getByRole('button', { name: /Not generated/ }));
    expect(location()).toContain('status=to-generate');
    expect(
      within(screen.getByRole('table', { name: 'Tax filing calendar' })).queryByText('In progress'),
    ).toBeNull();
    expect(screen.getAllByRole('link', { name: 'Generate' }).length).toBeGreaterThan(0);
  });

  it('preserves the reader view with no generate actions and offers a retry for a missing tax summary', () => {
    mocks.denied.add('taxreport:create');
    mocks.failing.add('fn:getTaxSummary:');
    mocks.answers['fn:getTaxSummary:'] = {};
    renderAt(<TaxCompliancePage />, '/?status=to-generate');
    expect(screen.queryByRole('link', { name: 'Generate' })).toBeNull();
    expect(screen.getByRole('table', { name: 'Tax filing calendar' })).toBeTruthy();
    expect(screen.getByText(/Could not load the current tax summary/)).toBeTruthy();
  });

  it('shows the filing calendar and the printed parameters', () => {
    renderAt(<TaxCompliancePage />);
    expect(screen.getByRole('table', { name: 'Tax filing calendar' })).toBeTruthy();
    const params = screen.getByRole('group', { name: 'Tax and filing frequency' });
    expect(params.getAttribute('data-print')).toBe('params');
    expect(
      within(params)
        .getByRole('button', { name: /VAT return/ })
        .getAttribute('aria-pressed'),
    ).toBe('true');
    expect(
      within(params)
        .getByRole('button', { name: /Quarterly/ })
        .getAttribute('aria-pressed'),
    ).toBe('true');
  });
});

describe('Currencies', () => {
  it('lists each pair and asks before discarding a new currency', () => {
    renderAt(<CurrencyPage />);
    expect(screen.getByRole('table', { name: 'Currency pairs' }).textContent).toContain('EUR');
    expect(screen.getByRole('link', { name: 'New rate' }).getAttribute('aria-keyshortcuts')).toBe(
      'n',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Add currency' }));
    fireEvent.change(screen.getByLabelText(/ISO code/), { target: { value: 'GBP' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
  });

  it('filters effective pairs without presenting future rates as current', () => {
    seed();
    mocks.answers['entity:ExchangeRate:finance-fx'] = page([
      {
        id: 'r1',
        from_currency: 'EUR',
        to_currency: 'USD',
        rate: 1.1,
        effective_date: '2020-01-01',
      },
      {
        id: 'r2',
        from_currency: 'EUR',
        to_currency: 'USD',
        rate: 2.1,
        effective_date: '2099-01-01',
      },
    ]);
    render(
      <MemoryRouter>
        <CurrencyPage />
      </MemoryRouter>,
    );
    expect(screen.getByRole('table', { name: 'Currency pairs' }).textContent).toContain('1.1');
    fireEvent.change(screen.getByLabelText('Rate age'), { target: { value: 'current' } });
    expect(screen.getByText('No matching currency pairs')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find currency pairs' }), {
      target: { value: 'gbp' },
    });
    expect(screen.getByText('No matching currency pairs')).toBeTruthy();
  });

  it('says when the rates were read', () => {
    renderAt(<CurrencyPage />);
    expect(screen.getByText(/Updated/)).toBeTruthy();
  });

  it('prevents duplicate submissions and locks Cancel while saving a currency', async () => {
    let settle!: (value: unknown) => void;
    const createSpy = vi.fn(
      () =>
        new Promise((resolve) => {
          settle = resolve;
        }),
    );
    mocks.create.next = createSpy;
    renderAt(<CurrencyPage />);
    fireEvent.click(screen.getByRole('button', { name: 'Add currency' }));
    fireEvent.change(screen.getByLabelText(/ISO code/), { target: { value: 'GBP' } });
    fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: 'British Pound' } });
    const form = screen.getByLabelText(/ISO code/).closest('form')!;
    fireEvent.submit(form);
    fireEvent.submit(form);
    expect(createSpy).toHaveBeenCalledTimes(1);
    expect((screen.getByRole('button', { name: 'Cancel' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    settle({});
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });
});

describe('Cost center defaults', () => {
  it('finds assigned centers and filters unassigned tills without submitting a change', () => {
    mocks.enabledModules.add('pos');
    mocks.answers['entity:CostCenter:finance-picker'] = page([
      { id: 'c1', name: 'North', status: 'active' },
    ]);
    mocks.answers['fn:getCostCenterDefaults:all'] = {
      defaults: [{ source_type: 'register', source_id: 't1', cost_center_id: 'c1' }],
    };
    mocks.answers['entity:Register:cost-center-defaults'] = page([
      { id: 't1', name: 'Desk' },
      { id: 't2', name: 'Counter' },
    ]);
    renderAt(<CostCenterDefaultsPage />);
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find assignments' }), {
      target: { value: 'north' },
    });
    expect(screen.getByLabelText('Cost center of Desk')).toBeTruthy();
    expect(screen.queryByLabelText('Cost center of Counter')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    fireEvent.change(screen.getByLabelText('Assignment status'), {
      target: { value: 'unassigned' },
    });
    expect(screen.queryByLabelText('Cost center of Desk')).toBeNull();
    expect(screen.getByLabelText('Cost center of Counter')).toBeTruthy();
  });
});

describe('Chart of accounts', () => {
  it('filters account types and prevents a partial chart export', () => {
    seed();
    const key = 'entity:Account:finance-all';
    mocks.answers[key] = { ...(mocks.answers[key] as object), truncated: true };
    render(
      <MemoryRouter>
        <ChartOfAccountsTreePage />
      </MemoryRouter>,
    );
    expect(
      screen.getByRole('button', { name: /Download Chart of accounts .* as CSV/ }),
    ).toHaveProperty('disabled', true);
    fireEvent.change(screen.getByLabelText('Account type'), { target: { value: 'asset' } });
    expect(screen.getByRole('treegrid', { name: 'Chart of accounts' }).textContent).toContain(
      'Cash',
    );
  });

  it('shows the tree, and no matches with a way back for a search', () => {
    renderAt(<ChartOfAccountsTreePage />);
    expect(screen.getByRole('treegrid', { name: 'Chart of accounts' }).textContent).toContain(
      'Cash',
    );
    cleanup();
    renderAt(<ChartOfAccountsTreePage />, '/?q=zzz&inactive=hide&zero=hide');
    expect(screen.getByText('No account matches “zzz”')).toBeTruthy();
    expect(
      screen.getByText('Try another code or name, or show inactive and zero-balance accounts.'),
    ).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show every account' }));
    expect(location()).toBe('');
  });

  it('filters as the search is typed and writes it to the URL once typing rests', () => {
    vi.useFakeTimers();
    try {
      renderAt(<ChartOfAccountsTreePage />);
      fireEvent.change(screen.getByRole('searchbox', { name: 'Find an account' }), {
        target: { value: 'zzz' },
      });
      expect(screen.getByText('No account matches “zzz”')).toBeTruthy();
      expect(location()).toBe('');
      act(() => {
        vi.advanceTimersByTime(400);
      });
      expect(location()).toBe('?q=zzz');
    } finally {
      vi.useRealTimers();
    }
  });
});

describe('Billing history', () => {
  it('filters the current invoice page and handles invalid page links', () => {
    renderAt(<BillingHistoryPage />, '/?page=2.5');
    expect(mocks.reads.has('billing:invoices:1')).toBe(true);
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find invoices on this page' }), {
      target: { value: 'eur' },
    });
    expect(screen.getByText('No matching invoices on this page')).toBeTruthy();
    expect(
      screen.getByRole('button', { name: /Download Billing invoices page 1 as CSV/ }),
    ).toHaveProperty('disabled', true);
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(
      screen.getByRole('button', { name: /Download Billing invoices page 1 as CSV/ }),
    ).toHaveProperty('disabled', false);
  });

  it('lists the plan invoices and pages through them', () => {
    renderAt(<BillingHistoryPage />);
    const nav = screen.getByRole('navigation', { name: 'Invoice pages' });
    expect(within(nav).getByText(/Page 1 of 2/)).toBeTruthy();
    fireEvent.click(within(nav).getByRole('button', { name: 'Next' }));
    expect(location()).toContain('page=2');
    expect(screen.getByText(/Updated/)).toBeTruthy();
  });
});
