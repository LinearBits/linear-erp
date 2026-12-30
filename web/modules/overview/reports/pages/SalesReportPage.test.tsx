// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { formatMoney } from '@erp/kit/format';

const state = vi.hoisted(() => ({
  failing: false,
  loading: false,
  lastKey: null as string | null,
}));

const report = {
  date_from: '2026-11-01',
  date_to: '2026-11-03',
  sales: 300,
  returns: 30,
  net: 270,
  transactions: 6,
  average_sale: 45,
  daily: [
    { date: '2026-11-01', net: 100, transactions: 2 },
    { date: '2026-11-03', net: 170, transactions: 4 },
  ],
  hourly: [
    { hour: '2026-11-01 00:00', net: 100, transactions: 2 },
    { hour: '2026-11-03 23:00', net: 170, transactions: 4 },
  ],
  by_cashier: [
    { cashier_id: 'a', cashier_name: 'Ana', transactions: 2, sales: 100, returns: 30, net: 70 },
    { cashier_id: 'b', cashier_name: 'Bo', transactions: 4, sales: 200, returns: 0, net: 200 },
  ],
  by_product: [
    { product_id: 'p1', name: 'Mug', revenue: 150, quantity: 2 },
    { product_id: 'p2', name: 'Pen', revenue: 120, quantity: 12 },
  ],
  by_category: [{ category_id: 'c', name: 'Kitchen', revenue: 270, quantity: 14 }],
  by_tender: [{ method: 'card', net: 270 }],
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    if (key?.startsWith('reports:sales:')) state.lastKey = key;
    return {
      data:
        !state.failing && key?.startsWith('reports:sales:')
          ? key.endsWith(':cmp')
            ? {
                ...report,
                previous_period: {
                  date_from: '2026-10-29',
                  date_to: '2026-10-31',
                  net: 100,
                  sales: 100,
                  returns: 0,
                  transactions: 4,
                  average_sale: 25,
                },
              }
            : report
          : undefined,
      loading: state.loading,
      error: state.failing ? 'The server is unavailable' : null,
      errorStatus: state.failing ? 503 : null,
      updatedAt: null,
      reload: vi.fn(),
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'USD',
  useErpCan: () => () => true,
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
      {actions}
      {children}
    </section>
  ),
}));

import SalesReportPage from './SalesReportPage';

afterEach(() => {
  cleanup();
  state.failing = false;
  state.loading = false;
  state.lastKey = null;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function renderAt(search: string) {
  return render(
    <MemoryRouter initialEntries={[`/erp/reports/sales${search}`]}>
      <SalesReportPage />
    </MemoryRouter>,
  );
}

const custom = '?range=custom&from=2026-11-01&to=2026-11-03';

const firstCells = (table: HTMLElement) =>
  [...table.querySelectorAll('tbody tr')].map((row) => row.querySelector('td')?.textContent);

describe('SalesReportPage', () => {
  it('opens a comparison from a link and steps back with the same register and location', () => {
    renderAt(`${custom}&location=w1&register=r1&compare=1`);
    const comparison = screen.getByRole('table', { name: 'Sales period comparison' });
    expect(within(comparison).getByText(formatMoney(170, 'USD'))).toBeTruthy();
    expect(within(comparison).getByText('+170%')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Export sales comparison' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Open previous period' }));
    expect(state.lastKey).toBe('reports:sales:2026-10-29:2026-10-31:daily:w1:r1:cmp');
    fireEvent.click(screen.getByRole('switch', { name: 'Compare previous period' }));
    expect(state.lastKey).toContain(':plain');
    expect(screen.queryByRole('table', { name: 'Sales period comparison' })).toBeNull();
  });

  it('filters products and cashiers independently and totals only visible cashiers', () => {
    renderAt(custom);
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a best seller' }), {
      target: { value: 'pen' },
    });
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a cashier' }), {
      target: { value: 'ana' },
    });
    expect(firstCells(screen.getByRole('table', { name: /Top 20 products/ }))).toEqual(['Pen']);
    const cashiers = screen.getByRole('table', { name: 'Sales and returns by cashier' });
    expect(firstCells(cashiers)).toEqual(['Ana']);
    expect(within(cashiers).getByText('Total shown').closest('tr')?.textContent).toContain(
      formatMoney(70, 'USD'),
    );
  });

  it('shows the totals, the breakdowns and a cashier total row', () => {
    renderAt(custom);
    expect(screen.getByLabelText('Sales totals')).toBeTruthy();
    const cashiers = screen.getByRole('table', { name: 'Sales and returns by cashier' });
    expect(firstCells(cashiers)).toEqual(['Bo', 'Ana']);
    const total = within(cashiers).getByRole('rowheader', { name: 'Total' }).closest('tr');
    expect(total?.textContent).toContain(formatMoney(270, 'USD'));
  });

  it('sorts the best sellers by another column', () => {
    renderAt(custom);
    const products = screen.getByRole('table', { name: 'Top 20 products by net revenue' });
    expect(firstCells(products)).toEqual(['Mug', 'Pen']);
    const sold = within(products).getByRole('columnheader', { name: /Sold/ });
    fireEvent.click(within(sold).getByRole('button'));
    fireEvent.click(within(sold).getByRole('button'));
    expect(sold.getAttribute('aria-sort')).toBe('descending');
    expect(firstCells(products)).toEqual(['Pen', 'Mug']);
  });

  it('keeps Refresh enabled and focused while the report reloads', () => {
    state.loading = true;
    renderAt(custom);
    const refresh = screen.getByRole('button', { name: 'Refresh' }) as HTMLButtonElement;
    refresh.focus();
    expect(refresh.disabled).toBe(false);
    expect(refresh.getAttribute('aria-busy')).toBe('true');
    expect(document.activeElement).toBe(refresh);
  });

  it('turns Refresh off while the custom range cannot run', () => {
    renderAt('?range=custom&from=2026-11-03&to=2026-11-01');
    const refresh = screen.getByRole('button', { name: 'Refresh' }) as HTMLButtonElement;
    expect(refresh.disabled).toBe(true);
  });

  it('offers a retry when the report could not run', () => {
    state.failing = true;
    renderAt(custom);
    expect(screen.getByRole('alert').textContent).toContain('The report could not run');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
  });

  it('renders multi-day hourly trend points without throwing Invalid time value', () => {
    renderAt(`${custom}&granularity=hourly`);
    const chartTable = screen.getByRole('table', { name: /Net revenue by hour/i });
    expect(within(chartTable).getByRole('columnheader', { name: 'Hour' })).toBeTruthy();
    expect(within(chartTable).getByRole('rowheader', { name: '2026-11-01 00:00' })).toBeTruthy();
    expect(screen.getByLabelText('Explore hourly net revenue')).toBeTruthy();
  });

  it('coerces incompatible preset and granularity query params to a valid granularity', () => {
    renderAt('?range=3y&granularity=hourly');
    expect(state.lastKey).toContain(':weekly:');
  });
});
