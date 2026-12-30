// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { callErpFunction } from '@erp-platform/api/client';
import PayrollRunDetailPage from './PayrollRunDetailPage';

interface Resource {
  data: unknown;
  error: string | null;
  loading: boolean;
  updatedAt?: number | null;
  lastError?: string | null;
}

const IDLE: Resource = { data: undefined, error: null, loading: false };

const state = vi.hoisted(() => ({
  pick: { data: undefined, error: null, loading: false } as Resource,
  run: { data: undefined, error: null, loading: false } as Resource,
  slips: { data: undefined, error: null, loading: false } as Resource,
  payments: { data: undefined, error: null, loading: false } as Resource,
  unpaid: { data: undefined, error: null, loading: false } as Resource,
  reloadRun: vi.fn(),
  reloadRegister: vi.fn(),
  toast: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) =>
    key === 'entity:PayrollRun:payroll-pick:2'
      ? {
          ...state.pick,
          data: { items: [{ ...RUN, id: 'run-13', run_number: 'PR-0013' }], total: 13 },
          errorStatus: null,
          reload: vi.fn(),
        }
      : key === 'entity:PayrollRun:payroll-pick'
        ? { ...state.pick, errorStatus: null, reload: vi.fn() }
        : key === 'entity:PayrollRun:payroll-record:run-1'
          ? { ...state.run, errorStatus: null, reload: state.reloadRun }
          : key === 'entity:Payslip:payroll-run:run-1'
            ? { ...state.slips, errorStatus: null, reload: vi.fn() }
            : key === 'entity:PayrollPayment:payroll-run:run-1'
              ? { ...state.payments, errorStatus: null, reload: vi.fn() }
              : key === 'payroll:bank-file:run-1:'
                ? { ...state.unpaid, errorStatus: null, reload: vi.fn() }
                : key === 'payroll:register:run:run-1'
                  ? { ...IDLE, reload: state.reloadRegister }
                  : {
                      data: undefined,
                      error: null,
                      errorStatus: null,
                      loading: false,
                      reload: vi.fn(),
                    },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
  useErpBootstrap: () => ({ data: undefined }),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({
  useErpViewer: () => ({}),
  useActionAvailable: () => () => true,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children, actions }: { children: ReactNode; actions?: ReactNode }) => (
    <main>
      <div data-testid="page-actions">{actions}</div>
      {children}
    </main>
  ),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: state.toast }),
}));

const RUN = {
  id: 'run-1',
  run_number: 'PR-0001',
  status: 'calculated',
  currency: 'USD',
  period_start: '2026-11-01',
  period_end: '2026-11-30',
  pay_date: '2026-11-30',
  employee_count: 2,
  total_net: 1650,
  total_gross: 2000,
  total_tax: 200,
  total_deductions: 150,
};
const SLIPS = [
  {
    id: 'ps-2',
    employee_name: 'Bo Chen',
    gross_pay: 800,
    total_deductions: 50,
    tax_amount: 80,
    net_pay: 670,
    status: 'draft',
  },
  {
    id: 'ps-1',
    employee_name: 'Ana Ruiz',
    gross_pay: 1200,
    total_deductions: 100,
    tax_amount: 120,
    net_pay: 980,
    status: 'draft',
  },
];

function loaded(run: Record<string, unknown> = RUN) {
  state.run = { data: run, error: null, loading: false, updatedAt: Date.now() - 30_000 };
  state.slips = {
    data: { items: SLIPS, total: 2, truncated: false },
    error: null,
    loading: false,
    updatedAt: Date.now(),
  };
}

function Where() {
  const location = useLocation();
  return <output data-testid="where">{`${location.pathname}${location.search}`}</output>;
}

const page = (search: string) => (
  <MemoryRouter initialEntries={[`/erp/payroll/run-detail${search}`]}>
    <PayrollRunDetailPage />
    <Where />
  </MemoryRouter>
);

const bodyRows = (table: HTMLElement) =>
  within(table)
    .getAllByRole('row')
    .filter((row) => row.closest('tbody') !== null);

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  state.pick = IDLE;
  state.run = IDLE;
  state.slips = IDLE;
  state.payments = IDLE;
  state.unpaid = IDLE;
  state.reloadRun.mockReset();
  state.reloadRegister.mockReset();
  state.toast.mockReset();
  vi.mocked(callErpFunction).mockReset();
});

describe('PayrollRunDetailPage', () => {
  it('without an id, lists the latest runs and opens one from the keyboard', () => {
    state.pick = {
      data: {
        items: [
          { ...RUN, id: 'run-2', run_number: 'PR-0002' },
          { ...RUN, id: 'run-1' },
        ],
        total: 20,
      },
      error: null,
      loading: false,
      updatedAt: Date.now(),
    };
    render(page(''));
    expect(screen.getByRole('table', { name: 'Recent payroll runs' })).toBeTruthy();
    expect(screen.getByText('Showing 2 of 20 runs')).toBeTruthy();
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(screen.getByTestId('where').textContent).toBe('/erp/payroll/run-detail?id=run-2');
  });

  it('restores the requested page and opens an older run by keyboard', () => {
    render(page('?page=2'));
    expect(screen.getByText('PR-0013')).toBeTruthy();
    expect(screen.getByText('13 of 13 runs')).toBeTruthy();
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(screen.getByTestId('where').textContent).toBe('/erp/payroll/run-detail?id=run-13');
  });

  it('shows the run, its totals, and its payslips by name with a total row', () => {
    loaded();
    render(page('?id=run-1'));
    expect(screen.getByRole('region', { name: 'Run' }).textContent).toContain('PR-0001');
    const table = screen.getByRole('table', { name: 'Payslips in this run' });
    const rows = bodyRows(table);
    expect(rows[0]?.textContent).toContain('Ana Ruiz');
    expect(rows[1]?.textContent).toContain('Bo Chen');
    expect(table.querySelector('tfoot')?.textContent).toContain('$1,650.00');
    expect(screen.getByTestId('page-actions').textContent).toContain('Updated');
    expect(screen.getByText('Live payslips match the run totals.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(state.reloadRegister).toHaveBeenCalledTimes(1);
  });

  it('filters by status or a net discrepancy while checking the full run separately', () => {
    loaded();
    state.slips = {
      ...state.slips,
      data: {
        items: [{ ...SLIPS[0], net_pay: 671, status: 'paid' }, SLIPS[1]],
        total: 2,
        truncated: false,
      },
    };
    render(page('?id=run-1'));
    const table = screen.getByRole('table', { name: 'Payslips in this run' });
    expect(screen.getByText(/Payslips differ from run totals.*net \+\$1\.00/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Payslip status'), { target: { value: 'draft' } });
    expect(table.querySelector('tfoot')?.textContent).toContain('$980.00');
    fireEvent.change(screen.getByLabelText('Payslip status'), { target: { value: '' } });
    fireEvent.click(screen.getByRole('switch', { name: 'Net differences (1)' }));
    expect(bodyRows(table)).toHaveLength(1);
    expect(table.textContent).toContain('Bo Chen');
    expect(table.textContent).toContain('$1.00 above expected');
    expect(table.querySelector('tfoot')?.textContent).toContain('$671.00');
  });

  it('does not compare a partial set or offer steps on a failed refresh', () => {
    loaded();
    state.slips = { ...state.slips, data: { items: SLIPS.slice(0, 1), total: 2, truncated: true } };
    const view = render(page('?id=run-1'));
    expect(screen.queryByText(/run totals/i)).toBeNull();
    expect(screen.getByText('Total of 1 shown')).toBeTruthy();
    state.run = { ...state.run, lastError: 'Offline' };
    view.rerender(page('?id=run-1'));
    expect(screen.queryByRole('button', { name: 'Approve' })).toBeNull();
    expect(screen.getByText(/last one read is shown.*Offline/)).toBeTruthy();
  });

  it('keeps the link to the runs list off paper', () => {
    loaded();
    render(page('?id=run-1'));
    const link = screen.getByRole('link', { name: 'In Payroll runs' });
    expect(link.getAttribute('data-print')).toBe('hide');
    expect(link.getAttribute('href')).toBe('/erp/payroll/runs?record=run-1');
  });

  it('spins Refresh while the payslips it reloads are still loading', () => {
    loaded();
    state.slips = { ...state.slips, loading: true };
    render(page('?id=run-1'));
    const refresh = within(screen.getByTestId('page-actions')).getByRole('button', {
      name: 'Refresh',
    });
    expect(refresh.getAttribute('aria-busy')).toBe('true');
  });

  it('leaves cancelled payslips out of the total when they are shown', () => {
    loaded();
    state.slips = {
      data: {
        items: [
          ...SLIPS,
          {
            id: 'ps-3',
            employee_name: 'Cy Diaz',
            gross_pay: 500,
            total_deductions: 0,
            tax_amount: 50,
            net_pay: 450,
            status: 'cancelled',
          },
        ],
        total: 3,
        truncated: false,
      },
      error: null,
      loading: false,
    };
    render(page('?id=run-1'));
    const table = screen.getByRole('table', { name: 'Payslips in this run' });
    expect(bodyRows(table)).toHaveLength(2);
    fireEvent.click(screen.getByRole('switch', { name: 'Cancelled payslips (1)' }));
    expect(bodyRows(table)).toHaveLength(3);
    const total = table.querySelector('tfoot')?.textContent ?? '';
    expect(total).toContain('Total, without cancelled');
    expect(total).toContain('$1,650.00');
    expect(total).not.toContain('$2,100.00');
  });

  it('asks why a reversal is made, without an asterisk in the field name', () => {
    loaded({ ...RUN, status: 'approved', approved_at: '2026-12-01T10:00:00Z' });
    render(page('?id=run-1'));
    fireEvent.click(screen.getByRole('button', { name: 'Reverse approval' }));
    const sheet = screen.getByRole('dialog', { name: 'Reverse approval: PR-0001' });
    const reason = within(sheet).getByRole('textbox', { name: 'Why it is reversed' });
    expect(reason.getAttribute('aria-required')).toBe('true');
    const confirm = within(sheet).getByRole('button', { name: 'Reverse approval' });
    expect((confirm as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(reason, { target: { value: 'Wrong period' } });
    expect((confirm as HTMLButtonElement).disabled).toBe(false);
  });

  it('keeps the payslip search in the URL and clears a search that matches nobody', () => {
    loaded();
    render(page('?id=run-1&q=zed'));
    expect(screen.getByText('No payslip matches')).toBeTruthy();
    expect(screen.getByText('Nobody in this run is named like “zed”.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }));
    expect(screen.getByTestId('where').textContent).toBe('/erp/payroll/run-detail?id=run-1');
    expect(bodyRows(screen.getByRole('table', { name: 'Payslips in this run' }))).toHaveLength(2);
  });

  it('lands focus on the run once a step it took is no longer offered', async () => {
    loaded();
    vi.mocked(callErpFunction).mockResolvedValue(undefined);
    const view = render(page('?id=run-1'));
    const submit = screen.getByRole('button', { name: 'Request approval' });
    submit.focus();
    await act(async () => {
      fireEvent.click(submit);
    });
    expect(state.toast).toHaveBeenCalledWith(
      'Approval requested. A run no approver covers is approved at once.',
      'success',
    );
    loaded({ ...RUN, status: 'approved', approved_at: '2026-12-01T10:00:00Z' });
    view.rerender(page('?id=run-1'));
    expect(screen.queryByRole('button', { name: 'Request approval' })).toBeNull();
    const band = screen.getByRole('region', { name: 'Run' });
    expect(document.activeElement).toBe(band);
    expect(band.className).toContain('focus-visible:ring-2');
  });

  it('keeps focus on a step while it runs', async () => {
    loaded();
    let finish: (value: undefined) => void = () => undefined;
    vi.mocked(callErpFunction).mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    render(page('?id=run-1'));
    const step = screen.getByRole('button', { name: 'Request approval' });
    step.focus();
    fireEvent.click(step);
    expect(step.getAttribute('aria-disabled')).toBe('true');
    expect((step as HTMLButtonElement).disabled).toBe(false);
    expect(document.activeElement).toBe(step);
    await act(async () => {
      finish(undefined);
    });
    expect(state.toast).toHaveBeenCalledWith(
      'Approval requested. A run no approver covers is approved at once.',
      'success',
    );
  });

  it('pays the rest of a partly paid run and lists what was paid and what came back', async () => {
    loaded({ ...RUN, status: 'partially_paid', accrual_date: '2026-11-30' });
    state.payments = {
      data: {
        items: [
          {
            id: 'pay-2',
            kind: 'return',
            method: 'bank',
            payslip_id: 'ps-2',
            payslip_count: 1,
            amount: 670,
            payment_date: '2026-12-02',
            reason: 'Account closed',
          },
          {
            id: 'pay-1',
            kind: 'payment',
            method: 'bank',
            payslip_count: 2,
            amount: 1650,
            payment_date: '2026-11-30',
            reference: 'TRF-9',
          },
        ],
        total: 2,
      },
      error: null,
      loading: false,
    };
    state.unpaid = {
      data: {
        runNumber: 'PR-0001',
        payDate: '2026-11-30',
        currency: 'USD',
        total: 670,
        withoutAccount: [],
        transfers: [
          {
            payslipId: 'ps-2',
            employeeId: 'e-2',
            name: 'Bo Chen',
            bank: 'First Bank',
            account: '222',
            amount: 670,
            reference: '',
          },
        ],
      },
      error: null,
      loading: false,
    };
    vi.mocked(callErpFunction).mockResolvedValue({ paid: true });
    render(page('?id=run-1'));
    expect(screen.getByRole('region', { name: 'Run' }).textContent).toContain('Partly paid');
    expect(screen.getByRole('region', { name: 'Run' }).textContent).toContain('cost booked on');
    const paid = bodyRows(screen.getByRole('table', { name: 'Payments of this run' }));
    expect(paid[0]?.textContent).toContain('Came back');
    expect(paid[0]?.textContent).toContain('Bo Chen');
    expect(paid[0]?.textContent).toContain('Account closed');
    expect(paid[1]?.textContent).toContain('2 employees');

    fireEvent.click(screen.getByRole('button', { name: 'Pay the rest' }));
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Pay $670.00' }));
    });
    expect(callErpFunction).toHaveBeenCalledWith(
      'payPayrollRun',
      expect.objectContaining({
        payroll_run_id: 'run-1',
        payment_method: 'bank',
        payslip_ids: ['ps-2'],
      }),
    );
  });

  it('asks for the day the cost is booked on', async () => {
    loaded();
    vi.mocked(callErpFunction).mockResolvedValue(undefined);
    render(page('?id=run-1'));
    fireEvent.click(screen.getByRole('button', { name: 'Change booking date' }));
    const sheet = screen.getByRole('dialog', { name: 'Change booking date: PR-0001' });
    const confirm = within(sheet).getByRole<HTMLButtonElement>('button', {
      name: 'Change booking date',
    });
    expect(confirm.disabled).toBe(true);
    fireEvent.change(within(sheet).getByLabelText(/^Book the cost on/), {
      target: { value: '2026-12-01' },
    });
    await act(async () => {
      fireEvent.click(confirm);
    });
    expect(callErpFunction).toHaveBeenCalledWith('changePayrollBookingDate', {
      payroll_run_id: 'run-1',
      accrual_date: '2026-12-01',
    });
  });

  it('keeps the run read last when its refresh fails, as a quiet line', () => {
    loaded();
    state.run = { ...state.run, error: 'Timed out' };
    render(page('?id=run-1'));
    expect(screen.queryByRole('alert')).toBeNull();
    expect(
      screen.getByText('Could not load the latest run; the last one read is shown. Timed out'),
    ).toBeTruthy();
    expect(screen.getByRole('region', { name: 'Run' }).textContent).toContain('PR-0001');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(state.reloadRun).toHaveBeenCalledTimes(1);
  });

  it('shows the failure card with a retry when the run could not load', () => {
    state.run = { data: undefined, error: 'Not found', loading: false };
    render(page('?id=run-1'));
    expect(screen.getByText('Could not load this run.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(state.reloadRun).toHaveBeenCalledTimes(1);
  });
});
