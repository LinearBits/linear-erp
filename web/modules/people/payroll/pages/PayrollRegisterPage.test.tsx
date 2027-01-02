// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { readPayrollRegister, type PayrollRegister } from '../lib/payrollRegister';
import PayrollRegisterPage from './PayrollRegisterPage';

const state = vi.hoisted(() => ({
  resource: { data: undefined, error: null, loading: false } as {
    data: unknown;
    error: string | null;
    loading: boolean;
  },
  keys: [] as (string | null)[],
  denied: new Set<string>(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    state.keys.push(key);
    return { ...state.resource, errorStatus: null, reload: vi.fn() };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'USD',
  useErpCan: () => (permission: string) => !state.denied.has(permission),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));

const register = (over: Record<string, unknown> = {}): PayrollRegister =>
  readPayrollRegister({
    period_from: '2026-06-01',
    period_to: '2026-06-30',
    currency: 'USD',
    columns: [
      { key: 'base', label: 'Base pay', kind: 'pay' },
      { key: 'deduction:c1', label: 'Fund', kind: 'deduction', statutory_code: 'pension' },
    ],
    employees: [
      {
        employee_id: 'e-1',
        employee_name: 'Mona Ali',
        tax_id: 'TX-1',
        totals: { gross: 3000, taxable: 3000, tax: 300, deductions: 150, net: 2550 },
        amounts: { base: 3000, 'deduction:c1': 150 },
        missing: ['social_security_number'],
      },
    ],
    totals: { gross: 3000, tax: 300, deductions: 150, net: 2550 },
    statutory: [{ code: 'pension', employee: 150, employer: 0 }],
    owed: { income_tax: 300, deductions: 150 },
    runs: [{ id: 'r-1', run_number: 'PR-2026-06', status: 'approved' }],
    ...over,
  });

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

const show = (search = '') =>
  render(
    <MemoryRouter initialEntries={[`/erp/payroll/register${search}`]}>
      <PayrollRegisterPage />
      <Search />
    </MemoryRouter>,
  );

describe('PayrollRegisterPage', () => {
  beforeEach(() => {
    state.resource = { data: register(), error: null, loading: false };
    state.keys = [];
    state.denied = new Set();
  });
  afterEach(cleanup);

  it('shows the month with its totals, its runs and who lacks a number', () => {
    show('?month=2026-06');
    expect(state.keys).toContain('payroll:register:2026-06');
    const table = screen.getByRole('table', { name: /Full register/ });
    expect(within(table).getByText('Fund')).toBeTruthy();
    expect(within(table).getAllByText('$2,550.00')).toHaveLength(2);
    expect(screen.getByRole('link', { name: 'PR-2026-06' })).toBeTruthy();
    expect(screen.getByText(/paid without an insurance number/)).toBeTruthy();
  });

  it('switches to a return and keeps it in the address', () => {
    show('?month=2026-06');
    fireEvent.click(screen.getByRole('button', { name: 'Social insurance return' }));
    expect(screen.getByTestId('search').textContent).toContain('view=insurance');
    expect(screen.getByText('Pension, employee')).toBeTruthy();
    expect(screen.queryByText('Base pay')).toBeNull();
  });

  it('keeps personal-number searches local and filters employees by missing numbers', () => {
    show('?month=2026-06');
    const search = screen.getByRole('searchbox', { name: 'Find an employee' });
    fireEvent.change(search, { target: { value: 'TX-1' } });
    expect(screen.getByTestId('search').textContent).toBe('?month=2026-06');
    fireEvent.change(screen.getByRole('combobox', { name: 'Filter employees' }), {
      target: { value: 'tax' },
    });
    expect(screen.getByText('No employee matches')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    const table = screen.getByRole('table', { name: /Full register/ });
    fireEvent.click(within(table).getByRole('button', { name: 'Net pay' }));
    expect(
      within(table).getByRole('columnheader', { name: 'Net pay' }).getAttribute('aria-sort'),
    ).toBe('ascending');
    expect(within(table).getByText('Mona Ali')).toBeTruthy();
  });

  it('opens one run, and goes back to the month', () => {
    show('?run=r-1');
    expect(state.keys).toContain('payroll:register:run:r-1');
    fireEvent.click(screen.getByRole('button', { name: 'Show a whole month' }));
    expect(screen.getByTestId('search').textContent).not.toContain('run=');
    expect(screen.getByTestId('search').textContent).toContain('month=2026-06');
  });

  it('does not link profiles from the missing-number warning without access', () => {
    state.denied.add('employees:view');
    show();
    expect(screen.queryByRole('link', { name: 'Mona Ali' })).toBeNull();
    expect(screen.getByText(/paid without an insurance number/)).toBeTruthy();
  });

  it('warns when the payslips do not agree with their run', () => {
    state.resource.data = register({ differences: ['PR-2026-06 says tax of 1.00.'] });
    show();
    expect(screen.getByRole('alert').textContent).toContain('PR-2026-06 says tax of 1.00.');
  });

  it('says so when no component is marked, nothing was issued, or the read failed', () => {
    state.resource.data = register({ statutory: [] });
    show('?view=insurance');
    expect(screen.getByRole('link', { name: 'Mark the components' })).toBeTruthy();
    cleanup();
    state.resource.data = register({ employees: [], runs: [] });
    show('?month=2026-06');
    expect(screen.getByText(/No payslips issued for/)).toBeTruthy();
    cleanup();
    state.resource = { data: undefined, error: 'offline', loading: false };
    show();
    expect(screen.getByText('Could not load the payroll register.')).toBeTruthy();
  });

  it('asks nothing of the server without the right to view pay', () => {
    state.denied.add('employeecompensation:view');
    show();
    expect(state.keys).toEqual([]);
    expect(screen.getByText('Pay details are hidden')).toBeTruthy();
  });

  it('disables CSV export while loading or stale after a refresh failure', () => {
    state.resource = { data: register(), error: null, loading: true };
    show('?month=2026-06');
    expect(
      (screen.getByRole('button', { name: /Download .* as CSV/i }) as HTMLButtonElement).disabled,
    ).toBe(true);
    cleanup();
    (state.resource as { lastError?: string | null }).lastError = 'Network timeout';
    state.resource.loading = false;
    show('?month=2026-06');
    expect(screen.getByText(/Could not load the latest figures/)).toBeTruthy();
    expect(
      (screen.getByRole('button', { name: /Download .* as CSV/i }) as HTMLButtonElement).disabled,
    ).toBe(true);
  });
});
