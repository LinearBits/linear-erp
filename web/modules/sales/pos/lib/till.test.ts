import { describe, expect, it } from 'vitest';
import { breakdownOf, countedTotal, denominationsFor } from './denominations';
import {
  MAX_PARKED,
  parkCart,
  parkedTitle,
  parseParked,
  removeParked,
  type ParkedCart,
} from './parked';
import {
  conditionRestocks,
  effectivePicks,
  parseReturnPreview,
  processReturnPayload,
  saleLines,
  saleReturnable,
  saleTookCard,
} from './returns';
import { createWedgeDetector, scanMatchOf } from './scanner';

const cart = (id: string, registerId = 'r1'): ParkedCart => ({
  id,
  registerId,
  label: '',
  parkedAt: '2026-11-28T10:00:00Z',
  customerId: '',
  customerName: '',
  lines: [
    {
      key: 'p1:',
      productId: 'p1',
      name: 'Tea',
      quantity: 2,
      tax: { rate: null, category: 'food' },
    },
  ],
  discount: { kind: 'percent', value: 10, reason: 'Staff' },
});

describe('POS parked carts', () => {
  it('round-trips through storage and drops junk and other registers', () => {
    const stored = JSON.stringify([cart('a'), cart('b', 'r2'), { id: 'c', lines: [] }, 'x']);
    const list = parseParked(stored, 'r1');
    expect(list.map((c) => c.id)).toEqual(['a']);
    expect(list[0]?.discount).toEqual({ kind: 'percent', value: 10, reason: 'Staff' });
    expect(parseParked('not json', 'r1')).toEqual([]);
    expect(parseParked(null, 'r1')).toEqual([]);
  });

  it('keeps existing carts at the cap and resumes by removing', () => {
    let list: readonly ParkedCart[] = [];
    for (let i = 0; i < MAX_PARKED + 3; i += 1) list = parkCart(list, cart(String(i)));
    expect(list).toHaveLength(MAX_PARKED);
    expect(list[0]?.id).toBe(String(MAX_PARKED - 1));
    expect(list.at(-1)?.id).toBe('0');
    expect(removeParked(list, String(MAX_PARKED - 1))[0]?.id).toBe(String(MAX_PARKED - 2));
    expect(parkedTitle(cart('z'))).toBe('Tea');
    expect(parkedTitle({ ...cart('z'), customerName: 'Mona' })).toBe('Mona');
  });
});

describe('POS scanner', () => {
  it('reports a fast burst ending in Enter and ignores a person typing', () => {
    const scan = createWedgeDetector();
    const keys = '6291041500213'.split('');
    keys.forEach((k, i) => expect(scan.feed(k, 1000 + i * 8)).toBeNull());
    expect(scan.feed('Shift', 1110)).toBeNull();
    expect(scan.feed('Enter', 1112)).toBe('6291041500213');
    const arabic = createWedgeDetector();
    '٦٢٢١'.split('').forEach((k, i) => arabic.feed(k, i * 8));
    expect(arabic.feed('Enter', 40)).toBe('6221');
    const typed = createWedgeDetector();
    'tea'.split('').forEach((k, i) => typed.feed(k, i * 180));
    expect(typed.feed('Enter', 700)).toBeNull();
  });

  it('knows a slow scan by its check digit or letters, and never takes an amount for one', () => {
    const type = (keys: string, gap: number, enter = gap) => {
      const guard = createWedgeDetector({ slowGapMs: 120 });
      [...keys].forEach((k, i) => guard.feed(k, 1000 + i * gap));
      return guard.feed('Enter', 1000 + (keys.length - 1) * gap + enter);
    };
    expect(type('6291041500213', 90)).toBe('6291041500213');
    expect(type('BOX-00042', 90)).toBe('BOX-00042');
    expect(type('00123456', 90)).toBe('00123456');
    expect(type('49012345', 90)).toBe('49012345');
    expect(type('6291041500219', 90)).toBe('6291041500219');
    expect(type('10000000', 90)).toBeNull();
    expect(type('1250.00', 90)).toBeNull();
    expect(type('6291041500213', 180)).toBeNull();
    expect(type('10000', 30, 90)).toBeNull();

    const hiccup = createWedgeDetector({ slowGapMs: 120 });
    [0, 8, 90, 98, 106, 114, 122].forEach((at, i) => hiccup.feed(String(i), at));
    expect(hiccup.feed('Enter', 130)).toBe('0123456');
  });

  it('reads a lookup into a product, a customer, or a gift card', () => {
    expect(
      scanMatchOf({ matches: [{ entityType: 'variant', entityId: 'v1', product_id: 'p1' }] }, 'x'),
    ).toEqual({ kind: 'product', productId: 'p1', variantId: 'v1' });
    expect(
      scanMatchOf({ matches: [{ entityType: 'customer', entityId: 'c1', label: 'Mona' }] }, 'x'),
    ).toEqual({ kind: 'customer', customerId: 'c1', label: 'Mona' });
    expect(scanMatchOf({ matches: [{ entityType: 'giftcard', entityId: 'g' }] }, 'GC1')).toEqual({
      kind: 'giftcard',
      code: 'GC1',
    });
    expect(scanMatchOf(null, 'x')).toEqual({ kind: 'none' });
  });
});

describe('POS drawer count', () => {
  it('sums a count by denomination in minor units', () => {
    expect(denominationsFor('usd')[0]).toBe(100);
    expect(countedTotal({ '20': 3, '0.1': 3, '0.05': 1, '1': -2 }, 'USD')).toBe(60.35);
    expect(countedTotal({ '0.005': 3 }, 'KWD')).toBe(0.015);
    expect(breakdownOf({ '20': 2, '7': 9 }, 'USD')).toEqual({
      currency: 'USD',
      counts: { '20': 2 },
      total: 40,
    });
    expect(denominationsFor('XYZ')).toContain(0.01);
    expect(denominationsFor('ISK')).not.toContain(0.5);
  });
});

describe('POS returns', () => {
  const sale = {
    id: 's1',
    status: 'partially_refunded',
    payment_method: 'split',
    raw_payload: { payment_details: { split_payments: [{ method: 'card', amount: 5 }] } },
    items: JSON.stringify([
      {
        product_id: 'p1',
        product_name: 'Mug',
        variant_name: 'Blue',
        quantity: 3,
        returned_quantity: 1,
        unit_price: 9,
      },
      { product_id: 'p2', product_name: 'Tea', quantity: 1, returned_quantity: 1, unit_price: 4 },
      { product_id: 'gift_card', product_name: 'Gift card', quantity: 1, unit_price: 25 },
    ]),
  };

  it('lists what is still returnable and refuses spent or voided sales', () => {
    const lines = saleLines(sale);
    expect(lines.map((l) => [l.name, l.returnable])).toEqual([
      ['Mug · Blue', 2],
      ['Tea', 0],
    ]);
    expect(saleReturnable(sale)).toEqual({ ok: true, why: '' });
    expect(saleReturnable({ ...sale, status: 'voided' }).ok).toBe(false);
    expect(saleReturnable({ ...sale, items: '[]' }).why).toMatch(/already been returned/);
    expect(saleTookCard(sale)).toBe(true);
  });

  it('builds the return on the open till, clamped, with damaged goods kept off the shelf', () => {
    const lines = saleLines(sale);
    const picks = [
      { index: 0, quantity: 5, reason: '', condition: 'damaged' as const, restock: true },
      { index: 1, quantity: 1, reason: '', condition: 'resellable' as const, restock: true },
    ];
    expect(effectivePicks(lines, picks).map((p) => p.quantity)).toEqual([2]);
    expect(conditionRestocks('defective')).toBe(false);
    expect(
      processReturnPayload({
        saleId: 's1',
        session: { id: 'cs1', register_id: 'r1' },
        lines,
        picks,
        refundMethod: 'cash',
        reason: 'Defective',
        notes: '',
        cardRefundConfirmed: false,
        cardRefundReference: '',
        idempotencyKey: 'k',
      }),
    ).toEqual({
      sale_id: 's1',
      idempotency_key: 'k',
      refund_method: 'cash',
      reason: 'Defective',
      session_id: 'cs1',
      register_id: 'r1',
      items: [
        {
          product_id: 'p1',
          variant_id: '',
          sale_line_index: 0,
          product_name: 'Mug · Blue',
          quantity: 2,
          reason: 'Defective',
          condition: 'damaged',
          restock: false,
        },
      ],
    });
    expect(parseReturnPreview({ valid: true, net_refund: 18, tax_refund: 1 })).toMatchObject({
      valid: true,
      net: 18,
      tax: 1,
      // A server that does not say who may refund is not taken to allow it.
      needsApproval: true,
    });
    expect(parseReturnPreview({ valid: true, refund_needs_approval: false }).needsApproval).toBe(
      false,
    );
  });
});
