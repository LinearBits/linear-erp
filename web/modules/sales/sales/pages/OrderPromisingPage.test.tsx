// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { OrderPromising, PromisedProduct } from '../lib/orderPromising';

const product = (patch: Partial<PromisedProduct>): PromisedProduct => ({
  product_id: 'p-rice',
  name: 'Basmati rice',
  sku: 'R-1',
  available: 10,
  committed: 35,
  incoming: 50,
  overdue_incoming: 0,
  undated_incoming: 0,
  promisable_now: 0,
  short: 25,
  unfilled: 0,
  shortfalls: [
    {
      order_id: 'so-1',
      number: 'SO-0001',
      customer_name: 'Nile Trading',
      due: '2026-12-03',
      quantity: 25,
      short: 15,
      covered_on: '2026-12-08',
      days_late: 5,
    },
  ],
  timeline: [
    { day: '2026-12-01', receipts: 0, demand: 0, balance: 10, promisable: 0 },
    { day: '2026-12-03', receipts: 0, demand: 25, balance: -15, promisable: 0 },
    { day: '2026-12-08', receipts: 20, demand: 0, balance: 5, promisable: 5 },
    { day: '2026-12-15', receipts: 30, demand: 0, balance: 35, promisable: 35 },
  ],
  ...patch,
});

const promising: OrderPromising = {
  as_of: '2026-12-01',
  summary: { open_orders: 9, orders_at_risk: 2, products: 3, products_short: 2, units_short: 31 },
  truncated: false,
  incomplete: false,
  orders: [
    {
      order_id: 'so-1',
      number: 'SO-0001',
      customer_name: 'Nile Trading',
      due: '2026-12-03',
      lines: 2,
      short_lines: 1,
      short: 15,
      covered_on: '2026-12-08',
      days_late: 5,
      unfilled: false,
    },
    {
      order_id: 'so-2',
      number: '',
      customer_name: '',
      due: '',
      lines: 1,
      short_lines: 1,
      short: 6,
      covered_on: '',
      days_late: 0,
      unfilled: true,
    },
  ],
  products: [
    product({}),
    product({
      product_id: 'p-salt',
      name: '',
      sku: '',
      available: 4,
      committed: 10,
      incoming: 0,
      overdue_incoming: 50,
      undated_incoming: 80,
      short: 6,
      unfilled: 6,
      shortfalls: [],
      timeline: [{ day: '2026-12-01', receipts: 0, demand: 10, balance: -6, promisable: 0 }],
    }),
    product({
      product_id: 'p-oil',
      name: 'Olive oil',
      sku: 'O-1',
      available: 500,
      committed: 20,
      incoming: 0,
      promisable_now: 480,
      short: 0,
      shortfalls: [],
      timeline: [{ day: '2026-12-01', receipts: 0, demand: 20, balance: 480, promisable: 480 }],
    }),
  ],
};

const state = vi.hoisted(() => ({ data: null as unknown, error: null as string | null }));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ data: state.data, loading: false, error: state.error, reload: vi.fn() }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
  ErpPanel: ({
    title,
    children,
    actions,
  }: {
    readonly title?: string;
    readonly children: ReactNode;
    readonly actions?: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));

import OrderPromisingPage from './OrderPromisingPage';

const show = () =>
  render(
    <MemoryRouter>
      <OrderPromisingPage />
    </MemoryRouter>,
  );

beforeEach(() => {
  state.data = promising;
  state.error = null;
});

afterEach(cleanup);

describe('OrderPromisingPage', () => {
  it('filters risks independently of products and opens a short product from its order', () => {
    show();
    const orders = within(screen.getByLabelText('Orders at risk, the earliest delivery day first'));
    const products = within(screen.getByLabelText('Products on open orders, those short first'));
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search orders at risk' }), {
      target: { value: 'nile' },
    });
    expect(orders.queryByText('Unnumbered order')).toBeNull();
    fireEvent.click(orders.getByRole('button', { name: 'Basmati rice' }));
    expect(screen.getByLabelText('Stock day by day')).toBeTruthy();
    fireEvent.keyDown(document.body, { key: 'Escape' });
    fireEvent.click(screen.getByRole('switch', { name: 'Short products only' }));
    expect(products.queryByText('Olive oil')).toBeNull();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search products on open orders' }), {
      target: { value: 'R-1' },
    });
    expect(products.getByText('Basmati rice')).toBeTruthy();
    expect(products.queryByText('Unnamed product')).toBeNull();
    fireEvent.click(screen.getByRole('switch', { name: 'Uncovered orders only' }));
    expect(orders.queryByText('SO-0001')).toBeNull();
  });

  it('checks a requested day against the promise timeline and keeps fractional shortfalls visible', () => {
    show();
    const table = within(screen.getByLabelText('Products on open orders, those short first'));
    fireEvent.click(table.getByText('Basmati rice'));
    fireEvent.change(screen.getByLabelText('How many does the customer want?'), {
      target: { value: '5.0001' },
    });
    const deadline = screen.getByLabelText('Requested delivery day');
    fireEvent.change(deadline, { target: { value: '2026-12-11' } });
    expect(screen.getByText(/Short by 0.0001/)).toBeTruthy();
    fireEvent.change(deadline, { target: { value: '2026-12-15' } });
    expect(screen.getByText(/requested quantity is available/)).toBeTruthy();
    expect(screen.getByRole('status').textContent).toContain('5.0001 can be promised');
  });

  it('withholds delivery answers when an incomplete or failed refresh cannot support them', () => {
    state.data = { ...promising, incomplete: true };
    const page = show();
    fireEvent.click(
      within(screen.getByLabelText('Products on open orders, those short first')).getByText(
        'Basmati rice',
      ),
    );
    expect(screen.getByLabelText('How many does the customer want?')).toHaveProperty(
      'disabled',
      true,
    );
    state.data = promising;
    state.error = 'Offline';
    page.rerender(
      <MemoryRouter>
        <OrderPromisingPage />
      </MemoryRouter>,
    );
    expect(screen.getByLabelText('Requested delivery day')).toHaveProperty('disabled', true);
    expect(screen.getByText(/current, complete stock check/)).toBeTruthy();
  });

  it('counts the open orders and what stands in their way', () => {
    show();
    const summary = within(screen.getByLabelText('Promising summary'));
    expect(summary.getByText('Orders at risk')).toBeTruthy();
    expect(summary.getByText('Of 9 open orders with products')).toBeTruthy();
    expect(summary.getByText('Units short')).toBeTruthy();
    expect(summary.getByText('Of 3 on open orders')).toBeTruthy();
  });

  it('lists the orders that will be late, and the ones nothing covers', () => {
    show();
    const table = within(screen.getByLabelText('Orders at risk, the earliest delivery day first'));
    expect(table.getByText('SO-0001').closest('a')?.getAttribute('href')).toContain('id=so-1');
    expect(table.getByText('Nile Trading')).toBeTruthy();
    expect(table.getByText('5 days late')).toBeTruthy();
    expect(table.getByText('1 of 2')).toBeTruthy();
    expect(table.getByText('Unnumbered order')).toBeTruthy();
    expect(table.getByText('No customer named')).toBeTruthy();
    expect(table.getByText('No delivery day')).toBeTruthy();
    expect(table.getByText('Nothing on order')).toBeTruthy();
  });

  it('lists each product with what is free to promise', () => {
    show();
    const table = within(screen.getByLabelText('Products on open orders, those short first'));
    expect(table.getByText('Basmati rice')).toBeTruthy();
    expect(table.getByText('Short until stock arrives')).toBeTruthy();
    expect(table.getByText('Short, nothing on order')).toBeTruthy();
    expect(table.getByText('Covered')).toBeTruthy();
    expect(table.getByText('Unnamed product')).toBeTruthy();
    expect(table.getByText('480')).toBeTruthy();
  });

  it('opens a product to its days, its short orders, and answers how many can be promised when', () => {
    show();
    fireEvent.click(
      within(screen.getByLabelText('Products on open orders, those short first')).getByText(
        'Basmati rice',
      ),
    );
    const days = within(screen.getByLabelText('Stock day by day'));
    expect(days.getAllByRole('row').length).toBeGreaterThanOrEqual(4);
    const short = within(screen.getByLabelText('Orders this product falls short on'));
    expect(short.getByText('SO-0001')).toBeTruthy();
    expect(short.getByText('15 of 25')).toBeTruthy();

    const input = screen.getByLabelText('How many does the customer want?');
    expect(screen.queryByRole('status')).toBeNull();
    fireEvent.change(input, { target: { value: '5' } });
    expect(screen.getByRole('status').textContent).toMatch(/^5 can be promised from /);
    fireEvent.change(input, { target: { value: '30' } });
    expect(screen.getByRole('status').textContent).toMatch(/^30 can be promised from /);
    fireEvent.change(input, { target: { value: '36' } });
    expect(screen.getByRole('status').textContent).toBe(
      '36 cannot be promised from what is in stock and on order.',
    );
    fireEvent.change(input, { target: { value: 'abc' } });
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('says what supply it does not count on', () => {
    show();
    fireEvent.click(screen.getByText('Unnamed product'));
    expect(screen.getByText(/^50 is on purchase orders past their expected day/)).toBeTruthy();
    expect(screen.getByText(/^80 is on purchase orders with no expected day/)).toBeTruthy();
    expect(screen.queryByLabelText('Orders this product falls short on')).toBeNull();
  });

  it('says when every order is covered, when the run was cut, and when it failed', () => {
    state.data = {
      ...promising,
      orders: [],
      products: [],
      summary: {
        open_orders: 0,
        orders_at_risk: 0,
        products: 0,
        products_short: 0,
        units_short: 0,
      },
    };
    const calm = show();
    expect(screen.getByText('Every open order can be filled on its day')).toBeTruthy();
    expect(screen.getByText('No open orders for products')).toBeTruthy();
    calm.unmount();

    state.data = { ...promising, incomplete: true, truncated: true };
    const cut = show();
    expect(screen.getByText(/more open orders than one run reads/)).toBeTruthy();
    expect(screen.getByText(/Showing what most needs a look\./)).toBeTruthy();
    cut.unmount();

    state.data = null;
    state.error = 'offline';
    show();
    expect(screen.getByText('Could not work out the promises')).toBeTruthy();
    expect(screen.queryByLabelText('Promising summary')).toBeNull();
  });
});
