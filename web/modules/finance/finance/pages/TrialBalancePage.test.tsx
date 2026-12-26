// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { localIsoDay } from '@erp/kit/days';
import type { TrialBalance } from '../lib/statements';

const reload = vi.fn();
const report: { data: TrialBalance | undefined; error: string | null } = {
  data: undefined,
  error: null,
};

vi.mock('../components/useStatement', () => ({
  useStatement: () => ({
    data: report.data,
    error: report.error,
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
