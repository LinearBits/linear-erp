import { describe, expect, it } from 'vitest';
import {
  addToCart,
  allocateMinor,
  cartTotals,
  discountBadge,
  duplicateCartLine,
  lineDiscountMinor,
  lineNote,
  markFired,
  replaceCartLine,
  setLineQuantity,
  unfiredLines,
  type CartLine,
} from './cart';

const usd = (n: number) => n.toFixed(2);
const PRICING = { decimals: 2, pricesIncludeTax: false };

describe('POS cart discounts', () => {
  it('takes a line discount as a percent, an amount, or a price override, never past the line', () => {
    expect(lineDiscountMinor(1000, 2, { kind: 'percent', value: 15, reason: '' }, 2)).toBe(150);
    expect(lineDiscountMinor(1005, 1, { kind: 'percent', value: 50, reason: '' }, 2)).toBe(503);
    expect(lineDiscountMinor(1000, 2, { kind: 'amount', value: 2.5, reason: '' }, 2)).toBe(250);
    expect(lineDiscountMinor(1000, 2, { kind: 'amount', value: 99, reason: '' }, 2)).toBe(1000);
    // 2 × 5.00 overridden to 4.00 each: 2.00 off.
    expect(lineDiscountMinor(1000, 2, { kind: 'price', value: 4, reason: '' }, 2)).toBe(200);
    // Checkout cannot raise a price: an override above the catalog price is no discount.
    expect(lineDiscountMinor(1000, 2, { kind: 'price', value: 6, reason: '' }, 2)).toBe(0);
    expect(lineDiscountMinor(1000, 2, { kind: 'price', value: 0, reason: '' }, 2)).toBe(1000);
    expect(lineDiscountMinor(1000, 2, { kind: 'percent', value: 140, reason: '' }, 2)).toBe(1000);
    expect(lineDiscountMinor(1000, 2, null, 2)).toBe(0);
  });

  it('spreads whole minor units by weight, the remainder to the largest fractions', () => {
    expect(allocateMinor(100, [1, 1, 1])).toEqual([34, 33, 33]);
    expect(allocateMinor(10, [300, 700])).toEqual([3, 7]);
    expect(allocateMinor(5, [0, 0])).toEqual([3, 2]);
    expect(allocateMinor(0, [1, 2])).toEqual([0, 0]);
    const shares = allocateMinor(997, [1234, 567, 89]);
    expect(shares.reduce((a, b) => a + b, 0)).toBe(997);
  });

  it('prices a cart the way checkout reconciles it: line discounts, cart share, tax on the net', () => {
    const totals = cartTotals(
      [
        {
          quantity: 2,
          unitPrice: 10,
          taxRate: 10,
          discount: { kind: 'percent', value: 10, reason: 'Loyal' },
        },
        { quantity: 1, unitPrice: 5, taxRate: 0 },
      ],
      { kind: 'amount', value: 3, reason: 'Manager' },
      PRICING,
    );
    // Line 1: 20.00 − 2.00 = 18.00; line 2: 5.00. Cart 3.00 over 18:5 → 2.35 / 0.65.
    expect(totals.lines.map((l) => [l.gross, l.lineDiscount, l.cartShare, l.net, l.tax])).toEqual([
      [20, 2, 2.35, 15.65, 1.57],
      [5, 0, 0.65, 4.35, 0],
    ]);
    expect(totals).toMatchObject({
      subtotal: 25,
      lineDiscounts: 2,
      cartDiscount: 3,
      discount: 5,
      tax: 1.57,
      total: 21.57,
    });
  });

  it('takes a cart percent off what the lines leave, and keeps tax inside included prices', () => {
    const totals = cartTotals(
      [{ quantity: 1, unitPrice: 114, taxRate: 14 }],
      { kind: 'percent', value: 50, reason: '' },
      { decimals: 2, pricesIncludeTax: true },
    );
    expect(totals).toMatchObject({ subtotal: 114, discount: 57, tax: 7, total: 57 });
    const capped = cartTotals(
      [{ quantity: 1, unitPrice: 4, taxRate: 0 }],
      { kind: 'amount', value: 10, reason: '' },
      PRICING,
    );
    expect(capped).toMatchObject({ discount: 4, total: 0 });
  });

  it('notes and badges a discount for the receipt and the cart', () => {
    expect(
      lineNote({ discount: { kind: 'price', value: 8, reason: 'Scuffed box' }, note: 'Gift' }, usd),
    ).toBe('Price override to 8.00: Scuffed box · Gift');
    expect(lineNote({ discount: { kind: 'percent', value: 10, reason: '' } }, usd)).toBe('10% off');
    expect(lineNote({}, usd)).toBe('');
    expect(discountBadge({ kind: 'amount', value: 2, reason: '' }, usd)).toBe('−2.00');
    expect(discountBadge({ kind: 'price', value: 8, reason: '' }, usd)).toBe('@ 8.00');
  });

  it('adds, bumps, and removes lines including fractional weights', () => {
    const tea: CartLine = { key: 'p1:', productId: 'p1', name: 'Tea', quantity: 1, tax: null };
    let lines = addToCart([], tea);
    lines = addToCart(lines, tea, 2);
    expect(lines).toHaveLength(1);
    expect(lines[0]?.quantity).toBe(3);
    lines = setLineQuantity(lines, 'p1:', 0.3756);
    expect(lines[0]?.quantity).toBe(0.376);
    expect(setLineQuantity(lines, 'p1:', 0)).toEqual([]);
  });

  it('allocates promoDiscount proportionally across lines alongside cart discounts', () => {
    const totals = cartTotals([{ quantity: 2, unitPrice: 10, taxRate: 10 }], null, {
      decimals: 2,
      pricesIncludeTax: false,
      promoDiscount: 4,
    });
    expect(totals).toMatchObject({
      subtotal: 20,
      promoDiscount: 4,
      discount: 4,
      tax: 1.6,
      total: 17.6,
    });
  });

  it('books a promotion on the lines the server places it on, as the server does', () => {
    // 20 of promotion on the first line, an 18 cart discount over what is left.
    const totals = cartTotals(
      [
        { quantity: 1, unitPrice: 100, taxRate: 10, promotion: 20 },
        { quantity: 1, unitPrice: 100, taxRate: 0 },
      ],
      { kind: 'amount', value: 18, reason: '' },
      { ...PRICING, promoDiscount: 20 },
    );
    expect(totals.lines.map((l) => l.cartShare)).toEqual([28, 10]);
    expect(totals).toMatchObject({ discount: 38, tax: 7.2, total: 169.2 });
    // A promotion past what its line has left goes over the rest of the cart.
    const over = cartTotals(
      [
        {
          quantity: 1,
          unitPrice: 100,
          taxRate: 0,
          promotion: 30,
          discount: { kind: 'amount', value: 90, reason: '' },
        },
        { quantity: 1, unitPrice: 100, taxRate: 0, promotion: 10 },
      ],
      null,
      { ...PRICING, promoDiscount: 40 },
    );
    expect(over.lines.map((l) => [l.lineDiscount, l.cartShare])).toEqual([
      [90, 10],
      [0, 30],
    ]);
    expect(over.total).toBe(70);
  });

  it('loads gift card value in full: no discount of its own, no share of the cart or promotions', () => {
    const totals = cartTotals(
      [
        {
          quantity: 1,
          unitPrice: 30,
          taxRate: 10,
          discount: { kind: 'percent', value: 10, reason: '' },
        },
        {
          quantity: 1,
          unitPrice: 50,
          taxRate: 0,
          discountable: false,
          discount: { kind: 'amount', value: 5, reason: 'not honoured' },
        },
      ],
      { kind: 'percent', value: 50, reason: 'Staff' },
      { ...PRICING, promoDiscount: 100 },
    );
    // 30 - 3 own = 27 left; half off = 13.5; the promotion takes at most what is left (13.5).
    expect(totals).toMatchObject({
      subtotal: 80,
      lineDiscounts: 3,
      cartDiscount: 13.5,
      promoDiscount: 13.5,
      discountable: 27,
      tax: 0,
      total: 50,
    });
    expect(totals.lines[1]).toEqual({ gross: 50, lineDiscount: 0, cartShare: 0, net: 50, tax: 0 });
    // A cart of gift cards alone has nothing to discount.
    expect(
      cartTotals(
        [{ quantity: 1, unitPrice: 20, taxRate: 0, discountable: false }],
        { kind: 'amount', value: 5, reason: '' },
        PRICING,
      ),
    ).toMatchObject({ discount: 0, discountable: 0, total: 20 });
  });
});

describe('the service charge on an order', () => {
  const goods = [
    { quantity: 1, unitPrice: 50, taxRate: 5 },
    { quantity: 1, unitPrice: 50, taxRate: 5 },
  ];
  const tenOff = { kind: 'amount', value: 10, reason: '' } as const;

  // The same order TestPOSServiceChargeIntegration books on the server.
  it('is a percent of the goods after discounts, taxed on its own', () => {
    const totals = cartTotals(goods, tenOff, {
      decimals: 2,
      pricesIncludeTax: false,
      serviceCharge: { pct: 10, taxRate: 5 },
    });
    expect(totals).toMatchObject({
      subtotal: 100,
      discount: 10,
      serviceCharge: { pct: 10, amount: 9, tax: 0.45 },
      tax: 4.95,
      total: 103.95,
    });
    expect(totals.lines).toHaveLength(2);
  });

  it('keeps its tax inside prices that include tax, and adds none when it is not taxed', () => {
    const inclusive = cartTotals([{ quantity: 1, unitPrice: 114, taxRate: 14 }], null, {
      decimals: 2,
      pricesIncludeTax: true,
      serviceCharge: { pct: 12, taxRate: 14 },
    });
    expect(inclusive.serviceCharge).toEqual({ pct: 12, amount: 13.68, tax: 1.68 });
    expect(inclusive).toMatchObject({ tax: 15.68, total: 127.68 });
    const untaxed = cartTotals(goods, null, {
      decimals: 2,
      pricesIncludeTax: false,
      serviceCharge: { pct: 12.5, taxRate: 0 },
    });
    expect(untaxed).toMatchObject({
      serviceCharge: { amount: 12.5, tax: 0 },
      tax: 5,
      total: 117.5,
    });
  });

  it('is not charged on gift card value, or when there is nothing to charge', () => {
    const giftCard = { quantity: 1, unitPrice: 40, taxRate: 0, discountable: false };
    const pricing = { decimals: 2, pricesIncludeTax: false };
    const rule = { serviceCharge: { pct: 10, taxRate: 0 } };
    expect(
      cartTotals([...goods, giftCard], null, { ...pricing, ...rule }).serviceCharge?.amount,
    ).toBe(10);
    expect(cartTotals([giftCard], null, { ...pricing, ...rule })).not.toHaveProperty(
      'serviceCharge',
    );
    expect(cartTotals(goods, null, { ...pricing, serviceCharge: null })).toEqual(
      cartTotals(goods, null, pricing),
    );
  });
});

describe('POS cart lines and the kitchen', () => {
  const line = (key: string, quantity: number, firedQuantity?: number): CartLine => ({
    key,
    productId: key,
    name: key,
    quantity,
    tax: null,
    ...(firedQuantity !== undefined ? { firedQuantity } : {}),
  });

  it('replaces an edited line in place, and merges it into a line it now matches', () => {
    const cart = [line('a', 1), line('b', 2, 2), line('c', 1)];
    expect(replaceCartLine(cart, 'a', { ...line('a', 1), note: 'rare' })).toEqual([
      { ...line('a', 1), note: 'rare' },
      line('b', 2, 2),
      line('c', 1),
    ]);
    // Re-keyed with no twin: it keeps its place under the new key.
    expect(replaceCartLine(cart, 'a', line('z', 1)).map((l) => l.key)).toEqual(['z', 'b', 'c']);
    // Re-keyed onto `b`: one line, both quantities, and what either already fired.
    expect(replaceCartLine(cart, 'a', { ...line('b', 1.5, 1), note: 'x' })).toEqual([
      { ...line('b', 3.5, 3), note: 'x' },
      line('c', 1),
    ]);
    expect(replaceCartLine(cart, 'c', line('a', 1))).toEqual([line('a', 2), line('b', 2, 2)]);
  });

  it('fires only what the kitchen has not seen, and marks only what a ticket carried', () => {
    const cart = [line('a', 3, 1), line('b', 2, 2), line('c', 0.5)];
    const pending = unfiredLines(cart);
    expect(pending.map((p) => [p.line.key, p.quantity])).toEqual([
      ['a', 2],
      ['c', 0.5],
    ]);
    // `d` was rung up, and `a` raised, while the ticket was on its way: both still fire next.
    const later = [line('a', 4, 1), line('b', 2, 2), line('c', 0.5), line('d', 1)];
    const fired = markFired(later, new Map(pending.map((p) => [p.line.key, p.quantity])));
    expect(fired).toEqual([line('a', 4, 3), line('b', 2, 2), line('c', 0.5, 0.5), line('d', 1)]);
    expect(unfiredLines(fired).map((p) => [p.line.key, p.quantity])).toEqual([
      ['a', 1],
      ['d', 1],
    ]);
  });

  it('never sends a gift card to the kitchen', () => {
    const card: CartLine = {
      ...line('gift_card-1', 1),
      productId: 'gift_card',
      giftCard: { amount: 25 },
    };
    expect(unfiredLines([line('a', 1), card]).map((p) => p.line.key)).toEqual(['a']);
  });

  it('leaves a zero percent or amount discount off the receipt note, but not a free override', () => {
    expect(lineNote({ discount: { kind: 'percent', value: 0, reason: '' } }, usd)).toBe('');
    expect(lineNote({ discount: { kind: 'amount', value: 0, reason: 'x' } }, usd)).toBe('');
    expect(lineNote({ discount: { kind: 'price', value: 0, reason: 'comp' } }, usd)).toBe(
      'Price override to 0.00: comp',
    );
  });

  it('clears firedQuantity when duplicating a custom cart line', () => {
    const custom: CartLine = {
      key: 'custom:1',
      productId: '',
      name: 'Custom Cake',
      isCustom: true,
      listPrice: 30,
      quantity: 2,
      firedQuantity: 2,
      tax: null,
    };
    const next = duplicateCartLine([custom], 'custom:1');
    expect(next).toHaveLength(2);
    expect(next[1]?.firedQuantity).toBeUndefined();
    expect(unfiredLines(next).map((u) => [u.line.key, u.quantity])).toEqual([[next[1]!.key, 1]]);
  });
});
