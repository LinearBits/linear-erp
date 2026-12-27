import { describe, expect, it } from 'vitest';
import { formatCount } from '@erp/kit/format';
import type { Product } from '../lib/types';
import { shiftMinorUnits } from '../lib/pricing';
import {
  catalogCurrencyNote,
  catalogImportNotice,
  catalogProductId,
  catalogUnit,
  importedCatalogProducts,
  productsFromCatalog,
  sellsAtTill,
  supportedCurrency,
  tillProducts,
  toMinor,
  variantPrice,
} from './catalogProducts';

const names = {
  categories: new Map([['cat-1', 'Dairy']]),
  brands: new Map([['brand-1', 'Almarai']]),
};

const milk = {
  id: 'p1',
  name: 'Full cream milk',
  sku: 'MLK-1',
  barcode: '6281007012345',
  price: '24.5',
  product_type: 'standard',
  category_id: 'cat-1',
  brand_id: 'brand-1',
  unit_of_measure: 'pcs',
};

const shirt = {
  id: 'p2',
  name: 'Oxford shirt',
  sku: 'SHIRT',
  price: 300,
  product_type: 'variant',
};

describe('toMinor', () => {
  it("scales by the currency's minor units and rounds", () => {
    expect(toMinor(24.5, 'EGP')).toBe(2450);
    expect(toMinor(1.2345, 'KWD')).toBe(1235);
    expect(toMinor(Number.NaN, 'USD')).toBe(0);
  });

  it('rounds a half minor unit up despite binary floating point, as the POS does', () => {
    expect(toMinor(1.005, 'USD')).toBe(101);
    expect(toMinor(1.255, 'EGP')).toBe(126);
    expect(toMinor(2.0035, 'KWD')).toBe(2004);
  });
});

describe('catalogUnit', () => {
  it("maps the Catalog's free-text units", () => {
    expect(catalogUnit('pcs')).toBe('pc');
    expect(catalogUnit(' KG ')).toBe('kg');
    expect(catalogUnit('Liter')).toBe('l');
    expect(catalogUnit('crate')).toBeUndefined();
    expect(catalogUnit(undefined)).toBeUndefined();
  });
});

describe('variantPrice', () => {
  it("follows the variant's pricing mode", () => {
    expect(variantPrice(shirt, { pricing_mode: 'same' })).toBe(300);
    expect(variantPrice(shirt, { pricing_mode: 'extra', price_extra: '25' })).toBe(325);
    expect(variantPrice(shirt, { pricing_mode: 'fixed', price: 280 })).toBe(280);
  });

  it('prices like the backend: an unpriced fixed variant keeps the base, extras never go below 0', () => {
    expect(variantPrice(shirt, { pricing_mode: 'fixed', price: 0 })).toBe(300);
    expect(variantPrice(shirt, { pricing_mode: 'fixed', price: null })).toBe(300);
    expect(variantPrice(shirt, { pricing_mode: 'extra', price_extra: -500 })).toBe(0);
  });
});

describe('productsFromCatalog', () => {
  it('turns a product into a tag product with names, codes and minor-unit price', () => {
    const result = productsFromCatalog([{ product: milk, variants: [] }], names, 'EGP', {});
    expect(result).toEqual({
      added: 1,
      updated: 0,
      products: [
        {
          id: 'erp-p1',
          name: 'Full cream milk',
          price: 2450,
          sku: 'MLK-1',
          barcode: '6281007012345',
          category: 'Dairy',
          brand: 'Almarai',
          unit: 'pc',
        },
      ],
    });
  });

  it('prints one product per active variant', () => {
    const result = productsFromCatalog(
      [
        {
          product: shirt,
          variants: [
            { id: 'v1', name: 'S', sku: 'SHIRT-S', pricing_mode: 'same' },
            { id: 'v2', name: 'XL', pricing_mode: 'extra', price_extra: 50 },
            { id: 'v3', name: 'Old', is_active: false },
            { id: 'v4', name: 'Retired', archived: true },
          ],
        },
      ],
      names,
      'USD',
      {},
    );
    expect(
      result.products.map((product) => [product.id, product.name, product.sku, product.price]),
    ).toEqual([
      ['erp-variant-v1', 'Oxford shirt — S', 'SHIRT-S', 30000],
      ['erp-variant-v2', 'Oxford shirt — XL', 'SHIRT', 35000],
    ]);
  });

  it('prints the till price over the Catalog price, row by row', () => {
    const result = productsFromCatalog(
      [
        { product: milk, variants: [] },
        { product: shirt, variants: [{ id: 'v1', name: 'S', pricing_mode: 'same' }] },
      ],
      names,
      'EGP',
      {},
      new Map([['erp-variant-v1', 249.995]]),
    );
    expect(result.products.map((product) => [product.id, product.price])).toEqual([
      ['erp-p1', 2450],
      ['erp-variant-v1', 25000],
    ]);
  });

  it("refreshes the Catalog's fields on re-import and keeps the studio's own", () => {
    const existing: Record<string, Product> = {
      'erp-p1': {
        id: 'erp-p1',
        name: 'Milk',
        nameAr: 'حليب',
        price: 2000,
        oldPrice: 2600,
        imageSrc: 'data:image/png;base64,AAAA',
        copies: 3,
      },
    };
    const result = productsFromCatalog([{ product: milk, variants: [] }], names, 'EGP', existing);
    expect(result.updated).toBe(1);
    expect(result.added).toBe(0);
    expect(result.products[0]).toMatchObject({
      id: 'erp-p1',
      name: 'Full cream milk',
      nameAr: 'حليب',
      price: 2450,
      oldPrice: 2600,
      imageSrc: 'data:image/png;base64,AAAA',
      copies: 3,
    });
  });

  it('clears what the Catalog has emptied on re-import', () => {
    const first = productsFromCatalog([{ product: milk, variants: [] }], names, 'EGP', {});
    const existing = { 'erp-p1': { ...first.products[0]!, nameAr: 'حليب', copies: 2 } };
    const emptied = {
      ...milk,
      sku: '',
      barcode: null,
      category_id: null,
      brand_id: '',
      unit_of_measure: '',
    };
    const result = productsFromCatalog(
      [{ product: emptied, variants: [] }],
      names,
      'EGP',
      existing,
    );
    expect(result.products).toEqual([
      { id: 'erp-p1', name: 'Full cream milk', price: 2450, nameAr: 'حليب', copies: 2 },
    ]);
  });

  it('keeps a category, brand or unit the Catalog still has but the tags cannot name', () => {
    const first = productsFromCatalog([{ product: milk, variants: [] }], names, 'EGP', {});
    const existing = { 'erp-p1': first.products[0]! };
    const renamed = {
      ...milk,
      category_id: 'cat-9',
      brand_id: 'brand-9',
      unit_of_measure: 'crate',
    };
    const [product] = productsFromCatalog(
      [{ product: renamed, variants: [] }],
      names,
      'EGP',
      existing,
    ).products;
    expect(product).toMatchObject({ category: 'Dairy', brand: 'Almarai', unit: 'pc' });
  });

  it("clears a variant's barcode and keeps the product's code when its own is emptied", () => {
    const variant = { id: 'v1', name: 'Blue', sku: 'SHIRT-B', barcode: '111', is_active: true };
    const entry = (next: typeof variant) => ({ product: shirt, variants: [next] });
    const first = productsFromCatalog([entry(variant)], names, 'EGP', {});
    const existing = Object.fromEntries(first.products.map((product) => [product.id, product]));
    const [product] = productsFromCatalog(
      [entry({ ...variant, sku: '', barcode: '' })],
      names,
      'EGP',
      existing,
    ).products;
    expect(product?.sku).toBe('SHIRT');
    expect(product).not.toHaveProperty('barcode');
  });

  it('names a product without one and leaves unknown references out', () => {
    const [product] = productsFromCatalog(
      [{ product: { id: 'p9', price: 5, category_id: 'missing' }, variants: [] }],
      names,
      'EGP',
      {},
    ).products;
    expect(product).toEqual({ id: 'erp-p9', name: 'Untitled product', price: 500 });
  });
});

describe('what the till sells', () => {
  it('leaves out inactive, archived and POS-hidden products and counts them', () => {
    const records = [
      milk,
      { ...milk, id: 'off', is_active: false },
      { ...milk, id: 'gone', archived: true },
      { ...milk, id: 'hidden', available_in_pos: false },
      { ...shirt, is_active: true, available_in_pos: true },
    ];
    const { products, skipped } = tillProducts(records);
    expect(products.map((product) => product.id)).toEqual(['p1', 'p2']);
    expect(skipped).toBe(3);
    expect(sellsAtTill({ id: 'v1' })).toBe(true);
  });

  it('says how many were skipped after the import line', () => {
    expect(catalogImportNotice({ added: 2, updated: 0, skipped: 1 })).toBe(
      'Imported 2 products from the Catalog. Skipped 1 product the till does not sell (inactive, archived or hidden from the POS).',
    );
    expect(catalogImportNotice({ added: 2, updated: 0, skipped: 0 })).toBe(
      'Imported 2 products from the Catalog.',
    );
  });
});

describe('catalog helpers', () => {
  it('words the import notice', () => {
    expect(catalogImportNotice({ added: 1, updated: 0 })).toBe(
      'Imported 1 product from the Catalog.',
    );
    expect(catalogImportNotice({ added: 0, updated: 2 })).toBe(
      'Updated 2 products from the Catalog.',
    );
    expect(catalogImportNotice({ added: 3, updated: 1 })).toBe(
      'Added 3 products and updated 1 product from the Catalog.',
    );
    expect(catalogImportNotice({ added: 1200, updated: 0 })).toBe(
      `Imported ${formatCount(1200)} products from the Catalog.`,
    );
  });

  it('builds stable ids', () => {
    expect(catalogProductId({ id: 'a' })).toBe('erp-a');
    expect(catalogProductId({ id: 'a' }, { id: 'b' })).toBe('erp-variant-b');
  });

  it('knows which Catalog products are in the project, variants included', () => {
    const ids = importedCatalogProducts({
      'erp-a': { id: 'erp-a', name: 'A', price: 1 },
      'erp-variant-v1': { id: 'erp-variant-v1', name: 'B — S', price: 1, catalogProductId: 'b' },
      local: { id: 'local', name: 'C', price: 1 },
    });
    expect([...ids].sort()).toEqual(['a', 'b']);
  });

  it('accepts only currencies the tags can print', () => {
    expect(supportedCurrency('egp')).toBe('EGP');
    expect(supportedCurrency('JPY')).toBeNull();
    expect(supportedCurrency(undefined)).toBeNull();
  });
});

describe('catalogCurrencyNote', () => {
  it('offers the Catalog currency before importing, when the tags can print it', () => {
    expect(catalogCurrencyNote('kwd', 'EGP')).toEqual({
      text: expect.stringContaining('Switch the project to KWD before importing'),
      switchTo: 'KWD',
    });
  });

  it('only explains a currency the tags cannot print, and says nothing when they match', () => {
    expect(catalogCurrencyNote('JPY', 'USD')).toEqual({
      text: 'Catalog prices are in JPY; they import as USD amounts.',
      switchTo: null,
    });
    expect(catalogCurrencyNote('egp', 'EGP')).toBeNull();
    expect(catalogCurrencyNote(undefined, 'EGP')).toBeNull();
  });

  it('switching before importing keeps a dinar price that switching after would round', () => {
    const before = toMinor(1.255, 'KWD');
    const after = shiftMinorUnits({ price: toMinor(1.255, 'EGP') }, 'EGP', 'KWD').price;
    expect(before).toBe(1255);
    expect(after).toBe(1260);
  });
});
