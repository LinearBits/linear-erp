// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { readYearSummary } from '../lib/yearSummary';
import YearSummaryPage from './YearSummaryPage';

interface Resource {
  data: unknown;
  lastErrorStatus?: number | null;
  error: string | null;
  loading: boolean;
  updatedAt?: number | null;
}

const YEAR = new Date().getFullYear();
const IDLE: Resource = { data: undefined, error: null, loading: false };

const state = vi.hoisted(() => ({
  summary: { data: undefined, error: null, loading: false } as Resource,
  previous: undefined as Resource | undefined,
  canOpenEmployee: true,
  keys: [] as (string | null)[],
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    state.keys.push(key);
    const result =
      state.previous && key === `payroll:year-summary:${YEAR - 1}` ? state.previous : state.summary;
    return { ...result, errorStatus: null, reload: state.reload };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'USD',
  useErpCan: () => (permission: string) => permission !== 'employees:view' || state.canOpenEmployee,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children, actions }: { children: ReactNode; actions?: ReactNode }) => (
    <main>
      <div data-testid="page-actions">{actions}</div>
      {children}
    </main>
  ),
}));

const totals = (gross: number) => ({
  gross,
  taxable: gross,
  tax: gross / 10,
  deductions: 0,
  net: gross * 0.9,
  employer_contributions: 0,
});

function loaded() {
  state.summary = {
    data: readYearSummary(
      {
        year: YEAR,
        employees: [
          { employee_id: 'e-1', employee_name: 'Ana Ruiz', payslips: 12, totals: totals(60000) },
          { employee_id: 'e-2', employee_name: 'Bo Chen', payslips: 6, totals: totals(30000) },
        ],
        totals: totals(90000),
      },
      YEAR,
    ),
    error: null,
    loading: false,
    updatedAt: Date.now() - 120_000,
  };
}

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

const page = (search = '') => (
  <MemoryRouter initialEntries={[`/erp/payroll/year-summary${search}`]}>
    <YearSummaryPage />
    <Search />
  </MemoryRouter>
);

const bodyRows = (table: HTMLElement) =>
  within(table)
    .getAllByRole('row')
    .filter((row) => row.closest('tbody') !== null);

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  state.summary = IDLE;
  state.previous = undefined;
  state.canOpenEmployee = true;
  state.keys = [];
  state.reload.mockReset();
});

describe('YearSummaryPage', () => {
  it('filters employees by ID and payslip count and prevents stale exports', () => {
    loaded();
    const view = render(page('?q=e-2&minimum=12'));
    expect(screen.getByText('No employee matches')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    fireEvent.change(screen.getByLabelText('Minimum payslips'), { target: { value: '12' } });
    expect(screen.queryByText('Bo Chen')).toBeNull();
    expect(screen.getByText('Ana Ruiz')).toBeTruthy();
    state.summary = { ...state.summary, error: 'Offline' };
    view.rerender(page());
    expect(
      screen.getByRole('button', { name: /Download Payroll year summary .* as CSV/ }),
    ).toHaveProperty('disabled', true);
  });

  it('compares the previous year only on request and leaves percentage changes blank for zero baselines', () => {
    loaded();
    state.previous = {
      ...IDLE,
      data: readYearSummary({ year: YEAR - 1, employees: [], totals: totals(0) }, YEAR - 1),
    };
    render(page());
    expect(state.keys).not.toContain(`payroll:year-summary:${YEAR - 1}`);
    fireEvent.click(screen.getByRole('switch', { name: 'Compare previous year' }));
    const table = screen.getByRole('table', { name: 'Payroll year comparison' });
    expect(within(table).getAllByText('—')).toHaveLength(4);
    expect(table.textContent).toContain('90,000');
  });

  it('totals each employee for the year, biggest gross first', () => {
    loaded();
    render(page());
    expect(state.keys).toContain(`payroll:year-summary:${YEAR}`);
    const table = screen.getByRole('table', { name: `Payroll totals per employee, ${YEAR}` });
    const rows = bodyRows(table);
    expect(rows[0]?.textContent).toContain('Ana Ruiz');
    expect(rows[1]?.textContent).toContain('Bo Chen');
    expect(table.querySelector('tfoot')?.textContent).toContain('Total');
    expect(screen.getByTestId('page-actions').textContent).toContain('Updated');
  });

  it('opens a private year breakdown without replacing the HR link and closes on loss of data', () => {
    loaded();
    const view = render(page());
    expect(screen.getByRole('link', { name: 'Ana Ruiz' }).getAttribute('href')).toContain(
      'record=e-1',
    );
    const inspect = screen.getByRole('button', { name: 'Inspect pay for Ana Ruiz' });
    expect(inspect.getAttribute('data-print')).toBe('hide');
    fireEvent.click(inspect);
    const details = within(screen.getByRole('dialog', { name: `Ana Ruiz · ${YEAR}` }));
    expect(details.getByText(/12 payslips/)).toBeTruthy();
    expect(details.getByText(/Tax withheld · 10% of gross pay/)).toBeTruthy();
    expect(details.getByText('Employer cost')).toBeTruthy();
    expect(details.queryByText(/Bo Chen/)).toBeNull();
    state.summary = { ...state.summary, error: 'No access', lastErrorStatus: 403 };
    view.rerender(page());
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(screen.queryByText('Ana Ruiz')).toBeNull();
    state.summary = { ...state.summary, error: 'Timed out', lastErrorStatus: 503 };
    view.rerender(page());
    expect(screen.queryByText('Ana Ruiz')).toBeNull();
  });

  it('keeps the payroll breakdown available without linking to a restricted HR profile', () => {
    state.canOpenEmployee = false;
    loaded();
    render(page());
    expect(screen.queryByRole('link', { name: 'Ana Ruiz' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Inspect pay for Ana Ruiz' }));
    expect(screen.getByRole('dialog', { name: `Ana Ruiz · ${YEAR}` })).toBeTruthy();
  });

  it('keeps the search in the URL and totals only the employees shown', async () => {
    loaded();
    render(page('?q=bo'));
    const search = screen.getByRole('searchbox', { name: 'Find an employee' });
    expect((search as HTMLInputElement).value).toBe('bo');
    const table = screen.getByRole('table', { name: `Payroll totals per employee, ${YEAR}` });
    expect(bodyRows(table)).toHaveLength(1);
    expect(table.querySelector('tfoot')?.textContent).toContain('Total of 1 shown');
    fireEvent.change(search, { target: { value: 'ana' } });
    expect((search as HTMLInputElement).value).toBe('ana');
    expect(bodyRows(table)[0]?.textContent).toContain('Ana Ruiz');
    await waitFor(() => expect(screen.getByTestId('search').textContent).toBe('?q=ana'));
  });

  it('prints the year and the search as the report’s parameters, once each', () => {
    loaded();
    render(page('?q=bo'));
    const stepper = screen.getByRole('group', { name: 'Choose the year' });
    expect(stepper.getAttribute('data-print-label')).toBe('Year');
    expect(stepper.closest('[data-print="params"]')).not.toBeNull();
    expect(within(screen.getByTestId('page-actions')).queryByRole('group')).toBeNull();
    const search = screen.getByRole('searchbox', { name: 'Find an employee' });
    const field = search.closest('[data-print-text]');
    expect(field?.getAttribute('data-print-text')).toBe('Search: “bo”');
    expect(field?.closest('[data-print="params"]')).not.toBeNull();
    const share = screen.getByRole('switch', { name: 'Share of gross' });
    expect(share.closest('[data-print="hide"]')).not.toBeNull();
    expect(document.querySelectorAll('[data-print-label]')).toHaveLength(1);
    expect(document.querySelectorAll('[data-print-text]')).toHaveLength(1);
    expect(document.body.textContent).not.toContain('employees named like “bo”');
  });

  it('says when the search matches nobody and clears it', () => {
    loaded();
    render(page('?q=zed'));
    expect(screen.getByText('No employee matches')).toBeTruthy();
    expect(screen.getByText(`Nobody paid in ${YEAR} is named like “zed”.`)).toBeTruthy();
    expect(screen.queryByRole('table')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }));
    expect(screen.getByTestId('search').textContent).toBe('');
    expect(
      screen.getByRole('table', { name: `Payroll totals per employee, ${YEAR}` }),
    ).toBeTruthy();
  });

  it('keeps the first-run empty state for a year with no payslips', () => {
    state.summary = {
      data: readYearSummary({ year: YEAR, employees: [], totals: totals(0) }, YEAR),
      error: null,
      loading: false,
    };
    render(page());
    expect(screen.getByText(`No payslips issued in ${YEAR}`)).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Run payroll' })).toBeTruthy();
  });

  it('keeps the last figures read when a refresh fails, without taking focus', () => {
    loaded();
    state.summary = { ...state.summary, error: 'Timed out' };
    render(page());
    expect(screen.queryByRole('alert')).toBeNull();
    const line = screen.getByText(/^Could not load the latest/).closest('[role]');
    expect(line?.getAttribute('role')).toBe('status');
    expect(line?.textContent).toContain('Timed out');
    expect(
      screen.getByRole('table', { name: `Payroll totals per employee, ${YEAR}` }),
    ).toBeTruthy();
  });

  it('steps to the year before from the keyboard', () => {
    loaded();
    render(page());
    fireEvent.keyDown(document.body, { key: ',' });
    expect(screen.getByTestId('search').textContent).toBe(`?year=${YEAR - 1}`);
    fireEvent.keyDown(document.body, { key: '.' });
    expect(screen.getByTestId('search').textContent).toBe('');
  });

  it('shows the failure card with a retry when the year could not load', () => {
    state.summary = { data: undefined, error: 'Offline', loading: false };
    render(page());
    expect(screen.getByText(`Could not load the ${YEAR} summary.`)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(state.reload).toHaveBeenCalledTimes(1);
  });
});
