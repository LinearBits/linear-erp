/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import QuickReceivePage from './QuickReceivePage';
import ReceiveOrderPage from './ReceiveOrderPage';
import { OrderLines } from './ReceiveOrderLines';

const api = vi.hoisted(() => ({
  listEntities: vi.fn(),
  getEntity: vi.fn(),
  fetchEntitiesById: vi.fn(),
  callErpFunction: vi.fn(),
}));
vi.mock('@erp-platform/api/client', () => api);
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCompanyId: () => 'receiving-company',
  useErpCompany: () => ({ currency: 'USD', timezone: 'UTC' }),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    entity,
    onChange,
    value,
  }: {
    entity: string;
    onChange: (id: string) => void;
    value: string;
  }) => <input aria-label={entity} value={value} onChange={(e) => onChange(e.target.value)} />,
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it.each([
  ['received', 'Choose another order'],
  ['partially_received', 'Receive more on this order'],
])(
  'offers the correct next step for a %s order before the order refreshes',
  async (status, label) => {
    const order = { id: 'po-' + status, order_number: 'PO-1', currency: 'USD', status: 'sent' };
    const product = { id: 'goods-' + status, name: 'Paper', cost_price: 25 };
    api.listEntities.mockImplementation(async (entity: string) => ({
      hasMore: false,
      total: 1,
      items:
        entity === 'PurchaseOrder'
          ? [order]
          : [
              {
                id: 'line',
                product_id: product.id,
                quantity: 1,
                received_quantity: 0,
                unit_price: 25,
              },
            ],
    }));
    api.fetchEntitiesById.mockImplementation(async (entity: string) =>
      entity === 'Product' ? [product] : [],
    );
    api.callErpFunction.mockImplementation(async (name: string) =>
      name === 'getItemUnits'
        ? { items: [] }
        : { receipt_number: 'R-1', purchase_order_status: status },
    );
    render(
      <MemoryRouter initialEntries={['/erp/inventory/receive?order=' + order.id]}>
        <ReceiveOrderPage />
      </MemoryRouter>,
    );
    const submit = await screen.findByRole('button', { name: 'Receive goods' });
    await waitFor(() => expect(submit).toHaveProperty('disabled', false));
    fireEvent.click(submit);
    fireEvent.click(await screen.findByRole('button', { name: label }));
    const picker = screen.getByRole('combobox', { name: /Purchase order/ });
    expect(picker).toHaveProperty('value', status === 'received' ? '' : order.id);
    await waitFor(() => expect(document.activeElement).toBe(picker));
  },
);

it.each(['purchase order', 'quick receipt'])(
  'waits for serial tracking before posting a %s',
  async (kind) => {
    const product = 'tracking-' + kind.replace(' ', '-');
    const facts = [{ id: product, name: 'Scanner', track_serial_numbers: true, cost_price: 25 }];
    let resolve!: (records: typeof facts) => void;
    const pending = new Promise<typeof facts>((done) => {
      resolve = done;
    });
    api.fetchEntitiesById.mockImplementation((entity: string) =>
      entity === 'Product' ? pending : Promise.resolve([]),
    );
    api.getEntity.mockResolvedValue(facts[0]);
    api.listEntities.mockImplementation(async (entity: string) => ({
      hasMore: false,
      total: entity === 'PurchaseOrderItem' ? 1 : 0,
      items:
        entity === 'PurchaseOrderItem'
          ? [{ id: 'line', product_id: product, quantity: 1, received_quantity: 0, unit_price: 25 }]
          : [],
    }));
    api.callErpFunction.mockImplementation(async (name: string) =>
      name === 'getItemUnits' ? { items: [] } : { receipt_id: 'receipt', receipt_number: 'R-1' },
    );
    const postings = () =>
      api.callErpFunction.mock.calls.filter(([name]) => name !== 'getItemUnits');
    const order = kind === 'purchase order';
    render(
      <MemoryRouter>
        {order ? (
          <OrderLines
            order={{ id: 'placed-order', currency: 'USD' }}
            onDirtyChange={vi.fn()}
            onDone={vi.fn()}
          />
        ) : (
          <QuickReceivePage />
        )}
      </MemoryRouter>,
    );
    if (!order) {
      fireEvent.change(screen.getByRole('textbox', { name: 'Vendor' }), {
        target: { value: 'supplier' },
      });
      fireEvent.click(screen.getByRole('button', { name: 'Next: Items' }));
      fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
        target: { value: product },
      });
    }
    const submit = await screen.findByRole('button', { name: 'Receive goods' });
    await screen.findByText('Checking serial and batch requirements…');
    expect(submit).toHaveProperty('disabled', true);
    fireEvent.click(submit);
    expect(postings()).toEqual([]);
    await act(async () => resolve(facts));
    const serial = await screen.findByRole('textbox', { name: /serial numbers/i });
    fireEvent.change(serial, { target: { value: 'QA-SERIAL-1' } });
    if (!order)
      fireEvent.change(screen.getByRole('spinbutton', { name: /unit cost/i }), {
        target: { value: '25' },
      });
    expect(submit).toHaveProperty('disabled', false);
    fireEvent.click(submit);
    await waitFor(() => expect(postings()).toHaveLength(1));
    expect(postings()[0]).toEqual([
      order ? 'receivePurchaseOrder' : 'quickReceive',
      expect.objectContaining({
        lines: [expect.objectContaining({ quantity: 1, serial_numbers: ['QA-SERIAL-1'] })],
      }),
    ]);
  },
);
