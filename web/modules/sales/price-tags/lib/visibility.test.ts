import { describe, expect, it } from 'vitest';
import type { LabelElement, Product, ProjectSettings, ShowWhen, ShowWhenField } from '../types';
import {
  SHOW_WHEN_FIELDS,
  isRuleHidden,
  normalizeShowWhen,
  productHasField,
  productOnSale,
  sameShowWhen,
  showWhenDescription,
  showWhenHolds,
  showWhenLabel,
} from './visibility';

const settings: ProjectSettings = {
  currency: 'USD',
  locale: 'en-US',
  showUnitPrice: true,
  unitPriceBasis: 'kg',
  charmEnding: 'none',
};

const bare: Product = { id: 'p1', name: 'Rice', price: 500 };

const full: Product = {
  id: 'p2',
  name: 'Basmati rice',
  nameAr: 'أرز بسمتي',
  price: 799,
  oldPrice: 999,
  packQty: 1,
  unit: 'kg',
  sku: 'RICE-1',
  barcode: '6221031492105',
  category: 'Pantry',
  sizes: ['1kg', '5kg'],
  brand: 'Golden',
  origin: 'India',
  note: 'Limit 3',
  validFrom: '2026-08-25',
  validUntil: '31 Aug',
  imageSrc: 'data:image/png;base64,AAAA',
  multiBuy: { qty: 2, price: 1400 },
};

const onSale: ShowWhen = { when: 'onSale' };
const has = (field: ShowWhenField): ShowWhen => ({ when: 'has', field });
const lacks = (field: ShowWhenField): ShowWhen => ({ when: 'lacks', field });

describe('productOnSale', () => {
  it('is true only when the was price is above the charged price', () => {
    expect(productOnSale(full, settings)).toBe(true);
    expect(productOnSale(bare, settings)).toBe(false);
    expect(productOnSale({ ...bare, oldPrice: 500 }, settings)).toBe(false);
    expect(productOnSale({ ...bare, oldPrice: 400 }, settings)).toBe(false);
  });

  it('stays on sale for a cut too small to print a whole percent', () => {
    expect(productOnSale({ ...bare, price: 1995, oldPrice: 2000 }, settings)).toBe(true);
  });

  it('compares against the charm-ended price the label prints', () => {
    const charmed: Product = { ...bare, price: 9000, oldPrice: 9050 };
    expect(productOnSale(charmed, settings)).toBe(true);
    expect(productOnSale(charmed, { ...settings, charmEnding: '0.99' })).toBe(false);
  });
});

describe('productHasField', () => {
  it('finds every field on a fully described product', () => {
    for (const field of SHOW_WHEN_FIELDS) {
      expect(productHasField(full, field.id, settings), field.id).toBe(true);
    }
  });

  it('finds none of them on a bare product', () => {
    for (const field of SHOW_WHEN_FIELDS) {
      expect(productHasField(bare, field.id, settings), field.id).toBe(false);
    }
  });

  it('treats blank text and blank size runs as missing', () => {
    const blank: Product = {
      ...bare,
      note: '   ',
      brand: '',
      sizes: ['', ' '],
    };
    expect(productHasField(blank, 'note', settings)).toBe(false);
    expect(productHasField(blank, 'brand', settings)).toBe(false);
    expect(productHasField(blank, 'sizes', settings)).toBe(false);
  });

  it('counts a was price even when it is not above the price', () => {
    expect(productHasField({ ...bare, oldPrice: 500 }, 'oldPrice', settings)).toBe(true);
  });

  it('follows the unit price setting and a usable pack size', () => {
    expect(productHasField(full, 'unitPrice', { ...settings, showUnitPrice: false })).toBe(false);
    expect(productHasField({ ...full, unit: 'l' }, 'unitPrice', settings)).toBe(false);
  });
});

describe('showWhenHolds', () => {
  it('shows every element without a rule', () => {
    expect(showWhenHolds(undefined, bare, settings)).toBe(true);
  });

  it('applies the on-sale rule to bound products', () => {
    expect(showWhenHolds(onSale, full, settings)).toBe(true);
    expect(showWhenHolds(onSale, bare, settings)).toBe(false);
  });

  it('applies has and lacks as opposites', () => {
    for (const field of SHOW_WHEN_FIELDS) {
      expect(showWhenHolds(has(field.id), full, settings)).toBe(true);
      expect(showWhenHolds(lacks(field.id), full, settings)).toBe(false);
      expect(showWhenHolds(has(field.id), bare, settings)).toBe(false);
      expect(showWhenHolds(lacks(field.id), bare, settings)).toBe(true);
    }
  });

  it('shows every element on an unbound design and in previews', () => {
    expect(showWhenHolds(onSale, null, settings)).toBe(true);
    expect(showWhenHolds(has('barcode'), null, settings)).toBe(true);
    expect(showWhenHolds(onSale, bare, settings, true)).toBe(true);
  });
});

describe('isRuleHidden', () => {
  const element = (patch: Partial<LabelElement> = {}): LabelElement =>
    ({
      id: 'burst',
      type: 'shape',
      shape: 'starburst',
      fill: '#e11d48',
      frame: { xMm: 0, yMm: 0, wMm: 10, hMm: 10 },
      showWhen: onSale,
      ...patch,
    }) as LabelElement;

  it('flags a visible element whose rule fails', () => {
    expect(isRuleHidden(element(), bare, settings)).toBe(true);
    expect(isRuleHidden(element(), full, settings)).toBe(false);
  });

  it('leaves manually hidden and rule-less elements alone', () => {
    expect(isRuleHidden(element({ hidden: true }), bare, settings)).toBe(false);
    expect(isRuleHidden(element({ showWhen: undefined }), bare, settings)).toBe(false);
  });
});

describe('normalizeShowWhen', () => {
  it('keeps valid rules as clean copies', () => {
    expect(normalizeShowWhen({ when: 'onSale' })).toEqual({ when: 'onSale' });
    expect(normalizeShowWhen({ when: 'has', field: 'barcode' })).toEqual({
      when: 'has',
      field: 'barcode',
    });
    expect(normalizeShowWhen({ when: 'lacks', field: 'oldPrice', extra: 1 })).toEqual({
      when: 'lacks',
      field: 'oldPrice',
    });
  });

  it('drops the field an on-sale rule does not use', () => {
    expect(normalizeShowWhen({ when: 'onSale', field: 'sku' })).toEqual({
      when: 'onSale',
    });
  });

  it('rejects unknown kinds, unknown fields and missing fields', () => {
    expect(normalizeShowWhen(null)).toBeNull();
    expect(normalizeShowWhen('onSale')).toBeNull();
    expect(normalizeShowWhen([])).toBeNull();
    expect(normalizeShowWhen({ when: 'always' })).toBeNull();
    expect(normalizeShowWhen({ when: 'has' })).toBeNull();
    expect(normalizeShowWhen({ when: 'has', field: 'colour' })).toBeNull();
    expect(normalizeShowWhen({ when: 'lacks', field: 'toString' })).toBeNull();
  });
});

describe('rule text', () => {
  it('labels rules briefly for badges', () => {
    expect(showWhenLabel(onSale)).toBe('On sale');
    expect(showWhenLabel(has('oldPrice'))).toBe('Has was price');
    expect(showWhenLabel(lacks('sku'))).toBe('No SKU');
  });

  it('names the offer start date and country of origin', () => {
    expect(showWhenLabel(has('validFrom'))).toBe('Has start date');
    expect(showWhenLabel(lacks('origin'))).toBe('No origin');
    expect(showWhenDescription(has('origin'))).toBe(
      'Shown only when the product has a country of origin.',
    );
    expect(normalizeShowWhen({ when: 'has', field: 'validFrom' })).toEqual({
      when: 'has',
      field: 'validFrom',
    });
  });

  it('describes rules in a sentence', () => {
    expect(showWhenDescription(onSale)).toMatch(/on sale/);
    expect(showWhenDescription(has('multiBuy'))).toBe(
      'Shown only when the product has a multi-buy deal.',
    );
    expect(showWhenDescription(lacks('barcode'))).toBe(
      'Shown only when the product has no barcode.',
    );
  });

  it('compares rules by kind and field', () => {
    expect(sameShowWhen(undefined, null)).toBe(true);
    expect(sameShowWhen(has('sku'), { when: 'has', field: 'sku' })).toBe(true);
    expect(sameShowWhen(has('sku'), lacks('sku'))).toBe(false);
    expect(sameShowWhen(onSale, undefined)).toBe(false);
  });
});
