// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import FinalSettlementPage from './FinalSettlementPage';

const state = vi.hoisted(() => ({
  answer: undefined as unknown,
  leavers: [] as Record<string, unknown>[],
  error: null as string | null,
  lastError: null as string | null,
  denied: new Set<string>(),
  viewer: { employeeIds: [] as string[], userId: 'u9', roles: [] as string[] },
  printed: [] as string[],
}));

vi.mock('@erp/components/useReviewResource', () => ({
  useReviewResource: (key: string | null, load: (signal: AbortSignal) => unknown) => ({
    load: key?.startsWith('entity:Employee:') && load(new AbortController().signal),
    data: state.error
      ? undefined
      : key?.startsWith('entity:Employee:')
        ? { items: state.leavers, total: state.leavers.length }
        : state.answer,
    error: state.error,
    lastError: state.lastError,
    loading: false,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(async () => ({})),
  listEntities: vi.fn(),
}));
vi.mock('@erp/components/printFrame', () => ({
  printHtml: (html: string) => state.printed.push(html) > 0,
  downloadHtml: vi.fn(),
}));
vi.mock('@erp/hooks/useErpActionContext', async () => {
  const { actionAvailable } = await import('@erp/kit/actionRules');
  return {
    useErpViewer: () => state.viewer,
    useActionAvailable: () => (action: never, record: never) =>
      actionAvailable(action, record, { ...state.viewer, now: new Date() }),
  };
});
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({}),
  useErpCan: () => (permission: string) => !state.denied.has(permission),
  useErpCompany: () => ({ id: 'co-1', name: 'Acme Ltd', currency: 'USD' }),
  useErpBootstrap: () => ({ data: undefined }),
}));

const { readSettlement } = await import('../lib/finalSettlement');
const called = vi.mocked(callErpFunction);

const settlement = (extra: Record<string, unknown> = {}) => ({
  id: 's1',
  employee_id: 'e1',
  employee_name: 'Mona Ali',
  service_start: '2024-07-01',
  last_day: '2026-06-30',
  leaving_as: 'resigned',
  status: 'draft',
  service_years: 2,
  month_pay: 3000,
  day_pay: 100,
  currency: 'USD',
  total_pay: 1000,
  total_deductions: 150,
  prepared_by: 'u1',
  loans_owed: 600,
  waiting: 0,
  runs: [],
  lines: [
    {
      line_type: 'leave',
      name: 'Unused leave: Annual',
      detail: '8 days at 100.00',
      amount: 800,
      is_taxable: true,
    },
    { line_type: 'other_pay', name: 'Notice pay', amount: 200, is_taxable: true },
    { line_type: 'equipment', name: 'Phone', amount: 150, deduction: true },
  ],
  ...extra,
});

function show(answer: Record<string, unknown> | null, blocked = '', at = '?employee=e1') {
  state.answer = { settlement: readSettlement(answer), blocked };
  return render(
    <MemoryRouter initialEntries={[`/erp/payroll/final-settlement${at}`]}>
      <FinalSettlementPage />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  state.error = null;
  state.lastError = null;
  state.leavers = [];
  state.denied = new Set();
  state.viewer = { employeeIds: [], userId: 'u9', roles: [] };
  state.printed = [];
  called.mockReset();
  called.mockResolvedValue({});
});
afterEach(cleanup);

describe('FinalSettlementPage', () => {
  it('lists who is leaving when nobody is named', () => {
    state.leavers = [{ id: 'e1', full_name: 'Mona Ali', termination_date: '2026-06-30' }];
    show(null, '', '');
    expect(screen.getByText('Who is leaving')).toBeTruthy();
    expect(screen.getByText('Mona Ali')).toBeTruthy();
    expect(vi.mocked(listEntities).mock.lastCall?.[1]?.filter).toMatchObject({
      include_archived: true,
    });
  });

  it('shows commission still owed, and what pays it', () => {
    show(settlement());
    expect(screen.queryByText('Commission still owed')).toBeNull();
    cleanup();
    show(settlement({ commission_owed: 80 }));
    expect(screen.getByText('Commission still owed')).toBeTruthy();
    expect(screen.getByText('Pay it from the Commissions page')).toBeTruthy();
    cleanup();
    show(settlement({ commission_owed: 80, commission_with_payroll: true }));
    expect(
      screen.getByText('The final pay adds what was earned by the end of its period'),
    ).toBeTruthy();
  });

  it('says what is missing before it can be worked out', () => {
    show(null, 'Set the last working day on the employee first.');
    expect(screen.getByText('Set the last working day on the employee first.')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Prepare the settlement' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Open the employee' })).toBeTruthy();
  });

  it('prepares one with lines of its own, and checks them first', async () => {
    show(null);
    fireEvent.click(screen.getByRole('button', { name: 'Prepare the settlement' }));
    fireEvent.click(screen.getByRole('button', { name: /^Add other pay/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Save for approval' }));
    expect(screen.getByText('Say what it is.')).toBeTruthy();
    expect(called).not.toHaveBeenCalled();
    fireEvent.click(
      within(screen.getByRole('radiogroup', { name: 'Type' })).getByRole('radio', {
        name: 'Equipment not returned',
      }),
    );
    fireEvent.change(screen.getByLabelText(/^Amount/), { target: { value: '150.5' } });
    fireEvent.change(screen.getByLabelText(/^What it is/), { target: { value: 'Phone' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save for approval' }));
    await waitFor(() =>
      expect(called).toHaveBeenCalledWith('prepareFinalSettlement', {
        employee_id: 'e1',
        notes: '',
        lines: [{ line_type: 'equipment', name: 'Phone', amount: 150.5, is_taxable: false }],
      }),
    );
  });

  it('shows the lines, and someone else approves it', async () => {
    show(settlement());
    const lines = screen.getByRole('table', { name: 'Lines of the settlement' });
    expect(within(lines).getByText('8 days at 100.00')).toBeTruthy();
    expect(within(lines).getByText('Taken off after tax')).toBeTruthy();
    expect(screen.getByText('The final pay takes it off too')).toBeTruthy();
    expect(screen.getByText('Before tax and loans')).toBeTruthy();
    expect(screen.getByText('$850.00')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Approve' }));
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Approve' }));
    await waitFor(() =>
      expect(called).toHaveBeenCalledWith('approveFinalSettlement', { id: 's1' }),
    );
  });

  it('does not offer approval to who prepared it, nor anything to the leaver', () => {
    state.viewer = { employeeIds: [], userId: 'u1', roles: [] };
    show(settlement());
    expect(screen.queryByRole('button', { name: 'Approve' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Prepare again' })).toBeTruthy();
    cleanup();
    state.viewer = { employeeIds: ['e1'], userId: 'u2', roles: [] };
    show(settlement());
    expect(screen.queryByRole('button', { name: 'Approve' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Prepare again' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Discard' })).toBeNull();
  });

  it('previews manual adjustments, duplicates a line independently and restores its removal', () => {
    show(settlement());
    fireEvent.click(screen.getByRole('button', { name: 'Prepare again' }));
    expect(screen.getByText('Manual adjustments $50.00')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Duplicate line 1' }));
    expect(screen.getByText('Manual adjustments $250.00')).toBeTruthy();
    const amounts = screen.getAllByLabelText(/^Amount/);
    fireEvent.change(amounts[1]!, { target: { value: '1.25' } });
    expect(amounts[0]).toHaveProperty('value', '200');
    expect(screen.getByText('Manual adjustments $51.25')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Remove line 2' }));
    expect(screen.getByText('Manual adjustments $50.00')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Undo removal' }));
    expect(screen.getByText('Manual adjustments $51.25')).toBeTruthy();
  });

  it('blocks stale saves and actions when a draft changes while open', () => {
    const view = show(settlement());
    fireEvent.click(screen.getByRole('button', { name: 'Prepare again' }));
    state.answer = {
      settlement: readSettlement(settlement({ prepared_by: 'u3', notes: 'Edited elsewhere' })),
      blocked: '',
    };
    view.rerender(
      <MemoryRouter initialEntries={['/erp/payroll/final-settlement?employee=e1']}>
        <FinalSettlementPage />
      </MemoryRouter>,
    );
    expect(screen.getByText(/Reopen it before saving/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Save for approval' }));
    expect(called).not.toHaveBeenCalled();
  });

  it('hides approval on empty or obsolete drafts and on failed refreshes', () => {
    show(settlement({ lines: [] }));
    expect(screen.queryByRole('button', { name: 'Approve' })).toBeNull();
    cleanup();
    show(settlement({ changed: true }));
    expect(screen.queryByRole('button', { name: 'Approve' })).toBeNull();
    cleanup();
    state.lastError = 'Offline';
    show(settlement());
    expect(screen.queryByRole('button', { name: 'Approve' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Prepare again' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Print or save as PDF' })).toHaveProperty(
      'disabled',
      true,
    );
  });

  it('requires compensation access and respects payslip access when opening a linked run', () => {
    state.denied.add('employeecompensation:view');
    show(settlement());
    expect(screen.queryByText('Mona Ali')).toBeNull();
    expect(screen.getByText('Settlement access required')).toBeTruthy();
    cleanup();
    state.denied.clear();
    const approved = settlement({
      status: 'approved',
      runs: [{ id: 'r1', run_number: 'FP-2026-06', status: 'paid', payslip_id: 'slip&1' }],
    });
    show(approved);
    expect(screen.getByRole('link', { name: 'Open payslip' }).getAttribute('href')).toBe(
      '/erp/payroll/payslip?id=slip%261',
    );
    expect(screen.queryByRole('button', { name: 'Cancel' })).toBeNull();
    cleanup();
    state.denied.add('payslips:view');
    show(approved);
    expect(screen.queryByRole('link', { name: 'Open payslip' })).toBeNull();
  });

  it('leads an approved one to the final pay, then to its run', () => {
    show(settlement({ status: 'approved', waiting: 3 }));
    expect(
      screen.getByRole('link', { name: 'Calculate the final pay' }).getAttribute('href'),
    ).toContain('final=e1&day=2026-06-30');
    expect(screen.getByText('Waiting for the final pay run')).toBeTruthy();
    cleanup();
    show(
      settlement({
        status: 'approved',
        runs: [{ id: 'r1', run_number: 'FP-2026-06', status: 'approved' }],
      }),
    );
    expect(screen.queryByRole('link', { name: 'Calculate the final pay' })).toBeNull();
    expect(screen.getByRole('link', { name: 'FP-2026-06' }).getAttribute('href')).toContain('r1');
  });

  it('warns when the dates moved, and prints with every value escaped', () => {
    show(settlement({ changed: true, notes: '<b>Badge</b> back' }));
    expect(screen.getByText('The employee’s dates changed since')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Print or save as PDF' }));
    expect(state.printed[0]).toContain('Unused leave: Annual');
    expect(state.printed[0]).toContain('&lt;b&gt;Badge');
    expect(state.printed[0]).toContain('$850.00');
  });

  it('says so when it cannot be loaded', () => {
    state.error = 'Server down';
    show(null);
    expect(screen.getByText('Could not load the settlement.')).toBeTruthy();
  });

  it('lets approvers without payroll_runs:create cancel an approved unlinked settlement', () => {
    state.denied.add('payroll_runs:create');
    show(settlement({ status: 'approved', runs: [] }));
    expect(screen.getByRole('button', { name: 'Cancel' })).toBeTruthy();
  });
});
