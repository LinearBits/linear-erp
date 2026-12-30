// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { setCompanyTimeZone } from '@erp/kit/days';
import { callErpFunction } from '@erp-platform/api/client';
import RunPayrollPage from './RunPayrollPage';

interface Resource {
  data: unknown;
  error: string | null;
  loading: boolean;
  updatedAt?: number | null;
}

const IDLE: Resource = { data: undefined, error: null, loading: false };

const state = vi.hoisted(() => ({
  recent: { data: undefined, error: null, loading: false } as Resource,
  bands: { data: undefined, error: null, loading: false } as Resource,
  reload: vi.fn(),
  toast: vi.fn(),
  can: true,
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    ...(key?.startsWith('entity:PayrollTaxBracket:') ? state.bands : state.recent),
    errorStatus: null,
    reload: state.reload,
  }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => state.can,
  useErpCurrency: () => 'USD',
  useErpSession: () => ({ status: 'ready', selection: { companyId: 'co-1' } }),
  useErpCompanyId: () => 'co-1',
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

const RUNS = [
  {
    id: 'run-2',
    run_number: 'PR-0002',
    period_start: '2026-11-01',
    period_end: '2026-11-30',
    employee_count: 4,
    total_net: 9000,
    status: 'calculated',
    currency: 'USD',
  },
  {
    id: 'run-1',
    run_number: 'PR-0001',
    period_start: '2026-10-01',
    period_end: '2026-10-31',
    employee_count: 4,
    total_net: 8800,
    status: 'paid',
    currency: 'USD',
  },
];

const page = () => (
  <MemoryRouter initialEntries={['/erp/payroll/run']}>
    <RunPayrollPage />
  </MemoryRouter>
);

afterEach(() => {
  cleanup();
  state.recent = IDLE;
  state.bands = IDLE;
  state.reload.mockReset();
  state.toast.mockReset();
  state.can = true;
  vi.mocked(callErpFunction).mockReset();
});

describe('RunPayrollPage', () => {
  it('lists the recent runs, says how many there are, and when they were read', () => {
    state.recent = {
      data: { items: RUNS, total: 9 },
      error: null,
      loading: false,
      updatedAt: Date.now() - 60_000,
    };
    render(page());
    const table = screen.getByRole('table', { name: 'Recent payroll runs' });
    expect(within(table).getByRole('link', { name: 'PR-0002' }).getAttribute('href')).toBe(
      '/erp/payroll/run-detail?id=run-2',
    );
    expect(screen.getByText('Showing 2 of 9 runs')).toBeTruthy();
    expect(screen.getByTestId('page-actions').textContent).toContain('Updated');
  });

  it.each([
    ['Pacific/Pago_Pago', '2026-11-01', '2026-11-30'],
    ['Pacific/Kiritimati', '2026-12-01', '2026-12-31'],
  ])("defaults to the company's month in %s", (zone, start, end) => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-01T05:00:00Z'));
    setCompanyTimeZone(zone);
    try {
      state.recent = { data: { items: [], total: 0 }, error: null, loading: false };
      render(page());
      expect(screen.getByLabelText<HTMLInputElement>(/^Period start/).value).toBe(start);
      expect(screen.getByLabelText<HTMLInputElement>(/^Period end/).value).toBe(end);
    } finally {
      setCompanyTimeZone(undefined);
      vi.useRealTimers();
    }
  });

  it('fills dates across leap months and year boundaries without starting a calculation', () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2024-01-15T12:00:00Z'));
    try {
      state.recent = {
        data: {
          items: [
            { ...RUNS[0], period_start: '2024-02-01', period_end: '2024-02-29' },
            {
              ...RUNS[1],
              period_start: '2023-12-01',
              period_end: '2023-12-31',
              status: 'cancelled',
            },
          ],
          total: 2,
        },
        error: null,
        loading: false,
      };
      render(page());
      const value = (name: RegExp) => screen.getByLabelText<HTMLInputElement>(name).value;
      fireEvent.click(screen.getByRole('button', { name: 'Next month' }));
      expect(value(/^Period start/)).toBe('2024-02-01');
      expect(value(/^Period end/)).toBe('2024-02-29');
      // Blank: the pay day in HR settings decides.
      expect(value(/^Pay date/)).toBe('');
      expect(
        screen
          .getByRole('link', { name: 'Review existing run for this period' })
          .getAttribute('href'),
      ).toContain('id=run-2');
      fireEvent.click(screen.getByRole('button', { name: 'Last month' }));
      expect(value(/^Period start/)).toBe('2023-12-01');
      expect(screen.queryByText('Review existing run for this period')).toBeNull();
      expect(callErpFunction).not.toHaveBeenCalled();
    } finally {
      vi.useRealTimers();
    }
  });

  it('keeps a period that ends before it starts on the end field, without calculating', () => {
    state.recent = { data: { items: [], total: 0 }, error: null, loading: false };
    render(page());
    const end = screen.getByLabelText(/^Period end/);
    fireEvent.change(screen.getByLabelText(/^Period start/), { target: { value: '2026-11-10' } });
    fireEvent.change(end, { target: { value: '2026-11-01' } });
    fireEvent.click(screen.getByRole('button', { name: 'Calculate run' }));
    expect(end.getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByText('The period cannot end before it starts.')).toBeTruthy();
    expect(document.activeElement).toBe(end);
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('calculates the period and says what to do next', async () => {
    state.recent = { data: { items: [], total: 0 }, error: null, loading: false };
    vi.mocked(callErpFunction).mockResolvedValue({ run_number: 'PR-0003', status: 'calculated' });
    render(page());
    fireEvent.change(screen.getByLabelText(/^Period start/), { target: { value: '2026-12-01' } });
    fireEvent.change(screen.getByLabelText(/^Period end/), { target: { value: '2026-12-31' } });
    fireEvent.change(screen.getByLabelText(/^Pay date/), { target: { value: '2026-12-31' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Calculate run' }));
    });
    expect(callErpFunction).toHaveBeenCalledWith('processPayroll', {
      company_id: 'co-1',
      period_start: '2026-12-01',
      period_end: '2026-12-31',
      pay_date: '2026-12-31',
    });
    expect(state.toast).toHaveBeenCalledWith(
      'PR-0003 is calculated. Request its approval on Payroll runs.',
      'success',
    );
  });

  it('leaves the pay date to the pay day setting when none is typed', async () => {
    state.recent = { data: { items: [], total: 0 }, error: null, loading: false };
    vi.mocked(callErpFunction).mockResolvedValue({ run_number: 'PR-0003', status: 'calculated' });
    render(page());
    expect(screen.getByText('Blank: your usual pay day')).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Calculate run' }));
    });
    expect(vi.mocked(callErpFunction).mock.calls[0]?.[1]).not.toHaveProperty('pay_date');
  });

  it('opens the calculated run directly and prevents a second regular payroll for overlapping days', async () => {
    state.recent = { data: { items: [], total: 0 }, error: null, loading: false };
    vi.mocked(callErpFunction).mockResolvedValue({
      payroll_run_id: 'r&1',
      run_number: 'PR-0003',
      status: 'calculated',
    });
    render(page());
    fireEvent.change(screen.getByLabelText(/^Period start/), { target: { value: '2026-12-01' } });
    fireEvent.change(screen.getByLabelText(/^Period end/), { target: { value: '2026-12-31' } });
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Calculate run' })));
    expect(
      screen.getByRole('link', { name: 'Review calculated run PR-0003' }).getAttribute('href'),
    ).toBe('/erp/payroll/run-detail?id=r%261');
    fireEvent.change(screen.getByLabelText(/^Period end/), { target: { value: '2027-01-05' } });
    expect(screen.getByRole('button', { name: 'Calculate run' })).toHaveProperty('disabled', true);
    expect(callErpFunction).toHaveBeenCalledTimes(1);
  });

  it('ignores failed regular runs but blocks a live run that shares one day', () => {
    state.recent = {
      data: { items: [RUNS[0], { ...RUNS[1], status: 'error' }], total: 2 },
      error: null,
      loading: false,
    };
    render(page());
    fireEvent.change(screen.getByLabelText(/^Period start/), { target: { value: '2026-10-01' } });
    fireEvent.change(screen.getByLabelText(/^Period end/), { target: { value: '2026-10-31' } });
    expect(screen.getByRole('button', { name: 'Calculate run' })).toHaveProperty('disabled', false);
    fireEvent.change(screen.getByLabelText(/^Period end/), { target: { value: '2026-11-01' } });
    expect(screen.getByRole('button', { name: 'Calculate run' })).toHaveProperty('disabled', true);
    expect(screen.getByRole('link', { name: 'Review existing run for this period' })).toBeTruthy();
  });

  it('says before a run that income tax bands are missing, and leads to them', () => {
    state.bands = { data: { items: [], total: 0 }, error: null, loading: false };
    render(page());
    expect(screen.getByText('Add your income tax bands first')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open tax brackets' }).getAttribute('href')).toBe(
      '/erp/payroll/tax-brackets',
    );
  });

  it.each([
    ['are there', { data: { items: [{ id: 'b1' }], total: 1 }, error: null, loading: false }],
    ['could not be read', { data: undefined, error: 'Offline', loading: false }],
  ])('says nothing about tax bands that %s', (_what, bands) => {
    state.bands = bands;
    render(page());
    expect(screen.queryByText('Add your income tax bands first')).toBeNull();
  });

  it('leaves the calculate form out for a viewer who cannot create runs', () => {
    state.can = false;
    state.recent = { data: { items: RUNS, total: 2 }, error: null, loading: false };
    render(page());
    expect(screen.queryByRole('button', { name: 'Calculate run' })).toBeNull();
    expect(screen.queryByRole('group', { name: 'Fill pay period' })).toBeNull();
    expect(screen.queryByLabelText(/^Period start/)).toBeNull();
    expect(screen.getByText('You can view payroll runs')).toBeTruthy();
    expect(screen.getByRole('table', { name: 'Recent payroll runs' })).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('shows the first-run empty state, and the failure card with a retry', () => {
    state.recent = { data: { items: [], total: 0 }, error: null, loading: false };
    render(page());
    expect(screen.getByText('No payroll runs yet')).toBeTruthy();
    cleanup();

    state.recent = { data: undefined, error: 'Offline', loading: false };
    render(page());
    expect(screen.getByText('Could not load the recent runs.')).toBeTruthy();
    expect(screen.queryByRole('table')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(state.reload).toHaveBeenCalledTimes(1);
  });
});
