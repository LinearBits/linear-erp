// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { getEntity, listEntities } from '@erp-platform/api/client';
import type { EscPosReceiptData } from '../lib/hardware/receiptTemplate';
import { previewReceipt, printReceipt } from '../lib/posApi';
import { ReceiptView } from './PaymentParts';
import { PaymentSheet } from './PaymentSheet';
import { PrintedReceipt } from './PrintedReceipt';

vi.mock('../lib/posApi', async (actual) => {
  const real = await actual<typeof import('../lib/posApi')>();
  return { ...real, previewReceipt: vi.fn(), printReceipt: vi.fn() };
});

const thermal = vi.hoisted(() => ({
  connected: false,
  config: null as { autoPrintReceipt?: boolean } | null,
  data: null as EscPosReceiptData | null,
  sendRaw: vi.fn(async () => undefined),
}));

vi.mock('../lib/hardware/printerManager', () => ({
  printerManager: {
    isConnected: () => thermal.connected,
    getConfig: () => thermal.config,
    paperColumns: () => 42,
    sendRaw: thermal.sendRaw,
  },
  buildEscPosReceipt: (data: EscPosReceiptData) => {
    thermal.data = data;
    return new Uint8Array();
  },
}));

vi.mock('@erp-platform/api/client', async (actual) => {
  const real = await actual<typeof import('@erp-platform/api/client')>();
  return { ...real, getEntity: vi.fn(), listEntities: vi.fn() };
});

const HTML = '<html><body><p>Receipt POS-1</p></body></html>';

describe('PrintedReceipt', () => {
  afterEach(cleanup);

  beforeEach(() => {
    resetErpResourcesForTests();
    window.localStorage.clear();
    thermal.connected = false;
    thermal.config = null;
    thermal.sendRaw.mockClear();
    thermal.data = null;
    vi.mocked(previewReceipt).mockReset();
    vi.mocked(printReceipt).mockReset();
  });

  it('opens the print dialog for an original that reads the same as the preview', async () => {
    vi.mocked(previewReceipt).mockResolvedValue({ html: HTML, kind: '', copyNumber: 0 });
    vi.mocked(printReceipt).mockResolvedValue({ html: HTML, kind: 'original', copyNumber: 0 });
    render(<PrintedReceipt saleId="sale-1" />);

    const frame = await screen.findByTitle('Printed receipt');
    const print = vi.fn();
    Object.defineProperty(frame, 'contentWindow', { configurable: true, value: { print } });
    fireEvent.click(screen.getByRole('button', { name: 'Print' }));

    await waitFor(() => expect(screen.getByText('Printed original')).toBeTruthy());
    expect(printReceipt).toHaveBeenCalledTimes(1);
    expect(print).toHaveBeenCalledTimes(1);
  });

  it('keeps the language the till last chose for the next receipt', async () => {
    vi.mocked(previewReceipt).mockResolvedValue({ html: HTML, kind: '', copyNumber: 0 });
    const first = render(<PrintedReceipt saleId="sale-1" />);
    fireEvent.click(await screen.findByText('EN/AR'));
    first.unmount();
    render(<PrintedReceipt saleId="sale-2" />);
    await waitFor(() =>
      expect(vi.mocked(previewReceipt).mock.calls.at(-1)).toMatchObject([
        'sale-2',
        {},
        'bilingual',
      ]),
    );
  });

  it('prints every tender of a reprinted sale on the thermal receipt, and the change', async () => {
    thermal.connected = true;
    vi.mocked(previewReceipt).mockResolvedValue({ html: HTML, kind: '', copyNumber: 0 });
    vi.mocked(printReceipt).mockResolvedValue({ html: HTML, kind: 'copy', copyNumber: 1 });
    vi.mocked(getEntity).mockImplementation(async (entity) =>
      entity === 'Sale'
        ? {
            id: 'sale-1',
            invoice_number: 'INV-000001',
            total: 50,
            subtotal: 50,
            tax: 0,
            payment_method: 'split',
            amount_received: 55,
            change_given: 5,
          }
        : { id: entity },
    );
    vi.mocked(listEntities).mockResolvedValue({
      items: [
        { id: 'p1', status: 'completed', amount: 30, payment_method: 'card' },
        { id: 'p2', status: 'completed', amount: 20, payment_method: 'cash' },
        { id: 'p3', status: 'cancelled', amount: 20, payment_method: 'cash' },
      ],
      total: 3,
      page: 1,
      size: 50,
      hasMore: false,
    });
    render(<PrintedReceipt saleId="sale-1" />);

    fireEvent.click(await screen.findByRole('button', { name: /Thermal print/ }));
    await waitFor(() => expect(thermal.sendRaw).toHaveBeenCalled());
    expect(thermal.data?.payments).toEqual([
      { method: 'Card', amount: 30 },
      { method: 'Cash', amount: 25 },
    ]);
    expect(thermal.data?.change).toBe(5);
  });

  it('prints shelf prices that add up to the subtotal', async () => {
    thermal.connected = true;
    vi.mocked(previewReceipt).mockResolvedValue({ html: HTML, kind: '', copyNumber: 0 });
    vi.mocked(printReceipt).mockResolvedValue({ html: HTML, kind: 'original', copyNumber: 0 });
    vi.mocked(getEntity).mockImplementation(async (entity) =>
      entity === 'Sale'
        ? {
            id: 'sale-1',
            total: 120,
            subtotal: 240,
            discount: 120,
            tax: 14.74,
            items: [
              {
                product_name: 'Chicken strips',
                quantity: 1,
                unit_price: '105.26',
                line_total: '105.26',
                tax_total: '14.74',
                discount_total: '120',
              },
            ],
          }
        : { id: entity },
    );
    render(<PrintedReceipt saleId="sale-1" />);

    fireEvent.click(await screen.findByRole('button', { name: /Thermal print/ }));
    await waitFor(() => expect(thermal.sendRaw).toHaveBeenCalled());
    expect(thermal.data?.items).toEqual([
      { name: 'Chicken strips', quantity: 1, unitPrice: 240, total: 240 },
    ]);
    expect(thermal.data?.totals).toEqual({
      subtotal: 240,
      discount: 120,
      tax: 14.74,
      taxIncluded: true,
      total: 120,
    });
  });

  it('prints the tenders the till just took for its own sale', async () => {
    thermal.connected = true;
    vi.mocked(previewReceipt).mockResolvedValue({ html: HTML, kind: '', copyNumber: 0 });
    vi.mocked(printReceipt).mockResolvedValue({ html: HTML, kind: 'original', copyNumber: 0 });
    vi.mocked(getEntity).mockResolvedValue({
      id: 'sale-2',
      total: 40,
      payment_method: 'split',
      change_given: 0,
    });
    render(
      <PrintedReceipt
        saleId="sale-2"
        receiptData={{
          saleId: 'sale-2',
          invoiceNumber: 'INV-000002',
          subtotal: 40,
          discount: 0,
          tax: 0,
          total: 40,
          tenders: [
            { label: 'Gift card ·1234', amount: 15 },
            { label: 'Card', amount: 25 },
          ],
          change: 0,
          lines: [],
          customer: 'Walk-in customer',
          warnings: [],
        }}
      />,
    );

    fireEvent.click(await screen.findByRole('button', { name: /Thermal print/ }));
    await waitFor(() => expect(thermal.sendRaw).toHaveBeenCalled());
    expect(listEntities).not.toHaveBeenCalled();
    expect(thermal.data?.payments).toEqual([
      { method: 'Gift card ·1234', amount: 15 },
      { method: 'Card', amount: 25 },
    ]);
  });
});

describe('the receipt after a sale', () => {
  afterEach(cleanup);

  const receipt = {
    saleId: 'sale-9',
    invoiceNumber: 'INV-000009',
    subtotal: 57,
    discount: 0,
    tax: 7,
    total: 57,
    tenders: [{ label: 'Cash', amount: 60 }],
    change: 3,
    lines: [{ name: 'Tea', quantity: 1, amount: 57 }],
    customer: 'Walk-in customer',
    warnings: [],
  };
  const sheet = (props: object = {}) => (
    <PaymentSheet
      total={57}
      currency="EGP"
      decimals={2}
      hasCustomer={false}
      loyalty={null}
      accepted={{ cash: true, card: true }}
      receipt={receipt}
      error={null}
      busy={false}
      onPay={vi.fn()}
      onClose={vi.fn()}
      onNewSale={vi.fn()}
      {...props}
    />
  );

  beforeEach(() => {
    resetErpResourcesForTests();
    thermal.connected = true;
    thermal.config = null;
    thermal.data = null;
    thermal.sendRaw.mockClear();
    vi.mocked(previewReceipt).mockResolvedValue({ html: HTML, kind: '', copyNumber: 0 });
    vi.mocked(printReceipt)
      .mockReset()
      .mockResolvedValue({ html: HTML, kind: 'original', copyNumber: 0 });
    vi.mocked(getEntity).mockRejectedValue(new Error('offline'));
  });

  it('prints from the footer in one press, and only once per press', async () => {
    render(sheet());
    expect(screen.getByText('Tax included')).toBeTruthy();
    expect(printReceipt).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Print receipt' }));
    await waitFor(() => expect(thermal.sendRaw).toHaveBeenCalledTimes(1));
    expect(thermal.data?.totals.taxIncluded).toBe(true);

    fireEvent.click(screen.getByRole('button', { name: 'Summary' }));
    fireEvent.click(screen.getByRole('button', { name: 'Printed receipt' }));
    await screen.findByTitle('Printed receipt');
    expect(printReceipt).toHaveBeenCalledTimes(1);
  });

  it('prints by itself when the till is set to', async () => {
    thermal.config = { autoPrintReceipt: true };
    render(sheet());
    await waitFor(() => expect(thermal.sendRaw).toHaveBeenCalledTimes(1));
    expect(printReceipt).toHaveBeenCalledTimes(1);
  });

  it('names tax added on top as tax', () => {
    render(<ReceiptView receipt={{ ...receipt, total: 64 }} currency="EGP" />);
    expect(screen.getByText('Tax')).toBeTruthy();
    expect(screen.queryByText('Tax included')).toBeNull();
  });

  it('asks for a tip only when the till takes tips', () => {
    const { rerender } = render(sheet({ receipt: null, tips: false }));
    expect(screen.queryByRole('button', { name: '10%' })).toBeNull();
    rerender(sheet({ receipt: null, tips: true }));
    expect(screen.getByRole('button', { name: '10%' })).toBeTruthy();
  });

  it('does not print, or count a copy, when the sale cannot be read', async () => {
    thermal.connected = true;
    vi.mocked(previewReceipt).mockResolvedValue({ html: HTML, kind: '', copyNumber: 0 });
    vi.mocked(getEntity).mockRejectedValue(new Error('No connection'));
    render(<PrintedReceipt saleId="sale-1" />);
    fireEvent.click(await screen.findByRole('button', { name: /Thermal print/ }));
    expect(await screen.findByText(/No connection/)).toBeTruthy();
    expect(printReceipt).not.toHaveBeenCalled();
    expect(thermal.sendRaw).not.toHaveBeenCalled();
  });
});
