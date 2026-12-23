import { describe, expect, it } from 'vitest';
import { listedPriceOf, listedPriceText } from './supplierPrices';
import { draftOf, isChanged, lineValues, parseDraft } from './lineDraft';

const box = { name: 'Case', units: 12 };
const perCase = {
  unit_price: 2.0833,
  currency: 'USD',
  min_quantity: 10,
  unit_of_measure: 'Case',
  units_per_pack: 12,
  pack_price: 25,
};
const perUnit = { unit_price: 2, currency: 'USD', min_quantity: 0 };

describe('a supplier’s price in the unit a line is ordered in', () => {
  it('keeps the price of the same pack and converts any other', () => {
    expect(listedPriceOf(perCase, box)).toBe(25);
    expect(listedPriceOf(perCase, null)).toBe(2.0833);
    expect(listedPriceOf(perCase, { name: 'Pallet', units: 480 })).toBe(1000);
    expect(listedPriceOf(perUnit, box)).toBe(24);
    expect(listedPriceOf(perUnit, null)).toBe(2);
  });

  it('says what the price is for', () => {
    expect(listedPriceText(perCase)).toBe('$25.00 a Case of 12 for 10 or more');
    expect(listedPriceText(perUnit)).toBe('$2.00');
  });
});

describe('editing an order line', () => {
  const line = {
    id: 'l1',
    quantity: 120,
    unit_price: 2.0833,
    discount_amount: 0,
    unit_of_measure: 'Case',
    units_per_pack: 12,
    pack_quantity: 10,
    pack_price: 25,
  };

  it('shows and saves packs for a line ordered in packs', () => {
    const draft = draftOf(line);
    expect(draft).toEqual({ quantity: '10', price: '25', discount: '0' });
    expect(isChanged(line, draft)).toBe(false);
    const next = parseDraft({ ...draft, quantity: '11' });
    expect(next && lineValues(line, next)).toEqual({
      unit_of_measure: 'Case',
      pack_quantity: 11,
      quantity: 132,
      pack_price: 25,
      discount_amount: 0,
    });
  });

  it('shows and saves units for any other line', () => {
    const plain = { id: 'l2', quantity: 5, unit_price: 3 };
    const next = parseDraft({ ...draftOf(plain), price: '4' });
    expect(next && lineValues(plain, next)).toEqual({
      quantity: 5,
      unit_price: 4,
      discount_amount: 0,
    });
    expect(parseDraft({ quantity: '', price: '4', discount: '' })).toBeNull();
  });
});
