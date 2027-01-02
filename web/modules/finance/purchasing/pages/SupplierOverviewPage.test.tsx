/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import SupplierOverviewPage from './SupplierOverviewPage';

const mocks = vi.hoisted(() => ({
  reloadOrders: vi.fn(),
  orders: { data: undefined as unknown, error: null as string | null },
  keys: [] as string[],
  credit: undefined as unknown,
  creditError: null as string | null,
  reloadCredit: vi.fn(),
  denied: [] as string[],
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const base = { error: null, loading: false, reload: vi.fn(), updatedAt: null };
    if (key === null) return { ...base, data: undefined, loading: false };
    mocks.keys.push(key);
    if (key.startsWith('entity:Vendor:detail:'))
      return {
        ...base,
        data: {
          id: 's1',
          name: 'Acme Supplies',
          status: 'active',
          tax_id: '444-555',
          address: '9 Factory Road',
          city: 'Giza',
          tax_treatment: 'not_registered',
          iban: 'EG380019000500000000263180002',
        },
      };
    if (key.startsWith('entity:PurchaseOrder:supplier:'))
      return { ...base, ...mocks.orders, reload: mocks.reloadOrders };
    if (key.startsWith('finance:open-items:')) return { ...base, data: { items: [], total: 0 } };
    if (key.startsWith('finance:refundable-credit:payable:'))
      return { ...base, data: mocks.credit, error: mocks.creditError, reload: mocks.reloadCredit };
    return { ...base, data: { items: [], total: 0 } };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (permission: string) => !mocks.denied.includes(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));

function renderPage() {
  render(
    <MemoryRouter initialEntries={['/erp/purchasing/suppliers/s1']}>
      <Routes>
        <Route path="/erp/purchasing/suppliers/:id" element={<SupplierOverviewPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  mocks.orders.data = undefined;
  mocks.orders.error = null;
  mocks.keys.length = 0;
  mocks.credit = undefined;
  mocks.creditError = null;
  mocks.denied = [];
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('SupplierOverviewPage', () => {
  it('keeps the supplier balance available without reading orders for a vendor-only role', () => {
    mocks.denied = ['purchaseorder:view'];
    renderPage();
    expect(mocks.keys.some((key) => key.startsWith('entity:PurchaseOrder:'))).toBe(false);
    expect(screen.queryByText('Purchase orders')).toBeNull();
    expect(screen.queryByText('Open orders')).toBeNull();
    expect(screen.getByText('You owe')).toBeTruthy();
  });

  it('shows orders without receiving actions when the viewer lacks receive permission', () => {
    mocks.denied = ['purchaseorder:receive'];
    mocks.orders.data = {
      items: [{ id: 'po-1', order_number: 'PO-1', status: 'sent', total: 40 }],
      total: 250,
    };
    renderPage();
    expect(screen.getByText('PO-1')).toBeTruthy();
    expect(screen.getByText(/Latest 1 of 250/)).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Receive PO-1' })).toBeNull();
  });

  it('raises one alert for failed orders and keeps the panels that need them quiet', () => {
    mocks.orders.error = 'Server unavailable';
    renderPage();
    const alerts = screen.getAllByRole('alert');
    expect(alerts).toHaveLength(1);
    expect(alerts[0]?.textContent).toContain("Could not load this supplier's orders.");
    expect(alerts[0]?.textContent).toContain('Server unavailable');
    const statuses = screen.getAllByRole('status').map((s) => s.textContent ?? '');
    expect(statuses.some((t) => t.includes('Could not load their orders.'))).toBe(true);
    expect(statuses.some((t) => t.includes('Could not load deliveries.'))).toBe(true);
    expect(screen.queryByRole('table')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reloadOrders).toHaveBeenCalledOnce();
  });

  it('lists the orders once they load', () => {
    mocks.orders.data = {
      items: [{ id: 'po-1', order_number: 'PO-1', status: 'sent', total: 40, currency: 'USD' }],
      total: 1,
    };
    renderPage();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByRole('table', { name: 'Purchase orders from Acme Supplies' })).toBeTruthy();
  });

  it('reads the deliveries again when the hundred newest orders change', () => {
    const newest = (first: number) => ({
      items: Array.from({ length: 100 }, (_, i) => ({ id: `po-${first + i}`, status: 'sent' })),
      total: 101,
    });
    const deliveriesKey = () =>
      mocks.keys.filter((key) => key.startsWith('entity:GoodsReceipt:supplier:')).pop();
    mocks.orders.data = newest(0);
    renderPage();
    const before = deliveriesKey();
    cleanup();
    mocks.orders.data = newest(1);
    renderPage();
    expect(before).toBeTruthy();
    expect(deliveriesKey()).not.toBe(before);
  });

  it('puts the account sections straight in the inspector, the first one after its header', () => {
    renderPage();
    const aside = screen.getByRole('complementary', { name: 'Account and terms' });
    const sections = aside.querySelectorAll(':scope > .erp-section--flush');
    expect(sections).toHaveLength(4);
    const first = aside.querySelector(':scope > header + .erp-section--flush');
    expect(first?.textContent).toContain('Open bills and credits');
    expect(sections[1]?.textContent).toContain('Contracts');
  });

  it('shows the credit preview limit and retries without offering a stale balance', () => {
    mocks.credit = { currencies: [{ currency: 'USD', available: 75, sources: [] }] };
    mocks.creditError = 'Refunds support up to 10000 open payments per customer or supplier.';
    renderPage();
    expect(screen.getByRole('alert').textContent).toContain(mocks.creditError);
    expect(screen.queryByRole('button', { name: 'Refund credit' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reloadCredit).toHaveBeenCalledOnce();
  });

  it('offers "Refund credit" on the open bills while the supplier owes money back', () => {
    renderPage();
    expect(screen.queryByRole('button', { name: 'Refund credit' })).toBeNull();
    cleanup();
    mocks.credit = { currencies: [{ currency: 'USD', available: 75, sources: [] }] };
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Refund credit' }));
    expect(screen.getByText(/The supplier owes back \$75\.00/)).toBeTruthy();
    expect(screen.getByLabelText(/^Paid into/)).toBeTruthy();
  });

  it('shows the tax number and address to everyone, and the bank only with the right', () => {
    renderPage();
    const text = () => document.body.textContent ?? '';
    expect(text()).toContain('444-555');
    expect(text()).toContain('9 Factory Road, Giza');
    expect(text()).toContain('Not registered for tax');
    expect(text()).toContain('EG38 0019 0005');
    cleanup();
    mocks.denied = ['vendorbank:view'];
    renderPage();
    expect(text()).toContain('444-555');
    expect(text()).not.toContain('EG38');
    expect(text()).not.toContain('Bank details');
  });
});
