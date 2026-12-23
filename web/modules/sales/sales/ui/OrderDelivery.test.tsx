// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { SalesDocumentView } from './SalesDocumentView';

const { call, denied, state } = vi.hoisted(() => ({
  call: vi.fn(),
  denied: new Set<string>(),
  state: { status: 'processing', toDeliver: 3 },
}));
const WAREHOUSE = { id: 'main', name: 'Main', is_active: true, is_default: true };

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: call,
  getEntity: (entity: string) =>
    Promise.resolve(
      entity === 'SalesOrder'
        ? {
            id: 'so-1',
            order_number: 'SO-1',
            customer_name: 'Acme',
            status: state.status,
            total: 50,
            items: [
              { product_id: 'desk', product_name: 'Desk', quantity: 10, delivered_quantity: 4 },
            ],
          }
        : WAREHOUSE,
    ),
  listEntities: () => Promise.resolve({ items: [], total: 0 }),
  fetchEntitiesById: (entity: string, ids: readonly string[]) =>
    Promise.resolve(entity === 'Product' ? ids.map((id) => ({ id })) : []),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCompany: () => ({ id: 'co-1', name: 'Linear' }),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      <header>{actions}</header>
      {children}
    </main>
  ),
}));
vi.mock('@erp/components/EntityAutomations', () => ({ RecordAutomationsButton: () => null }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

function Where() {
  const location = useLocation();
  return <output data-testid="where">{`${location.pathname}${location.search}`}</output>;
}

const show = () =>
  render(
    <MemoryRouter initialEntries={['/erp/sales/order?id=so-1']}>
      <SalesDocumentView kind="order" />
      <Where />
    </MemoryRouter>,
  );

beforeEach(() => {
  resetErpResourcesForTests();
  state.status = 'processing';
  state.toDeliver = 3;
  call.mockImplementation((name: string) =>
    Promise.resolve(
      name === 'getOrderDeposits'
        ? { currency: 'USD', deposits: [], asked: 0, left_to_pay: 50, can_take: true }
        : name === 'getSalesOrderFulfilment'
          ? {
              sales_order_id: 'so-1',
              status: state.status,
              warehouse_id: 'main',
              has_backorder: true,
              lines: [
                {
                  line: 0,
                  product_id: 'desk',
                  product_variant_id: '',
                  name: 'Desk',
                  ordered: 10,
                  delivered: 4,
                  shipped_with_invoices: 0,
                  invoiced: 0,
                  delivered_not_invoiced: 4,
                  picking: 3,
                  to_deliver: state.toDeliver,
                  stocked: true,
                  set_aside: 1,
                  available: 0,
                  waiting: 2,
                },
              ],
              deliveries: [
                { id: 'd-1', delivery_number: 'DN-000001', status: 'dispatched', quantity: 4 },
                { id: 'd-2', delivery_number: 'DN-000002', status: 'draft', quantity: 3 },
              ],
            }
          : { delivery_id: 'd-3', delivery_number: 'DN-000003', status: 'dispatched' },
    ),
  );
});
afterEach(() => {
  cleanup();
  denied.clear();
  vi.clearAllMocks();
});

describe('delivering a sales order from its page', () => {
  it('shows what is delivered, picked and waiting, and links each delivery', async () => {
    show();
    const goods = await screen.findByRole('list', { name: 'Goods on this order' });
    expect(goods.textContent).toContain(
      '4 delivered · 3 on a pick list · 3 to deliver · 2 waiting for stock',
    );
    expect(screen.getByText('Waiting for stock')).toBeTruthy();
    const deliveries = within(screen.getByRole('list', { name: 'Deliveries' }));
    expect(deliveries.getByRole('link', { name: 'DN-000001' }).getAttribute('href')).toBe(
      '/erp/sales/delivery?id=d-1',
    );
    expect(deliveries.getByText('Pick list')).toBeTruthy();
  });

  it('sends the goods and opens the delivery', async () => {
    show();
    fireEvent.click(await screen.findByRole('button', { name: 'Deliver' }));
    fireEvent.change(await screen.findByRole('textbox', { name: 'Quantity to deliver, Desk' }), {
      target: { value: '1' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Send now' }));
    await waitFor(() =>
      expect(screen.getByTestId('where').textContent).toBe('/erp/sales/delivery?id=d-3'),
    );
    expect(call).toHaveBeenCalledWith(
      'createSalesDelivery',
      expect.objectContaining({ lines: [{ line: 0, quantity: 1 }], dispatch_now: true }),
    );
  });

  it('offers nothing to deliver without the permission or once all of it is out', async () => {
    denied.add('salesdelivery:create');
    show();
    await screen.findByRole('list', { name: 'Goods on this order' });
    expect(screen.queryByRole('button', { name: 'Deliver' })).toBeNull();
    cleanup();

    denied.clear();
    resetErpResourcesForTests();
    state.toDeliver = 0;
    show();
    await screen.findByRole('list', { name: 'Goods on this order' });
    expect(screen.queryByRole('button', { name: 'Deliver' })).toBeNull();
    cleanup();

    resetErpResourcesForTests();
    call.mockClear();
    denied.add('salesdelivery:view');
    show();
    await screen.findByText('Summary');
    expect(call).not.toHaveBeenCalledWith(
      'getSalesOrderFulfilment',
      expect.anything(),
      expect.anything(),
    );
  });
});
