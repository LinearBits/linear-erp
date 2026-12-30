// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const state = vi.hoisted(() => ({
  csv: vi.fn((_header: readonly string[], _rows: readonly (readonly unknown[])[]) => ''),
  budgets: { data: undefined as unknown, error: null as string | null },
  report: { data: undefined as unknown, error: null as string | null },
  reloadBudgets: vi.fn(),
  reloadReport: vi.fn(),
}));
vi.mock('@erp/kit/csv', async (original) => ({
  ...(await original<typeof import('@erp/kit/csv')>()),
  toCsv: state.csv,
}));
const announce = vi.hoisted(() => vi.fn());

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce,
}));

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp-platform/api/session', () => ({ currentSelection: () => null }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const base = { loading: false, updatedAt: Date.now() - 60_000 };
    if (key?.startsWith('entity:Budget:'))
      return { ...base, ...state.budgets, reload: state.reloadBudgets };
    if (key?.startsWith('fn:getBudgetVsActual:'))
      return { ...base, ...state.report, reload: state.reloadReport };
    return {
      ...base,
      data: undefined,
      error: null,
      reload: vi.fn(),
      updatedAt: null,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: { enabledModules: new Set(['budgeting', 'forecasting']) } }),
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

import BudgetingHubPage from './BudgetingHubPage';

const line = (id: string, name: string, budgeted: number, actual: number) => ({
  line_id: id,
  line_name: name,
  line_status: 'approved',
  budget_id: 'b1',
  budget_name: 'Operating',
  budget_status: 'approved',
  account_id: `acc-${id}`,
  account_code: '6100',
  account_name: name,
  period_start: '2026-01-01',
  period_end: '2026-12-31',
  budgeted,
  actual,
  encumbered: 0,
  variance: budgeted - actual,
  available: budgeted - actual,
});

const OPEN = {
  id: 'b1',
  name: 'Operating 2026',
  fiscal_year: '2026',
  status: 'approved',
};
const CLOSED = {
  id: 'b0',
  name: 'Operating 2025',
  fiscal_year: '2025',
  status: 'closed',
};

beforeEach(() => {
  state.budgets.data = { items: [OPEN, CLOSED], total: 2 };
  state.budgets.error = null;
  state.report.data = {
    rows: [line('l1', 'Rent', 1000, 1100), line('l2', 'Travel', 1000, 100)],
  };
  state.report.error = null;
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function renderPage() {
  render(
    <MemoryRouter initialEntries={['/erp/budgeting']}>
      <BudgetingHubPage />
    </MemoryRouter>,
  );
}

describe('BudgetingHubPage', () => {
  it('shows the figures, the lines to watch and the budgets, with when they were read', () => {
    renderPage();
    expect(screen.getByText('Operating · Rent')).toBeTruthy();
    expect(screen.queryByText('Operating · Travel')).toBeNull();
    expect(screen.getByText('Operating 2026')).toBeTruthy();
    expect(screen.getByText('Operating 2025')).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    const create = screen.getByRole('link', { name: 'New budget' });
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    expect(create.getAttribute('href')).toBe('/erp/budgeting/budgets?new=1');
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('searches listed budgets by year and status, orders the results and enables export only for matches', () => {
    renderPage();
    const query = screen.getByLabelText('Search listed budgets');
    const order = screen.getByLabelText('Order budgets');
    fireEvent.change(order, { target: { value: 'name' } });
    const names = () =>
      screen.getAllByRole('link', { name: /Operating 202/ }).map((link) => link.textContent);
    expect(names()[0]).toContain('2025');
    fireEvent.change(order, { target: { value: 'year' } });
    expect(names()[0]).toContain('2026');
    fireEvent.change(query, { target: { value: '2025 closed' } });
    expect(names()).toHaveLength(1);
    expect(names()[0]).toContain('2025');
    fireEvent.change(query, { target: { value: 'no such budget' } });
    expect(screen.getByText('No listed budgets match this search.')).toBeTruthy();
    expect(
      (screen.getByRole('button', { name: 'Export listed budgets' }) as HTMLButtonElement).disabled,
    ).toBe(true);
  });

  it('offers a way back when hiding closed budgets leaves none', () => {
    state.budgets.data = { items: [CLOSED], total: 1 };
    renderPage();
    fireEvent.click(screen.getByRole('switch', { name: 'Show closed' }));
    expect(screen.queryByText('Operating 2025')).toBeNull();
    expect(screen.getByText('Every listed budget is closed')).toBeTruthy();
    expect(screen.queryByText('No budgets yet')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show closed budgets' }));
    expect(screen.getByText('Operating 2025')).toBeTruthy();
  });

  it('says every budget is closed when the switch hides them all, not again on each visit', () => {
    state.budgets.data = { items: [CLOSED], total: 1 };
    renderPage();
    fireEvent.click(screen.getByRole('switch', { name: 'Show closed' }));
    expect(announce).toHaveBeenCalledWith('Every listed budget is closed');
    cleanup();
    announce.mockClear();
    renderPage();
    expect(screen.getByText('Every listed budget is closed')).toBeTruthy();
    expect(announce).not.toHaveBeenCalledWith('Every listed budget is closed');
  });

  it('keeps one shortcut on the page when there is no budget yet', () => {
    state.budgets.data = { items: [], total: 0 };
    renderPage();
    expect(screen.getByText('No budgets yet')).toBeTruthy();
    const creates = screen.getAllByRole('link', { name: 'New budget' });
    expect(creates).toHaveLength(2);
    expect(creates.filter((l) => l.getAttribute('aria-keyshortcuts') === 'n')).toHaveLength(1);
  });

  it('keeps the figures when a refresh fails, with a quiet retry', () => {
    state.report.error = 'Offline';
    renderPage();
    expect(screen.getByText('Operating · Rent')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen
      .getByText(/Could not load the latest budget figures\. Offline/)
      .closest('[role="status"]');
    expect(notice).toBeTruthy();
    fireEvent.click(within(notice as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(state.reloadReport).toHaveBeenCalledOnce();
  });

  it('shows a failed budget read in its section with a retry', () => {
    state.budgets.data = undefined;
    state.budgets.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the budgets');
    expect(alert.textContent).toContain('Offline');
    expect(screen.getByText('Operating · Rent')).toBeTruthy();
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(state.reloadBudgets).toHaveBeenCalledOnce();
  });
});

it('exports just the matching budget and preserves an unknown amount', () => {
  renderPage();
  fireEvent.change(screen.getByLabelText('Search listed budgets'), {
    target: { value: '2025 closed' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Export listed budgets' }));
  expect(state.csv).toHaveBeenCalledWith(
    ['Budget', 'Fiscal year', 'Status', 'Total'],
    [['Operating 2025', '2025', 'Closed', '']],
  );
});
