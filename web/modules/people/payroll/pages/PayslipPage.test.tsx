// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { printHtml } from '@erp/components/printFrame';
import PayslipPage from './PayslipPage';

interface Resource {
  data: unknown;
  lastErrorStatus?: number | null;
  error: string | null;
  loading: boolean;
  updatedAt?: number | null;
}

const IDLE: Resource = { data: undefined, error: null, loading: false };

const state = vi.hoisted(() => ({
  pick: { data: undefined, error: null, loading: false } as Resource,
  slip: { data: undefined, error: null, loading: false } as Resource,
  lines: { data: undefined, error: null, loading: false } as Resource,
  run: { data: undefined, error: null, loading: false } as Resource,
  reloadSlip: vi.fn(),
  reloadLines: vi.fn(),
  reloadRun: vi.fn(),
  canOpenRun: true,
  reads: [] as string[],
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    if (key) state.reads.push(key);
    if (key === 'entity:Payslip:payroll-pick:3')
      return {
        ...state.pick,
        data: { items: [], total: 16 },
        errorStatus: null,
        reload: vi.fn(),
      };
    if (key === 'entity:Payslip:payroll-pick:2')
      return {
        ...state.pick,
        data: {
          items: [{ id: 'ps-16', employee_name: 'Rana Salem', net_pay: 910, status: 'paid' }],
          total: 16,
        },
        errorStatus: null,
        reload: vi.fn(),
      };
    return key === 'entity:Payslip:payroll-pick'
      ? { ...state.pick, errorStatus: null, reload: vi.fn() }
      : key === 'entity:Payslip:payroll-record:ps-1'
        ? { ...state.slip, errorStatus: null, reload: state.reloadSlip }
        : key === 'entity:PayslipLine:payroll-lines:ps-1'
          ? { ...state.lines, errorStatus: null, reload: state.reloadLines }
          : key === 'entity:PayrollRun:payroll-label:run-1'
            ? { ...state.run, errorStatus: null, reload: state.reloadRun }
            : { data: undefined, error: null, errorStatus: null, loading: false, reload: vi.fn() };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({ useActionAvailable: () => () => true }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => permission !== 'payroll_runs:view' || state.canOpenRun,
  useErpCompany: () => ({ id: 'co-1', name: 'Acme Ltd', currency: 'USD' }),
}));
vi.mock('@erp/components/printFrame', () => ({
  printHtml: vi.fn(() => true),
  downloadHtml: vi.fn(),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children, actions }: { children: ReactNode; actions?: ReactNode }) => (
    <main>
      <div data-testid="page-actions">{actions}</div>
      {children}
    </main>
  ),
}));

const SLIP = {
  id: 'ps-1',
  employee_name: 'Ana Ruiz',
  payroll_run_id: 'run-1',
  period_start: '2026-11-01',
  period_end: '2026-11-30',
  status: 'finalized',
  currency: 'USD',
  gross_pay: 1200,
  total_deductions: 100,
  tax_amount: 120,
  net_pay: 980,
};

function loaded() {
  state.slip = { data: SLIP, error: null, loading: false, updatedAt: Date.now() - 90_000 };
  state.lines = { data: [], error: null, loading: false, updatedAt: Date.now() };
  state.run = { data: { number: 'PR-0001', payDate: '2026-11-30' }, error: null, loading: false };
}

const page = (search: string) => (
  <MemoryRouter initialEntries={[`/erp/payroll/payslip${search}`]}>
    <PayslipPage />
  </MemoryRouter>
);

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  state.pick = IDLE;
  state.slip = IDLE;
  state.lines = IDLE;
  state.run = IDLE;
  state.reloadSlip.mockReset();
  state.reloadLines.mockReset();
  state.reloadRun.mockReset();
  state.canOpenRun = true;
  state.reads = [];
  vi.mocked(printHtml).mockClear();
});

describe('PayslipPage', () => {
  it('removes cached pay and disables print when the payslip read is refused', () => {
    loaded();
    const view = render(page('?id=ps-1'));
    expect(screen.getByRole('article', { name: 'Payslip of Ana Ruiz' })).toBeTruthy();
    state.slip = { ...state.slip, error: 'Access denied', lastErrorStatus: 403 };
    view.rerender(page('?id=ps-1'));
    expect(screen.queryByRole('article')).toBeNull();
    expect(screen.getByText('Could not load this payslip.')).toBeTruthy();
    expect(
      screen.getByRole('button', { name: 'Print or save as PDF' }).hasAttribute('disabled'),
    ).toBe(true);
    expect(printHtml).not.toHaveBeenCalled();
  });

  it('keeps payroll-run data out of the reader, printed statement and refresh after access changes', () => {
    loaded();
    const view = render(page('?id=ps-1'));
    expect(screen.getByRole('link', { name: 'Run PR-0001' })).toBeTruthy();
    state.canOpenRun = false;
    state.reads = [];
    view.rerender(page('?id=ps-1'));
    expect(screen.queryByRole('link', { name: /Run PR-/ })).toBeNull();
    expect(state.reads.some((key) => key.startsWith('entity:PayrollRun:'))).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: 'Print or save as PDF' }));
    expect(printHtml).toHaveBeenCalledWith(expect.stringContaining('Ana Ruiz'));
    expect(printHtml).not.toHaveBeenCalledWith(expect.stringContaining('PR-0001'));
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(state.reloadRun).not.toHaveBeenCalled();
    expect(state.reloadSlip).toHaveBeenCalledOnce();
    expect(state.reloadLines).toHaveBeenCalledOnce();
  });

  it('pages between recent and older payslips without carrying names across pages', async () => {
    state.pick = {
      data: {
        items: [{ id: 'ps-1', employee_name: 'Ana Ruiz', net_pay: 980, status: 'paid' }],
        total: 16,
      },
      error: null,
      loading: false,
    };
    render(page(''));
    const table = screen.getByRole('table', { name: 'Recent payslips' });
    expect(within(table).getByText('Ana Ruiz')).toBeTruthy();
    expect(screen.getByText('Showing 1 of 16 payslips')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(await screen.findByText('16 of 16 payslips')).toBeTruthy();
    expect(screen.getByText('Rana Salem')).toBeTruthy();
    expect(screen.queryByText('Ana Ruiz')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Previous page' }));
    expect(await screen.findByText('Ana Ruiz')).toBeTruthy();
  });

  it('recovers an obsolete page link after the available result count shrinks', async () => {
    render(page('?page=3'));
    expect(await screen.findByText('Rana Salem')).toBeTruthy();
    expect(screen.getByText('Page 2 of 2')).toBeTruthy();
    expect(screen.queryByText('Run payroll to write the first payslips')).toBeNull();
  });

  it('shows the statement, the run it belongs to, and when it was read', () => {
    loaded();
    render(page('?id=ps-1'));
    const statement = screen.getByRole('article', { name: 'Payslip of Ana Ruiz' });
    expect(within(statement).getByText('Acme Ltd')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Run PR-0001' }).getAttribute('href')).toBe(
      '/erp/payroll/run-detail?id=run-1',
    );
    const payDate = screen.getByText('Pay date').closest('div');
    expect(payDate?.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-30');
    expect(screen.getByTestId('page-actions').textContent).toContain('Updated');
  });

  it('shows a net pay breakdown and keeps the full statement for print in summary view', () => {
    loaded();
    render(page('?id=ps-1'));
    const statement = screen.getByRole('article', { name: 'Payslip of Ana Ruiz' });
    expect(within(statement).getByText(/gross − .* deductions − .* tax = .* net/)).toBeTruthy();
    expect(within(statement).getByText('Other deductions')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Gross and net only' }));
    expect(within(statement).queryByText('Other deductions')).toBeNull();
    expect(screen.getByRole('button', { name: /Download Payslip .* as CSV/ })).toHaveProperty(
      'disabled',
      false,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Print or save as PDF' }));
    expect(printHtml).toHaveBeenCalledWith(expect.stringContaining('Other deductions'));
  });

  it('prevents issuing a payslip when its net does not reconcile or a refresh fails', () => {
    loaded();
    state.slip = { ...state.slip, data: { ...SLIP, net_pay: 981 } };
    const view = render(page('?id=ps-1'));
    expect(screen.getByRole('alert').textContent).toContain('by $1.00');
    const check = () => {
      expect(screen.getByRole('button', { name: 'Print or save as PDF' })).toHaveProperty(
        'disabled',
        true,
      );
      expect(screen.getByRole('button', { name: /Download Payslip .* as CSV/ })).toHaveProperty(
        'disabled',
        true,
      );
    };
    check();
    loaded();
    state.lines = { ...state.lines, error: 'Timed out' };
    view.rerender(page('?id=ps-1'));
    check();
  });

  it('keeps the totals when the lines fail, with a compact retry', () => {
    loaded();
    state.lines = { data: undefined, error: 'Timed out', loading: false };
    render(page('?id=ps-1'));
    const statement = screen.getByRole('article', { name: 'Payslip of Ana Ruiz' });
    expect(within(statement).getByRole('alert').textContent).toContain('Timed out');
    expect(within(statement).getByRole('table')).toBeTruthy();
    fireEvent.click(within(statement).getByRole('button', { name: 'Try again' }));
    expect(state.reloadLines).toHaveBeenCalledTimes(1);
  });

  it('keeps the lines read last when their refresh fails, without taking focus', () => {
    loaded();
    state.lines = {
      data: [{ id: 'l-1', name: 'Base pay', type: 'base', amount: 1200, taxable: true, order: 1 }],
      error: 'Timed out',
      loading: false,
    };
    render(page('?id=ps-1'));
    const statement = screen.getByRole('article', { name: 'Payslip of Ana Ruiz' });
    expect(within(statement).queryByRole('alert')).toBeNull();
    expect(within(statement).getByRole('status').textContent).toContain(
      'Could not load the latest lines; the last ones read are shown. Timed out',
    );
    expect(within(statement).getByText('Base pay')).toBeTruthy();
  });

  it('keeps the payslip read last when its refresh fails, as a quiet line', () => {
    loaded();
    state.slip = { ...state.slip, error: 'Timed out' };
    render(page('?id=ps-1'));
    expect(screen.queryByRole('alert')).toBeNull();
    expect(
      screen.getByText('Could not load the latest payslip; the last one read is shown. Timed out'),
    ).toBeTruthy();
    expect(screen.getByRole('article', { name: 'Payslip of Ana Ruiz' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(state.reloadSlip).toHaveBeenCalledTimes(1);
  });

  it('shows the failure card with a retry when the payslip could not load', () => {
    state.slip = { data: undefined, error: 'Not found', loading: false };
    render(page('?id=ps-1'));
    expect(screen.getByText('Could not load this payslip.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(state.reloadSlip).toHaveBeenCalledTimes(1);
  });
});
