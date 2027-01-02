// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const DAY = '2026-11-02';
const TYPES = ['sale', 'bill', 'payroll', 'refund', 'expense', 'transfer', 'deposit', 'fee', 'tax'];

const report = {
  rows: TYPES.flatMap((type, i) => [
    {
      id: `${type}-dr`,
      transaction_date: DAY,
      journal_id: `j-${type}`,
      account_id: 'cash',
      debit: (i + 1) * 10,
      credit: 0,
      transaction_type: type,
      reference_number: `REF-${i}`,
      notes: `${type} posting`,
    },
    {
      id: `${type}-cr`,
      transaction_date: DAY,
      journal_id: `j-${type}`,
      account_id: 'revenue',
      debit: 0,
      credit: (i + 1) * 10,
      transaction_type: type,
      reference_number: `REF-${i}`,
    },
  ]),
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => ({
    data: key?.startsWith(`reports:transactions:${DAY}`) ? report : undefined,
    loading: false,
    error: null,
    errorStatus: null,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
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
      <header>{actions}</header>
      {children}
    </section>
  ),
}));

import TransactionsReportPage from './TransactionsReportPage';

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  const location = useLocation();
  return (
    <>
      <output aria-label="Path">{location.pathname}</output>
      <output aria-label="Query">{location.search}</output>
    </>
  );
}

function renderAt(search: string) {
  return render(
    <MemoryRouter initialEntries={[`/erp/reports/transactions${search}`]}>
      <TransactionsReportPage />
      <Search />
    </MemoryRouter>,
  );
}

const custom = `?range=custom&from=${DAY}&to=${DAY}`;

describe('TransactionsReportPage', () => {
  it('focuses a whole journal from one side and restores the complete report', () => {
    renderAt(`${custom}&account=cash&side=debit&q=REF-0`);
    const table = screen.getByRole('table', { name: 'Ledger lines' });
    expect(within(table).getAllByRole('link', { name: 'REF-0' })).toHaveLength(1);
    fireEvent.click(within(table).getByRole('button', { name: 'Show all lines for REF-0' }));
    expect(screen.getByLabelText('Query').textContent).toBe(`${custom}&journal=j-sale`);
    expect(within(table).getAllByRole('link', { name: 'REF-0' })).toHaveLength(2);
    fireEvent.click(screen.getByRole('button', { name: 'All journals' }));
    expect(screen.getByText('18 lines')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Side'), { target: { value: 'credit' } });
    expect(screen.getByText('Showing 9 of 18 lines')).toBeTruthy();
    expect(screen.getByLabelText('Query').textContent).toBe(`${custom}&side=credit`);
    expect(within(table).queryByText('sale posting')).toBeNull();
  });

  it('lists the largest posting sources and says how many it left out', () => {
    renderAt(custom);
    expect(screen.getByText('The 8 largest of 9')).toBeTruthy();
    expect(screen.getByText('18 lines on', { exact: false })).toBeTruthy();
    expect(screen.getByText('9 journals')).toBeTruthy();
  });

  it('ties a custom range problem to both day fields', () => {
    renderAt('?range=custom&from=2026-11-05&to=2026-11-02');
    for (const name of ['From', 'To']) {
      const field = screen.getByLabelText(name);
      expect(field.getAttribute('aria-invalid')).toBe('true');
      const described = document.getElementById(field.getAttribute('aria-describedby') ?? '');
      expect(described?.textContent).toBe('The start day is after the end day.');
    }
    expect((screen.getByRole('button', { name: 'Run report' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
  });

  it('hides the description column and resets the page when a filter changes', () => {
    renderAt(`${custom}&page=2`);
    expect(screen.getByRole('columnheader', { name: 'Description' })).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Descriptions' }));
    expect(screen.queryByRole('columnheader', { name: 'Description' })).toBeNull();

    fireEvent.change(screen.getByRole('combobox', { name: 'Posted by' }), {
      target: { value: 'sale' },
    });
    const query = screen.getByLabelText('Query').textContent ?? '';
    expect(query).toContain('type=sale');
    expect(query).not.toContain('page=');
    expect(screen.getByText('Showing 2 of 18 lines')).toBeTruthy();
  });

  it('filters the lines as you type and writes the search to the address once typing rests', async () => {
    renderAt(`${custom}&page=2`);
    const search = screen.getByRole('searchbox', { name: 'Find a reference or description' });
    fireEvent.change(search, { target: { value: 'REF-3' } });
    expect((search as HTMLInputElement).value).toBe('REF-3');
    expect(screen.getByText('Showing 2 of 18 lines')).toBeTruthy();
    const typed = screen.getByLabelText('Query').textContent ?? '';
    expect(typed).not.toContain('page=');
    expect(typed).not.toContain('q=');
    await waitFor(() => expect(screen.getByLabelText('Query').textContent).toContain('q=REF-3'));
    expect((search as HTMLInputElement).value).toBe('REF-3');
  });

  it('drops the search and the page from the address when the search is emptied on a later page', () => {
    renderAt(`${custom}&q=REF&page=2`);
    const search = screen.getByRole('searchbox', { name: 'Find a reference or description' });
    fireEvent.change(search, { target: { value: '' } });
    const query = screen.getByLabelText('Query').textContent ?? '';
    expect(query).not.toContain('q=');
    expect(query).not.toContain('page=');
    expect((search as HTMLInputElement).value).toBe('');
  });

  it('says no lines match a filter that hides them all, with the page’s own hint', () => {
    renderAt(`${custom}&type=nothing`);
    const section = screen.getByRole('region', { name: /^Ledger lines/ });
    expect(within(section).getByText('No lines match')).toBeTruthy();
    expect(within(section).getByText('Clear a filter or search for something else.')).toBeTruthy();
  });

  it('prints the report window and the line filters as report parameters', () => {
    renderAt(custom);
    expect(
      screen.getByRole('group', { name: 'Ledger line filters' }).getAttribute('data-print'),
    ).toBe('params');
    expect(screen.getByRole('group', { name: 'Report window' }).getAttribute('data-print')).toBe(
      'params',
    );
  });

  it('offers a way out when the filters hide every line, and lands in the search', () => {
    renderAt(`${custom}&type=sale&q=nothing-like-this`);
    const section = screen.getByRole('region', { name: /^Ledger lines/ });
    expect(within(section).getByText('No matches for “nothing-like-this”')).toBeTruthy();
    const [, emptyClear] = within(section).getAllByRole('button', { name: 'Clear filters' });
    fireEvent.click(emptyClear!);
    const query = screen.getByLabelText('Query').textContent ?? '';
    expect(query).not.toContain('q=');
    expect(query).not.toContain('type=');
    expect(document.activeElement).toBe(
      screen.getByRole('searchbox', { name: 'Find a reference or description' }),
    );
    expect(screen.getByText('18 lines')).toBeTruthy();
  });

  it('sorts the lines by amount and keeps the order in the address', () => {
    renderAt(custom);
    const debit = screen.getByRole('columnheader', { name: /Debit/ });
    fireEvent.click(within(debit).getByRole('button'));
    expect(screen.getByLabelText('Query').textContent).toContain('sort=debit');
    expect(debit.getAttribute('aria-sort')).toBe('ascending');
    fireEvent.click(within(debit).getByRole('button'));
    expect(screen.getByLabelText('Query').textContent).toContain('sort=-debit');
    const firstRow = within(screen.getByRole('table', { name: 'Ledger lines' })).getAllByRole(
      'row',
    )[1];
    expect(firstRow?.textContent).toContain('REF-8');
  });

  it('moves a cursor with j and opens the journal with Enter', () => {
    renderAt(custom);
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(screen.getByLabelText('Path').textContent).toBe('/erp/finance/journals');
    expect(screen.getByLabelText('Query').textContent).toContain('record=j-');
  });

  it('keeps no line cursor while the ledger lines are folded away', () => {
    renderAt(custom);
    fireEvent.click(screen.getByRole('button', { name: /^Ledger lines/, expanded: true }));
    expect(screen.queryByRole('table', { name: 'Ledger lines' })).toBeNull();
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(screen.getByLabelText('Path').textContent).toBe('/erp/reports/transactions');
  });

  it('disables the Refresh button when custom date range is invalid', () => {
    renderAt('?range=custom&from=2026-11-05&to=2026-11-02');
    expect((screen.getByRole('button', { name: 'Refresh' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
  });
});
