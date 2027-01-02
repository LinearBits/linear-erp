// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import LoanPage from './LoanPage';

const state = vi.hoisted(() => ({
  loan: {} as Record<string, unknown>,
  items: [] as Record<string, unknown>[],
  entries: [] as Record<string, unknown>[],
  failing: '',
  lastError: null as string | null,
  truncated: false,
  denied: new Set<string>(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const idle = {
      error: null,
      lastError: state.failing && key?.startsWith(state.failing) ? state.lastError : null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
    };
    if (!key) return { ...idle, data: undefined };
    if (state.failing && key.startsWith(state.failing) && !state.lastError)
      return { ...idle, data: undefined, error: 'The connection dropped' };
    if (key.startsWith('entity:EmployeeLoan:')) return { ...idle, data: state.loan };
    if (key.startsWith('entity:PayrollPayItem:'))
      return {
        ...idle,
        data: { items: state.items, total: state.items.length, truncated: state.truncated },
      };
    if (key.startsWith('entity:EmployeeLoanEntry:'))
      return {
        ...idle,
        data: { items: state.entries, total: state.entries.length, truncated: state.truncated },
      };
    if (key.startsWith('entity:Account:'))
      return {
        ...idle,
        data: {
          items: [{ id: 'acc-1', account_code: '1000', account_name: 'Cash on Hand' }],
          total: 1,
        },
      };
    return { ...idle, data: undefined };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(async () => ({})),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({ useActionAvailable: () => () => true }));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map([['e1', 'Hana Ali']]) }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({}),
  useErpCan: () => (permission: string) => !state.denied.has(permission),
  useErpCurrency: () => 'USD',
  useErpCompany: () => ({ id: 'co-1', name: 'Acme Ltd', currency: 'USD' }),
  useErpBootstrap: () => ({ data: undefined }),
}));

const called = vi.mocked(callErpFunction);

function show(loan: Record<string, unknown> = {}) {
  state.loan = {
    id: 'l1',
    employee_id: 'e1',
    kind: 'loan',
    principal: 900,
    installment_amount: 300,
    outstanding: 600,
    first_deduction_date: '2026-06-30',
    status: 'active',
    ...loan,
  };
  return render(
    <MemoryRouter initialEntries={['/erp/payroll/loan?id=l1']}>
      <LoanPage />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  state.items = [
    { id: 'i2', effective_date: '2026-07-31', amount: 300 },
    { id: 'i3', effective_date: '2026-08-31', amount: 300 },
  ];
  state.entries = [
    {
      id: 'n2',
      entry_type: 'repayment',
      entry_date: '2026-07-02',
      amount: -300,
      payment_method: 'cash',
    },
    { id: 'n1', entry_type: 'paid_out', entry_date: '2026-06-01', amount: 900, reference: 'TRF-1' },
  ];
  state.failing = '';
  state.lastError = null;
  state.truncated = false;
  state.denied.clear();
  called.mockClear();
});
afterEach(cleanup);

describe('LoanPage', () => {
  it('shows what is owed, what comes next, and what happened', () => {
    show();
    expect(screen.getByRole('heading', { name: 'Hana Ali' })).toBeTruthy();
    expect(within(screen.getByLabelText('What is owed')).getByText('$600.00')).toBeTruthy();
    expect(screen.getByText('2 months left')).toBeTruthy();
    const plan = screen.getByRole('table', { name: 'Deductions still to come' });
    expect(plan.querySelector('tfoot')?.textContent).toBe('Planned total$600.00');
    const history = screen.getByRole('table', { name: 'History of this loan' });
    expect(within(history).getByText('Paid out')).toBeTruthy();
    expect(within(history).getByText('TRF-1')).toBeTruthy();
  });

  it('filters by entry type and reference and changes history order without losing undo eligibility', () => {
    show();
    const history = within(screen.getByRole('table', { name: 'History of this loan' }));
    fireEvent.change(screen.getByRole('combobox', { name: 'History order' }), {
      target: { value: 'oldest' },
    });
    expect(history.getAllByRole('row')[1]?.textContent).toContain('TRF-1');
    fireEvent.change(screen.getByRole('combobox', { name: 'Entry type' }), {
      target: { value: 'repayment' },
    });
    expect(history.queryByText('TRF-1')).toBeNull();
    expect(history.getByRole('button', { name: /^Undo paid back/ })).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search loan history' }), {
      target: { value: 'trf-1' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(history.getByText('TRF-1')).toBeTruthy();
  });

  it('withholds repayment, rescheduling and undo when the records are incomplete', () => {
    state.truncated = true;
    show();
    expect(screen.getByRole('button', { name: 'Record repayment' })).toHaveProperty(
      'disabled',
      true,
    );
    expect(screen.getByRole('button', { name: 'Change deductions' })).toHaveProperty(
      'disabled',
      true,
    );
    expect(screen.queryByRole('button', { name: /^Undo paid back/ })).toBeNull();
  });

  it('pays out an approved loan from the account chosen', async () => {
    state.items = [];
    state.entries = [];
    show({ status: 'approved', outstanding: 0 });
    fireEvent.click(screen.getByRole('button', { name: 'Pay out' }));
    const sheet = screen.getByRole('dialog', { name: /Pay out: Hana Ali/ });
    fireEvent.change(within(sheet).getByLabelText(/Paid by/), { target: { value: 'cash' } });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Pay out $900.00' }));
    expect(within(sheet).getByText('Choose the account the money left.')).toBeTruthy();
    expect(called).not.toHaveBeenCalled();
    fireEvent.change(within(sheet).getByLabelText(/Paid from/), { target: { value: 'acc-1' } });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Pay out $900.00' }));
    await waitFor(() =>
      expect(called).toHaveBeenCalledWith(
        'payOutEmployeeLoan',
        expect.objectContaining({ id: 'l1', payment_method: 'cash', payment_account_id: 'acc-1' }),
      ),
    );
  });

  it('records a repayment once, up to what no payroll run holds', async () => {
    show({ outstanding: 900 });
    expect(screen.getByText('$300.00 is on a payroll run to approve')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Record repayment' }));
    const sheet = screen.getByRole('dialog', { name: /Record repayment: Hana Ali/ });
    const save = within(sheet).getByRole('button', { name: 'Record repayment' });
    fireEvent.change(within(sheet).getByLabelText(/^Amount/), { target: { value: '601' } });
    fireEvent.click(save);
    expect(within(sheet).getByText('At most $600.00 can be paid back now.')).toBeTruthy();
    called.mockRejectedValueOnce(new Error('The month is closed'));
    fireEvent.change(within(sheet).getByLabelText(/^Amount/), { target: { value: '200' } });
    fireEvent.click(save);
    await waitFor(() => expect(within(sheet).getByText('The month is closed')).toBeTruthy());
    fireEvent.click(save);
    await waitFor(() => expect(called).toHaveBeenCalledTimes(2));
    const ids = called.mock.calls.map(
      ([, data]) => (data as { repayment_id: string }).repayment_id,
    );
    expect(ids[0]).toBe(ids[1]);
    expect(called.mock.calls[1]![1]).toMatchObject({ id: 'l1', amount: 200 });
  });

  it('says how long the changed deductions take', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Change deductions' }));
    const sheet = screen.getByRole('dialog', { name: /Change deductions: Hana Ali/ });
    fireEvent.change(within(sheet).getByLabelText(/Taken each month/), {
      target: { value: '150' },
    });
    expect(within(sheet).getByRole('status').textContent).toBe('Repaid in 4 months.');
    fireEvent.click(within(sheet).getByRole('button', { name: 'Change deductions' }));
    await waitFor(() =>
      expect(called).toHaveBeenCalledWith('rescheduleEmployeeLoan', {
        id: 'l1',
        installment_amount: 150,
        next_deduction_date: '2026-07-31',
      }),
    );
  });

  it('undoes a repayment with a reason', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: /^Undo paid back/ }));
    const sheet = screen.getByRole('dialog', { name: 'Undo this entry' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Undo it' }));
    expect(within(sheet).getByText('Say why it is undone.')).toBeTruthy();
    fireEvent.change(within(sheet).getByLabelText(/Why/), { target: { value: 'Check bounced' } });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Undo it' }));
    await waitFor(() =>
      expect(called).toHaveBeenCalledWith('reverseEmployeeLoanEntry', {
        entry_id: 'n2',
        reason: 'Check bounced',
      }),
    );
  });

  it('offers no money buttons to someone who only reads payroll', () => {
    state.denied.add('payroll_runs:edit').add('payroll_runs:approve');
    show();
    for (const name of ['Record repayment', 'Change deductions', 'Write off', 'Cancel'])
      expect(screen.queryByRole('button', { name })).toBeNull();
    expect(screen.queryByRole('button', { name: /^Undo/ })).toBeNull();
  });

  it('offers a retry when the loan could not load', () => {
    state.failing = 'entity:EmployeeLoan:';
    show();
    expect(screen.getByRole('alert').textContent).toContain('Could not load this loan.');
  });

  it('allows exact minor-unit full repayment, clears reschedule errors on edit, and guards stale loan reads', async () => {
    state.items = [{ id: 'i1', effective_date: '2026-07-31', amount: 67.2 }];
    show({ outstanding: 100.3 });
    fireEvent.click(screen.getByRole('button', { name: 'Record repayment' }));
    const repaySheet = screen.getByRole('dialog', { name: /Record repayment: Hana Ali/ });
    fireEvent.change(within(repaySheet).getByLabelText(/^Amount/), { target: { value: '67.2' } });
    fireEvent.change(within(repaySheet).getByLabelText(/Paid into/), {
      target: { value: 'acc-1' },
    });
    fireEvent.click(within(repaySheet).getByRole('button', { name: 'Record repayment' }));
    await waitFor(() =>
      expect(called).toHaveBeenCalledWith(
        'recordEmployeeLoanRepayment',
        expect.objectContaining({ id: 'l1', amount: 67.2 }),
      ),
    );

    fireEvent.click(screen.getByRole('button', { name: 'Change deductions' }));
    const resched = screen.getByRole('dialog', { name: /Change deductions: Hana Ali/ });
    const monthlyInput = within(resched).getByLabelText(/Taken each month/);
    fireEvent.change(monthlyInput, { target: { value: '0.1' } });
    fireEvent.click(within(resched).getByRole('button', { name: 'Change deductions' }));
    expect(within(resched).getByText(/more than 120 months/)).toBeTruthy();
    fireEvent.change(monthlyInput, { target: { value: '20' } });
    expect(within(resched).queryByText(/more than 120 months/)).toBeNull();

    cleanup();
    state.failing = 'entity:EmployeeLoan:';
    state.lastError = 'Refresh failed';
    show({ outstanding: 100.3 });
    expect(
      (screen.getByRole('button', { name: 'Record repayment' }) as HTMLButtonElement).disabled,
    ).toBe(true);
    expect(screen.getByText(/Could not load the loan/)).toBeTruthy();
  });
});
