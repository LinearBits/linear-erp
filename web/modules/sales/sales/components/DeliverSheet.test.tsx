// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { DeliverSheet } from './DeliverSheet';

const { call } = vi.hoisted(() => ({ call: vi.fn() }));
const WAREHOUSE = { id: 'main', name: 'Main', is_active: true, is_default: true };

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: call,
  getEntity: () => Promise.resolve(WAREHOUSE),
  listEntities: () => Promise.resolve({ items: [WAREHOUSE], total: 1 }),
  fetchEntitiesById: (entity: string, ids: readonly string[]) =>
    Promise.resolve(
      entity === 'Product' ? ids.map((id) => ({ id, track_serial_numbers: id === 'phone' })) : [],
    ),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCompany: () => ({ id: 'co-1' }),
  useErpCurrency: () => 'USD',
}));

const line = (index: number, id: string, name: string, open: number, inStock: number) => ({
  line: index,
  product_id: id,
  product_variant_id: '',
  name,
  sku: '',
  unit_of_measure: '',
  ordered: open,
  delivered: 0,
  shipped_with_invoices: 0,
  invoiced: 0,
  delivered_not_invoiced: 0,
  picking: 0,
  to_deliver: open,
  stocked: true,
  set_aside: inStock,
  available: 0,
  waiting: open - inStock,
});
const saved = { delivery_id: 'd-1', delivery_number: 'DN-000001', status: 'draft' };

function setup(lines: readonly unknown[], result: unknown = saved) {
  call.mockImplementation((name: string) =>
    Promise.resolve(
      name === 'getSalesOrderFulfilment'
        ? {
            sales_order_id: 'so-1',
            status: 'confirmed',
            warehouse_id: 'main',
            lines,
            deliveries: [],
          }
        : name === 'getSellableTracking'
          ? {
              tracks_serials: true,
              tracks_batches: false,
              serials: [{ serial_number: 'P1' }, { serial_number: 'P2' }],
              serial_count: 2,
              batches: [],
            }
          : result,
    ),
  );
}

function show(props: Partial<Parameters<typeof DeliverSheet>[0]> = {}) {
  const onSaved = vi.fn();
  render(
    <MemoryRouter>
      <DeliverSheet
        orderId="so-1"
        subtitle="SO-1 · Acme"
        canSend
        onClose={vi.fn()}
        onSaved={onSaved}
        {...props}
      />
    </MemoryRouter>,
  );
  return onSaved;
}

const typeInto = (name: string, value: string) =>
  fireEvent.change(screen.getByRole('textbox', { name }), { target: { value } });
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

beforeEach(() => {
  resetErpResourcesForTests();
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('DeliverSheet', () => {
  it('keeps part of an order as a pick list', async () => {
    setup([line(0, 'desk', 'Desk', 10, 4)]);
    const onSaved = show();
    const quantity = await screen.findByRole('textbox', { name: 'Quantity to deliver, Desk' });
    // It starts with what is in stock, not with the whole order.
    expect((quantity as HTMLInputElement).value).toBe('4');
    fireEvent.change(quantity, { target: { value: '11' } });
    press('Save pick list');
    expect(await screen.findByText('Only 10 left to deliver.')).toBeTruthy();
    fireEvent.change(quantity, { target: { value: '3' } });
    fireEvent.click(screen.getByRole('button', { name: /Next: Shipping & Notes/ }));
    typeInto('Carrier', 'DHL');
    typeInto('Tracking number', ' 77 ');
    press('Save pick list');
    await waitFor(() => expect(onSaved).toHaveBeenCalledWith(saved));
    expect(call).toHaveBeenLastCalledWith('createSalesDelivery', {
      id: expect.stringMatching(/^[0-9a-f-]{36}$/),
      sales_order_id: 'so-1',
      warehouse_id: 'main',
      lines: [{ line: 0, quantity: 3 }],
      carrier: 'DHL',
      tracking_number: '77',
      notes: '',
      dispatch_now: false,
    });
  });

  it('asks for serial numbers before the goods are sent, and sends a retry under the same id', async () => {
    setup([line(0, 'phone', 'Phone', 1, 2)], { ...saved, status: 'dispatched' });
    const onSaved = show();
    await screen.findByRole('checkbox', { name: 'P2' });
    press('Send now');
    expect(await screen.findByText('Choose 1 serial number; 0 chosen.')).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith('createSalesDelivery', expect.anything());

    fireEvent.click(screen.getByRole('checkbox', { name: 'P2' }));
    const working = call.getMockImplementation();
    call.mockImplementation((name: string) =>
      name === 'createSalesDelivery' ? Promise.reject(new Error('Offline')) : working?.(name),
    );
    press('Send now');
    expect(await screen.findByText('Offline')).toBeTruthy();
    call.mockImplementation((name: string) => working?.(name));
    press('Send now');
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    const sent = call.mock.calls
      .filter(([name]) => name === 'createSalesDelivery')
      .map(([, input]) => input as Record<string, unknown>);
    expect(sent).toHaveLength(2);
    expect(sent[1]).toEqual(sent[0]);
    expect(sent[0]).toMatchObject({
      dispatch_now: true,
      lines: [{ line: 0, quantity: 1, serial_numbers: ['P2'] }],
    });
  });

  it('saves a pick list whose serial numbers are chosen later', async () => {
    setup([line(0, 'phone', 'Phone', 1, 2)]);
    const onSaved = show({ canSend: false });
    await screen.findByRole('checkbox', { name: 'P2' });
    expect(screen.queryByRole('button', { name: 'Send now' })).toBeNull();
    press('Save pick list');
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    expect(call).toHaveBeenLastCalledWith(
      'createSalesDelivery',
      expect.objectContaining({ lines: [{ line: 0, quantity: 1 }], dispatch_now: false }),
    );
  });

  it('changes a pick list and sends it', async () => {
    setup([{ ...line(0, 'desk', 'Desk', 6, 9), picking: 4 }]);
    const onSaved = show({
      delivery: {
        id: 'd-1',
        status: 'draft',
        warehouse_id: 'main',
        ship_to: 'Dock 4',
        items: [{ sales_order_line: 0, product_id: 'desk', product_name: 'Desk', quantity: 4 }],
      },
    });
    const quantity = await screen.findByRole('textbox', { name: 'Quantity to deliver, Desk' });
    expect((quantity as HTMLInputElement).value).toBe('4');
    fireEvent.change(quantity, { target: { value: '9' } });
    press('Send now');
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    expect(call).toHaveBeenCalledWith(
      'updateSalesDelivery',
      expect.objectContaining({
        delivery_id: 'd-1',
        ship_to: 'Dock 4',
        lines: [{ line: 0, quantity: 9 }],
      }),
    );
    expect(call).toHaveBeenLastCalledWith('dispatchSalesDelivery', { delivery_id: 'd-1' });
  });

  it('changes only the address and carrier of a sent delivery', async () => {
    setup([]);
    const onSaved = show({
      delivery: {
        id: 'd-1',
        status: 'dispatched',
        warehouse_id: 'main',
        carrier: 'DHL',
        items: [],
      },
    });
    expect(screen.queryByText('Quantity')).toBeNull();
    typeInto('Tracking number', '99');
    press('Save');
    await waitFor(() => expect(onSaved).toHaveBeenCalled());
    expect(call.mock.calls).toEqual([
      [
        'updateSalesDelivery',
        { delivery_id: 'd-1', ship_to: '', carrier: 'DHL', tracking_number: '99', notes: '' },
      ],
    ]);
  });

  it('says so when nothing is left to deliver', async () => {
    setup([line(0, 'desk', 'Desk', 0, 0)]);
    show();
    expect(
      await screen.findByText('Everything on this order is delivered or already on a pick list.'),
    ).toBeTruthy();
    expect(
      (screen.getByRole('button', { name: 'Save pick list' }) as HTMLButtonElement).disabled,
    ).toBe(true);
  });
});
