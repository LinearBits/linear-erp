// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const state = vi.hoisted(() => ({
  report: { data: undefined as unknown, error: null as string | null },
  reload: vi.fn(),
  toCsv: vi.fn((_header: readonly string[], _rows: readonly (readonly unknown[])[]) => ''),
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp-platform/api/session', () => ({ currentSelection: () => null }));
vi.mock('@erp/kit/csv', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/kit/csv')>()),
  toCsv: state.toCsv,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    ...state.report,
    loading: false,
    reload: state.reload,
    updatedAt: Date.now() - 60_000,
  }),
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

import BudgetVsActualPage from './BudgetVsActualPage';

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

function Location() {
  const location = useLocation();
  return <output data-testid="location">{`${location.pathname}${location.search}`}</output>;
}

function renderPage(path = '/erp/budgeting/budget-vs-actual') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <BudgetVsActualPage />
      <Location />
    </MemoryRouter>,
  );
}

const table = () => screen.getByRole('table', { name: /^Budget against actual/ });
const where = () => screen.getByTestId('location').textContent;

beforeEach(() => {
  state.report.data = { rows: [line('l1', 'Rent', 1000, 1100), line('l2', 'Travel', 1000, 100)] };
  state.report.error = null;
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('BudgetVsActualPage', () => {
  it('filters by budget and outstanding orders, then sorts and exports variance', () => {
    state.report.data = {
      rows: [
        line('l1', 'Rent', 1000, 1100),
        { ...line('l2', 'Travel', 1000, 100), budget_id: 'b2', budget_name: 'New office' },
        {
          ...line('l3', 'Desks', 300, 200),
          budget_id: 'b2',
          budget_name: 'New office',
          encumbered: 80,
          available: 20,
        },
        {
          ...line('l4', 'Lights', 1000, 500),
          budget_id: 'b2',
          budget_name: 'New office',
          encumbered: 40,
          available: 460,
        },
      ],
    };
    URL.createObjectURL = vi.fn(() => 'blob:csv');
    URL.revokeObjectURL = vi.fn();
    renderPage();
    fireEvent.change(screen.getByRole('combobox', { name: 'Budget' }), { target: { value: 'b2' } });
    fireEvent.click(screen.getByRole('switch', { name: 'On order only' }));
    expect(where()).toContain('budget=b2&orders=1');
    expect(within(table()).queryByText('Operating · Rent')).toBeNull();
    expect(within(table()).queryByText('New office · Travel')).toBeNull();
    const sort = within(table()).getByRole('button', { name: /Budget less actual/ });
    fireEvent.click(sort);
    fireEvent.click(sort);
    expect(table().querySelector('tbody tr')?.textContent).toContain('Lights');
    fireEvent.click(screen.getByRole('button', { name: /CSV/ }));
    const [header, rows] = state.toCsv.mock.calls[0]!;
    expect(rows).toHaveLength(2);
    expect(rows[0]?.[header.indexOf('Budget less actual')]).toBe('500.00');
  });

  it('lists every line with a total and when the report was read', () => {
    renderPage();
    expect(within(table()).getByText('Operating · Rent')).toBeTruthy();
    expect(within(table()).getByText('Operating · Travel')).toBeTruthy();
    expect(table().querySelector('tfoot')?.textContent).toContain('$2,000.00');
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('shows a filtered-empty table whose clear resets the search and the filters', () => {
    renderPage('/erp/budgeting/budget-vs-actual?show=over');
    const notes = screen.getAllByText('Showing 1 of 2 lines: over budget.');
    expect(notes.map((n) => n.getAttribute('role'))).toContain('status');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a line or account' }), {
      target: { value: 'zzz' },
    });
    expect(screen.getByText('No line matches “zzz”')).toBeTruthy();
    expect(screen.getByText('Search by budget, line, or account.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(within(table()).getByText('Operating · Travel')).toBeTruthy();
    expect(where()).toBe('/erp/budgeting/budget-vs-actual');
  });

  it('changes the year without dropping the other filters', () => {
    renderPage('/erp/budgeting/budget-vs-actual?year=2025&show=over&q=x');
    fireEvent.change(screen.getByRole('combobox', { name: 'Fiscal year' }), {
      target: { value: '2024' },
    });
    expect(where()).toBe('/erp/budgeting/budget-vs-actual?year=2024&show=over&q=x');
  });

  it('opens a line from its row or with j and Enter', () => {
    renderPage();
    fireEvent.keyDown(document.body, { key: 'j' });
    const first = table().querySelector('tbody tr');
    expect(first?.getAttribute('data-active')).toBe('true');
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(where()).toBe('/erp/budgeting/lines?record=l1');
    fireEvent.click(within(table()).getByText('Operating · Travel'));
    expect(where()).toBe('/erp/budgeting/lines?record=l2');
  });

  it('names the segment when no line is in it', () => {
    state.report.data = { rows: [line('l2', 'Travel', 1000, 100)] };
    renderPage('/erp/budgeting/budget-vs-actual?show=near');
    expect(screen.getByText('No line matches')).toBeTruthy();
    expect(screen.getByText('No line is near its limit.')).toBeTruthy();
  });

  it('goes back to the report order on a third click of the sorted column', async () => {
    renderPage();
    const sortButton = () => within(table()).getByRole('button', { name: /Budget line/ });
    const header = () => within(table()).getByRole('columnheader', { name: /Budget line/ });
    const order = () =>
      [...table().querySelectorAll('tbody tr')].map((row) => row.getAttribute('data-row-key'));
    fireEvent.click(sortButton());
    fireEvent.click(sortButton());
    expect(header().getAttribute('aria-sort')).toBe('descending');
    expect(order()).toEqual(['l2', 'l1']);
    fireEvent.click(sortButton());
    expect(header().getAttribute('aria-sort')).toBeNull();
    expect(order()).toEqual(['l1', 'l2']);
    expect(screen.queryByRole('button', { name: 'Report order' })).toBeNull();
    await waitFor(() =>
      expect(document.querySelector('[data-announcer="polite"]')?.textContent).toBe(
        'Lines back in report order.',
      ),
    );
  });

  it('keeps the lines on screen when a refresh fails, with a quiet retry', () => {
    state.report.error = 'Offline';
    renderPage();
    expect(within(table()).getByText('Operating · Rent')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen
      .getByText(/Could not load the latest figures\. Offline/)
      .closest('[role="status"]');
    expect(notice).toBeTruthy();
    fireEvent.click(within(notice as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(state.reload).toHaveBeenCalledOnce();
  });

  it('still says no line matches a search while a refresh has failed', () => {
    state.report.error = 'Offline';
    renderPage('/erp/budgeting/budget-vs-actual?q=zzz');
    expect(screen.getByText('No line matches “zzz”')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Clear filters' })).toBeTruthy();
  });

  it('prints the report options as parameters', () => {
    renderPage();
    expect(screen.getByRole('group', { name: 'Report options' }).getAttribute('data-print')).toBe(
      'params',
    );
  });

  it('prints the search in words among the report options', () => {
    renderPage('/erp/budgeting/budget-vs-actual?q=rent');
    const options = screen.getByRole('group', { name: 'Report options' });
    const search = within(options).getByRole('searchbox', { name: 'Find a line or account' });
    expect(search.parentElement?.getAttribute('data-print-text')).toBe('Lines matching: “rent”');
  });

  it('exports a revenue line as a revenue target, as the table shows it', () => {
    state.report.data = {
      rows: [{ ...line('l3', 'Sales', 1000, 400), account_type: 'revenue' }],
    };
    URL.createObjectURL = vi.fn(() => 'blob:csv');
    URL.revokeObjectURL = vi.fn();
    renderPage();
    expect(within(table()).getByText('Revenue target')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /CSV/ }));
    const rows = state.toCsv.mock.calls[0]?.[1];
    expect(rows?.[0]?.at(-1)).toBe('Revenue target');
  });

  it('shows a failed read with a retry', () => {
    state.report.data = undefined;
    state.report.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load budget against actual');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(state.reload).toHaveBeenCalledOnce();
  });
});
