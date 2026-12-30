// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { localIsoDay } from '@erp/kit/days';
import { presetWindow } from '../lib/salesReport';

const state = vi.hoisted(() => ({
  failing: null as string | null,
  reading: null as string | null,
  keys: [] as (string | null)[],
  denied: [] as string[],
  stale: null as string | null,
}));

const READ_AT = Date.now() - 2 * 60_000;

const DATA: Readonly<Record<string, unknown>> = {
  'reports:hub:sales': {
    sales: 1200,
    returns: 200,
    net: 1000,
    transactions: 8,
    average_sale: 125,
    by_product: [{ product_id: 'p', name: 'Mug', revenue: 400, quantity: 6 }],
  },
  'reports:hub:finance': {
    totalInvoiced: 5000,
    unpaidAmount: 800,
    unpaidCount: 3,
    overdueAmount: 0,
    overdueCount: 0,
    totalPayments: 4200,
    collectionRate: 84,
  },
  'reports:hub:inventory': { total_products: 40, low_stock_count: 2, out_of_stock_count: 1 },
  'reports:hub:payroll': { year: 2026, employees: [{}], totals: { gross: 900, net: 700, tax: 90 } },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    const entry = Object.entries(DATA).find(([prefix]) => key?.startsWith(prefix));
    const failed = state.failing !== null && key?.startsWith(state.failing);
    state.keys.push(key);
    return {
      data: failed ? undefined : entry?.[1],
      loading: state.reading !== null && key?.startsWith(state.reading) === true,
      error:
        failed || (state.stale && key?.startsWith(state.stale))
          ? 'The server is unavailable'
          : null,
      errorStatus: failed ? 503 : null,
      updatedAt: failed ? null : READ_AT,
      reload: vi.fn(),
    };
  },
  invalidateErpResources: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (permission?: string) => !state.denied.includes(permission ?? ''),
  useErpCurrency: () => 'USD',
  useErpSession: () => ({ status: 'idle', selection: { tenantId: '', companyId: '' } }),
  useErpCompanyId: () => undefined,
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
      {actions}
      {children}
    </section>
  ),
}));

import ReportsOverviewPage from './ReportsOverviewPage';

afterEach(() => {
  cleanup();
  state.failing = null;
  state.reading = null;
  state.keys = [];
  state.denied = [];
  state.stale = null;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  return <output aria-label="Query">{useLocation().search}</output>;
}

function renderAt(search: string) {
  return render(
    <MemoryRouter initialEntries={[`/erp/reports${search}`]}>
      <ReportsOverviewPage />
      <Search />
    </MemoryRouter>,
  );
}

describe('ReportsOverviewPage', () => {
  it('keeps the selected sales period when the library opens that report', () => {
    renderAt('?range=this_month');
    const library = within(screen.getByRole('region', { name: /^All reports/ }));
    expect(library.getByRole('link', { name: /Sales report/ }).getAttribute('href')).toBe(
      '/erp/reports/sales?range=this_month',
    );
    expect(library.getByRole('link', { name: /Transactions/ }).getAttribute('href')).toBe(
      '/erp/reports/transactions',
    );
  });

  it('filters favorites in the selected category and sorts the remaining reports by name', () => {
    renderAt('');
    const library = within(screen.getByRole('region', { name: /^All reports/ }));
    fireEvent.change(library.getByLabelText('Report category'), { target: { value: 'Sales' } });
    fireEvent.click(library.getByRole('button', { name: 'Pin Sales report' }));
    fireEvent.click(library.getByRole('switch', { name: 'Favorites only' }));
    expect(library.getAllByRole('link')).toHaveLength(1);
    expect(library.getByRole('link', { name: /Sales report/ })).toBeTruthy();
    fireEvent.click(library.getByRole('switch', { name: 'Favorites only' }));
    fireEvent.change(library.getByLabelText('Sort reports'), { target: { value: 'name' } });
    expect(library.getAllByRole('link')[0]?.textContent).toContain('End of day');
  });

  it('retains a failed refresh with a quiet retry and hides unavailable finance pivots', () => {
    state.stale = 'reports:hub:sales';
    state.denied = ['invoices:view', 'payments:view', 'expenses:view', 'journalentry:view'];
    renderAt('');
    const sales = within(screen.getByRole('region', { name: /^Sales/ }));
    expect(sales.getByText('Mug')).toBeTruthy();
    expect(sales.getByText('Could not refresh these figures')).toBeTruthy();
    expect(sales.getByRole('button', { name: 'Try again' })).toBeTruthy();
    const finance = within(screen.getByRole('region', { name: /^Money owed/ }));
    expect(finance.queryByRole('link', { name: 'Invoices' })).toBeNull();
    expect(finance.queryByRole('navigation', { name: 'Money owed pivots' })).toBeNull();
    expect(screen.queryByRole('link', { name: /Transactions/ })).toBeNull();
  });
  it('shows each area’s headline figures with when they were read, and every report screen', () => {
    renderAt('');
    for (const area of ['Sales', 'Money owed', 'Stock', 'Payroll']) {
      const region = screen.getByRole('region', { name: new RegExp(`^${area}`) });
      expect(within(region).getByText(/^Updated/)).toBeTruthy();
    }
    expect(screen.getByText('Mug')).toBeTruthy();
    const library = screen.getByRole('region', { name: /^All reports/ });
    expect(within(library).getByRole('link', { name: /Sales report/ })).toBeTruthy();
  });

  it('hides the sales figures from a role that cannot view sales, without asking for them', () => {
    state.denied = ['sales:view'];
    renderAt('');
    expect(screen.queryByRole('region', { name: /^Sales/ })).toBeNull();
    expect(state.keys.some((key) => key?.startsWith('reports:hub:sales'))).toBe(false);
    const library = screen.getByRole('region', { name: /^All reports/ });
    expect(within(library).queryByRole('link', { name: /Sales report/ })).toBeNull();
    expect(within(library).getByRole('link', { name: /Pivot builder/ })).toBeTruthy();
  });

  it('filters the permitted reports across categories and descriptions without changing the sales window', () => {
    state.denied = ['sales:view'];
    renderAt('?range=this_month');
    const library = within(screen.getByRole('region', { name: /^All reports/ }));
    const input = library.getByLabelText('Search reports');
    fireEvent.change(input, { target: { value: 'CSV overview' } });
    expect(library.getAllByRole('link')).toHaveLength(1);
    expect(library.getByRole('link', { name: /Pivot builder/ })).toBeTruthy();
    fireEvent.click(library.getByRole('button', { name: 'List' }));
    expect(library.getByRole('button', { name: 'List' }).getAttribute('aria-pressed')).toBe('true');
    fireEvent.change(input, { target: { value: 'cashier' } });
    expect(library.queryByRole('link')).toBeNull();
    expect(library.getByText('Try a report name, category or keyword.')).toBeTruthy();
    expect(screen.getByLabelText('Query').textContent).toBe('?range=this_month');
  });

  it('keeps the sales window in the address', () => {
    renderAt('');
    fireEvent.click(screen.getByRole('button', { name: 'This month' }));
    expect(screen.getByLabelText('Query').textContent).toBe('?range=this_month');
  });

  it('spins Refresh while any area reads, and rests once they all have', () => {
    state.reading = 'reports:hub:inventory';
    renderAt('');
    expect(screen.getByRole('button', { name: 'Refresh' }).getAttribute('aria-busy')).toBe('true');
    cleanup();
    state.reading = null;
    renderAt('');
    expect(screen.getByRole('button', { name: 'Refresh' }).getAttribute('aria-busy')).toBe('false');
  });

  it('reads the sales figures for the window in the address', () => {
    const { from, to } = presetWindow('this_month', localIsoDay());
    renderAt('?range=this_month');
    expect(state.keys).toContain(`reports:hub:sales:${from}:${to}`);
  });

  it('keeps a failing area to itself, with its own retry', () => {
    state.failing = 'reports:hub:finance';
    renderAt('');
    const finance = screen.getByRole('region', { name: /^Money owed/ });
    expect(within(finance).getByText('These figures could not load')).toBeTruthy();
    expect(within(finance).getByRole('button', { name: 'Try again' })).toBeTruthy();
    const sales = screen.getByRole('region', { name: /^Sales/ });
    expect(within(sales).getByText('Mug')).toBeTruthy();
  });
});
