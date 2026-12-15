import { describe, expect, it } from 'vitest';
import { TEMPLATES, getTemplate, type LabelTemplate } from '@linearbits/label-templates';
import { makeLabelSize } from '../catalog/sizes';
import { CURRENCIES } from '../lib/pricing';
import { instantiateTemplate, templateSampleProduct, templateSeedProduct } from './instantiate';

const thursday = getTemplate('arabic-thursday-offer');

describe('templateSampleProduct', () => {
  it('returns nothing for a template without sample defaults', () => {
    expect(templateSampleProduct({ ...thursday, defaults: undefined }, 'EGP')).toBeNull();
  });

  it('keeps the sample amounts when the currencies share minor units', () => {
    expect(templateSampleProduct(thursday, 'EGP')).toMatchObject({
      nameAr: 'زيت عافية ذرة وزيت شطارة',
      price: 7000,
      oldPrice: 7500,
    });
  });

  it('re-expresses every amount for a currency with other minor units', () => {
    expect(templateSampleProduct(thursday, 'KWD')).toMatchObject({
      price: 70000,
      oldPrice: 75000,
    });

    const kuwaiti: LabelTemplate = {
      ...thursday,
      defaults: {
        locale: 'ar-KW',
        currency: 'KWD',
        product: {
          name: 'Backpack',
          price: 7990,
          oldPrice: 10990,
          multiBuy: { qty: 2, price: 14990 },
        },
      },
    };
    expect(templateSampleProduct(kuwaiti, 'EGP')).toMatchObject({
      price: 799,
      oldPrice: 1099,
      multiBuy: { qty: 2, price: 1499 },
    });
    expect(templateSampleProduct(kuwaiti, 'JOD')).toMatchObject({
      price: 7990,
      oldPrice: 10990,
      multiBuy: { qty: 2, price: 14990 },
    });
  });

  it("hands out a copy rather than the template's own sample", () => {
    const sample = templateSampleProduct(thursday, 'USD');
    expect(sample).toEqual(thursday.defaults?.product);
    expect(sample).not.toBe(thursday.defaults?.product);
  });
});

describe('templateSeedProduct', () => {
  const lantern = getTemplate('arabic-ramadan-lantern');

  it('always seeds a template that asks for it', () => {
    expect(templateSeedProduct(thursday, 'EGP', 0)).toEqual(templateSampleProduct(thursday, 'EGP'));
    expect(templateSeedProduct(thursday, 'EGP', 12)).toEqual(
      templateSampleProduct(thursday, 'EGP'),
    );
  });

  it("seeds any template's sample into a project without products", () => {
    expect(lantern.seedProduct).toBeFalsy();
    expect(templateSeedProduct(lantern, 'AED', 0)).toEqual(templateSampleProduct(lantern, 'AED'));
    expect(templateSeedProduct(lantern, 'AED', 0)).not.toBeNull();
  });

  it('leaves a project with products to bind its own', () => {
    expect(templateSeedProduct(lantern, 'AED', 3)).toBeNull();
    expect(templateSeedProduct(getTemplate('shelf-classic'), 'EGP', 0)).toBe(null);
  });

  it('seeds the lookbook sample even when the project already has products', () => {
    const template = getTemplate('clothes-photo-lookbook');
    expect(templateSeedProduct(template, 'USD', 3)).toMatchObject({
      name: 'Lookbook Collection',
      brand: 'URBAN WEAR',
      price: 8900,
    });
  });
});

describe('template sample prices', () => {
  it.each(TEMPLATES.filter((template) => template.defaults))(
    '$id prices its sample in whole units of its own currency',
    (template) => {
      const { currency, product } = template.defaults!;
      const oneUnit = 10 ** CURRENCIES[currency].minorUnits;
      if (product.price > 0) {
        expect(product.price).toBeGreaterThanOrEqual(oneUnit);
      }
      if (product.oldPrice !== undefined && product.oldPrice > 0) {
        expect(product.oldPrice).toBeGreaterThanOrEqual(oneUnit);
      }
    },
  );
});

describe('instantiateTemplate', () => {
  const sizeRun = getTemplate('size-run');

  it("keeps a hang-tag template's punch hole on hang-tag stock", () => {
    const data = instantiateTemplate({
      template: sizeRun,
      size: makeLabelSize('hangtag-70x70'),
    });
    expect(data.punchHole).toEqual({
      diameterMm: 5,
      offsetMm: 6,
      align: 'center',
    });
  });

  it('keeps the punch hole on a custom size', () => {
    const data = instantiateTemplate({
      template: sizeRun,
      size: makeLabelSize(null, 60, 90),
    });
    expect(data.punchHole).toBeDefined();
  });

  it.each(['sticker-63x38', 'shelf-60x30', 'size-sticker-30x20'])(
    'drops the punch hole on %s, which has no hole to punch',
    (sizeId) => {
      const data = instantiateTemplate({
        template: sizeRun,
        size: makeLabelSize(sizeId),
      });
      expect(data.punchHole).toBeUndefined();
    },
  );
});

describe('instantiateTemplate fold lines', () => {
  const barbell = getTemplate('jewelry-barbell');

  it('keeps the fold line on fold-over stock and custom sizes', () => {
    for (const size of [makeLabelSize('jewelry-45x10'), makeLabelSize(null, 60, 12)]) {
      expect(instantiateTemplate({ template: barbell, size }).foldLine).toBe(true);
    }
  });

  it.each(['hangtag-50x90', 'shelf-60x30'])(
    'drops the fold line on %s, which does not fold',
    (sizeId) => {
      const data = instantiateTemplate({
        template: barbell,
        size: makeLabelSize(sizeId),
      });
      expect(data.foldLine).toBeUndefined();
    },
  );
});
