import { describe, expect, it } from 'vitest';
import {
  buildQuickReceivePayload,
  buildReceiveOrderPayload,
  dueEntry,
  EMPTY_ENTRY,
  openLines,
  quickAmount,
} from './receive';

const box = { name: 'Case', units: 12 };
const plain = { serial: false, batch: false };
const ordered = {
  id: 'l1',
  product_id: 'p1',
  quantity: 120,
  received_quantity: 24,
  unit_price: 2,
  unit_of_measure: 'Case',
  units_per_pack: 12,
  pack_quantity: 10,
  pack_price: 24,
};
const head = { receiptId: 'r1', warehouseId: 'w1', date: '', notes: '' };

describe('receiving in packs', () => {
  it('offers what is still due in the packs it was ordered in, when they are whole', () => {
    const [line] = openLines([ordered]);
    expect(dueEntry(line!)).toMatchObject({ quantity: '8', pack: box });
    const [opened] = openLines([{ ...ordered, received_quantity: 30 }]);
    expect(dueEntry(opened!)).toMatchObject({ quantity: '90' });
    expect(dueEntry(opened!).pack ?? null).toBeNull();
  });

  it('sends the packs and what they come to', () => {
    const lines = openLines([ordered]);
    const built = buildReceiveOrderPayload({
      ...head,
      orderId: 'po1',
      lines,
      entries: new Map([['l1', { ...EMPTY_ENTRY, quantity: '3', pack: box }]]),
      trackingOf: () => plain,
      labelOf: () => 'Bolt',
    });
    expect(built).toMatchObject({
      ok: true,
      payload: {
        lines: [{ po_line_id: 'l1', quantity: 36, unit_of_measure: 'Case', pack_quantity: 3 }],
      },
    });
  });

  it('prices a pack without an order by the pack', () => {
    const line = {
      key: 'k1',
      productId: 'p1',
      variantId: '',
      unitCost: '25',
      entry: { ...EMPTY_ENTRY, quantity: '3', pack: box },
    };
    expect(quickAmount(line, plain)).toBe(75);
    const quick = { ...head, supplierId: 's1', reference: '', trackingOf: () => plain };
    const built = buildQuickReceivePayload({ ...quick, lines: [line] });
    expect(built.ok && built.payload['lines']).toEqual([
      {
        product_id: 'p1',
        quantity: 36,
        pack_cost: 25,
        unit_of_measure: 'Case',
        pack_quantity: 3,
      },
    ]);
    expect(
      buildQuickReceivePayload({ ...quick, lines: [{ ...line, unitCost: '' }] }),
    ).toMatchObject({
      ok: false,
      error: 'Line 1: enter the cost of one Case (zero for free goods).',
    });
  });
});
