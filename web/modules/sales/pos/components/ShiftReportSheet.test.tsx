// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { listEntities } from '@erp-platform/api/client';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { printerManager } from '../lib/hardware/printerManager';
import { fetchTillSummary } from '../lib/posApi';
import { ShiftReportSheet } from './ShiftReportSheet';

vi.mock('@erp-platform/api/client', async (actual) => {
  const real = await actual<typeof import('@erp-platform/api/client')>();
  return {
    ...real,
    listEntities: vi.fn(),
  };
});

vi.mock('../lib/posApi', async (actual) => {
  const real = await actual<typeof import('../lib/posApi')>();
  return {
    ...real,
    fetchTillSummary: vi.fn(async () => null),
  };
});

describe('ShiftReportSheet', () => {
  afterEach(cleanup);

  beforeEach(() => {
    resetErpResourcesForTests();
    vi.mocked(listEntities).mockReset();
  });

  it('requests raw_payload on Sale and totals tips from payment_details', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity, opts) => {
      if (entity === 'Sale') {
        expect(opts?.fields).toContain('raw_payload');
        expect(opts?.fields).not.toContain('tip_amount');
        return {
          items: [
            {
              id: 'sale-1',
              status: 'completed',
              subtotal: 50,
              discount: 0,
              tax: 5,
              total: 55,
              payment_method: 'card',
              raw_payload: { payment_details: { tip_amount: 8.5 } },
            },
          ],
          total: 1,
        };
      }
      return { items: [], total: 0 };
    });

    render(
      <ShiftReportSheet
        session={{ id: 'sess-1', register_name: 'Main Till', opening_balance: 100 }}
        mode="x"
        currency="USD"
        onClose={vi.fn()}
      />,
    );

    await waitFor(() => {
      expect(screen.getByText('Tips collected')).toBeTruthy();
      expect(screen.getByText('$8.50')).toBeTruthy();
    });
  });

  it('takes refunds from the session summary when no sale is fully refunded', async () => {
    vi.mocked(fetchTillSummary).mockResolvedValueOnce({
      expectedCash: 170,
      openingBalance: 100,
      totalSales: 100,
      totalTax: 0,
      totalRefunds: 30,
      totalCash: 100,
      totalCard: 0,
      byTender: { cash: 100, card: 0, account_credit: 40, check: 25, mobile: 0 },
      otherPayments: { card: 52, bank_transfer: 0 },
      cashIn: 0,
      cashOut: 0,
      transactions: 1,
      lateSales: { count: 0, total: 0 },
      lateReturns: { count: 0, total: 0 },
    });
    vi.mocked(listEntities).mockImplementation(async (entity) =>
      entity === 'Sale'
        ? {
            items: [
              { id: 'sale-1', status: 'partially_refunded', total: 100, payment_method: 'cash' },
            ],
            total: 1,
          }
        : { items: [], total: 0 },
    );

    render(
      <ShiftReportSheet
        session={{ id: 'sess-3', register_name: 'Main Till', opening_balance: 100 }}
        mode="x"
        currency="USD"
        onClose={vi.fn()}
      />,
    );

    expect(await screen.findByText('−$30.00')).toBeTruthy();
    // Card deposits and payments on account: the card machine's total has them too.
    expect(screen.getByText('Card besides sales')).toBeTruthy();
    expect(screen.getByText('$52.00')).toBeTruthy();
    expect(screen.queryByText('Bank transfer besides sales')).toBeNull();
    expect(screen.getByText('$70.00')).toBeTruthy();
    // Every other way to pay shows its own total; one that took nothing is left out.
    expect(screen.getByText('On account sales').nextSibling?.textContent).toBe('$40.00');
    expect(screen.getByText('Check sales').nextSibling?.textContent).toBe('$25.00');
    expect(screen.queryByText('Mobile wallet sales')).toBeNull();
  });

  it('counts a refunded sale in gross, tax, and discounts when the summary is unavailable', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity) =>
      entity === 'Sale'
        ? {
            items: [
              { id: 'sale-1', status: 'completed', total: 100, tax: 10, payment_method: 'mobile' },
              {
                id: 'sale-2',
                status: 'refunded',
                total: 50,
                tax: 5,
                discount: 2,
                payment_method: 'mobile',
              },
              { id: 'sale-3', status: 'pending', total: 999, tax: 99, payment_method: 'mobile' },
            ],
            total: 3,
          }
        : { items: [], total: 0 },
    );

    render(
      <ShiftReportSheet
        session={{ id: 'sess-4', register_name: 'Main Till', opening_balance: 20, total_sales: 0 }}
        mode="x"
        currency="USD"
        onClose={vi.fn()}
      />,
    );

    // Gross sales is pre-discount ($100 + $50 + $2 discount = $152), so
    // Gross ($152) − Discounts ($2) − Refunds ($50) = Net ($100).
    expect(await screen.findByText('$152.00')).toBeTruthy();
    expect(screen.getByText('−$50.00')).toBeTruthy();
    expect(screen.getByText('$100.00')).toBeTruthy();
    expect(screen.getByText('$15.00')).toBeTruthy();
    expect(screen.getByText('−$2.00')).toBeTruthy();
  });

  it('lists sales and returns synced after a force-close apart from the closed figures', async () => {
    vi.mocked(fetchTillSummary).mockResolvedValueOnce({
      expectedCash: 90,
      openingBalance: 100,
      totalSales: 0,
      totalTax: 0,
      totalRefunds: 10,
      totalCash: 0,
      totalCard: 0,
      cashIn: 0,
      cashOut: 10,
      transactions: 0,
      lateSales: { count: 2, total: 75 },
      lateReturns: { count: 1, total: 7 },
    });
    vi.mocked(listEntities).mockResolvedValue({ items: [], total: 0 });
    const written: string[] = [];
    const openSpy = vi.spyOn(window, 'open').mockReturnValue({
      document: { write: (html: string) => written.push(html), close: vi.fn() },
      focus: vi.fn(),
      print: vi.fn(),
    } as unknown as Window);
    try {
      render(
        <ShiftReportSheet
          session={{ id: 'sess-9', register_name: 'Main Till', opening_balance: 100 }}
          mode="z"
          currency="USD"
          onClose={vi.fn()}
        />,
      );
      expect(await screen.findByText('Sales after the close (2)')).toBeTruthy();
      expect(screen.getByText('$75.00')).toBeTruthy();
      expect(screen.getByText('Returns after the close (1)')).toBeTruthy();
      expect(screen.getByText('−$7.00')).toBeTruthy();
      const previewRegion = screen.getByRole('region', { name: 'Print preview' });
      const previewFrame = previewRegion.querySelector('iframe');
      expect(previewFrame?.getAttribute('srcdoc')).toContain('Returns after the close (1)');
      fireEvent.click(screen.getByRole('button', { name: 'Print' }));
      expect(written.join('')).toContain('Returns after the close (1)');
    } finally {
      openSpy.mockRestore();
    }
  });

  it('shows what a blind close keeps back as Hidden, on screen and in both prints', async () => {
    vi.mocked(fetchTillSummary).mockResolvedValueOnce({
      expectedCash: null,
      openingBalance: 100,
      totalSales: null,
      totalTax: null,
      totalRefunds: null,
      totalCash: null,
      totalCard: null,
      cashIn: 0,
      cashOut: 0,
      transactions: 1,
      lateSales: { count: 0, total: 0 },
      lateReturns: { count: 0, total: 0 },
    });
    vi.mocked(listEntities).mockImplementation(async (entity) =>
      entity === 'Sale'
        ? {
            items: [
              { id: 'sale-1', status: 'completed', total: 55, tax: 5, payment_method: 'cash' },
            ],
            total: 1,
          }
        : { items: [], total: 0 },
    );
    const isConnSpy = vi.spyOn(printerManager, 'isConnected').mockReturnValue(true);
    const sendRawSpy = vi.spyOn(printerManager, 'sendRaw').mockResolvedValue();
    const written: string[] = [];
    const openSpy = vi.spyOn(window, 'open').mockReturnValue({
      document: { write: (html: string) => written.push(html), close: vi.fn() },
      focus: vi.fn(),
      print: vi.fn(),
    } as unknown as Window);

    try {
      render(
        <ShiftReportSheet
          session={{ id: 'sess-7', register_name: 'Main Till', opening_balance: 100 }}
          mode="x"
          currency="USD"
          onClose={vi.fn()}
        />,
      );

      // Gross, tax, refunds, net, cash sales, and card sales.
      await waitFor(() => expect(screen.getAllByText('Hidden')).toHaveLength(6));
      expect(screen.getByText('Blind close')).toBeTruthy();
      expect(screen.queryByText('$55.00')).toBeNull();
      expect(screen.queryByText('$5.00')).toBeNull();

      fireEvent.click(screen.getByRole('button', { name: 'Print' }));
      const page = written.join('');
      expect(page.match(/<strong>Hidden<\/strong>/g)).toHaveLength(7);
      expect(page).not.toContain('$55.00');

      fireEvent.click(screen.getByRole('button', { name: /Print thermal/i }));
      await waitFor(() => expect(sendRawSpy).toHaveBeenCalledTimes(1));
      const slip = new TextDecoder().decode(sendRawSpy.mock.calls[0]?.[0] ?? new Uint8Array());
      expect(slip).toMatch(/Gross sales +Hidden/);
      expect(slip).toMatch(/Cash sales +Hidden/);
      expect(slip).toMatch(/Expected drawer +Hidden/);
      expect(slip).not.toContain('$55.00');
    } finally {
      isConnSpy.mockRestore();
      sendRawSpy.mockRestore();
      openSpy.mockRestore();
    }
  });

  it('reads a session row without its running totals as a blind close when the summary cannot load', async () => {
    vi.mocked(fetchTillSummary).mockRejectedValueOnce(new Error('offline'));
    vi.mocked(listEntities).mockImplementation(async (entity) =>
      entity === 'Sale'
        ? {
            items: [
              { id: 'sale-1', status: 'completed', total: 55, tax: 5, payment_method: 'cash' },
            ],
            total: 1,
          }
        : { items: [], total: 0 },
    );
    render(
      <ShiftReportSheet
        session={{ id: 'sess-8', register_name: 'Main Till', opening_balance: 100 }}
        mode="x"
        currency="USD"
        onClose={vi.fn()}
      />,
    );
    expect(await screen.findByText('Blind close')).toBeTruthy();
    expect(screen.queryByText('$55.00')).toBeNull();
    cleanup();

    render(
      <ShiftReportSheet
        session={{
          id: 'sess-9',
          register_name: 'Main Till',
          opening_balance: 100,
          total_sales: 55,
          expected_balance: 155,
        }}
        mode="x"
        currency="USD"
        onClose={vi.fn()}
      />,
    );
    await waitFor(() => expect(screen.getAllByText('$55.00').length).toBeGreaterThan(0));
    expect(screen.queryByText('Blind close')).toBeNull();
  });

  it('sums every sale of a long shift, not the first page', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity, opts) => {
      if (entity !== 'Sale') return { items: [], total: 0 };
      const count = opts?.page === 2 ? 50 : 200;
      return {
        items: Array.from({ length: count }, (_, i) => ({
          id: `sale-${opts?.page ?? 1}-${i}`,
          status: 'completed',
          tax: 1,
          total: 11,
          payment_method: 'card',
        })),
        total: 250,
      };
    });

    render(
      <ShiftReportSheet
        session={{ id: 'sess-5', register_name: 'Main Till', opening_balance: 20, total_sales: 0 }}
        mode="x"
        currency="USD"
        onClose={vi.fn()}
      />,
    );

    expect(await screen.findByText('$250.00')).toBeTruthy();
  });

  it('sends raw ESC/POS bytes via sendRaw when printing thermal shift report', async () => {
    vi.mocked(listEntities).mockResolvedValue({ items: [], total: 0 });
    const isConnSpy = vi.spyOn(printerManager, 'isConnected').mockReturnValue(true);
    const sendRawSpy = vi.spyOn(printerManager, 'sendRaw').mockResolvedValue();
    const printSpy = vi.spyOn(printerManager, 'print').mockResolvedValue();

    try {
      render(
        <ShiftReportSheet
          session={{ id: 'sess-2', register_name: 'Bar Till', opening_balance: 50 }}
          mode="z"
          currency="USD"
          onClose={vi.fn()}
        />,
      );

      const thermalBtn = await screen.findByRole('button', { name: /Print thermal/i });
      fireEvent.click(thermalBtn);

      await waitFor(() => expect(sendRawSpy).toHaveBeenCalledTimes(1));
      expect(sendRawSpy.mock.calls[0]?.[0]).toBeInstanceOf(Uint8Array);
      expect(printSpy).not.toHaveBeenCalled();
    } finally {
      isConnSpy.mockRestore();
      sendRawSpy.mockRestore();
      printSpy.mockRestore();
    }
  });

  it('prints thermal amounts in plain ASCII for a currency Intl writes with a no-break space', async () => {
    vi.mocked(listEntities).mockResolvedValue({ items: [], total: 0 });
    const isConnSpy = vi.spyOn(printerManager, 'isConnected').mockReturnValue(true);
    const sendRawSpy = vi.spyOn(printerManager, 'sendRaw').mockResolvedValue();

    try {
      render(
        <ShiftReportSheet
          session={{ id: 'sess-6', register_name: 'Bar Till', opening_balance: 50 }}
          mode="x"
          currency="EGP"
          onClose={vi.fn()}
        />,
      );

      fireEvent.click(await screen.findByRole('button', { name: /Print thermal/i }));

      await waitFor(() => expect(sendRawSpy).toHaveBeenCalledTimes(1));
      const bytes = sendRawSpy.mock.calls[0]?.[0] ?? new Uint8Array();
      expect(new TextDecoder().decode(bytes)).toContain('EGP 50.00');
      expect(Array.from(bytes).every((byte) => byte < 0x80)).toBe(true);
    } finally {
      isConnSpy.mockRestore();
      sendRawSpy.mockRestore();
    }
  });

  it('does not print a shift whose sales could not be read', async () => {
    vi.mocked(listEntities).mockImplementation(async (entity) => {
      if (entity === 'Sale') throw new Error('network down');
      return { items: [], total: 0 };
    });
    render(
      <ShiftReportSheet
        session={{
          id: 'sess-1',
          register_name: 'Main Till',
          opening_balance: 100,
          expected_balance: 0,
        }}
        mode="z"
        currency="USD"
        onClose={vi.fn()}
      />,
    );
    expect(await screen.findByText(/these figures are incomplete/)).toBeTruthy();
    expect((screen.getByRole('button', { name: 'Print' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect(screen.queryByText('Blind close')).toBeNull();
  });
});
