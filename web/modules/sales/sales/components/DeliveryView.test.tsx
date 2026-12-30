// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { DeliveryView } from './DeliveryView';

const { call, delivery, denied, printElement, push } = vi.hoisted(() => ({
  call: vi.fn(),
  delivery: { data: {} as Record<string, unknown> | null },
  denied: new Set<string>(),
  printElement: vi.fn(),
  push: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: call,
  getEntity: (entity: string) =>
    entity === 'SalesDelivery'
      ? delivery.data
        ? Promise.resolve(delivery.data)
        : Promise.reject(new Error('Not found'))
      : Promise.resolve({ id: 'co-1', name: 'Linear' }),
  listEntities: () => Promise.resolve({ items: [], total: 0 }),
  fetchEntitiesById: (entity: string, ids: readonly string[]) =>
    Promise.resolve(entity === 'Warehouse' ? ids.map((id) => ({ id, name: 'Main dock' })) : []),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ status: 'ready' }),
  useErpBootstrap: () => ({ data: {} }),
  erpPermissionGate: () => 'all',
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCompany: () => ({ id: 'co-1', name: 'Linear' }),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      <header>{actions}</header>
      {children}
    </main>
  ),
}));
vi.mock('@erp/components/RecordAutomationBar', () => ({ RecordAutomationBar: () => null }));
vi.mock('@erp/components/printFrame', () => ({ printElement }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push }),
}));

const DRAFT = {
  id: 'd-1',
  delivery_number: 'DN-000001',
  status: 'draft',
  sales_order_id: 'so-1',
  order_number: 'SO-1',
  customer_name: 'Acme',
  warehouse_id: 'main',
  ship_to: '4 River Road',
  carrier: 'DHL',
  tracking_number: '77',
  created_at: '2026-12-22T09:00:00Z',
  items: [
    {
      sales_order_line: 0,
      product_id: 'desk',
      product_name: 'Desk',
      sku: 'D1',
      quantity: 2,
      unit_price: 451,
    },
  ],
};

const show = (query = '?id=d-1') =>
  render(
    <MemoryRouter initialEntries={[`/erp/sales/delivery${query}`]}>
      <DeliveryView />
    </MemoryRouter>,
  );
const press = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

beforeEach(() => {
  resetErpResourcesForTests();
  call.mockReset();
  call.mockResolvedValue({ delivery_id: 'd-1', status: 'dispatched' });
});
afterEach(() => {
  cleanup();
  denied.clear();
  vi.clearAllMocks();
});

describe('DeliveryView', () => {
  it('opens a linked delivery note directly and offers its number to copy', async () => {
    delivery.data = DRAFT;
    show('?id=d-1&paper=delivery-note');
    const paper = await screen.findByRole('region', { name: 'Print preview' });
    expect(within(paper).getByText('Signature')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Copy delivery number' })).toBeTruthy();
  });

  it('refreshes the bundle parts when the pick list is refreshed', async () => {
    delivery.data = DRAFT;
    show();
    await waitFor(() =>
      expect(call.mock.calls.filter(([name]) => name === 'getSalesDeliveryParts')).toHaveLength(1),
    );
    press('Refresh');
    await waitFor(() =>
      expect(call.mock.calls.filter(([name]) => name === 'getSalesDeliveryParts')).toHaveLength(2),
    );
  });
  it('prints a pick list, then a delivery note, without prices', async () => {
    delivery.data = DRAFT;
    show();
    const paper = await screen.findByRole('region', { name: 'Print preview' });
    expect(within(paper).getByText('Pick list')).toBeTruthy();
    expect(within(paper).getByText('Desk')).toBeTruthy();
    expect(within(paper).getByText('Checked by')).toBeTruthy();
    expect(await within(paper).findByText('Main dock')).toBeTruthy();
    expect(paper.textContent).not.toContain('451');
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Print pick list' })).toHaveProperty(
        'disabled',
        false,
      ),
    );
    press('Print pick list');
    expect(printElement).toHaveBeenLastCalledWith(expect.anything(), 'Pick list DN-000001');

    press('Delivery note');
    expect(within(paper).getByText('Signature')).toBeTruthy();
    expect(within(paper).getByText('77')).toBeTruthy();
    expect(paper.textContent).toContain('4 River Road');
    // It has not been sent, and says so.
    expect(within(paper).getByText('Draft')).toBeTruthy();
    press('Print delivery note');
    expect(printElement).toHaveBeenLastCalledWith(expect.anything(), 'Delivery note DN-000001');
  });

  it('names the parts of a bundle on the pick list only', async () => {
    delivery.data = DRAFT;
    const top = { line: 0, product_id: 'top', product_variant_id: '', name: 'Desk top', sku: 'T1' };
    const parts = [
      { ...top, quantity: 2 },
      { ...top, product_id: 'leg', name: 'Leg', sku: '', quantity: 8 },
      { ...top, line: 4, product_id: 'lamp', name: 'Lamp', quantity: 1 },
    ];
    call.mockImplementation(async (name: string) =>
      name === 'getSalesDeliveryParts' ? { parts } : { delivery_id: 'd-1' },
    );
    show();
    const paper = await screen.findByRole('region', { name: 'Print preview' });
    const leg = (await within(paper).findByText('Leg')).closest('tr');
    expect(leg?.textContent).toContain('8');
    expect(within(paper).getByText('Desk top').textContent).toContain('T1');
    // Of no line on it.
    expect(within(paper).queryByText('Lamp')).toBeNull();
    press('Delivery note');
    expect(within(paper).queryByText('Leg')).toBeNull();
    expect(within(paper).getByText('Desk')).toBeTruthy();
  });

  it('prints the pick list without the parts it could not read, and says so', async () => {
    delivery.data = DRAFT;
    call.mockImplementation(async (name: string) => {
      if (name === 'getSalesDeliveryParts') throw new Error('no answer');
      return {};
    });
    show();
    expect(await screen.findByText(/parts of its bundles could not be read/)).toBeTruthy();
    press('Print pick list');
    expect(printElement).toHaveBeenCalled();
  });

  it('sends a pick list once it is confirmed', async () => {
    delivery.data = DRAFT;
    show();
    await screen.findByRole('region', { name: 'Print preview' });
    press('Mark sent');
    const dialog = await screen.findByRole('alertdialog');
    expect(call).not.toHaveBeenCalledWith('dispatchSalesDelivery', expect.anything());
    fireEvent.click(within(dialog).getByRole('button', { name: 'Mark sent' }));
    await waitFor(() =>
      expect(call).toHaveBeenCalledWith('dispatchSalesDelivery', { delivery_id: 'd-1' }),
    );
    await waitFor(() => expect(push).toHaveBeenCalledWith('Delivery sent', 'success'));
  });

  it('records who received it, and asks why it is cancelled', async () => {
    delivery.data = { ...DRAFT, status: 'dispatched', dispatched_at: '2026-12-22T10:00:00Z' };
    show();
    await screen.findByRole('region', { name: 'Print preview' });
    press('Mark received');
    fireEvent.change(await screen.findByRole('textbox', { name: 'Received by' }), {
      target: { value: 'Mona' },
    });
    fireEvent.click(
      within(screen.getByRole('dialog')).getByRole('button', { name: 'Mark received' }),
    );
    await waitFor(() =>
      expect(call).toHaveBeenCalledWith('confirmSalesDelivery', {
        delivery_id: 'd-1',
        received_by: 'Mona',
      }),
    );
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());

    call.mockRejectedValueOnce(new Error('invoice INV-1 bills the goods of this delivery'));
    press('Cancel delivery');
    const reason = await screen.findByRole('textbox', { name: 'Why is it cancelled?' });
    fireEvent.change(reason, { target: { value: 'Wrong address' } });
    const sheet = within(screen.getByRole('dialog'));
    fireEvent.click(sheet.getByRole('button', { name: 'Cancel delivery' }));
    expect(await sheet.findByText(/INV-1 bills the goods/)).toBeTruthy();
    expect(call).toHaveBeenLastCalledWith('cancelSalesDelivery', {
      delivery_id: 'd-1',
      reason: 'Wrong address',
    });
  });

  it('offers no step without the permission and says when it cannot load', async () => {
    delivery.data = DRAFT;
    denied.add('salesdelivery:edit');
    show();
    await screen.findByRole('region', { name: 'Print preview' });
    for (const name of ['Edit', 'Mark sent', 'Cancel'])
      expect(screen.queryByRole('button', { name })).toBeNull();
    cleanup();
    resetErpResourcesForTests();
    delivery.data = null;
    show();
    expect(await screen.findByText('Could not load this delivery.')).toBeTruthy();
  });
});
