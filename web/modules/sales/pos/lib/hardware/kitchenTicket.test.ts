import { beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';
import { parseTableService } from '../tableService';
import { buildKitchenTicket, kitchenTicketPrint, printKitchenTicket } from './kitchenTicket';
import { printerManager } from './printerManager';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(async () => ({ sent: 1 })) }));

const ticket = kitchenTicketPrint(
  {
    ticket_number: 'KT-0007',
    station: 'grill',
    order_type: 'dine_in',
    table_label: 'Table 4',
    guest_count: 2,
    fired_at: '2026-12-22T18:30:00Z',
    fired_by_name: 'Mona',
    notes: 'Birthday',
  },
  [
    {
      product_name: 'Steak',
      quantity: 2,
      seat_number: 1,
      course: 'main',
      modifiers: '[{"id":"m1","name":"Rare"}]',
      kitchen_notes: 'No salt',
    },
    { product_name: 'كشري', quantity: 1, seat_number: 2, course: 'starter', modifiers: [] },
  ],
);
const paper = (bytes: Uint8Array) =>
  // eslint-disable-next-line no-control-regex
  new TextDecoder().decode(bytes).replace(/\x1b[a-zA-Z@].|\x1d!./g, '');

describe('the kitchen’s paper ticket', () => {
  beforeEach(() => vi.mocked(callErpFunction).mockClear());

  it('says what to make, for whom and how, with no prices', () => {
    const drawn: string[] = [];
    const bytes = buildKitchenTicket(ticket, {
      columns: 48,
      raster: (strip) => {
        drawn.push(strip.text);
        return null;
      },
    });
    const text = paper(bytes);
    for (const part of [
      'GRILL',
      'KT-0007',
      'Dine in - Table 4',
      '2 guests',
      'Mona',
      '2 x Steak',
      'Seat 1 - Main',
      '  + Rare',
      '  ! No salt',
      'Seat 2 - Starter',
      'Birthday',
    ]) {
      expect(text).toContain(part);
    }
    expect(text).not.toContain('COPY');
    // A name the printer has no characters for is printed as an image.
    expect(drawn).toEqual(['1 x كشري']);
    expect(paper(buildKitchenTicket(ticket, { columns: 32, copy: true, raster: null }))).toContain(
      '*** COPY ***',
    );
  });

  it('names a counter order once, and leaves out seats and courses that say nothing', () => {
    const counter = kitchenTicketPrint(
      { station: 'bar', order_type: 'takeaway', table_label: 'Takeaway', guest_count: 1 },
      [{ product_name: 'Tea', quantity: 1, seat_number: 1, course: 'main' }],
    );
    const text = paper(buildKitchenTicket(counter, { columns: 48 }));
    expect(text.match(/Takeaway/g)).toHaveLength(1);
    expect(text).not.toMatch(/Seat|Main|guests/);
  });

  it('prints at the station’s printer, and nowhere for a station that has none', async () => {
    const service = parseTableService({
      company_settings: { kitchen_printers: { grill: '192.168.1.60' }, kitchen_paper_narrow: true },
    });
    await expect(printKitchenTicket(ticket, service)).resolves.toBe(true);
    expect(callErpFunction).toHaveBeenCalledWith(
      'printToShopPrinter',
      expect.objectContaining({ host: '192.168.1.60', port: 9100 }),
    );
    vi.mocked(callErpFunction).mockClear();
    await expect(printKitchenTicket({ ...ticket, station: 'bar' }, service)).resolves.toBe(false);
    expect(callErpFunction).not.toHaveBeenCalled();
  });

  it('uses the till’s own printer when the company says so, or for a copy', async () => {
    const service = parseTableService({
      company_settings: { kitchen_printers: { grill: 'till' } },
    });
    const connect = vi.spyOn(printerManager, 'reconnectSaved').mockResolvedValue(true);
    const send = vi.spyOn(printerManager, 'sendRaw').mockResolvedValue();
    await expect(printKitchenTicket(ticket, service)).resolves.toBe(true);
    await expect(
      printKitchenTicket({ ...ticket, station: 'bar' }, service, { copy: true }),
    ).resolves.toBe(true);
    expect(send).toHaveBeenCalledTimes(2);
    connect.mockResolvedValue(false);
    await expect(printKitchenTicket(ticket, service)).rejects.toThrow('no receipt printer');
    expect(callErpFunction).not.toHaveBeenCalled();
  });
});

describe('a till’s table service settings', () => {
  it('charges and prints nothing until the company sets it', () => {
    expect(parseTableService(null)).toEqual({
      serviceCharge: { pct: 0, taxed: true, orderTypes: [] },
      kitchenPrinters: {},
      kitchenColumns: 48,
    });
    expect(
      parseTableService({
        company_settings: {
          service_charge: { pct: 12, taxed: false, order_types: ['dine_in', 'drive_through'] },
          kitchen_printers: { bar: '', grill: 'till' },
        },
      }),
    ).toEqual({
      serviceCharge: { pct: 12, taxed: false, orderTypes: ['dine_in'] },
      kitchenPrinters: { grill: 'till' },
      kitchenColumns: 48,
    });
  });
});
