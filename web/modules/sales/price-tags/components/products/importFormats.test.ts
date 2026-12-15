import { describe, expect, it } from 'vitest';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import {
  importFileProblem,
  PRICE_LIST_ACCEPT,
  PRICE_LIST_KIND_NAMES,
  pickDroppedPriceList,
  priceListKind,
} from './importFlow';
import { ImportDialog } from './ImportDialog';

const XLSX_TYPE = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

describe('priceListKind', () => {
  it('reads a workbook from its extension or its type', () => {
    expect(priceListKind({ name: 'prices.xlsx', type: '' })).toBe('xlsx');
    expect(priceListKind({ name: 'PRICES.XLSX', type: '' })).toBe('xlsx');
    // Some browsers hand over the type but a name with no extension.
    expect(priceListKind({ name: 'download', type: XLSX_TYPE })).toBe('xlsx');
  });

  it('reads JSON from its extension or its type', () => {
    expect(priceListKind({ name: 'prices.json', type: '' })).toBe('json');
    expect(priceListKind({ name: 'prices', type: 'application/json' })).toBe('json');
  });

  it('still reads the CSV family', () => {
    expect(priceListKind({ name: 'a.csv', type: 'text/csv' })).toBe('csv');
    expect(priceListKind({ name: 'a.tsv', type: '' })).toBe('csv');
    expect(priceListKind({ name: 'a.csv', type: 'application/vnd.ms-excel' })).toBe('csv');
  });

  it('is null for anything else', () => {
    expect(priceListKind({ name: 'photo.png', type: 'image/png' })).toBeNull();
    expect(priceListKind({ name: 'old.xls', type: '' })).toBeNull();
    expect(priceListKind({ name: 'sheet.ods', type: '' })).toBeNull();
  });

  it('names each kind for the file chip', () => {
    expect(PRICE_LIST_KIND_NAMES).toEqual({
      csv: 'CSV',
      xlsx: 'Excel workbook',
      json: 'JSON',
    });
  });
});

describe('importFileProblem', () => {
  it('says how to rescue an older spreadsheet', () => {
    expect(importFileProblem({ name: 'prices.xls', type: '', size: 20 })).toBe(
      '“prices.xls” isn’t a format PriceTag reads. Open it and save a copy as Excel Workbook (.xlsx) or CSV, then try again.',
    );
    expect(importFileProblem({ name: 'prices.numbers', type: '', size: 20 })).toMatch(
      /save a copy as Excel Workbook/,
    );
  });

  it('caps size for every kind alike', () => {
    expect(
      importFileProblem({
        name: 'big.xlsx',
        type: XLSX_TYPE,
        size: 11 * 1024 ** 2,
      }),
    ).toMatch(/over 10 MB/);
    expect(
      importFileProblem({
        name: 'empty.json',
        type: 'application/json',
        size: 0,
      }),
    ).toMatch(/is empty/);
  });
});

describe('pickDroppedPriceList', () => {
  it('now prefers a workbook over an unreadable file', () => {
    const pdf = { name: 'menu.pdf', type: 'application/pdf', size: 10 };
    const book = { name: 'prices.xlsx', type: XLSX_TYPE, size: 10 };
    expect(pickDroppedPriceList([pdf, book])).toEqual({
      file: book,
      skipped: [pdf],
    });
  });
});

describe('ImportDialog', () => {
  const html = renderToStaticMarkup(createElement(ImportDialog, { open: true, onClose: () => {} }));

  it('no longer says CSV in its title, because it reads three formats', () => {
    expect(html).toContain('Import products<');
    expect(html).toContain('Drop a .csv, .xlsx or .json file here');
  });

  it('offers every readable extension on the file picker', () => {
    expect(PRICE_LIST_ACCEPT).toBe('.csv,.tsv,.txt,.xlsx,.json');
    expect(html).toContain(`accept="${PRICE_LIST_ACCEPT}"`);
  });

  it('has no sheet picker until a workbook is loaded', () => {
    expect(html).not.toContain('import-sheet');
  });
});
