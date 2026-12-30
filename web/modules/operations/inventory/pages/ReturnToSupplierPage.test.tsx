/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { receiptsSurface } from '../lib/surfaces';
import ReturnToSupplierPage from './ReturnToSupplierPage';

const api = vi.hoisted(() => ({
  getEntity: vi.fn(),
  fetchEntitiesById: vi.fn(),
  callErpFunction: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp-platform/api/client', () => api);
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCompany: () => ({ currency: 'USD', timezone: 'UTC' }),
  useErpCan: () => () => true,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { title: ReactNode; children: ReactNode }) => (
    <main>
      <h1>{title}</h1>
      {children}
    </main>
  ),
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function receipt(id: string, overrides: Record<string, unknown> = {}) {
  return {
    id,
    receipt_number: 'GR-7',
    status: 'received',
    purchase_order_id: 'po-1',
    po_number: 'PO-3',
    supplier_name: 'Acme Supply',
    warehouse_name: 'Main',
    receipt_date: '2025-01-15',
    currency: 'USD',
    items: [
      {
        po_line_id: 'pl-1',
        product_id: 'bolt',
        product_name: 'Bolt',
        warehouse_id: 'w1',
        quantity: 10,
        unit_cost: 2,
        returned_quantity: 4,
      },
      {
        po_line_id: 'pl-2',
        product_id: 'scanner',
        product_name: 'Scanner',
        warehouse_id: 'w1',
        quantity: 3,
        unit_cost: 25,
        returned_quantity: 1,
        serial_numbers: ['S-1', 'S-2', 'S-3'],
      },
    ],
    raw_payload: {
      supplier_returns: [
        {
          id: 'earlier',
          date: '2025-01-16',
          value: 25,
          replace: true,
          reason: 'Cracked case',
          credit_note_id: 'cn-0',
          lines: [{ line: 1, quantity: 1, value: 25, serial_numbers: ['S-1'] }],
        },
      ],
    },
    ...overrides,
  };
}

function open(id: string, record: Record<string, unknown> = receipt(id)) {
  api.getEntity.mockResolvedValue(record);
  api.fetchEntitiesById.mockResolvedValue([]);
  render(
    <MemoryRouter initialEntries={[`/erp/inventory/return-to-supplier?receipt=${id}`]}>
      <ReturnToSupplierPage />
    </MemoryRouter>,
  );
}

const quantityFor = (item: string) =>
  screen.findByRole('spinbutton', { name: `${item}: quantity to send back` });
const submit = () => fireEvent.click(screen.getByRole('button', { name: 'Send back to supplier' }));

describe('ReturnToSupplierPage', () => {
  it('blocks a partial submission when a refresh removes one selected line', async () => {
    const id = 'gr-refreshed';
    open(id);
    fireEvent.change(await quantityFor('Bolt'), { target: { value: '2' } });
    fireEvent.click(screen.getByRole('checkbox', { name: 'S-3' }));
    const original = receipt(id);
    api.getEntity.mockResolvedValue({
      ...original,
      items: [{ ...original.items[0], returned_quantity: 10 }, original.items[1]],
    });
    await act(async () => invalidateErpResources('entity:GoodsReceipt:return:gr-refreshed'));
    expect(await screen.findByText(/A selected line is no longer available/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Send back to supplier' })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.submit(screen.getByRole('checkbox', { name: 'S-3' }).closest('form')!);
    expect(api.callErpFunction).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Clear selection' }));
    expect(screen.queryByText(/A selected line is no longer available/)).toBeNull();
    expect(screen.getByRole('button', { name: 'Send back to supplier' })).toHaveProperty(
      'disabled',
      false,
    );
  });

  it('fills only what is still held, including remaining serials, and clears the selection', async () => {
    open('gr-remaining');
    const bolt = await quantityFor('Bolt');
    fireEvent.click(screen.getByRole('button', { name: /Use all held for Bolt/ }));
    fireEvent.click(screen.getByRole('button', { name: /Use all held for Scanner/ }));
    expect(bolt).toHaveProperty('value', '6');
    expect(screen.getByRole('checkbox', { name: 'S-2' })).toHaveProperty('checked', true);
    expect(screen.getByRole('checkbox', { name: 'S-3' })).toHaveProperty('checked', true);
    expect(screen.getByText('2 of 2 lines selected')).toBeTruthy();
    expect(screen.getByText('$62.00')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear selection' }));
    expect(bolt).toHaveProperty('value', '');
    expect(screen.getByRole('checkbox', { name: 'S-2' })).toHaveProperty('checked', false);
    expect(screen.getByText('0 of 2 lines selected')).toBeTruthy();
  });

  it('lists what is still held and posts the picked lines and serials', async () => {
    open('gr-post');
    fireEvent.change(await quantityFor('Bolt'), { target: { value: '2' } });
    expect(screen.queryByRole('checkbox', { name: 'S-1' })).toBeNull();
    fireEvent.click(screen.getByRole('checkbox', { name: 'S-3' }));
    fireEvent.click(screen.getByRole('checkbox', { name: /will send them again/ }));
    fireEvent.change(screen.getByRole('textbox', { name: 'Reason' }), {
      target: { value: 'Damaged' },
    });
    const earlier = screen.getByRole('list', { name: 'Earlier returns' });
    expect(within(earlier).getByText('1 × Scanner')).toBeTruthy();
    expect(within(earlier).getByText('Credit note raised')).toBeTruthy();
    api.callErpFunction.mockResolvedValue({
      return_id: 'x',
      receipt_number: 'GR-7',
      value: 29,
      bill_id: 'bill-1',
      purchase_order_status: 'partially_received',
    });
    submit();
    await screen.findByText(/went back to the supplier/);
    expect(api.callErpFunction).toHaveBeenCalledWith('returnToSupplier', {
      receipt_id: 'gr-post',
      return_id: expect.any(String),
      replace: true,
      reason: 'Damaged',
      lines: [
        { line: 0, po_line_id: 'pl-1', quantity: 2 },
        { line: 1, po_line_id: 'pl-2', quantity: 1, serial_numbers: ['S-3'] },
      ],
    });
    expect(screen.getByText(/taken off the receipt’s draft bill/)).toBeTruthy();
    expect(screen.getByText(/The order is now partially received/)).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Open the bill' }).getAttribute('href')).toBe(
      '/erp/finance/bills?record=bill-1',
    );
    await waitFor(() => expect(api.getEntity).toHaveBeenCalledTimes(2));
  });

  it('retries with the same return id after a failure', async () => {
    open('gr-retry');
    fireEvent.change(await quantityFor('Bolt'), { target: { value: '1' } });
    api.callErpFunction.mockRejectedValueOnce(new Error('The connection dropped.'));
    submit();
    await screen.findByText('The connection dropped.');
    api.callErpFunction.mockResolvedValueOnce({ value: 2, credit_note_id: 'cn-1' });
    submit();
    await screen.findByText(/a draft credit note was raised/);
    const [first, second] = api.callErpFunction.mock.calls.map(
      (call) => (call[1] as { return_id: string }).return_id,
    );
    expect(first).toBe(second);
    expect(screen.getByRole('link', { name: 'Open the credit note' })).toBeTruthy();
  });

  it('refuses more than a line still holds, or nothing at all', async () => {
    open('gr-invalid');
    const bolt = await quantityFor('Bolt');
    submit();
    expect(await screen.findByText('Enter how much of at least one line goes back.')).toBeTruthy();
    fireEvent.change(bolt, { target: { value: '7' } });
    submit();
    expect(await screen.findByText('Only 6 is still held from this line.')).toBeTruthy();
    expect(bolt.getAttribute('aria-invalid')).toBe('true');
    expect(api.callErpFunction).not.toHaveBeenCalled();
  });

  it('names lines by product on a receipt without an order', async () => {
    open(
      'gr-quick',
      receipt('gr-quick', {
        purchase_order_id: '',
        po_number: '',
        raw_payload: {},
        items: [
          {
            product_id: 'tea',
            variant_id: 'green',
            product_name: 'Tea',
            warehouse_id: 'w1',
            quantity: 5,
            unit_cost: 1,
          },
        ],
      }),
    );
    fireEvent.change(await quantityFor('Tea'), { target: { value: '1.5' } });
    expect(screen.queryByRole('checkbox', { name: /will send them again/ })).toBeNull();
    expect(screen.queryByRole('list', { name: 'Earlier returns' })).toBeNull();
    api.callErpFunction.mockResolvedValue({ value: 1.5 });
    submit();
    await screen.findByText(/No supplier bill needed changing/);
    expect(api.callErpFunction.mock.calls[0]?.[1]).toMatchObject({
      lines: [{ line: 0, product_id: 'tea', variant_id: 'green', quantity: 1.5 }],
    });
    expect(api.callErpFunction.mock.calls[0]?.[1]).not.toHaveProperty('replace');
  });

  it('only returns from a posted receipt', async () => {
    open('gr-draft', receipt('gr-draft', { status: 'draft' }));
    expect(await screen.findByText('Only posted receipts can be returned')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Send back to supplier' })).toBeNull();
  });

  it('asks for a receipt when none is named', () => {
    render(
      <MemoryRouter initialEntries={['/erp/inventory/return-to-supplier']}>
        <ReturnToSupplierPage />
      </MemoryRouter>,
    );
    expect(screen.getByText('Choose a goods receipt to return from')).toBeTruthy();
    expect(api.getEntity).not.toHaveBeenCalled();
  });
});

describe('the goods receipt action', () => {
  it('opens the return page for a posted receipt', () => {
    const action = receiptsSurface.actions?.find((a) => a.id === 'return-to-supplier');
    expect(action).toMatchObject({ from: ['received'], permission: 'purchaseorder:receive' });
    const popped = vi.fn();
    window.addEventListener('popstate', popped);
    void action?.run({ id: 'gr 9' }, {});
    window.removeEventListener('popstate', popped);
    expect(`${window.location.pathname}${window.location.search}`).toBe(
      '/erp/inventory/return-to-supplier?receipt=gr%209',
    );
    expect(popped).toHaveBeenCalledTimes(1);
  });
});
