// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { createEntity } from '@erp-platform/api/client';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const state = vi.hoisted(() => ({
  budgets: { data: undefined as unknown, error: null as string | null },
  lines: { data: undefined as unknown, error: null as string | null },
  accounts: { data: undefined as unknown, error: null as string | null },
  reloadBudgets: vi.fn(),
  reloadLines: vi.fn(),
  reloadAccounts: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  createEntity: vi.fn(),
  listEntities: vi.fn(),
  updateEntity: vi.fn(),
}));
vi.mock('@erp-platform/api/session', () => ({ currentSelection: () => null }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const base = { loading: false, error: null, reload: vi.fn(), updatedAt: Date.now() - 60_000 };
    if (key === null) return { ...base, data: undefined, updatedAt: null };
    if (key.startsWith('entity:Budget:'))
      return { ...base, ...state.budgets, reload: state.reloadBudgets };
    if (key.startsWith('entity:BudgetLine:'))
      return { ...base, ...state.lines, reload: state.reloadLines };
    if (key.startsWith('entity:Account:'))
      return { ...base, ...state.accounts, reload: state.reloadAccounts };
    return { ...base, data: {} };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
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
    <main aria-label={title}>
      <div>{actions}</div>
      {children}
    </main>
  ),
}));

import BudgetPlannerPage from './BudgetPlannerPage';

function Location() {
  const location = useLocation();
  return <output data-testid="location">{location.search}</output>;
}

function renderPage(path = '/erp/budgeting/planner') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <BudgetPlannerPage />
      <Location />
    </MemoryRouter>,
  );
}

const grid = () => screen.getByRole('table', { name: 'Budget plan for 2026' });

beforeEach(() => {
  state.budgets.data = {
    items: [{ id: 'b1', name: 'Operating', fiscal_year: '2026', status: 'draft' }],
    total: 1,
  };
  state.budgets.error = null;
  state.lines.data = {
    items: [
      {
        id: 'ln1',
        name: 'Rent Jan',
        budget_id: 'b1',
        account_id: 'a1',
        amount: 100,
        period_start: '2026-01-01',
        period_end: '2026-01-31',
        status: 'draft',
        updated_at: '2026-01-02T10:00:00Z',
      },
    ],
    truncated: false,
  };
  state.lines.error = null;
  state.accounts.data = {
    items: [
      { id: 'a1', account_code: '6100', account_name: 'Rent', account_type: 'expense' },
      { id: 'a2', account_code: '6200', account_name: 'Travel', account_type: 'expense' },
    ],
    truncated: false,
  };
  state.accounts.error = null;
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('BudgetPlannerPage', () => {
  it('shows one quarter and fills only its blank months after confirmation', async () => {
    renderPage();
    fireEvent.change(screen.getByRole('combobox', { name: 'Months' }), { target: { value: '1' } });
    expect(screen.getByTestId('location').textContent).toBe('?quarter=1');
    expect(within(grid()).getAllByRole('textbox')).toHaveLength(3);
    expect(within(grid()).queryByRole('textbox', { name: /whole year/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Fill blank months for 6100 Rent' }));
    const confirmation = within(screen.getByRole('alertdialog'));
    expect(confirmation.getByText(/Copy .* from .* to /)).toBeTruthy();
    expect(createEntity).not.toHaveBeenCalled();
    fireEvent.click(confirmation.getByRole('button', { name: 'Fill blanks' }));
    await waitFor(() => expect(createEntity).toHaveBeenCalledTimes(2));
    expect(createEntity).toHaveBeenCalledWith(
      'BudgetLine',
      expect.objectContaining({
        amount: 100,
        period_start: '2026-02-01',
        account_id: 'a1',
        budget_id: 'b1',
      }),
    );
    expect(createEntity).toHaveBeenCalledWith(
      'BudgetLine',
      expect.objectContaining({
        amount: 100,
        period_start: '2026-03-01',
        account_id: 'a1',
        budget_id: 'b1',
      }),
    );
    expect(screen.getByRole('link', { name: 'Against actual' }).getAttribute('href')).toContain(
      'budget=b1',
    );
  });

  it('shows the plan as accounts by month, with when it was read', () => {
    renderPage();
    const cells = within(grid()).getAllByRole<HTMLInputElement>('textbox', {
      name: /^6100 Rent, .+ 2026$/,
    });
    expect(cells).toHaveLength(12);
    expect(cells[0]?.value).toBe('100');
    expect(cells[0]?.getAttribute('autocomplete')).toBe('off');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('keeps the kind of accounts in the URL as a step back can undo', () => {
    renderPage('/erp/budgeting/planner?budget=b1');
    fireEvent.click(screen.getByRole('button', { name: /Revenue/ }));
    expect(screen.getByTestId('location').textContent).toBe('?budget=b1&kind=revenue');
    expect(screen.getByText('Nothing planned for these accounts')).toBeTruthy();
  });

  it('shows no matches for a search that finds no account, and clears it', () => {
    renderPage('/erp/budgeting/planner?q=zzz');
    expect(screen.getByText('No account matches “zzz”')).toBeTruthy();
    expect(screen.getByText('Search by account code or name.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(screen.getByTestId('location').textContent).toBe('');
    expect(within(grid()).getByText('6100 Rent')).toBeTruthy();
  });

  it('says when the budget lines could not be read again, and keeps the grid', () => {
    state.lines.error = 'Offline';
    renderPage();
    expect(within(grid()).getByText('6100 Rent')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen
      .getByText(/Could not load the latest budget lines\. Offline/)
      .closest('[role="status"]');
    expect(notice).toBeTruthy();
    fireEvent.click(within(notice as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(state.reloadLines).toHaveBeenCalledOnce();
  });

  it('says when the budgets or the accounts could not be read again, and keeps the plan', () => {
    state.budgets.error = 'Offline';
    state.accounts.error = 'Timed out';
    renderPage();
    expect(within(grid()).getByText('6100 Rent')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    const budgets = screen
      .getByText(/Could not load the latest budgets\. Offline/)
      .closest<HTMLElement>('[role="status"]');
    const accounts = screen
      .getByText(/Could not load the latest accounts\. Timed out/)
      .closest<HTMLElement>('[role="status"]');
    expect(budgets).toBeTruthy();
    expect(accounts).toBeTruthy();
    fireEvent.click(within(budgets as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(state.reloadBudgets).toHaveBeenCalledOnce();
    fireEvent.click(within(accounts as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(state.reloadAccounts).toHaveBeenCalledOnce();
  });

  it('prints the plan options as parameters, with the search in words', () => {
    renderPage('/erp/budgeting/planner?q=rent');
    const options = screen.getByRole('group', { name: 'Plan options' });
    expect(options.getAttribute('data-print')).toBe('params');
    const search = within(options).getByRole('searchbox', { name: 'Find an account' });
    expect(search.parentElement?.getAttribute('data-print-text')).toBe('Accounts matching: “rent”');
    expect(screen.queryByText(/Accounts matching/)).toBeNull();
  });

  it('keeps a budget waiting for its approvers read only, as the server refuses its lines', () => {
    state.budgets.data = {
      items: [{ id: 'b1', name: 'Operating', fiscal_year: '2026', status: 'pending' }],
      total: 1,
    };
    renderPage();
    expect(screen.getByText('Waiting for approval: read only')).toBeTruthy();
    const cells = within(grid()).getAllByRole<HTMLInputElement>('textbox', {
      name: /^6100 Rent, /,
    });
    expect(cells.every((cell) => cell.disabled)).toBe(true);
    expect(within(grid()).queryByRole('textbox', { name: /whole year/ })).toBeNull();
    expect(screen.queryByRole('combobox', { name: 'Add an account to the plan' })).toBeNull();
  });

  it('adds an account to the plan from the section', () => {
    renderPage();
    fireEvent.change(screen.getByRole('combobox', { name: 'Add an account to the plan' }), {
      target: { value: 'a2' },
    });
    expect(within(grid()).getByText('6200 Travel')).toBeTruthy();
  });

  it('shows a failed line read in the plan with a retry', () => {
    state.lines.data = undefined;
    state.lines.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the budget lines');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(state.reloadLines).toHaveBeenCalledOnce();
  });

  it('offers a new budget from the header, with the n shortcut', () => {
    renderPage();
    const create = screen.getByRole('link', { name: 'New budget' });
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    expect(create.getAttribute('href')).toBe('/erp/budgeting/budgets?new=1');
  });

  it('offers the first budget, with one n shortcut on the page, when there is none', () => {
    state.budgets.data = { items: [], total: 0 };
    renderPage();
    expect(screen.getByText('Create your first budget')).toBeTruthy();
    const creates = screen.getAllByRole('link', { name: 'New budget' });
    expect(creates).toHaveLength(2);
    expect(creates.filter((l) => l.getAttribute('aria-keyshortcuts') === 'n')).toHaveLength(1);
  });

  it('says when the budgets could not be read again while there is none yet', () => {
    state.budgets.data = { items: [], total: 0 };
    state.budgets.error = 'Offline';
    renderPage();
    expect(screen.getByText('Create your first budget')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen
      .getByText(/Could not load the latest budgets\. Offline/)
      .closest<HTMLElement>('[role="status"]');
    expect(notice).toBeTruthy();
    fireEvent.click(within(notice as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(state.reloadBudgets).toHaveBeenCalledOnce();
  });
});
