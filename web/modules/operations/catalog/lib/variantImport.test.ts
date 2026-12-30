import { describe, expect, it } from 'vitest';
import {
  attributeColumnsOf,
  barcodesOf,
  describeBarcodeHit,
  importToast,
  parseVariantCsv,
  rowsNameTheirProduct,
  textOf,
  variantImportPayload,
} from './variantImport';

describe('variant CSV import', () => {
  it('reads rows by lower-cased header and skips blank lines', () => {
    const rows = parseVariantCsv('Name, SKU ,Barcode\n\nSmall,TEE-S, 880\r\nMedium,TEE-M\n');
    expect(rows).toEqual([
      { name: 'Small', sku: 'TEE-S', barcode: '880' },
      { name: 'Medium', sku: 'TEE-M', barcode: '' },
    ]);
    expect(parseVariantCsv('name,sku')).toEqual([]);
    expect(parseVariantCsv('')).toEqual([]);
    expect(barcodesOf(rows)).toEqual(['880']);
  });

  it('builds the payload, letting a row name its own product', () => {
    const rows = parseVariantCsv('name,sku,price,product_id\n,TEE-S,9.5,\nBig,,,p2');
    expect(rowsNameTheirProduct(rows)).toBe(false);
    expect(variantImportPayload(rows, 'p1')).toEqual([
      {
        product_id: 'p1',
        name: 'TEE-S',
        sku: 'TEE-S',
        barcode: undefined,
        price: 9.5,
      },
      {
        product_id: 'p2',
        name: 'Big',
        sku: undefined,
        barcode: undefined,
      },
    ]);
    expect(variantImportPayload(rows, 'p1')[1]).not.toHaveProperty('cost_price');
    expect(variantImportPayload(rows, 'p1')[1]).not.toHaveProperty('price');
    expect(rowsNameTheirProduct(parseVariantCsv('name\nA'))).toBe(false);
  });

  it('keeps quoted spreadsheet cells and identifies each parent independently', () => {
    const rows = parseVariantCsv(
      '\uFEFFname,sku,barcode,product_name\r\n"Small, ""blue""",S,001,"Cup, blue"\r\n"Big\r\ncup",B,002,',
    );
    expect(rows[0]).toMatchObject({ name: 'Small, "blue"', barcode: '001' });
    expect(rows[1]?.['name']).toBe('Big\r\ncup');
    const payload = variantImportPayload(rows, 'fallback');
    expect(payload[0]).not.toHaveProperty('product_id');
    expect(payload[0]?.product_name).toBe('Cup, blue');
    expect(payload[1]?.product_id).toBe('fallback');
    expect(rowsNameTheirProduct(rows.slice(0, 1))).toBe(true);
  });

  it('sends other columns as attributes, by their heading as written, and the scale number', () => {
    const rows = parseVariantCsv(
      'Name,SKU,Size,Colour,Scale_Number,Cost,Product\nTee S,T-S,S,Red,42,4.5,Tee\nTee M,T-M,M,,,,Tee',
    );
    expect(attributeColumnsOf(rows)).toEqual(['Size', 'Colour']);
    const [first, second] = variantImportPayload(rows, '');
    expect(first).toEqual({
      product_name: 'Tee',
      name: 'Tee S',
      sku: 'T-S',
      barcode: undefined,
      cost_price: 4.5,
      scale_number: 42,
      attributes: { Size: 'S', Colour: 'Red' },
    });
    expect(second).toMatchObject({ attributes: { Size: 'M' } });
    expect(second).not.toHaveProperty('scale_number');
    expect(second).not.toHaveProperty('cost_price');
    expect(attributeColumnsOf(parseVariantCsv('name,sku\nA,B'))).toEqual([]);
  });

  it('names what already carries a clashing barcode', () => {
    expect(describeBarcodeHit({ code: '001', product_name: 'Linen shirt' })).toBe(
      '001 (Linen shirt)',
    );
    expect(describeBarcodeHit({ code: '002', product_name: 'Tee', variant_name: 'Tee - M' })).toBe(
      '002 (Tee - M)',
    );
    expect(describeBarcodeHit({ code: '003', product_name: 'Tee', variant_name: 'Medium' })).toBe(
      '003 (Tee - Medium)',
    );
    expect(describeBarcodeHit({ code: '004' })).toBe('004');
  });

  it.each([
    ['name,scale_number\nSmall,0', 'positive whole'],
    ['name,scale_number\nSmall,0.5', 'positive whole'],
    ['name,price\nRed,wrong', 'price'],
    ['name,cost_price\nBlue,-2', 'cost_price'],
    ['name,price\nGreen,1e999', 'price'],
    ['name,price\n,12', 'name or SKU'],
    ['name,sku\nSmall,S,unexpected', 'extra columns'],
    ['name,Name\nSmall,Red', 'unique'],
    ['name,Size,size\nSmall,S,M', 'unique'],
    ['name,cost,cost_price\nSmall,1,2', 'unique'],
    ['name,scale_number\nSmall,x', 'scale_number'],
    ['name,barcode\nRed,001\nBlue,001', 'repeats barcode'],
    ['name\n"unterminated', 'quote'],
  ])('rejects malformed or ambiguous input before writing', (input, problem) => {
    expect(() => parseVariantCsv(input)).toThrow(new RegExp(problem, 'i'));
  });

  it('checks the server row limit before submission', () => {
    expect(() => parseVariantCsv('name\n' + 'Small\n'.repeat(1001))).toThrow(/1,000/);
  });

  it('reads a variant field as text, keeping numeric barcodes', () => {
    expect(textOf(' TEE-S ')).toBe('TEE-S');
    expect(textOf(88001001)).toBe('88001001');
    expect(textOf(Number.NaN)).toBe('');
    expect(textOf(null)).toBe('');
    expect(textOf(undefined)).toBe('');
  });

  it('only calls an import a success when every row went in', () => {
    expect(importToast({ created: 2, skipped: 0 })).toEqual({
      message: 'Imported 2 variants.',
      tone: 'success',
    });
    expect(importToast({ created: 1, skipped: 2, not_found_products: ['Tee'] })).toEqual({
      message: 'Imported 1 variant (2 skipped).',
      tone: 'info',
    });
    expect(importToast({ created: 0, skipped: 3, errors: ['Tee: SKU taken'] })).toEqual({
      message: 'Imported 0 variants (3 skipped).',
      tone: 'error',
    });
    expect(importToast({})).toEqual({ message: 'Imported 0 variants.', tone: 'info' });
  });
});
