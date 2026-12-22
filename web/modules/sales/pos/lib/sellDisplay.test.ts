import { describe, expect, it } from 'vitest';
import { cartTotals, type CartLine } from './cart';
import { displayDraftOf } from './sellDisplay';

const lines: CartLine[] = [
  {
    key: 'p1:',
    productId: 'p1',
    name: 'Latte',
    quantity: 2,
    tax: null,
    discount: { kind: 'percent', value: 50, reason: 'Staff' },
  },
  { key: 'p2:', productId: 'p2', name: 'Croissant', quantity: 1, tax: null },
];
const units = [4, 3];
const totals = cartTotals(
  [
    { quantity: 2, unitPrice: 4, taxRate: 10, discount: lines[0]?.discount },
    { quantity: 1, unitPrice: 3, taxRate: 10 },
  ],
  null,
  { decimals: 2, pricesIncludeTax: false },
);
const base = {
  registerId: 'reg-1',
  registerName: 'Front',
  shopName: 'Corner Shop',
  offers: ['loyalty'],
  cashierName: 'Mona',
  taxIncluded: false,
  currency: 'USD',
  customerName: '',
};

describe('displayDraftOf', () => {
  it('shows an empty cart as idle', () => {
    const draft = displayDraftOf({
      ...base,
      receipt: null,
      lines: [],
      paying: false,
      units: [],
      totals: null,
    });
    expect(draft.phase).toBe('idle');
    expect(draft.lines).toEqual([]);
    expect(draft.total).toBeNull();
  });

  it('shows each line after its discounts so the lines add up', () => {
    const draft = displayDraftOf({ ...base, receipt: null, lines, paying: false, units, totals });
    expect(draft.phase).toBe('cart');
    expect(draft.lines).toEqual([
      { name: 'Latte', quantity: 2, unitPrice: 4, amount: 4 },
      { name: 'Croissant', quantity: 1, unitPrice: 3, amount: 3 },
    ]);
    expect(draft.subtotal).toBe(7);
    expect(draft.total).toBe(totals.total);
    expect(draft.received).toBeNull();
  });

  it('lists the service charge, so the lines still add up', () => {
    const charged = { ...totals, serviceCharge: { pct: 10, amount: 0.7, tax: 0 } };
    const draft = displayDraftOf({
      ...base,
      receipt: null,
      lines,
      paying: false,
      units,
      totals: charged,
    });
    expect(draft.lines[2]).toEqual({
      name: 'Service charge 10%',
      quantity: 1,
      unitPrice: null,
      amount: 0.7,
    });
    expect(draft.subtotal).toBe(7.7);
  });

  it('marks the payment step while the cashier takes payment', () => {
    expect(
      displayDraftOf({ ...base, receipt: null, lines, paying: true, units, totals }).phase,
    ).toBe('paying');
  });

  it('shows the paid sale with what was received and the change', () => {
    const draft = displayDraftOf({
      ...base,
      receipt: {
        subtotal: 11,
        discount: 4,
        tax: 0.7,
        total: 7.7,
        change: 2.3,
        tenders: [{ amount: 5 }, { amount: 5 }],
        lines: [{ name: 'Latte', quantity: 2, amount: 4 }],
      },
      lines,
      paying: true,
      units,
      totals,
    });
    expect(draft).toMatchObject({
      phase: 'paid',
      subtotal: 7,
      total: 7.7,
      received: 10,
      change: 2.3,
      lines: [{ name: 'Latte', quantity: 2, amount: 4, unitPrice: null }],
    });
  });
});
