import { describe, expect, it } from 'vitest';
import { ledgerStanding, salesMix, wasCounted } from './endOfDay';

it('distinguishes a genuine zero count from missing or malformed drawer entries', () => {
  const zero = { closing_balance: 0, variance: '0.00' };
  expect(wasCounted(zero)).toBe(true);
  expect(wasCounted({ ...zero, drawer_uncounted: true })).toBe(false);
  expect(wasCounted({ ...zero, closing_balance: ' ' })).toBe(false);
  expect(wasCounted({ ...zero, variance: 'bad' })).toBe(false);
});

describe('POS Z report sales mix', () => {
  it('ranks items by what was kept, counts voids apart, and sums takings per method', () => {
    const mix = salesMix(
      [
        {
          status: 'completed',
          payment_method: 'cash',
          total: 22,
          discount: 2,
          tax: 2,
          items: [
            { product_id: 'p1', product_name: 'Mug', quantity: 2, line_total: 18 },
            { product_id: 'p2', product_name: 'Tea', quantity: 1, line_total: 2 },
          ],
        },
        {
          status: 'partially_refunded',
          payment_method: 'card',
          total: 30,
          items: JSON.stringify([
            {
              product_id: 'p2',
              product_name: 'Tea',
              quantity: 10,
              returned_quantity: 5,
              line_total: 30,
            },
          ]),
        },
        { status: 'voided', payment_method: 'cash', total: 99, items: [] },
      ],
      'USD',
    );
    expect(mix).toMatchObject({ sales: 2, voided: 1, discounts: 2, tax: 2, averageSale: 26 });
    expect(mix.topItems.map((i) => [i.name, i.quantity, i.amount])).toEqual([
      ['Mug', 2, 18],
      ['Tea', 6, 17],
    ]);
    expect(mix.byMethod).toEqual([
      { method: 'card', count: 1, amount: 30 },
      { method: 'cash', count: 1, amount: 22 },
    ]);
  });

  it('counts sales as the till summary does: refunded ones in, cancelled and pending ones out', () => {
    const mix = salesMix(
      [
        { status: 'completed', payment_method: 'cash', total: 100, discount: 4, tax: 10 },
        { status: 'refunded', payment_method: 'cash', total: 50, discount: 2, tax: 5 },
        { status: 'cancelled', payment_method: 'cash', total: 70, discount: 7, tax: 7 },
        { status: 'pending', payment_method: 'card', total: 30, discount: 3, tax: 3 },
        { status: 'completed', is_refund: true, payment_method: 'cash', total: -20, tax: -2 },
      ],
      'USD',
    );
    expect(mix).toMatchObject({ sales: 2, voided: 1, discounts: 6, tax: 15, averageSale: 75 });
    expect(mix.byMethod).toEqual([{ method: 'cash', count: 2, amount: 150 }]);
    expect(ledgerStanding({ status: 'partially_refunded', total: 10 })).toBe('counted');
  });
});
