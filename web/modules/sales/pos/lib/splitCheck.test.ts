import { describe, expect, it } from 'vitest';
import { cartTotals, type CartLine } from './cart';
import { splitCheckItems } from './splitCheck';

const RATES = {
  defaultRate: 10,
  categoryRates: { food: 5 },
  pricesIncludeTax: false,
  currency: 'USD',
};

const line = (name: string, quantity: number, extra: Partial<CartLine> = {}): CartLine => ({
  key: name,
  productId: name,
  name,
  quantity,
  tax: null,
  ...extra,
});

describe('splitCheckItems', () => {
  it('sends each line at its exact net and the rate the cart taxed it at', () => {
    const lines = [
      // 3 × 3.335 = 10.01 gross (rounded): a per-unit price would drift from the line.
      line('Soup', 3, { seatNumber: 2 }),
      line('Bread', 1, { tax: { rate: null, category: 'Food' } }),
      line('Wine', 1, { tax: { rate: 20, category: '' }, seatNumber: 3 }),
    ];
    const rates = [10, 5, 20];
    const totals = cartTotals(
      lines.map((l, i) => ({
        quantity: l.quantity,
        unitPrice: [3.335, 4, 30][i] ?? 0,
        taxRate: rates[i] ?? 0,
      })),
      { kind: 'percent', value: 10, reason: '' },
      { decimals: 2, pricesIncludeTax: false },
    );
    const items = splitCheckItems(lines, totals, RATES, false);
    expect(items).toEqual([
      { name: 'Soup', quantity: 1, unit_price: totals.lines[0]?.net, tax_rate: 10, seat_number: 2 },
      { name: 'Bread', quantity: 1, unit_price: totals.lines[1]?.net, tax_rate: 5, seat_number: 1 },
      { name: 'Wine', quantity: 1, unit_price: totals.lines[2]?.net, tax_rate: 20, seat_number: 3 },
    ]);
    // What the server sums from these items is the cart's own total.
    const cents = (n: number) => Math.round(n * 100);
    const served = (items ?? []).reduce(
      (sum, item) =>
        sum + cents(item.unit_price) + Math.round((cents(item.unit_price) * item.tax_rate) / 100),
      0,
    );
    expect(served).toBe(cents(totals.total));
  });

  it.each([false, true])(
    'shares the service charge by what each seat ordered, to the cent (tax in prices: %s)',
    (pricesIncludeTax) => {
      const lines = [
        line('Soup', 1, { seatNumber: 1 }),
        line('Fish', 1, { seatNumber: 2 }),
        line('Cake', 1, { seatNumber: 3 }),
      ];
      const totals = cartTotals(
        [10.1, 10.1, 10.1].map((unitPrice) => ({ quantity: 1, unitPrice, taxRate: 5 })),
        null,
        { decimals: 2, pricesIncludeTax, serviceCharge: { pct: 10, taxRate: 5 } },
      );
      const items =
        splitCheckItems(lines, totals, { ...RATES, defaultRate: 5, pricesIncludeTax }, false) ?? [];
      const shares = items.filter((item) => item.name === 'Service charge');
      expect(shares.map((share) => share.seat_number)).toEqual([1, 2, 3]);
      const cents = (n: number) => Math.round(n * 100);
      expect(shares.reduce((sum, share) => sum + cents(share.unit_price), 0)).toBe(
        cents(totals.serviceCharge?.amount ?? 0),
      );
      // As `splitCheckBySeat` taxes each item.
      const tax = (item: (typeof items)[number]) =>
        Math.round(
          (cents(item.unit_price) * item.tax_rate) / (pricesIncludeTax ? 100 + item.tax_rate : 100),
        );
      expect(items.reduce((sum, item) => sum + tax(item), 0)).toBe(cents(totals.tax));
      const total = items.reduce(
        (sum, item) => sum + cents(item.unit_price) + (pricesIncludeTax ? 0 : tax(item)),
        0,
      );
      expect(total).toBe(cents(totals.total));
    },
  );

  it('taxes nothing for an exempt customer, and waits for a priced cart', () => {
    const lines = [line('Soup', 1)];
    const totals = cartTotals([{ quantity: 1, unitPrice: 10, taxRate: 0 }], null, {
      decimals: 2,
      pricesIncludeTax: false,
    });
    expect(splitCheckItems(lines, totals, RATES, true)?.[0]?.tax_rate).toBe(0);
    expect(splitCheckItems(lines, null, RATES, false)).toBeNull();
    expect(splitCheckItems(lines, totals, null, false)).toBeNull();
    // Prices for a cart that has since changed are not this cart's.
    expect(splitCheckItems([...lines, line('Tea', 1)], totals, RATES, false)).toBeNull();
  });
});
