import { describe, expect, it, vi } from 'vitest';
import {
  deliverableLines,
  deliveryPaperLines,
  deliveryRequestLines,
  deliverySize,
  hasFulfilment,
  isDeliverable,
  lineProgress,
  startQuantities,
  type FulfilmentLine,
  type SalesFulfilment,
} from './deliveries';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));

const line = (over: Partial<FulfilmentLine>): FulfilmentLine => ({
  line: 0,
  product_id: 'desk',
  product_variant_id: '',
  name: 'Desk',
  sku: 'D1',
  unit_of_measure: '',
  ordered: 10,
  delivered: 0,
  shipped_with_invoices: 0,
  invoiced: 0,
  delivered_not_invoiced: 0,
  picking: 0,
  to_deliver: 10,
  stocked: true,
  set_aside: 10,
  available: 0,
  waiting: 0,
  ...over,
});
const fulfilment = (...lines: FulfilmentLine[]): SalesFulfilment => ({
  sales_order_id: 'so-1',
  status: 'confirmed',
  warehouse_id: 'main',
  has_backorder: false,
  lines,
  deliveries: [],
});

describe('deliverable orders', () => {
  it('sends goods only while the order is open and still shows an invoiced order', () => {
    expect(isDeliverable({ status: 'confirmed' })).toBe(true);
    expect(isDeliverable({ status: 'invoiced' })).toBe(false);
    expect(hasFulfilment({ status: 'invoiced' })).toBe(true);
    expect(hasFulfilment({ status: 'pending' })).toBe(false);
  });
});

describe('lineProgress', () => {
  it('says where the goods are and leaves out what is zero', () => {
    expect(
      lineProgress(line({ delivered: 4, shipped_with_invoices: 1, to_deliver: 5, waiting: 2 })),
    ).toBe('4 delivered · 1 sent with an invoice · 5 to deliver · 2 waiting for stock');
    expect(lineProgress(line({ to_deliver: 0 }))).toBe('');
  });
});

describe('a delivery’s lines', () => {
  it('starts with what is open and in stock', () => {
    const lines = deliverableLines(
      fulfilment(
        line({ to_deliver: 6, set_aside: 2, available: 1 }),
        line({ line: 1, product_id: 'pen', name: 'Pen', to_deliver: 0 }),
        line({ line: 2, product_id: 'book', name: 'Book', to_deliver: 3, stocked: false }),
      ),
    );
    expect(lines.map((l) => [l.index, l.open])).toEqual([
      [0, 6],
      [2, 3],
    ]);
    expect(startQuantities(lines, false)).toEqual({ 0: '3', 2: '3' });
  });

  it('offers a pick list its own goods again, with the units it names', () => {
    const lines = deliverableLines(fulfilment(line({ picking: 4, to_deliver: 6 })), {
      items: [
        {
          sales_order_line: 0,
          product_id: 'desk',
          quantity: 4,
          batches: [{ batch_number: 'B1', quantity: 4 }],
        },
      ],
    });
    expect(lines[0]).toMatchObject({ open: 10, quantity: 4, picks: { batches: { B1: '4' } } });
    expect(startQuantities(lines, true)).toEqual({ 0: '4' });
  });

  it('leaves empty lines out of the request', () => {
    const lines = deliverableLines(fulfilment(line({}), line({ line: 1 })));
    expect(
      deliveryRequestLines(lines, { 0: ' 2 ', 1: '' }, () => ({ serial_numbers: ['A', 'B'] })),
    ).toEqual([{ line: 0, quantity: 2, serial_numbers: ['A', 'B'] }]);
  });

  it('prints the goods and never a price', () => {
    const delivery = {
      items: [
        {
          product_id: 'desk',
          product_name: 'Desk',
          sku: 'D1',
          quantity: 2,
          unit_price: 99,
          serial_numbers: ['A', 'B'],
        },
      ],
    };
    const [printed] = deliveryPaperLines(delivery);
    expect(printed).toMatchObject({ name: 'Desk', detail: 'D1', quantity: 2 });
    expect(printed?.units).toContain('A');
    expect(JSON.stringify(printed)).not.toContain('99');
    expect(deliverySize(delivery)).toBe('1 line, 2 units');
  });

  it('counts goods sold in packs in single units, and says how many packs that is', () => {
    const [line] = deliveryPaperLines({
      id: 'd1',
      items: [
        {
          product_id: 'cola',
          product_name: 'Cola',
          quantity: 24,
          unit_of_measure: 'Case',
          units_per_pack: 12,
          pack_quantity: 2,
        },
      ],
    });
    expect(line).toMatchObject({ quantity: 24, unit: '', detail: '2 Case of 12' });
  });
});
