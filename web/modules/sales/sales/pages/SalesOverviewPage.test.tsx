/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import SalesOverviewPage from './SalesOverviewPage';

const mocks = vi.hoisted(() => ({
  from: [] as string[],
  unpaidError: null as string | null,
  unpaidMissing: false,
  quotesOn: true,
  mixed: false,
}));

function read<T>(data: T, updatedAt: number | null = Date.now() - 3 * 60_000) {
  return { data, error: null, errorStatus: null, loading: false, reload: vi.fn(), updatedAt };
}

vi.mock('../components/useOverviewLoads', () => ({
  useOverviewLoads: (from: string) => {
    mocks.from.push(from);
    return {
      quotesOn: mocks.quotesOn,
      ordersOn: true,
      invoicesOn: true,
      quotes: read(
        mocks.quotesOn
          ? { quoted: 4, won: 2, lost: 1, open: [], openTotal: 0, latest: [] }
          : undefined,
      ),
      orders: read({ ordered: 2, open: [], openTotal: 0, latest: [] }),
      previous: read({
        rows: [
          { total: 200, currency: 'USD' },
          { total: 25, currency: 'EUR' },
        ],
        capped: false,
      }),
      billed: read({
        rows: [
          {
            id: 'i1',
            customer_id: 'c1',
            customer_name: 'Acme',
            total: 500,
            invoice_date: '2026-11-30',
          },
          ...(mocks.mixed
            ? [
                {
                  id: 'i2',
                  customer_id: 'c2',
                  customer_name: 'Euro Shop',
                  total: 55,
                  currency: 'EUR',
                  invoice_date: '2026-11-30',
                },
              ]
            : []),
        ],
        total: 1,
        capped: false,
        paid: 0,
        latest: [
          {
            id: 'i1',
            invoice_number: 'INV-1',
            customer_name: 'Acme',
            total: 500,
            status: 'sent',
            invoice_date: '2026-11-30',
          },
        ],
      }),
      unpaid: {
        ...read(mocks.unpaidMissing ? undefined : { items: [], total: 0 }),
        error: mocks.unpaidError,
        loading: mocks.unpaidMissing && !mocks.unpaidError,
      },
      orderMetrics: read(undefined, null),
      quoteMetrics: read(undefined, null),
      recentTillSales: read(undefined, null),
      updatedAt: Date.now() - 3 * 60_000,
      refresh: vi.fn(),
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => permission !== 'quotations:view' || mocks.quotesOn,
  useErpCurrency: () => 'USD',
  useErpSession: () => ({ status: 'idle', selection: { tenantId: '', companyId: '' } }),
  useErpCompanyId: () => undefined,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      <header>{actions}</header>
      {children}
    </main>
  ),
}));
vi.mock('@erp/components/charts/TrendChart', () => ({
  TrendChart: ({ title }: { title: string }) => <figure aria-label={title} />,
}));

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function renderPage(entry = '/erp/sales') {
  render(
    <MemoryRouter initialEntries={[entry]}>
      <SalesOverviewPage />
      <Search />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  mocks.from = [];
  mocks.unpaidError = null;
  mocks.unpaidMissing = false;
  mocks.quotesOn = true;
  mocks.mixed = false;
});

describe('SalesOverviewPage', () => {
  it('separates current and prior amounts by selected currency', () => {
    mocks.mixed = true;
    renderPage();
    expect(screen.getByRole('link', { name: /Invoiced: .*500/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Compare previous period' }));
    expect(screen.getByText(/\$300.00 more this period/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Financial figures currency'), {
      target: { value: 'EUR' },
    });
    expect(screen.getByRole('link', { name: /Invoiced: .*55/ })).toBeTruthy();
    expect(screen.getByText(/€30.00 more this period/)).toBeTruthy();
    expect(screen.getByText('Euro Shop')).toBeTruthy();
  });
  it('does not report zero debt when the unpaid invoices request fails', () => {
    mocks.unpaidError = 'Offline';
    mocks.unpaidMissing = true;
    renderPage();
    expect(screen.getByRole('link', { name: 'Still owed: Unavailable' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Past due: Unavailable' })).toBeTruthy();
    expect(screen.getByRole('link', { name: /Invoiced: .*500/ })).toBeTruthy();
    expect(screen.queryByText('0 unpaid invoices')).toBeNull();
  });

  it('keeps loaded figures visible while waiting for the unpaid invoices', () => {
    mocks.unpaidMissing = true;
    renderPage();
    expect(screen.getByRole('link', { name: /Invoiced: .*500/ })).toBeTruthy();
    expect(screen.queryByRole('link', { name: /^Still owed:/ })).toBeNull();
    expect(screen.queryByText('0 unpaid invoices')).toBeNull();
  });

  it('omits restricted quotation steps and sends the pipeline tile to accessible orders', () => {
    mocks.quotesOn = false;
    renderPage();
    const funnel = screen.getByRole('list', { name: 'Quote to cash funnel' });
    expect(within(funnel).queryByText('Quotes sent')).toBeNull();
    expect(within(funnel).getByText('Orders')).toBeTruthy();
    expect(screen.getByRole('link', { name: /^Open pipeline:/ }).getAttribute('href')).toContain(
      '/orders',
    );
    expect(screen.queryByRole('link', { name: /^Win rate:/ })).toBeNull();
  });

  it('shows the loaded figures, the latest documents, and when they were read', () => {
    renderPage();
    expect(screen.getByRole('list', { name: 'Latest sales documents' }).textContent).toContain(
      'INV-1',
    );
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    expect(
      screen.getByRole('link', { name: 'New document' }).getAttribute('aria-keyshortcuts'),
    ).toBe('n');
  });

  it('keeps the window in the URL and reads the new window', () => {
    renderPage('/erp/sales?window=30');
    expect(screen.getByRole('button', { name: '30 days' }).getAttribute('aria-pressed')).toBe(
      'true',
    );
    fireEvent.click(screen.getByRole('button', { name: '12 months' }));
    expect(screen.getByTestId('search').textContent).toBe('?window=365');
    fireEvent.click(screen.getByRole('button', { name: '90 days' }));
    expect(screen.getByTestId('search').textContent).toBe('');
    expect(new Set(mocks.from).size).toBe(3);
  });

  it('keeps the past-due list when a refresh of it fails, with a quiet retry', () => {
    mocks.unpaidError = 'Server unavailable';
    renderPage();
    const pastDue = screen.getByRole('region', { name: /^Past due/ });
    expect(within(pastDue).getByText('Nothing past due')).toBeTruthy();
    const notice = within(pastDue).getByRole('status');
    expect(notice.textContent).toContain('Could not load unpaid invoices. Server unavailable');
    expect(screen.queryByRole('alert')).toBeNull();
    fireEvent.click(within(notice).getByRole('button', { name: 'Try again' }));
  });
});
