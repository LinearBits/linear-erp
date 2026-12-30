// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { localIsoDay } from '@erp/kit/days';
import type { TrialBalance } from '../lib/statements';

const reload = vi.fn();
const saveBlob = vi.hoisted(() => vi.fn<(file: Blob, name: string) => void>());
vi.mock('@erp-platform/api/attachments', () => ({ saveBlob }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
const report: { data: TrialBalance | undefined; error: string | null; lastError: string | null } = {
  data: undefined,
  error: null,
  lastError: null,
};

vi.mock('../components/useStatement', () => ({
  useStatement: () => ({
    data: report.data,
    error: report.error,
    lastError: report.lastError,
    errorStatus: null,
    loading: false,
    reload,
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
  useErpBootstrap: () => ({ data: undefined }),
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
    <section aria-label={title}>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import TrialBalancePage from './TrialBalancePage';

const BALANCED: TrialBalance = {
  rows: [
    {
      account_id: 'a1',
      account_code: '1000',
      account_name: 'Cash',
      account_type: 'asset',
      account_subtype: 'cash',
      debit: 120,
      credit: 0,
      balance: 120,
      debit_balance: 120,
      credit_balance: 0,
    },
  ],
  total_debit: 120,
  total_credit: 120,
  difference: 0,
  is_balanced: true,
};

afterEach(() => {
  cleanup();
  reload.mockClear();
  report.data = undefined;
  report.error = null;
  report.lastError = null;
  saveBlob.mockReset();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function LocationProbe() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function renderPage() {
  render(
    <MemoryRouter initialEntries={['/?from=2026-01-01&to=2026-11-30']}>
      <TrialBalancePage />
    </MemoryRouter>,
  );
}

describe('TrialBalancePage', () => {
  it('flags a missing end date instead of showing a period with no postings', () => {
    renderPage();
    fireEvent.change(screen.getByLabelText(/^To/), { target: { value: '' } });
    expect(screen.getByText('Choose an end date.')).toBeTruthy();
    expect(screen.queryByText('No postings in these dates')).toBeNull();
  });

  it('reports a stale refresh and keeps the server totals', () => {
    report.data = BALANCED;
    report.lastError = 'Offline';
    renderPage();
    expect(screen.getByText(/Offline/)).toBeTruthy();
    expect(screen.getByRole('table').textContent).toContain('Cash');
  });

  it('filters by account and balance side, and exports only the visible amount', async () => {
    const cash = BALANCED.rows![0]!;
    report.data = {
      ...BALANCED,
      rows: [
        cash,
        {
          ...cash,
          account_id: 'a2',
          account_name: 'Sales',
          account_code: '4000',
          account_type: 'revenue',
          debit_balance: 0,
          credit_balance: 120,
        },
      ],
    };
    renderPage();
    fireEvent.change(screen.getByRole('combobox', { name: 'Balance side' }), {
      target: { value: 'credit' },
    });
    const table = within(screen.getByRole('table'));
    expect(table.queryByText('Cash')).toBeNull();
    expect(table.getByRole('row', { name: /^Visible subtotal/ }).textContent).toContain('$120.00');
    expect(screen.getByText('Balanced')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Download filtered trial balance as CSV' }));
    const csv = await saveBlob.mock.calls[0]![0].text();
    expect(csv).toContain('Sales');
    expect(csv).toContain('Visible subtotal');
    expect(csv).not.toContain('Cash');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search accounts' }), {
      target: { value: '1000' },
    });
    expect(screen.getByText('No matching accounts')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(table.getByText('Cash')).toBeTruthy();
  });

  it('opens the ledger over the exact closed date range', () => {
    report.data = BALANCED;
    renderPage();
    const href = screen.getByRole('link', { name: 'Cash' }).getAttribute('href');
    expect(href).toContain('account=a1');
    expect(href).toContain('from=2026-01-01');
    expect(href).toContain('to=2026-11-30');
  });

  it('shows a failed first read as the page card', () => {
    report.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the trial balance');
    expect(alert.textContent).toContain('Offline');
    expect(screen.queryByRole('table', { name: 'Trial balance' })).toBeNull();
  });

  it('keeps the accounts on screen and says so quietly when a reload fails', () => {
    report.data = BALANCED;
    report.error = 'Offline';
    renderPage();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen
      .getAllByRole('status')
      .find((el) => el.textContent?.includes('Could not load the trial balance. Offline'));
    expect(notice).toBeTruthy();
    expect(document.activeElement).not.toBe(notice);
    expect(screen.getByRole('table', { name: 'Trial balance' }).textContent).toContain('Cash');
    fireEvent.click(within(notice as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });

  it('reads an empty start as since the first posting and keeps it in the URL', () => {
    report.data = BALANCED;
    render(
      <MemoryRouter initialEntries={['/?from=&to=2026-11-30']}>
        <TrialBalancePage />
        <LocationProbe />
      </MemoryRouter>,
    );
    expect((screen.getByLabelText('From') as HTMLInputElement).value).toBe('');
    expect(screen.getByText('Empty reads from the first posting.')).toBeTruthy();
    fireEvent.change(screen.getByLabelText(/^To/), { target: { value: '2026-10-31' } });
    expect(screen.getByTestId('search').textContent).toBe('?from=&to=2026-10-31');
    expect((screen.getByLabelText('From') as HTMLInputElement).value).toBe('');
  });

  it('sorts the accounts by a column and keeps the sort in the URL', () => {
    report.data = {
      ...BALANCED,
      rows: [
        ...(BALANCED.rows ?? []),
        {
          account_id: 'a2',
          account_code: '200',
          account_name: 'Bank',
          account_type: 'asset',
          account_subtype: 'bank',
          debit: 0,
          credit: 0,
          balance: 0,
          debit_balance: 0,
          credit_balance: 0,
        },
      ],
    };
    render(
      <MemoryRouter initialEntries={['/?from=2026-01-01&to=2026-11-30']}>
        <TrialBalancePage />
        <LocationProbe />
      </MemoryRouter>,
    );
    const codes = () =>
      within(screen.getByRole('table', { name: 'Trial balance' }))
        .getAllByRole('row')
        .slice(1, -1)
        .map((row) => row.textContent?.match(/^\d+/)?.[0]);
    expect(codes()).toEqual(['1000', '200']);
    fireEvent.click(screen.getByRole('button', { name: /^Code/ }));
    expect(codes()).toEqual(['200', '1000']);
    expect(screen.getByTestId('search').textContent).toContain('sort=account_code');
  });

  it('keeps its dates in the URL and the totals in the table footer', () => {
    report.data = BALANCED;
    renderPage();
    const table = screen.getByRole('table', { name: 'Trial balance' });
    expect(table.querySelector('tfoot')?.textContent).toContain('Total');
    fireEvent.change(screen.getByLabelText('From'), { target: { value: '2026-02-01' } });
    expect((screen.getByLabelText('From') as HTMLInputElement).value).toBe('2026-02-01');
  });

  it('opens a link with only an end day on that day’s year, and keeps edited dates', () => {
    report.data = BALANCED;
    render(
      <MemoryRouter initialEntries={['/?to=2025-06-30']}>
        <TrialBalancePage />
      </MemoryRouter>,
    );
    expect((screen.getByLabelText('From') as HTMLInputElement).value).toBe('2025-01-01');
    expect(screen.queryByText('The start is after the end.')).toBeNull();
    fireEvent.change(screen.getByLabelText(/^To/), { target: { value: '2024-12-31' } });
    expect((screen.getByLabelText('From') as HTMLInputElement).value).toBe('2025-01-01');
    expect(screen.getByText('The start is after the end.')).toBeTruthy();
  });

  it('writes both dates on a date change, even the defaults it showed', () => {
    report.data = BALANCED;
    render(
      <MemoryRouter initialEntries={['/']}>
        <TrialBalancePage />
        <LocationProbe />
      </MemoryRouter>,
    );
    const today = localIsoDay();
    fireEvent.change(screen.getByLabelText('From'), { target: { value: '2026-02-01' } });
    const written = new URLSearchParams(screen.getByTestId('search').textContent ?? '');
    expect(written.get('from')).toBe('2026-02-01');
    expect(written.get('to')).toBe(today);
    cleanup();
    render(
      <MemoryRouter initialEntries={['/?to=2025-06-30']}>
        <TrialBalancePage />
        <LocationProbe />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByLabelText(/^To/), { target: { value: '2025-09-30' } });
    const edited = new URLSearchParams(screen.getByTestId('search').textContent ?? '');
    expect(edited.get('from')).toBe('2025-01-01');
    expect(edited.get('to')).toBe('2025-09-30');
  });

  it('names the CSV after the dates, without a gap for an open start', () => {
    report.data = BALANCED;
    render(
      <MemoryRouter initialEntries={['/?from=&to=2026-11-30']}>
        <TrialBalancePage />
      </MemoryRouter>,
    );
    expect(
      screen.getByRole('button', { name: 'Download Trial balance through 2026-11-30 as CSV' }),
    ).toBeTruthy();
    cleanup();
    renderPage();
    expect(
      screen.getByRole('button', { name: 'Download Trial balance 2026-01-01 2026-11-30 as CSV' }),
    ).toBeTruthy();
  });

  it('shows no failure while the read is fine', () => {
    report.data = BALANCED;
    renderPage();
    expect(screen.queryByRole('alert')).toBeNull();
  });
});
