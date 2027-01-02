/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { SalesWidgetProps } from '../components/SalesWidgets';

const state = vi.hoisted(() => ({
  crashTenders: false,
  hideAll: false,
  canManageStock: true,
  quietPeriod: false,
  comparisons: false,
  companyWindow: false,
  homeError: null as string | null,
  compareError: null as string | null,
  compareRetrying: false,
}));
const invalidate = vi.hoisted(() => vi.fn());
const reloadCompare = vi.hoisted(() => vi.fn());
const crash = vi.hoisted(() => vi.fn());

const READ_AT = Date.now() - 2 * 60_000;

const HOME = {
  data: {
    metrics: { total_customers: 4, pending_orders: 1, low_stock_count: 0, total_sales: 3 },
    top_products: [
      { product_id: 'p-1', name: 'Mug', revenue: 400, quantity: 6 },
      { product_id: 'p-2', name: 'Pen', revenue: 50, quantity: 10 },
    ],
    sales_by_tender: [{ method: 'cash', net: 300 }],
    recent_sales: [
      { id: 's-1', sale_number: 'S-1', status: 'completed', total: 90 },
      { id: 's-2', sale_number: 'S-2', status: 'refunded', total: 12 },
    ],
  },
  sales: { daily_sales: [], total_sales: 400, prior_total_sales: 200 },
  kpi: { revenue: 400, orders_count: 3, average_order: 133 },
  partial: false,
};

vi.mock('@/lib/telemetry/crashReporter', () => ({ reportCrash: crash }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    const compare = key?.startsWith('dashboard:compare:') === true;
    const home = key?.startsWith('dashboard:home:') === true;
    const window = { from: '2026-11-21', to: '2026-11-27', timezone: 'America/Los_Angeles' };
    return {
      data: home
        ? state.quietPeriod
          ? {
              ...HOME,
              data: { ...HOME.data, top_products: [], sales_by_tender: [] },
              sales: { ...HOME.sales, total_sales: 0 },
              kpi: { revenue: 0, orders_count: 0, average_order: 0 },
            }
          : state.companyWindow
            ? { ...HOME, sales: { ...HOME.sales, window } }
            : HOME
        : undefined,
      loading: compare && state.compareRetrying,
      error: compare && !state.compareRetrying ? state.compareError : null,
      errorStatus: null,
      updatedAt: key?.startsWith('dashboard:home:') ? READ_AT : null,
      lastError: compare ? state.compareError : home ? state.homeError : null,
      reload: compare ? reloadCompare : vi.fn(),
    };
  },
  invalidateErpResources: invalidate,
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ status: 'idle' }),
  useErpCompanyId: () => undefined,
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (permission: string) => permission !== 'stocklevel:edit' || state.canManageStock,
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
      {actions}
      {children}
    </section>
  ),
}));
vi.mock('../hooks/useAdvisors', () => ({
  useAdvisors: () => ({
    data: undefined,
    loading: false,
    error: null,
    errorStatus: null,
    reload: vi.fn(),
    checks: [],
    pending: false,
  }),
}));
vi.mock('../hooks/useDashboardDisplay', () => ({
  useDashboardDisplay: () => ({
    charts: state.quietPeriod,
    setCharts: vi.fn(),
    comparisons: state.comparisons,
    setComparisons: vi.fn(),
  }),
}));
vi.mock('../hooks/useDashboardLayout', async () => {
  const { useState } = await import('react');
  const { DEFAULT_DASHBOARD_LAYOUT } = await import('../lib/dashboardLayout');
  type Layout = typeof DEFAULT_DASHBOARD_LAYOUT;
  return {
    useDashboardLayout: () => {
      const [layout, setLayout] = useState<Layout>(() =>
        state.hideAll
          ? { ...DEFAULT_DASHBOARD_LAYOUT, hidden: [...DEFAULT_DASHBOARD_LAYOUT.order] }
          : DEFAULT_DASHBOARD_LAYOUT,
      );
      return [layout, (change: (current: Layout) => Layout) => setLayout(change)] as const;
    },
  };
});
vi.mock('../components/SalesListWidgets', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../components/SalesListWidgets')>();
  return {
    ...actual,
    TendersWidget: (props: SalesWidgetProps) => {
      if (state.crashTenders) throw new Error('Unreadable tender');
      return <actual.TendersWidget {...props} />;
    },
  };
});

import DashboardPage from './DashboardPage';

afterEach(() => {
  cleanup();
  state.crashTenders = false;
  state.hideAll = false;
  state.canManageStock = true;
  state.quietPeriod = false;
  state.comparisons = false;
  state.companyWindow = false;
  state.homeError = null;
  state.compareError = null;
  state.compareRetrying = false;
  invalidate.mockClear();
  reloadCompare.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  return <output aria-label="Query">{useLocation().search}</output>;
}

function pageAt(search: string) {
  return (
    <MemoryRouter initialEntries={[`/erp/dashboard${search}`]}>
      <DashboardPage />
      <Search />
    </MemoryRouter>
  );
}

function renderPage(search = '') {
  return render(pageAt(search));
}

describe('DashboardPage', () => {
  it('offers a longer period once across quiet charts and follows the visible chart', () => {
    state.quietPeriod = true;
    renderPage('?period=30d');
    expect(screen.getByRole('button', { name: 'Show 90 days' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^Customize the dashboard/ }));
    fireEvent.click(screen.getByRole('checkbox', { name: /Net revenue trend/ }));
    fireEvent.click(screen.getByRole('button', { name: 'Done' }));
    const count = screen.getByRole('region', { name: 'Sales per day' });
    fireEvent.click(within(count).getByRole('button', { name: 'Show 90 days' }));
    expect(screen.getByLabelText('Query').textContent).toBe('?period=90d');
    expect(screen.queryByRole('button', { name: 'Show 90 days' })).toBeNull();
  });

  it('keeps the till in reach and groups permitted secondary commands in the header', () => {
    state.canManageStock = false;
    renderPage();
    const actions = within(screen.getByRole('navigation', { name: 'Dashboard quick actions' }));
    expect(actions.getByRole('link', { name: 'Open till' }).getAttribute('href')).toBe(
      '/erp/pos/sell',
    );
    const trigger = actions.getByRole('button', { name: 'Actions' });
    fireEvent.keyDown(trigger, { key: 'ArrowDown' });
    const menu = within(actions.getByRole('group', { name: 'Dashboard actions' }));
    const compose = menu.getByRole('link', { name: 'New document' });
    expect(compose.getAttribute('href')).toBe('/erp/sales/compose');
    expect(document.activeElement).toBe(compose);
    expect(menu.queryByRole('link', { name: 'Adjust stock' })).toBeNull();
    fireEvent.keyDown(compose, { key: 'Escape' });
    expect(document.activeElement).toBe(trigger);
    expect(actions.queryByRole('group', { name: 'Dashboard actions' })).toBeNull();
  });

  it('ranks the same sellers by units and filters recent sales by status', () => {
    renderPage();
    const sellers = screen.getByRole('list', { name: 'Best-selling products' });
    expect(sellers.firstElementChild?.textContent).toContain('Mug');
    fireEvent.click(screen.getByRole('button', { name: 'Units sold' }));
    expect(sellers.firstElementChild?.textContent).toContain('Pen');
    fireEvent.click(screen.getByRole('button', { name: 'Refunded' }));
    expect(screen.queryByText(/S-1/)).toBeNull();
    expect(screen.getByText(/S-2/)).toBeTruthy();
  });

  it('opens exact day links from the daily sales breakdown even with charts off', () => {
    state.companyWindow = true;
    renderPage('?period=7d');
    fireEvent.click(screen.getByText('Daily details'));
    const table = screen.getByRole('table', { name: 'Daily sales details' });
    expect(within(table).getAllByRole('link')[0]?.getAttribute('href')).toBe(
      '/erp/reports/sales?range=custom&from=2026-11-27&to=2026-11-27',
    );
  });
  it('shows the period’s widgets with when they were read', () => {
    renderPage();
    const page = screen.getByRole('region', { name: 'Dashboard' });
    expect(within(page).getByText(/^Updated/)).toBeTruthy();
    expect(screen.getByRole('heading', { name: 'Best sellers' })).toBeTruthy();
    expect(screen.getByText('Mug')).toBeTruthy();
    expect(screen.getByRole('heading', { name: 'Payment methods' })).toBeTruthy();
  });

  it('keeps related cards together and honors the width chosen in Arrange', () => {
    renderPage();
    const sales = () => within(screen.getByRole('region', { name: 'Sales performance' }));
    expect(sales().getByRole('heading', { name: 'Best sellers' })).toBeTruthy();
    expect(sales().getByRole('heading', { name: 'Payment methods' })).toBeTruthy();
    const operations = screen.getByRole('region', { name: 'Daily operations' });
    expect(within(operations).getByRole('heading', { name: 'Shortcuts' })).toBeTruthy();
    const stock = within(operations).getByRole('link', { name: /^Stock levels/ });
    expect(stock.getAttribute('href')).toBe('/erp/inventory/stock');
    expect(stock.querySelector('[data-app-art="inventory"][aria-hidden="true"]')).toBeTruthy();
    expect(within(operations).queryByRole('heading', { name: 'Needs attention' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Arrange' }));
    const width = screen.getByRole('group', { name: 'Width of Best sellers' });
    fireEvent.click(within(width).getByRole('button', { name: 'full width' }));
    fireEvent.click(screen.getByRole('button', { name: 'Done arranging' }));
    const bestSellers = sales().getByRole('region', { name: 'Best sellers' });
    expect(bestSellers.className).toContain('col-span-3');
    expect(bestSellers.closest('.erp-dashboard-group')).toBeNull();
  });

  it('keeps the period and arranging in the address', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: '7 days' }));
    expect(screen.getByLabelText('Query').textContent).toBe('?period=7d');
    fireEvent.click(screen.getByRole('button', { name: 'Arrange' }));
    expect(screen.getByLabelText('Query').textContent).toBe('?period=7d&arrange=1');
    expect(screen.getByRole('group', { name: 'Best sellers (arranging)' })).toBeTruthy();
  });

  it('hands focus to the next widget when one is hidden while arranging', async () => {
    renderPage('?arrange=1');
    const hide = screen.getByRole('button', { name: 'Hide Best sellers' });
    hide.focus();
    fireEvent.click(hide);
    expect(screen.queryByRole('group', { name: 'Best sellers (arranging)' })).toBeNull();
    const next = screen.getByRole('button', { name: 'Hide Sales per day' });
    await waitFor(() => expect(document.activeElement).toBe(next));
  });

  it('stops arranging and lands on Customize once the last widget is hidden', async () => {
    renderPage('?period=7d&arrange=1');
    for (;;) {
      const hide = screen.queryAllByRole('button', { name: /^Hide / })[0];
      if (!hide) break;
      hide.focus();
      fireEvent.click(hide);
    }
    expect(screen.getByText('Your dashboard is empty')).toBeTruthy();
    expect(screen.getByLabelText('Query').textContent).toBe('?period=7d');
    expect(screen.getByRole('button', { name: 'Arrange' })).toHaveProperty('disabled', true);
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Customize' })),
    );
  });

  it('drops arranging on an empty board, so a widget turned back on does not resume it', () => {
    state.hideAll = true;
    renderPage('?period=7d&arrange=1');
    expect(screen.getByText('Your dashboard is empty')).toBeTruthy();
    expect(screen.getByLabelText('Query').textContent).toBe('?period=7d');
    fireEvent.click(screen.getByRole('button', { name: 'Customize' }));
    fireEvent.click(screen.getByRole('checkbox', { name: /Best sellers/ }));
    expect(screen.getByRole('heading', { name: 'Best sellers' })).toBeTruthy();
    expect(screen.queryByRole('group', { name: 'Best sellers (arranging)' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Arrange' }).getAttribute('aria-pressed')).toBe(
      'false',
    );
  });

  it('reports a previous-period read that failed under the figures, spoken without focus', async () => {
    state.comparisons = true;
    state.compareError = 'Offline';
    renderPage('?period=7d');
    const message = 'Could not load the figures for the 7 days before. Offline';
    const failure = screen.getByText(message).closest('p');
    expect(failure?.getAttribute('role')).toBe('status');
    expect(document.activeElement).toBe(document.body);
    await waitFor(() =>
      expect(document.querySelector('[data-announcer="polite"]')?.textContent).toContain(message),
    );
    fireEvent.click(within(failure!).getByRole('button', { name: 'Try again' }));
    expect(reloadCompare).toHaveBeenCalledTimes(1);
  });

  it('keeps the previous-period failure and focus on its retry while the read runs again', () => {
    state.comparisons = true;
    state.compareError = 'Offline';
    const page = renderPage('?period=7d');
    const retry = screen.getByRole('button', { name: 'Try again' });
    retry.focus();
    fireEvent.click(retry);
    state.compareRetrying = true;
    page.rerender(pageAt('?period=7d'));
    expect(
      screen.getByText('Could not load the figures for the 7 days before. Offline'),
    ).toBeTruthy();
    expect(document.activeElement).toBe(retry);
  });

  it('leaves the previous-period failure out while the summary tiles are hidden', () => {
    state.comparisons = true;
    state.compareError = 'Offline';
    updateErpPrefs((prefs) => ({ ...prefs, showKpis: false }));
    renderPage('?period=7d');
    expect(screen.queryByText(/^Could not load the figures for/)).toBeNull();
  });

  it('opens the sales report on the exact company dates in the selected period', () => {
    state.companyWindow = true;
    state.comparisons = true;
    state.compareError = 'Legacy comparison request failed';
    renderPage('?period=7d');
    expect(screen.getByText(/America\/Los_Angeles/)).toBeTruthy();
    expect(screen.getAllByRole('link', { name: 'Sales report' })[0]?.getAttribute('href')).toBe(
      '/erp/reports/sales?range=custom&from=2026-11-21&to=2026-11-27',
    );
    expect(screen.queryByText(/Legacy comparison request failed/)).toBeNull();
  });

  it('keeps prior dashboard figures visible and labels a failed refresh', () => {
    state.homeError = 'Offline';
    renderPage();
    expect(screen.getByText(/Showing the last loaded figures/)).toBeTruthy();
    expect(screen.getByText('Mug')).toBeTruthy();
  });

  it('prints the period as the dashboard’s parameter', () => {
    renderPage();
    const toolbar = screen.getByRole('group', { name: 'Dashboard controls' });
    expect(toolbar.getAttribute('data-print')).toBe('params');
  });

  it('keeps a widget that cannot be drawn to its own cell', () => {
    const quiet = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    state.crashTenders = true;
    renderPage();
    expect(screen.getByText('Could not show “Payment methods”.')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.getByText('Mug')).toBeTruthy();
    expect(crash).toHaveBeenCalled();
    quiet.mockRestore();
  });

  it('re-reads the stock and receivables widgets on refresh', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(invalidate).toHaveBeenCalledWith('dashboard:widget:');
    expect(invalidate).toHaveBeenCalledWith('dashboard:custom:');
  });

  it('starts over from a template, from the toolbar, an empty board or Customize', async () => {
    state.hideAll = true;
    render(pageAt('?period=90d'));
    fireEvent.click(await screen.findByRole('button', { name: 'Use a template' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Just the numbers' }));
    fireEvent.click(screen.getByRole('button', { name: 'Use this dashboard' }));
    expect(await screen.findByText('2/10 widgets')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: /^Customize the dashboard/ }));
    fireEvent.click(await screen.findByRole('button', { name: 'See templates' }));
    const dialog = within(await screen.findByRole('dialog', { name: 'Dashboard templates' }));
    fireEvent.click(dialog.getByRole('button', { name: 'Warehouse' }));
    fireEvent.click(screen.getByRole('button', { name: 'Use this dashboard' }));
    expect(screen.getByLabelText('Query').textContent).toBe('?period=7d');
  });

  it('opens the templates from a link once, leaving the rest of the address', async () => {
    render(pageAt('?templates=1&period=7d'));
    expect(await screen.findByRole('dialog', { name: 'Dashboard templates' })).toBeTruthy();
    expect(screen.getByLabelText('Query').textContent).toBe('?period=7d');
    fireEvent.keyDown(document.activeElement ?? document.body, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });
});
