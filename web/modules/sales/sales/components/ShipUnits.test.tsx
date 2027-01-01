// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { CreditNoteSheet } from './CreditNoteSheet';
import { IssueInvoiceSheet } from './IssueInvoiceSheet';
import { PartInvoiceSheet } from './PartInvoiceSheet';

// Its phone and 3 of its 5 milk were delivered and are not invoiced yet.
const DELIVERED_ORDER = {
  id: 'so-1',
  items: [
    { product_id: 'phone', product_name: 'Phone', quantity: 1, delivered_quantity: 1 },
    { product_id: 'milk', product_name: 'Milk', quantity: 5, delivered_quantity: 3 },
  ],
};

const { call, updateEntity } = vi.hoisted(() => ({ call: vi.fn(), updateEntity: vi.fn() }));
const WAREHOUSE = { id: 'main', name: 'Main', is_active: true, is_default: true };

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: call,
  updateEntity,
  getEntity: (entity: string) =>
    Promise.resolve(entity === 'SalesOrder' ? DELIVERED_ORDER : WAREHOUSE),
  listEntities: () => Promise.resolve({ items: [WAREHOUSE], total: 1 }),
  fetchEntitiesById: (entity: string, ids: readonly string[]) =>
    Promise.resolve(
      entity === 'Product'
        ? ids.map((id) => ({
            id,
            track_serial_numbers: id === 'phone',
            track_batches: id === 'milk',
          }))
        : [],
    ),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCompany: () => ({ id: 'co-1' }),
  useErpCurrency: () => 'USD',
}));

const STOCK: Record<string, unknown> = {
  phone: {
    tracks_serials: true,
    tracks_batches: false,
    serials: [{ serial_number: 'P1' }, { serial_number: 'P2' }],
    serial_count: 2,
    batches: [],
  },
  milk: {
    tracks_serials: false,
    tracks_batches: true,
    serials: [],
    serial_count: 0,
    batches: [
      { batch_number: 'M1', expiry_date: '2027-01-01', quantity: 4 },
      { batch_number: 'M2', expiry_date: '', quantity: 9 },
    ],
  },
};
const ITEMS = [
  { product_id: 'phone', product_name: 'Phone', quantity: 1, unit_price: 100 },
  { product_id: 'milk', product_name: 'Milk', quantity: 5, unit_price: 2 },
  { product_id: 'pen', product_name: 'Pen', quantity: 3, unit_price: 1 },
];

const show = (sheet: React.ReactNode) => render(<MemoryRouter>{sheet}</MemoryRouter>);

beforeEach(() => {
  resetErpResourcesForTests();
  call.mockImplementation((name: string, input: Record<string, unknown>) =>
    name === 'getSellableTracking'
      ? Promise.resolve(STOCK[String(input['product_id'])])
      : Promise.resolve({ invoice_id: 'inv-1' }),
  );
  updateEntity.mockResolvedValue({ id: 'inv-1' });
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('choosing the serials and batches a document ships', () => {
  it('invoices an order with the units chosen', async () => {
    const onCreated = vi.fn();
    show(
      <PartInvoiceSheet
        order={{ id: 'so-1', items: ITEMS }}
        onClose={vi.fn()}
        onCreated={onCreated}
      />,
    );
    await screen.findByRole('checkbox', { name: 'P2' });
    expect(call).toHaveBeenCalledWith(
      'getSellableTracking',
      expect.objectContaining({ product_id: 'phone', warehouse_id: 'main' }),
      expect.anything(),
    );
    expect(call).not.toHaveBeenCalledWith(
      'getSellableTracking',
      expect.objectContaining({ product_id: 'pen' }),
      expect.anything(),
    );
    // The batches come filled, earliest expiry first.
    const first = screen.getByRole('textbox', { name: 'Quantity from batch M1, Milk' });
    expect((first as HTMLInputElement).value).toBe('4');
    fireEvent.click(screen.getByRole('button', { name: 'Create invoice' }));
    expect(await screen.findByText('Choose 1 serial number; 0 chosen.')).toBeTruthy();
    expect(onCreated).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('checkbox', { name: 'P2' }));
    fireEvent.change(first, { target: { value: '3' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create invoice' }));
    expect(screen.getByText('The batches must add up to 5; they add up to 4.')).toBeTruthy();
    fireEvent.change(screen.getByRole('textbox', { name: 'Quantity from batch M2, Milk' }), {
      target: { value: '2' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Create invoice' }));
    await waitFor(() => expect(onCreated).toHaveBeenCalled());
    expect(call).toHaveBeenLastCalledWith('invoiceSalesOrder', {
      sales_order_id: 'so-1',
      warehouse_id: 'main',
      lines: [
        { line: 0, quantity: 1, serial_numbers: ['P2'] },
        {
          line: 1,
          quantity: 5,
          batches: [
            { batch_number: 'M1', quantity: 3 },
            { batch_number: 'M2', quantity: 2 },
          ],
        },
        { line: 2, quantity: 3 },
      ],
    });
  });

  it('issues a draft invoice with the units on its lines', async () => {
    const onIssued = vi.fn();
    show(
      <IssueInvoiceSheet
        invoice={{ id: 'inv-1', updated_at: 'then', warehouse_id: 'main', items: ITEMS }}
        confirm="Issuing numbers the invoice."
        onClose={vi.fn()}
        onIssued={onIssued}
      />,
    );
    const lines = await screen.findByRole('list', { name: 'Tracked lines' });
    fireEvent.click(await within(lines).findByRole('checkbox', { name: 'P1' }));
    expect(within(lines).queryByText('Pen')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Issue' }));
    await waitFor(() => expect(onIssued).toHaveBeenCalled());
    expect(updateEntity).toHaveBeenCalledWith(
      'Invoice',
      'inv-1',
      {
        status: 'sent',
        warehouse_id: 'main',
        items: [
          { ...ITEMS[0], serial_numbers: ['P1'] },
          {
            ...ITEMS[1],
            batches: [
              { batch_number: 'M1', quantity: 4 },
              { batch_number: 'M2', quantity: 1 },
            ],
          },
          ITEMS[2],
        ],
      },
      'then',
    );
  });

  it('bills delivered goods without choosing their units again', async () => {
    const onCreated = vi.fn();
    show(<PartInvoiceSheet order={DELIVERED_ORDER} onClose={vi.fn()} onCreated={onCreated} />);
    const quantity = (name: string) =>
      (screen.getByRole('textbox', { name: `Quantity to invoice, ${name}` }) as HTMLInputElement)
        .value;
    expect([quantity('Phone'), quantity('Milk')]).toEqual(['1', '3']);
    await waitFor(() => expect(screen.queryByRole('checkbox', { name: 'P1' })).toBeNull());

    fireEvent.click(screen.getByRole('button', { name: 'Everything open' }));
    expect(quantity('Milk')).toBe('5');
    // Only the 2 milk still in stock are chosen, from the earliest batch.
    const batch = await screen.findByRole('textbox', { name: 'Quantity from batch M1, Milk' });
    expect((batch as HTMLInputElement).value).toBe('2');
    fireEvent.click(screen.getByRole('button', { name: 'Create invoice' }));
    await waitFor(() => expect(onCreated).toHaveBeenCalled());
    expect(call).toHaveBeenLastCalledWith('invoiceSalesOrder', {
      sales_order_id: 'so-1',
      warehouse_id: 'main',
      lines: [
        { line: 0, quantity: 1 },
        { line: 1, quantity: 5, batches: [{ batch_number: 'M1', quantity: 2 }] },
      ],
    });
  });

  it('issues a draft that names other units than the ones delivered', async () => {
    const onIssued = vi.fn();
    show(
      <IssueInvoiceSheet
        invoice={{
          id: 'inv-1',
          sales_order_id: 'so-1',
          warehouse_id: 'main',
          items: [{ ...ITEMS[0], sales_order_line: 0, serial_numbers: ['P2'] }],
        }}
        confirm={undefined}
        onClose={vi.fn()}
        onIssued={onIssued}
      />,
    );
    expect(await screen.findByText('Already delivered')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Issue' }));
    await waitFor(() => expect(onIssued).toHaveBeenCalled());
    expect(updateEntity).toHaveBeenCalledWith(
      'Invoice',
      'inv-1',
      { status: 'sent', warehouse_id: 'main', items: [{ ...ITEMS[0], sales_order_line: 0 }] },
      undefined,
    );
  });

  it('asks which units come back with a credit note', async () => {
    const preview = {
      lines: [
        {
          index: 0,
          name: 'Phone',
          detail: '',
          isProduct: true,
          quantity: 2,
          unitPrice: 100,
          net: 20000,
          creditedNet: 0,
          creditedQty: 0,
          restockedQty: 0,
          creditableQty: 2,
          defaultAmount: 20000,
          serialNumbers: ['P1', 'P2'],
        },
      ],
      estimate: { lines: 20000, discount: 0, total: 20000, creditedBefore: 0, leftToCredit: 20000 },
    };
    call.mockImplementation((name: string) =>
      Promise.resolve(name === 'previewCreditNote' ? preview : { credit_note_id: 'cn-1' }),
    );
    show(
      <CreditNoteSheet
        invoice={{ id: 'inv-1', total: 200, balance_due: 200 }}
        currency="USD"
        onClose={vi.fn()}
        onIssued={vi.fn()}
      />,
    );
    fireEvent.click(await screen.findByRole('checkbox', { name: 'Put back in stock, Phone' }));
    // Both come back, so there is nothing to choose.
    expect((screen.getByRole('checkbox', { name: 'P1' }) as HTMLInputElement).checked).toBe(true);
    fireEvent.change(screen.getByRole('textbox', { name: 'Quantity to credit, Phone' }), {
      target: { value: '1' },
    });
    expect(screen.getByText('Choose 1 serial number; 0 chosen.')).toBeTruthy();
    fireEvent.click(screen.getByRole('checkbox', { name: 'P2' }));
    fireEvent.click(screen.getByRole('button', { name: /Next: Reason & Summary/ }));
    fireEvent.change(screen.getByRole('textbox', { name: /Reason/ }), {
      target: { value: 'broken' },
    });
    const issue = screen.getByRole('button', { name: 'Issue credit note' });
    await waitFor(() => expect((issue as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(issue);
    await waitFor(() =>
      expect(call).toHaveBeenCalledWith(
        'issueCreditNote',
        expect.objectContaining({
          lines: [
            expect.objectContaining({
              line: 0,
              quantity: 1,
              restock: true,
              serial_numbers: ['P2'],
            }),
          ],
        }),
      ),
    );
  });

  it.each([
    [
      'invoicing an order',
      (close: () => void) => (
        <PartInvoiceSheet
          order={{ id: 'so-1', order_number: 'SO-1', items: ITEMS }}
          onClose={close}
          onCreated={vi.fn()}
        />
      ),
    ],
    [
      'issuing a draft',
      (close: () => void) => (
        <IssueInvoiceSheet
          invoice={{ id: 'inv-1', invoice_number: 'INV-1', items: ITEMS }}
          confirm={undefined}
          onClose={close}
          onIssued={vi.fn()}
        />
      ),
    ],
  ])(
    'asks nothing on Cancel when only the default warehouse filled itself in: %s',
    async (_case, sheet) => {
      const close = vi.fn();
      show(sheet(close));
      // Its units are listed only once the warehouse is chosen.
      await screen.findByRole('checkbox', { name: 'P2' });
      fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
      expect(screen.queryByRole('alertdialog')).toBeNull();
      expect(close).toHaveBeenCalledOnce();
    },
  );
});
