// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { callErpFunction } from '@erp-platform/api/client';
import LiabilityCalendarPage from './LiabilityCalendarPage';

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
  owed: { data: undefined, error: null, loading: false } as Resource,
  canRemit: true,
  runs: { data: undefined, error: null, loading: false } as Resource,
  remits: { data: undefined, error: null, loading: false } as Resource,
  reloadRuns: vi.fn(),
  reloadRemits: vi.fn(),
  toast: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) =>
    key === 'entity:PayrollLiability:payroll-owed'
      ? { ...state.owed, errorStatus: null, reload: vi.fn() }
      : key === 'entity:PayrollRun:payroll-accruals'
        ? { ...state.runs, errorStatus: null, reload: state.reloadRuns }
        : key === 'entity:PayrollRemittance:payroll-calendar'
          ? { ...state.remits, errorStatus: null, reload: state.reloadRemits }
          : key === 'entity:Account:payroll-paid-from'
            ? {
                data: {
                  items: [{ id: 'acc-1', account_code: '1010', account_name: 'Bank Account' }],
                },
                error: null,
                errorStatus: null,
                loading: false,
                reload: vi.fn(),
              }
            : { data: undefined, error: null, errorStatus: null, loading: false, reload: vi.fn() },
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (permission: string) => permission !== 'payroll_runs:edit' || state.canRemit,
  useErpCurrency: () => 'USD',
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

function loaded() {
  const now = Date.now();
  state.owed = {
    data: [
      { id: 'l-1', liability: 'income_tax', outstanding: 300 },
      { id: 'l-2', liability: 'benefits', outstanding: 0 },
    ],
    error: null,
    loading: false,
    updatedAt: now - 60_000,
  };
  state.runs = {
    data: {
      items: [
        {
          id: 'run-1',
          run_number: 'PR-0001',
          status: 'approved',
          approved_at: `${YEAR}-03-31T09:00:00Z`,
          total_tax: 300,
          total_deductions: 0,
          total_employer_benefits: 0,
          total_employer_contributions: 0,
        },
      ],
      total: 1,
      truncated: false,
    },
    error: null,
    loading: false,
    updatedAt: now,
  };
  state.remits = {
    data: { items: [], total: 0, truncated: false },
    error: null,
    loading: false,
    updatedAt: now,
  };
}

function Where() {
  return <output data-testid="where">{useLocation().search}</output>;
}

const page = (search = '') => (
  <MemoryRouter initialEntries={[`/erp/payroll/liability-calendar${search}`]}>
    <LiabilityCalendarPage />
    <Where />
  </MemoryRouter>
);

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  state.owed = IDLE;
  state.canRemit = true;
  state.runs = IDLE;
  state.remits = IDLE;
  state.reloadRuns.mockReset();
  state.reloadRemits.mockReset();
  state.toast.mockReset();
  vi.mocked(callErpFunction).mockReset();
});

describe('LiabilityCalendarPage', () => {
  it.each(['payment access', 'the liability read'])(
    'retires an open remittance after losing %s',
    (loss) => {
      loaded();
      const view = render(page());
      fireEvent.click(screen.getByRole('button', { name: 'Remit income tax withheld' }));
      expect(screen.getByRole('dialog', { name: 'Remit income tax withheld' })).toBeTruthy();
      if (loss === 'payment access') state.canRemit = false;
      else state.owed = { ...state.owed, error: 'Access denied', lastErrorStatus: 403 };
      view.rerender(page());
      expect(screen.queryByRole('dialog')).toBeNull();
      expect(screen.queryByRole('button', { name: 'Remit income tax withheld' })).toBeNull();
      state.canRemit = true;
      loaded();
      view.rerender(page());
      expect(screen.queryByRole('dialog')).toBeNull();
      expect(callErpFunction).not.toHaveBeenCalled();
    },
  );

  it('shows what is owed, the year of months, and the runs that added to it', () => {
    loaded();
    render(page());
    const owed = screen.getByLabelText('Outstanding payroll liabilities');
    expect(within(owed).getByRole('button', { name: 'Remit income tax withheld' })).toBeTruthy();
    expect(within(owed).queryByRole('button', { name: 'Remit benefit contributions' })).toBeNull();
    expect(
      screen.getByRole('list', { name: `Payroll liabilities by month, ${YEAR}` }),
    ).toBeTruthy();
    const runs = screen.getByRole('table', { name: `Approved runs, ${YEAR}` });
    const booked = within(runs).getByText('PR-0001').closest('tr');
    expect(booked?.querySelector('time')?.getAttribute('dateTime')).toBe(`${YEAR}-03-31`);
    expect(runs.querySelector('tfoot')?.textContent).toBe('Total$300.00$0.00$0.00$300.00');
    expect(screen.getByTestId('page-actions').textContent).toContain('Updated');
  });

  it('narrows the runs to a picked month from the URL', () => {
    loaded();
    render(page(`?month=${YEAR}-04`));
    expect(screen.getByRole('table', { name: /^Approved runs, April/ })).toBeTruthy();
    expect(screen.getByText('No runs approved')).toBeTruthy();
  });

  it('keeps the month and calendar year aligned, even when a month link supplies no year', () => {
    loaded();
    render(page(`?month=${YEAR - 1}-03`));
    expect(
      screen.getByRole('list', { name: `Payroll liabilities by month, ${YEAR - 1}` }),
    ).toBeTruthy();
    const month = screen.getByRole('combobox', { name: 'Jump to month' });
    fireEvent.change(month, { target: { value: '' } });
    expect(screen.getByTestId('where').textContent).toBe(`?year=${YEAR - 1}`);
    fireEvent.change(month, { target: { value: `${YEAR - 1}-07` } });
    expect(screen.getByRole('table', { name: /^Approved runs, July/ })).toBeTruthy();
  });

  it('shows only months with activity or open balances and keeps the year totals', () => {
    loaded();
    render(page());
    const filter = screen.getByRole('combobox', { name: 'Show months' });
    fireEvent.change(filter, { target: { value: 'open' } });
    const list = screen.getByRole('list', { name: `Payroll liabilities by month, ${YEAR}` });
    expect(within(list).getAllByRole('listitem')).toHaveLength(1);
    expect(screen.getByText(new RegExp(`${YEAR}:.*added by approved runs`))).toBeTruthy();
    fireEvent.change(filter, { target: { value: 'activity' } });
    expect(within(list).getAllByRole('listitem')).toHaveLength(1);
  });

  it('matches remittances by liability or reference and totals only matching entries', () => {
    loaded();
    state.remits = {
      ...state.remits,
      data: {
        total: 2,
        items: [
          {
            id: 'r1',
            reference: 'TX-33',
            payment_date: `${YEAR}-03-15`,
            amount: 100,
            liability: 'income_tax',
          },
          {
            id: 'r2',
            reference: 'BF-44',
            payment_date: `${YEAR}-03-16`,
            amount: 80,
            liability: 'benefits',
          },
        ],
      },
    };
    render(page());
    const search = screen.getByRole('searchbox', { name: 'Search remittances' });
    fireEvent.change(search, { target: { value: 'benefit BF-44' } });
    const table = screen.getByRole('table', { name: `Remittances, ${YEAR}` });
    expect(within(table).queryByText('TX-33')).toBeNull();
    expect(table.querySelector('tfoot')?.textContent).toBe('Matching total$80.00');
  });

  it('opens the Remit sheet and asks before dropping a typed remittance', () => {
    loaded();
    render(page());
    fireEvent.click(screen.getByRole('button', { name: 'Remit income tax withheld' }));
    const sheet = screen.getByRole('dialog', { name: 'Remit income tax withheld' });
    fireEvent.change(within(sheet).getByLabelText(/^Payment reference/), {
      target: { value: 'TAX-11' },
    });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByRole('dialog', { name: 'Remit income tax withheld' })).toBeNull();
  });

  it('shows the year failure card in place of the months, retrying only what failed', () => {
    loaded();
    state.runs = { data: undefined, error: 'Offline', loading: false };
    render(page());
    expect(screen.getByText('Could not load the year.')).toBeTruthy();
    expect(
      screen.queryByRole('list', { name: `Payroll liabilities by month, ${YEAR}` }),
    ).toBeNull();
    expect(screen.queryByText(/approved runs? and/)).toBeNull();
    fireEvent.click(screen.getAllByRole('button', { name: 'Try again' })[0] as HTMLElement);
    expect(state.reloadRuns).toHaveBeenCalledTimes(1);
    expect(state.reloadRemits).not.toHaveBeenCalled();
  });

  it('keeps the months over the last rows read when a refresh fails', () => {
    loaded();
    state.runs = { ...state.runs, error: 'Timed out' };
    render(page());
    expect(screen.getByText('Could not load the year. Timed out')).toBeTruthy();
    expect(
      screen.getByRole('list', { name: `Payroll liabilities by month, ${YEAR}` }),
    ).toBeTruthy();
    expect(screen.getByText(/1 approved run and 0 remittances read/)).toBeTruthy();
  });

  it('lands focus on what is owed once a remittance pays a liability off', async () => {
    loaded();
    vi.mocked(callErpFunction).mockResolvedValue(undefined);
    const view = render(page());
    const remit = screen.getByRole('button', { name: 'Remit income tax withheld' });
    remit.focus();
    fireEvent.click(remit);
    const sheet = screen.getByRole('dialog', { name: 'Remit income tax withheld' });
    fireEvent.change(within(sheet).getByLabelText(/^Paid from/), { target: { value: 'acc-1' } });
    fireEvent.change(within(sheet).getByLabelText(/^Payment reference/), {
      target: { value: 'TAX-11' },
    });
    await act(async () => {
      fireEvent.click(within(sheet).getByRole('button', { name: 'Record remittance' }));
    });
    expect(callErpFunction).toHaveBeenCalledWith(
      'remitPayrollLiability',
      expect.objectContaining({ liability: 'income_tax', amount: 300, reference: 'TAX-11' }),
    );
    expect(screen.queryByRole('dialog', { name: 'Remit income tax withheld' })).toBeNull();
    state.owed = {
      ...state.owed,
      data: [
        { id: 'l-1', liability: 'income_tax', outstanding: 0 },
        { id: 'l-2', liability: 'benefits', outstanding: 0 },
      ],
    };
    view.rerender(page());
    expect(screen.queryByRole('button', { name: 'Remit income tax withheld' })).toBeNull();
    expect(document.activeElement).toBe(screen.getByLabelText('Outstanding payroll liabilities'));
  });

  it('rings what is owed when focus lands on it', () => {
    loaded();
    render(page());
    const owed = screen.getByLabelText('Outstanding payroll liabilities');
    expect(owed.getAttribute('tabindex')).toBe('-1');
    expect(owed.className).toContain('focus-visible:ring-2');
  });

  it('keeps a failed refresh of the runs as quiet lines over the last rows read', () => {
    loaded();
    state.runs = { ...state.runs, error: 'Timed out' };
    render(page());
    expect(screen.queryByRole('alert')).toBeNull();
    const booked = screen.getByRole('region', { name: new RegExp(`^Runs booked · ${YEAR}`) });
    expect(within(booked).getByRole('status').textContent).toContain(
      'Could not load the approved runs. Timed out',
    );
    expect(within(booked).getByRole('table', { name: `Approved runs, ${YEAR}` })).toBeTruthy();
  });

  it('keeps what is owed over a failed refresh as a quiet line', () => {
    loaded();
    state.owed = { ...state.owed, error: 'Timed out' };
    render(page());
    expect(screen.queryByRole('alert')).toBeNull();
    expect(
      screen.getByText(
        'Could not load the latest amounts owed; the last ones read are shown. Timed out',
      ),
    ).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Remit income tax withheld' })).toBeTruthy();
  });

  it('ignores a month that does not exist', () => {
    loaded();
    render(page(`?month=${YEAR}-13`));
    expect(screen.getByRole('table', { name: `Approved runs, ${YEAR}` })).toBeTruthy();
  });

  it('steps the year from the keyboard and drops the picked month', () => {
    loaded();
    render(page(`?month=${YEAR}-03`));
    fireEvent.keyDown(document.body, { key: ',' });
    expect(screen.getByTestId('where').textContent).toBe(`?year=${YEAR - 1}`);
    fireEvent.keyDown(document.body, { key: 't' });
    expect(screen.getByTestId('where').textContent).toBe('');
  });

  it('keeps the year stepper reachable with the months folded', () => {
    loaded();
    render(page());
    fireEvent.click(screen.getByRole('button', { name: `Months of ${YEAR}` }));
    expect(
      screen.queryByRole('list', { name: `Payroll liabilities by month, ${YEAR}` }),
    ).toBeNull();
    expect(screen.getByRole('button', { name: 'Previous year' })).toBeTruthy();
    expect(screen.getByRole('group', { name: 'Show the months as' })).toBeTruthy();
  });
});
