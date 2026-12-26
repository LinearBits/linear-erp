import { describe, expect, it, vi } from 'vitest';
import type { Product } from '../../lib/types';

const hoisted = vi.hoisted(() => ({
  texts: [] as Array<{ text: string; name: string; type?: string | undefined }>,
  blobs: [] as Array<{ size: number; type: string; name: string }>,
}));

vi.mock('../../lib/download', async () => {
  const actual = await vi.importActual<typeof import('../../lib/download')>('../../lib/download');
  return {
    ...actual,
    downloadText: (text: string, name: string, type?: string) => {
      hoisted.texts.push({ text, name, type });
    },
    downloadBlob: (blob: Blob, name: string) => {
      hoisted.blobs.push({ size: blob.size, type: blob.type, name });
    },
  };
});

const {
  downloadProductsFile,
  isArabicLocale,
  productsCsvText,
  productsFileName,
  PRODUCTS_EXPORT_FORMATS,
} = await import('./productsExport');

const PRODUCTS: Product[] = [
  { id: 'p1', name: 'Basmati Rice 5kg', nameAr: 'أرز بسمتي', price: 28995 },
  { id: 'p2', name: 'Sunflower Oil', price: 16499 },
];

const source = (locale = 'en-GB') => ({
  products: PRODUCTS,
  currency: 'EGP' as const,
  locale,
  projectName: 'Summer Sale',
});

describe('productsFileName', () => {
  it('names the file after the project and the format', () => {
    expect(productsFileName('Summer Sale', 'csv', '20260917-1830')).toBe(
      'summer-sale-products-20260917-1830.csv',
    );
    expect(productsFileName('Summer Sale', 'xlsx', '20260917-1830')).toBe(
      'summer-sale-products-20260917-1830.xlsx',
    );
    expect(productsFileName('', 'json', '20260917-1830')).toBe(
      'pricetag-products-20260917-1830.json',
    );
  });
});

describe('isArabicLocale', () => {
  it('is true only for Arabic locales', () => {
    expect(isArabicLocale('ar-EG')).toBe(true);
    expect(isArabicLocale('ar')).toBe(true);
    expect(isArabicLocale('AR-SA')).toBe(true);
    expect(isArabicLocale('en-GB')).toBe(false);
    expect(isArabicLocale('arn-CL')).toBe(false);
  });
});

describe('productsCsvText', () => {
  it('leads with the byte order mark Excel needs for Arabic', () => {
    const text = productsCsvText(source());
    expect(text.startsWith('﻿')).toBe(true);
    expect(text).toContain('أرز بسمتي');
  });
});

describe('downloadProductsFile', () => {
  it('offers CSV, Excel and JSON', () => {
    expect(PRODUCTS_EXPORT_FORMATS.map((entry) => entry.id)).toEqual(['csv', 'xlsx', 'json']);
  });

  it('saves a CSV as text', async () => {
    hoisted.texts.length = 0;
    await downloadProductsFile(source(), 'csv');
    expect(hoisted.texts).toHaveLength(1);
    expect(hoisted.texts[0]!.type).toBe('text/csv');
    expect(hoisted.texts[0]!.name).toMatch(/^summer-sale-products-\d{8}-\d{4}\.csv$/);
  });

  it('saves JSON as text a script can read', async () => {
    hoisted.texts.length = 0;
    await downloadProductsFile(source(), 'json');
    expect(hoisted.texts[0]!.type).toBe('application/json');
    const parsed = JSON.parse(hoisted.texts[0]!.text) as {
      products: Array<Record<string, string>>;
    };
    expect(parsed.products).toEqual([
      { name: 'Basmati Rice 5kg', nameAr: 'أرز بسمتي', price: '289.95' },
      { name: 'Sunflower Oil', price: '164.99' },
    ]);
  });

  it('saves an Excel workbook as a binary file', async () => {
    hoisted.blobs.length = 0;
    await downloadProductsFile(source(), 'xlsx');
    expect(hoisted.blobs).toHaveLength(1);
    expect(hoisted.blobs[0]!.type).toBe(
      'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    );
    expect(hoisted.blobs[0]!.size).toBeGreaterThan(500);
    expect(hoisted.blobs[0]!.name).toMatch(/^summer-sale-products-\d{8}-\d{4}\.xlsx$/);
  });
});
