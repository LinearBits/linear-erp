import { describe, expect, it } from 'vitest';
import { fixedPacks, newPack, packChange, packDrafts, packsChanged } from './packs';

const product = {
  id: 'p1',
  packaging: {
    package_name: 'Box',
    units_per_package: 6,
    weight: 2,
    additional_packages: [
      { package_name: 'Case', units_per_package: 12, package_price: 30, length: 40 },
    ],
  },
};

describe('the packs of a product', () => {
  it('edits the added packs and leaves the product’s own packaging alone', () => {
    const drafts = packDrafts(product, false);
    expect(drafts.map((d) => [d.name, d.units, d.price, d.barcode])).toEqual([
      ['Case', '12', '30', ''],
    ]);
    expect(fixedPacks(product, false).map((p) => p.name)).toEqual(['Box']);
    expect(packsChanged(product, false, drafts)).toBe(false);
    const change = packChange(product, false, [{ ...drafts[0]!, units: '24' }]);
    expect(change).toEqual({
      values: {
        packaging: {
          ...product.packaging,
          additional_packages: [
            {
              length: 40,
              package_name: 'Case',
              units_per_package: 24,
              package_price: 30,
              package_barcode: null,
            },
          ],
        },
      },
    });
  });

  it('writes a variant’s packs to its own column', () => {
    const pack = { ...newPack(), name: ' Dozen ', units: '12', barcode: '99' };
    expect(packChange({ id: 'v1' }, true, [pack])).toEqual({
      values: {
        additional_packages: [
          {
            package_name: 'Dozen',
            units_per_package: 12,
            package_price: null,
            package_barcode: '99',
          },
        ],
      },
    });
  });

  it.each([
    [{ name: '', units: '12' }, /name/],
    [{ name: 'Case', units: '' }, /how many one Case holds/],
    [{ name: 'Case', units: '0' }, /how many one Case holds/],
    [{ name: 'Case', units: '12', price: '-1' }, /zero or more/],
    [{ name: 'box', units: '12' }, /listed twice/],
  ])('refuses %o', (values, message) => {
    const change = packChange(product, false, [{ ...newPack(), ...values }]);
    expect('error' in change && change.error).toMatch(message);
  });
});
