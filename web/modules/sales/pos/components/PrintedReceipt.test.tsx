// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { getEntity, listEntities } from '@erp-platform/api/client';
import type { EscPosReceiptData } from '../lib/hardware/receiptTemplate';
import { previewReceipt, printReceipt } from '../lib/posApi';
import { PrintedReceipt } from './PrintedReceipt';

vi.mock('../lib/posApi', async (actual) => {
  const real = await actual<typeof import('../lib/posApi')>();
  return { ...real, previewReceipt: vi.fn(), printReceipt: vi.fn() };
});

const thermal = vi.hoisted(() => ({
  connected: false,
  data: null as EscPosReceiptData | null,
  sendRaw: vi.fn(async () => undefined),
}));

vi.mock('../lib/hardware/printerManager', () => ({
  printerManager: {
    isConnected: () => thermal.connected,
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
    thermal.connected = false;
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
