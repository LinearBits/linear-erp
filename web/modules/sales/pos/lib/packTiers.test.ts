import { describe, expect, it } from 'vitest';
import { packTiersOf, parsePackTiers, reachedTier } from './packTiers';

const product = {
  id: 'p1',
  packaging: {
    additional_packages: [
      { package_name: 'Case', units_per_package: 12, package_price: 30 },
      { package_name: 'Pallet', units_per_package: 480, package_price: 1000 },
      { package_name: 'Bag', units_per_package: 3 },
    ],
  },
};

describe('pack prices at the till', () => {
  it('takes the packs that have a price, the variant’s own first', () => {
    expect(packTiersOf(product, null)).toEqual([
      { units: 12, price: 30 },
      { units: 480, price: 1000 },
    ]);
    const variant = {
      id: 'v1',
      additional_packages: [{ package_name: 'Case', units_per_package: 12, package_price: 28 }],
    };
    expect(packTiersOf(product, variant)).toEqual([{ units: 12, price: 28 }]);
    expect(packTiersOf(product, { id: 'v2' })).toHaveLength(2);
  });

  it('picks the largest pack the quantity reaches', () => {
    const tiers = packTiersOf(product, null);
    expect(reachedTier(tiers, 11)).toBeNull();
    expect(reachedTier(tiers, 12)?.price).toBe(30);
    expect(reachedTier(tiers, 500)?.price).toBe(1000);
    expect(reachedTier(undefined, 500)).toBeNull();
  });

  it('reads back only tiers that make sense', () => {
    expect(parsePackTiers([{ units: 12, price: 30 }, { units: 0, price: 1 }, null])).toEqual([
      { units: 12, price: 30 },
    ]);
    expect(parsePackTiers([{ units: 'x' }])).toBeUndefined();
    expect(parsePackTiers('no')).toBeUndefined();
  });
});
