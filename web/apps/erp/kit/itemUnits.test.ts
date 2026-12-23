import { describe, expect, it } from 'vitest';
import { catalogPacks, packLabel, packsOfLine, packValues, priceIn, unitsIn } from './itemUnits';

const box = { name: 'Case', units: 12 };

describe('item units', () => {
  it('counts packs in the item’s own unit to four decimals', () => {
    expect(unitsIn(10, 12)).toBe(120);
    expect(unitsIn(3, 0.3333)).toBe(0.9999);
    expect(unitsIn(0.1, 3)).toBe(0.3);
  });

  it('names a pack by what it holds', () => {
    expect(packLabel(box)).toBe('Case of 12');
    expect(packLabel({ name: 'Gram', units: 0.001 })).toBe('Gram');
  });

  it('turns a typed price into the price of the unit now chosen', () => {
    expect(priceIn('2', null, box)).toBe('24');
    expect(priceIn('24', box, null)).toBe('2');
    expect(priceIn('24', box, { name: 'Pallet', units: 480 })).toBe('960');
    expect(priceIn('', null, box)).toBe('');
    expect(priceIn('abc', null, box)).toBe('abc');
  });

  it('reads a saved line back in the packs it was entered in', () => {
    const line = {
      id: 'l1',
      quantity: 120,
      unit_price: 2,
      unit_of_measure: 'Case',
      units_per_pack: '12',
      pack_quantity: '10',
      pack_price: 24,
    };
    expect(packsOfLine(line)).toEqual({ unit: box, count: 10, price: 24 });
    expect(packsOfLine({ id: 'l2', quantity: 5, unit_of_measure: 'Piece' })).toBeNull();
  });

  it('sends the pack, how many, and what that comes to', () => {
    expect(packValues(10, box)).toEqual({
      unit_of_measure: 'Case',
      pack_quantity: 10,
      quantity: 120,
    });
    expect(packValues(10, null)).toEqual({ quantity: 10 });
  });

  it('lists a product’s packs, the variant’s own first and each name once', () => {
    const product = {
      id: 'p1',
      packaging: {
        package_name: 'Box',
        units_per_package: 6,
        additional_packages: [
          { package_name: 'Case', units_per_package: 12, package_price: 30, package_barcode: '99' },
          { package_name: 'Empty', units_per_package: 0 },
        ],
      },
    };
    const variant = {
      id: 'v1',
      additional_packages: '[{"package_name":"case","units_per_package":24}]',
    };
    expect(catalogPacks(product).map((p) => [p.name, p.units, p.price, p.barcode])).toEqual([
      ['Box', 6, 0, ''],
      ['Case', 12, 30, '99'],
    ]);
    expect(catalogPacks(product, variant).map((p) => [p.name, p.units])).toEqual([
      ['case', 24],
      ['Box', 6],
    ]);
  });
});
